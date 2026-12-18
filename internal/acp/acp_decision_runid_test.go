package acp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

func TestACPApprovalTakeoverWireAndReplay(t *testing.T) {
	output := &syncedBuffer{}
	server := newPhase1FixtureServer(output)
	server.settings = config.DefaultSettings()
	server.settings.SessionDir = t.TempDir()
	rt := &sessionRuntime{id: "session", runID: "run", decisions: &agentruntime.DecisionService{}}
	server.sessions[rt.id] = rt
	rt.runtime = &agentruntime.SessionRuntime{ID: rt.id, Source: agentruntime.SourceACP, Decisions: rt.decisions, Registry: tools.NewRegistry(t.TempDir(), nil)}
	model := &provider.Model{ID: "review"}
	lead, err := rt.runtime.BuildAgent(agentruntime.AgentBuildOptions{Mode: "agent", Settings: server.settings, Model: model, Provider: provider.NewMockProvider("mock", []*provider.Model{model}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"command": "go test"}
	request := agentruntime.DecisionRequest{ID: "approval", SessionID: rt.id, RunID: rt.runID, Kind: agentruntime.DecisionApproval}
	projection := requestPermissionRequest{SessionID: rt.id, ToolCall: permissionToolCall{ToolCallID: "call", Title: "bash"}}
	if err := rt.decisions.Register(request.WithApprovalTarget("call", "bash", args, time.Now().Add(time.Minute)).WithApprovalProjection(projection)); err != nil {
		t.Fatal(err)
	}
	review := rt.runtime.PrepareApprovalReview(lead, request.ID, "bash", args)
	if review == nil {
		t.Fatal("review not reserved")
	}
	server.dispatchRequest(rpcRequest{ID: json.RawMessage("1"), Method: "mothx/approval/takeover", Params: json.RawMessage(`{"sessionId":"session","requestId":"approval"}`)})
	if result := review(); result.Audit != nil || !rt.decisions.ApprovalTakenOver(request.ID) {
		t.Fatalf("review survived takeover: %+v", result)
	}
	if err := server.replayPendingDecisionRequests(rt.id); err != nil {
		t.Fatal(err)
	}
	messages := parseACPMessages(t, output.String())
	statuses := acpSessionEventParams(messages, "approval_review")
	if len(messages) != 4 || len(statuses) != 2 || statuses[0]["status"] != "manual" || statuses[1]["status"] != "manual" || messages[2]["id"] != request.ID || messages[2]["method"] != "session/request_permission" {
		t.Fatalf("manual approval projection: %s", output.String())
	}
}

func TestACPApprovalRegistrationFailureLeavesNoPendingRequest(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	output := &syncedBuffer{}
	server := newPhase1FixtureServer(output)
	server.settings = &config.Settings{SessionDir: blocked}
	rt := &sessionRuntime{id: "test-session", runID: "test-run", decisions: &agentruntime.DecisionService{}}
	server.sessions[rt.id] = rt
	if server.requestPermissionContext(context.Background(), rt.id, "call", "git_access", map[string]any{"command": "git status"}) {
		t.Fatal("approval succeeded despite failed registration")
	}
	if len(rt.decisions.Pending()) != 0 || len(server.pending) != 0 || output.String() != "" {
		t.Fatal("failed registration left a pending decision or prompted the client")
	}
}

func TestACPDecisionUsesCanonicalDurableRunID(t *testing.T) {
	s := &server{sessions: map[string]*sessionRuntime{}}
	rt := &sessionRuntime{
		id:        "session-1",
		promptID:  "prompt-7",
		runID:     "acp_prompt-7",
		decisions: &agentruntime.DecisionService{},
	}
	s.sessions[rt.id] = rt

	s.registerDecision(rt.id, "approval-1", agentruntime.DecisionApproval)
	pending := rt.decisions.Pending()
	if len(pending) != 1 {
		t.Fatalf("pending decisions = %#v, want one decision", pending)
	}
	if pending[0].RunID != rt.runID {
		t.Fatalf("decision RunID = %q, want canonical durable RunID %q", pending[0].RunID, rt.runID)
	}
}

func TestACPDecisionResolveRetainsPendingWhenPersistenceFails(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	settings := &config.Settings{SessionDir: blocked}
	s := &server{settings: settings, sessions: map[string]*sessionRuntime{}}
	rt := &sessionRuntime{
		id:        "session-1",
		promptID:  "prompt-7",
		runID:     "acp_prompt-7",
		decisions: &agentruntime.DecisionService{},
	}
	s.sessions[rt.id] = rt
	s.registerDecision(rt.id, "approval-1", agentruntime.DecisionApproval)

	if err := s.resolveDecision(rt.id, "approval-1", agentruntime.DecisionApproval, "allow-once", "resolved"); err == nil {
		t.Fatal("resolveDecision unexpectedly succeeded when persistence was unavailable")
	}
	if pending := rt.decisions.Pending(); len(pending) != 1 {
		t.Fatalf("persistence failure consumed pending decision: %#v", pending)
	}

	settings.SessionDir = t.TempDir()
	if err := s.resolveDecision(rt.id, "approval-1", agentruntime.DecisionApproval, "allow-once", "resolved"); err != nil {
		t.Fatalf("retry resolveDecision: %v", err)
	}
	if pending := rt.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("successful retry left pending decision: %#v", pending)
	}
}

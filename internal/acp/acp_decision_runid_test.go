package acp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
)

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

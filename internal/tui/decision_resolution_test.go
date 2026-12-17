package tui

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestManualApprovalDiscardsLateReview(t *testing.T) {
	app := NewApp(nil, &provider.Model{Name: "test"}, config.DefaultSettings(), nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	app.run = newTUIRun()
	request := pendingApproval{approvalID: "git", toolName: "git_access", reviewing: true}
	if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatal(err)
	}
	next := pendingApproval{approvalID: "next", toolName: "bash"}
	app.approvalQueue = []pendingApproval{request, next}
	app.takeOverApprovalReviewIntoManual(request)
	app.Update(approvalReviewMsg{run: app.run, request: request, result: agentruntime.ApprovalReview{Verdict: "allow", ReasonCode: "within_intent"}})
	if app.currentApproval.approvalID != request.approvalID || app.waitingForApproval != true || len(app.approvalQueue) != 1 {
		t.Fatal("late review affected the pending takeover")
	}
	app.finishApproval(false, "denied", false)
	if !app.waitingForApproval || app.currentApproval.approvalID != "next" || len(app.approvalQueue) != 0 {
		t.Fatal("late review affected the next approval")
	}
}

func TestInconclusiveReviewKeepsManualPrompt(t *testing.T) {
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = false
	app := NewApp(nil, &provider.Model{Name: "test"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	app.run = newTUIRun()
	app.agent = agent.New(agent.Config{ID: "agent-main", Mode: "agent", Settings: settings}, tools.NewRegistry(t.TempDir(), nil))
	request := pendingApproval{approvalID: "git", toolName: "git_access", reviewing: true}
	if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatal(err)
	}
	app.approvalQueue = []pendingApproval{request}
	app.Update(approvalReviewMsg{run: app.run, request: request})
	if !app.waitingForApproval || app.currentApproval.reviewing || app.currentApproval.approvalID != "git" || len(app.approvalQueue) != 0 {
		t.Fatal("manual prompt was lost or duplicated")
	}
	if pending := app.run.decisions.Pending(); len(pending) != 1 || pending[0].ID != request.approvalID {
		t.Fatalf("pending decisions = %#v, want the manual prompt to keep the request pending", pending)
	}
}

func aiReviewTestApp(t *testing.T, settings *config.Settings) *App {
	t.Helper()
	if settings == nil {
		settings = config.DefaultSettings()
	}
	settings.Approval.AIAutoReview = true
	app := NewApp(nil, &provider.Model{Name: "test"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	app.agent = agent.New(agent.Config{ID: "agent-main", Mode: "agent", Settings: settings}, tools.NewRegistry(t.TempDir(), nil))
	return app
}

func TestInconclusiveReviewDeniesWhenAIAutoReviewEnabled(t *testing.T) {
	app := aiReviewTestApp(t, nil)
	app.run = newTUIRun()
	request := pendingApproval{approvalID: "git", toolName: "git_access", reviewing: true}
	next := pendingApproval{approvalID: "next", toolName: "bash"}
	if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatal(err)
	}
	denials := 0
	if err := app.run.decisions.Bind(request.approvalID, func(value string) error {
		if value != "false" {
			t.Fatalf("resolution value = %q, want false", value)
		}
		denials++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app.approvalQueue = []pendingApproval{request, next}
	app.Update(approvalReviewMsg{run: app.run, request: request})
	if denials != 1 {
		t.Fatalf("denials = %d, want exactly one rejection", denials)
	}
	if pending := app.run.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions = %#v, want the request rejected", pending)
	}
	if !app.waitingForApproval || app.currentApproval.approvalID != "next" || len(app.approvalQueue) != 0 {
		t.Fatal("rejected review did not advance to the next approval")
	}
	app.Update(approvalReviewMsg{run: app.run, request: request, result: agentruntime.ApprovalReview{Verdict: "allow", ReasonCode: "within_intent"}})
	if app.currentApproval.approvalID != "next" || len(app.approvalQueue) != 0 {
		t.Fatal("late result affected the next approval")
	}
}

func TestUnstartedReviewDeniesThroughDecisionPath(t *testing.T) {
	workDir := t.TempDir()
	sessionDir := filepath.Join(workDir, "sessions")
	sess := session.New(workDir, sessionDir)
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	sessionID := sess.GetHeader().ID
	run := newTUIRun(sessionID, sessionDir)
	app := aiReviewTestApp(t, nil)
	app.run = run

	const approvalID = "approval-agent-main-unstarted-1"
	app.handleAgentEvent(agent.Event{
		Type:         agent.EventToolApprovalRequest,
		ApprovalID:   approvalID,
		ToolCallID:   "call-1",
		ApprovalTool: "bash",
		ApprovalArgs: map[string]any{"command": "ls"},
	})

	if app.waitingForApproval || len(app.approvalQueue) != 0 || app.currentApproval.approvalID != "" {
		t.Fatal("AI review that could not start fell back to a manual prompt")
	}
	if pending := run.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions = %#v, want the request rejected", pending)
	}
	events, err := session.ListSessionRunEvents(sessionDir, sessionID)
	if err != nil {
		t.Fatalf("list session run events: %v", err)
	}
	resolved := 0
	for _, event := range events {
		if event.EventType != "decision_resolved" {
			continue
		}
		var data struct {
			Decision agentruntime.DecisionRecord `json:"decision"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatalf("unmarshal decision event: %v", err)
		}
		if data.Decision.ID == approvalID {
			if data.Decision.Value != "false" {
				t.Fatalf("decision value = %q, want false", data.Decision.Value)
			}
			resolved++
		}
	}
	if resolved != 1 {
		t.Fatalf("decision_resolved events for %s = %d, want 1", approvalID, resolved)
	}
}

func TestUnavailableReviewPersistenceFailureCancelsRun(t *testing.T) {
	workDir := t.TempDir()
	sessionDir := filepath.Join(workDir, "sessions")
	sess := session.New(workDir, sessionDir)
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	run := newTUIRun(sess.GetHeader().ID, sessionDir)
	run.execution.SetRunStore(agentruntime.RunStore{SessionDir: sessionDir})
	if _, err := run.execution.Begin(context.Background(), run.id); err != nil {
		t.Fatalf("begin run: %v", err)
	}
	app := aiReviewTestApp(t, nil)
	app.run = run
	request := pendingApproval{approvalID: "approval-agent-main-failed-1", toolName: "bash", reviewing: true}
	next := pendingApproval{approvalID: "next", toolName: "bash"}
	if err := run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatalf("register decision: %v", err)
	}
	app.approvalQueue = []pendingApproval{request, next}
	app.showNextApproval()
	run.execution.SetEventSink(agentruntime.RunEventSinkFunc(func(agentruntime.RunEvent) (string, error) {
		return "", errors.New("decision persistence failed")
	}))
	app.Update(approvalReviewMsg{run: run, request: request})

	if got := run.execution.State(); got != agentruntime.RunStateCancelling {
		t.Fatalf("run state = %q, want cancelling after an unpersistable review denial", got)
	}
	if app.waitingForApproval || len(app.approvalQueue) != 0 {
		t.Fatal("canceled run still waits for a manual approval")
	}
}

// TestFinishApprovalPersistsResolvedDecision guards the decision ledger: an
// approval answered in the TUI used to bypass the Runtime decision service, so
// the durable record stayed "pending" for the rest of the run (and was later
// rewritten as timed_out). The resolution must be persisted and the request
// consumed.
func TestFinishApprovalPersistsResolvedDecision(t *testing.T) {
	workDir := t.TempDir()
	sessionDir := filepath.Join(workDir, "sessions")
	sess := session.New(workDir, sessionDir)
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	sessionID := sess.GetHeader().ID

	run := newTUIRun(sessionID, sessionDir)
	run.execution.SetRunStore(agentruntime.RunStore{SessionDir: sessionDir})
	if _, err := run.execution.Begin(context.Background(), run.id); err != nil {
		t.Fatalf("begin run: %v", err)
	}

	app := NewApp(nil, &provider.Model{ID: "test"}, config.DefaultSettings(), sess, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	app.run = run
	memberAgent := agent.New(agent.Config{ID: "agent-main", Mode: "agent"}, tools.NewRegistry(t.TempDir(), nil))
	app.agent = memberAgent

	// Mirror the event handler: register the decision and bind the resume
	// callback that unblocks the asking agent.
	const approvalID = "approval-agent-main-1"
	if err := run.registerDecision(approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatalf("register decision: %v", err)
	}
	if err := run.decisions.Bind(approvalID, func(value string) error {
		memberAgent.HandleApprovalResponse(approvalID, value != "false")
		return nil
	}); err != nil {
		t.Fatalf("bind decision: %v", err)
	}
	app.currentApproval = pendingApproval{approvalID: approvalID, toolName: "bash"}
	app.pendingApprovalID = approvalID

	app.finishApproval(true, "approved", false)

	if pending := run.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions = %#v, want the approval to be resolved", pending)
	}
	events, err := session.ListSessionRunEvents(sessionDir, sessionID)
	if err != nil {
		t.Fatalf("list session run events: %v", err)
	}
	resolved := 0
	for _, event := range events {
		if event.EventType != "decision_resolved" {
			continue
		}
		var data struct {
			Decision agentruntime.DecisionRecord `json:"decision"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatalf("unmarshal decision event: %v", err)
		}
		if data.Decision.ID == approvalID && data.Decision.Status == "resolved" && data.Decision.Value == "true" {
			resolved++
		}
	}
	if resolved != 1 {
		t.Fatalf("decision_resolved events for %s = %d, want 1 (events=%d)", approvalID, resolved, len(events))
	}
	// The run's terminal cleanup must not rewrite an answered approval.
	run.clearDecisions("timed_out")
	events, err = session.ListSessionRunEvents(sessionDir, sessionID)
	if err != nil {
		t.Fatalf("list session run events after clear: %v", err)
	}
	for _, event := range events {
		if event.EventType != "decision_timed_out" {
			continue
		}
		t.Fatalf("answered approval was rewritten as timed_out: %s", string(event.Data))
	}
}

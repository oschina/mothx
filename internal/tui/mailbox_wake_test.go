package tui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

func TestMailboxWakeProjectionUsesCanonicalRunWithoutForegroundTerminal(t *testing.T) {
	app := NewApp(nil, &provider.Model{ID: "mailbox-model"}, config.DefaultSettings(), nil, nil, "", "", "", nil, "yolo", false, false, nil, nil, nil)
	execution := &agentruntime.ExecutionRuntime{}
	app.runtime = &agentruntime.SessionRuntime{ID: "session-1", Execution: execution}
	run := agentruntime.MailboxWakeRun{
		RunID: "wake_run-1", SessionID: "session-1", Model: "mailbox-model", Mode: "yolo", StartedAt: time.Now(),
	}

	if _, _ = app.Update(mailboxWakeStartedMsg{run: run}); app.run == nil {
		t.Fatal("mailbox wake start did not install a projection run")
	}
	if app.run.id != run.RunID || !app.run.runtimeOwnedTerminal {
		t.Fatalf("projection run = %#v, want runtime-owned canonical run %s", app.run, run.RunID)
	}

	before := len(app.messages)
	app.mailboxWakeProjection = true
	_ = app.handleAgentEvent(agent.Event{
		Type:    agent.EventMessageStart,
		Message: provider.Message{Role: "user", Content: "member completion", SystemInjected: true},
	})
	if len(app.messages) != before {
		t.Fatalf("system-injected continuation seed rendered as a user message: %#v", app.messages[before:])
	}

	app.mailboxWakeProjection = true
	_ = app.handleAgentEvent(agent.Event{Type: agent.EventRunFinished, Status: agent.TaskSuccess})
	if app.run != nil {
		t.Fatal("canonical terminal event did not detach the mailbox wake projection")
	}
	if app.mailboxWakeProjection {
		t.Fatal("mailbox wake projection flag was not cleared")
	}
}

func TestMailboxWakeFinishReportsBuildFailureWithoutTouchingForegroundRun(t *testing.T) {
	app := NewApp(nil, &provider.Model{ID: "mailbox-model"}, config.DefaultSettings(), nil, nil, "", "", "", nil, "yolo", false, false, nil, nil, nil)
	app.runtime = &agentruntime.SessionRuntime{ID: "session-1", Execution: &agentruntime.ExecutionRuntime{}}
	run := agentruntime.MailboxWakeRun{RunID: "wake_run-2", SessionID: "session-1", Model: "mailbox-model", Mode: "yolo", StartedAt: time.Now()}

	app.startMailboxWakeRun(mailboxWakeStartedMsg{run: run})
	app.finishMailboxWakeRun(mailboxWakeFinishedMsg{run: run, state: agentruntime.RunStateFailed, err: assertError("build failed")})
	if app.run != nil {
		t.Fatal("failed mailbox wake did not detach its projection")
	}
	if app.isThinking {
		t.Fatal("failed mailbox wake left the TUI thinking")
	}
}

func TestMailboxWakeTerminalEventClearsPendingDecisions(t *testing.T) {
	app := NewApp(nil, &provider.Model{ID: "mailbox-model"}, config.DefaultSettings(), nil, nil, "", "", "", nil, "yolo", false, false, nil, nil, nil)
	decisions := &agentruntime.DecisionService{}
	app.runtime = &agentruntime.SessionRuntime{ID: "session-1", Execution: &agentruntime.ExecutionRuntime{}, Decisions: decisions}
	run := agentruntime.MailboxWakeRun{
		RunID: "wake_run-decisions", SessionID: "session-1", Model: "mailbox-model", Mode: "yolo", StartedAt: time.Now(),
	}
	app.startMailboxWakeRun(mailboxWakeStartedMsg{run: run})
	if err := app.run.registerDecision("question-1", agentruntime.DecisionQuestion); err != nil {
		t.Fatalf("register decision: %v", err)
	}
	if pending := decisions.Pending(); len(pending) != 1 {
		t.Fatalf("pending decisions = %#v, want one", pending)
	}
	app.mailboxWakeProjection = true
	_ = app.handleAgentEvent(agent.Event{Type: agent.EventRunFinished, Status: agent.TaskCanceled})
	if pending := decisions.Pending(); len(pending) != 0 {
		t.Fatalf("wake terminal left pending decisions: %#v", pending)
	}
}

type assertError string

func (e assertError) Error() string { return string(e) }

func newMailboxWakeSessionTestApp(t *testing.T) (*App, string, string) {
	t.Helper()
	dirA, dirB := t.TempDir(), t.TempDir()
	sessA := session.New(dirA, filepath.Join(dirA, "sessions"))
	if err := sessA.Init(); err != nil {
		t.Fatal(err)
	}
	sessB := session.New(dirB, filepath.Join(dirB, "sessions"))
	if err := sessB.Init(); err != nil {
		t.Fatal(err)
	}
	a := NewApp(nil, &provider.Model{Name: "test"}, config.DefaultSettings(), sessB, nil, "", "", "", nil, "agent", false, false, nil, nil, nil)
	a.runtime = &agentruntime.SessionRuntime{Execution: &agentruntime.ExecutionRuntime{}}
	return a, sessA.GetHeader().ID, sessB.GetHeader().ID
}

func TestStartMailboxWakeRunDropsOtherSession(t *testing.T) {
	a, otherSession, currentSession := newMailboxWakeSessionTestApp(t)

	a.startMailboxWakeRun(mailboxWakeStartedMsg{run: agentruntime.MailboxWakeRun{
		RunID: "run-old", SessionID: otherSession,
	}})
	if a.run != nil || a.isThinking {
		t.Fatal("wake projection from another session was installed")
	}

	a.startMailboxWakeRun(mailboxWakeStartedMsg{run: agentruntime.MailboxWakeRun{
		RunID: "run-current", SessionID: currentSession,
	}})
	if a.run == nil || a.run.id != "run-current" || !a.isThinking {
		t.Fatal("wake projection for the current session was not installed")
	}
}

func TestFinishMailboxWakeRunDropsOtherSession(t *testing.T) {
	a, otherSession, currentSession := newMailboxWakeSessionTestApp(t)
	a.run = &tuiRun{id: "run-1", sessionID: currentSession}
	a.isThinking = true

	a.finishMailboxWakeRun(mailboxWakeFinishedMsg{run: agentruntime.MailboxWakeRun{
		RunID: "run-1", SessionID: otherSession,
	}})
	if a.run == nil {
		t.Fatal("terminal projection from another session cleared the current run")
	}

	a.finishMailboxWakeRun(mailboxWakeFinishedMsg{run: agentruntime.MailboxWakeRun{
		RunID: "run-1", SessionID: currentSession,
	}, state: agentruntime.RunStateCompleted})
	if a.run != nil || a.isThinking {
		t.Fatal("current-session terminal projection was not applied")
	}
}

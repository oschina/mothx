package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func newBackgroundReviewApp(t *testing.T, aiEnabled bool) *App {
	t.Helper()
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.Approval.AIAutoReview = aiEnabled
	app := NewApp(nil, &provider.Model{Name: "test"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	app.width = 120
	app.run = newTUIRun()
	app.runtime = &agentruntime.SessionRuntime{}
	app.runtime.SetDecisions(app.run.decisions)
	model := &provider.Model{ID: "test", Name: "test"}
	active, err := app.runtime.BuildTransientAgent(tools.NewRegistry(t.TempDir(), nil), agentruntime.AgentBuildOptions{
		Mode: "agent", Settings: settings, Model: model, Provider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	app.agent = active
	return app
}

func approvalRequestEvent(id, toolCallID string) agent.Event {
	return agent.Event{
		Type:         agent.EventToolApprovalRequest,
		ApprovalID:   id,
		ToolCallID:   toolCallID,
		ApprovalTool: "bash",
		ApprovalArgs: map[string]any{"command": "ls"},
	}
}

func TestApprovalReviewStartsInBackgroundWithoutModal(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))

	if app.waitingForApproval || app.currentApproval.approvalID != "" || app.currentApprovalIdx != -1 {
		t.Fatal("AI review entered the manual approval modal")
	}
	if len(app.approvalQueue) != 1 || !app.approvalQueue[0].reviewing || app.approvalQueue[0].toolName != "bash" {
		t.Fatalf("approval queue = %#v, want one background review", app.approvalQueue)
	}
	if got := len(app.run.decisions.Pending()); got != 1 {
		t.Fatalf("pending decisions = %d, want the review request registered", got)
	}
	footer := stripANSI(app.renderFooter())
	if !strings.Contains(footer, app.translator.Text(i18n.MsgFooterAIReviewAlert, "bash")) {
		t.Fatalf("footer missing background review status: %q", footer)
	}
}

func TestApprovalReviewDoesNotCaptureInputKeys(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	app.input.SetValue("draft")

	app.Update(mothxui.KeyMsg{Type: mothxui.KeyRunes, Runes: []rune{'y'}})
	app.Update(specialKeyMsgForTest(mothxui.KeyEnter))

	if app.waitingForApproval || app.currentApproval.approvalID != "" {
		t.Fatal("typing or Enter opened the manual approval prompt")
	}
	if len(app.approvalQueue) != 1 || !app.approvalQueue[0].reviewing {
		t.Fatalf("approval queue = %#v, want the background review untouched", app.approvalQueue)
	}
	if got := len(app.run.decisions.Pending()); got != 1 {
		t.Fatalf("pending decisions = %d, want no keyboard resolution", got)
	}
}

func TestApprovalReviewTakeoverKeyPreservesDraft(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	app.input.SetValue("draft")

	app.Update(specialKeyMsgForTest(mothxui.KeyF2))

	if app.input.Value() != "draft" {
		t.Fatalf("draft = %q, want it preserved across F2", app.input.Value())
	}
	if !app.waitingForApproval || app.currentApproval.approvalID != "approval-1" || app.currentApproval.reviewing {
		t.Fatal("F2 takeover did not open the manual prompt")
	}
	if len(app.approvalQueue) != 0 {
		t.Fatalf("approval queue = %#v, want the taken-over review removed", app.approvalQueue)
	}
	if pending := app.run.decisions.Pending(); len(pending) != 1 || pending[0].ID != "approval-1" {
		t.Fatalf("pending decisions = %#v, want the manual decision still pending", pending)
	}
}

func TestApprovalTakeoverIgnoresBracketedPaste(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	msgs, rest := mothxui.ParseInput([]byte("\x1bOQ\x1b[200~y\r\x1b[201~\x1b[200~n\x1b[201~"))
	if len(rest) != 0 || len(msgs) != 3 {
		t.Fatal("expected F2 and two bracketed pastes")
	}
	for _, msg := range msgs {
		app.Update(msg)
		if !app.waitingForApproval || len(app.run.decisions.Pending()) != 1 {
			t.Fatal("only an explicit decision key may resolve the approval")
		}
	}
	app.Update(keyMsgForTest("n"))
	if app.waitingForApproval || len(app.run.decisions.Pending()) != 0 {
		t.Fatal("typed n did not deny the request")
	}
}

func TestApprovalReviewTakeoverDenyPreservesDraft(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	app.input.SetValue("draft")

	app.Update(specialKeyMsgForTest(mothxui.KeyF2))
	if !app.waitingForApproval {
		t.Fatal("F2 takeover did not open the manual prompt")
	}
	app.Update(mothxui.KeyMsg{Type: mothxui.KeyRunes, Runes: []rune{'n'}})

	if app.input.Value() != "draft" {
		t.Fatalf("draft = %q, want it preserved after denying", app.input.Value())
	}
	if app.waitingForApproval || app.currentApproval.approvalID != "" {
		t.Fatal("denied approval still owns the manual prompt")
	}
	if pending := app.run.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions = %#v, want the approval resolved", pending)
	}
}

func TestApprovalReviewFooterAlertVisibleAt80Columns(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.width = 80
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	alert := app.translator.Text(i18n.MsgFooterAIReviewAlert, "bash")

	if footer := stripANSI(app.renderFooter()); !strings.Contains(footer, alert) {
		t.Fatalf("builtin footer missing the review alert at 80 columns: %q", footer)
	}

	first := stripANSI(app.approvalReviewFooterLine())
	app.spinnerIndex++
	if next := stripANSI(app.approvalReviewFooterLine()); first == next || !strings.Contains(next, alert) {
		t.Fatalf("review animation = %q then %q", first, next)
	}

	app.settings.StatusLine.Enabled = true
	app.settings.StatusLine.Type = "command"
	app.settings.StatusLine.Command = "ccstatusline"
	app.statusLineOutput = strings.Repeat("external status ", 8)
	footer := stripANSI(app.renderFooter())
	if !strings.Contains(footer, alert) {
		t.Fatalf("external footer missing the review alert at 80 columns: %q", footer)
	}
}

func TestApprovalReviewTakeoverShowsModalAndDropsLateResult(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	request := pendingApproval{approvalID: "approval-1", toolName: "bash", args: map[string]any{"command": "ls"}, reviewing: true}
	if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
		t.Fatal(err)
	}
	app.approvalQueue = []pendingApproval{request}
	app.takeOverApprovalReviewIntoManual(request)

	if !app.waitingForApproval || app.currentApproval.approvalID != request.approvalID || app.currentApproval.reviewing {
		t.Fatal("manual takeover did not show the original approval")
	}
	app.Update(approvalReviewMsg{run: app.run, request: request, result: agentruntime.ApprovalReview{Verdict: "allow", ReasonCode: "within_intent"}})
	if app.currentApproval.approvalID != request.approvalID || len(app.approvalQueue) != 0 {
		t.Fatal("late AI result changed the taken-over approval")
	}
	if pending := app.run.decisions.Pending(); len(pending) != 1 || pending[0].ID != request.approvalID {
		t.Fatalf("pending decisions = %#v, want the manual decision still pending", pending)
	}
}

func TestApprovalReviewRejectsWithoutAudit(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	resolved := ""
	if err := app.run.decisions.Bind("approval-1", func(value string) error {
		resolved = value
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	request := pendingApproval{approvalID: "approval-1", toolName: "bash"}
	app.Update(approvalReviewMsg{run: app.run, request: request, result: agentruntime.ApprovalReview{Verdict: "allow", ReasonCode: "within_intent"}})

	if resolved != "false" {
		t.Fatalf("resolution value = %q, want false for a review without audit", resolved)
	}
	if app.waitingForApproval || len(app.approvalQueue) != 0 {
		t.Fatal("review without audit fell back to the manual prompt")
	}
	if pending := app.run.decisions.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions = %#v, want the review request rejected", pending)
	}
}

func TestOutOfOrderApprovalReviewsResumeOnlyAfterLastDecision(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	if _, err := app.run.execution.Begin(context.Background(), app.run.id); err != nil {
		t.Fatal(err)
	}
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	app.handleAgentEvent(approvalRequestEvent("approval-2", "call-2"))
	if got := app.run.execution.State(); got != agentruntime.RunStateWaitingApproval {
		t.Fatalf("run state = %q, want waiting for approval", got)
	}
	if len(app.approvalQueue) != 2 || !app.approvalQueue[0].reviewing || !app.approvalQueue[1].reviewing {
		t.Fatalf("approval queue = %#v, want two background reviews", app.approvalQueue)
	}

	app.Update(approvalReviewMsg{run: app.run, request: app.approvalQueue[1], result: agentruntime.ApprovalReview{Verdict: "deny", ReasonCode: "outside_intent"}})
	if got := app.run.execution.State(); got != agentruntime.RunStateWaitingApproval {
		t.Fatalf("run state = %q, want still waiting after the first out-of-order result", got)
	}
	if len(app.approvalQueue) != 1 || app.approvalQueue[0].approvalID != "approval-1" || app.waitingForApproval {
		t.Fatalf("approval queue = %#v, want only the first review pending", app.approvalQueue)
	}

	app.Update(approvalReviewMsg{run: app.run, request: app.approvalQueue[0], result: agentruntime.ApprovalReview{Verdict: "deny", ReasonCode: "outside_intent"}})
	if got := app.run.execution.State(); got != agentruntime.RunStateRunning {
		t.Fatalf("run state = %q, want resumed after the last review", got)
	}
	if len(app.approvalQueue) != 0 || app.waitingForApproval {
		t.Fatalf("approval queue = %#v, want every review resolved", app.approvalQueue)
	}
}

func TestApproveQueuedAllowedBashSkipsReviewing(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	app.allow = &config.AllowConfig{BashCommands: []string{"ls"}}
	reviewing := pendingApproval{approvalID: "approval-1", toolName: "bash", args: map[string]any{"command": "ls"}, reviewing: true}
	queued := pendingApproval{approvalID: "approval-2", toolName: "bash", args: map[string]any{"command": "ls"}}
	for _, request := range []pendingApproval{reviewing, queued} {
		if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
			t.Fatal(err)
		}
	}
	app.approvalQueue = []pendingApproval{reviewing, queued}

	if approved := app.approveQueuedAllowedBashApprovals(); approved != 1 {
		t.Fatalf("approved = %d, want only the non-reviewing request", approved)
	}
	if len(app.approvalQueue) != 1 || app.approvalQueue[0].approvalID != reviewing.approvalID || !app.approvalQueue[0].reviewing {
		t.Fatalf("approval queue = %#v, want the reviewing request left untouched", app.approvalQueue)
	}
	pending := app.run.decisions.Pending()
	if len(pending) != 1 || pending[0].ID != reviewing.approvalID {
		t.Fatalf("pending decisions = %#v, want only the reviewing request pending", pending)
	}
}

func TestRememberedBashRuleLeavesOneTimeApprovalsPending(test *testing.T) {
	app := newBackgroundReviewApp(test, false)
	app.allow = &config.AllowConfig{BashPrefixes: []string{"cat "}}
	for _, request := range []pendingApproval{
		{approvalID: "ssh", toolName: "bash", args: map[string]any{"command": "cat file", "sshTarget": "build", "workDir": "/srv/app"}},
		{approvalID: "pipe", toolName: "bash", args: map[string]any{"command": "cat file", "stdin": true}},
		{approvalID: "pty", toolName: "bash", args: map[string]any{"command": "cat file", "stdin": true, "pty": true}},
		{approvalID: "compound", toolName: "bash", args: map[string]any{"command": "cat file && npm publish", "approvalOnce": true}},
		{approvalID: "ordinary", toolName: "bash", args: map[string]any{"command": "cat file"}},
	} {
		if err := app.run.registerDecision(request.approvalID, agentruntime.DecisionApproval); err != nil {
			test.Fatal(err)
		}
		app.approvalQueue = append(app.approvalQueue, request)
	}
	if approved := app.approveQueuedAllowedBashApprovals(); approved != 1 || len(app.approvalQueue) != 4 || len(app.run.decisions.Pending()) != 4 {
		test.Fatalf("approved %d, queued %d, pending %d", approved, len(app.approvalQueue), len(app.run.decisions.Pending()))
	}
	for _, request := range app.approvalQueue {
		app.currentApproval = request
		if request.approvalID == "ordinary" || len(app.approvalOptions()) != 2 {
			test.Fatalf("unexpected remaining request or options: %s", request.approvalID)
		}
	}
}

func TestResumeWaitsForApprovalAndQuestionDecisions(t *testing.T) {
	app := newBackgroundReviewApp(t, true)
	if _, err := app.run.execution.Begin(context.Background(), app.run.id); err != nil {
		t.Fatal(err)
	}
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))
	if err := app.run.registerDecision("question-1", agentruntime.DecisionQuestion); err != nil {
		t.Fatal(err)
	}
	if len(app.approvalQueue) != 1 || !app.approvalQueue[0].reviewing {
		t.Fatalf("approval queue = %#v, want one background review", app.approvalQueue)
	}

	app.Update(approvalReviewMsg{run: app.run, request: app.approvalQueue[0], result: agentruntime.ApprovalReview{Verdict: "deny", ReasonCode: "outside_intent"}})
	if got := app.run.execution.State(); got != agentruntime.RunStateWaitingApproval {
		t.Fatalf("run state = %q, want still waiting for the question decision", got)
	}

	if err := app.run.resolveDecision("question-1", agentruntime.DecisionQuestion, "answer"); err != nil {
		t.Fatal(err)
	}
	app.resumeRunAfterDecision()
	if got := app.run.execution.State(); got != agentruntime.RunStateRunning {
		t.Fatalf("run state = %q, want resumed after the last decision", got)
	}
}

func TestApprovalReviewDisabledUsesManualPrompt(t *testing.T) {
	app := newBackgroundReviewApp(t, false)
	app.handleAgentEvent(approvalRequestEvent("approval-1", "call-1"))

	if !app.waitingForApproval || app.currentApproval.approvalID != "approval-1" || app.currentApproval.reviewing {
		t.Fatal("disabled AI review did not use the manual approval prompt")
	}
	if len(app.approvalQueue) != 0 {
		t.Fatalf("approval queue = %#v, want no background review", app.approvalQueue)
	}
}

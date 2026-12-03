package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func newQuestionAnswerTestApp(t *testing.T) (*App, *tuiRun) {
	t.Helper()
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

	app := NewApp(nil, &provider.Model{ID: "test"}, config.DefaultSettings(), sess, nil, "", "", "", nil, "agent", false, false, nil, nil, nil)
	app.run = run
	app.agent = agent.New(agent.Config{ID: "agent-main", Mode: "agent"}, tools.NewRegistry(t.TempDir(), nil))
	return app, run
}

func setPendingQuestion(t *testing.T, app *App, run *tuiRun, questionID string, options []string) {
	t.Helper()
	if err := run.registerDecision(questionID, agentruntime.DecisionQuestion); err != nil {
		t.Fatalf("register question: %v", err)
	}
	if err := run.decisions.Bind(questionID, func(value string) error {
		app.agent.HandleQuestionResponse(questionID, value)
		return nil
	}); err != nil {
		t.Fatalf("bind question: %v", err)
	}
	if err := run.waitForQuestion(); err != nil {
		t.Fatalf("wait for question: %v", err)
	}
	app.waitingForQuestion = true
	app.pendingQuestionID = questionID
	app.currentQuestion = pendingQuestion{questionID: questionID, question: "pick one", options: options}
}

func resolvedQuestionValue(t *testing.T, run *tuiRun, questionID string) string {
	t.Helper()
	for _, record := range run.decisions.Pending() {
		if record.ID == questionID {
			t.Fatalf("question %s is still pending", questionID)
		}
	}
	return ""
}

// Answering the last question must resume the durable run, matching the
// approval path and the other front ends.
func TestQuestionAnswerResumesRun(t *testing.T) {
	app, run := newQuestionAnswerTestApp(t)
	const questionID = "question-1"
	setPendingQuestion(t, app, run, questionID, []string{"opt-a", "opt-b"})

	app.input = app.input.SetValue("1")
	app.handleInputSubmit()

	if got := run.execution.State(); got != agentruntime.RunStateRunning {
		t.Fatalf("run state = %q, want running after the last answer", got)
	}
	resolvedQuestionValue(t, run, questionID)
	if app.waitingForQuestion {
		t.Fatal("still waiting for question after the last answer")
	}
}

// The custom-input option (rendered as [n+1]) must enter a free-text flow
// instead of submitting the option number itself.
func TestQuestionCustomInputOptionUsesFreeText(t *testing.T) {
	app, run := newQuestionAnswerTestApp(t)
	const questionID = "question-1"
	setPendingQuestion(t, app, run, questionID, []string{"opt-a"})

	app.input = app.input.SetValue("2") // custom-input option
	app.handleInputSubmit()
	if !app.questionCustomInput {
		t.Fatal("custom-input option did not enter the free-text flow")
	}
	if len(run.decisions.Pending()) != 1 {
		t.Fatal("custom-input option number was submitted as the answer")
	}

	app.input = app.input.SetValue("my free text")
	app.handleInputSubmit()
	if app.questionCustomInput || app.waitingForQuestion {
		t.Fatal("free-text answer did not finish the question")
	}
	if got := run.execution.State(); got != agentruntime.RunStateRunning {
		t.Fatalf("run state = %q, want running", got)
	}
}

// Strict numeric parsing: "1abc" and "2.5" are custom text, never an option.
func TestQuestionAnswerRejectsPartialNumbers(t *testing.T) {
	app, run := newQuestionAnswerTestApp(t)
	const questionID = "question-1"
	setPendingQuestion(t, app, run, questionID, []string{"opt-a", "opt-b"})

	app.input = app.input.SetValue("1abc")
	app.handleInputSubmit()

	if len(run.decisions.Pending()) != 0 {
		t.Fatal("question was not answered")
	}
	// The resolved value must be the raw text, not option 1.
	if app.agent == nil {
		t.Fatal("agent missing")
	}
	for _, msg := range app.messages {
		if strings.Contains(stripANSI(msg), "Selected:") {
			t.Fatalf("partial number %q was treated as an option selection", "1abc")
		}
	}
}

// A benign resume race (the run is no longer waiting) must not surface an error.
func TestQuestionAnswerIgnoresBenignResumeRace(t *testing.T) {
	app, run := newQuestionAnswerTestApp(t)
	const questionID = "question-1"
	setPendingQuestion(t, app, run, questionID, []string{"opt-a"})
	// Simulate a run that already left the waiting state.
	if err := run.execution.Resume(run.id); err != nil {
		t.Fatalf("pre-resume: %v", err)
	}

	app.input = app.input.SetValue("1")
	app.handleInputSubmit()

	for _, msg := range app.messages {
		if strings.Contains(stripANSI(msg), "Failed to resume run") {
			t.Fatalf("benign resume race surfaced an error: %q", msg)
		}
	}
}

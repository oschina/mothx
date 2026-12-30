package tui

import (
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func TestSystemInitDoesNotUpgradePlan(t *testing.T) {
	app := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "plan", false, nil, nil, nil)
	if cmd := app.handleSystemInitCommand("/systeminit"); cmd != nil || app.mode != "plan" {
		t.Fatalf("systeminit dispatched or changed mode to %q", app.mode)
	}
	if !strings.Contains(strings.Join(app.messages, "\n"), app.translator.Text(i18n.MsgSystemInitReadOnly)) {
		t.Fatal("missing read-only explanation")
	}
}

func TestIsCommandInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"single line command", "/clear", true},
		{"leading spaces", "  /clear", true},
		{"trailing newline from paste", "/clear\n", true},
		{"trailing crlf from paste", "/clear\r\n", true},
		{"multi line paste", "/clear\nhello", false},
		{"multi line with leading blank", "\n/clear\nhello", false},
		{"command with args", "/mode plan", true},
		{"plain text", "hello", false},
		{"empty", "", false},
		{"slash only", "/", true},
		{"path only", "/tmp/file", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isCommandInput(tt.input); got != tt.want {
				t.Fatalf("isCommandInput(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// Multi-line pasted text that starts with a command name must be queued as
// prompt text, never executed as a command.
func TestProcessInputMultiLineCommandPasteIsQueuedAsPrompt(t *testing.T) {
	a := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	// The busy branch stages prompts locally for headless fixtures; use it to
	// observe whether command-looking multi-line input reaches the prompt path.
	a.run = &tuiRun{}
	input := "/quit\nhello"
	a.processInput(input)
	if len(a.queuedPrompts) != 1 || a.queuedPrompts[0].text != input {
		t.Fatalf("queued prompts = %#v, want the multi-line text to be queued as prompt", a.queuedPrompts)
	}
}

func TestProcessInputSingleLineCommandStillRuns(t *testing.T) {
	for _, input := range []string{"/clear", "/clear\n"} {
		a := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
		a.processInput(input)
		if len(a.messages) == 0 || !strings.Contains(stripANSI(a.messages[len(a.messages)-1]), a.translator.Text(i18n.MsgConversationCleared)) {
			t.Fatalf("input %q did not execute /clear, messages = %#v", input, a.messages)
		}
	}
}

// /clear is view-only: it must not cancel runs, discard the agent, reset usage,
// clear active skills, or destroy pending input resources.
func TestClearCommandPreservesRuntimeAndInputState(t *testing.T) {
	a := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	a.agent = agent.New(agent.Config{ID: "agent-main", Mode: "agent"}, tools.NewRegistry(t.TempDir(), nil))
	agentBefore := a.agent
	a.totalInputTokens = 42
	a.totalCacheRead = 7
	a.totalCacheWrite = 9
	a.contextUsage = &ctxpkg.ContextUsage{}
	a.activeSkills = map[string]bool{"skill-x": true}
	a.pastes = map[int]string{1: "pasted content"}
	a.pasteCounter = 1
	a.pendingInputResources = []agentruntime.PreparedInput{{ResourceID: "resource-1"}}
	runBefore := &tuiRun{}
	a.run = runBefore

	a.handleCommand("/clear")

	if a.agent != agentBefore {
		t.Fatal("/clear discarded the agent")
	}
	if a.run != runBefore {
		t.Fatal("/clear changed the active run")
	}
	if a.totalInputTokens != 42 || a.totalCacheRead != 7 || a.totalCacheWrite != 9 {
		t.Fatalf("usage counters were reset: %d/%d/%d", a.totalInputTokens, a.totalCacheRead, a.totalCacheWrite)
	}
	if a.contextUsage == nil {
		t.Fatal("context usage was cleared")
	}
	if !a.activeSkills["skill-x"] {
		t.Fatal("active skills were cleared")
	}
	if a.pastes[1] != "pasted content" || a.pasteCounter != 1 {
		t.Fatal("paste state was cleared")
	}
	if len(a.pendingInputResources) != 1 || a.pendingInputResources[0].ResourceID != "resource-1" {
		t.Fatal("pending input resources were discarded")
	}
	if len(a.messages) == 0 || !strings.Contains(stripANSI(a.messages[len(a.messages)-1]), a.translator.Text(i18n.MsgConversationCleared)) {
		t.Fatal("/clear did not report the view reset")
	}
}

// finishApproval must not cancel queued input as a side effect of answering a
// tool approval.
func TestFinishApprovalKeepsQueuedInput(t *testing.T) {
	a := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	a.queuedPrompts = []queuedPrompt{{text: "follow-up"}}
	a.inputQueue = append(a.inputQueue, InputEvent{})
	a.currentApproval = pendingApproval{approvalID: "approval-1", toolName: "bash"}
	a.pendingApprovalID = "approval-1"

	a.finishApproval(false, "rejected", false)

	if len(a.queuedPrompts) != 1 || a.queuedPrompts[0].text != "follow-up" {
		t.Fatalf("queued prompts = %#v, want the follow-up to remain", a.queuedPrompts)
	}
	if len(a.inputQueue) != 1 {
		t.Fatalf("input queue was cleared as an approval side effect: %#v", a.inputQueue)
	}
}

// Up/Down inside a long wrapped line must move visual lines, not enter history;
// only the first visual line falls back to history navigation.
func TestInputUpOnWrappedLineMovesVisualLinesBeforeHistory(t *testing.T) {
	a := NewApp(nil, &provider.Model{Name: "test"}, config.DefaultSettings(), nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	a.recordInputHistory("previous")
	w := a.input.VisualWidth()
	original := strings.Repeat("x", 2*w+5) // wraps into three visual lines
	a.input = a.input.SetValue(original)

	for i := 0; i < 2; i++ {
		a.Update(mothxui.KeyMsg{Type: mothxui.KeyUp})
		if a.inputHistoryBrowsing {
			t.Fatalf("up %d entered history while visual lines remain", i+1)
		}
		if got := a.input.Value(); got != original {
			t.Fatalf("up %d replaced the draft: %q", i+1, got)
		}
	}
	a.Update(mothxui.KeyMsg{Type: mothxui.KeyUp})
	if !a.inputHistoryBrowsing || a.input.Value() != "previous" {
		t.Fatalf("first visual line up did not enter history: browsing=%v value=%q", a.inputHistoryBrowsing, a.input.Value())
	}
}

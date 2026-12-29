package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func startRunningTool(a *App, id, name string, args map[string]any) {
	a.handleAgentEvent(agent.Event{
		Type:       agent.EventToolExecutionStart,
		ToolCallID: id,
		ToolName:   name,
		ToolArgs:   args,
	})
}

func finishTool(a *App, id, name, result string) {
	a.handleAgentEvent(agent.Event{
		Type:       agent.EventToolResult,
		ToolCallID: id,
		ToolName:   name,
		ToolResult: result,
	})
}

// Parallel running tool calls collapse into one tree group with a count title.
func TestParallelRunningToolsRenderAsTreeGroup(t *testing.T) {
	a := newInterruptTestApp(t)
	startRunningTool(a, "tool-1", "bash", map[string]any{"command": "sleep 100"})
	startRunningTool(a, "tool-2", "read", map[string]any{"path": "/tmp/file.go"})
	startRunningTool(a, "tool-3", "grep", map[string]any{"pattern": "needle"})

	live := stripANSI(a.renderLiveTranscriptContent())
	if !strings.Contains(live, "Running: 3 tools") {
		t.Fatalf("group title missing count: %q", live)
	}
	if !strings.Contains(live, "├─ ") || !strings.Contains(live, "└─ ") {
		t.Fatalf("tree branches missing: %q", live)
	}
	if got := strings.Count(live, "🔧"); got != 4 {
		t.Fatalf("tool rows = %d, want title + 3 branches: %q", got, live)
	}
}

// A single running tool keeps its standalone row instead of a one-item group.
func TestSingleRunningToolIsNotGrouped(t *testing.T) {
	a := newInterruptTestApp(t)
	startRunningTool(a, "tool-1", "bash", map[string]any{"command": "sleep 100"})

	live := stripANSI(a.renderLiveTranscriptContent())
	if strings.Contains(live, "Running:") || strings.ContainsAny(live, "├└") {
		t.Fatalf("single running tool was grouped: %q", live)
	}
	if !strings.Contains(live, "sleep 100 (running)") {
		t.Fatalf("single running tool row missing: %q", live)
	}
}

// A partially finished batch stays a single tree group in the viewport until
// the last call terminalizes; it must not split into independent rows.
func TestPartiallyFinishedGroupStaysGrouped(t *testing.T) {
	a := newInterruptTestApp(t)
	startRunningTool(a, "tool-1", "bash", map[string]any{"command": "sleep 100"})
	startRunningTool(a, "tool-2", "bash", map[string]any{"command": "sleep 200"})

	finishTool(a, "tool-1", "bash", "first done")

	live := stripANSI(a.renderLiveTranscriptContent())
	if !strings.Contains(live, "Running: 2 tools") {
		t.Fatalf("group title lost while a sibling still runs: %q", live)
	}
	if !strings.Contains(live, "sleep 100 (succeeded)") {
		t.Fatalf("completed child missing from the group: %q", live)
	}
	if !strings.Contains(live, "sleep 200 (running)") {
		t.Fatalf("running child missing from the group: %q", live)
	}
	if printed := queuedPrints(a); strings.TrimSpace(printed) != "" {
		t.Fatalf("partially finished group was committed early: %q", printed)
	}
}

// Once every call terminalizes the batch is committed to scrollback as one tree
// block that keeps its shape, instead of separate per-call rows.
func TestFinishedGroupCommitsAsTreeBlock(t *testing.T) {
	a := newInterruptTestApp(t)
	startRunningTool(a, "tool-1", "bash", map[string]any{"command": "sleep 100"})
	startRunningTool(a, "tool-2", "read", map[string]any{"path": "/tmp/file.go"})
	startRunningTool(a, "tool-3", "grep", map[string]any{"pattern": "needle"})

	finishTool(a, "tool-1", "bash", "first")
	finishTool(a, "tool-2", "read", "second")
	finishTool(a, "tool-3", "grep", "third")

	printed := queuedPrints(a)
	if got := strings.Count(printed, "Done: 3 tools"); got != 1 {
		t.Fatalf("done title occurrences = %d, want 1: %q", got, printed)
	}
	if !strings.Contains(printed, "├─ ") || !strings.Contains(printed, "└─ ") {
		t.Fatalf("committed block lost its tree shape: %q", printed)
	}
	if strings.Contains(printed, "Running:") {
		t.Fatalf("committed block kept the running title: %q", printed)
	}
	// The three calls commit together, so exactly one scrollback entry exists.
	if got := strings.Count(printed, "🔧"); got != 3 {
		t.Fatalf("committed tool rows = %d, want 3 branches: %q", got, printed)
	}
	if live := stripANSI(a.renderLiveTranscriptContent()); strings.Contains(live, "🔧") {
		t.Fatalf("committed group lingered in the live viewport: %q", live)
	}
}

// An interrupted batch still commits as one tree block rather than as separate
// canceled rows.
func TestInterruptedGroupCommitsAsTreeBlock(t *testing.T) {
	a := newInterruptTestApp(t)
	a.isThinking = true
	startRunningTool(a, "tool-1", "bash", map[string]any{"command": "sleep 100"})
	startRunningTool(a, "tool-2", "read", map[string]any{"path": "/tmp/file.go"})

	a.Update(teaSpecialKeyMsgForTest(tea.KeyEsc))

	printed := queuedPrints(a)
	if got := strings.Count(printed, "Done: 2 tools"); got != 1 {
		t.Fatalf("done title occurrences = %d, want 1: %q", got, printed)
	}
	if !strings.Contains(printed, "canceled") {
		t.Fatalf("interrupted group missing canceled children: %q", printed)
	}
	if live := stripANSI(a.renderLiveTranscriptContent()); strings.Contains(live, "🔧") {
		t.Fatalf("interrupted group lingered in the live viewport: %q", live)
	}
}

func TestParallelBashCommandTrees(t *testing.T) {
	app := newInterruptTestApp(t)
	app.compactMode = true
	startRunningTool(app, "first", "bash", map[string]any{"command": `go test ./... && git commit -m "fix" && git push`})
	startRunningTool(app, "second", "bash", map[string]any{"command": "go vet ./..."})
	startRunningTool(app, "last", "bash", map[string]any{"command": "git status && git diff"})
	check := func(view string) {
		t.Helper()
		view = stripANSI(view)
		for _, row := range []string{"├─ 🔧 [bash] (", "│    ├─ go test ./... &&", `│    ├─ git commit -m "fix" &&`, "│    └─ git push", "├─ 🔧 [bash] go vet ./...", "└─ 🔧 [bash] (", "     ├─ git status &&", "     └─ git diff"} {
			if strings.Count(view, row) != 1 {
				t.Fatalf("missing or repeated %q in %q", row, view)
			}
		}
		if strings.Contains(view, "│    └─ git diff") {
			t.Fatalf("rail after last call: %q", view)
		}
	}
	check(app.renderLiveTranscriptContent())
	finishTool(app, "first", "bash", "done")
	check(app.renderLiveTranscriptContent())
	finishTool(app, "second", "bash", "done")
	finishTool(app, "last", "bash", "done")
	check(queuedPrints(app))
}

func TestParallelShellDenialStaysOnItsOwnBranch(t *testing.T) {
	app := newInterruptTestApp(t)
	args := map[string]any{"command": "npm test && npm publish"}
	startRunningTool(app, "first", "bash", args)
	startRunningTool(app, "second", "bash", args)
	app.handleAgentEvent(agent.Event{Type: agent.EventToolExecutionEnd, ToolCallID: "second", ToolName: "bash",
		ExecutionBlock: &agent.ExecutionBlock{Reason: "authorization_missing", OperationID: "op-2"}, ToolResult: "[execution_block]"})
	finishTool(app, "first", "bash", "done")
	text := stripANSI(queuedPrints(app))
	reason := app.translator.Text(i18n.MsgShellAuth)
	if strings.Count(text, reason) != 1 || strings.Count(text, app.translator.Text(i18n.MsgShellNotExecuted)) != 1 || strings.LastIndex(text, "npm publish") > strings.Index(text, reason) || strings.Contains(text, "[execution_block]") {
		t.Fatal(text)
	}
}

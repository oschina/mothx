package tui

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
)

const jobPageHeader = "[jobId]\n7\n[cursor]\n0\n[more]\nfalse\nJob ID:    7\nCommand:   go test\nmake lint\nPID:       42\nStarted:   2026-01-01 00:00:00\nElapsed:   32s\nStatus:    "

func TestJobsShowsBashContextDuringAndAfterPoll(t *testing.T) {
	for _, compact := range []bool{true, false} {
		app := newInterruptTestApp(t)
		app.compactMode = compact
		app.handleAgentEvent(agent.Event{Type: agent.EventToolExecutionEnd, ToolName: "bash", ToolCallID: "launch", ToolArgs: map[string]any{"description": "检查改动\n并验证", "command": "go test\nmake lint"}, ToolResult: "[runtime]\nbash\n[command]\ngo test\nmake lint\n[jobId]\n7\nUse 'jobs' tool to check status or 'kill' to stop."})
		app.handleAgentEvent(agent.Event{Type: agent.EventToolExecutionStart, ToolName: "jobs", ToolCallID: "check", ToolArgs: map[string]any{"jobId": float64(7)}})
		check := func(status string) {
			t.Helper()
			got := stripANSI(app.renderMessageAt(app.toolResults[1].msgIndex))
			if first, rest, ok := strings.Cut(got, "\n"); ok {
				got = strings.TrimRight(first, " ") + "\n" + rest
			}
			separator := "\n  "
			if compact {
				separator = " → "
			}
			want := "🔧 [jobs] 检查改动 并验证" + separator + "go test; make lint (#7, " + status + ")"
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		}
		check("checking")
		app.handleAgentEvent(agent.Event{Type: agent.EventToolExecutionEnd, ToolName: "jobs", ToolCallID: "check", ToolResult: jobPageHeader + "running\nSTDOUT:\nStatus:    finished (success)\n"})
		check("running, 32s")
		if expanded := app.renderExpandedToolResultAt(1); !strings.Contains(expanded, "STDOUT:") || !strings.Contains(expanded, "检查改动 并验证") {
			t.Fatalf("expanded job: %q", expanded)
		}
	}
}

func TestJobsWithoutLaunch(t *testing.T) {
	app := newInterruptTestApp(t)
	for status, want := range map[string]string{"finished (success)": "exit 0", "finished (exit code 2)": "exit 2", "exit unconfirmed; output may be incomplete.": "exit unconfirmed"} {
		result := toolResult{toolName: "jobs", status: toolResultStatusCompleted, fullContent: jobPageHeader + status + "\n"}
		got := stripANSI(app.renderToolResult(result))
		if !strings.Contains(got, "go test; make lint (#7, "+want+", 32s)") {
			t.Errorf("%s: %q", status, got)
		}
	}
}

func TestJobsOperations(t *testing.T) {
	app := newInterruptTestApp(t)
	for _, tc := range []struct {
		result toolResult
		want   string
	}{
		{toolResult{status: toolResultStatusRunning}, "List background jobs"},
		{toolResult{status: toolResultStatusRunning, toolArgs: map[string]any{"cleanup": true}}, "Clean up finished jobs"},
		{toolResult{status: toolResultStatusCompleted, toolArgs: map[string]any{"jobId": 7}, toolError: "job 7 not found"}, "#7, query failed"},
		{toolResult{status: toolResultStatusInterrupted, toolArgs: map[string]any{"jobId": 7}}, "#7, query canceled"},
	} {
		tc.result.toolName = "jobs"
		if got := stripANSI(app.renderToolResult(tc.result)); !strings.Contains(got, tc.want) {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

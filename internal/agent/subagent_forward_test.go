package agent

import (
	"context"
	"testing"

	agentpkg "github.com/oschina/mothx/agent"
)

func TestForwardChildToolCallSignature(t *testing.T) {
	for _, outer := range []string{"", "outer"} {
		call := &agentpkg.ToolCallBlock{ID: "inner", Name: "read", Kind: "function", Input: "input", Arguments: []byte(`{"x":1}`), InvalidArguments: "invalid", ThoughtSignature: "signature"}
		ch := make(chan Event, 1)
		ForwardChildAgentEvent(context.Background(), ch, "child", agentpkg.Event{Type: agentpkg.EventToolCall, ToolCallID: outer, ToolCall: call})
		ev := <-ch
		wantID := outer
		if wantID == "" {
			wantID = call.ID
		}
		call.Arguments[0] = 'X'
		got := ev.ToolCall
		if ev.ToolCallID != wantID || ev.ToolName != call.Name || got == nil || got.ID != call.ID || got.Name != call.Name || got.Kind != call.Kind || got.Input != call.Input || string(got.Arguments) != `{"x":1}` || got.InvalidArguments != call.InvalidArguments || got.ThoughtSignature != call.ThoughtSignature {
			t.Fatalf("forwarded call = %+v, id = %q", got, ev.ToolCallID)
		}
	}
}

func TestForwardChildAgentEventPreservesPlanAndUsage(t *testing.T) {
	ch := make(chan Event, 2)
	ok := ForwardChildAgentEvent(context.Background(), ch, "child", agentpkg.Event{
		Type:         agentpkg.EventPlanUpdate,
		Plan:         &agentpkg.TaskPlan{Title: "work", Steps: []agentpkg.PlanStep{{Title: "one", Status: "in_progress"}}},
		Usage:        &agentpkg.Usage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15},
		ContextUsage: &agentpkg.ContextUsage{TotalTokens: 100, ContextWindow: 1000},
	})
	if !ok {
		t.Fatal("plan event was not forwarded")
	}
	event := <-ch
	if event.Plan == nil || event.Plan.Steps[0].Title != "one" || event.Plan.Title != "work" {
		t.Fatalf("forwarded plan = %#v", event.Plan)
	}
	if event.Usage == nil || event.Usage.Input != 10 || event.Usage.Output != 5 {
		t.Fatalf("forwarded usage = %#v", event.Usage)
	}
	if event.ContextUsage == nil || event.ContextUsage.ContextWindow != 1000 {
		t.Fatalf("forwarded context usage = %#v", event.ContextUsage)
	}
}

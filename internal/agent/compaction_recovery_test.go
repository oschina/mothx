package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestCompactionRequiresSuccessfulStreamTerminal(t *testing.T) {
	for _, reason := range []string{"content_filter", "incomplete", "length", "unknown", "no terminal"} {
		t.Run(reason, func(t *testing.T) {
			store := session.New(t.TempDir(), t.TempDir())
			if err := store.Init(); err != nil {
				t.Fatal(err)
			}
			if _, err := store.AppendMessage(provider.NewUserMessage("original")); err != nil {
				t.Fatal(err)
			}
			model := &provider.Model{ID: "test", ContextWindow: 8192}
			events := []provider.StreamEvent{checkpointSubmission("partial")}
			if reason != "no terminal" {
				events = append(events, provider.StreamEvent{Type: provider.StreamDone, StopReason: reason})
			}
			mock := provider.NewMockProvider("test", []*provider.Model{model}, events)
			runner := New(Config{Provider: mock, Model: model, Session: store}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
			replay := store.GetReplayState()
			runner.LoadHistoryState(replay.Messages, replay.EntryIDs)
			err := runner.CompactForced(context.Background(), nil)
			if err == nil || errors.Is(err, ctxpkg.ErrMissingCheckpoint) || errors.Is(err, ctxpkg.ErrReadingBudget) || mock.GetCallCount() != 1 {
				t.Fatalf("incomplete response: err=%v requests=%d", err, mock.GetCallCount())
			}
			reopened, err := session.Open(store.GetFile())
			if err != nil {
				t.Fatal(err)
			}
			history := reopened.GetReplayState().Messages
			if _, ok := reopened.GetLatestCompaction(); ok || len(history) != 1 || history[0].Content != "original" {
				t.Fatal("incomplete submission replaced the durable transcript")
			}
		})
	}
}

func TestCompactionDuringReadOnlyPlanning(t *testing.T) {
	p := newOverflowThenRecoverProvider(nil)
	p.models[0].ContextWindow = 8192
	registry := tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	registry.Register(fixedBashTool{})
	runner := NewWithLoopConfig(AgentLoopConfig{
		Config: Config{Provider: p, Model: p.models[0], Mode: "agent", MaxTokens: 512, CompactionSettings: ctxpkg.DefaultCompactionSettings()},
		PlanningRequest: func([]provider.Message, Config, sandbox.Sandbox, bool) PlanningTurn {
			return PlanningTurn{ReadOnly: true}
		},
	}, registry)
	runner.LoadHistoryMessages([]provider.Message{
		provider.NewUserMessage(strings.Repeat(" previous", 5600)),
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "old"}}),
	})
	var compacted bool
	for ev := range runner.Run(context.Background(), "/plan review") {
		if ev.Error != nil {
			t.Fatal(ev.Error)
		}
		if ev.Type == EventCompactionEnd {
			compacted = true
		}
	}
	if !compacted || len(p.calls) != 2 || len(p.calls[0].Tools) != 1 || p.calls[0].Tools[0].Name != checkpointToolName || len(p.calls[1].Tools) != 0 {
		t.Fatalf("unexpected planning or private tool surface, compacted=%v calls=%d", compacted, len(p.calls))
	}
}

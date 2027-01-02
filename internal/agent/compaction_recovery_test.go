package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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

func TestCompactionPermanentRequestFailure(t *testing.T) {
	disableStreamRecoveryBackoff(t)
	const rejection = "API error 400: tool_choice: this tool cannot be forced"
	p := newOverflowThenRecoverProvider(map[int]string{1: rejection})
	runner := New(Config{Provider: p, Model: p.models[0]}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	runner.LoadHistoryMessages([]provider.Message{provider.NewUserMessage("older context")})
	err := runner.CompactForced(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), rejection) || len(p.calls) != 1 {
		t.Fatalf("permanent request error=%v calls=%d", err, len(p.calls))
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

func TestCompactionAdaptiveStreamContinuation(t *testing.T) {
	disableStreamRecoveryBackoff(t)
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	const fragment = "partial checkpoint fragment"
	recorder := &summaryRecorder{
		MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
		responses: [][]provider.StreamEvent{
			{{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "page", Name: "context_read", Arguments: json.RawMessage(`{"start":1}`)}}},
			{{Type: provider.StreamTextDelta, TextDelta: fragment}, {Type: provider.StreamError, Error: io.ErrUnexpectedEOF}},
			{checkpointSubmission("done")},
		},
	}
	runner := New(Config{Provider: recorder, Model: model}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	messages := []provider.Message{provider.NewUserMessage("old"), provider.NewSystemInjectedUserMessage("summarize")}
	events := make(chan Event, 16)
	ctx := contextWithEventSink(context.Background(), newEventSink(events))
	summary, err := runner.runCheckpoint(ctx, messages, 512, true)
	if err != nil || summary != "done" || len(recorder.calls) != 3 {
		t.Fatalf("summary=%q err=%v calls=%d", summary, err, len(recorder.calls))
	}
	before, retry := recorder.calls[1].Messages, recorder.calls[2].Messages
	if len(retry) != len(before)+2 || retry[2].Content != before[2].Content || retry[3].Role != "assistant" ||
		messageTextForTest(retry[3]) != fragment || !retry[4].SystemInjected || retry[4].Content != buildStreamRecoveryMessage(fragment) {
		t.Fatal("retry lost the reading page, remaining turn budget or continuation")
	}
	if len(events) != 1 {
		t.Fatalf("parent received %d events, want just the retry", len(events))
	}
	if ev := <-events; ev.Type != EventRetry || ev.RetryReason != "stream_interrupted" || !ev.RetryContinue {
		t.Fatal("expected a continuation retry event")
	}
}

func TestCompactionPagesPreviousCheckpoint(t *testing.T) {
	for _, forced := range []bool{false, true} {
		p := newOverflowThenRecoverProvider(nil)
		p.models[0].ContextWindow = 4096
		settings := ctxpkg.DefaultCompactionSettings()
		settings.KeepRecentTokens = 1
		runner := New(Config{Provider: p, Model: p.models[0], CompactionSettings: settings}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
		runner.checkpointSummary = strings.Repeat(" earlier", 3700) + " end of checkpoint"
		runner.LoadHistoryMessages([]provider.Message{
			provider.NewSystemInjectedUserMessage(runner.checkpointSummary), provider.NewUserMessage("another turn"), provider.NewUserMessage("keep"),
		})
		var err error
		if forced {
			err = runner.CompactForced(context.Background(), nil)
		} else {
			err = runner.compact(context.Background(), nil, false, runner.autoCompactionPlan(true))
		}
		if err != nil || len(p.calls) < 2 || !strings.Contains(p.calls[len(p.calls)-1].Messages[1].Content, "end of checkpoint") {
			t.Fatalf("forced=%v calls=%d err=%v, expected to read previous checkpoint through the last page", forced, len(p.calls), err)
		}
	}
}

func TestCompactionPagesByteLimitedUserMessage(t *testing.T) {
	p := newOverflowThenRecoverProvider(nil)
	p.models[0].ContextWindow = 8192
	runner := New(Config{Provider: p, Model: p.models[0]}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	const tail = "末尾的补充要求"
	body := strings.Repeat(".", 320000) + strings.Repeat(" value", 8500) + tail
	runner.LoadHistoryMessages([]provider.Message{provider.NewUserMessage(body)})
	if err := runner.CompactForced(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(p.calls) < 2 || len(p.calls) > 100 || !strings.Contains(p.calls[len(p.calls)-1].Messages[1].Content, tail) {
		t.Fatalf("expected full user message within the reading budget, calls=%d", len(p.calls))
	}
}

type checkpointResponsesProvider struct {
	*provider.MockProvider
	mode  string
	calls []provider.ChatParams
}

func (p *checkpointResponsesProvider) ResponseStateMode() string { return p.mode }

func (p *checkpointResponsesProvider) Chat(ctx context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	p.calls = append(p.calls, params)
	ch := make(chan provider.StreamEvent, 2)
	opts := params.ResponseOptions
	switch {
	case opts.PreviousResponseID == "old":
		ch <- provider.StreamEvent{Type: provider.StreamError, Error: errors.New("maximum context length exceeded")}
	case opts.IsolatedTools:
		ch <- checkpointSubmission("short checkpoint")
		ch <- provider.StreamEvent{Type: provider.StreamDone, StopReason: "tool_calls"}
	default:
		opts.ResponseArchive(provider.ResponseArchive{Status: "completed", StateMode: p.mode, ResponseID: "new"})
		ch <- provider.StreamEvent{Type: provider.StreamTextDelta, TextDelta: "success"}
		ch <- provider.StreamEvent{Type: provider.StreamDone, StopReason: "stop"}
	}
	close(ch)
	return ch
}

func TestCompactionRestartsResponsesLineageAfterOverflow(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 32768}
	p := &checkpointResponsesProvider{MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil), mode: "previous_response_id"}
	p.SetAPI("openai-responses")
	store := session.New(t.TempDir(), t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []provider.Message{
		provider.NewUserMessage(strings.Repeat(" earlier", 60)),
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "answer"}}),
	} {
		if _, err := store.AppendMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	load := func(store *session.Manager) *Agent {
		runner := New(Config{Provider: p, Model: model, Session: store, CompactionSettings: ctxpkg.DefaultCompactionSettings()}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
		replay := store.GetReplayState()
		runner.LoadHistoryState(replay.Messages, replay.EntryIDs)
		return runner
	}
	runner := load(store)
	runner.responseArchiveSink("old-turn", responsesStateSnapshot{})(provider.ResponseArchive{Status: "completed", StateMode: p.mode, ResponseID: "old"})
	var terminal Event
	for ev := range runner.Run(context.Background(), "continue") {
		if ev.Type == EventRunFinished {
			terminal = ev
		}
	}
	checkpoint, ok := store.GetLatestCompaction()
	if !ok || !terminal.Status.IsSuccessful() || len(p.calls) != 3 {
		t.Fatalf("committed=%v status=%v calls=%d err=%v", ok, terminal.Status, len(p.calls), terminal.Error)
	}
	if p.calls[0].ResponseOptions.PreviousResponseID != "old" || !p.calls[1].ResponseOptions.IsolatedTools ||
		p.calls[2].ResponseOptions.PreviousResponseID != "" || len(p.calls[2].ResponseOptions.ReplayItems) != 0 {
		t.Fatal("expected local recovery after the overflowing remote request")
	}
	state, err := session.GetResponseSessionState(store.GetSessionDir(), store.GetHeader().ID)
	if err != nil || state == nil || state.Version != 2 || state.PreviousResponseID != "new" || state.CompactionID != checkpoint.ID {
		t.Fatalf("new remote lineage=%+v err=%v", state, err)
	}
	reopened, err := session.Open(store.GetFile())
	if err != nil {
		t.Fatal(err)
	}
	runner = load(reopened)
	params, err := runner.BuildBackgroundContinuationParams("resume")
	if err != nil || params.ResponseOptions.PreviousResponseID != "new" {
		t.Fatalf("expected new lineage after reopen, err=%v", err)
	}
	forced, err := runner.prepareResponsesState("replay", runner.GetMessages(), true)
	if err != nil || forced.remoteStateActive || forced.previousResponseID != "" || forced.version != 2 {
		t.Fatalf("replay lost the version of the active chain: %+v err=%v", forced, err)
	}
	if err := runner.CompactForced(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	params, err = runner.BuildBackgroundContinuationParams("after-manual")
	if err != nil || params.ResponseOptions.PreviousResponseID != "" {
		t.Fatalf("manual compaction reused an earlier chain, err=%v", err)
	}
	p.mode = "conversation"
	params, err = runner.BuildBackgroundContinuationParams("conversation")
	if err != nil || !params.ResponseOptions.SuppressConversation {
		t.Fatalf("expected local replay instead of the configured conversation, err=%v", err)
	}
}

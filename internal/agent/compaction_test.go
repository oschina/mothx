package agent

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestCompactionSettingsFromConfigCopiesAllFields(t *testing.T) {
	in := config.CompactionSettings{
		Threshold:        0.7,
		TargetRatio:      0.4,
		Enabled:          true,
		ReserveTokens:    12345,
		KeepRecentTokens: 54321,
		Tokenizer:        "deepseek",
		TokenizerModel:   "deepseek-v3",
		Template:         "custom-template",
	}

	got := CompactionSettingsFromConfig(in)
	if got.Threshold != in.Threshold || got.TargetRatio != in.TargetRatio {
		t.Fatal("compaction thresholds lost")
	}

	if got.Enabled != in.Enabled {
		t.Errorf("Enabled = %v, want %v", got.Enabled, in.Enabled)
	}
	if got.ReserveTokens != in.ReserveTokens {
		t.Errorf("ReserveTokens = %d, want %d", got.ReserveTokens, in.ReserveTokens)
	}
	if got.KeepRecentTokens != in.KeepRecentTokens {
		t.Errorf("KeepRecentTokens = %d, want %d", got.KeepRecentTokens, in.KeepRecentTokens)
	}
	if got.Tokenizer != in.Tokenizer {
		t.Errorf("Tokenizer = %q, want %q", got.Tokenizer, in.Tokenizer)
	}
	if got.TokenizerModel != in.TokenizerModel {
		t.Errorf("TokenizerModel = %q, want %q", got.TokenizerModel, in.TokenizerModel)
	}
	if got.Template != in.Template {
		t.Errorf("Template = %q, want %q", got.Template, in.Template)
	}
}

func TestCompactionPinsCurrentUserAcrossToolGroups(t *testing.T) {
	work := t.TempDir()
	store := session.New(work, filepath.Join(work, "sessions"))
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	if err := store.StartConversationTurn("turn", "intent", "run"); err != nil {
		t.Fatal(err)
	}
	recorder := newOverflowThenRecoverProvider(nil)
	model := recorder.models[0]
	model.ContextWindow = 10000
	runner := New(Config{Provider: recorder, Model: model, Session: store, MaxTokens: 512, CompactionSettings: ctxpkg.DefaultCompactionSettings()}, tools.NewRegistry(work, sandbox.NewNoneSandbox()))
	history := []provider.Message{provider.NewUserMessage("review these edits exactly")}
	for _, id := range []string{"first", "latest"} {
		content := "recent"
		if id == "first" {
			content = strings.Repeat(" value", 7000)
		}
		history = append(history, provider.NewAssistantMessage([]provider.ContentBlock{{Type: "toolCall", ToolCall: &provider.ToolCallBlock{ID: id, Name: "read", Arguments: []byte("{}")}}}), provider.NewToolResultMessage(id, "read", content, false))
	}
	for _, msg := range history {
		if _, err := store.AppendMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	state := store.GetReplayState()
	runner.LoadHistoryState(state.Messages, state.EntryIDs)
	if !runner.compactIfNeeded(context.Background(), nil) {
		t.Fatal("expected automatic checkpoint")
	}
	if err := store.EndConversationTurn("turn", "completed", "stop"); err != nil {
		t.Fatal(err)
	}
	reopened, err := session.Open(store.GetFile())
	if err != nil {
		t.Fatal(err)
	}
	replay := reopened.GetReplayState()
	if len(replay.Messages) != 4 || replay.EntryIDs[1] != state.EntryIDs[0] || replay.Messages[1].Content != history[0].Content || replay.Messages[3].ToolCallID != "latest" || reopened.MessageCount() != 4 {
		t.Fatalf("incorrect checkpoint %v", replay.EntryIDs)
	}
	if runner.ShouldCompact() {
		t.Fatal("compacted history should fit")
	}
	if _, ids := runner.GetHistoryState(); !reflect.DeepEqual(ids, replay.EntryIDs) {
		t.Fatal("memory and replay diverged")
	}
	sequenced, err := session.ListSessionMessagesWithSeq(store.GetSessionDir(), store.GetHeader().ID)
	if err != nil || len(sequenced) != 4 || sequenced[1].EntryID != state.EntryIDs[0] {
		t.Fatalf("sequenced history differs: count=%d error=%v", len(sequenced), err)
	}
	fork, err := session.ForkSession(context.Background(), store.GetSessionDir(), session.ForkOptions{SourceSessionID: store.GetHeader().ID, RequestID: "checkpoint-fork"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := session.OpenByIDExact(store.GetSessionDir(), fork.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	childReplay := child.GetReplayState()
	if len(childReplay.Messages) != 4 || childReplay.Messages[1].Content != history[0].Content || childReplay.EntryIDs[1] == state.EntryIDs[0] {
		t.Fatalf("fork did not remap the pinned user: %v", childReplay.EntryIDs)
	}
}

func TestAutomaticCompactionRejectsGrowthAndStaleHistory(t *testing.T) {
	recorder := newOverflowThenRecoverProvider(nil)
	runner := New(Config{Provider: recorder, Model: recorder.models[0], CompactionSettings: ctxpkg.DefaultCompactionSettings()}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	runner.LoadHistoryMessages([]provider.Message{provider.NewUserMessage("previous"), provider.NewUserMessage("current")})
	history, ids := runner.GetHistoryState()
	plan := &ctxpkg.CompactionPlan{FirstKept: 1, PinnedUser: -1}
	result := &ctxpkg.CompactionResult{FirstKeptIndex: 1, Summary: "much longer than before", TokensBefore: 2}
	if err := runner.commitCompaction(history, ids, result, plan); err == nil || !reflect.DeepEqual(history, runner.GetMessages()) {
		t.Fatal("non-shrinking checkpoint changed history")
	}
	runner.LoadHistoryMessages([]provider.Message{provider.NewUserMessage("steering")})
	result.TokensBefore = 500
	if err := runner.commitCompaction(history, ids, result, plan); err == nil || len(runner.GetMessages()) != 3 {
		t.Fatal("concurrent history was overwritten")
	}
}

func checkpointSubmission(summary string) provider.StreamEvent {
	args, _ := json.Marshal(map[string]string{"summary": summary})
	return provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "submit", Name: checkpointToolName, Arguments: args}}
}

type summaryRecorder struct {
	*provider.MockProvider
	calls     []provider.ChatParams
	responses [][]provider.StreamEvent
}

func (recorder *summaryRecorder) Chat(ctx context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	index := len(recorder.calls)
	recorder.calls = append(recorder.calls, params)
	events := recorder.responses[min(index, len(recorder.responses)-1)]
	stream := make(chan provider.StreamEvent, len(events)+1)
	for _, event := range events {
		stream <- event
	}
	stream <- provider.StreamEvent{Type: provider.StreamDone}
	close(stream)
	return stream
}

func TestCompactionIsolatedSubmission(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	registry := tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	registry.Register(fixedBashTool{})
	text := provider.StreamEvent{Type: provider.StreamTextDelta, TextDelta: "untrusted plain text"}
	wrong := provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "other", Name: "bash", Arguments: json.RawMessage(`{}`)}}
	valid := checkpointSubmission("only this")
	for _, test := range []struct {
		name      string
		responses [][]provider.StreamEvent
		want      string
		calls     int
	}{
		{"submit", [][]provider.StreamEvent{{text, valid}}, "only this", 1},
		{"correct invalid submission", [][]provider.StreamEvent{{checkpointSubmission(" ")}, {valid}}, "only this", 2},
		{"submit on last iteration", [][]provider.StreamEvent{{text}, {text}, {text}, {text}, {text}, {text}, {text}, {text}, {text}, {valid}}, "only this", 10},
		{"plain text", [][]provider.StreamEvent{{text}}, "", 10},
		{"other tool", [][]provider.StreamEvent{{wrong}}, "", 10},
		{"multiple calls", [][]provider.StreamEvent{{valid, wrong}}, "", 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := &summaryRecorder{MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil), responses: test.responses}
			runner := New(Config{Provider: recorder, Model: model, Mode: "yolo", ExtraContext: "private parent context"}, registry)
			runner.LoadHistoryMessages([]provider.Message{provider.NewUserMessage("protected recent message")})
			got, err := runner.summarizeMessagesWithSubAgent(context.Background(), []provider.Message{provider.NewUserMessage("summarize")}, 256)
			if test.want == "" && !errors.Is(err, ctxpkg.ErrMissingCheckpoint) {
				t.Fatalf("expected missing checkpoint, got %v", err)
			}
			if got != test.want || (err != nil) != (test.want == "") || len(recorder.calls) != test.calls {
				t.Fatalf("summary=%q error=%v calls=%d", got, err, len(recorder.calls))
			}
			for _, params := range recorder.calls {
				opts := params.ResponseOptions
				if params.SystemPrompt != checkpointPrompt || len(params.Tools) != 1 || params.Tools[0].Name != checkpointToolName ||
					opts == nil || !opts.SuppressConversation || !opts.IsolatedTools || opts.ToolChoice == nil || opts.ToolChoice.Type != "required" {
					t.Fatal("unexpected child prompt or capabilities")
				}
			}
			if initial := recorder.calls[0].Messages; len(initial) != 1 || messageTextForTest(initial[0]) != "summarize" {
				t.Fatalf("unexpected child input: %v", initial)
			}
			if len(runner.frozenToolDefs) != 1 || runner.frozenToolDefs[0].Name != "bash" || len(runner.GetMessages()) != 1 {
				t.Fatal("child modified parent")
			}
		})
	}
}

func compactLargeToolResult(t *testing.T, responses [][]provider.StreamEvent) (*summaryRecorder, string) {
	t.Helper()
	model := &provider.Model{ID: "test", ContextWindow: 100000, MaxTokens: 1024, MaxTokensSet: true}
	recorder := &summaryRecorder{MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil), responses: responses}
	settings := ctxpkg.DefaultCompactionSettings()
	settings.KeepRecentTokens = 1
	runner := New(Config{Provider: recorder, Model: model, CompactionSettings: settings}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	output := strings.Repeat(" value", 15000)
	runner.LoadHistoryMessages([]provider.Message{
		provider.NewUserMessage("old request"),
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "toolCall", ToolCall: &provider.ToolCallBlock{ID: "call", Name: "read", Arguments: []byte("{}")}}}),
		provider.NewToolResultMessage("call", "read", output, false),
		provider.NewUserMessage("protected request"),
	})
	if err := runner.Compact(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if history := runner.GetMessages(); len(history) != 2 || history[0].Content != "final checkpoint" || history[1].Content != "protected request" {
		t.Fatal("unexpected compacted history")
	}
	return recorder, output
}

func TestCompactionRetainsLargeToolResultAfterRejectedDigest(t *testing.T) {
	for _, test := range []struct {
		name  string
		event provider.StreamEvent
	}{
		{"plain text", provider.StreamEvent{Type: provider.StreamTextDelta, TextDelta: "rejected digest"}},
		{"blank submission", checkpointSubmission(" ")},
	} {
		t.Run(test.name, func(t *testing.T) {
			responses := make([][]provider.StreamEvent, 11)
			for i := range 10 {
				responses[i] = []provider.StreamEvent{test.event}
			}
			responses[10] = []provider.StreamEvent{checkpointSubmission("final checkpoint")}
			recorder, output := compactLargeToolResult(t, responses)
			last := recorder.calls[len(recorder.calls)-1].Messages
			if len(last) != 4 || messageTextForTest(last[2]) != output || last[2].ToolCallID != "call" {
				t.Fatal("final summary did not receive the original tool result")
			}
		})
	}
}

func TestCompactionIsolatesLargeToolResult(t *testing.T) {
	recorder, output := compactLargeToolResult(t, [][]provider.StreamEvent{
		{checkpointSubmission("tool digest")}, {checkpointSubmission("final checkpoint")},
	})
	if len(recorder.calls) != 2 {
		t.Fatalf("expected tool and history summaries, got %d requests", len(recorder.calls))
	}
	for _, params := range recorder.calls {
		if params.MaxTokens != recorder.Models()[0].MaxTokens {
			t.Fatalf("summary output budget = %d, want model limit", params.MaxTokens)
		}
		if len(params.Tools) != 1 || params.Tools[0].Name != checkpointToolName {
			t.Fatal("unexpected tool exposure")
		}
	}
	first, second := recorder.calls[0].Messages, recorder.calls[1].Messages
	if len(first) != 1 || !strings.Contains(messageTextForTest(first[0]), output) {
		t.Fatal("expected only the tool output and instructions")
	}
	if len(second) != 4 || messageTextForTest(second[0]) != "old request" || messageTextForTest(second[2]) != "tool digest" || strings.Contains(messageTextForTest(second[3]), "protected request") {
		for _, msg := range second {
			t.Logf("%s %.50s", msg.Role, messageTextForTest(msg))
		}
		t.Fatal("unexpected summary input")
	}
}

func TestCompactionAdaptiveReading(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	search := provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
		ID: "search", Name: "context_search", Arguments: json.RawMessage(`{"query":"needle","roles":["toolResult"]}`),
	}}
	read := provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
		ID: "read", Name: "context_read", Arguments: json.RawMessage(`{"start":3,"notes":"found evidence"}`),
	}}
	recorder := &summaryRecorder{
		MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
		responses:    [][]provider.StreamEvent{{search}, {read}, {checkpointSubmission("final")}},
	}
	settings := ctxpkg.DefaultCompactionSettings()
	settings.KeepRecentTokens = 1
	runner := New(Config{Provider: recorder, Model: model, CompactionSettings: settings}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	runner.LoadHistoryMessages([]provider.Message{
		provider.NewUserMessage("keep constraints"),
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "toolCall", ToolCall: &provider.ToolCallBlock{ID: "call", Name: "read", Arguments: []byte("{}")}}}),
		provider.NewToolResultMessage("call", "read", strings.Repeat(" value", 18000)+"needle", false),
		provider.NewUserMessage("protected request"),
	})
	if err := runner.Compact(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(recorder.calls) != 3 || runner.GetMessages()[0].Content != "final" || runner.GetMessages()[1].Content != "protected request" {
		t.Fatalf("unexpected compaction with %d calls", len(recorder.calls))
	}
	for index, call := range recorder.calls {
		total := ctxpkg.GenericTokenEstimator{}.EstimateMessagesTokens(call.Messages) + estimateToolDefinitionTokens(call.Tools) + estimateTextTokens(call.SystemPrompt) + call.MaxTokens
		if total >= model.ContextWindow || len(call.Tools) != 3 || call.SystemPrompt != readingPrompt || call.ResponseOptions == nil || !call.ResponseOptions.IsolatedTools || !strings.Contains(messageTextForTest(call.Messages[0]), "keep constraints") {
			t.Fatalf("request %d invalid, tokens=%d tools=%d", index, total, len(call.Tools))
		}
	}
	second, third := recorder.calls[1].Messages[1].Content, recorder.calls[2].Messages[1].Content
	if !strings.Contains(second, "needle") || strings.Contains(third, "needle") || !strings.Contains(third, "found evidence") || !strings.Contains(third, "Continue start=3") {
		t.Fatal("expected search result to be replaced by notes and bounded page")
	}
}

func TestCompactionAdaptiveLastTurn(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	responses := make([][]provider.StreamEvent, 11)
	responses[0] = []provider.StreamEvent{{Type: provider.StreamError, Error: errors.New("maximum context length exceeded")}}
	for index := 1; index < 10; index++ {
		responses[index] = []provider.StreamEvent{{Type: provider.StreamTextDelta, TextDelta: "invalid"}}
	}
	responses[10] = []provider.StreamEvent{checkpointSubmission("final")}
	recorder := &summaryRecorder{MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil), responses: responses}
	runner := New(Config{Provider: recorder, Model: model}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	summary, err := runner.summarizeMessagesWithSubAgent(context.Background(), []provider.Message{provider.NewUserMessage("request"), provider.NewSystemInjectedUserMessage("summarize")}, 256)
	if err != nil || summary != "final" || len(recorder.calls) != 11 || len(recorder.calls[1].Tools) != 3 || len(recorder.calls[10].Tools) != 1 || recorder.calls[10].Tools[0].Name != checkpointToolName {
		t.Fatalf("summary=%q err=%v calls=%d", summary, err, len(recorder.calls))
	}
}

func TestCompactionAdaptiveExhaustion(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	for _, test := range []struct {
		name string
		last provider.StreamEvent
	}{
		{"invalid submission", checkpointSubmission(" ")},
		{"unavailable tool", provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "late", Name: "context_read", Arguments: json.RawMessage(`{"start":1}`),
		}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			responses := make([][]provider.StreamEvent, 10)
			for index := range responses {
				responses[index] = []provider.StreamEvent{{Type: provider.StreamTextDelta, TextDelta: "invalid"}}
			}
			responses[9] = []provider.StreamEvent{test.last}
			recorder := &summaryRecorder{MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil), responses: responses}
			runner := New(Config{Provider: recorder, Model: model}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
			messages := []provider.Message{provider.NewUserMessage("request"), provider.NewSystemInjectedUserMessage("summarize")}
			summary, err := runner.runCheckpoint(context.Background(), messages, 256, true)
			if !errors.Is(err, ctxpkg.ErrReadingBudget) || summary != "" || len(recorder.calls) != 10 {
				t.Fatalf("summary=%q err=%v calls=%d", summary, err, len(recorder.calls))
			}
		})
	}
}

func TestCompactionPolicyDoesNotAffectParentTurn(t *testing.T) {
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	recorder := &summaryRecorder{
		MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
		responses:    [][]provider.StreamEvent{{checkpointSubmission("summary")}, {{Type: provider.StreamTextDelta, TextDelta: "normal response"}}},
	}
	registry := tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	registry.Register(fixedBashTool{})
	runner := New(Config{Provider: recorder, Model: model}, registry)
	messages := []provider.Message{provider.NewUserMessage("request"), provider.NewSystemInjectedUserMessage("summarize")}
	if _, err := runner.runCheckpoint(context.Background(), messages, 256, true); err != nil {
		t.Fatal(err)
	}
	for event := range runner.Run(context.Background(), "continue") {
		if event.Error != nil {
			t.Fatal(event.Error)
		}
	}
	if len(recorder.calls) != 2 {
		t.Fatalf("expected child and parent requests, got %d", len(recorder.calls))
	}
	parent := recorder.calls[1]
	if parent.SystemPrompt == readingPrompt || len(parent.Tools) != 1 || parent.Tools[0].Name != "bash" ||
		len(parent.Messages) < 2 || !parent.Messages[0].SystemInjected || parent.ResponseOptions != nil && parent.ResponseOptions.SuppressConversation {
		t.Fatal("parent inherited the isolated turn policy")
	}
}

func TestCompactionFailedSubmissionPreservesHistory(t *testing.T) {
	work := t.TempDir()
	store := session.New(work, filepath.Join(work, "sessions"))
	if err := store.Init(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendMessage(provider.NewUserMessage("keep this")); err != nil {
		t.Fatal(err)
	}
	model := &provider.Model{ID: "test", ContextWindow: 8192}
	recorder := &summaryRecorder{
		MockProvider: provider.NewMockProvider("test", []*provider.Model{model}, nil),
		responses:    [][]provider.StreamEvent{{{Type: provider.StreamTextDelta, TextDelta: "plain text"}}},
	}
	runner := New(Config{Provider: recorder, Model: model, Session: store}, tools.NewRegistry(work, sandbox.NewNoneSandbox()))
	before := store.GetReplayState()
	runner.LoadHistoryState(before.Messages, before.EntryIDs)
	if err := runner.CompactForced(context.Background(), nil); err == nil || len(recorder.calls) != 10 {
		t.Fatalf("expected failure after ten iterations, got %v after %d", err, len(recorder.calls))
	}
	if _, ok := store.GetLatestCompaction(); ok || !reflect.DeepEqual(before, store.GetReplayState()) || !reflect.DeepEqual(before.Messages, runner.GetMessages()) {
		t.Fatal("failed submission changed history")
	}
}

func TestContextGuardPreservesSmallResults(t *testing.T) {
	recorder := newOverflowThenRecoverProvider(nil)
	runner := New(Config{Provider: recorder, Model: recorder.models[0]}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	runner.LoadHistoryMessages([]provider.Message{provider.NewToolResultMessage("call", "read", "ok", false)})
	if _, _, replaced := runner.replaceLargestToolResultForContext(6000, 5000, 10000, 5000); replaced || runner.GetMessages()[0].Content != "ok" {
		t.Fatal("guard expanded a small result")
	}
}

func TestContextOverflowNeverSummarizesOnlyRequest(t *testing.T) {
	recorder := newOverflowThenRecoverProvider(map[int]string{1: "maximum context length exceeded"})
	runner := New(Config{Provider: recorder, Model: recorder.models[0], CompactionSettings: ctxpkg.DefaultCompactionSettings()}, tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox()))
	for range runner.Run(context.Background(), "verbatim request") {
	}
	if len(recorder.calls) != 1 || runner.GetMessages()[0].Content != "verbatim request" {
		t.Fatal("lost current user request")
	}
}

func TestCompactionSettingsFromConfigPreservesDisabled(t *testing.T) {
	got := CompactionSettingsFromConfig(config.CompactionSettings{Enabled: false})
	if got.Enabled {
		t.Error("explicitly disabled compaction must stay disabled")
	}
}

func TestAgentManagerUpdateRuntimeConfigSyncsCompactionSettings(t *testing.T) {
	oldModel := &provider.Model{ID: "old-model", Name: "Old", Provider: "old-provider"}
	oldProvider := provider.NewMockProvider("old-provider", []*provider.Model{oldModel}, nil)
	newModel := &provider.Model{ID: "new-model", Name: "New", Provider: "new-provider"}
	newProvider := provider.NewMockProvider("new-provider", []*provider.Model{newModel}, nil)

	settings := &config.Settings{SessionDir: t.TempDir()}
	settings.Compaction = config.CompactionSettings{
		Enabled:          true,
		ReserveTokens:    12345,
		KeepRecentTokens: 54321,
		Tokenizer:        "deepseek",
		TokenizerModel:   "deepseek-v3",
		Template:         "custom-template",
	}

	m := NewAgentManager(NewAgentFactory(oldProvider, oldModel, config.DefaultSettings(), nil, "", "", nil, compactionSettings(), nil))
	m.UpdateRuntimeConfig(newProvider, "new-provider", newModel, settings, nil)

	a, err := m.Create(AgentOptions{ID: "future"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cfg, ok := runtimeConfigOfManagedAgent(a)
	if !ok {
		t.Fatal("future agent does not expose runtime config")
	}
	// Agent constructors normalize zero-valued limits, so compare against the
	// normalized form of the converted settings.
	want := ctxpkg.NormalizeCompactionSettings(CompactionSettingsFromConfig(settings.Compaction))
	if cfg.CompactionSettings != want {
		t.Fatalf("CompactionSettings = %#v, want %#v", cfg.CompactionSettings, want)
	}
}

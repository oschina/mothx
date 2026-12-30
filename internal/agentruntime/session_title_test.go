package agentruntime

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

type scriptedTitleProvider struct {
	mu        sync.Mutex
	models    []*provider.Model
	responses [][]provider.StreamEvent
	params    []provider.ChatParams
}

func (p *scriptedTitleProvider) Chat(ctx context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	p.mu.Lock()
	index := len(p.params)
	p.params = append(p.params, params)
	var response []provider.StreamEvent
	if index < len(p.responses) {
		response = append([]provider.StreamEvent(nil), p.responses[index]...)
	} else {
		response = []provider.StreamEvent{{Type: provider.StreamStart}, {Type: provider.StreamDone, StopReason: "stop"}}
	}
	p.mu.Unlock()

	ch := make(chan provider.StreamEvent, len(response))
	go func() {
		defer close(ch)
		for _, event := range response {
			select {
			case <-ctx.Done():
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: ctx.Err()}
				return
			case ch <- event:
			}
		}
	}()
	return ch
}

func (p *scriptedTitleProvider) Name() string                       { return "scripted" }
func (p *scriptedTitleProvider) API() string                        { return "scripted" }
func (p *scriptedTitleProvider) Models() []*provider.Model          { return p.models }
func (p *scriptedTitleProvider) GetModel(id string) *provider.Model { return p.models[0] }

type nativeTitleScriptedProvider struct {
	*scriptedTitleProvider
}

func (nativeTitleScriptedProvider) SupportsNativeTitle() bool { return true }

func (p *scriptedTitleProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.params)
}

func (p *scriptedTitleProvider) request(index int) provider.ChatParams {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.params[index]
}

func titleToolCall(title string) provider.StreamEvent {
	arguments, _ := json.Marshal(map[string]string{"title": title})
	return provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
		ID: "title-call", Name: sessionTitleToolName, Arguments: arguments,
	}}
}

func TestGenerateSessionTitleUsesTransientToolCallAgent(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	if _, err := manager.AppendMessage(provider.NewUserMessage("帮我修复 TUI 标题没有生成的问题")); err != nil {
		t.Fatalf("append user message: %v", err)
	}
	if _, err := manager.AppendMessage(provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "需要检查标题生成链路"}})); err != nil {
		t.Fatalf("append assistant message: %v", err)
	}
	messagesBefore := len(manager.GetMessages())

	mock := &scriptedTitleProvider{
		models: []*provider.Model{{ID: "generic-model"}},
		responses: [][]provider.StreamEvent{
			{
				{Type: provider.StreamStart},
				titleToolCall("修复 TUI 标题生成"),
				{Type: provider.StreamDone, StopReason: "toolUse"},
			},
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamTextDelta, TextDelta: "done"},
				{Type: provider.StreamDone, StopReason: "stop"},
			},
		},
	}

	var projected string
	name, err := runtime.GenerateSessionTitle(context.Background(), SessionTitleOptions{
		Provider:      mock,
		Model:         mock.Models()[0],
		ThinkingLevel: provider.ThinkingHigh,
		MaxTokens:     321,
		MaxTokensSet:  true,
		OnTitle: func(title string) {
			projected = title
		},
	})
	if err != nil {
		t.Fatalf("GenerateSessionTitle: %v", err)
	}
	if name != "修复 TUI 标题生成" || projected != name {
		t.Fatalf("generated title = %q projected = %q", name, projected)
	}
	info, ok := manager.GetLatestSessionInfo()
	if !ok || info.Name != name || info.Source != "auto" {
		t.Fatalf("persisted title = %#v ok=%v, want auto %q", info, ok, name)
	}
	if got := len(manager.GetMessages()); got != messagesBefore {
		t.Fatalf("transcript messages = %d, want %d; title subagent must not persist", got, messagesBefore)
	}
	if calls := mock.callCount(); calls != 2 {
		t.Fatalf("provider calls = %d, want tool call plus completion", calls)
	}

	request := mock.request(0)
	if request.ThinkingLevel != provider.ThinkingHigh {
		t.Fatalf("thinking level = %q, want inherited %q", request.ThinkingLevel, provider.ThinkingHigh)
	}
	if request.MaxTokens != 321 {
		t.Fatalf("max tokens = %d, want inherited 321", request.MaxTokens)
	}
	var toolNames []string
	for _, definition := range request.Tools {
		toolNames = append(toolNames, definition.Name)
	}
	if got, want := toolNames, []string{"read", "ls", sessionTitleToolName}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("title agent tools = %#v, want %#v", got, want)
	}

	// A later admitted user message may retry the best-effort path, but an
	// existing title must stop it before another provider request or overwrite.
	name, err = runtime.GenerateSessionTitle(context.Background(), SessionTitleOptions{Provider: mock, Model: mock.Models()[0]})
	if err != nil {
		t.Fatalf("GenerateSessionTitle for titled session: %v", err)
	}
	if name != "" {
		t.Fatalf("titled session returned replacement title %q", name)
	}
	if calls := mock.callCount(); calls != 2 {
		t.Fatalf("provider calls after titled retry = %d, want 2", calls)
	}
}

func TestGenerateSessionTitleSkipsNativeTitleProvider(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	if _, err := manager.AppendMessage(provider.NewUserMessage("北京明天会下雨吗")); err != nil {
		t.Fatalf("append user message: %v", err)
	}
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "deepseek-flash"}}}
	name, err := runtime.GenerateSessionTitle(context.Background(), SessionTitleOptions{
		Provider: nativeTitleScriptedProvider{mock}, Model: mock.Models()[0],
	})
	if err != nil {
		t.Fatalf("GenerateSessionTitle for native provider: %v", err)
	}
	if name != "" {
		t.Fatalf("native provider returned independent title %q", name)
	}
	if calls := mock.callCount(); calls != 0 {
		t.Fatalf("native provider independent calls = %d, want 0", calls)
	}
	if info, ok := manager.GetLatestSessionInfo(); ok && info.Name != "" {
		t.Fatalf("native provider independent path persisted title %#v", info)
	}
}

// A title request started on the first user message may complete while the
// session's own Run still holds the execution lease. Its durable write must
// use that execution authority and appear immediately, without waiting for the
// Run to finish.
func TestGenerateSessionTitlePersistsDuringActiveRun(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	sessionDir := manager.GetSessionDir()
	sessionID := manager.GetHeader().ID
	if _, err := manager.AppendMessage(provider.NewUserMessage("给运行中的会话起标题")); err != nil {
		t.Fatalf("append user message: %v", err)
	}
	guard, err := session.AcquireExecutionAdmission(sessionDir, sessionID)
	if err != nil {
		t.Fatalf("acquire execution admission: %v", err)
	}
	execution := &ExecutionRuntime{}
	execution.SetRunStore(RunStore{SessionDir: sessionDir})
	execution.SetEventSink(SessionRunEventSink{SessionDir: sessionDir})
	runID := "title-active-run"
	startedAt := time.Now()
	if _, err := execution.BeginDurable(context.Background(), DurableRun{
		ID: runID, SessionID: sessionID, Source: "test", Model: "test", Mode: ModeYolo,
		Status: string(RunStateRunning), StartedAt: startedAt,
	}, RunEvent{SessionID: sessionID, RunID: runID, EventType: "started", Source: "test", Status: string(RunStateRunning), Timestamp: startedAt}); err != nil {
		guard.Release()
		t.Fatalf("begin durable run: %v", err)
	}
	t.Cleanup(func() {
		_ = execution.FinishDurable(runID, RunStateCancelled, "test cleanup", RunEvent{
			SessionID: sessionID, RunID: runID, EventType: "finished", Source: "test", Status: string(RunStateCancelled), Timestamp: time.Now(),
		})
		guard.Release()
	})

	mock := &scriptedTitleProvider{
		models: []*provider.Model{{ID: "generic-model"}},
		responses: [][]provider.StreamEvent{
			{
				{Type: provider.StreamStart},
				titleToolCall("运行中的会话"),
				{Type: provider.StreamDone, StopReason: "toolUse"},
			},
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamTextDelta, TextDelta: "done"},
				{Type: provider.StreamDone, StopReason: "stop"},
			},
		},
	}
	name, err := runtime.GenerateSessionTitle(context.Background(), SessionTitleOptions{
		Provider: mock, Model: mock.Models()[0],
	})
	if err != nil {
		t.Fatalf("GenerateSessionTitle during active run: %v", err)
	}
	if name != "运行中的会话" {
		t.Fatalf("generated title = %q, want %q", name, "运行中的会话")
	}
	info, ok := manager.GetLatestSessionInfo()
	if !ok || info.Name != name || info.Source != "auto" {
		t.Fatalf("persisted active-run title = %#v ok=%v", info, ok)
	}
}

func TestGenerateSessionTitleRejectsAssistantTextWithoutToolCall(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	if _, err := manager.AppendMessage(provider.NewUserMessage("北京明天会下雨吗")); err != nil {
		t.Fatalf("append user message: %v", err)
	}
	mock := &scriptedTitleProvider{
		models: []*provider.Model{{ID: "generic-model"}},
		responses: [][]provider.StreamEvent{{
			{Type: provider.StreamStart},
			{Type: provider.StreamTextDelta, TextDelta: "北京明天会下雨吗"},
			{Type: provider.StreamDone, StopReason: "stop"},
		}},
	}

	name, err := runtime.GenerateSessionTitle(context.Background(), SessionTitleOptions{Provider: mock, Model: mock.Models()[0]})
	if err == nil {
		t.Fatal("GenerateSessionTitle unexpectedly accepted assistant text without set_title")
	}
	if name != "" {
		t.Fatalf("strict title = %q, want no assistant-text fallback", name)
	}
	if info, ok := manager.GetLatestSessionInfo(); ok && info.Name != "" {
		t.Fatalf("missing set_title call persisted a title %#v", info)
	}
}

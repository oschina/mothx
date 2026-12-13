package agentruntime

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/oschina/mothx/internal/provider"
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

	// A later completed Run may retry the best-effort path, but an existing
	// title must stop it before another provider request or overwrite.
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

package tui

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

type scriptedTUITitleProvider struct {
	mu        sync.Mutex
	models    []*provider.Model
	responses [][]provider.StreamEvent
	calls     int
}

func (p *scriptedTUITitleProvider) Chat(ctx context.Context, _ provider.ChatParams) <-chan provider.StreamEvent {
	p.mu.Lock()
	index := p.calls
	p.calls++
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

func (p *scriptedTUITitleProvider) Name() string                       { return "scripted" }
func (p *scriptedTUITitleProvider) API() string                        { return "scripted" }
func (p *scriptedTUITitleProvider) Models() []*provider.Model          { return p.models }
func (p *scriptedTUITitleProvider) GetModel(id string) *provider.Model { return p.models[0] }

func TestGenerateSessionTitleCommandPersistsToolCallTitle(t *testing.T) {
	workDir := t.TempDir()
	manager := session.New(workDir, t.TempDir())
	if err := manager.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })
	if _, err := manager.AppendMessage(provider.NewUserMessage("修复 TUI 标题没有生成")); err != nil {
		t.Fatalf("append user message: %v", err)
	}
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		Source: agentruntime.SourceTUI, WorkDir: workDir, Manager: manager,
		Registry: tools.NewRegistry(workDir, sandbox.NewNoneSandbox()),
	})
	if err != nil {
		t.Fatalf("attach session resources: %v", err)
	}
	t.Cleanup(runtime.Close)

	arguments, _ := json.Marshal(map[string]string{"title": "修复 TUI 标题生成"})
	mock := &scriptedTUITitleProvider{
		models: []*provider.Model{{ID: "generic-model"}},
		responses: [][]provider.StreamEvent{
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "title-call", Name: "set_title", Arguments: arguments}},
				{Type: provider.StreamDone, StopReason: "toolUse"},
			},
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamTextDelta, TextDelta: "done"},
				{Type: provider.StreamDone, StopReason: "stop"},
			},
		},
	}
	sub := &tuiSubmission{
		sessionID: manager.GetHeader().ID,
		runtime:   runtime,
		provider:  mock,
		model:     mock.Models()[0],
	}
	sub.captureTitleContext(provider.ThinkingHigh, 222, manager.GetMessages())

	app := &App{}
	cmd := app.generateSessionTitleCommand(sub)
	if cmd == nil {
		t.Fatal("title command is nil")
	}
	if _, ok := cmd().(renderRequestMsg); !ok {
		t.Fatal("title command did not request a redraw after persistence")
	}
	info, ok := manager.GetLatestSessionInfo()
	if !ok || info.Name != "修复 TUI 标题生成" || info.Source != "auto" {
		t.Fatalf("persisted title = %#v ok=%v", info, ok)
	}
}

// The admitted submission's first user message is captured before the Run
// reloads the Manager transcript, so title generation can start while the Run
// is still active without waiting for completion.
func TestGenerateSessionTitleCommandUsesAdmissionConversation(t *testing.T) {
	workDir := t.TempDir()
	manager := session.New(workDir, t.TempDir())
	if err := manager.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		Source: agentruntime.SourceTUI, WorkDir: workDir, Manager: manager,
		Registry: tools.NewRegistry(workDir, sandbox.NewNoneSandbox()),
	})
	if err != nil {
		t.Fatalf("attach session resources: %v", err)
	}
	t.Cleanup(runtime.Close)

	arguments, _ := json.Marshal(map[string]string{"title": "首句即命名"})
	mock := &scriptedTUITitleProvider{
		models: []*provider.Model{{ID: "generic-model"}},
		responses: [][]provider.StreamEvent{
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "title-call", Name: "set_title", Arguments: arguments}},
				{Type: provider.StreamDone, StopReason: "toolUse"},
			},
			{
				{Type: provider.StreamStart},
				{Type: provider.StreamTextDelta, TextDelta: "done"},
				{Type: provider.StreamDone, StopReason: "stop"},
			},
		},
	}
	sub := &tuiSubmission{
		sessionID: manager.GetHeader().ID,
		runtime:   runtime,
		provider:  mock,
		model:     mock.Models()[0],
	}
	sub.captureTitleContext(provider.ThinkingOff, 128, []provider.Message{provider.NewUserMessage("帮我检查标题生成时机")})

	cmd := (&App{}).generateSessionTitleCommand(sub)
	if cmd == nil {
		t.Fatal("title command is nil")
	}
	if _, ok := cmd().(renderRequestMsg); !ok {
		t.Fatal("title command did not request a redraw after persistence")
	}
	info, ok := manager.GetLatestSessionInfo()
	if !ok || info.Name != "首句即命名" || info.Source != "auto" {
		t.Fatalf("persisted title = %#v ok=%v", info, ok)
	}
	if len(manager.GetMessages()) != 0 {
		t.Fatalf("title subagent persisted conversation messages: %d", len(manager.GetMessages()))
	}
}

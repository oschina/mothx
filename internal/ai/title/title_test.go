package title

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/provider"
)

type recordingProvider struct {
	params provider.ChatParams
	events []provider.StreamEvent
}

func (p *recordingProvider) Chat(_ context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	p.params = params
	ch := make(chan provider.StreamEvent, len(p.events))
	for _, event := range p.events {
		ch <- event
	}
	close(ch)
	return ch
}
func (p *recordingProvider) Name() string                       { return "test" }
func (p *recordingProvider) API() string                        { return "test-api" }
func (p *recordingProvider) Models() []*provider.Model          { return []*provider.Model{{ID: "model"}} }
func (p *recordingProvider) GetModel(id string) *provider.Model { return &provider.Model{ID: id} }

func TestGeneratorUsesCommonProviderInterfaceAndNormalizes(t *testing.T) {
	p := &recordingProvider{events: []provider.StreamEvent{
		{Type: provider.StreamTextDelta, TextDelta: "  \"修复登录问题\n"},
		{Type: provider.StreamTextDelta, TextDelta: "并补充测试\"  "},
	}}
	name, err := (Generator{Provider: p, Model: &provider.Model{ID: "model"}}).Generate(context.Background(), []provider.Message{provider.NewUserMessage("请修复登录")})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if name != "修复登录问题 并补充测试" {
		t.Fatalf("name = %q", name)
	}
	if p.params.ModelID != "model" || len(p.params.Messages) != 2 {
		t.Fatalf("params = %#v", p.params)
	}
	if p.params.ThinkingLevel != provider.ThinkingOff {
		t.Fatalf("thinking level = %q, want %q", p.params.ThinkingLevel, provider.ThinkingOff)
	}
}

func TestGeneratorBoundsTitleConversationContext(t *testing.T) {
	messages := []provider.Message{
		provider.NewSystemInjectedUserMessage("injected context"),
		provider.NewUserMessage("最初的问题" + strings.Repeat("长", maxTitleMessageRunes)),
	}
	for i := 0; i < 20; i++ {
		messages = append(messages, provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: fmt.Sprintf("回答 %d", i)}}))
		messages = append(messages, provider.NewToolResultMessage("call", "read", strings.Repeat("tool output", 100), false))
	}
	messages = append(messages, provider.NewUserMessage("最后的问题"))

	p := &recordingProvider{events: []provider.StreamEvent{{Type: provider.StreamTextDelta, TextDelta: "标题"}}}
	name, err := (Generator{Provider: p, Model: &provider.Model{ID: "model"}}).Generate(context.Background(), messages)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if name != "标题" {
		t.Fatalf("name = %q", name)
	}
	if got, want := len(p.params.Messages), maxTitleContextMessages+1; got != want {
		t.Fatalf("title request messages = %d, want %d", got, want)
	}
	first := p.params.Messages[0]
	if first.Role != "user" || !strings.HasPrefix(first.Content, "最初的问题") {
		t.Fatalf("first title context message = %#v", first)
	}
	if runes := []rune(first.Content); len(runes) != maxTitleMessageRunes+1 {
		t.Fatalf("first title context runes = %d, want %d", len(runes), maxTitleMessageRunes+1)
	}
	if got := p.params.Messages[len(p.params.Messages)-1].Content; got != titlePrompt {
		t.Fatalf("last title request message = %q, want prompt", got)
	}
	for _, message := range p.params.Messages {
		if message.Role == "toolResult" || message.SystemInjected || len(message.Contents) > 0 || len(message.Attachments) > 0 {
			t.Fatalf("title context retained provider-specific content: %#v", message)
		}
	}
	if p.params.MaxTokens != maxTitleOutputTokens {
		t.Fatalf("max tokens = %d, want %d", p.params.MaxTokens, maxTitleOutputTokens)
	}
}

func TestGeneratorSkipsProviderWithoutTextConversation(t *testing.T) {
	p := &recordingProvider{events: []provider.StreamEvent{{Type: provider.StreamTextDelta, TextDelta: "不应调用"}}}
	_, err := (Generator{Provider: p, Model: &provider.Model{ID: "model"}}).Generate(context.Background(), []provider.Message{
		provider.NewSystemInjectedUserMessage("injected context"),
		provider.NewToolResultMessage("call", "read", "tool output", false),
	})
	if !errors.Is(err, ErrEmptyTitle) {
		t.Fatalf("Generate error = %v, want ErrEmptyTitle", err)
	}
	if p.params.ModelID != "" {
		t.Fatalf("provider was called with %#v", p.params)
	}
}

func TestGenerateModelNeverSubstitutesFirstUserMessage(t *testing.T) {
	messages := []provider.Message{provider.NewUserMessage("北京明天会下雨吗")}
	for _, events := range [][]provider.StreamEvent{
		{{Type: provider.StreamStart}, {Type: provider.StreamDone, StopReason: "stop"}},
		{{Type: provider.StreamError, Error: errors.New("provider down")}},
	} {
		p := &recordingProvider{events: events}
		name, err := (Generator{Provider: p, Model: &provider.Model{ID: "model"}}).GenerateModel(context.Background(), messages)
		if name != "" {
			t.Fatalf("strict title = %q, want no local fallback", name)
		}
		if err == nil {
			t.Fatal("strict title unexpectedly succeeded without model text")
		}
	}
}

func TestGeneratorFallsBackWhenProviderFails(t *testing.T) {
	p := &recordingProvider{events: []provider.StreamEvent{{Type: provider.StreamError, Error: errors.New("provider down")}}}
	name, err := (Generator{Provider: p, Model: &provider.Model{ID: "model"}}).Generate(context.Background(), []provider.Message{provider.NewUserMessage("hi")})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if name != "hi" {
		t.Fatalf("name = %q, want fallback title", name)
	}
}

func TestFallbackSkipsSystemInjectedMessages(t *testing.T) {
	// A system-injected user message (context recovery, worker findings, ...) is
	// not something the user typed, so it must never become the session title.
	messages := []provider.Message{
		provider.NewSystemInjectedUserMessage("## Goal\ncheckpoint"),
		provider.NewUserMessage("修复登录问题"),
	}
	if got := Fallback(messages); got != "修复登录问题" {
		t.Fatalf("Fallback = %q, want the first real user message", got)
	}
	if got := Fallback([]provider.Message{provider.NewSystemInjectedUserMessage("worker finding")}); got != "" {
		t.Fatalf("Fallback(injected only) = %q, want empty", got)
	}
}

func TestNormalizePreservesTitleLettersAndFlattensControls(t *testing.T) {
	for raw, want := range map[string]string{
		"test":          "test",
		"start":         "start",
		"\ttitle\n":     "title",
		"a\x00b":        "a b",
		"### title ###": "title",
		"\"title\"":     "title",
		"latest":        "latest",
	} {
		if got := Normalize(raw); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeLimitsUnicodeTitle(t *testing.T) {
	got := Normalize("###" + "界" + "界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界")
	if len([]rune(got)) != maxTitleRunes {
		t.Fatalf("rune length = %d, want %d", len([]rune(got)), maxTitleRunes)
	}
}

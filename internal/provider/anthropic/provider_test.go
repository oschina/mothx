package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/provider"
)

// ─── helpers ─────────────────────────────────────────────────────────────────

func chatAndCollect(t *testing.T, p *Provider, params provider.ChatParams) []provider.StreamEvent {
	t.Helper()
	var events []provider.StreamEvent
	for e := range p.Chat(context.Background(), params) {
		events = append(events, e)
	}
	return events
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type errorAfterBody struct {
	r   *strings.Reader
	err error
}

func (b *errorAfterBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF {
		return n, b.err
	}
	return n, err
}

func (b *errorAfterBody) Close() error { return nil }

func newMockAnthropicProvider(t *testing.T, models []*provider.Model, sse string, bodyCh chan<- string, check func(*http.Request)) *Provider {
	t.Helper()
	p := NewProviderWithModels("fake-key", "https://api.anthropic.com", models)
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if check != nil {
			check(r)
		}
		if bodyCh != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			bodyCh <- string(body)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewBufferString(sse)),
			Request:    r,
		}, nil
	})}
	return p
}

func TestAnthropicRetriesEarlyStreamReadError(t *testing.T) {
	streamErr := errors.New("stream error: stream ID 19; INTERNAL_ERROR; received from peer")
	attempts := 0
	p := NewProviderWithModels("fake-key", "https://api.anthropic.com", []*provider.Model{{ID: "mock"}})
	p.SetRetryConfig(&provider.RetryConfig{Enabled: true, MaxRetries: 1, BaseDelayMs: 1})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts++
		var body io.ReadCloser
		if attempts == 1 {
			body = &errorAfterBody{r: strings.NewReader(""), err: streamErr}
		} else {
			body = io.NopCloser(strings.NewReader("data: {\"type\":\"message_stop\"}\n"))
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: r}, nil
	})}

	events := chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})})
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	var retryEvent *provider.StreamEvent
	var sawDone bool
	for _, e := range events {
		switch e.Type {
		case provider.StreamRetry:
			retry := e
			retryEvent = &retry
		case provider.StreamDone:
			sawDone = true
		case provider.StreamError:
			t.Fatalf("unexpected StreamError: %v", e.Error)
		}
	}
	if retryEvent == nil || !sawDone {
		t.Fatalf("retryEvent=%#v sawDone=%v, want both true", retryEvent, sawDone)
	}
	if retryEvent.RetryAttempt != 1 || retryEvent.RetryMaxAttempts != 1 || retryEvent.RetryMax != 1 || retryEvent.RetryAfterMS != 1 {
		t.Fatalf("retry metadata = %#v, want attempt=1 max=1 delay=1ms", retryEvent)
	}
}

func TestAnthropicDoesNotRetryStreamReadErrorAfterVisibleOutput(t *testing.T) {
	streamErr := errors.New("stream error: stream ID 19; INTERNAL_ERROR; received from peer")
	attempts := 0
	p := NewProviderWithModels("fake-key", "https://api.anthropic.com", []*provider.Model{{ID: "mock"}})
	p.SetRetryConfig(&provider.RetryConfig{Enabled: true, MaxRetries: 1, BaseDelayMs: 1})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       &errorAfterBody{r: strings.NewReader("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n"), err: streamErr},
			Request:    r,
		}, nil
	})}

	events := chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})})
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	var sawText, sawError bool
	for _, e := range events {
		switch e.Type {
		case provider.StreamTextDelta:
			sawText = e.TextDelta == "hello"
		case provider.StreamRetry:
			t.Fatal("unexpected StreamRetry after visible output")
		case provider.StreamError:
			sawError = true
			if e.Error == nil || !strings.Contains(e.Error.Error(), "INTERNAL_ERROR") {
				t.Fatalf("error = %v, want INTERNAL_ERROR", e.Error)
			}
		}
	}
	if !sawText || !sawError {
		t.Fatalf("sawText=%v sawError=%v, want both true", sawText, sawError)
	}
}

func TestAnthropicRetriesInStreamErrorEvent(t *testing.T) {
	attempts := 0
	p := NewProviderWithModels("fake-key", "https://api.anthropic.com", []*provider.Model{{ID: "mock"}})
	p.SetRetryConfig(&provider.RetryConfig{Enabled: true, MaxRetries: 1, BaseDelayMs: 1})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts++
		var body io.ReadCloser
		if attempts == 1 {
			body = io.NopCloser(strings.NewReader("data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n"))
		} else {
			body = io.NopCloser(strings.NewReader("data: {\"type\":\"message_stop\"}\n"))
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: r}, nil
	})}

	events := chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})})
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	var sawRetry, sawDone bool
	for _, e := range events {
		switch e.Type {
		case provider.StreamRetry:
			sawRetry = true
		case provider.StreamDone:
			sawDone = true
		case provider.StreamError:
			t.Fatalf("unexpected StreamError: %v", e.Error)
		}
	}
	if !sawRetry || !sawDone {
		t.Fatalf("sawRetry=%v sawDone=%v, want both true", sawRetry, sawDone)
	}
}

func TestAnthropicDoesNotRetryInStreamErrorEventAfterVisibleOutput(t *testing.T) {
	attempts := 0
	p := NewProviderWithModels("fake-key", "https://api.anthropic.com", []*provider.Model{{ID: "mock"}})
	p.SetRetryConfig(&provider.RetryConfig{Enabled: true, MaxRetries: 1, BaseDelayMs: 1})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts++
		body := io.NopCloser(strings.NewReader(
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n" +
				"data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n"))
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: r}, nil
	})}

	events := chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})})
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	var sawText, sawError bool
	for _, e := range events {
		switch e.Type {
		case provider.StreamTextDelta:
			sawText = e.TextDelta == "hello"
		case provider.StreamRetry:
			t.Fatal("unexpected StreamRetry after visible output")
		case provider.StreamError:
			sawError = true
			if e.Error == nil || !strings.Contains(e.Error.Error(), "overloaded_error") {
				t.Fatalf("error = %v, want overloaded_error", e.Error)
			}
		}
	}
	if !sawText || !sawError {
		t.Fatalf("sawText=%v sawError=%v, want both true", sawText, sawError)
	}
}

func TestAnthropicProviderHTTPProxy(t *testing.T) {
	p, err := NewProviderWithModelsAndProxy("fake-key", "https://api.anthropic.com", "http://127.0.0.1:7890", []*provider.Model{{ID: "m1"}})
	if err != nil {
		t.Fatalf("provider with proxy: %v", err)
	}
	transport, ok := p.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", p.client.Transport)
	}
	proxyURL, err := transport.Proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: "api.anthropic.com"}})
	if err != nil {
		t.Fatalf("proxy lookup: %v", err)
	}
	if proxyURL == nil || proxyURL.String() != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %v, want http://127.0.0.1:7890", proxyURL)
	}
}

func TestAnthropicParallelToolUseRequest(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("use the tools")},
		Tools:    []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Abort:    make(chan struct{}),
	}, bodyCh)
	if req.ToolChoice == nil || req.ToolChoice.Type != "auto" || req.ToolChoice.DisableParallelToolUse == nil || *req.ToolChoice.DisableParallelToolUse {
		t.Fatalf("tool_choice = %#v, want auto with parallel enabled", req.ToolChoice)
	}
	parallel := false
	bodyCh = make(chan string, 1)
	p = newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req = captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("use the tool")},
		Tools:    []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
		ResponseOptions: &provider.ResponseOptions{
			ParallelTools: &parallel,
		},
		Abort: make(chan struct{}),
	}, bodyCh)
	if req.ToolChoice == nil || req.ToolChoice.DisableParallelToolUse == nil || !*req.ToolChoice.DisableParallelToolUse {
		t.Fatalf("tool_choice = %#v, want parallel disabled by response option", req.ToolChoice)
	}

	falseValue := false
	bodyCh = make(chan string, 1)
	p = newMockAnthropicProvider(t, []*provider.Model{{ID: "mock", Compat: &provider.ModelCompat{SupportsParallelToolCalls: &falseValue}}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req = captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("use the tool")},
		Tools:    []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Abort:    make(chan struct{}),
	}, bodyCh)
	if req.ToolChoice != nil {
		t.Fatalf("tool_choice = %#v, want omitted for unsupported model", req.ToolChoice)
	}
	parallel = true
	bodyCh = make(chan string, 1)
	p = newMockAnthropicProvider(t, []*provider.Model{{ID: "mock", Compat: &provider.ModelCompat{SupportsParallelToolCalls: &falseValue}}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req = captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("use the tool")},
		Tools:    []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
		ResponseOptions: &provider.ResponseOptions{
			ParallelTools: &parallel,
		},
		Abort: make(chan struct{}),
	}, bodyCh)
	if req.ToolChoice != nil {
		t.Fatalf("tool_choice = %#v, want omitted even with parallel response option", req.ToolChoice)
	}
	trueValue := true
	bodyCh = make(chan string, 1)
	p = newMockAnthropicProvider(t, []*provider.Model{{ID: "mock", Compat: &provider.ModelCompat{
		SupportsParallelToolCalls: &trueValue,
		SupportsToolChoice:        &falseValue,
	}}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req = captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("use the tool")},
		Tools:    []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Abort:    make(chan struct{}),
	}, bodyCh)
	if req.ToolChoice != nil {
		t.Fatalf("tool_choice = %#v, want omitted when tool_choice is unsupported", req.ToolChoice)
	}
}

func TestMergeToolCallInputPreservesInitialOnMalformedStream(t *testing.T) {
	got := mergeToolCallInput([]byte(`{"path":"a"}`), []byte(`{"path":"b"`))
	if string(got) != `{"path":"a"}` {
		t.Fatalf("merged input = %s, want preserved initial object", got)
	}
}

func TestAnthropicStreamMultipleToolCallsWithInitialInput(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call-1","name":"read","input":{"path":"a"}}}`,
		`data: {"type":"content_block_stop","index":0}`,
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"call-2","name":"read","input":{"path":"b"}}}`,
		`data: {"type":"content_block_stop","index":1}`,
		`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}`,
	}, "\n") + "\n"
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	calls := make([]provider.ToolCallBlock, 0, 2)
	for _, event := range chatAndCollect(t, p, provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("read both")},
		Abort:    make(chan struct{}),
	}) {
		if event.Type == provider.StreamToolCall && event.ToolCall != nil {
			calls = append(calls, *event.ToolCall)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("tool call count = %d, want 2", len(calls))
	}
	if calls[0].ID != "call-1" || calls[1].ID != "call-2" {
		t.Fatalf("call IDs = %q, %q", calls[0].ID, calls[1].ID)
	}
	if string(calls[0].Arguments) != `{"path":"a"}` || string(calls[1].Arguments) != `{"path":"b"}` {
		t.Fatalf("call args = %s, %s", calls[0].Arguments, calls[1].Arguments)
	}
}

func TestAnthropicCustomHeaders(t *testing.T) {
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "claude-test"}}, "data: {\"type\":\"message_stop\"}\n", nil, func(r *http.Request) {
		if r.Header.Get("X-Custom-Header") != "custom-value" {
			t.Fatalf("X-Custom-Header = %q, want custom-value", r.Header.Get("X-Custom-Header"))
		}
		if r.Header.Get("anthropic-version") != "2024-01-01" {
			t.Fatalf("anthropic-version = %q, want 2024-01-01", r.Header.Get("anthropic-version"))
		}
	})
	p.SetHeaders(map[string]string{
		"X-Custom-Header":   "custom-value",
		"anthropic-version": "2024-01-01",
	})

	params := provider.ChatParams{
		ModelID:  "claude-test",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
		Abort:    make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}
}

func mustUsage(t *testing.T, events []provider.StreamEvent) *provider.Usage {
	t.Helper()
	for _, e := range events {
		if e.Type == provider.StreamUsage && e.Usage != nil {
			return e.Usage
		}
	}
	t.Fatal("no StreamUsage event received")
	return nil
}

func boolPtr(v bool) *bool {
	return &v
}

// ─── standard Anthropic SSE scenarios ────────────────────────────────────────

func TestConvertMessagesPreservesCacheControlOnSingleTextBlock(t *testing.T) {
	p := NewProvider("fake-key", "https://api.anthropic.com")
	p.SetCacheControlEnabled(boolPtr(true))
	msgs := p.convertMessages(provider.ChatParams{
		Messages: []provider.Message{
			{
				Role: "user",
				Contents: []provider.ContentBlock{
					{
						Type:         "text",
						Text:         "cached text",
						CacheControl: &provider.CacheControl{Type: "ephemeral"},
					},
				},
			},
		},
	})

	if len(msgs) != 1 {
		t.Fatalf("len(messages) = %d, want 1", len(msgs))
	}
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok {
		t.Fatalf("content type = %T, want []anthropicContentBlock", msgs[0].Content)
	}
	if len(blocks) != 1 {
		t.Fatalf("len(blocks) = %d, want 1", len(blocks))
	}
	if blocks[0].CacheControl == nil || blocks[0].CacheControl.Type != "ephemeral" {
		t.Fatalf("cache_control = %#v, want ephemeral", blocks[0].CacheControl)
	}
}

func TestConvertMessagesOmitsCacheControlWhenDisabled(t *testing.T) {
	p := NewProvider("fake-key", "https://api.anthropic.com")
	p.SetCacheControlEnabled(boolPtr(false))
	msgs := p.convertMessages(provider.ChatParams{
		Messages: []provider.Message{
			{
				Role: "user",
				Contents: []provider.ContentBlock{
					{
						Type:         "text",
						Text:         "cached text",
						CacheControl: &provider.CacheControl{Type: "ephemeral"},
					},
				},
			},
		},
	})

	if got, ok := msgs[0].Content.(string); !ok || got != "cached text" {
		t.Fatalf("content = %#v (%T), want simple text", msgs[0].Content, msgs[0].Content)
	}
}

func TestChatRequestPreservesCacheControlOnSingleTextBlock(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "claude-test"}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.SetCacheControlEnabled(boolPtr(true))
	params := provider.ChatParams{
		ModelID: "claude-test",
		Messages: []provider.Message{
			{
				Role: "user",
				Contents: []provider.ContentBlock{
					{
						Type:         "text",
						Text:         "cached text",
						CacheControl: &provider.CacheControl{Type: "ephemeral"},
					},
				},
			},
		},
		Abort: make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if len(req.Messages) != 1 {
		t.Fatalf("len(messages) = %d, want 1", len(req.Messages))
	}
	rawContent, err := json.Marshal(req.Messages[0].Content)
	if err != nil {
		t.Fatalf("marshal content: %v", err)
	}
	var blocks []anthropicContentBlock
	if err := json.Unmarshal(rawContent, &blocks); err != nil {
		t.Fatalf("content is not a block array: %v\ncontent: %s", err, rawContent)
	}
	if len(blocks) != 1 {
		t.Fatalf("len(blocks) = %d, want 1", len(blocks))
	}
	if blocks[0].CacheControl == nil || blocks[0].CacheControl.Type != "ephemeral" {
		t.Fatalf("cache_control = %#v, want ephemeral", blocks[0].CacheControl)
	}
}

func TestChatRequestUsesExplicitMaxTokens(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "claude-test"}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID:   "claude-test",
		Messages:  []provider.Message{provider.NewUserMessage("hi")},
		MaxTokens: 4096,
		Abort:     make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	if req.MaxTokens == nil || *req.MaxTokens != 4096 {
		t.Fatalf("MaxTokens = %#v, want 4096", req.MaxTokens)
	}
}

func TestChatRequestExplicitZeroMaxTokensFallsBackToDefault(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "claude-test", MaxTokensSet: true}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID:  "claude-test",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
		Abort:    make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var raw map[string]json.RawMessage
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &raw); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	// The Anthropic API requires max_tokens, so an explicit-zero model config
	// must fall back to the default instead of omitting the field.
	v, ok := raw["max_tokens"]
	if !ok || string(v) != "16384" {
		t.Fatalf("max_tokens = %s (present=%v), want 16384", v, ok)
	}
}

func TestChatRequestHostedWebSearchTool(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "claude-test"}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID: "claude-test",
		Messages: []provider.Message{
			provider.NewUserMessage("search the web"),
		},
		Tools: []provider.ToolDefinition{
			{Name: "web_search", Kind: "hosted", Provider: "anthropic", ProviderType: "messages"},
		},
		Abort: make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	if len(req.Tools) != 1 {
		t.Fatalf("len(tools) = %d, want 1", len(req.Tools))
	}
	if req.Tools[0].Type != "web_search_20250305" {
		t.Fatalf("tool.type = %q, want web_search_20250305", req.Tools[0].Type)
	}
	if req.Tools[0].Name != "web_search" {
		t.Fatalf("unexpected hosted tool name: %#v", req.Tools[0])
	}
}

func TestAnthropicDeepSeekHostedWebTools(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash", Reasoning: true}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID: "deepseek-flash", Messages: []provider.Message{provider.NewUserMessage("search")},
		Tools: []provider.ToolDefinition{
			{Name: provider.HostedToolWebSearch, Kind: "hosted", ProviderType: "anthropic-messages"},
			{Name: provider.HostedToolDeepSeekWebSearch, Kind: "hosted", ProviderType: "anthropic-messages"},
			{Name: provider.HostedToolDeepSeekReadURL, Kind: "hosted", ProviderType: "anthropic-messages"},
			{Name: provider.HostedToolOpenAIResponsesWebSearch, Kind: "hosted", ProviderType: "openai-responses"},
			{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`), DeferLoading: true},
			{Name: "find", Parameters: json.RawMessage(`{"type":"object"}`)},
		},
		ThinkingLevel:   provider.ThinkingOff,
		ResponseOptions: &provider.ResponseOptions{ToolChoice: &provider.ToolChoice{Type: "function", Name: "find"}},
		Abort:           make(chan struct{}),
	}, bodyCh)
	if len(req.Tools) != 4 {
		t.Fatalf("tools = %#v, want two DeepSeek server tools plus two client tools", req.Tools)
	}
	if req.Tools[0].Type != provider.HostedToolDeepSeekWebSearch || req.Tools[0].Name != provider.HostedToolDeepSeekWebSearch {
		t.Fatalf("first tool = %#v, want deepseek_web_search", req.Tools[0])
	}
	if req.Tools[1].Type != provider.HostedToolDeepSeekReadURL || req.Tools[1].Name != provider.HostedToolDeepSeekReadURL {
		t.Fatalf("second tool = %#v, want deepseek_read_url", req.Tools[1])
	}
	if req.Tools[2].Name != "read" || req.Tools[2].DeferLoading {
		t.Fatalf("client tool = %#v, want read with deferred loading disabled", req.Tools[2])
	}
	if req.Tools[3].Name != "find_files" {
		t.Fatalf("client tool = %#v, want find aliased to find_files", req.Tools[3])
	}
	for _, tool := range req.Tools {
		if tool.Name == "find" {
			t.Fatalf("tools = %#v, reserved find must not be declared", req.Tools)
		}
	}
	if req.ToolChoice == nil || req.ToolChoice.Type != "tool" || req.ToolChoice.Name != "find_files" {
		t.Fatalf("tool_choice = %#v, want forced find mapped to find_files", req.ToolChoice)
	}
}

func TestConvertMessagesAnthropicPreservesRawReplayBlocks(t *testing.T) {
	p := NewProvider("fake-key", "https://api.anthropic.com")
	raw := json.RawMessage(`{"type":"tool_reference","tool_name":"read"}`)
	msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
		Role: "assistant",
		Contents: []provider.ContentBlock{{
			Type:         "tool_reference",
			Raw:          raw,
			CacheControl: &provider.CacheControl{Type: "ephemeral"},
		}},
	}}})
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok || len(blocks) != 1 {
		t.Fatalf("content = %#v, want one raw replay block", msgs[0].Content)
	}
	encoded, err := json.Marshal(blocks[0])
	if err != nil {
		t.Fatalf("marshal block: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode block: %v", err)
	}
	if decoded["type"] != "tool_reference" || decoded["tool_name"] != "read" {
		t.Fatalf("block = %s, want preserved raw fields", encoded)
	}
}

func TestConvertMessagesAnthropicToolResultEmptyContentFallback(t *testing.T) {
	p := NewProvider("fake-key", "https://api.anthropic.com")
	msgs := p.convertMessages(provider.ChatParams{
		Messages: []provider.Message{
			provider.NewToolResultMessage("toolu_1", "bash", "", false),
		},
	})

	if len(msgs) != 1 {
		t.Fatalf("len(messages) = %d, want 1", len(msgs))
	}
	if msgs[0].Role != "user" {
		t.Fatalf("role = %q, want user", msgs[0].Role)
	}
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok {
		t.Fatalf("content type = %T, want []anthropicContentBlock", msgs[0].Content)
	}
	if len(blocks) != 1 {
		t.Fatalf("len(blocks) = %d, want 1", len(blocks))
	}
	if blocks[0].Type != "tool_result" {
		t.Fatalf("block type = %q, want tool_result", blocks[0].Type)
	}
	if blocks[0].ToolUseID != "toolu_1" {
		t.Fatalf("tool_use_id = %q, want toolu_1", blocks[0].ToolUseID)
	}
	if blocks[0].Content != "Tool completed with no output." {
		t.Fatalf("content = %#v, want fallback text", blocks[0].Content)
	}
}

func TestConvertMessagesAnthropicGroupsConsecutiveToolResults(t *testing.T) {
	p := NewProvider("fake-key", "https://api.anthropic.com")
	msgs := p.convertMessages(provider.ChatParams{
		Messages: []provider.Message{
			provider.NewToolResultMessage("toolu_1", "read", "first", false),
			provider.NewToolResultMessageWithContents("toolu_2", "screenshot", "image result", []provider.ContentBlock{
				{Type: "text", Text: "second"},
				{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "abc123"}},
			}, false),
			provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "done"}}),
		},
	})

	if len(msgs) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(msgs))
	}
	if msgs[0].Role != "user" {
		t.Fatalf("role = %q, want user", msgs[0].Role)
	}
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok {
		t.Fatalf("content type = %T, want []anthropicContentBlock", msgs[0].Content)
	}
	if len(blocks) != 3 {
		t.Fatalf("len(blocks) = %d, want 3", len(blocks))
	}
	if blocks[0].Type != "tool_result" || blocks[0].ToolUseID != "toolu_1" || blocks[0].Content != "first" {
		t.Fatalf("first block = %#v, want first tool_result", blocks[0])
	}
	if blocks[1].Type != "tool_result" || blocks[1].ToolUseID != "toolu_2" || blocks[1].Content != "second" {
		t.Fatalf("second block = %#v, want second tool_result", blocks[1])
	}
	if blocks[2].Type != "image" || blocks[2].Source == nil {
		t.Fatalf("third block = %#v, want top-level image block after tool results", blocks[2])
	}
	image, ok := blocks[2].Source.(*anthropicImage)
	if !ok || image.Data != "abc123" {
		t.Fatalf("third block = %#v, want image data abc123", blocks[2])
	}
}

func TestConvertMessagesAnthropicDeepSeekToolResultImageInsideContent(t *testing.T) {
	p := NewProvider("fake-key", "https://api.deepseek.com/anthropic")
	msgs := p.convertMessages(provider.ChatParams{
		Messages: []provider.Message{
			provider.NewToolResultMessage("toolu_1", "read", "first", false),
			provider.NewToolResultMessageWithContents("toolu_2", "screenshot", "image result", []provider.ContentBlock{
				{Type: "text", Text: "second"},
				{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "abc123"}},
			}, false),
		},
	})
	if len(msgs) != 1 {
		t.Fatalf("len(messages) = %d, want 1", len(msgs))
	}
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok || len(blocks) != 2 {
		t.Fatalf("content = %#v, want two tool_result blocks", msgs[0].Content)
	}
	toolContent, ok := blocks[1].Content.([]anthropicContentBlock)
	if !ok || len(toolContent) != 2 || toolContent[0].Type != "text" || toolContent[0].Text != "second" {
		t.Fatalf("second tool content = %#v, want text block plus image", blocks[1].Content)
	}
	image, ok := toolContent[1].Source.(*anthropicImage)
	if toolContent[1].Type != "image" || !ok || image.Data != "abc123" {
		t.Fatalf("second tool image = %#v, want image inside tool_result content", toolContent[1])
	}
}

func TestAnthropicThinkingFormatDeepSeek(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "deepseek-test", Reasoning: true},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.SetThinkingFormat("deepseek")
	params := provider.ChatParams{
		ModelID:       "deepseek-test",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingXHigh,
		Abort:         make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking == nil || req.Thinking.Type != "enabled" || req.Thinking.BudgetTokens != nil {
		t.Fatalf("thinking = %#v, want enabled without budget_tokens", req.Thinking)
	}
	if req.OutputConfig == nil || req.OutputConfig.Effort != "high" {
		t.Fatalf("output_config = %#v, want effort high", req.OutputConfig)
	}
}

func TestAnthropicThinkingOnlyOffSendsDisabled(t *testing.T) {
	// A DeepSeek deployment configured with thinkingFormat "thinking-only" uses
	// the plain switch without an effort field, so an explicit off must still
	// send the disabled switch instead of silently leaving thinking on.
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "deepseek-test", Reasoning: true},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.SetThinkingFormat("thinking-only")
	for range p.Chat(context.Background(), provider.ChatParams{
		ModelID:       "deepseek-test",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingOff,
		Abort:         make(chan struct{}),
	}) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking == nil || req.Thinking.Type != "disabled" {
		t.Fatalf("thinking = %#v, want disabled", req.Thinking)
	}
	if req.OutputConfig != nil {
		t.Fatalf("output_config = %#v, want omitted when thinking is disabled", req.OutputConfig)
	}
}

func TestAnthropicDeepSeekReasoningEffortMappings(t *testing.T) {
	cases := []struct {
		level provider.ThinkingLevel
		want  string
	}{
		{provider.ThinkingMinimal, "low"},
		{provider.ThinkingLow, "low"},
		{provider.ThinkingMedium, "high"},
		{provider.ThinkingHigh, "high"},
		{provider.ThinkingXHigh, "high"},
		{provider.ThinkingMax, "max"},
	}
	for _, tc := range cases {
		if got := deepseekReasoningEffort(tc.level); got != tc.want {
			t.Errorf("deepseekReasoningEffort(%q) = %q, want %q", tc.level, got, tc.want)
		}
	}
}

func TestAnthropicThinkingFormatDeepSeekOffSendsDisabled(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "deepseek-test", Reasoning: true},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.SetThinkingFormat("deepseek")
	for range p.Chat(context.Background(), provider.ChatParams{
		ModelID:       "deepseek-test",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingOff,
		Abort:         make(chan struct{}),
	}) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking == nil || req.Thinking.Type != "disabled" {
		t.Fatalf("thinking = %#v, want disabled", req.Thinking)
	}
	if req.OutputConfig != nil {
		t.Fatalf("output_config = %#v, want omitted when thinking is disabled", req.OutputConfig)
	}
}

func TestAnthropicThinkingFormatDeepSeekHigh(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "deepseek-v4-pro", Reasoning: true},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.SetThinkingFormat("deepseek")
	params := provider.ChatParams{
		ModelID:       "deepseek-v4-pro",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingHigh,
		Abort:         make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking == nil || req.Thinking.Type != "enabled" {
		t.Fatalf("thinking = %#v, want enabled", req.Thinking)
	}
	if req.OutputConfig == nil || req.OutputConfig.Effort != "high" {
		t.Fatalf("output_config = %#v, want effort high", req.OutputConfig)
	}
}

func TestAnthropicThinkingOmittedForNonReasoningModel(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "claude-opus-test", Reasoning: false},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID:       "claude-opus-test",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingMedium,
		Abort:         make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking != nil {
		t.Fatalf("thinking = %#v, want nil for non-reasoning model", req.Thinking)
	}
	if req.OutputConfig != nil {
		t.Fatalf("output_config = %#v, want nil for non-reasoning model", req.OutputConfig)
	}
}

func TestAnthropicThinkingAdaptiveForOpus47(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "claude-opus-4-7", Reasoning: true},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID:       "claude-opus-4-7",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingHigh,
		Abort:         make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}

	if req.Thinking == nil || req.Thinking.Type != "adaptive" || req.Thinking.BudgetTokens != nil {
		t.Fatalf("thinking = %#v, want adaptive without budget_tokens", req.Thinking)
	}
	if req.OutputConfig == nil || req.OutputConfig.Effort != "high" {
		t.Fatalf("output_config = %#v, want effort high", req.OutputConfig)
	}
}

func TestAnthropicThinkingAdaptiveFromModelCompat(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "custom-adaptive", Reasoning: true, Compat: &provider.ModelCompat{ForceAdaptiveThinking: true}},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	params := provider.ChatParams{
		ModelID:       "custom-adaptive",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingMedium,
		Abort:         make(chan struct{}),
	}
	for range p.Chat(context.Background(), params) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	if req.Thinking == nil || req.Thinking.Type != "adaptive" {
		t.Fatalf("thinking = %#v, want adaptive", req.Thinking)
	}
	if req.OutputConfig == nil || req.OutputConfig.Effort != "medium" {
		t.Fatalf("output_config = %#v, want effort medium", req.OutputConfig)
	}
}

func TestAnthropicThinkingAdaptiveOffSendsDisabled(t *testing.T) {
	// Adaptive third-party models think by default when the thinking field is
	// omitted, so an explicit off must send the disabled switch.
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{
		{ID: "MiniMax-M3.1-Flash", Reasoning: true, Compat: &provider.ModelCompat{ThinkingFormat: "adaptive"}},
	}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	for range p.Chat(context.Background(), provider.ChatParams{
		ModelID:       "MiniMax-M3.1-Flash",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingOff,
		Abort:         make(chan struct{}),
	}) {
	}

	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	if req.Thinking == nil || req.Thinking.Type != "disabled" {
		t.Fatalf("thinking = %#v, want disabled", req.Thinking)
	}
	if req.OutputConfig != nil {
		t.Fatalf("output_config = %#v, want omitted when thinking is disabled", req.OutputConfig)
	}
}

// TestAnthropicCache_FirstTurn: cache is created for the first time.
// message_start carries cache_creation_input_tokens; no cache_read yet.
func TestAnthropicCache_FirstTurn(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"content\":[],\"stop_reason\":null,\"usage\":{\"input_tokens\":1000,\"output_tokens\":0,\"cache_creation_input_tokens\":5000,\"cache_read_input_tokens\":0}}}\n" +
		"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello\"}}\n" +
		"data: {\"type\":\"content_block_stop\",\"index\":0}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":10}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	if u.Input != 1000 {
		t.Errorf("Input = %d, want 1000", u.Input)
	}
	if u.Output != 10 {
		t.Errorf("Output = %d, want 10", u.Output)
	}
	if u.CacheRead != 0 {
		t.Errorf("CacheRead = %d, want 0", u.CacheRead)
	}
	if u.CacheWrite != 5000 {
		t.Errorf("CacheWrite = %d, want 5000", u.CacheWrite)
	}
	if u.TotalTokens != 6010 {
		t.Errorf("TotalTokens = %d, want 6010", u.TotalTokens)
	}
	if got, want := u.CacheInfo(), "CacheWrite: 5000"; got != want {
		t.Errorf("CacheInfo() = %q, want %q", got, want)
	}
}

// TestAnthropicCache_CachedTurn: subsequent turn where the cache is hit.
// message_start carries cache_read_input_tokens; no cache_creation.
func TestAnthropicCache_CachedTurn(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_2\",\"content\":[],\"stop_reason\":null,\"usage\":{\"input_tokens\":1000,\"output_tokens\":0,\"cache_creation_input_tokens\":0,\"cache_read_input_tokens\":750}}}\n" +
		"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"World\"}}\n" +
		"data: {\"type\":\"content_block_stop\",\"index\":0}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":15}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	if u.Input != 1000 {
		t.Errorf("Input = %d, want 1000", u.Input)
	}
	if u.Output != 15 {
		t.Errorf("Output = %d, want 15", u.Output)
	}
	if u.CacheRead != 750 {
		t.Errorf("CacheRead = %d, want 750", u.CacheRead)
	}
	if u.CacheWrite != 0 {
		t.Errorf("CacheWrite = %d, want 0", u.CacheWrite)
	}
	if u.TotalTokens != 1765 {
		t.Errorf("TotalTokens = %d, want 1765", u.TotalTokens)
	}
	if got, want := u.CacheInfo(), "Cache: 43%"; got != want {
		t.Errorf("CacheInfo() = %q, want %q", got, want)
	}
}

// TestAnthropicCache_NoCache: turn with no cache activity at all.
func TestAnthropicCache_NoCache(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_3\",\"content\":[],\"stop_reason\":null,\"usage\":{\"input_tokens\":200,\"output_tokens\":0,\"cache_creation_input_tokens\":0,\"cache_read_input_tokens\":0}}}\n" +
		"data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n" +
		"data: {\"type\":\"content_block_stop\",\"index\":0}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	if u.Input != 200 {
		t.Errorf("Input = %d, want 200", u.Input)
	}
	if u.CacheRead != 0 {
		t.Errorf("CacheRead = %d, want 0", u.CacheRead)
	}
	if u.CacheWrite != 0 {
		t.Errorf("CacheWrite = %d, want 0", u.CacheWrite)
	}
	if u.TotalTokens != 205 {
		t.Errorf("TotalTokens = %d, want 205", u.TotalTokens)
	}
	if got, want := u.CacheInfo(), "Cache: 0%"; got != want {
		t.Errorf("CacheInfo() = %q, want %q", got, want)
	}
}

// ─── proxy-compatibility scenarios ───────────────────────────────────────────

// TestAnthropicCache_ProxyAllUsageInMessageDelta: some proxies send the full
// usage (including input and cache tokens) in message_delta instead of
// message_start. The parser must pick up those values.
func TestAnthropicCache_ProxyAllUsageInMessageDelta(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_4\",\"content\":[],\"stop_reason\":null}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hey\"}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":800,\"output_tokens\":20,\"cache_read_input_tokens\":600,\"cache_creation_input_tokens\":0}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	if u.Input != 800 {
		t.Errorf("Input = %d, want 800", u.Input)
	}
	if u.Output != 20 {
		t.Errorf("Output = %d, want 20", u.Output)
	}
	if u.CacheRead != 600 {
		t.Errorf("CacheRead = %d, want 600", u.CacheRead)
	}
	if u.TotalTokens != 1420 {
		t.Errorf("TotalTokens = %d, want 1420", u.TotalTokens)
	}
	if got, want := u.CacheInfo(), "Cache: 43%"; got != want {
		t.Errorf("CacheInfo() = %q, want %q", got, want)
	}
}

// TestAnthropicCache_ProxySplitUsage: message_start sets input+cache fields,
// message_delta adds output_tokens. Both contributions must merge correctly.
func TestAnthropicCache_ProxySplitUsage(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_5\",\"content\":[],\"stop_reason\":null,\"usage\":{\"input_tokens\":500,\"output_tokens\":0,\"cache_creation_input_tokens\":0,\"cache_read_input_tokens\":500}}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"OK\"}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":8}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	if u.Input != 500 {
		t.Errorf("Input = %d, want 500", u.Input)
	}
	if u.Output != 8 {
		t.Errorf("Output = %d, want 8", u.Output)
	}
	if u.CacheRead != 500 {
		t.Errorf("CacheRead = %d, want 500", u.CacheRead)
	}
	if u.TotalTokens != 1008 {
		t.Errorf("TotalTokens = %d, want 1008", u.TotalTokens)
	}
	// 500/(500+500) = 50%
	if got, want := u.CacheInfo(), "Cache: 50%"; got != want {
		t.Errorf("CacheInfo() = %q, want %q", got, want)
	}
}

// TestAnthropicCache_FinalUsageWinsOnConflict: DeepSeek documents the final
// message_delta usage as authoritative, so it must replace message_start
// values rather than preserve the first seen value.
func TestAnthropicCache_FinalUsageWinsOnConflict(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_6\",\"content\":[],\"stop_reason\":null,\"usage\":{\"input_tokens\":1000,\"output_tokens\":1,\"cache_creation_input_tokens\":0,\"cache_read_input_tokens\":750}}}\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Done\"}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":999,\"output_tokens\":12,\"cache_read_input_tokens\":800}}\n" +
		"data: {\"type\":\"message_stop\"}\n"

	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash"}}, sse, nil, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))

	// Final message_delta values win and are not summed with message_start.
	if u.Input != 999 {
		t.Errorf("Input = %d, want 999 (final message_delta wins)", u.Input)
	}
	if u.CacheRead != 800 {
		t.Errorf("CacheRead = %d, want 800 (final message_delta wins)", u.CacheRead)
	}
	if u.Output != 12 {
		t.Errorf("Output = %d, want final output 12", u.Output)
	}
	if u.TotalTokens != 1811 {
		t.Errorf("TotalTokens = %d, want 1811", u.TotalTokens)
	}
}

func TestAnthropicFinalUsageExplicitZeroOverridesMessageStart(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg\",\"content\":[],\"usage\":{\"input_tokens\":1000,\"output_tokens\":2,\"cache_read_input_tokens\":750}}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":0,\"output_tokens\":0,\"cache_read_input_tokens\":0,\"cache_creation_input_tokens\":0}}\n" +
		"data: {\"type\":\"message_stop\"}\n"
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash"}}, sse, nil, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))
	if u.Input != 0 || u.Output != 0 || u.CacheRead != 0 || u.CacheWrite != 0 || u.TotalTokens != 0 {
		t.Fatalf("usage = %#v, want final explicit zeros", u)
	}
}

func TestAnthropicNonDeepSeekUsageIgnoresZeroPlaceholders(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg\",\"content\":[],\"usage\":{\"input_tokens\":1000,\"output_tokens\":2,\"cache_read_input_tokens\":750}}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":0,\"output_tokens\":12,\"cache_read_input_tokens\":0,\"cache_creation_input_tokens\":0}}\n" +
		"data: {\"type\":\"message_stop\"}\n"
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))
	if u.Input != 1000 || u.Output != 12 || u.CacheRead != 750 || u.CacheWrite != 0 {
		t.Fatalf("usage = %#v, want message_start input/cache preserved", u)
	}
}

func TestAnthropicServerToolUsageUsesFinalMessageDelta(t *testing.T) {
	sse := "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg\",\"content\":[]}}\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":12,\"output_tokens\":4,\"server_tool_use\":{\"web_search_requests\":2,\"tool_search\":1}}}\n" +
		"data: {\"type\":\"message_stop\"}\n"
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}}, sse, nil, nil)
	u := mustUsage(t, chatAndCollect(t, p, provider.ChatParams{Messages: []provider.Message{provider.NewUserMessage("hi")}, Abort: make(chan struct{})}))
	if u.ServerToolUse == nil || u.ServerToolUse.WebSearchRequests != 2 || u.ServerToolUse.ToolSearch != 1 {
		t.Fatalf("ServerToolUse = %#v, want 2 web searches and 1 successful tool search", u.ServerToolUse)
	}
}

func TestAnthropicNamelessErrorFrameKeepsDiagnostic(t *testing.T) {
	stream := "data: {\"error\":{\"message\":\"等待生成开始超时\"}}\n"
	events := make(chan provider.StreamEvent, 8)
	visible, err := new(Provider).parseSSE(context.Background(), strings.NewReader(stream), events, provider.ChatParams{})
	if visible {
		t.Fatal("nameless error frame must not count as visible output")
	}
	if err == nil || !strings.Contains(err.Error(), "等待生成开始超时") {
		t.Fatalf("error = %v, want the server diagnostic", err)
	}
	if !provider.IsRetryable(err, 0) {
		t.Fatalf("error = %v, want the pre-output timeout retry path", err)
	}
}

func TestAnthropicNamelessNonTimeoutErrorIsNotRetried(t *testing.T) {
	stream := "data: {\"error\":{\"message\":\"invalid tool schema\"}}\n"
	events := make(chan provider.StreamEvent, 8)
	visible, err := new(Provider).parseSSE(context.Background(), strings.NewReader(stream), events, provider.ChatParams{})
	if visible {
		t.Fatal("nameless error frame must not count as visible output")
	}
	if err == nil || !strings.Contains(err.Error(), "invalid tool schema") {
		t.Fatalf("error = %v, want the server diagnostic", err)
	}
	if provider.IsRetryable(err, 0) {
		t.Fatalf("error = %v, deterministic nameless error must not be retryable", err)
	}
}

func TestAnthropicToolChoiceMapsResponseOptions(t *testing.T) {
	tools := []provider.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}}
	cases := []struct {
		name          string
		choice        *provider.ToolChoice
		thinking      provider.ThinkingLevel
		wantType      string
		wantName      string
		wantNoControl bool
	}{
		{name: "none", choice: &provider.ToolChoice{Type: "none"}, wantType: "none", wantNoControl: true},
		{name: "auto", choice: &provider.ToolChoice{Type: "auto"}, wantType: "auto"},
		{name: "required", choice: &provider.ToolChoice{Type: "required"}, wantType: "any"},
		{name: "function", choice: &provider.ToolChoice{Type: "function", Name: "read"}, wantType: "tool", wantName: "read"},
		{name: "required while thinking falls back to auto", choice: &provider.ToolChoice{Type: "required"}, thinking: provider.ThinkingHigh, wantType: "auto"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bodyCh := make(chan string, 1)
			p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash", Reasoning: true}},
				"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
			p.baseURL = "https://api.deepseek.com/anthropic"
			p.SetThinkingFormat("deepseek")
			thinking := tc.thinking
			if thinking == "" {
				thinking = provider.ThinkingOff
			}
			req := captureAnthropicRequestBody(t, p, provider.ChatParams{
				ModelID: "deepseek-flash", Messages: []provider.Message{provider.NewUserMessage("hi")},
				Tools: tools, ThinkingLevel: thinking, Abort: make(chan struct{}),
				ResponseOptions: &provider.ResponseOptions{ToolChoice: tc.choice},
			}, bodyCh)
			if req.ToolChoice == nil || req.ToolChoice.Type != tc.wantType {
				t.Fatalf("tool_choice = %#v, want type %q", req.ToolChoice, tc.wantType)
			}
			if tc.wantName != "" && req.ToolChoice.Name != tc.wantName {
				t.Fatalf("tool_choice = %#v, want name %q", req.ToolChoice, tc.wantName)
			}
			if tc.wantNoControl && req.ToolChoice.DisableParallelToolUse != nil {
				t.Fatalf("tool_choice = %#v, none must not carry parallel controls", req.ToolChoice)
			}
		})
	}
}

func TestAnthropicDeepSeekThinkingKeepsTopP(t *testing.T) {
	temp := 0.7
	topP := 0.96
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash", Reasoning: true}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	p.SetThinkingFormat("deepseek")
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID: "deepseek-flash", Messages: []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingHigh, Temperature: &temp, TopP: &topP, Abort: make(chan struct{}),
	}, bodyCh)
	if req.Temperature != nil {
		t.Fatalf("temperature = %#v, want omitted (thinking fixes it to 1.0)", req.Temperature)
	}
	if req.TopP == nil || *req.TopP != topP {
		t.Fatalf("top_p = %#v, want %v", req.TopP, topP)
	}
}

func TestAnthropicDeepSeekDocumentSources(t *testing.T) {
	t.Run("inline text", func(t *testing.T) {
		p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
		msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
			Role: "user", Contents: []provider.ContentBlock{{Type: "file", File: &provider.FileContent{Data: "aGVsbG8=", MimeType: "text/plain", Title: "notes"}}},
		}}})
		blocks := msgs[0].Content.([]anthropicContentBlock)
		if len(blocks) != 1 || blocks[0].Type != "document" {
			t.Fatalf("blocks = %#v, want one document", blocks)
		}
		src, ok := blocks[0].Source.(*anthropicDocumentSource)
		if !ok || src.Type != "text" || src.Data != "hello" || blocks[0].Title != "notes" {
			t.Fatalf("document = %#v source=%#v, want decoded text source", blocks[0], blocks[0].Source)
		}
	})
	t.Run("files api reference", func(t *testing.T) {
		p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
		msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
			Role: "user", Contents: []provider.ContentBlock{{Type: "file", File: &provider.FileContent{ID: "file_123", MimeType: "application/pdf"}}},
		}}})
		blocks := msgs[0].Content.([]anthropicContentBlock)
		src, ok := blocks[0].Source.(*anthropicDocumentSource)
		if blocks[0].Type != "document" || !ok || src.Type != "file" || src.FileID != "file_123" {
			t.Fatalf("document = %#v source=%#v, want Files API reference", blocks[0], blocks[0].Source)
		}
	})
	t.Run("unrepresentable deepseek file stays text", func(t *testing.T) {
		p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
		msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
			Role: "user", Contents: []provider.ContentBlock{{Type: "file", File: &provider.FileContent{URL: "https://example.test/report.pdf", MimeType: "application/pdf"}}},
		}}})
		text, ok := msgs[0].Content.(string)
		if !ok || !strings.Contains(text, "document unavailable") {
			t.Fatalf("content = %#v, want explicit placeholder text", msgs[0].Content)
		}
	})
}

func TestAnthropicDeepSeekAssistantImageReplaced(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
	msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
		Role: "assistant", Contents: []provider.ContentBlock{{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "aW1n"}}},
	}}})
	text, ok := msgs[0].Content.(string)
	if !ok || text != "[Unsupported Image]" {
		t.Fatalf("content = %#v, want [Unsupported Image] placeholder", msgs[0].Content)
	}
}

func TestAnthropicDeepSeekRequestExtensions(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash", Reasoning: true}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:       "deepseek-flash",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		StopSequences: []string{"END", ""},
		UserID:        "user-123",
		SafetyCheck:   "high",
		Abort:         make(chan struct{}),
	}, bodyCh)
	if len(req.StopSequences) != 1 || req.StopSequences[0] != "END" {
		t.Fatalf("stop_sequences = %#v, want [END]", req.StopSequences)
	}
	if req.Metadata == nil || req.Metadata.UserID != "user-123" {
		t.Fatalf("metadata = %#v, want user_id user-123", req.Metadata)
	}
	if req.SafetyCheck == nil || req.SafetyCheck.Level != "high" {
		t.Fatalf("safety_check = %#v, want high", req.SafetyCheck)
	}
}

func TestNormalizeStopSequencesLimits(t *testing.T) {
	if _, err := normalizeStopSequences([]string{strings.Repeat("x", 513)}); err == nil {
		t.Fatal("expected the 512-byte stop-sequence limit to be enforced")
	}
	tooMany := make([]string, 17)
	for i := range tooMany {
		tooMany[i] = string(rune('a' + i))
	}
	if _, err := normalizeStopSequences(tooMany); err == nil {
		t.Fatal("expected the 16 stop-sequence count limit to be enforced")
	}
}

func TestAnthropicDeferredToolsRequireOneLoaded(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID: "mock", Messages: []provider.Message{provider.NewUserMessage("hi")},
		Tools: []provider.ToolDefinition{
			{Name: "first", Parameters: json.RawMessage(`{"type":"object"}`), DeferLoading: true},
			{Name: "second", Parameters: json.RawMessage(`{"type":"object"}`), DeferLoading: true},
		},
		Abort: make(chan struct{}),
	}, bodyCh)
	if len(req.Tools) != 2 || req.Tools[0].DeferLoading || !req.Tools[1].DeferLoading {
		t.Fatalf("tools = %#v, want first loaded and second deferred", req.Tools)
	}
}

func TestAnthropicToolReferenceAndAdditionReplay(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
	msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{
		{Role: "user", Contents: []provider.ContentBlock{{Type: "tool_reference", ToolName: "read"}}},
		{Role: "system", Contents: []provider.ContentBlock{{Type: "tool_addition", ToolName: "write"}}},
	}})
	ref := msgs[0].Content.([]anthropicContentBlock)[0]
	if ref.Type != "tool_reference" || ref.ToolName != "read" {
		t.Fatalf("tool reference = %#v", ref)
	}
	addition := msgs[1].Content.([]anthropicContentBlock)[0]
	if addition.Type != "tool_addition" || addition.Tool == nil || addition.Tool.Type != "tool_reference" || addition.Tool.ToolName != "write" {
		t.Fatalf("tool addition = %#v", addition)
	}
	body, err := json.Marshal(addition)
	if err != nil || !strings.Contains(string(body), `"tool_name":"write"`) {
		t.Fatalf("tool addition JSON = %s err=%v", body, err)
	}
}

func TestAnthropicToolResultCarriesToolReference(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
	msg := provider.Message{Role: "toolResult", ToolCallID: "call-1", Contents: []provider.ContentBlock{
		{Type: "text", Text: "loaded"},
		{Type: "tool_reference", ToolName: "read"},
	}}
	block, _ := p.convertToolResultMessage(msg, false)
	content, ok := block.Content.([]anthropicContentBlock)
	if !ok || len(content) != 2 || content[1].Type != "tool_reference" || content[1].ToolName != "read" {
		t.Fatalf("tool_result content = %#v, want text plus tool_reference", block.Content)
	}
}

func TestAnthropicServerToolBlockReplayKeepsStreamedInput(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srvtoolu_1","name":"web_search","caller":{"type":"direct"}}}`,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"python\"}"}}`,
		`data: {"type":"content_block_stop","index":1}`,
		`data: {"type":"message_stop"}`,
	}, "\n") + "\n"
	events := make(chan provider.StreamEvent, 16)
	visible, err := new(Provider).parseSSE(context.Background(), strings.NewReader(sse), events, provider.ChatParams{})
	if err != nil || !visible {
		t.Fatalf("visible=%v err=%v", visible, err)
	}
	close(events)
	var replay *provider.ContentBlock
	for event := range events {
		if event.Type == provider.StreamReplayBlock && event.ReplayBlock != nil && event.ReplayBlock.Type == "server_tool_use" {
			replay = event.ReplayBlock
		}
	}
	if replay == nil {
		t.Fatal("missing server_tool_use replay block")
	}
	var raw map[string]any
	if err := json.Unmarshal(replay.Raw, &raw); err != nil {
		t.Fatalf("replay raw = %s: %v", replay.Raw, err)
	}
	if raw["id"] != "srvtoolu_1" || raw["name"] != "web_search" {
		t.Fatalf("replay raw = %s, want original id/name", replay.Raw)
	}
	input, ok := raw["input"].(map[string]any)
	if !ok || input["query"] != "python" {
		t.Fatalf("replay input = %#v, want streamed query", raw["input"])
	}

	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
	messages := p.convertMessages(provider.ChatParams{Messages: []provider.Message{
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "server_tool_use", Raw: replay.Raw}}),
	}})
	body, err := json.Marshal(messages)
	if err != nil || !strings.Contains(string(body), `"type":"server_tool_use"`) || !strings.Contains(string(body), `"id":"srvtoolu_1"`) {
		t.Fatalf("replayed request = %s err=%v", body, err)
	}
}

func TestMissingMessageStop(t *testing.T) {
	stream := `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"partial"}}`
	events := make(chan provider.StreamEvent, 8)
	visible, err := new(Provider).parseSSE(context.Background(), strings.NewReader(stream), events, provider.ChatParams{})
	if !visible || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("visible=%v err=%v", visible, err)
	}
}

func TestManualThinkingBudgetFitsOutputLimit(t *testing.T) {
	body := make(chan string, 1)
	adapter := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock", Reasoning: true}}, "data: {\"type\":\"message_stop\"}\n", body, nil)
	params := provider.ChatParams{ModelID: "mock", MaxTokens: 1025, ThinkingLevel: provider.ThinkingHigh}
	request := captureAnthropicRequestBody(t, adapter, params, body)
	if request.Thinking == nil || request.Thinking.BudgetTokens == nil || *request.Thinking.BudgetTokens != 1024 {
		t.Fatalf("unexpected manual thinking budget: %#v", request.Thinking)
	}
	params.MaxTokens = 1024
	events := chatAndCollect(t, adapter, params)
	if len(events) != 1 || events[0].Type != provider.StreamError {
		t.Fatalf("expected local validation error, got %v", events)
	}
}

func TestRedactedThinkingReplay(t *testing.T) {
	stream := `data: {"type":"content_block_start","content_block":{"type":"redacted_thinking","data":"opaque"}}
data: {"type":"content_block_stop"}
data: {"type":"message_stop"}`
	events := make(chan provider.StreamEvent, 8)
	adapter := NewProvider("mock", "")
	if _, err := adapter.parseSSE(context.Background(), strings.NewReader(stream), events, provider.ChatParams{}); err != nil {
		t.Fatal(err)
	}
	close(events)
	for event := range events {
		if event.ReplayBlock != nil {
			messages := adapter.convertMessages(provider.ChatParams{Messages: []provider.Message{provider.NewAssistantMessage([]provider.ContentBlock{*event.ReplayBlock})}})
			wire, err := json.Marshal(messages[0].Content)
			if err != nil || string(wire) != `[{"data":"opaque","type":"redacted_thinking"}]` {
				t.Fatalf("unexpected replay %s: %v", wire, err)
			}
			return
		}
	}
	t.Fatal("missing replay block")
}

// ─── sampling params suppression ─────────────────────────────────────────────

func captureAnthropicRequestBody(t *testing.T, p *Provider, params provider.ChatParams, bodyCh <-chan string) anthropicRequest {
	t.Helper()
	chatAndCollect(t, p, params)
	var req anthropicRequest
	select {
	case body := <-bodyCh:
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal request body: %v\nbody: %s", err, body)
		}
	default:
		t.Fatal("no request body captured")
	}
	return req
}

func TestAnthropicThinkingDropsSamplingParams(t *testing.T) {
	temp := 0.7
	topP := 0.9
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock", Reasoning: true}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)

	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:       "mock",
		Messages:      []provider.Message{provider.NewUserMessage("hi")},
		ThinkingLevel: provider.ThinkingMedium,
		Temperature:   &temp,
		TopP:          &topP,
		Abort:         make(chan struct{}),
	}, bodyCh)

	if req.Thinking == nil {
		t.Fatal("thinking = nil, want enabled")
	}
	if req.Temperature != nil {
		t.Fatalf("temperature = %#v, want nil (dropped when thinking enabled)", *req.Temperature)
	}
	if req.TopP != nil {
		t.Fatalf("top_p = %#v, want nil (dropped when thinking enabled)", *req.TopP)
	}
}

func TestAnthropicDisableSamplingParamsCompat(t *testing.T) {
	temp := 0.7
	topP := 0.9
	disable := true
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{
		ID:     "mock",
		Compat: &provider.ModelCompat{DisableSamplingParams: &disable},
	}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)

	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:     "mock",
		Messages:    []provider.Message{provider.NewUserMessage("hi")},
		Temperature: &temp,
		TopP:        &topP,
		Abort:       make(chan struct{}),
	}, bodyCh)

	if req.Thinking != nil {
		t.Fatalf("thinking = %#v, want nil", req.Thinking)
	}
	if req.Temperature != nil {
		t.Fatalf("temperature = %#v, want nil (DisableSamplingParams)", *req.Temperature)
	}
	if req.TopP != nil {
		t.Fatalf("top_p = %#v, want nil (DisableSamplingParams)", *req.TopP)
	}
}

func TestAnthropicSamplingParamsDroppedByDefault(t *testing.T) {
	temp := 0.7
	topP := 0.9
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "mock"}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)

	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:     "mock",
		Messages:    []provider.Message{provider.NewUserMessage("hi")},
		Temperature: &temp,
		TopP:        &topP,
		Abort:       make(chan struct{}),
	}, bodyCh)

	if req.Temperature != nil {
		t.Fatalf("temperature = %#v, want nil (disabled by default)", *req.Temperature)
	}
	if req.TopP != nil {
		t.Fatalf("top_p = %#v, want nil (disabled by default)", *req.TopP)
	}
}

func TestAnthropicSamplingParamsPassThrough(t *testing.T) {
	temp := 0.7
	topP := 0.9
	allow := false
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{
		ID:     "mock",
		Compat: &provider.ModelCompat{DisableSamplingParams: &allow},
	}}, "data: {\"type\":\"message_stop\"}\n", bodyCh, nil)

	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:     "mock",
		Messages:    []provider.Message{provider.NewUserMessage("hi")},
		Temperature: &temp,
		TopP:        &topP,
		Abort:       make(chan struct{}),
	}, bodyCh)

	if req.Temperature == nil || *req.Temperature != temp {
		t.Fatalf("temperature = %#v, want %v", req.Temperature, temp)
	}
	if req.TopP == nil || *req.TopP != topP {
		t.Fatalf("top_p = %#v, want %v", req.TopP, topP)
	}
}

func TestConvertMessagesReplacesAudioVideoWithPlaceholder(t *testing.T) {
	p := &Provider{}
	msgs := p.convertMessages(provider.ChatParams{Messages: []provider.Message{{
		Role: "user",
		Contents: []provider.ContentBlock{
			{Type: "text", Text: "analyze"},
			{Type: "audio", Audio: &provider.AudioContent{MimeType: "audio/wav", Data: "YXVkaW8="}},
			{Type: "video", Video: &provider.VideoContent{MimeType: "video/mp4", Data: "dmlkZW8="}},
		},
	}}})
	if len(msgs) != 1 {
		t.Fatalf("messages = %#v", msgs)
	}
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok || len(blocks) != 3 {
		t.Fatalf("content = %#v", msgs[0].Content)
	}
	if blocks[1].Type != "text" || !strings.Contains(blocks[1].Text, "[audio unavailable:") {
		t.Fatalf("audio placeholder = %#v", blocks[1])
	}
	if blocks[2].Type != "text" || !strings.Contains(blocks[2].Text, "[video unavailable:") {
		t.Fatalf("video placeholder = %#v", blocks[2])
	}
}

func TestAnthropicDeepSeekLegacyModelIDsMapToCanonical(t *testing.T) {
	for _, legacy := range []string{"deepseek-v4-flash", "deepseek-v4-flash-vision-exp"} {
		bodyCh := make(chan string, 1)
		p := newMockAnthropicProvider(t, []*provider.Model{{ID: legacy, Reasoning: true}},
			"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
		p.baseURL = "https://api.deepseek.com/anthropic"
		req := captureAnthropicRequestBody(t, p, provider.ChatParams{
			ModelID: legacy, Messages: []provider.Message{provider.NewUserMessage("hi")},
			ThinkingLevel: provider.ThinkingLow, Abort: make(chan struct{}),
		}, bodyCh)
		if req.Model != "deepseek-flash" {
			t.Fatalf("request model = %q, want deepseek-flash for legacy %q", req.Model, legacy)
		}
	}
}

func TestAnthropicDeepSeekNativeTitle(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn","title":"北京明天天气"}}`,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")
	bodyCh := make(chan string, 1)
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", []*provider.Model{{ID: "deepseek-flash"}})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		bodyCh <- string(body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewBufferString(sse)),
			Request:    r,
		}, nil
	})}

	events := chatAndCollect(t, p, provider.ChatParams{
		Messages:     []provider.Message{provider.NewUserMessage("北京明天会下雨吗")},
		Abort:        make(chan struct{}),
		TitleEnabled: true,
	})

	var body map[string]any
	if err := json.Unmarshal([]byte(bodyChString(t, bodyCh)), &body); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	title, ok := body["title"].(map[string]any)
	if !ok || title["enabled"] != true {
		t.Fatalf("request title = %#v, want {\"enabled\":true}", body["title"])
	}

	var gotTitle string
	for _, event := range events {
		if event.Type == provider.StreamDone {
			gotTitle = event.Title
		}
	}
	if gotTitle != "北京明天天气" {
		t.Fatalf("StreamDone title = %q, want 北京明天天气", gotTitle)
	}
}

func bodyChString(t *testing.T, bodyCh <-chan string) string {
	t.Helper()
	select {
	case body := <-bodyCh:
		return body
	default:
		t.Fatal("no request body captured")
		return ""
	}
}

func TestAnthropicDeepSeekToolAliasesInHistoryAndStream(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com/anthropic", nil)
	tools := []provider.ToolDefinition{
		{Name: "find", Parameters: json.RawMessage(`{"type":"object"}`)},
		{Name: provider.HostedToolDeepSeekWebSearch, Kind: "hosted", ProviderType: "anthropic-messages"},
	}
	msgs := p.convertMessages(provider.ChatParams{
		Tools: tools,
		Messages: []provider.Message{{
			Role: "assistant",
			Contents: []provider.ContentBlock{{
				Type:     "toolCall",
				ToolCall: &provider.ToolCallBlock{ID: "call-1", Name: "find", Arguments: json.RawMessage(`{"pattern":"*.go"}`)},
			}},
		}},
	})
	blocks, ok := msgs[0].Content.([]anthropicContentBlock)
	if !ok || len(blocks) != 1 || blocks[0].Type != "tool_use" || blocks[0].Name != "find_files" {
		t.Fatalf("history content = %#v, want tool_use find_files", msgs[0].Content)
	}

	stream := "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"call-1\",\"name\":\"find_files\",\"input\":{}}}\n" +
		"data: {\"type\":\"content_block_stop\",\"index\":0}\n" +
		"data: {\"type\":\"message_stop\"}\n"
	events := make(chan provider.StreamEvent, 16)
	if _, err := p.parseSSE(context.Background(), strings.NewReader(stream), events, provider.ChatParams{Tools: tools}); err != nil {
		t.Fatalf("parseSSE: %v", err)
	}
	close(events)
	var gotName string
	for event := range events {
		if event.Type == provider.StreamToolCall && event.ToolCall != nil {
			gotName = event.ToolCall.Name
		}
	}
	if gotName != "find" {
		t.Fatalf("stream tool call name = %q, want canonical find", gotName)
	}
}

func TestAnthropicProviderRequestDefaults(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockAnthropicProvider(t, []*provider.Model{{ID: "deepseek-flash", Reasoning: true}},
		"data: {\"type\":\"message_stop\"}\n", bodyCh, nil)
	p.baseURL = "https://api.deepseek.com/anthropic"
	p.SetRequestDefaults(provider.RequestDefaults{
		StopSequences: []string{"END"},
		UserID:        "preset-user",
		SafetyCheck:   "high",
	})
	req := captureAnthropicRequestBody(t, p, provider.ChatParams{
		ModelID:  "deepseek-flash",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
		Abort:    make(chan struct{}),
	}, bodyCh)
	if len(req.StopSequences) != 1 || req.StopSequences[0] != "END" {
		t.Fatalf("stop_sequences = %#v, want preset default", req.StopSequences)
	}
	if req.Metadata == nil || req.Metadata.UserID != "preset-user" {
		t.Fatalf("metadata = %#v, want preset user id", req.Metadata)
	}
	if req.SafetyCheck == nil || req.SafetyCheck.Level != "high" {
		t.Fatalf("safety_check = %#v, want high", req.SafetyCheck)
	}
}

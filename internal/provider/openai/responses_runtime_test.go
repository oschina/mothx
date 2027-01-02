package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

func TestResponsesIsolatedToolsOnWire(t *testing.T) {
	model := &provider.Model{ID: "private", Compat: &provider.ModelCompat{
		SupportsHostedTools:       map[string]bool{"web_search": false, "code_interpreter": false, "mcp": false},
		SupportsParallelToolCalls: config.BoolPtr(false),
	}}
	bodyCh := make(chan string, 1)
	stream := `data: {"type":"response.output_item.done","item":{"id":"item1","type":"function_call","call_id":"call_1","name":"submit_checkpoint","arguments":"{\"summary\":\"partial\"}"}}
data: {"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"content_filter"}}}
data: [DONE]
`
	p := newMockOpenAIProvider(t, []*provider.Model{model}, stream, bodyCh, nil)
	p.SetUseResponsesAPI(true)
	if err := p.SetResponsesConfig(config.ResponsesConfig{
		StateMode: "conversation", Conversation: "parent", Store: config.BoolPtr(true),
		ToolControl: config.ResponsesToolControlConfig{Choice: "none", Parallel: config.BoolPtr(true), MaxCalls: 4},
		HostedTools: config.ResponsesHostedToolsConfig{
			WebSearch:       map[string]any{"type": "web_search"},
			CodeInterpreter: map[string]any{"container": map[string]any{"type": "auto"}},
			RemoteMCP:       []map[string]any{{"server_label": "remote", "server_url": "https://example.invalid/mcp"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	params := provider.ChatParams{
		ModelID: model.ID, Messages: []provider.Message{provider.NewUserMessage("summarize")},
		Tools:           []provider.ToolDefinition{{Name: "submit_checkpoint"}},
		ResponseOptions: &provider.ResponseOptions{IsolatedTools: true, SuppressConversation: true, ToolChoice: &provider.ToolChoice{Type: "required"}},
	}
	var sawCall, filtered bool
	for event := range p.Chat(context.Background(), params) {
		switch event.Type {
		case provider.StreamToolCall:
			sawCall = event.ToolCall != nil && event.ToolCall.Name == "submit_checkpoint"
		case provider.StreamDone:
			filtered = sawCall && event.StopReason == "content_filter"
		case provider.StreamError:
			t.Fatal(event.Error)
		}
	}
	if !filtered {
		t.Fatal("expected incomplete terminal status after the streamed tool call")
	}
	var body struct {
		Tools        []struct{ Type, Name string }
		Conversation string
		Choice       string `json:"tool_choice"`
		Parallel     *bool  `json:"parallel_tool_calls"`
		MaxCalls     *int   `json:"max_tool_calls"`
	}
	if err := json.Unmarshal([]byte(capturedRequestBody(t, bodyCh)), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Tools) != 1 || body.Tools[0].Type != "function" || body.Tools[0].Name != "submit_checkpoint" ||
		body.Conversation != "" || body.Choice != "required" || body.Parallel != nil || body.MaxCalls != nil {
		t.Fatalf("unexpected private request: %+v", body)
	}
	// Local replay alone should still use the parent's configured tools.
	params.ResponseOptions = &provider.ResponseOptions{SuppressConversation: true}
	if err := p.validateResponsesCapabilitiesForRequest(model, params, false); err == nil {
		t.Fatal("ordinary replay skipped validation of unsupported hosted tools")
	}
	ordinary, err := p.buildResponsesRequest(params, model.ID, model, true, false)
	if err != nil || len(ordinary.Tools) != 4 || ordinary.ToolChoice != "none" {
		t.Fatalf("ordinary replay tools=%d choice=%v err=%v", len(ordinary.Tools), ordinary.ToolChoice, err)
	}
}

func TestResponsesChatFallsBackToSynchronousWhenBackgroundCoordinatorIsUnavailable(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockOpenAIProvider(t, []*provider.Model{{ID: "responses-test"}}, "data: [DONE]\n", bodyCh, nil)
	p.SetUseResponsesAPI(true)
	if err := p.SetResponsesConfig(config.ResponsesConfig{Background: config.BoolPtr(true)}); err != nil {
		t.Fatalf("set Responses config: %v", err)
	}
	for range p.Chat(context.Background(), provider.ChatParams{
		ModelID:  "responses-test",
		Messages: []provider.Message{provider.NewUserMessage("stay available")},
		Abort:    make(chan struct{}),
	}) {
	}
	var body map[string]any
	select {
	case raw := <-bodyCh:
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
	default:
		t.Fatal("no request body captured")
	}
	if body["background"] != nil {
		t.Fatalf("background = %#v, want omitted for synchronous fallback", body["background"])
	}
	if body["stream"] != true {
		t.Fatalf("stream = %#v, want true", body["stream"])
	}
}

func TestResponsesRequestDiagnosticsDescribeLocalFieldOmissions(t *testing.T) {
	temperature := 0.4
	opts := &provider.ResponseOptions{SuppressConversation: true}
	diagnostics := responsesRequestDiagnostics(provider.ChatParams{
		Temperature:     &temperature,
		TopP:            &temperature,
		ResponseOptions: opts,
	}, responsesRequest{Reasoning: &responsesReasoning{}})
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	if diagnostics[0]["field"] != "temperature/top_p" || diagnostics[0]["reason"] != "reasoning_incompatible" {
		t.Fatalf("sampling diagnostic = %#v", diagnostics[0])
	}
	if diagnostics[1]["field"] != "conversation" || diagnostics[1]["reason"] != "remote_state_replay_fallback" {
		t.Fatalf("conversation diagnostic = %#v", diagnostics[1])
	}
}

func TestResponsesStreamEmitsHostedItemLifecycleEvents(t *testing.T) {
	bodyCh := make(chan string, 1)
	p := newMockOpenAIProvider(t, []*provider.Model{{ID: "responses-hosted"}}, string(readResponsesFixture(t, "hosted_lifecycle.sse")), bodyCh, nil)
	p.SetUseResponsesAPI(true)
	var events []provider.StreamEvent
	for event := range p.Chat(context.Background(), provider.ChatParams{ModelID: "responses-hosted", Messages: []provider.Message{provider.NewUserMessage("search")}}) {
		events = append(events, event)
	}
	var lifecycle []provider.HostedItem
	for _, event := range events {
		if event.Type == provider.StreamHostedItem && event.HostedItem != nil {
			lifecycle = append(lifecycle, *event.HostedItem)
		}
	}
	if len(lifecycle) != 2 || lifecycle[0].Status != "in_progress" || lifecycle[1].Status != "completed" || lifecycle[1].OutputIndex != 2 {
		t.Fatalf("hosted lifecycle = %#v (events=%#v)", lifecycle, events)
	}
}

func TestResponsesRunManagerStartGetAndCancel(t *testing.T) {
	postCount := 0
	cancelReceived := false

	sessionDir := t.TempDir()
	manager := session.New(t.TempDir(), sessionDir)
	if err := manager.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	p := NewProviderWithModels("test-key", "https://api.test/v1", []*provider.Model{{ID: "mock", Provider: "configured-alias"}})
	p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var response string
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			postCount++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode background request: %v", err)
			}
			if body["background"] != true {
				t.Fatalf("background request = %#v, want true", body)
			}
			if body["stream"] != false {
				t.Fatalf("background request stream = %#v, want false", body["stream"])
			}
			response = `{"id":"resp-1","status":"queued"}`
		case r.Method == http.MethodGet && r.URL.Path == "/v1/responses/resp-1":
			response = `{"id":"resp-1","status":"completed"}`
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses/resp-1/cancel":
			cancelReceived = true
			response = `{"id":"resp-1","status":"cancelling"}`
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(response)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})}
	runs := p.NewResponsesRunManager(sessionDir)

	run, err := runs.Start(context.Background(), manager.GetHeader().ID, "turn-1", provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("run in background")},
		Abort:    make(chan struct{}),
	})
	if err != nil {
		t.Fatalf("start background run: %v", err)
	}
	if run == nil || run.ResponseID != "resp-1" || run.State != "queued" {
		t.Fatalf("started run = %#v", run)
	}
	got, err := runs.Get(context.Background(), manager.GetHeader().ID, run.LocalRunID)
	if err != nil {
		t.Fatalf("get background run: %v", err)
	}
	if got == nil || got.State != "completed" || got.Provider != "configured-alias" {
		t.Fatalf("queried run = %#v", got)
	}

	run, err = runs.Start(context.Background(), manager.GetHeader().ID, "turn-2", provider.ChatParams{
		ModelID:  "mock",
		Messages: []provider.Message{provider.NewUserMessage("cancel me")},
		Abort:    make(chan struct{}),
	})
	if err != nil {
		t.Fatalf("start second background run: %v", err)
	}
	if err := runs.Cancel(context.Background(), manager.GetHeader().ID, run.LocalRunID); err != nil {
		t.Fatalf("cancel background run: %v", err)
	}
	cancelled, err := session.GetResponseRun(sessionDir, manager.GetHeader().ID, run.LocalRunID)
	if err != nil {
		t.Fatalf("read cancelled run: %v", err)
	}
	if cancelled == nil || cancelled.State != "cancelling" || !cancelled.CancelRequested {
		t.Fatalf("cancelled run = %#v", cancelled)
	}
	if postCount != 2 || !cancelReceived {
		t.Fatalf("postCount=%d cancelReceived=%v", postCount, cancelReceived)
	}
}

func TestResponsesRunManagerRejectsReplacedResponse(test *testing.T) {
	sessionDir := test.TempDir()
	manager := session.New(test.TempDir(), sessionDir)
	if err := manager.Init(); err != nil {
		test.Fatal(err)
	}
	remote := session.ResponseRun{
		SessionID: manager.GetHeader().ID, LocalRunID: "local", LocalTurnID: "turn", ResponseID: "resp-original",
		Provider: "openai", API: "openai-responses", State: "queued",
	}
	if err := session.SaveResponseRun(sessionDir, remote); err != nil {
		test.Fatal(err)
	}
	configured := NewProviderWithModels("test-key", "https://example.invalid/v1", nil)
	configured.client = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet || request.URL.Path != "/v1/responses/resp-original" {
			test.Error("unexpected upstream request")
		}
		body := `{"id":"resp-other","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"wrong answer"}]}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	if _, err := configured.NewResponsesRunManager(sessionDir).Get(test.Context(), remote.SessionID, remote.LocalRunID); err == nil {
		test.Fatal("accepted a different response ID")
	}
	stored, err := session.GetResponseRun(sessionDir, remote.SessionID, remote.LocalRunID)
	if err != nil || stored == nil || stored.ResponseID != remote.ResponseID || stored.State != remote.State {
		test.Fatalf("original response changed: %+v, %v", stored, err)
	}
	if items, err := session.ListResponseItems(sessionDir, remote.SessionID, remote.LocalTurnID); err != nil || len(items) != 0 {
		test.Fatalf("unexpected archived items: %d, %v", len(items), err)
	}
}

func TestResponsesRunManagerRejectsConflictingContinuation(test *testing.T) {
	sessionDir := test.TempDir()
	manager := session.New(test.TempDir(), sessionDir)
	if err := manager.Init(); err != nil {
		test.Fatal(err)
	}
	configured := NewProviderWithModels("test-key", "https://example.invalid/v1", []*provider.Model{{ID: "model"}})
	var posts, polls int
	configured.client = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/v1/responses":
			posts++
		case request.Method == http.MethodGet && request.URL.Path == "/v1/responses/child":
			polls++
		default:
			test.Fatal("unexpected request")
		}
		body := `{"id":"child","previous_response_id":"another-parent","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"wrong answer"}]}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	runs := configured.NewResponsesRunManager(sessionDir)
	sessionID := manager.GetHeader().ID
	previous := session.ResponseRun{SessionID: sessionID, ResponseID: "parent"}
	outputs := []provider.Message{provider.NewToolResultMessage("call", "read", "ok", false)}
	if _, err := runs.Continue(test.Context(), sessionID, "run:previous", &previous, outputs, provider.ChatParams{ModelID: "model"}); err == nil || configured.ResponseStateFallbackError(err) {
		test.Fatal("accepted or replayed a continuation for a different parent")
	}
	remote := session.ResponseRun{SessionID: sessionID, LocalRunID: "next", LocalTurnID: "run:previous", ResponseID: "child", Provider: "openai", API: "openai-responses", State: "queued"}
	if err := session.SaveResponseRun(sessionDir, remote); err != nil {
		test.Fatal(err)
	}
	stored, err := session.GetResponseRun(sessionDir, sessionID, remote.LocalRunID)
	if err != nil || stored == nil {
		test.Fatalf("read request: %v", err)
	}
	if _, err := runs.PollConfirmed(test.Context(), *stored, previous.ResponseID); err == nil {
		test.Fatal("accepted a poll response for a different parent")
	}
	remote.ResponseID = "replacement"
	if err := session.SaveResponseRun(sessionDir, remote); err != nil {
		test.Fatal(err)
	}
	if _, err := runs.PollConfirmed(test.Context(), *stored, previous.ResponseID); err == nil || posts != 1 || polls != 1 {
		test.Fatalf("polled a replaced request: %d posts, %d polls, %v", posts, polls, err)
	}
	if turn, err := session.GetResponseTurn(sessionDir, sessionID, remote.LocalTurnID); err != nil || turn != nil {
		test.Fatalf("conflicting response was archived: %v", err)
	}
}

func TestResponsesRunManagerStartUsesConfiguredRetryAndIdempotency(t *testing.T) {
	for _, tc := range []struct {
		name         string
		retryEnabled bool
		wantAttempts int
		wantError    bool
	}{
		{name: "enabled", retryEnabled: true, wantAttempts: 2},
		{name: "disabled", wantAttempts: 1, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessionDir := t.TempDir()
			manager := session.New(t.TempDir(), sessionDir)
			if err := manager.Init(); err != nil {
				t.Fatalf("init session: %v", err)
			}

			attempts := 0
			var idempotencyKey string
			p := NewProviderWithModels("test-key", "https://api.test/v1", []*provider.Model{{ID: "mock"}})
			p.SetHeaders(map[string]string{"Idempotency-Key": "configured-value-must-not-win"})
			p.SetRetryConfig(&provider.RetryConfig{Enabled: tc.retryEnabled, MaxRetries: 1, BaseDelayMs: 1})
			p.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				attempts++
				gotKey := r.Header.Get("Idempotency-Key")
				if gotKey == "" {
					t.Fatal("background start request is missing Idempotency-Key")
				}
				if gotKey == "configured-value-must-not-win" {
					t.Fatal("background start request used configured header instead of stable run id")
				}
				if idempotencyKey == "" {
					idempotencyKey = gotKey
				} else if gotKey != idempotencyKey {
					t.Fatalf("Idempotency-Key changed across retries: %q != %q", gotKey, idempotencyKey)
				}
				status := http.StatusServiceUnavailable
				body := `{"error":"temporarily unavailable"}`
				if attempts > 1 {
					status = http.StatusOK
					body = `{"id":"resp-retried","status":"queued"}`
				}
				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader(body)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			})}

			run, err := p.NewResponsesRunManager(sessionDir).Start(context.Background(), manager.GetHeader().ID, "turn-retry", provider.ChatParams{
				ModelID: "mock", Messages: []provider.Message{provider.NewUserMessage("retry in background")}, Abort: make(chan struct{}),
			})
			if tc.wantError {
				if err == nil {
					t.Fatalf("Start() error = nil, run = %#v", run)
				}
			} else if err != nil || run == nil || run.ResponseID != "resp-retried" {
				t.Fatalf("Start() run = %#v, error = %v", run, err)
			}
			if attempts != tc.wantAttempts {
				t.Fatalf("attempts = %d, want %d", attempts, tc.wantAttempts)
			}
		})
	}
}

func TestArchiveBackgroundResponsePreservesUsageAndAttachments(t *testing.T) {
	sessionDir := t.TempDir()
	response := &responsesCompletedObject{
		ID:     "resp-archive",
		Status: "completed",
		Usage:  &responsesUsage{InputTokens: 11, OutputTokens: 7, TotalTokens: 18},
		Output: []json.RawMessage{
			json.RawMessage(`{"id":"msg-archive","type":"message","content":[{"type":"output_text","annotations":[{"type":"url_citation","title":"OpenAI","url":"https://openai.com"}]}]}`),
		},
	}
	run := session.ResponseRun{SessionID: "session-archive", LocalRunID: "run-archive", LocalTurnID: "turn-archive", Provider: "openai", API: "openai-responses"}
	if err := archiveBackgroundResponse(sessionDir, run, response); err != nil {
		t.Fatalf("archive background response: %v", err)
	}
	turn, err := session.GetResponseTurn(sessionDir, run.SessionID, run.LocalTurnID)
	if err != nil || turn == nil {
		t.Fatalf("get archived response turn: turn=%#v err=%v", turn, err)
	}
	var summary struct {
		Usage       *provider.Usage       `json:"usage"`
		Attachments []provider.Attachment `json:"attachments"`
	}
	if err := json.Unmarshal(turn.ResponseSummary, &summary); err != nil {
		t.Fatalf("decode response summary: %v", err)
	}
	if summary.Usage == nil || summary.Usage.TotalTokens != 18 {
		t.Fatalf("summary usage = %#v", summary.Usage)
	}
	if len(summary.Attachments) != 1 || summary.Attachments[0].Kind != "citation" || summary.Attachments[0].URL != "https://openai.com" {
		t.Fatalf("summary attachments = %#v", summary.Attachments)
	}
}

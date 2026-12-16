package anthropic

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/ua"
)

// Provider implements the Anthropic Messages API.
type Provider struct {
	provider.BaseProvider
	apiKey  string
	baseURL string
	client  *http.Client
	headers map[string]string

	thinkingFormat      string // "", "anthropic", "deepseek", "xiaomi"
	cacheControlEnabled *bool  // nil=off (must be explicitly enabled), true=on, false=off

	// Request defaults configured on the provider preset.
	stopSequences []string
	userID        string
	safetyCheck   string

	// Retry configuration
	retryConfig *provider.RetryConfig
}

// SetRequestDefaults implements provider.RequestDefaultsProvider.
func (p *Provider) SetRequestDefaults(defaults provider.RequestDefaults) {
	p.stopSequences = append([]string(nil), defaults.StopSequences...)
	p.userID = strings.TrimSpace(defaults.UserID)
	p.safetyCheck = strings.TrimSpace(defaults.SafetyCheck)
}

// DefaultModels returns the default Anthropic model list.
func DefaultModels() []*provider.Model {
	return []*provider.Model{
		{
			ID: "claude-sonnet-4-20250514", Name: "Claude 4 Sonnet", Provider: "anthropic", Reasoning: true,
			Input: []string{"text", "image"}, Cost: provider.ModelPricing{Input: 3.0, Output: 15.0, CacheRead: 0.3, CacheWrite: 3.75},
			ContextWindow: 200000, MaxTokens: 16384,
		},
		{
			ID: "claude-3-5-sonnet-20241022", Name: "Claude 3.5 Sonnet", Provider: "anthropic",
			Input: []string{"text", "image"}, Cost: provider.ModelPricing{Input: 3.0, Output: 15.0, CacheRead: 0.3, CacheWrite: 3.75},
			ContextWindow: 200000, MaxTokens: 8192,
		},
		{
			ID: "claude-3-5-haiku-20241022", Name: "Claude 3.5 Haiku", Provider: "anthropic",
			Input: []string{"text", "image"}, Cost: provider.ModelPricing{Input: 0.8, Output: 4.0, CacheRead: 0.08, CacheWrite: 1.0},
			ContextWindow: 200000, MaxTokens: 8192,
		},
		{
			ID: "claude-3-opus-20240229", Name: "Claude 3 Opus", Provider: "anthropic",
			Input: []string{"text", "image"}, Cost: provider.ModelPricing{Input: 15.0, Output: 75.0, CacheRead: 1.5, CacheWrite: 18.75},
			ContextWindow: 200000, MaxTokens: 4096,
		},
	}
}

// NewProvider creates a new Anthropic provider with default models.
func NewProvider(apiKey, baseURL string) *Provider {
	return NewProviderWithModels(apiKey, baseURL, DefaultModels())
}

// NewProviderWithModels creates a new Anthropic provider with custom models.
func NewProviderWithModels(apiKey, baseURL string, models []*provider.Model) *Provider {
	p, err := NewProviderWithModelsAndProxy(apiKey, baseURL, "", models)
	if err != nil {
		hc, _ := provider.NewStreamHTTPClient("")
		if hc == nil {
			hc = &http.Client{}
		}
		return newProviderWithHTTPClient(apiKey, baseURL, models, hc)
	}
	return p
}

func NewProviderWithModelsAndProxy(apiKey, baseURL, proxyURL string, models []*provider.Model) (*Provider, error) {
	return NewProviderWithModelsAndOptions(apiKey, baseURL, models, provider.HTTPClientOptions{ProxyURL: proxyURL})
}

func NewProviderWithModelsAndOptions(apiKey, baseURL string, models []*provider.Model, opts provider.HTTPClientOptions) (*Provider, error) {
	client, err := provider.NewStreamHTTPClientWithOptions(opts)
	if err != nil {
		return nil, fmt.Errorf("configure http proxy: %w", err)
	}
	return newProviderWithHTTPClient(apiKey, baseURL, models, client), nil
}

func newProviderWithHTTPClient(apiKey, baseURL string, models []*provider.Model, client *http.Client) *Provider {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if apiKey == "" {
		apiKey = os.Getenv("ANTHROPIC_API_KEY")
	}
	return &Provider{
		BaseProvider: provider.NewBaseProvider("anthropic", models),
		apiKey:       apiKey,
		baseURL:      strings.TrimRight(baseURL, "/"),
		client:       client,
	}
}

// API returns the protocol/API type.
func (p *Provider) API() string {
	return "anthropic-messages"
}

// SupportsNativeTitle implements provider.NativeTitleProvider.
func (p *Provider) SupportsNativeTitle() bool {
	return provider.SupportsNativeTitleBaseURL(p.baseURL)
}

// SetThinkingFormat sets the thinking parameter format.
// "anthropic" = thinking with budget_tokens, "deepseek" = thinking with output_config,
// "xiaomi" = legacy thinking-only format.
func (p *Provider) SetThinkingFormat(format string) {
	p.thinkingFormat = format
}

// SetRetryConfig sets the retry configuration for this provider.
func (p *Provider) SetRetryConfig(cfg *provider.RetryConfig) {
	p.retryConfig = cfg
}

// SetHeaders sets custom HTTP headers applied to every provider request.
func (p *Provider) SetHeaders(headers map[string]string) {
	p.headers = cloneHeaders(headers)
}

// SetCacheControlEnabled sets whether to use cache_control markers.
// nil = off (default), true = on, false = off
func (p *Provider) SetCacheControlEnabled(enabled *bool) {
	p.cacheControlEnabled = enabled
}

// IsCacheControlEnabled returns whether cache_control markers should be used.
// Must be explicitly enabled via SetCacheControlEnabled or provider config "cacheControl": true.
// Defaults to false when not configured.
func (p *Provider) IsCacheControlEnabled() bool {
	if p.cacheControlEnabled != nil {
		return *p.cacheControlEnabled
	}
	return false
}

type anthropicRequest struct {
	Model         string                 `json:"model"`
	Messages      []anthropicMessage     `json:"messages"`
	System        interface{}            `json:"system,omitempty"` // string or []anthropicContentBlock for cache_control
	Tools         []anthropicTool        `json:"tools,omitempty"`
	ToolChoice    *anthropicToolChoice   `json:"tool_choice,omitempty"`
	MaxTokens     *int                   `json:"max_tokens,omitempty"`
	Temperature   *float64               `json:"temperature,omitempty"`
	TopP          *float64               `json:"top_p,omitempty"`
	Stream        bool                   `json:"stream"`
	Thinking      *anthropicThinking     `json:"thinking,omitempty"`
	OutputConfig  *anthropicOutputConfig `json:"output_config,omitempty"`
	Title         *anthropicTitle        `json:"title,omitempty"`
	StopSequences []string               `json:"stop_sequences,omitempty"`
	Metadata      *anthropicMetadata     `json:"metadata,omitempty"`
	SafetyCheck   *anthropicSafetyCheck  `json:"safety_check,omitempty"`
}

type anthropicMetadata struct {
	UserID string `json:"user_id"`
}

type anthropicSafetyCheck struct {
	Level string `json:"level"`
}

// anthropicTitle enables provider-native conversation-title generation for
// DeepSeek's Anthropic-compatible endpoint.
type anthropicTitle struct {
	Enabled bool `json:"enabled"`
}

// anthropicToolChoice keeps parallel tool use enabled explicitly. Anthropic
// defaults to allowing parallel tool calls, but sending the option prevents a
// compatible gateway from silently changing that default.
type anthropicToolChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse *bool  `json:"disable_parallel_tool_use,omitempty"`
}

type anthropicThinking struct {
	Type         string `json:"type"`
	BudgetTokens *int   `json:"budget_tokens,omitempty"`
	Display      string `json:"display,omitempty"`
}

type anthropicOutputConfig struct {
	Effort string `json:"effort"`
}

type anthropicMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

type anthropicCacheControl struct {
	Type string `json:"type"` // "ephemeral"
}

type anthropicContentBlock struct {
	Data         string                  `json:"data,omitempty"`
	Type         string                  `json:"type"`
	Text         string                  `json:"text,omitempty"`
	Thinking     *string                 `json:"thinking,omitempty"`
	Signature    string                  `json:"signature,omitempty"`
	Source       interface{}             `json:"source,omitempty"`
	Title        string                  `json:"title,omitempty"`
	Context      string                  `json:"context,omitempty"`
	ID           string                  `json:"id,omitempty"`
	Name         string                  `json:"name,omitempty"`
	ToolName     string                  `json:"tool_name,omitempty"`
	Tool         *anthropicContentBlock  `json:"tool,omitempty"`
	Caller       json.RawMessage         `json:"caller,omitempty"`
	Kind         string                  `json:"kind,omitempty"`
	Raw          json.RawMessage         `json:"-"`
	Input        *map[string]interface{} `json:"input,omitempty"`
	ToolUseID    string                  `json:"tool_use_id,omitempty"`
	Content      interface{}             `json:"content,omitempty"`
	IsError      bool                    `json:"is_error,omitempty"`
	CacheControl *anthropicCacheControl  `json:"cache_control,omitempty"`
}

type anthropicImage struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// MarshalJSON preserves a provider-native replay block byte-for-byte when Raw
// is set; typed fields are used for blocks MothX constructs itself.
func (b anthropicContentBlock) MarshalJSON() ([]byte, error) {
	if len(b.Raw) > 0 {
		return append([]byte(nil), b.Raw...), nil
	}
	type alias anthropicContentBlock
	return json.Marshal(alias(b))
}

// withAnthropicCacheControl attaches a cache breakpoint even to a preserved
// provider-native replay block, whose MarshalJSON would otherwise ignore typed
// fields assigned after the raw bytes were captured.
func withAnthropicCacheControl(block anthropicContentBlock, control *anthropicCacheControl) anthropicContentBlock {
	if control == nil {
		return block
	}
	if len(block.Raw) == 0 {
		block.CacheControl = control
		return block
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(block.Raw, &fields); err != nil {
		return block
	}
	encodedControl, err := json.Marshal(control)
	if err != nil {
		return block
	}
	fields["cache_control"] = encodedControl
	merged, err := json.Marshal(fields)
	if err != nil {
		return block
	}
	block.Raw = merged
	return block
}

type anthropicDocumentSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
	FileID    string `json:"file_id,omitempty"`
}

type anthropicTool struct {
	Type         string          `json:"type,omitempty"`
	Name         string          `json:"name,omitempty"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"input_schema,omitempty"`
	DeferLoading bool            `json:"defer_loading,omitempty"`
}

type anthropicResponse struct {
	Type         string                `json:"type"`
	Index        int                   `json:"index,omitempty"`
	Delta        *anthropicDelta       `json:"delta,omitempty"`
	ContentBlock *contentBlock         `json:"content_block,omitempty"`
	Message      *anthropicMsg         `json:"message,omitempty"`
	Usage        *anthropicUsage       `json:"usage,omitempty"`
	Error        *anthropicStreamError `json:"error,omitempty"`
}

type anthropicStreamError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type anthropicDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	Signature   string `json:"signature,omitempty"`
	StopReason  string `json:"stop_reason,omitempty"`
	PartialJSON string `json:"partial_json,omitempty"`
	Title       string `json:"title,omitempty"`
}

type contentBlock struct {
	Data  string          `json:"data,omitempty"`
	Type  string          `json:"type"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
	Raw   json.RawMessage `json:"-"`
}

func (b *contentBlock) UnmarshalJSON(data []byte) error {
	type alias contentBlock
	var decoded alias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*b = contentBlock(decoded)
	b.Raw = append(json.RawMessage(nil), data...)
	return nil
}

type anthropicMsg struct {
	ID         string          `json:"id"`
	Content    json.RawMessage `json:"content"`
	StopReason string          `json:"stop_reason"`
	Usage      *anthropicUsage `json:"usage"`
}

type anthropicUsage struct {
	// Pointer fields distinguish an omitted value from an explicit zero. The
	// final message_delta usage is authoritative for DeepSeek, while some
	// Anthropic-compatible gateways only report output tokens there.
	InputTokens              *int                      `json:"input_tokens"`
	OutputTokens             *int                      `json:"output_tokens"`
	CacheCreationInputTokens *int                      `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     *int                      `json:"cache_read_input_tokens"`
	ServerToolUse            *anthropicServerToolUsage `json:"server_tool_use,omitempty"`
}

type anthropicServerToolUsage struct {
	WebSearchRequests int `json:"web_search_requests"`
	ToolSearch        int `json:"tool_search"`
}

// Chat implements the streaming chat interface.
func (p *Provider) Chat(ctx context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	ch := make(chan provider.StreamEvent, 100)
	go func() {
		defer close(ch)
		if p.apiKey == "" {
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("ANTHROPIC_API_KEY not set")}
			return
		}

		modelID := params.ModelID
		if modelID == "" {
			if len(p.Models()) > 0 {
				modelID = p.Models()[0].ID
			} else {
				modelID = "claude-sonnet-4-20250514"
			}
		}
		model := p.GetModel(modelID)
		requestModelID := p.requestModelID(modelID)
		if requestModelID != modelID && model == nil {
			model = p.GetModel(requestModelID)
		}

		maxTokens := params.MaxTokens
		if maxTokens <= 0 {
			// The Anthropic Messages API requires max_tokens and rejects
			// values above the model's output limit, so an explicit zero
			// ("no output limit") cannot be honored by omission or by the
			// context window size; fall back to the default.
			maxTokens = 16384
		}
		stopSequenceInput := params.StopSequences
		if len(stopSequenceInput) == 0 {
			stopSequenceInput = p.stopSequences
		}
		stopSequences, err := normalizeStopSequences(stopSequenceInput)
		if err != nil {
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: err}
			return
		}

		reqBody := anthropicRequest{
			Model:         requestModelID,
			Messages:      p.convertMessages(params),
			Tools:         p.convertTools(params.Tools),
			Temperature:   params.Temperature,
			TopP:          params.TopP,
			Stream:        true,
			StopSequences: stopSequences,
		}
		reqBody.MaxTokens = &maxTokens
		userID := strings.TrimSpace(params.UserID)
		if userID == "" {
			userID = p.userID
		}
		if userID != "" {
			reqBody.Metadata = &anthropicMetadata{UserID: userID}
		}
		safetyCheck := params.SafetyCheck
		if strings.TrimSpace(safetyCheck) == "" {
			safetyCheck = p.safetyCheck
		}
		if p.isDeepSeekEndpoint() {
			switch strings.ToLower(strings.TrimSpace(safetyCheck)) {
			case "high":
				reqBody.SafetyCheck = &anthropicSafetyCheck{Level: "high"}
			case "", "low":
				// Omitted and low both leave the extension disabled.
			default:
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("unsupported DeepSeek safety_check level %q (use high or low)", safetyCheck)}
				return
			}
		}
		if params.TitleEnabled && p.SupportsNativeTitle() {
			reqBody.Title = &anthropicTitle{Enabled: true}
		}
		if params.SystemPrompt != "" {
			if p.IsCacheControlEnabled() {
				// Send system prompt as content block array with cache_control for prompt caching
				sysBlock := anthropicContentBlock{
					Type:         "text",
					Text:         params.SystemPrompt,
					CacheControl: &anthropicCacheControl{Type: "ephemeral"},
				}
				reqBody.System = []anthropicContentBlock{sysBlock}
			} else {
				// Send system prompt as simple string (for proxies that don't support array format)
				reqBody.System = params.SystemPrompt
			}
		}

		thinkingActive := false
		thinkingFormat := ""
		if params.ThinkingLevel != provider.ThinkingOff && model != nil && model.Reasoning {
			// Determine thinking format: explicit config > URL auto-detect > default
			thinkingActive = true
			thinkingFormat = p.thinkingFormatForModel(model)
			switch thinkingFormat {
			case "deepseek":
				reqBody.Thinking = &anthropicThinking{Type: "enabled"}
				reqBody.OutputConfig = &anthropicOutputConfig{Effort: deepseekReasoningEffort(params.ThinkingLevel)}
			case "xiaomi":
				reqBody.Thinking = &anthropicThinking{Type: "enabled"}
			case "adaptive":
				reqBody.Thinking = &anthropicThinking{Type: "adaptive", Display: "summarized"}
				reqBody.OutputConfig = &anthropicOutputConfig{Effort: anthropicAdaptiveEffort(params.ThinkingLevel)}
			default: // "anthropic" or ""
				if useAdaptiveThinking(model, modelID) {
					reqBody.Thinking = &anthropicThinking{Type: "adaptive", Display: "summarized"}
					reqBody.OutputConfig = &anthropicOutputConfig{Effort: anthropicAdaptiveEffort(params.ThinkingLevel)}
				} else {
					if maxTokens <= 1024 {
						ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("manual thinking requires max_tokens above 1024 (got %d)", maxTokens)}
						return
					}
					budget := min(thinkingBudget(params.ThinkingLevel), maxTokens-1)
					reqBody.Thinking = &anthropicThinking{Type: "enabled", BudgetTokens: &budget}
				}
			}
		} else if params.ThinkingLevel == provider.ThinkingOff && model != nil && model.Reasoning {
			switch p.thinkingFormatForModel(model) {
			case "deepseek", "thinking-only":
				// DeepSeek thinking defaults on; type=disabled is the documented
				// Anthropic-compatible off switch. "thinking-only" is the same
				// switch without an effort field, so an explicit off must still
				// send it instead of silently leaving thinking enabled.
				reqBody.Thinking = &anthropicThinking{Type: "disabled"}
			case "adaptive":
				// Adaptive third-party models (MiniMax) think by default when the
				// field is omitted, so honor an explicit off with the disabled
				// switch, mirroring DeepSeek V4.1's reasoning_effort="none".
				reqBody.Thinking = &anthropicThinking{Type: "disabled"}
			}
		}

		reqBody.ToolChoice = anthropicToolChoiceFor(model, reqBody.Tools, params.ResponseOptions, thinkingActive, p.deepSeekToolChoiceAliases(params.Tools))

		// The Anthropic API rejects temperature/top_p when thinking is enabled,
		// and some models reject sampling parameters entirely (compat flag).
		// DeepSeek is the exception: its flash model documents an effective
		// top_p in thinking mode, while temperature is fixed to 1.0.
		if thinkingActive {
			reqBody.Temperature = nil
			if thinkingFormat != "deepseek" {
				reqBody.TopP = nil
			}
		} else if provider.SamplingParamsDisabled(model) {
			reqBody.Temperature = nil
			reqBody.TopP = nil
		}

		// Build the request body once (reused across retries)
		body, err := json.Marshal(reqBody)
		if err != nil {
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("marshal: %w", err)}
			return
		}

		provider.DebugJSON("Anthropic request JSON", body)

		// Retry loop: retries only the initial HTTP connection, not the SSE stream.
		maxRetries := 0
		baseDelayMs := 2000
		if p.retryConfig != nil && p.retryConfig.Enabled {
			maxRetries = p.retryConfig.MaxRetries
			baseDelayMs = p.retryConfig.BaseDelayMs
		}

		for attempt := 0; attempt <= maxRetries; attempt++ {
			if err := ctx.Err(); err != nil {
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: err, StopReason: "aborted"}
				return
			}

			req, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/v1/messages", bytes.NewReader(body))
			if err != nil {
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("request: %w", err)}
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-api-key", p.apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
			req.Header.Set("Accept", "text/event-stream")
			req.Header.Set("User-Agent", ua.ProviderUserAgent())
			if bytes.Contains(body, []byte(`"file_id"`)) {
				// File-referenced documents require the Files API beta header on
				// DeepSeek. Other /messages fields ignore this header.
				req.Header.Set("anthropic-beta", "files-api-2025-04-14")
			}
			provider.ApplyHeaders(req, p.headers)

			resp, err := p.client.Do(req)
			if err != nil {
				if attempt < maxRetries && provider.IsRetryable(err, 0) {
					if !sendRetryEventAndWait(ctx, ch, attempt, maxRetries, baseDelayMs, err) {
						return
					}
					continue
				}
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("send: %w", err)}
				return
			}

			if resp.StatusCode != http.StatusOK {
				retryAfter, _ := provider.RetryAfterDelay(resp.Header, time.Now())
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				provider.DebugJSON("Anthropic response JSON", b)
				if attempt < maxRetries && provider.IsRetryable(fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b)), resp.StatusCode) {
					if !sendRetryEventAndWaitWithDelay(ctx, ch, attempt, maxRetries, baseDelayMs, retryAfter, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))) {
						return
					}
					continue
				}
				ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("API error %d: %s", resp.StatusCode, string(b))}
				return
			}

			streamBody := provider.NewIdleTimeoutReadCloser(resp.Body, provider.StreamIdleTimeout)
			visibleOutput, err := p.parseSSE(ctx, streamBody, ch, params)
			streamBody.Close()
			if err == nil {
				return
			}
			if attempt < maxRetries && !visibleOutput && provider.IsRetryable(err, 0) {
				if !sendRetryEventAndWait(ctx, ch, attempt, maxRetries, baseDelayMs, err) {
					return
				}
				continue
			}
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("stream read error: %w", err), StopReason: "error"}
			return
		}

		ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("all %d retry attempts exhausted", maxRetries)}
	}()
	return ch
}

func modelSupportsParallelToolCalls(model *provider.Model) bool {
	if model == nil || model.Compat == nil || model.Compat.SupportsParallelToolCalls == nil {
		return true
	}
	return *model.Compat.SupportsParallelToolCalls
}

func modelSupportsToolChoice(model *provider.Model) bool {
	if model == nil || model.Compat == nil || model.Compat.SupportsToolChoice == nil {
		return true
	}
	return *model.Compat.SupportsToolChoice
}

func anthropicToolChoiceFor(model *provider.Model, tools []anthropicTool, opts *provider.ResponseOptions, thinkingActive bool, toolAliases map[string]string) *anthropicToolChoice {
	if len(tools) == 0 || !modelSupportsParallelToolCalls(model) || !modelSupportsToolChoice(model) {
		// When compatibility metadata says explicit parallel controls or
		// tool-choice controls are unsupported, omit the entire tool_choice
		// object. Some Anthropic-compatible gateways reject tool_choice even
		// when its parallel flag is disabled.
		return nil
	}
	disableParallel := false
	if opts != nil && opts.ParallelTools != nil {
		disableParallel = !*opts.ParallelTools
	}
	choiceType := "auto"
	choiceName := ""
	if opts != nil && opts.ToolChoice != nil {
		switch opts.ToolChoice.Type {
		case "none":
			// tool_choice=none is valid with tools and is the documented way to
			// disable tool use for this turn. It has no parallel flag.
			return &anthropicToolChoice{Type: "none"}
		case "auto":
			choiceType = "auto"
		case "required", "any":
			// DeepSeek rejects any/tool while thinking is enabled. Keep the
			// request valid there instead of turning a capability preference into
			// a 400; non-thinking requests can force a tool call.
			choiceType = "any"
			if thinkingActive {
				choiceType = "auto"
			}
		case "function", "tool":
			choiceType = "tool"
			choiceName = opts.ToolChoice.Name
			if alias := toolAliases[choiceName]; alias != "" {
				choiceName = alias
			}
			available := false
			for _, tool := range tools {
				if tool.Type == "" && tool.Name == choiceName {
					available = true
					break
				}
			}
			if thinkingActive || choiceName == "" || !available {
				choiceType = "auto"
				choiceName = ""
			}
		}
	}
	return &anthropicToolChoice{Type: choiceType, Name: choiceName, DisableParallelToolUse: &disableParallel}
}

func isAnthropicReplayBlock(blockType string) bool {
	switch blockType {
	case "server_tool_use", "web_search_tool_result", "web_fetch_tool_result", "tool_search_tool_result", "tool_reference", "tool_addition":
		return true
	default:
		return false
	}
}

func mergeAnthropicBlockInput(raw, streamed []byte) []byte {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return append([]byte(nil), raw...)
	}
	streamed = bytes.TrimSpace(streamed)
	if len(streamed) == 0 {
		return append([]byte(nil), raw...)
	}
	var input json.RawMessage
	if err := json.Unmarshal(streamed, &input); err != nil {
		return append([]byte(nil), raw...)
	}
	fields["input"] = input
	merged, err := json.Marshal(fields)
	if err != nil {
		return append([]byte(nil), raw...)
	}
	return merged
}

func mergeToolCallInput(initial, streamed []byte) json.RawMessage {
	initial = bytes.TrimSpace(initial)
	streamed = bytes.TrimSpace(streamed)
	if bytes.Equal(initial, []byte("null")) {
		initial = nil
	}
	if bytes.Equal(streamed, []byte("null")) {
		streamed = nil
	}
	if len(initial) == 0 {
		if len(streamed) == 0 {
			return json.RawMessage(`{}`)
		}
		return append(json.RawMessage(nil), streamed...)
	}
	if len(streamed) == 0 {
		return append(json.RawMessage(nil), initial...)
	}

	// A few gateways include an initial object and then stream a second object.
	// Merge those objects instead of concatenating two invalid JSON documents.
	var initialObject, streamedObject map[string]any
	if json.Unmarshal(initial, &initialObject) == nil && json.Unmarshal(streamed, &streamedObject) == nil {
		for key, value := range streamedObject {
			initialObject[key] = value
		}
		if merged, err := json.Marshal(initialObject); err == nil {
			return merged
		}
	}
	// Keep the initial object when a gateway terminates the streamed fragment
	// as invalid JSON. Returning the fragment alone would discard valid input
	// already supplied in content_block_start and create an unusable call.
	if json.Unmarshal(initial, &initialObject) == nil {
		if preserved, err := json.Marshal(initialObject); err == nil {
			return preserved
		}
	}
	return append(json.RawMessage(nil), streamed...)
}

func sendRetryEventAndWait(ctx context.Context, ch chan<- provider.StreamEvent, attempt, maxRetries, baseDelayMs int, err error) bool {
	return sendRetryEventAndWaitWithDelay(ctx, ch, attempt, maxRetries, baseDelayMs, 0, err)
}

func sendRetryEventAndWaitWithDelay(ctx context.Context, ch chan<- provider.StreamEvent, attempt, maxRetries, baseDelayMs int, retryAfter time.Duration, err error) bool {
	delay := provider.RetryDelayWithJitter(attempt, baseDelayMs)
	if retryAfter > 0 {
		delay = retryAfter
	}
	ch <- provider.StreamEvent{
		Type:             provider.StreamRetry,
		RetryAttempt:     attempt + 1,
		RetryMax:         maxRetries,
		RetryMaxAttempts: maxRetries,
		RetryAfterMS:     int(delay.Milliseconds()),
		Error:            fmt.Errorf("%s", provider.FormatRetryMessage(attempt, maxRetries, delay, err)),
		RetryDetail:      provider.RetryErrorDetail(err),
	}
	select {
	case <-ctx.Done():
		ch <- provider.StreamEvent{Type: provider.StreamError, Error: ctx.Err(), StopReason: "aborted"}
		return false
	case <-time.After(delay):
		return true
	}
}

func cloneHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(headers))
	for name, value := range headers {
		cloned[name] = value
	}
	return cloned
}

func (p *Provider) parseSSE(ctx context.Context, body io.Reader, ch chan<- provider.StreamEvent, params provider.ChatParams) (bool, error) {
	reader := provider.NewSSEDataReader(body, provider.MaxSSELineBytes)

	var (
		textContent      string
		reasonContent    string
		thinkSignature   string
		blockThinking    strings.Builder
		toolCalls        []provider.ToolCallBlock
		toolCallBuffers  = make(map[int]*strings.Builder)
		toolCallInitial  = make(map[int]json.RawMessage)
		serverBlockRaw   json.RawMessage
		serverBlockInput strings.Builder
		stopReason       string
		title            string
		usage            *provider.Usage
		currentBlockType string
		toolCallIndex    int = -1
		visibleOutput    bool
		messageStopped   bool
	)

	wireAliases := p.deepSeekWireToolCallAliases(params.Tools)
	ch <- provider.StreamEvent{Type: provider.StreamStart}
	defer func() {
		provider.DebugCompleteResponse(provider.DebugResponse{
			Provider: "anthropic", API: "messages", Content: textContent, Reasoning: reasonContent,
			ToolCalls: toolCalls, StopReason: stopReason, Usage: usage,
		})
	}()

stream:
	for reader.Next() {
		select {
		case <-ctx.Done():
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: ctx.Err(), StopReason: "aborted"}
			return true, nil
		case <-params.Abort:
			ch <- provider.StreamEvent{Type: provider.StreamError, Error: fmt.Errorf("aborted"), StopReason: "aborted"}
			return true, nil
		default:
		}

		data := reader.Data()
		if strings.TrimSpace(data) == "" {
			continue
		}

		var event anthropicResponse
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return visibleOutput, fmt.Errorf("invalid SSE JSON: %w", err)
		}

		// DeepSeek documents a nameless error frame when waiting for generation
		// times out: data: {"error":{"message":"..."}} with no SSE event name
		// and no top-level type. Return it as a classifier input so the caller
		// can retry before any visible output and preserve the real diagnostic.
		if event.Type == "" {
			if event.Error != nil {
				message := anthropicStreamErrorMessage(event.Error)
				if isAnthropicStreamStartTimeoutMessage(message) {
					// DeepSeek documents a nameless error frame for the
					// wait-for-generation-start timeout. Mark it with a typed
					// sentinel so only that condition enters the retry path.
					return visibleOutput, fmt.Errorf("%w: %s", provider.ErrStreamStartTimeout, message)
				}
				return visibleOutput, fmt.Errorf("%s", message)
			}
			continue
		}

		switch event.Type {
		case "message_stop":
			messageStopped = true
			break stream
		case "message_start":
			if event.Message != nil && event.Message.Usage != nil {
				usage = applyAnthropicUsage(usage, event.Message.Usage, p.isDeepSeekEndpoint())
			}
		case "content_block_start":
			if event.ContentBlock != nil {
				currentBlockType = event.ContentBlock.Type
				serverBlockRaw = nil
				serverBlockInput.Reset()
				if isAnthropicReplayBlock(currentBlockType) {
					visibleOutput = true
					serverBlockRaw = append(json.RawMessage(nil), event.ContentBlock.Raw...)
				}
				if currentBlockType == "redacted_thinking" {
					visibleOutput = true
					ch <- provider.StreamEvent{Type: provider.StreamReplayBlock, ReplayBlock: &provider.ContentBlock{Type: currentBlockType, Data: event.ContentBlock.Data}}
				}
				if event.ContentBlock.Type == "tool_use" {
					visibleOutput = true
					toolCallIndex = len(toolCalls)
					toolCalls = append(toolCalls, provider.ToolCallBlock{ID: event.ContentBlock.ID, Name: event.ContentBlock.Name})
					toolCallBuffers[toolCallIndex] = &strings.Builder{}
					if len(event.ContentBlock.Input) > 0 && string(event.ContentBlock.Input) != "null" {
						toolCallInitial[toolCallIndex] = append(json.RawMessage(nil), event.ContentBlock.Input...)
					}
				}
			}
		case "content_block_delta":
			if event.Delta == nil {
				continue
			}
			switch event.Delta.Type {
			case "text_delta":
				visibleOutput = true
				textContent += event.Delta.Text
				ch <- provider.StreamEvent{Type: provider.StreamTextDelta, TextDelta: event.Delta.Text}
			case "thinking_delta":
				visibleOutput = true
				reasonContent += event.Delta.Thinking
				blockThinking.WriteString(event.Delta.Thinking)
				ch <- provider.StreamEvent{Type: provider.StreamThinkDelta, ThinkDelta: event.Delta.Thinking}
			case "signature_delta":
				visibleOutput = true
				thinkSignature += event.Delta.Signature
			case "input_json_delta":
				if toolCallIndex >= 0 {
					visibleOutput = true
					if buf, ok := toolCallBuffers[toolCallIndex]; ok {
						buf.WriteString(event.Delta.PartialJSON)
					}
				} else if isAnthropicReplayBlock(currentBlockType) {
					serverBlockInput.WriteString(event.Delta.PartialJSON)
				}
			}
		case "content_block_stop":
			if currentBlockType == "thinking" && thinkSignature != "" {
				visibleOutput = true
				ch <- provider.StreamEvent{Type: provider.StreamThinkSignature, ThinkSignature: thinkSignature}
				ch <- provider.StreamEvent{Type: provider.StreamReplayBlock, ReplayBlock: &provider.ContentBlock{Type: "thinking", Thinking: blockThinking.String(), Signature: thinkSignature}}
				thinkSignature = ""
			}
			if currentBlockType == "tool_use" && toolCallIndex >= 0 && toolCallIndex < len(toolCalls) {
				if buf, ok := toolCallBuffers[toolCallIndex]; ok {
					toolCalls[toolCallIndex].Arguments = mergeToolCallInput(toolCallInitial[toolCallIndex], []byte(buf.String()))
					if canonical, ok := wireAliases[toolCalls[toolCallIndex].Name]; ok {
						toolCalls[toolCallIndex].Name = canonical
					}
					visibleOutput = true
					ch <- provider.StreamEvent{Type: provider.StreamToolCall, ToolCall: &toolCalls[toolCallIndex]}
				}
			}
			if isAnthropicReplayBlock(currentBlockType) && len(serverBlockRaw) > 0 {
				raw := append([]byte(nil), serverBlockRaw...)
				if serverBlockInput.Len() > 0 {
					raw = mergeAnthropicBlockInput(raw, []byte(serverBlockInput.String()))
				}
				visibleOutput = true
				ch <- provider.StreamEvent{Type: provider.StreamReplayBlock, ReplayBlock: &provider.ContentBlock{Type: currentBlockType, Raw: raw}}
			}
			serverBlockRaw = nil
			serverBlockInput.Reset()
			toolCallIndex = -1
			blockThinking.Reset()
		case "message_delta":
			if event.Delta != nil && event.Delta.StopReason != "" {
				stopReason = event.Delta.StopReason
			}
			if event.Delta != nil && event.Delta.Title != "" {
				title = event.Delta.Title
			}
			if event.Usage != nil {
				// DeepSeek requires the final message_delta usage to be used as-is.
				// Other Anthropic-compatible gateways may serialize zero-valued
				// placeholders for fields they report only in message_start, so
				// keep the first non-zero value for those endpoints.
				usage = applyAnthropicUsage(usage, event.Usage, p.isDeepSeekEndpoint())
			}
		case "error":
			// Return the error instead of emitting a terminal StreamError so the
			// caller's retry loop can classify it (e.g. overloaded_error) and
			// retry while no visible output has been produced yet.
			return visibleOutput, fmt.Errorf("%s", anthropicStreamErrorMessage(event.Error))
		}
	}

	if err := reader.Err(); err != nil {
		return visibleOutput, err
	}
	if !messageStopped {
		return visibleOutput, io.ErrUnexpectedEOF
	}

	if usage != nil {
		usage.TotalTokens = usage.Input + usage.CacheRead + usage.CacheWrite + usage.Output
		visibleOutput = true
		ch <- provider.StreamEvent{Type: provider.StreamUsage, Usage: usage}
	}
	ch <- provider.StreamEvent{Type: provider.StreamDone, StopReason: stopReason, Title: title}
	return visibleOutput, nil
}

func anthropicStreamErrorMessage(streamErr *anthropicStreamError) string {
	if streamErr == nil || streamErr.Message == "" {
		return "stream error"
	}
	if streamErr.Type != "" {
		return streamErr.Type + ": " + streamErr.Message
	}
	return streamErr.Message
}

func isAnthropicStreamStartTimeoutMessage(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "timeout") ||
		strings.Contains(lower, "timed out") ||
		strings.Contains(message, "超时")
}

func applyAnthropicUsage(dst *provider.Usage, src *anthropicUsage, finalWins bool) *provider.Usage {
	if dst == nil {
		dst = &provider.Usage{}
	}
	if finalWins {
		if src.InputTokens != nil {
			dst.Input = *src.InputTokens
		}
		if src.OutputTokens != nil {
			dst.Output = *src.OutputTokens
		}
		if src.CacheReadInputTokens != nil {
			dst.CacheRead = *src.CacheReadInputTokens
		}
		if src.CacheCreationInputTokens != nil {
			dst.CacheWrite = *src.CacheCreationInputTokens
		}
	} else {
		// Preserve the historical merge for non-DeepSeek Anthropic gateways:
		// message_start carries input/cache counts, message_delta adds output.
		// Explicit zero placeholders must not erase real message_start values.
		if src.InputTokens != nil && *src.InputTokens > 0 && dst.Input == 0 {
			dst.Input = *src.InputTokens
		}
		if src.OutputTokens != nil && *src.OutputTokens > 0 {
			dst.Output = *src.OutputTokens
		}
		if src.CacheReadInputTokens != nil && *src.CacheReadInputTokens > 0 && dst.CacheRead == 0 {
			dst.CacheRead = *src.CacheReadInputTokens
		}
		if src.CacheCreationInputTokens != nil && *src.CacheCreationInputTokens > 0 && dst.CacheWrite == 0 {
			dst.CacheWrite = *src.CacheCreationInputTokens
		}
	}
	if src.ServerToolUse != nil {
		dst.ServerToolUse = &provider.ServerToolUsage{
			WebSearchRequests: src.ServerToolUse.WebSearchRequests,
			ToolSearch:        src.ServerToolUse.ToolSearch,
		}
	}
	return dst
}

func (p *Provider) convertMessages(params provider.ChatParams) []anthropicMessage {
	cacheEnabled := p.IsCacheControlEnabled()
	var messages []anthropicMessage
	for i := 0; i < len(params.Messages); i++ {
		msg := params.Messages[i]
		am := anthropicMessage{Role: msg.Role}
		if msg.Role == "toolResult" {
			// Anthropic requires all tool_result blocks for the preceding assistant
			// tool_use blocks to be in the next user message, before any other
			// content. Group consecutive tool results to preserve that shape.
			blocks, next := p.convertToolResultRun(params.Messages, i, cacheEnabled)
			messages = append(messages, anthropicMessage{Role: "user", Content: blocks})
			i = next - 1
			continue
		} else if len(msg.Contents) > 0 {
			var blocks []anthropicContentBlock
			for _, c := range msg.Contents {
				block := anthropicContentBlock{}
				switch c.Type {
				case "text":
					block = anthropicContentBlock{Type: "text", Text: c.Text}
				case "image":
					if c.Image != nil {
						if msg.Role == "assistant" && p.isDeepSeekEndpoint() {
							// DeepSeek rejects assistant images with 400. Preserve the
							// reference without turning the whole replay into a failed request.
							block = anthropicContentBlock{Type: "text", Text: "[Unsupported Image]"}
						} else {
							block = anthropicContentBlock{Type: "image", Source: &anthropicImage{Type: "base64", MediaType: c.Image.MimeType, Data: c.Image.Data}}
						}
					}
				case "file":
					if c.File != nil {
						block = p.convertDocumentBlock(c.File)
					}
				case "audio", "video":
					// Anthropic messages have no audio/video wire shape. Replace the
					// block with explicit placeholder text instead of silently
					// dropping the media reference.
					block = anthropicContentBlock{Type: "text", Text: fmt.Sprintf("[%s unavailable: this provider does not support %s input; the original file remains available in the project workspace]", c.Type, c.Type)}
				case "thinking":
					block = anthropicContentBlock{Type: "thinking", Thinking: &c.Thinking, Signature: c.Signature}
				case "redacted_thinking":
					block = anthropicContentBlock{Type: c.Type, Data: c.Data}
				case "tool_reference", "toolReference":
					if len(c.Raw) > 0 {
						block = anthropicContentBlock{Raw: append(json.RawMessage(nil), c.Raw...)}
					} else if c.ToolName != "" {
						block = anthropicContentBlock{Type: "tool_reference", ToolName: c.ToolName}
					}
				case "tool_addition", "toolAddition":
					if len(c.Raw) > 0 {
						block = anthropicContentBlock{Raw: append(json.RawMessage(nil), c.Raw...)}
					} else if c.ToolName != "" {
						block = anthropicContentBlock{Type: "tool_addition", Tool: &anthropicContentBlock{Type: "tool_reference", ToolName: c.ToolName}}
					}
				case "toolCall":
					if c.ToolCall != nil {
						input := make(map[string]interface{})
						if len(c.ToolCall.Arguments) > 0 {
							if err := json.Unmarshal(c.ToolCall.Arguments, &input); err != nil {
								fmt.Fprintf(os.Stderr, "Warning: failed to unmarshal tool call arguments for %s: %v\n", c.ToolCall.Name, err)
								input = make(map[string]interface{})
							}
						}
						name := p.deepSeekHistoryToolName(params.Tools, c.ToolCall.Name)
						block = anthropicContentBlock{Type: "tool_use", ID: c.ToolCall.ID, Name: name, Input: &input}
					}
				default:
					if len(c.Raw) > 0 {
						block = anthropicContentBlock{Raw: append(json.RawMessage(nil), c.Raw...)}
					}
				}
				if block.Type == "" && len(block.Raw) == 0 {
					continue
				}
				// Pass through cache_control from provider content blocks (only if enabled)
				if c.CacheControl != nil && cacheEnabled {
					block = withAnthropicCacheControl(block, &anthropicCacheControl{Type: c.CacheControl.Type})
				}
				blocks = append(blocks, block)
			}
			if len(blocks) == 1 && blocks[0].Type == "text" && blocks[0].CacheControl == nil {
				am.Content = blocks[0].Text
			} else {
				am.Content = blocks
			}
		} else {
			am.Content = msg.Content
		}
		messages = append(messages, am)
	}
	return messages
}

func (p *Provider) isDeepSeekEndpoint() bool {
	return provider.IsDeepSeekBaseURL(p.baseURL)
}

// SupportsDeepSeekNativeWebTools implements provider.NativeDeepSeekWebToolsProvider.
func (p *Provider) SupportsDeepSeekNativeWebTools() bool {
	return p.isDeepSeekEndpoint()
}

// HostedToolAliases implements provider.HostedToolAliasProvider. DeepSeek
// reserves action names such as find; renaming the local tool keeps the
// capability available while avoiding the reserved client declaration.
func (p *Provider) HostedToolAliases(tools []provider.ToolDefinition) map[string]string {
	if !p.isDeepSeekEndpoint() || !p.deepSeekHostedWebToolsDeclared(tools) {
		return nil
	}
	return provider.DeepSeekReservedClientToolAliases(tools, true)
}

func (p *Provider) deepSeekHostedWebToolsDeclared(tools []provider.ToolDefinition) bool {
	if !p.isDeepSeekEndpoint() {
		return false
	}
	for _, tool := range tools {
		if tool.Kind != "hosted" {
			continue
		}
		switch tool.Name {
		case provider.HostedToolWebSearch, provider.HostedToolDeepSeekWebSearch, provider.HostedToolDeepSeekReadURL:
			return true
		}
	}
	return false
}

func (p *Provider) deepSeekToolChoiceAliases(tools []provider.ToolDefinition) map[string]string {
	if !p.deepSeekHostedWebToolsDeclared(tools) {
		return nil
	}
	aliases := provider.DeepSeekReservedClientToolAliases(tools, true)
	if aliases == nil {
		aliases = make(map[string]string)
	}
	names := make(map[string]bool)
	for _, tool := range tools {
		if tool.Kind != "hosted" {
			names[strings.TrimSpace(tool.Name)] = true
		}
	}
	for _, reserved := range provider.DeepSeekReservedHostedToolNames() {
		alias, ok := provider.DeepSeekReservedToolAlias(reserved)
		if ok && names[alias] && !names[reserved] {
			if _, exists := aliases[reserved]; !exists {
				aliases[reserved] = alias
			}
		}
	}
	if len(aliases) == 0 {
		return nil
	}
	return aliases
}

func (p *Provider) deepSeekHistoryToolName(tools []provider.ToolDefinition, name string) string {
	if !p.deepSeekHostedWebToolsDeclared(tools) {
		return name
	}
	if alias, ok := provider.DeepSeekReservedToolAlias(name); ok {
		return alias
	}
	return name
}

func (p *Provider) deepSeekWireToolCallAliases(tools []provider.ToolDefinition) map[string]string {
	aliases := provider.DeepSeekReservedClientToolAliases(tools, p.deepSeekHostedWebToolsDeclared(tools))
	if len(aliases) == 0 {
		return nil
	}
	inverse := make(map[string]string, len(aliases))
	for canonical, wire := range aliases {
		inverse[wire] = canonical
	}
	return inverse
}

// HostedToolReservedNames implements provider.HostedToolReservedNamesProvider.
// DeepSeek rejects client functions whose names collide with the hosted web
// tools' action names, so callers must omit them from the prompt as well as
// from the request tool list.
func (p *Provider) HostedToolReservedNames(tools []provider.ToolDefinition) []string {
	if !p.isDeepSeekEndpoint() {
		return nil
	}
	for _, tool := range tools {
		if tool.Kind != "hosted" {
			continue
		}
		switch tool.Name {
		case provider.HostedToolWebSearch, provider.HostedToolDeepSeekWebSearch, provider.HostedToolDeepSeekReadURL:
			return provider.DeepSeekReservedHostedToolNames()
		}
	}
	return nil
}

// requestModelID maps retired DeepSeek Anthropic model ids to the canonical ids
// documented by the official compatibility guide. The endpoint rejects unknown
// non-Claude model names with HTTP 400, so keeping a named migration avoids
// breaking sessions created before the catalog was aligned.
func (p *Provider) requestModelID(modelID string) string {
	if !p.isDeepSeekEndpoint() {
		return modelID
	}
	return provider.NormalizeDeepSeekModelID(modelID)
}

func (p *Provider) convertDocumentBlock(file *provider.FileContent) anthropicContentBlock {
	if file == nil {
		return anthropicContentBlock{}
	}
	block := anthropicContentBlock{Type: "document", Title: file.Title, Context: file.Description}
	if file.ID != "" {
		block.Source = &anthropicDocumentSource{Type: "file", FileID: file.ID}
		return block
	}
	mimeType := strings.TrimSpace(file.MimeType)
	if mimeType == "" {
		mimeType = "application/pdf"
	}
	if file.Data != "" {
		if p.isDeepSeekEndpoint() {
			// DeepSeek documents only file and text document sources. Text can be
			// supplied inline as decoded plain text; other inline media needs the
			// Files API and a stable file id.
			if strings.HasPrefix(strings.ToLower(mimeType), "text/") {
				if decoded, err := base64.StdEncoding.DecodeString(file.Data); err == nil {
					block.Source = &anthropicDocumentSource{Type: "text", MediaType: mimeType, Data: string(decoded)}
					return block
				}
			}
			return anthropicContentBlock{Type: "text", Text: fmt.Sprintf("[document unavailable: DeepSeek requires a Files API file_id for %s attachments]", mimeType)}
		}
		block.Source = &anthropicDocumentSource{Type: "base64", MediaType: mimeType, Data: file.Data}
		return block
	}
	if file.URL != "" && !p.isDeepSeekEndpoint() {
		block.Source = &anthropicDocumentSource{Type: "url", URL: file.URL}
		return block
	}
	// Never emit a zero-type content block for an unrepresentable file.
	return anthropicContentBlock{Type: "text", Text: fmt.Sprintf("[document unavailable: no inline data or Files API reference for %s]", mimeType)}
}

func (p *Provider) convertToolResultRun(messages []provider.Message, start int, cacheEnabled bool) ([]anthropicContentBlock, int) {
	var resultBlocks []anthropicContentBlock
	var imageBlocks []anthropicContentBlock
	i := start
	for i < len(messages) && messages[i].Role == "toolResult" {
		resultBlock, images := p.convertToolResultMessage(messages[i], cacheEnabled)
		resultBlocks = append(resultBlocks, resultBlock)
		imageBlocks = append(imageBlocks, images...)
		i++
	}
	return append(resultBlocks, imageBlocks...), i
}

func (p *Provider) convertToolResultMessage(msg provider.Message, cacheEnabled bool) (anthropicContentBlock, []anthropicContentBlock) {
	textContent := msg.Content
	var contentBlocks []anthropicContentBlock
	var imageBlocks []anthropicContentBlock
	var fileBlocks []anthropicContentBlock
	deepSeek := p.isDeepSeekEndpoint()
	var hasCacheControl bool

	if len(msg.Contents) > 0 {
		var textParts []string
		for _, c := range msg.Contents {
			switch c.Type {
			case "text":
				if c.Text != "" {
					textParts = append(textParts, c.Text)
				}
				if c.CacheControl != nil {
					hasCacheControl = true
				}
			case "image":
				if c.Image != nil {
					block := anthropicContentBlock{Type: "image", Source: &anthropicImage{Type: "base64", MediaType: c.Image.MimeType, Data: c.Image.Data}}
					if deepSeek {
						// DeepSeek expects media attached to the tool result itself.
						contentBlocks = append(contentBlocks, block)
					} else {
						// Other Anthropic-compatible endpoints keep the historical
						// shape: tool_result blocks first, media blocks after them.
						imageBlocks = append(imageBlocks, block)
					}
				}
			case "tool_reference", "toolReference":
				if c.ToolName != "" {
					contentBlocks = append(contentBlocks, anthropicContentBlock{Type: "tool_reference", ToolName: c.ToolName})
				}
			case "file":
				if c.File != nil {
					if block := p.convertDocumentBlock(c.File); block.Type != "" {
						fileBlocks = append(fileBlocks, block)
					}
				}
			}
		}
		if len(textParts) > 0 {
			textContent = strings.Join(textParts, "\n")
		}
	}

	if strings.TrimSpace(textContent) == "" && len(contentBlocks) == 0 {
		textContent = "Tool completed with no output."
	}

	var content interface{} = textContent
	if len(contentBlocks) > 0 {
		blocks := make([]anthropicContentBlock, 0, len(contentBlocks)+1)
		if textContent != "" {
			blocks = append(blocks, anthropicContentBlock{Type: "text", Text: textContent})
		}
		blocks = append(blocks, contentBlocks...)
		content = blocks
	}

	resultBlock := anthropicContentBlock{Type: "tool_result", ToolUseID: msg.ToolCallID, Content: content, IsError: msg.IsError}
	if hasCacheControl && cacheEnabled {
		resultBlock.CacheControl = &anthropicCacheControl{Type: "ephemeral"}
	}
	extraBlocks := fileBlocks
	if !deepSeek {
		extraBlocks = append(imageBlocks, fileBlocks...)
	}
	return resultBlock, extraBlocks
}

func (p *Provider) convertTools(tools []provider.ToolDefinition) []anthropicTool {
	var serverTools, clientTools []anthropicTool
	allDeferred := true
	deepSeek := p.isDeepSeekEndpoint()
	seenServerTypes := make(map[string]bool)
	for _, t := range tools {
		if t.Kind == "hosted" {
			if deepSeek {
				switch t.Name {
				case provider.HostedToolWebSearch, provider.HostedToolDeepSeekWebSearch:
					if !seenServerTypes[provider.HostedToolDeepSeekWebSearch] {
						seenServerTypes[provider.HostedToolDeepSeekWebSearch] = true
						serverTools = append(serverTools, anthropicTool{Type: provider.HostedToolDeepSeekWebSearch, Name: provider.HostedToolDeepSeekWebSearch})
					}
				case provider.HostedToolDeepSeekReadURL:
					if !seenServerTypes[provider.HostedToolDeepSeekReadURL] {
						seenServerTypes[provider.HostedToolDeepSeekReadURL] = true
						serverTools = append(serverTools, anthropicTool{Type: provider.HostedToolDeepSeekReadURL, Name: provider.HostedToolDeepSeekReadURL})
					}
				}
				// DeepSeek forbids mixing its hosted web tools with any other
				// server tool in the same request.
				continue
			}
			if t.Name == provider.HostedToolDeepSeekWebSearch || t.Name == provider.HostedToolDeepSeekReadURL {
				continue
			}
			toolType := provider.HostedWebSearchToolType(t.ProviderType, t.Name)
			if toolType == "" {
				continue
			}
			serverTools = append(serverTools, anthropicTool{Type: toolType, Name: t.Name})
			continue
		}
		if !t.DeferLoading {
			allDeferred = false
		}
		clientTools = append(clientTools, anthropicTool{Name: t.Name, Description: t.Description, InputSchema: t.Parameters, DeferLoading: t.DeferLoading})
	}
	if deepSeek && len(serverTools) > 0 {
		// The hosted web tools reserve action names such as "find". Rename the
		// local tool to a safe wire name when possible; only drop declarations
		// whose alias would collide with another tool.
		aliases := provider.DeepSeekReservedClientToolAliases(tools, true)
		filtered := make([]anthropicTool, 0, len(clientTools))
		for _, tool := range clientTools {
			if alias := aliases[tool.Name]; alias != "" {
				tool.Name = alias
			} else if provider.IsDeepSeekReservedHostedToolName(tool.Name) {
				continue
			}
			filtered = append(filtered, tool)
		}
		clientTools = filtered
		// DeepSeek does not allow deferred tools together with its hosted web tools.
		for i := range clientTools {
			clientTools[i].DeferLoading = false
		}
	}
	// At least one tool must be immediately visible. A hosted server tool is
	// already loaded; otherwise load the first client tool when all deferred.
	if len(serverTools) == 0 && len(clientTools) > 0 && allDeferred {
		clientTools[0].DeferLoading = false
	}
	return append(serverTools, clientTools...)
}

func normalizeStopSequences(values []string) ([]string, error) {
	var result []string
	for _, value := range values {
		if value == "" {
			continue
		}
		if len([]byte(value)) > 512 {
			return nil, fmt.Errorf("stop sequence exceeds the 512-byte API limit")
		}
		result = append(result, value)
	}
	if len(result) > 16 {
		return nil, fmt.Errorf("too many stop sequences: %d (maximum 16)", len(result))
	}
	return result, nil
}

// deepseekReasoningEffort maps a thinking level onto the DeepSeek effort scale.
// DeepSeek accepts low/high/max natively and documents minimal->low and
// medium/xhigh->high (and ultra->max, which has no MothX level).
func deepseekReasoningEffort(level provider.ThinkingLevel) string {
	switch level {
	case provider.ThinkingMinimal, provider.ThinkingLow:
		return "low"
	case provider.ThinkingMedium, provider.ThinkingHigh, provider.ThinkingXHigh:
		return "high"
	case provider.ThinkingMax:
		return "max"
	default:
		return "high"
	}
}

func (p *Provider) thinkingFormatForModel(model *provider.Model) string {
	if p.thinkingFormat != "" {
		return p.thinkingFormat
	}
	if model != nil && model.Compat != nil && model.Compat.ThinkingFormat != "" {
		return model.Compat.ThinkingFormat
	}
	lowerBaseURL := strings.ToLower(p.baseURL)
	if strings.Contains(lowerBaseURL, "deepseek") {
		return "deepseek"
	}
	if strings.Contains(lowerBaseURL, "xiaomimimo") {
		return "xiaomi"
	}
	return ""
}

func isAnthropicAdaptiveModel(modelID string) bool {
	return strings.HasPrefix(modelID, "claude-opus-4-7") ||
		strings.HasPrefix(modelID, "claude-opus-4-6") ||
		strings.HasPrefix(modelID, "claude-sonnet-4-6")
}

func useAdaptiveThinking(model *provider.Model, modelID string) bool {
	if model != nil && model.Compat != nil && model.Compat.ForceAdaptiveThinking {
		return true
	}
	return isAnthropicAdaptiveModel(modelID)
}

func anthropicAdaptiveEffort(level provider.ThinkingLevel) string {
	switch level {
	case provider.ThinkingMinimal, provider.ThinkingLow:
		return "low"
	case provider.ThinkingMedium:
		return "medium"
	case provider.ThinkingHigh:
		return "high"
	case provider.ThinkingXHigh:
		return "xhigh"
	case provider.ThinkingMax:
		return "max"
	default:
		return "high"
	}
}

func thinkingBudget(level provider.ThinkingLevel) int {
	switch level {
	case provider.ThinkingMinimal:
		return 1024
	case provider.ThinkingLow:
		return 4096
	case provider.ThinkingMedium:
		return 10240
	case provider.ThinkingHigh:
		return 32768
	case provider.ThinkingXHigh, provider.ThinkingMax:
		return 65536
	default:
		return 10240
	}
}

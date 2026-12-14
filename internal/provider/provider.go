package provider

import (
	"context"
	"errors"
)

// Provider is the interface that all LLM providers must implement.
type Provider interface {
	// Chat sends a chat request and returns a channel of streaming events.
	Chat(ctx context.Context, params ChatParams) <-chan StreamEvent

	// Name returns the provider's name (e.g. "openai", "anthropic").
	Name() string

	// API returns the protocol/API type (e.g. "openai-chat", "anthropic-messages").
	API() string

	// Models returns the list of available models.
	Models() []*Model

	// GetModel returns a model by ID, or nil if not found.
	GetModel(id string) *Model
}

// NativeTitleProvider is implemented by providers whose endpoint can generate a
// short conversation title inside a normal request. Callers enable it through
// ChatParams.TitleEnabled and read the result from StreamEvent.Title.
type NativeTitleProvider interface {
	SupportsNativeTitle() bool
}

// SupportsNativeTitleBaseURL reports whether a base URL targets an endpoint
// that implements the in-band conversation-title extension. Only DeepSeek's
// Messages, Responses, and Chat Completions endpoints document it today.
func SupportsNativeTitleBaseURL(baseURL string) bool {
	return IsDeepSeekBaseURL(baseURL)
}

// NativeHostedWebSearchProvider lets a provider decline automatic injection of
// its server-side web-search tool so callers can keep their local web_search
// function instead.
type NativeHostedWebSearchProvider interface {
	SupportsNativeHostedWebSearch() bool
}

// HostedToolReservedNamesProvider reports client tool names that the provider
// rejects or removes when the supplied hosted tools are declared. Callers must
// omit those tools from the prompt and the declared tool list together so the
// model never sees an advertised tool that the request cannot carry.
type HostedToolReservedNamesProvider interface {
	HostedToolReservedNames(tools []ToolDefinition) []string
}

// HostedToolAliasProvider reports provider-safe wire names for client tools
// that collide with hosted tools. Callers rename those tools consistently in
// the prompt, tool list, and execution mapping instead of dropping them.
type HostedToolAliasProvider interface {
	HostedToolAliases(tools []ToolDefinition) map[string]string
}

// RequestDefaults carries provider-level request options resolved from
// settings.json that providers merge into each Chat request when the caller
// did not supply an explicit per-request value.
type RequestDefaults struct {
	StopSequences []string
	UserID        string
	SafetyCheck   string
}

// RequestDefaultsProvider accepts provider-level request defaults from the
// shared factory/registry construction path.
type RequestDefaultsProvider interface {
	SetRequestDefaults(RequestDefaults)
}

// ErrStreamStartTimeout marks a provider-reported wait-for-generation-start
// timeout before any visible output. It is retryable without matching broad
// "timeout" substrings on unrelated error messages.
var ErrStreamStartTimeout = errors.New("provider stream start timeout")

// NativeDeepSeekWebToolsProvider identifies endpoints that declare DeepSeek's
// own hosted web tools (deepseek_web_search and deepseek_read_url) instead of
// the protocol's generic web-search tool.
type NativeDeepSeekWebToolsProvider interface {
	SupportsDeepSeekNativeWebTools() bool
}

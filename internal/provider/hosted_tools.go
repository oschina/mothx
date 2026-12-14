package provider

import "strings"

const (
	// HostedToolWebSearch is the provider-native web-search capability. It is
	// independent from the local DeepSeek web_search/web_fetch tools.
	HostedToolWebSearch = "web_search"
	// HostedToolOpenAIResponsesWebSearch is an internal name for the native
	// OpenAI Responses capability. Its wire type is still "web_search".
	HostedToolOpenAIResponsesWebSearch   = "openai_responses_web_search"
	HostedToolWebSearchAnthropicMessages = "web_search_20250305"
	HostedToolImageGeneration            = "image_generation"
	// DeepSeek's Anthropic-compatible endpoint declares its own hosted web
	// tools. These are server tools and cannot share a request with another
	// server-tool type.
	HostedToolDeepSeekWebSearch = "deepseek_web_search"
	HostedToolDeepSeekReadURL   = "deepseek_read_url"
)

var deepSeekReservedHostedToolNames = map[string]bool{
	// deepseek_web_search exposes server-side search/open-page/find-in-page
	// actions. The same names are rejected as client function tools whenever
	// the hosted web tool is declared, on both Anthropic and Responses.
	"find":         true,
	"search":       true,
	"open":         true,
	"open_page":    true,
	"find_in_page": true,
}

// IsDeepSeekReservedHostedToolName reports whether a client tool name conflicts
// with the action names reserved by DeepSeek's hosted web tools.
func IsDeepSeekReservedHostedToolName(name string) bool {
	return deepSeekReservedHostedToolNames[strings.TrimSpace(name)]
}

// DeepSeekReservedHostedToolNames returns the client tool names that conflict
// with DeepSeek's hosted web tools in a stable order.
func DeepSeekReservedHostedToolNames() []string {
	return []string{"find", "search", "open", "open_page", "find_in_page"}
}

// HostedToolType maps a provider-neutral hosted tool name to its
// provider-specific wire type. The mapping depends on the API family, not the
// vendor name.
func HostedToolType(providerType, name string) string {
	switch name {
	case HostedToolWebSearch:
		switch providerType {
		case "responses", "openai-responses":
			return HostedToolWebSearch
		case "messages", "anthropic-messages":
			return HostedToolWebSearchAnthropicMessages
		}
	case HostedToolOpenAIResponsesWebSearch:
		switch providerType {
		case "responses", "openai-responses":
			return HostedToolWebSearch
		}
	case HostedToolDeepSeekWebSearch, HostedToolDeepSeekReadURL:
		switch providerType {
		case "messages", "anthropic-messages", "responses", "openai-responses":
			return name
		}
	case HostedToolImageGeneration:
		switch providerType {
		case "responses", "openai-responses":
			return HostedToolImageGeneration
		}
	}
	return ""
}

// HostedWebSearchToolType is retained for callers that only need the
// historical web_search mapping.
func HostedWebSearchToolType(providerType, name string) string {
	return HostedToolType(providerType, name)
}

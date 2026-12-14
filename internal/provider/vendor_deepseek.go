package provider

import "strings"

func init() {
	RegisterVendorAdapter(simpleVendorAdapter{
		name:           "deepseek",
		domains:        []string{"api.deepseek.com"},
		thinkingFormat: "deepseek",
	})
}

// IsDeepSeekBaseURL reports whether baseURL targets DeepSeek's official API
// host (including the /anthropic compatibility endpoint).
func IsDeepSeekBaseURL(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "api.deepseek.com")
}

// NormalizeDeepSeekModelID maps retired DeepSeek model IDs to the canonical IDs
// documented by the official compatibility guide. Callers must apply it only
// for DeepSeek endpoints so gateway-specific model names stay untouched.
func NormalizeDeepSeekModelID(modelID string) string {
	switch strings.ToLower(strings.TrimSpace(modelID)) {
	case "deepseek-v4-flash", "deepseek-v4-flash-vision-exp":
		return "deepseek-flash"
	default:
		return modelID
	}
}

// DeepSeekReservedToolAlias returns a provider-safe client tool name for a
// tool whose canonical name conflicts with DeepSeek's hosted web-tool actions.
func DeepSeekReservedToolAlias(name string) (string, bool) {
	switch strings.TrimSpace(name) {
	case "find":
		return "find_files", true
	case "search":
		return "search_files", true
	case "open":
		return "open_file", true
	case "open_page":
		return "open_page_tool", true
	case "find_in_page":
		return "find_in_page_tool", true
	default:
		return "", false
	}
}

// DeepSeekReservedClientToolAliases maps canonical reserved client tool names
// to safe wire names when DeepSeek hosted web tools are declared. Aliases that
// would collide with an existing tool are omitted so callers can fall back to
// dropping the conflicting tool instead of sending a duplicate declaration.
func DeepSeekReservedClientToolAliases(tools []ToolDefinition, enabled bool) map[string]string {
	if !enabled {
		return nil
	}
	taken := make(map[string]bool)
	for _, tool := range tools {
		if tool.Kind == "hosted" {
			continue
		}
		taken[strings.TrimSpace(tool.Name)] = true
	}
	aliases := make(map[string]string)
	for _, tool := range tools {
		if tool.Kind == "hosted" {
			continue
		}
		name := strings.TrimSpace(tool.Name)
		if _, exists := aliases[name]; exists {
			continue
		}
		alias, ok := DeepSeekReservedToolAlias(name)
		if !ok || alias == "" || taken[alias] {
			continue
		}
		aliases[name] = alias
		taken[alias] = true
	}
	if len(aliases) == 0 {
		return nil
	}
	return aliases
}

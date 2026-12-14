package openai

import (
	"encoding/json"
	"strings"

	"github.com/oschina/mothx/internal/provider"
)

// DeepSeek's official Responses endpoint implements a stateless subset of the
// OpenAI schema. It silently ignores most unsupported top-level parameters, but
// rejects several combinations outright. Keep the compatibility rules here so
// request construction and diagnostics cannot drift apart.
var (
	deepSeekResponsesWebToolTypes = map[string]bool{
		"deepseek_web_search": true,
		"deepseek_read_url":   true,
	}
	deepSeekResponsesUnsupportedToolTypes = map[string]bool{
		"web_search_preview":   true,
		"file_search":          true,
		"code_interpreter":     true,
		"computer_use":         true,
		"computer_use_preview": true,
		"image_generation":     true,
		"mcp":                  true,
	}
)

// sanitizeDeepSeekResponsesRequest applies the documented compatibility profile
// immediately before JSON serialization. Unsupported stateless fields are
// removed rather than sent and ignored, and hosted web tools are removed when
// they conflict with local function or custom tools.
func (p *Provider) sanitizeDeepSeekResponsesRequest(req *responsesRequest) []map[string]any {
	if p == nil || req == nil || !p.isDeepSeekResponsesEndpoint() {
		return nil
	}
	var diagnostics []map[string]any
	omit := func(field, reason string) {
		diagnostics = append(diagnostics, map[string]any{
			"field":  field,
			"action": "omitted",
			"reason": reason,
		})
	}

	if req.Store != nil {
		omit("store", "deepseek_stateless_responses")
		req.Store = nil
	}
	if req.PreviousResponseID != "" {
		omit("previous_response_id", "deepseek_stateless_responses")
		req.PreviousResponseID = ""
	}
	if req.Conversation != "" {
		omit("conversation", "deepseek_stateless_responses")
		req.Conversation = ""
	}
	if req.Truncation != "" {
		omit("truncation", "deepseek_context_overflow_returns_400")
		req.Truncation = ""
	}
	if req.Background {
		omit("background", "deepseek_background_not_supported")
		req.Background = false
	}
	if len(req.Include) > 0 {
		omit("include", "deepseek_include_not_supported")
		req.Include = nil
	}
	if len(req.Metadata) > 0 {
		omit("metadata", "deepseek_metadata_not_supported")
		req.Metadata = nil
	}
	if req.ServiceTier != "" {
		omit("service_tier", "deepseek_service_tier_not_supported")
		req.ServiceTier = ""
	}
	if req.SafetyIdentifier != "" {
		omit("safety_identifier", "deepseek_safety_identifier_not_supported")
		req.SafetyIdentifier = ""
	}
	if req.PromptCacheKey != "" || req.PromptCacheRetention != "" || req.PromptCacheOptions != nil {
		omit("prompt_cache", "deepseek_automatic_context_cache")
		req.PromptCacheKey = ""
		req.PromptCacheRetention = ""
		req.PromptCacheOptions = nil
	}
	if req.ParallelToolCalls != nil {
		omit("parallel_tool_calls", "deepseek_parallel_tools_always_on")
		req.ParallelToolCalls = nil
	}
	if req.MaxToolCalls != 0 {
		omit("max_tool_calls", "deepseek_max_tool_calls_ignored")
		req.MaxToolCalls = 0
	}
	if req.Reasoning != nil && (req.Reasoning.Context != "" || req.Reasoning.Mode != "") {
		omit("reasoning.context/reasoning.mode", "deepseek_reasoning_effort_only")
		req.Reasoning.Context = ""
		req.Reasoning.Mode = ""
	}

	tools, webTools, hasCustom, reservedNames := sanitizeDeepSeekResponsesTools(req.Tools, omit)
	removed := make(map[string]bool, len(reservedNames))
	for _, name := range reservedNames {
		removed[name] = true
	}
	if webTools && (hasCustom || len(reservedNames) > 0) {
		// Hosted search is the provider-native capability and wins over client
		// tools whose names or kinds DeepSeek rejects alongside its web tools.
		if len(reservedNames) > 0 {
			omit("tools."+strings.Join(reservedNames, ","), "deepseek_web_tools_reserved_function_removed")
		}
		if hasCustom {
			omit("tools.custom", "deepseek_web_tools_custom_tool_removed")
		}
		tools = filterDeepSeekResponsesConflictingClientTools(tools, removed, hasCustom)
	}
	req.Tools = tools
	if name, ok := responsesNamedToolChoice(req.ToolChoice); ok {
		if alias := p.deepSeekToolChoiceAliases(tools)[name]; alias != "" {
			req.ToolChoice = renameResponsesToolChoice(req.ToolChoice, alias)
			name = alias
		}
		if removed[name] {
			omit("tool_choice", "deepseek_web_tools_conflicting_tool_choice_removed")
			req.ToolChoice = nil
		} else if deepSeekResponsesWebToolTypes[name] {
			omit("tool_choice", "deepseek_web_tool_choice_cannot_be_forced")
			req.ToolChoice = nil
		}
	}

	sanitizedInput, inputChanged := sanitizeDeepSeekResponsesInput(req.Input)
	if inputChanged {
		omit("input", "deepseek_input_item_incompatible")
		req.Input = sanitizedInput
	}
	return diagnostics
}

func sanitizeDeepSeekResponsesTools(tools []responsesTool, omit func(field, reason string)) ([]responsesTool, bool, bool, []string) {
	result := make([]responsesTool, 0, len(tools))
	hasWeb, hasCustom := false, false
	var reservedNames []string
	for _, tool := range tools {
		toolType := strings.TrimSpace(tool.Type)
		switch {
		case toolType == "function":
			if provider.IsDeepSeekReservedHostedToolName(tool.Name) {
				reservedNames = append(reservedNames, strings.TrimSpace(tool.Name))
			}
			result = append(result, tool)
		case toolType == "custom":
			if strings.TrimSpace(tool.Name) != "apply_patch" {
				omit("tools.custom."+strings.TrimSpace(tool.Name), "deepseek_custom_tool_only_apply_patch")
				continue
			}
			hasCustom = true
			result = append(result, tool)
		case deepSeekResponsesWebToolTypes[toolType]:
			hasWeb = true
			result = append(result, tool)
		case deepSeekResponsesUnsupportedToolTypes[toolType]:
			omit("tools."+toolType, "deepseek_tool_not_supported")
		default:
			omit("tools."+toolType, "deepseek_tool_not_supported")
		}
	}
	return result, hasWeb, hasCustom, reservedNames
}

func filterDeepSeekResponsesConflictingClientTools(tools []responsesTool, reservedNames map[string]bool, removeCustom bool) []responsesTool {
	result := make([]responsesTool, 0, len(tools))
	for _, tool := range tools {
		toolType := strings.TrimSpace(tool.Type)
		if removeCustom && toolType == "custom" {
			continue
		}
		if toolType == "function" && reservedNames[strings.TrimSpace(tool.Name)] {
			continue
		}
		result = append(result, tool)
	}
	return result
}

func responsesNamedToolChoice(choice any) (string, bool) {
	switch typed := choice.(type) {
	case string:
		return "", false
	case map[string]any:
		name, _ := typed["name"].(string)
		return strings.TrimSpace(name), name != ""
	case map[string]string:
		name := typed["name"]
		return strings.TrimSpace(name), name != ""
	default:
		return "", false
	}
}

func renameResponsesToolChoice(choice any, name string) any {
	switch typed := choice.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, value := range typed {
			cloned[key] = value
		}
		cloned["name"] = name
		return cloned
	case map[string]string:
		cloned := make(map[string]string, len(typed))
		for key, value := range typed {
			cloned[key] = value
		}
		cloned["name"] = name
		return cloned
	default:
		return choice
	}
}

func sanitizeDeepSeekResponsesInput(items []responsesInputItem) ([]responsesInputItem, bool) {
	result := make([]responsesInputItem, 0, len(items))
	changed := false
	for _, item := range items {
		if len(item.Raw) > 0 {
			sanitized, keep, rawChanged := sanitizeDeepSeekResponsesRawInput(item.Raw)
			if rawChanged {
				changed = true
			}
			if !keep {
				changed = true
				continue
			}
			if rawChanged {
				item.Raw = sanitized
			}
			result = append(result, item)
			continue
		}
		sanitized, keep, itemChanged := sanitizeDeepSeekResponsesInputItem(item)
		if itemChanged {
			changed = true
		}
		if !keep {
			continue
		}
		result = append(result, sanitized)
	}
	return result, changed
}

func sanitizeDeepSeekResponsesInputItem(item responsesInputItem) (responsesInputItem, bool, bool) {
	if item.Type != "message" && item.Type != "" {
		return item, true, false
	}
	blocks, ok := item.Content.([]responsesContentBlock)
	if !ok || len(blocks) == 0 {
		return item, true, false
	}
	role := item.Role
	if role == "" {
		role = "user"
	}
	filtered := make([]responsesContentBlock, 0, len(blocks))
	changed := false
	for _, block := range blocks {
		if role == "assistant" && block.Type == "input_image" {
			changed = true
			continue
		}
		if block.Type == "input_file" {
			if strings.TrimSpace(block.FileID) == "" {
				changed = true
				continue
			}
			if block.FileURL != "" || block.FileData != "" || block.Filename != "" {
				changed = true
				block.FileURL = ""
				block.FileData = ""
				block.Filename = ""
			}
		}
		filtered = append(filtered, block)
	}
	if !changed {
		return item, true, false
	}
	if len(filtered) == 0 {
		return item, false, true
	}
	item.Content = filtered
	return item, true, true
}

func sanitizeDeepSeekResponsesRawInput(raw json.RawMessage) (json.RawMessage, bool, bool) {
	var envelope struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return raw, true, false
	}
	if envelope.Type == "item_reference" {
		return nil, false, true
	}
	if envelope.Type != "message" || len(envelope.Content) == 0 {
		return raw, true, false
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(envelope.Content, &blocks); err != nil {
		return raw, true, false
	}
	role := envelope.Role
	if role == "" {
		role = "user"
	}
	filtered := make([]json.RawMessage, 0, len(blocks))
	changed := false
	for _, rawBlock := range blocks {
		var block struct {
			Type   string `json:"type"`
			FileID string `json:"file_id"`
		}
		if err := json.Unmarshal(rawBlock, &block); err != nil {
			filtered = append(filtered, rawBlock)
			continue
		}
		if role == "assistant" && block.Type == "input_image" {
			changed = true
			continue
		}
		if block.Type == "input_file" {
			if strings.TrimSpace(block.FileID) == "" {
				changed = true
				continue
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(rawBlock, &fields); err != nil {
				filtered = append(filtered, rawBlock)
				continue
			}
			for _, key := range []string{"file_url", "file_data", "filename"} {
				if _, ok := fields[key]; ok {
					changed = true
					delete(fields, key)
				}
			}
			encoded, err := json.Marshal(fields)
			if err != nil {
				filtered = append(filtered, rawBlock)
				continue
			}
			rawBlock = encoded
		}
		filtered = append(filtered, rawBlock)
	}
	if !changed {
		return raw, true, false
	}
	if len(filtered) == 0 {
		return nil, false, true
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(raw, &fields); err != nil {
		return raw, true, false
	}
	encodedContent, err := json.Marshal(filtered)
	if err != nil {
		return raw, true, false
	}
	fields["content"] = encodedContent
	encoded, err := json.Marshal(fields)
	if err != nil {
		return raw, true, false
	}
	return encoded, true, true
}

// responsesModelID maps retired DeepSeek Responses model ids to the canonical
// ids documented by the official catalog. The endpoint rejects unknown
// non-OpenAI model names, so keeping a named migration avoids breaking
// configurations and sessions created before the catalog was aligned.
func (p *Provider) responsesModelID(modelID string) string {
	if p == nil || !p.isDeepSeekResponsesEndpoint() {
		return modelID
	}
	return provider.NormalizeDeepSeekModelID(modelID)
}

// SupportsNativeHostedWebSearch implements provider.NativeHostedWebSearchProvider.
// DeepSeek's official Responses endpoint enables its hosted web search by
// default. The sanitizer keeps the hosted tool and drops client tools whose
// names conflict with DeepSeek's reserved web-tool actions.
func (p *Provider) SupportsNativeHostedWebSearch() bool {
	return true
}

// SupportsDeepSeekNativeWebTools implements provider.NativeDeepSeekWebToolsProvider.
func (p *Provider) SupportsDeepSeekNativeWebTools() bool {
	return p != nil && p.isDeepSeekResponsesEndpoint()
}

func (p *Provider) deepSeekResponsesHostedWebToolsDeclared(tools []provider.ToolDefinition) bool {
	if p == nil || !p.isDeepSeekResponsesEndpoint() {
		return false
	}
	for _, tool := range tools {
		if tool.Kind != "hosted" {
			continue
		}
		toolType := p.responsesToolType(provider.HostedToolType(tool.ProviderType, tool.Name))
		if toolType == "" {
			toolType = p.responsesToolType(strings.TrimSpace(tool.ProviderType))
		}
		if deepSeekResponsesWebToolTypes[toolType] {
			return true
		}
	}
	return false
}

// HostedToolAliases implements provider.HostedToolAliasProvider.
func (p *Provider) HostedToolAliases(tools []provider.ToolDefinition) map[string]string {
	if !p.deepSeekResponsesHostedWebToolsDeclared(tools) {
		return nil
	}
	return provider.DeepSeekReservedClientToolAliases(tools, true)
}

func (p *Provider) deepSeekWireToolCallAliases(tools []provider.ToolDefinition) map[string]string {
	aliases := provider.DeepSeekReservedClientToolAliases(tools, p.deepSeekResponsesHostedWebToolsDeclared(tools))
	if len(aliases) == 0 {
		return nil
	}
	inverse := make(map[string]string, len(aliases))
	for canonical, wire := range aliases {
		inverse[wire] = canonical
	}
	return inverse
}

func (p *Provider) deepSeekToolChoiceAliases(tools []responsesTool) map[string]string {
	names := make(map[string]bool)
	for _, tool := range tools {
		if tool.Type == "function" && tool.Name != "" {
			names[tool.Name] = true
		}
	}
	aliases := make(map[string]string)
	for _, reserved := range provider.DeepSeekReservedHostedToolNames() {
		alias, ok := provider.DeepSeekReservedToolAlias(reserved)
		if ok && names[alias] && !names[reserved] {
			aliases[reserved] = alias
		}
	}
	if len(aliases) == 0 {
		return nil
	}
	return aliases
}

// HostedToolReservedNames implements provider.HostedToolReservedNamesProvider.
// DeepSeek removes client functions whose names collide with its hosted web
// tools, so callers must omit them from the prompt and tool list together.
func (p *Provider) HostedToolReservedNames(tools []provider.ToolDefinition) []string {
	if p == nil || !p.isDeepSeekResponsesEndpoint() {
		return nil
	}
	for _, tool := range tools {
		if tool.Kind != "hosted" {
			continue
		}
		toolType := p.responsesToolType(provider.HostedToolType(tool.ProviderType, tool.Name))
		if toolType == "" {
			toolType = p.responsesToolType(strings.TrimSpace(tool.ProviderType))
		}
		if deepSeekResponsesWebToolTypes[toolType] {
			return provider.DeepSeekReservedHostedToolNames()
		}
	}
	return nil
}

func (p *Provider) applyDeepSeekResponsesCapabilities(report *ResponsesCapabilityReport) {
	if p == nil || report == nil || !p.isDeepSeekResponsesEndpoint() {
		return
	}
	// The capability flags and hosted-tool restrictions come from
	// resolvedResponsesCapabilities; this layer adds the DeepSeek-only hosted
	// web tools plus the event and item vocabulary they emit.
	if report.HostedTools == nil {
		report.HostedTools = map[string]bool{}
	}
	report.HostedTools["deepseek_web_search"] = true
	report.HostedTools["deepseek_read_url"] = true
	delete(report.HostedPolicies, "code_interpreter")
	report.SupportedEvents = append(report.SupportedEvents,
		"response.web_search_call.in_progress",
		"response.web_search_call.searching",
		"response.web_search_call.completed",
	)
	report.SupportedItems = append(report.SupportedItems, "tool_search_call", "tool_search_output")
}

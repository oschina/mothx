package openai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
)

func TestDeepSeekResponsesPrioritizesHostedWebSearchOverReservedFunctions(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)

	params := provider.ChatParams{
		ModelID:  "deepseek-flash",
		Messages: []provider.Message{provider.NewUserMessage("find files")},
		Tools: []provider.ToolDefinition{
			{Name: "read", Kind: "function"},
			{Name: "grep", Kind: "function"},
			{Name: "find", Kind: "function"},
			{Name: "plan", Kind: "function"},
			{Name: provider.HostedToolOpenAIResponsesWebSearch, Kind: "hosted", ProviderType: "openai-responses"},
		},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	var hosted, foundFind, foundAlias bool
	for _, tool := range req.Tools {
		if tool.Type == "deepseek_web_search" {
			hosted = true
		}
		if tool.Type == "function" && tool.Name == "find" {
			foundFind = true
		}
		if tool.Type == "function" && tool.Name == "find_files" {
			foundAlias = true
		}
	}
	if !hosted {
		t.Fatalf("tools = %#v, hosted web search must win over a reserved local function", req.Tools)
	}
	if foundFind {
		t.Fatalf("tools = %#v, reserved find function must not be declared", req.Tools)
	}
	if !foundAlias {
		t.Fatalf("tools = %#v, conflicting find function must be aliased to find_files", req.Tools)
	}
}

func TestDeepSeekResponsesKeepsHostedWebSearchWithoutConflictingTools(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	params := provider.ChatParams{
		ModelID:  "deepseek-flash",
		Messages: []provider.Message{provider.NewUserMessage("search the web")},
		Tools: []provider.ToolDefinition{
			{Name: "read", Kind: "function"},
			{Name: provider.HostedToolOpenAIResponsesWebSearch, Kind: "hosted", ProviderType: "openai-responses"},
		},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	var hosted int
	for _, tool := range req.Tools {
		if tool.Type == "deepseek_web_search" {
			hosted++
		}
	}
	if hosted != 1 {
		t.Fatalf("tools = %#v, want one deepseek_web_search", req.Tools)
	}
}

func TestDeepSeekResponsesOmitsDocumentedUnsupportedFields(t *testing.T) {
	falseValue := false
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	if err := p.SetResponsesConfig(config.ResponsesConfig{
		Store:            config.BoolPtr(true),
		Conversation:     "conv-1",
		StateMode:        "conversation",
		Truncation:       "auto",
		Background:       config.BoolPtr(true),
		Include:          []string{"reasoning.encrypted_content"},
		ServiceTier:      "priority",
		SafetyIdentifier: "user-1",
		Metadata:         map[string]string{"tenant": "mothx"},
		PromptCacheKey:   "stable-key",
		ToolControl: config.ResponsesToolControlConfig{
			Parallel: config.BoolPtr(false),
			MaxCalls: 9,
		},
	}); err != nil {
		t.Fatalf("set responses config: %v", err)
	}
	params := provider.ChatParams{
		ModelID:  "deepseek-flash",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
		ResponseOptions: &provider.ResponseOptions{
			PreviousResponseID: "resp_prev",
			ParallelTools:      &falseValue,
		},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, true)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.Store != nil || req.Conversation != "" || req.PreviousResponseID != "" || req.Truncation != "" {
		t.Fatalf("stateless fields retained: %#v", req)
	}
	if req.Background || len(req.Include) != 0 || len(req.Metadata) != 0 || req.ServiceTier != "" || req.SafetyIdentifier != "" {
		t.Fatalf("unsupported metadata fields retained: %#v", req)
	}
	if req.PromptCacheKey != "" || req.PromptCacheRetention != "" || req.PromptCacheOptions != nil {
		t.Fatalf("prompt cache fields retained: %#v", req)
	}
	if req.ParallelToolCalls != nil || req.MaxToolCalls != 0 {
		t.Fatalf("ignored tool control retained: %#v", req)
	}
	for _, reason := range []string{
		"deepseek_stateless_responses",
		"deepseek_background_not_supported",
		"deepseek_include_not_supported",
		"deepseek_metadata_not_supported",
		"deepseek_service_tier_not_supported",
		"deepseek_safety_identifier_not_supported",
		"deepseek_automatic_context_cache",
		"deepseek_parallel_tools_always_on",
		"deepseek_max_tool_calls_ignored",
	} {
		if !hasDiagnosticReason(req.diagnostics, reason) {
			t.Fatalf("missing diagnostic %q in %#v", reason, req.diagnostics)
		}
	}
}

func TestDeepSeekResponsesSanitizesAssistantImagesAndFileReferences(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	params := provider.ChatParams{
		ModelID: "deepseek-flash",
		Messages: []provider.Message{
			{
				Role: "assistant",
				Contents: []provider.ContentBlock{
					{Type: "text", Text: "previous"},
					{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "AAAA"}},
				},
			},
			{
				Role: "user",
				Contents: []provider.ContentBlock{
					{Type: "file", File: &provider.FileContent{URL: "https://example.test/report.pdf", Filename: "report.pdf"}},
				},
			},
		},
		ResponseOptions: &provider.ResponseOptions{ReplayItems: []json.RawMessage{
			json.RawMessage(`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"old"},{"type":"input_image","image_url":"data:image/png;base64,AAAA"}]}`),
			json.RawMessage(`{"type":"item_reference","id":"item_1"}`),
		}},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if len(req.Input) != 1 {
		t.Fatalf("input = %#v, want only the sanitized assistant replay item", req.Input)
	}
	raw := string(req.Input[0].Raw)
	if strings.Contains(raw, "input_image") {
		t.Fatalf("replay input retained an assistant image: %s", raw)
	}
	if !hasDiagnosticReason(req.diagnostics, "deepseek_input_item_incompatible") {
		t.Fatalf("diagnostics = %#v, want input compatibility diagnostic", req.diagnostics)
	}
}

func TestDeepSeekResponsesMapsRetiredModelIDs(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	for _, legacy := range []string{"deepseek-v4-flash", "deepseek-v4-flash-vision-exp", "DeepSeek-V4-Flash-Vision-Exp"} {
		if got := p.responsesModelID(legacy); got != "deepseek-flash" {
			t.Fatalf("responsesModelID(%q) = %q, want deepseek-flash", legacy, got)
		}
	}
	if got := p.responsesModelID("deepseek-v4-pro"); got != "deepseek-v4-pro" {
		t.Fatalf("canonical model changed: %q", got)
	}
	gateway := NewProviderWithModels("fake-key", "https://gateway.example/v1", []*provider.Model{{ID: "deepseek-v4-flash"}})
	gateway.SetUseResponsesAPI(true)
	if got := gateway.responsesModelID("deepseek-v4-flash"); got != "deepseek-v4-flash" {
		t.Fatalf("gateway model unexpectedly migrated: %q", got)
	}
}

func TestDeepSeekResponsesUsesHostedWebSearchByDefault(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	if !p.SupportsNativeHostedWebSearch() {
		t.Fatal("official DeepSeek Responses should enable hosted web search by default")
	}
}

func TestOpenAIResponsesKeepsAutomaticHostedWebSearch(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.openai.com/v1", []*provider.Model{{ID: "gpt-test"}})
	p.SetUseResponsesAPI(true)
	if !p.SupportsNativeHostedWebSearch() {
		t.Fatal("OpenAI Responses should keep automatic hosted web search")
	}
}

func TestDeepSeekResponsesCapabilityReportMatchesCompatibilityProfile(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	report := p.ResponsesCapabilityReport("deepseek-flash")
	if report.SupportsPreviousResponse || report.SupportsConversation || report.SupportsBackground ||
		report.SupportsServiceTier || report.SupportsParallelTools {
		t.Fatalf("deepseek capability report still advertises stateless/unsupported features: %#v", report)
	}
	if len(report.SupportedInclude) != 0 {
		t.Fatalf("supported include = %#v, want none", report.SupportedInclude)
	}
	for _, event := range []string{
		"response.web_search_call.in_progress",
		"response.web_search_call.searching",
		"response.web_search_call.completed",
	} {
		if !containsString(report.SupportedEvents, event) {
			t.Fatalf("supported events missing %q: %#v", event, report.SupportedEvents)
		}
	}
	for _, item := range []string{"tool_search_call", "tool_search_output"} {
		if !containsString(report.SupportedItems, item) {
			t.Fatalf("supported items missing %q: %#v", item, report.SupportedItems)
		}
	}
}

func TestNonDeepSeekResponsesKeepsConfiguredFields(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.openai.com/v1", []*provider.Model{{ID: "gpt-test"}})
	p.SetUseResponsesAPI(true)
	if err := p.SetResponsesConfig(config.ResponsesConfig{
		Store:       config.BoolPtr(true),
		Include:     []string{"reasoning.encrypted_content"},
		Metadata:    map[string]string{"tenant": "mothx"},
		ServiceTier: "priority",
	}); err != nil {
		t.Fatalf("set responses config: %v", err)
	}
	req, err := p.buildResponsesRequest(provider.ChatParams{
		ModelID:  "gpt-test",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
	}, "gpt-test", p.GetModel("gpt-test"), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.Store == nil || len(req.Include) == 0 || len(req.Metadata) == 0 || req.ServiceTier == "" {
		t.Fatalf("non-DeepSeek request lost configured fields: %#v", req)
	}
}

func hasDiagnosticReason(diagnostics []map[string]any, reason string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic["reason"] == reason {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestDeepSeekResponsesCapabilityReportMapsRetiredModelIDs(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	report := p.ResponsesCapabilityReport("deepseek-v4-flash")
	if report.ModelID != "deepseek-flash" {
		t.Fatalf("report model = %q, want deepseek-flash", report.ModelID)
	}
	if report.SupportsPreviousResponse || report.SupportsConversation || report.SupportsBackground {
		t.Fatalf("report = %#v, want DeepSeek compatibility restrictions", report)
	}
}

func TestDeepSeekResponsesValidationRejectsStatefulModesAndBackground(t *testing.T) {
	cases := []struct {
		name   string
		config config.ResponsesConfig
	}{
		{name: "previous_response_id", config: config.ResponsesConfig{StateMode: "previous_response_id"}},
		{name: "conversation", config: config.ResponsesConfig{StateMode: "conversation", Conversation: "conv-1"}},
		{name: "background", config: config.ResponsesConfig{Background: config.BoolPtr(true)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
			p.SetUseResponsesAPI(true)
			if err := p.SetResponsesConfig(tc.config); err != nil {
				t.Fatalf("set responses config: %v", err)
			}
			model := p.GetModel("deepseek-flash")
			err := p.validateResponsesCapabilities(model, provider.ChatParams{ModelID: "deepseek-flash"})
			if err == nil {
				t.Fatal("expected DeepSeek compatibility validation error")
			}
		})
	}
}

func TestDeepSeekResponsesSanitizesTypedInputItems(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	params := provider.ChatParams{
		ModelID: "deepseek-flash",
		Messages: []provider.Message{
			{
				Role: "assistant",
				Contents: []provider.ContentBlock{
					{Type: "text", Text: "previous"},
					{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "AAAA"}},
				},
			},
			{
				Role: "user",
				Contents: []provider.ContentBlock{
					{Type: "file", File: &provider.FileContent{URL: "https://example.test/report.pdf", Filename: "report.pdf"}},
				},
			},
		},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if len(req.Input) != 1 {
		t.Fatalf("input = %#v, want only the sanitized assistant item", req.Input)
	}
	encoded, err := json.Marshal(req.Input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	if strings.Contains(string(encoded), "input_image") || strings.Contains(string(encoded), "input_file") {
		t.Fatalf("input retained unsupported media: %s", encoded)
	}
	if !strings.Contains(string(encoded), "previous") {
		t.Fatalf("input lost assistant text: %s", encoded)
	}
	if !hasDiagnosticReason(req.diagnostics, "deepseek_input_item_incompatible") {
		t.Fatalf("diagnostics = %#v, want input compatibility diagnostic", req.diagnostics)
	}
}

func TestDeepSeekResponsesHostedToolReservedNames(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	hosted := []provider.ToolDefinition{{
		Name: provider.HostedToolOpenAIResponsesWebSearch, Kind: "hosted", ProviderType: "openai-responses",
	}}
	names := p.HostedToolReservedNames(hosted)
	foundFind := false
	for _, name := range names {
		if name == "find" {
			foundFind = true
		}
	}
	if !foundFind {
		t.Fatalf("reserved names = %#v, want find", names)
	}
	gateway := NewProviderWithModels("fake-key", "https://gateway.example/v1", []*provider.Model{{ID: "deepseek-flash"}})
	gateway.SetUseResponsesAPI(true)
	if got := gateway.HostedToolReservedNames(hosted); len(got) != 0 {
		t.Fatalf("non-DeepSeek reserved names = %#v, want none", got)
	}
}

func TestDeepSeekResponsesRejectsBackgroundRunManager(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	_, err := p.NewResponsesRunManager(t.TempDir()).Start(
		context.Background(), "session-1", "turn-1",
		provider.ChatParams{ModelID: "deepseek-flash"},
	)
	if err == nil || !strings.Contains(err.Error(), "background") {
		t.Fatalf("Start error = %v, want background unsupported error", err)
	}
}

func TestDeepSeekResponsesAcceptsHostedWebToolsAndSafetyCheck(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	params := provider.ChatParams{
		ModelID:     "deepseek-flash",
		Messages:    []provider.Message{provider.NewUserMessage("hi")},
		SafetyCheck: "high",
		Tools: []provider.ToolDefinition{
			{Name: provider.HostedToolDeepSeekWebSearch, Kind: "hosted", ProviderType: "openai-responses"},
			{Name: provider.HostedToolDeepSeekReadURL, Kind: "hosted", ProviderType: "openai-responses"},
		},
	}
	req, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.SafetyCheck == nil || req.SafetyCheck.Level != "high" {
		t.Fatalf("safety_check = %#v, want high", req.SafetyCheck)
	}
	seen := map[string]bool{}
	for _, tool := range req.Tools {
		seen[tool.Type] = true
	}
	if !seen[provider.HostedToolDeepSeekWebSearch] || !seen[provider.HostedToolDeepSeekReadURL] {
		t.Fatalf("tools = %#v, want deepseek_web_search and deepseek_read_url", req.Tools)
	}

	params.SafetyCheck = "unsupported"
	if _, err := p.buildResponsesRequest(params, params.ModelID, p.GetModel(params.ModelID), false, false); err == nil {
		t.Fatal("expected unsupported safety_check level to be rejected")
	}
}

func TestNonDeepSeekResponsesIgnoresDeepSeekSafetyCheck(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.openai.com/v1", []*provider.Model{{ID: "gpt-test"}})
	p.SetUseResponsesAPI(true)
	req, err := p.buildResponsesRequest(provider.ChatParams{
		ModelID:     "gpt-test",
		Messages:    []provider.Message{provider.NewUserMessage("hi")},
		SafetyCheck: "high",
	}, "gpt-test", p.GetModel("gpt-test"), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.SafetyCheck != nil {
		t.Fatalf("safety_check = %#v, want omitted for a non-DeepSeek endpoint", req.SafetyCheck)
	}
}

func TestResponsesUsageMapsServerToolUse(t *testing.T) {
	usage := convertResponsesUsage(&responsesUsage{
		InputTokens:  10,
		OutputTokens: 4,
		TotalTokens:  14,
		ServerToolUse: &responsesServerToolUsage{
			WebSearchRequests: 2,
			ToolSearch:        1,
			ToolFetchRequests: 3,
		},
	})
	if usage == nil || usage.ServerToolUse == nil {
		t.Fatalf("usage = %#v, want server_tool_use", usage)
	}
	if usage.ServerToolUse.WebSearchRequests != 2 || usage.ServerToolUse.ToolSearch != 1 || usage.ServerToolUse.ToolFetchRequests != 3 {
		t.Fatalf("server_tool_use = %#v, want counters 2/1/3", usage.ServerToolUse)
	}
}

func TestDeepSeekResponsesToolAliasesInHistory(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	items := p.convertResponsesInput(provider.ChatParams{
		Tools: []provider.ToolDefinition{
			{Name: "find", Kind: "function"},
			{Name: provider.HostedToolDeepSeekWebSearch, Kind: "hosted", ProviderType: "openai-responses"},
		},
		Messages: []provider.Message{{
			Role: "assistant",
			Contents: []provider.ContentBlock{{
				Type:     "toolCall",
				ToolCall: &provider.ToolCallBlock{ID: "call-1", Name: "find", Arguments: json.RawMessage(`{"pattern":"*.go"}`)},
			}},
		}},
	})
	found := false
	for _, item := range items {
		if item.Type == "function_call" && item.Name == "find_files" {
			found = true
		}
	}
	if !found {
		t.Fatalf("history input = %#v, want function_call find_files", items)
	}
}

func TestResponsesProviderSafetyCheckDefaults(t *testing.T) {
	p := NewProviderWithModels("fake-key", "https://api.deepseek.com", []*provider.Model{{ID: "deepseek-flash"}})
	p.SetUseResponsesAPI(true)
	p.SetRequestDefaults(provider.RequestDefaults{SafetyCheck: "high"})
	req, err := p.buildResponsesRequest(provider.ChatParams{
		ModelID:  "deepseek-flash",
		Messages: []provider.Message{provider.NewUserMessage("hi")},
	}, "deepseek-flash", p.GetModel("deepseek-flash"), false, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.SafetyCheck == nil || req.SafetyCheck.Level != "high" {
		t.Fatalf("safety_check = %#v, want preset default high", req.SafetyCheck)
	}
}

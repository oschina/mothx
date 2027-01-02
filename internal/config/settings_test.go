package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDefaultSettings(t *testing.T) {
	s := DefaultSettings()

	if s.DefaultProvider != "deepseek-openai" {
		t.Errorf("expected default provider 'deepseek-openai', got '%s'", s.DefaultProvider)
	}

	if s.DefaultModel != "deepseek-flash" {
		t.Errorf("expected default model 'deepseek-flash', got '%s'", s.DefaultModel)
	}

	if s.DefaultMode != "agent" {
		t.Errorf("expected default mode 'agent', got '%s'", s.DefaultMode)
	}

	if s.Authored {
		t.Error("expected authored commits to be disabled by default")
	}
	if s.IsArtifactEnabled() || s.IsACPArtifactEnabled() {
		t.Fatal("artifact publishing must default to disabled for terminal and ACP runtimes")
	}
	*s.EnableArtifact = true
	if !s.IsArtifactEnabled() || s.IsACPArtifactEnabled() {
		t.Fatal("terminal artifact setting must not enable ACP artifacts")
	}
	*s.EnableArtifact = false
	*s.EnableACPArtifact = true
	if s.IsArtifactEnabled() || !s.IsACPArtifactEnabled() {
		t.Fatal("ACP artifact setting must not enable terminal artifacts")
	}

	if len(s.Providers) < 35 {
		t.Errorf("expected at least 35 providers, got %d", len(s.Providers))
	}

	if s.Providers["openai"] == nil {
		t.Fatal("expected default openai provider")
	}
	if s.Providers["openai"].MaxImagesPerRequest != 1500 {
		t.Fatalf("openai MaxImagesPerRequest = %d, want 1500", s.Providers["openai"].MaxImagesPerRequest)
	}
	if s.Providers["anthropic"] == nil {
		t.Fatal("expected default anthropic provider")
	}
	if s.Providers["xiaomi"] == nil {
		t.Fatal("expected default xiaomi provider")
	}
	if s.Providers["google-gemini"] == nil {
		t.Fatal("expected default google-gemini provider")
	}
	if s.Providers["google-vertex"] == nil {
		t.Fatal("expected default google-vertex provider")
	}

	for _, name := range []string{"openrouter", "openrouter-free-models", "minimax", "zai", "modelscope", "alibaba-standard", "alibaba-coding-plan", "alibaba-token-plan", "moark", "groq", "moonshotai", "xai", "together", "fireworks", "kimi-coding", "xiaomi-token-plan-cn"} {
		if s.Providers[name] == nil {
			t.Fatalf("expected default %s provider", name)
		}
	}
	if got := s.Providers["kimi-coding"].Headers["User-Agent"]; got != "opencode/1.17.18" {
		t.Fatalf("kimi-coding User-Agent = %q, want %q", got, "opencode/1.17.18")
	}
	for _, name := range []string{"openai", "codeok", "yescode"} {
		if got := s.Providers[name].Headers["User-Agent"]; got != "codex_cli_rs/0.144.4" {
			t.Fatalf("%s User-Agent = %q, want %q", name, got, "codex_cli_rs/0.144.4")
		}
	}
	kimiCoding := s.Providers["kimi-coding"]
	if kimiCoding.BaseURL != "https://api.kimi.com/coding/v1" || kimiCoding.API != "openai-chat" {
		t.Fatalf("kimi-coding endpoint = (%q, %q), want (%q, %q)", kimiCoding.BaseURL, kimiCoding.API, "https://api.kimi.com/coding/v1", "openai-chat")
	}
	if kimiCoding.ThinkingFormat != "kimi" {
		t.Fatalf("kimi-coding ThinkingFormat = %q, want kimi", kimiCoding.ThinkingFormat)
	}
	var k3 *ModelConfig
	for i := range kimiCoding.Models {
		if kimiCoding.Models[i].ID == "k3" {
			k3 = &kimiCoding.Models[i]
			break
		}
	}
	if k3 == nil || !k3.Reasoning || k3.ContextWindow != 1000000 {
		t.Fatalf("kimi-coding k3 = %#v, want reasoning model with 1M context", k3)
	}
	var k3_256k *ModelConfig
	for i := range kimiCoding.Models {
		if kimiCoding.Models[i].ID == "k3-256k" {
			k3_256k = &kimiCoding.Models[i]
			break
		}
	}
	if k3_256k == nil || !k3_256k.Reasoning || k3_256k.ContextWindow != 262144 || k3_256k.MaxTokens != 0 {
		t.Fatalf("kimi-coding k3-256k = %#v, want reasoning model with 256K context and 0 MaxTokens", k3_256k)
	}

	if s.DefaultThinkingLevel != "medium" {
		t.Errorf("expected thinking level 'medium', got '%s'", s.DefaultThinkingLevel)
	}
	if s.StatusLine.Enabled {
		t.Fatalf("expected statusLine disabled by default")
	}
	if s.StatusLine.Type != "command" {
		t.Fatalf("expected statusLine.type command, got %q", s.StatusLine.Type)
	}
	if s.StatusLine.TimeoutMs != 800 {
		t.Fatalf("expected statusLine.timeoutMs 800, got %d", s.StatusLine.TimeoutMs)
	}
	if s.StatusLine.Fallback != "builtin" {
		t.Fatalf("expected statusLine.fallback builtin, got %q", s.StatusLine.Fallback)
	}
	if s.WebSearch.Enabled == nil || *s.WebSearch.Enabled {
		t.Fatalf("expected web search to be disabled by default, got %#v", s.WebSearch.Enabled)
	}
	if s.WebSearch.Provider != "deepseek-openai" || s.WebSearch.BaseURL != "" || s.WebSearch.Backend != WebSearchBackendDeepSeek {
		t.Fatalf("unexpected web search defaults: %#v", s.WebSearch)
	}
	if !s.Retry.Enabled || s.Retry.MaxRetries != 5 || s.Retry.BaseDelayMs != 3000 {
		t.Fatalf("unexpected retry defaults: %#v", s.Retry)
	}
	if s.WebSearch.Token != "" {
		t.Fatalf("expected empty web search token by default, got %q", s.WebSearch.Token)
	}
}

func TestAuthoredSettingRoundTrip(t *testing.T) {
	data, err := json.Marshal(&Settings{Authored: true})
	if err != nil {
		t.Fatalf("marshal authored setting: %v", err)
	}
	if string(data) == "{}" || !json.Valid(data) {
		t.Fatalf("authored setting was not serialized: %s", data)
	}

	var decoded Settings
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal authored setting: %v", err)
	}
	if !decoded.Authored {
		t.Fatal("authored setting did not round-trip as enabled")
	}

	disabled, err := json.Marshal(&Settings{})
	if err != nil {
		t.Fatalf("marshal disabled setting: %v", err)
	}
	if strings.Contains(string(disabled), `"authored"`) {
		t.Fatalf("disabled authored setting should remain omitted, got %s", disabled)
	}
}

func TestDeepSeekAnthropicModelsMatchOfficialCatalog(t *testing.T) {
	pc := DefaultProviderConfig("deepseek-anthropic")
	if pc == nil {
		t.Fatal("deepseek-anthropic defaults missing")
	}
	if pc.BaseURL != "https://api.deepseek.com/anthropic" || pc.API != "anthropic-messages" {
		t.Fatalf("endpoint = %s API = %s", pc.BaseURL, pc.API)
	}
	assertDeepSeekOfficialModelCatalog(t, pc, "official Anthropic provider")
}

func TestDeepSeekOpenAIModelsMatchOfficialCatalog(t *testing.T) {
	pc := DefaultProviderConfig("deepseek-openai")
	if pc == nil {
		t.Fatal("deepseek-openai defaults missing")
	}
	if pc.BaseURL != "https://api.deepseek.com" || pc.API != "openai-responses" {
		t.Fatalf("endpoint = %s API = %s", pc.BaseURL, pc.API)
	}
	assertDeepSeekOfficialModelCatalog(t, pc, "official Responses provider")
}

func assertDeepSeekOfficialModelCatalog(t *testing.T, pc *ProviderConfig, providerLabel string) {
	t.Helper()
	models := map[string]ModelConfig{}
	for _, model := range pc.Models {
		models[model.ID] = model
	}
	flash, ok := models["deepseek-flash"]
	if !ok || !slices.Contains(flash.Input, "image") {
		t.Fatalf("deepseek-flash = %#v, want image input", flash)
	}
	pro, ok := models["deepseek-v4-pro"]
	if !ok || slices.Contains(pro.Input, "image") {
		t.Fatalf("deepseek-v4-pro = %#v, want text-only", pro)
	}
	if len(models) != 2 {
		t.Fatalf("%s models = %#v, want exactly deepseek-flash and deepseek-v4-pro", providerLabel, pc.Models)
	}
	for _, obsolete := range []string{"deepseek-v4-flash", "deepseek-v4-flash-vision-exp"} {
		if _, ok := models[obsolete]; ok {
			t.Fatalf("undocumented model %q remains in the %s", obsolete, providerLabel)
		}
	}
}

func TestAIAPINetworkProviderPreset(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-key")
	t.Setenv("AIAPI_NETWORK_API_KEY", "aiapi-key")

	s := DefaultSettings()
	pc := s.GetProviderConfig("aiapi-network")
	if pc == nil {
		t.Fatal("expected default aiapi-network provider")
	}
	if pc.BaseURL != "https://api.aiapi.network/v1" || pc.API != "openai-chat" {
		t.Fatalf("endpoint = (%q, %q)", pc.BaseURL, pc.API)
	}
	if got := s.ResolveKey("aiapi-network"); got != "aiapi-key" {
		t.Fatalf("ResolveKey = %q, want the AIAPI_NETWORK_API_KEY value", got)
	}
	if len(pc.Models) == 0 || pc.Models[0].ID != "glm-5.3-flash" {
		t.Fatalf("models = %#v, want glm-5.3-flash first", pc.Models)
	}
	if s.DefaultProvider == "aiapi-network" {
		t.Fatal("aiapi-network must not become the default provider")
	}
}

func TestGetProviderConfig(t *testing.T) {
	s := DefaultSettings()

	// Test existing provider (OpenAI Responses format by default)
	pc := s.GetProviderConfig("deepseek-openai")
	if pc == nil {
		t.Fatal("expected provider config, got nil")
	}

	if pc.API != "openai-responses" {
		t.Errorf("expected API 'openai-responses', got '%s'", pc.API)
	}

	// Test non-existing provider
	pc = s.GetProviderConfig("nonexistent")
	if pc != nil {
		t.Errorf("expected nil, got provider config")
	}
}

func TestGetModelConfig(t *testing.T) {
	s := DefaultSettings()

	// Test existing model
	mc := s.GetModelConfig("deepseek-openai", "deepseek-flash")
	if mc == nil {
		t.Fatal("expected model config, got nil")
	}

	if mc.Name != "DeepSeek Flash" {
		t.Errorf("expected name 'DeepSeek Flash', got '%s'", mc.Name)
	}

	// Test non-existing model
	mc = s.GetModelConfig("deepseek-openai", "nonexistent")
	if mc != nil {
		t.Errorf("expected nil, got model config")
	}

	// Test non-existing provider
	mc = s.GetModelConfig("nonexistent", "model")
	if mc != nil {
		t.Errorf("expected nil, got model config")
	}
}

func TestMoarkModelMaxTokens(t *testing.T) {
	s := DefaultSettings()
	want := map[string]int{
		"auto":                     0,
		"glm-5.1":                  131072,
		"qwen3.5-flash":            65536,
		"qwen3.6-flash":            65536,
		"qwen3.6-plus":             65536,
		"deepseek-v4-pro":          384000,
		"deepseek-v4-pro-0813":     0,
		"qwen3.7-max":              65536,
		"qwen3.8-max":              0,
		"qwen3.8-max-0902":         131072,
		"qwen3.8-27b":              0,
		"qwen3.8-omni-flash":       131072,
		"glm-5.3":                  131072,
		"glm-5.3-flash":            131072,
		"glm-5.4":                  131072,
		"ernie-5.0-thinking":       65536,
		"kimi-k2.5":                262144,
		"kimi-k2.6":                262144,
		"kimi-k2.7-code":           262144,
		"kimi-k3":                  262144,
		"kimi-k3.1-pro":            262144,
		"kimi-k3.1-pro-highspeed":  262144,
		"kimi-k3.2-flash":          262144,
		"glm-5":                    32768,
		"qwen3.7-plus":             65536,
		"minimax-m2.7":             131072,
		"minimax-m3":               128000,
		"MiniMax-M4":               262144,
		"MiniMax-M3.1-Flash":       0,
		"mimo-v2.5-pro":            131072,
		"mimo-v2.6-pro-ultraspeed": 131072,
		"gemma-4-26b-a4b-it":       32768,
		"deepseek-v4-flash":        384000,
		"deepseek-v4-flash-0731":   0,
		"deepseek-v4.1-flash":      0,
		"deepseek-v4.1-flash-1017": 0,
		"deepseek-v4.1-flash-1214": 0,
		"hy4-flash":                0,
		"hy4":                      0,
		"Qwen4-Max":                0,
		"qwen4-35b-a3b":            65536,
		"step-3.7-flash":           16384,
		"step-5":                   65536,
		"qwen3.8-flash":            0,
	}

	moark := s.Providers["moark"]
	if moark == nil {
		t.Fatal("expected moark provider")
	}
	if moark.MaxImagesPerRequest != 5 {
		t.Fatalf("moark MaxImagesPerRequest = %d, want 5", moark.MaxImagesPerRequest)
	}
	if len(moark.Models) != len(want) {
		t.Fatalf("moark models = %d, want %d", len(moark.Models), len(want))
	}
	for _, model := range moark.Models {
		wantMaxTokens, ok := want[model.ID]
		if !ok {
			t.Fatalf("unexpected moark model %q", model.ID)
		}
		if model.MaxTokens != wantMaxTokens {
			t.Fatalf("moark %s MaxTokens = %d, want %d", model.ID, model.MaxTokens, wantMaxTokens)
		}
	}
}

func TestMoarkHy4FlashAndQwen4MaxDefaults(t *testing.T) {
	s := DefaultSettings()
	// Qwen4-Max is multimodal: text, image, and video input.
	wantInputs := map[string][]string{
		"hy4-flash": {"text", "image"},
		"Qwen4-Max": {"text", "image", "video"},
	}
	for _, providerName := range []string{"moark"} {
		for _, modelID := range []string{"hy4-flash", "Qwen4-Max"} {
			model := s.GetModelConfig(providerName, modelID)
			if model == nil {
				t.Fatalf("%s missing %s", providerName, modelID)
			}
			if !model.Reasoning || model.ContextWindow != 1000000 {
				t.Fatalf("%s %s = %#v, want reasoning model with 1M context", providerName, modelID, model)
			}
			wantInput := wantInputs[modelID]
			if len(model.Input) != len(wantInput) {
				t.Fatalf("%s %s input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
			}
			for i := range wantInput {
				if model.Input[i] != wantInput[i] {
					t.Fatalf("%s %s input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
				}
			}
			if model.MaxTokens != 0 || model.MaxTokensWasSet() {
				t.Fatalf("%s %s maxTokens = %d, explicitly set = %v; want 0, false", providerName, modelID, model.MaxTokens, model.MaxTokensWasSet())
			}
			if model.Compat == nil || model.Compat.ThinkingFormat != "deepseek-v4.1" {
				t.Fatalf("%s %s compat = %#v, want deepseek-v4.1 effort scale", providerName, modelID, model.Compat)
			}
		}
	}
}

func TestMoarkQwen435BA3BDefaults(t *testing.T) {
	s := DefaultSettings()
	model := s.GetModelConfig("moark", "qwen4-35b-a3b")
	if model == nil {
		t.Fatal("moark missing qwen4-35b-a3b")
	}
	if !model.Reasoning || model.ContextWindow != 1000000 {
		t.Fatalf("qwen4-35b-a3b = %#v, want reasoning model with 1M context", model)
	}
	if model.MaxTokens != 65536 {
		t.Fatalf("qwen4-35b-a3b maxTokens = %d, want 65536", model.MaxTokens)
	}
	if len(model.Input) != 2 || model.Input[0] != "text" || model.Input[1] != "image" {
		t.Fatalf("qwen4-35b-a3b input = %#v, want text,image", model.Input)
	}
	if model.Compat == nil || model.Compat.ThinkingFormat != "thinking-only" {
		t.Fatalf("qwen4-35b-a3b compat = %#v, want the endpoint's thinking switch (no reasoning_effort)", model.Compat)
	}
}

func TestMoarkGLM54Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "glm-5.4")
		if model == nil {
			t.Fatalf("%s missing glm-5.4", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s glm-5.4 = %#v, want reasoning model with 1M context", providerName, model)
		}
		if model.MaxTokens != 131072 {
			t.Fatalf("%s glm-5.4 maxTokens = %d, want 131072", providerName, model.MaxTokens)
		}
		if len(model.Input) != 2 || model.Input[0] != "text" || model.Input[1] != "image" {
			t.Fatalf("%s glm-5.4 input = %#v, want text,image", providerName, model.Input)
		}
	}
}

func TestMoarkStep5Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "step-5")
		if model == nil {
			t.Fatalf("%s missing step-5", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s step-5 = %#v, want reasoning model with 1M context", providerName, model)
		}
		if model.MaxTokens != 65536 {
			t.Fatalf("%s step-5 maxTokens = %d, want 65536", providerName, model.MaxTokens)
		}
		if len(model.Input) != 3 || model.Input[0] != "text" || model.Input[1] != "image" || model.Input[2] != "video" {
			t.Fatalf("%s step-5 input = %#v, want text,image,video", providerName, model.Input)
		}
		if model.Compat == nil || model.Compat.ThinkingFormat != "stepfun" {
			t.Fatalf("%s step-5 compat = %#v, want stepfun effort scale", providerName, model.Compat)
		}
	}
}

func TestMoarkMiMoV26ProUltraSpeedDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "mimo-v2.6-pro-ultraspeed")
		if model == nil {
			t.Fatalf("%s missing mimo-v2.6-pro-ultraspeed", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 {
			t.Fatalf("%s mimo-v2.6-pro-ultraspeed = %#v, want reasoning model with 1M context", providerName, model)
		}
		if model.MaxTokens != 131072 {
			t.Fatalf("%s mimo-v2.6-pro-ultraspeed maxTokens = %d, want 131072", providerName, model.MaxTokens)
		}
		if len(model.Input) != 2 || model.Input[0] != "text" || model.Input[1] != "image" {
			t.Fatalf("%s mimo-v2.6-pro-ultraspeed input = %#v, want text,image", providerName, model.Input)
		}
	}
}

func TestMoarkHy4Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "hy4")
		if model == nil {
			t.Fatalf("%s missing hy4", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s hy4 = %#v, want reasoning model with 1M context", providerName, model)
		}
		if len(model.Input) != 1 || model.Input[0] != "text" {
			t.Fatalf("%s hy4 input = %#v, want text only", providerName, model.Input)
		}
		if model.MaxTokens != 0 || model.MaxTokensWasSet() {
			t.Fatalf("%s hy4 maxTokens = %d, explicitly set = %v; want 0, false", providerName, model.MaxTokens, model.MaxTokensWasSet())
		}
		if model.Compat == nil || model.Compat.ThinkingFormat != "deepseek-v4.1" {
			t.Fatalf("%s hy4 compat = %#v, want deepseek-v4.1 effort scale", providerName, model.Compat)
		}
	}
}

func TestTencentHYPlanOnlyExposesHy4Models(t *testing.T) {
	s := DefaultSettings()
	want := map[string][]string{
		"hy4":       {"text"},
		"hy4-flash": {"text", "image"},
	}
	for _, providerName := range []string{"tencent-hy-plan", "tencent-hy-plan-anthropic"} {
		providerConfig := s.Providers[providerName]
		if providerConfig == nil {
			t.Fatalf("expected %s provider", providerName)
		}
		if len(providerConfig.Models) != len(want) {
			t.Fatalf("%s models = %d, want %d", providerName, len(providerConfig.Models), len(want))
		}
		for _, model := range providerConfig.Models {
			wantInput, ok := want[model.ID]
			if !ok {
				t.Fatalf("unexpected %s model %q", providerName, model.ID)
			}
			if !model.Reasoning || model.ContextWindow != 1000000 || model.MaxTokens != 65536 {
				t.Fatalf("%s %s = %#v, want reasoning model with 1M context and 65536 max output", providerName, model.ID, model)
			}
			if len(model.Input) != len(wantInput) {
				t.Fatalf("%s %s input = %#v, want %#v", providerName, model.ID, model.Input, wantInput)
			}
			for i := range wantInput {
				if model.Input[i] != wantInput[i] {
					t.Fatalf("%s %s input = %#v, want %#v", providerName, model.ID, model.Input, wantInput)
				}
			}
		}
	}
}

func TestAlibabaTokenPlanCatalog(t *testing.T) {
	s := DefaultSettings()
	providerConfig := s.Providers["alibaba-token-plan"]
	if providerConfig == nil {
		t.Fatal("expected alibaba-token-plan provider")
	}
	if got, want := providerConfig.BaseURL, "https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1"; got != want {
		t.Fatalf("alibaba-token-plan BaseURL = %q, want %q", got, want)
	}
	wantIDs := []string{"auto", "qwen4-max", "qwen3.8-max", "qwen3.8-flash", "deepseek-v4.1-flash-1017", "deepseek-v4.1-flash", "glm-5.3"}
	if len(providerConfig.Models) != len(wantIDs) {
		t.Fatalf("alibaba-token-plan models = %d, want %d", len(providerConfig.Models), len(wantIDs))
	}
	for i, wantID := range wantIDs {
		if got := providerConfig.Models[i].ID; got != wantID {
			t.Fatalf("alibaba-token-plan model[%d] = %q, want %q", i, got, wantID)
		}
	}
	qwen4 := s.GetModelConfig("alibaba-token-plan", "qwen4-max")
	if qwen4 == nil || qwen4.Compat == nil || qwen4.Compat.ThinkingFormat != "qwen" {
		t.Fatalf("alibaba-token-plan qwen4-max = %#v, want qwen thinking format", qwen4)
	}
	wantQwen4Input := []string{"text", "image", "video"}
	if len(qwen4.Input) != len(wantQwen4Input) {
		t.Fatalf("alibaba-token-plan qwen4-max input = %#v, want %#v", qwen4.Input, wantQwen4Input)
	}
	for i := range wantQwen4Input {
		if qwen4.Input[i] != wantQwen4Input[i] {
			t.Fatalf("alibaba-token-plan qwen4-max input = %#v, want %#v", qwen4.Input, wantQwen4Input)
		}
	}
}

func TestXiaomiTokenPlanUltraSpeedModel(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"xiaomi-token-plan-ams", "xiaomi-token-plan-cn", "xiaomi-token-plan-sgp"} {
		if s.Providers[providerName] == nil {
			t.Fatalf("expected %s provider", providerName)
		}
		model := s.GetModelConfig(providerName, "mimo-v2.6-pro-ultraspeed")
		if model == nil {
			t.Fatalf("%s missing mimo-v2.6-pro-ultraspeed", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 || model.MaxTokens != 131072 {
			t.Fatalf("%s mimo-v2.6-pro-ultraspeed = %#v, want reasoning model with 1M context and 131072 max output", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if !slices.Equal(model.Input, wantInput) {
			t.Fatalf("%s mimo-v2.6-pro-ultraspeed input = %#v, want %#v", providerName, model.Input, wantInput)
		}
	}
}

func TestMoarkQwen3827BDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "qwen3.8-27b")
		if model == nil {
			t.Fatalf("%s missing qwen3.8-27b", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s qwen3.8-27b = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image", "video"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s qwen3.8-27b input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s qwen3.8-27b input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 0 || model.MaxTokensWasSet() {
			t.Fatalf("%s qwen3.8-27b maxTokens = %d, explicitly set = %v; want 0, false", providerName, model.MaxTokens, model.MaxTokensWasSet())
		}
	}
}

func TestMoarkQwen38OmniFlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "qwen3.8-omni-flash")
		if model == nil {
			t.Fatalf("%s missing qwen3.8-omni-flash", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s qwen3.8-omni-flash = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image", "audio", "video"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s qwen3.8-omni-flash input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s qwen3.8-omni-flash input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 131072 {
			t.Fatalf("%s qwen3.8-omni-flash maxTokens = %d, want 131072", providerName, model.MaxTokens)
		}
	}
}

func TestMoarkQwen38FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "qwen3.8-flash")
		if model == nil {
			t.Fatalf("%s missing qwen3.8-flash", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s qwen3.8-flash = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s qwen3.8-flash input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s qwen3.8-flash input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 0 || model.MaxTokensWasSet() {
			t.Fatalf("%s qwen3.8-flash maxTokens = %d, explicitly set = %v; want 0, false", providerName, model.MaxTokens, model.MaxTokensWasSet())
		}
	}
}

func TestMoarkQwen38Max0902Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "qwen3.8-max-0902")
		if model == nil {
			t.Fatalf("%s missing qwen3.8-max-0902", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s qwen3.8-max-0902 = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s qwen3.8-max-0902 input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s qwen3.8-max-0902 input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 131072 {
			t.Fatalf("%s qwen3.8-max-0902 maxTokens = %d, want 131072", providerName, model.MaxTokens)
		}
	}
}

func TestMoarkGLM53FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "glm-5.3-flash")
		if model == nil {
			t.Fatalf("%s missing glm-5.3-flash", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s glm-5.3-flash = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s glm-5.3-flash input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s glm-5.3-flash input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 131072 {
			t.Fatalf("%s glm-5.3-flash maxTokens = %d, want 131072", providerName, model.MaxTokens)
		}
	}
}

func TestMoarkDeepSeekV41FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, modelID := range []string{"deepseek-v4.1-flash", "deepseek-v4.1-flash-1017", "deepseek-v4.1-flash-1214"} {
		model := s.GetModelConfig("moark", modelID)
		if model == nil {
			t.Fatalf("moark missing %s", modelID)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("moark %s = %#v, want reasoning model with 1M context", modelID, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("moark %s input = %#v, want %#v", modelID, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("moark %s input = %#v, want %#v", modelID, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 0 || model.MaxTokensWasSet() {
			t.Fatalf("moark %s maxTokens = %d, explicitly set = %v; want 0, false", modelID, model.MaxTokens, model.MaxTokensWasSet())
		}
	}
}

func TestMoarkKimiK31ProDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		for _, modelID := range []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed"} {
			model := s.GetModelConfig(providerName, modelID)
			if model == nil {
				t.Fatalf("%s missing %s", providerName, modelID)
			}
			if !model.Reasoning || model.ContextWindow != 1000000 || model.MaxTokens != 262144 {
				t.Fatalf("%s %s = %#v, want reasoning model with 1M context and 262144 max tokens", providerName, modelID, model)
			}
			wantInput := []string{"text", "image"}
			if len(model.Input) != len(wantInput) {
				t.Fatalf("%s %s input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
			}
			for i := range wantInput {
				if model.Input[i] != wantInput[i] {
					t.Fatalf("%s %s input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
				}
			}
			if model.Compat == nil || model.Compat.ThinkingFormat != "kimi" {
				t.Fatalf("%s %s compat = %#v, want kimi thinking format", providerName, modelID, model.Compat)
			}
		}
	}
}

func TestMoarkKimiK32FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	model := s.GetModelConfig("moark", "kimi-k3.2-flash")
	if model == nil {
		t.Fatal("moark missing kimi-k3.2-flash")
	}
	if !model.Reasoning || model.ContextWindow != 1000000 || model.MaxTokens != 262144 {
		t.Fatalf("moark kimi-k3.2-flash = %#v, want reasoning model with 1M context and 262144 max tokens", model)
	}
	wantInput := []string{"text", "image"}
	if len(model.Input) != len(wantInput) {
		t.Fatalf("moark kimi-k3.2-flash input = %#v, want %#v", model.Input, wantInput)
	}
	for i := range wantInput {
		if model.Input[i] != wantInput[i] {
			t.Fatalf("moark kimi-k3.2-flash input = %#v, want %#v", model.Input, wantInput)
		}
	}
	if model.Compat == nil || model.Compat.ThinkingFormat != "kimi" {
		t.Fatalf("moark kimi-k3.2-flash compat = %#v, want kimi thinking format", model.Compat)
	}
}

func TestMoarkMiniMaxM31FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "MiniMax-M3.1-Flash")
		if model == nil {
			t.Fatalf("%s missing MiniMax-M3.1-Flash", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1000000 {
			t.Fatalf("%s MiniMax-M3.1-Flash = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image", "video"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s MiniMax-M3.1-Flash input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s MiniMax-M3.1-Flash input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 0 || model.MaxTokensWasSet() {
			t.Fatalf("%s MiniMax-M3.1-Flash maxTokens = %d, explicitly set = %v; want 0, false", providerName, model.MaxTokens, model.MaxTokensWasSet())
		}
	}
}

func TestMoarkMiniMaxM4Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"moark"} {
		model := s.GetModelConfig(providerName, "MiniMax-M4")
		if model == nil {
			t.Fatalf("%s missing MiniMax-M4", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 {
			t.Fatalf("%s MiniMax-M4 = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image", "video"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s MiniMax-M4 input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s MiniMax-M4 input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if model.MaxTokens != 262144 {
			t.Fatalf("%s MiniMax-M4 maxTokens = %d, want 262144 (live-verified output ceiling)", providerName, model.MaxTokens)
		}
		if model.Compat == nil || model.Compat.ThinkingFormat != "stepfun" {
			t.Fatalf("%s MiniMax-M4 compat = %#v, want stepfun effort scale (low/medium/high/xhigh/max)", providerName, model.Compat)
		}
	}
}

func TestVolcengineChannelsDeepSeekV41FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"volcengine", "volcengine-agentplan", "volcengine-codingplan"} {
		model := s.GetModelConfig(providerName, "deepseek-v4.1-flash")
		if model == nil {
			t.Fatalf("%s missing deepseek-v4.1-flash", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 {
			t.Fatalf("%s deepseek-v4.1-flash = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s deepseek-v4.1-flash input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s deepseek-v4.1-flash input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
	}
}

func TestVolcengineChannelsDeepSeekV41FlashEconomyDefaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"volcengine", "volcengine-agentplan", "volcengine-codingplan"} {
		model := s.GetModelConfig(providerName, "deepseek-v4.1-flash-economy")
		if model == nil {
			t.Fatalf("%s missing deepseek-v4.1-flash-economy", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 {
			t.Fatalf("%s deepseek-v4.1-flash-economy = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s deepseek-v4.1-flash-economy input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s deepseek-v4.1-flash-economy input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		if providerName == "volcengine" {
			if model.MaxTokens != 262144 {
				t.Fatalf("%s deepseek-v4.1-flash-economy maxTokens = %d, want 262144", providerName, model.MaxTokens)
			}
		} else if model.MaxTokens != 100000 {
			t.Fatalf("%s deepseek-v4.1-flash-economy maxTokens = %d, want 100000", providerName, model.MaxTokens)
		}
	}
}

func TestVolcengineChannelsMiniMaxM4Defaults(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"volcengine", "volcengine-agentplan", "volcengine-codingplan"} {
		model := s.GetModelConfig(providerName, "minimax-m4")
		if model == nil {
			t.Fatalf("%s missing minimax-m4", providerName)
		}
		if !model.Reasoning || model.ContextWindow != 1048576 {
			t.Fatalf("%s minimax-m4 = %#v, want reasoning model with 1M context", providerName, model)
		}
		wantInput := []string{"text", "image"}
		if len(model.Input) != len(wantInput) {
			t.Fatalf("%s minimax-m4 input = %#v, want %#v", providerName, model.Input, wantInput)
		}
		for i := range wantInput {
			if model.Input[i] != wantInput[i] {
				t.Fatalf("%s minimax-m4 input = %#v, want %#v", providerName, model.Input, wantInput)
			}
		}
		wantMaxTokens := 100000
		if providerName == "volcengine" {
			wantMaxTokens = 262144
		}
		if model.MaxTokens != wantMaxTokens {
			t.Fatalf("%s minimax-m4 maxTokens = %d, want %d", providerName, model.MaxTokens, wantMaxTokens)
		}
	}
}

func TestVolcengineChannelsTurbo22Defaults(t *testing.T) {
	s := DefaultSettings()
	cases := []struct {
		providerName string
		modelIDs     []string
		maxTokens    int
	}{
		{providerName: "volcengine", modelIDs: []string{"doubao-seed-2-2-turbo-261215", "coze-2-2-turbo-261215"}, maxTokens: 262144},
		{providerName: "volcengine-agentplan", modelIDs: []string{"doubao-seed-2.2-turbo", "coze-2.2-turbo"}, maxTokens: 100000},
		{providerName: "volcengine-codingplan", modelIDs: []string{"doubao-seed-2.2-turbo", "coze-2.2-turbo"}, maxTokens: 100000},
	}
	for _, tc := range cases {
		for _, modelID := range tc.modelIDs {
			model := s.GetModelConfig(tc.providerName, modelID)
			if model == nil {
				t.Fatalf("%s missing %s", tc.providerName, modelID)
			}
			if !model.Reasoning {
				t.Fatalf("%s %s Reasoning = false, want true", tc.providerName, modelID)
			}
			if model.ContextWindow != 1048576 {
				t.Fatalf("%s %s ContextWindow = %d, want 1048576", tc.providerName, modelID, model.ContextWindow)
			}
			if model.MaxTokens != tc.maxTokens {
				t.Fatalf("%s %s MaxTokens = %d, want %d", tc.providerName, modelID, model.MaxTokens, tc.maxTokens)
			}
			wantInput := []string{"text", "image"}
			if len(model.Input) != len(wantInput) {
				t.Fatalf("%s %s Input = %#v, want %#v", tc.providerName, modelID, model.Input, wantInput)
			}
			for i := range wantInput {
				if model.Input[i] != wantInput[i] {
					t.Fatalf("%s %s Input = %#v, want %#v", tc.providerName, modelID, model.Input, wantInput)
				}
			}
		}
	}
}

func TestVolcenginePlanModelsUseSharedMaxTokens(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"volcengine-agentplan", "volcengine-codingplan"} {
		p := s.Providers[providerName]
		if p == nil {
			t.Fatalf("expected %s provider", providerName)
		}
		for _, model := range p.Models {
			if model.ID == "glm-5.3" || model.ID == "glm-5.3-flash" || model.ID == "glm-5.4" {
				if model.MaxTokens != 0 {
					t.Fatalf("%s %s MaxTokens = %d, want 0 (provider default)", providerName, model.ID, model.MaxTokens)
				}
				continue
			}
			if model.MaxTokens != 100000 {
				t.Fatalf("%s %s MaxTokens = %d, want 100000", providerName, model.ID, model.MaxTokens)
			}
		}
	}
}

func TestSenseNovaDefaults(t *testing.T) {
	s := DefaultSettings()
	p := s.Providers["sensenova"]
	if p == nil {
		t.Fatal("expected default sensenova provider")
	}
	if p.BaseURL != "https://token.sensenova.cn/v1" || p.API != "openai-chat" {
		t.Fatalf("sensenova endpoint = (%q, %q), want (%q, %q)", p.BaseURL, p.API, "https://token.sensenova.cn/v1", "openai-chat")
	}
	model := s.GetModelConfig("sensenova", "sensenova-6.8-flash")
	if model == nil {
		t.Fatal("sensenova missing sensenova-6.8-flash")
	}
	if !model.Reasoning || model.ContextWindow != 1000000 || model.MaxTokens != 131072 {
		t.Fatalf("sensenova-6.8-flash = %#v, want reasoning model with 1M context and 128K output", model)
	}
	wantInput := []string{"text", "image"}
	if len(model.Input) != len(wantInput) {
		t.Fatalf("sensenova-6.8-flash input = %#v, want %#v", model.Input, wantInput)
	}
	for i := range wantInput {
		if model.Input[i] != wantInput[i] {
			t.Fatalf("sensenova-6.8-flash input = %#v, want %#v", model.Input, wantInput)
		}
	}

	lite := s.GetModelConfig("sensenova", "sensenova-6.8-flash-lite")
	if lite == nil {
		t.Fatal("sensenova missing sensenova-6.8-flash-lite")
	}
	if !lite.Reasoning || lite.ContextWindow != 1000000 || lite.MaxTokens != 131072 {
		t.Fatalf("sensenova-6.8-flash-lite = %#v, want reasoning model with 1M context and 128K output", lite)
	}
	if len(lite.Input) != len(wantInput) {
		t.Fatalf("sensenova-6.8-flash-lite input = %#v, want %#v", lite.Input, wantInput)
	}
	for i := range wantInput {
		if lite.Input[i] != wantInput[i] {
			t.Fatalf("sensenova-6.8-flash-lite input = %#v, want %#v", lite.Input, wantInput)
		}
	}
}

func TestMinimaxM31FlashDefaults(t *testing.T) {
	s := DefaultSettings()
	model := s.GetModelConfig("minimax", "MiniMax-M3.1-Flash")
	if model == nil {
		t.Fatal("minimax missing MiniMax-M3.1-Flash")
	}
	if !model.Reasoning || model.ContextWindow != 1000000 {
		t.Fatalf("MiniMax-M3.1-Flash = %#v, want reasoning model with 1M context", model)
	}
	wantInput := []string{"text", "image"}
	if len(model.Input) != len(wantInput) {
		t.Fatalf("MiniMax-M3.1-Flash input = %#v, want %#v", model.Input, wantInput)
	}
	for i := range wantInput {
		if model.Input[i] != wantInput[i] {
			t.Fatalf("MiniMax-M3.1-Flash input = %#v, want %#v", model.Input, wantInput)
		}
	}
	// The preset declares the full context window as the model's output
	// ceiling; the runtime still applies its normal output-token default.
	if model.MaxTokens != 1000000 {
		t.Fatalf("MiniMax-M3.1-Flash MaxTokens = %d, want 1000000 (context-window ceiling)", model.MaxTokens)
	}
	// Thinking intensity rides the adaptive output_config.effort format.
	if model.Compat == nil || model.Compat.ThinkingFormat != "adaptive" {
		t.Fatalf("MiniMax-M3.1-Flash compat = %#v, want thinkingFormat adaptive", model.Compat)
	}
}

func TestMinimaxMiniMaxM4Defaults(t *testing.T) {
	s := DefaultSettings()
	model := s.GetModelConfig("minimax", "MiniMax-M4")
	if model == nil {
		t.Fatal("minimax missing MiniMax-M4")
	}
	if !model.Reasoning || model.ContextWindow != 1048576 {
		t.Fatalf("MiniMax-M4 = %#v, want reasoning model with 1M context", model)
	}
	wantInput := []string{"text", "image"}
	if len(model.Input) != len(wantInput) {
		t.Fatalf("MiniMax-M4 input = %#v, want %#v", model.Input, wantInput)
	}
	for i := range wantInput {
		if model.Input[i] != wantInput[i] {
			t.Fatalf("MiniMax-M4 input = %#v, want %#v", model.Input, wantInput)
		}
	}
	// Live-verified output ceiling: max_tokens 262144 passes on MiniMax-M4,
	// 262145 is rejected with "does not support max tokens > 262144".
	if model.MaxTokens != 262144 {
		t.Fatalf("MiniMax-M4 MaxTokens = %d, want 262144 (verified output ceiling)", model.MaxTokens)
	}
	// Thinking intensity rides the adaptive output_config.effort format; M4
	// requires adaptive thinking, so its documented effort scale
	// low/medium/high/xhigh/max maps 1:1 through anthropicAdaptiveEffort.
	if model.Compat == nil || model.Compat.ThinkingFormat != "adaptive" {
		t.Fatalf("MiniMax-M4 compat = %#v, want thinkingFormat adaptive", model.Compat)
	}
}

func TestRecordModelCompatFallbackPersists(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	disabled := false
	if err := RecordModelCompatFallback("moark", "deepseek-v4.1-flash-1017", ModelCompatFallback{
		ThinkingFormat:          "thinking-only",
		SupportsReasoningEffort: &disabled,
	}); err != nil {
		t.Fatalf("RecordModelCompatFallback: %v", err)
	}

	loaded, err := LoadGlobalSettingsOrDefault()
	if err != nil {
		t.Fatalf("LoadGlobalSettingsOrDefault: %v", err)
	}
	persisted := loaded.GetModelConfig("moark", "deepseek-v4.1-flash-1017")
	if persisted == nil || persisted.Compat == nil || persisted.Compat.ThinkingFormat != "thinking-only" || persisted.Compat.SupportsReasoningEffort == nil || *persisted.Compat.SupportsReasoningEffort {
		t.Fatalf("persisted compat = %#v, want thinking-only with effort disabled", persisted)
	}
	// The written model list keeps builtin metadata and ordering.
	models := loaded.Providers["moark"].Models
	if len(models) < 3 || models[0].ID != "deepseek-v4.1-flash-1214" || models[1].ID != "deepseek-v4.1-flash-1017" || models[2].ID != "deepseek-v4.1-flash" {
		t.Fatalf("persisted model order = %#v, want builtin order preserved", modelIDs(models))
	}
	if persisted.ContextWindow != 1000000 {
		t.Fatalf("persisted contextWindow = %d, want 1000000", persisted.ContextWindow)
	}
	// Unrelated providers are not materialized into settings.json.
	if raw, err := os.ReadFile(GlobalSettingsPath()); err != nil {
		t.Fatalf("read settings: %v", err)
	} else if strings.Contains(string(raw), `"openai"`) {
		t.Fatal("unrelated providers must stay sparse in settings.json")
	}
}

func modelIDs(models []ModelConfig) []string {
	ids := make([]string, len(models))
	for i := range models {
		ids[i] = models[i].ID
	}
	return ids
}

func TestVolcengineChannelsOmitRetiredModels(t *testing.T) {
	s := DefaultSettings()
	retired := []string{"kimi-k2.7-code", "doubao-seed-2.1-turbo", "doubao-seed-2-1-turbo-260628", "minimax-m3"}
	for _, providerName := range []string{"volcengine", "volcengine-agentplan", "volcengine-codingplan"} {
		p := s.Providers[providerName]
		if p == nil {
			t.Fatalf("expected %s provider", providerName)
		}
		for _, modelID := range retired {
			if s.GetModelConfig(providerName, modelID) != nil {
				t.Fatalf("%s still lists retired model %q", providerName, modelID)
			}
		}
	}
}

func TestVolcengineGLMModelsUseOneMillionContextAndProviderDefaultMaxTokens(t *testing.T) {
	s := DefaultSettings()
	for _, providerName := range []string{"volcengine", "volcengine-agentplan", "volcengine-codingplan"} {
		for _, modelID := range []string{"glm-5.3", "glm-5.3-flash", "glm-5.4"} {
			model := s.GetModelConfig(providerName, modelID)
			if model == nil {
				t.Fatalf("%s %s is missing", providerName, modelID)
			}
			if model.ContextWindow != 1000000 {
				t.Fatalf("%s %s ContextWindow = %d, want 1000000", providerName, modelID, model.ContextWindow)
			}
			if model.MaxTokens != 0 {
				t.Fatalf("%s %s MaxTokens = %d, want 0", providerName, modelID, model.MaxTokens)
			}
			if !model.Reasoning {
				t.Fatalf("%s %s Reasoning = false, want true", providerName, modelID)
			}
			wantInput := []string{"text"}
			if modelID == "glm-5.3-flash" || modelID == "glm-5.4" {
				wantInput = []string{"text", "image"}
			}
			if len(model.Input) != len(wantInput) {
				t.Fatalf("%s %s Input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
			}
			for i := range wantInput {
				if model.Input[i] != wantInput[i] {
					t.Fatalf("%s %s Input = %#v, want %#v", providerName, modelID, model.Input, wantInput)
				}
			}
		}
	}
}
func TestVolcengineAgentPlanKimiK3Context(t *testing.T) {
	s := DefaultSettings()
	model := s.GetModelConfig("volcengine-agentplan", "kimi-k3")
	if model == nil || model.ContextWindow != 1000000 {
		t.Fatalf("volcengine-agentplan kimi-k3 = %#v, want 1M context", model)
	}
}

func TestDefaultAgnesProviders(t *testing.T) {
	s := DefaultSettings()
	wantEndpoints := map[string]string{
		"agnes":    "https://apihub.agnes-ai.com/v1",
		"agnes-cn": "https://api.agnes-ai.cn/v1",
	}
	wantModels := map[string]struct {
		contextWindow int
		maxTokens     int
	}{
		"agnes-2.5-flash": {200000, 0},
		"agnes-2.5-pro":   {256000, 0},
		"agnes-3.0-flash": {512000, 65535},
	}

	for name, baseURL := range wantEndpoints {
		provider := s.Providers[name]
		if provider == nil {
			t.Fatalf("expected default %s provider", name)
		}
		if provider.Vendor != "agnes" {
			t.Fatalf("%s vendor = %q, want agnes", name, provider.Vendor)
		}
		if provider.BaseURL != baseURL || provider.API != "openai-chat" {
			t.Fatalf("%s endpoint = (%q, %q), want (%q, openai-chat)", name, provider.BaseURL, provider.API, baseURL)
		}
		if len(provider.Models) != len(wantModels) {
			t.Fatalf("%s model count = %d, want %d", name, len(provider.Models), len(wantModels))
		}
		for modelID, want := range wantModels {
			model := s.GetModelConfig(name, modelID)
			if model == nil {
				t.Fatalf("%s missing model %q", name, modelID)
			}
			if model.ContextWindow != want.contextWindow {
				t.Fatalf("%s %s context window = %d, want %d", name, modelID, model.ContextWindow, want.contextWindow)
			}
			if model.MaxTokens != want.maxTokens {
				t.Fatalf("%s %s maxTokens = %d, want %d", name, modelID, model.MaxTokens, want.maxTokens)
			}
			if want.maxTokens == 0 && model.MaxTokensWasSet() {
				t.Fatalf("%s %s must omit maxTokens so the provider default applies", name, modelID)
			}
			if !model.Reasoning {
				t.Fatalf("%s %s must support reasoning", name, modelID)
			}
			if !slices.Contains(model.Input, "text") || !slices.Contains(model.Input, "image") {
				t.Fatalf("%s %s input = %v, want text+image", name, modelID, model.Input)
			}
		}
	}
}

func TestRoutedProviderModelMaxTokensAreExplicit(t *testing.T) {
	s := DefaultSettings()
	wantByProvider := map[string]map[string]int{
		"openrouter-free-models": {
			"tencent/hy3": 38106,
		},
		"minimax": {
			"MiniMax-M4":             262144,
			"MiniMax-M3.1-Flash":     1000000,
			"MiniMax-M3":             128000,
			"MiniMax-M2.7":           131072,
			"MiniMax-M2.7-highspeed": 131072,
			"MiniMax-M2.5":           131072,
			"MiniMax-M2.5-highspeed": 131072,
		},
		"modelscope": {
			"deepseek-ai/DeepSeek-V4-Flash-0731":         384000,
			"deepseek-ai/DeepSeek-V4-Pro":                384000,
			"deepseek-ai/DeepSeek-V4-Pro-0813":           384000,
			"MedAIBase/AntAngelMed":                      16384,
			"meituan-longcat/LongCat-Flash-Lite":         32768,
			"MiniMax/MiniMax-M1-80k":                     80000,
			"MiniMax/MiniMax-M3":                         128000,
			"mistralai/Mistral-Large-Instruct-2407":      32768,
			"MusePublic/Qwen-Image-Edit":                 16384,
			"opencompass/CompassJudger-1-32B-Instruct":   4096,
			"OpenGVLab/InternVL3_5-241B-A28B":            16384,
			"PaddlePaddle/ERNIE-4.5-0.3B-PT":             65536,
			"PaddlePaddle/ERNIE-4.5-21B-A3B-PT":          65536,
			"PaddlePaddle/ERNIE-4.5-300B-A47B-PT":        65536,
			"PaddlePaddle/ERNIE-4.5-VL-28B-A3B-PT":       65536,
			"Qwen/Qwen-Image-Edit":                       16384,
			"Qwen/Qwen3-14B":                             38912,
			"Qwen/Qwen3-235B-A22B":                       38912,
			"Qwen/Qwen3-235B-A22B-Instruct-2507":         65536,
			"Qwen/Qwen3-235B-A22B-Thinking-2507":         81920,
			"Qwen/Qwen3-30B-A3B":                         38912,
			"Qwen/Qwen3-30B-A3B-Thinking-2507":           81920,
			"Qwen/Qwen3-4B":                              38912,
			"Qwen/Qwen3-8B":                              38912,
			"Qwen/Qwen3-Coder-30B-A3B-Instruct":          65536,
			"Qwen/Qwen3-Next-80B-A3B-Instruct":           65536,
			"Qwen/Qwen3-Next-80B-A3B-Thinking":           81920,
			"Qwen/Qwen3-VL-235B-A22B-Instruct":           32768,
			"Qwen/Qwen3-VL-8B-Instruct":                  32768,
			"Qwen/Qwen3-VL-8B-Thinking":                  40960,
			"Qwen/Qwen3.5-122B-A10B":                     81920,
			"Qwen/Qwen3.5-27B":                           81920,
			"Qwen/Qwen3.5-35B-A3B":                       81920,
			"Qwen/Qwen3.5-397B-A17B":                     130000,
			"Qwen/Qwen3.8-27B":                           131072,
			"Shanghai_AI_Laboratory/Intern-S1":           32768,
			"Shanghai_AI_Laboratory/Intern-S1-mini":      32768,
			"Shanghai_AI_Laboratory/Intern-S2-Preview":   32768,
			"stepfun-ai/Step-3.5-Flash":                  32768,
			"stepfun-ai/Step-3.7-Flash":                  32768,
			"Tencent-Hunyuan/Hy3":                        131072,
			"XGenerationLab/XiYanSQL-QwenCoder-32B-2412": 16384,
			"XGenerationLab/XiYanSQL-QwenCoder-32B-2504": 16384,
			"ZhipuAI/GLM-4.7-Flash":                      131072,
			"ZhipuAI/GLM-5.2":                            131072,
		},
		"moark": {
			"glm-5.1":                  131072,
			"qwen3.6-plus":             65536,
			"deepseek-v4-pro":          384000,
			"deepseek-v4-pro-0813":     0,
			"qwen3.7-max":              65536,
			"qwen3.8-max":              0,
			"qwen3.8-max-0902":         131072,
			"qwen3.8-27b":              0,
			"qwen3.8-omni-flash":       131072,
			"glm-5.3":                  131072,
			"glm-5.3-flash":            131072,
			"kimi-k2.7-code":           262144,
			"kimi-k3":                  262144,
			"kimi-k3.1-pro":            262144,
			"kimi-k3.1-pro-highspeed":  262144,
			"kimi-k3.2-flash":          262144,
			"glm-5":                    32768,
			"qwen3.7-plus":             65536,
			"minimax-m2.7":             131072,
			"minimax-m3":               128000,
			"MiniMax-M4":               262144,
			"MiniMax-M3.1-Flash":       0,
			"deepseek-v4-flash":        384000,
			"deepseek-v4-flash-0731":   0,
			"deepseek-v4.1-flash":      0,
			"deepseek-v4.1-flash-1017": 0,
			"hy4-flash":                0,
			"hy4":                      0,
			"Qwen4-Max":                0,
			"qwen4-35b-a3b":            65536,
			"qwen3.8-flash":            0,
		},
		"alibaba-standard": {
			"qwen3.6-plus":      65536,
			"qwen3.7-plus":      65536,
			"qwen3.7-max":       65536,
			"glm-5.1":           131072,
			"deepseek-v4-pro":   384000,
			"deepseek-v4-flash": 384000,
		},
		"alibaba-coding-plan": {
			"qwen3.5-plus":         65536,
			"qwen3.6-plus":         65536,
			"qwen3.7-plus":         65536,
			"glm-5":                32768,
			"kimi-k2.5":            262144,
			"MiniMax-M2.5":         131072,
			"qwen3-coder-plus":     65536,
			"qwen3-coder-next":     65536,
			"qwen3-max-2026-01-23": 65536,
			"glm-4.7":              131072,
		},
		"alibaba-token-plan": {
			"auto":                     0,
			"qwen4-max":                0,
			"qwen3.8-max":              0,
			"qwen3.8-flash":            0,
			"deepseek-v4.1-flash-1017": 0,
			"deepseek-v4.1-flash":      0,
			"glm-5.3":                  131072,
		},
	}

	for providerName, wantModels := range wantByProvider {
		provider := s.Providers[providerName]
		if provider == nil {
			t.Fatalf("expected %s provider", providerName)
		}
		gotModels := map[string]int{}
		for _, model := range provider.Models {
			gotModels[model.ID] = model.MaxTokens
		}
		for modelID, wantMaxTokens := range wantModels {
			got, ok := gotModels[modelID]
			if !ok {
				t.Fatalf("%s missing model %q", providerName, modelID)
			}
			if got != wantMaxTokens {
				t.Fatalf("%s %s MaxTokens = %d, want %d", providerName, modelID, got, wantMaxTokens)
			}
			if got == 8192 {
				t.Fatalf("%s %s still uses placeholder MaxTokens 8192", providerName, modelID)
			}
		}
	}
}

func TestResolveConfigJSONExplicitZeroValuesOverrideDefaults(t *testing.T) {
	var runtime Settings
	data := []byte(`{
		"providers": {
			"longcat": {
				"vendor": "",
				"baseUrl": "",
				"headers": {},
				"models": [
					{
						"id": "LongCat-2.0",
						"reasoning": false,
						"input": [],
						"cost": null
					}
				]
			}
		}
	}`)
	if err := json.Unmarshal(data, &runtime); err != nil {
		t.Fatalf("unmarshal runtime: %v", err)
	}

	pc := ResolveProviderConfig("longcat", &runtime)
	if pc.Vendor != "" {
		t.Fatalf("Vendor = %q, want explicit empty override", pc.Vendor)
	}
	if pc.BaseURL != "" {
		t.Fatalf("BaseURL = %q, want explicit empty override", pc.BaseURL)
	}
	if pc.Headers == nil || len(pc.Headers) != 0 {
		t.Fatalf("Headers = %#v, want explicit empty map", pc.Headers)
	}
	if len(pc.Models) != 1 {
		t.Fatalf("Models = %d, want explicit one-model configuration", len(pc.Models))
	}

	mc := ResolveModelConfig("longcat", "LongCat-2.0", &runtime)
	if mc == nil {
		t.Fatal("expected model config")
	}
	if mc.Reasoning {
		t.Fatal("Reasoning = true, want explicit false override")
	}
	if mc.Input == nil || len(mc.Input) != 0 {
		t.Fatalf("Input = %#v, want explicit empty slice", mc.Input)
	}
	if mc.Cost != nil {
		t.Fatalf("Cost = %#v, want explicit null override", mc.Cost)
	}
	if mc.ContextWindow == 0 {
		t.Fatal("ContextWindow lost builtin default")
	}
}

func TestMergeModelConfigsKeepsBuiltinOnlyModels(t *testing.T) {
	builtin := []ModelConfig{
		{ID: "builtin-a", Name: "Builtin A", ContextWindow: 1000},
		{ID: "shared", Name: "Builtin Shared", ContextWindow: 1000},
	}
	runtime := []ModelConfig{{ID: "shared", Name: "Runtime Shared", MaxTokens: 2000}}
	merged := mergeModelConfigs(builtin, runtime)
	if len(merged) != 2 {
		t.Fatalf("merged models = %d, want 2", len(merged))
	}
	if merged[0].ID != "shared" || merged[0].Name != "Runtime Shared" {
		t.Fatalf("runtime override = %#v", merged[0])
	}
	if merged[1].ID != "builtin-a" || merged[1].ContextWindow != 1000 {
		t.Fatalf("builtin fallback = %#v", merged[1])
	}
}
func TestResolveProviderConfigPreservesFieldPresenceAcrossGlobalAndProject(t *testing.T) {
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	defer os.Chdir(oldWd)
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	configDir := filepath.Join(tmpDir, "config")
	t.Setenv("MOTHX_DIR", configDir)
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.WriteFile(GlobalSettingsPath(), []byte(`{
		"providers": {
			"longcat": {"apiKey": "global-key"}
		}
	}`), 0600); err != nil {
		t.Fatalf("write global settings: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(ProjectSettingsPath()), 0700); err != nil {
		t.Fatalf("mkdir project config dir: %v", err)
	}
	if err := os.WriteFile(ProjectSettingsPath(), []byte(`{
		"providers": {
			"longcat": {"baseUrl": "https://project.longcat.test"}
		}
	}`), 0600); err != nil {
		t.Fatalf("write project settings: %v", err)
	}

	s, err := LoadSettings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	pc := ResolveProviderConfig("longcat", s)
	if pc.APIKey != "global-key" {
		t.Fatalf("APIKey = %q, want global-key", pc.APIKey)
	}
	if pc.BaseURL != "https://project.longcat.test" {
		t.Fatalf("BaseURL = %q, want project override", pc.BaseURL)
	}
}

func TestConfigDir(t *testing.T) {
	// Test with env var
	t.Setenv("MOTHX_DIR", "")
	t.Setenv("MOTHX_DIR", "/tmp/test-mothx")
	dir := ConfigDir()
	if dir != "/tmp/test-mothx" {
		t.Errorf("expected '/tmp/test-mothx', got '%s'", dir)
	}
	t.Setenv("MOTHX_DIR", "")

	// Test default
	dir = ConfigDir()
	if dir == "" {
		t.Error("expected non-empty config dir")
	}
}

func TestLoadSettingsCreatesMothXConfigDir(t *testing.T) {
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir temp: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWd); err != nil {
			t.Fatalf("restore wd: %v", err)
		}
	})

	t.Setenv("HOME", tmpDir)
	t.Setenv("APPDATA", "")
	t.Setenv("MOTHX_DIR", "")

	if _, _, err := LoadSettingsWithMeta(); err != nil {
		t.Fatalf("load settings: %v", err)
	}

	if _, err := os.Stat(filepath.Join(tmpDir, ".mothx", "settings.json")); err != nil {
		t.Fatalf("expected .mothx settings file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, ".vibecoding")); !os.IsNotExist(err) {
		t.Fatalf("expected no .vibecoding directory, stat err=%v", err)
	}
}

func TestLoadSettingsDoesNotReadVibeCodingConfigDir(t *testing.T) {
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir temp: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWd); err != nil {
			t.Fatalf("restore wd: %v", err)
		}
	})

	legacyDir := filepath.Join(tmpDir, ".vibecoding")
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatalf("mkdir legacy config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "settings.json"), []byte(`{"defaultModel":"legacy-model"}`), 0600); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}

	t.Setenv("HOME", tmpDir)
	t.Setenv("APPDATA", "")
	t.Setenv("MOTHX_DIR", "")
	t.Setenv("VIBECODING_DIR", legacyDir)

	settings, meta, err := LoadSettingsWithMeta()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if settings.DefaultModel == "legacy-model" {
		t.Fatal("settings loaded from the legacy .vibecoding directory")
	}
	wantPath := filepath.Join(tmpDir, ".mothx", "settings.json")
	if meta.GlobalSettingsPath != wantPath {
		t.Fatalf("global settings path = %q, want %q", meta.GlobalSettingsPath, wantPath)
	}
}

func TestGlobalSettingsPath(t *testing.T) {
	path := GlobalSettingsPath()
	if path == "" {
		t.Error("expected non-empty path")
	}

	if !contains(path, "settings.json") {
		t.Error("expected path to contain 'settings.json'")
	}
}

func TestProjectSettingsPath(t *testing.T) {
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	defer func() { _ = os.Chdir(oldWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	path := ProjectSettingsPath()
	if path != filepath.Join(ProjectDirName, "settings.json") {
		t.Errorf("expected '%s/settings.json', got '%s'", ProjectDirName, path)
	}
}

func TestLoadSettings(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "settings.json")

	// Write test settings
	settingsJSON := `{
		"providers": {
			"test": {
				"baseUrl": "https://api.test.com",
				"apiKey": "test-key",
				"api": "openai-chat",
				"models": [
					{
						"id": "test-model",
						"name": "Test Model",
						"contextWindow": 100000,
						"maxTokens": 4096
					}
				]
			}
		},
		"defaultProvider": "test",
		"defaultModel": "test-model"
	}`

	if err := os.WriteFile(settingsPath, []byte(settingsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	// Load settings
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}

	s := DefaultSettings()
	if err := json.Unmarshal(data, s); err != nil {
		t.Fatal(err)
	}

	if s.DefaultProvider != "test" {
		t.Errorf("expected provider 'test', got '%s'", s.DefaultProvider)
	}
	if s.WebSearch.BaseURL != "" {
		t.Errorf("expected empty webSearch.baseUrl, got '%s'", s.WebSearch.BaseURL)
	}
}

func TestLoadSettingsAppliesProjectOverridesAndEnv(t *testing.T) {
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	defer os.Chdir(oldWd)
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	configDir := filepath.Join(tmpDir, "config")
	if err := os.Setenv("MOTHX_DIR", configDir); err != nil {
		t.Fatalf("set MOTHX_DIR: %v", err)
	}
	if err := os.Setenv("VIBECODING_PROVIDER", "env-provider"); err != nil {
		t.Fatalf("set VIBECODING_PROVIDER: %v", err)
	}
	if err := os.Setenv("VIBECODING_MODEL", "env-model"); err != nil {
		t.Fatalf("set VIBECODING_MODEL: %v", err)
	}
	if err := os.Setenv("VIBECODING_MODE", "plan"); err != nil {
		t.Fatalf("set VIBECODING_MODE: %v", err)
	}
	if err := os.Setenv("VIBECODING_THINKING", "high"); err != nil {
		t.Fatalf("set VIBECODING_THINKING: %v", err)
	}
	defer func() {
		_ = os.Unsetenv("MOTHX_DIR")
		_ = os.Unsetenv("VIBECODING_PROVIDER")
		_ = os.Unsetenv("VIBECODING_MODEL")
		_ = os.Unsetenv("VIBECODING_MODE")
		_ = os.Unsetenv("VIBECODING_THINKING")
	}()

	if err := os.MkdirAll(filepath.Dir(ProjectSettingsPath()), 0700); err != nil {
		t.Fatalf("mkdir project config dir: %v", err)
	}
	projectSettings := `{
		"sessionDir": "./sessions",
		"providers": {
			"project-provider": {
				"baseUrl": "https://example.test",
				"api": "openai-chat",
				"models": [{"id": "project-model", "name": "Project Model"}]
			}
		},
		"contextFiles": {"enabled": false, "extraFiles": ["extra.md"]},
		"approval": {"bashWhitelist": ["go test "]}
	}`
	if err := os.WriteFile(ProjectSettingsPath(), []byte(projectSettings), 0600); err != nil {
		t.Fatalf("write project settings: %v", err)
	}

	s, err := LoadSettings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}

	if s.DefaultProvider != "env-provider" {
		t.Fatalf("DefaultProvider = %q, want env-provider", s.DefaultProvider)
	}
	if s.DefaultModel != "env-model" {
		t.Fatalf("DefaultModel = %q, want env-model", s.DefaultModel)
	}
	if s.DefaultMode != "plan" {
		t.Fatalf("DefaultMode = %q, want plan", s.DefaultMode)
	}
	if s.DefaultThinkingLevel != "high" {
		t.Fatalf("DefaultThinkingLevel = %q, want high", s.DefaultThinkingLevel)
	}
	if s.SessionDir != "./sessions" {
		t.Fatalf("SessionDir = %q, want ./sessions", s.SessionDir)
	}
	if s.GetProviderConfig("project-provider") == nil {
		t.Fatal("expected merged project provider")
	}
	if s.GetProviderConfig("deepseek-openai") == nil {
		t.Fatal("expected default provider to remain after project merge")
	}
	if s.ContextFiles.Enabled {
		t.Fatal("expected project contextFiles override to disable context files")
	}
	if len(s.ContextFiles.ExtraFiles) != 1 || s.ContextFiles.ExtraFiles[0] != "extra.md" {
		t.Fatalf("ExtraFiles = %#v, want extra.md", s.ContextFiles.ExtraFiles)
	}
	if len(s.Approval.BashWhitelist) != 1 || s.Approval.BashWhitelist[0] != "go test " {
		t.Fatalf("BashWhitelist = %#v, want go test", s.Approval.BashWhitelist)
	}
}

func TestProjectCannotEnableAIApproval(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	if err := os.WriteFile(GlobalSettingsPath(), []byte(`{"approval":{"aiAutoReview":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	workDir := t.TempDir()
	project := ProjectPathFor(workDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(project), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte(`{"approval":{"aiAutoReview":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadSettingsFor(workDir)
	if err != nil || settings.Approval.AIAutoReview {
		t.Fatalf("project enabled AI approval or settings failed: %v", err)
	}
}

func TestDefaultSettingsConfirmBeforeWrite(t *testing.T) {
	s := DefaultSettings()
	if s.Approval.ConfirmBeforeWrite == nil || *s.Approval.ConfirmBeforeWrite || !s.Approval.AIAutoReview {
		t.Fatal("workspace edits and AI review should be automatic")
	}
}

func TestAIReviewGlobalMigration(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	settings, err := LoadSettings()
	if err != nil || !settings.Approval.AIAutoReview {
		t.Fatalf("new installation: %v", err)
	}
	settings.Approval.AIAutoReview = false
	if err := SaveGlobalSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := SaveGlobalSettingsPatch(map[string]any{"approval": SettingsSectionPatch{"confirmBeforeWrite": true}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(GlobalSettingsPath())
	if err != nil || !strings.Contains(string(data), `"aiAutoReview": false`) {
		t.Fatalf("explicit false not persisted: %v", err)
	}
	for _, test := range []struct {
		name string
		data string
		want bool
	}{
		{"explicit off after save", string(data), false},
		{"missing approval section", `{}`, true},
		{"empty approval section", `{"approval":{}}`, true},
		{"legacy approval rules", `{"approval":{"confirmBeforeWrite":true}}`, true},
		{"explicit on", `{"approval":{"aiAutoReview":true}}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(GlobalSettingsPath(), []byte(test.data), 0600); err != nil {
				t.Fatal(err)
			}
			for name, load := range map[string]func() (*Settings, error){
				"session": LoadSettings,
				"global":  LoadGlobalSettingsOrDefault,
				"project": func() (*Settings, error) { return LoadSettingsFor(".") },
			} {
				loaded, err := load()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if loaded.Approval.AIAutoReview != test.want {
					t.Errorf("%s: aiAutoReview = %t, want %t", name, loaded.Approval.AIAutoReview, test.want)
				}
			}
		})
	}
}

func TestDefaultSettingsEnablePlanTool(t *testing.T) {
	s := DefaultSettings()
	if s.EnablePlanTool == nil || !*s.EnablePlanTool {
		t.Fatal("expected enablePlanTool to be enabled by default")
	}
	if !s.IsPlanToolEnabled() {
		t.Fatal("expected IsPlanToolEnabled to return true by default")
	}
}

func TestResolveKey(t *testing.T) {
	s := &Settings{
		Providers: map[string]*ProviderConfig{
			"test": {
				APIKey: "test-api-key",
			},
		},
	}

	// Test direct key
	key := s.ResolveKey("test")
	if key != "test-api-key" {
		t.Errorf("expected 'test-api-key', got '%s'", key)
	}

	// Test env var
	os.Setenv("TEST_API_KEY", "env-key")
	s.Providers["env"] = &ProviderConfig{
		APIKey: "TEST_API_KEY",
	}
	key = s.ResolveKey("env")
	if key != "env-key" {
		t.Errorf("expected 'env-key', got '%s'", key)
	}
	os.Unsetenv("TEST_API_KEY")

	// Test missing key
	key = s.ResolveKey("nonexistent")
	if key != "" {
		t.Errorf("expected empty string, got '%s'", key)
	}
}

func TestResolveKeyFallsBackToBuiltinPresetEnvVar(t *testing.T) {
	// alibaba-standard's preset uses ${DASHSCOPE_API_KEY}, which does not match
	// the derived ALIBABA_STANDARD_API_KEY name.
	t.Setenv("DASHSCOPE_API_KEY", "preset-key")
	s := &Settings{}
	if got := s.ResolveKey("alibaba-standard"); got != "preset-key" {
		t.Fatalf("ResolveKey = %q, want preset-key", got)
	}
}

func TestResolveKeySkipsUnsetPresetPlaceholder(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "")
	t.Setenv("ALIBABA_STANDARD_API_KEY", "derived-key")
	s := &Settings{}
	if got := s.ResolveKey("alibaba-standard"); got != "derived-key" {
		t.Fatalf("ResolveKey = %q, want derived-key", got)
	}
}

func TestResolveKeySettingsEntryWinsOverPreset(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "preset-key")
	s := &Settings{
		Providers: map[string]*ProviderConfig{
			"alibaba-standard": {APIKey: "settings-key"},
		},
	}
	if got := s.ResolveKey("alibaba-standard"); got != "settings-key" {
		t.Fatalf("ResolveKey = %q, want settings-key", got)
	}
}

func TestResolveProviderHeadersFallsBackToBuiltinPreset(t *testing.T) {
	s := &Settings{}
	headers := s.ResolveProviderHeaders("kimi-coding")
	if headers["User-Agent"] == "" {
		t.Fatalf("headers = %#v, want preset User-Agent", headers)
	}
}

func TestResolveProviderHeadersSettingsReplacePreset(t *testing.T) {
	s := &Settings{
		Providers: map[string]*ProviderConfig{
			"kimi-coding": {Headers: map[string]string{"X-Custom": "1"}},
		},
	}
	headers := s.ResolveProviderHeaders("kimi-coding")
	if headers["X-Custom"] != "1" {
		t.Fatalf("X-Custom = %q, want 1", headers["X-Custom"])
	}
	if _, ok := headers["User-Agent"]; ok {
		t.Fatalf("headers = %#v, want preset User-Agent replaced", headers)
	}
}

func TestResolveProviderHeaders(t *testing.T) {
	t.Setenv("CUSTOM_HEADER_VALUE", "env-header-value")
	s := &Settings{
		Providers: map[string]*ProviderConfig{
			"test": {
				Headers: map[string]string{
					"X-Static": "static-value",
					"X-Env":    "${CUSTOM_HEADER_VALUE}",
					" ":        "ignored",
				},
			},
		},
	}

	headers := s.ResolveProviderHeaders("test")
	if headers["X-Static"] != "static-value" {
		t.Fatalf("X-Static = %q, want static-value", headers["X-Static"])
	}
	if headers["X-Env"] != "env-header-value" {
		t.Fatalf("X-Env = %q, want env-header-value", headers["X-Env"])
	}
	if _, ok := headers[""]; ok {
		t.Fatal("expected empty header name to be ignored")
	}
	if got := s.ResolveProviderHeaders("missing"); got != nil {
		t.Fatalf("missing headers = %#v, want nil", got)
	}
}

func TestGetShell(t *testing.T) {
	s := &Settings{}

	// Test default
	shell := s.GetShell()
	if shell == "" {
		t.Error("expected non-empty shell")
	}

	// Test custom
	s.ShellPath = "/bin/zsh"
	shell = s.GetShell()
	if shell != "/bin/zsh" {
		t.Errorf("expected '/bin/zsh', got '%s'", shell)
	}
}

func TestGetSessionDir(t *testing.T) {
	s := &Settings{}

	// Test default
	dir := s.GetSessionDir()
	if dir == "" {
		t.Error("expected non-empty session dir")
	}

	// Test custom
	s.SessionDir = "/tmp/sessions"
	dir = s.GetSessionDir()
	if dir != "/tmp/sessions" {
		t.Errorf("expected '/tmp/sessions', got '%s'", dir)
	}

	// Test with tilde
	s.SessionDir = "~/sessions"
	dir = s.GetSessionDir()
	if dir == "" {
		t.Error("expected non-empty session dir")
	}
}

func TestGetGlobalSkillsDir(t *testing.T) {
	s := &Settings{}

	// Test default
	dir := s.GetGlobalSkillsDir()
	if dir == "" {
		t.Error("expected non-empty skills dir")
	}

	// Test custom
	s.SkillsDir = "/tmp/skills"
	dir = s.GetGlobalSkillsDir()
	if dir != "/tmp/skills" {
		t.Errorf("expected '/tmp/skills', got '%s'", dir)
	}
}

func TestNormalizeLegacySkillHubDefaultMarket(t *testing.T) {
	legacy := DefaultSettings()
	legacy.SkillHub.DefaultMarket = "skillhub.cn"
	legacy.SkillHub.Markets = nil
	normalizeLegacySkillHubDefaultMarket(legacy)
	if legacy.SkillHub.DefaultMarket != "yuandun" {
		t.Fatalf("legacy default = %q, want yuandun", legacy.SkillHub.DefaultMarket)
	}

	custom := DefaultSettings()
	custom.SkillHub.DefaultMarket = "skillhub.cn"
	custom.SkillHub.Markets = []SkillHubMarketSettings{{ID: "skillhub.cn", Enabled: true}}
	normalizeLegacySkillHubDefaultMarket(custom)
	if custom.SkillHub.DefaultMarket != "skillhub.cn" {
		t.Fatalf("custom default = %q, want skillhub.cn", custom.SkillHub.DefaultMarket)
	}
}

func TestDefaultSkillHubSettings(t *testing.T) {
	settings := DefaultSettings()
	if settings.SkillHub.DefaultMarket != "yuandun" {
		t.Fatalf("default SkillHub market = %q", settings.SkillHub.DefaultMarket)
	}
	if len(settings.SkillHub.Markets) == 0 || settings.SkillHub.Markets[0].ID != "yuandun" {
		t.Fatalf("default SkillHub markets = %#v", settings.SkillHub.Markets)
	}
	if settings.SkillHub.DefaultInstallScope != "project" {
		t.Fatalf("default SkillHub scope = %q", settings.SkillHub.DefaultInstallScope)
	}
	if len(settings.SkillHub.OfficialHandles) != 1 || settings.SkillHub.OfficialHandles[0] != DefaultSkillHubOfficialHandle {
		t.Fatalf("default SkillHub official handles = %#v", settings.SkillHub.OfficialHandles)
	}
}

func TestSaveGlobalSettings(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()
	os.Setenv("MOTHX_DIR", tmpDir)
	defer os.Unsetenv("MOTHX_DIR")

	s := DefaultSettings()
	s.DefaultProvider = "test"

	err := SaveGlobalSettings(s)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify file was created
	settingsPath := filepath.Join(tmpDir, "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		t.Error("expected settings file to exist")
	}

	// Load and verify
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}

	loaded := &Settings{}
	if err := json.Unmarshal(data, loaded); err != nil {
		t.Fatal(err)
	}

	if loaded.DefaultProvider != "test" {
		t.Errorf("expected provider 'test', got '%s'", loaded.DefaultProvider)
	}
}

func TestResolveKeyValue(t *testing.T) {
	// Test direct value
	key := resolveKeyValue("direct-key")
	if key != "direct-key" {
		t.Errorf("expected 'direct-key', got '%s'", key)
	}

	// Test env var
	os.Setenv("TEST_ENV_KEY", "env-value")
	key = resolveKeyValue("TEST_ENV_KEY")
	if key != "env-value" {
		t.Errorf("expected 'env-value', got '%s'", key)
	}
	os.Unsetenv("TEST_ENV_KEY")
}

func TestResolveKeyValueShellCommandRequiresOptIn(t *testing.T) {
	t.Setenv("VIBECODING_ALLOW_SHELL_CONFIG", "")
	if got := resolveKeyValue("!printf secret"); got != "!printf secret" {
		t.Fatalf("resolveKeyValue without opt-in = %q, want literal", got)
	}

	t.Setenv("VIBECODING_ALLOW_SHELL_CONFIG", "1")
	if got := resolveKeyValue("!printf secret"); got != "secret" {
		t.Fatalf("resolveKeyValue with opt-in = %q, want secret", got)
	}
}

func TestResolveModelConfigTracksUserSetMaxTokens(t *testing.T) {
	settings := DefaultSettings()
	settings.Providers["openai"] = &ProviderConfig{
		Models: []ModelConfig{{
			ID:        "gpt-4o",
			MaxTokens: 12345,
		}},
	}

	model := ResolveModelConfig("openai", "gpt-4o", settings)
	if model == nil {
		t.Fatal("ResolveModelConfig returned nil")
	}
	if !model.MaxTokensWasSet() {
		t.Fatal("MaxTokensWasSet = false, want true for runtime override")
	}
	if model.MaxTokens != 12345 {
		t.Fatalf("MaxTokens = %d, want 12345", model.MaxTokens)
	}

	builtin := DefaultModelConfig("openai", "gpt-4o")
	if builtin == nil {
		t.Fatal("DefaultModelConfig returned nil")
	}
	if builtin.MaxTokensWasSet() {
		t.Fatal("builtin MaxTokensWasSet = true, want false")
	}
}

func TestResolveModelConfigPreservesExplicitZeroMaxTokens(t *testing.T) {
	settings := DefaultSettings()
	if err := json.Unmarshal([]byte(`{"providers":{"openai":{"models":[{"id":"gpt-4o","maxTokens":0}]}}}`), settings); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}

	model := ResolveModelConfig("openai", "gpt-4o", settings)
	if model == nil {
		t.Fatal("ResolveModelConfig returned nil")
	}
	if !model.MaxTokensWasSet() || model.MaxTokens != 0 {
		t.Fatalf("maxTokens = %d, explicitly set = %v; want 0, true", model.MaxTokens, model.MaxTokensWasSet())
	}

	data, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("marshal model: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal model JSON: %v", err)
	}
	if got := string(raw["maxTokens"]); got != "0" {
		t.Fatalf("maxTokens JSON = %q, want 0", got)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestNormalizeSamplingPtr(t *testing.T) {
	// nil in → nil out
	if NormalizeSamplingPtr(nil) != nil {
		t.Error("nil should return nil")
	}

	// zero in → nil out
	zero := 0.0
	if NormalizeSamplingPtr(&zero) != nil {
		t.Error("zero should return nil")
	}

	// positive in → clone out
	v := 0.7
	result := NormalizeSamplingPtr(&v)
	if result == nil || *result != 0.7 {
		t.Fatalf("0.7 should return clone pointing to 0.7, got %#v", result)
	}
	// Verify it's a clone, not the original
	v = 0.5
	if *result != 0.7 {
		t.Error("clone should be independent of original")
	}

	// negative zero? Go doesn't have -0.0 for float64 like IEEE, but let's test
	negZero := -0.0
	if NormalizeSamplingPtr(&negZero) != nil {
		t.Error("-0.0 should also return nil")
	}
}

func TestTUILangDefaultsAndOverrides(t *testing.T) {
	if got := DefaultSettings().TUILang; got != "auto" {
		t.Fatalf("default tuilang = %q, want auto", got)
	}

	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWd) })
	t.Setenv("MOTHX_DIR", filepath.Join(tmpDir, "global"))

	if err := SaveGlobalSettingsPatch(map[string]any{"tuilang": "en", "theme": "dark"}); err != nil {
		t.Fatalf("save global patch: %v", err)
	}
	if err := os.MkdirAll(ProjectDirName, 0700); err != nil {
		t.Fatal(err)
	}
	if err := SaveProjectSettingsPatch(map[string]any{"tuilang": "zh"}); err != nil {
		t.Fatalf("save project patch: %v", err)
	}
	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if settings.TUILang != "zh" {
		t.Fatalf("effective tuilang = %q, want project override zh", settings.TUILang)
	}
	data, err := os.ReadFile(ProjectSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || raw["tuilang"] == nil {
		t.Fatalf("project sparse patch expanded unexpected keys: %s", data)
	}
}

func TestToolExecutionSettingsDefaultsAndSparsePatch(t *testing.T) {
	data, err := json.Marshal(Settings{})
	if err != nil {
		t.Fatalf("marshal zero settings: %v", err)
	}
	var sparse map[string]json.RawMessage
	if err := json.Unmarshal(data, &sparse); err != nil {
		t.Fatalf("decode marshaled zero settings: %v", err)
	}
	if _, ok := sparse["toolExecution"]; ok {
		t.Fatalf("zero settings unexpectedly serialized toolExecution: %s", data)
	}

	defaults := DefaultSettings()
	if defaults.ToolExecution.EffectiveMode() != "parallel" {
		t.Fatalf("default tool execution mode = %q, want parallel", defaults.ToolExecution.EffectiveMode())
	}
	if got := defaults.ToolExecution.EffectiveMaxConcurrency(); got != DefaultToolExecutionMaxConcurrency {
		t.Fatalf("default tool concurrency = %d, want %d", got, DefaultToolExecutionMaxConcurrency)
	}

	var decoded Settings
	if err := json.Unmarshal([]byte(`{"toolExecution":{"mode":"SEQUENTIAL","maxConcurrency":0}}`), &decoded); err != nil {
		t.Fatalf("decode tool execution settings: %v", err)
	}
	if decoded.ToolExecution.EffectiveMode() != "sequential" {
		t.Fatalf("decoded mode = %q, want sequential", decoded.ToolExecution.EffectiveMode())
	}
	if got := decoded.ToolExecution.EffectiveMaxConcurrency(); got != DefaultToolExecutionMaxConcurrency {
		t.Fatalf("zero concurrency = %d, want %d", got, DefaultToolExecutionMaxConcurrency)
	}

	t.Setenv("MOTHX_DIR", filepath.Join(t.TempDir(), "global"))
	if err := SaveGlobalSettingsPatch(map[string]any{
		"theme":         "dark",
		"toolExecution": map[string]any{"mode": "parallel", "maxConcurrency": 4},
	}); err != nil {
		t.Fatalf("save tool execution patch: %v", err)
	}
	settings, err := LoadGlobalSettingsOrDefault()
	if err != nil {
		t.Fatalf("load patched settings: %v", err)
	}
	if settings.ToolExecution.EffectiveMode() != "parallel" || settings.ToolExecution.EffectiveMaxConcurrency() != 4 {
		t.Fatalf("patched tool execution = %#v", settings.ToolExecution)
	}
	if settings.Theme != "dark" {
		t.Fatalf("unrelated patched setting lost: theme=%q", settings.Theme)
	}
}

func TestResolveModelConfigPreservesCompatibilityFlags(t *testing.T) {
	parallel := false
	toolChoice := false
	settings := &Settings{Providers: map[string]*ProviderConfig{
		"custom": {
			Models: []ModelConfig{{
				ID: "model",
				Compat: &ModelCompat{
					SupportsParallelToolCalls: &parallel,
					SupportsToolChoice:        &toolChoice,
					SupportsHostedTools:       map[string]bool{"web_search": true},
					SupportedInclude:          []string{"reasoning.encrypted_content"},
				},
			}},
		},
	}}

	model := ResolveModelConfig("custom", "model", settings)
	if model == nil || model.Compat == nil {
		t.Fatal("resolved model compatibility is nil")
	}
	if model.Compat.SupportsParallelToolCalls == nil || *model.Compat.SupportsParallelToolCalls {
		t.Fatalf("supportsParallelToolCalls = %#v, want false", model.Compat.SupportsParallelToolCalls)
	}
	if model.Compat.SupportsToolChoice == nil || *model.Compat.SupportsToolChoice {
		t.Fatalf("supportsToolChoice = %#v, want false", model.Compat.SupportsToolChoice)
	}
	if !model.Compat.SupportsHostedTools["web_search"] || len(model.Compat.SupportedInclude) != 1 {
		t.Fatalf("resolved compatibility collections = %#v/%#v", model.Compat.SupportsHostedTools, model.Compat.SupportedInclude)
	}
	*model.Compat.SupportsParallelToolCalls = true
	*model.Compat.SupportsToolChoice = true
	model.Compat.SupportsHostedTools["file_search"] = true
	model.Compat.SupportedInclude[0] = "changed"
	if base := settings.Providers["custom"].Models[0].Compat; *base.SupportsParallelToolCalls || *base.SupportsToolChoice || base.SupportsHostedTools["file_search"] || base.SupportedInclude[0] != "reasoning.encrypted_content" {
		t.Fatal("resolved compatibility aliases original settings")
	}
}

func TestPresetModelConfigUsesCurrentProviderThenCatalog(t *testing.T) {
	runtime := &Settings{Providers: map[string]*ProviderConfig{
		"custom": {Models: []ModelConfig{{
			ID: "gpt-4o", Name: "Custom GPT-4o", ContextWindow: 42,
			Input: []string{"text"},
		}}},
	}}

	current := PresetModelConfig("custom", "gpt-4o", runtime)
	if current.Name != "Custom GPT-4o" || current.ContextWindow != 42 || current.Reasoning {
		t.Fatalf("current-provider preset = %#v", current)
	}

	known := PresetModelConfig("custom", "claude-sonnet-4-6", runtime)
	if known.ContextWindow != 1000000 || !known.Reasoning || !slices.Equal(known.Input, []string{"text", "image"}) {
		t.Fatalf("catalog preset = %#v", known)
	}
}

func TestPresetModelConfigUsesGenericDefaults(t *testing.T) {
	got := PresetModelConfig("custom", "totally-unknown-model", &Settings{})
	if got.ID != "totally-unknown-model" || got.Name != got.ID {
		t.Fatalf("identity = %#v", got)
	}
	if got.ContextWindow != 256000 {
		t.Fatalf("ContextWindow = %d, want %d", got.ContextWindow, 256000)
	}
	if !got.Reasoning {
		t.Fatal("Reasoning = false, want true")
	}
	if !slices.Equal(got.Input, []string{"text"}) {
		t.Fatalf("Input = %#v, want [text]", got.Input)
	}
}

func TestIsProjectDir(t *testing.T) {
	plain := t.TempDir()
	if IsProjectDir(plain) {
		t.Fatal("plain temporary directory should not be recognized as project")
	}
	if err := os.WriteFile(filepath.Join(plain, "go.mod"), []byte("module example.com/test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !IsProjectDir(plain) {
		t.Fatal("directory containing go.mod should be recognized as project")
	}
}

// TestToolControlSettingsContract pins the settings.json paths that both the TUI
// /settings Responses form and the WebUI provider editor write, so a schema
// rename cannot silently desynchronize the two editors from persisted settings.
func TestToolControlSettingsContract(t *testing.T) {
	parallel := true
	choiceUnsupported := false
	parallelSupported := true
	s := &Settings{
		Providers: map[string]*ProviderConfig{
			"custom": {
				API: "openai-responses",
				Responses: ResponsesConfig{ToolControl: ResponsesToolControlConfig{
					Choice:   "required",
					Parallel: &parallel,
					MaxCalls: 3,
				}},
				Models: []ModelConfig{{ID: "m1", Compat: &ModelCompat{
					SupportsToolChoice:        &choiceUnsupported,
					SupportsParallelToolCalls: &parallelSupported,
				}}},
			},
		},
	}

	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	for _, want := range []string{
		`"toolControl":{"choice":"required","parallel":true,"maxCalls":3}`,
		`"supportsToolChoice":false`,
		`"supportsParallelToolCalls":true`,
	} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("serialized settings missing %s in %s", want, data)
		}
	}

	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	pc := loaded.Providers["custom"]
	if pc == nil {
		t.Fatal("provider custom missing after round trip")
	}
	if got := pc.Responses.ToolControl; got.Choice != "required" || got.Parallel == nil || !*got.Parallel || got.MaxCalls != 3 {
		t.Fatalf("responses.toolControl lost in round trip: %#v", got)
	}
	compat := pc.Models[0].Compat
	if compat == nil || compat.SupportsToolChoice == nil || *compat.SupportsToolChoice ||
		compat.SupportsParallelToolCalls == nil || !*compat.SupportsParallelToolCalls {
		t.Fatalf("compat tool flags lost in round trip: %#v", compat)
	}
}

func TestEffectiveWebSearchFallsBackToProviderAndDropsUnresolvedKeys(t *testing.T) {
	settings := DefaultSettings()
	settings.WebSearch.Enabled = BoolPtr(true)
	settings.WebSearch.Provider = "search-provider"
	settings.WebSearch.BaseURL = "https://search.example.com/v1"
	settings.Providers = map[string]*ProviderConfig{
		"search-provider": {BaseURL: "https://search.example.com/v1", APIKey: "provider-key"},
	}
	cfg := settings.EffectiveWebSearch()
	if cfg.BaseURL != "https://search.example.com/v1" || cfg.Token != "provider-key" {
		t.Fatalf("effective web search = %#v, want provider fallback", cfg)
	}

	t.Setenv("MOTHX_TEST_MISSING_SEARCH_KEY", "")
	settings.WebSearch.Token = "${MOTHX_TEST_MISSING_SEARCH_KEY}"
	if token := settings.ResolveWebSearchToken(); token != "" {
		t.Fatalf("unresolved token = %q, want empty", token)
	}

	settings.WebSearch.Token = "explicit-key"
	if token := settings.ResolveWebSearchToken(); token != "explicit-key" {
		t.Fatalf("explicit token = %q", token)
	}
}

func TestEffectiveWebSearchDoesNotReuseLegacyOpenAIEndpoint(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	settings := DefaultSettings()
	settings.WebSearch.Provider = "openai"
	settings.Providers = map[string]*ProviderConfig{
		"openai": {BaseURL: "https://api.openai.com/v1", APIKey: "openai-key"},
	}
	cfg := settings.EffectiveWebSearch()
	if cfg.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("base URL = %q, want DeepSeek default for legacy provider", cfg.BaseURL)
	}
	if cfg.Token != "" {
		t.Fatalf("token = %q, want empty until a DeepSeek key is configured", cfg.Token)
	}
}

func TestLoadSettingsMigratesLegacyWebSearchProvider(t *testing.T) {
	tests := []struct {
		name string
		web  string
		want string
	}{
		{name: "legacy openai provider", web: `{"enabled":true,"provider":"openai"}`, want: "deepseek-openai"},
		{name: "legacy provider with explicit base URL", web: `{"enabled":true,"provider":"openai","baseUrl":"https://proxy.test/v1"}`, want: "openai"},
		{name: "already deepseek", web: `{"enabled":true,"provider":"deepseek-openai"}`, want: "deepseek-openai"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("MOTHX_DIR", t.TempDir())
			path := GlobalSettingsPath()
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(`{"webSearch":`+test.web+`}`), 0600); err != nil {
				t.Fatal(err)
			}
			settings, err := LoadSettings()
			if err != nil {
				t.Fatal(err)
			}
			if settings.WebSearch.Provider != test.want {
				t.Fatalf("webSearch.provider = %q, want %q", settings.WebSearch.Provider, test.want)
			}
		})
	}
}

func TestNormalizeWebSearchBackendFallsBackToDeepSeek(t *testing.T) {
	for input, want := range map[string]string{
		"":           WebSearchBackendDeepSeek,
		"DeepSeek":   WebSearchBackendDeepSeek,
		"yuanbao":    WebSearchBackendYuanbao,
		"tencent":    WebSearchBackendYuanbao,
		"searchpro":  WebSearchBackendYuanbao,
		"unknown-bk": WebSearchBackendDeepSeek,
	} {
		if got := NormalizeWebSearchBackend(input); got != want {
			t.Fatalf("NormalizeWebSearchBackend(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEffectiveWebSearchYuanbaoBackend(t *testing.T) {
	t.Setenv("TENCENTCLOUD_WSA_APIKEY", "wsa-key")
	settings := DefaultSettings()
	settings.WebSearch.Enabled = BoolPtr(true)
	settings.WebSearch.Backend = "tencent"
	settings.WebSearch.BaseURL = "https://api.deepseek.com"
	settings.WebSearch.Token = ""
	cfg := settings.EffectiveWebSearch()
	if cfg.Backend != WebSearchBackendYuanbao {
		t.Fatalf("backend = %q, want yuanbao", cfg.Backend)
	}
	if cfg.BaseURL != DefaultYuanbaoWebSearchBaseURL {
		t.Fatalf("base URL = %q, want Yuanbao default", cfg.BaseURL)
	}
	if cfg.Token != "wsa-key" {
		t.Fatalf("token = %q, want Tencent WSA key", cfg.Token)
	}

	settings.WebSearch.Backend = WebSearchBackendDeepSeek
	settings.WebSearch.BaseURL = DefaultYuanbaoWebSearchBaseURL
	cfg = settings.EffectiveWebSearch()
	if cfg.Backend != WebSearchBackendDeepSeek || cfg.BaseURL != DefaultDeepSeekWebSearchBaseURL {
		t.Fatalf("deepseek effective = %#v, want DeepSeek endpoint", cfg)
	}
}

func TestProviderConfigUnmarshalDoesNotLeakModelCompatByIndex(t *testing.T) {
	// Runtime settings reuse the default provider entry before decoding. A
	// configured model list must be decoded independently; otherwise compat
	// from a built-in model at the same index leaks onto a different model ID.
	pc := &ProviderConfig{
		Models: []ModelConfig{
			{ID: "kimi-k3.1-pro", Compat: &ModelCompat{ThinkingFormat: "kimi"}},
		},
	}
	if err := json.Unmarshal([]byte(`{"models":[{"id":"deepseek-v4.1-flash-1017","reasoning":true}]}`), pc); err != nil {
		t.Fatalf("unmarshal provider config: %v", err)
	}
	if len(pc.Models) != 1 {
		t.Fatalf("models = %#v", pc.Models)
	}
	if pc.Models[0].ID != "deepseek-v4.1-flash-1017" {
		t.Fatalf("model id = %q", pc.Models[0].ID)
	}
	if pc.Models[0].Compat != nil {
		t.Fatalf("model compat leaked from the default slice: %#v", pc.Models[0].Compat)
	}
}

func TestProviderConfigUnmarshalKeepsDefaultModelsWhenOmitted(t *testing.T) {
	pc := &ProviderConfig{
		API:    "openai-chat",
		Models: []ModelConfig{{ID: "builtin-model"}},
	}
	if err := json.Unmarshal([]byte(`{"api":"openai-chat"}`), pc); err != nil {
		t.Fatalf("unmarshal provider config: %v", err)
	}
	if len(pc.Models) != 1 || pc.Models[0].ID != "builtin-model" {
		t.Fatalf("models = %#v, want built-in model preserved", pc.Models)
	}
}

func TestResolveProviderConfigMergesRequestDefaults(t *testing.T) {
	s := &Settings{Providers: map[string]*ProviderConfig{
		"deepseek-anthropic": {
			StopSequences: []string{"END"},
			UserID:        "user-1",
			SafetyCheck:   "high",
		},
	}}
	pc := ResolveProviderConfig("deepseek-anthropic", s)
	if len(pc.StopSequences) != 1 || pc.StopSequences[0] != "END" {
		t.Fatalf("StopSequences = %#v, want [END]", pc.StopSequences)
	}
	if pc.UserID != "user-1" || pc.SafetyCheck != "high" {
		t.Fatalf("UserID=%q SafetyCheck=%q, want request defaults", pc.UserID, pc.SafetyCheck)
	}
}

func TestTaskNotificationsDefaultEnabledAndHonorFalse(t *testing.T) {
	if !DefaultSettings().IsTaskNotificationsEnabled() {
		t.Fatal("task notifications must default to enabled")
	}
	if !(&Settings{}).IsTaskNotificationsEnabled() {
		t.Fatal("unset task notifications must default to enabled")
	}
	off := false
	if (&Settings{TaskNotifications: &off}).IsTaskNotificationsEnabled() {
		t.Fatal("explicit false must disable task notifications")
	}
	if !IsKnownSettingsKey("taskNotifications") {
		t.Fatal("taskNotifications must be a known settings.json key")
	}
}

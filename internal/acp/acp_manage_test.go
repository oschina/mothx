package acp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/cron"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/provider/auth"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
)

// Unit-level coverage of the Phase 3 management plane (mothx/manage/*). The
// process-level wire coverage lives in acp_manage_process_test.go.

func newManageFixtureServer(output *syncedBuffer, cwd string) *server {
	srv := newPhase1FixtureServer(output)
	srv.cwd = cwd
	return srv
}

func callManageFixture(t *testing.T, srv *server, output *syncedBuffer, id int, method string, params any) map[string]any {
	t.Helper()
	output.Reset()
	var raw json.RawMessage
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		raw = data
	}
	srv.handleManageRequest(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(strconv.Itoa(id)), Method: method, Params: raw})
	text := strings.TrimSpace(output.String())
	if text == "" {
		t.Fatalf("method %s produced no response", method)
	}
	// Applied settings may emit config_option_update notifications before the
	// response; select the line that carries the request id.
	for _, line := range strings.Split(text, "\n") {
		var message map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &message); err != nil {
			continue
		}
		if message["id"] != nil {
			return message
		}
	}
	t.Fatalf("parse response of %s: no JSON-RPC response in %q", method, text)
	return nil
}

func manageFixtureResult(t *testing.T, message map[string]any) map[string]any {
	t.Helper()
	if errObj := message["error"]; errObj != nil {
		t.Fatalf("unexpected RPC error: %#v", errObj)
	}
	result, ok := message["result"].(map[string]any)
	if !ok {
		t.Fatalf("response = %#v, want an object result", message)
	}
	return result
}

func manageFixtureError(t *testing.T, message map[string]any) (string, map[string]any) {
	t.Helper()
	errObj, ok := message["error"].(map[string]any)
	if !ok {
		t.Fatalf("response = %#v, want an RPC error", message)
	}
	data, _ := errObj["data"].(map[string]any)
	code := ""
	if data != nil {
		code, _ = data["code"].(string)
	}
	return code, data
}

func manageRPCErrorData(rpcErr *mcp.RPCError) map[string]any {
	if rpcErr == nil {
		return nil
	}
	data, _ := rpcErr.Data.(map[string]any)
	return data
}

// writeManageSettings seeds an isolated global settings file. Retries stay
// disabled so failure-path probes return promptly.
func writeManageSettings(t *testing.T, configDir string, mutate func(*config.Settings)) *config.Settings {
	t.Helper()
	t.Setenv("MOTHX_DIR", configDir)
	settings := config.DefaultSettings()
	settings.SessionDir = filepath.Join(configDir, "sessions")
	settings.Retry.Enabled = false
	settings.DefaultProvider = "manage-alpha"
	settings.DefaultModel = "alpha-model"
	settings.Providers = map[string]*config.ProviderConfig{
		"manage-alpha": {
			APIKey:  "sk-alpha-SUPERSECRET-987654",
			BaseURL: "https://alpha.example.com/v1",
			API:     "openai-chat",
			Models: []config.ModelConfig{
				{ID: "alpha-model", Name: "Alpha Model", Input: []string{"text"}},
				{ID: "alpha-mini", Name: "Alpha Mini", Input: []string{"text"}},
			},
		},
		"manage-broken": {
			APIKey:  "sk-broken-ALSOSECRET-111111",
			BaseURL: "http://127.0.0.1:1/v1",
			API:     "openai-chat",
			Models:  []config.ModelConfig{{ID: "broken-model", Name: "Broken Model"}},
		},
	}
	if mutate != nil {
		mutate(settings)
	}
	if err := config.SaveGlobalSettings(settings); err != nil {
		t.Fatal(err)
	}
	return settings
}

func readManageRawFile(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return raw
}

func manageFindProvider(t *testing.T, result map[string]any, name string) map[string]any {
	t.Helper()
	entries, _ := result["providers"].([]any)
	for _, entry := range entries {
		view, _ := entry.(map[string]any)
		if view["name"] == name {
			return view
		}
	}
	t.Fatalf("provider %q missing from view: %#v", name, entries)
	return nil
}

func manageProviderNames(t *testing.T, result map[string]any) []string {
	t.Helper()
	entries, _ := result["providers"].([]any)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		view, _ := entry.(map[string]any)
		name, _ := view["name"].(string)
		names = append(names, name)
	}
	return names
}

// The provider picker must show what a person actually runs: the default
// provider first, then providers ordered by their most recent recorded
// request, then never-used providers in the stable catalog order. Without
// recorded usage the projection degrades to the catalog order.
func TestManageProvidersListOrdersProvidersByRecordedUsage(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, func(s *config.Settings) {
		s.Providers["manage-recent"] = &config.ProviderConfig{
			APIKey:  "sk-recent-SUPERSECRET-222222",
			BaseURL: "https://recent.example.com/v1",
			API:     "openai-chat",
			Models:  []config.ModelConfig{{ID: "recent-model", Name: "Recent Model"}},
		}
	})
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	catalogOrder := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/providers/list", map[string]any{}))
	catalogNames := manageProviderNames(t, catalogOrder)
	if catalogNames[0] != "manage-alpha" {
		t.Fatalf("catalog order without usage = %#v, want the default provider first", catalogNames)
	}
	brokenBeforeUsage := -1
	for index, name := range catalogNames {
		if name == "manage-broken" {
			brokenBeforeUsage = index
		}
	}
	if brokenBeforeUsage < 0 {
		t.Fatalf("catalog order = %#v, want manage-broken", catalogNames)
	}

	// Record one request for a provider that is neither the default nor first in
	// the catalog order, through the normal usage-recording path.
	mgr := session.New(t.TempDir(), settings.SessionDir)
	if err := mgr.InitWithID("usage-ordering"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RecordUsage("manage-recent", "openai-chat", "recent-model", 10, 5, 15, 1); err != nil {
		t.Fatal(err)
	}

	used := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/providers/list", map[string]any{}))
	names := manageProviderNames(t, used)
	if len(names) < 3 || names[0] != "manage-alpha" || names[1] != "manage-recent" {
		t.Fatalf("usage order = %#v, want the default provider first and the recently used provider next", names)
	}
	recentIndex, brokenIndex := -1, -1
	for index, name := range names {
		switch name {
		case "manage-recent":
			recentIndex = index
		case "manage-broken":
			brokenIndex = index
		}
	}
	if recentIndex < 0 || brokenIndex < 0 || recentIndex > brokenIndex {
		t.Fatalf("usage order = %#v, want the never-used provider after the used one", names)
	}
	if recentIndex >= brokenBeforeUsage {
		t.Fatalf("usage order moved manage-recent to %d but the unused catalog order put it at %d", recentIndex, brokenBeforeUsage)
	}
	view := manageFindProvider(t, used, "manage-recent")
	if view["usageCount"] != float64(1) || view["lastUsedAt"] == nil {
		t.Fatalf("usage projection = %#v, want a recorded usage count and last-used stamp", view)
	}
	if manageFindProvider(t, used, "manage-broken")["usageCount"] != float64(0) {
		t.Fatalf("unused provider projection = %#v, want a zero usage count", manageFindProvider(t, used, "manage-broken"))
	}
}

// --- secret masking helpers ----------------------------------------------------

func TestManageMaskSecretShapes(t *testing.T) {
	if got := manageMaskSecret("sk-alpha-SUPERSECRET-987654"); got != "sk-***654" {
		t.Fatalf("manageMaskSecret = %q, want sk-***654", got)
	}
	if got := manageMaskSecret("short"); got != "***" {
		t.Fatalf("short secret mask = %q, want ***", got)
	}
	if got := manageMaskSecret("1234567"); got != "123***567" {
		t.Fatalf("7-char mask = %q, want 123***567", got)
	}
	if strings.Contains(manageMaskSecret("sk-alpha-SUPERSECRET-987654"), "SUPERSECRET") {
		t.Fatal("masked value leaks the plaintext secret")
	}
}

func TestManageSecretUsableAndRedaction(t *testing.T) {
	for value, want := range map[string]bool{
		"":                     false,
		"   ":                  false,
		"${ANTHROPIC_API_KEY}": false,
		"!pass show":           false,
		"sk-real":              true,
	} {
		if got := manageSecretUsable(value); got != want {
			t.Fatalf("manageSecretUsable(%q) = %v, want %v", value, got, want)
		}
	}
	settings := &config.Settings{Providers: map[string]*config.ProviderConfig{
		"leaky": {APIKey: "sk-leaky-PLAINTEXT-abc"},
	}}
	message := manageRedactSecrets("upstream rejected sk-leaky-PLAINTEXT-abc after 1s", settings)
	if strings.Contains(message, "PLAINTEXT") {
		t.Fatalf("redaction failed: %q", message)
	}
	if !strings.Contains(message, "***") {
		t.Fatalf("redaction should mask, got %q", message)
	}
}

func TestManageRedactionIncludesActiveOAuthCredential(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	reg, ok := provider.ProviderOAuth("moark")
	if !ok {
		t.Fatal("missing Moark OAuth registration")
	}
	ref, err := (auth.Binding{Provider: "moark", ClientID: reg.ClientID, AccountID: 1, Account: "personal", SpaceID: 1, Namespace: "personal", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}).Store("sk-oauth-PLAINTEXT-abc")
	if err != nil {
		t.Fatal(err)
	}
	settings := config.DefaultSettings()
	settings.Providers["moark"] = &config.ProviderConfig{CredentialRef: ref}
	if err := config.SaveGlobalSettings(settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	message := manageRedactSecrets("upstream rejected sk-oauth-PLAINTEXT-abc", loaded)
	if strings.Contains(message, "PLAINTEXT") {
		t.Fatalf("OAuth redaction failed: %q", message)
	}
}

// --- settings get / patch -------------------------------------------------------

func TestManageSettingsGetMasksProviderKeys(t *testing.T) {
	configDir := t.TempDir()
	// Guarantee the built-in preset env fallbacks resolve to "no key" so the
	// null projection is deterministic on machines with ambient credentials.
	t.Setenv("ANTHROPIC_API_KEY", "")
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/settings/get", map[string]any{}))
	if result["defaultProvider"] != "manage-alpha" || result["defaultModel"] != "alpha-model" {
		t.Fatalf("defaults = %#v", result)
	}
	if result["defaultMode"] != "agent" {
		t.Fatalf("defaultMode = %#v, want the product default agent", result["defaultMode"])
	}
	alpha := manageFindProvider(t, result, "manage-alpha")
	if alpha["maskedKey"] != "sk-***654" {
		t.Fatalf("alpha maskedKey = %#v, want sk-***654", alpha["maskedKey"])
	}
	if alpha["apiKeyConfigured"] != true || alpha["isDefault"] != true {
		t.Fatalf("alpha view = %#v", alpha)
	}
	if alpha["baseUrl"] != "https://alpha.example.com/v1" {
		t.Fatalf("alpha baseUrl = %#v", alpha["baseUrl"])
	}
	if alpha["modelCount"] != float64(2) {
		t.Fatalf("alpha modelCount = %#v, want 2", alpha["modelCount"])
	}
	broken := manageFindProvider(t, result, "manage-broken")
	if broken["maskedKey"] != "sk-***111" {
		t.Fatalf("broken maskedKey = %#v", broken["maskedKey"])
	}
	// Built-in preset providers without a resolved env key project null.
	anthropic := manageFindProvider(t, result, "anthropic")
	if anthropic["maskedKey"] != nil || anthropic["apiKeyConfigured"] != false {
		t.Fatalf("anthropic view = %#v, want a null maskedKey", anthropic)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"SUPERSECRET", "ALSOSECRET", "sk-alpha-SUPERSECRET-987654", "sk-broken-ALSOSECRET-111111"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("settings view leaks secret %q: %s", secret, encoded)
		}
	}
	if _, ok := result["sandboxEnabled"].(bool); !ok {
		t.Fatalf("sandboxEnabled missing: %#v", result)
	}
	if _, ok := result["webSearchEnabled"].(bool); !ok {
		t.Fatalf("webSearchEnabled missing: %#v", result)
	}
	disabled, ok := result["skillsDisabled"].([]any)
	if !ok || len(disabled) != 0 {
		t.Fatalf("skillsDisabled = %#v, want an empty array", result["skillsDisabled"])
	}
}

func TestManageApplicationSettingsProjectionAndPatchStaySecretSafe(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, func(settings *config.Settings) {
		settings.ContextFiles.ExtraFiles = []string{"TEAM.md"}
		settings.ImageGeneration.Token = "img-SUPERSECRET-098765"
		settings.Sandbox.PassEnv = []string{"PRIVATE_TOKEN", "ANOTHER_SECRET"}
		settings.Sandbox.AllowedRead = []string{"/workspace/read"}
	})
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	view := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/application/get", map[string]any{}))
	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"SUPERSECRET", "PRIVATE_TOKEN", "ANOTHER_SECRET"} {
		if bytes.Contains(encoded, []byte(secret)) {
			t.Fatalf("application projection leaked %q: %s", secret, encoded)
		}
	}
	image, _ := view["imageGeneration"].(map[string]any)
	if image["tokenConfigured"] != true {
		t.Fatalf("image generation projection = %#v, want configured token status only", image)
	}
	sandboxView, _ := view["sandbox"].(map[string]any)
	if _, exists := sandboxView["passEnv"]; exists {
		t.Fatalf("sandbox projection must not return passEnv: %#v", sandboxView)
	}

	updated := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/application/patch", map[string]any{
		"patch": map[string]any{
			"defaults":        map[string]any{"defaultMode": "yolo", "enablePlanTool": false, "enableArtifact": true, "enableACPArtifact": true, "authored": true, "updateCheck": false},
			"contextFiles":    map[string]any{"enabled": false, "extraFiles": []string{"AGENTS.md", "TEAM.md"}},
			"toolExecution":   map[string]any{"mode": "sequential", "maxConcurrency": 1},
			"imageGeneration": map[string]any{"enabled": true, "provider": "openai", "apiType": "openai-images", "baseUrl": "https://images.example/v1", "model": "image-model", "token": "img-REPLACED-SECRET"},
			"sandbox":         map[string]any{"enabled": true, "level": "bwrap", "allowNetwork": false, "allowedRead": []string{"/workspace/read"}, "allowedWrite": []string{"/workspace/write"}, "deniedPaths": []string{"/workspace/deny"}, "tmpSize": "200m", "protectGit": true},
			"approval":        map[string]any{"aiAutoReview": true, "confirmBeforeWrite": true, "bashWhitelist": []string{"go "}, "bashBlacklist": []string{"rm "}},
		},
	}))
	updatedEncoded, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(updatedEncoded, []byte("REPLACED-SECRET")) {
		t.Fatalf("application patch response leaked image token: %s", updatedEncoded)
	}
	defaults, _ := updated["defaults"].(map[string]any)
	if approval, _ := updated["approval"].(map[string]any); approval["aiAutoReview"] != true {
		t.Fatalf("AI review setting missing from updated application settings: %v", approval)
	}
	if defaults["defaultMode"] != "yolo" || defaults["enablePlanTool"] != false || defaults["enableArtifact"] != true || defaults["enableACPArtifact"] != true {
		t.Fatalf("updated defaults = %#v", defaults)
	}
	if !srv.artifact {
		t.Fatal("ACP runtime artifact setting was not applied live")
	}

	raw := readManageRawFile(t, config.GlobalSettingsPath())
	for _, key := range []string{"defaultMode", "enableArtifact", "enableACPArtifact", "contextFiles", "toolExecution", "imageGeneration", "sandbox", "approval"} {
		if len(raw[key]) == 0 {
			t.Fatalf("settings file missing application key %q: %#v", key, raw)
		}
	}
	if !bytes.Contains(raw["imageGeneration"], []byte("REPLACED-SECRET")) {
		t.Fatalf("image token was not saved in its canonical config section: %s", raw["imageGeneration"])
	}

	code, _ := manageFixtureError(t, callManageFixture(t, srv, output, 3, "mothx/manage/application/patch", map[string]any{
		"patch": map[string]any{"sandbox": map[string]any{"passEnv": []string{"SHOULD_NOT_BE_ALLOWED"}}},
	}))
	if code != "application_field_not_allowed" {
		t.Fatalf("passEnv patch error = %q, want application_field_not_allowed", code)
	}
}

func TestManageApplicationPatchAppliesWebSearchToLiveRuntime(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	loaded, err := config.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	srv.publishSettings(loaded)

	registry := tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	live := &agentruntime.SessionRuntime{Registry: registry}
	srv.sessions["live"] = &sessionRuntime{id: "live", runtime: live, registry: registry}

	manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/application/patch", map[string]any{
		"patch": map[string]any{"webSearch": map[string]any{
			"enabled": true, "backend": "deepseek", "provider": "deepseek-openai",
			"baseUrl": "https://api.deepseek.com", "token": "web-SECRET-123",
		}},
	}))
	current := srv.currentSettings()
	if current == nil || !current.IsWebSearchEnabled() {
		t.Fatalf("web search was not published live: %#v", current)
	}
	if token := current.ResolveWebSearchToken(); token != "web-SECRET-123" {
		t.Fatalf("live web search token = %q", token)
	}
	if _, ok := registry.Get("web_search"); !ok {
		t.Fatal("live session runtime did not receive web_search")
	}
	if _, ok := registry.Get("web_fetch"); !ok {
		t.Fatal("live session runtime did not receive web_fetch for the DeepSeek backend")
	}
	if _, _, webSearchEnabled := live.CapabilitySnapshot(); !webSearchEnabled {
		t.Fatal("application web-search default did not reach the live session capability")
	}

	// Switching backend without replacement credentials clears the old pair and
	// drops the DeepSeek-only fetch tool from the live registry.
	manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/application/patch", map[string]any{
		"patch": map[string]any{"webSearch": map[string]any{"backend": "yuanbao"}},
	}))
	current = srv.currentSettings()
	if current == nil || current.WebSearchBackend() != config.WebSearchBackendYuanbao {
		t.Fatalf("published backend = %#v, want yuanbao", current)
	}
	if current.WebSearch.BaseURL != "" || current.WebSearch.Token != "" {
		t.Fatalf("backend switch kept stale endpoint/token: %#v", current.WebSearch)
	}
	if _, ok := registry.Get("web_fetch"); ok {
		t.Fatal("web_fetch must be removed after switching to the Yuanbao backend")
	}
}

func TestManageProvidersSaveRebindsLiveSessionCatalog(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	oldProvider, oldModel, err := createProvider(settings, settings.DefaultProvider, settings.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	srv.publishCatalog(catalogState{
		settings: settings, p: oldProvider, providerName: settings.DefaultProvider, m: oldModel,
		providers: map[string]provider.Provider{settings.DefaultProvider: oldProvider},
	})
	live := &agentruntime.SessionRuntime{
		Provider: oldProvider, ProviderName: settings.DefaultProvider, Providers: agentruntime.ProviderCatalog{settings.DefaultProvider: oldProvider},
		Model: oldModel, Mode: agentruntime.ModeYolo, ThinkingLevel: provider.ThinkingMedium,
	}
	srv.sessions["live"] = &sessionRuntime{id: "live", runtime: live}

	manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/providers/save", map[string]any{
		"id":     settings.DefaultProvider,
		"apiKey": "sk-alpha-ROTATED-555",
		"provider": map[string]any{
			"api":     "openai-chat",
			"baseUrl": "https://alpha.example.com/v1",
			"models": []map[string]any{
				{"id": "alpha-model", "name": "Alpha Model", "input": []string{"text"}},
				{"id": "alpha-mini", "name": "Alpha Mini", "input": []string{"text"}},
			},
		},
	}))

	fresh := srv.currentProviderCatalog()[settings.DefaultProvider]
	if fresh == nil {
		t.Fatal("rotated provider missing from the server catalog")
	}
	p, name, model, mode, thinking := live.ConfigSnapshot()
	if p != fresh {
		t.Fatal("live session kept the pre-rotation provider instance")
	}
	if name != settings.DefaultProvider || model == nil || model.ID != "alpha-model" {
		t.Fatalf("live session binding = %q / %#v, want %s/alpha-model", name, model, settings.DefaultProvider)
	}
	if _, ok := live.Providers[settings.DefaultProvider]; !ok || live.Providers[settings.DefaultProvider] != fresh {
		t.Fatal("live session catalog did not adopt the rotated provider instance")
	}
	if mode != agentruntime.ModeYolo || thinking != provider.ThinkingMedium {
		t.Fatalf("provider refresh changed mode/thinking: %q / %q", mode, thinking)
	}
}

func TestApplyApplicationSettingsSkipsRunningSessions(t *testing.T) {
	srv := newPhase1FixtureServer(&syncedBuffer{})
	registry := tools.NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	live := &agentruntime.SessionRuntime{Registry: registry}
	srv.sessions["live"] = &sessionRuntime{id: "live", runtime: live, promptID: "run-live"}

	settings := config.DefaultSettings()
	settings.WebSearch.Enabled = config.BoolPtr(true)
	settings.WebSearch.Token = "search-key"
	srv.applyApplicationSettings(settings)
	if _, ok := registry.Get("web_search"); ok {
		t.Fatal("a running session must not have its tool set swapped")
	}

	srv.sessions["live"].promptID = ""
	srv.applyApplicationSettings(settings)
	if _, ok := registry.Get("web_search"); !ok {
		t.Fatal("an idle session must receive the refreshed tool set")
	}
}

func TestSandboxApplicationSettingsRefreshAcrossSessions(test *testing.T) {
	workspace := test.TempDir()
	server := newManageFixtureServer(&syncedBuffer{}, workspace)
	settings := config.DefaultSettings()
	settings.SessionDir = test.TempDir()
	settings.Sandbox.Enabled = true
	server.publishSettings(settings)
	server.sbMgr = sandbox.NewManagerWithOptions(workspace, settings.Sandbox.Options())
	if err := server.sbMgr.SetLevel(sandbox.LevelStandard); err != nil {
		test.Fatal(err)
	}
	open := func() *agentruntime.SessionRuntime {
		manager, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: workspace, SessionDir: settings.SessionDir})
		if err != nil {
			test.Fatal(err)
		}
		live, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
			Source: agentruntime.SourceACP, WorkDir: workspace, Manager: manager,
			Registry: tools.NewRegistry(workspace, server.sbMgr.GetActive()), SandboxMgr: server.sbMgr,
			Settings: server.currentSettings(), SandboxFromSettings: true,
		})
		if err != nil {
			test.Fatal(err)
		}
		test.Cleanup(live.Close)
		server.sessions[live.ID] = &sessionRuntime{id: live.ID, runtime: live}
		return live
	}
	existing := open()
	changed := *settings
	changed.Sandbox.DeniedPaths = []string{"private"}
	server.applyApplicationSettings(&changed)
	for _, live := range []*agentruntime.SessionRuntime{existing, open()} {
		if _, err := live.Registry.ResolveToolPath(test.Context(), "private/data", false); err == nil {
			test.Error("ACP ignored updated path restriction")
		}
		if _, err := live.Registry.ResolveToolPath(test.Context(), "main.go", true); err != nil {
			test.Errorf("ordinary project write: %v", err)
		}
	}
	changed.Sandbox.Enabled = false
	server.applyApplicationSettings(&changed)
	for _, live := range []*agentruntime.SessionRuntime{existing, open()} {
		if live.Registry.GetSandbox().Level() != sandbox.LevelNone || live.SandboxManager().GetActive().Level() != sandbox.LevelNone {
			test.Error("ACP treated the startup setting as an immutable override")
		}
	}
}

func TestSandboxOverrideSurvivesApplicationSettingsRefresh(t *testing.T) {
	settings := config.DefaultSettings()
	settings.Sandbox.Enabled = false

	srv := newPhase1FixtureServer(&syncedBuffer{})
	srv.sandboxOverride = true
	srv.publishSettings(settings)

	sandboxMgr := sandbox.NewManager(t.TempDir())
	if err := sandboxMgr.SetLevel(sandbox.LevelNone); err != nil {
		t.Fatalf("set sandbox level: %v", err)
	}
	registry := tools.NewRegistry(t.TempDir(), sandboxMgr.GetActive())
	live := &agentruntime.SessionRuntime{Registry: registry, SandboxMgr: sandboxMgr}
	srv.sessions["live"] = &sessionRuntime{id: "live", runtime: live}

	srv.applyApplicationSettings(settings)
	if current := srv.currentSettings(); current == nil || !current.Sandbox.Enabled {
		t.Fatalf("published sandbox setting = %#v, want override enabled", current)
	}
	if enabled, _, _ := live.CapabilitySnapshot(); !enabled {
		t.Fatal("live session lost the --sandbox override after settings refresh")
	}
}

func TestSessionConfigOptionsHideWebSearchWhenUnusable(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	srv := newPhase1FixtureServer(&syncedBuffer{})
	model := &provider.Model{ID: "alpha-model", Name: "Alpha Model"}
	p := provider.NewMockProvider("manage-alpha", []*provider.Model{model}, nil)
	rt := &agentruntime.SessionRuntime{
		Provider: p, ProviderName: "manage-alpha", Model: model,
		Providers: agentruntime.ProviderCatalog{"manage-alpha": p}, Mode: agentruntime.ModeYolo,
	}
	srv.sessions["live"] = &sessionRuntime{id: "live", runtime: rt}

	settings := config.DefaultSettings()
	srv.publishSettings(settings)
	if hasWebSearchOption(srv.sessionConfigOptions("live")) {
		t.Fatal("disabled web search must not be projected as a Desktop toggle")
	}

	settings.WebSearch.Enabled = config.BoolPtr(true)
	srv.publishSettings(settings)
	if hasWebSearchOption(srv.sessionConfigOptions("live")) {
		t.Fatal("enabled web search without a token must not be projected")
	}

	settings.WebSearch.Token = "search-key"
	srv.publishSettings(settings)
	if !hasWebSearchOption(srv.sessionConfigOptions("live")) {
		t.Fatal("usable web search must be projected as a Desktop toggle")
	}
}

func hasWebSearchOption(options []agentruntime.SessionConfigOption) bool {
	for _, option := range options {
		if option.ID == agentruntime.ConfigOptionWebSearch {
			return true
		}
	}
	return false
}

func TestManageSettingsPatchWhitelistRoundTrip(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, func(settings *config.Settings) {
		settings.Sandbox.Level = "strict"
	})
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/settings/patch", map[string]any{
		"patch": map[string]any{
			"defaultModel":     "alpha-mini",
			"defaultMode":      "agent",
			"thinkingLevel":    "high",
			"sandboxEnabled":   true,
			"webSearchEnabled": true,
		},
	}))
	if result["defaultModel"] != "alpha-mini" || result["defaultMode"] != "agent" || result["thinkingLevel"] != "high" {
		t.Fatalf("patched view = %#v", result)
	}
	if result["sandboxEnabled"] != true || result["webSearchEnabled"] != true {
		t.Fatalf("patched toggles = %#v", result)
	}
	if current := srv.currentSettings(); current == nil || !current.IsWebSearchEnabled() {
		t.Fatalf("webSearchEnabled was not published live: %#v", current)
	}
	raw := readManageRawFile(t, config.GlobalSettingsPath())
	var sandbox map[string]any
	if err := json.Unmarshal(raw["sandbox"], &sandbox); err != nil {
		t.Fatalf("sandbox key: %v", err)
	}
	if sandbox["enabled"] != true || sandbox["level"] != "strict" {
		t.Fatalf("sandbox merge lost siblings: %#v", sandbox)
	}
	if _, ok := raw["allowedReadUnused"]; ok {
		t.Fatal("unexpected key")
	}
	// The provider map survives untouched when only scalars are patched.
	var providers map[string]map[string]any
	if err := json.Unmarshal(raw["providers"], &providers); err != nil {
		t.Fatalf("providers key: %v", err)
	}
	if providers["manage-alpha"]["apiKey"] != "sk-alpha-SUPERSECRET-987654" {
		t.Fatalf("scalar patch clobbered the provider key: %#v", providers["manage-alpha"])
	}
	var defaultThinking string
	_ = json.Unmarshal(raw["defaultThinkingLevel"], &defaultThinking)
	if defaultThinking != "high" {
		t.Fatalf("defaultThinkingLevel = %q", defaultThinking)
	}

	// providerKey / providerBaseUrl merge into the existing provider entry.
	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/settings/patch", map[string]any{
		"patch": map[string]any{
			"providerKey":     map[string]any{"name": "manage-alpha", "key": "sk-rotated-NEWSECRET-555"},
			"providerBaseUrl": map[string]any{"name": "manage-alpha", "url": "https://alpha2.example.com/v1"},
		},
	}))
	alpha := manageFindProvider(t, result, "manage-alpha")
	if alpha["maskedKey"] != "sk-***555" {
		t.Fatalf("rotated maskedKey = %#v", alpha["maskedKey"])
	}
	if alpha["baseUrl"] != "https://alpha2.example.com/v1" || alpha["modelCount"] != float64(2) {
		t.Fatalf("rotated alpha view = %#v", alpha)
	}
	raw = readManageRawFile(t, config.GlobalSettingsPath())
	providers = map[string]map[string]any{}
	if err := json.Unmarshal(raw["providers"], &providers); err != nil {
		t.Fatal(err)
	}
	entry := providers["manage-alpha"]
	if entry["apiKey"] != "sk-rotated-NEWSECRET-555" || entry["baseUrl"] != "https://alpha2.example.com/v1" {
		t.Fatalf("provider merge = %#v", entry)
	}
	if entry["api"] != "openai-chat" {
		t.Fatalf("provider merge lost the api sibling: %#v", entry)
	}
	models, _ := entry["models"].([]any)
	if len(models) != 2 {
		t.Fatalf("provider merge lost models: %#v", entry)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "NEWSECRET") || strings.Contains(string(encoded), "SUPERSECRET") {
		t.Fatalf("patch response leaks a plaintext key: %s", encoded)
	}
}

func TestManageSettingsPatchRejectsDisallowedAndInvalid(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	cases := []struct {
		name  string
		patch map[string]any
		code  string
		field string
	}{
		{"memory feature belongs to serve.json", map[string]any{"memoryEnabled": true}, "settings_field_not_allowed", "memoryEnabled"},
		{"unknown field", map[string]any{"shellPath": "/bin/zsh"}, "settings_field_not_allowed", "shellPath"},
		{"invalid mode", map[string]any{"defaultMode": "turbo"}, "settings_field_invalid", "defaultMode"},
		{"invalid thinking", map[string]any{"thinkingLevel": "ultra"}, "settings_field_invalid", "thinkingLevel"},
		{"unknown provider key target", map[string]any{"providerKey": map[string]any{"name": "ghost", "key": "x"}}, "settings_field_invalid", "providerKey"},
		{"missing key value", map[string]any{"providerKey": map[string]any{"name": "manage-alpha"}}, "settings_field_invalid", "providerKey"},
		{"empty model", map[string]any{"defaultModel": "  "}, "settings_field_invalid", "defaultModel"},
		{"non-boolean toggle", map[string]any{"sandboxEnabled": "yes"}, "settings_field_invalid", "sandboxEnabled"},
	}
	for index, testCase := range cases {
		message := callManageFixture(t, srv, output, index+1, "mothx/manage/settings/patch", map[string]any{"patch": testCase.patch})
		code, data := manageFixtureError(t, message)
		if code != testCase.code {
			t.Fatalf("%s: code = %q, want %q (%#v)", testCase.name, code, testCase.code, message["error"])
		}
		if data == nil || data["field"] != testCase.field {
			t.Fatalf("%s: data = %#v, want field %q", testCase.name, data, testCase.field)
		}
	}

	// Empty patch is a protocol error.
	message := callManageFixture(t, srv, output, 90, "mothx/manage/settings/patch", map[string]any{"patch": map[string]any{}})
	if code, _ := manageFixtureError(t, message); code != "invalid_params" {
		t.Fatalf("empty patch code = %q", code)
	}
	// Rejections never touch the file.
	raw := readManageRawFile(t, config.GlobalSettingsPath())
	if _, ok := raw["memoryEnabled"]; ok {
		t.Fatal("rejected field was persisted")
	}
	var defaultModel string
	_ = json.Unmarshal(raw["defaultModel"], &defaultModel)
	if defaultModel != "alpha-model" {
		t.Fatalf("rejected patches mutated defaultModel: %q", defaultModel)
	}
}

// --- providers ------------------------------------------------------------------

func TestManageProvidersListProjectsCatalog(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/providers/list", map[string]any{}))
	if result["defaultProvider"] != "manage-alpha" || result["defaultModel"] != "alpha-model" {
		t.Fatalf("catalog defaults = %#v", result)
	}
	modelDefaults, _ := result["modelDefaults"].(map[string]any)
	if modelDefaults["contextWindow"] != float64(256000) || modelDefaults["reasoning"] != true {
		t.Fatalf("modelDefaults = %#v", modelDefaults)
	}
	alpha := manageFindProvider(t, result, "manage-alpha")
	if alpha["modelCount"] != float64(2) || alpha["maskedKey"] != "sk-***654" {
		t.Fatalf("alpha = %#v", alpha)
	}
	models, _ := result["models"].([]any)
	byProvider := map[string]int{}
	foundAlphaModel := false
	for _, entry := range models {
		model, _ := entry.(map[string]any)
		providerName, _ := model["provider"].(string)
		byProvider[providerName]++
		if providerName == "manage-alpha" && model["id"] == "alpha-model" {
			foundAlphaModel = true
		}
	}
	if !foundAlphaModel {
		t.Fatalf("catalog missing manage-alpha/alpha-model: %#v", models)
	}
	if byProvider["manage-alpha"] != 2 || byProvider["manage-broken"] != 1 {
		t.Fatalf("catalog counts = %#v", byProvider)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "SUPERSECRET") || strings.Contains(string(encoded), "ALSOSECRET") {
		t.Fatalf("catalog leaks a plaintext key: %s", encoded)
	}
}

func TestManageProvidersConfigSaveDeleteAndDiscover(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	initial := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/providers/list", map[string]any{}))
	configs, _ := initial["providerConfigs"].([]any)
	if len(configs) == 0 {
		t.Fatalf("providerConfigs = %#v, want a secret-safe editable projection", initial)
	}
	encodedInitial, _ := json.Marshal(initial)
	if strings.Contains(string(encodedInitial), "SUPERSECRET") || strings.Contains(string(encodedInitial), "ALSOSECRET") {
		t.Fatalf("provider configuration projection leaked a key: %s", encodedInitial)
	}

	created := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/providers/save", map[string]any{
		"id":     "desktop-custom",
		"apiKey": "sk-desktop-NEWSECRET-444",
		"provider": map[string]any{
			"vendor":         "custom",
			"api":            "openai-chat",
			"baseUrl":        "https://desktop.example.com/v1",
			"httpProxy":      "http://127.0.0.1:7890",
			"headers":        map[string]string{"Authorization": "Bearer header-HEADERSECRET"},
			"thinkingFormat": "openai",
			"models": []map[string]any{{
				"id": "desktop-model", "name": "Desktop Model", "reasoning": true,
				"contextWindow": 123456, "maxTokens": 4096, "input": []string{"text", "image"},
			}},
		},
	}))
	custom := manageFindProvider(t, created, "desktop-custom")
	if custom["modelCount"] != float64(1) || custom["maskedKey"] != "sk-***444" {
		t.Fatalf("saved custom provider = %#v", custom)
	}
	encodedCreated, _ := json.Marshal(created)
	if strings.Contains(string(encodedCreated), "NEWSECRET") || strings.Contains(string(encodedCreated), "HEADERSECRET") {
		t.Fatalf("save response leaked a secret: %s", encodedCreated)
	}
	raw := readManageRawFile(t, config.GlobalSettingsPath())
	var providers map[string]map[string]any
	if err := json.Unmarshal(raw["providers"], &providers); err != nil {
		t.Fatal(err)
	}
	if got := providers["desktop-custom"]["apiKey"]; got != "sk-desktop-NEWSECRET-444" {
		t.Fatalf("saved api key = %#v", got)
	}
	if got := providers["desktop-custom"]["api"]; got != "openai-chat" {
		t.Fatalf("saved provider config = %#v", providers["desktop-custom"])
	}
	if headers, _ := providers["desktop-custom"]["headers"].(map[string]any); headers["Authorization"] != "Bearer header-HEADERSECRET" {
		t.Fatalf("saved provider header = %#v", headers)
	}

	// A Desktop model or endpoint edit deliberately does not receive provider
	// headers, so it must preserve the existing secret header sibling.
	manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/providers/save", map[string]any{
		"id": "desktop-custom",
		"provider": map[string]any{
			"baseUrl": "https://desktop-2.example.com/v1",
		},
	}))
	raw = readManageRawFile(t, config.GlobalSettingsPath())
	providers = map[string]map[string]any{}
	if err := json.Unmarshal(raw["providers"], &providers); err != nil {
		t.Fatal(err)
	}
	if headers, _ := providers["desktop-custom"]["headers"].(map[string]any); headers["Authorization"] != "Bearer header-HEADERSECRET" {
		t.Fatalf("provider edit erased secret header: %#v", providers["desktop-custom"])
	}

	message := callManageFixture(t, srv, output, 4, "mothx/manage/providers/save", map[string]any{
		"id": "desktop-custom",
		"provider": map[string]any{
			"api": "openai-chat", "baseUrl": "https://desktop.example.com/v1", "unknown": true,
		},
	})
	if code, _ := manageFixtureError(t, message); code != "provider_field_not_allowed" {
		t.Fatalf("unknown provider config field code = %q", code)
	}

	deleted := manageFixtureResult(t, callManageFixture(t, srv, output, 5, "mothx/manage/providers/delete", map[string]any{"id": "desktop-custom"}))
	for _, entry := range deleted["providers"].([]any) {
		if entry.(map[string]any)["name"] == "desktop-custom" {
			t.Fatalf("custom provider remained after delete: %#v", deleted)
		}
	}

	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("model discovery path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-discover-SECRET" {
			t.Errorf("discovery auth = %q", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"discovered-model","name":"Discovered Model","context_window":64000,"max_tokens":8192}]}`))
	}))
	defer modelServer.Close()
	discovered := manageFixtureResult(t, callManageFixture(t, srv, output, 6, "mothx/manage/providers/discover", map[string]any{
		"api": "openai-chat", "baseUrl": modelServer.URL + "/v1", "apiKey": "sk-discover-SECRET",
	}))
	models, _ := discovered["models"].([]any)
	if len(models) != 1 || models[0].(map[string]any)["id"] != "discovered-model" {
		t.Fatalf("discovered models = %#v", discovered)
	}
	encodedDiscovery, _ := json.Marshal(discovered)
	if strings.Contains(string(encodedDiscovery), "discover-SECRET") {
		t.Fatalf("discovery response leaked a key: %s", encodedDiscovery)
	}
}

func TestManageProviderSaveReplacesOAuthCredential(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	reg, ok := provider.ProviderOAuth("moark")
	if !ok {
		t.Fatal("missing Moark OAuth registration")
	}
	ref, err := (auth.Binding{Provider: "moark", ClientID: reg.ClientID, AccountID: 1, Account: "personal", SpaceID: 1, Namespace: "personal"}).Store("oauth-secret-key")
	if err != nil {
		t.Fatal(err)
	}
	writeManageSettings(t, configDir, func(s *config.Settings) {
		s.Providers["moark"] = &config.ProviderConfig{CredentialRef: ref}
	})
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/providers/save", map[string]any{
		"id":     "moark",
		"apiKey": "manual-secret-key",
		"provider": map[string]any{
			"vendor":  "moark",
			"api":     "openai-chat",
			"baseUrl": "https://api.moark.com/v1",
		},
	}))
	if _, err := auth.Describe(ref); err == nil {
		t.Fatal("manual provider save left the OAuth credential on disk")
	}
}

func TestManageProvidersTestStructuredPaths(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	message := callManageFixture(t, srv, output, 1, "mothx/manage/providers/test", map[string]any{})
	if code, _ := manageFixtureError(t, message); code != "invalid_params" {
		t.Fatalf("missing provider code = %q", code)
	}

	message = callManageFixture(t, srv, output, 2, "mothx/manage/providers/test", map[string]any{"provider": "ghost"})
	if code, _ := manageFixtureError(t, message); code != "provider_not_found" {
		t.Fatalf("unknown provider code = %q", code)
	}

	// The broken provider fails fast (connection refused, retries disabled)
	// and the error never carries key material.
	message = callManageFixture(t, srv, output, 3, "mothx/manage/providers/test", map[string]any{"provider": "manage-broken"})
	result := manageFixtureResult(t, message)
	if result["ok"] != false {
		t.Fatalf("broken provider result = %#v, want ok=false", result)
	}
	messageText, _ := result["error"].(string)
	if strings.TrimSpace(messageText) == "" {
		t.Fatalf("broken provider result = %#v, want an error message", result)
	}
	if strings.Contains(messageText, "ALSOSECRET") || strings.Contains(messageText, "sk-broken") {
		t.Fatalf("provider test error leaks key material: %q", messageText)
	}
}

// --- skills -----------------------------------------------------------------------

func writeManageSkill(t *testing.T, dir, name, description string) {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("# %s\n\n%s\n", name, description)
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestManageSkillsListSetRoundTrip(t *testing.T) {
	configDir := t.TempDir()
	workDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	writeManageSkill(t, filepath.Join(configDir, "skills"), "global-gen", "global generator skill")
	writeManageSkill(t, filepath.Join(workDir, ".skills"), "proj-skill", "project skill")
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, workDir)
	srv.skillsMgr = skills.NewManagerWithProjectDirs(filepath.Join(configDir, "skills"), skills.ProjectSkillDirs(workDir))
	if err := srv.skillsMgr.Load(); err != nil {
		t.Fatal(err)
	}

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/skills/list", map[string]any{"cwd": workDir}))
	entries, _ := result["skills"].([]any)
	byName := map[string]map[string]any{}
	for _, entry := range entries {
		item, _ := entry.(map[string]any)
		byName[item["name"].(string)] = item
	}
	if len(byName) != 4 {
		t.Fatalf("skills = %#v, want both built-ins, global-gen and proj-skill", byName)
	}
	if byName[skills.ExpertCreaterSkillName]["source"] != "builtin" || byName["vibe-browser"]["source"] != "builtin" || byName["global-gen"]["source"] != "global" || byName["proj-skill"]["source"] != "project" {
		t.Fatalf("skill sources = %#v", byName)
	}
	if byName["global-gen"]["enabled"] != true || byName["proj-skill"]["enabled"] != true {
		t.Fatalf("default skills must be enabled: %#v", byName)
	}
	if byName["global-gen"]["description"] != "global-gen" {
		t.Fatalf("description = %#v", byName["global-gen"]["description"])
	}

	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/skills/set", map[string]any{"name": "global-gen", "enabled": false, "cwd": workDir}))
	if result["name"] != "global-gen" || result["enabled"] != false {
		t.Fatalf("set result = %#v", result)
	}
	disabled, _ := result["skillsDisabled"].([]any)
	if len(disabled) != 1 || disabled[0] != "global-gen" {
		t.Fatalf("skillsDisabled = %#v", disabled)
	}
	raw := readManageRawFile(t, config.GlobalSettingsPath())
	var skillsSection map[string]any
	if err := json.Unmarshal(raw["skills"], &skillsSection); err != nil {
		t.Fatalf("skills key: %v", err)
	}
	list, _ := skillsSection["disabled"].([]any)
	if len(list) != 1 || list[0] != "global-gen" {
		t.Fatalf("persisted skills.disabled = %#v", skillsSection)
	}
	// The live runtime manager picked the toggle up without a reload.
	if !srv.skillsMgr.IsSkillDisabled("global-gen") || srv.skillsMgr.Get("global-gen") != nil {
		t.Fatal("live skills manager did not apply the disabled toggle")
	}
	if len(srv.skillsMgr.ListAll()) != 4 || len(srv.skillsMgr.List()) != 3 {
		t.Fatal("ListAll must keep disabled skills while List filters them")
	}

	result = manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/skills/list", map[string]any{"cwd": workDir}))
	entries, _ = result["skills"].([]any)
	for _, entry := range entries {
		item, _ := entry.(map[string]any)
		if item["name"] == "global-gen" && item["enabled"] != false {
			t.Fatalf("disabled skill projects enabled: %#v", item)
		}
	}
	settingsView := manageFixtureResult(t, callManageFixture(t, srv, output, 4, "mothx/manage/settings/get", map[string]any{}))
	viewDisabled, _ := settingsView["skillsDisabled"].([]any)
	if len(viewDisabled) != 1 || viewDisabled[0] != "global-gen" {
		t.Fatalf("settings view skillsDisabled = %#v", viewDisabled)
	}

	// Re-enable removes the entry and keeps the sparse file sparse.
	result = manageFixtureResult(t, callManageFixture(t, srv, output, 5, "mothx/manage/skills/set", map[string]any{"name": "global-gen", "enabled": true, "cwd": workDir}))
	if result["enabled"] != true {
		t.Fatalf("re-enable result = %#v", result)
	}
	raw = readManageRawFile(t, config.GlobalSettingsPath())
	if _, ok := raw["skills"]; ok {
		t.Fatalf("empty disabled list must drop the skills key: %#v", raw["skills"])
	}
	if srv.skillsMgr.IsSkillDisabled("global-gen") || srv.skillsMgr.Get("global-gen") == nil {
		t.Fatal("live skills manager did not apply the re-enable")
	}

	message := callManageFixture(t, srv, output, 6, "mothx/manage/skills/set", map[string]any{"name": "missing-skill", "enabled": false, "cwd": workDir})
	if code, _ := manageFixtureError(t, message); code != "skill_not_found" {
		t.Fatalf("unknown skill code = %q", code)
	}
	message = callManageFixture(t, srv, output, 7, "mothx/manage/skills/set", map[string]any{"name": "global-gen", "cwd": workDir})
	if code, _ := manageFixtureError(t, message); code != "invalid_params" {
		t.Fatalf("missing enabled code = %q", code)
	}
	message = callManageFixture(t, srv, output, 8, "mothx/manage/skills/list", map[string]any{"cwd": "relative/dir"})
	if code, _ := manageFixtureError(t, message); code != "skills_unavailable" {
		t.Fatalf("relative cwd code = %q", code)
	}
}

func TestManageSkillsListProjectsSessionActivation(t *testing.T) {
	configDir := t.TempDir()
	workDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	writeManageSkill(t, filepath.Join(configDir, "skills"), "global-gen", "global generator skill")
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, workDir)
	srv.sessions["s1"] = &sessionRuntime{id: "s1", runtime: &agentruntime.SessionRuntime{
		ActiveSkills: map[string]bool{"global-gen": true},
	}}

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/skills/list",
		map[string]any{"cwd": workDir, "sessionId": "s1"}))
	entries, _ := result["skills"].([]any)
	byName := map[string]map[string]any{}
	for _, entry := range entries {
		item, _ := entry.(map[string]any)
		byName[item["name"].(string)] = item
	}
	if byName["global-gen"]["active"] != true {
		t.Fatalf("activated skill not projected: %#v", byName["global-gen"])
	}
	for _, loadedOnly := range []string{skills.ExpertCreaterSkillName, "vibe-browser"} {
		if byName[loadedOnly]["active"] != false {
			t.Fatalf("loaded-only skill %q projected as activated: %#v", loadedOnly, byName[loadedOnly])
		}
	}

	// Without a session identity there are no activation facts, so every row
	// stays merely loaded and the management panel keeps its config meaning.
	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/skills/list",
		map[string]any{"cwd": workDir}))
	entries, _ = result["skills"].([]any)
	for _, entry := range entries {
		item, _ := entry.(map[string]any)
		if item["active"] != false {
			t.Fatalf("config-only list activated %q: %#v", item["name"], item)
		}
	}
}

func TestACPAvailableCommandsIncludeBuiltInExpertCreater(t *testing.T) {
	srv := newManageFixtureServer(&syncedBuffer{}, t.TempDir())
	srv.skillsMgr = skills.NewManager("", "")
	if err := srv.skillsMgr.Load(); err != nil {
		t.Fatal(err)
	}
	for _, command := range srv.availableCommands() {
		if command.Name == "/"+skills.ExpertCreaterSkillName {
			return
		}
	}
	t.Fatalf("available commands missing %q", "/"+skills.ExpertCreaterSkillName)
}

func TestManageSkillHubCatalogProjectsRuntimeOwnedTargets(t *testing.T) {
	configDir := t.TempDir()
	workDir := t.TempDir()
	settings := writeManageSettings(t, configDir, func(settings *config.Settings) {
		settings.SkillHub.DefaultMarket = "skillhub.cn"
		settings.SkillHub.DefaultInstallScope = "project"
	})
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, workDir)
	rt := &sessionRuntime{id: "catalog-session", runtime: &agentruntime.SessionRuntime{WorkDir: workDir}}
	srv.mu.Lock()
	srv.sessions[rt.id] = rt
	srv.mu.Unlock()

	targets := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/skillhub/targets", map[string]any{"sessionId": rt.id}))
	items, ok := targets["targets"].([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("targets = %#v, want configured project targets", targets)
	}
	first, _ := items[0].(map[string]any)
	path, _ := first["path"].(string)
	if !filepath.IsAbs(path) || !strings.HasPrefix(path, workDir+string(filepath.Separator)) {
		t.Fatalf("target path = %q, want an absolute project skills directory below %q", path, workDir)
	}

	markets := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/skillhub/markets", map[string]any{"sessionId": rt.id}))
	if got, ok := markets["markets"].([]any); !ok || len(got) == 0 {
		t.Fatalf("markets = %#v, want configured SkillHub market projections", markets)
	}
	if got, _ := markets["defaultMarket"].(string); got != "yuandun" {
		t.Fatalf("markets defaultMarket = %#v, want the canonical yuandun default", markets["defaultMarket"])
	}

	message := callManageFixture(t, srv, output, 3, "mothx/manage/skillhub/targets", map[string]any{})
	if code, _ := manageFixtureError(t, message); code != "skillhub_invalid_request" {
		t.Fatalf("missing sessionId error = %q", code)
	}
	message = callManageFixture(t, srv, output, 4, "mothx/manage/skillhub/install", map[string]any{"sessionId": rt.id, "market": "skillhub.cn", "id": "demo", "scope": "project", "targetDir": "relative"})
	if code, _ := manageFixtureError(t, message); code != "skillhub_invalid_request" {
		t.Fatalf("relative install target error = %q", code)
	}
	if settings.GetGlobalSkillsDir() == "" {
		t.Fatal("fixture must have a global skills dir")
	}
}

// --- mcp ------------------------------------------------------------------------

func writeManageMCPFile(t *testing.T, configDir string) {
	t.Helper()
	cfg := &config.MCPConfig{MCPServers: []config.MCPServer{
		{
			Name: "keeper", Type: "stdio", Command: "/bin/keep", Args: []string{"--old"},
			Env: []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			}{{Name: "TOKEN", Value: "mcp-super-secret"}},
			Headers: []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			}{{Name: "Authorization", Value: "Bearer hdr-secret"}},
		},
		{Name: "goner", Type: "stdio", Command: "/bin/gone"},
	}}
	if err := config.SaveMCPConfig(config.GlobalMCPPath(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestManageMCPListReturnsCompleteLocalConfig(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	writeManageMCPFile(t, configDir)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/mcp/list", map[string]any{}))
	servers, _ := result["servers"].([]any)
	if len(servers) != 2 {
		t.Fatalf("servers = %#v", servers)
	}
	keeper, _ := servers[0].(map[string]any)
	if keeper["name"] != "keeper" || keeper["command"] != "/bin/keep" || keeper["enabled"] != true {
		t.Fatalf("keeper = %#v", keeper)
	}
	env, _ := keeper["env"].([]any)
	if len(env) != 1 || env[0].(map[string]any)["name"] != "TOKEN" || env[0].(map[string]any)["value"] != config.MaskSecret("mcp-super-secret") {
		t.Fatalf("env = %#v", env)
	}
	headers, _ := keeper["headers"].([]any)
	if len(headers) != 1 || headers[0].(map[string]any)["name"] != "Authorization" || headers[0].(map[string]any)["value"] != config.MaskSecret("Bearer hdr-secret") {
		t.Fatalf("headers = %#v", headers)
	}
}

func TestManageKnowledgeBaseMCPApplyQuickAddsCanonicalServer(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	writeManageMCPFile(t, configDir)
	base, err := session.CreateKnowledgeBase(t.Context(), settings.GetSessionDir(), session.KnowledgeBaseSpec{
		Name: "Product notes", RootDir: t.TempDir(), PreprocessProfile: "documents", Mode: "yolo", Schedule: "manual", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/mcp/apply", map[string]any{"id": base.ID}))
	if result["name"] != knowledgeBaseMCPServerName(base.ID) || result["enabled"] != true {
		t.Fatalf("quick add result = %#v", result)
	}
	saved, err := config.LoadMCPConfig(config.GlobalMCPPath())
	if err != nil {
		t.Fatal(err)
	}
	var knowledge *config.MCPServer
	for index := range saved.MCPServers {
		if saved.MCPServers[index].Name == knowledgeBaseMCPServerName(base.ID) {
			knowledge = &saved.MCPServers[index]
		}
	}
	if knowledge == nil || knowledge.Type != "stdio" || knowledge.Command == "" || !reflect.DeepEqual(knowledge.Args, []string{"knowledge-mcp", "serve", "--knowledge-base", base.ID}) || knowledge.Enabled == nil || !*knowledge.Enabled {
		t.Fatalf("knowledge MCP config = %#v", knowledge)
	}
	if len(saved.MCPServers) != 3 || saved.MCPServers[0].Name != "keeper" {
		t.Fatalf("quick add must preserve existing MCP servers: %#v", saved.MCPServers)
	}

	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/mcp/apply", map[string]any{"id": base.ID, "enabled": false}))
	if result["enabled"] != false {
		t.Fatalf("disable result = %#v", result)
	}
	saved, err = config.LoadMCPConfig(config.GlobalMCPPath())
	if err != nil {
		t.Fatal(err)
	}
	for index := range saved.MCPServers {
		if saved.MCPServers[index].Name == knowledgeBaseMCPServerName(base.ID) && (saved.MCPServers[index].Enabled == nil || *saved.MCPServers[index].Enabled) {
			t.Fatalf("knowledge MCP server was not disabled: %#v", saved.MCPServers[index])
		}
	}
	if code, _ := manageFixtureError(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/mcp/apply", map[string]any{"id": "missing"})); code != "knowledge_base_not_found" {
		t.Fatalf("missing knowledge base error = %q", code)
	}
}

func TestManageMCPSetReplacesAndMerges(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	writeManageMCPFile(t, configDir)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/mcp/set", map[string]any{
		"servers": []any{
			map[string]any{"name": "keeper", "command": "/bin/keep2", "args": []any{"--new"}, "enabled": false,
				"env":     []any{map[string]any{"name": "TOKEN", "value": "rotated-secret"}},
				"headers": []any{map[string]any{"name": "Authorization", "value": "Bearer rotated-header"}}},
			map[string]any{"name": "remote", "type": "http", "url": "https://mcp.example.org/api"},
		},
	}))
	servers, _ := result["servers"].([]any)
	if len(servers) != 2 {
		t.Fatalf("servers = %#v, want the full replacement list", servers)
	}
	views := map[string]map[string]any{}
	for _, entry := range servers {
		view, _ := entry.(map[string]any)
		views[view["name"].(string)] = view
	}
	if _, ok := views["goner"]; ok {
		t.Fatalf("full replacement must drop absent servers: %#v", views)
	}
	keeper := views["keeper"]
	if keeper["command"] != "/bin/keep2" || keeper["enabled"] != false {
		t.Fatalf("keeper = %#v", keeper)
	}
	args, _ := keeper["args"].([]any)
	if len(args) != 1 || args[0] != "--new" {
		t.Fatalf("keeper args = %#v", args)
	}
	env, _ := keeper["env"].([]any)
	if len(env) != 1 || env[0].(map[string]any)["value"] != config.MaskSecret("rotated-secret") {
		t.Fatalf("keeper env = %#v", keeper)
	}
	remote := views["remote"]
	if remote["type"] != "http" || remote["url"] != "https://mcp.example.org/api" || remote["enabled"] != true {
		t.Fatalf("remote = %#v", remote)
	}
	// The full local ACP projection persists updated environment and headers.
	saved, err := config.LoadMCPConfig(config.GlobalMCPPath())
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.MCPServers) != 2 {
		t.Fatalf("saved servers = %#v", saved.MCPServers)
	}
	var keeperSaved *config.MCPServer
	for index := range saved.MCPServers {
		if saved.MCPServers[index].Name == "keeper" {
			keeperSaved = &saved.MCPServers[index]
		}
	}
	if keeperSaved == nil || len(keeperSaved.Env) != 1 || keeperSaved.Env[0].Value != "rotated-secret" {
		t.Fatalf("keeper env was not updated: %#v", keeperSaved)
	}
	if len(keeperSaved.Headers) != 1 || keeperSaved.Headers[0].Value != "Bearer rotated-header" {
		t.Fatalf("keeper headers were not updated: %#v", keeperSaved)
	}
	if keeperSaved.Enabled == nil || *keeperSaved.Enabled {
		t.Fatalf("keeper enabled = %#v, want explicit false", keeperSaved.Enabled)
	}

	// Schema validation.
	message := callManageFixture(t, srv, output, 2, "mothx/manage/mcp/set", map[string]any{
		"servers": []any{map[string]any{"name": "x", "command": "/bin/x", "env": []any{map[string]any{"name": "", "value": "x"}}}},
	})
	if code, _ := manageFixtureError(t, message); code != "mcp_server_invalid" {
		t.Fatalf("invalid env code = %q", code)
	}
	message = callManageFixture(t, srv, output, 3, "mothx/manage/mcp/set", map[string]any{
		"servers": []any{map[string]any{"name": "no-command"}},
	})
	if code, _ := manageFixtureError(t, message); code != "mcp_server_invalid" {
		t.Fatalf("stdio without command code = %q", code)
	}
	message = callManageFixture(t, srv, output, 4, "mothx/manage/mcp/set", map[string]any{
		"servers": []any{map[string]any{"name": "dup", "command": "/bin/a"}, map[string]any{"name": "dup", "command": "/bin/b"}},
	})
	if code, _ := manageFixtureError(t, message); code != "mcp_server_invalid" {
		t.Fatalf("duplicate names code = %q", code)
	}
	message = callManageFixture(t, srv, output, 5, "mothx/manage/mcp/set", map[string]any{
		"servers": []any{map[string]any{"name": "bad", "type": "carrier-pigeon", "url": "https://x.example"}},
	})
	if code, _ := manageFixtureError(t, message); code != "mcp_server_invalid" {
		t.Fatalf("bad transport code = %q", code)
	}
	message = callManageFixture(t, srv, output, 6, "mothx/manage/mcp/set", map[string]any{})
	if code, _ := manageFixtureError(t, message); code != "invalid_params" {
		t.Fatalf("missing servers code = %q", code)
	}
	// Rejected sets leave the stored config unchanged.
	unchanged, err := config.LoadMCPConfig(config.GlobalMCPPath())
	if err != nil {
		t.Fatal(err)
	}
	if len(unchanged.MCPServers) != 2 {
		t.Fatalf("rejected sets mutated mcp.json: %#v", unchanged.MCPServers)
	}

	// An empty array clears every server.
	result = manageFixtureResult(t, callManageFixture(t, srv, output, 7, "mothx/manage/mcp/set", map[string]any{"servers": []any{}}))
	servers, present := result["servers"].([]any)
	if !present || len(servers) != 0 {
		t.Fatalf("clear-all result = %#v", result)
	}
}

func TestManageMCPProjectScopeUsesActiveSessionWorkDir(t *testing.T) {
	configDir := t.TempDir()
	workDir := t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, workDir)
	srv.sessions["project-session"] = &sessionRuntime{
		runtime: &agentruntime.SessionRuntime{WorkDir: workDir},
	}

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/mcp/set", map[string]any{
		"scope": "project", "sessionId": "project-session",
		"servers": []any{map[string]any{"name": "project-server", "type": "stdio", "command": "/bin/project"}},
	}))
	if result["scope"] != "project" || result["sessionId"] != "project-session" {
		t.Fatalf("project set response = %#v", result)
	}
	projectPath := filepath.Join(workDir, config.ProjectMCPPath())
	if result["path"] != projectPath {
		t.Fatalf("project path = %#v, want %s", result["path"], projectPath)
	}
	project, err := config.LoadMCPConfig(projectPath)
	if err != nil || len(project.MCPServers) != 1 || project.MCPServers[0].Name != "project-server" {
		t.Fatalf("project MCP config = %#v, err=%v", project, err)
	}
	if _, err := config.LoadMCPConfig(config.GlobalMCPPath()); !os.IsNotExist(err) {
		t.Fatalf("project set must not write global MCP config: %v", err)
	}

	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/mcp/list", map[string]any{
		"scope": "project", "sessionId": "project-session",
	}))
	servers, _ := result["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["name"] != "project-server" {
		t.Fatalf("project MCP list = %#v", result)
	}

	message := callManageFixture(t, srv, output, 3, "mothx/manage/mcp/list", map[string]any{
		"scope": "project", "sessionId": "missing-session",
	})
	if code, _ := manageFixtureError(t, message); code != "mcp_scope_invalid" {
		t.Fatalf("missing project session code = %q", code)
	}
}

// --- cron field validation --------------------------------------------------------

func TestManageCronWhitelistAndNormalization(t *testing.T) {
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, t.TempDir())

	if _, rpcErr := manageDecodeWhitelist(mustJSON(map[string]any{"name": "x", "workDir": "/"}), manageCronJobFields, "cron_field_not_allowed"); rpcErr == nil ||
		manageRPCErrorData(rpcErr)["code"] != "cron_field_not_allowed" || manageRPCErrorData(rpcErr)["field"] != "workDir" {
		t.Fatalf("whitelist rejection = %#v", rpcErr)
	}
	fields, rpcErr := manageDecodeWhitelist(mustJSON(map[string]any{"name": "nightly", "prompt": "run", "schedule": "@daily", "mode": "yolo", "enabled": true}), manageCronJobFields, "cron_field_not_allowed")
	if rpcErr != nil || len(fields) != 5 {
		t.Fatalf("whitelist acceptance = %#v %v", fields, rpcErr)
	}

	job, rpcErr := srv.manageCronJobFromFields(cron.CronJob{Enabled: true}, fields)
	if rpcErr != nil {
		t.Fatalf("normalization: %#v", rpcErr)
	}
	if job.Name != "nightly" || job.Mode != "yolo" || job.OneShot || job.NextRun.IsZero() {
		t.Fatalf("normalized job = %#v", job)
	}

	// Empty schedule is a one-shot with no next run.
	fields = map[string]json.RawMessage{"name": mustJSON("once"), "prompt": mustJSON("do")}
	job, rpcErr = srv.manageCronJobFromFields(cron.CronJob{Enabled: true}, fields)
	if rpcErr != nil {
		t.Fatalf("one-shot normalization: %#v", rpcErr)
	}
	if !job.OneShot || !job.NextRun.IsZero() || job.Mode != "yolo" {
		t.Fatalf("one-shot job = %#v", job)
	}

	cases := []struct {
		name   string
		base   cron.CronJob
		fields map[string]any
		code   string
	}{
		{"bad mode", cron.CronJob{}, map[string]any{"name": "n", "prompt": "p", "mode": "turbo"}, "cron_mode_invalid"},
		{"bad schedule", cron.CronJob{}, map[string]any{"name": "n", "prompt": "p", "schedule": "@every soon"}, "cron_schedule_invalid"},
		{"missing name", cron.CronJob{}, map[string]any{"prompt": "p"}, "cron_field_invalid"},
		{"missing prompt", cron.CronJob{}, map[string]any{"name": "n"}, "cron_field_invalid"},
		{"bad enabled type", cron.CronJob{}, map[string]any{"name": "n", "prompt": "p", "enabled": "yes"}, "cron_field_invalid"},
	}
	for _, testCase := range cases {
		raw := map[string]json.RawMessage{}
		for key, value := range testCase.fields {
			raw[key] = mustJSON(value)
		}
		_, rpcErr := srv.manageCronJobFromFields(testCase.base, raw)
		if rpcErr == nil || manageRPCErrorData(rpcErr)["code"] != testCase.code {
			t.Fatalf("%s: rpcErr = %#v, want %s", testCase.name, rpcErr, testCase.code)
		}
	}
}

// TestManageCronListDegradesWithoutProvider keeps the panel usable when the
// runtime cannot build its scheduler: with no provider in the catalog,
// cron/list answers an empty list with a reason instead of an RPC error.
func TestManageCronListDegradesWithoutProvider(t *testing.T) {
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, t.TempDir())
	// The fixture server has no settings/provider/model, so ensureManageCron
	// cannot resolve its prerequisites.
	if srv.settings != nil || srv.p != nil || srv.m != nil {
		t.Fatal("fixture server must start without a resolved catalog")
	}
	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/cron/list", map[string]any{}))
	if got := result["ready"]; got != false {
		t.Fatalf("ready = %#v, want false", got)
	}
	if got := result["reason"]; got != "cron_unavailable" {
		t.Fatalf("reason = %#v, want cron_unavailable", got)
	}
	if got := result["enabled"]; got != false || result["running"] != false {
		t.Fatalf("enabled/running = %#v/%#v, want false", got, result["running"])
	}
	jobs, ok := result["jobs"].([]any)
	if !ok || len(jobs) != 0 {
		t.Fatalf("jobs = %#v, want an empty array", result["jobs"])
	}
}

// --- stats query mapping ------------------------------------------------------------

func TestManageStatsQueryMapping(t *testing.T) {
	query, rpcErr := manageStatsQuery(manageStatsRequest{})
	if rpcErr != nil || query.GroupBy != "day" || !query.From.IsZero() {
		t.Fatalf("default query = %#v %v", query, rpcErr)
	}
	query, rpcErr = manageStatsQuery(manageStatsRequest{From: "2026-01-02", To: "2026-01-03", Group: "week"})
	if rpcErr != nil || query.GroupBy != "week" {
		t.Fatalf("group mapping = %#v %v", query, rpcErr)
	}
	if query.From.Format("2006-01-02") != "2026-01-02" {
		t.Fatalf("from mapping = %#v", query.From)
	}
	// Date-only "to" includes the full day, matching the shared parser.
	if query.To.Format("2006-01-02") != "2026-01-04" {
		t.Fatalf("to mapping = %#v", query.To)
	}
	query, rpcErr = manageStatsQuery(manageStatsRequest{From: "2026-01-02T03:04:05Z"})
	if rpcErr != nil || query.From.Format(time.RFC3339) != "2026-01-02T03:04:05Z" {
		t.Fatalf("rfc3339 fallback = %#v %v", query, rpcErr)
	}
	if _, rpcErr := manageStatsQuery(manageStatsRequest{Group: "year"}); rpcErr == nil || manageRPCErrorData(rpcErr)["code"] != "stats_group_invalid" {
		t.Fatalf("bad group = %#v", rpcErr)
	}
	if _, rpcErr := manageStatsQuery(manageStatsRequest{From: "yesterday"}); rpcErr == nil || manageRPCErrorData(rpcErr)["code"] != "stats_time_invalid" {
		t.Fatalf("bad time = %#v", rpcErr)
	}
}

// --- memory ---------------------------------------------------------------------

func TestManageMemoryRoundTripAndLimit(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/memory/get", map[string]any{}))
	if result["content"] != "" || result["size"] != float64(0) {
		t.Fatalf("empty memory get = %#v", result)
	}
	wantPath := filepath.Join(configDir, "memory.md")
	if result["path"] != wantPath || result["source"] != "explicit" {
		t.Fatalf("memory path resolution = %#v, want the global %s", result, wantPath)
	}

	result = manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/memory/put", map[string]any{"content": "# Memory\n\nhello world"}))
	if result["size"] != float64(len("# Memory\n\nhello world")) {
		t.Fatalf("put size = %#v", result)
	}
	if updated, _ := result["updatedAt"].(string); updated == "" {
		t.Fatalf("put updatedAt = %#v", result)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil || string(data) != "# Memory\n\nhello world" {
		t.Fatalf("memory file = %q (%v)", data, err)
	}
	result = manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/memory/get", map[string]any{}))
	if result["content"] != "# Memory\n\nhello world" {
		t.Fatalf("round trip = %#v", result)
	}

	message := callManageFixture(t, srv, output, 4, "mothx/manage/memory/put", map[string]any{"content": strings.Repeat("a", manageMemoryMaxBytes+1)})
	code, errData := manageFixtureError(t, message)
	if code != "memory_too_large" {
		t.Fatalf("oversize code = %q", code)
	}
	if errData["maxBytes"] != float64(manageMemoryMaxBytes) || errData["size"] != float64(manageMemoryMaxBytes+1) {
		t.Fatalf("oversize data = %#v", errData)
	}
	message = callManageFixture(t, srv, output, 5, "mothx/manage/memory/put", map[string]any{})
	if code, _ := manageFixtureError(t, message); code != "invalid_params" {
		t.Fatalf("missing content code = %q", code)
	}
	// The rejected oversize put left the stored content untouched.
	data, err = os.ReadFile(wantPath)
	if err != nil || string(data) != "# Memory\n\nhello world" {
		t.Fatalf("memory file after rejections = %q (%v)", data, err)
	}
}

func TestManageMemoryFollowsServeConfigPath(t *testing.T) {
	configDir := t.TempDir()
	workDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	custom := filepath.Join(configDir, "custom", "agent-memory.md")
	serveConfig := map[string]any{"memory": map[string]any{"enabled": true, "path": custom}}
	data, err := json.Marshal(serveConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "serve.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, workDir)

	if !manageMemoryEnabled() {
		t.Fatal("memory should default to enabled")
	}
	result := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/memory/put", map[string]any{"content": "serve path memory"}))
	if result["path"] != custom {
		t.Fatalf("serve config memory path = %#v, want %s", result, custom)
	}
	stored, err := os.ReadFile(custom)
	if err != nil || string(stored) != "serve path memory" {
		t.Fatalf("serve path memory file = %q (%v)", stored, err)
	}

	// A serve config that disables the memory feature projects through the
	// settings view.
	serveConfig["memory"] = map[string]any{"enabled": false}
	data, _ = json.Marshal(serveConfig)
	if err := os.WriteFile(filepath.Join(configDir, "serve.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if manageMemoryEnabled() {
		t.Fatal("serve config features.memory=false must project as disabled")
	}
	view := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/settings/get", map[string]any{}))
	if view["memoryEnabled"] != false {
		t.Fatalf("settings view memoryEnabled = %#v", view["memoryEnabled"])
	}
}

func TestManageKnowledgeBasesCreateScanQueryAndDelete(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	source := filepath.Join(t.TempDir(), "product-notes")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "architecture.md"), []byte("# Architecture\n\nThe runtime owns durable runs.\n\n## Knowledge graph\n\nThe graph retains source evidence."), 0o644); err != nil {
		t.Fatal(err)
	}

	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings
	created := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/create", map[string]any{
		"knowledgeBase": map[string]any{
			"name": "Product notes", "rootDir": source, "preprocessProfile": "documents",
			"provider": "", "model": "", "mode": "yolo", "schedule": "manual", "enabled": true,
		},
	}))
	base, _ := created["knowledgeBase"].(map[string]any)
	baseID, _ := base["id"].(string)
	if baseID == "" || created["status"] != "unindexed" {
		t.Fatalf("create result = %#v", created)
	}

	listed := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/list", map[string]any{}))
	items, _ := listed["knowledgeBases"].([]any)
	if len(items) != 1 {
		t.Fatalf("list = %#v, want one knowledge base", listed)
	}

	scanned := manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/scan", map[string]any{"id": baseID}))
	if scanned["started"] != true || scanned["status"] != "indexing" {
		t.Fatalf("scan must start in the background and return immediately: %#v", scanned)
	}
	// Hosts poll list/status for progress; wait for the background scan commit.
	var polled map[string]any
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		polled = manageFixtureResult(t, callManageFixture(t, srv, output, 20, "mothx/manage/knowledge-bases/list", map[string]any{}))
		items, _ := polled["knowledgeBases"].([]any)
		if len(items) == 1 {
			view, _ := items[0].(map[string]any)
			if view["status"] == "completed" {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	polledItems, _ := polled["knowledgeBases"].([]any)
	if len(polledItems) != 1 {
		t.Fatalf("list after scan = %#v", polled)
	}
	polledView, _ := polledItems[0].(map[string]any)
	snapshot, _ := polledView["snapshot"].(map[string]any)
	if polledView["status"] != "completed" || snapshot["fileCount"] != float64(1) || snapshot["nodeCount"].(float64) < 2 {
		t.Fatalf("background scan result = %#v", polledView)
	}

	queried := manageFixtureResult(t, callManageFixture(t, srv, output, 4, "mothx/manage/knowledge-bases/query", map[string]any{"id": baseID, "query": "durable graph"}))
	graph, _ := queried["query"].(map[string]any)
	chunks, _ := graph["chunks"].([]any)
	if len(chunks) == 0 {
		t.Fatalf("query result = %#v, want source chunks", queried)
	}

	updated := manageFixtureResult(t, callManageFixture(t, srv, output, 5, "mothx/manage/knowledge-bases/update", map[string]any{
		"id": baseID,
		"knowledgeBase": map[string]any{
			"name": "Product notes", "rootDir": source, "preprocessProfile": "documents",
			"provider": "", "model": "", "mode": "agent", "schedule": "manual", "enabled": true,
		},
	}))
	updatedBase, _ := updated["knowledgeBase"].(map[string]any)
	if updated["status"] != "unindexed" || updatedBase["activeSnapshotId"] != nil {
		t.Fatalf("update must invalidate the old graph snapshot: %#v", updated)
	}
	code, _ := manageFixtureError(t, callManageFixture(t, srv, output, 6, "mothx/manage/knowledge-bases/query", map[string]any{"id": baseID, "query": "durable"}))
	if code != "knowledge_base_unindexed" {
		t.Fatalf("query after update error = %q, want knowledge_base_unindexed", code)
	}

	manageFixtureResult(t, callManageFixture(t, srv, output, 7, "mothx/manage/knowledge-bases/delete", map[string]any{"id": baseID}))
	if _, err := os.Stat(filepath.Join(source, "architecture.md")); err != nil {
		t.Fatalf("delete must preserve the knowledge source: %v", err)
	}
	if _, err := session.GetKnowledgeBase(t.Context(), settings.GetSessionDir(), baseID); !errors.Is(err, session.ErrKnowledgeBaseNotFound) {
		t.Fatalf("deleted base lookup = %v, want ErrKnowledgeBaseNotFound", err)
	}
}

// TestManageKnowledgeBasesRejectInvalidExecutionOptions pins that the ACP
// management surface rejects a bad mode/thinking level at create time instead
// of persisting configuration that only fails later during a scan.
func TestManageKnowledgeBasesRejectInvalidExecutionOptions(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	source := t.TempDir()
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings

	code, _ := manageFixtureError(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/create", map[string]any{
		"knowledgeBase": map[string]any{
			"name": "Bad thinking", "rootDir": source, "preprocessProfile": "documents",
			"mode": "yolo", "thinkingLevel": "none", "schedule": "manual", "enabled": true,
		},
	}))
	if code != "knowledge_base_thinking_invalid" {
		t.Fatalf("thinking error code = %q, want knowledge_base_thinking_invalid", code)
	}
	code, _ = manageFixtureError(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/create", map[string]any{
		"knowledgeBase": map[string]any{
			"name": "Bad mode", "rootDir": source, "preprocessProfile": "documents",
			"mode": "turbo", "schedule": "manual", "enabled": true,
		},
	}))
	if code != "knowledge_base_mode_invalid" {
		t.Fatalf("mode error code = %q, want knowledge_base_mode_invalid", code)
	}

	// A disabled base must surface the shared sentinel as knowledge_base_disabled
	// rather than an opaque operation failure.
	base, err := session.CreateKnowledgeBase(t.Context(), settings.GetSessionDir(), session.KnowledgeBaseSpec{
		Name: "Disabled", RootDir: source, PreprocessProfile: "documents", Mode: "yolo", Schedule: "manual", Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	code, _ = manageFixtureError(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/scan", map[string]any{"id": base.ID}))
	if code != "knowledge_base_disabled" {
		t.Fatalf("disabled scan error code = %q, want knowledge_base_disabled", code)
	}
}

func TestKnowledgeBaseScheduleUsesSharedCronAndDurableIndexRun(t *testing.T) {
	sessionDir := t.TempDir()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "notes.md"), []byte("# Notes\n\nScheduled indexing uses the shared Cron lifecycle."), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := &config.Settings{SessionDir: sessionDir}
	srv := &server{settings: settings}
	base, err := session.CreateKnowledgeBase(t.Context(), sessionDir, session.KnowledgeBaseSpec{
		Name: "Scheduled notes", RootDir: source, PreprocessProfile: "documents",
		Mode: "yolo", Schedule: "hourly", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	store := cron.NewSQLiteCronStore(sessionDir)
	if err := srv.syncKnowledgeBaseScheduleWithStore(store, base); err != nil {
		t.Fatal(err)
	}
	jobID := knowledgeBaseCronJobID(base.ID)
	job, err := store.Get(jobID)
	if err != nil {
		t.Fatal(err)
	}
	if job.Schedule != "@hourly" || job.NextRun.IsZero() || !job.Enabled {
		t.Fatalf("knowledge cron job = %#v", job)
	}
	scheduler := cron.NewSchedulerWithSessionDirAndHandler(store, nil, time.Hour, sessionDir, srv.runKnowledgeBaseCronJob)
	if err := scheduler.RunNow(jobID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		job, err = store.Get(jobID)
		if err != nil {
			t.Fatal(err)
		}
		if job.LastStatus == "success" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("knowledge cron job did not finish: %#v", job)
		}
		time.Sleep(5 * time.Millisecond)
	}
	indexed, err := session.GetKnowledgeBase(t.Context(), sessionDir, base.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.GetKnowledgeSnapshot(t.Context(), sessionDir, indexed.ActiveSnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.RunID == "" {
		t.Fatalf("scheduled snapshot lacks durable Run: %#v", snapshot)
	}
	run, err := agentruntime.GetDurableRun(t.Context(), sessionDir, snapshot.RunID)
	if err != nil || run == nil {
		t.Fatalf("load scheduled index Run: %#v, %v", run, err)
	}
	if run.Source != string(agentruntime.SourceCron) || run.Status != string(agentruntime.RunStateCompleted) {
		t.Fatalf("scheduled index Run = %#v", run)
	}
	base.Enabled = false
	if err := srv.syncKnowledgeBaseScheduleWithStore(store, base); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(jobID); err == nil {
		t.Fatal("disabled knowledge base retained its cron job")
	}
}

// --- routing and discovery ---------------------------------------------------------

func TestManageUnknownMethodIsStructured(t *testing.T) {
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, t.TempDir())
	message := callManageFixture(t, srv, output, 1, "mothx/manage/secrets/dump", map[string]any{})
	code, _ := manageFixtureError(t, message)
	if code != "manage_method_not_found" {
		t.Fatalf("unknown manage method code = %q", code)
	}
}

func TestInitializeFeaturesIncludeManageKeys(t *testing.T) {
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, t.TempDir())
	srv.version = "test"
	srv.handleInitialize(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":1}`),
	})
	var message map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(output.String())), &message); err != nil {
		t.Fatal(err)
	}
	result, _ := message["result"].(map[string]any)
	meta, _ := result["_meta"].(map[string]any)
	dev, _ := meta[mothxExtensionNamespace].(map[string]any)
	rawFeatures, _ := dev["features"].([]any)
	features := map[string]bool{}
	for _, feature := range rawFeatures {
		if name, ok := feature.(string); ok {
			features[name] = true
		}
	}
	for _, want := range []string{"manageSettings", "manageApplicationSettings", "manageProviders", "manageSkills", "manageMcp", "manageCron", "manageStats", "manageMemory", "manageSkillHub", "manageSkillHubCatalog", "manageExperts", "manageKnowledgeBases", "knowledgeGraphIndex", "knowledgeBaseContext"} {
		if !features[want] {
			t.Fatalf("features = %#v, want %q", rawFeatures, want)
		}
	}
	// Phase 0/1 discovery keys must survive (additive rule).
	for _, want := range []string{"artifactProjection", "attachmentFetch", "runStatus", "sessionMeta", "projects", "workspaceExtend", "decisionDeadline", "subagentEvents", "subagentPanel", "toolResultImages", "attachmentList"} {
		if !features[want] {
			t.Fatalf("features lost pre-existing key %q: %#v", want, rawFeatures)
		}
	}
	if result["protocolVersion"] != float64(protocolVersion) {
		t.Fatalf("protocol version changed: %#v", result["protocolVersion"])
	}
}

// TestManageKnowledgeBasesScanProjectsBackgroundProgress pins the fix for the
// broken progress projection: the management plane must share one cached
// Runtime service so list/get observe the running background job (including
// during a base's very first scan), and duplicate scan requests must converge
// on the single running job.
func TestManageKnowledgeBasesScanProjectsBackgroundProgress(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	source := filepath.Join(t.TempDir(), "progress-notes")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "runtime.md"), []byte("# Runtime\n\nDurable runs own the lifecycle.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings
	created := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/create", map[string]any{
		"knowledgeBase": map[string]any{
			"name": "Progress", "rootDir": source, "preprocessProfile": "documents",
			"provider": "", "model": "", "mode": "yolo", "schedule": "manual", "enabled": true,
		},
	}))
	base, _ := created["knowledgeBase"].(map[string]any)
	baseID, _ := base["id"].(string)
	rootDir, _ := base["rootDir"].(string)
	if baseID == "" {
		t.Fatalf("create result = %#v", created)
	}

	// Hold the dedicated-session admission lease so the background scan stays
	// in flight deterministically while management RPCs poll for progress.
	librarianID := agentruntime.KnowledgeLibrarianSessionID(baseID, rootDir)
	librarian := session.New(rootDir, settings.GetSessionDir())
	if err := librarian.InitWithID(librarianID); err != nil {
		t.Fatalf("seed librarian session: %v", err)
	}
	guard, err := agentruntime.AcquireExecutionAdmission(t.Context(), settings.GetSessionDir(), librarianID, agentruntime.ExecutionAdmissionOptions{})
	if err != nil {
		t.Fatalf("pre-acquire knowledge admission: %v", err)
	}
	defer guard.Release()

	scanned := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/scan", map[string]any{"id": baseID}))
	indexing, _ := scanned["indexing"].(map[string]any)
	if scanned["started"] != true || scanned["alreadyRunning"] != false || indexing == nil || indexing["running"] != true {
		t.Fatalf("first scan = %#v, want a fresh background job", scanned)
	}

	// A duplicate scan while one is in flight must join the same job instead
	// of queueing a second full pass.
	rescanned := manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/scan", map[string]any{"id": baseID}))
	dupIndexing, _ := rescanned["indexing"].(map[string]any)
	if rescanned["alreadyRunning"] != true || dupIndexing == nil || dupIndexing["running"] != true {
		t.Fatalf("duplicate scan = %#v, want alreadyRunning with the same job", rescanned)
	}

	// list must project the running job even though the base has no active
	// snapshot yet: the first scan is exactly when hosts need to poll.
	listed := manageFixtureResult(t, callManageFixture(t, srv, output, 4, "mothx/manage/knowledge-bases/list", map[string]any{}))
	items, _ := listed["knowledgeBases"].([]any)
	if len(items) != 1 {
		t.Fatalf("list during scan = %#v", listed)
	}
	view, _ := items[0].(map[string]any)
	progress, _ := view["indexing"].(map[string]any)
	if view["status"] != "unindexed" || progress == nil || progress["running"] != true {
		t.Fatalf("list during first scan = %#v, want indexing.running", view)
	}

	// get/status project the same running view.
	got := manageFixtureResult(t, callManageFixture(t, srv, output, 5, "mothx/manage/knowledge-bases/status", map[string]any{"id": baseID}))
	gotProgress, _ := got["indexing"].(map[string]any)
	if gotProgress == nil || gotProgress["running"] != true {
		t.Fatalf("status during first scan = %#v, want indexing.running", got)
	}

	guard.Release()

	// After the lease is released the queued scan completes. The snapshot
	// commit and the job's terminal progress flip are separate steps, so poll
	// until the view converges on the terminal projection: completed status
	// without a running-job overlay.
	completed := false
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		polled := manageFixtureResult(t, callManageFixture(t, srv, output, 20, "mothx/manage/knowledge-bases/get", map[string]any{"id": baseID}))
		_, stillRunning := polled["indexing"]
		if polled["status"] == "completed" && !stillRunning {
			completed = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !completed {
		t.Fatal("background scan did not reach a terminal projection after the admission lease was released")
	}
}

// TestManageKnowledgeBasesRunsSourcesAndClear pins the additive management
// projections: canonical index Run history, file-level source browsing, and
// clearing the active index without touching configuration or the source.
func TestManageKnowledgeBasesRunsSourcesAndClear(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "guide.md"), []byte("# Guide\n\nDurable evidence body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings

	created := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/create", map[string]any{
		"knowledgeBase": map[string]any{
			"name": "Docs", "rootDir": source, "preprocessProfile": "documents",
			"mode": "yolo", "schedule": "manual", "enabled": true,
		},
	}))
	base, _ := created["knowledgeBase"].(map[string]any)
	baseID, _ := base["id"].(string)
	if baseID == "" {
		t.Fatalf("create result = %#v", created)
	}
	manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/scan", map[string]any{"id": baseID}))
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		listed := manageFixtureResult(t, callManageFixture(t, srv, output, 20, "mothx/manage/knowledge-bases/list", map[string]any{}))
		if items, _ := listed["knowledgeBases"].([]any); len(items) == 1 {
			if view, _ := items[0].(map[string]any); view["status"] == "completed" {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	// The base status can reach "completed" a moment before the canonical
	// Run row terminalizes; poll runs/list instead of asserting immediately so
	// the test does not depend on that ordering window.
	var firstRun map[string]any
	var runID string
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		runs := manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/runs/list", map[string]any{"id": baseID}))
		runItems, _ := runs["runs"].([]any)
		if len(runItems) == 0 {
			t.Fatalf("runs/list returned no runs: %#v", runs)
		}
		firstRun, _ = runItems[0].(map[string]any)
		runID, _ = firstRun["runId"].(string)
		if runID != "" && firstRun["status"] == "completed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if runID == "" || firstRun["status"] != "completed" {
		t.Fatalf("first run never reached completed: %#v", firstRun)
	}
	if firstRun["fileCount"] != float64(1) || firstRun["active"] != true {
		t.Fatalf("first run stats = %#v", firstRun)
	}

	got := manageFixtureResult(t, callManageFixture(t, srv, output, 4, "mothx/manage/knowledge-bases/runs/get", map[string]any{"id": baseID, "runId": runID}))
	gotRun, _ := got["run"].(map[string]any)
	if gotRun["runId"] != runID {
		t.Fatalf("runs/get = %#v", got)
	}

	sources := manageFixtureResult(t, callManageFixture(t, srv, output, 5, "mothx/manage/knowledge-bases/sources/list", map[string]any{"id": baseID}))
	sourceItems, _ := sources["sources"].([]any)
	if len(sourceItems) != 1 {
		t.Fatalf("sources/list = %#v, want one source", sources)
	}
	firstSource, _ := sourceItems[0].(map[string]any)
	if firstSource["relativePath"] != "guide.md" {
		t.Fatalf("source projection = %#v", firstSource)
	}

	cleared := manageFixtureResult(t, callManageFixture(t, srv, output, 6, "mothx/manage/knowledge-bases/clear", map[string]any{"id": baseID}))
	if cleared["cleared"] != true {
		t.Fatalf("clear = %#v", cleared)
	}
	after := manageFixtureResult(t, callManageFixture(t, srv, output, 7, "mothx/manage/knowledge-bases/sources/list", map[string]any{"id": baseID}))
	if items, _ := after["sources"].([]any); len(items) != 0 {
		t.Fatalf("sources after clear = %#v, want empty", after)
	}
	if _, err := os.Stat(filepath.Join(source, "guide.md")); err != nil {
		t.Fatalf("clear must preserve the knowledge source: %v", err)
	}
}

// TestManageKnowledgeBasesScheduleProjectsCronState pins the additive schedule
// projection: it reports the persisted cadence and root availability from
// configuration and the namespaced Cron job from the shared store, and pause /
// resume persists the enabled flag and resyncs the Cron projection.
func TestManageKnowledgeBasesScheduleProjectsCronState(t *testing.T) {
	configDir := t.TempDir()
	settings := writeManageSettings(t, configDir, nil)
	source := t.TempDir()
	base, err := session.CreateKnowledgeBase(t.Context(), settings.GetSessionDir(), session.KnowledgeBaseSpec{
		Name: "Scheduled", RootDir: source, PreprocessProfile: "documents",
		Mode: "yolo", Schedule: "daily", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)
	srv.settings = settings

	read := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/knowledge-bases/schedule", map[string]any{"id": base.ID}))
	if read["schedule"] != "@daily" || read["enabled"] != true || read["rootAvailable"] != true {
		t.Fatalf("schedule read = %#v", read)
	}
	if read["configured"] != false {
		t.Fatalf("unsynced schedule must not be configured: %#v", read)
	}

	paused := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/knowledge-bases/schedule", map[string]any{"id": base.ID, "enabled": false}))
	if paused["enabled"] != false {
		t.Fatalf("pause = %#v", paused)
	}
	resumed := manageFixtureResult(t, callManageFixture(t, srv, output, 3, "mothx/manage/knowledge-bases/schedule", map[string]any{"id": base.ID, "enabled": true}))
	if resumed["enabled"] != true {
		t.Fatalf("resume = %#v", resumed)
	}
	projected := manageFixtureResult(t, callManageFixture(t, srv, output, 4, "mothx/manage/knowledge-bases/schedule", map[string]any{"id": base.ID}))
	if projected["configured"] != true || strings.TrimSpace(fmt.Sprint(projected["nextRun"])) == "" {
		t.Fatalf("resumed schedule projection = %#v", projected)
	}

	stored, err := session.GetKnowledgeBase(t.Context(), settings.GetSessionDir(), base.ID)
	if err != nil || !stored.Enabled {
		t.Fatalf("resume must persist the enabled flag: %#v, err=%v", stored, err)
	}
}

// TestManageKnowledgeBaseRPCErrorMapsModelUnavailable pins that the ACP
// management surface reports the stable knowledge_base_model_unavailable code
// for an indexer-model failure instead of a generic operation failure.
func TestManageKnowledgeBaseRPCErrorMapsModelUnavailable(t *testing.T) {
	rpcErr := manageKnowledgeBaseRPCError(agentruntime.ErrKnowledgeIndexerModelUnavailable)
	if rpcErr == nil {
		t.Fatal("expected a structured RPC error")
	}
	data, _ := rpcErr.Data.(map[string]any)
	if data["code"] != "knowledge_base_model_unavailable" {
		t.Fatalf("error data = %#v, want knowledge_base_model_unavailable", rpcErr.Data)
	}
}

func TestManageApplicationTaskNotificationsProjectionAndPatch(t *testing.T) {
	configDir := t.TempDir()
	writeManageSettings(t, configDir, nil)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, configDir)

	view := manageFixtureResult(t, callManageFixture(t, srv, output, 1, "mothx/manage/application/get", map[string]any{}))
	defaults, _ := view["defaults"].(map[string]any)
	if defaults["taskNotifications"] != true {
		t.Fatalf("taskNotifications default = %#v, want true", defaults["taskNotifications"])
	}

	updated := manageFixtureResult(t, callManageFixture(t, srv, output, 2, "mothx/manage/application/patch", map[string]any{
		"patch": map[string]any{"defaults": map[string]any{"taskNotifications": false}},
	}))
	defaults, _ = updated["defaults"].(map[string]any)
	if defaults["taskNotifications"] != false {
		t.Fatalf("taskNotifications after patch = %#v, want false", defaults["taskNotifications"])
	}
	raw := readManageRawFile(t, config.GlobalSettingsPath())
	if !bytes.Contains(raw["taskNotifications"], []byte("false")) {
		t.Fatalf("taskNotifications was not persisted: %s", raw["taskNotifications"])
	}
	loaded, err := config.LoadSettings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if loaded.IsTaskNotificationsEnabled() {
		t.Fatal("disabled taskNotifications reloaded as enabled")
	}
}

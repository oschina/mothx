package serve

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/serve/channels"
	openaiapi "github.com/oschina/mothx/internal/serve/openaiapi"
)

func TestServeTokenMaskCollision(t *testing.T) {
	cfg := DefaultConfig()
	cfg.API.Auth.Tokens = []string{"abc-one-xyz", "abc-two-xyz"}
	masked := MaskServeConfigForAPI(cfg)
	tokens := masked.API.Auth.Tokens
	if tokens[0] == tokens[1] {
		t.Fatal("ambiguous token references")
	}
	tokens[0], tokens[1] = tokens[1], tokens[0]
	if err := RestoreMaskedServeConfigSecrets(cfg, masked); err != nil || tokens[0] != "abc-two-xyz" || tokens[1] != "abc-one-xyz" {
		t.Fatal("token order lost")
	}
	stale := MaskServeConfigForAPI(cfg)
	cfg.API.Auth.Tokens = nil
	if err := RestoreMaskedServeConfigSecrets(cfg, stale); err == nil {
		t.Fatal("accepted stale reference")
	}
}

func TestHandleSettingsIgnoresProjectSecrets(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	if err := config.SaveGlobalSettingsPatch(map[string]any{"webSearch": map[string]string{"token": "global-secret"}}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveProjectSettingsPatch(map[string]any{"webSearch": map[string]string{"token": "project-secret"}}); err != nil {
		t.Fatal(err)
	}
	handler := (&channelRuntime{}).handleSettings(nil)
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	put := httptest.NewRecorder()
	handler.ServeHTTP(put, httptest.NewRequest(http.MethodPut, "/api/settings", get.Body))
	saved, err := config.LoadGlobalSettingsOrDefault()
	if err != nil || put.Code != 200 || saved.WebSearch.Token != "global-secret" {
		t.Fatal("project settings polluted global secrets")
	}
}

func TestHandleSettingsExposesTaskNotificationsSwitch(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	handler := (&channelRuntime{}).handleSettings(nil)

	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", getRec.Code, getRec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["taskNotifications"] != true {
		t.Fatalf("default taskNotifications = %#v, want true", doc["taskNotifications"])
	}

	doc["taskNotifications"] = false
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(payload)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", putRec.Code, putRec.Body.String())
	}
	saved, err := config.LoadGlobalSettingsOrDefault()
	if err != nil {
		t.Fatal(err)
	}
	if saved.TaskNotifications == nil || *saved.TaskNotifications {
		t.Fatalf("saved taskNotifications = %#v, want explicit false", saved.TaskNotifications)
	}
}

func TestHandleSettingsMasksSecretsAndPreservesOnSave(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.Providers["test"] = &config.ProviderConfig{API: "openai-chat", APIKey: "sk-provider-secret", Models: []config.ModelConfig{{ID: "m"}}}
	settings.WebSearch.Token = "websearch-secret"
	settings.ImageGeneration.Token = "image-secret"
	if err := config.SaveGlobalSettings(settings); err != nil {
		t.Fatal(err)
	}
	rt := &channelRuntime{}
	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getRec := httptest.NewRecorder()
	rt.handleSettings(nil).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, secret := range []string{"sk-provider-secret", "websearch-secret", "image-secret"} {
		if strings.Contains(body, secret) {
			t.Fatalf("GET leaked %q: %s", secret, body)
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	doc["tuilang"] = "en"
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	putReq := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(payload))
	putRec := httptest.NewRecorder()
	rt.handleSettings(nil).ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", putRec.Code, putRec.Body.String())
	}
	reloaded, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Providers["test"].APIKey != "sk-provider-secret" || reloaded.WebSearch.Token != "websearch-secret" || reloaded.ImageGeneration.Token != "image-secret" {
		t.Fatalf("masked PUT overwrote secrets: %#v", reloaded.Providers["test"])
	}
	if reloaded.TUILang != "en" {
		t.Fatalf("non-secret edit was not saved: %q", reloaded.TUILang)
	}
}

func TestHandleServeConfigMasksSecretsAndPreservesOnSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "serve.json")
	cfg := DefaultConfig()
	cfg.API.Auth = openaiapi.AuthConfig{Enabled: true, Tokens: []string{"sk-auth-secret-token"}}
	cfg.Channels.Feishu = channels.FeishuConfig{Enabled: true, AppID: "app-id", AppSecret: "feishu-app-secret"}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	rt := &channelRuntime{cfg: cfg, sessionDir: dir}
	getRec := httptest.NewRecorder()
	rt.handleServeConfig(path).ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/serve/config", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, secret := range []string{"sk-auth-secret-token", "feishu-app-secret"} {
		if strings.Contains(body, secret) {
			t.Fatalf("GET leaked %q: %s", secret, body)
		}
	}
	putRec := httptest.NewRecorder()
	putReq := httptest.NewRequest(http.MethodPut, "/api/serve/config", bytes.NewReader(getRec.Body.Bytes()))
	rt.handleServeConfig(path).ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", putRec.Code, putRec.Body.String())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "sk-auth-secret-token") || !strings.Contains(string(data), "feishu-app-secret") {
		t.Fatalf("masked PUT overwrote secrets: %s", data)
	}
}

func TestMCPConfigMasksAndPreservesSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	cfg := &config.MCPConfig{MCPServers: []config.MCPServer{{
		Name: "srv", Type: "stdio", Command: "/bin/srv",
		Env: []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}{{Name: "TOKEN", Value: "mcp-env-secret"}},
		Headers: []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}{{Name: "Authorization", Value: "Bearer mcp-header-secret"}},
	}}}
	if err := config.SaveMCPConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	rt := &channelRuntime{}
	getRec := httptest.NewRecorder()
	rt.handleMCPConfigAtPath(getRec, httptest.NewRequest(http.MethodGet, "/api/mcp", nil), path, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	if strings.Contains(body, "mcp-env-secret") || strings.Contains(body, "mcp-header-secret") {
		t.Fatalf("GET leaked MCP secrets: %s", body)
	}
	putReq := httptest.NewRequest(http.MethodPut, "/api/mcp", bytes.NewReader(getRec.Body.Bytes()))
	putRec := httptest.NewRecorder()
	rt.handleMCPConfigAtPath(putRec, putReq, path, nil)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", putRec.Code, putRec.Body.String())
	}
	loaded, err := config.LoadMCPConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MCPServers[0].Env[0].Value != "mcp-env-secret" || loaded.MCPServers[0].Headers[0].Value != "Bearer mcp-header-secret" {
		t.Fatalf("masked PUT overwrote MCP secrets: %#v", loaded.MCPServers[0])
	}
}

func TestHandleSettingsModeAndReviewEditsStayIndependent(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	initial := `{"approval":{"aiAutoReview":false,"bashWhitelist":["go "],"bashBlacklist":["rm "],"confirmBeforeWrite":true},"sandbox":{"enabled":true,"level":"strict"}}`
	if err := os.WriteFile(config.GlobalSettingsPath(), []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := (&channelRuntime{}).handleSettings(nil)
	put := func(body string) *config.Settings {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body)))
		if recorder.Code != http.StatusOK {
			t.Fatalf("PUT status = %d: %s", recorder.Code, recorder.Body.String())
		}
		saved, err := config.LoadGlobalSettingsSparse()
		if err != nil {
			t.Fatal(err)
		}
		if saved.DefaultMode != "yolo" || !saved.Sandbox.Enabled || saved.Sandbox.Level != "strict" {
			t.Fatalf("mode = %q, sandbox = %+v", saved.DefaultMode, saved.Sandbox)
		}
		return saved
	}
	saved := put(`{"defaultMode":"yolo"}`)
	if saved.Approval.AIAutoReview || saved.EnablePlanTool != nil || len(saved.Providers) != 0 {
		t.Fatal("mode change replaced explicit false or persisted unrelated defaults")
	}
	review := put(`{"approval":{"aiAutoReview":true}}`).Approval
	if !review.AIAutoReview || review.ConfirmBeforeWrite == nil || !*review.ConfirmBeforeWrite ||
		len(review.BashWhitelist) != 1 || review.BashWhitelist[0] != "go " || len(review.BashBlacklist) != 1 || review.BashBlacklist[0] != "rm " {
		t.Fatalf("review edit replaced other rules: %+v", review)
	}
	cleared := put(`{"approval":{"bashWhitelist":[],"confirmBeforeWrite":null}}`).Approval
	if !cleared.AIAutoReview || cleared.ConfirmBeforeWrite != nil || len(cleared.BashWhitelist) != 0 || len(cleared.BashBlacklist) != 1 || cleared.BashBlacklist[0] != "rm " {
		t.Fatalf("clearing individual rules: %+v", cleared)
	}
}

func TestHandleSettingsPUTIsSparseAndPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOTHX_DIR", dir)
	settings := config.DefaultSettings()
	settings.TUILang = "zh"
	settings.Providers["test"] = &config.ProviderConfig{API: "openai-chat", APIKey: "sk-keep-secret", Models: []config.ModelConfig{{ID: "m"}}}
	data, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["customUnknown"] = json.RawMessage(`{"keep":true}`)
	data, err = json.MarshalIndent(raw, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.GlobalSettingsPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	rt := &channelRuntime{}
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewBufferString(`{"tuilang":"en","approval":{"confirmBeforeWrite":true}}`))
	rec := httptest.NewRecorder()
	rt.handleSettings(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", rec.Code, rec.Body.String())
	}
	afterData, err := os.ReadFile(config.GlobalSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var after map[string]json.RawMessage
	if err := json.Unmarshal(afterData, &after); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after["customUnknown"]), `"keep"`) || !strings.Contains(string(after["customUnknown"]), `true`) {
		t.Fatalf("unknown field was dropped: %s", afterData)
	}
	if !strings.Contains(string(after["providers"]), "sk-keep-secret") {
		t.Fatalf("providers were overwritten by sparse PUT: %s", afterData)
	}
	if !strings.Contains(string(after["tuilang"]), "en") {
		t.Fatalf("requested field was not updated: %s", afterData)
	}
	updated, err := config.LoadGlobalSettingsOrDefault()
	if err != nil || !updated.Approval.AIAutoReview || !*updated.Approval.ConfirmBeforeWrite {
		t.Fatalf("sparse approval update lost reviewer: %v", err)
	}
	rec = httptest.NewRecorder()
	rt.handleSettings(nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewBufferString(`{"sandbox":{"enabled":true,"level":"strict"}}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("legacy level accepted: %d", rec.Code)
	}
}

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readOAuthDebugLog(t *testing.T) ([]map[string]any, string) {
	t.Helper()
	path := filepath.Join(configDirForTest(t), "oauth", "oauth.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("invalid debug log line %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events, string(data)
}

func configDirForTest(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("MOTHX_DIR")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".mothx")
	}
	return dir
}

func TestOAuthDebugLogsRedactedRequestAndResponse(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("OAUTH_DEBUG", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer bearer-secret-token" {
			t.Errorf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"response-access-secret","refresh_token":"response-refresh-secret","token_type":"Bearer","api_key":"response-api-secret","masked_api_key":"masked***","name":"MothX-visible","items":[{"id":4}]}`)
	}))
	defer srv.Close()
	session := &Session{
		reg:     OAuthRegistration{ClientID: "client", ManagementURL: srv.URL},
		access:  "bearer-secret-token",
		expires: time.Now().Add(time.Hour),
		scopes:  []string{"api_key:read"},
	}
	var out map[string]any
	err := session.JSON(context.Background(), "key.detail", http.MethodPost,
		"/team/tokens?state=secret-state&code=secret-code&page=1",
		strings.NewReader(`{"api_key":"request-api-secret","code":"request-code","name":"MothX-visible"}`),
		&out, "api_key:read")
	if err != nil {
		t.Fatal(err)
	}
	events, raw := readOAuthDebugLog(t)
	if len(events) != 1 {
		t.Fatalf("debug events = %d, want 1", len(events))
	}
	event := events[0]
	if event["step"] != "key.detail" {
		t.Fatalf("step = %#v", event["step"])
	}
	if _, err := time.Parse(time.RFC3339Nano, event["time"].(string)); err != nil {
		t.Fatalf("invalid time %q: %v", event["time"], err)
	}
	request := event["request"].(map[string]any)
	if request["method"] != "POST" || !strings.Contains(request["url"].(string), srv.URL+"/team/tokens") {
		t.Fatalf("request = %#v", request)
	}
	urlText := request["url"].(string)
	if strings.Contains(urlText, "secret-state") || strings.Contains(urlText, "secret-code") {
		t.Fatalf("URL leaked sensitive query values: %q", urlText)
	}
	requestParams := request["params"].(map[string]any)
	if requestParams["api_key"] != "***" || requestParams["code"] != "***" || requestParams["name"] != "MothX-visible" {
		t.Fatalf("request params = %#v", requestParams)
	}
	headers := request["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer ***" {
		t.Fatalf("authorization header = %#v", headers["Authorization"])
	}
	response := event["response"].(map[string]any)
	if response["status"] != float64(200) {
		t.Fatalf("response = %#v", response)
	}
	responseParams := response["params"].(map[string]any)
	if responseParams["access_token"] != "***" || responseParams["refresh_token"] != "***" ||
		responseParams["api_key"] != "***" || responseParams["masked_api_key"] != "masked***" ||
		responseParams["name"] != "MothX-visible" {
		t.Fatalf("response params = %#v", responseParams)
	}
	for _, secret := range []string{
		"bearer-secret-token", "request-api-secret", "request-code",
		"secret-state", "secret-code", "response-access-secret",
		"response-refresh-secret", "response-api-secret",
	} {
		if strings.Contains(raw, secret) {
			t.Fatalf("debug log leaked %q: %s", secret, raw)
		}
	}
}

func TestOAuthDebugLogsScrubErrorEcho(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("OAUTH_DEBUG", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"bad bearer-secret-token invalid_grant","code":"response-code-secret"}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	session := &Session{
		reg:     OAuthRegistration{ClientID: "client", ManagementURL: srv.URL},
		access:  "bearer-secret-token",
		expires: time.Now().Add(time.Hour),
		scopes:  []string{"user_info"},
	}
	var out map[string]any
	err := session.JSON(context.Background(), "userinfo", http.MethodGet, "/userinfo", nil, &out, "user_info")
	if err == nil || !strings.Contains(err.Error(), "OAuth HTTP 400") {
		t.Fatalf("error = %v, want sanitized HTTP error", err)
	}
	events, raw := readOAuthDebugLog(t)
	if len(events) != 1 || events[0]["response"].(map[string]any)["status"] != float64(400) {
		t.Fatalf("debug events = %#v", events)
	}
	for _, secret := range []string{"bearer-secret-token", "response-code-secret"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("debug log leaked error echo %q: %s", secret, raw)
		}
	}
}

func TestOAuthDebugDisabledDoesNotCreateLog(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("OAUTH_DEBUG", "0")
	writeOAuthDebug(oauthDebugEvent{Step: "test"})
	if _, err := os.Stat(filepath.Join(os.Getenv("MOTHX_DIR"), "oauth", "oauth.log")); !os.IsNotExist(err) {
		t.Fatalf("log created while OAUTH_DEBUG disabled: %v", err)
	}
}

func TestResponseErrorSurfacesSanitizedMessage(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":400,"message":"已超过最大生成数"}`)
	}))
	defer srv.Close()
	session := &Session{
		reg:     OAuthRegistration{ClientID: "client", ManagementURL: srv.URL},
		access:  "bearer-secret-token",
		expires: time.Now().Add(time.Hour),
		scopes:  []string{"api_key:create"},
	}
	var out map[string]any
	err := session.JSON(context.Background(), "key.create", http.MethodPost, "/team/tokens",
		strings.NewReader(`{"name":"MothX-visible","api_key":"request-secret-key"}`), &out, "api_key:create")
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !strings.Contains(err.Error(), "OAuth HTTP 400") || !strings.Contains(err.Error(), "已超过最大生成数") {
		t.Fatalf("error = %q, want HTTP status and server message", err.Error())
	}
	if strings.Contains(err.Error(), "request-secret-key") || strings.Contains(err.Error(), "bearer-secret-token") {
		t.Fatalf("error leaked a credential: %q", err.Error())
	}
}

func TestResponseErrorMessageScrubsRequestSecrets(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"invalid_grant","message":"rejected bearer-secret-token and request-secret-key","error_description":"code secret-code"}`)
	}))
	defer srv.Close()
	session := &Session{
		reg:     OAuthRegistration{ClientID: "client", ManagementURL: srv.URL},
		access:  "bearer-secret-token",
		expires: time.Now().Add(time.Hour),
		scopes:  []string{"api_key:create"},
	}
	var out map[string]any
	err := session.JSON(context.Background(), "key.create", http.MethodPost, "/team/tokens?code=secret-code",
		strings.NewReader(`{"api_key":"request-secret-key"}`), &out, "api_key:create")
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	for _, secret := range []string{"bearer-secret-token", "request-secret-key", "secret-code"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked %q: %q", secret, err.Error())
		}
	}
	if !strings.Contains(err.Error(), "invalid_grant") || !strings.Contains(err.Error(), "***") {
		t.Fatalf("error = %q, want sanitized code/message", err.Error())
	}
}

func TestResponseErrorCodeAndDescription(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"invalid_token","error_description":"token expired"}`)
	}))
	defer srv.Close()
	session := &Session{
		reg:     OAuthRegistration{ClientID: "client", ManagementURL: srv.URL},
		access:  "bearer-secret-token",
		expires: time.Now().Add(time.Hour),
		scopes:  []string{"user_info"},
	}
	var out map[string]any
	err := session.JSON(context.Background(), "userinfo", http.MethodGet, "/userinfo", nil, &out, "user_info")
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !strings.Contains(err.Error(), "invalid_token") || !strings.Contains(err.Error(), "token expired") {
		t.Fatalf("error = %q, want code and description", err.Error())
	}
}

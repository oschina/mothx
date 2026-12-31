package factory

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
)

func TestOAuthManagementFlow(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	mux := http.NewServeMux()
	for path, body := range map[string]string{
		"POST /token":        `{"access_token":"test-management","token_type":"Bearer","expires_in":3600}`,
		"GET /userinfo":      `{"id":1,"login":"personal"}`,
		"GET /organizations": `{"total":2,"items":[{"id":2,"login":"inactive","status":"disable"},{"id":3,"login":"team","status":"enable"}]}`,
		"GET /team/tokens":   `[{"id":4,"name":"existing"}]`,
		"GET /team/tokens/4": `{"id":4,"api_key":"test-inference"}`,
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	reg, _ := provider.ProviderOAuth("moark")
	reg.RedirectURI = "http://127.0.0.1:0/callback"
	reg.TokenURL = srv.URL + "/token"
	reg.ManagementURL = srv.URL
	var f OAuthFlow
	defer f.Close()
	f.mu.Lock()
	start, err := f.begin("moark", reg)
	f.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(start.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	res, err := http.Get(q.Get("redirect_uri") + "?code=test&state=" + url.QueryEscape(q.Get("state")))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	apply := func(*config.Settings) error { return nil }
	call := func(action, choice string, ok bool) OAuthView {
		t.Helper()
		v, err := f.Handle(OAuthRequest{Provider: "moark", Attempt: start.Attempt, Action: action, Choice: choice}, apply)
		if (err == nil) != ok {
			t.Fatalf("%s unexpected result: %v", action, err)
		}
		raw, _ := json.Marshal(v)
		for _, s := range []string{"test-management", "test-inference", "credentialRef"} {
			if strings.Contains(string(raw), s) {
				t.Fatal("secret in view")
			}
		}
		return v
	}
	wait := func(stage string) OAuthView {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			v := call("poll", "", true)
			if v.Stage == stage {
				return v
			}
			if v.Stage == "failed" || time.Now().After(deadline) {
				t.Fatalf("waiting for %s, got %s: %s", stage, v.Stage, v.Warning)
			}
			time.Sleep(time.Millisecond)
		}
	}
	spaces := wait("spaces")
	if len(spaces.Choices) != 3 || !spaces.Choices[1].Disabled {
		t.Fatal("incorrect spaces")
	}
	call("space", spaces.Choices[1].ID, false)
	call("space", spaces.Choices[2].ID, true)
	keys := wait("keys")
	if len(keys.Choices) != 1 {
		t.Fatal("incorrect keys")
	}
	call("create", "unconfirmed", false)
	call("select", keys.Choices[0].ID, true)
	call("select", keys.Choices[0].ID, false)
	wait("ready")
	call("finish", "", true)
	call("poll", "", false)
	checkLinked := func() {
		t.Helper()
		v := call("status", "", true)
		if v.Stage != "linked" || v.Space != "team" {
			t.Fatal("missing team binding")
		}
	}
	checkLinked()
	draft := *config.DefaultProviderConfig("moark")
	draft.APIKey = ""
	if ref, err := provider.ProbeLogin("moark", &draft); err != nil || ref == "" {
		t.Fatal("missing probe binding")
	}
	draft.BaseURL = "https://example.test/v1"
	if _, err := provider.ProbeLogin("moark", &draft); err == nil {
		t.Fatal("probe accepted custom endpoint")
	}
	apply = func(*config.Settings) error { return errors.New("reload failed") }
	call("disconnect", "", false)
	checkLinked()
	apply = func(*config.Settings) error { return nil }
	call("disconnect", "", true)
	if call("status", "", true).Stage != "idle" {
		t.Fatal("still linked")
	}
}

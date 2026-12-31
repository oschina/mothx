package tui

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/provider/auth"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
)

func TestOAuthMoarkWizard(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("MOARK_API_KEY", "fallback")
	if err := config.WritePrivateFileAtomic(config.GlobalSettingsPath(), []byte(`{"providers":{"moark":{"vendor":"gitee","apiKey":"old","extra":123}},"other":true}`)); err != nil {
		t.Fatal(err)
	}
	settings, err := config.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	a := &App{settings: settings, width: 100}
	a.openAuthDialog()
	a.initAuthForProvider("moark")
	a.pushAuthView(authViewProviderGroupList)
	if a.authOptions()[0].Value != "oauth" {
		t.Fatal("missing browser login")
	}
	reg, err := provider.LoginRegistration(a.auth.ProviderID, config.ResolveProviderConfig(a.auth.ProviderID, a.settings))
	if err != nil {
		t.Fatal(err)
	}
	reg.RedirectURI = "http://127.0.0.1:0/callback"
	type expectedRequest struct{ challenge, redirect string }
	expected := make(chan expectedRequest, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		want := <-expected
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != want.challenge || r.FormValue("code") != "test-code" || r.FormValue("redirect_uri") != want.redirect || r.FormValue("client_id") != reg.ClientID || r.Form.Has("client_secret") {
			t.Error("invalid code exchange")
		}
		fmt.Fprint(w, `{"token_type":"Bearer","expires_in":3600,"access_token":"management-grant"}`)
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"id":1,"login":"personal"}`) })
	mux.HandleFunc("GET /organizations", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			fmt.Fprint(w, `{"total":2,"items":[{"id":2,"login":"inactive","status":"disable"}]}`)
			return
		}
		fmt.Fprint(w, `{"total":2,"items":[{"id":3,"login":"team","status":"enable"}]}`)
	})
	mux.HandleFunc("GET /team/tokens", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"id":4,"name":"existing"},{"id":5,"name":"expired","expired_at":1}]`)
	})
	mux.HandleFunc("GET /team/tokens/4", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"id":4,"api_key":"inference-key"}`) })
	mux.HandleFunc("GET /personal/tokens", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) })
	mux.HandleFunc("POST /personal/tokens", func(w http.ResponseWriter, r *http.Request) {
		var fields struct {
			Name      string
			Expiry    string `json:"expired_at"`
			Grant     string `json:"resources_grant_type"`
			Resources []int64
		}
		if json.NewDecoder(r.Body).Decode(&fields) != nil || !strings.HasPrefix(fields.Name, "MothX-") || fields.Grant != "all" || fields.Resources == nil || len(fields.Resources) != 0 {
			t.Error("invalid key creation")
		}
		if _, err := time.Parse(time.DateTime, fields.Expiry); err != nil {
			t.Error("invalid expiry format")
		}
		if fields.Name == "MothX-rejected" {
			http.Error(w, "invalid expired_at confidential-value", 400)
			return
		}
		fmt.Fprint(w, `{"id":6,"api_key":"personal-key"}`)
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" && r.Header.Get("Authorization") != "Bearer management-grant" {
			t.Error("wrong management authorization")
		}
		mux.ServeHTTP(w, r)
	}))
	defer srv.Close()
	reg.TokenURL = srv.URL + "/token"
	reg.ManagementURL = srv.URL
	d := a.newOAuthDialog(oauthBrowser)
	if d == nil {
		t.Fatal(a.auth.Error)
	}
	d.attempt, err = auth.Begin(d.ctx, reg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.cancel()
	u, err := url.Parse(d.attempt.URL)
	if err != nil {
		t.Fatal(err)
	}
	redirect := u.Query().Get("redirect_uri")
	expected <- expectedRequest{u.Query().Get("code_challenge"), redirect}
	state := u.Query().Get("state")
	for _, tc := range []struct {
		query string
		code  int
	}{{"state=bad&code=x", 400}, {"state=" + state + "&code=x&code=y", 400}, {"state=" + state + "&code=test-code", 200}, {"state=" + state + "&code=repeat", 410}} {
		resp, err := http.Get(redirect + "?" + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.code {
			t.Fatalf("callback status %d", resp.StatusCode)
		}
	}
	a.handleOAuth(d.wait().(oauthMsg))
	if d.step != oauthSpaces || len(d.spaces) != 3 || a.oauthOptions()[1].Value != "disabled" {
		t.Fatalf("spaces: %s", a.auth.Error)
	}
	if _, err := d.login.Keys(d.ctx, 1); err == nil {
		t.Fatal("accepted inactive organization")
	}
	personal, err := d.login.Keys(d.ctx, 0)
	if err != nil || len(personal) != 0 {
		t.Fatal("unexpected personal keys")
	}
	d.step = oauthSaving
	d.createName = "MothX-rejected"
	_, rejection := d.login.Connect(d.ctx, -1, d.createName)
	if rejection == nil {
		t.Fatal("expected validation failure")
	}
	a.handleOAuth(oauthMsg{dialog: d, err: rejection})
	if d.step != oauthKeys || !strings.Contains(a.auth.Error, "400 · expired_at") || strings.Contains(a.auth.Error, "confidential-value") || strings.Contains(a.auth.Error, "MothX-rejected") {
		t.Fatal("expected safe validation error on key selection page")
	}
	a.backOAuth()
	personalRef, err := d.login.Connect(d.ctx, -1, provider.NewKeyName())
	if err != nil {
		t.Fatal(err)
	}
	if b, err := auth.Describe(personalRef); err != nil || b.Organization || b.Namespace != "personal" || b.ExpiresAt == 0 {
		t.Fatal("incorrect personal binding")
	}
	a.auth.Cursor = 2
	cmd := a.selectAuthOption()
	a.handleOAuth(cmd().(oauthMsg))
	if d.step != oauthKeys || len(d.keys) != 1 {
		t.Fatalf("keys: %s", a.auth.Error)
	}
	a.selectAuthOption()
	if d.step != oauthReview || !strings.Contains(a.renderAuthDialog(), "team") {
		t.Fatal("review must identify organization")
	}
	cmd = a.selectAuthOption()
	if a.selectAuthOption() != nil {
		t.Fatal("duplicate submission")
	}
	a.handleOAuth(cmd().(oauthMsg))
	if a.auth.Open || a.providerName != "moark" {
		t.Fatalf("activation: %s", a.auth.Error)
	}
	data, err := os.ReadFile(config.GlobalSettingsPath())
	if err != nil || strings.Contains(string(data), "inference-key") || strings.Contains(string(data), "management-grant") || !strings.Contains(string(data), "extra") || !strings.Contains(string(data), "other") {
		t.Fatal("unsafe settings patch")
	}
	if a.settings.Providers["moark"].APIKey != "" {
		t.Fatal("browser login did not replace the manual key")
	}
	ref := a.settings.Providers["moark"].CredentialRef
	if b, err := auth.Describe(ref); err != nil || b.Namespace != "team" || !b.Organization || b.KeyID != 4 {
		t.Fatal("incorrect team binding")
	}
	if _, err := auth.Resolve("moark", reg.ClientID, personalRef); err == nil {
		t.Fatal("inactive reference usable")
	}
	if err := config.WritePrivateFileAtomic(config.ProjectSettingsPath(), []byte(`{"providers":{"moark":{"baseUrl":"https://example.invalid"}}}`)); err != nil {
		t.Fatal(err)
	}
	override, err := config.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := providerfactory.Create(override, "moark", ""); err == nil {
		t.Fatal("accepted project endpoint override")
	}
	t.Chdir(t.TempDir())
	a.openAuthDialog()
	a.initAuthForProvider("moark")
	a.pushAuthView(authViewProviderGroupList)
	a.startDisconnect()
	a.selectAuthOption()
	if a.auth.Open || a.settings.ResolveKey("moark") != "fallback" {
		t.Fatalf("disconnect: %s", a.auth.Error)
	}
	if _, err := os.Stat(filepath.Join(config.ConfigDir(), "credentials", ref+".json")); !os.IsNotExist(err) {
		t.Fatal("credential still present")
	}
}

func TestOAuthCancelIgnoresLateResult(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	a := &App{settings: config.DefaultSettings()}
	a.openAuthDialog()
	a.initAuthForProvider("moark")
	a.pushAuthView(authViewProviderGroupList)
	d := a.newOAuthDialog(oauthBrowser)
	if d == nil {
		t.Fatal(a.auth.Error)
	}
	a.backOAuth()
	a.handleOAuth(oauthMsg{dialog: d, ref: "stale"})
	if d.ctx.Err() == nil || a.auth.View != authViewProviderGroupList || a.auth.OAuth != nil || a.auth.Provider.CredentialRef != "" {
		t.Fatal("canceled result applied")
	}
}

package serve

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
)

func TestProviderOAuthRequest(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	rt := new(channelRuntime)
	handler := rt.handleProviderOAuth(nil)
	for _, tc := range []struct {
		method, media, body string
		want                int
	}{
		{"GET", "", "", 405},
		{"POST", "text/plain", `{"action":"begin","provider":"moark"}`, 415},
		{"POST", "application/json", `{"action":"status","provider":"moark","credentialRef":"bad"}`, 400},
		{"POST", "application/json", `{"action":"poll","provider":"moark","attempt":"expired"}`, 400},
		{"POST", "application/json", `{"action":"status","provider":"moark"}`, 200},
	} {
		r := httptest.NewRequest(tc.method, "/api/provider/oauth", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("got %d, want %d with no-store", w.Code, tc.want)
		}
	}
}

func TestProviderOAuthSettingsRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.Providers["moark"] = &config.ProviderConfig{CredentialRef: "test-reference"}
	if err := config.SaveGlobalSettings(settings); err != nil {
		t.Fatal(err)
	}
	handler := new(channelRuntime).handleSettings(nil)
	request := func(method, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(method, "/api/settings", strings.NewReader(body)))
		if w.Code != 200 || strings.Contains(w.Body.String(), "test-reference") {
			t.Fatalf("%s failed or exposed binding (%d)", method, w.Code)
		}
		return w.Body.String()
	}
	request("PUT", request("GET", ""))
	saved, err := config.LoadGlobalSettingsSparse()
	if err != nil || saved.Providers["moark"].CredentialRef != "test-reference" {
		t.Fatal("lost binding")
	}
	request("PUT", `{"providers":{"moark":{"apiKey":"manual"}}}`)
	saved, err = config.LoadGlobalSettingsSparse()
	if err != nil || saved.Providers["moark"].CredentialRef != "" || saved.Providers["moark"].APIKey != "manual" {
		t.Fatal("manual key did not replace binding")
	}
}

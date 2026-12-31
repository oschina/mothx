package provider

import (
	"net/url"
	"testing"

	"github.com/oschina/mothx/internal/config"
)

func TestMoarkOAuthRegistration(t *testing.T) {
	r, ok := ProviderOAuth("moark")
	if !ok || r.TokenURL != "https://moark.com/api/open/oauth/token" {
		t.Fatal("missing Moark public client registration")
	}
	// RFC 7636 Appendix B.
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	u, err := url.Parse(r.AuthorizationURL("test-state", verifier))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "moark.com" || u.Path != "/oauth/authorize" {
		t.Fatal("unexpected authorization endpoint")
	}
	want := url.Values{
		"response_type":         {"code"},
		"client_id":             {"d58c413a7a4541ca81516eff518dd990"},
		"redirect_uri":          {"http://127.0.0.1:17872/oauth/callback/moark"},
		"scope":                 {"user_info organizations api_key:read api_key:create"},
		"state":                 {"test-state"},
		"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
		"code_challenge_method": {"S256"},
	}
	if u.Query().Encode() != want.Encode() {
		t.Fatal("unexpected Moark authorization parameters")
	}
	for _, id := range []string{"openai", "gitee", "api.moark.com", "custom"} {
		if _, ok := ProviderOAuth(id); ok {
			t.Errorf("unexpected browser login for %s", id)
		}
	}
}

func TestMoarkOAuthLegacyVendor(t *testing.T) {
	pc := config.DefaultProviderConfig("moark")
	pc.Vendor = "gitee"
	pc.APIKey = "manual"
	if _, err := LoginRegistration("moark", pc); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*config.ProviderConfig)
	}{
		{"endpoint", func(p *config.ProviderConfig) { p.BaseURL = "https://ai.gitee.com/v1" }},
		{"protocol", func(p *config.ProviderConfig) { p.API = "openai-responses" }},
		{"proxy", func(p *config.ProviderConfig) { p.HTTPProxy = "http://127.0.0.1:8080" }},
		{"vendor", func(p *config.ProviderConfig) { p.Vendor = "custom" }},
		{"headers", func(p *config.ProviderConfig) { p.Headers = map[string]string{"Authorization": "custom"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := *pc
			tc.edit(&changed)
			if _, err := LoginRegistration("moark", &changed); err == nil {
				t.Fatal("accepted custom login configuration")
			}
		})
	}
}

package provider

import (
	"net/url"
	"testing"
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
	for _, id := range []string{"openai", "api.moark.com", "custom"} {
		if _, ok := ProviderOAuth(id); ok {
			t.Errorf("unexpected browser login for %s", id)
		}
	}
}

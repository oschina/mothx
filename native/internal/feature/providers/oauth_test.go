package providers

import "testing"

func TestOAuthCapabilityAndSelection(t *testing.T) {
	h := connectedRuntimeHost(t, oauthMethod)
	p := NewPanel()
	p.Catalog = &CatalogView{ProviderConfigs: []ConfigView{{ID: "moark"}, {ID: "other"}}}
	p.SelectDraft("moark", false)
	p.startOAuth(h, "disconnect")
	if p.oauth != nil {
		t.Fatal("missing capability")
	}
	h.Features["manageProviderOAuth"] = true
	p.Secret.APIKey = "unsaved"
	p.startOAuth(h, "disconnect")
	if p.oauth != nil || !p.StatusIsError {
		t.Fatal("ignored dirty draft")
	}
	p.Secret = SecretDraft{}
	p.startOAuth(h, "disconnect")
	if p.oauth == nil || p.oauth.view.Stage != "disconnect" {
		t.Fatal("missing confirmation")
	}
	p.SelectDraft("other", true)
	if p.oauth != nil {
		t.Fatal("stale confirmation")
	}
}

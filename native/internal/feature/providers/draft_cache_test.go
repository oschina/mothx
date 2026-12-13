package providers

import "testing"

func draftCacheCatalog() *CatalogView {
	return &CatalogView{
		ProviderConfigs: []ConfigView{
			{ID: "p1", Provider: ConfigShape{Vendor: "openai", BaseURL: "https://one", API: "openai-chat"}},
			{ID: "p2", Provider: ConfigShape{Vendor: "openai", BaseURL: "https://two", API: "openai-chat"}},
		},
	}
}

func TestSelectDraftPreservesUnsavedDraftAndSecret(t *testing.T) {
	panel := NewPanel()
	panel.Catalog = draftCacheCatalog()

	panel.SelectDraft("p1", true)
	panel.Draft.BaseURL = "https://one-edited"
	panel.Secret = SecretDraft{APIKey: "typed-secret"}

	panel.SelectDraft("p2", true)
	if panel.ActiveID != "p2" {
		t.Fatalf("active = %q", panel.ActiveID)
	}
	if panel.Secret.APIKey != "" {
		t.Fatal("a different provider must not inherit the typed secret")
	}

	panel.SelectDraft("p1", true)
	if panel.Draft == nil || panel.Draft.BaseURL != "https://one-edited" {
		t.Fatalf("unsaved draft was discarded: %+v", panel.Draft)
	}
	if panel.Secret.APIKey != "typed-secret" {
		t.Fatalf("typed API key was discarded: %+v", panel.Secret)
	}
}

func TestSelectDraftKeepsTheDraftOnARowReclick(t *testing.T) {
	panel := NewPanel()
	panel.Catalog = draftCacheCatalog()
	panel.SelectDraft("p1", true)
	panel.Draft.BaseURL = "https://one-edited"

	panel.SelectDraft("p1", true)

	if panel.Draft.BaseURL != "https://one-edited" {
		t.Fatalf("re-clicking the active row discarded the draft: %+v", panel.Draft)
	}
}

func TestStartNewDraftKeepsOneStagedDraft(t *testing.T) {
	panel := NewPanel()
	panel.Catalog = draftCacheCatalog()
	panel.SelectDraft("p1", true)
	panel.StartNewDraft()
	staged := panel.Draft

	panel.StartNewDraft()

	if panel.Draft != staged {
		t.Fatal("a second New Provider click replaced the staged draft")
	}
	if panel.Draft.ID == "p1" || panel.Draft.ID == "p2" {
		t.Fatalf("staged draft reused a catalog id: %q", panel.Draft.ID)
	}
}

func TestCachedStagedDraftGetsADistinctID(t *testing.T) {
	panel := NewPanel()
	panel.Catalog = draftCacheCatalog()
	panel.SelectDraft("p1", true)
	panel.StartNewDraft()
	stagedID := panel.Draft.ID
	panel.SelectDraft("p2", true)

	panel.StartNewDraft()
	if panel.Draft.ID == stagedID {
		t.Fatalf("a second staged draft reused the cached id %q", stagedID)
	}
}

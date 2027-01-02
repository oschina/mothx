package config

import (
	"encoding/json"
	"os"
	"testing"
)

func writeProviderCredentialTestDoc(t *testing.T, doc map[string]any) {
	t.Helper()
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFileAtomic(GlobalSettingsPath(), data); err != nil {
		t.Fatal(err)
	}
}

func readProviderCredentialTestDoc(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(GlobalSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestProviderCredentialEditPreservesConcurrentEdits(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	writeProviderCredentialTestDoc(t, map[string]any{
		"providers": map[string]any{
			"moark": map[string]any{
				"credentialRef": "old-ref",
				"baseUrl":       "https://api.moark.com/v1",
				"unknown":       123,
			},
			"other": map[string]any{"apiKey": "other-key"},
		},
		"otherTop": true,
	})

	edit, err := BeginProviderCredentialEdit("moark")
	if err != nil {
		t.Fatal(err)
	}
	concurrent := readProviderCredentialTestDoc(t)
	providers := concurrent["providers"].(map[string]any)
	providers["moark"].(map[string]any)["baseUrl"] = "https://concurrent.example/v1"
	providers["other"].(map[string]any)["apiKey"] = "changed"
	concurrent["defaultModel"] = "concurrent-model"
	writeProviderCredentialTestDoc(t, concurrent)

	undo, err := edit.Apply("new-ref", "oauth-model")
	if err != nil {
		t.Fatalf("Apply after concurrent unrelated edit: %v", err)
	}
	doc := readProviderCredentialTestDoc(t)
	providers = doc["providers"].(map[string]any)
	moark := providers["moark"].(map[string]any)
	if moark["credentialRef"] != "new-ref" || moark["apiKey"] != nil || moark["baseUrl"] != "https://concurrent.example/v1" || moark["unknown"] != float64(123) {
		t.Fatalf("moark after Apply = %#v", moark)
	}
	if providers["other"].(map[string]any)["apiKey"] != "changed" || doc["otherTop"] != true {
		t.Fatalf("unrelated concurrent edits lost: %#v", doc)
	}
	if doc["defaultProvider"] != "moark" || doc["defaultModel"] != "oauth-model" {
		t.Fatalf("defaults after Apply = %#v", doc)
	}

	doc["otherTop"] = false
	writeProviderCredentialTestDoc(t, doc)
	if err := undo(); err != nil {
		t.Fatalf("undo: %v", err)
	}
	doc = readProviderCredentialTestDoc(t)
	providers = doc["providers"].(map[string]any)
	moark = providers["moark"].(map[string]any)
	if moark["credentialRef"] != "old-ref" || moark["baseUrl"] != "https://concurrent.example/v1" || providers["other"].(map[string]any)["apiKey"] != "changed" {
		t.Fatalf("undo lost changes: %#v", doc)
	}
	if doc["otherTop"] != false || doc["defaultModel"] != "concurrent-model" || doc["defaultProvider"] != nil {
		t.Fatalf("undo clobbered concurrent defaults: %#v", doc)
	}
}

func TestProviderCredentialEditRejectsConcurrentAuthChange(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	writeProviderCredentialTestDoc(t, map[string]any{
		"providers": map[string]any{
			"moark": map[string]any{"credentialRef": "old-ref"},
		},
	})
	edit, err := BeginProviderCredentialEdit("moark")
	if err != nil {
		t.Fatal(err)
	}
	doc := readProviderCredentialTestDoc(t)
	doc["providers"].(map[string]any)["moark"].(map[string]any)["apiKey"] = "manual-concurrent"
	writeProviderCredentialTestDoc(t, doc)

	if _, err := edit.Apply("new-ref", ""); err == nil {
		t.Fatal("Apply accepted a concurrent credential replacement")
	}
	doc = readProviderCredentialTestDoc(t)
	moark := doc["providers"].(map[string]any)["moark"].(map[string]any)
	if moark["apiKey"] != "manual-concurrent" || moark["credentialRef"] != "old-ref" {
		t.Fatalf("rejected Apply modified credentials: %#v", moark)
	}
}

func TestProviderCredentialEditUndoRestoresAbsentProvider(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	writeProviderCredentialTestDoc(t, map[string]any{"otherTop": true})
	edit, err := BeginProviderCredentialEdit("moark")
	if err != nil {
		t.Fatal(err)
	}
	undo, err := edit.Apply("new-ref", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	doc := readProviderCredentialTestDoc(t)
	if _, ok := doc["providers"]; ok || doc["otherTop"] != true {
		t.Fatalf("undo did not restore absent provider section: %#v", doc)
	}
}

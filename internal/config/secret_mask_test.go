package config

import (
	"os"
	"testing"
)

func TestGlobalSettingsConditionalRollback(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	if err := SaveGlobalSettingsPatch(map[string]any{"defaultModel": "before"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(GlobalSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	restore, err := PatchGlobalSettingsIfUnchanged(before, map[string]any{"defaultModel": "after"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PatchGlobalSettingsIfUnchanged(before, nil); err == nil {
		t.Fatal("accepted stale snapshot")
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if err := SaveGlobalSettingsPatch(map[string]any{"defaultModel": "newer"}); err != nil {
		t.Fatal(err)
	}
	if err := restore(); err == nil {
		t.Fatal("rollback ignored concurrent write")
	}
	if saved, err := LoadGlobalSettingsOrDefault(); err != nil || saved.DefaultModel != "newer" {
		t.Fatal("lost concurrent update")
	}
}

func TestMaskSecretAndRestore(t *testing.T) {
	secret := "sk-super-secret-value"
	masked := MaskSecret(secret)
	if masked == secret || masked != "sk-***lue" {
		t.Fatalf("MaskSecret = %q", masked)
	}
	if got := RestoreMaskedSecret(masked, secret); got != secret {
		t.Fatalf("RestoreMaskedSecret(masked) = %q", got)
	}
	if got := RestoreMaskedSecret("sk-new-secret", secret); got != "sk-new-secret" {
		t.Fatalf("RestoreMaskedSecret(new) = %q", got)
	}
	if got := MaskSecret("${ENV_KEY}"); got != "${ENV_KEY}" {
		t.Fatalf("reference was masked: %q", got)
	}
}

func TestMaskedSettingsForAPIRoundTrip(t *testing.T) {
	existing := &Settings{}
	existing.Providers = map[string]*ProviderConfig{
		"deepseek": {
			APIKey: "sk-provider-secret",
			Headers: map[string]string{
				"Authorization": "Bearer header-secret",
				"X-Trace":       "visible",
			},
		},
	}
	existing.WebSearch.Token = "search-secret"
	existing.ImageGeneration.Token = "image-secret"
	existing.SkillHub.Markets = []SkillHubMarketSettings{{ID: "m1", APIToken: "market-secret"}}

	masked := MaskedSettingsForAPI(existing)
	if masked.Providers["deepseek"].APIKey != MaskSecret("sk-provider-secret") {
		t.Fatalf("provider key not masked: %#v", masked.Providers["deepseek"])
	}
	if masked.Providers["deepseek"].Headers["Authorization"] != MaskSecret("Bearer header-secret") {
		t.Fatalf("sensitive header not masked: %#v", masked.Providers["deepseek"].Headers)
	}
	if masked.Providers["deepseek"].Headers["X-Trace"] != "visible" {
		t.Fatalf("ordinary header masked: %#v", masked.Providers["deepseek"].Headers)
	}
	if masked.WebSearch.Token != MaskSecret("search-secret") || masked.ImageGeneration.Token != MaskSecret("image-secret") {
		t.Fatalf("standalone tokens not masked: %#v", masked)
	}
	if masked.SkillHub.Markets[0].APIToken != MaskSecret("market-secret") {
		t.Fatalf("market token not masked: %#v", masked.SkillHub.Markets)
	}

	MergeMaskedSettingsSecrets(existing, masked)
	if masked.Providers["deepseek"].APIKey != "sk-provider-secret" ||
		masked.Providers["deepseek"].Headers["Authorization"] != "Bearer header-secret" ||
		masked.WebSearch.Token != "search-secret" ||
		masked.ImageGeneration.Token != "image-secret" ||
		masked.SkillHub.Markets[0].APIToken != "market-secret" {
		t.Fatalf("masked round-trip did not preserve secrets: %#v", masked)
	}
}

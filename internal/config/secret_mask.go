package config

import (
	"strings"
)

// SecretMaskMarker is the marker used by management API projections to show
// that a secret is configured without returning its value.
const SecretMaskMarker = "***"

// MaskSecret returns a display-safe projection of a stored secret. Empty
// values stay empty and unresolved ${ENV}/!shell references are not secrets,
// so they are left readable for editing.
func MaskSecret(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || unresolvedKeyReference(trimmed) {
		return value
	}
	if len(trimmed) <= 6 {
		return SecretMaskMarker
	}
	return trimmed[:3] + SecretMaskMarker + trimmed[len(trimmed)-3:]
}

// RestoreMaskedSecret returns existing when incoming is the masked projection
// of existing, while any other incoming value (including empty) is taken as an
// explicit edit.
func RestoreMaskedSecret(incoming, existing string) string {
	if incoming == "" || existing == "" {
		return incoming
	}
	if incoming == MaskSecret(existing) {
		return existing
	}
	return incoming
}

func sensitiveHeaderName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for _, fragment := range []string{"authorization", "cookie", "token", "secret", "api-key", "apikey", "password", "credential"} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

func maskHeaderMap(headers map[string]string) map[string]string {
	if headers == nil {
		return nil
	}
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		if sensitiveHeaderName(name) {
			out[name] = MaskSecret(value)
		} else {
			out[name] = value
		}
	}
	return out
}

// MaskedSettingsForAPI returns a deep-enough copy of settings whose secret
// values are replaced by their masked projection. Management handlers return
// this projection and pass the incoming document through MergeMaskedSettings
// before saving so unchanged masked fields preserve the stored secret.
func MaskedSettingsForAPI(settings *Settings) *Settings {
	if settings == nil {
		return nil
	}
	out := *settings
	if settings.Providers != nil {
		out.Providers = make(map[string]*ProviderConfig, len(settings.Providers))
		for name, provider := range settings.Providers {
			if provider == nil {
				out.Providers[name] = nil
				continue
			}
			cp := *provider
			cp.APIKey = MaskSecret(cp.APIKey)
			cp.CredentialRef = ""
			cp.Headers = maskHeaderMap(cp.Headers)
			if cp.Responses.Metadata != nil {
				cp.Responses.Metadata = maskHeaderMap(cp.Responses.Metadata)
			}
			out.Providers[name] = &cp
		}
	}
	out.WebSearch = settings.WebSearch
	out.WebSearch.Token = MaskSecret(out.WebSearch.Token)
	out.ImageGeneration = settings.ImageGeneration
	out.ImageGeneration.Token = MaskSecret(out.ImageGeneration.Token)
	out.SkillHub = settings.SkillHub
	if settings.SkillHub.Markets != nil {
		out.SkillHub.Markets = append([]SkillHubMarketSettings(nil), settings.SkillHub.Markets...)
		for i := range out.SkillHub.Markets {
			out.SkillHub.Markets[i].APIToken = MaskSecret(out.SkillHub.Markets[i].APIToken)
		}
	}
	return &out
}

// MergeMaskedSettingsSecrets restores stored secrets onto incoming wherever the
// caller echoed their masked projection unchanged.
func MergeMaskedSettingsSecrets(existing, incoming *Settings) {
	if existing == nil || incoming == nil {
		return
	}
	for name, provider := range incoming.Providers {
		if provider == nil {
			continue
		}
		provider.CredentialRef = ""
		old := existing.Providers[name]
		if old == nil {
			continue
		}
		provider.APIKey = RestoreMaskedSecret(provider.APIKey, old.APIKey)
		if provider.APIKey == "" {
			provider.CredentialRef = old.CredentialRef
		}
		if len(provider.Headers) > 0 && len(old.Headers) > 0 {
			for key, value := range provider.Headers {
				if oldValue, ok := old.Headers[key]; ok && sensitiveHeaderName(key) {
					provider.Headers[key] = RestoreMaskedSecret(value, oldValue)
				}
			}
		}
		if len(provider.Responses.Metadata) > 0 && len(old.Responses.Metadata) > 0 {
			for key, value := range provider.Responses.Metadata {
				if oldValue, ok := old.Responses.Metadata[key]; ok && sensitiveHeaderName(key) {
					provider.Responses.Metadata[key] = RestoreMaskedSecret(value, oldValue)
				}
			}
		}
	}
	incoming.WebSearch.Token = RestoreMaskedSecret(incoming.WebSearch.Token, existing.WebSearch.Token)
	incoming.ImageGeneration.Token = RestoreMaskedSecret(incoming.ImageGeneration.Token, existing.ImageGeneration.Token)
	oldMarkets := make(map[string]SkillHubMarketSettings, len(existing.SkillHub.Markets))
	for _, market := range existing.SkillHub.Markets {
		oldMarkets[market.ID] = market
	}
	for i := range incoming.SkillHub.Markets {
		market := &incoming.SkillHub.Markets[i]
		if old, ok := oldMarkets[market.ID]; ok {
			market.APIToken = RestoreMaskedSecret(market.APIToken, old.APIToken)
		}
	}
}

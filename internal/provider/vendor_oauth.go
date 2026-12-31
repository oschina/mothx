package provider

import (
	"errors"
	"strings"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider/auth"
)

type OAuthRegistration = auth.OAuthRegistration

// ProviderOAuth looks up an explicit built-in provider ID. Domain matching is
// for protocol compatibility and cannot select a browser login destination.
func ProviderOAuth(providerID string) (OAuthRegistration, bool) {
	adapter, _ := GetVendorAdapter(providerID)
	client, ok := adapter.(interface{ OAuthRegistration() OAuthRegistration })
	if !ok {
		return OAuthRegistration{}, false
	}
	return client.OAuthRegistration(), true
}

// LoginRegistration validates the effective destination before any credential
// is read, including after project settings have been applied.
func LoginRegistration(id string, pc *config.ProviderConfig) (OAuthRegistration, error) {
	reg, ok := ProviderOAuth(id)
	preset := config.DefaultProviderConfig(id)
	if !ok || preset == nil || pc == nil || pc.API != preset.API ||
		strings.TrimSuffix(pc.BaseURL, "/") != preset.BaseURL || pc.HTTPProxy != "" {
		return OAuthRegistration{}, errors.New("browser login requires the official provider endpoint and protocol without a custom proxy")
	}
	// Earlier Moark presets saved the shared Gitee adapter name with the API key.
	legacyMoark := id == "moark" && pc.Vendor == "gitee"
	if pc.Vendor != "" && pc.Vendor != preset.Vendor && !legacyMoark {
		return OAuthRegistration{}, errors.New("browser login conflicts with a custom vendor")
	}
	for h := range pc.Headers {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "authorization", "proxy-authorization", "x-api-key", "api-key", "host":
			return OAuthRegistration{}, errors.New("browser login conflicts with custom authentication headers")
		}
	}
	return reg, nil
}

// ProbeLogin returns the saved binding only for a matching official draft.
// Clients may identify a provider, never a credential file.
func ProbeLogin(id string, draft *config.ProviderConfig) (string, error) {
	if id == "" || draft.APIKey != "" {
		return "", nil
	}
	if _, ok := ProviderOAuth(id); !ok {
		return "", nil
	}
	settings, err := config.LoadSettingsFor(".")
	if err != nil {
		return "", err
	}
	saved := config.ResolveProviderConfig(id, settings)
	if saved.CredentialRef == "" {
		return "", nil
	}
	if _, err := LoginRegistration(id, saved); err != nil {
		return "", err
	}
	if _, err := LoginRegistration(id, draft); err != nil {
		return "", err
	}
	return saved.CredentialRef, nil
}

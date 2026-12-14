package provider

import "github.com/oschina/mothx/internal/config"

// ApplyRequestDefaults copies provider-level request options from the resolved
// provider preset into providers that support them. Providers without the
// optional fields ignore them.
func ApplyRequestDefaults(p Provider, cfg *config.ProviderConfig) {
	if p == nil || cfg == nil {
		return
	}
	provider, ok := p.(RequestDefaultsProvider)
	if !ok {
		return
	}
	provider.SetRequestDefaults(RequestDefaults{
		StopSequences: append([]string(nil), cfg.StopSequences...),
		UserID:        cfg.UserID,
		SafetyCheck:   cfg.SafetyCheck,
	})
}

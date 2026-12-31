package config

import (
	"encoding/json"
	"errors"
	"os"
)

// ProviderCredentialEdit preserves unknown provider fields and detects settings
// changes made while the user is in the browser.
type ProviderCredentialEdit struct {
	before   []byte
	provider string
	previous string
	fields   map[string]json.RawMessage
}

func BeginProviderCredentialEdit(id string) (*ProviderCredentialEdit, error) {
	project, err := LoadProjectSettingsSparse()
	if err != nil {
		return nil, err
	}
	if pc := project.Providers[id]; pc != nil && (pc.fieldSet["apiKey"] || pc.fieldSet["credentialRef"]) {
		return nil, errors.New("project settings override this credential")
	}
	if _, err := ensureConfigExists(); err != nil {
		return nil, err
	}
	before, err := os.ReadFile(GlobalSettingsPath())
	if err != nil {
		return nil, err
	}
	var doc struct {
		Providers map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(before, &doc); err != nil {
		return nil, err
	}
	fields := doc.Providers[id]
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	var previous string
	if raw := fields["credentialRef"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &previous); err != nil {
			return nil, err
		}
	}
	return &ProviderCredentialEdit{before: before, provider: id, fields: fields, previous: previous}, nil
}

// Apply returns a fenced rollback for failed reload or provider construction.
func (e *ProviderCredentialEdit) Apply(ref, defaultModel string) (func() error, error) {
	delete(e.fields, "apiKey")
	delete(e.fields, "credentialRef")
	if ref != "" {
		e.fields["credentialRef"], _ = json.Marshal(ref)
	}
	patch := map[string]any{"providers": SettingsSectionPatch{e.provider: e.fields}}
	if defaultModel != "" {
		patch["defaultProvider"] = e.provider
		patch["defaultModel"] = defaultModel
	}
	return PatchGlobalSettingsIfUnchanged(e.before, patch)
}

func (e *ProviderCredentialEdit) PreviousReference() string { return e.previous }

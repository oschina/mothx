package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
)

// ProviderCredentialEdit preserves unknown provider fields and detects settings
// changes made while the user is in the browser.
type ProviderCredentialEdit struct {
	provider          string
	previous          string
	previousRefRaw    json.RawMessage
	previousAPIKeyRaw json.RawMessage
	providerExisted   bool
	providersExisted  bool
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
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(before, &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	providers, providersExisted, err := settingsProvidersDocument(doc)
	if err != nil {
		return nil, err
	}
	entry, providerExisted, err := providerEntryDocument(providers, id)
	if err != nil {
		return nil, err
	}
	var previous string
	if raw := entry["credentialRef"]; len(bytes.TrimSpace(raw)) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if err := json.Unmarshal(raw, &previous); err != nil {
			return nil, err
		}
	}
	return &ProviderCredentialEdit{
		provider:          id,
		previous:          previous,
		previousRefRaw:    cloneRawMessage(entry["credentialRef"]),
		previousAPIKeyRaw: cloneRawMessage(entry["apiKey"]),
		providerExisted:   providerExisted,
		providersExisted:  providersExisted,
	}, nil
}

// Apply returns a fenced rollback for failed reload or provider construction.
func (e *ProviderCredentialEdit) Apply(ref, defaultModel string) (func() error, error) {
	var appliedRef, appliedAPIKey json.RawMessage
	appliedDefaults := map[string]json.RawMessage{}
	previousDefaults := map[string]json.RawMessage{}
	err := withConfigFileLock(GlobalSettingsPath(), func() error {
		doc, err := readGlobalSettingsDocument()
		if err != nil {
			return err
		}
		providers, _, err := settingsProvidersDocument(doc)
		if err != nil {
			return err
		}
		entry, _, err := providerEntryDocument(providers, e.provider)
		if err != nil {
			return err
		}
		if !rawFieldEqual(entry["apiKey"], e.previousAPIKeyRaw) || !rawFieldEqual(entry["credentialRef"], e.previousRefRaw) {
			return errors.New("provider credentials changed concurrently")
		}
		delete(entry, "apiKey")
		delete(entry, "credentialRef")
		appliedAPIKey = nil
		if ref != "" {
			encoded, err := json.Marshal(ref)
			if err != nil {
				return err
			}
			entry["credentialRef"] = encoded
			appliedRef = cloneRawMessage(encoded)
		} else {
			appliedRef = nil
		}
		if err := setProviderEntryDocument(providers, e.provider, entry); err != nil {
			return err
		}
		if err := setSettingsProvidersDocument(doc, providers); err != nil {
			return err
		}
		if defaultModel != "" {
			previousDefaults["defaultProvider"] = cloneRawMessage(doc["defaultProvider"])
			previousDefaults["defaultModel"] = cloneRawMessage(doc["defaultModel"])
			providerRaw, err := json.Marshal(e.provider)
			if err != nil {
				return err
			}
			modelRaw, err := json.Marshal(defaultModel)
			if err != nil {
				return err
			}
			doc["defaultProvider"] = providerRaw
			doc["defaultModel"] = modelRaw
			appliedDefaults["defaultProvider"] = cloneRawMessage(providerRaw)
			appliedDefaults["defaultModel"] = cloneRawMessage(modelRaw)
		}
		return writeGlobalSettingsDocument(doc)
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		return withConfigFileLock(GlobalSettingsPath(), func() error {
			doc, err := readGlobalSettingsDocument()
			if err != nil {
				return err
			}
			providers, _, err := settingsProvidersDocument(doc)
			if err != nil {
				return err
			}
			entry, _, err := providerEntryDocument(providers, e.provider)
			if err != nil {
				return err
			}
			if !rawFieldEqual(entry["apiKey"], appliedAPIKey) || !rawFieldEqual(entry["credentialRef"], appliedRef) {
				return errors.New("provider credentials changed concurrently")
			}
			delete(entry, "apiKey")
			delete(entry, "credentialRef")
			if len(bytes.TrimSpace(e.previousAPIKeyRaw)) > 0 {
				entry["apiKey"] = cloneRawMessage(e.previousAPIKeyRaw)
			}
			if len(bytes.TrimSpace(e.previousRefRaw)) > 0 {
				entry["credentialRef"] = cloneRawMessage(e.previousRefRaw)
			}
			if !e.providerExisted && len(entry) == 0 {
				delete(providers, e.provider)
			} else if err := setProviderEntryDocument(providers, e.provider, entry); err != nil {
				return err
			}
			if len(providers) == 0 && !e.providersExisted {
				delete(doc, "providers")
			} else if err := setSettingsProvidersDocument(doc, providers); err != nil {
				return err
			}
			if len(appliedDefaults) > 0 &&
				rawFieldEqual(doc["defaultProvider"], appliedDefaults["defaultProvider"]) &&
				rawFieldEqual(doc["defaultModel"], appliedDefaults["defaultModel"]) {
				for _, key := range []string{"defaultProvider", "defaultModel"} {
					if previous := previousDefaults[key]; len(bytes.TrimSpace(previous)) > 0 {
						doc[key] = cloneRawMessage(previous)
					} else {
						delete(doc, key)
					}
				}
			}
			return writeGlobalSettingsDocument(doc)
		})
	}, nil
}

func (e *ProviderCredentialEdit) PreviousReference() string { return e.previous }

func readGlobalSettingsDocument() (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(GlobalSettingsPath())
	if err != nil {
		return nil, err
	}
	doc := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(data)) == 0 {
		return doc, nil
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	return doc, nil
}

func settingsProvidersDocument(doc map[string]json.RawMessage) (map[string]json.RawMessage, bool, error) {
	providers := map[string]json.RawMessage{}
	raw := doc["providers"]
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return providers, false, nil
	}
	if err := json.Unmarshal(raw, &providers); err != nil {
		return nil, true, err
	}
	if providers == nil {
		providers = map[string]json.RawMessage{}
	}
	return providers, true, nil
}

func providerEntryDocument(providers map[string]json.RawMessage, id string) (map[string]json.RawMessage, bool, error) {
	entry := map[string]json.RawMessage{}
	raw, ok := providers[id]
	if !ok || len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return entry, false, nil
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, true, err
	}
	if entry == nil {
		entry = map[string]json.RawMessage{}
	}
	return entry, true, nil
}

func setProviderEntryDocument(providers map[string]json.RawMessage, id string, entry map[string]json.RawMessage) error {
	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	providers[id] = encoded
	return nil
}

func setSettingsProvidersDocument(doc map[string]json.RawMessage, providers map[string]json.RawMessage) error {
	encoded, err := json.Marshal(providers)
	if err != nil {
		return err
	}
	doc["providers"] = encoded
	return nil
}

func writeGlobalSettingsDocument(doc map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeGlobalSettingsData(data)
}

func rawFieldEqual(a, b json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b))
}

package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/config"
)

// Binding identifies the exact account, space and key chosen during login.
type Binding struct {
	Provider, ClientID, Account, Namespace string
	AccountID, SpaceID, KeyID              int64
	Organization                           bool
	ExpiresAt                              int64
}

type credential struct {
	Binding
	Key string
}

func credentialPath(ref string) (string, error) {
	if len(ref) != 32 {
		return "", errors.New("invalid credential reference")
	}
	if _, err := hex.DecodeString(ref); err != nil {
		return "", errors.New("invalid credential reference")
	}
	return filepath.Join(config.ConfigDir(), "credentials", ref+".json"), nil
}

func (b Binding) Store(key string) (string, error) {
	if !validKey(key, b.ExpiresAt) {
		return "", errors.New("empty or expired API key")
	}
	var id [16]byte
	rand.Read(id[:])
	ref := hex.EncodeToString(id[:])
	path, err := credentialPath(ref)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(credential{b, key})
	if err != nil {
		return "", err
	}
	if err := config.WritePrivateFileAtomic(path, data); err != nil {
		return "", errors.New("could not store private credential")
	}
	return ref, nil
}

func validKey(key string, expires int64) bool {
	return key != "" && !strings.ContainsAny(key, " \r\n\t") && (expires == 0 || expires > time.Now().UnixMilli())
}

func readCredential(ref string) (credential, error) {
	path, err := credentialPath(ref)
	if err != nil {
		return credential{}, err
	}
	var c credential
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &c) != nil {
		return credential{}, errors.New("browser credential unavailable, sign in again")
	}
	return c, nil
}

func Describe(ref string) (Binding, error) {
	c, err := readCredential(ref)
	return c.Binding, err
}

// Resolve only accepts the active global reference. A project cannot select a
// different saved account or space by supplying a reference in its settings.
func Resolve(providerID, clientID, ref string) (string, error) {
	global, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		return "", err
	}
	pc := global.GetProviderConfig(providerID)
	if pc == nil || pc.CredentialRef != ref {
		return "", errors.New("browser credential is not active in global settings")
	}
	c, err := readCredential(ref)
	if err != nil {
		return "", err
	}
	if c.Provider != providerID || c.ClientID != clientID || !validKey(c.Key, c.ExpiresAt) {
		return "", errors.New("invalid or expired browser credential, sign in again")
	}
	return c.Key, nil
}

func Forget(ref string) error {
	path, err := credentialPath(ref)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

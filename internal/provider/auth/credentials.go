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

func readValidCredential(ref, providerID, clientID string) (credential, error) {
	c, err := readCredential(ref)
	if err != nil {
		return credential{}, err
	}
	if c.Provider != providerID || c.ClientID != clientID || !validKey(c.Key, c.ExpiresAt) {
		return credential{}, errors.New("invalid or expired browser credential, sign in again")
	}
	return c, nil
}

func Describe(ref string) (Binding, error) {
	c, err := readCredential(ref)
	return c.Binding, err
}

func DescribeValid(ref, providerID, clientID string) (Binding, error) {
	c, err := readValidCredential(ref, providerID, clientID)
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
	c, err := readValidCredential(ref, providerID, clientID)
	if err != nil {
		return "", err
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

// ForgetRemoved deletes credential files that are no longer referenced by the
// global provider settings after a successful settings update.
func ForgetRemoved(before, after *config.Settings) error {
	live := map[string]bool{}
	if after != nil {
		for _, pc := range after.Providers {
			if pc != nil && pc.CredentialRef != "" {
				live[pc.CredentialRef] = true
			}
		}
	}
	seen := map[string]bool{}
	var errs []error
	if before != nil {
		for _, pc := range before.Providers {
			if pc == nil || pc.CredentialRef == "" || live[pc.CredentialRef] || seen[pc.CredentialRef] {
				continue
			}
			seen[pc.CredentialRef] = true
			if err := Forget(pc.CredentialRef); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

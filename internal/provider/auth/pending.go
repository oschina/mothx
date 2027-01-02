package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/config"
)

// PendingCreation records a remote API-key creation whose outcome is not yet
// known. The record is written before the create request and removed only
// after a definite rejection or a successful local binding.
type PendingCreation struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Account      string `json:"account"`
	AccountID    int64  `json:"accountId"`
	Namespace    string `json:"namespace"`
	SpaceID      int64  `json:"spaceId"`
	Organization bool   `json:"organization,omitempty"`
	Name         string `json:"name"`
	CreatedAt    int64  `json:"createdAt"`
}

func pendingPath(id string) (string, error) {
	if len(id) != 32 {
		return "", errors.New("invalid pending credential reference")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", errors.New("invalid pending credential reference")
	}
	return filepath.Join(config.ConfigDir(), "credentials", "pending-"+id+".json"), nil
}

func StorePending(p PendingCreation) (string, error) {
	if strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Name) == "" {
		return "", errors.New("invalid pending credential record")
	}
	var id [16]byte
	rand.Read(id[:])
	p.ID = hex.EncodeToString(id[:])
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	path, err := pendingPath(p.ID)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if err := config.WritePrivateFileAtomic(path, data); err != nil {
		return "", errors.New("could not store pending credential")
	}
	return p.ID, nil
}

func ReadPending(id string) (PendingCreation, error) {
	path, err := pendingPath(id)
	if err != nil {
		return PendingCreation{}, err
	}
	var p PendingCreation
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &p) != nil || p.ID != id {
		return PendingCreation{}, errors.New("pending credential unavailable")
	}
	return p, nil
}

func ListPending() ([]PendingCreation, error) {
	dir := filepath.Join(config.ConfigDir(), "credentials")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var pending []PendingCreation
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "pending-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "pending-"), ".json")
		if _, err := pendingPath(id); err != nil {
			continue
		}
		p, err := ReadPending(id)
		if err != nil {
			continue
		}
		pending = append(pending, p)
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].CreatedAt != pending[j].CreatedAt {
			return pending[i].CreatedAt < pending[j].CreatedAt
		}
		return pending[i].ID < pending[j].ID
	})
	return pending, nil
}

func ForgetPending(id string) error {
	path, err := pendingPath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

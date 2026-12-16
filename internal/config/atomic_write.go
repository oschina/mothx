package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// configWriteMu serializes process-local read-modify-write updates of the
// config files. Cross-process coordination is still provided by atomic rename
// (never expose a partial file); callers that need cross-process serialization
// should use the owning service's file lock.
var configWriteMu sync.Mutex

func withConfigFileLock(path string, fn func() error) error {
	configWriteMu.Lock()
	defer configWriteMu.Unlock()
	release, err := acquireConfigFileLock(path)
	if err != nil {
		return fmt.Errorf("lock config file %s: %w", path, err)
	}
	defer release()
	return fn()
}

// WithFileLock runs fn while holding the process-local and cross-process lock
// for path, for callers that own a read-modify-write config transaction.
func WithFileLock(path string, fn func() error) error {
	return withConfigFileLock(path, fn)
}

// WritePrivateFileAtomic writes data with 0600 permissions through a unique
// temporary file in the same directory followed by an atomic rename.
func WritePrivateFileAtomic(path string, data []byte) error {
	if path == "" {
		return fmt.Errorf("config path is required")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set temporary config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	if runtime.GOOS != "windows" {
		if dirHandle, err := os.Open(dir); err == nil {
			_ = dirHandle.Sync()
			_ = dirHandle.Close()
		}
	}
	return nil
}

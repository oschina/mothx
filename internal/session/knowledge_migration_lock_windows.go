//go:build windows

package session

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

func acquireKnowledgeMigrationLock(sessionDir string) (func(), error) {
	if sessionDir == "" {
		return func() {}, nil
	}
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(sessionDir, ".knowledge-migration.lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	var overlapped windows.Overlapped
	for {
		err = windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &overlapped)
		if err == nil {
			break
		}
		if err != windows.ERROR_LOCK_VIOLATION {
			_ = file.Close()
			return nil, fmt.Errorf("lock %s: %w", lockPath, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return func() {
		_ = windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &overlapped)
		_ = file.Close()
	}, nil
}

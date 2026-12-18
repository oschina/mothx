//go:build linux || darwin || windows

package sandbox

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
)

var ownedTaskID = regexp.MustCompile("^mothx-run-[A-Z2-7]{26}$")

func (backend *runnerSandbox) taskOwner(id string) (string, string, error) {
	root := backend.engine.StateDir()
	dir := filepath.Join(root, "tasks", id)
	for _, path := range []string{filepath.Dir(dir), dir} {
		info, err := os.Lstat(path)
		if err != nil {
			return "", "", err
		}
		if !info.IsDir() {
			return "", "", fmt.Errorf("invalid runner directory %q", path)
		}
	}
	state := filepath.Join(dir, "task.json")
	info, err := os.Lstat(state)
	if err != nil || !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("invalid runner task state for %s", id)
	}
	info, err = os.Lstat(dir)
	if err != nil {
		return "", "", err
	}
	identity, err := fileIdentity(dir, info)
	return filepath.Join(root, id+".owner"), id + ":" + identity, err
}

func (backend *runnerSandbox) newRunTask(policy runner.Policy) (*runner.Task, func() error, error) {
	id := "mothx-run-" + rand.Text()
	task, err := backend.engine.Task(id, policy)
	if err != nil {
		return nil, nil, err
	}
	path, token, err := backend.taskOwner(id)
	if err != nil {
		return nil, nil, errors.Join(err, task.Close(true))
	}
	owner, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, errors.Join(err, task.Close(true))
	}
	closeTask := func() error {
		if err := task.Close(true); err != nil {
			return errors.Join(err, owner.Close())
		}
		return errors.Join(owner.Close(), os.Remove(path))
	}
	locked, err := tryCacheLock(owner)
	if err == nil && !locked {
		err = fmt.Errorf("cannot claim runner task %s", id)
	}
	if err == nil {
		_, err = owner.WriteString(token)
	}
	if err != nil {
		return nil, nil, errors.Join(err, closeTask())
	}
	return task, closeTask, nil
}

func (backend *runnerSandbox) inspectCache(clean bool) (CacheReport, error) {
	if err := backend.AvailabilityError(); err != nil && backend.cacheTasks == nil {
		return CacheReport{}, err
	}
	report := CacheReport{Tasks: len(backend.cacheTasks), Bytes: backend.cacheBytes}
	if !clean {
		return report, nil
	}
	cutoff := time.Now().Add(-time.Hour)
	for _, id := range backend.cacheTasks {
		if !ownedTaskID.MatchString(id) {
			continue
		}
		removed, err := backend.removeAbandonedTask(id, cutoff)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return report, err
		}
		if removed {
			report.Removed++
		}
	}
	return report, nil
}

func (backend *runnerSandbox) removeAbandonedTask(id string, cutoff time.Time) (bool, error) {
	path := filepath.Join(backend.engine.StateDir(), id+".owner")
	marker, err := os.Lstat(path)
	if err != nil || !marker.Mode().IsRegular() || marker.ModTime().After(cutoff) || marker.Size() == 0 {
		return false, err
	}
	owner, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	defer owner.Close()
	if locked, err := tryCacheLock(owner); err != nil || !locked {
		return false, err
	}
	info, err := owner.Stat()
	if err != nil || !os.SameFile(marker, info) || info.ModTime().After(cutoff) {
		return false, err
	}
	_, token, err := backend.taskOwner(id)
	if err != nil {
		return false, err
	}
	data, err := io.ReadAll(io.LimitReader(owner, int64(len(token)+1)))
	if err != nil || string(data) != token {
		return false, err
	}
	if err := backend.engine.DeleteTask(id); err != nil {
		return false, err
	}
	if err := owner.Close(); err != nil {
		return true, err
	}
	return true, os.Remove(path)
}

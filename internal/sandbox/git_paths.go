package sandbox

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func gitPointer(path, prefix string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return "", fmt.Errorf("invalid Git metadata file %q", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	value, ok := strings.CutPrefix(strings.TrimSpace(string(data)), prefix)
	value = strings.TrimSpace(value)
	if err != nil || len(data) > 8192 || !ok || value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", fmt.Errorf("invalid Git pointer %q", path)
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(filepath.Dir(path), value)
	}
	return filepath.EvalSymlinks(value)
}

func gitWritePaths(projectDir string) ([]string, error) {
	entry := filepath.Join(projectDir, ".git")
	info, err := os.Lstat(entry)
	if os.IsNotExist(err) || err == nil && info.IsDir() {
		return []string{entry}, nil
	}
	dir, err := gitPointer(entry, "gitdir:")
	if err != nil {
		return nil, err
	}
	common, err := gitPointer(filepath.Join(dir, "commondir"), "")
	if err != nil || filepath.Base(common) != ".git" || filepath.Dir(dir) != filepath.Join(common, "worktrees") {
		return nil, fmt.Errorf("cannot verify Git common directory for %q", entry)
	}
	backlink, err := gitPointer(filepath.Join(dir, "gitdir"), "")
	if err != nil || backlink != entry {
		return nil, fmt.Errorf("Git worktree registration does not match %q", entry)
	}
	paths := []string{dir}
	// A linked worktree's shared config and packed-refs can live outside the
	// workspace (and may be hidden by a /tmp scratch bind), so include them with
	// the shared object/ref/log metadata needed for commit to resolve identity
	// and refs while the one-shot Git grant is active.
	for _, name := range []string{"config", "packed-refs"} {
		path := filepath.Join(common, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid Git shared file %q", path)
		}
		paths = append(paths, path)
	}
	for _, name := range []string{"objects", "refs", "logs"} {
		path := filepath.Join(common, name)
		info, err := os.Lstat(path)
		if name == "logs" && os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("invalid Git shared directory %q", path)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

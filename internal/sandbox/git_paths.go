package sandbox

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const gitDirPrefix = "gitdir: "

type gitMetadata struct {
	path   string
	info   os.FileInfo
	digest [sha256.Size]byte
}

type gitPointer struct {
	gitMetadata
	target string
}

func readGitPointer(path, prefix string) (gitPointer, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return gitPointer{}, fmt.Errorf("invalid Git metadata file %q", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return gitPointer{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return gitPointer{}, fmt.Errorf("Git metadata file changed while opening %q", path)
	}
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	line := string(data)
	if before, found := strings.CutSuffix(line, "\n"); found {
		line = strings.TrimSuffix(before, "\r")
	}
	value, ok := strings.CutPrefix(line, prefix)
	if err != nil || len(data) > 8192 || !ok || value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00") {
		return gitPointer{}, fmt.Errorf("invalid Git pointer %q", path)
	}
	if !filepath.IsAbs(value) {
		value = filepath.Dir(path) + string(filepath.Separator) + value
	}
	target, err := filepath.EvalSymlinks(value)
	if err != nil || target != filepath.Clean(value) {
		return gitPointer{}, fmt.Errorf("cannot verify Git pointer target for %q", path)
	}
	metadata := gitMetadata{path: path, info: opened, digest: sha256.Sum256(data)}
	return gitPointer{gitMetadata: metadata, target: target}, nil
}

func checkGitCommonDir(dir string) error {
	for _, name := range []string{"commondir", "gitdir", "reftable"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return fmt.Errorf("cannot verify standalone Git directory %q: unsupported %s entry", dir, name)
		}
	}
	return nil
}

type gitAccessPaths struct {
	common   string
	writable []string
	readOnly []string
	masks    []string
	bindings []gitMetadata
	guarded  []gitMetadata
}

func (grant *gitAccessPaths) bind(path string, info os.FileInfo) {
	grant.bindings = append(grant.bindings, gitMetadata{path: path, info: info})
}

func (grant *gitAccessPaths) bindEntry(path string, kind os.FileMode, required bool, paths *[]string) error {
	info, err := os.Lstat(path)
	if !required && os.IsNotExist(err) {
		return nil
	}
	if err != nil || info.Mode().Type() != kind {
		return fmt.Errorf("cannot verify Git metadata %q", path)
	}
	grant.bind(path, info)
	if paths != nil {
		*paths = append(*paths, path)
	}
	return nil
}

func (grant *gitAccessPaths) bindCommon(dir string, linked bool) error {
	if err := checkGitCommonDir(dir); err != nil {
		return err
	}
	grant.common = dir
	var writable *[]string
	if linked {
		writable = &grant.writable
	}
	for _, name := range []string{"objects", "refs", "logs"} {
		if err := grant.bindEntry(filepath.Join(dir, name), os.ModeDir, name != "logs", writable); err != nil {
			return err
		}
	}
	for _, name := range []string{"objects/pack", "refs/heads", "refs/tags", "logs/refs"} {
		if err := grant.bindEntry(filepath.Join(dir, name), os.ModeDir, false, nil); err != nil {
			return err
		}
	}
	info := filepath.Join(dir, "objects", "info")
	if err := grant.bindEntry(info, os.ModeDir, false, &grant.readOnly); err != nil {
		return err
	}
	for _, name := range []string{"alternates", "http-alternates"} {
		if _, err := os.Lstat(filepath.Join(info, name)); !os.IsNotExist(err) {
			return fmt.Errorf("cannot authorize Git writes with alternate object stores in %q", dir)
		}
	}
	for _, name := range []string{"config", "packed-refs"} {
		if err := grant.bindEntry(filepath.Join(dir, name), 0, false, &grant.readOnly); err != nil {
			return err
		}
	}
	return grant.bindEntry(filepath.Join(dir, "hooks"), os.ModeDir, false, &grant.readOnly)
}

func gitWritePaths(projectDir string, external bool) (*gitAccessPaths, error) {
	root, err := os.Lstat(projectDir)
	if err != nil || !root.IsDir() {
		return nil, fmt.Errorf("invalid Git workspace root %q", projectDir)
	}
	entry := filepath.Join(projectDir, ".git")
	grant := &gitAccessPaths{}
	grant.bind(projectDir, root)
	info, err := os.Lstat(entry)
	if external && (err != nil || !info.IsDir()) {
		return nil, fmt.Errorf("external Git access requires a repository root with its own .git directory")
	}
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("Git metadata writes require an existing repository root: no .git in %q", projectDir)
	}
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		grant.bind(entry, info)
		grant.writable = []string{entry}
		if err := grant.bindCommon(entry, false); err != nil {
			return nil, err
		}
	} else if err := grant.linkedWorktree(entry); err != nil {
		return nil, err
	}
	metadata := grant.writable[0]
	for _, name := range []string{"modules", "worktrees"} {
		if err := grant.bindEntry(filepath.Join(metadata, name), os.ModeDir, false, &grant.masks); err != nil {
			return nil, err
		}
	}
	if metadata != grant.common {
		if err := grant.bindEntry(filepath.Join(metadata, "hooks"), os.ModeDir, false, &grant.readOnly); err != nil {
			return nil, err
		}
	}
	if err := grant.bindEntry(filepath.Join(metadata, "config.worktree"), 0, false, &grant.readOnly); err != nil {
		return nil, err
	}
	grant.guarded = grant.bindings[:len(grant.bindings):len(grant.bindings)]
	if err := grant.bindEntry(filepath.Join(metadata, "HEAD"), 0, true, nil); err != nil {
		return nil, err
	}
	return grant, nil
}

func (grant *gitAccessPaths) linkedWorktree(entry string) error {
	forward, err := readGitPointer(entry, gitDirPrefix)
	if err != nil {
		return err
	}
	dir := forward.target
	shared, err := readGitPointer(filepath.Join(dir, "commondir"), "")
	if err != nil || filepath.Base(shared.target) != ".git" || filepath.Dir(dir) != filepath.Join(shared.target, "worktrees") {
		return fmt.Errorf("cannot verify Git common directory for %q", entry)
	}
	common := shared.target
	backlink, err := readGitPointer(filepath.Join(dir, "gitdir"), "")
	if err != nil || backlink.target != entry {
		return fmt.Errorf("Git worktree registration does not match %q", entry)
	}
	grant.bindings = append(grant.bindings, forward.gitMetadata, shared.gitMetadata, backlink.gitMetadata)
	grant.readOnly = append(grant.readOnly, shared.path, backlink.path)
	for _, path := range []string{common, filepath.Dir(dir), dir} {
		if err := grant.bindEntry(path, os.ModeDir, true, nil); err != nil {
			return err
		}
	}
	grant.writable = []string{dir}
	return grant.bindCommon(common, true)
}

func (grant *gitAccessPaths) collectNestedGitMasks(ctx context.Context, root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !strings.EqualFold(entry.Name(), ".git") {
			return nil
		}
		if path != filepath.Join(root, ".git") {
			if err := grant.maskNestedGit(root, path, entry); err != nil {
				return err
			}
		}
		if entry.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
}

func (grant *gitAccessPaths) maskNestedGit(root, path string, entry fs.DirEntry) error {
	grant.masks = append(grant.masks, path)
	if entry.IsDir() {
		info, err := entry.Info()
		if err != nil || !info.IsDir() {
			return fmt.Errorf("cannot verify nested Git directory %q", path)
		}
		if err := checkGitCommonDir(path); err != nil {
			return err
		}
		grant.bind(path, info)
		return nil
	}
	pointer, err := readGitPointer(path, gitDirPrefix)
	if err != nil {
		return err
	}
	dir := pointer.target
	if pathContains(root, dir) && !pathContains(filepath.Join(root, ".git", "modules"), dir) && !pathContains(filepath.Join(root, ".git", "worktrees"), dir) {
		return fmt.Errorf("unsupported nested Git metadata in %q", dir)
	}
	grant.bindings = append(grant.bindings, pointer.gitMetadata)
	return nil
}

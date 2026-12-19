package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/oschina/mothx/internal/platform"
)

type filePolicy struct {
	level      Level
	projectDir string
	configDir  string
	options    Options
	err        error
}

func newFilePolicy(projectDir string, level Level, opts Options) filePolicy {
	root, err := canonicalSandboxPath(projectDir)
	configDir, configErr := canonicalSandboxPath(platform.ConfigDir())
	if err == nil {
		err = configErr
	}
	return filePolicy{level: level, projectDir: root, configDir: configDir, options: opts, err: err}
}

func (policy filePolicy) Level() Level      { return policy.level }
func (policy filePolicy) IsAvailable() bool { return false }
func (policy filePolicy) Name() string      { return "unavailable" }

func (policy filePolicy) CheckFileAccess(path string, write bool) error {
	if policy.err != nil {
		return policy.err
	}
	if pathContains(policy.configDir, path) && !(pathContains(filepath.Join(policy.configDir, "worktrees"), policy.projectDir) && pathContains(policy.projectDir, path)) {
		return fmt.Errorf("sandbox protects MothX configuration")
	}
	for _, denied := range policy.options.DeniedPaths {
		if pathContains(denied, path) {
			return fmt.Errorf("sandbox denies access to %q", path)
		}
	}
	if write {
		if policy.level == LevelStrict || IsGitDeniedPath(path) {
			return fmt.Errorf("sandbox protects %q from direct writes", path)
		}
		rel, _ := filepath.Rel(policy.projectDir, path)
		for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
			switch strings.ToLower(part) {
			case ".mothx", ".mcp.json", ".codex", ".agents", ".claude":
				return fmt.Errorf("sandbox protects project configuration %q", path)
			}
		}
	}
	return nil
}

func (policy filePolicy) CheckExternalAccess(path string, write, directory bool) error {
	if policy.level != LevelStandard || !filepath.IsAbs(path) || filepath.Dir(path) == path {
		return fmt.Errorf("external access requires a specific path and a standard sandbox")
	}
	if runtime.GOOS == "windows" && (len(filepath.VolumeName(path)) != 2 || strings.Contains(path[2:], ":")) {
		return fmt.Errorf("external access requires a local drive path")
	}
	if pathContains(path, os.TempDir()) || strings.ContainsAny(path, "\r\n\x00") {
		return fmt.Errorf("invalid external target")
	}
	if err := policy.CheckFileAccess(path, write); err != nil {
		return err
	}
	if pathContains(path, policy.projectDir) || pathsOverlap(policy.configDir, path) {
		return fmt.Errorf("external path overlaps the project or MothX configuration")
	}
	for _, denied := range policy.options.DeniedPaths {
		if pathsOverlap(denied, path) {
			return fmt.Errorf("external path overlaps a denied path")
		}
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		switch strings.ToLower(part) {
		case ".git", ".mothx", ".mcp.json", ".codex", ".agents", ".claude", ".ssh", ".gnupg", ".aws", ".kube", ".config", ".env", ".netrc":
			return fmt.Errorf("external path contains protected configuration")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && pathContains(path, home) {
		return fmt.Errorf("cannot grant the home directory or its parents")
	}
	system := []string{"/etc", "/dev", "/proc", "/sys", "/boot", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/System", "/Library", "/run"}
	if runtime.GOOS == "windows" {
		system = append(platform.SandboxPaths(), os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramData"))
	}
	for _, root := range system {
		if root != "" && pathContains(root, path) {
			return fmt.Errorf("cannot grant a system path")
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		if write && !directory && os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
		return fmt.Errorf("external path has the wrong file type")
	}
	if directory && write && runtime.GOOS != "windows" {
		for _, name := range []string{"docker.sock", "podman.sock"} {
			endpoint, err := os.Stat(filepath.Join(path, name))
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("cannot verify service socket %s: %w", name, err)
			}
			if err == nil && endpoint.Mode()&os.ModeSocket != 0 {
				return fmt.Errorf("external directory grants cannot authorize a service socket (%s)", name)
			}
		}
	}
	return nil
}

// NormalizeOptions resolves sandbox path rules against projectDir and rejects
// ambiguous allow/deny overlaps before a backend constructs any mounts.
func NormalizeOptions(projectDir string, opts Options) (Options, error) {
	base, err := canonicalSandboxPath(projectDir)
	if err != nil {
		return Options{}, fmt.Errorf("normalize project directory: %w", err)
	}
	if base == "" {
		return Options{}, fmt.Errorf("sandbox project directory is required")
	}

	var normalize func([]string, string) ([]string, error)
	normalize = func(paths []string, field string) ([]string, error) {
		out := make([]string, 0, len(paths))
		seen := make(map[string]struct{}, len(paths))
		for _, path := range paths {
			if !filepath.IsAbs(path) {
				path = filepath.Join(base, path)
			}
			canonical, err := canonicalSandboxPath(path)
			if err != nil {
				return nil, fmt.Errorf("normalize sandbox.%s path %q: %w", field, path, err)
			}
			if _, ok := seen[canonical]; !ok {
				seen[canonical] = struct{}{}
				out = append(out, canonical)
			}
		}
		return out, nil
	}

	if opts.AllowedRead, err = normalize(opts.AllowedRead, "allowedRead"); err != nil {
		return Options{}, err
	}
	if opts.AllowedWrite, err = normalize(opts.AllowedWrite, "allowedWrite"); err != nil {
		return Options{}, err
	}
	if opts.DeniedPaths, err = normalize(opts.DeniedPaths, "deniedPaths"); err != nil {
		return Options{}, err
	}
	if opts.TmpSize, err = normalizeTmpSize(opts.TmpSize); err != nil {
		return Options{}, err
	}
	if runtime.GOOS == "linux" {
		filtered := opts.DeniedPaths[:0]
		for _, deny := range opts.DeniedPaths {
			if deny == "/home" && pathContains(deny, base) {
				continue
			}
			filtered = append(filtered, deny)
		}
		opts.DeniedPaths = filtered
	}
	for _, deny := range opts.DeniedPaths {
		if pathContains(deny, base) {
			return Options{}, fmt.Errorf("sandbox denied path %q contains project directory %q", deny, base)
		}
		for _, allow := range append(append([]string{}, opts.AllowedRead...), opts.AllowedWrite...) {
			if pathsOverlap(deny, allow) {
				return Options{}, fmt.Errorf("sandbox denied path %q overlaps allowed path %q", deny, allow)
			}
		}
	}
	return opts, nil
}

func normalizeTmpSize(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "100000000", nil
	}
	bytes, err := parseTmpSize(value)
	if err != nil || bytes == 0 {
		if err == nil {
			err = fmt.Errorf("size must be greater than zero")
		}
		return "", fmt.Errorf("invalid sandbox tmpSize %q: %w", value, err)
	}
	return strconv.FormatUint(bytes, 10), nil
}

func parseTmpSize(value string) (uint64, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	multiplier := uint64(1)
	for suffix, factor := range map[string]uint64{"k": 1024, "kb": 1024, "m": 1024 * 1024, "mb": 1024 * 1024, "g": 1024 * 1024 * 1024, "gb": 1024 * 1024 * 1024} {
		if strings.HasSuffix(value, suffix) {
			value = strings.TrimSpace(strings.TrimSuffix(value, suffix))
			multiplier = factor
			break
		}
	}
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, err
	}
	if n > ^uint64(0)/multiplier {
		return 0, fmt.Errorf("size overflows bytes")
	}
	return n * multiplier, nil
}
func canonicalSandboxPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	// Canonicalize the longest existing parent, then append the missing suffix.
	var suffix []string
	parent := path
	for {
		if _, err := os.Lstat(parent); err == nil {
			resolved, err := filepath.EvalSymlinks(parent)
			if err != nil {
				return "", err
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		next := filepath.Dir(parent)
		if next == parent {
			return "", fmt.Errorf("no existing parent")
		}
		suffix = append(suffix, filepath.Base(parent))
		parent = next
	}
}

func pathContains(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(rel)
}

func pathsOverlap(a, b string) bool {
	return pathContains(a, b) || pathContains(b, a)
}

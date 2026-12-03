package desktop

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// gitCommand caches the resolved git executable for the process lifetime: the
// install location never changes while we run.
var (
	gitCommandOnce sync.Once
	gitCommandPath string
)

// gitCommand resolves the git executable the projection spawns: PATH first
// (PATHEXT-aware on Windows), then the well-known install locations of Git
// for Windows, Homebrew/MacPorts, and common Linux packages, so the dock
// keeps reading the worktree when Native launches with a stripped PATH (a
// Finder-launched macOS app never sees Homebrew). Native is its own Go module
// and cannot import the Runtime's internal/platform resolver, so this lookup
// lives beside its only caller. When nothing resolves it returns "git" so the
// spawn error stays the familiar one.
func gitCommand() string {
	gitCommandOnce.Do(func() {
		gitCommandPath = findGitCommand(runtime.GOOS, exec.LookPath, gitExecutableExists)
	})
	return gitCommandPath
}

// findGitCommand resolves git with injected discovery primitives so the
// per-platform behavior is unit-testable on any host. It mirrors the
// Runtime's internal/platform resolver.
func findGitCommand(goos string, lookPath func(string) (string, error), exists func(string) bool) string {
	if path, err := lookPath("git"); err == nil && strings.TrimSpace(path) != "" {
		return path
	}
	for _, candidate := range gitFallbackPaths(goos) {
		if exists(candidate) {
			return candidate
		}
	}
	return "git"
}

// gitFallbackPaths lists the standard git install locations per platform,
// most preferred first. Windows entries expand the well-known environment
// roots so Program Files may live on any drive.
func gitFallbackPaths(goos string) []string {
	switch goos {
	case "windows":
		roots := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")}
		if local := os.Getenv("LOCALAPPDATA"); strings.TrimSpace(local) != "" {
			roots = append(roots, filepath.Join(local, "Programs"))
		}
		var out []string
		for _, root := range roots {
			if strings.TrimSpace(root) == "" {
				continue
			}
			out = append(out,
				filepath.Join(root, "Git", "cmd", "git.exe"),
				filepath.Join(root, "Git", "bin", "git.exe"),
			)
		}
		return out
	case "darwin":
		return []string{
			"/usr/bin/git",          // the Xcode command line tools shim
			"/opt/homebrew/bin/git", // Homebrew on Apple silicon
			"/usr/local/bin/git",    // Homebrew on Intel, manual installs
			"/opt/local/bin/git",    // MacPorts
		}
	default: // linux, BSD, and friends
		return []string{
			"/usr/bin/git",
			"/usr/local/bin/git",
			"/snap/bin/git",
		}
	}
}

// gitExecutableExists reports whether path is a spawnable git binary. Like
// repoExecutableCandidate, it knows Windows stat carries no Unix execute
// bits, so existence is the check there.
func gitExecutableExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

// gitStatusTimeout bounds a single working-tree read so a huge repository or a
// stuck git process cannot block the monitor refresh indefinitely.
const gitStatusTimeout = 5 * time.Second

// gitWorkdirChanges reads the current working-tree changes directly from
// `git status`. It returns notRepo=true when cwd is not inside a Git worktree;
// that case is informational rather than an error.
func gitWorkdirChanges(ctx context.Context, cwd string) (changes []taskMonitorChangedFile, notRepo bool, err error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return nil, false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitStatusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitCommand(), "--no-optional-locks", "-C", cwd,
		"status", "--porcelain=v1", "-z", "--untracked-files=all")
	// Force English diagnostics so the not-a-repository sentinel stays
	// detectable regardless of the user's locale.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	if runErr != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if strings.Contains(detail, "not a git repository") {
			return nil, true, nil
		}
		if detail == "" {
			detail = runErr.Error()
		}
		return nil, false, errors.New(detail)
	}
	return parseGitStatusPorcelainZ(out), false, nil
}

// parseGitStatusPorcelainZ converts `git status --porcelain=v1 -z` output into
// monitor rows. Each record is "XY<space><path>\0"; rename/copy records carry a
// second NUL-terminated original-path field, which is consumed but not shown.
func parseGitStatusPorcelainZ(out []byte) []taskMonitorChangedFile {
	changes := make([]taskMonitorChangedFile, 0, 16)
	data := out
	for len(data) >= 4 {
		status := string(data[:2])
		if data[2] != ' ' {
			break
		}
		rest := data[3:]
		nul := bytes.IndexByte(rest, 0)
		if nul < 0 {
			break
		}
		path := string(rest[:nul])
		data = rest[nul+1:]
		if renameOrCopy := status[0] == 'R' || status[1] == 'R' || status[0] == 'C' || status[1] == 'C'; renameOrCopy {
			if len(data) == 0 {
				break
			}
			origNul := bytes.IndexByte(data, 0)
			if origNul < 0 {
				break
			}
			data = data[origNul+1:]
		}
		if path == "" {
			continue
		}
		changes = append(changes, taskMonitorChangedFile{
			Path:   filepath.ToSlash(path),
			Change: gitChangeKind(status),
		})
	}
	return changes
}

// gitChangeKind maps a two-letter porcelain status to the monitor's change
// vocabulary. Untracked files are projected as added, matching the old UI.
func gitChangeKind(status string) string {
	if len(status) < 2 {
		return "modified"
	}
	switch {
	case status == "??":
		return "added"
	case strings.Contains(status, "U") || status == "AA" || status == "DD":
		return "conflict"
	case status[0] == 'R' || status[1] == 'R':
		return "renamed"
	case status[0] == 'D' || status[1] == 'D':
		return "deleted"
	case status[0] == 'A' || status[1] == 'A':
		return "added"
	default:
		return "modified"
	}
}

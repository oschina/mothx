package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// gitCommand caches the resolved git executable for the process lifetime: the
// install location never changes while we run, and callers spawn git from
// several packages per request.
var (
	gitCommandOnce sync.Once
	gitCommandPath string
)

// GitCommand resolves the git executable to spawn. Lookup goes through PATH
// first (PATHEXT-aware on Windows), then through the well-known install
// locations of Git for Windows, Homebrew/MacPorts, and common Linux packages,
// so git keeps working when a desktop app is launched with a stripped PATH.
// When nothing resolves it returns "git" so callers surface the familiar spawn
// error instead of inventing a new one.
func GitCommand() string {
	gitCommandOnce.Do(func() {
		exists := isExecutableAbsolutePath
		if runtime.GOOS == "windows" {
			// Windows file modes carry no execute bit; CreateProcess only
			// needs the executable file to exist.
			exists = isRegularFile
		}
		gitCommandPath = findGitCommand(runtime.GOOS, exec.LookPath, exists)
	})
	return gitCommandPath
}

// findGitCommand resolves git with injected discovery primitives so the
// per-platform behavior is unit-testable on any host.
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

// isRegularFile reports whether path exists as a regular file. It backs the
// Windows executable check, where file modes carry no execute bit.
func isRegularFile(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

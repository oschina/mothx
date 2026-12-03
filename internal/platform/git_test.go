package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindGitCommandPrefersLookPath(t *testing.T) {
	got := findGitCommand("linux",
		func(name string) (string, error) { return "/custom/bin/git", nil },
		func(string) bool { t.Fatal("fallback probe must not run when PATH resolves"); return false },
	)
	if got != "/custom/bin/git" {
		t.Fatalf("resolved = %q, want the PATH hit", got)
	}
}

func TestFindGitCommandFallsBackToWellKnownLocations(t *testing.T) {
	// macOS: the Homebrew install is found when a GUI launch has no Homebrew
	// PATH entry.
	got := findGitCommand("darwin",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(path string) bool { return path == "/opt/homebrew/bin/git" },
	)
	if got != "/opt/homebrew/bin/git" {
		t.Fatalf("darwin fallback = %q", got)
	}

	// Linux: the packaged install wins over later candidates.
	got = findGitCommand("linux",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(path string) bool { return path == "/usr/bin/git" || path == "/snap/bin/git" },
	)
	if got != "/usr/bin/git" {
		t.Fatalf("linux fallback = %q, want the first installed candidate", got)
	}

	// Windows: Git for Windows outside PATH is found through the Program
	// Files root.
	t.Setenv("ProgramFiles", `D:\Program Files`)
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")
	want := filepath.Join(`D:\Program Files`, "Git", "cmd", "git.exe")
	got = findGitCommand("windows",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(path string) bool { return path == want },
	)
	if got != want {
		t.Fatalf("windows fallback = %q, want %q", got, want)
	}
}

func TestFindGitCommandReturnsBareNameWhenMissing(t *testing.T) {
	got := findGitCommand("linux",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(string) bool { return false },
	)
	if got != "git" {
		t.Fatalf("resolved = %q, want the bare name", got)
	}
}

func TestGitFallbackPathsWindowsExpandRoots(t *testing.T) {
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")
	if paths := gitFallbackPaths("windows"); len(paths) != 0 {
		t.Fatalf("empty roots must yield no candidates: %v", paths)
	}

	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("LOCALAPPDATA", `C:\Users\me\AppData\Local`)
	paths := gitFallbackPaths("windows")
	want := []string{
		filepath.Join(`C:\Program Files`, "Git", "cmd", "git.exe"),
		filepath.Join(`C:\Program Files`, "Git", "bin", "git.exe"),
		filepath.Join(`C:\Users\me\AppData\Local`, "Programs", "Git", "cmd", "git.exe"),
		filepath.Join(`C:\Users\me\AppData\Local`, "Programs", "Git", "bin", "git.exe"),
	}
	if strings.Join(paths, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("windows candidates = %v, want %v", paths, want)
	}
}

func TestGitFallbackPathsCoverUnices(t *testing.T) {
	for goos, want := range map[string]string{
		"darwin": "/opt/homebrew/bin/git",
		"linux":  "/snap/bin/git",
	} {
		found := false
		for _, path := range gitFallbackPaths(goos) {
			if path == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s candidates %v miss %q", goos, gitFallbackPaths(goos), want)
		}
	}
}

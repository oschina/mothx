package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExternalPathPolicy(t *testing.T) {
	project, directory := t.TempDir(), t.TempDir()
	denied := filepath.Join(directory, "private")
	policy := newFilePolicy(project, LevelStandard, Options{DeniedPaths: []string{denied}})
	path := filepath.Join(directory, "note.txt")
	if err := policy.CheckExternalAccess(path, true, false); err != nil {
		t.Fatal(err)
	}
	for _, restricted := range []string{directory, filepath.Dir(project), os.TempDir(), filepath.Join(denied, "file"), filepath.Join(directory, ".git", "config"), filepath.Join(directory, ".mothx", "settings.json")} {
		if err := policy.CheckExternalAccess(restricted, true, restricted == directory); err == nil {
			t.Fatalf("granted restricted path %s", restricted)
		}
	}
	policy.level = LevelStrict
	if err := policy.CheckExternalAccess(path, true, false); err == nil {
		t.Fatal("strict allowed external write")
	}
}

func TestNormalizeTmpSize(t *testing.T) {
	for input, want := range map[string]string{"100m": "104857600", "1g": "1073741824", "4096": "4096", "2KB": "2048"} {
		got, err := normalizeTmpSize(input)
		if err != nil || got != want {
			t.Fatalf("normalizeTmpSize(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"0", "0m", "bad", "-1"} {
		if _, err := normalizeTmpSize(input); err == nil {
			t.Fatalf("normalizeTmpSize(%q) unexpectedly succeeded", input)
		}
	}
}

func TestNormalizeOptionsIgnoresLegacyLinuxHomeDeny(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux compatibility behavior")
	}
	project := "/home/free/src/vibecoding"
	opts, err := NormalizeOptions(project, Options{DeniedPaths: []string{"/home"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.DeniedPaths) != 0 {
		t.Fatalf("denied paths = %#v, want legacy /home removed", opts.DeniedPaths)
	}
}

func TestNormalizeOptionsRejectsOverlappingAllowAndDeny(t *testing.T) {
	project := t.TempDir()
	_, err := NormalizeOptions(project, Options{
		AllowedWrite: []string{project},
		DeniedPaths:  []string{filepath.Join(project, "secret")},
	})
	if err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("expected overlap error, got %v", err)
	}
}

func TestNormalizeOptionsPreservesExplicitGitDeny(t *testing.T) {
	project := t.TempDir()
	opts, err := NormalizeOptions(project, Options{
		DeniedPaths: []string{filepath.Join(project, ".git")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.DeniedPaths) != 1 || !IsGitDeniedPath(opts.DeniedPaths[0]) {
		t.Fatalf("explicit deny lost: %v", opts.DeniedPaths)
	}
}

func TestNormalizeOptionsCanonicalizesRelativePaths(t *testing.T) {
	project := t.TempDir()
	cache := filepath.Join(project, "cache")
	if err := os.Mkdir(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	opts, err := NormalizeOptions(project, Options{AllowedRead: []string{"cache"}})
	if err != nil {
		t.Fatal(err)
	}
	cache, err = filepath.EvalSymlinks(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.AllowedRead) != 1 || opts.AllowedRead[0] != cache {
		t.Fatalf("allowed read = %#v, want %q", opts.AllowedRead, cache)
	}
}

func TestNormalizeOptionsRejectsDenyContainingProject(t *testing.T) {
	project := t.TempDir()
	_, err := NormalizeOptions(project, Options{DeniedPaths: []string{filepath.Dir(project)}})
	if err == nil || !strings.Contains(err.Error(), "contains project") {
		t.Fatalf("expected project containment error, got %v", err)
	}
}

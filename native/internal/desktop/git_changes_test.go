package desktop

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseGitStatusPorcelainZProjectsChanges(t *testing.T) {
	out := []byte(" M src/a.go\x00?? docs/new note.md\x00A  added.go\x00D  gone.go\x00R  renamed.go\x00old.go\x00UU conflict.go\x00")
	want := []taskMonitorChangedFile{
		{Path: "src/a.go", Change: "modified"},
		{Path: "docs/new note.md", Change: "added"},
		{Path: "added.go", Change: "added"},
		{Path: "gone.go", Change: "deleted"},
		{Path: "renamed.go", Change: "renamed"},
		{Path: "conflict.go", Change: "conflict"},
	}
	if got := parseGitStatusPorcelainZ(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed changes = %+v, want %+v", got, want)
	}
}

func TestParseGitStatusPorcelainZIgnoresMalformedTail(t *testing.T) {
	for _, out := range [][]byte{nil, []byte("M"), []byte(" M"), []byte(" M a.go")} {
		if got := parseGitStatusPorcelainZ(out); len(got) != 0 {
			t.Fatalf("malformed status %q produced %+v", out, got)
		}
	}
}

func TestGitWorkdirChangesReadsWorktree(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitPath, append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Task Monitor Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "tracked.txt")
	runGit("commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	changes, notRepo, err := gitWorkdirChanges(context.Background(), dir)
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	if notRepo {
		t.Fatal("temp worktree reported as not a repository")
	}
	got := map[string]string{}
	for _, change := range changes {
		got[change.Path] = change.Change
	}
	if got["tracked.txt"] != "modified" || got["untracked.txt"] != "added" {
		t.Fatalf("worktree changes = %+v", changes)
	}
}

func TestGitWorkdirChangesReportsNonRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	changes, notRepo, err := gitWorkdirChanges(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("non-repository should not be an error: %v", err)
	}
	if !notRepo || len(changes) != 0 {
		t.Fatalf("non-repository result = changes %+v, notRepo %v", changes, notRepo)
	}
}

func TestGitCommandFallsBackToWellKnownLocations(t *testing.T) {
	// macOS: Homebrew's git is found when a GUI launch has no Homebrew PATH.
	got := findGitCommand("darwin",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(path string) bool { return path == "/opt/homebrew/bin/git" },
	)
	if got != "/opt/homebrew/bin/git" {
		t.Fatalf("darwin fallback = %q", got)
	}

	// Windows: Git for Windows outside PATH is found through Program Files.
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

	// Nothing installed keeps the bare name so the spawn error stays familiar.
	got = findGitCommand("linux",
		func(string) (string, error) { return "", os.ErrNotExist },
		func(string) bool { return false },
	)
	if got != "git" {
		t.Fatalf("missing git resolves to %q, want the bare name", got)
	}
}

func TestGitFallbackPathsWindowsSkipEmptyRoots(t *testing.T) {
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")
	if paths := gitFallbackPaths("windows"); len(paths) != 0 {
		t.Fatalf("empty roots must yield no candidates: %v", paths)
	}
}

// TestCurrentWorkDirPrefersSessionThenWorkspace pins the working-directory
// priority the task monitor and worktree features share: the open session's
// canonical cwd beats the visible workspace, which beats the launch-time
// directory.
func TestCurrentWorkDirPrefersSessionThenWorkspace(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.cwd = "/launch/scratch"
	a.workspace = "/work/space"
	a.currentSession = "s1"
	a.sessions = []listedSession{{SessionID: "s1", Cwd: "/work/session"}}
	if got := a.currentWorkDir(); got != "/work/session" {
		t.Fatalf("with an open session: currentWorkDir = %q, want the session cwd", got)
	}
	a.sessions = nil
	if got := a.currentWorkDir(); got != "/work/space" {
		t.Fatalf("without a listed session: currentWorkDir = %q, want the workspace", got)
	}
	a.workspace = ""
	if got := a.currentWorkDir(); got != "/launch/scratch" {
		t.Fatalf("launch fallback: currentWorkDir = %q, want the launch dir", got)
	}
}

// TestTaskMonitorGitChangesReadSessionWorkdir pins the regression where the
// monitor ran git status in the launch-time quick-start scratch (never a
// repository) and reported "not a git repository" for a session whose working
// directory is a real repo.
func TestTaskMonitorGitChangesReadSessionWorkdir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	gitIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	gitIn(repo, "init", "-q")
	gitIn(repo, "config", "user.email", "test@example.com")
	gitIn(repo, "config", "user.name", "Task Monitor Test")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(repo, "add", "tracked.txt")
	gitIn(repo, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	scratch := t.TempDir() // the quick-start scratch exists but is not a repository
	a := taskMonitorTestApp(t)
	a.currentSession = "s1"
	a.cwd = scratch
	a.workspace = repo
	a.sessions = []listedSession{{SessionID: "s1", Cwd: repo}}

	changes, notRepo, err := gitWorkdirChanges(context.Background(), a.taskMonitorCwd())
	if err != nil || notRepo {
		t.Fatalf("session repo misread as %q: notRepo=%v err=%v", a.taskMonitorCwd(), notRepo, err)
	}
	if len(changes) != 1 || changes[0].Path != "tracked.txt" {
		t.Fatalf("session repo changes = %+v", changes)
	}

	// The old resolution preferred the launch scratch and misreported the
	// session's repo as "not a git repository".
	_, notRepo, err = gitWorkdirChanges(context.Background(), a.cwd)
	if err != nil || !notRepo {
		t.Fatalf("scratch dir must report not-repo: notRepo=%v err=%v", notRepo, err)
	}
}

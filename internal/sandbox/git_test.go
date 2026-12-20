package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGitWritePathsRejectsUnregisteredDirectory(t *testing.T) {
	project := t.TempDir()
	realGit := filepath.Join(t.TempDir(), "worktree-git")
	if err := os.Mkdir(realGit, 0o755); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(project, ".git")
	if err := os.WriteFile(gitFile, []byte("gitdir: "+realGit+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := gitWritePaths(project, false); err == nil {
		t.Fatal("unverified external directory accepted")
	}
}

func TestGitWritePathsRejectsMissingGitDirectory(t *testing.T) {
	project := t.TempDir()
	if grant, err := gitWritePaths(project, false); err == nil || grant != nil {
		t.Fatal("issued a write grant without a Git directory to bind")
	}
}

func TestGitPointerRejectsAmbiguousSyntax(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "repo"), 0700); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, ".git")
	for _, data := range []string{" gitdir: repo", "gitdir:repo", "gitdir:  repo", "gitdir: repo \n", "gitdir: repo\n\n"} {
		if err := os.WriteFile(entry, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readGitPointer(entry, gitDirPrefix); err == nil {
			t.Errorf("interpreted ambiguous pointer %q as repo", data)
		}
	}
}

func TestGitAccessContext(t *testing.T) {
	ctx := ContextWithGitAccess(context.Background(), true)
	if !GitAccessFromContext(ctx) {
		t.Fatal("expected one-shot Git access context")
	}
	if GitAccessFromContext(context.Background()) {
		t.Fatal("unexpected Git access on empty context")
	}
}

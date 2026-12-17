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
	if _, err := gitWritePaths(project); err == nil {
		t.Fatal("unverified external directory accepted")
	}
}

func TestProtectedGitPathsKeepsMissingGitDirectory(t *testing.T) {
	project := t.TempDir()
	paths, err := gitWritePaths(project)
	if err != nil || len(paths) != 1 || paths[0] != filepath.Join(project, ".git") {
		t.Fatalf("protected paths = %#v", paths)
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

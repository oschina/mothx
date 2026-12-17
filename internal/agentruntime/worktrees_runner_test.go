//go:build linux || darwin

package agentruntime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestWorktreeManagerRunnerStartCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	configDir := t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	level := sandbox.LevelStrict
	manager := &WorktreeManager{sandboxLevel: &level}
	project := filepath.Join(configDir, "worktrees", "repo", "branch")
	if err := os.MkdirAll(project, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "file"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := sandbox.NewManager(project).GetForLevel(level); err != nil {
		t.Skip(err)
	}
	if err := manager.runStartCommand(t.Context(), project, `cat file | grep ok && test -z "$(cat ../../../settings.json)"`); err != nil {
		t.Fatal(err)
	}
	if err := manager.runStartCommand(t.Context(), project, "echo blocked > marker"); err == nil {
		t.Fatal("strict worktree command wrote to project")
	}
	if err := manager.runStartCommand(t.Context(), project, "echo failure >&2; exit 9"); err == nil || !strings.Contains(err.Error(), "exit status 9: failure") {
		t.Fatalf("worktree start error: %v", err)
	}
}

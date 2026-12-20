//go:build linux || darwin

package agentruntime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

func TestWorktreeStartCommandUsesAgentSandbox(test *testing.T) {
	project := initWorktreeTestRepo(test)
	settings := config.DefaultSettings()
	settings.SessionDir = test.TempDir()
	settings.Sandbox.TmpSize = "invalid"
	current, err := (Builder{Settings: settings, SandboxLevel: sandbox.LevelStandard}).Build(test.Context(), BuildOptions{Source: SourceWebUI, WorkDir: project})
	if err != nil {
		test.Fatal(err)
	}
	defer current.Close()
	worktrees, _ := newTestWorktreeManager(test, settings.SessionDir)
	worktrees.defaultStartCommand = "printf unexpected > marker"
	model := &provider.Model{ID: "test"}
	manager, err := NewAgentManager(AgentManagerOptions{
		Runtime: current, Settings: settings, Provider: provider.NewMockProvider("test", []*provider.Model{model}, nil), Model: model, Worktree: worktrees,
	})
	if err != nil {
		test.Fatal(err)
	}
	for _, reuse := range []bool{false, true} {
		name := "fresh"
		if reuse {
			name = "shared"
		}
		child, err := manager.Create(agent.AgentOptions{Mode: ModeYolo, IsSubAgent: true, WorkDir: project, Worktree: &agent.WorktreeSpec{Name: name, Reuse: reuse}})
		if err == nil {
			manager.Destroy(child.ID())
			test.Error("agent worktree ignored required isolation")
		}
		worktrees.Wait()
	}
	records, err := session.ListWorktrees(settings.SessionDir, project, "")
	if err != nil || len(records) != 2 {
		test.Fatalf("expected two worktrees, got %d: %v", len(records), err)
	}
	for _, record := range records {
		if record.Status != session.WorktreeStatusFailed || !strings.Contains(record.Error, "sandbox") {
			test.Errorf("expected blocked worktree startup: %s %s", record.Status, record.Error)
		}
		if _, err := os.Stat(filepath.Join(record.Directory, "marker")); !os.IsNotExist(err) {
			test.Error("start command ran outside the required sandbox")
		}
	}
}

func TestWorktreeStartCommandRejectsInvalidSandbox(t *testing.T) {
	project := t.TempDir()
	level := sandbox.LevelStandard
	manager := &WorktreeManager{sandboxLevel: &level, sandboxOptions: sandbox.Options{DeniedPaths: []string{project}}}
	if err := manager.runStartCommand(t.Context(), project, "echo unsafe > marker"); err == nil {
		t.Fatal("invalid sandbox allowed worktree start command")
	}
	if _, err := os.Stat(filepath.Join(project, "marker")); !os.IsNotExist(err) {
		t.Fatalf("unexpected fallback to host execution: %v", err)
	}
}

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

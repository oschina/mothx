package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
)

func TestSetRuntimeSynchronizesTUIResourceAliases(t *testing.T) {
	workDir := t.TempDir()
	sessionDir := t.TempDir()
	mgr := session.New(workDir, sessionDir)
	if err := mgr.Init(); err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, nil)
	sandboxMgr := sandbox.NewManager(workDir)
	skillsMgr := skills.NewManager(t.TempDir(), t.TempDir())
	runtime := &agentruntime.SessionRuntime{
		ID: mgr.GetHeader().ID, Source: agentruntime.SourceTUI, WorkDir: workDir,
		Manager: mgr, Registry: registry, SandboxMgr: sandboxMgr, SkillsMgr: skillsMgr,
		ExtraContext: "runtime context", RuleContent: "runtime rules",
	}
	app := &App{}
	app.SetRuntime(runtime)
	if app.runtime != runtime || app.session != mgr || app.registry != registry || app.skillsMgr != skillsMgr {
		t.Fatalf("runtime aliases not synchronized: %#v", app)
	}
	if app.extraContext != "runtime context" || app.baseExtraContext != "runtime context" || app.ruleContent != "runtime rules" {
		t.Fatalf("runtime context not synchronized: extra=%q base=%q rules=%q", app.extraContext, app.baseExtraContext, app.ruleContent)
	}
	if want := sandbox.FormatSandboxInfo(sandboxMgr.GetActive()); app.sandboxInfo != want {
		t.Fatalf("sandbox info = %q, want %q", app.sandboxInfo, want)
	}
}

func TestApplyRuntimeSettingsAfterSaveRefreshesSandboxAndApproval(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	workDir := t.TempDir()
	sessionDir := t.TempDir()
	settings := config.DefaultSettings()
	settings.SessionDir = sessionDir
	settings.SkillsDir = t.TempDir()
	settings.ContextFiles.Enabled = false
	settings.Sandbox.Enabled = true
	settings.Sandbox.Level = "standard"
	settings.Approval.AIAutoReview = true

	sess, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: workDir, SessionDir: sessionDir})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	runtime, err := (agentruntime.Builder{Settings: settings, SandboxLevel: sandbox.LevelNone}).Build(context.Background(), agentruntime.BuildOptions{
		ID: sess.GetHeader().ID, Source: agentruntime.SourceTUI, WorkDir: workDir, Manager: sess,
	})
	if err != nil {
		t.Fatalf("build runtime: %v", err)
	}
	t.Cleanup(runtime.Close)

	model := &provider.Model{ID: "test", Name: "test"}
	mock := provider.NewMockProvider("test", []*provider.Model{model}, nil)
	app := &App{
		runtime: runtime, session: sess, settings: settings,
		provider: mock, model: model, mode: agentruntime.ModeAgent,
		sandboxInfo: "stale sandbox",
	}
	leadBefore, err := app.buildRuntimeAgent()
	if err != nil {
		t.Fatalf("build initial agent: %v", err)
	}
	if !leadBefore.AIReviewEnabled() {
		t.Fatal("initial agent mode settings lost AI review")
	}

	next := app.cloneEffectiveSettings()
	next.Sandbox.DeniedPaths = []string{"blocked.txt"}
	app.settings = next
	app.applyRuntimeSettingsAfterSave("sandbox.deniedPaths", next)
	if app.sandboxInfo == "stale sandbox" {
		t.Fatal("idle footer sandbox info was not refreshed after save")
	}
	if want := sandbox.FormatSandboxInfo(runtime.SandboxManager().GetActive()); app.sandboxInfo != want {
		t.Fatalf("sandbox info = %q, want runtime backend %q", app.sandboxInfo, want)
	}
	if _, err := runtime.Registry.WriteFile(context.Background(), "blocked.txt", "blocked", "test"); err == nil || !strings.Contains(err.Error(), "denies access") {
		t.Fatalf("new denied path was not enforced: %v", err)
	}
	if _, err := runtime.Registry.WriteFile(context.Background(), "visible.txt", "visible", "test"); err != nil {
		t.Fatalf("ordinary project write rejected: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(workDir, "visible.txt"))
	if err != nil || string(data) != "visible" {
		t.Fatalf("ordinary project file = %q, %v", data, err)
	}

	next = app.cloneEffectiveSettings()
	next.Approval.AIAutoReview = false
	app.settings = next
	app.applyRuntimeSettingsAfterSave("approval.aiAutoReview", next)
	if snapshot := runtime.SettingsSnapshot(); snapshot == nil || snapshot.Approval.AIAutoReview {
		t.Fatal("runtime settings kept AI review after explicit false")
	}
	leadAfter, err := app.buildRuntimeAgent()
	if err != nil {
		t.Fatalf("build next-run agent: %v", err)
	}
	if leadAfter.AIReviewEnabled() {
		t.Fatal("next-run agent still enables AI review after explicit false")
	}
}

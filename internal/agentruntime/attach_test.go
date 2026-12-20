package agentruntime

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestAttachSessionResourcesUsesManagerIdentity(t *testing.T) {
	workDir := t.TempDir()
	mgr := session.New(workDir, t.TempDir())
	if err := mgr.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	registry := tools.NewRegistry(workDir, sandbox.NewNoneSandbox())
	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	if runtime.ID != mgr.GetHeader().ID || runtime.Manager != mgr || runtime.Registry != registry {
		t.Fatalf("attached runtime = %#v", runtime)
	}
}

func TestAttachSessionResourcesRejectsIncompleteOwnership(t *testing.T) {
	if _, err := AttachSessionResources(AttachedResources{WorkDir: t.TempDir()}); err == nil {
		t.Fatal("AttachSessionResources succeeded without manager and registry")
	}
}

func attachTestSession(t *testing.T, workDir string) *session.Manager {
	t.Helper()
	mgr := session.New(workDir, t.TempDir())
	if err := mgr.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	return mgr
}

func TestAttachSessionResourcesBindsSandboxToWorkDir(t *testing.T) {
	serverDir := t.TempDir()
	workDir := t.TempDir()
	mgr := attachTestSession(t, workDir)
	oldSandboxMgr := sandbox.NewManager(serverDir)
	if err := oldSandboxMgr.SetLevel(sandbox.LevelStandard); err != nil {
		t.Fatalf("set old sandbox level: %v", err)
	}
	registry := tools.NewRegistry(workDir, oldSandboxMgr.GetActive())

	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry, SandboxMgr: oldSandboxMgr,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	if runtime.SandboxMgr == nil || runtime.SandboxMgr == oldSandboxMgr {
		t.Fatalf("sandbox manager was not rebound: %#v", runtime.SandboxMgr)
	}
	if got := runtime.SandboxMgr.ProjectDir(); got != workDir {
		t.Fatalf("rebound projectDir = %q, want %q", got, workDir)
	}
	if got, want := runtime.SandboxMgr.GetActive().Level(), oldSandboxMgr.GetActive().Level(); got != want {
		t.Fatalf("rebound sandbox level = %s, want %s", got, want)
	}
	if runtime.SandboxMgr.GetActive().Level() != sandbox.LevelNone {
		if registry.GetSandbox() != runtime.SandboxMgr.GetActive() {
			t.Fatal("registry still holds the previous work directory's sandbox")
		}
		if registry.GetSandbox() == oldSandboxMgr.GetActive() {
			t.Fatal("registry still uses the shared server sandbox")
		}
	}
	if got := oldSandboxMgr.ProjectDir(); got != serverDir {
		t.Fatalf("shared sandbox manager was mutated to %q, want %q", got, serverDir)
	}
}

func TestRebindUnavailableSandboxRetainsRequiredLevel(test *testing.T) {
	settings := config.DefaultSettings()
	settings.Sandbox.TmpSize = "invalid"
	manager := sandbox.NewManagerWithOptions(test.TempDir(), settings.Sandbox.Options())
	if err := manager.SetLevel(sandbox.LevelStandard); err != nil {
		test.Fatal(err)
	}
	bound, err := bindSandboxManagerForWorkDir(manager, test.TempDir(), settings)
	if err != nil {
		test.Fatal(err)
	}
	if bound.FallbackError() == nil || bound.GetActive().Level() != sandbox.LevelStandard || bound.GetActive().IsAvailable() {
		test.Fatalf("rebinding lost required isolation: %s, %v", bound.GetActive().Level(), bound.FallbackError())
	}
}

func TestAttachSessionResourcesKeepsMatchingSandboxManager(t *testing.T) {
	workDir := t.TempDir()
	mgr := attachTestSession(t, workDir)
	sandboxMgr := sandbox.NewManager(workDir)
	registry := tools.NewRegistry(workDir, sandboxMgr.GetActive())

	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry, SandboxMgr: sandboxMgr,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	if runtime.SandboxMgr != sandboxMgr {
		t.Fatal("matching sandbox manager was replaced")
	}
}

func TestAttachSessionResourcesReNormalizesSettingsOptionsForWorkDir(t *testing.T) {
	oldDir := t.TempDir()
	workDir := t.TempDir()
	mgr := attachTestSession(t, workDir)
	oldSandboxMgr := sandbox.NewManagerWithOptions(oldDir, sandbox.Options{AllowedWrite: []string{"old-output"}})
	if err := oldSandboxMgr.SetLevel(sandbox.LevelNone); err != nil {
		t.Fatalf("set old sandbox level: %v", err)
	}
	settings := config.DefaultSettings()
	settings.Sandbox.AllowedWrite = []string{"session-output"}
	registry := tools.NewRegistry(workDir, oldSandboxMgr.GetActive())

	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry,
		SandboxMgr: oldSandboxMgr, Settings: settings,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	canonicalWorkDir, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		t.Fatalf("resolve workDir: %v", err)
	}
	opts := runtime.SandboxMgr.Options()
	want := filepath.Join(canonicalWorkDir, "session-output")
	if len(opts.AllowedWrite) != 1 || opts.AllowedWrite[0] != want {
		t.Fatalf("AllowedWrite = %#v, want [%q]", opts.AllowedWrite, want)
	}
	if strings.Contains(opts.AllowedWrite[0], oldDir) {
		t.Fatalf("AllowedWrite still references old project directory: %#v", opts.AllowedWrite)
	}
}

func TestAttachSessionResourcesRebindsWithManagerOptionsWhenSettingsAbsent(t *testing.T) {
	oldDir := t.TempDir()
	workDir := t.TempDir()
	sharedDir := t.TempDir()
	mgr := attachTestSession(t, workDir)
	allowedWrite := filepath.Join(sharedDir, "shared")
	oldSandboxMgr := sandbox.NewManagerWithOptions(oldDir, sandbox.Options{
		AllowedWrite: []string{allowedWrite},
		ProtectGit:   true,
	})
	if err := oldSandboxMgr.SetLevel(sandbox.LevelNone); err != nil {
		t.Fatalf("set old sandbox level: %v", err)
	}
	registry := tools.NewRegistry(workDir, oldSandboxMgr.GetActive())

	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry, SandboxMgr: oldSandboxMgr,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	canonicalSharedDir, err := filepath.EvalSymlinks(sharedDir)
	if err != nil {
		t.Fatalf("resolve sharedDir: %v", err)
	}
	opts := runtime.SandboxMgr.Options()
	want := filepath.Join(canonicalSharedDir, "shared")
	if len(opts.AllowedWrite) != 1 || opts.AllowedWrite[0] != want {
		t.Fatalf("AllowedWrite = %#v, want [%q]", opts.AllowedWrite, want)
	}
	if !opts.ProtectGit {
		t.Fatal("ProtectGit was not preserved")
	}
}

func TestAttachSessionResourcesKeepsNilSandboxManager(t *testing.T) {
	workDir := t.TempDir()
	mgr := attachTestSession(t, workDir)
	registry := tools.NewRegistry(workDir, nil)

	runtime, err := AttachSessionResources(AttachedResources{
		Source: SourceACP, WorkDir: workDir, Manager: mgr, Registry: registry,
	})
	if err != nil {
		t.Fatalf("AttachSessionResources: %v", err)
	}
	if runtime.SandboxMgr != nil {
		t.Fatalf("sandbox manager = %#v, want nil", runtime.SandboxMgr)
	}
}

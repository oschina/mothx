package agentruntime

import (
	"context"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

// A completed Run leaves a released execution/admission tombstone for the
// session. An idle capability change is a fresh mutation, not a delayed write
// from that former owner, so it must be able to reserve the session again and
// persist the new capability instead of failing with ErrRuntimeLeaseLost.
func TestSetCapabilityOptionAfterReleasedExecutionLease(t *testing.T) {
	workDir, sessionDir := t.TempDir(), t.TempDir()
	settings := config.DefaultSettings()
	settings.ContextFiles.Enabled = false
	settings.SessionDir = sessionDir

	manager, err := CreateSession(CreateSessionOptions{WorkDir: workDir, SessionDir: sessionDir})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	runtime, err := (Builder{Settings: settings, SandboxLevel: sandbox.LevelNone}).Build(context.Background(), BuildOptions{
		ID: manager.GetHeader().ID, Source: SourceTUI, WorkDir: workDir, Manager: manager,
	})
	if err != nil {
		t.Fatalf("build runtime: %v", err)
	}
	defer runtime.Close()

	admission, err := session.AcquireExecutionAdmission(sessionDir, manager.GetHeader().ID)
	if err != nil {
		t.Fatalf("acquire execution admission: %v", err)
	}
	admission.Release()

	if err := runtime.SetCapabilityOption(ConfigOptionBrowser, true); err != nil {
		t.Fatalf("SetCapabilityOption after released lease: %v", err)
	}
	caps, ok, err := session.LoadSessionCapabilities(sessionDir, manager.GetHeader().ID)
	if err != nil {
		t.Fatalf("load capabilities: %v", err)
	}
	if !ok || !caps.Browser {
		t.Fatalf("persisted capabilities = %#v, want browser enabled", caps)
	}
	_, browserEnabled, _ := runtime.CapabilitySnapshot()
	if !browserEnabled {
		t.Fatal("runtime browser capability is false")
	}
}

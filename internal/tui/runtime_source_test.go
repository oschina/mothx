package tui

import (
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestTUIRuntimeUsesAuthoritativeSourceAndMode(t *testing.T) {
	workDir, sessionDir := t.TempDir(), t.TempDir()
	mgr := session.New(workDir, sessionDir)
	if err := mgr.Init(); err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, nil)
	app := NewApp(nil, &provider.Model{ID: "test"}, config.DefaultSettings(), mgr, registry, "", "", "", nil, "agent", false, nil, nil, nil)
	app.SetRuntime(tuiRuntime(mgr, registry, "", "", "", nil, app.settings, false, false))
	mode, err := app.effectiveRuntimeMode()
	if err != nil {
		t.Fatal(err)
	}
	if mode != agentruntime.ModeAgent {
		t.Fatalf("mode = %q, want agent", mode)
	}
}

func TestTUIDefaultModeIsAgentWhenInitialModeAndSettingsAreEmpty(t *testing.T) {
	settings := config.DefaultSettings()
	settings.DefaultMode = ""
	app := NewApp(nil, &provider.Model{ID: "test"}, settings, nil, tools.NewRegistry(t.TempDir(), nil), "", "", "", nil, "", false, nil, nil, nil)
	if app.mode != agentruntime.ModeAgent {
		t.Fatalf("default TUI mode = %q, want %q", app.mode, agentruntime.ModeAgent)
	}
}

func TestTUIDefaultModeKeepsExplicitYoloSetting(t *testing.T) {
	settings := config.DefaultSettings()
	settings.DefaultMode = agentruntime.ModeYolo
	app := NewApp(nil, &provider.Model{ID: "test"}, settings, nil, tools.NewRegistry(t.TempDir(), nil), "", "", "", nil, "", false, nil, nil, nil)
	if app.mode != agentruntime.ModeYolo {
		t.Fatalf("default TUI mode = %q, want %q", app.mode, agentruntime.ModeYolo)
	}
}

func TestTUIDefaultModePrefersInitialMode(t *testing.T) {
	settings := config.DefaultSettings()
	settings.DefaultMode = agentruntime.ModeYolo
	app := NewApp(nil, &provider.Model{ID: "test"}, settings, nil, tools.NewRegistry(t.TempDir(), nil), "", "", "", nil, agentruntime.ModeAgent, false, nil, nil, nil)
	if app.mode != agentruntime.ModeAgent {
		t.Fatalf("initial TUI mode = %q, want %q", app.mode, agentruntime.ModeAgent)
	}
}

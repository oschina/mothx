package tui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func TestTUILangCommandPersistsDefaultGlobalAndExplicitProject(t *testing.T) {
	tmpDir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module example.test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOTHX_DIR", filepath.Join(tmpDir, "global"))

	a := &App{
		settings:     config.DefaultSettings(),
		translator:   i18n.New(i18n.LanguageEN),
		tuiLangScope: "global",
	}
	a.handleTUILangCommand([]string{"/tuilang", "zh"})
	global, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatal(err)
	}
	if global.TUILang != "zh" {
		t.Fatalf("global tuilang = %q, want zh", global.TUILang)
	}
	if a.translator.Language() != i18n.LanguageZH {
		t.Fatalf("effective language = %q, want zh", a.translator.Language())
	}

	a.handleTUILangCommand([]string{"/tuilang", "project", "en"})
	project, err := config.LoadProjectSettingsSparse()
	if err != nil {
		t.Fatal(err)
	}
	if project.TUILang != "en" {
		t.Fatalf("project tuilang = %q, want en", project.TUILang)
	}
	if a.tuiLangScope != "project" || a.translator.Language() != i18n.LanguageEN {
		t.Fatalf("scope/language = %q/%q, want project/en", a.tuiLangScope, a.translator.Language())
	}
}

func TestSettingsRootRoutesTUILangActions(t *testing.T) {
	tmpDir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module example.test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOTHX_DIR", filepath.Join(tmpDir, "global"))

	a := &App{
		settings:     config.DefaultSettings(),
		translator:   i18n.New(i18n.LanguageEN),
		tuiLangScope: "global",
		auth:         authDialogState{Open: true, View: authViewSettingsRoot, Mode: "settings"},
	}
	langBefore := a.settings.TUILang
	modeBefore := a.settings.DefaultMode
	a.selectSettingsRoot("language")
	if a.auth.View != authViewSettingsLanguage {
		t.Fatalf("language group view = %v, want authViewSettingsLanguage", a.auth.View)
	}
	if a.tuiLangScope != "global" || a.settings.TUILang != langBefore || a.settings.DefaultMode != modeBefore {
		t.Fatalf("opening the language group changed state: scope=%q lang=%q mode=%q", a.tuiLangScope, a.settings.TUILang, a.settings.DefaultMode)
	}
	opts := a.authOptions()
	scopeIndex := slices.IndexFunc(opts, func(o authOption) bool { return o.Value == "tuilang.scope" })
	if scopeIndex < 0 {
		t.Fatalf("language group missing scope option: %#v", opts)
	}
	a.auth.Cursor = scopeIndex
	a.selectAuthOption()
	if a.tuiLangScope != "project" {
		t.Fatalf("scope = %q, want project", a.tuiLangScope)
	}
}

func TestSettingsLanguageGroupSwitchesAndSaves(t *testing.T) {
	tmpDir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module example.test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOTHX_DIR", filepath.Join(tmpDir, "global"))

	settings := config.DefaultSettings()
	settings.TUILang = "zh"
	a := &App{
		settings:     settings,
		translator:   i18n.New(i18n.LanguageEN),
		tuiLangScope: "global",
		auth:         authDialogState{Open: true, View: authViewSettingsLanguage, Mode: "settings"},
	}
	a.selectSettingsGroup("tuilang")
	if a.settings.TUILang != "en" || a.translator.Language() != i18n.LanguageEN {
		t.Fatalf("language switch = %q/%q, want en/en", a.settings.TUILang, a.translator.Language())
	}
	global, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatal(err)
	}
	if global.TUILang != "en" {
		t.Fatalf("global tuilang = %q, want en", global.TUILang)
	}
	a.settings.TUILang = "zh"
	a.selectSettingsGroup("tuilang.save")
	if a.settings.TUILang != "zh" || a.translator.Language() != i18n.LanguageZH {
		t.Fatalf("language save = %q/%q, want zh/zh", a.settings.TUILang, a.translator.Language())
	}
	global, err = config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatal(err)
	}
	if global.TUILang != "zh" {
		t.Fatalf("global tuilang = %q, want zh", global.TUILang)
	}
}

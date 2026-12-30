package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
)

// factoryModelIDs returns the model IDs a factory-created provider exposes —
// the exact list the /model dialog renders via a.provider.Models().
func factoryModelIDs(t *testing.T, settings *config.Settings, providerID string) []string {
	t.Helper()
	p, _, err := providerfactory.Create(settings, providerID, "")
	if err != nil {
		t.Fatalf("create provider %q: %v", providerID, err)
	}
	ids := make([]string, 0, len(p.Models()))
	for _, m := range p.Models() {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestDefaultModelDialogListsFactoryResolvedCatalog(t *testing.T) {
	settings := config.DefaultSettings()
	// A settings entry that declares its own models replaces the raw settings
	// list; the resolved catalog keeps built-in-only presets available, which
	// is what the /model dialog shows.
	settings.Providers["anthropic"] = &config.ProviderConfig{
		APIKey: "test-key",
		Models: []config.ModelConfig{{ID: "custom-model", Name: "Custom Model"}},
	}

	a := &App{settings: settings}
	got := a.defaultModelModelIDs("anthropic")
	want := factoryModelIDs(t, settings, "anthropic")

	if len(got) != len(want) {
		t.Fatalf("dialog lists %d models, /model provider lists %d:\n got %v\nwant %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("model %d = %q, want %q (full list %v)", i, got[i], want[i], got)
		}
	}
	if got[0] != "custom-model" {
		t.Fatalf("first model = %q, want runtime override custom-model first", got[0])
	}
	sawPreset := false
	for _, id := range got {
		if id == "claude-sonnet-4-5" {
			sawPreset = true
		}
	}
	if !sawPreset {
		t.Fatalf("built-in preset model missing from dialog list: %v", got)
	}

	// The old raw-settings path would have listed only the runtime override.
	if raw := settings.GetProviderConfig("anthropic").Models; len(raw) != 1 {
		t.Fatalf("test precondition broken: raw settings models = %d, want 1", len(raw))
	}
}

func TestDefaultModelDialogListsPresetModelsForUnconfiguredProvider(t *testing.T) {
	settings := config.DefaultSettings()
	// Simulate a user entry that only configures credentials, the way a sparse
	// settings.json override reaches the runtime map.
	settings.Providers["deepseek-openai"] = &config.ProviderConfig{APIKey: "test-key"}

	a := &App{settings: settings}
	got := a.defaultModelModelIDs("deepseek-openai")
	want := factoryModelIDs(t, settings, "deepseek-openai")

	if len(got) == 0 {
		t.Fatal("expected built-in preset models for credential-only provider entry")
	}
	if len(got) != len(want) {
		t.Fatalf("dialog lists %d models, /model provider lists %d:\n got %v\nwant %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("model %d = %q, want %q", i, got[i], want[i])
		}
	}

	// Unknown providers without presets stay empty instead of erroring.
	if ids := a.defaultModelModelIDs("no-such-provider"); len(ids) != 0 {
		t.Fatalf("unknown provider ids = %v, want empty", ids)
	}
}

// pickerProviderIndex / pickerModelIndex find a cursor position in the shared
// picker's current option list.
func pickerCursorIndex(list []string, id string) int {
	for i, x := range list {
		if x == id {
			return i
		}
	}
	return -1
}

// TestModelDialogSessionFlowSwitchesWithoutPersisting drives /model through the
// shared picker: the same provider → model walk as /defaultModel, but the
// choice stays in this process and settings.json is never written.
func TestModelDialogSessionFlowSwitchesWithoutPersisting(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.DefaultProvider = "anthropic"
	settings.DefaultModel = "claude-sonnet-4-5"
	a := NewApp(nil, &provider.Model{ID: "claude-sonnet-4-5", Provider: "anthropic"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.handleCommand("/model")
	if !a.defaultModelDialog.Open {
		t.Fatal("/model did not open the shared picker")
	}
	if a.defaultModelDialog.Target != defaultModelTargetSession {
		t.Fatalf("picker target = %v, want session", a.defaultModelDialog.Target)
	}

	// Walk provider → model exactly like the default flow.
	if i := pickerCursorIndex(a.defaultModelDialog.Filtered, "anthropic"); i >= 0 {
		a.defaultModelDialog.Cursor = i
	} else {
		t.Fatalf("anthropic missing from provider options %v", a.defaultModelDialog.Filtered)
	}
	if handled, _ := a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter}); !handled {
		t.Fatal("provider step did not handle enter")
	}
	if a.defaultModelDialog.View != defaultModelViewModel {
		t.Fatal("provider step did not advance to the model step")
	}
	pick := ""
	for _, id := range a.defaultModelDialog.Filtered {
		if id != settings.DefaultModel {
			pick = id
			break
		}
	}
	if pick == "" {
		t.Fatalf("no alternate model in %v", a.defaultModelDialog.Filtered)
	}
	a.defaultModelDialog.Cursor = pickerCursorIndex(a.defaultModelDialog.Filtered, pick)
	if handled, _ := a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter}); !handled {
		t.Fatal("model step did not handle enter")
	}

	if a.defaultModelDialog.Open {
		t.Fatal("picker stayed open after confirming a model")
	}
	if a.model == nil || a.model.ID != pick {
		t.Fatalf("runtime model = %v, want %s", a.model, pick)
	}
	if a.providerName != "anthropic" {
		t.Fatalf("runtime provider = %q, want anthropic", a.providerName)
	}
	// The persisted defaults must not follow the in-process choice.
	if a.settings.DefaultModel != "claude-sonnet-4-5" || a.settings.DefaultProvider != "anthropic" {
		t.Fatalf("settings defaults mutated: %s / %s", a.settings.DefaultProvider, a.settings.DefaultModel)
	}
	if _, err := os.Stat(config.GlobalSettingsPath()); err == nil {
		t.Fatal("session-scoped switch wrote settings.json")
	}
	joined := stripANSI(strings.Join(a.messages, "\n"))
	if !strings.Contains(joined, "this run only") {
		t.Fatalf("session status missing: %q", joined)
	}
}

// TestDefaultModelDialogPersistFlowSavesSettings drives the same picker through
// /defaultModel and checks the only difference from the session flow: the
// choice is persisted and the runtime defaults follow it.
func TestDefaultModelDialogPersistFlowSavesSettings(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.DefaultProvider = "anthropic"
	settings.DefaultModel = "claude-sonnet-4-5"
	a := NewApp(nil, &provider.Model{ID: "claude-sonnet-4-5", Provider: "anthropic"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.handleCommand("/defaultModel")
	if !a.defaultModelDialog.Open {
		t.Fatal("/defaultModel did not open the shared picker")
	}
	if a.defaultModelDialog.Target != defaultModelTargetDefault {
		t.Fatalf("picker target = %v, want default", a.defaultModelDialog.Target)
	}
	if a.defaultModelDialog.Scope != "global" {
		t.Fatalf("scope = %q, want global", a.defaultModelDialog.Scope)
	}

	a.defaultModelDialog.Cursor = pickerCursorIndex(a.defaultModelDialog.Filtered, "anthropic")
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	pick := ""
	for _, id := range a.defaultModelDialog.Filtered {
		if id != settings.DefaultModel {
			pick = id
			break
		}
	}
	if pick == "" {
		t.Fatalf("no alternate model in %v", a.defaultModelDialog.Filtered)
	}
	a.defaultModelDialog.Cursor = pickerCursorIndex(a.defaultModelDialog.Filtered, pick)
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})

	if a.defaultModelDialog.Open {
		t.Fatal("picker stayed open after saving the default model")
	}
	if a.model == nil || a.model.ID != pick {
		t.Fatalf("runtime model = %v, want %s", a.model, pick)
	}
	if a.settings.DefaultModel != pick {
		t.Fatalf("settings default model = %q, want %s", a.settings.DefaultModel, pick)
	}
	saved, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatalf("load saved settings: %v", err)
	}
	if saved.DefaultModel != pick || saved.DefaultProvider != "anthropic" {
		t.Fatalf("persisted defaults = %s / %s, want anthropic / %s", saved.DefaultProvider, saved.DefaultModel, pick)
	}
}

// driveToModelStep walks the shared picker to the model step for anthropic.
func driveToModelStep(t *testing.T, a *App, command string) {
	t.Helper()
	a.handleCommand(command)
	if !a.defaultModelDialog.Open {
		t.Fatalf("%s did not open the shared picker", command)
	}
	if i := pickerCursorIndex(a.defaultModelDialog.Filtered, "anthropic"); i >= 0 {
		a.defaultModelDialog.Cursor = i
	} else {
		t.Fatalf("anthropic missing from provider options %v", a.defaultModelDialog.Filtered)
	}
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if a.defaultModelDialog.View != defaultModelViewModel {
		t.Fatal("provider step did not advance to the model step")
	}
	if i := pickerCursorIndex(a.defaultModelDialog.Filtered, "claude-opus-4-1"); i >= 0 {
		a.defaultModelDialog.Cursor = i
	} else {
		t.Fatalf("claude-opus-4-1 missing from model options %v", a.defaultModelDialog.Filtered)
	}
}

func confirmThinkLevel(t *testing.T, a *App, level provider.ThinkingLevel) {
	t.Helper()
	for i, l := range thinkLevels {
		if l == level {
			a.thinkDialog.Cursor = i
			break
		}
	}
	if handled, _ := a.handleThinkKey(mothxui.KeyMsg{Type: mothxui.KeyEnter}); !handled {
		t.Fatal("think dialog did not handle enter")
	}
}

// TestModelChainRunsThinkFlowWithoutPersisting checks that /model continues
// into the /think flow after the model choice and that the confirmed level
// stays in this process: settings.json is never written.
func TestModelChainRunsThinkFlowWithoutPersisting(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.DefaultProvider = "anthropic"
	settings.DefaultModel = "claude-sonnet-4-5"
	a := NewApp(nil, &provider.Model{ID: "claude-sonnet-4-5", Provider: "anthropic"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	driveToModelStep(t, a, "/model")
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})

	if a.model == nil || a.model.ID != "claude-opus-4-1" {
		t.Fatalf("runtime model = %v, want claude-opus-4-1", a.model)
	}
	if !a.thinkDialog.Open {
		t.Fatal("model change did not continue into the /think flow")
	}
	confirmThinkLevel(t, a, provider.ThinkingHigh)
	if a.thinkDialog.Open {
		t.Fatal("think dialog stayed open after confirming a level")
	}
	if got := a.effectiveThinkingLevel(); got != provider.ThinkingHigh {
		t.Fatalf("effective thinking level = %q, want high", got)
	}
	if a.settings.DefaultThinkingLevel != "medium" {
		t.Fatalf("settings default thinking level mutated: %q", a.settings.DefaultThinkingLevel)
	}
	if _, err := os.Stat(config.GlobalSettingsPath()); err == nil {
		t.Fatal("session-scoped chain wrote settings.json")
	}
}

// TestDefaultModelChainPersistsThinkingLevel checks the /defaultModel chain:
// the confirmed thinking level is saved to settings.json beside the
// provider/model default.
func TestDefaultModelChainPersistsThinkingLevel(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.DefaultProvider = "anthropic"
	settings.DefaultModel = "claude-sonnet-4-5"
	a := NewApp(nil, &provider.Model{ID: "claude-sonnet-4-5", Provider: "anthropic"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	driveToModelStep(t, a, "/defaultModel")
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})

	if !a.thinkDialog.Open {
		t.Fatal("default-model change did not continue into the /think flow")
	}
	confirmThinkLevel(t, a, provider.ThinkingHigh)

	saved, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatalf("load saved settings: %v", err)
	}
	if saved.DefaultThinkingLevel != "high" {
		t.Fatalf("persisted thinking level = %q, want high", saved.DefaultThinkingLevel)
	}
	if saved.DefaultModel != "claude-opus-4-1" {
		t.Fatalf("persisted model = %q, want claude-opus-4-1", saved.DefaultModel)
	}
	if a.settings.DefaultThinkingLevel != "high" {
		t.Fatalf("runtime default thinking level = %q, want high", a.settings.DefaultThinkingLevel)
	}
}

// TestChainedThinkEscapeSkipsPersist: Esc at the chained /think step keeps the
// model change but leaves the thinking-level default untouched.
func TestChainedThinkEscapeSkipsPersist(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	settings.DefaultProvider = "anthropic"
	settings.DefaultModel = "claude-sonnet-4-5"
	a := NewApp(nil, &provider.Model{ID: "claude-sonnet-4-5", Provider: "anthropic"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	driveToModelStep(t, a, "/defaultModel")
	a.handleDefaultModelKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if !a.thinkDialog.Open {
		t.Fatal("default-model change did not continue into the /think flow")
	}
	if handled, _ := a.handleThinkKey(mothxui.KeyMsg{Type: mothxui.KeyEsc}); !handled {
		t.Fatal("think dialog did not handle esc")
	}
	if a.thinkDialog.Open {
		t.Fatal("think dialog stayed open after esc")
	}
	saved, err := config.LoadGlobalSettingsSparse()
	if err != nil {
		t.Fatalf("load saved settings: %v", err)
	}
	if saved.DefaultThinkingLevel != "" {
		t.Fatalf("persisted thinking level = %q, want untouched", saved.DefaultThinkingLevel)
	}
	if saved.DefaultModel != "claude-opus-4-1" {
		t.Fatalf("persisted model = %q, want claude-opus-4-1", saved.DefaultModel)
	}
}

// TestChainThinkSkipsUnsupportedModel: a non-reasoning model finishes the flow
// without opening the /think step.
func TestChainThinkSkipsUnsupportedModel(t *testing.T) {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	a := NewApp(nil, &provider.Model{ID: "plain-model"}, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.chainThinkAfterModel("")
	if a.thinkDialog.Open {
		t.Fatal("think dialog opened for a model without reasoning")
	}
	if a.thinkPersistScope != "" {
		t.Fatalf("persist scope leaked: %q", a.thinkPersistScope)
	}
}

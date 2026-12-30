package tui

import (
	"fmt"
	"strings"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/editor"
	"github.com/startvibecoding/mothx-tui/style"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type defaultModelView int

const (
	defaultModelViewProvider defaultModelView = iota
	defaultModelViewModel
)

// defaultModelTarget decides only what confirming a model does. The two
// commands share one picker flow (/model and /defaultModel walk the same
// provider → model selection); the default target persists the choice to
// settings.json, the session target keeps it in this process only.
type defaultModelTarget int

const (
	defaultModelTargetDefault defaultModelTarget = iota
	defaultModelTargetSession
)

type defaultModelDialogState struct {
	Open bool

	Target     defaultModelTarget
	Scope      string
	View       defaultModelView
	ProviderID string
	Search     string
	Cursor     int
	Filtered   []string
	Error      string
}

var modelDialogStyle = style.NewStyle().
	Border(style.RoundedBorder()).
	BorderForeground(style.Color("63")).
	Padding(1, 2)

// openModelPicker opens the shared provider → model picker. Target decides
// only what confirming a model does; both /model and /defaultModel walk this
// same flow.
func (a *App) openModelPicker(scope string, target defaultModelTarget) {
	if target == defaultModelTargetDefault && scope == "" {
		scope = "global"
	}
	a.defaultModelDialog = defaultModelDialogState{
		Open:     true,
		Target:   target,
		Scope:    scope,
		View:     defaultModelViewProvider,
		Filtered: defaultModelProviderIDs(a.settings),
	}
	a.modelInput = editor.New(max(20, a.width-8)).SetPlaceholder("filter providers...").SetMaxLines(1)
	a.input = a.input.Blur()
	a.modelInput = a.modelInput.Focus()
	a.scheduleRender()
}

func (a *App) openDefaultModelDialog(scope string) {
	a.openModelPicker(scope, defaultModelTargetDefault)
}

// openModelDialog is the /model entry: the same picker as /defaultModel, but
// the selection applies to this process only and is never written to config.
func (a *App) openModelDialog() {
	a.openModelPicker("", defaultModelTargetSession)
}

func (a *App) closeDefaultModelDialog() {
	a.defaultModelDialog = defaultModelDialogState{}
	a.input = a.input.Focus()
	a.scheduleRender()
}

func defaultModelProviderIDs(settings *config.Settings) []string {
	return sortedAuthProviderIDs(settings)
}

// defaultModelModelIDs lists models with the same factory-resolved catalog
// logic the /model dialog uses (built-in presets merged with settings
// overrides), so both dialogs always offer one canonical model list.
func (a *App) defaultModelModelIDs(providerID string) []string {
	models := providerfactory.ResolvedModels(a.settings, providerID)
	ids := make([]string, 0, len(models))
	for _, m := range models {
		if m != nil && m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

func (a *App) filterDefaultModelOptions() {
	q := strings.TrimSpace(strings.ToLower(a.defaultModelDialog.Search))
	var ids []string
	if a.defaultModelDialog.View == defaultModelViewProvider {
		ids = defaultModelProviderIDs(a.settings)
	} else {
		ids = a.defaultModelModelIDs(a.defaultModelDialog.ProviderID)
	}
	if q != "" {
		filtered := make([]string, 0, len(ids))
		for _, id := range ids {
			if strings.Contains(strings.ToLower(id), q) {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	a.defaultModelDialog.Filtered = ids
	if a.defaultModelDialog.Cursor >= len(ids) {
		a.defaultModelDialog.Cursor = max(0, len(ids)-1)
	}
}

func (a *App) moveDefaultModelCursor(delta int) {
	if len(a.defaultModelDialog.Filtered) == 0 {
		return
	}
	a.defaultModelDialog.Cursor += delta
	if a.defaultModelDialog.Cursor < 0 {
		a.defaultModelDialog.Cursor = len(a.defaultModelDialog.Filtered) - 1
	}
	if a.defaultModelDialog.Cursor >= len(a.defaultModelDialog.Filtered) {
		a.defaultModelDialog.Cursor = 0
	}
	a.scheduleRender()
}

func (a *App) confirmDefaultModelDialog() {
	if len(a.defaultModelDialog.Filtered) == 0 {
		return
	}
	id := a.defaultModelDialog.Filtered[a.defaultModelDialog.Cursor]
	switch a.defaultModelDialog.View {
	case defaultModelViewProvider:
		a.defaultModelDialog.ProviderID = id
		a.defaultModelDialog.View = defaultModelViewModel
		a.defaultModelDialog.Cursor = 0
		a.defaultModelDialog.Search = ""
		a.defaultModelDialog.Error = ""
		a.defaultModelDialog.Filtered = a.defaultModelModelIDs(id)
		a.modelInput = editor.New(max(20, a.width-8)).SetPlaceholder("filter models...").SetMaxLines(1).Focus()
		a.scheduleRender()
	case defaultModelViewModel:
		if a.defaultModelDialog.Target == defaultModelTargetSession {
			a.saveSessionModel(a.defaultModelDialog.ProviderID, id)
			return
		}
		a.saveDefaultModel(a.defaultModelDialog.Scope, a.defaultModelDialog.ProviderID, id)
	}
}

func (a *App) handleDefaultModelKey(msg mothxui.KeyMsg) (bool, mothxui.Cmd) {
	if !a.defaultModelDialog.Open {
		return false, nil
	}

	switch msg.Type {
	case mothxui.KeyCtrlC:
		a.closeDefaultModelDialog()
		return true, nil
	case mothxui.KeyEsc:
		if a.defaultModelDialog.View == defaultModelViewModel {
			a.defaultModelDialog.View = defaultModelViewProvider
			a.defaultModelDialog.Cursor = 0
			a.defaultModelDialog.Search = ""
			a.defaultModelDialog.Error = ""
			a.defaultModelDialog.Filtered = defaultModelProviderIDs(a.settings)
			a.modelInput = editor.New(max(20, a.width-8)).SetPlaceholder("filter providers...").SetMaxLines(1).Focus()
			a.scheduleRender()
			return true, nil
		}
		a.closeDefaultModelDialog()
		return true, nil
	case mothxui.KeyUp:
		a.moveDefaultModelCursor(-1)
		return true, nil
	case mothxui.KeyDown:
		a.moveDefaultModelCursor(1)
		return true, nil
	case mothxui.KeyEnter:
		a.confirmDefaultModelDialog()
		return true, nil
	default:
		var cmd mothxui.Cmd
		a.modelInput, cmd = a.modelInput.Update(msg)
		a.defaultModelDialog.Search = a.modelInput.Value()
		a.filterDefaultModelOptions()
		a.scheduleRender()
		return true, cmd
	}
}

func (a *App) renderDefaultModelDialog() string {
	if !a.defaultModelDialog.Open {
		return ""
	}
	width := a.width - 4
	if width < 50 {
		width = 50
	}
	if width > 100 {
		width = 100
	}

	title := a.translator.Text(i18n.MsgDefaultModelTitle, a.defaultModelDialog.Scope)
	if a.defaultModelDialog.Target == defaultModelTargetSession {
		title = a.translator.Text(i18n.MsgModelDialogTitle)
	}
	if a.defaultModelDialog.View == defaultModelViewModel {
		title += " · " + a.defaultModelDialog.ProviderID
	}

	var lines []string
	lines = append(lines, title, "", a.modelInput.View(), "")
	if len(a.defaultModelDialog.Filtered) == 0 {
		lines = append(lines, a.translator.Text(i18n.MsgDefaultModelNoMatch))
	} else {
		limit := 10
		start, end := authVisibleRange(a.defaultModelDialog.Cursor, len(a.defaultModelDialog.Filtered), limit)
		for i := start; i < end; i++ {
			id := a.defaultModelDialog.Filtered[i]
			cursor := "  "
			rowStyle := style.NewStyle()
			if i == a.defaultModelDialog.Cursor {
				cursor = "› "
				rowStyle = rowStyle.Foreground(style.Color("86")).Bold(true)
			}
			marker := "  "
			// The default flow marks the persisted default; the session
			// flow marks what this process is running right now.
			currentProvider, currentModel := a.settings.DefaultProvider, a.settings.DefaultModel
			if a.defaultModelDialog.Target == defaultModelTargetSession {
				currentProvider = a.activeProviderName()
				if a.model != nil {
					currentModel = a.model.ID
				}
			}
			if a.defaultModelDialog.View == defaultModelViewProvider && id == currentProvider {
				marker = "* "
			}
			if a.defaultModelDialog.View == defaultModelViewModel && id == currentModel {
				marker = "* "
			}
			lines = append(lines, rowStyle.Render(cursor+marker+id))
		}
		if len(a.defaultModelDialog.Filtered) > limit {
			lines = append(lines, "", statusStyle.Render(a.translator.Text(i18n.MsgModelDialogShowing, start+1, end, len(a.defaultModelDialog.Filtered))))
		}
	}
	if a.defaultModelDialog.Error != "" {
		lines = append(lines, "", errorStyle.Render(a.defaultModelDialog.Error))
	}
	lines = append(lines, "", a.translator.Text(i18n.MsgDefaultModelFooter))
	return modelDialogStyle.Width(width).Render(strings.Join(lines, "\n"))
}

func buildDefaultModelSettingsFrom(base *config.Settings, providerID, modelID string) *config.Settings {
	next := *base
	next.DefaultProvider = providerID
	next.DefaultModel = modelID
	return &next
}

// createModelRuntime validates a provider/model selection through the shared
// provider factory and returns the runtime-patched settings beside the created
// provider and model. The persisted-default flow and the in-process /model
// flow both go through it and differ only in what happens afterwards.
func createModelRuntime(base *config.Settings, providerID, modelID string) (*config.Settings, provider.Provider, *provider.Model, error) {
	patched := buildDefaultModelSettingsFrom(base, providerID, modelID)
	p, m, err := providerfactory.Create(patched, providerID, modelID)
	if err != nil {
		return nil, nil, nil, err
	}
	return patched, p, m, nil
}

// applyRuntimeModel installs the provider/model into the running app and
// restarts the agent so the next message uses them. Every model switch —
// dialog confirm or /model <id> — lands here; persistence is the callers'
// decision.
func (a *App) applyRuntimeModel(providerID string, p provider.Provider, m *provider.Model) {
	a.provider = p
	a.providerName = providerID
	a.model = m
	a.syncAgentManagerRuntime()
	a.resetAgent(fmt.Errorf("model changed"))
}

// saveSessionModel applies a provider/model choice for this process only: the
// same factory validation and runtime switch as saveDefaultModel, but nothing
// is written to settings.json.
func (a *App) saveSessionModel(providerID, modelID string) {
	_, p, m, err := createModelRuntime(a.settings, providerID, modelID)
	if err != nil {
		a.defaultModelDialog.Error = a.translator.Text(i18n.MsgDefaultModelValidationFailed, err)
		a.scheduleRender()
		return
	}
	a.applyRuntimeModel(providerID, p, m)
	a.closeDefaultModelDialog()
	a.addCommandStatus(a.translator.Text(i18n.MsgModelSessionSwitched, providerID, modelID))
	a.chainThinkAfterModel("")
}

func (a *App) saveDefaultModel(scope, providerID, modelID string) {
	sparse, err := loadDefaultModelSettings(scope)
	if err != nil {
		a.defaultModelDialog.Error = a.translator.Text(i18n.MsgDefaultModelLoadFailed, scope, err)
		a.scheduleRender()
		return
	}
	nextScoped := buildDefaultModelSettingsFrom(sparse, providerID, modelID)

	runtimePatched, p, m, err := createModelRuntime(a.settings, providerID, modelID)
	if err != nil {
		a.defaultModelDialog.Error = a.translator.Text(i18n.MsgDefaultModelValidationFailed, err)
		a.scheduleRender()
		return
	}
	if err := saveDefaultModelSettings(scope, nextScoped); err != nil {
		a.defaultModelDialog.Error = a.translator.Text(i18n.MsgDefaultModelSaveFailed, scope, err)
		a.scheduleRender()
		return
	}

	a.settings = runtimePatched
	a.applyRuntimeModel(providerID, p, m)
	a.closeDefaultModelDialog()
	a.addCommandStatus(a.translator.Text(i18n.MsgDefaultModelSaved, scope, providerID, modelID))
	a.chainThinkAfterModel(scope)
}

// chainThinkAfterModel continues a completed model change into the /think
// flow: /model and /defaultModel both pick a thinking level right after the
// model. persistScope is the settings scope the confirmed level is saved to;
// empty keeps it in this process, matching /model's in-memory semantics.
func (a *App) chainThinkAfterModel(persistScope string) {
	if a.isThinking || !a.thinkingLevelSupported() {
		return
	}
	a.openThinkDialog()
	a.thinkPersistScope = persistScope
}

func loadDefaultModelSettings(scope string) (*config.Settings, error) {
	switch scope {
	case "global":
		return config.LoadGlobalSettingsSparse()
	default:
		return config.LoadProjectSettingsSparse()
	}
}

func saveDefaultModelSettings(scope string, s *config.Settings) error {
	switch scope {
	case "global":
		return config.SaveGlobalSettings(s)
	default:
		return config.SaveProjectSettings(s)
	}
}

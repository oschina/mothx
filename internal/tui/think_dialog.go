package tui

import (
	"fmt"
	"strings"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/style"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type thinkDialogState struct {
	Open    bool
	Cursor  int
	Current string
}

var thinkLevels = []provider.ThinkingLevel{
	provider.ThinkingOff,
	provider.ThinkingMinimal,
	provider.ThinkingLow,
	provider.ThinkingMedium,
	provider.ThinkingHigh,
	provider.ThinkingXHigh,
	provider.ThinkingMax,
}

func (a *App) thinkingLevelSupported() bool {
	if a == nil || a.model == nil {
		return false
	}
	return a.model.Reasoning
}

// effectiveThinkingLevel returns the level the next build will use. A persisted
// session entry is authoritative; before any Runtime/session exists the adapter
// keeps a local draft that the first bind can apply.
func (a *App) effectiveThinkingLevel() provider.ThinkingLevel {
	if a == nil {
		return provider.ThinkingMedium
	}
	if a.session != nil {
		if entry, ok := a.session.GetLatestThinkingLevelChange(); ok {
			if level, err := agentruntime.ValidateThinkingLevel(entry.ThinkingLevel); err == nil {
				return level
			}
		}
	}
	if a.runtime != nil {
		if _, _, _, _, level := a.runtime.ConfigSnapshot(); level != "" {
			return level
		}
	}
	if a.thinkingLevel != "" {
		return a.thinkingLevel
	}
	if a.settings != nil {
		if level := strings.TrimSpace(a.settings.DefaultThinkingLevel); level != "" {
			return provider.ThinkingLevel(level)
		}
	}
	return provider.ThinkingMedium
}

func (a *App) openThinkDialog() {
	if !a.thinkingLevelSupported() {
		a.addCommandError(a.translator.Text(i18n.MsgThinkDialogUnavailable))
		return
	}
	current := a.effectiveThinkingLevel()
	cursor := 0
	for i, level := range thinkLevels {
		if level == current {
			cursor = i
			break
		}
	}
	a.thinkDialog = thinkDialogState{Open: true, Cursor: cursor, Current: string(current)}
	// Standalone /think never persists defaults; a chained flow opts in below.
	a.thinkPersistScope = ""
	a.input = a.input.Blur()
	a.scheduleRender()
}

func (a *App) closeThinkDialog() {
	a.thinkDialog = thinkDialogState{}
	a.thinkPersistScope = ""
	a.input = a.input.Focus()
	a.scheduleRender()
}

func (a *App) moveThinkCursor(delta int) {
	if len(thinkLevels) == 0 {
		return
	}
	a.thinkDialog.Cursor += delta
	if a.thinkDialog.Cursor < 0 {
		a.thinkDialog.Cursor = len(thinkLevels) - 1
	}
	if a.thinkDialog.Cursor >= len(thinkLevels) {
		a.thinkDialog.Cursor = 0
	}
	a.scheduleRender()
}

func (a *App) confirmThinkDialog() {
	if !a.thinkDialog.Open || len(thinkLevels) == 0 {
		return
	}
	level := string(thinkLevels[a.thinkDialog.Cursor])
	if err := a.applyThinkingLevelSelection(level); err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgCommandThinkingLevelFailed, err))
		a.closeThinkDialog()
		return
	}
	a.commitChainedThink(level)
	a.restartForThinkingLevelChange()
	a.addCommandStatus(a.translator.Text(i18n.MsgCommandThinkingLevelSwitched, strings.ToUpper(level)))
	a.closeThinkDialog()
}

// commitChainedThink persists the confirmed level when the /think flow was
// chained from /defaultModel: the level becomes the scoped settings default
// beside the provider/model default. The /model chain and the standalone
// /think command leave settings.json untouched.
func (a *App) commitChainedThink(level string) {
	scope := a.thinkPersistScope
	a.thinkPersistScope = ""
	if scope == "" {
		return
	}
	sparse, err := loadDefaultModelSettings(scope)
	if err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgDefaultModelLoadFailed, scope, err))
		return
	}
	sparse.DefaultThinkingLevel = level
	if err := saveDefaultModelSettings(scope, sparse); err != nil {
		a.addCommandError(a.translator.Text(i18n.MsgDefaultModelSaveFailed, scope, err))
		return
	}
	a.settings.DefaultThinkingLevel = level
}

// applyThinkingLevelSelection is the adapter's only thinking-level write path.
// The shared Runtime owns persistence and the replay entry; an adapter-local
// draft is used only before a session/Runtime exists.
func (a *App) applyThinkingLevelSelection(value string) error {
	level, err := agentruntime.ValidateThinkingLevel(value)
	if err != nil {
		return fmt.Errorf("%s", a.translator.Text(i18n.MsgCommandInvalidThinkingLevel))
	}
	if !a.thinkingLevelSupported() {
		return fmt.Errorf("%s", a.translator.Text(i18n.MsgThinkDialogUnavailable))
	}
	if a.runtime != nil {
		if err := a.runtime.SetThinkingLevel(string(level)); err != nil {
			return err
		}
	}
	a.thinkingLevel = level
	return nil
}

// restartForThinkingLevelChange invalidates the cached Agent so the next turn
// is built with the new level. An active run is aborted explicitly, matching
// the mode/selection semantics that require a rebuild.
func (a *App) restartForThinkingLevelChange() {
	if a.isThinking && a.agent != nil {
		a.pendingAbortReason = "thinking level change"
		a.abortAndResetAgent("thinking level changed")
		a.clearQueuedInput()
		a.isThinking = false
		a.finishRequestTimer()
		a.addCommandStatus(a.translator.Text(i18n.MsgThinkingChangeAborted))
		return
	}
	a.resetAgent(fmt.Errorf("thinking level changed"))
}

func (a *App) handleThinkKey(msg mothxui.KeyMsg) (bool, mothxui.Cmd) {
	if !a.thinkDialog.Open {
		return false, nil
	}

	switch msg.Type {
	case mothxui.KeyCtrlC:
		a.closeThinkDialog()
		return true, nil
	case mothxui.KeyEsc:
		a.closeThinkDialog()
		return true, nil
	case mothxui.KeyUp:
		a.moveThinkCursor(-1)
		return true, nil
	case mothxui.KeyDown:
		a.moveThinkCursor(1)
		return true, nil
	case mothxui.KeyEnter:
		a.confirmThinkDialog()
		return true, nil
	default:
		// The dialog is a single-select list; swallow unrelated keys so they
		// cannot leak into the blurred composer.
		return true, nil
	}
}

func (a *App) renderThinkDialog() string {
	if !a.thinkDialog.Open {
		return ""
	}
	width := a.width - 4
	if width < 50 {
		width = 50
	}
	if width > 100 {
		width = 100
	}

	var lines []string
	lines = append(lines, a.translator.Text(i18n.MsgThinkDialogTitle))
	lines = append(lines, "")

	for i, level := range thinkLevels {
		value := string(level)
		cursor := "  "
		rowStyle := style.NewStyle()
		if i == a.thinkDialog.Cursor {
			cursor = "› "
			rowStyle = rowStyle.Foreground(style.Color("86")).Bold(true)
		}
		marker := "  "
		if value == a.thinkDialog.Current {
			marker = "* "
		}
		lines = append(lines, rowStyle.Render(cursor+marker+value))
	}

	lines = append(lines, "")
	lines = append(lines, a.translator.Text(i18n.MsgThinkDialogHint))

	return modelDialogStyle.Width(width).Render(strings.Join(lines, "\n"))
}

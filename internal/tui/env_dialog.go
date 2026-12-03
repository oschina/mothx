package tui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/tui/components/editor"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type envDialogState struct {
	Open       bool
	Cursor     int
	Editing    string
	InputMode  string // key or value
	Vars       map[string]string
	Error      string
	Notice     string
	LoadFailed bool // env.json could not be read/parsed; saving is disabled
}

func (a *App) openEnvDialog() {
	if a.isThinking {
		a.addCommandError(a.translator.Text(i18n.MsgCommandRunningCannotOpen, "/env"))
		return
	}
	cfg, err := config.LoadEnvWithError()
	if err != nil {
		// Never treat an unreadable/corrupt file as an empty configuration:
		// saving from this state would destroy the existing env.json.
		a.envDialog = envDialogState{Open: true, LoadFailed: true, Vars: map[string]string{}, Error: a.translator.Text(i18n.MsgEnvDialogLoadFailed, err)}
		a.input = a.input.Blur()
		a.scheduleRender()
		return
	}
	a.envDialog = envDialogState{Open: true, Vars: cfg.List()}
	a.input = a.input.Blur()
	a.scheduleRender()
}

func (a *App) closeEnvDialog() {
	a.envDialog = envDialogState{}
	a.envInput = editor.Model{}
	a.input = a.input.Focus()
	a.scheduleRender()
}

func (a *App) envKeys() []string {
	keys := make([]string, 0, len(a.envDialog.Vars))
	for key := range a.envDialog.Vars {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (a *App) startEnvInput(mode, key, value string) {
	a.envDialog.InputMode, a.envDialog.Editing, a.envDialog.Error = mode, key, ""
	placeholder := a.translator.Text(i18n.MsgEnvDialogNamePlaceholder)
	if mode == "value" {
		placeholder = a.translator.Text(i18n.MsgEnvDialogValuePlaceholder)
	}
	a.envInput = editor.New(max(20, a.width-8)).SetPlaceholder(placeholder).SetMaxLines(1).SetValue(value).Focus()
	a.scheduleRender()
}

func (a *App) handleEnvKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	if !a.envDialog.Open {
		return false, nil
	}
	if a.envDialog.InputMode != "" {
		switch msg.Type {
		case tea.KeyEsc:
			a.envDialog.InputMode = ""
			a.envDialog.Error = ""
			a.scheduleRender()
			return true, nil
		case tea.KeyEnter:
			value := a.envInput.Value()
			if a.envDialog.InputMode == "key" {
				key := strings.TrimSpace(value)
				if key == "" || strings.ContainsAny(key, "=\x00\r\n") {
					a.envDialog.Error = a.translator.Text(i18n.MsgEnvDialogInvalidName)
					return true, nil
				}
				a.envDialog.Vars[key] = ""
				a.startEnvInput("value", key, "")
			} else {
				a.envDialog.Vars[a.envDialog.Editing] = value
				a.envDialog.InputMode, a.envDialog.Editing = "", ""
				a.scheduleRender()
			}
			return true, nil
		default:
			var cmd tea.Cmd
			a.envInput, cmd = a.envInput.Update(msg)
			a.scheduleRender()
			return true, cmd
		}
	}
	switch msg.Type {
	case tea.KeyCtrlC:
		a.closeEnvDialog()
		return true, nil
	case tea.KeyEsc:
		a.closeEnvDialog()
		return true, nil
	case tea.KeyUp:
		a.moveEnvCursor(-1)
	case tea.KeyDown:
		a.moveEnvCursor(1)
	case tea.KeyRunes:
		if a.envDialog.LoadFailed && msg.String() == "r" {
			a.rebuildEnvAfterBackup()
		}
	case tea.KeyBackspace, tea.KeyDelete:
		if a.envDialog.LoadFailed {
			return true, nil
		}
		keys := a.envKeys()
		if a.envDialog.Cursor < len(keys) {
			delete(a.envDialog.Vars, keys[a.envDialog.Cursor])
			a.moveEnvCursor(0)
		}
	case tea.KeyEnter:
		if a.envDialog.LoadFailed {
			a.envDialog.Error = a.translator.Text(i18n.MsgEnvDialogLoadFailedAction)
			return true, nil
		}
		keys := a.envKeys()
		switch {
		case a.envDialog.Cursor < len(keys):
			key := keys[a.envDialog.Cursor]
			a.startEnvInput("value", key, a.envDialog.Vars[key])
		case a.envDialog.Cursor == len(keys):
			a.startEnvInput("key", "", "")
		default:
			if err := (&config.EnvConfig{Vars: a.envDialog.Vars}).Save(); err != nil {
				a.envDialog.Error = a.translator.Text(i18n.MsgEnvDialogSaveFailed, err)
				return true, nil
			}
			a.closeEnvDialog()
		}
	}
	return true, nil
}

// rebuildEnvAfterBackup implements the explicit recovery path for a corrupt or
// unreadable env.json: back the file aside, then start from an empty, saveable
// draft. The original file is never overwritten without a successful load.
func (a *App) rebuildEnvAfterBackup() {
	backup, err := config.BackupEnvForRebuild()
	if err != nil {
		a.envDialog.Error = a.translator.Text(i18n.MsgEnvDialogBackupFailed, err)
		a.scheduleRender()
		return
	}
	a.envDialog.Vars = map[string]string{}
	a.envDialog.LoadFailed = false
	a.envDialog.Error = ""
	a.envDialog.Cursor = 0
	a.envDialog.Notice = a.translator.Text(i18n.MsgEnvDialogRebuilt, backup)
	a.scheduleRender()
}

func (a *App) moveEnvCursor(delta int) {
	max := len(a.envKeys()) + 1
	a.envDialog.Cursor += delta
	if a.envDialog.Cursor < 0 {
		a.envDialog.Cursor = max
	}
	if a.envDialog.Cursor > max {
		a.envDialog.Cursor = 0
	}
	a.scheduleRender()
}

func (a *App) renderEnvDialog() string {
	if !a.envDialog.Open {
		return ""
	}
	keys := a.envKeys()
	lines := []string{a.translator.Text(i18n.MsgEnvDialogTitle), ""}
	if a.envDialog.InputMode != "" {
		prompt := a.translator.Text(i18n.MsgEnvDialogNamePrompt)
		if a.envDialog.InputMode == "value" {
			prompt = a.translator.Text(i18n.MsgEnvDialogValuePrompt, a.envDialog.Editing)
		}
		lines = append(lines, prompt, a.envInput.View(), "", statusStyle.Render(a.translator.Text(i18n.MsgEnvDialogInputHint)))
	} else {
		for i, key := range keys {
			prefix := "  "
			if i == a.envDialog.Cursor {
				prefix = "▸ "
			}
			lines = append(lines, prefix+key+" = "+a.envDialog.Vars[key])
		}
		prefix := "  "
		if a.envDialog.Cursor == len(keys) {
			prefix = "▸ "
		}
		lines = append(lines, prefix+a.translator.Text(i18n.MsgEnvDialogAdd))
		prefix = "  "
		if a.envDialog.Cursor == len(keys)+1 {
			prefix = "▸ "
		}
		lines = append(lines, prefix+a.translator.Text(i18n.MsgEnvDialogDone))
		if a.envDialog.LoadFailed {
			lines = append(lines, "", statusStyle.Render(a.translator.Text(i18n.MsgEnvDialogLoadFailedHint)))
		} else {
			lines = append(lines, "", statusStyle.Render(a.translator.Text(i18n.MsgEnvDialogHint)))
		}
	}
	if a.envDialog.Error != "" {
		lines = append(lines, "", errorStyle.Render(a.envDialog.Error))
	}
	if a.envDialog.Notice != "" {
		lines = append(lines, "", statusStyle.Render(a.envDialog.Notice))
	}
	width := a.width - 4
	if width < 50 {
		width = 50
	}
	if width > 100 {
		width = 100
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(1, 2).Width(width).Render(strings.Join(lines, "\n"))
}

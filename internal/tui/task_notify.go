package tui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/oschina/mothx/internal/tui/i18n"
)

type taskNotificationCommand struct {
	name string
	args []string
	env  []string
}

type taskNotificationFallbackMsg struct {
	label string
}

// maybeNotifyTaskCompletion emits one terminal/desktop reminder for a
// completed, failed, or incomplete task. Explicit cancellation is skipped:
// the person asked for the stop and is already present.
func (a *App) maybeNotifyTaskCompletion(status string) {
	if a == nil || a.shuttingDown || !a.effectiveSettings().IsTaskNotificationsEnabled() {
		return
	}
	normalized := normalizeTaskNotificationStatus(status)
	if normalized == "" {
		return
	}
	out := a.title.out
	if out == nil {
		return
	}
	label := a.translator.Text(taskNotificationMessageID(normalized))
	if label == "" {
		return
	}
	label = sanitizeTaskNotificationText(label)
	if label == "" {
		label = "MothX"
	}
	lookup := a.taskNotificationLookup
	if lookup == nil {
		lookup = findSystemTaskNotification
	}
	if command, ok := lookup(label); ok {
		run := a.taskNotificationRun
		if run == nil {
			run = runTaskNotificationCommand
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			if err := run(ctx, command); err != nil {
				a.queueTerminalTaskNotificationFallback(label)
			}
		}()
		return
	}
	a.writeTerminalTaskNotification(label)
}

func (a *App) writeTerminalTaskNotification(label string) {
	if a == nil || a.shuttingDown || a.title.out == nil {
		return
	}
	_, _ = io.WriteString(a.title.out, taskNotificationSequence(label, os.Getenv))
}

func (a *App) queueTerminalTaskNotificationFallback(label string) {
	if a == nil {
		return
	}
	if a.taskNotificationFallback != nil {
		a.taskNotificationFallback(label)
		return
	}
	if a.program != nil {
		a.program.Send(taskNotificationFallbackMsg{label: label})
	}
}

func findSystemTaskNotification(label string) (taskNotificationCommand, bool) {
	return findSystemTaskNotificationFor(runtime.GOOS, label, os.Getenv, exec.LookPath)
}

// findSystemTaskNotificationFor prefers the platform's desktop notification
// utility over terminal escape sequences. Each command receives text as an
// argument or environment variable instead of a shell command line, so task
// labels cannot inject shell syntax.
func findSystemTaskNotificationFor(goos, label string, getenv func(string) string, lookPath func(string) (string, error)) (taskNotificationCommand, bool) {
	label = sanitizeTaskNotificationText(label)
	if label == "" {
		label = "MothX"
	}
	switch goos {
	case "darwin":
		if path, err := lookPath("osascript"); err == nil {
			return taskNotificationCommand{
				name: path,
				args: []string{
					"-e", "on run argv",
					"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
					"-e", "end run",
					"MothX", label,
				},
			}, true
		}
		return taskNotificationCommand{}, false
	case "windows":
		for _, candidate := range []string{"powershell.exe", "pwsh"} {
			if path, err := lookPath(candidate); err == nil {
				return taskNotificationCommand{
					name: path,
					args: []string{"-NoProfile", "-NonInteractive", "-Command", windowsTaskNotificationScript},
					env: []string{
						"MOTHX_NOTIFY_TITLE=MothX",
						"MOTHX_NOTIFY_BODY=" + label,
					},
				}, true
			}
		}
		return taskNotificationCommand{}, false
	case "plan9", "js", "wasip1":
		return taskNotificationCommand{}, false
	default:
		if strings.TrimSpace(getenv("DISPLAY")) == "" && strings.TrimSpace(getenv("WAYLAND_DISPLAY")) == "" {
			return taskNotificationCommand{}, false
		}
		if path, err := lookPath("notify-send"); err == nil {
			return taskNotificationCommand{
				name: path,
				args: []string{"--app-name=MothX", "--urgency=normal", "MothX", label},
			}, true
		}
		if path, err := lookPath("kdialog"); err == nil {
			return taskNotificationCommand{
				name: path,
				args: []string{"--title", "MothX", "--passivepopup", label, "4"},
			}, true
		}
		if path, err := lookPath("zenity"); err == nil {
			return taskNotificationCommand{
				name: path,
				args: []string{"--notification", "--text=MothX: " + label},
			}, true
		}
		return taskNotificationCommand{}, false
	}
}

func runTaskNotificationCommand(ctx context.Context, command taskNotificationCommand) error {
	cmd := exec.CommandContext(ctx, command.name, command.args...)
	if len(command.env) > 0 {
		overridden := make(map[string]struct{}, len(command.env))
		for _, entry := range command.env {
			if key, _, ok := strings.Cut(entry, "="); ok {
				overridden[key] = struct{}{}
			}
		}
		env := make([]string, 0, len(os.Environ())+len(command.env))
		for _, entry := range os.Environ() {
			if key, _, ok := strings.Cut(entry, "="); ok {
				if _, replace := overridden[key]; replace {
					continue
				}
			}
			env = append(env, entry)
		}
		cmd.Env = append(env, command.env...)
	}
	return cmd.Run()
}

// windowsTaskNotificationScript uses the built-in WinForms NotifyIcon balloon
// (surfaced as a system notification by Windows 10/11). Title and body arrive
// through environment variables so no value is interpolated into PowerShell
// source text.
const windowsTaskNotificationScript = `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.BalloonTipTitle = $env:MOTHX_NOTIFY_TITLE; $n.BalloonTipText = $env:MOTHX_NOTIFY_BODY; $n.Visible = $true; $n.ShowBalloonTip(5000); Start-Sleep -Milliseconds 3500; $n.Dispose()`

func taskNotificationMessageID(status string) i18n.MessageID {
	switch status {
	case "completed":
		return i18n.MsgTaskNotificationCompleted
	case "failed":
		return i18n.MsgTaskNotificationFailed
	default:
		return i18n.MsgTaskNotificationIncomplete
	}
}

func normalizeTaskNotificationStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "success", "end_turn", "end-turn":
		return "completed"
	case "failed", "failure", "error", "timed_out", "timed-out", "expired", "abandoned":
		return "failed"
	case "incomplete", "max_tokens", "max-tokens", "length", "max_output_tokens", "max-output-tokens", "refusal":
		return "incomplete"
	default:
		return ""
	}
}

// taskNotificationSequence prefers an OSC desktop notification on terminals
// that support one, and falls back to the terminal bell everywhere else.
// Multiline or control-character payloads are flattened because the terminal
// escapes are untrusted transport for localized task labels.
func taskNotificationSequence(label string, getenv func(string) string) string {
	label = sanitizeTaskNotificationText(label)
	if label == "" {
		label = "MothX"
	}
	if getenv("TMUX") == "" && getenv("STY") == "" && getenv("SCREEN") == "" {
		program := strings.ToLower(strings.TrimSpace(getenv("TERM_PROGRAM")))
		termName := strings.ToLower(strings.TrimSpace(getenv("TERM")))
		switch {
		case program == "iterm.app" || strings.EqualFold(strings.TrimSpace(getenv("LC_TERMINAL")), "iTerm2"):
			return "\x1b]9;" + label + "\x07"
		case program == "wezterm" || program == "ghostty" || strings.HasPrefix(termName, "foot"):
			return "\x1b]777;notify;MothX;" + label + "\x07"
		}
	}
	return "\a"
}

func sanitizeTaskNotificationText(value string) string {
	value = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, value)
	text := strings.Join(strings.Fields(value), " ")
	runes := []rune(text)
	if len(runes) > 120 {
		return string(runes[:117]) + "..."
	}
	return text
}

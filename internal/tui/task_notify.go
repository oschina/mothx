package tui

import (
	"bytes"
	"context"
	_ "embed"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/oschina/mothx/internal/platform"
	"github.com/oschina/mothx/internal/tui/i18n"
)

const taskNotificationBrand = "MothX"

// taskNotificationLogo is the MothX brand mark shown beside a task reminder.
// It matches docs/assets/mothx-small.png.
//
//go:embed assets/mothx-small.png
var taskNotificationLogo []byte

// taskNotificationMessage is the user-visible content of one task reminder.
type taskNotificationMessage struct {
	Title string // session title, or the product name before one exists
	Body  string // localized outcome, such as "Task completed"
}

type taskNotificationCommand struct {
	name string
	args []string
	env  []string
}

type taskNotificationFallbackMsg struct {
	message taskNotificationMessage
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
	if a.title.out == nil {
		return
	}
	body := sanitizeTaskNotificationText(a.translator.Text(taskNotificationMessageID(normalized)))
	if body == "" {
		body = taskNotificationBrand
	}
	message := taskNotificationMessage{
		Title: a.taskNotificationTitle(),
		Body:  body,
	}
	lookup := a.taskNotificationLookup
	if lookup == nil {
		lookup = findSystemTaskNotification
	}
	if command, ok := lookup(message); ok {
		run := a.taskNotificationRun
		if run == nil {
			run = runTaskNotificationCommand
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			if err := run(ctx, command); err != nil {
				a.queueTerminalTaskNotificationFallback(message)
			}
		}()
		return
	}
	a.writeTerminalTaskNotification(message)
}

// taskNotificationTitle names the completed task. The session title is the
// same name shown in the terminal title bar; before one exists the reminder
// falls back to the product name.
func (a *App) taskNotificationTitle() string {
	if a != nil && a.session != nil {
		if info, ok := a.session.GetLatestSessionInfo(); ok {
			if title := sanitizeTaskNotificationText(info.Name); title != "" {
				return title
			}
		}
	}
	return taskNotificationBrand
}

func (a *App) writeTerminalTaskNotification(message taskNotificationMessage) {
	if a == nil || a.shuttingDown || a.title.out == nil {
		return
	}
	_, _ = io.WriteString(a.title.out, taskNotificationSequence(message.Title, message.Body, os.Getenv))
}

func (a *App) queueTerminalTaskNotificationFallback(message taskNotificationMessage) {
	if a == nil {
		return
	}
	if a.taskNotificationFallback != nil {
		a.taskNotificationFallback(message)
		return
	}
	if a.program != nil {
		a.program.Send(taskNotificationFallbackMsg{message: message})
	}
}

func findSystemTaskNotification(message taskNotificationMessage) (taskNotificationCommand, bool) {
	return findSystemTaskNotificationFor(runtime.GOOS, message, os.Getenv, exec.LookPath, func() string {
		if runtime.GOOS == "darwin" {
			// osascript has no icon option; the macOS notification uses the
			// sending application's icon.
			return ""
		}
		return writeTaskNotificationIcon(platform.CacheDir())
	})
}

// findSystemTaskNotificationFor prefers the platform's desktop notification
// utility over terminal escape sequences. Each command receives text as an
// argument or environment variable instead of a shell command line, so task
// labels cannot inject shell syntax.
func findSystemTaskNotificationFor(goos string, message taskNotificationMessage, getenv func(string) string, lookPath func(string) (string, error), notificationIcon func() string) (taskNotificationCommand, bool) {
	message = sanitizeTaskNotificationMessage(message)
	iconPath := ""
	icon := func() string {
		if notificationIcon == nil {
			return ""
		}
		if iconPath == "" {
			iconPath = notificationIcon()
		}
		return iconPath
	}
	switch goos {
	case "darwin":
		if path, err := lookPath("osascript"); err == nil {
			return taskNotificationCommand{
				name: path,
				args: []string{
					"-e", "on run argv",
					"-e", "display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)",
					"-e", "end run",
					message.Title, taskNotificationBrand, message.Body,
				},
			}, true
		}
		return taskNotificationCommand{}, false
	case "windows":
		for _, candidate := range []string{"powershell.exe", "pwsh"} {
			if path, err := lookPath(candidate); err == nil {
				env := []string{
					"MOTHX_NOTIFY_TITLE=" + message.Title,
					"MOTHX_NOTIFY_BODY=" + message.Body,
				}
				if path := icon(); path != "" {
					env = append(env, "MOTHX_NOTIFY_ICON="+path)
				}
				return taskNotificationCommand{
					name: path,
					args: []string{"-NoProfile", "-NonInteractive", "-Command", windowsTaskNotificationScript},
					env:  env,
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
			args := []string{"--app-name=" + taskNotificationBrand, "--urgency=normal"}
			if icon := icon(); icon != "" {
				args = append(args, "--icon="+icon)
			}
			args = append(args, "--", message.Title, message.Body)
			return taskNotificationCommand{name: path, args: args}, true
		}
		if path, err := lookPath("kdialog"); err == nil {
			args := make([]string, 0, 6)
			if icon := icon(); icon != "" {
				args = append(args, "--icon", icon)
			}
			args = append(args, "--title", message.Title, "--passivepopup", message.Body, "4")
			return taskNotificationCommand{name: path, args: args}, true
		}
		if path, err := lookPath("zenity"); err == nil {
			args := []string{"--notification", "--text=" + message.Title + "\n" + message.Body}
			if icon := icon(); icon != "" {
				args = append(args, "--icon="+icon)
			}
			return taskNotificationCommand{name: path, args: args}, true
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

// writeTaskNotificationIcon materializes the embedded brand mark for the
// platform notification utilities, which accept an icon path rather than
// image bytes. The file lives in MothX's cache directory and is rewritten only
// when its contents drift.
func writeTaskNotificationIcon(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || len(taskNotificationLogo) == 0 {
		return ""
	}
	path := filepath.Join(dir, "task-notification.png")
	if data, err := os.ReadFile(path); err == nil && bytes.Equal(data, taskNotificationLogo) {
		return path
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	if err := os.WriteFile(path, taskNotificationLogo, 0o600); err != nil {
		return ""
	}
	return path
}

// windowsTaskNotificationScript uses the built-in WinForms NotifyIcon balloon
// (surfaced as a system notification by Windows 10/11). Title, body and icon
// arrive through environment variables so no value is interpolated into
// PowerShell source text. When the logo file cannot be loaded the balloon
// falls back to the stock information icon.
const windowsTaskNotificationScript = `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $n = New-Object System.Windows.Forms.NotifyIcon; $b = $null; if ($env:MOTHX_NOTIFY_ICON -and (Test-Path -LiteralPath $env:MOTHX_NOTIFY_ICON)) { $b = [System.Drawing.Bitmap]::FromFile($env:MOTHX_NOTIFY_ICON); $n.Icon = [System.Drawing.Icon]::FromHandle($b.GetHicon()) } else { $n.Icon = [System.Drawing.SystemIcons]::Information }; $n.BalloonTipTitle = $env:MOTHX_NOTIFY_TITLE; $n.BalloonTipText = $env:MOTHX_NOTIFY_BODY; $n.Visible = $true; $n.ShowBalloonTip(5000); Start-Sleep -Milliseconds 3500; $n.Dispose()`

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
// escapes are untrusted transport for localized task labels and session
// titles.
func taskNotificationSequence(title, body string, getenv func(string) string) string {
	message := sanitizeTaskNotificationMessage(taskNotificationMessage{Title: title, Body: body})
	title, body = message.Title, message.Body
	if getenv("TMUX") == "" && getenv("STY") == "" && getenv("SCREEN") == "" {
		program := strings.ToLower(strings.TrimSpace(getenv("TERM_PROGRAM")))
		termName := strings.ToLower(strings.TrimSpace(getenv("TERM")))
		switch {
		case program == "iterm.app" || strings.EqualFold(strings.TrimSpace(getenv("LC_TERMINAL")), "iTerm2"):
			return "\x1b]9;" + title + " · " + body + "\x07"
		case program == "wezterm" || program == "ghostty" || strings.HasPrefix(termName, "foot"):
			return "\x1b]777;notify;" + oscTaskNotificationField(title) + ";" + oscTaskNotificationField(body) + "\x07"
		}
	}
	return "\a"
}

// oscTaskNotificationField keeps a value inside its OSC 777 field; the
// semicolon separates title and body.
func oscTaskNotificationField(value string) string {
	return strings.ReplaceAll(value, ";", " ")
}

func sanitizeTaskNotificationMessage(message taskNotificationMessage) taskNotificationMessage {
	message.Title = sanitizeTaskNotificationText(message.Title)
	message.Body = sanitizeTaskNotificationText(message.Body)
	if message.Title == "" {
		message.Title = taskNotificationBrand
	}
	if message.Body == "" {
		message.Body = taskNotificationBrand
	}
	return message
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

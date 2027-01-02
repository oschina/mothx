package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func newTaskNotificationTestApp(t *testing.T, enabled bool) (*App, *strings.Builder) {
	t.Helper()
	a := newInterruptTestApp(t)
	if !enabled {
		off := false
		a.settings.TaskNotifications = &off
	}
	var out strings.Builder
	a.title = terminalTitle{out: &out}
	a.taskNotificationLookup = func(taskNotificationMessage) (taskNotificationCommand, bool) {
		return taskNotificationCommand{}, false
	}
	return a, &out
}

func TestTaskNotificationDefaultsOnAndSkipsCancellation(t *testing.T) {
	a, out := newTaskNotificationTestApp(t, true)
	a.handleAgentEvent(agent.Event{Type: agent.EventRunFinished, Status: agent.TaskSuccess})
	if out.Len() == 0 {
		t.Fatal("successful task did not emit a terminal reminder")
	}

	out.Reset()
	a.handleAgentEvent(agent.Event{Type: agent.EventRunFinished, Status: agent.TaskCanceled})
	if out.Len() != 0 {
		t.Fatalf("cancelled task emitted a reminder: %q", out.String())
	}

	legacyDone, legacyDoneOut := newTaskNotificationTestApp(t, true)
	legacyDone.handleAgentEvent(agent.Event{Type: agent.EventDone})
	if legacyDoneOut.Len() == 0 {
		t.Fatal("legacy EventDone did not emit a reminder")
	}
	legacyError, legacyErrorOut := newTaskNotificationTestApp(t, true)
	legacyError.handleAgentEvent(agent.Event{Type: agent.EventError, Error: assertError("boom")})
	if legacyErrorOut.Len() == 0 {
		t.Fatal("legacy EventError did not emit a reminder")
	}
}

func TestTaskNotificationSwitchDisablesReminder(t *testing.T) {
	a, out := newTaskNotificationTestApp(t, false)
	a.handleAgentEvent(agent.Event{Type: agent.EventRunFinished, Status: agent.TaskFailed})
	if out.Len() != 0 {
		t.Fatalf("disabled task notifications still emitted: %q", out.String())
	}
}

func TestTaskNotificationSequenceAndSanitization(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "TERM_PROGRAM":
			return "iTerm.app"
		}
		return ""
	}
	if got := taskNotificationSequence("修复\n构建", "任务\n完成\x07", env); got != "\x1b]9;修复 构建 · 任务 完成\x07" {
		t.Fatalf("iTerm notification = %q", got)
	}
	wez := func(key string) string {
		if key == "TERM_PROGRAM" {
			return "WezTerm"
		}
		return ""
	}
	if got := taskNotificationSequence("Fix build", "Task failed", wez); got != "\x1b]777;notify;Fix build;Task failed\x07" {
		t.Fatalf("WezTerm notification = %q", got)
	}
	if got := taskNotificationSequence("Fix;build", "Task failed", wez); got != "\x1b]777;notify;Fix build;Task failed\x07" {
		t.Fatalf("WezTerm notification with separator = %q", got)
	}
	plain := func(string) string { return "" }
	if got := taskNotificationSequence("Fix build", "Task failed", plain); got != "\a" {
		t.Fatalf("fallback notification = %q", got)
	}
}

func TestSystemTaskNotificationSelection(t *testing.T) {
	look := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, want := range names {
				if name == want {
					return "/usr/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	message := taskNotificationMessage{Title: "Fix build", Body: "Task completed"}
	icon := func() string { return "/tmp/mothx-notify.png" }

	mac, ok := findSystemTaskNotificationFor("darwin", message, env(nil), look("osascript"), icon)
	joined := strings.Join(mac.args, " ")
	if !ok || mac.name != "/usr/bin/osascript" || !strings.Contains(joined, "display notification") || !strings.Contains(joined, "subtitle") {
		t.Fatalf("darwin command = %#v", mac)
	}
	if !containsArg(mac.args, message.Title) || !containsArg(mac.args, taskNotificationBrand) || !containsArg(mac.args, message.Body) {
		t.Fatalf("darwin notification lost its title or body: %#v", mac.args)
	}

	linux, ok := findSystemTaskNotificationFor("linux", message, env(map[string]string{"DISPLAY": ":0"}), look("notify-send"), icon)
	if !ok || linux.name != "/usr/bin/notify-send" {
		t.Fatalf("linux notify-send command = %#v", linux)
	}
	if !containsArg(linux.args, "--icon=/tmp/mothx-notify.png") || !containsArg(linux.args, message.Title) || !containsArg(linux.args, message.Body) {
		t.Fatalf("linux notify-send args = %#v", linux.args)
	}
	if _, ok := findSystemTaskNotificationFor("linux", message, env(nil), look("notify-send"), icon); ok {
		t.Fatal("headless linux without DISPLAY/WAYLAND_DISPLAY must use terminal fallback")
	}
	kde, ok := findSystemTaskNotificationFor("linux", message, env(map[string]string{"WAYLAND_DISPLAY": "wayland-0"}), look("kdialog"), icon)
	if !ok || kde.name != "/usr/bin/kdialog" || !containsArg(kde.args, "--icon") || !containsArg(kde.args, "/tmp/mothx-notify.png") || !containsArg(kde.args, message.Title) {
		t.Fatalf("linux kdialog command = %#v", kde)
	}
	zenity, ok := findSystemTaskNotificationFor("linux", message, env(map[string]string{"DISPLAY": ":0"}), look("zenity"), icon)
	if !ok || zenity.name != "/usr/bin/zenity" || !containsArg(zenity.args, "--icon=/tmp/mothx-notify.png") {
		t.Fatalf("linux zenity command = %#v", zenity)
	}
	if _, ok := findSystemTaskNotificationFor("linux", message, env(map[string]string{"DISPLAY": ":0"}), look(), icon); ok {
		t.Fatal("linux without a notifier utility must use terminal fallback")
	}

	windows, ok := findSystemTaskNotificationFor("windows", message, env(nil), look("powershell.exe"), icon)
	if !ok || windows.name != "/usr/bin/powershell.exe" || len(windows.env) != 3 {
		t.Fatalf("windows command = %#v", windows)
	}
	if !containsArg(windows.env, "MOTHX_NOTIFY_TITLE=Fix build") || !containsArg(windows.env, "MOTHX_NOTIFY_BODY=Task completed") || !containsArg(windows.env, "MOTHX_NOTIFY_ICON=/tmp/mothx-notify.png") {
		t.Fatalf("windows notification env = %#v", windows.env)
	}
	if _, ok := findSystemTaskNotificationFor("windows", message, env(nil), look(), icon); ok {
		t.Fatal("windows without PowerShell must use terminal fallback")
	}
}

func containsArg(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestTaskNotificationUsesSystemCommandAndFallsBackOnFailure(t *testing.T) {
	a, out := newTaskNotificationTestApp(t, true)
	ran := make(chan taskNotificationCommand, 1)
	fallback := make(chan taskNotificationMessage, 1)
	a.taskNotificationLookup = func(message taskNotificationMessage) (taskNotificationCommand, bool) {
		return taskNotificationCommand{name: "notify-send", args: []string{message.Title, message.Body}}, true
	}
	a.taskNotificationRun = func(_ context.Context, command taskNotificationCommand) error {
		ran <- command
		return errors.New("notification service unavailable")
	}
	a.taskNotificationFallback = func(message taskNotificationMessage) { fallback <- message }

	a.maybeNotifyTaskCompletion("completed")
	select {
	case command := <-ran:
		if command.name != "notify-send" {
			t.Fatalf("system command = %#v", command)
		}
	case <-time.After(time.Second):
		t.Fatal("system notification command did not run")
	}
	select {
	case message := <-fallback:
		if message.Title != "MothX" || message.Body != "Task completed" {
			t.Fatalf("fallback message = %#v", message)
		}
	case <-time.After(time.Second):
		t.Fatal("failed system notification did not fall back to the terminal")
	}
	if out.Len() != 0 {
		t.Fatalf("system path wrote terminal sequence directly: %q", out.String())
	}
}

func TestTaskNotificationSystemSuccessSkipsTerminalFallback(t *testing.T) {
	a, out := newTaskNotificationTestApp(t, true)
	done := make(chan struct{})
	a.taskNotificationLookup = func(message taskNotificationMessage) (taskNotificationCommand, bool) {
		return taskNotificationCommand{name: "notify-send", args: []string{message.Title, message.Body}}, true
	}
	a.taskNotificationRun = func(context.Context, taskNotificationCommand) error {
		close(done)
		return nil
	}
	fallback := make(chan taskNotificationMessage, 1)
	a.taskNotificationFallback = func(message taskNotificationMessage) { fallback <- message }

	a.maybeNotifyTaskCompletion("failed")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("system notification command did not run")
	}
	select {
	case message := <-fallback:
		t.Fatalf("successful system notification fell back to terminal: %#v", message)
	case <-time.After(50 * time.Millisecond):
	}
	if out.Len() != 0 {
		t.Fatalf("successful system notification wrote terminal sequence: %q", out.String())
	}
}

func TestTaskNotificationSettingTogglePersists(t *testing.T) {
	a, path := newSettingsToggleTestApp(t)
	a.auth.View = authViewSettingsBehavior

	a.selectSettingsFieldValue("taskNotifications")
	if a.settings.IsTaskNotificationsEnabled() {
		t.Fatal("task notifications stayed enabled after first toggle")
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatalf("parse settings: %v", err)
	}
	if enabled, ok := raw["taskNotifications"].(bool); !ok || enabled {
		t.Fatalf("persisted taskNotifications = %#v, want false", raw["taskNotifications"])
	}

	reloaded, err := config.LoadSettings()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if reloaded.IsTaskNotificationsEnabled() {
		t.Fatal("disabled task notifications reloaded as enabled")
	}

	a.settings = reloaded
	a.selectSettingsFieldValue("taskNotifications")
	if !a.settings.IsTaskNotificationsEnabled() {
		t.Fatal("task notifications stayed disabled after second toggle")
	}
}

func TestTaskNotificationBehaviorSettingIsExposed(t *testing.T) {
	a := &App{
		settings:   config.DefaultSettings(),
		translator: i18n.New(i18n.LanguageEN),
		auth:       authDialogState{Open: true, View: authViewSettingsBehavior, Mode: "settings"},
	}
	for _, option := range a.authSettingsTopLevelOptions(authViewSettingsBehavior) {
		if option.Value == "taskNotifications" {
			if option.Title != "Task Completion Notifications" {
				t.Fatalf("option title = %q", option.Title)
			}
			return
		}
	}
	t.Fatal("behavior settings missing taskNotifications")
}

func TestPollBackgroundRunEmitsTaskReminder(t *testing.T) {
	workDir := t.TempDir()
	settings := config.DefaultSettings()
	settings.SessionDir = workDir
	sess := session.New(workDir, workDir)
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	app := NewApp(nil, &provider.Model{Name: "test"}, settings, sess, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	var out strings.Builder
	app.title = terminalTitle{out: &out}
	app.taskNotificationLookup = func(taskNotificationMessage) (taskNotificationCommand, bool) {
		return taskNotificationCommand{}, false
	}
	runID := "run-background-notify"
	now := time.Now()
	if err := (agentruntime.RunStore{SessionDir: workDir}).Create(agentruntime.DurableRun{
		ID: runID, SessionID: sess.GetHeader().ID, WorkDir: workDir, Source: "channel:tui",
		Model: "model-1", Mode: "agent", Status: "completed", StartedAt: now,
	}); err != nil {
		t.Fatalf("save run: %v", err)
	}
	app.backgroundRuns = map[string]struct{}{runID: {}}
	app.pollBackgroundRuns()
	if out.Len() == 0 {
		t.Fatal("completed background run did not emit a reminder")
	}
}

func TestTaskNotificationCarriesSessionTitleAndLogo(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("TMUX", "")
	t.Setenv("STY", "")
	t.Setenv("SCREEN", "")
	workDir := t.TempDir()
	settings := config.DefaultSettings()
	settings.SessionDir = workDir
	settings.TUILang = "en"
	sess := session.New(workDir, workDir)
	if err := sess.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	if _, err := sess.AppendSessionTitle("修复构建脚本", "auto"); err != nil {
		t.Fatalf("append session title: %v", err)
	}
	app := NewApp(nil, &provider.Model{Name: "test"}, settings, sess, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	var out strings.Builder
	app.title = terminalTitle{out: &out}
	var got taskNotificationMessage
	app.taskNotificationLookup = func(message taskNotificationMessage) (taskNotificationCommand, bool) {
		got = message
		return taskNotificationCommand{}, false
	}
	app.maybeNotifyTaskCompletion("completed")
	if got.Title != "修复构建脚本" || got.Body != "Task completed" {
		t.Fatalf("notification message = %#v", got)
	}
	if !strings.Contains(out.String(), "修复构建脚本") || !strings.Contains(out.String(), "Task completed") {
		t.Fatalf("terminal reminder lost its title or outcome: %q", out.String())
	}
}

func TestTaskNotificationIconFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTaskNotificationIcon(dir)
	if path == "" {
		t.Fatal("task notification icon path is empty")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read notification icon: %v", err)
	}
	if !bytes.Equal(data, taskNotificationLogo) {
		t.Fatal("notification icon does not match the embedded MothX logo")
	}
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatalf("corrupt notification icon: %v", err)
	}
	if again := writeTaskNotificationIcon(dir); again != path {
		t.Fatalf("icon path changed: %q != %q", again, path)
	}
	data, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(data, taskNotificationLogo) {
		t.Fatalf("stale notification icon was not rewritten: %v", err)
	}
	if got := writeTaskNotificationIcon(" "); got != "" {
		t.Fatalf("blank cache dir returned %q", got)
	}
}

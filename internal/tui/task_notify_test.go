package tui

import (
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
	a.taskNotificationLookup = func(string) (taskNotificationCommand, bool) {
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
	if got := taskNotificationSequence("任务\n完成\x07", env); got != "\x1b]9;任务 完成\x07" {
		t.Fatalf("iTerm notification = %q", got)
	}
	wez := func(key string) string {
		if key == "TERM_PROGRAM" {
			return "WezTerm"
		}
		return ""
	}
	if got := taskNotificationSequence("Task failed", wez); got != "\x1b]777;notify;MothX;Task failed\x07" {
		t.Fatalf("WezTerm notification = %q", got)
	}
	plain := func(string) string { return "" }
	if got := taskNotificationSequence("Task failed", plain); got != "\a" {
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

	mac, ok := findSystemTaskNotificationFor("darwin", "Task completed", env(nil), look("osascript"))
	if !ok || mac.name != "/usr/bin/osascript" || !strings.Contains(strings.Join(mac.args, " "), "display notification") {
		t.Fatalf("darwin command = %#v", mac)
	}

	linux, ok := findSystemTaskNotificationFor("linux", "Task completed", env(map[string]string{"DISPLAY": ":0"}), look("notify-send"))
	if !ok || linux.name != "/usr/bin/notify-send" {
		t.Fatalf("linux notify-send command = %#v", linux)
	}
	if _, ok := findSystemTaskNotificationFor("linux", "Task completed", env(nil), look("notify-send")); ok {
		t.Fatal("headless linux without DISPLAY/WAYLAND_DISPLAY must use terminal fallback")
	}
	kde, ok := findSystemTaskNotificationFor("linux", "Task completed", env(map[string]string{"WAYLAND_DISPLAY": "wayland-0"}), look("kdialog"))
	if !ok || kde.name != "/usr/bin/kdialog" {
		t.Fatalf("linux kdialog command = %#v", kde)
	}
	if _, ok := findSystemTaskNotificationFor("linux", "Task completed", env(map[string]string{"DISPLAY": ":0"}), look()); ok {
		t.Fatal("linux without a notifier utility must use terminal fallback")
	}

	windows, ok := findSystemTaskNotificationFor("windows", "Task completed", env(nil), look("powershell.exe"))
	if !ok || windows.name != "/usr/bin/powershell.exe" || len(windows.env) != 2 {
		t.Fatalf("windows command = %#v", windows)
	}
	if _, ok := findSystemTaskNotificationFor("windows", "Task completed", env(nil), look()); ok {
		t.Fatal("windows without PowerShell must use terminal fallback")
	}
}

func TestTaskNotificationUsesSystemCommandAndFallsBackOnFailure(t *testing.T) {
	a, out := newTaskNotificationTestApp(t, true)
	ran := make(chan taskNotificationCommand, 1)
	fallback := make(chan string, 1)
	a.taskNotificationLookup = func(label string) (taskNotificationCommand, bool) {
		return taskNotificationCommand{name: "notify-send", args: []string{"MothX", label}}, true
	}
	a.taskNotificationRun = func(_ context.Context, command taskNotificationCommand) error {
		ran <- command
		return errors.New("notification service unavailable")
	}
	a.taskNotificationFallback = func(label string) { fallback <- label }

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
	case label := <-fallback:
		if label != "Task completed" {
			t.Fatalf("fallback label = %q", label)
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
	a.taskNotificationLookup = func(label string) (taskNotificationCommand, bool) {
		return taskNotificationCommand{name: "notify-send", args: []string{"MothX", label}}, true
	}
	a.taskNotificationRun = func(context.Context, taskNotificationCommand) error {
		close(done)
		return nil
	}
	fallback := make(chan string, 1)
	a.taskNotificationFallback = func(label string) { fallback <- label }

	a.maybeNotifyTaskCompletion("failed")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("system notification command did not run")
	}
	select {
	case label := <-fallback:
		t.Fatalf("successful system notification fell back to terminal: %q", label)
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
	app.taskNotificationLookup = func(string) (taskNotificationCommand, bool) {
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

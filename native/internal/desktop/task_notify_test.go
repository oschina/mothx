package desktop

import (
	"bytes"
	"testing"
)

func TestTaskNotificationSettingsFormDefaultsAndPatch(t *testing.T) {
	if !newApplicationSettingsForm().TaskNotifications {
		t.Fatal("new application settings form must default task notifications on")
	}
	view := fullApplicationSettingsView()
	view.Defaults.TaskNotifications = nil
	form := applicationSettingsFormFromView(view)
	if !form.TaskNotifications {
		t.Fatal("missing taskNotifications must decode as enabled")
	}
	if patch := applicationSettingsPatch(view, &form); len(patch) != 0 {
		t.Fatalf("unchanged default produced patch: %#v", patch)
	}

	form.TaskNotifications = false
	patch := applicationSettingsPatch(view, &form)
	defaults, ok := patch["defaults"].(map[string]any)
	if !ok || defaults["taskNotifications"] != false {
		t.Fatalf("disable patch = %#v", patch)
	}

	off := false
	view.Defaults.TaskNotifications = &off
	form = applicationSettingsFormFromView(view)
	if form.TaskNotifications {
		t.Fatal("explicit false must decode as disabled")
	}
	if patch := applicationSettingsPatch(view, &form); len(patch) != 0 {
		t.Fatalf("unchanged explicit false produced patch: %#v", patch)
	}
	form.TaskNotifications = true
	patch = applicationSettingsPatch(view, &form)
	defaults, ok = patch["defaults"].(map[string]any)
	if !ok || defaults["taskNotifications"] != true {
		t.Fatalf("enable patch = %#v", patch)
	}
}

func TestTaskNotificationsFireOncePerRunAndHonorSetting(t *testing.T) {
	a := testApp()
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	var got []nativeTaskNotification
	a.taskNotifyHook = func(notification nativeTaskNotification) {
		got = append(got, notification)
	}
	a.sessions = []listedSession{{SessionID: "s1", Title: "Fix build"}}
	a.currentSession = "s1"
	a.currentTitle = "Fix build"

	a.markTaskRunActive("s1", "run-1")
	a.notifyTaskFinished("s1", "run-1", "completed")
	a.notifyTaskFinished("s1", "", "completed")
	if len(got) != 1 {
		t.Fatalf("notifications = %#v, want exactly one per run", got)
	}
	if got[0].Title != "Fix build" || got[0].Body != "Task completed" || got[0].Status != "completed" {
		t.Fatalf("notification = %#v", got[0])
	}
	options := taskNotificationOptions(got[0])
	if options.Title != "Fix build" || options.Subtitle != "MothX" || options.Body != "Task completed" || options.Group != taskNotificationGroup {
		t.Fatalf("notification options = %#v", options)
	}
	if !bytes.Equal(options.Image, nativeAppIcon()) || !bytes.HasPrefix(options.Image, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("notification options must use the MothX app icon")
	}

	a.markTaskRunActive("s1", "run-2")
	a.notifyTaskFinished("s1", "run-2", "cancelled")
	if len(got) != 1 {
		t.Fatalf("cancelled run notified: %#v", got)
	}
	a.notifyTaskFinished("s1", "run-2", "failed")
	if len(got) != 2 || got[1].Title != "Fix build" || got[1].Body != "Task failed" || got[1].Status != "failed" {
		t.Fatalf("failed notification = %#v", got)
	}

	a.taskNotifications = false
	a.markTaskRunActive("s1", "run-3")
	a.notifyTaskFinished("s1", "run-3", "incomplete")
	if len(got) != 2 {
		t.Fatalf("disabled notifications still fired: %#v", got)
	}
}

func TestHandleSessionEventNotifiesCurrentAndBackgroundSessions(t *testing.T) {
	a := testApp()
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	var got []nativeTaskNotification
	a.taskNotifyHook = func(notification nativeTaskNotification) {
		got = append(got, notification)
	}
	a.sessions = []listedSession{
		{SessionID: "s1", Title: "Current task"},
		{SessionID: "s2", Title: "Background task"},
	}
	a.currentSession = "s1"
	a.currentTitle = "Current task"

	a.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "running", RunID: "run-1"})
	a.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "terminal", Status: "completed", RunID: "run-1"})
	a.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "completed", RunID: "run-1"})
	if len(got) != 1 || got[0].Title != "Current task" || got[0].Body != "Task completed" || got[0].Status != "completed" {
		t.Fatalf("current session notifications = %#v", got)
	}

	a.handleSessionEvent(sessionEvent{SessionID: "s2", Event: "run_status", Status: "failed", RunID: "run-bg"})
	if len(got) != 2 || got[1].Title != "Background task" || got[1].Body != "Task failed" || got[1].Status != "failed" {
		t.Fatalf("background session notifications = %#v", got)
	}
}

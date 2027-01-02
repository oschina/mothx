package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	taskNotificationGroup = "mothx-tasks"
	taskNotificationBrand = "MothX"
)

// nativeTaskNotification is the presentation-only payload handed to the
// system notification backend. It never carries transcript content or secrets.
type nativeTaskNotification struct {
	SessionID string
	RunID     string
	Cwd       string
	Status    string
	Title     string // session title
	Body      string // localized outcome
}

type nativeTaskNotifyState struct {
	runID    string
	notified bool
}

// loadTaskNotificationPreference reads the shared settings.json projection
// after the ACP handshake so Native follows the same taskNotifications switch
// as TUI and WebUI without waiting for the settings page to open.
func (a *nativeApp) loadTaskNotificationPreference(client *acpClient) {
	if a == nil || client == nil {
		return
	}
	raw, err := client.Call("mothx/manage/application/get", map[string]any{})
	if err != nil {
		return
	}
	var view applicationSettingsView
	if err := json.Unmarshal(raw, &view); err != nil {
		return
	}
	enabled := effectiveTaskNotifications(view.Defaults.TaskNotifications)
	a.dispatch(func() {
		if a.client() != client {
			return
		}
		a.taskNotifications = enabled
	})
}

// normalizeTaskNotificationStatus maps the status vocabulary used by ACP,
// durable runs, and prompt stop reasons onto the three outcomes that warrant a
// reminder. Explicit user cancellation returns "" because the user is already
// present and asked for the stop.
func normalizeTaskNotificationStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "success", "end_turn", "end-turn":
		return "completed"
	case "failed", "failure", "error", "timed_out", "timed-out", "expired":
		return "failed"
	case "incomplete", "max_tokens", "max-tokens", "length", "max_output_tokens", "max-output-tokens", "refusal":
		return "incomplete"
	default:
		return ""
	}
}

func taskNotificationTitleKey(status string) string {
	switch status {
	case "completed":
		return "任务已完成"
	case "failed":
		return "任务失败"
	default:
		return "任务未完成"
	}
}

// markTaskRunActive starts a fresh notification cycle for a run. ACP emits
// both terminal and run_status projections for the same run, plus the prompt
// response, so the cycle state is what keeps one completion to one reminder.
func (a *nativeApp) markTaskRunActive(sessionID, runID string) {
	if a == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	if a.taskNotifyStates == nil {
		a.taskNotifyStates = make(map[string]nativeTaskNotifyState)
	}
	state := a.taskNotifyStates[sessionID]
	if runID != "" && state.runID != runID {
		state.runID = runID
		state.notified = false
	} else if state.notified {
		state.notified = false
	}
	a.taskNotifyStates[sessionID] = state
}

func (a *nativeApp) taskNotificationSessionTitle(sessionID string) string {
	if !a.backgroundRouting && (sessionID == "" || sessionID == a.currentSession) {
		if title := strings.TrimSpace(a.currentTitle); title != "" {
			return sessionDisplayTitle(title)
		}
	}
	if session, ok := a.sessionByID(sessionID); ok && strings.TrimSpace(session.Title) != "" {
		return sessionDisplayTitle(session.Title)
	}
	if sessionID == "" {
		return "MothX"
	}
	return T("会话")
}

func (a *nativeApp) taskNotificationSessionCwd(sessionID string) string {
	if !a.backgroundRouting && (sessionID == "" || sessionID == a.currentSession) {
		if cwd := strings.TrimSpace(a.workspace); cwd != "" {
			return cwd
		}
	}
	if session, ok := a.sessionByID(sessionID); ok {
		return strings.TrimSpace(session.Cwd)
	}
	return ""
}

func (a *nativeApp) notifyTaskFinished(sessionID, runID, status string) {
	if a == nil {
		return
	}
	normalized := normalizeTaskNotificationStatus(status)
	if normalized == "" {
		return
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = a.currentSession
	}
	if sessionID == "" {
		return
	}
	if a.taskNotifyStates == nil {
		a.taskNotifyStates = make(map[string]nativeTaskNotifyState)
	}
	state := a.taskNotifyStates[sessionID]
	if runID != "" {
		if state.runID != "" && state.runID != runID {
			return
		}
		if state.runID == "" {
			state.runID = runID
		}
	}
	if state.notified {
		return
	}
	state.notified = true
	a.taskNotifyStates[sessionID] = state
	if !a.taskNotifications {
		return
	}
	notification := nativeTaskNotification{
		SessionID: sessionID,
		RunID:     state.runID,
		Cwd:       a.taskNotificationSessionCwd(sessionID),
		Status:    normalized,
		Title:     a.taskNotificationSessionTitle(sessionID),
		Body:      T(taskNotificationTitleKey(normalized)),
	}
	if a.taskNotifyHook != nil {
		a.taskNotifyHook(notification)
		return
	}
	if a.win == nil {
		return
	}
	go a.showTaskNotification(notification)
}

func taskNotificationOptions(notification nativeTaskNotification) mygo.NotificationOptions {
	return mygo.NotificationOptions{
		ID:       "mothx-task:" + notification.SessionID,
		Title:    notification.Title,
		Subtitle: taskNotificationBrand,
		Body:     notification.Body,
		Image:    nativeAppIcon(),
		Group:    taskNotificationGroup,
	}
}

func (a *nativeApp) showTaskNotification(notification nativeTaskNotification) {
	note := mygo.NewNotification(taskNotificationOptions(notification))
	note.OnClick(func() {
		mygo.App.Focus()
		a.dispatch(func() { a.openTaskNotificationSession(notification.SessionID, notification.Cwd, notification.Title) })
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_ = note.ShowContext(ctx)
}

func (a *nativeApp) openTaskNotificationSession(sessionID, cwd, title string) {
	if a == nil || strings.TrimSpace(sessionID) == "" || a.closing.Load() {
		return
	}
	if a.currentSession == sessionID || a.creatingSession {
		return
	}
	if session, ok := a.sessionByID(sessionID); ok {
		a.selectSession(session)
		return
	}
	if cwd := strings.TrimSpace(cwd); cwd != "" {
		a.selectSession(listedSession{SessionID: sessionID, Cwd: cwd, Title: title})
	}
}

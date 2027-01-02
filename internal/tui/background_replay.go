package tui

import (
	"strings"
	"time"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tui/i18n"
)

const backgroundRunPollInterval = time.Second

type backgroundRunPollMsg time.Time

// trackExistingBackgroundRuns discovers runs submitted by this TUI or by a
// shared serve runtime. Replay is attributed by RunID, so history loaded at
// startup is never printed a second time.
func (a *App) trackExistingBackgroundRuns() {
	if a == nil || a.session == nil || a.settings == nil {
		return
	}
	header := a.session.GetHeader()
	if header == nil || header.ID == "" {
		return
	}
	runs, err := session.ListSessionRuns(a.settings.GetSessionDir(), header.ID, 200)
	if err != nil {
		return
	}
	if a.backgroundRuns == nil {
		a.backgroundRuns = make(map[string]struct{})
	}
	for _, run := range runs {
		if !isTUIBackgroundRun(run) || isTerminalBackgroundRun(run.Status) {
			continue
		}
		a.backgroundRuns[run.ID] = struct{}{}
	}
}

// replayBackgroundRun replays a completed background run's own assistant answer
// from the canonical EventStore. When no RunID-attributed record exists, the TUI
// says so instead of mis-attributing another run's message.
func (a *App) replayBackgroundRun(runID string) {
	messages, err := session.GetRunMessages(a.settings.GetSessionDir(), a.currentSessionID(), runID)
	if err != nil {
		a.addMessage(warningStyle.Render(a.translator.Text(i18n.MsgBackgroundReplayUnavailable, runID)))
		return
	}
	answer := ""
	for _, msg := range messages {
		if msg.Role != "assistant" {
			continue
		}
		text := msg.Content
		if text == "" {
			for _, block := range msg.Contents {
				if block.Type == "text" {
					text += block.Text
				}
			}
		}
		if strings.TrimSpace(text) != "" {
			// Keep the run's final non-empty assistant answer.
			answer = text
		}
	}
	if answer == "" {
		a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgBackgroundReplayUnavailable, runID)))
		return
	}
	a.addMessage(assistantStyle.Render(answer))
}

func isTUIBackgroundRun(run session.SessionRun) bool {
	source := strings.ToLower(strings.TrimSpace(run.Source))
	return strings.Contains(source, "tui") || source == "responses_background"
}

func isTerminalBackgroundRun(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "incomplete", "expired", "failed", "cancelled", "canceled", "abandoned":
		return true
	default:
		return false
	}
}

func (a *App) backgroundRunPoll() mothxui.Cmd {
	return a.tick(backgroundRunPollInterval, func(t time.Time) mothxui.Msg {
		return backgroundRunPollMsg(t)
	})
}

func (a *App) pollBackgroundRuns() {
	if a == nil || a.session == nil || a.settings == nil || len(a.backgroundRuns) == 0 {
		return
	}
	header := a.session.GetHeader()
	if header == nil || header.ID == "" {
		return
	}
	runs, err := session.ListSessionRuns(a.settings.GetSessionDir(), header.ID, 200)
	if err != nil {
		return
	}
	byID := make(map[string]session.SessionRun, len(runs))
	for _, run := range runs {
		byID[run.ID] = run
	}
	for runID := range a.backgroundRuns {
		run, ok := byID[runID]
		if !ok || !isTerminalBackgroundRun(run.Status) {
			continue
		}
		a.maybeNotifyTaskCompletion(run.Status)
		if run.Status == "completed" || run.Status == "incomplete" {
			a.replayBackgroundRun(runID)
		} else {
			runErr := strings.TrimSpace(run.Error)
			if runErr != "" {
				runErr = ": " + runErr
			}
			message := a.translator.Text(i18n.MsgBackgroundRunStatus, runID, strings.ToLower(run.Status), runErr)
			a.addMessage(statusStyle.Render(message))
		}
		delete(a.backgroundRuns, runID)
	}
}

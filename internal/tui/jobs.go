package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/tui/i18n"
)

// Match the background launch trailer, not a section printed by a foreground command.
var bashJobTrailer = regexp.MustCompile(`\n\[jobId\]\n([0-9]+)\nUse 'jobs' tool to check status or 'kill' to stop\.$`)

func bashJobID(content string) string {
	if match := bashJobTrailer.FindStringSubmatch(strings.TrimSpace(content)); match != nil {
		return match[1]
	}
	return ""
}

// Only read the metadata preceding job output. Commands can span multiple lines.
var jobDetailHeader = regexp.MustCompile(`(?s)^\[jobId\]\n([0-9]+)\n.*?\nCommand: +(.+?)\n(?:PID|Host):[^\n]*\nStarted:[^\n]*\nElapsed: +([^\n]+)\nStatus: +([^\n]+)`)

func (a *App) formatJobsLine(result toolResult, compact bool) string {
	tr := a.translator
	id, _ := strconv.Atoi(fmt.Sprint(result.toolArgs["jobId"]))
	detail := jobDetailHeader.FindStringSubmatch(result.fullContent)
	if id == 0 && detail != nil {
		id, _ = strconv.Atoi(detail[1])
	}
	if id <= 0 {
		action := tr.Text(i18n.MsgToolJobsList)
		if result.toolArgs["cleanup"] == true {
			action = tr.Text(i18n.MsgToolJobsCleanup)
		}
		summary := result.summary
		if result.status != toolResultStatusCompleted || result.toolError != "" || summary == "" {
			summary = bashCommandStatus(tr, result)
		}
		if compact {
			summary, _, _ = strings.Cut(summary, "\n")
		}
		return fmt.Sprintf("🔧 [jobs] %s · %s", action, summary)
	}
	jobID := strconv.Itoa(id)
	var command, description string
	// Restrict the lookup to earlier calls so later launches cannot relabel history.
	for i := len(a.toolResults) - 1; i >= 0; i-- {
		launch := a.toolResults[i]
		if launch.msgIndex >= result.msgIndex || launch.toolName != "bash" || bashJobID(launch.fullContent) != jobID {
			continue
		}
		command = bashCommand(launch)
		description = agent.BashDescription(launch.toolArgs)
		break
	}
	status := tr.Text(i18n.MsgToolModalStateUnknown)
	switch {
	case result.status == toolResultStatusInterrupted:
		status = tr.Text(i18n.MsgToolJobsQueryCanceled)
	case result.toolError != "" || result.executionState == "failed" || result.executionState == "interrupted":
		status = tr.Text(i18n.MsgToolJobsQueryFailed)
	case result.status == toolResultStatusRunning:
		status = tr.Text(i18n.MsgToolJobsChecking)
	case detail != nil && detail[1] == jobID:
		if command != "" && strings.TrimSpace(command) != strings.TrimSpace(detail[2]) {
			description = ""
		}
		command = detail[2]
		status = jobStatusText(tr, detail[4]) + ", " + detail[3]
	}
	return formatCommandLine(tr, "jobs", command, description, "#"+jobID+", "+status, compact)
}

func jobStatusText(tr i18n.Translator, status string) string {
	switch status {
	case "running":
		return tr.Text(i18n.MsgToolCommandRunning)
	case "finished (success)":
		return tr.Text(i18n.MsgToolJobsExit, 0)
	}
	if strings.HasPrefix(status, "exit unconfirmed") {
		return tr.Text(i18n.MsgToolJobsUnconfirmed)
	}
	var code int
	if _, err := fmt.Sscanf(status, "finished (exit code %d)", &code); err == nil {
		return tr.Text(i18n.MsgToolJobsExit, code)
	}
	return tr.Text(i18n.MsgToolModalStateUnknown)
}

package tui

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/renderutil"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type approvalAction int

const (
	approvalActionApprove approvalAction = iota
	approvalActionDeny
	approvalActionAllowCommand
	approvalActionAllowPrefix
)

type approvalOption struct {
	Action      approvalAction
	Title       string
	Description string
}

// showNextApproval pops the next approval request from the queue and displays it.
func (a *App) showNextApproval() {
	index := -1
	for i, pending := range a.approvalQueue {
		if !pending.reviewing {
			index = i
			break
		}
	}
	if index < 0 {
		a.waitingForApproval = false
		a.pendingApprovalID = ""
		a.currentApproval = pendingApproval{}
		a.currentApprovalIdx = -1
		a.approvalCursor = 0
		return
	}
	next := a.approvalQueue[index]
	a.approvalQueue = append(a.approvalQueue[:index], a.approvalQueue[index+1:]...)
	a.currentApproval = next
	a.pendingApprovalID = next.approvalID
	a.waitingForApproval = true
	a.approvalCursor = 0

	a.invalidateToolModalCache()
	a.currentApprovalIdx = len(a.messages)
	a.messages = append(a.messages, a.renderApprovalRequest(next, len(a.approvalQueue)))
	a.updateViewportContent()
	a.scheduleRender()
}

func (a *App) hasPendingApprovals() bool {
	if a.waitingForApproval && a.currentApproval.approvalID != "" {
		return true
	}
	return len(a.approvalQueue) > 0
}

func (a *App) resumeRunWhenNoPendingApprovals() {
	if a.hasPendingApprovals() {
		return
	}
	a.resumeRunAfterDecision()
}

func (a *App) firstReviewingApprovalIndex() int {
	for i, pending := range a.approvalQueue {
		if pending.reviewing {
			return i
		}
	}
	return -1
}

func findApprovalQueueIndex(queue []pendingApproval, pending pendingApproval) int {
	for i, queued := range queue {
		if queued.approvalID == pending.approvalID && queued.agentID == pending.agentID {
			return i
		}
	}
	return -1
}

func (a *App) approvalIsReviewing(p pendingApproval) bool {
	index := findApprovalQueueIndex(a.approvalQueue, p)
	return index >= 0 && a.approvalQueue[index].reviewing
}

func (a *App) approvalReviewInFlight() (pendingApproval, bool) {
	if index := a.firstReviewingApprovalIndex(); index >= 0 {
		return a.approvalQueue[index], true
	}
	return pendingApproval{}, false
}

func (a *App) takeOverApprovalReview(approvalID string) bool {
	if approvalID == "" || a.run == nil || a.run.decisions == nil {
		return false
	}
	if err := a.run.decisions.TakeOverApprovalReviewWithStore(approvalID, a.run.sessionDir, agentruntime.SourceTUI); err != nil {
		a.addCommandError(err.Error())
		return false
	}
	return true
}

func (a *App) takeOverApprovalReviewIntoManual(pending pendingApproval) {
	if index := findApprovalQueueIndex(a.approvalQueue, pending); index >= 0 {
		a.approvalQueue[index].reviewing = false
	}
	a.showNextApproval()
	a.scheduleRender()
}

func (a *App) handleApprovalReviewTakeoverKey(msg mothxui.KeyMsg) (bool, mothxui.Cmd) {
	if msg.Type != mothxui.KeyF2 || a.waitingForApproval {
		return false, nil
	}
	index := a.firstReviewingApprovalIndex()
	if index < 0 {
		return false, nil
	}
	pending := a.approvalQueue[index]
	if !a.takeOverApprovalReview(pending.approvalID) {
		return true, nil
	}
	a.takeOverApprovalReviewIntoManual(pending)
	return true, nil
}

func (a *App) clearApprovalState() {
	a.waitingForApproval = false
	a.pendingApprovalID = ""
	a.currentApproval = pendingApproval{}
	a.currentApprovalIdx = -1
	a.approvalCursor = 0
	a.approvalQueue = a.approvalQueue[:0]
}

func (a *App) handleApprovalResponse(approvalID string, approved bool) {
	current := a.currentApproval
	current.approvalID = approvalID
	a.handlePendingApprovalResponse(current, approved)
}

func (a *App) handlePendingApprovalResponse(p pendingApproval, approved bool) {
	if p.agentID != "" && a.agentMgr != nil {
		if target, ok := a.agentMgr.Get(p.agentID); ok {
			target.HandleApprovalResponse(p.approvalID, approved)
			return
		}
	}
	if a.agent != nil {
		a.agent.HandleApprovalResponse(p.approvalID, approved)
	}
}

func (a *App) handleApprovalKey(msg mothxui.KeyMsg) (bool, mothxui.Cmd) {
	if !a.waitingForApproval {
		return false, nil
	}
	// A paste containing a single y or n is still text, not a decision.
	if msg.Paste {
		return true, nil
	}
	opts := a.approvalOptions()
	if len(opts) == 0 {
		return true, nil
	}
	if a.approvalCursor < 0 {
		a.approvalCursor = 0
	}
	if a.approvalCursor >= len(opts) {
		a.approvalCursor = len(opts) - 1
	}

	switch msg.Type {
	case mothxui.KeyCtrlC:
		return false, nil
	case mothxui.KeyEsc:
		return true, a.abortPendingRequest("user pressed Esc")
	case mothxui.KeyUp:
		if a.approvalCursor > 0 {
			a.approvalCursor--
			a.scheduleRender()
		}
		return true, nil
	case mothxui.KeyDown:
		if a.approvalCursor < len(opts)-1 {
			a.approvalCursor++
			a.scheduleRender()
		}
		return true, nil
	case mothxui.KeyEnter:
		a.confirmApprovalSelection(opts[a.approvalCursor].Action)
		return true, nil
	case mothxui.KeyRunes:
		switch strings.ToLower(strings.TrimSpace(string(msg.Runes))) {
		case "y":
			a.confirmApprovalSelection(approvalActionApprove)
			return true, nil
		case "n":
			a.confirmApprovalSelection(approvalActionDeny)
			return true, nil
		}
	}
	return true, nil
}

func (a *App) confirmApprovalSelection(action approvalAction) {
	switch action {
	case approvalActionApprove:
		a.finishApproval(true, a.translator.Text(i18n.MsgApprovalApproveOnce), false)
	case approvalActionDeny:
		a.finishApproval(false, a.translator.Text(i18n.MsgApprovalDeny), false)
	case approvalActionAllowCommand:
		command := a.currentApprovalCommand()
		if command == "" {
			a.addCommandError(a.translator.Text(i18n.MsgApprovalMissingCommand))
			return
		}
		if err := a.saveApprovalBashRule(command, ""); err != nil {
			a.addCommandError(a.translator.Text(i18n.MsgApprovalSaveFailed, err))
			return
		}
		a.finishApproval(true, a.translator.Text(i18n.MsgApprovalSavedExact), true)
	case approvalActionAllowPrefix:
		prefix := suggestApprovalCommandPrefix(a.currentApprovalCommand())
		if prefix == "" {
			a.addCommandError(a.translator.Text(i18n.MsgApprovalMissingPrefix))
			return
		}
		if err := a.saveApprovalBashRule("", prefix); err != nil {
			a.addCommandError(a.translator.Text(i18n.MsgApprovalSaveFailed, err))
			return
		}
		a.finishApproval(true, a.translator.Text(i18n.MsgApprovalSavedPrefix, prefix), true)
	}
}

func (a *App) saveApprovalBashRule(command string, prefix string) error {
	if a.allow == nil {
		a.allow = config.LoadAllow()
	}
	addedCommand := false
	addedPrefix := false
	if command != "" {
		addedCommand = a.allow.AddBashCommand(command)
	}
	if prefix != "" {
		addedPrefix = a.allow.AddBashPrefix(prefix)
	}
	if err := a.allow.SaveProject(); err != nil {
		if addedCommand {
			a.allow.RemoveBashCommand(command)
		}
		if addedPrefix {
			a.allow.RemoveBashPrefix(prefix)
		}
		return err
	}
	return nil
}

func (a *App) finishApproval(approved bool, label string, approveQueuedAllowed bool) {
	approvalIdx := a.currentApprovalIdx
	if approvalIdx >= 0 {
		a.printMessageOnce(approvalIdx)
	}
	if err := a.resolveApprovalDecision(a.currentApproval, approved); err != nil {
		a.addCommandError(fmt.Sprintf("Failed to record approval: %v", err))
	}
	if approved {
		a.addMessage(statusStyle.Render("✅ " + label))
	} else {
		a.addMessage(statusStyle.Render("❌ " + label))
	}
	if approveQueuedAllowed {
		if count := a.approveQueuedAllowedBashApprovals(); count > 0 {
			a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgApprovalQueuedApproved, count)))
		}
	}
	if len(a.approvalQueue) > 0 {
		a.showNextApproval()
	} else {
		a.waitingForApproval = false
		a.pendingApprovalID = ""
		a.currentApproval = pendingApproval{}
		a.currentApprovalIdx = -1
		a.approvalCursor = 0
	}
	a.resumeRunWhenNoPendingApprovals()
	a.scheduleRender()
}

func (a *App) approveQueuedAllowedBashApprovals() int {
	if a.allow == nil || len(a.approvalQueue) == 0 {
		return 0
	}
	kept := a.approvalQueue[:0]
	approved := 0
	for _, p := range a.approvalQueue {
		if p.reviewing {
			kept = append(kept, p)
			continue
		}
		if a.allow.MatchBashCommand(agent.RememberableBashCommand(p.toolName, p.args)) {
			if err := a.resolveApprovalDecision(p, true); err != nil {
				a.addCommandError(fmt.Sprintf("Failed to record approval: %v", err))
			}
			approved++
			continue
		}
		kept = append(kept, p)
	}
	a.approvalQueue = kept
	return approved
}

// resolveApprovalDecision answers one approval through the Runtime decision
// service so the resolution is persisted for the run ledger (and for every
// other front end projecting it), then unblocks the asking agent. A failure to
// persist must never leave the agent waiting: the direct response path is used
// as a fallback and the caller surfaces the error.
func (a *App) resolveApprovalDecision(pending pendingApproval, approved bool) error {
	value := "false"
	if approved {
		value = "true"
	}
	if a.run == nil || pending.approvalID == "" {
		a.handlePendingApprovalResponse(pending, approved)
		return nil
	}
	if err := a.run.resolveDecision(pending.approvalID, agentruntime.DecisionApproval, value); err != nil {
		// The decision stayed pending: unblock the agent through the direct path
		// so the run cannot stall on a ledger write.
		a.handlePendingApprovalResponse(pending, false)
		return err
	}
	return nil
}

func (a *App) aiAutoReviewActive() bool {
	target := a.activeRunAgent()
	return target != nil && target.AIReviewEnabled()
}

func (a *App) rejectUnavailableApprovalReview(pending pendingApproval) error {
	return a.resolveApprovalDecision(pending, false)
}

func (a *App) cancelApprovalReviewRun(run *tuiRun) {
	if run == nil {
		run = a.run
	}
	if run == nil {
		return
	}
	run.cancel()
	a.clearApprovalState()
}

func (a *App) hasPendingApproval(p pendingApproval) bool {
	if p.approvalID == "" {
		return false
	}
	if a.waitingForApproval && a.currentApproval.approvalID == p.approvalID && a.currentApproval.agentID == p.agentID {
		return true
	}
	return findApprovalQueueIndex(a.approvalQueue, p) >= 0
}

func (a *App) finishApprovalReview(msg approvalReviewMsg) {
	if !a.approvalIsReviewing(msg.request) {
		return
	}
	approved, decided := msg.result.Decision()
	decided = decided && msg.result.Audit != nil && a.aiAutoReviewActive()
	if decided {
		value := "false"
		if approved {
			value = "true"
		}
		if err := a.run.resolveWithReview(msg.request.approvalID, agentruntime.DecisionApproval, value, msg.result.Audit); err != nil {
			a.addCommandError(err.Error())
			decided = false
		} else {
			a.addCommandStatus(approvalReviewStatusText(a.translator, approved, msg.result.ReasonCode))
		}
	}
	cancelled := false
	if !decided && a.aiAutoReviewActive() {
		if err := a.rejectUnavailableApprovalReview(msg.request); err != nil {
			a.addCommandError(fmt.Sprintf("Failed to record approval review denial: %v", err))
			a.cancelApprovalReviewRun(msg.run)
			cancelled = true
		} else {
			a.addCommandStatus(approvalReviewStatusText(a.translator, false, "review_unavailable"))
			decided = true
		}
	}
	if cancelled {
		a.invalidateToolModalCache()
		a.scheduleRender()
		return
	}
	if index := findApprovalQueueIndex(a.approvalQueue, msg.request); index >= 0 {
		if decided {
			a.approvalQueue = append(a.approvalQueue[:index], a.approvalQueue[index+1:]...)
		} else {
			a.approvalQueue[index].reviewing = false
		}
	}
	if !a.waitingForApproval {
		a.showNextApproval()
	}
	if decided {
		a.resumeRunWhenNoPendingApprovals()
	}
	a.invalidateToolModalCache()
	a.scheduleRender()
}

func approvalReviewReasonID(reasonCode string) i18n.MessageID {
	switch strings.TrimSpace(reasonCode) {
	case "within_intent":
		return i18n.MsgApprovalReviewReasonWithinIntent
	case "outside_intent":
		return i18n.MsgApprovalReviewReasonOutsideIntent
	case "unsafe_effect":
		return i18n.MsgApprovalReviewReasonUnsafeEffect
	case "unclear_scope":
		return i18n.MsgApprovalReviewReasonUnclearScope
	case "insufficient_context":
		return i18n.MsgApprovalReviewReasonContext
	case "review_failed":
		return i18n.MsgApprovalReviewReasonFailed
	case "review_timeout":
		return i18n.MsgApprovalReviewReasonTimeout
	case "review_unavailable":
		return i18n.MsgApprovalReviewReasonUnavailable
	case "manual_takeover":
		return i18n.MsgApprovalReviewReasonManualTakeover
	default:
		return i18n.MsgApprovalReviewReasonUnknown
	}
}

func approvalReviewStatusText(tr i18n.Translator, approved bool, reasonCode string) string {
	switch strings.TrimSpace(reasonCode) {
	case "review_failed", "review_timeout", "review_unavailable":
		return tr.Text(approvalReviewReasonID(reasonCode))
	case "manual_takeover":
		return tr.Text(i18n.MsgApprovalReviewReasonManualTakeover)
	}
	reason := tr.Text(approvalReviewReasonID(reasonCode))
	if approved {
		return tr.Text(i18n.MsgApprovalReviewApproved, reason)
	}
	return tr.Text(i18n.MsgApprovalReviewDenied, reason)
}

func (a *App) approvalOptions() []approvalOption {
	opts := []approvalOption{
		{Action: approvalActionApprove, Title: a.translator.Text(i18n.MsgApprovalApproveOnce), Description: a.translator.Text(i18n.MsgApprovalApproveOnceDescription)},
		{Action: approvalActionDeny, Title: a.translator.Text(i18n.MsgApprovalDeny), Description: a.translator.Text(i18n.MsgApprovalDenyDescription)},
	}
	command := a.currentApprovalCommand()
	if command == "" {
		return opts
	}
	opts = append(opts,
		approvalOption{
			Action:      approvalActionAllowCommand,
			Title:       a.translator.Text(i18n.MsgApprovalRememberExact),
			Description: a.translator.Text(i18n.MsgApprovalProjectRule, truncatePlain(command, 96)),
		},
		approvalOption{
			Action:      approvalActionAllowPrefix,
			Title:       a.translator.Text(i18n.MsgApprovalRememberPrefix),
			Description: a.translator.Text(i18n.MsgApprovalProjectRule, truncatePlain(suggestApprovalCommandPrefix(command), 96)),
		},
	)
	return opts
}

func (a *App) currentApprovalCommand() string {
	return agent.RememberableBashCommand(a.currentApproval.toolName, a.currentApproval.args)
}

func approvalDisplayCommand(args map[string]any, view *agent.ShellView) string {
	command := approvalCommand(args)
	if tree, _ := commandTree(command, view, "", ""); tree != "" {
		return tree
	}
	return command
}

func approvalCommand(args map[string]any) string {
	for _, key := range []string{"command", "cmd"} {
		if command, ok := args[key].(string); ok {
			command = strings.TrimSpace(command)
			if command != "" {
				return command
			}
		}
	}
	return ""
}

func suggestApprovalCommandPrefix(command string) string {
	command = strings.TrimLeft(command, " \t\r\n")
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	want := 2
	if len(fields) < want {
		want = len(fields)
	}
	prefixText := strings.Join(fields[:want], " ")
	idx := strings.Index(command, prefixText)
	if idx >= 0 {
		prefixText = command[idx : idx+len(prefixText)]
	}
	if len(command) > len(prefixText) && command[len(prefixText)] == ' ' {
		return prefixText + " "
	}
	return prefixText
}

func (a *App) renderApprovalDialog() string {
	width := a.width - 4
	if width < 50 {
		width = 50
	}
	if width > 100 {
		width = 100
	}
	innerWidth := width - 4
	if innerWidth < 20 {
		innerWidth = 20
	}

	title := a.translator.Text(i18n.MsgApprovalTitle, a.currentApproval.toolName)
	if len(a.approvalQueue) > 0 {
		title += a.translator.Text(i18n.MsgApprovalPendingCount, len(a.approvalQueue))
	}
	lines := []string{warningStyle.Render(title), ""}
	if detail := a.renderApprovalDialogDetails(innerWidth); detail != "" {
		lines = append(lines, detail, "")
	}

	opts := a.approvalOptions()
	for i, opt := range opts {
		cursor := "  "
		style := statusStyle
		if i == a.approvalCursor {
			cursor = "> "
			style = warningStyle
		}
		lines = append(lines, style.Render(cursor+opt.Title))
		if opt.Description != "" {
			desc := renderutil.WrapPlainText(opt.Description, innerWidth-4)
			lines = append(lines, indentLines(statusStyle.Render(desc), "    "))
		}
	}
	lines = append(lines, "", statusStyle.Render(a.translator.Text(i18n.MsgApprovalHint)))
	return authDialogStyle.Width(width).Render(strings.Join(lines, "\n"))
}

func (a *App) renderApprovalDialogDetails(width int) string {
	switch a.currentApproval.toolName {
	case "bash":
		return a.renderBashApprovalDialogDetails(a.currentApproval.args, width)
	default:
		return renderWrappedApprovalDetail(formatApprovalView(a.translator, a.currentApproval.toolName, a.currentApproval.args, a.currentApproval.shell), width)
	}
}

func (a *App) renderBashApprovalDialogDetails(args map[string]any, width int) string {
	var lines []string
	if description := agent.BashDescription(args); description != "" {
		lines = append(lines, renderutil.WrapPlainText(description, width))
	}
	if scope, ok := args["sshScope"].(string); ok {
		lines = append(lines, renderutil.WrapPlainText(scope, width))
	}
	if args["stdin"] == true {
		lines = append(lines, "stdin: true")
	}
	if args["pty"] == true {
		lines = append(lines, "PTY: merged output, possible echo")
	}
	if command := approvalDisplayCommand(args, a.currentApproval.shell); command != "" {
		lines = append(lines, statusStyle.Render(a.translator.Text(i18n.MsgCommandLabel)))
		lines = append(lines, indentLines(renderutil.WrapPlainText(command, width-2), "  "))
	}
	if timeout, ok := args["timeout"]; ok {
		lines = append(lines, a.translator.Text(i18n.MsgTimeoutLabel, timeout))
	}
	if async, ok := args["async"]; ok {
		lines = append(lines, a.translator.Text(i18n.MsgAsyncLabel, async))
	}
	if len(lines) == 0 {
		return renderWrappedApprovalDetail(formatGenericApprovalArgs(args), width)
	}
	return strings.Join(lines, "\n")
}

func renderWrappedApprovalDetail(detail string, width int) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return ""
	}
	return renderutil.WrapPlainText(detail, width)
}

// showNextQuestion pops the next question request from the queue and displays it.
func (a *App) showNextQuestion() {
	if len(a.questionQueue) == 0 {
		a.waitingForQuestion = false
		a.pendingQuestionID = ""
		return
	}
	next := a.questionQueue[0]
	a.questionQueue = a.questionQueue[1:]
	a.currentQuestion = next
	a.pendingQuestionID = next.questionID
	a.waitingForQuestion = true

	// Build all lines into one message to preserve order (addMessage uses
	// async goroutines, so multiple calls can interleave).
	var sb strings.Builder
	if next.context != "" {
		sb.WriteString(warningStyle.Render("💬 " + next.context))
		sb.WriteByte('\n')
	}
	sb.WriteString(warningStyle.Render("❓ " + next.question))
	sb.WriteByte('\n')
	for i, opt := range next.options {
		sb.WriteString(statusStyle.Render(fmt.Sprintf("  [%d] %s", i+1, opt)))
		sb.WriteByte('\n')
	}
	sb.WriteString(statusStyle.Render(fmt.Sprintf("  [%d] ✍️  %s", len(next.options)+1, a.translator.Text(i18n.MsgApprovalCustomInput))))
	sb.WriteByte('\n')
	sb.WriteString(warningStyle.Render(a.translator.Text(i18n.MsgApprovalQuestionPrompt)))
	a.addMessage(sb.String())
}

func (a *App) clearQuestionState() {
	a.waitingForQuestion = false
	a.pendingQuestionID = ""
	a.currentQuestion = pendingQuestion{}
	a.questionQueue = a.questionQueue[:0]
}

func (a *App) renderApprovalRequest(next pendingApproval, remaining int) string {
	var sb strings.Builder
	title := "! " + a.translator.Text(i18n.MsgApprovalRequestTitle, next.toolName)
	if remaining > 0 {
		title += a.translator.Text(i18n.MsgApprovalPendingCount, remaining)
	}
	sb.WriteString(warningStyle.Render(title))
	sb.WriteByte('\n')

	if detail := formatApprovalView(a.translator, next.toolName, next.args, next.shell); strings.TrimSpace(detail) != "" {
		sb.WriteString(detail)
		sb.WriteByte('\n')
	}

	sb.WriteString(statusStyle.Render(a.translator.Text(i18n.MsgApprovalChooseHint)))
	return sb.String()
}

func formatApprovalArgs(toolName string, args map[string]any) string {
	return formatApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), toolName, args)
}

func formatApprovalArgsWithTranslator(tr i18n.Translator, toolName string, args map[string]any) string {
	return formatApprovalView(tr, toolName, args, nil)
}
func formatApprovalView(tr i18n.Translator, toolName string, args map[string]any, view *agent.ShellView) string {
	switch toolName {
	case tools.ReadinessToolName:
		return tr.Text(i18n.MsgApprovalReadiness, args["target"], args["service"])
	case "bash":
		return formatBashApprovalArgsWithTranslator(tr, args, view)
	case "git_access", "path_access":
		if toolName == "git_access" || args["operation"] == "bash" {
			command, _ := args["command"].(string)
			if tree, _ := commandTree(command, view, "", ""); tree != "" {
				args = maps.Clone(args)
				args["command"] = tree
			}
		}
	case "edit":
		return formatEditApprovalArgsWithTranslator(tr, args)
	case "write":
		return formatWriteApprovalArgsWithTranslator(tr, args)
	}
	return formatGenericApprovalArgs(args)
}

func formatBashApprovalArgs(args map[string]any) string {
	return formatBashApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), args, nil)
}

func formatBashApprovalArgsWithTranslator(tr i18n.Translator, args map[string]any, view *agent.ShellView) string {
	var lines []string
	if description := agent.BashDescription(args); description != "" {
		lines = append(lines, description)
	}
	if scope, ok := args["sshScope"].(string); ok {
		lines = append(lines, scope)
	}
	if args["stdin"] == true {
		lines = append(lines, "stdin: true")
	}
	if args["pty"] == true {
		lines = append(lines, "PTY: merged output, possible echo")
	}
	if directory, ok := args["workDir"].(string); ok && directory != "" {
		lines = append(lines, tr.Text(i18n.MsgApprovalPathLabel, directory))
	}
	if command := approvalDisplayCommand(args, view); command != "" {
		lines = append(lines, statusStyle.Render(tr.Text(i18n.MsgApprovalCommandLabel)))
		lines = append(lines, indentLines(command, "  "))
	}
	if timeout, ok := args["timeout"]; ok {
		lines = append(lines, tr.Text(i18n.MsgApprovalTimeoutLabel, timeout))
	}
	if async, ok := args["async"]; ok {
		lines = append(lines, tr.Text(i18n.MsgApprovalAsyncLabel, async))
	}
	return strings.Join(lines, "\n")
}

func formatWriteApprovalArgs(args map[string]any) string {
	return formatWriteApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), args)
}

func formatWriteApprovalArgsWithTranslator(tr i18n.Translator, args map[string]any) string {
	var lines []string
	if path, ok := args["path"].(string); ok && path != "" {
		lines = append(lines, tr.Text(i18n.MsgApprovalPathLabel, path))
	}
	if content, ok := args["content"]; ok {
		text := fmt.Sprintf("%v", content)
		lines = append(lines, tr.Text(i18n.MsgApprovalContentBytes, len(text)))
	}
	if len(lines) == 0 {
		return formatGenericApprovalArgs(args)
	}
	return strings.Join(lines, "\n")
}

func formatGenericApprovalArgs(args map[string]any) string {
	safeArgs := make(map[string]any, len(args))
	for k, v := range args {
		if k == "text" && args["inputIndex"] != nil {
			safeArgs[k] = fmt.Sprintf("%q", v)
			continue
		}
		if k == "content" {
			text := fmt.Sprintf("%v", v)
			safeArgs[k] = fmt.Sprintf("(%d bytes)", len(text))
			continue
		}
		safeArgs[k] = v
	}

	keys := make([]string, 0, len(safeArgs))
	for k := range safeArgs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("%s: %s", k, formatApprovalValue(safeArgs[k])))
	}
	return strings.Join(lines, "\n")
}

func formatApprovalValue(v any) string {
	switch val := v.(type) {
	case string:
		if strings.Contains(val, "\n") {
			return "\n" + indentLines(val, "  ")
		}
		return val
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func formatEditApprovalArgs(args map[string]any) string {
	return formatEditApprovalArgsWithTranslator(i18n.New(i18n.LanguageEN), args)
}

func formatEditApprovalArgsWithTranslator(tr i18n.Translator, args map[string]any) string {
	path, _ := args["path"].(string)
	if path == "" {
		path = "<unknown path>"
	}

	var diffs []string
	editList, ok := args["edits"].([]any)
	if ok {
		for _, e := range editList {
			editMap, ok := e.(map[string]any)
			if !ok {
				continue
			}
			oldText, _ := editMap["oldText"].(string)
			newText, _ := editMap["newText"].(string)
			diff := tools.BuildFileDiff(path, oldText, newText)
			if diff == nil || strings.TrimSpace(diff.Unified) == "" {
				continue
			}
			diffs = append(diffs, strings.TrimRight(diff.Unified, "\n"))
		}
	}

	if len(diffs) == 0 {
		return fmt.Sprintf("%s\n%s", tr.Text(i18n.MsgApprovalPathLabel, path), tr.Text(i18n.MsgApprovalDiffEmpty))
	}
	return fmt.Sprintf("%s\n%s", tr.Text(i18n.MsgApprovalPathLabel, path), strings.Join(diffs, "\n"))
}

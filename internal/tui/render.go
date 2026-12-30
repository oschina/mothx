package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/startvibecoding/mothx-tui/ansi"
	"github.com/startvibecoding/mothx-tui/renderutil"
	"github.com/startvibecoding/mothx-tui/style"

	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func (a *App) renderMessageAt(idx int) string {
	for i, tr := range a.toolResults {
		if tr.msgIndex == idx {
			return a.renderToolResult(a.toolResults[i])
		}
	}
	if _, ok := a.assistantRaw[idx]; ok {
		return a.renderAssistantMessage(idx)
	}
	if _, ok := a.thinkRaw[idx]; ok {
		return a.renderThinkMessage(idx)
	}
	if idx >= 0 && idx < len(a.messages) {
		if a.compactMode && a.hiddenEventIdx[idx] {
			return ""
		}
		return a.messages[idx]
	}
	return ""
}

func (a *App) isToolMessageIndex(idx int) bool {
	for _, result := range a.toolResults {
		if result.msgIndex == idx {
			return true
		}
	}
	return false
}

func (a *App) renderToolResult(result toolResult) string {
	if result.toolName == "jobs" {
		return toolStyle.Render(a.formatJobsLine(result, a.compactMode))
	}
	if result.toolName == "bash" {
		// Lip Gloss pads multiline blocks to the widest row. That padding
		// wraps into blank lines on shorter branches in narrow terminals.
		lines := strings.Split(formatBashCommandLine(a.translator, result, a.compactMode), "\n")
		for i, line := range lines {
			lines[i] = toolStyle.Render(line)
		}
		header := strings.Join(lines, "\n")
		if a.compactMode || result.status == toolResultStatusRunning || result.block != nil {
			return header
		}
		return renderBashToolResult(header, result)
	}
	if result.status == toolResultStatusRunning {
		return toolStyle.Render(formatToolExecutionStartWithTranslator(a.translator, result))
	}
	if result.toolError != "" && isFileMutationTool(result.toolName) {
		failure := formatToolFailureWithTranslator(a.translator, result.toolError)
		header := formatToolHeader(result)
		if a.compactMode {
			if idx := strings.IndexByte(failure, '\n'); idx >= 0 {
				failure = failure[:idx]
			}
			return toolStyle.Render(fmt.Sprintf("%s %s", header, failure))
		}
		return toolStyle.Render(header + "\n" + failure)
	}
	if result.status == toolResultStatusInterrupted {
		// The tool never produced a result (the run was canceled or the stream
		// ended first), so report the terminal state instead of an empty summary.
		return toolStyle.Render(fmt.Sprintf("%s %s", formatToolHeader(result), a.translator.Text(i18n.MsgToolModalStateCanceled)))
	}
	// Compact mode: single-line summary for all tool types
	if a.compactMode {
		header := formatToolHeader(result)
		summary := result.summary
		if summary == "" {
			summary = "..."
		}
		// Use first line of summary only
		if idx := strings.IndexByte(summary, '\n'); idx >= 0 {
			summary = summary[:idx]
		}
		return toolStyle.Render(fmt.Sprintf("%s %s", header, summary))
	}

	if result.toolName == "edit" {
		if result.summary == "" && result.fullContent == "" && result.diff == nil {
			return toolStyle.Render(fmt.Sprintf("%s ...", formatToolHeader(result)))
		}
		return toolStyle.Render(formatEditedToolResultWithTranslator(a.translator, result))
	}
	summary := result.summary
	if summary == "" {
		summary = "..."
	}
	sep := " "
	if strings.Contains(summary, "\n") {
		sep = "\n"
	}
	return toolStyle.Render(fmt.Sprintf("%s%s%s", formatToolHeader(result), sep, summary))
}

func renderBashToolResult(header string, result toolResult) string {
	summary := result.summary
	// The runtime envelope repeats the source. Keep the preview bounded while
	// retaining the original output and the complete command in the detail view.
	if command := approvalCommand(result.toolArgs); command != "" && strings.HasPrefix(result.fullContent, "[runtime]\n") {
		_, body, found := strings.Cut(result.fullContent, "\n[command]\n")
		if rest, matched := strings.CutPrefix(body, command+"\n"); found && matched {
			summary = compactBashOutput(rest)
		}
	}
	if summary == "" && result.status == toolResultStatusInterrupted {
		// An interrupted command has no output; the header already carries the
		// terminal state.
		return header
	}
	if summary == "" {
		summary = "..."
	}
	if strings.Contains(header, "\n") || strings.Contains(summary, "\n") {
		return header + "\n" + summary
	}
	return header + " " + summary
}

func (a *App) renderAssistantMessage(idx int) string {
	raw := a.assistantRaw[idx]
	if raw == "" {
		return ""
	}
	prefixText := a.translator.Text(i18n.MsgAssistantPrefix)
	prefix := assistantStyle.Render(prefixText)
	width := a.assistantMarkdownWidth()
	if renderutil.LooksLikeMarkdown(raw) {
		tableMarkdown := containsMarkdownTable(raw)
		if a.assistantDirty[idx] && a.mdRenderer != nil {
			// Tables get their own line below the label and use the whole viewport.
			if tableMarkdown {
				width = a.assistantFullWidth()
			}
			a.mdRenderer.SetWidth(width)
			a.assistantRendered[idx] = a.mdRenderer.RenderWrapped(raw)
			a.assistantDirty[idx] = false
		}
		if rendered, ok := a.assistantRendered[idx]; ok && rendered != "" {
			if tableMarkdown {
				return assistantStyle.Render(strings.TrimRight(prefixText, " ")) + "\n" + rendered
			}
			return prefix + rendered
		}
	}
	return prefix + wrapPlainText(raw, width)
}

func (a *App) renderThinkMessage(idx int) string {
	raw := a.thinkRaw[idx]
	if raw == "" {
		return ""
	}
	prefix := thinkStyle.Render(a.translator.Text(i18n.MsgThinkingPrefix))
	return prefix + renderutil.WrapPlainText(raw, a.thinkMessageWidth())
}

func (a *App) thinkMessageWidth() int {
	width := a.width
	if width <= 0 {
		width = 80
	}
	width -= style.Width(a.translator.Text(i18n.MsgThinkingPrefix))
	if width < 1 {
		return 1
	}
	return width
}

func wrapPlainText(s string, width int) string {
	return renderutil.WrapANSI(s, width)
}

func (a *App) assistantFullWidth() int {
	width := a.width
	if width <= 0 {
		width = 80
	}
	if width < 1 {
		return 1
	}
	return width
}

func containsMarkdownTable(s string) bool {
	if !strings.Contains(s, "|") {
		return false
	}
	lines := strings.Split(s, "\n")
	for i := 0; i+1 < len(lines); i++ {
		header := strings.TrimSpace(lines[i])
		if !isMarkdownTableHeader(header) {
			continue
		}
		if isMarkdownTableSeparator(strings.TrimSpace(lines[i+1])) {
			return true
		}
	}
	return false
}

func isMarkdownTableHeader(line string) bool {
	return strings.HasPrefix(line, "|") && strings.Count(line, "|") >= 2
}

func isMarkdownTableSeparator(line string) bool {
	if !strings.HasPrefix(line, "|") || strings.Count(line, "|") < 2 {
		return false
	}
	hasDash := false
	for _, r := range line {
		switch r {
		case '|', ':', ' ', '\t':
		case '-':
			hasDash = true
		default:
			return false
		}
	}
	return hasDash
}

// cacheHitPercent returns the cache read hit ratio against the full input
// footprint, or -1 when no token usage has been recorded yet.
func (a *App) cacheHitPercent() float64 {
	if a.totalInputTokens <= 0 {
		return -1
	}
	pct := float64(a.totalCacheRead) / float64(a.totalInputTokens) * 100
	if pct > 100 {
		pct = 100
	}
	return pct
}

// formatCachePercent calculates and returns the cache hit rate string, or empty string if no data.
// The denominator uses the full input footprint so OpenAI and Anthropic can share the same
// cache ratio display after their provider-specific usage fields are normalized.
func (a *App) formatCachePercent() string {
	if pct := a.cacheHitPercent(); pct >= 0 {
		return fmt.Sprintf("Cache: %.0f%%", pct)
	}
	switch {
	case a.totalCacheRead > 0:
		return fmt.Sprintf("CacheRead: %d", a.totalCacheRead)
	case a.totalCacheWrite > 0:
		return fmt.Sprintf("CacheWrite: %d", a.totalCacheWrite)
	default:
		return ""
	}
}

func formatTokens(count int) string {
	if count < 1000 {
		return fmt.Sprintf("%d", count)
	}
	if count < 10000 {
		return fmt.Sprintf("%.1fk", float64(count)/1000)
	}
	if count < 1000000 {
		return fmt.Sprintf("%dk", count/1000)
	}
	if count < 10000000 {
		return fmt.Sprintf("%.1fM", float64(count)/1000000)
	}
	return fmt.Sprintf("%dM", count/1000000)
}

func (a *App) renderFooter() string {
	reviewAlert := a.approvalReviewFooterLine()
	if out := a.renderExternalFooter(); out != "" {
		if reviewAlert != "" {
			return reviewAlert + "\n" + out
		}
		return out
	}
	builtin := a.renderBuiltinFooter()
	if reviewAlert != "" {
		return reviewAlert + "\n" + builtin
	}
	return builtin
}

func (a *App) approvalReviewFooterLine() string {
	if a.waitingForApproval {
		return ""
	}
	reviewing, ok := a.approvalReviewInFlight()
	if !ok {
		return ""
	}
	line := " " + a.renderApprovalReviewFooterAlert(reviewing.toolName)
	if a.width > 0 && ansi.StringWidth(line) > a.width {
		line = ansi.Truncate(line, a.width, "…")
	}
	return line
}

func (a *App) renderExternalFooter() string {
	if !a.statusLineEnabled() {
		return ""
	}
	if strings.TrimSpace(a.statusLineOutput) == "" {
		return ""
	}
	lines := strings.Split(a.statusLineOutput, "\n")
	padding := 0
	if a.settings != nil && a.settings.StatusLine.Padding > 0 {
		padding = a.settings.StatusLine.Padding
	}
	for i := 0; i < padding; i++ {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

const (
	maxFooterSessionWidth = 30
	footerSessionIDWidth  = 8
)

// footerSessionLabel returns the current session's persisted title, falling
// back to a short session ID while no title exists. Control characters are
// flattened and the result is capped to a fixed terminal-cell width so
// untrusted session metadata can never break or overflow the footer layout.
func (a *App) footerSessionLabel() string {
	if a == nil || a.session == nil {
		return ""
	}

	label := ""
	if info, ok := a.session.GetLatestSessionInfo(); ok {
		label = strings.TrimSpace(info.Name)
	}
	if label == "" {
		if header := a.session.GetHeader(); header != nil {
			label = strings.TrimSpace(header.ID)
			if id := []rune(label); len(id) > footerSessionIDWidth {
				label = string(id[:footerSessionIDWidth])
			}
		}
	}
	if label == "" {
		return ""
	}

	label = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, label)
	label = strings.Join(strings.Fields(label), " ")
	return ansi.Truncate(label, maxFooterSessionWidth, "…")
}

// truncateFooterSegment keeps a useful prefix even in a one- or two-cell slot.
// An ellipsis alone is worse than a short prefix: it hides exactly the value
// the footer is trying to identify.
func truncateFooterSegment(value string, width int) string {
	if width <= 0 {
		return ""
	}
	tail := "…"
	if width <= ansi.StringWidth(tail)+1 {
		tail = ""
	}
	return ansi.Truncate(value, width, tail)
}

// fitFooterLeftSegments allocates one footer row between mode, model, path,
// and session title. Values are returned unchanged when the complete row fits.
// Once it does not fit, truncation follows the display contract:
//
//   - mode and model are preserved first;
//   - the title is truncated (and, if necessary, omitted) before the path;
//   - only the space still missing after removing the title truncates the path.
//
// The returned segments keep their display order. Zero-width segments are
// omitted together with their separator.
func fitFooterLeftSegments(width int, mode, model, cwd, session string) []string {
	segments := []string{mode, model, cwd}
	if session != "" {
		segments = append(segments, session)
	}

	contentWidth := width - 1 // leading space
	if contentWidth <= 0 {
		return nil
	}

	desired := make([]int, len(segments))
	totalDesired := 0
	for i, segment := range segments {
		desired[i] = ansi.StringWidth(segment)
		totalDesired += desired[i]
	}
	separatorWidth := 3 * (len(segments) - 1)
	if totalDesired+separatorWidth <= contentWidth {
		return segments
	}

	allocated := make([]int, len(segments))
	fit := func(indices []int, separators int) {
		remaining := contentWidth - separators
		for _, index := range indices {
			if remaining <= 0 {
				return
			}
			allocated[index] = min(desired[index], remaining)
			remaining -= allocated[index]
		}
	}

	// The title is the first value sacrificed. Keep mode, model, and the full
	// path whenever those three plus their separators fit; give only the cells
	// left after them (minus the title separator) to the title.
	const titleSeparatorWidth = 3
	metadataWidth := desired[0] + desired[1] + desired[2] + 2*titleSeparatorWidth
	if metadataWidth <= contentWidth {
		fit([]int{0, 1, 2}, 2*titleSeparatorWidth)
		if len(segments) == 4 {
			remaining := contentWidth - metadataWidth - titleSeparatorWidth
			if remaining > 0 {
				allocated[3] = min(desired[3], remaining)
			}
		}
		return fittedFooterSegments(segments, allocated)
	}

	// The title is already gone. Truncate the path next, preserving mode and
	// model in that order. Recompute the separator budget whenever a segment is
	// omitted so an empty path does not consume three cells.
	fit([]int{0, 1, 2}, 2*titleSeparatorWidth)
	if allocated[2] == 0 {
		allocated[0], allocated[1] = 0, 0
		fit([]int{0, 1}, titleSeparatorWidth)
	}
	if allocated[1] == 0 {
		allocated[0] = 0
		fit([]int{0}, 0)
	}
	return fittedFooterSegments(segments, allocated)
}

func fittedFooterSegments(segments []string, allocated []int) []string {
	fitted := make([]string, 0, len(segments))
	for i, segment := range segments {
		if i >= len(allocated) || allocated[i] <= 0 {
			continue
		}
		fittedSegment := truncateFooterSegment(segment, allocated[i])
		if fittedSegment == "" {
			continue
		}
		fitted = append(fitted, fittedSegment)
	}
	return fitted
}

func (a *App) renderBuiltinFooter() string {
	modelName := "unknown"
	if a.model != nil {
		modelName = a.model.Name
	}

	mode := a.mode
	permissions := a.runPermissionsSnapshot()
	if permissions != nil {
		mode = permissions.Mode
	} else if a.run != nil && a.run.mode != "" {
		mode = a.run.mode
	}
	modeStr := footerModeLabel(mode)

	cwd := a.currentCwd()
	if width := uniseg.StringWidth(cwd); width > 30 {
		clusters := uniseg.NewGraphemes(cwd)
		for width > 27 && clusters.Next() {
			width -= clusters.Width()
		}
		_, start := clusters.Positions()
		cwd = "..." + cwd[start:]
	}

	// Build right column: sandbox + context + cache (fixed width, never compressed)
	var rightParts []string
	sandboxInfo := a.sandboxInfo
	if permissions != nil {
		sandboxInfo = a.footerSandboxInfo(permissions)
	} else {
		if mode == "agent" && sandboxInfo != "" {
			sandboxInfo = a.translator.Text(i18n.MsgSandboxRequired)
		}
		if active := a.activeRunAgent(); a.run != nil && active != nil && active.ExecutionMode() == mode {
			if backend, err := active.RunSandbox(); err != nil {
				sandboxInfo = a.translator.Text(i18n.MsgSandboxUnavailable)
			} else if backend != nil {
				sandboxInfo = sandbox.FormatSandboxInfo(backend)
			}
		}
	}
	if sandboxInfo != "" {
		rightParts = append(rightParts, sandboxInfo)
	}
	if a.contextUsage != nil && a.contextUsage.ContextWindow > 0 {
		if a.contextUsage.Percent != nil {
			percent := *a.contextUsage.Percent
			contextDisplay := fmt.Sprintf("%.1f%%/%s",
				percent,
				formatTokens(a.contextUsage.ContextWindow))
			if percent > 90 {
				rightParts = append(rightParts, errorStyle.Render(contextDisplay))
			} else if percent > 70 {
				rightParts = append(rightParts, userStyle.Render(contextDisplay))
			} else {
				rightParts = append(rightParts, contextDisplay)
			}
		} else {
			rightParts = append(rightParts, fmt.Sprintf("?/%s", formatTokens(a.contextUsage.ContextWindow)))
		}
	}
	if cachePercentStr := a.formatCachePercent(); cachePercentStr != "" {
		if a.cacheHitPercent() >= 50 {
			rightParts = append(rightParts, statusStyle.Render(cachePercentStr))
		} else {
			rightParts = append(rightParts, cachePercentStr)
		}
	}
	if a.esmFooter != "" {
		rightParts = append(rightParts, a.esmFooter)
	}
	if expertStatus := a.expertFooter(); expertStatus != "" {
		rightParts = append(rightParts, expertStatus)
	}
	rightStr := strings.Join(rightParts, " | ")
	rightWidth := style.Width(rightStr)

	// Build left column: mode | model | path | session (single line). The
	// segments stay plain until width allocation is known; styling them first
	// would make the title's real terminal width harder to preserve.
	sep := footerSepStyle.Render("|")
	text := footerTextStyle.Render
	sessionName := a.footerSessionLabel()

	// Second line: dynamic hints
	var leftLine2 string
	if a.waitingForApproval {
		leftLine2 = " " + a.renderApprovalFooterAlert()
	} else if a.isAgentActive() {
		leftLine2 = " " + spinnerChars[a.spinnerIndex] + " " + formatDuration(a.timer.Elapsed())
		if rate := a.streamRate.tokensPerSecond(time.Now()); rate > 0 {
			leftLine2 += " · " + a.translator.Text(i18n.MsgFooterTokenRate, formatTokenRate(rate))
		}
		leftLine2 += " · " + a.translator.Text(i18n.MsgCancelHint)
	} else {
		if a.lastDuration > 0 {
			leftLine2 = " " + a.translator.Text(i18n.MsgFooterLastDuration, formatDuration(a.lastDuration))
		}
		if a.toolModalOpen {
			leftLine2 += " | " + a.translator.Text(i18n.MsgFooterToolModalHints)
		} else {
			leftLine2 += " | " + a.translator.Text(i18n.MsgFooterMainHints)
		}
	}

	// Calculate the second row's left width (total width minus the right column
	// and its separator). The right column is appended only to that row, so it
	// must not reduce the width available to mode | model | path | title above.
	// On narrow terminals the right column is truncated so the footer keeps its
	// two lines instead of wrapping underneath the left column.
	sepWidth := 2 // " |" separator
	const minLeftWidth = 10
	leftWidth := a.width - rightWidth - sepWidth
	if leftWidth < minLeftWidth {
		if a.width > 0 {
			// A zero width means the terminal size is not known yet (no
			// WindowSizeMsg); keep the untruncated layout in that case.
			maxRightWidth := a.width - minLeftWidth - sepWidth
			if maxRightWidth < 0 {
				maxRightWidth = 0
			}
			if rightWidth > maxRightWidth {
				rightStr = ansi.Truncate(rightStr, maxRightWidth, "…")
				rightWidth = style.Width(rightStr)
			}
		}
		leftWidth = a.width - rightWidth - sepWidth
		if leftWidth < minLeftWidth {
			leftWidth = minLeftWidth
		}
	}

	// The first row owns the complete terminal width. It is truncated only when
	// mode | model | path | title (including separators and the leading space)
	// does not fit; the second-row status column cannot cause first-row
	// truncation.
	firstLineWidth := a.width
	if firstLineWidth <= 0 {
		firstLineWidth = leftWidth
	}
	fitted := fitFooterLeftSegments(firstLineWidth, modeStr, modelName, cwd, sessionName)
	leftParts := make([]string, 0, len(fitted))
	for _, segment := range fitted {
		leftParts = append(leftParts, text(segment))
	}
	leftLine1 := " " + strings.Join(leftParts, " "+sep+" ")
	leftLines := []string{leftLine1, leftLine2}
	if ansi.StringWidth(leftLines[0]) > firstLineWidth {
		leftLines[0] = ansi.Truncate(leftLines[0], firstLineWidth, "…")
	}
	if ansi.StringWidth(leftLines[1]) > leftWidth {
		leftLines[1] = ansi.Truncate(leftLines[1], leftWidth, "…")
	}

	// Build footer: left lines + right-aligned last line
	rightPadding := leftWidth - ansi.StringWidth(leftLines[len(leftLines)-1])
	if rightPadding < 2 {
		rightPadding = 2
	}
	// Append right column to the last left line
	leftLines[len(leftLines)-1] += strings.Repeat(" ", rightPadding) + rightStr

	lines := []string{leftLines[0]}
	if summary := a.footerRunPermissionsSummary(permissions); summary != "" {
		permissionLine := " " + a.translator.Text(i18n.MsgFooterPermissions, summary)
		if a.width > 0 && ansi.StringWidth(permissionLine) > a.width {
			permissionLine = ansi.Truncate(permissionLine, a.width, "…")
		}
		lines = append(lines, text(permissionLine))
	}
	lines = append(lines, leftLines[len(leftLines)-1])

	// End each row's style so editing the prompt only repaints that row.
	rowStyle := footerStyle.Width(a.width)
	for i, line := range lines {
		lines[i] = rowStyle.Render(line)
	}
	return strings.Join(lines, "\n")
}

func footerModeLabel(mode string) string {
	switch mode {
	case "plan":
		return "🗒 PLAN"
	case "agent":
		return "🔧 AGENT"
	case "yolo":
		return "🚀 YOLO"
	case "os":
		return "🖥 OS"
	default:
		return strings.ToUpper(mode)
	}
}

// expertFooter is a compact projection of Runtime-owned expert identity and
// the member lifecycle evidence already observed by this TUI. It does not
// resolve packages or maintain member state independently.
func (a *App) expertFooter() string {
	if a == nil || a.runtime == nil {
		return ""
	}
	binding, _ := a.runtime.ExpertState()
	if binding == nil {
		return ""
	}
	if !binding.Team {
		return "Expert:" + binding.ID
	}
	running := 0
	for _, activity := range a.agentActivities {
		if activity != nil && activity.MemberID != "" && activity.State == "running" {
			running++
		}
	}
	if running > 0 {
		return fmt.Sprintf("Team:%s %d/%d active", binding.ID, running, len(binding.MemberDefs))
	}
	return fmt.Sprintf("Team:%s %d members", binding.ID, len(binding.MemberDefs))
}

func (a *App) renderApprovalFooterAlert() string {
	alert := a.translator.Text(i18n.MsgFooterApprovalAlert)
	if a.spinnerIndex%2 == 0 {
		return warningStyle.Render(alert)
	}
	return strings.Repeat(" ", style.Width(alert))
}

func (a *App) renderApprovalReviewFooterAlert(toolName string) string {
	label := a.translator.Text(i18n.MsgFooterAIReviewAlert, toolName)
	// Keep the takeover shortcut visible in narrow terminals.
	const travel = 5
	if a.width >= ansi.StringWidth(label)+travel+5 {
		frame := a.spinnerIndex % (2 * travel)
		pos := min(frame, 2*travel-frame)
		label = strings.Repeat("─", pos) + "━━━" + strings.Repeat("─", travel-pos) + " " + label
	}
	return warningStyle.Render(label)
}

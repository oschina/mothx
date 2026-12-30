package tui

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func formatToolArgs(toolName string, args map[string]any) string {
	return formatToolArgsWithTranslator(i18n.New(i18n.LanguageEN), toolName, args)
}

func formatToolArgsWithTranslator(tr i18n.Translator, toolName string, args map[string]any) string {
	var parts []string

	switch toolName {
	case "write":
		if path, ok := args["path"]; ok {
			parts = append(parts, tr.Text(i18n.MsgToolArgsPath, path))
		}
		if content, ok := args["content"]; ok {
			contentStr := fmt.Sprintf("%v", content)
			parts = append(parts, tr.Text(i18n.MsgToolArgsContent, contentStr))
		}
	case "edit":
		if path, ok := args["path"]; ok {
			parts = append(parts, tr.Text(i18n.MsgToolArgsPath, path))
		}
		if editList, ok := args["edits"]; ok {
			if arr, ok := editList.([]any); ok {
				for idx, e := range arr {
					if m, ok := e.(map[string]any); ok {
						oldT, _ := m["oldText"].(string)
						newT, _ := m["newText"].(string)
						parts = append(parts, tr.Text(i18n.MsgToolArgsEdit, idx+1, oldT, newT))
					}
				}
			}
		}
	case "read":
		if path, ok := args["path"]; ok {
			parts = append(parts, tr.Text(i18n.MsgToolArgsPath, path))
		}
	case "bash":
		if cmd := bashCommand(toolResult{toolArgs: args}); cmd != "" {
			parts = append(parts, tr.Text(i18n.MsgToolArgsCommand, cmd))
		}
	default:
		keys := make([]string, 0, len(args))
		for key := range args {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			parts = append(parts, fmt.Sprintf("%s: %v", key, args[key]))
		}
	}

	return strings.Join(parts, "\n")
}

func formatToolExecutionStartWithTranslator(tr i18n.Translator, result toolResult) string {
	header := formatToolHeader(result)
	switch result.toolName {
	case "grep", "find":
		if pattern, ok := result.toolArgs["pattern"]; ok {
			return tr.Text(i18n.MsgToolExecutionRunning, header, pattern)
		}
	case "ls":
		if path, ok := result.toolArgs["path"]; ok {
			return tr.Text(i18n.MsgToolExecutionRunning, header, path)
		}
	}
	return header + " running"
}

func formatBashCommandLine(tr i18n.Translator, result toolResult, compact bool) string {
	command := strings.TrimSpace(bashCommand(result))
	description := agent.BashDescription(result.toolArgs)
	status := bashCommandStatus(tr, result)
	reason, id := "", ""
	if block := result.block; block != nil {
		status = tr.Text(i18n.MsgShellNotExecuted)
		reason = blockLabel(tr, block)
		id = block.OperationID
	}
	tree, marked := transcriptCommandTree(tr, command, result, id, reason)
	var text string
	if tree != "" {
		header := "🔧 [bash]"
		if description != "" {
			if compact {
				description = truncate(description, 80)
			}
			header += " " + description
		}
		text = header + " (" + status + ")\n" + indentLines(tree, "  ")
	} else {
		text = formatCommandLine(tr, "bash", command, description, status, compact)
	}
	if reason != "" && !marked {
		if id != "" {
			reason = id + " · " + reason
		}
		text += "\n  └─ " + reason
	}
	return text
}

func blockLabel(tr i18n.Translator, block *agent.ExecutionBlock) string {
	switch block.Reason {
	case "mixed_permission_scope":
		return tr.Text(i18n.MsgShellMixed)
	case "authorization_missing":
		return tr.Text(i18n.MsgShellAuth)
	case "review_timeout":
		return tr.Text(i18n.MsgShellTimeout)
	case "review_invalid":
		return tr.Text(i18n.MsgShellInvalid)
	case "policy_prohibited":
		return tr.Text(i18n.MsgShellPolicy)
	case "repeated_block":
		return tr.Text(i18n.MsgShellRepeated)
	case "sandbox_capability_missing":
		label := tr.Text(i18n.MsgShellCapability)
		if block.Feature != "" {
			label += " (" + block.Feature + ")"
		}
		return label
	case "target_changed":
		return tr.Text(i18n.MsgShellTarget)
	case "syntax_error", "invalid_input", "analysis_limit", "unsupported_syntax", "unknown_dialect":
		if block.End <= block.Start {
			return tr.Text(i18n.MsgShellUnsupported)
		}
		return tr.Text(i18n.MsgShellParse, block.Start, block.End)
	default:
		return tr.Text(i18n.MsgShellScope)
	}
}

// Collapse only transcript previews. Approval and expanded details retain the
// full source. Keep the first and last rows plus the affected row and neighbors.
func transcriptCommandTree(tr i18n.Translator, command string, result toolResult, id, reason string) (string, bool) {
	view := result.shell
	if view == nil || len(view.Rows) == 0 {
		return commandTree(command, view, id, reason)
	}
	rows := view.Rows
	focus := -1
	long := len(rows) > 16 || len(command) > 4096 || strings.ContainsAny(command, "\r\n")
	for i, row := range rows {
		if !validShellSpan(command, row.Start, row.End) || i > 0 && row.Start < rows[i-1].End {
			return "", false
		}
		if row.ID != "" && (row.ID == id || strings.HasPrefix(id, row.ID+".")) {
			focus = i
		}
		long = long || lipgloss.Width(command[row.Start:row.End]) > 160
	}
	if !long {
		return commandTree(command, view, id, reason)
	}
	var lines []string
	var omitted int
	for i, row := range rows {
		if len(rows) > 8 && i >= 2 && i < len(rows)-2 && (i < focus-1 || i > focus+1) {
			omitted++
			continue
		}
		if omitted > 0 {
			lines = append(lines, "│  … "+tr.Text(i18n.MsgShellOmitted, omitted))
			omitted = 0
		}
		branch, prefix, end := "└─ ", "   ", len(command)
		if i+1 < len(rows) {
			branch, prefix, end = "├─ ", "│  ", rows[i+1].Start
		}
		text := strings.TrimSpace(command[row.Start:end])
		text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }), " ↵ ")
		preview := truncate(text, 160)
		if block := result.block; i == focus && block != nil && preview != text && block.Start >= row.Start && block.End <= row.End && validShellSpan(command, block.Start, block.End) {
			// An affected pipeline stage can be far beyond the first screen.
			fragment := strings.Join(strings.FieldsFunc(command[block.Start:block.End], func(r rune) bool { return r == '\r' || r == '\n' }), " ↵ ")
			preview = "… " + truncate(fragment, 154) + " …"
		}
		lines = append(lines, branch+preview)
		if i == focus {
			lines = append(lines, prefix+"└─ "+reason)
		}
	}
	return strings.Join(lines, "\n"), focus >= 0
}

func validShellSpan(command string, start, end int) bool {
	return start >= 0 && start < end && end <= len(command) && utf8.RuneStart(command[start]) &&
		(end == len(command) || utf8.RuneStart(command[end]))
}

func bashCommandTree(command string) string {
	tree, _ := commandTree(command, nil, "", "")
	return tree
}

// Preserve the original pipeline and connector text. Nested operation IDs
// identify the enclosing row even when individual pipeline stages are hidden.
func commandTree(command string, view *agent.ShellView, blockedID, reason string) (string, bool) {
	if len(command) > 4096 || !strings.ContainsAny(command, "&;|") {
		return "", false
	}
	if view == nil {
		fallback := agentruntime.ShellDisplay(command, "bash")
		view = &fallback
	}
	if len(view.Rows) < 2 || len(view.Rows) > 16 {
		return "", false
	}
	var lines []string
	marked := false
	for i, row := range view.Rows {
		branch := "└─ "
		end := len(command)
		if i+1 < len(view.Rows) {
			branch = "├─ "
			end = view.Rows[i+1].Start
		}
		if row.Start < 0 || row.Start > row.End || row.End > end || end > len(command) || i == 0 && strings.TrimSpace(command[:row.Start]) != "" {
			return "", false
		}
		separator := strings.TrimSpace(command[row.End:end])
		if strings.Contains(separator, "#") || i+1 < len(view.Rows) && separator == "" {
			return "", false
		}
		text := strings.TrimRight(command[row.Start:end], " \t\r\n")
		if strings.ContainsAny(text, "\r\n") {
			return "", false
		}
		lines = append(lines, branch+text)
		if row.ID != "" && (blockedID == row.ID || strings.HasPrefix(blockedID, row.ID+".")) {
			prefix := "   "
			if i+1 < len(view.Rows) {
				prefix = "│  "
			}
			lines = append(lines, prefix+"└─ "+reason)
			marked = true
		}
	}
	return strings.Join(lines, "\n"), marked
}

func formatCommandLine(tr i18n.Translator, name, command, description, status string, compact bool) string {
	if command == "" {
		command = tr.Text(i18n.MsgToolCommandUnavailable)
	}
	command = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(command), "\r\n", "; "), "\n", "; ")
	command = truncate(command, 160)
	if description != "" {
		if compact {
			command = truncate(description, 80) + " → " + command
		} else {
			command = description + "\n  " + command
		}
	}
	return fmt.Sprintf("🔧 [%s] %s (%s)", name, command, status)
}

func bashCommandStatus(tr i18n.Translator, result toolResult) string {
	if result.status == toolResultStatusRunning {
		return tr.Text(i18n.MsgToolCommandRunning)
	}
	if result.status == toolResultStatusInterrupted {
		return tr.Text(i18n.MsgToolModalStateCanceled)
	}
	if result.toolError != "" || strings.EqualFold(result.executionState, "interrupted") || strings.EqualFold(result.executionState, "failed") {
		return tr.Text(i18n.MsgToolCommandFailed)
	}
	if exitCode, ok := bashExitCode(result); ok {
		if exitCode == 0 {
			return tr.Text(i18n.MsgToolCommandSucceeded)
		}
		return tr.Text(i18n.MsgToolCommandFailedExit, exitCode)
	}
	if id := bashJobID(result.fullContent); id != "" {
		return fmt.Sprintf("%s #%s", tr.Text(i18n.MsgToolCommandStarted), id)
	}
	if strings.Contains(result.fullContent, "Use 'jobs' tool to check status") {
		return tr.Text(i18n.MsgToolCommandStarted)
	}
	return tr.Text(i18n.MsgToolCommandSucceeded)
}

func bashCommand(result toolResult) string {
	for _, key := range []string{"command", "cmd"} {
		if command, ok := result.toolArgs[key].(string); ok && strings.TrimSpace(command) != "" {
			return command
		}
	}
	for _, content := range []string{result.fullContent, result.summary} {
		if command := toolSectionValue(content, "[command]"); command != "" {
			return command
		}
	}
	return ""
}

func bashExitCode(result toolResult) (int, bool) {
	for _, content := range []string{result.fullContent, result.summary} {
		// The shell can print section markers. The runner appends the real
		// exit status after stdout and stderr.
		if index := strings.LastIndex(content, "\n[exit_code]\n"); index >= 0 {
			content = content[index+1:]
		}
		value := toolSectionValue(content, "[exit_code]")
		if value == "" {
			continue
		}
		code, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			return code, true
		}
	}
	return 0, false
}

func toolSectionValue(content, section string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != section || i+1 >= len(lines) {
			continue
		}
		return strings.TrimSpace(lines[i+1])
	}
	return ""
}

func formatToolHeader(result toolResult) string {
	path := toolPath(result.toolArgs)
	if path == "" {
		return fmt.Sprintf("🔧 [%s]", result.toolName)
	}
	return fmt.Sprintf("🔧 [%s] %s", result.toolName, path)
}

func formatEditedToolResult(result toolResult) string {
	return formatEditedToolResultWithTranslator(i18n.New(i18n.LanguageEN), result)
}

func formatEditedToolResultWithTranslator(tr i18n.Translator, result toolResult) string {
	path := toolPath(result.toolArgs)
	if result.diff != nil && result.diff.Path != "" {
		path = result.diff.Path
	}
	if path == "" {
		path = "(unknown)"
	}

	summary := result.summary
	if result.diff != nil {
		summary = fmt.Sprintf("(+%d -%d)", result.diff.Added, result.diff.Deleted)
	}

	header := tr.Text(i18n.MsgToolEdited, path)
	if summary != "" {
		header += " " + summary
	}

	if result.diff == nil || strings.TrimSpace(result.diff.Unified) == "" {
		return header
	}
	diffLines := formatUnifiedDiffExcerpt(result.diff.Unified)
	if diffLines == "" {
		return header
	}
	return header + "\n" + diffLines
}

var unifiedHunkRe = regexp.MustCompile(`^@@ -([0-9]+)(?:,[0-9]+)? \+([0-9]+)(?:,[0-9]+)? @@`)

func formatUnifiedDiffExcerpt(unified string) string {
	var lines []string
	oldLine, newLine := 0, 0
	for _, line := range strings.Split(strings.TrimRight(unified, "\n"), "\n") {
		if strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ") || line == "" {
			continue
		}
		if matches := unifiedHunkRe.FindStringSubmatch(line); matches != nil {
			oldLine, _ = strconv.Atoi(matches[1])
			newLine, _ = strconv.Atoi(matches[2])
			continue
		}
		if oldLine == 0 && newLine == 0 {
			continue
		}

		kind := line[0]
		text := ""
		if len(line) > 1 {
			text = line[1:]
		}

		switch kind {
		case ' ':
			lines = append(lines, formatDiffExcerptLine(newLine, ' ', text))
			oldLine++
			newLine++
		case '-':
			lines = append(lines, formatDiffExcerptLine(oldLine, '-', text))
			oldLine++
		case '+':
			lines = append(lines, formatDiffExcerptLine(newLine, '+', text))
			newLine++
		}
	}
	return strings.Join(lines, "\n")
}

func formatDiffExcerptLine(lineNo int, kind byte, text string) string {
	return fmt.Sprintf("    %-4d %c%s", lineNo, kind, text)
}

func toolPath(args map[string]any) string {
	if args == nil {
		return ""
	}
	path, _ := args["path"].(string)
	return path
}

func isFileMutationTool(toolName string) bool {
	switch toolName {
	case "write", "edit", "insert":
		return true
	default:
		return false
	}
}

func formatToolFailureWithTranslator(tr i18n.Translator, toolError string) string {
	return tr.Text(i18n.MsgToolResultFailed, strings.TrimSpace(toolError))
}

func summarizeWriteToolResult(result string) string {
	lines := strings.Split(result, "\n")
	diff := ""
	deleted := ""
	added := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "Diff: ") {
			diff = strings.TrimPrefix(line, "Diff: ")
			continue
		}
		if strings.HasPrefix(line, "- lines: ") {
			deleted = strings.TrimPrefix(line, "- lines: ")
			continue
		}
		if strings.HasPrefix(line, "+ lines: ") {
			added = strings.TrimPrefix(line, "+ lines: ")
		}
	}
	if diff != "" && (deleted != "" || added != "") {
		return fmt.Sprintf("%s (-%s +%s)", diff, deleted, added)
	}
	if diff != "" {
		return diff
	}
	return i18n.New(i18n.LanguageEN).Text(i18n.MsgToolResultWritten)
}

func summarizeFileDiff(diff *tools.FileDiff) string {
	if diff == nil {
		return ""
	}
	suffix := ""
	if diff.Truncated {
		suffix = " large"
	}
	return fmt.Sprintf("+%d -%d%s (-%s +%s)",
		diff.Added,
		diff.Deleted,
		suffix,
		formatLineRangesForDisplay(diff.DeletedLines),
		formatLineRangesForDisplay(diff.AddedLines),
	)
}

func formatLineRangesForDisplay(lines []int) string {
	if len(lines) == 0 {
		return "none"
	}
	var ranges []string
	start, prev := lines[0], lines[0]
	for _, line := range lines[1:] {
		if line == prev+1 {
			prev = line
			continue
		}
		ranges = append(ranges, formatLineRangeForDisplay(start, prev))
		start, prev = line, line
	}
	ranges = append(ranges, formatLineRangeForDisplay(start, prev))
	return strings.Join(ranges, ",")
}

func formatLineRangeForDisplay(start, end int) string {
	if start == end {
		return fmt.Sprintf("%d", start)
	}
	return fmt.Sprintf("%d-%d", start, end)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// compactBashOutput compresses bash tool output for summary display by removing blank lines.
func compactBashOutput(s string) string {
	var sb strings.Builder
	prevBlank := false
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if !prevBlank {
				sb.WriteString("\n")
			}
			prevBlank = true
			continue
		}
		prevBlank = false
		sb.WriteString(trimmed)
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

// truncate shortens s so its terminal display width does not exceed maxWidth,
// appending "..." when truncation occurs. Width is measured in display cells
// (CJK runes count as 2, ANSI escape sequences as 0) so the result lines up
// correctly in the TUI grid.
func truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	const suffix = "..."
	target := maxWidth - lipgloss.Width(suffix)
	if target <= 0 {
		return suffix
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > target {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + suffix
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

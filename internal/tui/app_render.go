package tui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/startvibecoding/mothx-tui/renderutil"
	"github.com/startvibecoding/mothx-tui/style"

	"github.com/oschina/mothx/internal/tui/i18n"
)

func (a *App) updateViewportContent() {
	if a.program != nil {
		a.liveContent = ""
		return
	}
	content := a.renderTranscriptContent()
	a.liveContent = content
}

func (a *App) renderTranscriptContent() string {
	count := len(a.messages)
	if a.currentThinkIdx >= count {
		count = a.currentThinkIdx + 1
	}
	if a.currentAssistantIdx >= count {
		count = a.currentAssistantIdx + 1
	}
	indices := make([]int, 0, count)
	for idx := 0; idx < count; idx++ {
		indices = append(indices, idx)
	}
	return a.joinTranscriptBlocks(indices, 0)
}

func (a *App) renderLiveTranscriptContent() string {
	if a.program == nil {
		return a.liveContent
	}

	// Completed messages already live in terminal scrollback. Collect the
	// active indices directly instead of searching all tools for each message.
	indices := make([]int, 0, 4)
	add := func(idx int) {
		if idx >= 0 && !a.printedMessageIdx[idx] {
			indices = append(indices, idx)
		}
	}
	add(a.currentThinkIdx)
	add(a.currentAssistantIdx)
	if a.waitingForApproval {
		add(a.currentApprovalIdx)
	}
	for i := range a.toolResults {
		tool := &a.toolResults[i]
		if tool.status == toolResultStatusRunning {
			add(tool.msgIndex)
		}
	}
	slices.Sort(indices)
	return a.joinTranscriptBlocks(slices.Compact(indices), a.height)
}

// minToolGroupSize is the number of tool calls that ran in parallel at which
// the transcript collapses them into one tree block with a count title instead
// of rendering one independent row per call.
const minToolGroupSize = 2

// joinTranscriptBlocks renders the given message indices in order, joining the
// non-empty blocks with a blank line. Tool calls that ran in parallel are
// coalesced into a single tree block so the batch reads as one unit for its
// whole lifetime, from "running" through its committed terminal state.
func (a *App) joinTranscriptBlocks(indices []int, height int) string {
	blocks := make([]string, 0, len(indices))
	emitted := make(map[int]bool)
	for _, idx := range indices {
		if gid := a.toolGroupIDAt(idx); gid > 0 && a.isMultiToolGroup(gid) {
			if emitted[gid] {
				continue
			}
			emitted[gid] = true
			if block := a.renderToolGroupBlock(gid); block != "" {
				blocks = append(blocks, block)
			}
			continue
		}
		if rendered := a.renderTranscriptBlock(idx, height); strings.TrimSpace(rendered) != "" {
			blocks = append(blocks, rendered)
		}
	}
	return lastRows(strings.Join(blocks, "\n\n"), height)
}

// Reuse the active block across input, cursor and spinner frames. Final
// scrollback output uses renderMessageAt directly and always gets the full text.
type liveStreamFrame struct {
	raw, rendered string
	width, height int
	translator    i18n.Translator
}

func (a *App) renderTranscriptBlock(idx, height int) string {
	if height > 0 {
		switch idx {
		case a.currentAssistantIdx:
			return a.liveAssistant.render(a, idx, a.assistantRaw[idx])
		case a.currentThinkIdx:
			return a.liveThinking.render(a, idx, a.thinkRaw[idx])
		}
	}
	return strings.TrimRight(a.renderMessageAt(idx), "\n")
}

func (frame *liveStreamFrame) render(a *App, idx int, raw string) string {
	if frame.raw == raw && frame.width == a.width && frame.height == a.height && frame.translator == a.translator {
		return frame.rendered
	}
	rendered := a.renderStreamTail(idx, raw)
	rendered = lastRows(strings.TrimRight(rendered, "\n"), a.height)
	*frame = liveStreamFrame{raw: raw, rendered: rendered, width: a.width, height: a.height, translator: a.translator}
	return rendered
}

// One logical line occupies at least one row. Skip offscreen plain text
// before wrapping, accounting for blank lines removed at the end. Inherited
// ANSI styles and Markdown blocks require the full source for context.
func (a *App) renderStreamTail(idx int, raw string) string {
	body := strings.TrimRightFunc(raw, unicode.IsSpace)
	start := len(body) - len(lastRows(body, a.height))
	if start > 0 && !strings.ContainsRune(raw[:start], '\x1b') {
		if idx == a.currentThinkIdx {
			return renderutil.WrapPlainText(raw[start:], a.thinkMessageWidth())
		}
		if !renderutil.LooksLikeMarkdown(raw) {
			return wrapPlainText(raw[start:], a.assistantMarkdownWidth())
		}
	}
	return a.renderMessageAt(idx)
}

// renderToolGroupBlock renders a parallel tool-call batch as a tree: a title
// carrying the live count followed by one indented branch per call. The title
// switches from the running form to the completed form once every call has
// reached a terminal state, so the group keeps its shape in scrollback.
func (a *App) renderToolGroupBlock(groupID int) string {
	members := a.toolGroupMembers(groupID)
	if len(members) < minToolGroupSize {
		return ""
	}
	running := 0
	for _, member := range members {
		if member.status == toolResultStatusRunning {
			running++
		}
	}
	title := i18n.MsgToolGroupDone
	if running > 0 {
		title = i18n.MsgToolGroupRunning
	}
	lines := make([]string, 0, len(members)+1)
	lines = append(lines, toolStyle.Render(a.translator.Text(title, len(members))))
	for i, member := range members {
		body := strings.TrimRight(a.renderToolResult(*member), "\n")
		if strings.TrimSpace(body) == "" {
			continue
		}
		lines = append(lines, treeIndentBlock(body, i == len(members)-1))
	}
	return strings.Join(lines, "\n")
}

// Keep the parent rail visible through nested commands until the last tool.
func treeIndentBlock(body string, last bool) string {
	branch, continuation := "├─ ", "│  "
	if last {
		branch, continuation = "└─ ", "   "
	}
	return toolStyle.Render(branch) + strings.ReplaceAll(body, "\n", "\n"+toolStyle.Render(continuation))
}

// toolGroupIDAt reports the parallel-group id of the tool row at a message
// index, or 0 when the index is not a tool row.
func (a *App) toolGroupIDAt(idx int) int {
	if result := a.toolResultAt(idx); result != nil {
		return result.groupID
	}
	return 0
}

// toolGroupMembers returns the rows of a parallel group in message order.
func (a *App) toolGroupMembers(groupID int) []*toolResult {
	if groupID <= 0 {
		return nil
	}
	var members []*toolResult
	for i := range a.toolResults {
		if a.toolResults[i].groupID == groupID {
			members = append(members, &a.toolResults[i])
		}
	}
	return members
}

func (a *App) isMultiToolGroup(groupID int) bool {
	return groupID > 0 && len(a.toolGroupMembers(groupID)) >= minToolGroupSize
}

func (a *App) toolResultAt(idx int) *toolResult {
	for i := range a.toolResults {
		if a.toolResults[i].msgIndex == idx {
			return &a.toolResults[i]
		}
	}
	return nil
}

func (a *App) toolResultRunningAt(idx int) bool {
	for _, result := range a.toolResults {
		if result.msgIndex == idx {
			return result.status == toolResultStatusRunning
		}
	}
	return false
}

func (a *App) configureMarkdownRenderer() {
	width := a.assistantMarkdownWidth()
	if a.mdRenderer == nil {
		a.mdRenderer = renderutil.NewMarkdownRenderer(width)
	} else {
		a.mdRenderer.SetWidth(width)
	}
}

func (a *App) assistantMarkdownWidth() int {
	width := a.width
	if width <= 0 {
		width = 80
	}
	width -= style.Width(a.translator.Text(i18n.MsgAssistantPrefix))
	if width < 1 {
		return 1
	}
	return width
}

func (a *App) renderFixedHeight(view string) string {
	if a.height <= 0 {
		return view
	}
	view = strings.TrimRight(view, "\n")
	lines := strings.Split(view, "\n")
	if len(lines) > a.height {
		lines = lines[len(lines)-a.height:]
	}
	for len(lines) < a.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

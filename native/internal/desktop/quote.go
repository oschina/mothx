package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// quoteMenu extends a Markdown view's context menu with a local "quote into
// composer" action. It is installed once on the shared markdown.Options so
// replies and expanded reasoning both offer it while Copy and Copy as Markdown
// stay untouched. The selected Markdown is handed over as-is: nothing is sent,
// and the clipboard is never read or written.
//
// The session showing the menu is captured as the menu opens. A menu left open
// across a task switch must not insert its quote into the newly shown session's
// draft, so the action checks that the session still owns the shell.
func (a *nativeApp) quoteMenu(m *ui.Menu, selection string) {
	if strings.TrimSpace(selection) == "" {
		return
	}
	sessionID := a.currentSession
	m.Separator()
	m.Item(T("引用到输入框")).OnClick(func() {
		if a.currentSession != sessionID {
			return
		}
		a.quoteIntoDraft(selection)
		a.repaint()
	})
}

// quoteIntoDraft appends the selected Markdown to the current composer draft as
// a quoted block. The existing draft and its attachments are preserved: the
// quote follows the draft after one blank line, or replaces an empty draft.
func (a *nativeApp) quoteIntoDraft(selection string) {
	quote := quoteMarkdownLines(selection)
	if quote == "" {
		return
	}
	if a.draft == "" {
		a.draft = quote
		return
	}
	separator := "\n\n"
	if strings.HasSuffix(a.draft, "\n\n") {
		separator = ""
	} else if strings.HasSuffix(a.draft, "\n") {
		separator = "\n"
	}
	a.draft += separator + quote
}

// quoteMarkdownLines turns selected Markdown into a quoted draft block. Each
// line, interior blank lines included, gets the "> " prefix so the original
// Markdown syntax survives; CRLF/CR is normalized to LF, and a whitespace-only
// selection is ignored.
func quoteMarkdownLines(selection string) string {
	if strings.TrimSpace(selection) == "" {
		return ""
	}
	selection = strings.ReplaceAll(selection, "\r\n", "\n")
	selection = strings.ReplaceAll(selection, "\r", "\n")
	selection = strings.TrimRight(selection, "\n")
	return "> " + strings.ReplaceAll(selection, "\n", "\n> ")
}

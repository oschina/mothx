package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// queryTextHighlight builds the mark of a sidebar or history search's hits.
// MyGo matches the terms case-insensitively, as the existing filters do, and
// trims only the query's outer whitespace so an empty or blank search leaves no
// mark at all.
func queryTextHighlight(query string) *ui.TextHighlight {
	term := strings.TrimSpace(query)
	if term == "" {
		return nil
	}
	return &ui.TextHighlight{
		Terms: func() []string { return []string{term} },
	}
}

// sidebarTextHighlight marks the sidebar search's hits in the task rows.
func (a *nativeApp) sidebarTextHighlight() *ui.TextHighlight {
	return queryTextHighlight(a.search)
}

// historyTextHighlight marks the submitted history query's hits. Typing into
// a.historyQuery does not filter until Search is pressed, so the mark follows
// the applied query rather than the pending field.
func (a *nativeApp) historyTextHighlight() *ui.TextHighlight {
	return queryTextHighlight(a.historyPanel.AppliedQuery)
}

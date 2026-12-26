package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func highlightCount(t *testing.T, text string, hl *ui.TextHighlight) int {
	t.Helper()
	tester := newTestWindow(t, func() {
		ui.Text(text).HighlightText(hl)
	}, 400, 120)
	defer tester.Close()
	tester.Frame()
	return hl.Count()
}

// Sidebar marks use the same trimmed, case-insensitive query the task-tree
// filter already uses, and clear as soon as the query is blank.
func TestSidebarSearchHighlightFollowsQuery(t *testing.T) {
	a := testApp()
	a.search = "  Alpha  "
	hl := a.sidebarTextHighlight()
	if hl == nil {
		t.Fatal("non-empty sidebar query produced no highlight")
	}
	if got := highlightCount(t, "alpha task", hl); got != 1 {
		t.Fatalf("sidebar matches = %d, want 1", got)
	}

	a.search = " \t "
	if hl := a.sidebarTextHighlight(); hl != nil {
		t.Fatalf("blank sidebar query still highlights: %+v", hl)
	}
}

// History marks follow the query that actually loaded the page, not the field's
// pending text that has not been submitted yet.
func TestHistoryHighlightUsesAppliedQuery(t *testing.T) {
	a := testApp()
	a.historyPanel.AppliedQuery = "Beta"
	a.historyQuery = "Alpha"
	hl := a.historyTextHighlight()
	if hl == nil {
		t.Fatal("applied history query produced no highlight")
	}
	if got := highlightCount(t, "beta result", a.historyTextHighlight()); got != 1 {
		t.Fatalf("history matches = %d, want 1", got)
	}
	if got := highlightCount(t, "alpha result", a.historyTextHighlight()); got != 0 {
		t.Fatalf("pending query leaked into the mark: %d matches", got)
	}

	a.historyPanel.AppliedQuery = ""
	if hl := a.historyTextHighlight(); hl != nil {
		t.Fatalf("cleared applied query still highlights: %+v", hl)
	}
}

// Typing in the sidebar field updates a.search and repaints the task tree, so
// the list filters while the field still holds the keyboard focus.
func TestSidebarSearchInputFiltersWhileTyping(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	a := testApp()
	a.themeSet = true
	a.searching = true
	a.sessionsLoaded = true
	a.projectsLoaded = true
	a.sessions = []listedSession{
		{SessionID: "s1", Title: "Alpha task", Cwd: "/workspace/alpha"},
		{SessionID: "s2", Title: "Beta task", Cwd: "/workspace/beta"},
	}

	tester := newTestWindow(t, a.view, 1180, 760)
	field, ok := tester.AccessByRole(ui.RoleTextField, T("搜索会话"))
	if !ok {
		t.Fatalf("sidebar search input not found: %v", tester.AccessAll())
	}
	tester.ClickAt(field.Bounds.Center())
	tester.Type("Alpha")

	if a.search != "Alpha" {
		t.Fatalf("search = %q, want Alpha", a.search)
	}
	if !tester.HasExactText("Alpha task") {
		t.Fatalf("matching session missing: %q", tester.Texts())
	}
	if tester.HasExactText("Beta task") {
		t.Fatalf("non-matching session still shown: %q", tester.Texts())
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, T("搜索会话"))
	if !ok || !field.Focused {
		t.Fatalf("sidebar search lost focus after repaint: found=%v focused=%v", ok, field.Focused)
	}
}

package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// clickAboveVisualBox presses two DIPs above a small toggle's laid-out box,
// on the edge of the 2 DIP hit slop but outside what it paints.
func clickAboveVisualBox(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	rect, ok := tester.Find(label)
	if !ok {
		t.Fatalf("toggle %q not rendered: %q", label, tester.Texts())
	}
	if rect.Y <= 2 {
		t.Fatalf("toggle %q sits too high for an outside click: %+v", label, rect)
	}
	tester.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y - 2})
}

// The single-thought toggle accepts a press just outside its visual box and
// keeps the composer's keyboard focus where it was.
func TestHitSlopThoughtToggleOutsideVisualBox(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	a := testApp()
	a.themeSet = true
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "question", Done: true},
		{ID: "thought:t1", Kind: messageThought, Text: "reasoning", Done: true, Collapsed: false},
	}
	a.messageIndex = map[string]*chatMessage{}
	for _, m := range a.messages {
		a.messageIndex[m.ID] = m
	}
	tester := newTestWindow(t, a.view, 1180, 760)

	placeholder := T("描述你想要构建的内容，/ 调用指令，@ 文件或对话")
	if err := tester.Focus(placeholder); err != nil {
		t.Fatalf("composer focus: %v", err)
	}
	clickAboveVisualBox(t, tester, T("已思考"))

	if !a.messages[1].Collapsed {
		t.Fatal("press outside the thought toggle's box did not collapse it")
	}
	if !tester.Focused(placeholder) {
		t.Fatal("thought toggle took the composer's keyboard focus")
	}
}

// Opening sidebar search focuses its field once. A later shell rebuild, such as
// a press on the thought toggle's hit slop, must not steal the composer's
// keyboard focus back from the chat input.
func TestHitSlopThoughtToggleKeepsFocusWithSidebarSearch(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	a := testApp()
	a.themeSet = true
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "question", Done: true},
		{ID: "thought:t1", Kind: messageThought, Text: "reasoning", Done: true, Collapsed: false},
	}
	a.messageIndex = map[string]*chatMessage{}
	for _, m := range a.messages {
		a.messageIndex[m.ID] = m
	}

	tester := newTestWindow(t, a.view, 1180, 760)
	if err := tester.Click(T("搜索会话")); err != nil {
		t.Fatalf("open sidebar search: %v", err)
	}
	tester.Frame()
	if !a.searching {
		t.Fatal("sidebar search did not open")
	}
	field, ok := tester.AccessByRole(ui.RoleTextField, T("搜索会话"))
	if !ok || !field.Focused {
		t.Fatalf("opened search did not take focus: found=%v focused=%v", ok, field.Focused)
	}

	placeholder := T("描述你想要构建的内容，/ 调用指令，@ 文件或对话")
	if err := tester.Focus(placeholder); err != nil {
		t.Fatalf("composer focus: %v", err)
	}
	clickAboveVisualBox(t, tester, T("已思考"))

	if !a.messages[1].Collapsed {
		t.Fatal("press outside the thought toggle's box did not collapse it")
	}
	if !tester.Focused(placeholder) {
		t.Fatal("thought toggle took the composer's keyboard focus")
	}
	field, ok = tester.AccessByRole(ui.RoleTextField, T("搜索会话"))
	if !ok {
		t.Fatalf("sidebar search input disappeared: %v", tester.AccessAll())
	}
	if field.Focused {
		t.Fatalf("sidebar search reclaimed focus after the rebuild: %v", tester.AccessAll())
	}
}

// A grouped activity's toggle gets the same tolerance, without changing its
// visible box or the list's row virtualization.
func TestHitSlopActivityToggleOutsideVisualBox(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	a := testApp()
	a.themeSet = true
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "question", Done: true},
		{ID: "thought:t1", Kind: messageThought, Text: "first", Done: true, ThoughtDuration: 2 * time.Second},
		{ID: "thought:t2", Kind: messageThought, Text: "second", Done: true, ThoughtDuration: 3 * time.Second},
	}
	a.messageIndex = map[string]*chatMessage{}
	for _, m := range a.messages {
		a.messageIndex[m.ID] = m
	}
	rows := a.transcriptRows()
	if len(rows) != 2 || rows[1].Group == nil || !rows[1].Header {
		t.Fatalf("activity header missing: %+v", rows)
	}
	group := rows[1].Group
	label := activitySummaryLabel(summarizeActivity(group))
	if meta := activitySummaryMeta(summarizeActivity(group)); meta != "" {
		label += " · " + meta
	}

	tester := newTestWindow(t, a.view, 1180, 760)
	clickAboveVisualBox(t, tester, label)

	if !a.activityExpanded(group.Key) {
		t.Fatal("press outside the activity toggle's box did not expand it")
	}
}

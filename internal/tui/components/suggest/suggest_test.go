package suggest_test

import (
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui/ansi"
	"github.com/startvibecoding/mothx-tui/suggest"
)

func TestFilterAndNavigate(t *testing.T) {
	items := []suggest.Item{
		{Label: "mode", Description: "set mode", Value: "mode"},
		{Label: "model", Description: "set model", Value: "model"},
		{Label: "provider", Description: "set provider", Value: "provider"},
		{Label: "compact", Description: "compact context", Value: "compact"},
	}
	m := suggest.New(40)
	if _, ok := m.Selected(); ok || m.Visible() {
		t.Fatal("empty dropdown has a selection")
	}
	m = m.SetItems(items)
	if m.Visible() || m.View() != "" {
		t.Fatal("items should only be shown while filtering")
	}
	m = m.Update("MO")
	if view := m.View(); !m.Visible() || !strings.Contains(view, "set mode") || !strings.Contains(view, "set model") || strings.Contains(view, "provider") || strings.Contains(view, "compact") {
		t.Fatalf("unexpected prefix matches: %q", view)
	}
	check := func(want string) {
		t.Helper()
		if item, ok := m.Selected(); !ok || item.Value != want {
			t.Fatalf("selected %q, want %q", item.Value, want)
		}
	}
	check("mode")
	m = m.CursorDown()
	check("model")
	m = m.CursorDown()
	check("mode")
	m = m.CursorUp()
	check("model")
	m = m.CursorUp()
	check("mode")
	m = m.Update("xyz")
	if _, ok := m.Selected(); ok || m.Visible() {
		t.Fatal("unmatched query has a selection")
	}
	if m.Update("").Visible() {
		t.Fatal("empty query should hide the dropdown")
	}
}

func TestTruncateChineseFilename(t *testing.T) {
	m := suggest.New(9).SetItems([]suggest.Item{{Label: "目录/文件名"}}).Update("目")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "目录...") {
		t.Fatalf("truncated row = %q", view)
	}
	for line := range strings.SplitSeq(m.View(), "\n") {
		if w := ansi.StringWidth(line); w != 9 {
			t.Fatalf("width = %d, want 9: %q", w, line)
		}
	}
}

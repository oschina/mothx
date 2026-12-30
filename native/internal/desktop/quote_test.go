package desktop

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func quoteTestApp(text string) *nativeApp {
	a := testApp()
	a.currentSession = "s1"
	a.messages = []*chatMessage{{
		ID:   "agent:q1",
		Kind: messageAssistant,
		Text: text,
		Done: true,
	}}
	a.messageIndex = map[string]*chatMessage{a.messages[0].ID: a.messages[0]}
	return a
}

// The real Markdown context menu appends the localized quote action after its
// own Copy and Copy as Markdown items, quotes the selected source Markdown, and
// never touches the clipboard or sends a prompt.
func TestQuoteMarkdownMenuKeepsDefaultsAndQuotesSelection(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	const source = "Some **bold** text with `code` and [docs](https://example.org)."
	a := quoteTestApp(source)
	a.draft = "my draft"
	a.attachments = []attachment{{Name: "notes.txt"}}
	tester := newTestWindow(t, a.view, 1180, 760)
	tester.SetClipboard("unchanged")

	rect, ok := tester.Find("Some bold text with code and docs.")
	if !ok {
		t.Fatalf("reply did not render: %q", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleLink, "docs"); !ok {
		t.Fatal("reply link is missing from the accessibility tree")
	}
	point := ui.Point{X: rect.X + 6, Y: rect.Y + rect.H/2}

	// A menu without a selection keeps only the defaults: a whitespace-free
	// empty selection must not offer the quote action.
	tester.RightClickAt(point)
	defaultMenu := tester.Menu()
	if !slices.Contains(defaultMenu, "Copy") || !slices.Contains(defaultMenu, "Copy as Markdown") {
		t.Fatalf("default menu = %q", defaultMenu)
	}
	if slices.Contains(defaultMenu, T("引用到输入框")) {
		t.Fatalf("empty selection offered quote: %q", defaultMenu)
	}
	tester.CloseMenu()

	tester.ClickAt(point)
	tester.Command("selectAll")
	tester.RightClickAt(point)
	menu := tester.Menu()
	if want := append(slices.Clone(defaultMenu), "-", T("引用到输入框")); !slices.Equal(menu, want) {
		t.Fatalf("menu with a selection = %q, want %q", menu, want)
	}
	if err := tester.ChooseMenuItem(T("引用到输入框")); err != nil {
		t.Fatal(err)
	}

	if got, want := a.draft, "my draft\n\n> "+source; got != want {
		t.Fatalf("draft = %q, want %q", got, want)
	}
	if len(a.attachments) != 1 || a.attachments[0].Name != "notes.txt" {
		t.Fatalf("attachments changed: %+v", a.attachments)
	}
	if tester.Clipboard() != "unchanged" {
		t.Fatalf("clipboard changed to %q", tester.Clipboard())
	}
	if a.running || a.currentSession != "s1" {
		t.Fatalf("quote sent or switched session: running=%v session=%q", a.running, a.currentSession)
	}
}

// A menu opened on one task must not insert into a draft after the person
// switched tasks while it stayed open.
func TestQuoteMarkdownMenuDoesNotCrossSessions(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })

	a := quoteTestApp("Quoted text.")
	a.draft = "original"
	tester := newTestWindow(t, a.view, 1180, 760)
	rect, ok := tester.Find("Quoted text.")
	if !ok {
		t.Fatalf("reply did not render: %q", tester.Texts())
	}
	point := ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
	tester.ClickAt(point)
	tester.Command("selectAll")
	tester.RightClickAt(point)
	if !slices.Contains(tester.Menu(), T("引用到输入框")) {
		t.Fatalf("quote missing from menu: %q", tester.Menu())
	}

	a.currentSession = "s2"
	if err := tester.ChooseMenuItem(T("引用到输入框")); err != nil {
		t.Fatal(err)
	}
	if a.draft != "original" {
		t.Fatalf("stale menu polluted the new session's draft: %q", a.draft)
	}
}

// Quoting keeps the draft and the selected Markdown's own syntax, normalizes
// line endings, and leaves a whitespace-only selection alone.
func TestQuoteMarkdownLinesNormalizesAndPreservesDraft(t *testing.T) {
	if got, want := quoteMarkdownLines("line one\r\n\r\n**line three**\r\n"), "> line one\n> \n> **line three**"; got != want {
		t.Fatalf("quoted = %q, want %q", got, want)
	}
	if got := quoteMarkdownLines(" \n\t"); got != "" {
		t.Fatalf("whitespace selection quoted as %q", got)
	}

	a := testApp()
	a.draft = "keep\nthis"
	a.attachments = []attachment{{Name: "keep.txt"}}
	a.quoteIntoDraft("first\n\nsecond")
	if got, want := a.draft, "keep\nthis\n\n> first\n> \n> second"; got != want {
		t.Fatalf("draft = %q, want %q", got, want)
	}
	if len(a.attachments) != 1 {
		t.Fatalf("attachments changed: %+v", a.attachments)
	}

	a.draft = ""
	a.quoteIntoDraft("only")
	if a.draft != "> only" {
		t.Fatalf("empty draft quote = %q", a.draft)
	}
}

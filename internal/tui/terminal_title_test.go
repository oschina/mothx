package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestTerminalTitleLifecycle(t *testing.T) {
	var output strings.Builder
	a := &App{session: newFooterSession(t), title: terminalTitle{out: &output}}
	check := func(want string) {
		t.Helper()
		if got := output.String(); got != ansi.SetWindowTitle(want) {
			t.Fatalf("title output = %q, want title %q", got, want)
		}
		output.Reset()
	}
	a.refreshTerminalTitle()
	check("MothX - footer-project")
	a.refreshTerminalTitle()
	if output.Len() != 0 {
		t.Fatal("repeated idle title")
	}
	if _, err := a.session.AppendSessionTitle("修复\n标题\x07\x1b\u202e", "manual"); err != nil {
		t.Fatal(err)
	}
	a.isThinking = true
	a.Update(spinnerTickMsg{})
	check("⠙ 修复 标题 - footer-project")
	a.waitingForApproval = true
	a.Update(spinnerTickMsg{})
	check("[ ! ] 修复 标题 - footer-project")
	a.waitingForApproval = false
	a.waitingForQuestion = true
	if got := a.titlePrefix(a.title.waitingSince.Add(time.Second)); got != "[ . ] " {
		t.Fatalf("waiting prefix = %q", got)
	}
	a.waitingForQuestion = false
	a.isThinking = false
	a.Update(spinnerTickMsg{})
	check("修复 标题 - footer-project")
	a.ClearTerminalTitle()
	check("")
	a.ClearTerminalTitle()
	if output.Len() != 0 {
		t.Fatal("cleared unmanaged title")
	}
}

func TestTerminalTitleSafeParts(t *testing.T) {
	title := terminalTitle{ascii: true}
	if got := title.part("a中文\u009c\tb"); got != "a b" {
		t.Fatalf("screen title = %q", got)
	}
	title.ascii = false
	if got := title.part(strings.Repeat("字", 60)); got != strings.Repeat("字", 45)+"..." {
		t.Fatalf("long title = %q", got)
	}
}

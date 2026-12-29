package tui

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

type terminalTitle struct {
	out          io.Writer
	ascii        bool
	last         string
	leafID       string
	cwd          string
	base         string
	waitingSince time.Time
}

func newTerminalTitle() terminalTitle {
	if !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("TERM") == "dumb" {
		return terminalTitle{}
	}
	// GNU Screen can truncate Unicode title characters to control bytes.
	return terminalTitle{out: os.Stdout, ascii: os.Getenv("STY") != ""}
}

// Both session names and paths are untrusted OSC payloads.
func (t *terminalTitle) part(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r), unicode.IsControl(r):
			return ' '
		case !unicode.IsPrint(r), t.ascii && r > '~':
			return -1
		default:
			return r
		}
	}, s)
	chars := []rune(strings.Join(strings.Fields(s), " "))
	if len(chars) > 48 {
		return string(chars[:45]) + "..."
	}
	return string(chars)
}

func (a *App) refreshTerminalTitle() {
	t := &a.title
	if t.out == nil {
		return
	}
	// Avoid scanning the transcript for a name on every spinner or input tick.
	leafID := ""
	if a.session != nil {
		if leaf := a.session.GetLeafID(); leaf != nil {
			leafID = *leaf
		}
	}
	cwd := a.currentCwd()
	if t.base == "" || t.leafID != leafID || t.cwd != cwd {
		t.leafID, t.cwd = leafID, cwd
		t.base = a.terminalTitleBase(cwd)
	}
	t.write(a.titlePrefix(time.Now()) + t.base)
}

func (a *App) terminalTitleBase(cwd string) string {
	t := &a.title
	name := "MothX"
	if a.session != nil {
		if info, ok := a.session.GetLatestSessionInfo(); ok {
			if label := t.part(info.Name); label != "" {
				name = label
			}
		}
	}
	if project := t.part(filepath.Base(cwd)); project != "" && project != "." && project != name {
		name += " - " + project
	}
	return name
}

func (a *App) titlePrefix(now time.Time) string {
	t := &a.title
	if a.waitingForApproval || a.waitingForQuestion {
		if t.waitingSince.IsZero() {
			t.waitingSince = now
		}
		if now.Sub(t.waitingSince)/time.Second%2 == 0 {
			return "[ ! ] "
		}
		return "[ . ] "
	}
	t.waitingSince = time.Time{}
	if !a.isAgentActive() {
		return ""
	}
	if t.ascii {
		return []string{"| ", "/ ", "- ", "\\ "}[a.spinnerIndex%4]
	}
	return spinnerChars[a.spinnerIndex] + " "
}

func (t *terminalTitle) write(title string) {
	if title == t.last {
		return
	}
	if _, err := io.WriteString(t.out, ansi.SetWindowTitle(title)); err == nil {
		t.last = title
	}
}

// ClearTerminalTitle clears only a title written during this TUI run.
func (a *App) ClearTerminalTitle() { a.title.write("") }

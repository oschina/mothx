package tui

import (
	"bytes"
	"fmt"
	"io"
	"sync/atomic"
)

type cursorTarget struct{ below, col int }

// CursorSource reports the position calculated by the most recent View.
func (a *App) CursorSource() func() (int, int, bool) {
	a.terminal = &cursorOutput{}
	return func() (int, int, bool) {
		if target := a.terminal.target.Load(); target != nil {
			return target.below, target.col, true
		}
		return 0, 0, false
	}
}

// MothX TUI v0.0.5 emits each normal-screen frame in a single Write and
// assumes the next repaint starts on the last live row. Keep the hidden
// hardware cursor at the editor between frames for IME candidate windows.
// Program serializes writes, including Println and terminal teardown.
type cursorOutput struct {
	out     io.Writer
	target  atomic.Pointer[cursorTarget]
	parked  *cursorTarget
	stopped bool
}

// CursorOutput connects the composer layout to the terminal frame writer.
func (a *App) CursorOutput(out io.Writer) io.Writer {
	a.terminal = &cursorOutput{out: out}
	return a.terminal
}

func (w *cursorOutput) Write(p []byte) (int, error) {
	if bytes.HasSuffix(p, []byte("\x1b[?25h\x1b[0m")) {
		w.stopped = true
	}
	var next *cursorTarget
	if !w.stopped && bytes.HasSuffix(p, []byte("\x1b[0m\x1b[?7h")) {
		next = w.target.Load()
	}
	if w.parked == nil && next == nil {
		return w.out.Write(p)
	}
	buf := make([]byte, 0, len(p)+48)
	if prev := w.parked; prev != nil && prev.below > 0 {
		buf = fmt.Appendf(buf, "\x1b[%dB", prev.below)
	}
	buf = append(buf, p...)
	if next != nil {
		if next.below > 0 {
			buf = fmt.Appendf(buf, "\x1b[%dA", next.below)
		}
		buf = fmt.Appendf(buf, "\x1b[%dG", next.col+1)
	}
	n, err := w.out.Write(buf)
	if err != nil {
		return 0, err
	}
	if n != len(buf) {
		return 0, io.ErrShortWrite
	}
	w.parked = next
	return len(p), nil
}

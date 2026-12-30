package main

import (
	"bytes"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/startvibecoding/mothx-tui"
	"golang.org/x/term"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/tui"
)

func TestTUIProgramRestoresTerminal(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("TERM", "dumb") // Keep the test runner's own terminal title untouched.
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("pseudo-terminal unavailable: %v", err)
	}
	defer master.Close()
	defer slave.Close()
	if err := pty.Setsize(slave, &pty.Winsize{Rows: 16, Cols: 60}); err != nil {
		t.Fatal(err)
	}
	fd := int(slave.Fd())
	initial, err := term.GetState(fd)
	if err != nil {
		t.Fatal(err)
	}
	app := tui.NewApp(nil, nil, config.DefaultSettings(), nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	program := newTUIProgram(app, slave, slave)
	defer app.Shutdown()
	// Wait for bracketed paste mode before writing Ctrl+C, so the terminal
	// delivers the byte to the application instead of generating a signal.
	var output bytes.Buffer
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		sent := false
		for {
			n, err := master.Read(buf)
			output.Write(buf[:n])
			if err != nil {
				return
			}
			if !sent && bytes.Contains(output.Bytes(), []byte("\x1b[?2004h")) {
				sent = true
				if _, err := io.WriteString(master, "/mo\t\x03"); err != nil {
					return
				}
			}
		}
	}()
	timeout := time.AfterFunc(5*time.Second, func() { program.Send(mothxui.QuitMsg{}) })
	_, err = program.Run()
	if !timeout.Stop() {
		t.Error("Ctrl+C did not stop the program")
	}
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an interrupted stream being committed after Run has already
	// emitted its cursor restore sequence.
	program.Println("late transcript")
	finishTUIProgram(app, slave)
	restored, err := term.GetState(fd)
	if err != nil || !reflect.DeepEqual(initial, restored) {
		t.Fatalf("terminal attributes were not restored: %v", err)
	}
	slave.Close()
	<-readDone
	if bytes.LastIndex(output.Bytes(), []byte("\x1b[?25h")) <= bytes.LastIndex(output.Bytes(), []byte("\x1b[?25l")) {
		t.Fatal("last transcript repaint left the cursor hidden")
	}
	for _, seq := range []string{"\x1b[?1004h", "\x1b[?2004h", "\x1b[2G", "/mode ", "\x1b[8G", "\x1b[?2004l", "\x1b[?1004l", "\x1b[?25h"} {
		if !bytes.Contains(output.Bytes(), []byte(seq)) {
			t.Errorf("terminal output missing %q", seq)
		}
	}
}

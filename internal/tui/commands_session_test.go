package tui

import (
	"path/filepath"
	"testing"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func newSessionsDialogTestApp(t *testing.T, sessionID string) (*App, string) {
	t.Helper()
	t.Cleanup(func() { _ = session.CloseDatabases() })
	cwd := t.TempDir()
	sessionDir := filepath.Join(t.TempDir(), "sessions")
	sess := session.New(cwd, sessionDir)
	if err := sess.InitWithID(sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.AppendMessage(provider.NewUserMessage("hello")); err != nil {
		t.Fatal(err)
	}
	return &App{session: sess, translator: i18n.New(i18n.LanguageEN), width: 100, height: 30}, cwd
}

func TestSessionsDialogLoadsOffUpdateLoop(t *testing.T) {
	app, _ := newSessionsDialogTestApp(t, "tui-current")

	cmd := app.handleCommand("/sessions")
	if cmd == nil {
		t.Fatal("/sessions did not schedule a background load")
	}
	if !app.sessionsDialog.Open || !app.sessionsDialog.Loading {
		t.Fatalf("dialog state = %+v, want open and loading", app.sessionsDialog)
	}
	if len(app.sessionsDialog.Items) != 0 {
		t.Fatalf("items loaded synchronously: %#v", app.sessionsDialog.Items)
	}

	msg := cmd()
	if _, ok := msg.(sessionsDialogLoadedMsg); !ok {
		t.Fatalf("load message = %T, want sessionsDialogLoadedMsg", msg)
	}
	app.Update(msg)
	if app.sessionsDialog.Loading {
		t.Fatal("dialog still loading after load message")
	}
	if len(app.sessionsDialog.Items) != 1 || app.sessionsDialog.Items[0].ID != "tui-current" {
		t.Fatalf("items = %#v, want the current session", app.sessionsDialog.Items)
	}
	if app.sessionsDialog.Cursor != 0 {
		t.Fatalf("cursor = %d, want current session row 0", app.sessionsDialog.Cursor)
	}
}

func TestSessionsDialogIgnoresStaleLoadAfterClose(t *testing.T) {
	app, _ := newSessionsDialogTestApp(t, "tui-stale")

	cmd := app.handleCommand("/sessions")
	if cmd == nil {
		t.Fatal("/sessions did not schedule a background load")
	}
	app.closeSessionsDialog()
	app.Update(cmd())
	if app.sessionsDialog.Open || len(app.sessionsDialog.Items) != 0 {
		t.Fatalf("stale load reopened/replaced dialog: %+v", app.sessionsDialog)
	}
}

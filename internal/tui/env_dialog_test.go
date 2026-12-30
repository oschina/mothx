package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
)

// A corrupt env.json must never be silently replaced by an empty save.
func TestEnvDialogCorruptFileDisablesSave(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	path := config.GlobalEnvPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"vars":`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}

	a := NewApp(nil, nil, nil, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)
	a.openEnvDialog()
	if !a.envDialog.Open || !a.envDialog.LoadFailed {
		t.Fatalf("env dialog = %#v, want open with LoadFailed", a.envDialog)
	}

	// Done must be disabled while the load failed.
	a.envDialog.Cursor = len(a.envKeys()) + 1
	a.handleEnvKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) {
		t.Fatalf("corrupt env.json was overwritten: %v", err)
	}
	if a.envDialog.Error == "" {
		t.Fatal("saving was not blocked with an error")
	}

	// The explicit recovery path backs the file aside and re-enables saving.
	a.handleEnvKey(mothxui.KeyMsg{Type: mothxui.KeyRunes, Runes: []rune{'r'}})
	if a.envDialog.LoadFailed {
		t.Fatal("rebuild did not clear the failed state")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt file was not moved aside: %v", err)
	}
}

func TestEnvCommandsPreserveValueAndValidateArity(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	a := &App{}
	a.handleCommand("/env set EXAMPLE two  words")
	a.handleCommand("/env clear extra")
	if got := config.LoadEnv().Vars["EXAMPLE"]; got != "two  words" {
		t.Fatalf("EXAMPLE = %q", got)
	}
	a.handleCommand("/env unset EXAMPLE")
	if _, ok := config.LoadEnv().Vars["EXAMPLE"]; ok {
		t.Fatal("EXAMPLE still set")
	}
}

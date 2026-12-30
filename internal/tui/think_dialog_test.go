package tui

import (
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
)

func TestThinkCommandOpensDialogAndAppliesSelection(t *testing.T) {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	model := &provider.Model{ID: "reasoning-model", Name: "Reasoning Model", Reasoning: true}
	a := NewApp(nil, model, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.handleCommand("/think")
	if !a.thinkDialog.Open {
		t.Fatal("/think did not open the thinking-level dialog")
	}
	if a.thinkDialog.Current != string(provider.ThinkingMedium) {
		t.Fatalf("dialog current = %q, want medium", a.thinkDialog.Current)
	}
	if a.thinkDialog.Cursor != 3 {
		t.Fatalf("dialog cursor = %d, want medium index", a.thinkDialog.Cursor)
	}

	if handled, _ := a.handleThinkKey(mothxui.KeyMsg{Type: mothxui.KeyUp}); !handled {
		t.Fatal("up key was not handled by the thinking-level dialog")
	}
	if a.thinkDialog.Cursor != 2 {
		t.Fatalf("cursor after up = %d, want 2", a.thinkDialog.Cursor)
	}

	a.thinkDialog.Cursor = 5 // xhigh
	if handled, _ := a.handleThinkKey(mothxui.KeyMsg{Type: mothxui.KeyEnter}); !handled {
		t.Fatal("enter key was not handled by the thinking-level dialog")
	}
	if got := a.effectiveThinkingLevel(); got != provider.ThinkingXHigh {
		t.Fatalf("effective thinking level = %q, want xhigh", got)
	}
	if a.thinkDialog.Open {
		t.Fatal("dialog stayed open after applying a selection")
	}
	joined := stripANSI(strings.Join(a.messages, "\n"))
	if !strings.Contains(joined, "Thinking level set to: XHIGH") {
		t.Fatalf("selection status missing: %q", joined)
	}
}

func TestThinkCommandAcceptsArgumentAndRejectsInvalidLevel(t *testing.T) {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	model := &provider.Model{ID: "reasoning-model", Name: "Reasoning Model", Reasoning: true}
	a := NewApp(nil, model, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.handleCommand("/think low")
	if got := a.effectiveThinkingLevel(); got != provider.ThinkingLow {
		t.Fatalf("effective thinking level = %q, want low", got)
	}

	a.handleCommand("/think turbo")
	if got := a.effectiveThinkingLevel(); got != provider.ThinkingLow {
		t.Fatalf("invalid selection changed level to %q", got)
	}
	joined := stripANSI(strings.Join(a.messages, "\n"))
	if !strings.Contains(joined, "Invalid thinking level") {
		t.Fatalf("invalid-level error missing: %q", joined)
	}
}

func TestThinkCommandRejectsNonReasoningModel(t *testing.T) {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	model := &provider.Model{ID: "plain-model", Name: "Plain Model"}
	a := NewApp(nil, model, settings, nil, nil, "", "", "", nil, "agent", false, nil, nil, nil)

	a.handleCommand("/think")
	if a.thinkDialog.Open {
		t.Fatal("dialog opened for a non-reasoning model")
	}
	joined := stripANSI(strings.Join(a.messages, "\n"))
	if !strings.Contains(joined, "does not support thinking levels") {
		t.Fatalf("unsupported-model error missing: %q", joined)
	}
}

package skills

import (
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestPanelCurrentGuardsVisibilityAndGeneration(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.Panels["skills|skills"] = true
	h.Reload = 7
	panel.Seq = 5

	if !panel.Current(h, 5, 7) {
		t.Fatal("fresh response rejected")
	}
	if panel.Current(h, 4, 7) || panel.Current(h, 5, 6) {
		t.Fatal("stale response accepted")
	}
	h.Panels["skills|skills"] = false
	if panel.Current(h, 5, 7) {
		t.Fatal("hidden skills page accepted")
	}
}

func TestPanelInvalidateBumpsSequence(t *testing.T) {
	panel := NewPanel()
	panel.Loaded = true
	panel.Seq = 3

	panel.Invalidate()

	if panel.Seq != 4 || panel.Loaded {
		t.Fatalf("invalidate did not reset the projection: seq=%d loaded=%v", panel.Seq, panel.Loaded)
	}
}

func TestPanelCapableFollowsFeatureKey(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	if panel.Capable(h) {
		t.Fatal("panel capable without manageSkills")
	}
	h.Features["manageSkills"] = true
	if !panel.Capable(h) {
		t.Fatal("panel not capable with manageSkills")
	}
}

func TestPanelNotifiesHostAfterWrite(t *testing.T) {
	panel := NewPanel()
	notify := 0
	panel.OnChanged = func() { notify++ }
	panel.notifyChanged()
	if notify != 1 {
		t.Fatalf("OnChanged fired %d times, want 1", notify)
	}
	panel.OnChanged = nil
	panel.notifyChanged()
	if notify != 1 {
		t.Fatalf("nil OnChanged must be ignored, got %d", notify)
	}
}

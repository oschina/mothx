package skills

import (
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestPanelCurrentGuardsGenerationNotVisibility(t *testing.T) {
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
	if !panel.Current(h, 5, 7) {
		t.Fatalf("a still-current response must still apply after leaving the page; otherwise its busy flag latches")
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

func TestStartLoadReleasesAbandonedToggle(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.Features["manageSkills"] = true
	h.Panels["skills|skills"] = true
	h.SelectedCwd = "/work/project"
	panel.Toggling = "alpha"

	panel.StartLoad(h)

	if panel.Toggling != "" {
		t.Fatalf("a new load must release the toggle mark it abandons: %q", panel.Toggling)
	}
}

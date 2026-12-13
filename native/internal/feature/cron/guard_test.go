package cron

import (
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestPanelCurrentGuardsGenerationNotVisibility(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.Panels["automation|cron"] = true
	h.Reload = 7
	panel.Seq = 5

	if !panel.Current(h, 5, 7) {
		t.Fatal("fresh response rejected")
	}
	if panel.Current(h, 4, 7) || panel.Current(h, 5, 6) {
		t.Fatal("stale response accepted")
	}
	h.Panels["automation|cron"] = false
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
		t.Fatal("panel capable without manageCron")
	}
	h.Features["manageCron"] = true
	if !panel.Capable(h) {
		t.Fatal("panel not capable with manageCron")
	}
}

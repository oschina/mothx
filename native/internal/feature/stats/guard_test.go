package stats

import (
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestPanelCurrentGuardsGenerationNotVisibility(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.SettingsVisible = true
	h.SettingsTabName = "stats"
	h.Reload = 7
	panel.Seq = 5

	if !panel.Current(h, 5, 7) {
		t.Fatal("fresh response rejected")
	}
	if panel.Current(h, 4, 7) || panel.Current(h, 5, 6) {
		t.Fatal("stale response accepted")
	}
	h.SettingsVisible = false
	if !panel.Current(h, 5, 7) {
		t.Fatalf("a still-current response must still apply after the surface closes; otherwise its busy flag latches")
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
		t.Fatal("panel capable without manageStats")
	}
	h.Features["manageStats"] = true
	if !panel.Capable(h) {
		t.Fatal("panel not capable with manageStats")
	}
}

func TestWindowChangeDuringLoadIsQueued(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.SettingsVisible = true
	h.SettingsTabName = "stats"
	h.Features["manageStats"] = true
	panel.Days = 7
	panel.Group = "day"
	panel.Loading = true

	panel.SetWindow(h, 30)
	panel.SetGroup(h, "week")

	if !panel.reloadPending || panel.pendingDays != 30 || panel.pendingGroup != "week" {
		t.Fatalf("window/group change during a load must be queued: pending=%v days=%d group=%q",
			panel.reloadPending, panel.pendingDays, panel.pendingGroup)
	}
	if panel.Days != 30 || panel.Group != "week" {
		t.Fatalf("queued selection must stay visible: days=%d group=%q", panel.Days, panel.Group)
	}

	panel.Loading = false
	seq := panel.Seq
	panel.flushPendingReload(h)
	if panel.reloadPending {
		t.Fatal("flush must clear the pending selection")
	}
	if panel.Days != 30 || panel.Group != "week" || panel.Seq <= seq {
		t.Fatalf("queued selection was not requested: days=%d group=%q seq=%d->%d", panel.Days, panel.Group, seq, panel.Seq)
	}
}

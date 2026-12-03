package mcp

import (
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestPanelCurrentGuardsVisibilityAndGeneration(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.SettingsVisible = true
	h.SettingsTabName = "mcp"
	h.Reload = 7
	panel.Seq = 5

	if !panel.Current(h, 5, 7) {
		t.Fatal("fresh response rejected")
	}
	if panel.Current(h, 4, 7) || panel.Current(h, 5, 6) {
		t.Fatal("stale response accepted")
	}
	h.SettingsVisible = false
	if panel.Current(h, 5, 7) {
		t.Fatal("closed settings accepted")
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
		t.Fatal("panel capable without manageMcp")
	}
	h.Features["manageMcp"] = true
	if !panel.Capable(h) {
		t.Fatal("panel not capable with manageMcp")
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

func TestBuildScopeParamsBindsProjectScopeToASession(t *testing.T) {
	params, err := BuildScopeParams("", "ignored")
	if err != nil || params["scope"] != ScopeGlobal || params["sessionId"] != nil {
		t.Fatalf("empty scope must default to global: %#v err=%v", params, err)
	}
	if _, err := BuildScopeParams(ScopeProject, ""); err == nil {
		t.Fatal("project scope without a session must fail closed")
	}
	params, err = BuildScopeParams(ScopeProject, " s1 ")
	if err != nil || params["scope"] != ScopeProject || params["sessionId"] != "s1" {
		t.Fatalf("project scope params = %#v err=%v", params, err)
	}
	if _, err := BuildScopeParams("workspace", "s1"); err == nil {
		t.Fatal("unknown scope must be rejected")
	}
}

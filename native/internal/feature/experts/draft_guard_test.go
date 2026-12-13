package experts

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func dirtyExpertPanel(t *testing.T) (Panel, *hosttest.Host) {
	t.Helper()
	h := hosttest.New()
	h.Features["manageExperts"] = true
	panel := NewPanel()
	panel.Draft = NewDraft(ScopeGlobal)
	panel.original = cloneDraft(panel.Draft)
	panel.Draft.DisplayZh = "edited"
	return panel, h
}

func TestStartNewRefusesToDiscardUnsavedChanges(t *testing.T) {
	panel, h := dirtyExpertPanel(t)
	before := panel.Draft

	panel.StartNew(h)

	if panel.Draft != before {
		t.Fatal("StartNew replaced a dirty draft instead of refusing")
	}
	if !panel.StatusIsError || !strings.Contains(panel.Status, "未保存") {
		t.Fatalf("missing unsaved-changes refusal: %q", panel.Status)
	}
}

func TestOpenEditorRefusesToReplaceADirtyDraft(t *testing.T) {
	panel, h := dirtyExpertPanel(t)
	panel.List = &ListView{Experts: []Summary{{Name: "other-team", Source: ScopeGlobal}}}
	before := panel.Draft

	panel.OpenEditor(h, "other-team")

	if panel.Draft != before {
		t.Fatal("OpenEditor replaced a dirty draft instead of refusing")
	}
	if !panel.StatusIsError || !strings.Contains(panel.Status, "未保存") {
		t.Fatalf("missing unsaved-changes refusal: %q", panel.Status)
	}
}

func TestCancelEditorReleasesTheGuard(t *testing.T) {
	panel, h := dirtyExpertPanel(t)
	panel.CancelEditor()

	panel.StartNew(h)

	if panel.Draft == nil || panel.Draft.IsNew == false {
		t.Fatalf("cancelled editor must allow a new draft: %+v", panel.Draft)
	}
}

func TestCleanDraftDoesNotBlockSwitching(t *testing.T) {
	panel, h := dirtyExpertPanel(t)
	panel.Draft.DisplayZh = panel.original.DisplayZh

	panel.StartNew(h)

	if panel.Draft == nil || !panel.Draft.IsNew {
		t.Fatalf("a clean draft must not block a new team draft: %+v", panel.Draft)
	}
}

func TestDraftIsBundleRecognizesTheOpenBundle(t *testing.T) {
	panel := NewPanel()
	panel.Draft = &Draft{OriginalName: "alpha", Scope: ScopeGlobal}
	if !panel.draftIsBundle(" alpha ") {
		t.Fatal("the open bundle must be recognized")
	}
	if panel.draftIsBundle("beta") {
		t.Fatal("a different bundle must not be recognized")
	}
}

package desktop

import "testing"

// Page panels load on page entry, but a page can stay open across a reconnect
// whose capability snapshot is not back yet. Loading then would mark a
// perfectly capable panel "unsupported"; the load must wait for the snapshot
// and be re-requested once it arrives.
func TestPagePanelLoadWaitsForCapabilities(t *testing.T) {
	a := testApp()
	a.page = "library"

	a.startKnowledgePanelLoad()
	if a.knowledge.Loaded || a.knowledge.Err != "" {
		t.Fatalf("page panel loaded before capabilities were known: loaded=%v err=%q", a.knowledge.Loaded, a.knowledge.Err)
	}

	a.setFeatures(map[string]bool{"manageKnowledgeBases": true})
	if a.knowledge.Err != "" {
		t.Fatalf("capabilities must not project an unsupported panel: %q", a.knowledge.Err)
	}
}

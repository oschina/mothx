package agent

import (
	"testing"

	"github.com/oschina/mothx/internal/session"
)

// TestTitleRequestRetriesOnLaterRunsUntilSessionIsTitled pins the reused-Agent
// contract used by TUI and ACP: an empty first turn may leave the session
// titleless even after a native title request, so the next run must be able
// to ask again. Once a title is durable, later runs must not request another.
func TestTitleRequestRetriesOnLaterRunsUntilSessionIsTitled(t *testing.T) {
	manager := session.New(t.TempDir(), t.TempDir())
	if err := manager.Init(); err != nil {
		t.Fatalf("init session: %v", err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })

	a := &Agent{config: AgentLoopConfig{Config: Config{RequestTitle: true, Session: manager}}}

	a.beginTitleRequestForRun()
	if !a.claimTitleRequest(0) {
		t.Fatal("first titleless run did not request a native title")
	}
	if a.claimTitleRequest(1) {
		t.Fatal("title was requested outside the first model iteration")
	}

	// Simulate the earlier run ending without producing a title.
	a.beginTitleRequestForRun()
	if !a.claimTitleRequest(0) {
		t.Fatal("later titleless run did not retry the native title request")
	}

	if _, err := manager.AppendSessionTitle("Existing title", "manual"); err != nil {
		t.Fatalf("append session title: %v", err)
	}
	a.beginTitleRequestForRun()
	if a.claimTitleRequest(0) {
		t.Fatal("titled session requested another native title")
	}
}

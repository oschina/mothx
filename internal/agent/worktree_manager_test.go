package agent

import (
	"fmt"
	"strings"
	"testing"
)

type worktreeProviderFunc func(baseCwd string, spec WorktreeSpec) (string, error)

func (f worktreeProviderFunc) ResolveWorktree(baseCwd string, spec WorktreeSpec) (string, error) {
	return f(baseCwd, spec)
}

func TestAgentManagerCreateRequiresWorktreeProvider(t *testing.T) {
	_, m := newTestFactoryAndManager(t)
	parent, createErr := m.Create(AgentOptions{})
	if createErr != nil {
		t.Fatal(createErr)
	}
	_, err := m.Create(AgentOptions{ParentID: parent.ID(), Worktree: &WorktreeSpec{}})
	if err == nil || !strings.Contains(err.Error(), "no worktree provider") {
		t.Fatalf("err = %v, want a missing-provider error", err)
	}
}

func TestAgentManagerCreateResolvesRequestedWorktree(t *testing.T) {
	var gotBase string
	var gotSpec WorktreeSpec
	called := false
	_, m := newTestFactoryAndManager(t)
	parent, createErr := m.Create(AgentOptions{})
	if createErr != nil {
		t.Fatal(createErr)
	}
	m.SetWorktreeProvider(worktreeProviderFunc(func(baseCwd string, spec WorktreeSpec) (string, error) {
		called = true
		gotBase = baseCwd
		gotSpec = spec
		return "/repo/.wt/child", nil
	}))

	_, err := m.Create(AgentOptions{ParentID: parent.ID(), WorkDir: "/repo", Worktree: &WorktreeSpec{Name: "child"}})
	if !called {
		t.Fatal("worktree provider was not called for an explicit request")
	}
	if gotBase != "/repo" || gotSpec.Name != "child" {
		t.Fatalf("provider got base=%q spec=%+v", gotBase, gotSpec)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestAgentManagerPerChildPolicyTriggersWorktree(t *testing.T) {
	called := false
	_, m := newTestFactoryAndManager(t)
	parent, createErr := m.Create(AgentOptions{})
	if createErr != nil {
		t.Fatal(createErr)
	}
	m.SetWorktreeProvider(worktreeProviderFunc(func(baseCwd string, spec WorktreeSpec) (string, error) {
		called = true
		return "/repo/.wt/auto", nil
	}))
	m.SetWorktreePerChild(true)

	_, _ = m.Create(AgentOptions{ParentID: parent.ID(), WorkDir: "/repo"})
	if !called {
		t.Fatal("per-child policy must request a worktree without an explicit spec")
	}
}

func TestAgentManagerOptionalWorktreeFallsBackToWorkspace(t *testing.T) {
	_, m := newTestFactoryAndManager(t)
	parent, createErr := m.Create(AgentOptions{})
	if createErr != nil {
		t.Fatal(createErr)
	}
	m.SetWorktreeProvider(worktreeProviderFunc(func(baseCwd string, spec WorktreeSpec) (string, error) {
		return "", fmt.Errorf("not a git repository")
	}))

	// Optional: keep the inherited workspace and continue into the factory.
	called := false
	m.SetWorktreeProvider(worktreeProviderFunc(func(baseCwd string, spec WorktreeSpec) (string, error) {
		called = true
		return "", fmt.Errorf("not a git repository")
	}))
	_, err := m.Create(AgentOptions{
		ParentID: parent.ID(), WorkDir: "/repo", IsSubAgent: true,
		Worktree: &WorktreeSpec{Optional: true},
	})
	if !called {
		t.Fatal("optional request must still consult the provider")
	}
	if err != nil {
		t.Fatalf("optional failure must not surface as a worktree error, got %v", err)
	}
}

func TestAgentManagerMandatoryWorktreeFailureIsReported(t *testing.T) {
	_, m := newTestFactoryAndManager(t)
	parent, createErr := m.Create(AgentOptions{})
	if createErr != nil {
		t.Fatal(createErr)
	}
	m.SetWorktreeProvider(worktreeProviderFunc(func(string, WorktreeSpec) (string, error) {
		return "", fmt.Errorf("not a git repository")
	}))
	_, err := m.Create(AgentOptions{ParentID: parent.ID(), WorkDir: "/repo", IsSubAgent: true, Worktree: &WorktreeSpec{Optional: false}})
	if err == nil || !strings.Contains(err.Error(), "resolve sub-agent worktree") {
		t.Fatalf("err = %v, want a worktree resolution error", err)
	}
}

func TestInvalidParentSkipsWorktree(t *testing.T) {
	_, m := newTestFactoryAndManager(t)
	m.SetWorktreeProvider(worktreeProviderFunc(func(string, WorktreeSpec) (string, error) { t.Fatal("unexpected worktree creation"); return "", nil }))
	if _, err := m.Create(AgentOptions{ParentID: "missing", Worktree: &WorktreeSpec{}}); err == nil {
		t.Fatal("accepted missing parent")
	}
}

func TestWorktreeCreationReservesLastChildSlot(t *testing.T) {
	_, m := newTestFactoryAndManager(t)
	parent, err := m.Create(AgentOptions{})
	if err != nil {
		t.Fatal(err)
	}
	opts := AgentOptions{ParentID: parent.ID()}
	for i := 1; i < DefaultSubAgentPolicy().MaxChildren; i++ {
		if _, err := m.Create(opts); err != nil {
			t.Fatal(err)
		}
	}
	started, release := make(chan struct{}), make(chan struct{})
	m.SetWorktreeProvider(worktreeProviderFunc(func(string, WorktreeSpec) (string, error) {
		close(started)
		<-release
		return "", fmt.Errorf("worktree unavailable")
	}))
	finished := make(chan error, 1)
	go func() {
		reserved := opts
		reserved.Worktree = &WorktreeSpec{}
		_, err := m.Create(reserved)
		finished <- err
	}()
	<-started
	_, err = m.Create(opts)
	close(release)
	if err == nil {
		t.Fatal("reserved slot was granted twice")
	}
	if <-finished == nil {
		t.Fatal("expected provider error")
	}
	if _, err = m.Create(opts); err != nil {
		t.Fatalf("reservation leaked: %v", err)
	}
}

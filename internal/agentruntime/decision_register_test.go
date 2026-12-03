package agentruntime

import (
	"errors"
	"testing"
)

func TestRegisterWithPersistCommitsAndRollsBack(t *testing.T) {
	s := &DecisionService{}
	request := DecisionRequest{ID: "d1", RunID: "r1", SessionID: "s1", Kind: DecisionApproval}

	persisted := 0
	if err := s.RegisterWithPersist(request, func(got DecisionRequest) error {
		persisted++
		if got.ID != request.ID || got.RunID != request.RunID {
			t.Fatalf("persisted request = %#v", got)
		}
		return nil
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if persisted != 1 {
		t.Fatalf("persist calls = %d, want 1", persisted)
	}
	if pending := s.Pending(); len(pending) != 1 || pending[0].ID != "d1" {
		t.Fatalf("pending = %#v, want d1", pending)
	}

	// Duplicate registration is rejected before persisting again.
	if err := s.RegisterWithPersist(request, func(DecisionRequest) error {
		t.Fatal("persist must not run for a duplicate")
		return nil
	}); err == nil {
		t.Fatal("duplicate registration succeeded")
	}
}

// A persistence failure must not leave a phantom pending decision; a retry with
// the same identity must be possible afterwards.
func TestRegisterWithPersistFailureLeavesNoPendingDecision(t *testing.T) {
	s := &DecisionService{}
	request := DecisionRequest{ID: "d1", RunID: "r1", SessionID: "s1", Kind: DecisionQuestion}

	persistErr := errors.New("storage unavailable")
	if err := s.RegisterWithPersist(request, func(DecisionRequest) error { return persistErr }); !errors.Is(err, persistErr) {
		t.Fatalf("register error = %v, want the persistence error", err)
	}
	if pending := s.Pending(); len(pending) != 0 {
		t.Fatalf("pending after failed persist = %#v, want none", pending)
	}

	if err := s.RegisterWithPersist(request, func(DecisionRequest) error { return nil }); err != nil {
		t.Fatalf("retry after rollback: %v", err)
	}
	if pending := s.Pending(); len(pending) != 1 {
		t.Fatalf("pending after retry = %#v, want one", pending)
	}
}

func TestRegisterCompatibilityWithoutPersist(t *testing.T) {
	s := &DecisionService{}
	if err := s.Register(DecisionRequest{ID: "d1", RunID: "r1", Kind: DecisionApproval}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if pending := s.Pending(); len(pending) != 1 {
		t.Fatalf("pending = %#v, want one", pending)
	}
}

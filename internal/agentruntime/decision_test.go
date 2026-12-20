package agentruntime

import (
	"errors"
	"testing"
)

func TestDecisionServiceFirstResponseWins(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "approval-1", RunID: "run-1", SessionID: "session-1", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	got, err := service.Resolve(DecisionResolution{ID: request.ID, Kind: DecisionApproval, Status: "resolved", Value: "approve_once"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != request.ID || got.RunID != request.RunID || got.SessionID != request.SessionID || got.Kind != request.Kind {
		t.Fatalf("resolved request = %#v, want %#v", got, request)
	}
	if _, err := service.Resolve(DecisionResolution{ID: request.ID, Kind: DecisionApproval}); err == nil {
		t.Fatal("second resolution unexpectedly succeeded")
	}
}

func TestDecisionServiceRejectsDuplicateAndClearRun(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "question-1", RunID: "run-1", Kind: DecisionQuestion}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	if err := service.Register(request); err == nil {
		t.Fatal("duplicate decision unexpectedly registered")
	}
	cleared := service.ClearRun(request.RunID)
	if len(cleared) != 1 || cleared[0].ID != request.ID || cleared[0].RunID != request.RunID || cleared[0].Kind != request.Kind {
		t.Fatalf("cleared = %#v, want %#v", cleared, []DecisionRequest{request})
	}
	if pending := service.Pending(); len(pending) != 0 {
		t.Fatalf("pending decisions remain: %#v", pending)
	}
}

func TestDecisionServiceRetainsDecisionWhenResolverFails(t *testing.T) {
	var service DecisionService
	if err := service.Register(DecisionRequest{ID: "approval-1", RunID: "run-1", Kind: DecisionApproval}); err != nil {
		t.Fatal(err)
	}
	attempts := 0
	if err := service.Bind("approval-1", func(string) error {
		attempts++
		if attempts == 1 {
			return errors.New("agent callback unavailable")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(DecisionResolution{ID: "approval-1", Kind: DecisionApproval, Value: "allow"}); err == nil {
		t.Fatal("first resolution unexpectedly succeeded")
	}
	if len(service.Pending()) != 1 {
		t.Fatal("failed callback consumed the pending decision")
	}
	if _, err := service.Resolve(DecisionResolution{ID: "approval-1", Kind: DecisionApproval, Value: "allow"}); err != nil {
		t.Fatalf("retry resolution: %v", err)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("successful retry left the decision pending")
	}
}

func TestDecisionServiceDiscardRemovesUncommittablePending(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "approval-1", RunID: "run-1", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ResolveWith(DecisionResolution{
		ID: "approval-1", Kind: DecisionApproval, Status: DecisionStatusResolved, Value: "allow_once",
	}, func(DecisionRequest) error {
		return errors.New("durable commit failed")
	}); err == nil {
		t.Fatal("failed commit unexpectedly resolved the decision")
	}
	if len(service.Pending()) != 1 {
		t.Fatal("failed commit consumed the pending decision before the caller could record a terminal row")
	}
	service.Discard("approval-1")
	if pending := service.Pending(); len(pending) != 0 {
		t.Fatalf("discard left a pending decision: %#v", pending)
	}
	if _, err := service.Resolve(DecisionResolution{ID: "approval-1", Kind: DecisionApproval}); err == nil {
		t.Fatal("discarded decision remained resolvable")
	}
}

func TestDecisionServiceRegisterRejectsNilReceiver(t *testing.T) {
	var service *DecisionService
	err := service.Register(DecisionRequest{ID: "decision-1", RunID: "run-1", Kind: DecisionApproval})
	if err == nil || err.Error() != "decision service is nil" {
		t.Fatalf("Register error = %v, want nil service error", err)
	}
}

func TestDecisionServiceResolutionIsIdempotentOnlyForExactValue(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "approval-idempotent", RunID: "run-1", SessionID: "session-1", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	resolution := DecisionResolution{ID: request.ID, Kind: request.Kind, Status: "resolved", Value: "allow"}
	if _, err := service.Resolve(resolution); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(resolution); err != nil {
		t.Fatalf("exact duplicate resolution: %v", err)
	}
	if _, err := service.ResolvePendingWith(resolution, func(DecisionRequest) error {
		t.Fatal("an identical reply committed twice")
		return nil
	}); err == nil {
		t.Fatal("an identical reply won a resolved decision")
	}
	if _, err := service.Resolve(DecisionResolution{ID: request.ID, Kind: request.Kind, Status: "resolved", Value: "deny"}); err == nil {
		t.Fatal("conflicting duplicate resolution unexpectedly succeeded")
	}
}

func TestDecisionServiceClearRunWithValueRetainsCallbackFailures(t *testing.T) {
	var service DecisionService
	if err := service.Register(DecisionRequest{ID: "decision-clear", RunID: "run-1", Kind: DecisionQuestion}); err != nil {
		t.Fatal(err)
	}
	attempts := 0
	if err := service.Bind("decision-clear", func(string) error {
		attempts++
		if attempts == 1 {
			return errors.New("callback unavailable")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if cleared := service.ClearRunWithValue("run-1", ""); len(cleared) != 0 {
		t.Fatalf("failed callback cleared %d decisions", len(cleared))
	}
	if len(service.Pending()) != 1 {
		t.Fatal("failed callback did not retain pending decision")
	}
	if cleared := service.ClearRunWithValue("run-1", ""); len(cleared) != 1 {
		t.Fatalf("retry cleared %d decisions, want 1", len(cleared))
	}
}

func TestDecisionServiceResolveWithRetainsPendingOnCommitFailure(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "decision-commit", RunID: "run-1", SessionID: "session-1", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	attempts := 0
	delivered := 0
	if err := service.Bind(request.ID, func(string) error {
		delivered++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ResolveWith(DecisionResolution{ID: request.ID, Kind: request.Kind, Value: "allow"}, func(DecisionRequest) error {
		attempts++
		return errors.New("persistence unavailable")
	}); err == nil {
		t.Fatal("ResolveWith unexpectedly succeeded")
	}
	if len(service.Pending()) != 1 || delivered != 0 {
		t.Fatal("commit failure consumed or delivered the pending decision")
	}
	resolved, err := service.ResolveWith(DecisionResolution{ID: request.ID, Kind: request.Kind, Value: "allow"}, func(got DecisionRequest) error {
		if got.ID != request.ID || got.RunID != request.RunID {
			t.Fatalf("commit request = %#v, want %#v", got, request)
		}
		return nil
	})
	if err != nil || resolved.RunID != request.RunID {
		t.Fatalf("retry ResolveWith = %#v, %v", resolved, err)
	}
	if attempts != 1 || len(service.Pending()) != 0 || delivered != 1 {
		t.Fatalf("attempts=%d pending=%#v", attempts, service.Pending())
	}
}

func TestApprovalCancelledDuringCommitDeniesWaitingTool(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "approval", RunID: "run", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	var delivered []string
	if err := service.Bind(request.ID, func(value string) error {
		delivered = append(delivered, value)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := service.ResolveWith(DecisionResolution{ID: request.ID, Value: "approve_once"}, func(DecisionRequest) error {
		service.ClearRunWithValue(request.RunID, "")
		return nil
	})
	if err == nil || len(delivered) != 1 || delivered[0] != "" || len(service.Pending()) != 0 {
		t.Fatalf("cancelled approval err=%v delivered=%q pending=%v", err, delivered, service.Pending())
	}
}

func TestDecisionCleanupAfterFailedResolution(t *testing.T) {
	for _, action := range []string{"clear", "cancel", "discard"} {
		var service DecisionService
		request := DecisionRequest{ID: "approval", RunID: "run", Kind: DecisionApproval}
		if err := service.Register(request); err != nil {
			t.Fatal(err)
		}
		failure := errors.New("commit failed")
		_, err := service.ResolveWith(DecisionResolution{ID: request.ID, Kind: request.Kind, Status: DecisionStatusResolved}, func(DecisionRequest) error {
			switch action {
			case "clear":
				service.ClearRun(request.RunID)
			case "cancel":
				service.ClearRunWithValue(request.RunID, "cancelled")
			case "discard":
				service.Discard(request.ID)
			}
			return failure
		})
		if !errors.Is(err, failure) || len(service.Pending()) != 0 {
			t.Fatalf("%s left a pending decision: %v", action, err)
		}
	}
}

func TestDecisionClearRunDoesNotRaceInFlightResolution(t *testing.T) {
	var service DecisionService
	request := DecisionRequest{ID: "approval-race", RunID: "run-race", Kind: DecisionApproval}
	if err := service.Register(request); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	resolverCalls := 0
	if err := service.Bind(request.ID, func(string) error {
		resolverCalls++
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := service.Resolve(DecisionResolution{
			ID: request.ID, Kind: DecisionApproval, Status: DecisionStatusResolved, Value: "approve_once",
		})
		done <- err
	}()
	<-started
	// Cancellation paths must not invoke the resolver a second time or overwrite
	// the in-flight resolution.
	if cleared := service.ClearRunWithValue(request.RunID, "cancelled"); len(cleared) != 0 {
		t.Fatalf("ClearRunWithValue cleared in-flight decision: %#v", cleared)
	}
	if cleared := service.ClearRun(request.RunID); len(cleared) != 0 {
		t.Fatalf("ClearRun cleared in-flight decision: %#v", cleared)
	}
	service.Discard(request.ID)
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("in-flight resolution failed: %v", err)
	}
	if resolverCalls != 1 {
		t.Fatalf("resolver calls = %d, want 1", resolverCalls)
	}
	if _, err := service.Resolve(DecisionResolution{
		ID: request.ID, Kind: DecisionApproval, Status: DecisionStatusResolved, Value: "deny",
	}); err == nil {
		t.Fatal("conflicting resolution succeeded after in-flight resolution")
	}
}

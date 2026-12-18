package agentruntime

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/session"
)

func seedDecisionTestRun(t *testing.T, sessionDir string, run DurableRun) DurableRun {
	t.Helper()
	if run.Status == "" {
		run.Status = "failed"
	}
	if run.Source == "" {
		run.Source = "tui"
	}
	if run.StartedAt.IsZero() {
		run.StartedAt = time.Now()
	}
	if err := (RunStore{SessionDir: sessionDir}).Create(run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	return run
}

func seedDecisionEvent(t *testing.T, sessionDir string, record DecisionRecord, eventType string) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"decision": record})
	if _, err := (SessionRunEventSink{SessionDir: sessionDir}).Record(RunEvent{
		SessionID: record.SessionID, RunID: record.RunID,
		EventType: eventType, Source: "tui", Status: record.Status, Data: data,
	}); err != nil {
		t.Fatalf("record decision event: %v", err)
	}
}

func latestDecisionStatus(t *testing.T, sessionDir, sessionID, decisionID string) string {
	t.Helper()
	events, err := session.ListSessionRunEvents(sessionDir, sessionID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	latest := ""
	for _, event := range events {
		var envelope struct {
			Decision DecisionRecord `json:"decision"`
		}
		if json.Unmarshal(event.Data, &envelope) == nil && envelope.Decision.ID == decisionID {
			latest = envelope.Decision.Status
		}
	}
	return latest
}

func newDecisionTestSession(t *testing.T) (string, string) {
	t.Helper()
	sessionDir := t.TempDir()
	mgr := session.New(t.TempDir(), sessionDir)
	if err := mgr.Init(); err != nil {
		t.Fatal(err)
	}
	return sessionDir, mgr.GetHeader().ID
}

// A pending decision whose run is no longer active can never be answered:
// session-load rehydration terminalizes it instead of reviving it.
func TestRehydrateSessionDecisionsTerminalizesUnrecoverablePending(t *testing.T) {
	sessionDir, sessionID := newDecisionTestSession(t)
	run := seedDecisionTestRun(t, sessionDir, DurableRun{ID: "run-dead", SessionID: sessionID, Status: "failed"})
	request := DecisionRequest{ID: "question-1", SessionID: sessionID, RunID: run.ID, Kind: DecisionQuestion}
	record, err := NewDecisionRequestRecordWithDeadline(request, nil, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	seedDecisionEvent(t, sessionDir, record, "decision_pending")

	decisions := &DecisionService{}
	if err := RehydrateSessionDecisions(t.Context(), decisions, DecisionRehydrateOptions{SessionDir: sessionDir, SessionID: sessionID, Source: "tui"}); err != nil {
		t.Fatal(err)
	}
	if got := latestDecisionStatus(t, sessionDir, sessionID, request.ID); got != DecisionStatusCancelled {
		t.Fatalf("latest decision status = %q, want cancelled", got)
	}
	if pending := decisions.Pending(); len(pending) != 0 {
		t.Fatalf("dead run's decision was rehydrated: %#v", pending)
	}
}

func TestRehydrateSessionDecisionsTerminalizesExpired(t *testing.T) {
	sessionDir, sessionID := newDecisionTestSession(t)
	run := seedDecisionTestRun(t, sessionDir, DurableRun{ID: "run-dead", SessionID: sessionID, Status: "failed"})
	request := DecisionRequest{ID: "approval-1", SessionID: sessionID, RunID: run.ID, Kind: DecisionApproval}
	record, err := NewDecisionRequestRecordWithDeadline(request, nil, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	seedDecisionEvent(t, sessionDir, record, "decision_pending")

	if err := RehydrateSessionDecisions(t.Context(), nil, DecisionRehydrateOptions{SessionDir: sessionDir, SessionID: sessionID, Source: "tui"}); err != nil {
		t.Fatal(err)
	}
	if got := latestDecisionStatus(t, sessionDir, sessionID, request.ID); got != DecisionStatusTimedOut {
		t.Fatalf("latest decision status = %q, want timed_out", got)
	}
}

// An active run's pending decisions belong to the live owner: they are
// rehydrated for projection, never terminalized by another session opener.
func TestRehydrateSessionDecisionsKeepsActiveRunPending(t *testing.T) {
	sessionDir, sessionID := newDecisionTestSession(t)
	run := seedDecisionTestRun(t, sessionDir, DurableRun{ID: "run-live", SessionID: sessionID, Status: "running"})
	request := DecisionRequest{ID: "question-1", SessionID: sessionID, RunID: run.ID, Kind: DecisionQuestion}
	record, err := NewDecisionRequestRecordWithDeadline(request, nil, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	seedDecisionEvent(t, sessionDir, record, "decision_pending")

	decisions := &DecisionService{}
	if err := RehydrateSessionDecisions(t.Context(), decisions, DecisionRehydrateOptions{SessionDir: sessionDir, SessionID: sessionID, Source: "tui"}); err != nil {
		t.Fatal(err)
	}
	if got := latestDecisionStatus(t, sessionDir, sessionID, request.ID); got != DecisionStatusPending {
		t.Fatalf("active run's decision was rewritten: %q", got)
	}
	if pending := decisions.Pending(); len(pending) != 1 || pending[0].ID != request.ID {
		t.Fatalf("pending = %#v, want the active run's question rehydrated", pending)
	}
}

func TestRehydrateSessionDecisionsDoesNotReviveResolved(t *testing.T) {
	sessionDir, sessionID := newDecisionTestSession(t)
	run := seedDecisionTestRun(t, sessionDir, DurableRun{ID: "run-dead", SessionID: sessionID, Status: "failed"})
	request := DecisionRequest{ID: "approval-1", SessionID: sessionID, RunID: run.ID, Kind: DecisionApproval}
	pending, err := NewDecisionRequestRecord(request, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := NewDecisionResolutionRecord(request, DecisionResolution{ID: request.ID, Kind: request.Kind, Status: "resolved", Value: "allow"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	seedDecisionEvent(t, sessionDir, pending, "decision_pending")
	seedDecisionEvent(t, sessionDir, resolved, "decision_resolved")

	if err := RehydrateSessionDecisions(t.Context(), nil, DecisionRehydrateOptions{SessionDir: sessionDir, SessionID: sessionID, Source: "tui"}); err != nil {
		t.Fatal(err)
	}
	if got := latestDecisionStatus(t, sessionDir, sessionID, request.ID); got != "resolved" {
		t.Fatalf("resolved decision was rewritten: %q", got)
	}
}

func TestOrphanRecoveryExpiresManualApprovalOnce(t *testing.T) {
	store, sessionID := newDecisionTestSession(t)
	run := seedDecisionTestRun(t, store, DurableRun{ID: "orphan", SessionID: sessionID, Status: "running"})
	seedDecisionEvent(t, store, DecisionRecord{
		ID: "approval", RunID: run.ID, SessionID: sessionID, Kind: DecisionApproval, Status: DecisionStatusPending,
		ExpiresAt: time.Now().Add(-time.Minute), ManualTakeover: &ApprovalReviewAudit{ToolCallID: "call"},
	}, "approval_requested")
	if _, err := RecoverOrphanedSessionRun(store, sessionID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := RehydrateSessionDecisions(t.Context(), nil, DecisionRehydrateOptions{SessionDir: store, SessionID: sessionID}); err != nil {
		t.Fatal(err)
	}
	records, err := LoadRunDecisionRecords(store, sessionID, run.ID)
	var payload struct{ ReviewAttempt *ApprovalReviewAudit }
	if err != nil || len(records) != 2 || records[1].Status != DecisionStatusTimedOut || records[1].Value != "deny_once" || json.Unmarshal(records[1].Payload, &payload) != nil || payload.ReviewAttempt == nil || payload.ReviewAttempt.ToolCallID != "call" {
		t.Fatalf("unexpected recovery: %+v %v", records, err)
	}
}

func TestDecisionServiceRehydrateIsSortedAndIdempotent(t *testing.T) {
	var service DecisionService
	requests, err := service.Rehydrate([]DecisionRecord{
		{ID: "z", SessionID: "s", RunID: "r", Kind: DecisionQuestion, Status: "pending"},
		{ID: "a", SessionID: "s", RunID: "r", Kind: DecisionApproval, Status: "pending"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[0].ID != "a" || requests[1].ID != "z" {
		t.Fatalf("requests = %#v", requests)
	}
	again, err := service.Rehydrate([]DecisionRecord{
		{ID: "a", SessionID: "s", RunID: "r", Kind: DecisionApproval, Status: "pending"},
	})
	if err != nil || len(again) != 1 || again[0].ID != "a" {
		t.Fatalf("idempotent rehydrate = %#v, %v", again, err)
	}
}

func TestDecisionServiceRehydrateRejectsConflict(t *testing.T) {
	var service DecisionService
	if _, err := service.Rehydrate([]DecisionRecord{{ID: "d", SessionID: "s", RunID: "r1", Kind: DecisionApproval, Status: "pending"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Rehydrate([]DecisionRecord{{ID: "d", SessionID: "s", RunID: "r2", Kind: DecisionApproval, Status: "pending"}}); err == nil {
		t.Fatal("conflicting rehydration unexpectedly succeeded")
	}
}

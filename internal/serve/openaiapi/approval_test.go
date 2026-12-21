package openaiapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestResolveOrphanedQuestions(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("question-orphan", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	run := session.SessionRun{ID: "run-orphan", SessionID: sess.ID, WorkDir: sess.WorkDir, Source: "webui", Model: "test", Mode: "agent"}
	request := SessionQuestionRequest{QuestionID: "question-orphan", SessionID: sess.ID, RunID: run.ID, Question: "continue?", Options: []string{"yes"}}
	if err := srv.recordSessionQuestionRequest(sess, request); err != nil {
		t.Fatalf("record request: %v", err)
	}
	if err := srv.resolveOrphanedQuestions(run); err != nil {
		t.Fatalf("resolve orphaned questions: %v", err)
	}
	if pending := srv.recoveredPendingQuestions(sess.ID, run.ID); len(pending) != 0 {
		t.Fatalf("orphaned question remains pending: %#v", pending)
	}
}
func TestRecoveredPendingQuestions(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("question-recovery", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	request := SessionQuestionRequest{QuestionID: "question-recover", SessionID: sess.ID, RunID: "run-recover", Question: "continue?", Options: []string{"yes", "no"}}
	if err := srv.recordSessionQuestionRequest(sess, request); err != nil {
		t.Fatalf("record request: %v", err)
	}
	pending := srv.recoveredPendingQuestions(sess.ID, request.RunID)
	if len(pending) != 1 || pending[0].QuestionID != request.QuestionID {
		t.Fatalf("recovered pending questions = %#v", pending)
	}
	resolution := &SessionQuestionResolution{QuestionID: request.QuestionID, SessionID: sess.ID, RunID: request.RunID, Answer: "yes", Status: "resolved"}
	if err := srv.recordSessionQuestionResolution(sess, request, resolution); err != nil {
		t.Fatalf("record resolution: %v", err)
	}
	if pending := srv.recoveredPendingQuestions(sess.ID, request.RunID); len(pending) != 0 {
		t.Fatalf("resolved question still recovered: %#v", pending)
	}
}

func TestClearSessionQuestionsOnRunEnd(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("question-clear", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	sess.beginRun("run-question-clear")
	sess.approvalMu.Lock()
	sess.pendingQuestions = map[string]pendingSessionQuestion{
		"question-1": {Request: SessionQuestionRequest{QuestionID: "question-1", SessionID: sess.ID, RunID: "run-question-clear", Question: "continue?"}},
	}
	sess.approvalMu.Unlock()
	srv.clearSessionApprovalsForRun(sess, "run-question-clear", "cancelled", "run ended")
	sess.approvalMu.Lock()
	remaining := len(sess.pendingQuestions)
	sess.approvalMu.Unlock()
	if remaining != 0 {
		t.Fatalf("pending questions remain: %d", remaining)
	}
}

func TestSessionQuestionRuntimeLifecycle(t *testing.T) {
	runtime := &agentruntime.ExecutionRuntime{}
	if _, err := runtime.Begin(context.Background(), "run-question"); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if err := runtime.WaitForQuestion("run-question"); err != nil {
		t.Fatalf("WaitForQuestion: %v", err)
	}
	if got := runtime.State(); got != agentruntime.RunStateWaitingQuestion {
		t.Fatalf("state = %q, want %q", got, agentruntime.RunStateWaitingQuestion)
	}
	if err := runtime.Resume("run-question"); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if got := runtime.State(); got != agentruntime.RunStateRunning {
		t.Fatalf("resumed state = %q, want %q", got, agentruntime.RunStateRunning)
	}
	runtime.Finish("run-question")
}

func beginApprovalTestRun(sess *APISession, runID string, a *agent.Agent) context.CancelFunc {
	sess.beginRun(runID)
	_, cancel := context.WithCancel(context.Background())
	if a != nil && !sess.attachRunAgent(runID, a, cancel) {
		panic("failed to attach test run agent")
	}
	return cancel
}

func persistApprovalTestRun(t *testing.T, srv *Server, sess *APISession, runID string) {
	t.Helper()
	now := time.Now()
	if err := session.SaveSessionRun(srv.settings.GetSessionDir(), session.SessionRun{
		ID: runID, SessionID: sess.ID, WorkDir: sess.WorkDir, Source: "webui",
		Model: "test", Mode: "agent", Status: "running", StartedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("persist test run: %v", err)
	}
}

func beginDurableApprovalTestRun(t *testing.T, srv *Server, sess *APISession, runID string, a *agent.Agent) {
	t.Helper()
	guard, err := session.AcquireExecutionAdmission(srv.settings.GetSessionDir(), sess.ID)
	if err != nil {
		t.Fatalf("acquire test admission: %v", err)
	}
	execution := sess.ensureExecution()
	execution.SetRunStore(agentruntime.RunStore{SessionDir: srv.settings.GetSessionDir()})
	startedAt := time.Now()
	if _, err := execution.BeginDurable(t.Context(), agentruntime.DurableRun{
		ID: runID, SessionID: sess.ID, WorkDir: sess.WorkDir, Source: "webui",
		Model: "test", Mode: "agent", Status: string(agentruntime.RunStateRunning), StartedAt: startedAt,
	}, agentruntime.RunEvent{EventType: "started", Timestamp: startedAt}); err != nil {
		guard.Release()
		t.Fatalf("begin test run: %v", err)
	}
	execution.SetAgent(a)
	beginApprovalTestRun(sess, runID, a)
	t.Cleanup(func() {
		if activeID, active := execution.Active(); active && activeID == runID {
			_ = execution.FinishDurable(runID, agentruntime.RunStateCancelled, "test cleanup", agentruntime.RunEvent{EventType: "finished"})
		}
		guard.Release()
	})
}

func TestRuntimeSnapshotIncludesPendingApproval(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-runtime", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	persistApprovalTestRun(t, srv, sess, "run_1")
	beginApprovalTestRun(sess, "run_1", nil)
	sess.Decisions = &agentruntime.DecisionService{}
	if err := sess.Decisions.Register(agentruntime.DecisionRequest{ID: "approval_1", RunID: "run_1", SessionID: sess.ID, Kind: agentruntime.DecisionApproval}); err != nil {
		t.Fatal(err)
	}
	sess.approvalMu.Lock()
	sess.pendingApprovals = map[string]pendingSessionApproval{
		"approval_1": {Request: SessionApprovalRequest{ApprovalID: "approval_1", SessionID: sess.ID, RunID: "run_1", Summary: "Run bash"}},
	}
	sess.approvalMu.Unlock()

	snapshot, err := srv.GetSessionRuntime(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ActiveRun == nil || snapshot.ActiveRun.RunID != "run_1" {
		t.Fatalf("active run = %#v, want run_1", snapshot.ActiveRun)
	}
	if len(snapshot.PendingApprovals) != 1 || snapshot.PendingApprovals[0].ApprovalID != "approval_1" {
		t.Fatalf("pending approvals = %#v", snapshot.PendingApprovals)
	}
	if _, err := sess.Decisions.Resolve(agentruntime.DecisionResolution{ID: "approval_1", Kind: agentruntime.DecisionApproval, Value: "deny_once"}); err != nil {
		t.Fatal(err)
	}
	snapshot, err = srv.GetSessionRuntime(sess.ID)
	if err != nil || len(snapshot.PendingApprovals) != 0 {
		t.Fatalf("stale projection revived a resolved request: %v", err)
	}
	srv.clearSessionApprovals(sess, "cancelled", "run ended")
	if records, err := agentruntime.LoadRunDecisionRecords(srv.settings.GetSessionDir(), sess.ID, "run_1"); err != nil || len(records) != 0 {
		t.Fatalf("cleanup recorded a second decision from stale state: %d records, %v", len(records), err)
	}
}

func TestWebSocketRuntimeSnapshotIncludesPendingApproval(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-runtime-ws", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	persistApprovalTestRun(t, srv, sess, "run_ws")
	beginApprovalTestRun(sess, "run_ws", nil)
	sess.Decisions = &agentruntime.DecisionService{}
	if err := sess.Decisions.Register(agentruntime.DecisionRequest{ID: "approval_ws", RunID: "run_ws", SessionID: sess.ID, Kind: agentruntime.DecisionApproval}); err != nil {
		t.Fatal(err)
	}
	sess.approvalMu.Lock()
	sess.pendingApprovals = map[string]pendingSessionApproval{
		"approval_ws": {Request: SessionApprovalRequest{ApprovalID: "approval_ws", SessionID: sess.ID, RunID: "run_ws"}},
	}
	sess.approvalMu.Unlock()

	var event runWebSocketEvent
	srv.writeRunWebSocketRuntimeSnapshot(func(value any) error {
		event = value.(runWebSocketEvent)
		return nil
	}, sess.ID)
	if event.Stream != "runtime" || event.Event != "runtime_event" || event.RunID != "run_ws" {
		t.Fatalf("runtime websocket event = %#v", event)
	}
	snapshot, ok := event.Data.(*SessionRuntimeSnapshot)
	if !ok || len(snapshot.PendingApprovals) != 1 || snapshot.PendingApprovals[0].ApprovalID != "approval_ws" {
		t.Fatalf("runtime websocket snapshot = %#v", event.Data)
	}
	sess.beginRunBookkeeping("run_next")
	if err := sess.Decisions.Register(agentruntime.DecisionRequest{ID: "next", RunID: "run_next", SessionID: sess.ID, Kind: agentruntime.DecisionApproval}); err != nil {
		t.Fatal(err)
	}
	sess.approvalMu.Lock()
	sess.pendingApprovals["next"] = pendingSessionApproval{Request: SessionApprovalRequest{ApprovalID: "next", SessionID: sess.ID, RunID: "run_next"}}
	sess.approvalMu.Unlock()
	snapshot, err = srv.GetSessionRuntime(sess.ID)
	if err != nil || snapshot.ActiveRun == nil || snapshot.ActiveRun.RunID != "run_ws" || len(snapshot.PendingApprovals) != 0 {
		t.Fatalf("snapshot mixed decisions across runs: %v", err)
	}
}

func TestCancelSessionRunAbortsPendingApproval(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-cancel", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(srv.cfg.GetWorkDir(), sandbox.NewNoneSandbox())
	registry.RegisterDefaults()
	a := agent.New(agent.Config{Mode: "agent"}, registry)
	events := make(chan agent.Event, 1)
	result := make(chan bool, 1)
	go func() { result <- a.RequestApproval(events, "bash", map[string]any{"command": "go test ./..."}) }()

	var event agent.Event
	select {
	case event = <-events:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for blocked approval request")
	}
	beginDurableApprovalTestRun(t, srv, sess, "run_cancel", a)
	srv.registerSessionApproval(sess, a, event)

	if err := srv.CancelSessionRun(sess.ID); err != nil {
		t.Fatalf("CancelSessionRun: %v", err)
	}
	select {
	case approved := <-result:
		if approved {
			t.Fatal("cancelled approval was approved")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked approval did not exit after cancellation")
	}
	sess.approvalMu.Lock()
	if len(sess.pendingApprovals) != 0 {
		sess.approvalMu.Unlock()
		t.Fatalf("pending approvals remain: %#v", sess.pendingApprovals)
	}
	sess.approvalMu.Unlock()

	stored, err := session.ListSessionRunEvents(srv.settings.GetSessionDir(), sess.ID)
	if err != nil {
		t.Fatalf("ListSessionRunEvents: %v", err)
	}
	var requested, cancelled bool
	for _, item := range stored {
		if item.RunID != "run_cancel" {
			continue
		}
		requested = requested || item.EventType == "approval_requested" && item.Status == "pending"
		cancelled = cancelled || item.EventType == "approval_resolved" && item.Status == "cancelled"
	}
	if !requested || !cancelled {
		t.Fatalf("approval audit events requested=%v cancelled=%v: %#v", requested, cancelled, stored)
	}
}

func TestCancelSessionRunBeforeApprovalRegistrationAbortsAgent(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-cancel-before-register", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	a := agent.New(agent.Config{Mode: "agent"}, tools.NewRegistry(srv.cfg.GetWorkDir(), sandbox.NewNoneSandbox()))
	events := make(chan agent.Event, 1)
	result := make(chan bool, 1)
	go func() { result <- a.RequestApproval(events, "bash", map[string]any{"command": "go test ./..."}) }()
	var event agent.Event
	select {
	case event = <-events:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for approval event")
	}
	beginDurableApprovalTestRun(t, srv, sess, "run_before_register", a)

	if err := srv.CancelSessionRun(sess.ID); err != nil {
		t.Fatalf("CancelSessionRun: %v", err)
	}
	select {
	case approved := <-result:
		if approved {
			t.Fatal("cancelled approval was approved")
		}
	case <-time.After(time.Second):
		t.Fatal("agent remained blocked before approval registration")
	}
	if request := srv.registerSessionApproval(sess, a, event); request != nil {
		t.Fatalf("late approval became pending: %#v", request)
	}
	snapshot, err := srv.GetSessionRuntime(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.PendingApprovals) != 0 || snapshot.ActiveRun == nil || snapshot.ActiveRun.Status != "cancelling" {
		t.Fatalf("runtime after stop = %#v", snapshot)
	}
	stored, err := session.ListSessionRunEvents(srv.settings.GetSessionDir(), sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 3 || stored[0].EventType != "started" || stored[1].EventType != "approval_requested" || stored[1].Status != "pending" || stored[2].EventType != "approval_resolved" || stored[2].Status != "cancelled" || stored[2].RunID != "run_before_register" {
		t.Fatalf("late approval audit = %#v", stored)
	}
}

func TestCancelSessionRunDoesNotAffectOtherSessionApproval(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	makePending := func(id, runID string) (*APISession, <-chan bool) {
		sess, err := srv.getOrCreateSession(id, srv.cfg.GetWorkDir())
		if err != nil {
			t.Fatal(err)
		}
		a := agent.New(agent.Config{Mode: "agent"}, tools.NewRegistry(srv.cfg.GetWorkDir(), sandbox.NewNoneSandbox()))
		events := make(chan agent.Event, 1)
		result := make(chan bool, 1)
		go func() { result <- a.RequestApproval(events, "bash", map[string]any{"command": id}) }()
		event := <-events
		beginDurableApprovalTestRun(t, srv, sess, runID, a)
		if srv.registerSessionApproval(sess, a, event) == nil {
			t.Fatalf("failed to register approval for %s", id)
		}
		return sess, result
	}
	sessA, resultA := makePending("approval-isolation-a", "run_a")
	sessB, resultB := makePending("approval-isolation-b", "run_b")

	if err := srv.CancelSessionRun(sessA.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case approved := <-resultA:
		if approved {
			t.Fatal("session A approval was approved")
		}
	case <-time.After(time.Second):
		t.Fatal("session A approval remained blocked")
	}
	select {
	case <-resultB:
		t.Fatal("session B approval was affected by session A stop")
	default:
	}
	snapshotB, err := srv.GetSessionRuntime(sessB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshotB.ActiveRun == nil || snapshotB.ActiveRun.RunID != "run_b" || len(snapshotB.PendingApprovals) != 1 {
		t.Fatalf("session B runtime changed: %#v", snapshotB)
	}
}

func TestResolveSessionApprovalFirstResponseWins(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-race", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	beginApprovalTestRun(sess, "run_race", nil)
	sess.approvalMu.Lock()
	sess.pendingApprovals = map[string]pendingSessionApproval{
		"approval_1": {Request: SessionApprovalRequest{ApprovalID: "approval_1", SessionID: sess.ID, RunID: "run_race", Mode: "agent"}},
	}
	sess.approvalMu.Unlock()

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, action := range []string{"approve_once", "deny_once"} {
		wg.Add(1)
		go func(action string) {
			defer wg.Done()
			_, err := srv.ResolveSessionApproval(sess.ID, "approval_1", SessionApprovalResponse{Action: action})
			results <- err
		}(action)
	}
	wg.Wait()
	close(results)
	var successes int
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful responses = %d, want exactly 1", successes)
	}
}

func TestResolveSessionApprovalResumesBlockedAgent(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-resume", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(srv.cfg.GetWorkDir(), sandbox.NewNoneSandbox())
	registry.RegisterDefaults()
	a := agent.New(agent.Config{Mode: "agent"}, registry)
	result := make(chan bool, 1)
	events := make(chan agent.Event, 1)
	go func() { result <- a.RequestApproval(events, "bash", map[string]any{"command": "go test ./..."}) }()

	var event agent.Event
	select {
	case event = <-events:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for blocked approval request")
	}
	beginApprovalTestRun(sess, "run_resume", a)
	srv.registerSessionApproval(sess, a, event)
	if _, err := srv.ResolveSessionApproval(sess.ID, event.ApprovalID, SessionApprovalResponse{Action: "approve_once"}); err != nil {
		t.Fatal(err)
	}
	select {
	case approved := <-result:
		if !approved {
			t.Fatal("agent received denied approval, want approved")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked agent did not resume after approval")
	}
}

func TestResolveSessionApprovalRollsBackRuleWhenSaveFails(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	srv.allow = &config.AllowConfig{}
	srv.saveProjectAllow = func(*config.AllowConfig) error { return errors.New("disk full") }
	sess, err := srv.getOrCreateSession("approval-rollback", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	request := SessionApprovalRequest{ApprovalID: "approval_1", SessionID: sess.ID, RunID: "run_rollback", Tool: map[string]any{"args": map[string]any{"command": "go test ./..."}}}
	request.Actions = []string{"approve_once", "deny_once", "remember_command"}
	beginApprovalTestRun(sess, request.RunID, nil)
	sess.approvalMu.Lock()
	sess.pendingApprovals = map[string]pendingSessionApproval{"approval_1": {Request: request}}
	sess.approvalMu.Unlock()

	if _, err := srv.ResolveSessionApproval(sess.ID, request.ApprovalID, SessionApprovalResponse{Action: "remember_command"}); err == nil {
		t.Fatal("expected rule persistence failure")
	}
	if srv.allow.MatchBashCommand("go test ./...") {
		t.Fatal("failed rule persistence must rollback in-memory allow rule")
	}
	sess.approvalMu.Lock()
	defer sess.approvalMu.Unlock()
	if _, ok := sess.pendingApprovals[request.ApprovalID]; !ok {
		t.Fatal("approval must remain pending after rule persistence failure")
	}
}

func TestExternalPathApprovalOnlyOnce(t *testing.T) {
	server := newTestServer(t)
	defer server.pool.Stop()
	directory := t.TempDir()
	request := server.approvalRequestFromEvent(&APISession{WorkDir: t.TempDir()}, "run", agent.Event{
		ApprovalTool: "path_access", ApprovalArgs: map[string]any{
			"command": "go test ./...", "workDir": directory, "path": directory, "reason": "Write once in " + directory,
			"async": true, "timeout": 30, "additionalWritablePaths": []string{"output", "logs"},
		},
	})
	if !strings.Contains(request.Summary, directory) || !strings.Contains(request.Summary, "go test ./...") || request.Context["workDir"] != directory || strings.Join(request.Actions, ",") != "approve_once,deny_once" {
		t.Fatalf("external command approval = %+v", request)
	}
	details := request.Tool["details"].(map[string]any)
	if details["async"] != true || details["timeout"] != 30 {
		t.Fatalf("missing background limits: %+v", details)
	}
	if paths, ok := details["additionalWritablePaths"].([]string); !ok || strings.Join(paths, ",") != "output,logs" {
		t.Fatalf("missing external directories: %+v", details)
	}
	request = server.approvalRequestFromEvent(&APISession{WorkDir: t.TempDir()}, "run", agent.Event{
		ApprovalTool: "path_access", ApprovalArgs: map[string]any{
			"command": "git add file", "workDir": directory, "path": directory, "gitScope": "repository metadata",
		},
	})
	details = request.Tool["details"].(map[string]any)
	if details["gitScope"] != "repository metadata" || strings.Join(request.Actions, ",") != "approve_once,deny_once" {
		t.Fatalf("external Git approval = %+v", request)
	}
}

func TestWebTakeoverRetainsPendingApproval(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-takeover", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	mock := &blockingTitleProvider{models: []*provider.Model{{ID: "review"}}, called: make(chan struct{})}
	lead, err := sess.Runtime.BuildAgent(agentruntime.AgentBuildOptions{Mode: "agent", Provider: mock, Model: mock.models[0], Settings: config.DefaultSettings()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("test the project")); err != nil {
		t.Fatal(err)
	}
	beginDurableApprovalTestRun(t, srv, sess, "run_takeover", lead)
	frames, unsubscribe := srv.getEventBroker().Subscribe(sess.ID)
	defer unsubscribe()
	events := make(chan agent.Event, 1)
	result := make(chan bool, 1)
	go func() {
		result <- lead.RequestToolApproval(t.Context(), events, "call", "bash", map[string]any{"command": "go test"})
	}()
	var event agent.Event
	select {
	case event = <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("missing approval event")
	}
	request := srv.registerSessionApproval(sess, lead, event)
	if request == nil || !request.Reviewing {
		t.Fatal("missing automatic review")
	}
	select {
	case <-mock.called:
	case <-time.After(5 * time.Second):
		t.Fatal("review did not start")
	}
	takeover := SessionApprovalResponse{Action: "take_over"}
	response, err := srv.ResolveSessionApproval(sess.ID, event.ApprovalID, takeover)
	if err != nil || response.Status != "pending" || response.ApprovalID != event.ApprovalID {
		t.Fatalf("takeover: %+v %v", response, err)
	}
	srv.reviewSessionApproval(sess, *request, func() agentruntime.ApprovalReview { return agentruntime.ApprovalReview{} })
	sess.approvalMu.Lock()
	reviewing := sess.pendingApprovals[event.ApprovalID].Request.Reviewing
	sess.approvalMu.Unlock()
	if len(sess.Decisions.Pending()) != 1 || reviewing {
		t.Fatal("late review closed the request")
	}
	if _, err := srv.ResolveSessionApproval(sess.ID, event.ApprovalID, takeover); err == nil {
		t.Fatal("duplicate takeover succeeded")
	}
	resolution, err := srv.ResolveSessionApproval(sess.ID, event.ApprovalID, SessionApprovalResponse{Action: "deny_once"})
	if err != nil || resolution.Attempt == nil || resolution.Attempt.ReasonCode != "manual_takeover" {
		t.Fatalf("manual response: %+v %v", resolution, err)
	}
	select {
	case approved := <-result:
		if approved {
			t.Fatal("manual denial approved the operation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("manual denial did not reach agent")
	}
	var approvals, transitions []string
	for len(frames) > 0 {
		frame := <-frames
		if frame.SessionID != sess.ID || frame.RunID != "run_takeover" {
			t.Fatalf("%s: session %q, run %q", frame.Event, frame.SessionID, frame.RunID)
		}
		switch frame.Stream {
		case "approval":
			approvals = append(approvals, frame.Event)
		case "run":
			entry := frame.Data.(SessionRunEventEntry)
			if entry.ID == "" || entry.RunID != frame.RunID {
				t.Fatalf("%s missing canonical event identity", entry.EventType)
			}
			transitions = append(transitions, entry.EventType)
		}
	}
	if !slices.Equal(approvals, []string{"approval_request", "approval_request", "approval_response", "approval_resolved"}) ||
		!slices.Equal(transitions, []string{"approval_requested", "approval_resolved"}) {
		t.Fatalf("unexpected live events: approvals %v, run %v", approvals, transitions)
	}
}

func TestServiceReadinessApprovalProjection(test *testing.T) {
	server := newTestServer(test)
	defer server.pool.Stop()
	sess, err := server.getOrCreateSession("approval-readiness", server.cfg.GetWorkDir())
	if err != nil {
		test.Fatal(err)
	}
	request := server.approvalRequestFromEvent(sess, "run", agent.Event{
		ApprovalTool: tools.ReadinessToolName, ApprovalArgs: map[string]any{
			"service": "docker", "target": "builder", "operation": sandbox.ReadinessQuery, "result": "status",
		},
	})
	if strings.Join(request.Actions, ",") != "approve_once,deny_once" || request.Summary != "Check docker readiness on builder once (status only)" {
		test.Fatalf("unexpected readiness approval: %+v", request)
	}
}

func TestJobInputApprovalProjection(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-stdin", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []agent.Event{
		{ApprovalTool: "bash", ApprovalArgs: map[string]any{"command": "cat", "stdin": true, "pty": true}},
		{ApprovalTool: "write_stdin", ApprovalArgs: map[string]any{"command": "cat", "jobId": 5, "inputIndex": 1, "text": "hello\n", "pty": true}},
	} {
		terminal := srv.approvalRequestFromEvent(sess, "run", event)
		details, _ := terminal.Tool["details"].(map[string]any)
		if len(terminal.Actions) != 2 || !strings.Contains(terminal.Summary, "PTY") || details["pty"] != true {
			t.Fatalf("unexpected PTY approval: %+v", terminal)
		}
	}
	remote := srv.approvalRequestFromEvent(sess, "run", agent.Event{ApprovalTool: "bash", ApprovalArgs: map[string]any{"command": "pwd", "sshTarget": "build@lab", "workDir": "/srv/app", "sshScope": "SSH build@lab | /srv/app"}})
	if len(remote.Actions) != 2 || !strings.Contains(remote.Summary, "SSH build@lab | /srv/app") || remote.Context["workDir"] != "/srv/app" {
		t.Fatalf("unexpected SSH approval: %+v", remote)
	}
	for _, event := range []agent.Event{
		{ApprovalTool: "bash", ApprovalArgs: map[string]any{"command": "cat", "stdin": true}},
		{ApprovalTool: "write_stdin", ApprovalArgs: map[string]any{"command": "cat", "workDir": sess.WorkDir, "jobId": 5, "inputIndex": 1, "text": "hello\n", "eof": true}},
	} {
		request := srv.approvalRequestFromEvent(sess, "run", event)
		if len(request.Actions) != 2 || request.Risk != "high" || !strings.Contains(request.Summary, "stdin") || !strings.Contains(request.Summary, "cat") {
			t.Fatalf("bad input approval: %+v", request)
		}
		if event.ApprovalTool == "write_stdin" && (!strings.Contains(request.Summary, `"hello\n"`) || !strings.Contains(request.Summary, "EOF=true")) {
			t.Fatalf("missing input: %q", request.Summary)
		}
	}
}

func TestWebBashApprovalRespectsOneTimePolicy(test *testing.T) {
	server := newTestServer(test)
	defer server.pool.Stop()
	current := &APISession{WorkDir: test.TempDir()}
	for _, once := range []bool{true, false} {
		args := map[string]any{"command": "cat file", "approvalOnce": once, "description": "Inspect the build output"}
		request := server.approvalRequestFromEvent(current, "run", agent.Event{ApprovalTool: "bash", ApprovalArgs: args})
		if request.Reason != args["description"] || !strings.Contains(request.Summary, "cat file") {
			test.Fatalf("missing command or explanation: %+v", request)
		}
		want := "approve_once,deny_once"
		if !once {
			want += ",remember_command,remember_prefix"
		}
		if strings.Join(request.Actions, ",") != want {
			test.Fatalf("once=%v: actions %v", once, request.Actions)
		}
	}
}

func TestGitApprovalOnlyAllowsOneTimeActions(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-git", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	lead := agent.New(agent.Config{Mode: "agent"}, tools.NewRegistry(t.TempDir(), nil))
	beginApprovalTestRun(sess, "git-run", lead)
	event := agent.Event{ApprovalID: "git-approval", ApprovalTool: "git_access", ApprovalArgs: map[string]any{"command": "git status"}}
	request := srv.registerSessionApproval(sess, lead, event)
	if request == nil {
		t.Fatal("missing Git request")
	}
	for _, action := range []string{"remember_command", "remember_prefix", "allow_edit_path"} {
		if _, err := srv.ResolveSessionApproval(sess.ID, request.ApprovalID, SessionApprovalResponse{Action: action}); !errors.Is(err, ErrInvalidCapability) {
			t.Fatalf("%s should be rejected: %v", action, err)
		}
	}
	if _, err := srv.ResolveSessionApproval(sess.ID, request.ApprovalID, SessionApprovalResponse{Action: "deny_once"}); err != nil {
		t.Fatal(err)
	}
}

func TestClearSessionApprovalsDuringDelivery(test *testing.T) {
	server := newTestServer(test)
	defer server.pool.Stop()
	sess, err := server.getOrCreateSession("approval-delivery", server.cfg.GetWorkDir())
	if err != nil {
		test.Fatal(err)
	}
	request := SessionApprovalRequest{SessionID: sess.ID, RunID: "run-delivery", ApprovalID: "delivering"}
	beginApprovalTestRun(sess, request.RunID, nil)
	sess.Decisions = &agentruntime.DecisionService{}
	if err := sess.Decisions.Register(agentruntime.DecisionRequest{ID: request.ApprovalID, SessionID: sess.ID, RunID: request.RunID, Kind: agentruntime.DecisionApproval}); err != nil {
		test.Fatal(err)
	}
	sess.pendingApprovals = map[string]pendingSessionApproval{request.ApprovalID: {Request: request}}
	if err := server.recordSessionApprovalRequest(sess, request); err != nil {
		test.Fatal(err)
	}
	var delivered []string
	if err := sess.Decisions.Bind(request.ApprovalID, func(action string) error {
		delivered = append(delivered, action)
		server.clearSessionApprovals(sess, "cancelled", "run ended during delivery")
		return nil
	}); err != nil {
		test.Fatal(err)
	}
	frames, unsubscribe := server.getEventBroker().Subscribe(sess.ID)
	defer unsubscribe()
	if _, err := server.ResolveSessionApproval(sess.ID, request.ApprovalID, SessionApprovalResponse{Action: "approve_once"}); err != nil {
		test.Fatal(err)
	}
	var statuses []string
	for len(frames) > 0 {
		if frame := <-frames; frame.Event == "approval_resolved" {
			statuses = append(statuses, frame.Data.(*SessionApprovalResolution).Status)
		}
	}
	records, err := agentruntime.LoadRunDecisionRecords(server.settings.GetSessionDir(), sess.ID, request.RunID)
	if err != nil || len(records) != 2 || records[1].Value != "approve_once" || !slices.Equal(statuses, []string{"resolved"}) || !slices.Equal(delivered, []string{"approve_once"}) {
		test.Fatalf("delivered %v, statuses %v, records %d: %v", delivered, statuses, len(records), err)
	}
}

func TestClearSessionApprovalsResolvesAndRemovesPending(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	sess, err := srv.getOrCreateSession("approval-cleanup", srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	beginApprovalTestRun(sess, "run_cleanup", nil)
	sess.Decisions = &agentruntime.DecisionService{}
	if err := sess.Decisions.Register(agentruntime.DecisionRequest{ID: "approval_1", RunID: "run_cleanup", SessionID: sess.ID, Kind: agentruntime.DecisionApproval}); err != nil {
		t.Fatal(err)
	}
	sess.approvalMu.Lock()
	sess.pendingApprovals = map[string]pendingSessionApproval{
		"approval_1": {Request: SessionApprovalRequest{ApprovalID: "approval_1", SessionID: sess.ID, RunID: "run_cleanup"}},
	}
	sess.approvalMu.Unlock()

	srv.clearSessionApprovals(sess, "cancelled", "run cancelled")
	sess.approvalMu.Lock()
	if len(sess.pendingApprovals) != 0 {
		sess.approvalMu.Unlock()
		t.Fatalf("pending approvals remain: %#v", sess.pendingApprovals)
	}
	sess.approvalMu.Unlock()
	if pending := sess.Decisions.Pending(); len(pending) != 0 {
		t.Fatalf("runtime decisions remain: %#v", pending)
	}
}

func TestRecoveredApprovalDecisionUsesMatchingDurableResolution(t *testing.T) {
	for _, scenario := range []string{"exact", "legacy", "changed policy", "changed arguments", "missing call", "wrong resolution", "wrong run", "cancelled", "manual", "expired", "expires while waiting", "open stdin", "write_stdin", "ssh"} {
		t.Run(scenario, func(t *testing.T) {
			srv := newTestServer(t)
			defer srv.pool.Stop()
			sess, err := srv.getOrCreateSession("approval-recovery", srv.cfg.GetWorkDir())
			if err != nil {
				t.Fatal(err)
			}
			mock := &blockingTitleProvider{models: []*provider.Model{{ID: "review"}}, called: make(chan struct{})}
			lead, err := sess.Runtime.BuildAgent(agentruntime.AgentBuildOptions{Mode: "agent", Provider: mock, Model: mock.models[0], Settings: config.DefaultSettings()})
			if err != nil {
				t.Fatal(err)
			}
			const runID = "run-recovery"
			beginDurableApprovalTestRun(t, srv, sess, runID, lead)
			args := map[string]any{"command": "echo recovered"}
			toolName := "bash"
			if scenario == "open stdin" {
				args["stdin"] = true
			} else if scenario == "ssh" {
				args["sshTarget"] = "build@lab"
				args["workDir"] = "/srv/app"
			} else if scenario == "write_stdin" {
				toolName = "write_stdin"
				args = map[string]any{"command": "cat", "jobId": 1, "inputIndex": 1, "text": "hello"}
			}
			request := SessionApprovalRequest{
				ApprovalID: "approval-old", ToolCallID: "call-1", SessionID: sess.ID, RunID: runID, PolicyDigest: lead.ApprovalPolicyDigest(),
				Tool: map[string]any{"name": toolName, "args": args}, deadline: time.Now().Add(time.Minute),
			}
			if scenario == "changed policy" {
				request.PolicyDigest = "previous"
			}
			if scenario == "expired" {
				request.deadline = time.Now().Add(-time.Minute)
			}
			if scenario == "expires while waiting" {
				request.deadline = time.Now().Add(time.Second)
			}
			source := agentruntime.DecisionRequest{ID: request.ApprovalID, SessionID: sess.ID, RunID: runID, Kind: agentruntime.DecisionApproval}
			source = source.WithApprovalTarget(request.ToolCallID, toolName, args, request.deadline)
			if err := srv.recordSessionApprovalRequest(sess, request); err != nil {
				t.Fatal(err)
			}
			if scenario == "manual" || scenario == "expired" || scenario == "expires while waiting" {
				store := srv.settings.GetSessionDir()
				records, err := agentruntime.LoadRunDecisionRecords(store, sess.ID, runID)
				if err != nil || len(records) != 1 {
					t.Fatalf("records=%+v err=%v", records, err)
				}
				record := records[0]
				record.ManualTakeover = source.ApprovalTakeoverAudit()
				data, err := json.Marshal(agentruntime.DecisionEventEnvelope(record))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := (agentruntime.SessionRunEventSink{SessionDir: store}).Record(agentruntime.RunEvent{SessionID: sess.ID, RunID: runID, EventType: "decision_pending", Status: "pending", Data: data}); err != nil {
					t.Fatal(err)
				}
			} else {
				resolution := &SessionApprovalResolution{ApprovalID: request.ApprovalID, SessionID: sess.ID, RunID: runID, Action: "approve_once", Status: "resolved"}
				switch scenario {
				case "legacy":
					resolution.RunID = ""
				case "wrong run":
					resolution.RunID = "other"
				case "wrong resolution":
					resolution.ApprovalID = "other"
				}
				if err := srv.recordSessionApprovalResolution(sess, request, resolution); err != nil {
					t.Fatal(err)
				}
				if scenario == "cancelled" {
					request.ApprovalID = "later"
					if err := srv.recordSessionApprovalRequest(sess, request); err != nil {
						t.Fatal(err)
					}
					resolution.ApprovalID, resolution.Status = request.ApprovalID, "cancelled"
					if err := srv.recordSessionApprovalResolution(sess, request, resolution); err != nil {
						t.Fatal(err)
					}
				}
			}
			call := request.ToolCallID
			if scenario == "missing call" {
				call = ""
			}
			if scenario == "changed arguments" {
				args = map[string]any{"command": "echo changed"}
			}
			events := make(chan agent.Event, 1)
			result := make(chan bool, 1)
			go func() { result <- lead.RequestToolApproval(t.Context(), events, call, toolName, args) }()
			srv.recoverBackgroundApproval(t.Context(), sess, lead, runID, <-events)
			if scenario == "manual" {
				sess.approvalMu.Lock()
				pending := sess.pendingApprovals[request.ApprovalID].Request
				sess.approvalMu.Unlock()
				if pending.ApprovalID != request.ApprovalID || pending.Reviewing || !pending.deadline.Equal(request.deadline) || !sess.Decisions.ApprovalTakenOver(request.ApprovalID) {
					t.Fatalf("manual request: %+v", pending)
				}
				if _, err := srv.ResolveSessionApproval(sess.ID, request.ApprovalID, SessionApprovalResponse{Action: "approve_once"}); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case approved := <-result:
				if approved != (scenario == "exact" || scenario == "legacy" || scenario == "manual") {
					t.Fatalf("approved=%v", approved)
				}
			case <-mock.called:
				t.Fatal("unexpected automatic review")
			case <-time.After(3 * time.Second):
				t.Fatal("blocked agent")
			}
			if scenario == "manual" || scenario == "expired" || scenario == "expires while waiting" {
				records, err := agentruntime.LoadRunDecisionRecords(srv.settings.GetSessionDir(), sess.ID, runID)
				status := agentruntime.DecisionStatusTimedOut
				if scenario == "manual" {
					status = agentruntime.DecisionStatusResolved
				}
				if err != nil || len(records) != 3 || records[2].ID != request.ApprovalID || records[2].Status != status {
					t.Fatalf("terminal ledger: %+v %v", records, err)
				}
			}
		})
	}
}

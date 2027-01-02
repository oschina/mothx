package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/session"
)

// ESM (Enable Supervisor Mode) is owned by internal/esm. ACP is one more host
// adapter around that core: it executes roles through the session's
// AgentManager, projects the canonical objective through _mothx/session_event,
// and answers the /esm control command. No ESM state decision, role order, or
// completion rule lives here.

// esmControlRequiresIdle mirrors the TUI and WebUI contract: a running lead may
// receive a new objective or guidance, but pause/resume/clear must not change
// the contract underneath an active run.
var esmControlRequiresIdle = errors.New("ESM pause, resume, and clear require the current run to finish or be cancelled")

// esmCoordinator owns the per-session ESM continuation goroutines of this ACP
// process. It only schedules; durable state and role policy stay in
// internal/esm.
type esmCoordinator struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
	done    map[string]chan struct{}
	closed  bool
}

func newESMCoordinator() *esmCoordinator {
	return &esmCoordinator{running: make(map[string]context.CancelFunc), done: make(map[string]chan struct{})}
}

func (s *server) ensureESMCoordinator() *esmCoordinator {
	if s == nil {
		return nil
	}
	s.esmMu.Lock()
	defer s.esmMu.Unlock()
	if s.esmCoordinator == nil {
		s.esmCoordinator = newESMCoordinator()
	}
	return s.esmCoordinator
}

// esmStore returns the shared ESM store for this process's session directory.
func (s *server) esmStore() *esm.Store {
	if s == nil || s.currentSettings() == nil {
		return nil
	}
	sessionDir := s.currentSettings().GetSessionDir()
	if sessionDir == "" {
		return nil
	}
	return esm.NewStore(sessionDir)
}

// startESM starts one continuation loop for the session when none is running.
// A start request for an already running session is a no-op, so concurrent
// create/edit/resume/guidance requests converge on one coordinator.
func (c *esmCoordinator) start(s *server, sessionID string) {
	if c == nil || s == nil || sessionID == "" {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.running == nil {
		c.running = make(map[string]context.CancelFunc)
	}
	if c.done == nil {
		c.done = make(map[string]chan struct{})
	}
	if _, ok := c.running[sessionID]; ok {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.running[sessionID] = cancel
	c.done[sessionID] = done
	c.mu.Unlock()
	go func() {
		defer func() {
			c.mu.Lock()
			delete(c.running, sessionID)
			delete(c.done, sessionID)
			close(done)
			c.mu.Unlock()
		}()
		s.runESMCoordinator(ctx, sessionID)
	}()
}

func (c *esmCoordinator) isRunning(sessionID string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.running[sessionID]
	return ok
}

// stop cancels this process's continuation for one session and waits for it to
// release its execution lease, so a caller can re-check canonical execution
// state before mutating the persisted objective.
func (c *esmCoordinator) stop(ctx context.Context, sessionID string) error {
	if c == nil || sessionID == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	cancel := c.running[sessionID]
	done := c.done[sessionID]
	c.mu.Unlock()
	if cancel == nil || done == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *server) startESM(sessionID string) {
	if s == nil {
		return
	}
	s.ensureESMCoordinator().start(s, sessionID)
}

// stopSessionESM releases the continuation this process owns for one session.
// It is the session-teardown boundary; an unrelated run is never cancelled.
func (s *server) stopSessionESM(sessionID string) {
	if s == nil || sessionID == "" {
		return
	}
	if err := s.stopESMForControl(sessionID); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Printf("[acp] esm continuation for session %s did not stop cleanly: %v", sessionID, err)
	}
}

func (s *server) esmCoordinatorRunning(sessionID string) bool {
	if s == nil || sessionID == "" {
		return false
	}
	s.esmMu.Lock()
	c := s.esmCoordinator
	s.esmMu.Unlock()
	return c.isRunning(sessionID)
}

// stopESMForControl is the explicit cancellation boundary used by pause and
// clear. It never cancels an unrelated foreground execution.
func (s *server) stopESMForControl(sessionID string) error {
	if s == nil {
		return nil
	}
	s.esmMu.Lock()
	c := s.esmCoordinator
	s.esmMu.Unlock()
	if c == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return c.stop(ctx, sessionID)
}

// requireESMControlIdle checks both the adapter-local projection and the
// durable Runtime projection. A foreground run in this process always blocks a
// lifecycle change: pause, resume, and clear must never change the contract
// underneath a prompt the user is watching. allowOwnedCoordinator only lets a
// control action cancel the ESM continuation this process owns.
func (s *server) requireESMControlIdle(sessionID string, allowOwnedCoordinator bool) error {
	if s == nil || sessionID == "" {
		return fmt.Errorf("session is required")
	}
	if rt := s.sessionRuntime(sessionID); rt != nil {
		rt.cancelMu.Lock()
		localActive := rt.promptID != "" || rt.runID != "" || rt.mailboxWakeCancel != nil
		rt.cancelMu.Unlock()
		if localActive {
			return esmControlRequiresIdle
		}
	}
	ownedCoordinator := allowOwnedCoordinator && s.esmCoordinatorRunning(sessionID)
	settings := s.currentSettings()
	if settings == nil || settings.GetSessionDir() == "" {
		return nil
	}
	snapshot, err := agentruntime.InspectSessionExecution(settings.GetSessionDir(), sessionID)
	if err != nil {
		return err
	}
	if snapshot.Busy && !ownedCoordinator {
		// An orphaned/recovery-failed snapshot has no live lease: no agent is
		// executing it, so it must not block an explicit pause, resume, or clear.
		if snapshot.State == agentruntime.SessionExecutionOrphaned || snapshot.State == agentruntime.SessionExecutionRecoveryFailed {
			return nil
		}
		return esmControlRequiresIdle
	}
	return nil
}

// runESMCoordinator runs continuations until the objective can no longer
// auto-run. Each continuation is one esm.Supervisor.Run over the shared store.
func (s *server) runESMCoordinator(ctx context.Context, sessionID string) {
	store := s.esmStore()
	if store == nil {
		log.Printf("[acp] esm coordinator for session %s stopped: store is unavailable", sessionID)
		return
	}
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.runtime == nil {
		log.Printf("[acp] esm coordinator for session %s stopped: session runtime is unavailable", sessionID)
		return
	}
	for {
		if ctx.Err() != nil {
			return
		}
		obj, err := store.Get(ctx, sessionID)
		if err != nil {
			if !errors.Is(err, esm.ErrNotFound) && !errors.Is(err, context.Canceled) {
				log.Printf("[acp] esm coordinator for session %s stopped: %v", sessionID, err)
			}
			return
		}
		if obj == nil || !obj.CanAutoRun() {
			return
		}
		workDir := rt.runtime.WorkDir
		if workDir == "" {
			workDir = s.cwd
		}
		mode := agentruntime.ResolveUnattendedMode(s.sessionESMMode(rt))
		runID := "esm_" + session.GenerateID()
		adapter := &acpESMRuntimeAdapter{server: s, rt: rt, workDir: workDir, mode: mode}
		supervisor := &esm.Supervisor{Store: store, Adapter: adapter, Events: adapter}
		if _, err := supervisor.Run(ctx, sessionID, runID, workDir, mode); err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Printf("[acp] esm continuation for session %s stopped: %v", sessionID, err)
			}
			return
		}
		s.publishESM(sessionID)
		obj, err = store.Get(ctx, sessionID)
		if err != nil {
			return
		}
		if obj == nil || (obj.Status != esm.StatusActive && obj.Status != esm.StatusCompleteCandidate) {
			return
		}
	}
}

// sessionESMMode resolves the session mode ESM roles derive from. ESM role
// runs are unattended: they never gate on interactive approval.
func (s *server) sessionESMMode(rt *sessionRuntime) string {
	if rt == nil || rt.runtime == nil {
		return ""
	}
	_, _, _, sessionMode, _ := rt.runtime.ConfigSnapshot()
	_, effectiveMode, err := rt.runtime.ResolvePolicy(sessionMode, "", s.mode)
	if err != nil {
		return sessionMode
	}
	return effectiveMode
}

// publishESM projects the canonical objective snapshot onto the additive
// _mothx/session_event stream. Clients render it; they never own ESM state.
func (s *server) publishESM(sessionID string) {
	if s == nil || sessionID == "" {
		return
	}
	store := s.esmStore()
	if store == nil {
		return
	}
	obj, err := store.Get(context.Background(), sessionID)
	if errors.Is(err, esm.ErrNotFound) {
		_ = s.notifyExtension("_mothx/session_event", map[string]any{
			"sessionId": sessionID, "event": "esm", "status": "none",
		})
		return
	}
	if err != nil || obj == nil {
		return
	}
	_ = s.notifyExtension("_mothx/session_event", esmSessionEvent(sessionID, obj))
}

// esmSessionEvent is the single projection of one objective. Both the command
// response and the event stream use it so a client never sees two shapes.
func esmSessionEvent(sessionID string, obj *esm.Objective) map[string]any {
	event := map[string]any{
		"sessionId": sessionID,
		"event":     "esm",
		"status":    "none",
	}
	if obj == nil {
		return event
	}
	event["status"] = string(obj.Status)
	event["esmId"] = obj.ESMID
	event["revision"] = obj.Revision
	event["objective"] = obj.Objective
	event["tokensUsed"] = obj.TokensUsed
	event["timeUsedMs"] = obj.TimeUsedMS
	if obj.Phase != "" {
		event["phase"] = string(obj.Phase)
	}
	if obj.ProgressSummary != "" {
		event["progressSummary"] = obj.ProgressSummary
	}
	if len(obj.RemainingWork) > 0 {
		event["remainingWork"] = append([]string(nil), obj.RemainingWork...)
	}
	if obj.BlockedCount > 0 {
		event["blockedCount"] = obj.BlockedCount
		if obj.BlockedReason != "" {
			event["blockedReason"] = obj.BlockedReason
		}
	}
	if obj.RejectionCount > 0 {
		event["rejectionCount"] = obj.RejectionCount
	}
	if obj.RecoveryCount > 0 {
		event["recoveryCount"] = obj.RecoveryCount
		if obj.RecoveryReason != "" {
			event["recoveryReason"] = obj.RecoveryReason
		}
	}
	if obj.CompletionReason != "" {
		event["completionReason"] = obj.CompletionReason
	}
	if obj.CompletionReview != "" {
		event["completionReview"] = obj.CompletionReview
	}
	return event
}

// acpESMRuntimeAdapter owns ACP-specific role execution and projection only.
// ESM policy lives in internal/esm.
type acpESMRuntimeAdapter struct {
	server  *server
	rt      *sessionRuntime
	workDir string
	mode    string
}

// AcquireRole takes canonical admission for one role through the session's
// shared SubmissionCoordinator, so an ESM role queues behind a foreground
// prompt exactly like any other submission and never opens a second admission
// queue for the same session.
func (a *acpESMRuntimeAdapter) AcquireRole(ctx context.Context, req esm.RoleRequest) (func(), error) {
	if a == nil || a.server == nil || a.rt == nil {
		return nil, fmt.Errorf("acp ESM adapter is unavailable")
	}
	settings := a.server.currentSettings()
	if settings == nil {
		return nil, fmt.Errorf("ACP settings are unavailable")
	}
	if a.rt.runtime == nil {
		return nil, fmt.Errorf("session runtime is unavailable")
	}
	coordinator := a.rt.runtime.SubmissionCoordinator()
	if coordinator == nil {
		return nil, fmt.Errorf("session submission coordinator is unavailable")
	}
	admission, err := coordinator.Acquire(ctx, req.RunID, agentruntime.SubmitPolicy{WaitForExternal: true}, func(admissionCtx context.Context) (func(), error) {
		guard, acquireErr := agentruntime.AcquireExecutionAdmission(admissionCtx, settings.GetSessionDir(), req.SessionID, agentruntime.ExecutionAdmissionOptions{})
		if acquireErr != nil {
			return nil, acquireErr
		}
		return guard.Release, nil
	})
	if err != nil {
		return nil, err
	}
	if err := admission.Wait(ctx); err != nil {
		admission.Release()
		return nil, err
	}
	return admission.Release, nil
}

func (a *acpESMRuntimeAdapter) RunRole(parent context.Context, req esm.RoleRequest) (result esm.RoleResult, runErr error) {
	if a == nil || a.server == nil || a.rt == nil || a.rt.runtime == nil {
		return esm.RoleResult{}, fmt.Errorf("acp ESM adapter is unavailable")
	}
	p, providerName, model, _, _ := a.rt.runtime.ConfigSnapshot()
	if p == nil || model == nil {
		return esm.RoleResult{}, fmt.Errorf("session provider and model are required")
	}
	settings := a.server.currentSettings()
	if settings == nil {
		return esm.RoleResult{}, fmt.Errorf("ACP settings are unavailable")
	}
	roleCtx, roleCancel := esm.RoleContext(parent, req.Role)
	defer roleCancel()
	// Each role is one canonical durable Run, exactly like a foreground prompt
	// and like the WebUI ESM adapter. Without it the execution projection
	// cannot see a running role and a lifecycle control could mutate the
	// objective underneath it.
	execution := &agentruntime.ExecutionRuntime{}
	execution.SetRunStore(agentruntime.RunStore{SessionDir: settings.GetSessionDir()})
	execution.SetEventSink(agentruntime.SessionRunEventSink{SessionDir: settings.GetSessionDir()})
	started := time.Now()
	mode := a.roleMode(req)
	source := string(agentruntime.SourceACP)
	requestSnapshot, snapshotErr := json.Marshal(req)
	if snapshotErr != nil {
		return esm.RoleResult{}, snapshotErr
	}
	intent := agentruntime.ExecutionIntent{
		ID: "intent_" + session.GenerateID(), SessionID: req.SessionID, Source: source,
		Model: model.ID, Mode: mode, WorkDir: a.workDir,
		RequestFingerprint: fmt.Sprintf("esm-role:%s:%s", req.Role, req.RunID),
		Request:            requestSnapshot, CreatedAt: started,
	}
	ctx, err := execution.BeginIntentDurable(roleCtx, intent, agentruntime.DurableRun{
		ID: req.RunID, SessionID: req.SessionID, IntentID: intent.ID, Attempt: 1, WorkDir: a.workDir,
		Source: source, Model: model.ID, Mode: mode, Status: "running", StartedAt: started,
	}, agentruntime.RunEvent{
		SessionID: req.SessionID, RunID: req.RunID, EventType: "esm.role_started", Source: source,
		Status: "running", Model: model.ID, Mode: mode, Timestamp: started,
		Data: mustJSON(map[string]any{"role": req.Role, "intentId": intent.ID, "attempt": 1}),
	})
	if err != nil {
		return esm.RoleResult{}, err
	}
	finalStatus := agentruntime.RunStateFailed
	finalError := ""
	defer func() {
		finishErr := execution.FinishDurableWithRetry(context.Background(), req.RunID, finalStatus, finalError, agentruntime.RunEvent{
			SessionID: req.SessionID, RunID: req.RunID, EventType: "esm.role_finished", Source: source,
			Status: string(finalStatus), Model: model.ID, Mode: mode, Timestamp: time.Now(),
			Data: mustJSON(map[string]any{"role": req.Role, "error": finalError}),
		})
		if finishErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("finish acp esm role %s: %w", req.RunID, finishErr))
		}
	}()
	manager, err := agentruntime.NewAgentManager(agentruntime.AgentManagerOptions{
		Runtime: a.rt.runtime, Provider: p, ProviderName: providerName, Model: model,
		Settings: settings, Allow: a.server.allow, MultiAgentEnabled: true,
		Worktree:         a.server.worktrees,
		WorktreePerChild: settings.WorktreePerChildSubagents(),
	})
	if err != nil {
		return esm.RoleResult{}, err
	}
	teamWorker := req.Role == esm.RoleWorker && a.rt.runtime.TeamExpertActive()
	no := false
	child, err := manager.Create(agent.AgentOptions{
		ID: agentpkg.AgentID(req.RunID), IsSubAgent: true, Mode: mode, WorkDir: a.workDir,
		Worktree: a.esmWorktreeSpec(req), Tools: req.Tools, MaxIterations: req.MaxIterations,
		MultiAgent: &teamWorker, Workflows: &no, OwnsSessionMailbox: teamWorker,
	})
	if err != nil {
		return esm.RoleResult{}, err
	}
	defer func() { _ = manager.Destroy(child.ID()) }()
	manager.MarkRunning(child.ID())
	// The role is announced once; every later event only carries its activity.
	a.server.handleAgentEvent(a.rt.id, agentpkg.Event{AgentID: child.ID(), Type: agentpkg.EventAgentStart})
	result = esm.RoleResult{ToolError: make(map[string]bool), ToolNames: make(map[string]int)}
	tracker := esm.NewEvidenceTracker()
	completed := false
	for ev := range child.Run(ctx, req.Prompt) {
		// Child activity is projected through the canonical sub-agent stream, so
		// an ESM role shows up exactly like a delegated child.
		ev.AgentID = child.ID()
		a.projectRoleEvent(ev)
		if ev.Usage != nil {
			total := ev.Usage.TotalTokens
			if total <= 0 {
				total = ev.Usage.InputTokens + ev.Usage.OutputTokens
			}
			if total > 0 {
				result.Tokens += int64(total)
			}
		}
		tracker.Observe(ev)
		switch ev.Type {
		case agentpkg.EventRunFinished:
			completed = true
			switch ev.Status {
			case agentpkg.TaskIncomplete:
				runErr = esm.NewRoleIncompleteError(req.Role, ev.StopReason, ev.Error)
				manager.MarkIncomplete(child.ID(), runErr)
			case agentpkg.TaskFailed:
				runErr = ev.Error
				manager.MarkError(child.ID(), runErr)
			case agentpkg.TaskCanceled:
				runErr = ev.Error
				manager.MarkCanceled(child.ID(), runErr)
			default:
				manager.MarkDone(child.ID(), esm.FinalAssistantResponse(child.GetMessages()))
			}
		case agentpkg.EventDone:
			if !completed {
				completed = true
				manager.MarkDone(child.ID(), esm.FinalAssistantResponse(child.GetMessages()))
			}
		case agentpkg.EventError:
			if !completed {
				completed = true
				runErr = ev.Error
				manager.MarkError(child.ID(), runErr)
			}
		}
	}
	if !completed {
		runErr = ctx.Err()
		manager.MarkError(child.ID(), runErr)
	}
	result.DurationMS = time.Since(started).Milliseconds()
	result.Response = esm.FinalAssistantResponse(child.GetMessages())
	result.ToolCalls, result.ToolNames, result.ToolError = tracker.Summary()
	switch {
	case runErr == nil:
		finalStatus = agentruntime.RunStateCompleted
	case errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded):
		finalStatus = agentruntime.RunStateCancelled
		finalError = runErr.Error()
	default:
		finalStatus = agentruntime.RunStateFailed
		finalError = runErr.Error()
	}
	return result, runErr
}

func (a *acpESMRuntimeAdapter) RunRecoveryObserver(ctx context.Context, req esm.RoleRequest, _ error) (esm.RoleResult, error) {
	return a.RunRole(ctx, req)
}

func (a *acpESMRuntimeAdapter) PublishESMEvent(_ context.Context, _ esm.RuntimeEvent) error {
	if a != nil && a.server != nil && a.rt != nil {
		a.server.publishESM(a.rt.id)
	}
	return nil
}

// roleMode keeps the adapter-resolved unattended mode authoritative for every
// role; a role request only carries the coordinator's fallback.
func (a *acpESMRuntimeAdapter) roleMode(req esm.RoleRequest) string {
	if a != nil && a.mode != "" {
		return a.mode
	}
	return req.Mode
}

// esmWorktreeSpec is the shared per-objective ESM worktree request: one worktree
// per session objective, reused across every role. It stays off unless
// settings.json enables worktree.esm, and optional so a non-git workspace
// degrades to the session workspace instead of failing the role.
func (a *acpESMRuntimeAdapter) esmWorktreeSpec(req esm.RoleRequest) *agent.WorktreeSpec {
	if a == nil || a.server == nil {
		return nil
	}
	settings := a.server.currentSettings()
	if settings == nil || !settings.WorktreeESMEnabled() || req.SessionID == "" {
		return nil
	}
	return &agent.WorktreeSpec{Name: "esm-" + req.SessionID, Reuse: true, Optional: true}
}

// projectRoleEvent forwards one role event onto the canonical sub-agent stream
// so an ESM role appears in the session transcript and roster like any child.
func (a *acpESMRuntimeAdapter) projectRoleEvent(ev agentpkg.Event) {
	if a == nil || a.server == nil || a.rt == nil {
		return
	}
	out := agentpkg.Event{AgentID: ev.AgentID}
	switch ev.Type {
	case agentpkg.EventTextDelta:
		out.Type, out.TextDelta = agentpkg.EventTextDelta, ev.TextDelta
	case agentpkg.EventToolCall:
		out.Type, out.ToolCall, out.ToolCallID, out.ToolName, out.ToolArgs = agentpkg.EventToolCall, ev.ToolCall, ev.ToolCallID, ev.ToolName, ev.ToolArgs
	case agentpkg.EventToolExecutionEnd:
		out.Type, out.ToolCallID, out.ToolName, out.ToolArgs, out.ToolResult, out.ToolError = agentpkg.EventToolExecutionEnd, ev.ToolCallID, ev.ToolName, ev.ToolArgs, ev.ToolResult, ev.ToolError
	case agentpkg.EventRunFinished:
		out.Type, out.Status, out.Error = agentpkg.EventRunFinished, ev.Status, ev.Error
	case agentpkg.EventError:
		out.Type, out.Error = agentpkg.EventError, ev.Error
	case agentpkg.EventDone:
		out.Type = agentpkg.EventDone
	default:
		return
	}
	a.server.handleAgentEvent(a.rt.id, out)
}

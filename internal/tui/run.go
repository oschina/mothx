package tui

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

// tuiRun adapts the Bubble Tea stream to the shared execution lifecycle. It
// intentionally does not own rendering or event translation.
type tuiRun struct {
	execution   *agentruntime.ExecutionRuntime
	decisions   *agentruntime.DecisionService
	runtime     *agentruntime.SessionRuntime
	sessionID   string
	id          string
	sessionDir  string
	workDir     string
	model       string
	mode        string
	policyInput agentruntime.PolicySubmission
	// agent is the Runtime-built Agent for an automatic continuation. The
	// foreground run keeps the cached App.agent instead.
	agent *agent.Agent
	// runtimeOwnedTerminal is set for an automatic continuation. The Runtime
	// already owns and persists that Run's terminal transaction, so the TUI
	// only renders its canonical terminal event and never calls finish.
	runtimeOwnedTerminal bool
	artifacts            *agentruntime.ArtifactCollector
	coordinator          *agentruntime.SubmissionCoordinator
	submission           *agentruntime.ExecutionHandle
	// projection is the TUI submission row that owns this Run. It carries the
	// provider/model captured at start and records whether the canonical
	// terminal event permits a post-completion title request.
	projection     *tuiSubmission
	submissionDone chan error
	submissionOnce sync.Once
	admitted       bool
}

func (r *tuiRun) markTitleEligible(main *agent.Agent) {
	if r == nil || r.projection == nil {
		return
	}
	settings := main.GenerationSettings()
	r.projection.markTitleEligible(settings.ThinkingLevel, settings.MaxTokens)
}

func (r *tuiRun) registerDecision(id string, kind agentruntime.DecisionKind) error {
	if r == nil {
		return nil
	}
	return r.registerRequest(agentruntime.DecisionRequest{ID: id, RunID: r.id, SessionID: r.sessionID, Kind: kind})
}

func (r *tuiRun) registerRequest(request agentruntime.DecisionRequest) error {
	if r == nil || r.decisions == nil {
		return nil
	}
	// Register and persist atomically: a pending-event failure must roll back
	// the in-memory reservation, otherwise the agent waits on a decision the UI
	// never shows and the ledger never recorded.
	return r.decisions.RegisterWithPersist(request, func(request agentruntime.DecisionRequest) error {
		return r.persistDecision(request.ID, request.Kind, "pending", "", nil)
	})
}

func (r *tuiRun) persistDecision(id string, kind agentruntime.DecisionKind, status, value string, payload any) error {
	if r == nil || r.sessionDir == "" || r.sessionID == "" || r.id == "" {
		return nil
	}
	event, err := agentruntime.BuildDecisionEvent(agentruntime.DecisionTransition{
		Request: agentruntime.DecisionRequest{ID: id, RunID: r.id, SessionID: r.sessionID, Kind: kind},
		Status:  status, Value: value, Payload: payload, Source: "tui",
	})
	if err != nil {
		return err
	}
	_, err = r.execution.RecordEvent(event)
	return err
}
func (r *tuiRun) resolveDecision(id string, kind agentruntime.DecisionKind, value string) error {
	return r.resolveWithReview(id, kind, value, nil)
}

func (r *tuiRun) resolveWithReview(id string, kind agentruntime.DecisionKind, value string, review *agentruntime.ApprovalReviewAudit) error {
	if r == nil || r.decisions == nil {
		return nil
	}
	resolution := agentruntime.DecisionResolution{ID: id, Kind: kind, Status: "resolved", Value: value, Review: review}
	_, err := r.decisions.ResolveWith(resolution, func(request agentruntime.DecisionRequest) error {
		return r.persistDecision(id, kind, "resolved", value, request.ResolutionPayload(resolution))
	})
	return err
}

func (r *tuiRun) clearDecisions(status string) {
	if r == nil || r.decisions == nil {
		return
	}
	for _, request := range r.decisions.ClearRunWithValue(r.id, "") {
		r.persistDecision(request.ID, request.Kind, status, "", map[string]any{"reason": "TUI run ended before the decision was resolved"})
	}
}

// decisionTerminalStatus maps the terminal RunState to the decision status
// recorded for decisions that were still pending when the run ended. Only an
// explicit cancellation cancels them; any other terminal outcome (completed,
// failed, incomplete, timed out) means they lapsed with the run, so recording
// "cancelled" would misrepresent them.
func decisionTerminalStatus(state agentruntime.RunState) string {
	switch state {
	case agentruntime.RunStateCancelled, agentruntime.RunStateCancelling:
		return "cancelled"
	default:
		return "timed_out"
	}
}
func (r *tuiRun) start(parent context.Context, a *agent.Agent, input agentruntime.RunInput, userMessage provider.Message) (<-chan agent.Event, error) {
	if parent == nil {
		parent = context.Background()
	}
	if r == nil || r.execution == nil || a == nil {
		return nil, fmt.Errorf("tui run is not ready")
	}
	var err error
	if r.sessionID != "" {
		if r.coordinator != nil && !r.admitted {
			startReady := make(chan struct {
				events <-chan agent.Event
				ctx    context.Context
				err    error
			}, 1)
			r.submissionDone = make(chan error, 1)
			r.submission, err = r.coordinator.Submit(
				parent,
				r.id,
				agentruntime.SubmitPolicy{QueueBehindLocal: true},
				func(admissionCtx context.Context) (func(), error) {
					guard, acquireErr := agentruntime.AcquireExecutionAdmission(admissionCtx, r.sessionDir, r.sessionID, agentruntime.ExecutionAdmissionOptions{})
					if acquireErr != nil {
						return nil, acquireErr
					}
					return guard.Release, nil
				},
				func(runCtx context.Context) error {
					events, startErr := r.startAdmitted(runCtx, a, input, userMessage)
					startReady <- struct {
						events <-chan agent.Event
						ctx    context.Context
						err    error
					}{events: events, ctx: runCtx, err: startErr}
					if startErr != nil {
						return startErr
					}
					select {
					case finishErr := <-r.submissionDone:
						return finishErr
					case <-runCtx.Done():
						return runCtx.Err()
					}
				},
			)
			if err != nil {
				return nil, fmt.Errorf("session %s cannot submit execution: %w", r.sessionID, err)
			}
			return r.awaitSubmissionStart(startReady)
		}
	}
	return r.startAdmitted(parent, a, input, userMessage)
}

// awaitSubmissionStart waits for the coordinator's runner handoff. The runner
// is never invoked when admission fails (external owner, closed coordinator, or
// recovery error), so Completed is the terminal signal for that case; waiting
// only on startReady would leak the caller forever.
func (r *tuiRun) awaitSubmissionStart(startReady <-chan struct {
	events <-chan agent.Event
	ctx    context.Context
	err    error
}) (<-chan agent.Event, error) {
	select {
	case started := <-startReady:
		if started.err != nil {
			return nil, started.err
		}
		return started.events, nil
	case completion := <-r.submission.Completed:
		// The runner sends startReady before it can complete, so a terminal
		// submission without a start is an admission/terminal failure. Prefer a
		// concurrently available start handoff to avoid a select race.
		select {
		case started := <-startReady:
			if started.err != nil {
				return nil, started.err
			}
			return started.events, nil
		default:
		}
		if completion.Error != nil {
			return nil, completion.Error
		}
		return nil, fmt.Errorf("submission %s completed before the run started", r.submission.SubmissionID)
	}
}

func (r *tuiRun) startAdmitted(parent context.Context, a *agent.Agent, input agentruntime.RunInput, userMessage provider.Message) (<-chan agent.Event, error) {
	var ctx context.Context
	var err error
	turnID := "turn-" + r.id
	intentID := ""
	if r.sessionID != "" {
		startedAt := time.Now()
		r.execution.SetRunStore(agentruntime.RunStore{SessionDir: r.sessionDir})
		requestSnapshot, snapshotErr := json.Marshal(map[string]any{"input": input, "model": r.model, "mode": r.mode, "workDir": r.workDir})
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		policySnapshotMap := map[string]any{"source": "tui", "mode": r.mode, "workDir": r.workDir, "approvalPolicy": "runtime", "questionPolicy": "runtime"}
		if r.runtime != nil {
			submission := r.policyInput
			submission.Text, submission.Runtime, submission.Execution = input.Text, r.runtime, r.execution
			snapshotOpts := agentruntime.PolicySnapshotOptions{
				SessionMode: r.mode, DefaultMode: r.mode, WorkDir: r.workDir, Settings: r.runtime.SettingsSnapshot(),
				Registry: r.runtime.Registry, Submission: &submission,
			}
			if r.runtime.SandboxMgr != nil {
				snapshotOpts.Backend = r.runtime.SandboxMgr.GetActive()
			}
			if resolved, resolveErr := r.runtime.ResolvePolicySnapshot(snapshotOpts); resolveErr == nil {
				policySnapshotMap["source"] = string(resolved.Source)
				policySnapshotMap["mode"] = resolved.Mode
				policySnapshotMap["modeReason"] = resolved.ModeReason
				policySnapshotMap["planning"] = resolved.Planning
				policySnapshotMap["planningVersion"] = resolved.PlanningVersion
				policySnapshotMap["approval"] = resolved.Approval
				policySnapshotMap["reviewer"] = resolved.Approval.Reviewer
				policySnapshotMap["canAskUser"] = resolved.CanAskUser
				policySnapshotMap["policyVersion"] = resolved.PolicyVersion
				policySnapshotMap["policyDigest"] = resolved.Digest
				policySnapshotMap["tools"] = resolved.Tools.Effective
				policySnapshotMap["sandbox"] = resolved.Sandbox
			}
		}
		policySnapshot, snapshotErr := json.Marshal(policySnapshotMap)
		if snapshotErr != nil {
			return nil, snapshotErr
		}
		digest := sha256.Sum256(requestSnapshot)
		intent := agentruntime.ExecutionIntent{ID: "intent_" + session.GenerateID(), SessionID: r.sessionID, Source: "tui", Model: r.model, Mode: r.mode, WorkDir: r.workDir, RequestFingerprint: fmt.Sprintf("sha256:%x", digest[:]), Request: requestSnapshot, Policy: policySnapshot, CreatedAt: startedAt}
		intentID = intent.ID
		turnID = "turn-" + intent.ID
		startData, _ := json.Marshal(map[string]any{"intentId": intent.ID, "attempt": 1})
		ctx, err = r.execution.BeginIntentDurable(parent, intent, agentruntime.DurableRun{
			ID: r.id, SessionID: r.sessionID, IntentID: intent.ID, Attempt: 1, WorkDir: r.workDir, Source: "tui",
			Model: r.model, Mode: r.mode, Status: "running", StartedAt: startedAt, InputResourceIDs: input.ResourceIDs(),
			UserEntryID: session.RunUserEntryID(r.id), UserMessage: &userMessage,
			ConversationTurnID: "turn-" + intent.ID, ConversationTurn: true,
		}, agentruntime.RunEvent{SessionID: r.sessionID, RunID: r.id, EventType: "started", Source: "tui", Status: "running", Model: r.model, Mode: r.mode, Timestamp: startedAt, Data: startData})
	} else {
		ctx, err = r.execution.Begin(parent, r.id)
	}
	if err != nil {
		return nil, err
	}
	if r.sessionID != "" {
		a.SetConversationTurn(turnID, intentID, r.id)
	}
	r.execution.SetAgent(a)
	return a.RunWithUserMessage(ctx, userMessage), nil
}

func (r *tuiRun) waitForQuestion() error {
	if r == nil || r.execution == nil {
		return nil
	}
	return r.execution.WaitForQuestion(r.id)
}

func (r *tuiRun) waitForApproval() error {
	if r == nil || r.execution == nil {
		return nil
	}
	return r.execution.WaitForApproval(r.id)
}

func (r *tuiRun) resume() error {
	if r == nil || r.execution == nil {
		return nil
	}
	return r.execution.Resume(r.id)
}

// resumeRunAfterDecision resumes the run after its last approval/question is
// answered. Benign races with an already terminal or non-waiting run are
// ignored; real persistence failures are surfaced so the caller can retry.
func (a *App) resumeRunAfterDecision() {
	if a.run == nil {
		return
	}
	if a.run.decisions != nil && len(a.run.decisions.Pending()) > 0 {
		return
	}
	err := a.run.resume()
	if err == nil || errors.Is(err, agentruntime.ErrExecutionNotActive) || errors.Is(err, agentruntime.ErrExecutionNotWaiting) {
		return
	}
	a.addCommandError(fmt.Sprintf("Failed to resume run: %v", err))
}

// hasPendingQuestionDecisions reports whether the Runtime decision ledger still
// holds unanswered questions. The UI question queue is only a projection; the
// decision records are the authority for keeping the run in waiting_for_question.
func (a *App) hasPendingQuestionDecisions() bool {
	if a.run == nil || a.run.decisions == nil {
		return false
	}
	for _, request := range a.run.decisions.Pending() {
		if request.Kind == agentruntime.DecisionQuestion {
			return true
		}
	}
	return false
}

func (r *tuiRun) cancel() bool {
	return r != nil && r.execution != nil && r.execution.Cancel()
}

// stop projects the shared Runtime stop decision for the TUI. The TUI owns the
// process-local run, so this is always the local branch of the stop matrix; the
// adapter still owns its UI teardown and calls finish afterward. A session
// without a durable root falls back to the local cancel primitive.
func (r *tuiRun) stop() bool {
	if r == nil || r.execution == nil {
		return false
	}
	// A pending approval/question cannot survive the cancellation of its Run.
	// Resolve it here because abort/quit paths may detach the Run before its
	// terminal event is observed.
	r.clearDecisions("cancelled")
	if r.sessionID == "" || r.sessionDir == "" {
		return r.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := agentruntime.RequestSessionStop(ctx, r.sessionDir, r.sessionID, agentruntime.SessionStopOptions{
		ExpectedRunID:     r.id,
		LegacyLocalCancel: func() bool { return r.cancel() },
	})
	if err != nil {
		return r.cancel()
	}
	switch result.Code {
	case agentruntime.SessionStopAccepted:
		return true
	case agentruntime.SessionStopRemoteAccepted, agentruntime.SessionStopRecoveryStarted,
		agentruntime.SessionStopNoActiveRun:
		// The durable side is already converged (or has no active Run), but this
		// adapter still owns the in-memory execution and must stop it here.
		r.cancel()
		return true
	default:
		// Preserve the adapter's local authority for states the matrix cannot act
		// on in this process (for example an embedded session with no durable row).
		return r.cancel()
	}
}

func (r *tuiRun) finish(state agentruntime.RunState) {
	if r == nil || r.execution == nil {
		return
	}
	// An automatic continuation's terminal transaction belongs to the Runtime.
	// Cancel/quit paths may still reach finish through resetAgent, so the
	// adapter must not write a second terminal state or finish the submission.
	if r.runtimeOwnedTerminal {
		return
	}
	r.clearDecisions(decisionTerminalStatus(state))
	if r.submissionDone != nil {
		var finishErr error
		if r.sessionID != "" {
			// Bound the terminal write: shutdown must never hang on a stalled
			// database. A timed-out write is recovered as an orphaned run on the
			// next start.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			finishErr = r.execution.FinishDurableWithRetry(ctx, r.id, state, "", agentruntime.RunEvent{SessionID: r.sessionID, RunID: r.id, EventType: "finished", Source: "tui", Status: string(state), Model: r.model, Mode: r.mode, Timestamp: time.Now()})
		} else {
			finishErr = r.execution.FinishWithState(r.id, state)
		}
		r.submissionOnce.Do(func() { r.submissionDone <- finishErr })
		if r.artifacts != nil {
			r.artifacts.Close()
			r.artifacts = nil
		}
		return
	}
	if r.sessionID != "" {
		_ = r.execution.FinishDurableWithRetry(context.Background(), r.id, state, "", agentruntime.RunEvent{SessionID: r.sessionID, RunID: r.id, EventType: "finished", Source: "tui", Status: string(state), Model: r.model, Mode: r.mode, Timestamp: time.Now()})
	} else {
		_ = r.execution.FinishWithState(r.id, state)
	}
	if r.artifacts != nil {
		r.artifacts.Close()
		r.artifacts = nil
	}
}

func (r *tuiRun) completionCommand() tea.Cmd {
	if r == nil || r.submission == nil {
		return nil
	}
	if r.coordinator != nil {
		return nil
	}
	completion := r.submission.Completed
	return func() tea.Msg {
		result, ok := <-completion
		if !ok {
			return submissionCompletedMsg{completion: agentruntime.ExecutionCompletion{
				SubmissionID: r.submission.SubmissionID,
				RunID:        r.submission.RunID,
				Error:        agentruntime.ErrSubmissionClosed,
			}}
		}
		return submissionCompletedMsg{completion: result}
	}
}

func newTUIRun(sessionIDs ...string) *tuiRun {
	sessionID, sessionDir := "", ""
	if len(sessionIDs) > 0 {
		sessionID = sessionIDs[0]
	}
	if len(sessionIDs) > 1 {
		sessionDir = sessionIDs[1]
	}
	run := &tuiRun{
		execution:  &agentruntime.ExecutionRuntime{},
		decisions:  &agentruntime.DecisionService{},
		sessionID:  sessionID,
		id:         "tui_" + session.GenerateID(),
		sessionDir: sessionDir,
	}
	run.execution.SetEventSink(agentruntime.SessionRunEventSink{SessionDir: sessionDir})
	return run
}

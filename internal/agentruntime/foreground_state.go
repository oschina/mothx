package agentruntime

// ForegroundState is the adapter-neutral foreground activity state of a
// session. It is the single source of truth for projections that need to answer
// "is this session working, waiting for the user, or quiet?", including the
// ACP v2 `state_update` notification and the busy/submit badges rendered by
// TUI, WebUI, and Native.
//
// It is deliberately a projection of canonical Run and ownership facts rather
// than a second execution state machine: adapters must not derive it on their
// own.
type ForegroundState string

const (
	// ForegroundRunning: foreground work is in progress.
	ForegroundRunning ForegroundState = "running"
	// ForegroundRequiresAction: the foreground workflow cannot progress until
	// the user resolves a decision (approval or question).
	ForegroundRequiresAction ForegroundState = "requires_action"
	// ForegroundIdle: no foreground work is active. Background work may still
	// be running; that is reported separately and never inferred here.
	ForegroundIdle ForegroundState = "idle"
	// ForegroundUnknown: the current process cannot observe the session's
	// foreground work. It is never used for a simple idle session and must not
	// be rendered as idle.
	ForegroundUnknown ForegroundState = "unknown"
)

// ForegroundStopReason is the canonical reason a foreground interval ended.
// The values match the ACP v2 stop-reason vocabulary so no adapter has to
// invent its own mapping.
type ForegroundStopReason string

const (
	ForegroundStopEndTurn         ForegroundStopReason = "end_turn"
	ForegroundStopMaxTokens       ForegroundStopReason = "max_tokens"
	ForegroundStopMaxTurnRequests ForegroundStopReason = "max_turn_requests"
	ForegroundStopRefusal         ForegroundStopReason = "refusal"
	ForegroundStopCancelled       ForegroundStopReason = "cancelled"
	ForegroundStopError           ForegroundStopReason = "error"
)

// ForegroundSnapshot is one whole-object state snapshot. Repeating the same
// snapshot is idempotent: it does not start or end another work interval.
type ForegroundSnapshot struct {
	SessionID  string               `json:"sessionId"`
	State      ForegroundState      `json:"state"`
	StopReason ForegroundStopReason `json:"stopReason,omitempty"`
	RunID      string               `json:"runId,omitempty"`
	RunStatus  string               `json:"runStatus,omitempty"`
	Source     string               `json:"source,omitempty"`
}

// ProjectForegroundState maps canonical execution facts to one foreground
// activity snapshot. It is the only place that decides the mapping; every
// adapter consumes this result.
//
// waitingOnUser reports whether a DecisionService decision (approval or
// question) currently blocks the run. It is advisory on top of durable Run
// status: a run stuck in a waiting_* status is reported as requires_action even
// when the caller has not observed the decision yet.
//
// Uncertainty is never projected as idle. An orphaned, detached, inconsistent,
// or externally-owned run becomes ForegroundUnknown unless the facts prove
// work is still running.
func ProjectForegroundState(snapshot SessionExecutionSnapshot, waitingOnUser bool) ForegroundSnapshot {
	result := ForegroundSnapshot{
		SessionID: snapshot.SessionID,
		Source:    snapshot.Source,
	}
	if snapshot.ActiveRun != nil {
		result.RunID = snapshot.ActiveRun.ID
		result.RunStatus = snapshot.ActiveRun.Status
	}

	runWaiting := snapshot.ActiveRun != nil && runStatusRequiresUserAction(snapshot.ActiveRun.Status)
	blocked := waitingOnUser || runWaiting

	switch snapshot.State {
	case SessionExecutionIdle:
		result.State = ForegroundIdle
	case SessionExecutionReserved:
		// A lease without an active Run is setup/admission, not foreground work.
		if snapshot.ActiveRun == nil {
			result.State = ForegroundIdle
			return result
		}
		result.State = foregroundActiveState(blocked)
	case SessionExecutionLocal:
		result.State = foregroundActiveState(blocked)
	case SessionExecutionExternal:
		// Another process owns the Run. We cannot observe its decisions, so
		// only a locally-known decision can report requires_action.
		result.State = foregroundActiveState(waitingOnUser)
	case SessionExecutionDetached:
		if snapshot.Running {
			result.State = foregroundActiveState(waitingOnUser)
		} else {
			result.State = ForegroundUnknown
		}
	case SessionExecutionOrphaned, SessionExecutionRecoveryFailed,
		SessionExecutionInconsistent, SessionExecutionUnknown:
		result.State = ForegroundUnknown
	default:
		result.State = ForegroundUnknown
	}
	return result
}

func foregroundActiveState(blocked bool) ForegroundState {
	if blocked {
		return ForegroundRequiresAction
	}
	return ForegroundRunning
}

func runStatusRequiresUserAction(status string) bool {
	switch RunState(status) {
	case RunStateWaitingApproval, RunStateWaitingQuestion:
		return true
	default:
		return false
	}
}

// ForegroundStopReasonForRunStatus maps a canonical terminal RunState to the
// stop reason a foreground interval ended with. Non-terminal statuses return
// false: they describe work still in progress, not a completed interval.
func ForegroundStopReasonForRunStatus(status RunState) (ForegroundStopReason, bool) {
	switch status {
	case RunStateCompleted:
		return ForegroundStopEndTurn, true
	case RunStateIncomplete:
		// The canonical Run model collapses token/turn limits into one state;
		// adapters that know the exact limit may refine the value.
		return ForegroundStopMaxTokens, true
	case RunStateCancelled:
		return ForegroundStopCancelled, true
	case RunStateFailed, RunStateTimedOut:
		return ForegroundStopError, true
	default:
		return "", false
	}
}

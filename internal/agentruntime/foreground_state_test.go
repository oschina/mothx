package agentruntime

import "testing"

func activeRun(status string) *SessionRunSummary {
	return &SessionRunSummary{ID: "run_1", Status: status}
}

func TestProjectForegroundState(t *testing.T) {
	tests := []struct {
		name        string
		snapshot    SessionExecutionSnapshot
		waitingUser bool
		wantState   ForegroundState
	}{
		{
			name:      "idle session",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionIdle},
			wantState: ForegroundIdle,
		},
		{
			name:      "reserved without run is setup, not work",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionReserved},
			wantState: ForegroundIdle,
		},
		{
			name:      "reserved with queued run is work",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionReserved, ActiveRun: activeRun(string(RunStateQueued))},
			wantState: ForegroundRunning,
		},
		{
			name:      "local running run",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionLocal, ActiveRun: activeRun(string(RunStateRunning)), Running: true},
			wantState: ForegroundRunning,
		},
		{
			name:      "local run waiting on approval",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionLocal, ActiveRun: activeRun(string(RunStateWaitingApproval)), Running: true},
			wantState: ForegroundRequiresAction,
		},
		{
			name:        "local run with pending decision",
			snapshot:    SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionLocal, ActiveRun: activeRun(string(RunStateRunning)), Running: true},
			waitingUser: true,
			wantState:   ForegroundRequiresAction,
		},
		{
			name:      "external run without local decision",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionExternal, ActiveRun: activeRun(string(RunStateRunning)), Running: true},
			wantState: ForegroundRunning,
		},
		{
			name:        "external run with locally known pending decision",
			snapshot:    SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionExternal, ActiveRun: activeRun(string(RunStateRunning)), Running: true},
			waitingUser: true,
			wantState:   ForegroundRequiresAction,
		},
		{
			name:      "detached remote run still running",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionDetached, ActiveRun: activeRun(string(RunStateRunning)), Running: true},
			wantState: ForegroundRunning,
		},
		{
			name:      "detached remote run with no observability",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionDetached, ActiveRun: activeRun(string(RunStateRunning))},
			wantState: ForegroundUnknown,
		},
		{
			name:      "orphaned run is never idle",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionOrphaned, ActiveRun: activeRun(string(RunStateRunning))},
			wantState: ForegroundUnknown,
		},
		{
			name:      "recovery failed is never idle",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionRecoveryFailed, ActiveRun: activeRun(string(RunStateRunning))},
			wantState: ForegroundUnknown,
		},
		{
			name:      "inconsistent facts are never idle",
			snapshot:  SessionExecutionSnapshot{SessionID: "s", State: SessionExecutionInconsistent, ActiveRun: activeRun(string(RunStateRunning))},
			wantState: ForegroundUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProjectForegroundState(tt.snapshot, tt.waitingUser)
			if got.State != tt.wantState {
				t.Fatalf("state = %s, want %s", got.State, tt.wantState)
			}
			if tt.snapshot.ActiveRun != nil && got.RunID != tt.snapshot.ActiveRun.ID {
				t.Fatalf("runId = %q, want %q", got.RunID, tt.snapshot.ActiveRun.ID)
			}
		})
	}
}

func TestForegroundStopReasonForRunStatus(t *testing.T) {
	tests := []struct {
		status    RunState
		want      ForegroundStopReason
		wantKnown bool
	}{
		{RunStateCompleted, ForegroundStopEndTurn, true},
		{RunStateIncomplete, ForegroundStopMaxTokens, true},
		{RunStateCancelled, ForegroundStopCancelled, true},
		{RunStateFailed, ForegroundStopError, true},
		{RunStateTimedOut, ForegroundStopError, true},
		{RunStateRunning, "", false},
		{RunStateWaitingApproval, "", false},
		{RunStateWaitingQuestion, "", false},
		{RunStateQueued, "", false},
		{RunStateCancelling, "", false},
		{RunStateTerminalizing, "", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			got, known := ForegroundStopReasonForRunStatus(tt.status)
			if got != tt.want || known != tt.wantKnown {
				t.Fatalf("ForegroundStopReasonForRunStatus(%q) = (%q, %v), want (%q, %v)", tt.status, got, known, tt.want, tt.wantKnown)
			}
		})
	}
}

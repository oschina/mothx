package agentruntime

import (
	"context"
	"fmt"
	"time"

	"github.com/oschina/mothx/internal/session"
)

// DecisionRehydrateOptions identifies the session whose durable decision ledger
// is replayed on session load.
type DecisionRehydrateOptions struct {
	SessionDir string
	SessionID  string
	Source     string // run source recorded on terminalization events
	Model      string
	Mode       string
	// WithWriteLease serializes terminalization writes. It is invoked only when
	// there are decisions to terminalize, never for pure rehydration: acquiring
	// a session mutation lease reconciles orphaned runs, which must not happen
	// for sessions that have no decision work at all.
	WithWriteLease func(func() error) error
}

// RehydrateSessionDecisions replays a session's decision ledger on load:
//
//   - expired decisions whose run is no longer active are terminalized as timed_out;
//   - pending decisions whose run is no longer active are terminalized as cancelled
//     (nobody can answer them anymore);
//   - pending decisions of an active run are rehydrated into the DecisionService
//     without protocol callbacks, so adapters may bind callbacks afterwards.
//
// Active runs are read from the durable execution facts, never from
// adapter-local state: opening a session must not terminalize another live
// process's pending approvals/questions. The session mutation lease held by
// callers only serializes these writes; it is not an execution-ownership
// authority. Run-side recovery stays with RecoverOrphanedSessionRunContext at
// admission and converges run+decision terminal state in one transaction.
func RehydrateSessionDecisions(ctx context.Context, decisions *DecisionService, opts DecisionRehydrateOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.SessionDir == "" || opts.SessionID == "" {
		return nil
	}
	records, err := LoadDecisionRecordsContext(ctx, opts.SessionDir, opts.SessionID)
	if err != nil {
		return err
	}
	refresh := func(active []DecisionRecord) error {
		if decisions == nil {
			return nil
		}
		_, err := decisions.rehydrate(active, opts.SessionID)
		return err
	}
	now := time.Now()
	expired := ExpiredDecisions(records, now)
	pending := ReplayDecisionsAt(records, now)
	if len(expired) == 0 && len(pending) == 0 {
		return refresh(nil)
	}

	facts, err := session.ReadSessionExecutionFactsContext(ctx, opts.SessionDir, opts.SessionID)
	if err != nil {
		return fmt.Errorf("inspect session execution facts: %w", err)
	}
	if !facts.SessionExists {
		return refresh(nil)
	}
	active := make(map[string]bool, len(facts.ActiveRuns))
	for _, run := range facts.ActiveRuns {
		active[run.ID] = true
	}

	closeRecord := func(record DecisionRecord, status, reason string) error {
		_, err := RecordDecisionEvent(SessionRunEventSink{SessionDir: opts.SessionDir}, DecisionTransition{
			Request: DecisionRequest{ID: record.ID, SessionID: opts.SessionID, RunID: record.RunID, Kind: record.Kind},
			Status:  status, Payload: record.recoveryPayload(reason, ""),
			Source: opts.Source, Model: opts.Model, Mode: opts.Mode,
		})
		return err
	}

	terminalize := func() error {
		for _, record := range expired {
			if active[record.RunID] {
				continue
			}
			if err := closeRecord(record, DecisionStatusTimedOut, "decision expired while session was offline"); err != nil {
				return fmt.Errorf("terminalize expired decision %s: %w", record.ID, err)
			}
		}
		for _, record := range pending {
			if active[record.RunID] {
				continue
			}
			if err := closeRecord(record, DecisionStatusCancelled, "decision execution was not recoverable after session restore"); err != nil {
				return fmt.Errorf("terminalize unrecoverable decision %s: %w", record.ID, err)
			}
		}
		return nil
	}
	needsWrite := false
	for _, record := range expired {
		if !active[record.RunID] {
			needsWrite = true
			break
		}
	}
	if !needsWrite {
		for _, record := range pending {
			if !active[record.RunID] {
				needsWrite = true
				break
			}
		}
	}
	if needsWrite {
		if opts.WithWriteLease != nil {
			if err := opts.WithWriteLease(terminalize); err != nil {
				return err
			}
		} else if err := terminalize(); err != nil {
			return err
		}
	}

	var rehydrate []DecisionRecord
	for _, record := range pending {
		if active[record.RunID] {
			rehydrate = append(rehydrate, record)
		}
	}
	return refresh(rehydrate)
}

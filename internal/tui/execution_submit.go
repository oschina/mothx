package tui

import (
	"context"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
)

// submitAgentOperation routes a non-prompt execution (compaction or an ESM
// continuation) through the shared SubmissionCoordinator and execution
// admission. Ordering, admission, and completion stay in the shared Runtime;
// the runner is a thin adapter hook that hands the operation's event stream to
// the UI and blocks until the operation completes, so a queued prompt can never
// run concurrently with it.
func (a *App) submitAgentOperation(runID string, compacting bool, run func(ctx context.Context, eventCh chan<- agent.Event) error) error {
	if err := a.ensureRuntime(); err != nil {
		return err
	}
	coordinator := a.runtime.SubmissionCoordinator()
	if coordinator == nil {
		return agentruntime.ErrSubmissionClosed
	}
	sessionDir := a.getSessionDir()
	sessionID := a.currentSessionID()
	_, err := coordinator.Submit(context.Background(), runID, agentruntime.SubmitPolicy{QueueBehindLocal: true},
		func(ctx context.Context) (func(), error) {
			guard, acquireErr := agentruntime.AcquireExecutionAdmission(ctx, sessionDir, sessionID, agentruntime.ExecutionAdmissionOptions{})
			if acquireErr != nil {
				return nil, acquireErr
			}
			return guard.Release, nil
		},
		func(ctx context.Context) error {
			eventCh := make(chan agent.Event, 100)
			// Hand the stream to the UI on the main loop, then run the operation
			// to completion. The coordinator holds the admission lease for the
			// whole operation, so the next submission only starts afterwards.
			// The runner owns closing the stream when the operation is done.
			a.notifyAsync(agentStreamStartMsg{eventCh: eventCh, compacting: compacting})
			return run(ctx, eventCh)
		})
	return err
}

// forwardAgentEvents forwards an agent event stream to the UI channel until the
// agent run finishes. Agent.Run/RunWithUserMessage return their channel
// immediately; the operation only completes when that channel closes.
func forwardAgentEvents(ctx context.Context, events <-chan agent.Event, out chan<- agent.Event) error {
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return nil
			}
			select {
			case out <- event:
			case <-ctx.Done():
				return ctx.Err()
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

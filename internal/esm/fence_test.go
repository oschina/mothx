package esm

import (
	"context"
	"errors"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/session"
)

func TestRuntimeFenceRejectsWritesAfterLeaseRelease(t *testing.T) {
	store, sessionID := newRuntimeTestStore(t)
	ctx := context.Background()
	obj, err := store.Create(ctx, sessionID, "finish the objective")
	if err != nil {
		t.Fatal(err)
	}
	release, err := agentruntime.AcquireExecutionSubmission(ctx, store.sessionDir, sessionID, "esm-fence-run", true)
	if err != nil {
		t.Fatal(err)
	}
	fencedCtx := withRuntimeFence(ctx, store.sessionDir, obj)
	if _, err := store.SetPhase(fencedCtx, sessionID, PhaseWorker); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	if _, err := store.RecordWorkerProgress(fencedCtx, sessionID, "stale progress", []string{"stale work"}); !errors.Is(err, session.ErrRuntimeLeaseLost) {
		t.Fatalf("RecordWorkerProgress error = %v, want ErrRuntimeLeaseLost", err)
	}
}

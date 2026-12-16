package agentruntime

import (
	"context"
	"testing"
	"time"
)

func TestStaleLeaseLostWatcherDoesNotKillSuccessorRun(t *testing.T) {
	var runtime ExecutionRuntime
	ctx1, err := runtime.Begin(context.Background(), "run-old")
	if err != nil {
		t.Fatal(err)
	}
	_ = ctx1
	runtime.mu.Lock()
	oldDone := runtime.done
	runtime.mu.Unlock()

	lost := make(chan struct{})
	runtime.watchLeaseLost("run-old", oldDone, lost)

	// Complete the old run and start a successor before the released lease's
	// lost signal is observed.
	if _, err := runtime.finishInMemory("run-old", RunStateCompleted, false); err != nil {
		t.Fatal(err)
	}
	ctx2, err := runtime.Begin(context.Background(), "run-new")
	if err != nil {
		t.Fatal(err)
	}
	close(lost)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		runtime.mu.Lock()
		active := runtime.activeLocked("run-new")
		runtime.mu.Unlock()
		if !active {
			t.Fatalf("stale watcher killed successor run (ctx err %v)", ctx2.Err())
		}
		if ctx2.Err() != nil {
			t.Fatalf("stale watcher canceled successor context: %v", ctx2.Err())
		}
		time.Sleep(10 * time.Millisecond)
		// Stop once the watcher had a chance to run.
		if time.Since(time.Now()) < 0 {
			break
		}
	}
	runtime.Cancel()
	_, _ = runtime.finishInMemory("run-new", RunStateCancelled, true)
}

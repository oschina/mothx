package esm

import (
	"context"
	"errors"
	"sync"

	"github.com/oschina/mothx/internal/dao"
	"github.com/oschina/mothx/internal/session"
)

type runtimeFenceContextKey struct{}

// runtimeFence pins one ESM role to the objective revision and execution lease
// it started with. It is internal Runtime authority, never client input.
type runtimeFence struct {
	mu            sync.Mutex
	sessionDir    string
	sessionID     string
	esmID         string
	revision      int64
	lease         *session.RuntimeLeaseBinding
	validateLease bool
}

func withRuntimeFence(ctx context.Context, sessionDir string, obj *Objective) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if obj == nil {
		return ctx
	}
	_, validateLease := session.CurrentRuntimeLeaseBinding(sessionDir, obj.SessionID)
	return context.WithValue(ctx, runtimeFenceContextKey{}, &runtimeFence{
		sessionDir:    sessionDir,
		sessionID:     obj.SessionID,
		esmID:         obj.ESMID,
		revision:      obj.Revision,
		validateLease: validateLease,
	})
}

func runtimeFenceFromContext(ctx context.Context) *runtimeFence {
	if ctx == nil {
		return nil
	}
	fence, _ := ctx.Value(runtimeFenceContextKey{}).(*runtimeFence)
	return fence
}

// validateRuntimeFenceTx runs inside the same transaction as the objective
// write. A missing fence is the cold/manual path used by controls and tests.
func validateRuntimeFenceTx(ctx context.Context, executor dao.Executor, obj *Objective) error {
	fence := runtimeFenceFromContext(ctx)
	if fence == nil || obj == nil {
		return nil
	}
	if obj.SessionID != fence.sessionID || obj.ESMID != fence.esmID || obj.Revision != fence.revision {
		return ErrObjectiveChanged
	}
	if !fence.validateLease {
		return nil
	}
	var tx *dao.Tx
	switch value := executor.(type) {
	case *dao.Tx:
		tx = value
	case dao.Tx:
		copy := value
		tx = &copy
	}
	if tx == nil {
		return errors.New("esm runtime fence requires a transaction")
	}
	if err := session.ValidateRuntimeLeaseInTx(ctx, tx, fence.sessionDir, fence.sessionID); err != nil {
		return err
	}
	binding, ok := session.CurrentRuntimeLeaseBinding(fence.sessionDir, fence.sessionID)
	if !ok {
		return session.ErrRuntimeLeaseLost
	}
	fence.mu.Lock()
	defer fence.mu.Unlock()
	if fence.lease == nil {
		copy := binding
		fence.lease = &copy
		return nil
	}
	previous := *fence.lease
	if previous.OwnerInstanceID != binding.OwnerInstanceID || previous.TokenHash != binding.TokenHash || previous.Epoch != binding.Epoch {
		return session.ErrRuntimeLeaseLost
	}
	return nil
}

package agent

import (
	"context"
	"encoding/json"
	"sync/atomic"

	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

// ShellView carries only display coordinates. The source remains in the original call.
type ShellView struct {
	Dialect string
	Rows    []ShellRow
}
type ShellRow struct {
	ID         string
	Start, End int
}

type ExecutionBlock struct {
	Start       int    `json:"start,omitempty"`
	End         int    `json:"end,omitempty"`
	Feature     string `json:"feature,omitempty"`
	Reason      string `json:"reason"`
	OperationID string `json:"operationId,omitempty"`
	EffectID    string `json:"effectId,omitempty"`
	Recovery    string `json:"recovery"`
	Executed    bool   `json:"executed"`
}

// ShellAnalysis is owned by Runtime and scoped to one invocation.
type ShellAnalysis interface {
	Display() ShellView
	Approval(sandbox.Sandbox, []string) BashDecision
}
type ShellAnalyzer func(source, dialect string) ShellAnalysis

type shellCallKey struct{}
type shellCall struct {
	source      string
	interpreter tools.ShellInterpreter
	analysis    ShellAnalysis
	block       atomic.Pointer[ExecutionBlock]
	policy      string
	argsHash    string
}

func shellFromContext(ctx context.Context) *shellCall {
	if ctx == nil {
		return nil
	}
	call, _ := ctx.Value(shellCallKey{}).(*shellCall)
	return call
}

func (a *Agent) prepareShell(ctx context.Context, args map[string]any) (context.Context, *shellCall) {
	source, _ := bashCommandArg(args)
	interpreter := tools.ResolveShell(a.approvalSandbox())
	call := &shellCall{
		policy: a.ApprovalPolicyDigest(), argsHash: tools.ExternalArgsHash(args),
		source: source, interpreter: interpreter,
		analysis: a.config.AnalyzeShell(source, interpreter.Dialect),
	}
	return context.WithValue(ctx, shellCallKey{}, call), call
}

func (call *shellCall) display() *ShellView {
	if call == nil {
		return nil
	}
	view := call.analysis.Display()
	return &view
}

func (call *shellCall) blocked(reason, recovery string) *ExecutionBlock {
	if call == nil {
		return nil
	}
	if block := call.block.Load(); block != nil {
		return block
	}
	return &ExecutionBlock{Reason: reason, Recovery: recovery}
}

func (block *ExecutionBlock) feedback(reason string) string {
	if block == nil {
		return reason
	}
	data, _ := json.Marshal(block)
	return reason + "\n[execution_block] " + string(data)
}

// The DecisionService invokes this receiver only after a denial is committed.
func (a *Agent) ShellBlockReceiver(ctx context.Context, id string) func(ExecutionBlock) {
	a.approvalMu.Lock()
	if pending := a.pendingApprovals[id]; pending.ctx != nil {
		ctx = pending.ctx
	}
	a.approvalMu.Unlock()
	call := shellFromContext(ctx)
	if call == nil {
		return nil
	}
	return func(block ExecutionBlock) { call.block.CompareAndSwap(nil, &block) }
}

func (call *shellCall) valid(a *Agent, args map[string]any) bool {
	return call.interpreter == tools.ResolveShell(a.approvalSandbox()) &&
		call.policy != "" && call.policy == a.ApprovalPolicyDigest() &&
		call.argsHash != "" && call.argsHash == tools.ExternalArgsHash(args)
}

package agent

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/oschina/mothx/internal/provider"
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
	Start       int            `json:"start,omitempty"`
	End         int            `json:"end,omitempty"`
	Feature     string         `json:"feature,omitempty"`
	Reason      string         `json:"reason"`
	OperationID string         `json:"operationId,omitempty"`
	EffectID    string         `json:"effectId,omitempty"`
	Recovery    string         `json:"recovery"`
	Executed    bool           `json:"executed"`
	Plan        *ShellRecovery `json:"plan,omitempty"`
}

// ShellRecovery describes unexecuted source spans. It carries no commands or grants.
type ShellRecovery struct {
	Segment   int         `json:"segment,omitempty"`
	Total     int         `json:"total"`
	Truncated bool        `json:"truncated,omitempty"`
	Steps     []ShellStep `json:"steps"`
}

type ShellStep struct {
	Segment     int    `json:"segment"`
	OperationID string `json:"operationId"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	PipelineID  string `json:"pipelineId,omitempty"`
	Stage       int    `json:"stage,omitempty"`
	InputID     string `json:"inputOperationId,omitempty"`
	Connector   string `json:"connector,omitempty"`
	ConditionOn string `json:"conditionOn,omitempty"`
	CwdFrom     string `json:"cwdFrom,omitempty"`
	EnvFrom     string `json:"envFrom,omitempty"`
	Nested      bool   `json:"nested,omitempty"`
	Background  bool   `json:"background,omitempty"`
}

// ShellAnalysis is owned by Runtime and scoped to one invocation.
type ShellAnalysis interface {
	Display() ShellView
	Approval(sandbox.Sandbox, []string) BashDecision
	DescribeBlock(*ExecutionBlock) *ExecutionBlock
}
type ShellAnalyzer func(source, dialect string) ShellAnalysis

type shellCallKey struct{}
type approvalBlocksKey struct{}
type mcpBlockKey struct{}
type mcpFingerprint struct{ tool, policy, argsHash string }
type shellFingerprint struct {
	interpreter               tools.ShellInterpreter
	policy, argsHash, workDir string
}

// Limit duplicate denials to the current intent. A new run or user message
// always goes through normal policy and approval again.
func withApprovalBlocks(ctx context.Context) context.Context {
	return context.WithValue(ctx, approvalBlocksKey{}, new(sync.Map))
}

func resetApprovalBlocks(ctx context.Context, msg provider.Message) {
	if msg.Role == "user" && !msg.SystemInjected {
		if denied, ok := ctx.Value(approvalBlocksKey{}).(*sync.Map); ok {
			denied.Clear()
		}
	}
}

type shellCall struct {
	source      string
	interpreter tools.ShellInterpreter
	analysis    ShellAnalysis
	block       atomic.Pointer[ExecutionBlock]
	policy      string
	argsHash    string
	denials     *sync.Map
	fingerprint shellFingerprint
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
	if call.policy != "" && call.argsHash != "" {
		call.denials, _ = ctx.Value(approvalBlocksKey{}).(*sync.Map)
		call.fingerprint = shellFingerprint{interpreter, call.policy, call.argsHash, a.registry.GetWorkDir()}
	}
	return context.WithValue(ctx, shellCallKey{}, call), call
}

func (call *shellCall) repeatedDenial() bool {
	if call == nil || call.denials == nil {
		return false
	}
	_, denied := call.denials.Load(call.fingerprint)
	return denied
}

func (call *shellCall) describe(block *ExecutionBlock) *ExecutionBlock {
	if call == nil || block == nil {
		return block
	}
	return call.analysis.DescribeBlock(block)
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
	return reason + "\nNo step ran. Do not retry unchanged or bypass the block. Check dependencies and continue independent, authorized work in a new call.\n[execution_block] " + string(data)
}

// RecordShellResult stores trusted coordinates separately from tool-controlled text.
func RecordShellResult(message *provider.Message, dialect string, block *ExecutionBlock) {
	if message.ToolName != "bash" {
		return
	}
	message.ShellDialect = dialect
	if message.IsError && block != nil {
		message.ExecutionBlock, _ = json.Marshal(block)
	}
}

func RecordedExecutionBlock(message provider.Message) *ExecutionBlock {
	if message.Role != "toolResult" || message.ToolName != "bash" || !message.IsError || len(message.ExecutionBlock) == 0 {
		return nil
	}
	var block ExecutionBlock
	if json.Unmarshal(message.ExecutionBlock, &block) != nil || block.Executed || block.Reason == "" {
		return nil
	}
	return &block
}

// The DecisionService invokes this receiver only after a denial is committed.
func (a *Agent) ApprovalBlockReceiver(ctx context.Context, id string) func(ExecutionBlock) {
	a.approvalMu.Lock()
	if pending := a.pendingApprovals[id]; pending.ctx != nil {
		ctx = pending.ctx
	}
	a.approvalMu.Unlock()
	if failed, ok := ctx.Value(mcpBlockKey{}).(*atomic.Bool); ok {
		return func(block ExecutionBlock) {
			failed.Store(block.Reason == "review_invalid" || block.Reason == "review_timeout")
		}
	}
	call := shellFromContext(ctx)
	if call == nil {
		return nil
	}
	return func(block ExecutionBlock) {
		if call.block.CompareAndSwap(nil, &block) && call.denials != nil && (block.Reason == "authorization_missing" || block.Reason == "policy_prohibited") {
			call.denials.Store(call.fingerprint, struct{}{})
		}
	}
}

func (call *shellCall) valid(a *Agent, args map[string]any) bool {
	return call.interpreter == tools.ResolveShell(a.approvalSandbox()) &&
		call.policy != "" && call.policy == a.ApprovalPolicyDigest() &&
		call.argsHash != "" && call.argsHash == tools.ExternalArgsHash(args)
}

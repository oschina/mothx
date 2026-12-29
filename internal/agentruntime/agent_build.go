package agentruntime

import (
	"context"
	"fmt"
	"strings"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

// AgentBuildOptions are per-run inputs supplied by an adapter after Runtime has
// resolved its source, policy, session resources, and effective mode.
type AgentBuildOptions struct {
	ID                     agentpkg.AgentID
	ParentID               agentpkg.AgentID
	Provider               provider.Provider
	ProviderName           string
	Model                  *provider.Model
	Settings               *config.Settings
	Allow                  *config.AllowConfig
	Mode                   string
	ToolExecutionMode      string
	MaxToolConcurrency     int
	ExtraContext           string
	RuleContent            string
	ThinkingLevel          provider.ThinkingLevel
	SandboxMgr             *sandbox.Manager
	SandboxEnabled         *bool
	AdmittedPolicy         *PolicySnapshot
	ValidateExternalPath   func(string) error
	MaxTokens              int
	MaxTokensSet           bool
	MaxTokensUserSet       bool
	MultiAgent             bool
	Workflows              bool
	ApprovalHandler        func(string, string, map[string]any) bool
	ApprovalForAgent       func(context.Context, *agent.Agent, string, string, map[string]any) bool
	ApprovalDecisionLookup func(string, string, map[string]any) (bool, bool)
	MaxIterations          int
	ContextPressure        float64
	BudgetPressure         float64
	// IterationBudget overrides the Runtime-resolved iteration-budget policy for
	// this build. The zero value uses the policy resolved by the SessionRuntime
	// (source-aware defaults); only a conversational lead receives renewal.
	IterationBudget      agent.IterationBudgetPolicy
	BeforeToolCall       func(agent.BeforeToolCallContext) *agent.ToolCallBlockResult
	BeforeToolExecute    func(agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult
	AfterToolCall        func(agent.AfterToolCallContext) *agent.ToolCallResult
	GetSteeringMessages  func() []provider.Message
	ConversationTurnID   string
	IntentID             string
	RunID                string
	ConversationTurn     bool
	RuntimeOwnsTurnEnd   bool
	RuntimeOwnsUserEntry bool
	UserEntryID          string
	// SyntheticContinuation starts a Runtime-owned continuation without a user
	// submission. Its seed message is system-injected context, not a fake user
	// entry, so the build must not reserve a run user-entry ID.
	SyntheticContinuation bool
	// AuxiliaryRole marks a build that is not the session's conversational lead
	// even though it runs on the session's own manager (the legacy knowledge
	// librarian query bridge). Such a build never receives the team member
	// mailbox hooks: it must not wait for the session's members nor consume
	// member notifications that belong to the lead.
	AuxiliaryRole bool
	// MinimalContext omits Runtime-owned project context, rules, and expert
	// identity for a narrowly-scoped transient role. The title subagent uses it
	// so its prompt contains only its role instructions, the bounded
	// conversation, and its restricted tool set.
	MinimalContext bool
	submissionTool string
	// OnTitle, when set, is invoked after the Runtime persists an
	// automatically generated session title. The title is already durable when
	// the hook runs; adapters may use it only to project (for example publish a
	// title-updated notification).
	OnTitle func(string)
}

// AgentBuildOptionsFromConfig converts the legacy Agent.Config shape used by
// provider-specific drivers into Runtime-owned build inputs.
func AgentBuildOptionsFromConfig(cfg agent.Config) AgentBuildOptions {
	return AgentBuildOptions{
		ID: cfg.ID, ParentID: cfg.ParentID, Provider: cfg.Provider, ProviderName: cfg.Vendor,
		Model: cfg.Model, Settings: cfg.Settings, Allow: cfg.Allow, Mode: cfg.Mode,
		RuleContent: cfg.RuleContent, ExtraContext: cfg.ExtraContext,
		ThinkingLevel: cfg.ThinkingLevel, MaxTokens: cfg.MaxTokens, MaxTokensSet: cfg.MaxTokensUserSet, MaxTokensUserSet: cfg.MaxTokensUserSet,
		MultiAgent: cfg.MultiAgent, Workflows: cfg.Workflows,
		ConversationTurnID: cfg.ConversationTurnID, IntentID: cfg.IntentID, RunID: cfg.RunID,
		ConversationTurn:     cfg.ConversationTurn,
		RuntimeOwnsTurnEnd:   cfg.RuntimeOwnsTurnEnd,
		RuntimeOwnsUserEntry: cfg.RuntimeOwnsUserEntry, UserEntryID: cfg.UserEntryID,
		ApprovalHandler: cfg.ApprovalHandler, ApprovalDecisionLookup: cfg.ApprovalDecisionLookup,
		OnTitle: cfg.OnTitle,
	}
}

// This preserves adapter-selected session tools and MCP clients while keeping
// provider/config/sandbox/context assembly out of adapters.
func (r *SessionRuntime) BuildAgent(opts AgentBuildOptions) (*agent.Agent, error) {
	if err := r.ensureOpen(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	registry := r.Registry
	manager := r.Manager
	policyBudget := r.Policy.IterationBudget
	if opts.Provider == nil {
		opts.Provider = r.Provider
	}
	if opts.ProviderName == "" {
		opts.ProviderName = r.ProviderName
	}
	if opts.Model == nil {
		opts.Model = r.Model
	}
	if opts.Mode == "" {
		opts.Mode = r.Mode
	}
	if opts.ThinkingLevel == "" {
		opts.ThinkingLevel = r.ThinkingLevel
	}
	r.mu.RUnlock()
	// The source/mode policy is the single owner of the budget defaults; a build
	// may still override it explicitly.
	if opts.IterationBudget == (agent.IterationBudgetPolicy{}) {
		opts.IterationBudget = policyBudget
	}
	return r.buildAgent(registry, manager, opts, true)
}

// BuildTransientAgent constructs a non-persisted agent over an adapter-provided
// registry. It is intended for temporary side queries such as TUI /btw. The
// shared Runtime still supplies provider-independent context and sandbox
// defaults, while the adapter retains ownership of the temporary registry.
func (r *SessionRuntime) BuildTransientAgent(registry *tools.Registry, opts AgentBuildOptions) (*agent.Agent, error) {
	if err := r.ensureOpen(); err != nil {
		return nil, err
	}
	if registry == nil {
		return nil, fmt.Errorf("transient agent registry is required")
	}
	return r.buildAgent(registry, nil, opts, false)
}

func (r *SessionRuntime) buildAgent(registry *tools.Registry, manager *session.Manager, opts AgentBuildOptions, sessionBuild bool) (*agent.Agent, error) {
	if registry == nil {
		return nil, fmt.Errorf("agent runtime registry is required")
	}
	if opts.Provider == nil || opts.Model == nil {
		return nil, fmt.Errorf("agent provider and model are required")
	}
	if opts.ConversationTurn && opts.RuntimeOwnsTurnEnd && opts.RunID != "" && !opts.SyntheticContinuation {
		opts.RuntimeOwnsUserEntry = true
		if opts.UserEntryID == "" {
			opts.UserEntryID = session.RunUserEntryID(opts.RunID)
		}
	}
	r.mu.RLock()
	runtimeSource := r.Source
	endless := r.endless
	sandboxMgr := r.SandboxMgr
	if opts.SandboxMgr != nil {
		sandboxMgr = opts.SandboxMgr
	}
	sandboxEnabled := r.SandboxEnabled || opts.SandboxEnabled != nil && *opts.SandboxEnabled
	currentSandbox := registry.GetSandbox()
	resourceSettings := r.resourceSettings
	extraContext := r.ExtraContext
	ruleContent := r.RuleContent
	expertBinding := r.Expert
	mailbox := r.Mailbox
	r.mu.RUnlock()
	if opts.MinimalContext {
		// A minimal transient role must not inherit the session's project rules,
		// active-skill context, or expert identity. Its own ExtraContext is the
		// complete role instruction supplied by the Runtime owner.
		extraContext = ""
		ruleContent = ""
		expertBinding = nil
	}
	expertIdentity, expertRoster := projectExpertBuild(expertBinding, &opts)
	// Only the session's conversational lead owns the team mailbox. Transient
	// builds (side questions, knowledge-base indexing) pass a nil session
	// manager, and auxiliary roles built over the session manager opt out, so
	// neither blocks on the session's members nor consumes member notifications
	// that belong to the lead. Every session drains member notifications; only a
	// bound expert team or an interactive source holds its run open for members
	// (a headless/automated run must not wait unattended).
	teamBound := expertBinding != nil && expertBinding.Team
	steeringMessages := opts.GetSteeringMessages
	var followUpMessages func(context.Context) []provider.Message
	if manager != nil && !opts.AuxiliaryRole {
		steeringMessages = composeSteering(mailbox, opts.GetSteeringMessages)
		if teamBound || runtimeSource.WaitsForMembers() {
			// A lead must not end its run (and cancel the members it is still
			// waiting for) just because a turn produced no tool calls: the follow-up
			// hook waits for members and keeps adapter steering responsive while it
			// waits.
			followUpMessages = agent.ComposeFollowUps(mailbox, opts.GetSteeringMessages)
		}
	}
	settings := opts.Settings
	var admission *admittedPolicy
	if opts.AdmittedPolicy != nil {
		admission = opts.AdmittedPolicy.admission
		if admission == nil || admission.runtime != r || admission.session != manager || admission.registry != registry ||
			admission.runID != opts.RunID || admission.directory != registry.GetWorkDir() || !admission.used.CompareAndSwap(false, true) {
			return nil, fmt.Errorf("invalid or already consumed run policy")
		}
		settings, opts.Allow = &admission.settings, admission.allow
		if sessionBuild && opts.ParentID == "" && !opts.AuxiliaryRole && !opts.MinimalContext && !opts.SyntheticContinuation {
			registry = registry.WithMediaReader(admission.mediaReader)
		}
	}
	if settings == nil {
		settings = resourceSettings
	}
	if settings == nil {
		settings = config.DefaultSettings()
	}
	// The persisted session manager is Runtime-owned. Keep the agent's settings
	// aligned with that manager so descendants created through AgentManager
	// inherit the same session database instead of silently falling back to the
	// machine-global default directory.
	settingsValue := *settings
	if manager != nil && manager.GetSessionDir() != "" {
		settingsValue.SessionDir = manager.GetSessionDir()
	}
	settings = &settingsValue
	if opts.ExtraContext != "" {
		extraContext = opts.ExtraContext
	}
	if opts.RuleContent != "" {
		ruleContent = opts.RuleContent
	}
	toolExecutionMode := opts.ToolExecutionMode
	maxToolConcurrency := opts.MaxToolConcurrency
	if toolExecutionMode == "" {
		toolExecutionMode = settings.ToolExecution.EffectiveMode()
	}
	if maxToolConcurrency <= 0 {
		maxToolConcurrency = settings.ToolExecution.EffectiveMaxConcurrency()
	}
	policy, err := r.resolvedExecutionPolicy(settings.DefaultMode)
	if err != nil {
		return nil, err
	}
	// Resolve the effective mode at the shared construction boundary. Adapters
	// may pass a requested mode, but a persisted source policy (for example a
	// channel-bound forced-yolo session) must determine the actual Agent config
	// before its prompt and tool set are frozen.
	mode, err := policy.ResolveMode("", opts.Mode)
	if err != nil {
		return nil, err
	}
	if mode == ModeOS && expertBinding != nil && expertBinding.Team {
		return nil, fmt.Errorf("OS mode only supports bash and cannot run an expert team")
	}
	var backend sandbox.Sandbox
	var sandboxErr error
	if admission != nil {
		if mode != admission.mode || admission.backend == nil {
			return nil, fmt.Errorf("run policy no longer matches the execution mode or sandbox")
		}
		backend, sandboxErr = admission.backend, admission.failure
	} else {
		for _, name := range []string{"bash", "read", "write", "edit", "insert", "ls", "find", "grep", tools.ContainerTestName, tools.ReadinessToolName} {
			if _, ok := registry.Get(name); ok {
				backend, sandboxErr = r.resolveRunSandbox(mode, registry.GetWorkDir(), settings, sandboxMgr, currentSandbox, sandboxEnabled)
				break
			}
		}
	}
	policySnapshot, snapshotErr := policy.BuildPolicySnapshot(PolicySnapshotOptions{
		RequestedMode: opts.Mode, DefaultMode: settings.DefaultMode, WorkDir: registry.GetWorkDir(),
		Settings: settings, Registry: registry, Backend: backend, SandboxErr: sandboxErr,
	})
	if snapshotErr != nil {
		return nil, snapshotErr
	}
	if policySnapshot.Mode != mode {
		return nil, fmt.Errorf("resolved policy mode %q disagrees with construction mode %q", policySnapshot.Mode, mode)
	}
	beforeToolCall := beforeToolCallForPolicy(policy, opts.BeforeToolCall)
	beforeToolExecute := beforeToolExecuteForRuntime(r)
	if opts.BeforeToolExecute != nil {
		beforeToolExecute = composeBeforeToolExecute(beforeToolExecute, opts.BeforeToolExecute)
	}
	maxTokens := agent.ResolveMaxTokens(opts.Model)
	if opts.MaxTokensSet {
		maxTokens = opts.MaxTokens
	}
	// Iteration budget renewal is a lead-only capability. Transient builds (side
	// questions, knowledge indexing) and auxiliary roles never receive it, and
	// the extend_budget tool is registered on the shared registry only for a lead
	// so sub-agents built from their own factory registries cannot reach it.
	budgetPolicy := agent.IterationBudgetPolicy{}
	lead := sessionBuild && !opts.AuxiliaryRole && opts.ParentID == ""
	if lead {
		budgetPolicy = ResolveIterationBudget(opts.IterationBudget, opts.MaxIterations)
		if endless {
			opts.MaxIterations = -1
			registry.Remove(agent.IterationBudgetToolName)
		} else if budgetPolicy.Enabled() {
			registry.Register(agent.NewExtendBudgetTool())
		}
	}
	// Conversation-title generation is Runtime-owned because only this boundary
	// knows both the resolved provider and the durable session. DeepSeek
	// endpoints can return a title inside the first model response; when one is
	// persisted, the adapter callback is merely a projection hook.
	requestTitle := false
	var persistTitle func(string)
	if manager != nil && opts.ParentID == "" && !opts.AuxiliaryRole && !opts.SyntheticContinuation {
		if native, ok := opts.Provider.(provider.NativeTitleProvider); ok && native.SupportsNativeTitle() {
			if info, ok := manager.GetLatestSessionInfo(); !ok || strings.TrimSpace(info.Name) == "" {
				requestTitle = true
				persistTitle = func(title string) {
					title = strings.TrimSpace(title)
					if title == "" {
						return
					}
					if info, ok := manager.GetLatestSessionInfo(); ok && strings.TrimSpace(info.Name) != "" {
						return
					}
					if _, err := manager.AppendSessionTitle(title, "auto"); err != nil {
						// Title generation is best-effort. Shared Runtime code may run
						// behind a terminal UI, so persistence diagnostics must not be
						// written to the process log and corrupt its managed output.
						return
					}
					if opts.OnTitle != nil {
						opts.OnTitle(title)
					}
				}
			}
		}
	}
	loop := agent.AgentLoopConfig{
		ApprovalForAgent: opts.ApprovalForAgent,
		BashApproval:     sandboxBashApproval,
		RunSandbox:       backend, SandboxError: sandboxErr,
		Config: agent.Config{
			ID: opts.ID, ParentID: opts.ParentID, Provider: opts.Provider, Vendor: opts.ProviderName, Model: opts.Model, Mode: mode,
			ThinkingLevel: opts.ThinkingLevel, MaxTokens: maxTokens, MaxTokensUserSet: opts.MaxTokensUserSet,
			SandboxMgr: sandboxMgr, Settings: settings, Allow: opts.Allow, Session: manager,
			ExtraContext: extraContext, RuleContent: ruleContent,
			ExpertIdentity: expertIdentity, ExpertRoster: expertRoster,
			CompactionSettings: agent.CompactionSettingsFromConfig(settings.Compaction),
			ApprovalHandler:    opts.ApprovalHandler, ApprovalDecisionLookup: opts.ApprovalDecisionLookup, MultiAgent: opts.MultiAgent,
			Workflows:          opts.Workflows,
			ConversationTurnID: opts.ConversationTurnID, IntentID: opts.IntentID, RunID: opts.RunID,
			ConversationTurn:     opts.ConversationTurn,
			RuntimeOwnsTurnEnd:   opts.RuntimeOwnsTurnEnd,
			RuntimeOwnsUserEntry: opts.RuntimeOwnsUserEntry, UserEntryID: opts.UserEntryID,
			RequestTitle: requestTitle, OnTitle: persistTitle,
		},
		ToolExecutionMode: toolExecutionMode, MaxToolConcurrency: maxToolConcurrency,
		MaxIterations: opts.MaxIterations, ContextPressureThreshold: opts.ContextPressure,
		BudgetPressureThreshold: opts.BudgetPressure, IterationBudget: budgetPolicy,
		BeforeToolCall: beforeToolCall, BeforeToolExecute: beforeToolExecute,
		AfterToolCall:       opts.AfterToolCall,
		GetSteeringMessages: steeringMessages,
		GetFollowUpMessages: followUpMessages,
		ForcedMode:          policy.ForcedMode(),
	}
	if lead && !opts.MinimalContext && !opts.SyntheticContinuation && policySnapshot.supportsExternalReview() {
		if manager != nil {
			loop.Readiness = policySnapshot.Tools.Readiness
			loop.Container = policySnapshot.Tools.Container
		}
		loop.ValidateExternalPath = opts.ValidateExternalPath
		if loop.ValidateExternalPath == nil && (policy.Source == SourceCLI || policy.Source == SourceTUI) {
			loop.ValidateExternalPath = func(string) error { return nil }
		}
	}
	if !opts.AuxiliaryRole {
		loop.PlanningRequest = planningRequest
	}
	if opts.submissionTool != "" {
		submission, _ := registry.Get(reviewToolName)
		inspection, _ := registry.Get(reviewInspectionName)
		_, validSubmission := submission.(*reviewTool)
		_, validInspection := inspection.(*reviewInspectionTool)
		if !opts.MinimalContext || !opts.AuxiliaryRole || manager != nil || opts.submissionTool != reviewToolName || len(registry.All()) != 2 || !validSubmission || !validInspection {
			return nil, fmt.Errorf("isolated review requires only private inspection and submission tools")
		}
		loop.RequireSingleSubmission(reviewToolName, reviewInspectionName)
	}
	return agent.NewWithLoopConfig(loop, registry), nil
}

func composeBeforeToolExecute(first, second func(agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult) func(agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return func(ctx agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
		if result := first(ctx); result != nil && result.Block {
			return result
		}
		return second(ctx)
	}
}

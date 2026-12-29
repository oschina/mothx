package agent

import (
	"os"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/config"
	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/platform"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
)

// AgentFactory creates Agent instances with consistent configuration.
type AgentFactory struct {
	provider                 provider.Provider
	providerName             string
	model                    *provider.Model
	settings                 *config.Settings
	allow                    *config.AllowConfig
	sandboxMgr               *sandbox.Manager
	extraContext             string
	extraContextProvider     func() string
	ruleContent              string
	skillsMgr                *skills.Manager
	compactionSettings       ctxpkg.CompactionSettings
	approvalHandler          func(toolCallID, toolName string, args map[string]any) bool
	multiAgentEnabled        bool
	workflowsEnabled         bool
	toolExecutionMode        string
	maxToolConcurrency       int
	beforeToolCall           func(ctx BeforeToolCallContext) *ToolCallBlockResult
	beforeToolCallUnattended func(ctx BeforeToolCallContext) *ToolCallBlockResult
	beforeToolExecute        func(ctx BeforeToolExecuteContext) *ToolCallBlockResult
	forcedMode               string
	resolveSandbox           func(string, string, *config.Settings, sandbox.Level) (sandbox.Sandbox, error)
	parentSandbox            sandbox.Sandbox
	parentMode               string
	parentSandboxError       error
	planningRequest          PlanningResolver
	bashApproval             BashApprovalPolicy
	analyzeShell             ShellAnalyzer
	resolveMode              func(manager *session.Manager, requestedMode string) (string, error)
	beforeToolCallForSession func(manager *session.Manager) func(ctx BeforeToolCallContext) *ToolCallBlockResult
	expertIdentity           string
	expertRoster             string
	// manager and memberMailbox are installed by AgentManager during shared
	// Runtime assembly. They are used only for manager-created top-level
	// agents (for example an ESM worker continuation), never for child agents.
	manager       *AgentManager
	memberMailbox *MemberMailbox
	// memberWaitEnabled records whether this manager's lead may hold its run open
	// for still-running members (a bound expert team). Sessions without a team
	// still receive member notifications through the steering drain, but their
	// runs may end while members are running: unattended entry points must not
	// inherit a multi-minute wait. Installed by AgentManager during assembly.
	memberWaitEnabled bool
}

// NewAgentFactory creates a factory with shared configuration.
func NewAgentFactory(
	provider provider.Provider,
	model *provider.Model,
	settings *config.Settings,
	sandboxMgr *sandbox.Manager,
	extraContext string,
	ruleContent string,
	skillsMgr *skills.Manager,
	compactionSettings ctxpkg.CompactionSettings,
	approvalHandler func(toolCallID, toolName string, args map[string]any) bool,
) *AgentFactory {
	return NewAgentFactoryWithOptions(provider, model, settings, sandboxMgr, extraContext, ruleContent, skillsMgr, compactionSettings, approvalHandler, AgentFactoryOptions{
		MultiAgentEnabled: true,
	})
}

// AgentFactoryOptions configures AgentFactory behavior.
type AgentFactoryOptions struct {
	MultiAgentEnabled        bool
	WorkflowsEnabled         bool
	ProviderName             string
	Allow                    *config.AllowConfig
	BeforeToolCall           func(ctx BeforeToolCallContext) *ToolCallBlockResult
	BeforeToolCallUnattended func(ctx BeforeToolCallContext) *ToolCallBlockResult
	BeforeToolExecute        func(ctx BeforeToolExecuteContext) *ToolCallBlockResult
	ForcedMode               string
	ResolveSandbox           func(string, string, *config.Settings, sandbox.Level) (sandbox.Sandbox, error)
	PlanningRequest          PlanningResolver
	BashApproval             BashApprovalPolicy
	AnalyzeShell             ShellAnalyzer
	ResolveMode              func(manager *session.Manager, requestedMode string) (string, error)
	BeforeToolCallForSession func(manager *session.Manager) func(ctx BeforeToolCallContext) *ToolCallBlockResult
	// ExpertIdentity/ExpertRoster are injected into main agents only
	// (ParentID == ""); sub-agents never receive the lead persona overlay.
	ExpertIdentity string
	ExpertRoster   string
	// ExtraContextProvider, when set, supplies the factory-level extra context at
	// build time. The Runtime uses it so manager-built top-level agents (ESM
	// workers, /agent agents, mailbox continuations) see mid-session context
	// changes without rebuilding the whole AgentManager.
	ExtraContextProvider func() string
}

// NewAgentFactoryWithOptions creates a factory with explicit behavior flags.
func NewAgentFactoryWithOptions(
	provider provider.Provider,
	model *provider.Model,
	settings *config.Settings,
	sandboxMgr *sandbox.Manager,
	extraContext string,
	ruleContent string,
	skillsMgr *skills.Manager,
	compactionSettings ctxpkg.CompactionSettings,
	approvalHandler func(toolCallID, toolName string, args map[string]any) bool,
	opts AgentFactoryOptions,
) *AgentFactory {
	allow := opts.Allow
	if allow == nil {
		allow = config.LoadAllow()
	}
	return &AgentFactory{
		provider:                 provider,
		providerName:             opts.ProviderName,
		model:                    model,
		settings:                 settings,
		allow:                    allow,
		sandboxMgr:               sandboxMgr,
		extraContext:             extraContext,
		extraContextProvider:     opts.ExtraContextProvider,
		ruleContent:              ruleContent,
		skillsMgr:                skillsMgr,
		compactionSettings:       compactionSettings,
		approvalHandler:          approvalHandler,
		multiAgentEnabled:        opts.MultiAgentEnabled,
		workflowsEnabled:         opts.WorkflowsEnabled,
		beforeToolCall:           opts.BeforeToolCall,
		beforeToolCallUnattended: opts.BeforeToolCallUnattended,
		beforeToolExecute:        opts.BeforeToolExecute,
		forcedMode:               opts.ForcedMode,
		resolveSandbox:           opts.ResolveSandbox,
		planningRequest:          opts.PlanningRequest,
		bashApproval:             opts.BashApproval,
		analyzeShell:             opts.AnalyzeShell,
		resolveMode:              opts.ResolveMode,
		beforeToolCallForSession: opts.BeforeToolCallForSession,
		expertIdentity:           opts.ExpertIdentity,
		expertRoster:             opts.ExpertRoster,
	}
}

// AgentOptions specifies per-agent overrides.
// WorktreeSpec requests an isolated worktree workspace for a child agent. The
// Runtime resolves it; internal/agent never runs git itself.
type WorktreeSpec struct {
	// Name is the requested worktree name (empty = derive one).
	Name string
	// Reuse returns an existing registered worktree with the same name instead
	// of creating a new one, so a workstream (for example an ESM objective's
	// roles) can share a single worktree.
	Reuse bool
	// Optional makes a failed resolution fall back to the inherited workspace
	// instead of failing the agent (for example ESM in a non-git directory).
	Optional     bool
	StartSandbox func(string) (sandbox.Sandbox, error) `json:"-"`
}

// WorktreeResolution is the Runtime-owned identity of a materialized worktree.
// AgentManager records it on the child options so a backend never has to infer
// a worktree from its directory.
type WorktreeResolution struct {
	ID             string
	Directory      string
	RepositoryRoot string
	BaseRevision   string
}

type AgentOptions struct {
	reviewParent *Agent
	ID           agentpkg.AgentID
	ParentID     agentpkg.AgentID
	// Member metadata is a display snapshot for a named expert-team child.
	// AgentFactory does not interpret it; AgentManager retains it alongside the
	// child lifecycle so adapters can project the same canonical identity.
	MemberID          string
	ExpertID          string
	MemberDisplayName string
	MemberEmoji       string
	MemberRole        string
	Mode              string
	Model             *provider.Model
	WorkDir           string
	Tools             []string // optional: tool filter
	// Worktree requests an isolated worktree workspace for this child agent.
	// The Runtime resolves it before construction and replaces WorkDir with the
	// materialized directory; internal/agent never runs git itself.
	Worktree *WorktreeSpec
	// WorktreeResolved is filled by AgentManager after a Runtime-owned provider
	// resolves Worktree. It is trusted construction metadata, unlike a
	// model-supplied WorkDir.
	WorktreeResolved *WorktreeResolution
	// ExcludeTools removes tools from the resolved child registry after the
	// standard mode/tool filtering. Used for children whose callers cannot answer
	// a tool's interactive contract (for example a blocking delegate child that
	// must not ask questions).
	ExcludeTools       []string
	SystemPromptExtra  string // extra context for this agent
	MaxIterations      int
	ToolExecutionMode  string
	MaxToolConcurrency int
	Session            *session.Manager
	IsSubAgent         bool                                                        // persist this agent outside the user-continuable session tables
	ApprovalHandler    func(toolCallID, toolName string, args map[string]any) bool // per-agent approval override
	// OwnsSessionMailbox opts an IsSubAgent role back into the session member
	// mailbox. The mailbox belongs to the conversational lead, so auxiliary roles
	// (ESM critic/audit/recovery) must not inherit it; a team-bound ESM worker
	// continuation is the session's lead in ESM mode and sets this explicitly.
	OwnsSessionMailbox bool
	// AuxiliaryRole marks an agent that is not the session's conversational lead
	// even though its shape matches one (a parentless, non-subagent run such as a
	// session-bound cron job). Auxiliary agents never drain or wait on the
	// session's members, and take precedence over OwnsSessionMailbox.
	AuxiliaryRole bool
	MultiAgent    *bool // optional prompt override
	Workflows     *bool // optional prompt override

}

func (factory *AgentFactory) sandboxForAgent(mode, directory string) (sandbox.Sandbox, error) {
	if factory.parentSandboxError != nil {
		return factory.parentSandbox, factory.parentSandboxError
	}
	if factory.resolveSandbox != nil {
		inherited := sandbox.LevelNone
		if factory.parentSandbox != nil {
			inherited = factory.parentSandbox.Level()
		} else if factory.parentMode == "agent" {
			inherited = sandbox.LevelStandard
		}
		return factory.resolveSandbox(mode, directory, factory.settings, inherited)
	}
	if factory.sandboxMgr != nil {
		return factory.sandboxMgr.GetActive(), nil
	}
	return nil, nil
}

// Create creates a new Agent with per-agent Registry.
// Each agent gets its own Registry (with its own workDir, sandbox, JobManager).
func (f *AgentFactory) Create(opts AgentOptions) agentpkg.Agent {
	workDir := opts.WorkDir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}

	// Determine session before mode and sandbox so Runtime policy can use
	// persisted identity for manager-created background agents.
	sess := opts.Session
	if sess == nil {
		sess = f.defaultSession(workDir, opts.IsSubAgent || opts.ParentID != "")
	}

	mode := opts.Mode
	if resolvedMode, err := f.resolveAgentMode(sess, mode); err == nil {
		mode = resolvedMode
	}
	if mode == "" {
		mode = config.DefaultExecutionMode
	}

	model := opts.Model
	if model == nil {
		model = f.model
		if sess != nil {
			if entry, ok := sess.GetLatestModelChange(); ok && entry.ModelID != "" && f.provider != nil {
				if persisted := f.provider.GetModel(entry.ModelID); persisted != nil {
					model = persisted
				}
			}
		}
	}

	maxIterations := opts.MaxIterations
	if maxIterations == 0 {
		maxIterations = 400
	}

	toolExecMode := opts.ToolExecutionMode
	if toolExecMode == "" {
		toolExecMode = "parallel"
		if f.toolExecutionMode != "" {
			toolExecMode = f.toolExecutionMode
		} else if f.settings != nil {
			toolExecMode = f.settings.ToolExecution.EffectiveMode()
		}
	}
	maxToolConcurrency := opts.MaxToolConcurrency
	if maxToolConcurrency <= 0 {
		maxToolConcurrency = f.maxToolConcurrency
	}
	if maxToolConcurrency <= 0 {
		if f.settings != nil {
			maxToolConcurrency = f.settings.ToolExecution.EffectiveMaxConcurrency()
		} else {
			maxToolConcurrency = config.DefaultToolExecutionMaxConcurrency
		}
	}

	// Create per-agent Registry with isolated workDir/sandbox/JobManager
	sb, sandboxErr := f.sandboxForAgent(mode, workDir)
	registry := tools.NewRegistryWithConfig(tools.RegistryConfig{
		WorkDir:        workDir,
		Sandbox:        sb,
		ToolFilter:     opts.Tools,
		SkillsMgr:      f.skillsMgr,
		EnablePlanTool: config.BoolPtr(f.settings == nil || f.settings.IsPlanToolEnabled()),
		EnvVars:        config.LoadEnv().List(),
	})

	// Decision 5: Sub-agents cannot spawn sub-agents
	// Remove subagent_* tools from sub-agent registries
	if opts.ParentID != "" {
		for _, name := range SubAgentToolNames() {
			registry.Remove(name)
		}
	}
	for _, name := range opts.ExcludeTools {
		registry.Remove(name)
	}

	// Build extra context: factory-level + per-agent. A provider keeps the
	// factory-level value live across mid-session skill/context changes.
	extraContext := f.extraContext
	if f.extraContextProvider != nil {
		extraContext = f.extraContextProvider()
	}
	if opts.ParentID != "" {
		extraContext += "\n" + BuildSubAgentContext()
	}
	if opts.SystemPromptExtra != "" {
		extraContext += "\n" + opts.SystemPromptExtra
	}

	multiAgent := f.multiAgentEnabled && opts.ParentID == ""
	if opts.MultiAgent != nil {
		multiAgent = *opts.MultiAgent
	}
	workflows := f.workflowsEnabled && opts.ParentID == ""
	if opts.Workflows != nil {
		workflows = *opts.Workflows
	}
	if opts.ParentID != "" {
		workflows = false
	}
	// Manager-created top-level agents normally have an isolated Registry. If
	// the shared Runtime resolved team capability for this run, reattach the
	// canonical manager-owned sub-agent tools here. This is what lets an ESM
	// worker continue as the team lead while preserving critic/audit isolation
	// (those roles keep MultiAgent=false).
	if opts.ParentID == "" && multiAgent && f.manager != nil {
		RegisterSubAgentTools(registry, f.manager)
	}

	thinkingLevel := provider.ThinkingLevel(agentpkg.ThinkingMedium)
	if f.settings != nil {
		thinkingLevel = provider.ThinkingLevel(f.settings.DefaultThinkingLevel)
	}
	if sess != nil {
		if entry, ok := sess.GetLatestThinkingLevelChange(); ok && entry.ThinkingLevel != "" {
			thinkingLevel = provider.ThinkingLevel(entry.ThinkingLevel)
		}
	}
	expertIdentity, expertRoster := "", ""
	if opts.ParentID == "" {
		expertIdentity, expertRoster = f.expertIdentity, f.expertRoster
	}
	cfg := Config{
		ID:            opts.ID,
		ParentID:      opts.ParentID,
		Provider:      f.provider,
		Vendor:        f.providerName,
		Model:         model,
		Mode:          mode,
		ThinkingLevel: thinkingLevel,
		MaxTokens: func() int {
			return ResolveMaxTokens(model)
		}(),
		SandboxMgr:         f.sandboxMgr,
		Settings:           f.settings,
		Allow:              f.allow,
		Session:            sess,
		ExtraContext:       extraContext,
		RuleContent:        f.ruleContent,
		CompactionSettings: f.compactionSettings,
		ApprovalHandler: func() func(toolCallID, toolName string, args map[string]any) bool {
			if opts.ApprovalHandler != nil {
				return opts.ApprovalHandler
			}
			return f.approvalHandler
		}(),
		MultiAgent:     multiAgent,
		Workflows:      workflows,
		ExpertIdentity: expertIdentity,
		ExpertRoster:   expertRoster,
	}

	beforeToolCall := f.beforeToolCall
	if f.beforeToolCallForSession != nil {
		beforeToolCall = composeBeforeToolCall(f.beforeToolCallForSession(sess), beforeToolCall)
	}
	// Sub-agents, auxiliary roles, and parented children run without a human in
	// the loop; they inherit the hard high-risk command guard even when the
	// session source itself is interactive.
	if (opts.IsSubAgent || opts.AuxiliaryRole || opts.ParentID != "") && f.beforeToolCallUnattended != nil {
		beforeToolCall = composeBeforeToolCall(f.beforeToolCallUnattended, beforeToolCall)
	}
	loopCfg := AgentLoopConfig{
		PlanningRequest: f.planningRequest,
		BashApproval:    f.bashApproval,
		AnalyzeShell:    f.analyzeShell,
		RunSandbox:      sb, SandboxError: sandboxErr,
		Config:             cfg,
		ForcedMode:         f.forcedMode,
		ToolExecutionMode:  toolExecMode,
		MaxToolConcurrency: maxToolConcurrency,
		MaxIterations:      maxIterations,
		BeforeToolCall:     beforeToolCall,
		BeforeToolExecute:  f.beforeToolExecute,
	}
	// The session mailbox belongs to the conversational lead: an auxiliary role
	// (ESM critic/audit/recovery runs are created with IsSubAgent and no parent)
	// must neither block on the session's members nor drain their notifications.
	// A team-bound ESM worker continuation acts as the lead and opts back in.
	if opts.ParentID == "" && !opts.AuxiliaryRole && f.memberMailbox != nil && (!opts.IsSubAgent || opts.OwnsSessionMailbox) {
		loopCfg.GetSteeringMessages = f.memberMailbox.DrainSteering
		// Member notifications that arrive while the lead is producing its last
		// turn must reach it before the run may end: without this hook the lead
		// would stop (and cancel the members it is still waiting for) before ever
		// seeing their completions or questions. Only a bound expert team holds
		// the run open for members; elsewhere the notification is delivered at the
		// next iteration or the next run instead of extending this one.
		if f.memberWaitEnabled {
			loopCfg.GetFollowUpMessages = ComposeFollowUps(f.memberMailbox, nil)
		}
	}

	if opts.reviewParent != nil && opts.ApprovalHandler == nil {
		loopCfg.ApprovalForAgent = opts.reviewParent.config.ApprovalForAgent
	}
	a := NewWithLoopConfig(loopCfg, registry)
	a.reviewParent = opts.reviewParent
	return NewAgentAdapter(a)
}

func (f *AgentFactory) withParentRuntimeConfig(cfg AgentLoopConfig) *AgentFactory {
	if f == nil {
		return nil
	}
	clone := *f
	clone.provider = cfg.Provider
	clone.providerName = cfg.Vendor
	clone.model = cfg.Model
	clone.settings = cfg.Settings
	clone.parentSandbox = cfg.RunSandbox
	clone.parentMode = cfg.Mode
	clone.parentSandboxError = cfg.SandboxError
	clone.allow = cfg.Allow
	clone.extraContext = cfg.ExtraContext
	// The parent's resolved config already carries the provider's current value;
	// override again for a child would drop persona/per-agent context.
	clone.extraContextProvider = nil
	clone.ruleContent = cfg.RuleContent
	clone.compactionSettings = cfg.CompactionSettings
	clone.approvalHandler = cfg.ApprovalHandler
	clone.beforeToolCall = cfg.BeforeToolCall
	clone.beforeToolExecute = cfg.BeforeToolExecute
	clone.forcedMode = cfg.ForcedMode
	clone.toolExecutionMode = cfg.ToolExecutionMode
	clone.maxToolConcurrency = cfg.MaxToolConcurrency
	return &clone
}

func (f *AgentFactory) resolveAgentMode(manager *session.Manager, requestedMode string) (string, error) {
	if f == nil {
		return requestedMode, nil
	}
	if f.forcedMode != "" {
		return f.forcedMode, nil
	}
	if f.resolveMode != nil {
		return f.resolveMode(manager, requestedMode)
	}
	if requestedMode == "" {
		return config.DefaultExecutionMode, nil
	}
	return requestedMode, nil
}

func composeBeforeToolCall(first, second func(BeforeToolCallContext) *ToolCallBlockResult) func(BeforeToolCallContext) *ToolCallBlockResult {
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return func(ctx BeforeToolCallContext) *ToolCallBlockResult {
		if result := first(ctx); result != nil && result.Block {
			return result
		}
		return second(ctx)
	}
}

func (f *AgentFactory) withRuntimeConfig(p provider.Provider, providerName string, model *provider.Model, settings *config.Settings, allow *config.AllowConfig) *AgentFactory {
	if f == nil {
		return nil
	}
	clone := *f
	if p != nil {
		clone.provider = p
	}
	clone.providerName = providerName
	if model != nil {
		clone.model = model
	}
	if settings != nil {
		clone.settings = settings
		// Keep sub-agent compaction settings in sync with the new runtime
		// settings so future agents compact with the same policy.
		clone.compactionSettings = CompactionSettingsFromConfig(settings.Compaction)
	}
	if allow != nil {
		clone.allow = allow
	}
	return &clone
}

// defaultSession creates a default session manager for the given work directory.
func (f *AgentFactory) defaultSession(workDir string, subAgent bool) *session.Manager {
	sessionDir := ""
	if f.settings != nil {
		sessionDir = f.settings.GetSessionDir()
	}
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	if subAgent {
		return session.NewSubAgent(workDir, sessionDir)
	}
	return session.New(workDir, sessionDir)
}

// Provider returns the factory's provider (for Builder integration).
func (f *AgentFactory) Provider() provider.Provider { return f.provider }

// Settings returns the factory's settings.
func (f *AgentFactory) Settings() *config.Settings { return f.settings }

package agentruntime

import (
	"fmt"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

// AgentManagerOptions binds provider-specific execution dependencies to a
// shared SessionRuntime. Adapter-specific event and approval handling remains
// outside this type.
type AgentManagerOptions struct {
	Runtime           *SessionRuntime
	Provider          provider.Provider
	Model             *provider.Model
	Settings          *config.Settings
	ProviderName      string
	Allow             *config.AllowConfig
	MultiAgentEnabled bool
	WorkflowsEnabled  bool
	// Worktree, when set, lets sub-agents run in an on-demand isolated worktree
	// (tool parameter or member declaration). WorktreePerChild additionally makes
	// every sub-agent get its own worktree (policy trigger).
	Worktree         *WorktreeManager
	WorktreePerChild bool
}

// NewAgentManager constructs an AgentFactory and AgentManager using the shared
// runtime's sandbox, context, rules and skills. All entry points should use
// this path instead of assembling AgentFactory arguments independently.
func NewAgentManager(opts AgentManagerOptions) (*agent.AgentManager, error) {
	if opts.Runtime == nil {
		return nil, fmt.Errorf("agent runtime is required")
	}
	if opts.Settings == nil {
		return nil, fmt.Errorf("agent runtime settings are required")
	}
	if opts.Provider == nil {
		return nil, fmt.Errorf("agent provider is required")
	}
	if opts.Model == nil {
		return nil, fmt.Errorf("agent model is required")
	}
	policy, err := opts.Runtime.resolvedExecutionPolicy(opts.Settings.DefaultMode)
	if err != nil {
		return nil, err
	}
	opts.Runtime.mu.RLock()
	runtimeManager := opts.Runtime.Manager
	sandboxManager := opts.Runtime.SandboxMgr
	entrySource := opts.Runtime.EntrySource
	opts.Runtime.mu.RUnlock()
	// The Runtime's session manager is authoritative. Do not let a caller's
	// settings pointer redirect sub-agents to the platform-default session DB:
	// that would split child execution and durable state from the parent run.
	effectiveSettingsValue := *opts.Settings
	if runtimeManager != nil && runtimeManager.GetSessionDir() != "" {
		effectiveSettingsValue.SessionDir = runtimeManager.GetSessionDir()
	}
	effectiveSettings := &effectiveSettingsValue
	snapshotOpts := PolicySnapshotOptions{
		DefaultMode: effectiveSettings.DefaultMode, WorkDir: opts.Runtime.WorkDir, Settings: effectiveSettings, Registry: opts.Runtime.Registry,
	}
	if sandboxManager != nil {
		snapshotOpts.Backend = sandboxManager.GetActive()
	}
	policySnapshot, err := policy.BuildPolicySnapshot(snapshotOpts)
	if err != nil {
		return nil, err
	}
	snapshotPolicy := PolicyForSource(policySnapshot.Source, effectiveSettings.DefaultMode)
	snapshotPolicy.IterationBudget = policy.IterationBudget
	policy = snapshotPolicy
	// A team expert binding forces multi-agent capability for the session at
	// the shared manager boundary; adapters may not downgrade it.
	expertBinding, mailbox := opts.Runtime.ExpertState()
	multiAgentEnabled := opts.MultiAgentEnabled || (expertBinding != nil && expertBinding.Team)
	expertIdentity, expertRoster := "", ""
	if expertBinding != nil {
		expertIdentity, expertRoster = expertBinding.IdentityPrompt, expertBinding.RosterPrompt
	}
	currentSourceFor := func(manager *session.Manager) RuntimeSource {
		if manager != nil && manager == runtimeManager {
			return policy.Source
		}
		return SourceUnknown
	}
	compaction := agent.CompactionSettingsFromConfig(effectiveSettings.Compaction)
	factory := agent.NewAgentFactoryWithOptions(
		opts.Provider,
		opts.Model,
		effectiveSettings,
		sandboxManager,
		opts.Runtime.ExtraContext,
		opts.Runtime.RuleContent,
		opts.Runtime.SkillsMgr,
		compaction,
		nil,
		agent.AgentFactoryOptions{
			PlanningRequest:   planningRequest,
			BashApproval:      sandboxBashApproval,
			MultiAgentEnabled: multiAgentEnabled,
			WorkflowsEnabled:  opts.WorkflowsEnabled,
			ExpertIdentity:    expertIdentity,
			ExpertRoster:      expertRoster,
			// Manager-built top-level agents must read the live Runtime context so
			// session-scoped skill activation and expert/browser refreshes apply
			// without forcing adapters to rebuild the manager.
			ExtraContextProvider:     opts.Runtime.currentExtraContext,
			ProviderName:             opts.ProviderName,
			Allow:                    opts.Allow,
			BeforeToolCall:           beforeToolCallForPolicy(policy, nil),
			BeforeToolCallUnattended: beforeToolCallForPolicy(PolicyForSource(SourceCron, ModeYolo), nil),
			BeforeToolExecute:        beforeToolExecuteForRuntime(opts.Runtime),
			ForcedMode:               policy.ForcedMode(),
			ResolveSandbox: func(mode, directory string, settings *config.Settings, inherited sandbox.Level) (sandbox.Sandbox, error) {
				runtime := opts.Runtime
				runtime.mu.RLock()
				manager, enabled := runtime.SandboxMgr, runtime.SandboxEnabled
				workDir, registry := runtime.WorkDir, runtime.Registry
				var current sandbox.Sandbox
				if registry != nil {
					current = registry.GetSandbox()
				}
				runtime.mu.RUnlock()
				if settings == nil {
					settings = effectiveSettings
				}
				options := *settings
				if current != nil && current.Level() < inherited {
					inherited = current.Level()
				}
				if manager != nil && manager.GetActive().Level() < inherited {
					inherited = manager.GetActive().Level()
				}
				if inherited < options.Sandbox.EffectiveLevel() {
					options.Sandbox.Enabled = true
					options.Sandbox.Level = inherited.String()
				}
				if directory != workDir {
					enabled = enabled || manager != nil && manager.FallbackError() != nil
					manager, current = nil, nil
				}
				return runtime.resolveRunSandbox(mode, directory, &options, manager, current, enabled)
			},
			ResolveMode: func(manager *session.Manager, requestedMode string) (string, error) {
				if manager == nil {
					return policy.ResolveMode("", requestedMode)
				}
				_, mode, err := resolveManagerPolicy(manager, SourceResolutionInput{
					Current: currentSourceFor(manager), Requested: entrySource,
				}, "", requestedMode, policy.DefaultMode)
				return mode, err
			},
			BeforeToolCallForSession: func(manager *session.Manager) func(agent.BeforeToolCallContext) *agent.ToolCallBlockResult {
				if manager == nil {
					return nil
				}
				resolved, err := resolveManagerSource(manager, SourceResolutionInput{
					Current: currentSourceFor(manager), Requested: entrySource,
				})
				if err != nil {
					return func(agent.BeforeToolCallContext) *agent.ToolCallBlockResult {
						return &agent.ToolCallBlockResult{Block: true, Reason: err.Error()}
					}
				}
				return beforeToolCallForPolicy(PolicyForSource(resolved.Source, policy.DefaultMode), nil)
			},
		},
	)
	manager := agent.NewAgentManager(factory)
	if runtimeManager != nil {
		if header := runtimeManager.GetHeader(); header != nil && header.ID != "" {
			manager.SetChildRunRecorder(localChildRunRecorder{runtime: opts.Runtime}, header.ID)
		}
	}
	// The session mailbox is installed for every session, not only for teams: a
	// member's question or completion must reach an active lead wherever members
	// can run (subagent or workflow modes), and subagent_wait must
	// not be a dead tool outside a team binding. Only a bound team may hold its
	// run open for members, so the wrap-up wait stays team-only and unattended
	// entry points never gain a multi-minute wait.
	var members *agent.MemberDefRegistry
	expertID := ""
	teamBound := false
	if expertBinding != nil {
		members = agent.NewMemberDefRegistry(expertBinding.MemberDefs)
		expertID = expertBinding.ID
		teamBound = expertBinding.Team
	}
	if mailbox != nil || expertBinding != nil {
		manager.SetMemberContext(members, mailbox, expertID)
		manager.SetMemberWaitEnabled(teamBound)
	}
	if opts.Worktree != nil {
		manager.SetWorktreeProvider(NewWorktreeProviderAdapter(opts.Worktree))
	}
	if opts.WorktreePerChild {
		manager.SetWorktreePerChild(true)
	}
	return manager, nil
}

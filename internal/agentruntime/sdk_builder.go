package agentruntime

import (
	"fmt"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func BuildPublicAgent(b *agentpkg.Builder) (agentpkg.Agent, error) {
	cfg := b.Config()

	// Adapt the public Provider to the internal provider.Provider interface
	internalProvider := agent.NewProviderAdapter(cfg.Provider)

	// Resolve the model from the provider
	model := internalProvider.GetModel(cfg.ModelID)
	if model == nil {
		// If the model is not found, create a minimal model entry
		model = &provider.Model{
			ID:   cfg.ModelID,
			Name: cfg.ModelID,
		}
	}

	// Build compaction settings
	compactionSettings := config.CompactionSettings{
		Enabled:       cfg.CompactionEnabled,
		ReserveTokens: cfg.CompactionReserve,
	}
	if compactionSettings.ReserveTokens == 0 {
		compactionSettings.ReserveTokens = 16384
	}

	// Build sandbox
	var sandboxMgr *sandbox.Manager
	if cfg.SandboxEnabled {
		sandboxMgr = sandbox.NewManagerWithOptions(cfg.WorkDir, sandbox.Options{ProtectGit: true})
		level := sandbox.LevelStandard
		if err := sandboxMgr.SetLevel(level); err != nil {
			return nil, fmt.Errorf("strict sandbox enabled but unavailable: %w", err)
		}
	}

	// Build session. An empty session directory keeps the platform default,
	// which session.New resolves itself; the public builder no longer imports
	// internal packages to pre-resolve it.
	sess := session.New(cfg.WorkDir, cfg.SessionDir)

	// Build the tool registry
	var sb sandbox.Sandbox
	if sandboxMgr != nil {
		sb = sandboxMgr.GetActive()
	} else {
		sb = sandbox.NewNoneSandbox()
	}
	var registry *tools.Registry
	if cfg.DisableBuiltinTools {
		// External-only mode: start with an empty registry so the agent may
		// use ONLY the host-provided external tools.
		registry = tools.NewRegistry(cfg.WorkDir, sb)
	} else {
		registry = tools.NewRegistryWithConfig(tools.RegistryConfig{
			WorkDir:    cfg.WorkDir,
			Sandbox:    sb,
			ToolFilter: cfg.Tools,
		})
	}
	// Register host-provided external tools.
	for _, et := range cfg.ExternalTools {
		if et == nil {
			continue
		}
		registry.Register(agent.NewExternalToolAdapter(et))
	}

	settings := config.DefaultSettings()
	settings.Compaction = compactionSettings
	runtime := &SessionRuntime{Manager: sess, Registry: registry, SandboxMgr: sandboxMgr, WorkDir: cfg.WorkDir, ExtraContext: cfg.SystemPromptExtra}
	multiAgent := cfg.MultiAgent && !cfg.DisableBuiltinTools
	var manager *agent.AgentManager
	if multiAgent {
		runtime.Mailbox = agent.NewMemberMailbox()
		var err error
		manager, err = NewAgentManager(AgentManagerOptions{Runtime: runtime, Provider: internalProvider, Model: model, Settings: settings, MultiAgentEnabled: true})
		if err != nil {
			return nil, err
		}
		var selection map[string]bool
		if len(cfg.Tools) > 0 {
			selection = make(map[string]bool, len(cfg.Tools))
			for _, name := range cfg.Tools {
				selection[name] = true
			}
		}
		SynchronizeToolGroups(runtime, registry, ToolGroupPolicy{MultiAgent: true, SubAgentTools: selection}, manager)
	}
	lead, err := runtime.buildAgent(registry, sess, AgentBuildOptions{
		Provider: internalProvider, Model: model, Settings: settings, Mode: cfg.Mode,
		ThinkingLevel: provider.ThinkingLevel(cfg.ThinkingLevel),
		MaxTokens:     agent.ResolveMaxTokensValue(cfg.MaxTokens, model), MaxTokensSet: true, MaxTokensUserSet: cfg.MaxTokensUserSet,
		MaxIterations: cfg.MaxIterations, ToolExecutionMode: cfg.ToolExecutionMode,
		MaxToolConcurrency: cfg.MaxToolConcurrency, ApprovalHandler: cfg.ApprovalHandler, MultiAgent: multiAgent,
	}, false)
	if err != nil {
		return nil, err
	}
	adapter := agent.NewAgentAdapter(lead)
	if manager != nil {
		manager.Register(adapter)
	}
	return adapter, nil
}

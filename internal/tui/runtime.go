package tui

import (
	"fmt"
	"strings"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
)

// tuiRuntime wraps CLI-prepared resources in the shared Runtime. Resource
// ownership remains a migration bridge until CLI construction moves into Builder.
func tuiRuntime(sess *session.Manager, registry *tools.Registry, sandboxInfo, extraContext, ruleContent string, skillsMgr *skills.Manager, settings *config.Settings, workflows, browserEnabled bool) *agentruntime.SessionRuntime {
	_ = sandboxInfo
	if sess == nil || registry == nil {
		return nil
	}
	header := sess.GetHeader()
	if header == nil {
		return nil
	}
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		ID: header.ID, Source: agentruntime.SourceTUI, WorkDir: header.Cwd, Manager: sess, Registry: registry,
		ExtraContext: extraContext, RuleContent: ruleContent, SkillsMgr: skillsMgr, Settings: settings,
		Workflows: workflows, Browser: browserEnabled,
		ArtifactEnabled: settings.IsArtifactEnabled(),
	})
	if err != nil {
		return nil
	}
	return runtime
}

// SetRuntime attaches the shared front-end-neutral runtime to the TUI. The
// adapter aliases and the active-skill projection are synchronized from the
// Runtime; activation state and prompt context are never owned by the TUI once
// a Runtime is bound.
func (a *App) SetRuntime(runtime *agentruntime.SessionRuntime) {
	if a == nil || runtime == nil {
		return
	}
	a.runtime = runtime
	if runtime.Manager != nil {
		a.session = runtime.Manager
	}
	a.adoptRuntimeResources()
	a.refreshRuntimeSandboxInfo()
	if runtime.RuleContent != "" {
		a.ruleContent = runtime.RuleContent
	}
	a.enableMailboxWake()
}

// adoptRuntimeResources projects the Runtime-owned resource view into the TUI
// aliases. It never writes back to the Runtime.
func (a *App) adoptRuntimeResources() {
	if a == nil || a.runtime == nil {
		return
	}
	if a.runtime.Registry != nil {
		a.registry = a.runtime.Registry
	}
	if a.runtime.SkillsMgr != nil {
		a.skillsMgr = a.runtime.SkillsMgr
	}
	a.activeSkills = skillNameSet(a.runtime.ActiveSkillsSnapshot())
	a.extraContext = a.runtime.ExtraContext
	a.baseExtraContext = a.runtime.BaseExtraContext()
}

func (a *App) refreshRuntimeSandboxInfo() {
	if a == nil || a.runtime == nil {
		return
	}
	if manager := a.runtime.SandboxManager(); manager != nil {
		a.sandboxInfo = sandbox.FormatSandboxInfo(manager.GetActive())
	}
}

func (a *App) bindRuntimeSession(manager *session.Manager) error {
	if a == nil || a.runtime == nil {
		return nil
	}
	if err := a.runtime.BindSession(manager, agentruntime.SourceTUI); err != nil {
		return err
	}
	// BindSession can change the Runtime-owned expert binding, skills, and
	// forced team capability. Keep the TUI aliases and manager-backed tool
	// projection aligned with that single resolved Runtime state.
	a.SetRuntime(a.runtime)
	return a.refreshExpertAwareAgentManager()
}
func (a *App) effectiveRuntimeMode() (string, error) {
	if a == nil || a.runtime == nil {
		return "", fmt.Errorf("tui session runtime is unavailable")
	}
	requested := ""
	if a.run != nil {
		requested = a.run.mode
	}
	_, mode, err := a.runtime.ResolvePolicy(a.mode, requested, a.settings.DefaultMode)
	return mode, err
}

// applyModeSelection is the TUI's single mode-write path. The adapter collects a
// user choice, but the shared Runtime owns mode resolution and the replay entry.
// Writing a.mode alone would desynchronize the adapter from the persisted mode,
// so a session resumed in plan could be left in plan after the user switched to
// yolo.
//
// Before a session exists there is nothing to persist and nothing to diverge
// from, so the adapter keeps the choice locally and the first bind applies it.
func (a *App) applyModeSelection(mode string) error {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return fmt.Errorf("mode is required")
	}
	if a.runtime == nil {
		a.mode = mode
		return nil
	}
	if err := a.runtime.SetMode(mode); err != nil {
		return err
	}
	a.adoptRuntimeMode()
	return nil
}

// adoptRuntimeMode mirrors the Runtime's already-resolved mode into the adapter
// display field. It never writes: callers use it after a Runtime operation
// (activation) that already persisted the mode entry.
func (a *App) adoptRuntimeMode() {
	if a.runtime == nil {
		return
	}
	if _, _, _, resolved, _ := a.runtime.ConfigSnapshot(); strings.TrimSpace(resolved) != "" {
		a.mode = resolved
	}
}

func (a *App) buildRuntimeAgent() (*agent.Agent, error) {
	if a == nil {
		return nil, fmt.Errorf("tui app is nil")
	}
	if err := a.ensureRuntime(); err != nil {
		return nil, err
	}
	mode, err := a.effectiveRuntimeMode()
	if err != nil {
		return nil, err
	}
	if a.run != nil {
		// The durable record must use the exact Runtime-resolved mode that is
		// passed to BuildAgent, not the adapter's requested/display value.
		a.run.mode = mode
	}
	return a.runtime.BuildAgent(agentruntime.AgentBuildOptions{
		ID: agentpkg.AgentID("agent-master"), Provider: a.provider, ProviderName: a.providerName,
		Model: a.model, Settings: a.settings, Allow: a.allow, Mode: mode,
		ExtraContext: a.extraContext, ThinkingLevel: a.effectiveThinkingLevel(),
		MultiAgent: a.multiAgent, Workflows: a.workflows,
		ConversationTurn:    true,
		GetSteeringMessages: a.nextESMSteeringMessages,
		// The Runtime persists an automatic title before invoking this hook.
		// Only project the redraw onto the Bubble Tea loop; the callback itself
		// runs on the Agent goroutine and must not mutate view state directly.
		OnTitle: func(string) { a.notifyAsync(renderRequestMsg{}) },
	})
}

// ensureRuntime establishes the TUI's adapter handle to the single shared
// Runtime before any input is normalized. It deliberately owns no input,
// attachment, or provider-content state itself.
func (a *App) ensureRuntime() error {
	if a == nil {
		return fmt.Errorf("tui app is nil")
	}
	if a.runtime != nil {
		return nil
	}
	// Active skills activated before the first session are a local draft. Capture
	// them before SetRuntime adopts the (empty) Runtime projection, then hand
	// ownership over through the shared activation path.
	draftSkills := sortedSkillNames(a.activeSkills)
	runtime := tuiRuntime(a.session, a.registry, a.sandboxInfo, a.baseExtraContext, a.ruleContent, a.skillsMgr, a.settings, a.workflows, a.browserEnabled)
	if runtime == nil {
		return fmt.Errorf("tui session runtime is unavailable")
	}
	a.SetRuntime(runtime)
	if len(draftSkills) > 0 {
		if err := runtime.SetActiveSkills(draftSkills); err != nil {
			return fmt.Errorf("activate pending skills: %w", err)
		}
		a.adoptRuntimeResources()
	}
	return nil
}

package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/browser"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/contextfiles"
	"github.com/oschina/mothx/internal/expert"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/provider"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/workflow"
)

// SessionRuntime is the front-end-neutral state required to construct and run
// an agent session. Adapters may wrap it with protocol-specific locks, approval
// state, and event delivery, but must not rebuild these shared resources.
type SessionRuntime struct {
	mu           sync.RWMutex
	closed       bool
	endless      bool
	ID           string
	Source       RuntimeSource
	EntrySource  RuntimeSource
	Policy       ExecutionPolicy
	WorkDir      string
	Manager      *session.Manager
	Inputs       *InputMaterializer
	Attachments  *AttachmentService
	Registry     *tools.Registry
	SandboxMgr   *sandbox.Manager
	sandboxFloor *sandbox.Level
	SkillsMgr    *skills.Manager
	MCPClients   []*mcp.Client
	ExtraContext string
	// baseExtraContext is ExtraContext without active-skill content. Active
	// skills are session-scoped Runtime state, so every resource refresh and
	// session rebind recomposes ExtraContext from this stable base instead of
	// asking adapters to concatenate their own skill strings.
	baseExtraContext string
	// ActiveSkills is the session-scoped set of user-activated skills. The
	// Runtime owns it so TUI, ACP, and Serve share one source of truth and so
	// resource refreshes (expert binding, browser toggles, session rebinds)
	// cannot silently drop or duplicate active skill context.
	ActiveSkills  map[string]bool
	RuleContent   string
	LastUsed      time.Time
	Execution     *ExecutionRuntime
	Decisions     *DecisionService
	execResidence *sandbox.ExecResidence
	readiness     sandbox.ManagedReadiness
	// mcpFailures records configured MCP servers that failed to connect on a
	// tolerant/deferred connection, for the entry point's warning surface.
	mcpFailures []string
	// mcpDeferred records that build intentionally skipped configured MCP
	// servers and the entry point owns connecting them later.
	mcpDeferred bool
	// mcpOverallTimeout is the build-time bound inherited by the deferred
	// connection so the later connect still terminates when the caller did not
	// pass its own timeout.
	mcpOverallTimeout time.Duration
	// Provider, Model, Mode, and ThinkingLevel are session-owned bindings used by
	// BuildAgent when adapters omit overrides. Providers contains the selectable
	// catalog and allows ACP sessions to switch credentials/models in-process.
	Provider              provider.Provider
	ProviderName          string
	Providers             ProviderCatalog
	Model                 *provider.Model
	Mode                  string
	ThinkingLevel         provider.ThinkingLevel
	AdditionalDirectories []string
	SandboxEnabled        bool
	BrowserEnabled        bool
	WebSearchEnabled      bool
	ArtifactEnabled       bool
	// SubAgentEnabled is the session-scoped sub-agent capability. Adapters read
	// it through SubAgentCapabilitySnapshot and pass it as the requested value
	// to SubAgentToolsEnabled/ReconcileManagerBackedTools, so a bound team
	// expert still forces the tool set on and no adapter re-derives the state.
	SubAgentEnabled bool
	// Expert is the resolved expert binding (nil when the session has no
	// expert identity). Mailbox is the runtime-owned member completion queue
	// drained into steering at run input boundaries. ExpertCenter resolves
	// bundle names for this session's project directory.
	Expert       *ExpertBinding
	Mailbox      *agent.MemberMailbox
	ExpertCenter *expert.Center
	Submissions  *SubmissionCoordinator
	// mailboxWake owns the Runtime continuation scheduler. It is started only
	// when an adapter projects mailbox events and is cancelled by Shutdown/Close.
	mailboxWakeMu     sync.Mutex
	mailboxWakeCancel context.CancelFunc
	mailboxWakeDone   chan struct{}

	// titleMu serializes the optional transient title subagent for this session.
	// Close cancels the in-flight attempt so it cannot persist a late title
	// after Runtime resources have been released.
	titleMu         sync.Mutex
	titleGenerating bool
	titleCancel     context.CancelFunc

	// resourceSettings and the two capability flags record the shared resource
	// assembly policy used to create this runtime. They let a lazily-bound
	// session rebuild context and package skills after its persisted identity is
	// known, without asking an adapter to grow a second resource loader.
	resourceSettings  *config.Settings
	resourceWorkflows bool
	resourceBrowser   bool
	// imageGenerationTool records whether this entry's registry policy exposed
	// the image-generation tool at build time, so refresh reconciles only its
	// settings gate.
	imageGenerationTool bool
}

// recordMCPFailures stores human-readable MCP connect failures under the
// runtime lock so an entry point can surface them after a tolerant connect. An
// empty set clears any prior failures so the warning surface cannot go stale.
func (r *SessionRuntime) recordMCPFailures(failures []mcp.ServerConnectFailure) {
	if r == nil {
		return
	}
	var descriptions []string
	if len(failures) > 0 {
		descriptions = make([]string, 0, len(failures))
		for _, failure := range failures {
			descriptions = append(descriptions, failure.Error())
		}
	}
	r.mu.Lock()
	r.mcpFailures = descriptions
	r.mu.Unlock()
}

// MCPConnectFailures returns descriptions of configured MCP servers that failed
// to connect during the last tolerant connection. It is a read-only projection
// for an entry point's warning surface.
func (r *SessionRuntime) MCPConnectFailures() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.mcpFailures...)
}

// MCPDeferred reports whether configured MCP servers were intentionally skipped
// at build time and are expected to be connected later by the entry point.
func (r *SessionRuntime) MCPDeferred() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.mcpDeferred
}

// ConnectDeferredMCP connects the configured servers a deferred build skipped.
// It is the Runtime-owned deferred path: the entry point only decides when to
// run it and how to project the result. On success it clears the deferred flag
// and records any tolerated failures for MCPConnectFailures. When the caller
// does not pass an overall timeout, the one supplied to the deferred build is
// reused so the connect always terminates.
func (r *SessionRuntime) ConnectDeferredMCP(ctx context.Context, policy MCPPolicy) error {
	if r == nil {
		return fmt.Errorf("agent runtime is nil")
	}
	if policy.OverallTimeout <= 0 {
		r.mu.RLock()
		policy.OverallTimeout = r.mcpOverallTimeout
		r.mu.RUnlock()
	}
	if err := r.ConnectConfiguredMCP(ctx, policy); err != nil {
		return err
	}
	r.mu.Lock()
	r.mcpDeferred = false
	r.mu.Unlock()
	return nil
}

// SetExecution attaches the session's canonical execution lifecycle.
func (r *SessionRuntime) SetExecution(execution *ExecutionRuntime) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.Execution = execution
	r.mu.Unlock()
}

// SubmissionCoordinator returns the Runtime-owned local FIFO for the currently
// bound Session. A session change retires the old coordinator in BindSession;
// the coordinator is closed by Shutdown/Close and never reused across sessions.
func (r *SessionRuntime) SubmissionCoordinator() *SubmissionCoordinator {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return closedSubmissionCoordinator()
	}
	if r.Submissions == nil {
		sessionDir := ""
		sessionID := r.ID
		if r.Manager != nil {
			sessionDir = r.Manager.GetSessionDir()
			if header := r.Manager.GetHeader(); header != nil && header.ID != "" {
				sessionID = header.ID
			}
		}
		r.Submissions = acquireSubmissionCoordinator(sessionDir, sessionID)
	}
	return r.Submissions
}

// SetDecisions attaches the session's shared decision lifecycle. Adapters may
// keep protocol payload maps alongside it, but Runtime owns cleanup on close.
func (r *SessionRuntime) SetDecisions(decisions *DecisionService) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.Decisions = decisions
	r.mu.Unlock()
}

// Shutdown cancels the active execution, waits for its terminal transition, and
// then releases Runtime-owned MCP resources. A context bounds the wait.
func (r *SessionRuntime) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.RLock()
	execution := r.Execution
	decisions := r.Decisions
	submissions := r.Submissions
	r.mu.RUnlock()
	// Stop accepting new mailbox continuations before cancelling the active
	// execution, so shutdown cannot race a fresh automatic Run into existence.
	_ = r.stopMailboxWake(ctx)
	runID := ""
	var shutdownErr error
	if execution != nil {
		runID, _ = execution.Active()
		shutdownErr = execution.ShutdownContext(ctx, "session runtime shutdown")
	}
	if submissions != nil {
		r.mu.Lock()
		owned := r.Submissions == submissions
		if owned {
			r.Submissions = nil
		}
		r.mu.Unlock()
		// Close() may have already released this reference concurrently; only the
		// transition owner releases it to avoid a double-decrement.
		if owned {
			releaseSubmissionCoordinator(submissions)
		}
	}
	if decisions != nil {
		if runID != "" {
			decisions.ClearRunWithValue(runID, "cancelled")
		} else {
			for _, request := range decisions.Pending() {
				decisions.ClearRunWithValue(request.RunID, "cancelled")
			}
		}
	}
	// Do not release MCP/resources while a loop is still active or durable
	// terminal persistence failed. Decision callbacks are still cleared above
	// so waiting agent code can observe cancellation and retry cleanup.
	if shutdownErr == nil {
		r.Close()
	}
	return shutdownErr
}

// Close releases resources owned by this runtime. It is safe to call more than
// once and prevents new resource mutations after the first close.
func (r *SessionRuntime) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.clearReadinessLocked()
	residence := r.execResidence
	r.execResidence = nil
	clients := r.MCPClients
	r.MCPClients = nil
	submissions := r.Submissions
	r.Submissions = nil
	r.mu.Unlock()
	r.cancelMailboxWake()
	r.cancelTitleGeneration()
	if residence != nil {
		residence.Close()
	}
	releaseSubmissionCoordinator(submissions)
	mcp.CloseClients(clients)
}

func (r *SessionRuntime) cancelTitleGeneration() {
	if r == nil {
		return
	}
	r.titleMu.Lock()
	cancel := r.titleCancel
	r.titleCancel = nil
	r.titleMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (r *SessionRuntime) ensureOpen() error {
	if r == nil {
		return fmt.Errorf("agent runtime is nil")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	return nil
}

func (r *SessionRuntime) resolvedExecutionPolicy(defaultMode string) (ExecutionPolicy, error) {
	if r == nil {
		return PolicyForSource(SourceUnknown, defaultMode), fmt.Errorf("agent runtime is nil")
	}
	r.mu.RLock()
	source := r.Source
	entrySource := r.EntrySource
	policySource := r.Policy.Source
	policyDefault := r.Policy.DefaultMode
	manager := r.Manager
	r.mu.RUnlock()
	if source == SourceUnknown && policySource != SourceUnknown {
		source = policySource
	}
	if policyDefault == "" {
		policyDefault = defaultMode
	}
	resolved, _, err := resolveManagerPolicy(manager, SourceResolutionInput{
		Current: source, Requested: entrySource,
	}, "", "", policyDefault)
	if err != nil {
		return ExecutionPolicy{}, err
	}
	return PolicyForSource(resolved.Source, policyDefault), nil
}

// ResolvePolicy resolves one source/mode pair from Runtime-owned identity.
func (r *SessionRuntime) ResolvePolicy(sessionMode, requestedMode, defaultMode string) (SourceResolution, string, error) {
	if err := r.ensureOpen(); err != nil {
		return SourceResolution{}, "", err
	}
	r.mu.RLock()
	source := r.Source
	entrySource := r.EntrySource
	policySource := r.Policy.Source
	policyDefault := r.Policy.DefaultMode
	manager := r.Manager
	r.mu.RUnlock()
	if source == SourceUnknown && policySource != SourceUnknown {
		source = policySource
	}
	if policyDefault == "" {
		policyDefault = defaultMode
	}
	return resolveManagerPolicy(manager, SourceResolutionInput{
		Current: source, Requested: entrySource,
	}, sessionMode, requestedMode, policyDefault)
}

func resolveManagerSource(manager *session.Manager, input SourceResolutionInput) (SourceResolution, error) {
	if err := validateSourceCandidates(input); err != nil {
		return SourceResolution{}, err
	}
	if manager != nil {
		input.SessionHeader = manager.GetHeader()
		if header := input.SessionHeader; header != nil && header.ID != "" && manager.GetSessionDir() != "" {
			return ResolveSourceFromSession(manager.GetSessionDir(), header.ID, input)
		}
	}
	resolved := ResolveSource(input)
	if resolved.Conflicted {
		return resolved, &SourceConflictError{Diagnostics: append([]string(nil), resolved.Diagnostics...)}
	}
	return resolved, nil
}

func resolveManagerPolicy(manager *session.Manager, input SourceResolutionInput, sessionMode, requestedMode, defaultMode string) (SourceResolution, string, error) {
	resolved, err := resolveManagerSource(manager, input)
	if err != nil {
		return resolved, "", err
	}
	mode, err := PolicyForSource(resolved.Source, defaultMode).ResolveMode(sessionMode, requestedMode)
	return resolved, mode, err
}

// BindSession attaches or replaces the persisted session identity owned by this
// Runtime. It is used by frontends that create sessions lazily.
func (r *SessionRuntime) BindSession(manager *session.Manager, requested RuntimeSource) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	if manager == nil || manager.GetHeader() == nil {
		return fmt.Errorf("initialized session manager is required")
	}
	// MigrateToEventStore is the single migration entry point; adopt the
	// canonical content store before the Runtime exposes the session to any
	// adapter.
	if err := manager.MigrateToEventStore(context.Background()); err != nil {
		return fmt.Errorf("migrate session content to EventStore: %w", err)
	}
	header := manager.GetHeader()
	entrySource := requested
	if entrySource == SourceUnknown {
		r.mu.RLock()
		entrySource = r.EntrySource
		r.mu.RUnlock()
	}
	resolved, err := resolveManagerSource(manager, SourceResolutionInput{Requested: entrySource})
	if err != nil {
		return err
	}
	inputs, err := NewInputMaterializer(manager.GetSessionDir(), header.Cwd, DefaultInputPolicy())
	if err != nil {
		return err
	}
	attachments, err := NewAttachmentService(manager.GetSessionDir(), DefaultAttachmentPolicy())
	if err != nil {
		return err
	}
	prepared, err := r.prepareBoundSessionResources(manager)
	if err != nil {
		return err
	}
	// Replay the persisted mode through the same source/mode resolver used by
	// live switches. A session must not reopen in a different mode merely
	// because an adapter has no startup flag for the persisted one.
	replayedMode, err := replayPersistedMode(manager, resolved, entrySource)
	if err != nil {
		return err
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return fmt.Errorf("agent runtime is closed")
	}
	previousID := r.ID
	if r.readiness != nil && (r.WorkDir != header.Cwd || previousID != "" && previousID != header.ID ||
		r.Manager != nil && r.Manager.GetSessionDir() != manager.GetSessionDir() || resolved.Source != r.Source) {
		r.clearReadinessLocked()
	}
	var oldResidence *sandbox.ExecResidence
	if r.execResidence != nil && (previousID != header.ID || r.WorkDir != header.Cwd || r.Manager == nil || r.Manager.GetSessionDir() != manager.GetSessionDir()) {
		oldResidence, r.execResidence = r.execResidence, nil
	}
	// The submission queue is scoped to one session identity. Re-binding a
	// different session must retire the old FIFO instead of admitting its queued
	// items against the newly bound manager; otherwise an old-session prompt
	// would run in the new session. A same-session rebind keeps the queue.
	var staleSubmissions *SubmissionCoordinator
	if previousID != header.ID {
		staleSubmissions = r.Submissions
		r.Submissions = nil
		r.Execution = nil
		r.Decisions = nil
	}
	// Active skills are session-scoped. Re-binding a different session must not
	// carry one project's activated skills (or their stale prompt text) into
	// another; a same-session rebind keeps the user's current activation set.
	if previousID != "" && previousID != header.ID {
		r.ActiveSkills = nil
	}
	if previousID != "" && previousID != header.ID || r.Manager != nil && r.Manager.GetSessionDir() != manager.GetSessionDir() {
		r.endless = false
	}
	r.ID = header.ID
	r.Source = resolved.Source
	r.EntrySource = entrySource
	r.Policy.Source = resolved.Source
	r.WorkDir = header.Cwd
	r.Manager = manager
	r.Inputs = inputs
	r.Attachments = attachments
	r.ExpertCenter = &expert.Center{ProjectDir: header.Cwd}
	if replayedMode != "" {
		r.Mode = replayedMode
	}
	r.publishPreparedExpertResourcesLocked(prepared)
	r.mu.Unlock()
	if oldResidence != nil {
		oldResidence.Close()
	}
	// Retiring the old coordinator cancels submissions queued for the previous
	// session. Close is called outside r.mu because it may wait for an adapter
	// runner that reads Runtime state.
	if staleSubmissions != nil {
		releaseSubmissionCoordinator(staleSubmissions)
	}
	return nil
}

// PersistedMode returns the session's persisted mode as
// resolved through the shared source/mode policy, or "" when the session never
// persisted one. It is the single projection adapters use to adopt a resumed
// session's mode instead of deriving their own; the durable entry is owned by
// the session and the resolution by ResolvePolicy.
func (r *SessionRuntime) PersistedMode() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	manager := r.Manager
	source := r.Source
	entrySource := r.EntrySource
	policySource := r.Policy.Source
	r.mu.RUnlock()
	if source == SourceUnknown && policySource != SourceUnknown {
		source = policySource
	}
	mode, err := replayPersistedMode(manager, SourceResolution{Source: source}, entrySource)
	if err != nil {
		return ""
	}
	return mode
}

// replayPersistedMode resolves the newest persisted mode entry for an attached
// session through the shared source/mode resolver. It returns "" when the
// session never persisted a mode, so a new session keeps its adapter/default
// mode. This is what makes a persisted session reopen in its recorded mode in
// adapters that have no startup flag for it.
func replayPersistedMode(manager *session.Manager, source SourceResolution, entrySource RuntimeSource) (string, error) {
	if manager == nil {
		return "", nil
	}
	entry, ok := manager.GetLatestModeChange()
	if !ok || strings.TrimSpace(entry.Mode) == "" {
		return "", nil
	}
	_, mode, err := resolveManagerPolicy(manager, SourceResolutionInput{Current: source.Source, Requested: entrySource}, entry.Mode, "", "")
	if err != nil {
		return "", err
	}
	return mode, nil
}

// ConfigureSession installs the initial per-session provider, model, mode, and
// thinking bindings. It does not own provider construction.
func (r *SessionRuntime) ConfigureSession(p provider.Provider, providerName string, model *provider.Model, mode string, thinking provider.ThinkingLevel) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	if p == nil || model == nil {
		return fmt.Errorf("session provider and model are required")
	}
	if providerName == "" {
		providerName = p.Name()
	}
	if p.GetModel(model.ID) == nil {
		return fmt.Errorf("model %q is not available for provider %q", model.ID, providerName)
	}
	_, effectiveMode, err := r.ResolvePolicy("", mode, "")
	if err != nil {
		return err
	}
	thinking, err = ValidateThinkingLevel(string(thinking))
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	r.Provider = p
	r.ProviderName = providerName
	hasProvider := false
	for name := range r.Providers {
		if strings.EqualFold(name, providerName) {
			hasProvider = true
			break
		}
	}
	if !hasProvider {
		providers := cloneProviderCatalog(r.Providers)
		if providers == nil {
			providers = ProviderCatalog{}
		}
		providers[providerName] = p
		r.Providers = providers
	}
	r.Model = model
	r.Mode = effectiveMode
	r.ThinkingLevel = thinking
	r.LastUsed = time.Now()
	return nil
}

// ConfigSnapshot returns the current session configuration atomically.
func (r *SessionRuntime) ConfigSnapshot() (provider.Provider, string, *provider.Model, string, provider.ThinkingLevel) {
	if r == nil {
		return nil, "", nil, "", ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Provider, r.ProviderName, r.Model, r.Mode, r.ThinkingLevel
}

// SettingsSnapshot returns a copy of the Runtime resource settings for a
// Runtime-owned derived execution. The copy prevents a caller from mutating
// the active session's shared configuration while still letting derived roles
// inherit the same compaction and tool-execution defaults.
func (r *SessionRuntime) SettingsSnapshot() *config.Settings {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	settings := r.resourceSettings
	r.mu.RUnlock()
	if settings == nil {
		return nil
	}
	copy := *settings
	return &copy
}

// ResolveProviderModel resolves an optional derived-role provider/model pair
// from the Runtime-owned provider catalog. Empty values retain this session's
// configured provider and model. It is intentionally a Runtime method so
// adapters do not create providers or duplicate model-compatibility logic for
// role-specific executions.
func (r *SessionRuntime) ResolveProviderModel(providerName, modelID string) (provider.Provider, string, *provider.Model, error) {
	if err := r.ensureOpen(); err != nil {
		return nil, "", nil, err
	}
	currentProvider, currentName, currentModel, _, _ := r.ConfigSnapshot()
	providerName = strings.TrimSpace(providerName)
	modelID = strings.TrimSpace(modelID)
	if providerName == "" && modelID == "" {
		if currentProvider == nil || currentModel == nil {
			return nil, "", nil, fmt.Errorf("session provider and model are required")
		}
		return currentProvider, currentName, currentModel, nil
	}
	if providerName == "" || modelID == "" {
		return nil, "", nil, fmt.Errorf("provider and model must be specified together")
	}
	p, err := r.providerByName(providerName)
	if err != nil {
		return nil, "", nil, err
	}
	model, err := providerfactory.ResolveModelID(p, modelID)
	if err != nil {
		return nil, "", nil, err
	}
	return p, providerName, model, nil
}

// CapabilitySnapshot returns the mutable session capabilities used by the
// shared config-options contract.
func (r *SessionRuntime) CapabilitySnapshot() (sandboxEnabled, browserEnabled, webSearchEnabled bool) {
	if r == nil {
		return false, false, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.SandboxEnabled, r.BrowserEnabled, r.WebSearchEnabled
}

// SubAgentCapabilitySnapshot returns the session-scoped sub-agent capability
// the Runtime replayed or persisted. Adapters pass it as the requested value
// to SubAgentToolsEnabled/ReconcileManagerBackedTools so a bound team expert
// still forces the tool set on and every entry point resolves one state.
func (r *SessionRuntime) SubAgentCapabilitySnapshot() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.SubAgentEnabled
}

// ArtifactCapabilitySnapshot reports whether this entry point permits agents
// to publish generated files for the current session.
func (r *SessionRuntime) ArtifactCapabilitySnapshot() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.ArtifactEnabled
}

// SetArtifactEnabled updates the entry-point policy used by subsequent runs.
// An already active collector retains ownership until that run terminates.
func (r *SessionRuntime) SetArtifactEnabled(enabled bool) error {
	if r == nil {
		return fmt.Errorf("agent runtime is nil")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	r.ArtifactEnabled = enabled
	r.LastUsed = time.Now()
	return nil
}

// ConfigureCapabilities applies adapter-selected defaults and replays the
// persisted browser/web-search/sub-agent capability state when a session has
// one. The sub-agent value stays the *requested* capability: a bound team
// expert still forces the tool set on through SubAgentToolsEnabled, so no
// adapter has to re-derive it.
func (r *SessionRuntime) ConfigureCapabilities(sandboxEnabled, browserEnabled, webSearchEnabled, subAgentEnabled bool) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	r.mu.Lock()
	manager := r.Manager
	r.mu.Unlock()
	if manager != nil {
		if caps, ok, err := session.LoadSessionCapabilities(manager.GetSessionDir(), r.ID); err != nil {
			return err
		} else if ok {
			browserEnabled = caps.Browser
			webSearchEnabled = caps.WebSearch
			subAgentEnabled = caps.MultiAgent
		}
	}
	r.mu.Lock()
	r.SandboxEnabled = sandboxEnabled
	r.BrowserEnabled = browserEnabled
	r.WebSearchEnabled = webSearchEnabled
	r.SubAgentEnabled = subAgentEnabled
	r.resourceBrowser = browserEnabled
	r.syncSandboxLocked()
	r.synchronizeCoreToolsLocked(browserEnabled, webSearchEnabled, r.resourceSettings)
	r.LastUsed = time.Now()
	r.mu.Unlock()
	return nil
}

// SetCapabilityOption persists and applies one boolean session capability.
// Persistence happens first under a shared mutation reservation: a completed
// Run leaves a released execution lease tombstone, and an idle capability
// change must re-reserve the session instead of being rejected as a delayed
// write from that former owner (ErrRuntimeLeaseLost). The runtime fields are
// only updated after the durable write succeeds.
func (r *SessionRuntime) SetCapabilityOption(id string, enabled bool) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	r.mu.RLock()
	manager := r.Manager
	sessionID := r.ID
	closed := r.closed
	sandboxEnabled, browserEnabled, webSearchEnabled := r.SandboxEnabled, r.BrowserEnabled, r.WebSearchEnabled
	subAgentEnabled := r.SubAgentEnabled
	r.mu.RUnlock()
	if closed {
		return fmt.Errorf("agent runtime is closed")
	}
	switch id {
	case ConfigOptionSandbox:
		sandboxEnabled = enabled
	case ConfigOptionBrowser:
		browserEnabled = enabled
	case ConfigOptionWebSearch:
		webSearchEnabled = enabled
	case ConfigOptionSubAgent:
		subAgentEnabled = enabled
	default:
		return fmt.Errorf("unknown capability config option %q", id)
	}
	if manager != nil {
		sessionDir := manager.GetSessionDir()
		guard, leaseErr := AcquireSessionMutationUnlessHeld(context.Background(), sessionDir, sessionID, ExecutionAdmissionOptions{})
		// A not-yet-persisted runtime-only session has no durable lease row, so
		// ErrRuntimeSessionNotFound keeps the legacy unfenced compatibility path.
		if leaseErr != nil && !errors.Is(leaseErr, session.ErrRuntimeSessionNotFound) {
			return leaseErr
		}
		if guard != nil {
			defer guard.Release()
		}
		caps, _, err := session.LoadSessionCapabilities(sessionDir, sessionID)
		if err != nil {
			return err
		}
		persisted := session.SessionCapabilities{SessionID: sessionID}
		if caps != nil {
			persisted = *caps
		}
		persisted.SessionID = sessionID
		persisted.Browser = browserEnabled
		persisted.WebSearch = webSearchEnabled
		persisted.MultiAgent = subAgentEnabled
		if err := session.SaveSessionCapabilities(sessionDir, persisted); err != nil {
			return err
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	if r.Manager != manager || r.ID != sessionID {
		return fmt.Errorf("session identity changed while updating runtime capabilities")
	}
	r.SandboxEnabled = sandboxEnabled
	r.BrowserEnabled = browserEnabled
	r.WebSearchEnabled = webSearchEnabled
	r.SubAgentEnabled = subAgentEnabled
	r.resourceBrowser = browserEnabled
	r.syncSandboxLocked()
	r.synchronizeCoreToolsLocked(browserEnabled, webSearchEnabled, r.resourceSettings)
	r.LastUsed = time.Now()
	return nil
}

// AdditionalDirectoriesSnapshot returns a copy of the current session roots.
func (r *SessionRuntime) AdditionalDirectoriesSnapshot() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.AdditionalDirectories...)
}

// SetAdditionalDirectories persists and applies a complete replacement of
// the session's additional directory roots.
func (r *SessionRuntime) SetAdditionalDirectories(directories []string) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	normalized, err := NormalizeAdditionalDirectories(directories)
	if err != nil {
		return err
	}
	r.mu.RLock()
	manager := r.Manager
	previous := append([]string(nil), r.AdditionalDirectories...)
	r.mu.RUnlock()
	if manager != nil && (len(normalized) > 0 || len(previous) > 0) {
		if err := manager.Reload(); err != nil {
			return err
		}
		if _, err := manager.AppendAdditionalDirectories(normalized); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.AdditionalDirectories = append([]string(nil), normalized...)
	r.LastUsed = time.Now()
	r.mu.Unlock()
	return nil
}

// ReloadAdditionalDirectories applies the latest persisted directory binding.
func (r *SessionRuntime) ReloadAdditionalDirectories(manager *session.Manager) error {
	if manager == nil {
		return nil
	}
	entry, ok := manager.GetLatestAdditionalDirectories()
	if !ok {
		return nil
	}
	normalized, err := NormalizeAdditionalDirectories(entry.Directories)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.AdditionalDirectories = append([]string(nil), normalized...)
	r.mu.Unlock()
	return nil
}

// ConfigOptions returns the standard mutable configuration catalog for this
// session. An empty catalog means the runtime has not been bound to a provider.
func (r *SessionRuntime) ConfigOptions() []SessionConfigOption {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	p, providerName, model, mode, thinking := r.Provider, r.ProviderName, r.Model, r.Mode, r.ThinkingLevel
	providers := cloneProviderCatalog(r.Providers)
	r.mu.RUnlock()
	if p == nil {
		return nil
	}
	if len(providers) == 0 {
		providers = ProviderCatalog{providerName: p}
	}
	options := SessionConfigOptionsWithProviders(providerName, providers, p.Models(), model, mode, thinking)
	options = append(options, r.expertConfigOption())
	r.mu.RLock()
	browserEnabled, webSearchEnabled, subAgentEnabled := r.BrowserEnabled, r.WebSearchEnabled, r.SubAgentEnabled
	r.mu.RUnlock()
	// Sandbox remains process-policy-owned until session_capabilities gains a
	// durable sandbox column; do not advertise a toggle whose state would be
	// lost across reloads.
	options = append(options,
		SessionConfigOption{Type: "boolean", ID: ConfigOptionEndless, Name: "Endless", Category: "endless", CurrentValue: strconv.FormatBool(r.EndlessEnabled())},
		SessionConfigOption{Type: "boolean", ID: ConfigOptionBrowser, Name: "Browser", Category: "browser", CurrentValue: strconv.FormatBool(browserEnabled)},
		SessionConfigOption{Type: "boolean", ID: ConfigOptionWebSearch, Name: "Web search", Category: "web_search", CurrentValue: strconv.FormatBool(webSearchEnabled)},
		SessionConfigOption{Type: "boolean", ID: ConfigOptionSubAgent, Name: "Sub-agent", Category: "subagent", CurrentValue: strconv.FormatBool(subAgentEnabled)},
	)
	return options
}

func cloneProviderCatalog(src ProviderCatalog) ProviderCatalog {
	if len(src) == 0 {
		return nil
	}
	dst := make(ProviderCatalog, len(src))
	for name, p := range src {
		dst[name] = p
	}
	return dst
}

// reloadPersistedConfig applies the latest session bindings after a manager
// reload. A session may be opened by more than one adapter/process, so the
// manager's optimistic-lock cursor and the Runtime's in-memory binding must be
// refreshed together before another option is changed.
func (r *SessionRuntime) reloadPersistedConfig(manager *session.Manager) error {
	if manager == nil {
		return nil
	}
	if err := r.ReloadAdditionalDirectories(manager); err != nil {
		return err
	}
	p, providerName, model, mode, thinking := r.ConfigSnapshot()
	if p == nil {
		return fmt.Errorf("session provider is unavailable")
	}
	if entry, ok := manager.GetLatestModelChange(); ok {
		if entry.Provider != "" && !strings.EqualFold(entry.Provider, providerName) {
			var switchErr error
			p, switchErr = r.providerByName(entry.Provider)
			if switchErr != nil {
				return switchErr
			}
			providerName = entry.Provider
		}
		resolved, err := providerfactory.ResolveModelID(p, entry.ModelID)
		if err != nil {
			return err
		}
		model = resolved
	}
	if entry, ok := manager.GetLatestModeChange(); ok && strings.TrimSpace(entry.Mode) != "" {
		_, resolved, err := r.ResolvePolicy(entry.Mode, "", "")
		if err != nil {
			return err
		}
		mode = resolved
	}
	if entry, ok := manager.GetLatestThinkingLevelChange(); ok && strings.TrimSpace(entry.ThinkingLevel) != "" {
		resolved, err := ValidateThinkingLevel(entry.ThinkingLevel)
		if err != nil {
			return err
		}
		thinking = resolved
	}
	r.mu.Lock()
	r.Provider = p
	r.ProviderName = providerName
	r.Model = model
	r.Mode = mode
	r.ThinkingLevel = thinking
	r.LastUsed = time.Now()
	r.mu.Unlock()
	return nil
}

// SetMode applies one requested session mode through the shared resolver,
// persists the canonical mode entry, and updates the Runtime binding. It is the
// single mode-mutation entry point for every adapter: mode selection does not
// depend on a provider/model catalog, so this is deliberately separate from
// SetConfigOption.
func (r *SessionRuntime) SetMode(value string) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	_, _, _, currentMode, _ := r.ConfigSnapshot()
	return r.applyModeOption(currentMode, strings.TrimSpace(value))
}

// SetThinkingLevel applies one requested thinking-level selection, persists
// the canonical entry, and updates the Runtime binding. It mirrors SetMode:
// the selection does not depend on a provider/model catalog. Adapters that
// render a full config catalog should still prefer SetConfigOption so model
// capability validation stays in one place.
func (r *SessionRuntime) SetThinkingLevel(value string) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	level, err := ValidateThinkingLevel(value)
	if err != nil {
		return err
	}
	r.mu.RLock()
	manager := r.Manager
	r.mu.RUnlock()
	if manager != nil {
		if _, err := manager.AppendThinkingLevelChange(string(level)); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.ThinkingLevel = level
	r.LastUsed = time.Now()
	r.mu.Unlock()
	return nil
}

// applyModeOption resolves, persists, and applies one mode value. Every
// mode-write path shares it so each persists exactly the
// same replay entry after the same source/mode resolution.
func (r *SessionRuntime) applyModeOption(currentMode, value string) error {
	resolution, mode, err := r.ResolvePolicy(currentMode, value, "")
	if err != nil {
		return err
	}
	_ = resolution
	r.mu.RLock()
	manager := r.Manager
	team := r.Expert != nil && r.Expert.Team
	r.mu.RUnlock()
	if mode == ModeOS && team {
		return fmt.Errorf("OS mode only supports bash and cannot run an expert team")
	}
	if manager != nil {
		if _, err := manager.AppendModeChange(mode); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.Mode = mode
	r.LastUsed = time.Now()
	r.mu.Unlock()
	return nil
}

// SetConfigOption validates, persists, and applies one mutable session option.
// Persistence happens before the in-memory binding changes so failed requests
// cannot leave a runtime ahead of its session history.
func (r *SessionRuntime) SetConfigOption(id, value string) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	value = strings.TrimSpace(value)
	if id == "" || (value == "" && id != ConfigOptionExpert) {
		return fmt.Errorf("config option id and value are required")
	}
	if id == ConfigOptionExpert {
		return r.SetExpert(value)
	}
	if id == ConfigOptionEndless {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		action := "off"
		if enabled {
			action = "on"
		}
		_, _, err = r.ApplyEndlessCommand([]string{action})
		return err
	}
	p, providerName, currentModel, currentMode, currentThinking := r.ConfigSnapshot()
	if p == nil {
		return fmt.Errorf("session provider is unavailable")
	}
	r.mu.RLock()
	manager := r.Manager
	r.mu.RUnlock()
	if manager != nil {
		// A session can be opened by more than one thin adapter. Refresh the
		// optimistic-lock leaf before appending a new binding so a prior write
		// from another adapter is preserved rather than reported as a conflict.
		if err := manager.Reload(); err != nil {
			return err
		}
		if err := r.reloadPersistedConfig(manager); err != nil {
			return err
		}
		p, providerName, currentModel, currentMode, currentThinking = r.ConfigSnapshot()
	}
	switch id {
	case ConfigOptionProvider:
		target, err := r.providerByName(value)
		if err != nil {
			return err
		}
		targetName := value
		matchedCatalog := false
		r.mu.RLock()
		catalog := cloneProviderCatalog(r.Providers)
		r.mu.RUnlock()
		for name := range catalog {
			if strings.EqualFold(name, value) {
				targetName = name
				matchedCatalog = true
				break
			}
		}
		if !matchedCatalog && target.Name() != "" {
			targetName = target.Name()
		}
		var currentModelID string
		if currentModel != nil {
			currentModelID = currentModel.ID
		}
		model := target.GetModel(currentModelID)
		if model == nil {
			models := target.Models()
			if len(models) > 0 {
				model = models[0]
			}
		}
		if model == nil {
			return fmt.Errorf("provider %q has no usable model", targetName)
		}
		if manager != nil {
			if _, err := manager.AppendModelChange(targetName, model.ID); err != nil {
				return err
			}
		}
		r.mu.Lock()
		r.Provider = target
		r.ProviderName = targetName
		r.Model = model
		r.LastUsed = time.Now()
		r.mu.Unlock()
		return nil
	case ConfigOptionModel:
		// The model option value is provider-qualified: the first segment names
		// the target provider and the remainder is the raw model ID, which may
		// itself contain slashes (aggregator gateways). A value without a
		// qualifier keeps the historical raw-ID behavior.
		var model *provider.Model
		if strings.Contains(value, "/") {
			qualifiedProvider, _, parseErr := providerfactory.ParseQualifiedModel(value)
			if parseErr != nil {
				return parseErr
			}
			if !strings.EqualFold(qualifiedProvider, providerName) {
				target, switchErr := r.providerByName(qualifiedProvider)
				if switchErr != nil {
					return switchErr
				}
				p = target
				providerName = qualifiedProvider
			}
			resolved, err := providerfactory.ResolveQualifiedModel(p, providerName, value)
			if err != nil {
				return err
			}
			model = resolved
		} else {
			resolved, err := providerfactory.ResolveModelID(p, value)
			if err != nil {
				return err
			}
			model = resolved
		}
		if manager != nil {
			if _, err := manager.AppendModelChange(providerName, model.ID); err != nil {
				return err
			}
		}
		r.mu.Lock()
		r.Provider = p
		r.ProviderName = providerName
		r.Model = model
		r.LastUsed = time.Now()
		r.mu.Unlock()
		return nil
	case ConfigOptionMode:
		return r.applyModeOption(currentMode, value)
	case ConfigOptionThinkingLevel:
		if currentModel == nil || !currentModel.Reasoning {
			return fmt.Errorf("config option %q is unavailable for model %q", ConfigOptionThinkingLevel, providerfactory.QualifiedModel(providerName, currentModel))
		}
		thinking, err := ValidateThinkingLevel(value)
		if err != nil {
			return err
		}
		if manager != nil {
			if _, err := manager.AppendThinkingLevelChange(string(thinking)); err != nil {
				return err
			}
		}
		r.mu.Lock()
		r.ThinkingLevel = thinking
		r.LastUsed = time.Now()
		r.mu.Unlock()
		return nil
	default:
		_ = currentModel
		_ = currentThinking
		return fmt.Errorf("unsupported config option %q", id)
	}
}

func (r *SessionRuntime) providerByName(name string) (provider.Provider, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("provider is required")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for catalogName, p := range r.Providers {
		if strings.EqualFold(catalogName, name) && p != nil {
			return p, nil
		}
	}
	if strings.EqualFold(r.ProviderName, name) && r.Provider != nil {
		return r.Provider, nil
	}
	return nil, fmt.Errorf("provider %q is not available", name)
}

// UnbindSession clears persisted session identity while retaining reusable
// Runtime-owned resources for a frontend that will lazily create another session.
func (r *SessionRuntime) UnbindSession() error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return fmt.Errorf("agent runtime is closed")
	}
	// A detached frontend must not keep admitting work against the session it
	// just left. Retire the queue and the in-memory execution projection here;
	// the adapter that owned any active loop remains responsible for its own
	// terminal transition (resetAgent/Shutdown).
	staleSubmissions := r.Submissions
	residence := r.execResidence
	r.execResidence = nil
	r.Submissions = nil
	r.Execution = nil
	r.Decisions = nil
	r.clearReadinessLocked()
	r.ID = ""
	// Active skills are session-scoped. Unbinding must not leak them into the
	// next session lazily created by the same frontend.
	r.ActiveSkills = nil
	r.Source = r.EntrySource
	r.Policy.Source = r.Source
	r.Manager = nil
	r.LastUsed = time.Now()
	r.mu.Unlock()
	if residence != nil {
		residence.Close()
	}
	if staleSubmissions != nil {
		releaseSubmissionCoordinator(staleSubmissions)
	}
	return r.rehydrateBoundResources()
}

type Builder struct {
	Settings     *config.Settings
	SandboxLevel sandbox.Level
}

// RegistryHook injects adapter-specific tools into a fully initialized shared
// runtime. Hooks run after core tools are registered and before MCP connects,
// so MCP tools see the final registry without owning Runtime lifecycle.
type RegistryHook func(*SessionRuntime) error

// BuildOptions are the resource-affecting session capabilities. They are kept
// separate from adapter-specific presentation and approval options.
type BuildOptions struct {
	ID               string
	Source           RuntimeSource
	WorkDir          string
	Manager          *session.Manager
	Workflows        bool
	Browser          bool
	ArtifactEnabled  bool
	RegistryHooks    []RegistryHook
	ServiceReadiness string
	RequestedMode    string
	// MCP controls how configured MCP servers are connected during build. The
	// zero value preserves strict, synchronous connection; an interactive entry
	// point defers it so a slow server cannot freeze first paint.
	MCP MCPConnectPolicy
}

// MCPConnectPolicy controls how the shared Runtime connects configured MCP
// servers during build.
type MCPConnectPolicy struct {
	// Deferred skips connecting configured servers during build. The entry point
	// connects them later through ConnectDeferredMCP, keeping an interactive
	// surface responsive while a slow server starts.
	Deferred bool
	// Optional tolerates individual server failures instead of aborting build.
	// Tolerated failures are exposed through MCPConnectFailures.
	Optional bool
	// OverallTimeout bounds the whole connection group independently of the
	// per-operation timeouts. Zero uses only the per-operation timeouts.
	OverallTimeout time.Duration
}

// RefreshOptions are mutable resource-affecting session capabilities.
type RefreshOptions struct {
	Workflows bool
	Browser   bool
	// ActiveSkills replaces the Runtime's active skill set when non-nil. A nil
	// map preserves the current set, which is what expert/browser/session
	// refreshes require; pass an empty map to clear all active skills.
	ActiveSkills map[string]bool
}

// ContextResources are the shared context/skill inputs used by a session runtime.
type ContextResources struct {
	SkillsMgr    *skills.Manager
	ExtraContext string
	RuleContent  string
}

// Build constructs context, skills, sandbox, tools and MCP connections for one
// session. The caller owns the returned runtime and must call Close on failures
// after successful construction or when the session is evicted.
func (b Builder) Build(ctx context.Context, opts BuildOptions) (*SessionRuntime, error) {
	if b.Settings == nil {
		return nil, fmt.Errorf("agent runtime settings are required")
	}
	if opts.WorkDir == "" {
		return nil, fmt.Errorf("agent runtime work directory is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// Migration is a property of attaching a session to the Runtime, not of
	// whichever entry point performs the attach: run the same single migration
	// entry point Builder-shared runtimes (TUI/CLI) would otherwise skip.
	if opts.Manager != nil && opts.Manager.GetHeader() != nil {
		if err := opts.Manager.MigrateToEventStore(context.Background()); err != nil {
			return nil, fmt.Errorf("migrate session content to EventStore: %w", err)
		}
	}

	expertBundle, err := resolveBoundExpertBundle(opts.WorkDir, opts.Manager)
	if err != nil {
		return nil, err
	}
	resources, err := LoadContextResourcesWithExpert(b.Settings, opts.WorkDir, opts.Workflows, opts.Browser, expertBundle)
	if err != nil {
		return nil, err
	}
	skillsMgr, extraContext := resources.SkillsMgr, resources.ExtraContext

	sandboxMgr := sandbox.NewManagerWithOptions(opts.WorkDir, b.Settings.Sandbox.Options())
	if err := sandboxMgr.SetLevel(min(b.SandboxLevel, b.Settings.Sandbox.EffectiveLevel())); err != nil {
		return nil, fmt.Errorf("sandbox for work directory: %w", err)
	}
	registry, err := BuildRegistry(opts.WorkDir, sandboxMgr, b.Settings, RegistryPolicy{
		RegisterDefaults: true,
		EnablePlanTool:   DefaultPlanToolPolicy(b.Settings),
		SkillsMgr:        skillsMgr,
		Browser:          opts.Browser,
		ImageGeneration:  true,
	})
	if err != nil {
		return nil, err
	}

	resolved, err := resolveManagerSource(opts.Manager, SourceResolutionInput{Requested: opts.Source})
	if err != nil {
		return nil, err
	}
	replayedMode, err := replayPersistedMode(opts.Manager, resolved, opts.Source)
	if err != nil {
		return nil, err
	}
	var inputs *InputMaterializer
	var attachments *AttachmentService
	if opts.Manager != nil {
		inputs, err = NewInputMaterializer(opts.Manager.GetSessionDir(), opts.WorkDir, DefaultInputPolicy())
		if err != nil {
			return nil, err
		}
		attachments, err = NewAttachmentService(opts.Manager.GetSessionDir(), DefaultAttachmentPolicy())
		if err != nil {
			return nil, err
		}
	}
	runtime := &SessionRuntime{
		ID:                  opts.ID,
		Source:              resolved.Source,
		EntrySource:         opts.Source,
		Policy:              PolicyForSource(resolved.Source, ""),
		WorkDir:             opts.WorkDir,
		Mode:                replayedMode,
		Manager:             opts.Manager,
		Inputs:              inputs,
		Attachments:         attachments,
		Registry:            registry,
		SandboxMgr:          sandboxMgr,
		sandboxFloor:        &b.SandboxLevel,
		SkillsMgr:           skillsMgr,
		ExtraContext:        extraContext,
		baseExtraContext:    extraContext,
		RuleContent:         resources.RuleContent,
		LastUsed:            time.Now(),
		ArtifactEnabled:     opts.ArtifactEnabled,
		BrowserEnabled:      opts.Browser,
		WebSearchEnabled:    b.Settings.IsWebSearchEnabled(),
		imageGenerationTool: registryExposesImageGeneration(registry),
		resourceSettings:    b.Settings,
		resourceWorkflows:   opts.Workflows,
		resourceBrowser:     opts.Browser,
	}
	runtime.Mailbox = agent.NewMemberMailbox()
	runtime.ExpertCenter = &expert.Center{ProjectDir: opts.WorkDir}
	if err := runtime.refreshExpertBinding(); err != nil {
		return nil, err
	}
	if opts.ServiceReadiness != "" {
		if err := runtime.configureReadiness(ctx, opts.ServiceReadiness, opts.RequestedMode); err != nil {
			return nil, err
		}
	}
	if err := runtime.ApplyRegistryHooks(opts.RegistryHooks); err != nil {
		return nil, err
	}
	registerContainerClient(runtime)
	if opts.MCP.Deferred {
		// The entry point owns connecting configured servers later through
		// ConnectDeferredMCP, so a slow server cannot block first paint.
		runtime.mcpDeferred = true
		runtime.mcpOverallTimeout = opts.MCP.OverallTimeout
		return runtime, nil
	}
	servers, err := mcp.LoadConfiguredServers(opts.WorkDir)
	if err != nil {
		return nil, err
	}
	clients, failures, err := mcp.ConnectServersWithOptions(ctx, servers, registry, mcp.Callbacks{}, mcp.ConnectOptions{
		Optional:       opts.MCP.Optional,
		OverallTimeout: opts.MCP.OverallTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("connect MCP servers: %w", err)
	}
	runtime.MCPClients = clients
	runtime.recordMCPFailures(failures)
	return runtime, nil
}

// ApplyRegistryHooks injects adapter-owned tools into this Runtime. It is
// intentionally limited to Registry mutation; policy resolution, sandbox,
// allow rules, session ownership and run lifecycle remain Runtime-owned.
func (r *SessionRuntime) ApplyRegistryHooks(hooks []RegistryHook) error {
	if err := r.ensureOpen(); err != nil {
		return err
	}
	// Hooks commonly need Runtime-owned facts (for example the effective
	// multi-agent capability). Do not invoke third-party adapter callbacks
	// while holding r.mu: those helpers correctly take r.mu.RLock and would
	// otherwise self-deadlock the build path.
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return fmt.Errorf("agent runtime is closed")
	}
	r.mu.RUnlock()
	for _, hook := range hooks {
		if hook == nil {
			continue
		}
		if err := hook(r); err != nil {
			return err
		}
	}
	return nil
}

// RefreshResources reloads context files and skills, synchronizes the shared
// skill_ref/browser tools, and updates the Runtime fields atomically after all
// validation succeeds. It always resolves the current persisted expert binding
// before loading resources, so lazy session attachment and expert bind/unbind
// cannot leave package skills or prompts from a previous session behind.
// Adapter-specific AgentManager and optional tools are deliberately outside
// this method.
func (r *SessionRuntime) RefreshResources(settings *config.Settings, opts RefreshOptions) error {
	if r == nil {
		return fmt.Errorf("agent runtime is nil")
	}
	if settings == nil {
		return fmt.Errorf("agent runtime settings are required")
	}
	if err := r.ensureOpen(); err != nil {
		return err
	}
	r.mu.RLock()
	if r.closed {
		r.mu.RUnlock()
		return fmt.Errorf("agent runtime is closed")
	}
	workDir := r.WorkDir
	manager := r.Manager
	r.mu.RUnlock()

	expertBundle, err := resolveBoundExpertBundle(workDir, manager)
	if err != nil {
		return err
	}
	resources, err := LoadContextResourcesWithExpert(settings, workDir, opts.Workflows, opts.Browser, expertBundle)
	if err != nil {
		return err
	}
	skillsMgr, extraContext := resources.SkillsMgr, resources.ExtraContext
	// A nil ActiveSkills means an internal resource refresh must preserve the
	// session's current activation set. A non-nil set (including an empty map)
	// is an explicit replacement, so unknown/disabled names fail closed rather
	// than disappearing silently.
	desiredSkills := opts.ActiveSkills
	strictSkills := desiredSkills != nil
	if desiredSkills == nil {
		r.mu.RLock()
		desiredSkills = cloneActiveSkills(r.ActiveSkills)
		r.mu.RUnlock()
	}
	activeContext, resolvedActiveSkills, err := activeSkillsContext(skillsMgr, desiredSkills, strictSkills)
	if err != nil {
		return err
	}
	var binding *ExpertBinding
	if expertBundle != nil {
		binding = newExpertBinding(expertBundle)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	// A concurrent BindSession/UnbindSession changed the authoritative manager
	// while the potentially expensive context load was in progress. Do not
	// publish resources resolved for the wrong session.
	if r.WorkDir != workDir || r.Manager != manager {
		return fmt.Errorf("session identity changed while refreshing runtime resources")
	}
	if r.Registry != nil {
		r.Registry.Register(tools.NewSkillRefTool(skillsMgr))
	}
	r.synchronizeCoreToolsLocked(opts.Browser, r.WebSearchEnabled, settings)
	r.Expert = binding
	r.SkillsMgr = skillsMgr
	r.baseExtraContext = extraContext
	r.ActiveSkills = resolvedActiveSkills
	r.ExtraContext = extraContext + activeContext
	r.RuleContent = resources.RuleContent
	r.resourceSettings = settings
	r.syncSandboxLocked()
	r.resourceWorkflows = opts.Workflows
	r.resourceBrowser = opts.Browser
	r.BrowserEnabled = opts.Browser
	r.LastUsed = time.Now()
	return nil
}

// SetActiveSkills replaces this session's activated-skill set. It reloads the
// shared context/skill resources through the same path used by every adapter,
// so newly installed skills and edited SKILL.md content take effect and the
// resulting ExtraContext is composed once by the Runtime. Unknown or disabled
// names fail closed and leave the previous set in place.
func (r *SessionRuntime) SetActiveSkills(names []string) error {
	if r == nil {
		return fmt.Errorf("agent runtime is nil")
	}
	if err := r.ensureOpen(); err != nil {
		return err
	}
	desired := activeSkillSet(names)
	r.mu.RLock()
	settings := r.resourceSettings
	workflows := r.resourceWorkflows
	browserEnabled := r.resourceBrowser
	r.mu.RUnlock()
	if settings != nil {
		return r.RefreshResources(settings, RefreshOptions{
			Workflows: workflows, Browser: browserEnabled, ActiveSkills: desired,
		})
	}
	// Runtimes built without assembly settings (bare tests and a few
	// compatibility attaches) still need a working activation path. Recompose
	// from the currently loaded manager without reloading from disk.
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	activeContext, resolved, err := activeSkillsContext(r.SkillsMgr, desired, true)
	if err != nil {
		return err
	}
	base := r.baseExtraContext
	if base == "" && len(r.ActiveSkills) == 0 {
		// Bare runtimes may only have ExtraContext populated by an attach path.
		// Adopt it as the stable base the first time activation is requested.
		base = r.ExtraContext
		r.baseExtraContext = base
	}
	r.ActiveSkills = resolved
	r.ExtraContext = base + activeContext
	r.LastUsed = time.Now()
	return nil
}

// ActiveSkillsSnapshot returns the session's active skill names in sorted
// order. Adapters use it to seed their activation UI; they must not maintain a
// second activation set.
func (r *SessionRuntime) ActiveSkillsSnapshot() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return sortedActiveSkills(r.ActiveSkills)
}

// ActivatedSkillsSnapshot returns the skill names whose full content is
// currently composed into this session's context. It is the explicit active
// set plus the capability-injected skills (browser and workflow), so adapters
// can distinguish a merely loaded skill from an activated one without owning a
// second activation model.
func (r *SessionRuntime) ActivatedSkillsSnapshot() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	names := sortedActiveSkills(r.ActiveSkills)
	browserEnabled := r.BrowserEnabled
	workflows := r.resourceWorkflows
	manager := r.SkillsMgr
	r.mu.RUnlock()

	injected := make([]string, 0, 2)
	// Capability-injected skills only count while the shared manager can still
	// resolve them; a globally disabled skill has no content in the context.
	if browserEnabled && manager != nil && manager.Get(browser.SkillName) != nil {
		injected = append(injected, browser.SkillName)
	}
	if workflows && manager != nil && manager.Get(workflow.SkillName) != nil {
		injected = append(injected, workflow.SkillName)
	}
	if len(injected) == 0 {
		return names
	}
	set := make(map[string]bool, len(names)+len(injected))
	for _, name := range names {
		set[name] = true
	}
	for _, name := range injected {
		set[name] = true
	}
	return sortedActiveSkills(set)
}

// BaseExtraContext returns ExtraContext without active-skill content. Bare
// runtimes that never went through resource assembly fall back to ExtraContext.
func (r *SessionRuntime) BaseExtraContext() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.baseExtraContext != "" {
		return r.baseExtraContext
	}
	return r.ExtraContext
}

func sortedActiveSkills(active map[string]bool) []string {
	if len(active) == 0 {
		return nil
	}
	names := make([]string, 0, len(active))
	for name, enabled := range active {
		if enabled {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// currentExtraContext is the factory provider used by manager-built top-level
// agents. Reading it at build time keeps ESM workers, /agent agents, and
// mailbox continuations aligned with mid-session context changes.
func (r *SessionRuntime) currentExtraContext() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.ExtraContext
}

// rehydrateBoundResources refreshes the resolved expert binding after a
// runtime is attached to, detached from, or explicitly rebound to a session.
// Older compatibility paths without assembly settings still refresh the
// binding; production builders and AttachSessionResources provide settings so
// expert package skills share the normal Runtime-owned resource path.
func (r *SessionRuntime) rehydrateBoundResources() error {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	settings := r.resourceSettings
	workflows := r.resourceWorkflows
	browserEnabled := r.resourceBrowser
	r.mu.RUnlock()
	if settings == nil {
		return r.refreshExpertBinding()
	}
	return r.RefreshResources(settings, RefreshOptions{Workflows: workflows, Browser: browserEnabled})
}

// RefreshResourceSettings replaces the settings snapshot that backs mutable
// registry tools, then re-applies the session's current capability flags. It is
// the settings-only counterpart to RefreshResources for adapters whose settings
// changed without changing context, Skills, or MCP resources.
func (r *SessionRuntime) RefreshResourceSettings(settings *config.Settings) {
	if r == nil || settings == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.resourceSettings = settings
	r.syncSandboxLocked()
	r.synchronizeCoreToolsLocked(r.BrowserEnabled, r.WebSearchEnabled, settings)
	r.LastUsed = time.Now()
}

// RefreshProviderCatalog replaces the selectable provider catalog and rebinds
// this session's current provider/model to the matching fresh catalog instance
// when one exists. It preserves mode, thinking, and persisted selections; only
// the constructed provider objects change. Adapters call it after a
// process-level provider write so an already-open session does not keep using
// credentials or endpoints from the startup snapshot until a restart.
func (r *SessionRuntime) RefreshProviderCatalog(catalog ProviderCatalog) error {
	if r == nil {
		return fmt.Errorf("session runtime is required")
	}
	if err := r.ensureOpen(); err != nil {
		return err
	}
	current, providerName, model, _, _ := r.ConfigSnapshot()
	if strings.TrimSpace(providerName) == "" && current != nil {
		providerName = current.Name()
	}
	providers := cloneProviderCatalog(catalog)
	if providers == nil {
		providers = ProviderCatalog{}
	}
	var target provider.Provider
	resolvedName := providerName
	for name, candidate := range providers {
		if candidate != nil && strings.EqualFold(name, providerName) {
			target = candidate
			resolvedName = name
			break
		}
	}
	if target == nil {
		// The current provider is no longer selectable (removed by an
		// administrative write). Keep the existing binding alive for the active
		// session, but publish the new catalog so future switches use it.
		r.mu.Lock()
		if !r.closed {
			r.Providers = providers
			r.LastUsed = time.Now()
		}
		r.mu.Unlock()
		return nil
	}
	resolvedModel := model
	if model != nil {
		resolved, err := providerfactory.ResolveModelID(target, model.ID)
		if err != nil {
			if current != nil {
				r.mu.Lock()
				if !r.closed {
					r.Providers = providers
					r.LastUsed = time.Now()
				}
				r.mu.Unlock()
			}
			return err
		}
		resolvedModel = resolved
	} else {
		models := target.Models()
		if len(models) == 0 {
			return fmt.Errorf("provider %q has no usable model", resolvedName)
		}
		resolvedModel = models[0]
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("agent runtime is closed")
	}
	providers[resolvedName] = target
	r.Providers = providers
	r.Provider = target
	r.ProviderName = resolvedName
	r.Model = resolvedModel
	r.LastUsed = time.Now()
	return nil
}

// SynchronizeCoreTools applies mutable registry tools that have no adapter
// dependency and records the capability state that produced them, so later
// context/expert refreshes keep the same tools. It is safe to call when context
// content itself is unchanged.
func (r *SessionRuntime) SynchronizeCoreTools(browserEnabled, webSearchEnabled bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	// Adapters project session capability toggles through this method. Keep the
	// Runtime snapshot aligned; otherwise RefreshResources/SetExpert would
	// reconcile tools against a stale flag and silently drop web search.
	r.BrowserEnabled = browserEnabled
	r.WebSearchEnabled = webSearchEnabled
	r.resourceBrowser = browserEnabled
	r.synchronizeCoreToolsLocked(browserEnabled, webSearchEnabled, r.resourceSettings)
}

// synchronizeCoreToolsLocked reconciles the conditional core tools whose
// availability is capability/settings driven. It is the single refresh surface
// for these tools so build, capability changes, and resource refresh cannot
// drift apart.
func (r *SessionRuntime) synchronizeCoreToolsLocked(browserEnabled, webSearchEnabled bool, settings *config.Settings) {
	if r.Registry == nil {
		return
	}
	if browserEnabled {
		browser.RegisterTool(r.Registry)
	} else {
		browser.RemoveTool(r.Registry)
	}
	if r.imageGenerationTool {
		if settings != nil && settings.IsImageGenerationEnabled() {
			r.Registry.Register(tools.NewImageGenerationTool(settings))
		} else {
			r.Registry.Remove("image_generation")
		}
	}
	if settings != nil {
		if webSearchEnabled {
			r.Registry.Register(tools.NewWebSearchTool(settings))
			if settings.WebSearchBackend() == config.WebSearchBackendDeepSeek {
				r.Registry.Register(tools.NewWebFetchTool(settings))
			} else {
				r.Registry.Remove("web_fetch")
			}
		} else {
			r.Registry.Remove("web_search")
			r.Registry.Remove("web_fetch")
		}
	}
}

// activeSkillsContext is the single assembler for activated-skill prompt
// content. It returns the concatenated context and the resolved set (sorted,
// with disabled or missing skills pruned in lenient mode). Strict mode is used
// for explicit user/API activation so a bad request cannot silently do nothing.
func activeSkillsContext(manager *skills.Manager, active map[string]bool, strict bool) (string, map[string]bool, error) {
	if len(active) == 0 {
		return "", nil, nil
	}
	resolved := make(map[string]bool, len(active))
	names := make([]string, 0, len(active))
	for raw, enabled := range active {
		if !enabled {
			continue
		}
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if manager == nil || manager.Get(name) == nil {
			if strict {
				return "", nil, fmt.Errorf("skill not found: %s", name)
			}
			continue
		}
		resolved[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	var context strings.Builder
	for _, name := range names {
		context.WriteString(manager.BuildSkillContext(name))
	}
	return context.String(), resolved, nil
}

func cloneActiveSkills(active map[string]bool) map[string]bool {
	if len(active) == 0 {
		return nil
	}
	clone := make(map[string]bool, len(active))
	for name, enabled := range active {
		if enabled {
			clone[name] = true
		}
	}
	return clone
}

func activeSkillSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" {
			set[name] = true
		}
	}
	return set
}

// BuildActiveSkillsContext assembles activated-skill prompt content through the
// same sorted/strict implementation the Runtime uses. Adapters that operate
// before a SessionRuntime exists (the TUI pre-session draft) call this instead
// of concatenating skill text themselves.
func BuildActiveSkillsContext(manager *skills.Manager, names []string) (string, error) {
	context, _, err := activeSkillsContext(manager, activeSkillSet(names), true)
	return context, err
}

// LoadContextResources loads context files, project/global skills, and rules.
// It is shared by all adapters; adapters choose only the requested capabilities.
func LoadContextResources(settings *config.Settings, workDir string, workflows, browserEnabled bool) (*ContextResources, error) {
	return LoadContextResourcesWithExpert(settings, workDir, workflows, browserEnabled, nil)
}

// LoadContextResourcesWithExpert additionally loads skills packaged with a
// resolved expert bundle. Expert skills are session-scoped Runtime resources:
// they shadow ordinary project/global skills of the same name without creating
// an adapter-owned skills path. Embedded bundles are read directly from their
// fs.FS, so packaged binaries do not depend on a source checkout.
func LoadContextResourcesWithExpert(settings *config.Settings, workDir string, workflows, browserEnabled bool, expertBundle *expert.Bundle) (*ContextResources, error) {
	if workflows {
		if _, _, err := workflow.EnsureProjectSkill(workDir); err != nil {
			return nil, fmt.Errorf("create workflow skill: %w", err)
		}
	}
	projectSkillDirs := skills.ProjectSkillDirs(workDir)
	if expertBundle != nil && expertBundle.SkillsDir != "" && expertBundle.SkillsFS == nil {
		// NewManagerWithProjectDirs loads the first directory last, giving the
		// session-bound expert package its documented highest local precedence.
		projectSkillDirs = append([]string{expertBundle.SkillsDir}, projectSkillDirs...)
	}
	skillsMgr := skills.NewManagerWithProjectDirs(settings.GetGlobalSkillsDir(), projectSkillDirs)
	_ = skillsMgr.Load()
	if expertBundle != nil && expertBundle.SkillsDir != "" && expertBundle.SkillsFS != nil {
		if err := skillsMgr.LoadFS(expertBundle.SkillsFS, expertBundle.SkillsDir, "expert"); err != nil {
			return nil, fmt.Errorf("load expert package skills: %w", err)
		}
	}

	var extraContext string
	if settings.ContextFiles.Enabled {
		result := contextfiles.LoadContextFiles(workDir, config.ConfigDir(), settings.ContextFiles.ExtraFiles)
		extraContext = contextfiles.BuildContextString(result)
	}
	extraContext += skillsMgr.BuildAllSkillsContext()
	if workflows {
		extraContext += skillsMgr.BuildSkillContext(workflow.SkillName)
	}
	if browserEnabled {
		extraContext += skillsMgr.BuildSkillContext(browser.SkillName)
	}
	return &ContextResources{SkillsMgr: skillsMgr, ExtraContext: extraContext, RuleContent: contextfiles.LoadRuleFile(workDir)}, nil
}

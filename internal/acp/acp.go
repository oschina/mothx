package acp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/cron"
	"github.com/oschina/mothx/internal/dao"
	"github.com/oschina/mothx/internal/debugpprof"
	"github.com/oschina/mothx/internal/doctor"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/provider"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/serve"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/systeminit"
	"github.com/oschina/mothx/internal/tools"
	"github.com/oschina/mothx/internal/util"
	appversion "github.com/oschina/mothx/internal/version"
)

const protocolVersion = 1
const maxRequestBytes = 10 << 20

var errEmptyMessage = errors.New("empty message")

const mothxExtensionNamespace = "mothx.dev"

// esmSteeringMessages adapts the shared, persisted ESM objective into an ACP
// prompt run. It owns no state and does not schedule work; the source only
// emits a changed objective at an Agent loop steering boundary.
func esmSteeringMessages(settings *config.Settings, sessionID string) func() []provider.Message {
	if settings == nil || settings.GetSessionDir() == "" || sessionID == "" {
		return nil
	}
	return esm.NewSteeringSource(esm.NewStore(settings.GetSessionDir()), sessionID).Next
}

// Decision deadline defaults. RunOptions/CLI flags/env may extend them; the
// zero value always falls back to these documented ACP defaults.
// defaultPermissionTimeout bounds how long an ACP approval decision may stay
// pending. It is aligned with the question deadline: reading a risky command
// routinely takes longer than a few seconds, and a short deadline denies the
// tool call while the user is still deciding.
const (
	defaultPermissionTimeout = 5 * time.Minute
	defaultQuestionTimeout   = 5 * time.Minute
)

type RunOptions struct {
	Version    string
	Provider   string
	Model      string
	Mode       string
	Thinking   string
	Sandbox    bool
	Verbose    bool
	Debug      bool
	MultiAgent bool
	Workflows  bool
	WebSearch  bool
	Browser    bool
	Artifact   bool
	// PermissionTimeout and QuestionTimeout configure the approval and
	// question decision deadlines (Go duration, injected from CLI flags or
	// MOTHX_ACP_PERMISSION_TIMEOUT / MOTHX_ACP_QUESTION_TIMEOUT). Zero values
	// fall back to defaultPermissionTimeout / defaultQuestionTimeout.
	PermissionTimeout time.Duration
	QuestionTimeout   time.Duration
}

type startupError struct {
	Code    string
	Message string
	Fix     string
	Cause   error
}

func (e *startupError) Error() string {
	if e == nil {
		return "ACP startup failed"
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Message
}

func (e *startupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

type server struct {
	channelServiceMu sync.Mutex
	channelService   *serve.ChannelService
	providerOAuth    providerfactory.OAuthFlow
	mu               sync.Mutex
	wmu              sync.Mutex

	// catalogMu guards the configuration plane (settings, p, providerName,
	// m, providers, providerStartup) which the read loop writes and the
	// session-op lanes read concurrently. See catalog.go.
	catalogMu sync.RWMutex

	settings *config.Settings
	allow    *config.AllowConfig
	cwd      string
	version  string

	p            provider.Provider
	providerName string
	m            *provider.Model
	providers    map[string]provider.Provider

	// providerStartup records why the resolved default provider could not be
	// constructed (missing API key, unknown provider, no usable model). It
	// never blocks the ACP host: management and configuration stay available
	// so clients can fix the provider, and execution entry points project it
	// as a structured RPC error until refreshProviderCatalog succeeds.
	providerStartup *startupError

	mode          string
	thinkingLevel provider.ThinkingLevel
	sbMgr         *sandbox.Manager
	skillsMgr     *skills.Manager
	extraContext  string
	ruleContent   string
	contextFiles  string

	multiAgent        bool
	workflows         bool
	browser           bool
	artifact          bool
	artifactOverride  bool
	sandboxOverride   bool
	webSearchOverride bool
	runtime           *agentruntime.SessionRuntime
	agentMgr          *agent.AgentManager

	sessions map[string]*sessionRuntime
	pending  map[string]chan json.RawMessage

	// inflight tracks the cancellable admission context of in-flight
	// session/prompt requests, keyed by the prompt request key. It lets
	// $/cancel_request and session/cancel abort a prompt that is still waiting for
	// (or assembling before) admission — before rt.promptID/rt.cancel exist, which
	// is the window a fully async prompt opens. Ownership still belongs to the
	// Runtime; this is only the adapter's cancellation projection.
	inflightMu sync.Mutex
	inflight   map[string]*promptInflight

	// ops serializes session-scoped request handling per session so a slow
	// lifecycle operation cannot head-of-line block the read loop. A nil value
	// runs jobs inline, keeping direct handler invocations synchronous.
	ops *sessionOpLanes

	// manageAsyncSlots bounds read-only network management probes dispatched
	// off the NDJSON read loop. A full pool returns a structured busy error
	// instead of allowing one client to spawn unbounded goroutines.
	manageAsyncSlots chan struct{}

	toolTitles       map[string]string
	mcpNotify        map[string]bool
	initialized      bool
	protocolVersion  int
	otherRequestSeen bool
	// advertisedV2Caps flattens the v2 agent capabilities negotiated at
	// initialize so capability-gated methods can answer -32601 consistently
	// with what the Client was told. Keyed by dotted capability path.
	advertisedV2Caps    map[string]bool
	displayBackfillOnce sync.Once
	clientCaps          clientCapabilities

	// subagents tracks which child-agent lifecycle events were already
	// projected per session so exactly one started and one terminal subagent
	// event are emitted per agent ID. Keyed by sessionID\x00agentID.
	subagents map[string]*subagentProjection

	// jobTerminals tracks the projected Agent-owned terminal state of async
	// bash jobs so a terminal is announced once and its exitStatus reported
	// once, before it drops out of the background-work list. Keyed by
	// sessionID\x00terminalID.
	jobTerminals map[string]string

	// workspaceCwd and workspaceAdditionalDirectories are negotiated during
	// initialize and define the only roots this ACP process may expose. They
	// remain empty for direct/unit fixtures that do not negotiate workspace
	// metadata.
	workspaceCwd                   string
	workspaceAdditionalDirectories []string

	// worktrees is the shared Runtime-owned worktree manager. It is the
	// identity/authorization authority for managed git worktrees; the ACP layer
	// only projects its methods and events.
	worktrees *agentruntime.WorktreeManager

	nextID int64
	r      *bufio.Reader
	w      io.Writer

	permissionTimeout time.Duration
	questionTimeout   time.Duration

	// cronMu guards the Phase 3 management-plane cron runtime: the shared
	// SQLite store, the in-process scheduler started idempotently on the first
	// mothx/manage/cron/* call, and the canonically constructed agent manager
	// that backs transient cron job runs.
	cronMu        sync.Mutex
	cronScheduler *cron.Scheduler
	cronStore     cron.CronStore
	cronAgentMgr  *agent.AgentManager

	// knowledgeMu guards the cached Runtime knowledge-base service. The cache
	// keeps the background index-job registry alive across management RPCs so
	// hosts that poll list/get observe scan progress and duplicate scan
	// requests converge on the single running job.
	knowledgeMu      sync.Mutex
	knowledgeService *agentruntime.KnowledgeBaseService

	// esmMu guards the ESM continuation coordinator of this process. The
	// coordinator only schedules; durable objective state and role policy stay
	// in internal/esm.
	esmMu          sync.Mutex
	esmCoordinator *esmCoordinator
}

type sessionRuntime struct {
	runtime   *agentruntime.SessionRuntime
	execution *agentruntime.ExecutionRuntime
	decisions *agentruntime.DecisionService
	id        string
	mgr       *session.Manager
	agent     agentpkg.Agent
	registry  *tools.Registry
	cancel    context.CancelFunc
	promptID  string
	// mailboxWakeCancel cancels the context used by an automatic continuation's
	// permission/question bridge. It is adapter-local because it bounds
	// protocol requests, never the Runtime Run itself.
	mailboxWakeCancel context.CancelFunc
	mailboxWakeCtx    context.Context
	// runID is the canonical durable run identity. promptID remains the ACP
	// request key used by $/cancel_request and must not be conflated with it.
	runID            string
	closed           bool
	terminalNotified bool
	// Lock ordering: server.mu is always acquired before cancelMu (e.g.
	// handleCancelRequest scans sessions under s.mu); code holding cancelMu
	// must never acquire s.mu.
	cancelMu sync.Mutex
	// ACP message IDs group streamed chunks into logical messages. A single
	// prompt can contain several model turns when tools are used, so IDs must
	// advance at each Agent turn. Otherwise text emitted after a tool is merged
	// into the pre-tool message by ACP clients and is rendered before the tool
	// execution that produced it.
	messageID        string
	thoughtMessageID string
	userMessageID    string
	streamSegment    int
	activeModel      *provider.Model
	activeMode       string
	activeThinking   provider.ThinkingLevel
	mcp              []*mcp.Client
	agentMgr         *agent.AgentManager
	// agentMgrMu guards agentMgr. It is a leaf lock: code holding it must never
	// acquire another session/server lock.
	agentMgrMu sync.RWMutex

	usageMu    sync.Mutex
	cost       float64
	usageCache cacheUsage
}

// cacheUsage holds the session-cumulative prompt-cache totals projected on
// usage_update under _meta["mothx.dev"] (feature key usageCacheProjection).
// One accumulator serves both the persisted-history seed and live usage
// events, so every surface computes the hit ratio on the same footing as the
// TUI, whose denominator is Usage.TotalInputTokens.
type cacheUsage struct {
	cacheRead  int
	cacheWrite int
	inputTotal int
}

func (c *cacheUsage) addTurn(cacheRead, cacheWrite, totalInput int) {
	c.cacheRead += cacheRead
	c.cacheWrite += cacheWrite
	c.inputTotal += totalInput
}

// meta projects the additive extension, or nil while no input token has been
// observed; clients that see no extension keep the standard ACP payload.
func (c cacheUsage) meta() map[string]any {
	if c.inputTotal <= 0 {
		return nil
	}
	return map[string]any{mothxExtensionNamespace: map[string]any{
		"cacheRead":        c.cacheRead,
		"cacheWrite":       c.cacheWrite,
		"totalInputTokens": c.inputTotal,
	}}
}

func (s *server) artifactEnabled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.artifact
}

func (s *server) effectiveSandboxEnabled(settings *config.Settings) bool {
	if s != nil && s.sandboxOverride {
		return true
	}
	return settings != nil && settings.Sandbox.Enabled
}

// applyApplicationSettings publishes freshly saved application settings and
// re-projects them into every live session runtime. Without this step a
// Desktop/WebUI settings save would only affect a later process start while
// the ACP configuration plane kept the startup snapshot.
func (s *server) applyApplicationSettings(settings *config.Settings) {
	if s == nil || settings == nil {
		return
	}
	updated := *settings
	// A CLI web-search flag is a process-lifetime policy override, matching the
	// artifact override below; an application-settings save must not disable it.
	if s.webSearchOverride {
		updated.WebSearch.Enabled = config.BoolPtr(true)
	}
	if s.sandboxOverride {
		updated.Sandbox.Enabled = true
	}
	s.publishSettings(&updated)
	updatedPointer := &updated
	type liveRuntime struct {
		id      string
		runtime *agentruntime.SessionRuntime
	}
	s.mu.Lock()
	runtimes := make([]liveRuntime, 0, len(s.sessions)+1)
	if s.runtime != nil {
		runtimes = append(runtimes, liveRuntime{runtime: s.runtime})
	}
	for _, session := range s.sessions {
		if session == nil || session.runtime == nil {
			continue
		}
		// Never swap a tool set under a live run. A running prompt re-reads
		// settings at its next admission (see handlePromptContext), so deferring
		// is safe and avoids losing tools mid-turn.
		session.cancelMu.Lock()
		running := session.promptID != ""
		session.cancelMu.Unlock()
		if running {
			continue
		}
		runtimes = append(runtimes, liveRuntime{id: session.id, runtime: session.runtime})
	}
	s.mu.Unlock()
	for _, item := range runtimes {
		item.runtime.RefreshResourceSettings(updatedPointer)
		// Re-resolve capability defaults so an application-settings save also
		// reaches sessions opened before the change. ConfigureCapabilities
		// still honors persisted per-session overrides, so explicit session
		// toggles are never downgraded to the global default.
		if err := item.runtime.ConfigureCapabilities(s.effectiveSandboxEnabled(&updated), s.browser, updated.IsWebSearchEnabled(), s.multiAgent); err != nil {
			log.Printf("[acp] refresh session capabilities: %v", err)
		}
	}
	// Desktop renders capability toggles from the session config catalog. Push
	// the refreshed projection so enabling search in Settings is visible in an
	// already-open composer without a session reload.
	for _, item := range runtimes {
		if item.id == "" {
			continue
		}
		s.notify(item.id, sessionUpdate{SessionUpdate: "config_option_update", ConfigOptions: s.sessionConfigOptions(item.id)})
	}
}

// applyACPArtifactSetting updates the ACP/Desktop policy for subsequent runs
// without moving the setting into Electron-owned presentation storage. A CLI
// override remains authoritative for the lifetime of this ACP process.
func (s *server) applyACPArtifactSetting(enabled bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if settings := s.currentSettings(); settings != nil {
		updated := *settings
		updated.EnableACPArtifact = config.BoolPtr(enabled)
		s.publishSettings(&updated)
	}
	s.artifact = enabled || s.artifactOverride
	effective := s.artifact
	runtimes := make([]*agentruntime.SessionRuntime, 0, len(s.sessions)+1)
	if s.runtime != nil {
		runtimes = append(runtimes, s.runtime)
	}
	for _, session := range s.sessions {
		if session != nil && session.runtime != nil {
			runtimes = append(runtimes, session.runtime)
		}
	}
	s.mu.Unlock()
	for _, runtime := range runtimes {
		_ = runtime.SetArtifactEnabled(effective)
	}
}

// sessionProviderMismatchError is returned only when a persisted session
// points at a provider that this ACP process cannot construct or select.
type sessionProviderMismatchError struct {
	SessionProvider string
	SessionModel    string
	CurrentProvider string
	Cause           error
}

func (e *sessionProviderMismatchError) Error() string {
	if e == nil {
		return "session provider mismatch"
	}
	if e.Cause != nil {
		return fmt.Sprintf("session provider %q could not be selected: %v", e.SessionProvider, e.Cause)
	}
	return "session provider mismatch"
}

var errACPActiveSessionRun = errors.New("session already has an active run")

// acquirePromptAdmission serializes ACP with the other local entry points and
// checks the durable row before attempting the unique active-run insert. The
// database check is still needed for a run owned by another process; the
// shared runtime lock covers concurrent local adapters and prompt requests.
//
// ctx scopes the wait: a cancelled ctx aborts the same-process draining wait
// immediately instead of polling until the lease is released, so a client
// cancel reaches a prompt that has not been admitted yet.
func (s *server) acquirePromptAdmission(ctx context.Context, rt *sessionRuntime) (func(), error) {
	if s == nil || s.currentSettings() == nil || rt == nil || strings.TrimSpace(rt.id) == "" {
		return nil, fmt.Errorf("ACP session runtime is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if rt.runtime == nil {
		// Compatibility path for lightweight ACP fixtures that do not attach a
		// SessionRuntime. Production ACP sessions always use the coordinator.
		guard, err := agentruntime.AcquireExecutionAdmission(ctx, s.currentSettings().GetSessionDir(), rt.id, agentruntime.ExecutionAdmissionOptions{})
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errACPActiveSessionRun, err)
		}
		return guard.Release, nil
	}
	coordinator := rt.runtime.SubmissionCoordinator()
	admission, err := coordinator.Acquire(ctx, "acp_admission_"+session.GenerateID(), agentruntime.SubmitPolicy{WaitForExternal: true}, func(admissionCtx context.Context) (func(), error) {
		guard, acquireErr := agentruntime.AcquireExecutionAdmission(admissionCtx, s.currentSettings().GetSessionDir(), rt.id, agentruntime.ExecutionAdmissionOptions{})
		if acquireErr != nil {
			return nil, acquireErr
		}
		return guard.Release, nil
	})
	if err != nil {
		// Keep the underlying ownership reason (lease busy, recovery required,
		// detached remote execution) inspectable in the projected RPC error
		// instead of collapsing every admission failure into one opaque message.
		return nil, fmt.Errorf("%w: %w", errACPActiveSessionRun, err)
	}
	rt.cancelMu.Lock()
	localActive := rt.cancel != nil
	rt.cancelMu.Unlock()
	if localActive {
		admission.Release()
		return nil, errACPActiveSessionRun
	}
	if err := admission.Wait(ctx); err != nil {
		admission.Release()
		return nil, err
	}
	return admission.Release, nil
}

// closeResources releases the shared runtime resources. The legacy MCP slice
// remains as a compatibility alias for ACP session fixtures during migration.
func (r *sessionRuntime) closeResources() {
	if r == nil {
		return
	}
	if r.runtime != nil {
		r.runtime.Close()
		r.mcp = nil
		return
	}
	agentruntime.CloseMCPClients(r.mcp)
	r.mcp = nil
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcp.RPCError   `json:"error,omitempty"`
}

type clientInfo struct {
	Name    string `json:"name,omitempty"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version,omitempty"`
}

type initializeRequest struct {
	ProtocolVersion    int                `json:"protocolVersion"`
	ClientCapabilities clientCapabilities `json:"clientCapabilities,omitempty"`
	ClientInfo         clientInfo         `json:"clientInfo,omitempty"`
	Capabilities       json.RawMessage    `json:"capabilities,omitempty"`
	Info               *clientInfo        `json:"info,omitempty"`
	Meta               requestMeta        `json:"_meta,omitempty"`
}

// workspaceSpec is the protocol-neutral workspace window exchanged in
// _meta.mothx. It is deliberately kept separate from session additional
// directories: cwd is the session's primary root, while the latter are extra
// roots granted to that session.
type workspaceSpec struct {
	Cwd                   string   `json:"cwd,omitempty"`
	AdditionalDirectories []string `json:"additionalDirectories,omitempty"`
}

type mothxRequestMeta struct {
	Workspace       *workspaceSpec `json:"workspace,omitempty"`
	ParentSessionID string         `json:"parentSessionId,omitempty"`
	Surface         string         `json:"surface,omitempty"`
	EditorContext   *editorContext `json:"editorContext,omitempty"`
}

type editorContext struct {
	URI         string             `json:"uri,omitempty"`
	Path        string             `json:"path,omitempty"`
	Language    string             `json:"language,omitempty"`
	Selection   *editorSelection   `json:"selection,omitempty"`
	Diagnostics []editorDiagnostic `json:"diagnostics,omitempty"`
}

type editorSelection struct {
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	Text      string `json:"text,omitempty"`
}

type editorDiagnostic struct {
	Severity  string `json:"severity,omitempty"`
	Line      int    `json:"line,omitempty"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	Message   string `json:"message,omitempty"`
}

// requestMeta accepts both namespaces used by ACP clients. Unknown metadata
// is ignored by design so clients can roll out optional fields independently.
type requestMeta struct {
	Mothx    *mothxRequestMeta `json:"mothx,omitempty"`
	MothxDev *mothxRequestMeta `json:"mothx.dev,omitempty"`
}

func (m requestMeta) workspace() *workspaceSpec {
	if m.Mothx != nil && m.Mothx.Workspace != nil {
		return m.Mothx.Workspace
	}
	if m.MothxDev != nil && m.MothxDev.Workspace != nil {
		return m.MothxDev.Workspace
	}
	return nil
}

func (m requestMeta) parentSessionID() string {
	if m.Mothx != nil && strings.TrimSpace(m.Mothx.ParentSessionID) != "" {
		return m.Mothx.ParentSessionID
	}
	if m.MothxDev != nil {
		return m.MothxDev.ParentSessionID
	}
	return ""
}

func (m requestMeta) editorContext() *editorContext {
	if m.Mothx != nil && m.Mothx.EditorContext != nil {
		return m.Mothx.EditorContext
	}
	if m.MothxDev != nil {
		return m.MothxDev.EditorContext
	}
	return nil
}

func (m requestMeta) surface() string {
	if m.Mothx != nil && strings.TrimSpace(m.Mothx.Surface) != "" {
		return strings.TrimSpace(m.Mothx.Surface)
	}
	if m.MothxDev != nil {
		return strings.TrimSpace(m.MothxDev.Surface)
	}
	return ""
}

// clientCapabilities is deliberately typed even where the current Runtime
// does not invoke client-owned reverse requests. This keeps capability
// negotiation truthful and gives future fs/terminal/elicitation bridges one
// shared state model instead of ACP-local ad hoc maps.
type clientCapabilities struct {
	FS          *clientFSCapabilities          `json:"fs,omitempty"`
	Terminal    bool                           `json:"terminal,omitempty"`
	Auth        *clientAuthCapabilities        `json:"auth,omitempty"`
	Elicitation *clientElicitationCapabilities `json:"elicitation,omitempty"`
	Session     *clientSessionCapabilities     `json:"session,omitempty"`
}

type clientFSCapabilities struct {
	ReadTextFile  bool `json:"readTextFile,omitempty"`
	WriteTextFile bool `json:"writeTextFile,omitempty"`
}

type clientAuthCapabilities struct {
	Terminal bool `json:"terminal,omitempty"`
}

type clientElicitationCapabilities struct {
	Form *struct{} `json:"form,omitempty"`
	URL  *struct{} `json:"url,omitempty"`
}

type clientSessionCapabilities struct {
	ConfigOptions *clientConfigOptionCapabilities `json:"configOptions,omitempty"`
}

type clientConfigOptionCapabilities struct {
	Boolean *struct{} `json:"boolean,omitempty"`
}

type initializeResult struct {
	ProtocolVersion   int            `json:"protocolVersion"`
	AgentCapabilities agentCaps      `json:"agentCapabilities"`
	AgentInfo         clientInfo     `json:"agentInfo"`
	AuthMethods       []authMethod   `json:"authMethods"`
	Meta              map[string]any `json:"_meta,omitempty"`
}

type authMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type agentCaps struct {
	LoadSession         bool           `json:"loadSession"`
	PromptCapabilities  promptCaps     `json:"promptCapabilities"`
	SessionCapabilities sessionCaps    `json:"sessionCapabilities"`
	McPCapabilities     mcpCaps        `json:"mcpCapabilities"`
	Meta                map[string]any `json:"_meta,omitempty"`
}

type mcpCaps struct {
	HTTP bool `json:"http"`
	SSE  bool `json:"sse"`
}

type promptCaps struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

type sessionCaps struct {
	// session/new, session/prompt, session/cancel, and session/update are
	// required ACP v1 baseline methods, so they are not capability flags.
	Close                 *struct{} `json:"close,omitempty"`
	Delete                *struct{} `json:"delete,omitempty"`
	List                  *struct{} `json:"list,omitempty"`
	Resume                *struct{} `json:"resume,omitempty"`
	Fork                  *struct{} `json:"fork,omitempty"`
	AdditionalDirectories *struct{} `json:"additionalDirectories,omitempty"`
}

type doctorRequest struct {
	Cwd string `json:"cwd,omitempty"`
}

type newSessionRequest struct {
	Cwd                   string             `json:"cwd"`
	AdditionalDirectories []string           `json:"additionalDirectories,omitempty"`
	McpServers            []mcp.ServerConfig `json:"mcpServers,omitempty"`
	Meta                  requestMeta        `json:"_meta,omitempty"`
}

// draftConfigOptionsRequest is an additive, pre-session projection. It has no
// persistence side effect: Desktop uses it to let a user choose the same
// Runtime-owned initial options before sending session/new.
type draftConfigOptionsRequest struct {
	Cwd  string      `json:"cwd"`
	Meta requestMeta `json:"_meta,omitempty"`
}

type newSessionResult struct {
	SessionID       string                             `json:"sessionId"`
	ParentSessionID string                             `json:"parentSessionId,omitempty"`
	Modes           *sessionModeState                  `json:"modes,omitempty"`
	ConfigOptions   []agentruntime.SessionConfigOption `json:"configOptions,omitempty"`
	History         *transcriptPageResult              `json:"history,omitempty"`
	RunPermissions  *agentruntime.RunPermissions       `json:"runPermissions,omitempty"`
	// Execution is the additive cross-process execution projection (feature
	// key sessionExecutionState): the canonical Runtime snapshot, present only
	// when the loaded session is not idle. Clients without the feature key can
	// ignore it; it never changes standard ACP load semantics.
	Execution *agentruntime.SessionExecutionSnapshot `json:"execution,omitempty"`
}

type transcriptPageRequest struct {
	SessionID string `json:"sessionId"`
	Cursor    string `json:"cursor,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// transcriptPageResult is an additive ACP projection of canonical session
// messages. Updates use the normal session/update shape so clients do not
// gain a second transcript or content model.
type transcriptPageResult struct {
	SessionID  string          `json:"sessionId"`
	Updates    []sessionUpdate `json:"updates"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

type sessionModeState struct {
	CurrentModeID  string        `json:"currentModeId"`
	AvailableModes []sessionMode `json:"availableModes"`
}

type sessionMode struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

func sessionModes(runtime *agentruntime.SessionRuntime) *sessionModeState {
	if runtime == nil {
		return nil
	}
	_, _, _, mode, _ := runtime.ConfigSnapshot()
	state := &sessionModeState{CurrentModeID: mode}
	for _, choice := range agentruntime.ModeChoices() {
		state.AvailableModes = append(state.AvailableModes, sessionMode{ID: choice.Value, Name: choice.Name})
	}
	return state
}

type setConfigOptionRequest struct {
	SessionID string          `json:"sessionId"`
	ConfigID  string          `json:"configId"`
	Type      string          `json:"type,omitempty"`
	Value     json.RawMessage `json:"value"`
	Meta      requestMeta     `json:"_meta,omitempty"`
}

type setModeRequest struct {
	SessionID string `json:"sessionId"`
	ModeID    string `json:"modeId,omitempty"`
	// Mode is accepted as a compatibility alias for older ACP clients.
	Mode string `json:"mode,omitempty"`
}

type loadSessionRequest struct {
	SessionID             string             `json:"sessionId"`
	Cwd                   string             `json:"cwd"`
	AdditionalDirectories []string           `json:"additionalDirectories,omitempty"`
	McpServers            []mcp.ServerConfig `json:"mcpServers,omitempty"`
	// HistoryLimit limits only the initial ACP transcript projection. The
	// shared SessionRuntime continues to own its complete replay for execution.
	HistoryLimit int         `json:"historyLimit,omitempty"`
	Meta         requestMeta `json:"_meta,omitempty"`
}

type resumeSessionRequest struct {
	SessionID             string             `json:"sessionId"`
	Cwd                   string             `json:"cwd"`
	AdditionalDirectories []string           `json:"additionalDirectories,omitempty"`
	McpServers            []mcp.ServerConfig `json:"mcpServers,omitempty"`
	ReplayFrom            *struct {
		Type string `json:"type"`
	} `json:"replayFrom,omitempty"`
	Meta requestMeta `json:"_meta,omitempty"`
}

type forkSessionRequest struct {
	SessionID             string             `json:"sessionId"`
	Cwd                   string             `json:"cwd"`
	AdditionalDirectories []string           `json:"additionalDirectories,omitempty"`
	McpServers            []mcp.ServerConfig `json:"mcpServers,omitempty"`
	AtSeq                 *int64             `json:"atSeq,omitempty"`
	RequestID             string             `json:"requestId,omitempty"`
	TitleMode             string             `json:"titleMode,omitempty"`
	// ExpertID is a MothX additive fork option. A non-nil empty value creates
	// an unbound child; an omitted value preserves the parent binding.
	ExpertID *string     `json:"expertId,omitempty"`
	Meta     requestMeta `json:"_meta,omitempty"`
}

type promptRequest struct {
	SessionID         string                                `json:"sessionId"`
	Prompt            []contentBlock                        `json:"prompt"`
	KnowledgeBaseRefs []agentruntime.KnowledgeBaseReference `json:"knowledgeBaseRefs,omitempty"`
	IdempotencyKey    string                                `json:"idempotencyKey,omitempty"`
	Meta              requestMeta                           `json:"_meta,omitempty"`
}

type promptResult struct {
	StopReason string `json:"stopReason"`
}

type cancelRequest struct {
	SessionID string `json:"sessionId"`
}

type closeSessionRequest struct {
	SessionID string      `json:"sessionId"`
	Meta      requestMeta `json:"_meta,omitempty"`
}

type deleteSessionRequest struct {
	SessionID string      `json:"sessionId"`
	Meta      requestMeta `json:"_meta,omitempty"`
}

type setTitleRequest struct {
	SessionID string      `json:"sessionId"`
	Title     string      `json:"title"`
	Meta      requestMeta `json:"_meta,omitempty"`
}

// setWorkDirRequest is deliberately an ACP extension: standard ACP treats
// cwd as part of session setup, while MothX lets a persisted local session be
// moved between projects when it is idle.
type setWorkDirRequest struct {
	SessionID string      `json:"sessionId"`
	Cwd       string      `json:"cwd"`
	Meta      requestMeta `json:"_meta,omitempty"`
}

type setWorkDirResult struct {
	Cwd string `json:"cwd"`
}

type attachmentFetchRequest struct {
	SessionID    string `json:"sessionId"`
	AttachmentID string `json:"attachmentId"`
}

type attachmentFetchResult struct {
	Filename      string `json:"filename"`
	MediaType     string `json:"mediaType"`
	Size          int64  `json:"size"`
	ContentBase64 string `json:"contentBase64"`
}

type cancelRequestNotification struct {
	RequestID json.RawMessage `json:"requestId"`
}

type listSessionsRequest struct {
	Cwd                   string   `json:"cwd,omitempty"`
	AdditionalDirectories []string `json:"additionalDirectories,omitempty"`
	Cursor                string   `json:"cursor,omitempty"`
	// Scope and ProjectID are accepted by mothx/session/listAll only. They
	// keep the global catalog canonical while allowing adapters to paginate a
	// project branch or the ungrouped branch without materializing the entire
	// history locally.
	//
	// Supported scope values are "all" (the default), "project", and
	// "ungrouped". A non-empty projectId also implies the project scope for
	// backwards-friendly clients that do not send scope explicitly.
	Scope     string `json:"scope,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	Query     string `json:"query,omitempty"`
	// Limit bounds one page for catalog pickers that do not need the default
	// full page. Values above the server cap are clamped; zero keeps the default.
	Limit int         `json:"limit,omitempty"`
	Meta  requestMeta `json:"_meta,omitempty"`
}

type listSessionsResult struct {
	Sessions   []listedSession `json:"sessions"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

type listedSession struct {
	SessionID             string         `json:"sessionId"`
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	Title                 string         `json:"title,omitempty"`
	Provider              string         `json:"provider"`
	Model                 string         `json:"model"`
	Mode                  string         `json:"mode,omitempty"`
	ThoughtLevel          string         `json:"thoughtLevel,omitempty"`
	ParentSessionID       string         `json:"parentSessionId,omitempty"`
	UpdatedAt             string         `json:"updatedAt,omitempty"`
	Meta                  map[string]any `json:"_meta,omitempty"`
}

type requestPermissionRequest struct {
	SessionID string             `json:"sessionId"`
	ToolCall  permissionToolCall `json:"toolCall"`
	Options   []permissionOption `json:"options"`
}

type permissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

type contentBlock struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
	Data        string `json:"data,omitempty"`
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	URI         string `json:"uri,omitempty"`
	Size        *int   `json:"size,omitempty"`
}

type sessionUpdate struct {
	SessionUpdate     string                             `json:"sessionUpdate"`
	MessageID         string                             `json:"messageId,omitempty"`
	ConfigID          string                             `json:"configId,omitempty"`
	Value             string                             `json:"value,omitempty"`
	ConfigOptions     []agentruntime.SessionConfigOption `json:"configOptions,omitempty"`
	CurrentModeID     string                             `json:"currentModeId,omitempty"`
	Content           any                                `json:"content,omitempty"`
	ToolCallID        string                             `json:"toolCallId,omitempty"`
	Locations         []toolCallLocation                 `json:"locations,omitempty"`
	Title             string                             `json:"title,omitempty"`
	Kind              string                             `json:"kind,omitempty"`
	Status            string                             `json:"status,omitempty"`
	RawInput          map[string]any                     `json:"rawInput,omitempty"`
	RawOutput         map[string]any                     `json:"rawOutput,omitempty"`
	Used              *int                               `json:"used,omitempty"`
	Size              *int                               `json:"size,omitempty"`
	Cost              *usageCost                         `json:"cost,omitempty"`
	Entries           []planEntry                        `json:"entries,omitempty"`
	AvailableCommands []availableCommand                 `json:"availableCommands,omitempty"`
	UpdatedAt         string                             `json:"updatedAt,omitempty"`
	// Additive projection fields for sessionUpdate="artifact". They carry the
	// canonical Runtime attachment identity so clients can render artifact
	// cards and fetch content through mothx/attachment/fetch.
	ArtifactID string         `json:"artifactId,omitempty"`
	Filename   string         `json:"filename,omitempty"`
	MediaType  string         `json:"mediaType,omitempty"`
	RunID      string         `json:"runId,omitempty"`
	Meta       map[string]any `json:"_meta,omitempty"`
}

type toolCallContent struct {
	Type       string        `json:"type"`
	Content    *contentBlock `json:"content,omitempty"`
	Path       string        `json:"path,omitempty"`
	OldText    *string       `json:"-"`
	NewText    string        `json:"-"`
	TerminalID string        `json:"-"`
}

// MarshalJSON keeps the ACP ToolCallContent union strict. In particular, a
// newly-created file must encode oldText as JSON null rather than omitting the
// field, while text content must not acquire diff-only fields.
func (c toolCallContent) MarshalJSON() ([]byte, error) {
	switch c.Type {
	case "diff":
		return json.Marshal(struct {
			Type    string  `json:"type"`
			Path    string  `json:"path"`
			OldText *string `json:"oldText"`
			NewText string  `json:"newText"`
		}{Type: c.Type, Path: c.Path, OldText: c.OldText, NewText: c.NewText})
	case "terminal":
		return json.Marshal(struct {
			Type       string `json:"type"`
			TerminalID string `json:"terminalId"`
		}{Type: c.Type, TerminalID: c.TerminalID})
	default:
		return json.Marshal(struct {
			Type    string        `json:"type"`
			Content *contentBlock `json:"content,omitempty"`
		}{Type: c.Type, Content: c.Content})
	}
}

type availableCommand struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Input       any            `json:"input,omitempty"`
	Meta        map[string]any `json:"_meta,omitempty"`
}

type toolCallLocation struct {
	Path string `json:"path"`
}

type planEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority"`
	Status   string `json:"status"`
}

type usageCost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

type permissionToolCall struct {
	ToolCallID string         `json:"toolCallId"`
	Title      string         `json:"title,omitempty"`
	Kind       string         `json:"kind,omitempty"`
	Status     string         `json:"status,omitempty"`
	RawInput   map[string]any `json:"rawInput,omitempty"`
}

type questionRequest struct {
	SessionID   string   `json:"sessionId"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Explanation string   `json:"explanation,omitempty"`
	TimeoutMs   int64    `json:"timeoutMs"`
	// Protocol marks requests persisted for standard ACP elicitation replay.
	// Legacy extension payloads leave it empty so their wire shape remains
	// backwards compatible.
	Protocol string `json:"protocol,omitempty"`
}

type questionResult struct {
	OK        *bool    `json:"ok,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
	Answer    string   `json:"answer,omitempty"`
	Answers   []string `json:"answers,omitempty"`
}

type requestQuestionOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type requestQuestionPayload struct {
	Prompt      string                  `json:"prompt"`
	Options     []requestQuestionOption `json:"options,omitempty"`
	Multi       bool                    `json:"multi"`
	Title       string                  `json:"title,omitempty"`
	Placeholder string                  `json:"placeholder,omitempty"`
}

func requestQuestionPayloadFor(request questionRequest) requestQuestionPayload {
	options := make([]requestQuestionOption, 0, len(request.Options))
	for _, option := range request.Options {
		option = strings.TrimSpace(option)
		if option != "" {
			options = append(options, requestQuestionOption{ID: option, Label: option})
		}
	}
	return requestQuestionPayload{Prompt: request.Question, Options: options, Multi: false, Title: "MothX", Placeholder: request.Explanation}
}

func (s *server) questionProjection(request questionRequest) (string, any) {
	if !acpInitialized(s) {
		// Keep direct replay/unit fixtures compatible with the pre-v1 extension;
		// initialized wire clients receive the documented camelCase method.
		return "_mothx/request_question", request
	}
	return "mothx/requestQuestion", requestQuestionPayloadFor(request)
}

type elicitationCreateRequest struct {
	SessionID       string         `json:"sessionId"`
	Message         string         `json:"message"`
	Mode            string         `json:"mode"`
	RequestedSchema map[string]any `json:"requestedSchema"`
}

type elicitationResult struct {
	Action  string         `json:"action"`
	Content map[string]any `json:"content,omitempty"`
}

type permissionResult struct {
	Outcome *permissionOutcome `json:"outcome,omitempty"`
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

// Run starts the ACP stdio server.
func Run(opts RunOptions) (runErr error) {
	var srv *server
	defer func() {
		if runErr != nil && !acpInitialized(srv) {
			if !IsStartupError(runErr) {
				runErr = classifyACPStartupError(runErr)
			}
			writeACPStartupError(runErr)
		}
	}()

	config.Verbose = opts.Verbose || opts.Debug
	if opts.Debug {
		_ = os.Setenv("VIBECODING_DEBUG", "1")
		debugpprof.StartForDebug(os.Stderr)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return &startupError{Code: "cwd_invalid", Message: "working directory is unavailable", Fix: "Start mothx from an existing directory", Cause: err}
	}
	if info, statErr := os.Stat(cwd); statErr != nil || !info.IsDir() {
		cause := statErr
		if cause == nil {
			cause = fmt.Errorf("working directory %q is not a directory", cwd)
		}
		return &startupError{Code: "cwd_invalid", Message: "working directory is unavailable", Fix: "Start mothx from an existing directory", Cause: cause}
	}
	runVersion := strings.TrimSpace(opts.Version)
	if runVersion == "" {
		runVersion = appversion.Current()
	}
	preflightSettings, preflightErr := config.LoadSettingsFor(cwd)
	if preflightErr != nil {
		return &startupError{Code: "config_invalid", Message: "settings could not be loaded", Fix: "Fix settings.json syntax", Cause: preflightErr}
	}
	requestedModel, requestedSet := os.LookupEnv("HARBOR_ACP_REQUESTED_MODEL")
	providerName, modelID, err := resolveACPProviderSelection(preflightSettings, opts, requestedModel, requestedSet)
	if err != nil {
		return &startupError{Code: "config_invalid", Message: "HARBOR_ACP_REQUESTED_MODEL is invalid or conflicts with ACP options", Fix: "Use provider/model matching --provider and --model or unset HARBOR_ACP_REQUESTED_MODEL", Cause: err}
	}

	settings, err := config.LoadSettings()
	if err != nil {
		return &startupError{Code: "config_invalid", Message: "settings could not be loaded", Fix: "Fix settings.json syntax", Cause: err}
	}
	// ACP is a long-running Runtime host. Use the same startup and periodic
	// lease-first recovery coordinator as Serve so another owner's crash
	// converges even when this process remains alive and receives no UDP notice.
	recoveryCtx, stopRecovery := context.WithCancel(context.Background())
	recoveryCoordinator := agentruntime.NewRecoveryCoordinator(settings.GetSessionDir(), agentruntime.RecoveryCoordinatorOptions{})
	// The coordinator's startup scan is the first database open, so the startup
	// integrity check of a large session database begins before the transport
	// exists and reports after the handshake rather than through it. Subscribe
	// now, ahead of that open, or a fast verdict would find no subscriber; a
	// finding that arrives first waits for the transport instead of being lost.
	transportReady := make(chan struct{})
	var releaseTransportOnce sync.Once
	releaseTransport := func() { releaseTransportOnce.Do(func() { close(transportReady) }) }
	defer releaseTransport()
	stopIntegrityWatch := session.WatchDatabaseIntegrity(func(finding session.DatabaseIntegrityFinding) {
		<-transportReady
		srv.notifyDatabaseIntegrity(finding)
	})
	defer stopIntegrityWatch()
	recoveryErr := recoveryCoordinator.Start(recoveryCtx)
	defer func() {
		stopRecovery()
		stopCtx, cancelStop := context.WithTimeout(context.Background(), time.Second)
		defer cancelStop()
		_ = recoveryCoordinator.Stop(stopCtx)
	}()
	if errors.Is(recoveryErr, agentruntime.ErrPartialRunRecovery) {
		fmt.Fprintln(os.Stderr, "Warning: some session runs could not be recovered. Recovery will retry in the background. Run mothx doctor to check session storage.")
	} else if recoveryErr != nil {
		return &startupError{Code: "session_store_unavailable", Message: "ACP could not scan the session database", Fix: "Check session directory permissions and run mothx doctor", Cause: recoveryErr}
	}
	if opts.WebSearch {
		settings.WebSearch.Enabled = config.BoolPtr(true)
	}
	if opts.Sandbox {
		settings.Sandbox.Enabled = true
	}

	srv = &server{
		settings:          settings,
		allow:             config.LoadAllow(),
		cwd:               cwd,
		version:           runVersion,
		multiAgent:        opts.MultiAgent,
		workflows:         opts.Workflows,
		browser:           opts.Browser,
		artifact:          opts.Artifact || settings.IsACPArtifactEnabled(),
		artifactOverride:  opts.Artifact,
		sandboxOverride:   opts.Sandbox,
		webSearchOverride: opts.WebSearch,
		sessions:          make(map[string]*sessionRuntime),
		pending:           make(map[string]chan json.RawMessage),
		inflight:          make(map[string]*promptInflight),
		ops:               newSessionOpLanes(),
		manageAsyncSlots:  make(chan struct{}, manageAsyncConcurrency),
		toolTitles:        make(map[string]string),
		mcpNotify:         make(map[string]bool),
		r:                 bufio.NewReader(os.Stdin),
		w:                 os.Stdout,

		permissionTimeout: opts.PermissionTimeout,
		questionTimeout:   opts.QuestionTimeout,
	}
	releaseTransport()
	// Other Runtime hosts publish only advisory UDP lease-bus wake-ups. ACP
	// re-reads the durable Run before projecting its standard run_status event;
	// it never trusts notification fields as execution state. The coalescer
	// bounds the receive side: one in-flight projection per session plus one
	// trailing re-run, never one goroutine per datagram.
	externalRuns := session.NewSessionWakeCoalescer(srv.notifyExternalRunStatus)
	stopLeaseNotifications := session.SubscribeRuntimeLeaseNotifications(func(notification session.RuntimeLeaseNotification) {
		switch notification.Type {
		case "acquired", "released", "lost", "state_changed":
			externalRuns.Wake(notification.SessionID)
		}
	})
	defer stopLeaseNotifications()
	// A database another process rebuilt after a failed migration replaces the file
	// this process may still hold open; retire the cached connection.
	stopDatabaseWatch := session.WatchDatabaseRebuilds(nil)
	defer stopDatabaseWatch()
	defer srv.shutdownAllSessionRuntimes()
	defer srv.providerOAuth.Close()
	defer func() { srv.ops.shutdown(); srv.closeManagedChannels() }()
	// Defers run LIFO: stop the management-plane cron scheduler before the
	// session runtimes so in-flight job runs are cancelled first.
	defer srv.stopManageCron()

	if providerName == "" {
		providerName = settings.DefaultProvider
	}
	providers := map[string]provider.Provider{}
	var defaultProvider provider.Provider
	var defaultModel *provider.Model
	var startupFailure *startupError
	if p, model, startup := resolveDefaultProvider(settings, providerName, modelID); startup != nil {
		// An unusable default provider (missing API key, unknown provider, no
		// usable model) must not take the whole ACP host down: clients need the
		// running management plane precisely to configure that provider. Record
		// the structured reason, warn once, and let execution entry points
		// project it until refreshProviderCatalog observes a usable config.
		startupFailure = startup
		provider.DebugLogf("ACP default provider %q unavailable: %v", providerName, startup.Cause)
		fmt.Fprintf(os.Stderr, "Warning: ACP starts without a usable default provider: %s (fix: %s)\n", startup.Message, startup.Fix)
	} else {
		defaultProvider = p
		defaultModel = model
		providers[providerName] = p
	}
	// Build the provider catalog once so ACP can advertise all usable configured
	// providers and switch a session without restarting the process. A provider
	// that cannot be constructed is omitted and will produce a structured
	// mismatch error if an old session still references it.
	for name := range settings.Providers {
		if strings.EqualFold(name, providerName) {
			continue
		}
		candidate, _, createErr := createProvider(settings, name, "")
		if createErr != nil {
			provider.DebugLogf("ACP provider %q unavailable: %v", name, createErr)
			continue
		}
		providers[name] = candidate
	}
	// The lease-bus wake coalescer and session op lanes already run on their own
	// goroutines, so the initial configuration plane must be published under
	// catalogMu like every later management write: copy-on-write, no in-place
	// mutation of the published providers map.
	srv.publishCatalog(catalogState{
		settings:        settings,
		p:               defaultProvider,
		providerName:    providerName,
		m:               defaultModel,
		providers:       providers,
		providerStartup: startupFailure,
	})

	mode := opts.Mode
	if mode == "" {
		mode = settings.DefaultMode
	}
	if strings.TrimSpace(mode) == "" {
		mode = config.DefaultExecutionMode
	}
	srv.mode = mode

	thinkingLevel := opts.Thinking
	if thinkingLevel == "" {
		thinkingLevel = settings.DefaultThinkingLevel
	}
	srv.thinkingLevel = provider.ThinkingLevel(thinkingLevel)

	sbMgr := sandbox.NewManagerWithOptions(cwd, settings.Sandbox.Options())
	if err := sbMgr.SetLevel(settings.Sandbox.EffectiveLevel()); err != nil {
		return &startupError{Code: "config_invalid", Message: "sandbox is unavailable", Fix: "Run mothx doctor to check the platform sandbox backend", Cause: err}
	}
	if err := sbMgr.FallbackError(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: sandbox unavailable: %v\n", err)
	}
	srv.sbMgr = sbMgr

	// The worktree manager needs the resolved sandbox level so a worktree start
	// command runs under the same policy as the session sandbox.
	worktreeMgr, err := agentruntime.NewWorktreeManager(agentruntime.WorktreeManagerOptions{
		SessionDir:          settings.GetSessionDir(),
		BranchPrefix:        settings.WorktreeBranchPrefix(),
		DefaultStartCommand: settings.WorktreeStartCommand(),
		CurrentSettings:     srv.currentSettings,
		EventSink: agentruntime.WorktreeEventSinkFunc(func(event agentruntime.WorktreeEvent) {
			srv.notifyWorktreeStatus(event)
		}),
	})
	if err != nil {
		return fmt.Errorf("initialize worktree manager: %w", err)
	}
	srv.worktrees = worktreeMgr

	resources, err := agentruntime.LoadContextResources(settings, cwd, opts.Workflows, opts.Browser)
	if err != nil {
		return err
	}
	srv.skillsMgr = resources.SkillsMgr
	srv.extraContext = resources.ExtraContext
	srv.ruleContent = resources.RuleContent

	srv.runtime = &agentruntime.SessionRuntime{
		Source: agentruntime.SourceACP, EntrySource: agentruntime.SourceACP,
		WorkDir: cwd, SandboxMgr: sbMgr, SkillsMgr: resources.SkillsMgr,
		ExtraContext: srv.extraContext, RuleContent: srv.ruleContent,
		Providers: srv.providers, ArtifactEnabled: srv.artifact,
	}
	// Agent manager backs subagent and workflow tools. It needs a usable
	// provider; without one the execution gate already rejects runs, so the
	// manager stays absent until a provider becomes configured.
	if (opts.MultiAgent || opts.Workflows) && srv.p != nil {
		mgr, err := agentruntime.NewAgentManager(agentruntime.AgentManagerOptions{
			Runtime: srv.runtime, Provider: srv.p, Model: srv.m, Settings: settings,
			ProviderName: srv.providerName, Allow: srv.allow, MultiAgentEnabled: true,
			WorkflowsEnabled: opts.Workflows,
			Worktree:         srv.worktrees, WorktreePerChild: settings.WorktreePerChildSubagents(),
		})
		if err != nil {
			return fmt.Errorf("create agent manager: %w", err)
		}
		srv.agentMgr = mgr
	}
	// Knowledge-base schedules are Runtime-owned Cron jobs. Start/reconcile the
	// shared scheduler with ACP so a persisted Desktop schedule resumes after
	// restart even before a user opens the management panel. A transient cron
	// setup failure must not prevent the ACP transport from starting; individual
	// management calls surface the structured scheduler error for correction.
	if _, _, cronErr := srv.ensureManageCron(); cronErr != nil {
		log.Printf("[acp] start management cron runtime: %v", cronErr)
	}
	srv.startDisplayProjectionBackfill()

	for {
		req, err := srv.readRequest()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			if errors.Is(err, errEmptyMessage) {
				continue
			}
			if err := srv.writeMessage(map[string]any{
				"jsonrpc": "2.0",
				"id":      nil,
				"error":   &mcp.RPCError{Code: -32700, Message: "parse error"},
			}); err != nil {
				return err
			}
			continue
		}
		if req.JSONRPC != "2.0" || !validRPCID(req.ID) {
			id := req.ID
			if !validRPCID(id) || (len(bytes.TrimSpace(id)) == 0 && req.JSONRPC != "2.0") {
				id = json.RawMessage("null")
			}
			if len(req.ID) > 0 || req.JSONRPC != "2.0" {
				srv.writeResponse(id, nil, &mcp.RPCError{Code: -32600, Message: "invalid request"})
			}
			continue
		}

		if len(req.Method) == 0 && len(req.ID) > 0 {
			srv.deliverResponse(req.ID, req.Result, req.Error)
			continue
		}
		if len(req.Method) == 0 {
			continue
		}
		// ACP forbids a request whose id is JSON null: it is neither a valid
		// request ID nor a notification. Reject it explicitly (v2 MUST), echoing
		// id:null as the spec requires rather than treating it as a notification.
		if trimmedID := bytes.TrimSpace(req.ID); len(trimmedID) > 0 && bytes.Equal(trimmedID, []byte("null")) {
			srv.writeResponse(json.RawMessage("null"), nil, &mcp.RPCError{Code: -32600, Message: "invalid request"})
			continue
		}
		if req.Method != "initialize" {
			srv.mu.Lock()
			initialized := srv.initialized
			srv.mu.Unlock()
			if !initialized {
				if len(req.ID) > 0 {
					srv.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32600, Message: "initialize must be called first"})
				}
				continue
			}
		}

		srv.dispatchRequest(req)
	}
}

// dispatchRequest routes one decoded JSON-RPC request. Session-scoped methods
// are serialized per session on sessionOpLanes so a slow lifecycle operation
// cannot block the read loop; cancel and decision handling stay synchronous on
// that loop so they remain reachable while a load is in flight.
func (s *server) dispatchRequest(req rpcRequest) {
	if req.Method != "initialize" {
		s.mu.Lock()
		s.otherRequestSeen = true
		s.mu.Unlock()
	}
	switch req.Method {
	case "initialize":
		s.handleInitialize(req)
	case "mothx/doctor":
		s.handleDoctor(req)
	case "session/new":
		// Always off the read loop: creating a session assembles Runtime
		// resources and connects MCP servers. A unique key keeps concurrent
		// creates independent (no session of this id exists yet).
		s.dispatchSessionOp(req, "\x00new\x00"+mcp.RawIDKey(req.ID), func() { s.handleNewSession(req) })
	case "session/load":
		s.dispatchSessionOp(req, sessionOpKey(req.Params), func() { s.handleLoadSession(req) })
	case "mothx/session/history":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSessionHistory(req) })
	case "mothx/session/draft-config-options":
		s.handleDraftConfigOptions(req)
	case "session/resume":
		s.dispatchSessionOp(req, sessionOpKey(req.Params), func() { s.handleResumeSession(req) })
	case "session/fork":
		s.dispatchSessionOp(req, sessionOpKey(req.Params), func() { s.handleForkSession(req) })
	case "session/prompt":
		// Always off the read loop: a prompt may block on execution admission
		// (including the same-process draining wait) and then assemble the Run.
		// The admission context is registered synchronously so a cancel that
		// arrives before the run registers rt.promptID/rt.cancel still aborts
		// the prompt instead of starting a Run the client already cancelled.
		key := mcp.RawIDKey(req.ID)
		sessionID := sessionOpKey(req.Params)
		ctx, cancel := context.WithCancel(context.Background())
		s.trackPromptInflight(key, sessionID, cancel)
		if !s.ops.dispatch(sessionID, func() {
			defer func() {
				cancel()
				s.clearPromptInflight(key)
			}()
			s.handlePromptContext(ctx, req)
		}) {
			// Lanes are draining (shutdown): the job never runs, so release the
			// admission context and its tracking entry here.
			cancel()
			s.clearPromptInflight(key)
			if len(req.ID) > 0 {
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "server is shutting down"})
			}
		}
	case "session/cancel":
		s.handleCancel(req)
	case "$/cancel_request":
		s.handleCancelRequest(req)
	case "session/close":
		// Drop held prompts synchronously before the lane job: a prompt still
		// waiting on admission has not inserted its user message, so session/close
		// must answer it with -32800 instead of letting it run after the close.
		closeKey := sessionOpKey(req.Params)
		s.cancelPromptInflightForSession(closeKey)
		s.dispatchSessionOp(req, closeKey, func() { s.handleCloseSession(req) })
	case "mothx/session/delete", "session/delete":
		s.dispatchSessionOp(req, sessionOpKey(req.Params), func() { s.handleDeleteSession(req) })
	case "mothx/session/setTitle":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSetSessionTitle(req) })
	case "mothx/session/setWorkDir":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSetSessionWorkDir(req) })
	case "mothx/session/setMeta":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSetSessionMeta(req) })
	case "mothx/projects/list":
		s.handleProjectsList(req)
	case "mothx/projects/create":
		s.handleProjectsCreate(req)
	case "mothx/projects/rename":
		s.handleProjectsRename(req)
	case "mothx/projects/delete":
		s.handleProjectsDelete(req)
	case "mothx/workspace/extend":
		s.handleWorkspaceExtend(req)
	case "mothx/worktree/list":
		s.handleWorktreeList(req)
	case "mothx/worktree/create":
		s.handleWorktreeCreate(req)
	case "mothx/worktree/remove":
		s.handleWorktreeRemove(req)
	case "mothx/worktree/reset":
		s.handleWorktreeReset(req)
	case "mothx/attachment/fetch":
		s.handleAttachmentFetch(req)
	case "mothx/approval/takeover":
		s.handleApprovalTakeover(req)
	case "mothx/attachment/list":
		s.handleAttachmentList(req)
	case "mothx/subagent/list":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSubagentList(req) })
	case "mothx/subagent/messages":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSubagentMessages(req) })
	case "session/list":
		s.handleListSessions(req)
	case "mothx/session/listAll":
		s.handleListAllSessions(req)
	case "mothx/manage/channels/get", "mothx/manage/channels/patch", "mothx/manage/channels/status", "mothx/manage/channels/start", "mothx/manage/channels/stop", "mothx/manage/channels/apply", "mothx/manage/channels/login", "mothx/manage/serve/get", "mothx/manage/serve/patch":
		s.dispatchSessionOp(req, "\x00channel-management", func() { s.handleManageRequest(req) })
	case "session/set_config_option":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSetConfigOption(req) })
	case "session/set_mode":
		s.runSessionOp(req, sessionOpKey(req.Params), func() { s.handleSetMode(req) })
	default:
		if strings.HasPrefix(req.Method, "mothx/manage/") {
			if manageAsyncMethods[req.Method] {
				// Read-only network-bound manage projections run off the
				// read loop so a slow or hung upstream cannot head-of-line
				// block the transport: $/cancel_request and the client's
				// responses to reverse approval/question requests are read
				// on this loop and must stay reachable while a probe is in
				// flight. Concurrent dispatch is race-free for exactly
				// these methods: they resolve state from fresh on-disk
				// settings (manageSettings) or under s.mu (sessionRuntime),
				// mutate neither server nor session state, and write under
				// wmu. Mutating manage methods stay synchronous on this
				// loop to preserve FIFO order and the single-writer
				// invariant refreshProviderCatalog relies on.
				s.mu.Lock()
				if s.manageAsyncSlots == nil {
					s.manageAsyncSlots = make(chan struct{}, manageAsyncConcurrency)
				}
				slots := s.manageAsyncSlots
				s.mu.Unlock()
				select {
				case slots <- struct{}{}:
					go func() {
						defer func() { <-slots }()
						s.handleManageRequest(req)
					}()
				default:
					s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "manage request busy"})
				}
			} else {
				s.handleManageRequest(req)
			}
		} else if len(req.ID) > 0 {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32601, Message: "method not found"})
		}
	}
}

// resolveACPModelSelection applies the Harbor requested-model override while
// keeping explicit CLI selections fail-closed when they disagree. A caller
// may provide either provider or model explicitly; the environment supplies
// the missing half, but never silently changes an explicit value.
func resolveACPModelSelection(opts RunOptions, requested string, requestedSet bool) (providerName, modelID string, err error) {
	providerName = strings.TrimSpace(opts.Provider)
	modelID = strings.TrimSpace(opts.Model)
	if !requestedSet {
		return providerName, modelID, nil
	}
	requestedProvider, requestedModel, err := providerfactory.ParseQualifiedModel(requested)
	if err != nil {
		return "", "", fmt.Errorf("parse HARBOR_ACP_REQUESTED_MODEL: %w", err)
	}
	if providerName != "" && !strings.EqualFold(providerName, requestedProvider) {
		return "", "", fmt.Errorf("HARBOR_ACP_REQUESTED_MODEL provider %q conflicts with configured provider %q", requestedProvider, providerName)
	}
	if modelID != "" && !strings.EqualFold(modelID, requestedModel) {
		return "", "", fmt.Errorf("HARBOR_ACP_REQUESTED_MODEL model %q conflicts with configured model %q", requestedModel, modelID)
	}
	return requestedProvider, requestedModel, nil
}

// resolveACPProviderSelection applies request precedence before the startup
// check. When callers explicitly choose a provider without a model, retain the
// factory's existing behavior of selecting that provider's first model rather
// than incorrectly applying the global default model.
func resolveACPProviderSelection(settings *config.Settings, opts RunOptions, requested string, requestedSet bool) (providerName, modelID string, err error) {
	providerName, modelID, err = resolveACPModelSelection(opts, requested, requestedSet)
	if err != nil {
		return "", "", err
	}
	if providerName != "" || settings == nil {
		return providerName, modelID, nil
	}
	providerName = strings.TrimSpace(settings.DefaultProvider)
	if modelID == "" {
		modelID = strings.TrimSpace(settings.DefaultModel)
	}
	return providerName, modelID, nil
}

func createProvider(settings *config.Settings, providerName, modelID string) (provider.Provider, *provider.Model, error) {
	enabled := true
	return providerfactory.CreateWithOptions(settings, providerName, modelID, providerfactory.Options{
		BuiltinAnthropicCacheControl: &enabled,
		RequireModel:                 true,
	})
}

// resolveDefaultProvider constructs the default provider only when the shared
// doctor considers the selection usable. The provider factory accepts an
// unresolved "${ENV}" key literal, so doctor — not construction — is the
// authoritative "unusable provider" check; executing with such a provider
// would otherwise fail later with an opaque authentication error.
func resolveDefaultProvider(settings *config.Settings, providerName, modelID string) (provider.Provider, *provider.Model, *startupError) {
	if selection := doctor.ValidateProvider(settings, providerName, modelID); len(selection) > 0 {
		if err := startupErrorFromDoctor(doctor.Response{Checks: selection}); err != nil {
			var startup *startupError
			if errors.As(err, &startup) && startup != nil {
				return nil, nil, startup
			}
		}
	}
	p, model, err := createProvider(settings, providerName, modelID)
	if err != nil {
		return nil, nil, classifyACPStartupError(err)
	}
	return p, model, nil
}

// providerUnavailable reports whether startup or the last catalog refresh
// found the default provider unusable. Servers that never resolved a provider
// catalog (unit fixtures) stay unbound instead of gated, and sessions bound to
// another usable catalog provider keep executing.
func (s *server) providerUnavailable() bool {
	return s != nil && s.currentProvider() == nil && s.currentStartupError() != nil
}

// sessionBoundProvider returns the provider a session runtime is bound to, or
// nil when the session is unbound because the default provider is unusable.
func (s *server) sessionBoundProvider(sessionID string) provider.Provider {
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.runtime == nil {
		return nil
	}
	p, _, _, _, _ := rt.runtime.ConfigSnapshot()
	return p
}

// providerGateError projects the stored startup reason as a structured RPC
// error for execution entry points while no provider is usable.
func (s *server) providerGateError() *mcp.RPCError {
	code := "provider_unusable"
	message := "no usable provider is configured"
	fix := "Configure a provider and its API key through settings"
	if s != nil && s.currentStartupError() != nil {
		code, message = s.currentStartupError().Code, s.currentStartupError().Message
		if s.currentStartupError().Fix != "" {
			fix = s.currentStartupError().Fix
		}
	}
	return acpStructuredRPCError(-32000, code, message, map[string]any{"fix": fix})
}

// refreshProviderCatalog re-resolves the default provider and the switchable
// catalog after a management-plane write, so a newly configured API key or a
// changed default takes effect in the running process without an ACP restart.
func (s *server) refreshProviderCatalog() {
	if s == nil || s.currentSettings() == nil {
		return
	}
	fresh, err := config.LoadSettings()
	if err != nil {
		return
	}
	name := strings.TrimSpace(fresh.DefaultProvider)
	modelID := strings.TrimSpace(fresh.DefaultModel)
	providers := map[string]provider.Provider{}
	defaultProvider, defaultModel, startup := resolveDefaultProvider(fresh, name, modelID)
	if defaultProvider != nil {
		providers[name] = defaultProvider
	} else {
		provider.DebugLogf("ACP default provider %q still unavailable: %v", name, startup.Cause)
	}
	for candidate := range fresh.Providers {
		if strings.EqualFold(candidate, name) {
			continue
		}
		if p, _, err := createProvider(fresh, candidate, ""); err == nil {
			providers[candidate] = p
		}
	}
	// Preserve process-lifetime overrides (CLI web-search, ACP artifact
	// policy) by copying the currently published settings instead of
	// mutating them, then publish the whole plane atomically.
	updated := *s.currentSettings()
	updated.Providers = fresh.Providers
	updated.DefaultProvider = fresh.DefaultProvider
	updated.DefaultModel = fresh.DefaultModel
	next := catalogState{
		settings:     &updated,
		providers:    providers,
		providerName: name,
		p:            defaultProvider,
		m:            defaultModel,
	}
	if defaultProvider == nil {
		next.providerStartup = startup
	}
	s.publishCatalog(next)
	// A session's next run uses the provider instance bound to its runtime, not
	// the server-level catalog. Rebind open sessions so a provider key, endpoint,
	// or model edit is visible without restarting ACP.
	s.refreshLiveSessionProviderCatalogs()
}

// refreshLiveSessionProviderCatalogs re-projects the current provider catalog
// into every open session runtime. A running turn's Agent has already captured
// its provider; refreshing only changes the objects used by future builds,
// provider/model switches, and derived executions.
func (s *server) refreshLiveSessionProviderCatalogs() {
	if s == nil {
		return
	}
	snapshot := s.catalogSnapshot()
	if snapshot.settings == nil {
		return
	}
	s.channelServiceMu.Lock()
	channelService := s.channelService
	s.channelServiceMu.Unlock()
	if channelService != nil {
		if err := channelService.RefreshSettings(snapshot.settings); err != nil {
			log.Printf("[acp] refresh channel provider catalog: %v", err)
		}
	}
	catalog := agentruntime.ProviderCatalog(snapshot.providers)
	s.mu.Lock()
	runtimes := make([]*agentruntime.SessionRuntime, 0, len(s.sessions)+1)
	if s.runtime != nil {
		runtimes = append(runtimes, s.runtime)
	}
	for _, session := range s.sessions {
		if session != nil && session.runtime != nil {
			runtimes = append(runtimes, session.runtime)
		}
	}
	s.mu.Unlock()
	for _, runtime := range runtimes {
		if err := runtime.RefreshProviderCatalog(catalog); err != nil {
			log.Printf("[acp] refresh session provider catalog: %v", err)
		}
	}
}

func (s *server) providerFor(name, modelID string) (provider.Provider, *provider.Model, error) {
	if s == nil {
		return nil, nil, fmt.Errorf("ACP server is required")
	}
	name = strings.TrimSpace(name)
	snapshot := s.catalogSnapshot()
	if name == "" {
		name = snapshot.providerName
	}
	for catalogName, candidate := range snapshot.providers {
		if strings.EqualFold(catalogName, name) && candidate != nil {
			if modelID == "" {
				models := candidate.Models()
				if len(models) == 0 {
					return nil, nil, fmt.Errorf("provider %q has no usable model", catalogName)
				}
				return candidate, models[0], nil
			}
			model, err := providerfactory.ResolveModelID(candidate, modelID)
			return candidate, model, err
		}
	}
	if snapshot.settings == nil {
		return nil, nil, fmt.Errorf("ACP settings are required to construct provider %q", name)
	}
	if snapshot.providerStartup != nil && strings.EqualFold(name, snapshot.providerName) {
		// The factory would happily construct the default provider with an
		// unresolved key literal; surface the structured reason instead.
		return nil, nil, snapshot.providerStartup
	}
	candidate, model, err := createProvider(snapshot.settings, name, modelID)
	if err != nil {
		return nil, nil, err
	}
	s.cacheProvider(name, candidate)
	return candidate, model, nil
}

func (s *server) newToolRegistry(cwd string, mgr *session.Manager) *tools.Registry {
	if cwd == "" {
		cwd = s.cwd
	}
	registry, err := agentruntime.BuildRegistry(cwd, s.sbMgr, s.currentSettings(), agentruntime.RegistryPolicy{
		RegisterDefaults: true,
		EnablePlanTool:   agentruntime.DefaultPlanToolPolicy(s.currentSettings()),
		SkillsMgr:        s.skillsMgr,
		Browser:          s.browser,
		// The interactive question tool is exposed in plan/agent modes (see
		// Registry.ModeTools). ACP maps it to request_permission.
		Question: true,
	})
	if err != nil {
		return nil
	}
	return registry
}

// registerTeamExpertTools creates the session-scoped team manager after the
// shared SessionRuntime has resolved its persisted expert binding and
// reconciles the manager-backed tool groups through the Runtime-owned
// installer. It returns only the team manager: an unbound or single-expert
// session keeps the legacy shared manager out of sessionRuntime.agentMgr.
// A process-wide ACP manager cannot own team state: member definitions and
// completion mailboxes are session resources and must never be shared between
// ACP sessions.
func (s *server) registerTeamExpertTools(runtime *agentruntime.SessionRuntime, registry *tools.Registry) (*agent.AgentManager, error) {
	if runtime == nil || registry == nil {
		return nil, fmt.Errorf("session runtime is unavailable")
	}
	// Team experts receive a session-scoped manager. A
	// non-team session keeps the process-wide ACP manager so the Runtime handle
	// never owns a shared resource that another session can mutate.
	rebuild := runtime.TeamExpertActive()
	var sessionManager *agent.AgentManager
	factory := s.sessionManagerFactory(runtime)
	opts := agentruntime.ManagerBackedToolsOptions{
		Registry: registry,
		Policy:   s.managerToolGroupPolicyFor(runtime),
		Manager:  s.agentMgr,
		Rebuild:  rebuild,
		// A session-scoped sub-agent capability may be enabled on a process
		// started without --subagent, so a construction path must exist even
		// when no shared manager was created at startup.
		Build: func() (*agent.AgentManager, error) {
			created, err := factory()
			if err != nil {
				return nil, err
			}
			sessionManager = created
			return created, nil
		},
	}
	if _, err := runtime.ReconcileManagerBackedTools(opts); err != nil {
		return nil, err
	}
	if sessionManager != nil {
		return sessionManager, nil
	}
	return nil, nil
}

// managerToolGroupPolicy projects the ACP server's capability flags for the
// shared Runtime reconciliation. The Runtime resolves the effective mode and
// any forced team capability itself.
func (s *server) managerToolGroupPolicy() agentruntime.ToolGroupPolicy {
	return s.managerToolGroupPolicyFor(nil)
}

// managerToolGroupPolicyFor projects the session's resolved capabilities for
// the shared Runtime reconciliation. The sub-agent value comes from the
// Runtime-owned session capability (process default, then persisted session
// state); the Runtime still resolves the effective mode and any forced team
// capability itself.
func (s *server) managerToolGroupPolicyFor(runtime *agentruntime.SessionRuntime) agentruntime.ToolGroupPolicy {
	if s == nil {
		return agentruntime.ToolGroupPolicy{}
	}
	return agentruntime.ToolGroupPolicy{
		MultiAgent: s.sessionSubAgentEnabled(runtime),
		Workflows:  s.workflows,
	}
}

// sessionSubAgentEnabled resolves the requested sub-agent capability for one
// session: the Runtime-owned session state when a runtime exists, otherwise
// the process-level flag.
func (s *server) sessionSubAgentEnabled(runtime *agentruntime.SessionRuntime) bool {
	if runtime != nil {
		return runtime.SubAgentCapabilitySnapshot()
	}
	if s == nil {
		return false
	}
	return s.multiAgent
}

// refreshSessionExpertTools updates only the adapter projection of the
// Runtime-owned expert binding. SessionRuntime.SetExpert remains responsible
// for validation, persistence, identity/skills rehydration and the canonical
// team capability decision; ACP merely swaps the manager-backed tool handles
// that must point at this session's mailbox and roster.
func (s *server) refreshSessionExpertTools(rt *sessionRuntime) error {
	if rt == nil || rt.runtime == nil || rt.registry == nil {
		return fmt.Errorf("session runtime is unavailable")
	}
	rt.setAgentMgr(nil)
	teamManager, err := s.registerTeamExpertTools(rt.runtime, rt.registry)
	if err != nil {
		return err
	}
	rt.setAgentMgr(teamManager)
	return nil
}

// refreshSessionManagerTools re-reconciles the manager-backed tool groups after
// a session-scoped capability changed (sub-agent toggle, expert binding). It
// keeps the current session manager so a live child is never orphaned, and lets
// the Runtime decide whether a manager is required at all. A manager this call
// had to build is session-scoped and therefore installed on the session; the
// process-wide manager stays out of sessionRuntime.agentMgr.
func (s *server) refreshSessionManagerTools(rt *sessionRuntime) error {
	if rt == nil || rt.runtime == nil || rt.registry == nil {
		return fmt.Errorf("session runtime is unavailable")
	}
	manager := rt.getAgentMgr()
	if manager == nil {
		manager = s.agentMgr
	}
	built := false
	factory := s.sessionManagerFactory(rt.runtime)
	build := func() (*agent.AgentManager, error) {
		created, err := factory()
		if err != nil {
			return nil, err
		}
		built = true
		return created, nil
	}
	reconciled, err := rt.runtime.ReconcileManagerBackedTools(agentruntime.ManagerBackedToolsOptions{
		Registry: rt.registry,
		Policy:   s.managerToolGroupPolicyFor(rt.runtime),
		Manager:  manager,
		Build:    build,
	})
	if err != nil {
		return err
	}
	if built || rt.runtime.TeamExpertActive() {
		rt.setAgentMgr(reconciled)
	}
	return nil
}

// sessionManagerFactory builds a session-scoped AgentManager for the shared
// Runtime reconciliation. It is only invoked when the Runtime resolves that a
// manager-backed capability is active and the caller has no usable handle.
func (s *server) sessionManagerFactory(runtime *agentruntime.SessionRuntime) agentruntime.ManagerFactory {
	return func() (*agent.AgentManager, error) {
		p, providerName, model, _, _ := runtime.ConfigSnapshot()
		if p == nil || model == nil {
			return nil, fmt.Errorf("session provider and model are required")
		}
		return agentruntime.NewAgentManager(agentruntime.AgentManagerOptions{
			Runtime: runtime, Provider: p, ProviderName: providerName, Model: model,
			Settings: s.currentSettings(), Allow: s.allow, MultiAgentEnabled: true,
			Worktree: s.worktrees, WorktreePerChild: s.currentSettings().WorktreePerChildSubagents(),
		})
	}
}

// getAgentMgr returns the session-scoped manager under its own lock.
func (rt *sessionRuntime) getAgentMgr() *agent.AgentManager {
	if rt == nil {
		return nil
	}
	rt.agentMgrMu.RLock()
	defer rt.agentMgrMu.RUnlock()
	return rt.agentMgr
}

// setAgentMgr replaces the session-scoped manager under its own lock.
func (rt *sessionRuntime) setAgentMgr(manager *agent.AgentManager) {
	if rt == nil {
		return
	}
	rt.agentMgrMu.Lock()
	rt.agentMgr = manager
	rt.agentMgrMu.Unlock()
}

// configureSessionBindings restores persisted per-session configuration.
// persistDefaults is only true while creating a session; loading an older
// session must remain read-only when those optional bindings are absent.
func (s *server) configureSessionBindings(runtime *agentruntime.SessionRuntime, mgr *session.Manager, persistDefaults bool) error {
	if runtime == nil || mgr == nil {
		return fmt.Errorf("session runtime and manager are required")
	}
	// Some unit fixtures exercise session replay without constructing an ACP
	// provider catalog. Leave those runtimes unbound; production ACP servers
	// always initialize the catalog before accepting session requests.
	if s == nil {
		return nil
	}
	snapshot := s.catalogSnapshot()
	providerName := snapshot.providerName
	modelID := ""
	modelEntry, hasModel := mgr.GetLatestModelChange()
	if hasModel {
		if modelEntry.Provider != "" {
			providerName = modelEntry.Provider
		}
		modelID = modelEntry.ModelID
	}
	var p provider.Provider
	var model *provider.Model
	var err error
	if snapshot.p == nil && !hasModel {
		// The default provider is unusable and the session carries no persisted
		// selection: keep it unbound so history and management stay available;
		// execution entry points gate with the structured provider reason.
		return nil
	}
	if !hasModel && strings.EqualFold(providerName, snapshot.providerName) && snapshot.p != nil && snapshot.m != nil {
		p, model = snapshot.p, snapshot.m
	} else {
		p, model, err = s.providerFor(providerName, modelID)
	}
	if err != nil {
		if hasModel && !strings.EqualFold(providerName, snapshot.providerName) {
			return &sessionProviderMismatchError{SessionProvider: providerName, SessionModel: modelID, CurrentProvider: snapshot.providerName, Cause: err}
		}
		if snapshot.providerStartup != nil && strings.EqualFold(providerName, snapshot.providerName) {
			// Never fail session load/new because the default provider is
			// unusable; the execution gate explains it with the same reason.
			return nil
		}
		return err
	}
	if model == nil {
		return fmt.Errorf("provider %q has no usable model", providerName)
	}
	mode := s.mode
	modeEntry, hasMode := mgr.GetLatestModeChange()
	if hasMode && strings.TrimSpace(modeEntry.Mode) != "" {
		mode = modeEntry.Mode
	}
	thinking := s.thinkingLevel
	thinkingEntry, hasThinking := mgr.GetLatestThinkingLevelChange()
	if hasThinking && strings.TrimSpace(thinkingEntry.ThinkingLevel) != "" {
		thinking = provider.ThinkingLevel(thinkingEntry.ThinkingLevel)
	}
	_, effectiveMode, err := runtime.ResolvePolicy(mode, "", "")
	if err != nil {
		return err
	}
	if err := runtime.ConfigureSession(p, providerName, model, effectiveMode, thinking); err != nil {
		return err
	}
	if persistDefaults && !hasModel {
		if _, err := mgr.AppendModelChange(providerName, model.ID); err != nil {
			return err
		}
	}
	if persistDefaults && !hasMode {
		if _, err := mgr.AppendModeChange(effectiveMode); err != nil {
			return err
		}
	}
	if persistDefaults && !hasThinking {
		_, _, _, _, effectiveThinking := runtime.ConfigSnapshot()
		if _, err := mgr.AppendThinkingLevelChange(string(effectiveThinking)); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) setSessionAdditionalDirectories(rt *sessionRuntime, directories []string) error {
	if rt == nil || rt.runtime == nil {
		return fmt.Errorf("session runtime is unavailable")
	}
	normalized, err := agentruntime.NormalizeAdditionalDirectories(directories)
	if err != nil {
		return err
	}
	if sameStringSlice(normalized, rt.runtime.AdditionalDirectoriesSnapshot()) {
		return nil
	}
	return s.withSessionMutationLease(rt.id, func() error {
		return rt.runtime.SetAdditionalDirectories(normalized)
	})
}

func (s *server) withSessionMutationLease(sessionID string, mutate func() error) error {
	if mutate == nil {
		return nil
	}
	if s == nil || s.currentSettings() == nil || strings.TrimSpace(sessionID) == "" {
		return mutate()
	}
	sessionDir := s.currentSettings().GetSessionDir()
	// A prompt in this process already owns the authoritative lease; the shared
	// unless-held helper skips the second acquisition and its persistence writes
	// still validate that lease's epoch and token. Otherwise reconcile through
	// the shared mutation lease so an orphaned run left by a crashed owner does
	// not permanently block administrative mutations.
	guard, err := agentruntime.AcquireSessionMutationUnlessHeld(context.Background(), sessionDir, sessionID, agentruntime.ExecutionAdmissionOptions{})
	if err != nil {
		if errors.Is(err, session.ErrRuntimeLeaseBusy) || errors.Is(err, session.ErrSessionRunActive) ||
			errors.Is(err, session.ErrSessionRecoveryRequired) || errors.Is(err, agentruntime.ErrDetachedRemoteExecution) {
			return fmt.Errorf("%w: %w", errACPActiveSessionRun, err)
		}
		return err
	}
	if guard != nil {
		defer guard.Release()
	}
	return mutate()
}

func sameStringSlice(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func (s *server) configureSessionCapabilities(runtime *agentruntime.SessionRuntime) error {
	if runtime == nil {
		return fmt.Errorf("session runtime is required")
	}
	sandboxEnabled := false
	browserEnabled := false
	webSearchEnabled := false
	subAgentEnabled := false
	if s != nil {
		browserEnabled = s.browser
		subAgentEnabled = s.multiAgent
		settings := s.currentSettings()
		sandboxEnabled = s.effectiveSandboxEnabled(settings)
		if settings != nil {
			webSearchEnabled = settings.IsWebSearchEnabled()
		}
	}
	return runtime.ConfigureCapabilities(sandboxEnabled, browserEnabled, webSearchEnabled, subAgentEnabled)
}

func (s *server) sessionConfigOptions(sessionID string) []agentruntime.SessionConfigOption {
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.runtime == nil {
		return nil
	}
	options := rt.runtime.ConfigOptions()
	// Do not advertise a web-search toggle that cannot work: the shared
	// Runtime always lists the option, while ACP owns the settings-based
	// availability projection for Desktop. An existing session keeps its
	// persisted toggle state and can still be read; only enablement is hidden.
	settings := s.currentSettings()
	if settings == nil || !settings.WebSearchUsable() {
		filtered := make([]agentruntime.SessionConfigOption, 0, len(options))
		for _, option := range options {
			if option.ID != agentruntime.ConfigOptionWebSearch {
				filtered = append(filtered, option)
			}
		}
		return filtered
	}
	return options
}

func (s *server) handleInitialize(req rpcRequest) {
	var in initializeRequest
	selectedVersion := protocolVersion
	if len(bytes.TrimSpace(req.Params)) == 0 {
		// Keep direct unit fixtures and legacy embedders working; wire clients
		// must provide protocolVersion per ACP.
		in.ProtocolVersion = protocolVersion
	} else if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	} else if in.ProtocolVersion < 0 || in.ProtocolVersion > 65535 {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: fmt.Sprintf("invalid protocolVersion %d", in.ProtocolVersion)})
		return
	} else {
		selectedVersion = selectProtocolVersion(in.ProtocolVersion)
		if selectedVersion == 0 {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32022, Message: "Unsupported protocol version", Data: map[string]any{"requested": in.ProtocolVersion, "supported": []int{1, 2}}})
			return
		}
	}
	workspaceCwd, workspaceAdditionalDirectories, err := s.resolveWorkspace(in.Meta, "")
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	s.mu.Lock()
	if s.initialized && s.otherRequestSeen {
		s.mu.Unlock()
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32600, Message: "initialize may only be called once"})
		return
	}
	s.initialized = true
	s.protocolVersion = selectedVersion
	if selectedVersion >= 2 {
		s.clientCaps = parseV2ClientCapabilities(in.Capabilities)
	} else {
		s.clientCaps = in.ClientCapabilities
	}
	if in.Meta.workspace() != nil && workspaceCwd != "" {
		s.workspaceCwd = workspaceCwd
		s.workspaceAdditionalDirectories = workspaceAdditionalDirectories
	}
	s.mu.Unlock()
	s.reauthorizeWorktrees()
	meta := map[string]any{
		mothxExtensionNamespace: map[string]any{
			"minClientProtocol":  1,
			"doctor":             true,
			"requestQuestion":    true,
			"sessionEvent":       true,
			"artifactProjection": true,
			"attachmentFetch":    true,
			"artifactEnabled":    s.artifactEnabled(),
			"features": []string{
				"sessionConfigProvider",
				"sessionDraftConfigOptions",
				"sessionEndless",
				"sessionDelete",
				"sessionSetTitle",
				"sessionListCwd",
				"sessionListAll",
				"sessionWorkDir",
				"sessionHistoryPaging",
				"sessionFork",
				"editorContext",
				"doctor",
				"requestQuestion",
				"artifactProjection",
				"attachmentFetch",
				"runStatus",
				"runPermissions",
				// sessionExecutionState advertises the additive execution
				// projection (canonical cross-process ownership snapshot) on
				// session/load, session/resume, and session list _meta.
				"sessionExecutionState",
				"sessionMeta",
				"projects",
				"workspaceExtend",
				"decisionDeadline",
				"approvalReview",
				"approvalTakeover",
				"planningActions",
				"subagentEvents",
				// subagentPanel advertises the read-only child-agent list and
				// transcript projections (mothx/subagent/list|messages).
				"subagentPanel",
				// sessionCommands advertises the slash commands ACP answers
				// itself (/browser, /subagent, /esm) through session/prompt.
				"sessionCommands",
				// esmMode advertises the additive _mothx/session_event
				// event=esm objective projection.
				"esmMode",
				// databaseIntegrity advertises the additive mothx/database/integrity
				// notification: the outcome of a startup database integrity check
				// that finished after the handshake.
				"databaseIntegrity",
				"toolResultImages",
				// usage_update carries the cumulative prompt-cache totals under
				// _meta["mothx.dev"] only while this key is advertised.
				"usageCacheProjection",
				"attachmentList",
				"manageSettings",
				"manageApplicationSettings",
				"manageServeConfig",
				"manageChannels",
				"manageQQChannel",
				"manageChannelRuntime",
				"manageProviders",
				"manageProviderConfig",
				"manageProviderOAuth",
				"manageSkills",
				"manageMcp",
				"manageCron",
				"manageStats",
				"manageMemory",
				"manageSkillHub",
				"manageSkillHubCatalog",
				"manageExperts",
				"manageKnowledgeBases",
				"manageEnv",
				"manageDeliveries",
				"knowledgeGraphIndex",
				"knowledgeBaseContext",
				// Additive knowledge management projections: index Run history and
				// file-level source browsing. Desktop gates their panels on these keys.
				"knowledgeRuns",
				"knowledgeSources",
				// Additive worktree management projections (mothx/worktree/*). The
				// keys are appended below only when creation stays enabled, so
				// worktree.enabled=false hides the controls instead of letting a
				// client discover a rejected method.
			},
		},
	}
	if caps, ok := meta[mothxExtensionNamespace].(map[string]any); ok && s.currentSettings() != nil && s.currentSettings().IsWorktreeEnabled() {
		if base, ok := caps["features"].([]string); ok {
			caps["features"] = append(base, "worktrees", "worktreeReset")
		}
	}
	if selectedVersion >= 2 {
		s.setAdvertisedV2Capabilities(s.v2AgentCapabilities())
		s.writeResponse(req.ID, s.v2InitializeResult(meta, clientInfo{Name: "mothx", Title: "MothX", Version: s.productVersion()}), nil)
		return
	}
	result := initializeResult{
		ProtocolVersion: protocolVersion,
		AgentCapabilities: agentCaps{
			LoadSession: true,
			// promptToIngresses materializes image/audio content blocks and
			// embedded resource/resource_link content through the Runtime input
			// contract, so the negotiated capabilities declare them truthfully.
			PromptCapabilities: promptCaps{
				Image:           true,
				Audio:           true,
				EmbeddedContext: true,
			},
			SessionCapabilities: sessionCaps{
				Close:                 &struct{}{},
				Delete:                &struct{}{},
				List:                  &struct{}{},
				Resume:                &struct{}{},
				Fork:                  &struct{}{},
				AdditionalDirectories: &struct{}{},
			},
			McPCapabilities: mcpCaps{HTTP: true, SSE: true},
			Meta:            meta,
		},
		AgentInfo: clientInfo{
			Name:    "mothx",
			Title:   "MothX",
			Version: s.productVersion(),
		},
		AuthMethods: []authMethod{},
		Meta:        meta,
	}
	s.writeResponse(req.ID, result, nil)
}

// startDisplayProjectionBackfill repairs old EventStore sessions that predate
// session_display_projection. It runs once per ACP host, after a short delay so
// the first handshake/list page is not competing for the write lock, and never
// blocks the read loop. Until a session is projected, list search keeps the
// legacy full-detail fallback for correctness.
func (s *server) startDisplayProjectionBackfill() {
	if s == nil {
		return
	}
	s.displayBackfillOnce.Do(func() {
		go func() {
			time.Sleep(2 * time.Second)
			if s.currentSettings() == nil {
				return
			}
			sessionDir := s.currentSettings().GetSessionDir()
			for attempt := 0; attempt < 8; attempt++ {
				result, err := session.BackfillSessionDisplayProjections(context.Background(), sessionDir, 64)
				if err != nil || !result.More {
					return
				}
			}
		}()
	})
}

func (s *server) handleDoctor(req rpcRequest) {
	var in doctorRequest
	if len(bytes.TrimSpace(req.Params)) > 0 {
		if err := json.Unmarshal(req.Params, &in); err != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
			return
		}
	}
	if in.Cwd != "" && !filepath.IsAbs(in.Cwd) {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "cwd must be an absolute path"})
		return
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd = s.cwd
	}
	result := doctor.Run(cwd, s.productVersion())
	s.writeResponse(req.ID, result, nil)
}

// effectivePermissionTimeout and effectiveQuestionTimeout keep the decision
// deadline defaults in one place. RunOptions (CLI flags / env) may extend
// them; a zero or negative configured value falls back to the documented ACP
// defaults instead of disabling the deadline.
func (s *server) effectivePermissionTimeout() time.Duration {
	if s != nil && s.permissionTimeout > 0 {
		return s.permissionTimeout
	}
	return defaultPermissionTimeout
}

func (s *server) effectiveQuestionTimeout() time.Duration {
	if s != nil && s.questionTimeout > 0 {
		return s.questionTimeout
	}
	return defaultQuestionTimeout
}

// artifactSessionUpdate projects one persisted Runtime attachment record as
// the additive sessionUpdate="artifact" notification. It is a thin projection
// of canonical state: identity, kind, size, run ownership, and status come
// from the Runtime-owned attachment record and are never synthesized here.
func artifactSessionUpdate(artifactID, filename, kind, mediaType string, size int64, runID string) sessionUpdate {
	sizeValue := int(size)
	return sessionUpdate{
		SessionUpdate: "artifact",
		ArtifactID:    artifactID,
		Filename:      filename,
		Kind:          kind,
		MediaType:     mediaType,
		Size:          &sizeValue,
		RunID:         runID,
		Status:        "generated",
	}
}

// replayGeneratedArtifacts re-emits artifact updates for artifacts persisted
// by earlier runs when a session is loaded so a client that missed the live
// notifications can still render artifact cards. Listing failures are logged
// and never fail the load itself.
func (s *server) replayGeneratedArtifacts(sessionID string) {
	if s == nil || s.currentSettings() == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	artifacts, err := session.ListGeneratedArtifacts(context.Background(), s.currentSettings().GetSessionDir(), sessionID)
	if err != nil {
		log.Printf("[acp] list generated artifacts for %s: %v", sessionID, err)
		return
	}
	for _, artifact := range artifacts {
		_ = s.notify(sessionID, artifactSessionUpdate(artifact.ID, artifact.Filename, artifact.Kind, artifact.MediaType, artifact.Bytes, artifact.RunID))
	}
}

// attachmentService returns the Runtime-owned attachment service bound to the
// session root. ACP provides only the protocol surface; storage layout,
// records, expiry, and integrity verification remain in internal/agentruntime
// backed by internal/session.
func (s *server) attachmentService() (*agentruntime.AttachmentService, error) {
	if s == nil || s.currentSettings() == nil {
		return nil, fmt.Errorf("ACP settings are unavailable")
	}
	return agentruntime.NewAttachmentService(s.currentSettings().GetSessionDir(), agentruntime.DefaultAttachmentPolicy())
}

func attachmentFetchRPCError(code, message string, extra map[string]any) *mcp.RPCError {
	return acpStructuredRPCError(-32000, code, message, extra)
}

// handleAttachmentFetch serves the mothx/attachment/fetch extension: a
// read-only retrieval of one session attachment's content from the
// Runtime-owned private store. Content is capped at maxRequestBytes so the
// response stays within the ACP stdio message limit; oversized, missing,
// expired, or session-foreign attachments produce structured RPC errors and
// never fall back to adapter-local file scanning.
func (s *server) handleAttachmentFetch(req rpcRequest) {
	var in attachmentFetchRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" || strings.TrimSpace(in.AttachmentID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and attachmentId are required"})
		return
	}
	sessionID := strings.TrimSpace(in.SessionID)
	attachmentID := strings.TrimSpace(in.AttachmentID)
	service, err := s.attachmentService()
	if err != nil {
		s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_unavailable", err.Error(), nil))
		return
	}
	record, reader, err := service.Open(context.Background(), sessionID, attachmentID)
	if err != nil {
		switch {
		case dao.IsNoRowsAttachment(err):
			s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_not_found", fmt.Sprintf("attachment %s is not available for session %s", attachmentID, sessionID), nil))
		case strings.Contains(err.Error(), "expired"):
			s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_expired", fmt.Sprintf("attachment %s has expired", attachmentID), nil))
		default:
			s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_unavailable", fmt.Sprintf("open attachment %s: %v", attachmentID, err), nil))
		}
		return
	}
	defer reader.Close()
	if record.Bytes > maxRequestBytes {
		s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_too_large", fmt.Sprintf("attachment %s exceeds the %d byte fetch limit", attachmentID, int64(maxRequestBytes)), map[string]any{"size": record.Bytes, "maxBytes": int64(maxRequestBytes)}))
		return
	}
	content, err := io.ReadAll(io.LimitReader(reader, maxRequestBytes+1))
	if err != nil {
		s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_unavailable", fmt.Sprintf("read attachment %s: %v", attachmentID, err), nil))
		return
	}
	if int64(len(content)) > maxRequestBytes {
		s.writeResponse(req.ID, nil, attachmentFetchRPCError("attachment_too_large", fmt.Sprintf("attachment %s exceeds the %d byte fetch limit", attachmentID, int64(maxRequestBytes)), map[string]any{"size": int64(len(content)), "maxBytes": int64(maxRequestBytes)}))
		return
	}
	s.writeResponse(req.ID, attachmentFetchResult{
		Filename:      record.Filename,
		MediaType:     record.MediaType,
		Size:          record.Bytes,
		ContentBase64: base64.StdEncoding.EncodeToString(content),
	}, nil)
}

func (s *server) productVersion() string {
	if s != nil && strings.TrimSpace(s.version) != "" {
		return s.version
	}
	return appversion.Current()
}

// resolveWorkspace combines request-level workspace metadata with the
// top-level cwd/additionalDirectories fields and applies the workspace window
// negotiated during initialize. A process without negotiated metadata keeps
// the permissive behavior needed by embedded/unit callers.
func (s *server) resolveWorkspace(meta requestMeta, requestedCwd string, requestedAdditional ...[]string) (string, []string, error) {
	var configuredCwd, fallbackCwd string
	var configuredAdditional []string
	if s != nil {
		s.mu.Lock()
		configuredCwd = s.workspaceCwd
		configuredAdditional = append([]string(nil), s.workspaceAdditionalDirectories...)
		fallbackCwd = s.cwd
		s.mu.Unlock()
	}

	spec := meta.workspace()
	requestedCwd = strings.TrimSpace(requestedCwd)
	if spec != nil && strings.TrimSpace(spec.Cwd) != "" {
		metaCwd := filepath.Clean(strings.TrimSpace(spec.Cwd))
		if !filepath.IsAbs(metaCwd) {
			return "", nil, fmt.Errorf("workspace cwd must be an absolute path")
		}
		if requestedCwd != "" && filepath.Clean(requestedCwd) != metaCwd {
			return "", nil, fmt.Errorf("cwd does not match workspace cwd")
		}
		requestedCwd = metaCwd
	}
	if requestedCwd == "" {
		requestedCwd = configuredCwd
	}
	if requestedCwd == "" {
		requestedCwd = fallbackCwd
	}
	if requestedCwd != "" {
		if !filepath.IsAbs(requestedCwd) {
			return "", nil, fmt.Errorf("cwd must be an absolute path")
		}
		requestedCwd = filepath.Clean(requestedCwd)
	}

	var additional []string
	if len(requestedAdditional) > 0 && requestedAdditional[0] != nil {
		additional = requestedAdditional[0]
	} else if spec != nil {
		additional = spec.AdditionalDirectories
	}
	normalizedAdditional, err := agentruntime.NormalizeAdditionalDirectories(additional)
	if err != nil {
		return "", nil, err
	}

	if configuredCwd != "" {
		allowed := map[string]struct{}{filepath.Clean(configuredCwd): {}}
		for _, directory := range configuredAdditional {
			allowed[filepath.Clean(directory)] = struct{}{}
		}
		if requestedCwd == "" {
			return "", nil, fmt.Errorf("workspace cwd is required")
		}
		if _, ok := allowed[requestedCwd]; !ok && !s.workspaceRootAuthorized(requestedCwd, allowed) {
			return "", nil, fmt.Errorf("cwd is outside the negotiated workspace")
		}
		for _, directory := range normalizedAdditional {
			if _, ok := allowed[directory]; !ok && !s.workspaceRootAuthorized(directory, allowed) {
				return "", nil, fmt.Errorf("additional directory is outside the negotiated workspace: %s", directory)
			}
		}
	}
	return requestedCwd, normalizedAdditional, nil
}

// workspaceRootAuthorized reports whether dir is inside the negotiated window
// or is a Runtime-granted worktree directory. Worktrees are a distinct
// authorization source: they are created by the Runtime, do not consume the
// client's additional-directory budget, and are re-authorized from the registry
// on restart.
func (s *server) workspaceRootAuthorized(dir string, allowed map[string]struct{}) bool {
	if _, ok := allowed[dir]; ok {
		return true
	}
	return s != nil && s.worktrees != nil && s.worktrees.IsAuthorized(dir)
}

func (s *server) validateExternalPath(path string) error {
	s.mu.Lock()
	root := s.workspaceCwd
	roots := append([]string{root}, s.workspaceAdditionalDirectories...)
	s.mu.Unlock()
	if root == "" {
		return nil
	}
	for _, directory := range roots {
		if within, err := util.IsWithinPath(directory, path); err == nil && within {
			return nil
		}
	}
	return fmt.Errorf("path is outside the negotiated workspace")
}

func acpInitialized(s *server) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.initialized
}

func startupErrorFromDoctor(result doctor.Response) error {
	for _, check := range result.Checks {
		if check.Status != doctor.StatusError {
			continue
		}
		code := "config_invalid"
		message := strings.ToLower(strings.TrimSpace(check.Detail))
		if check.ID == "cwd" {
			code = "cwd_invalid"
			message = "working directory is unavailable"
		} else if check.ID == "provider.default" {
			if strings.Contains(strings.ToLower(check.Detail), "unknown provider") {
				code = "provider_unknown"
			} else {
				code = "provider_unusable"
			}
			message = doctorStartupMessage(check.Detail)
		} else if check.ID == "model.default" {
			code = "model_unknown"
			message = doctorStartupMessage(check.Detail)
		}
		if message == "" {
			message = strings.ToLower(check.Title) + " check failed"
		}
		return &startupError{Code: code, Message: message, Fix: check.Fix}
	}
	return nil
}

func doctorStartupMessage(detail string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return "configuration is unusable"
	}
	parts := strings.SplitN(detail, ":", 2)
	if len(parts) == 2 && strings.EqualFold(strings.TrimSpace(parts[1]), "missing api key") {
		return "default provider " + strings.TrimSpace(parts[0]) + " has no API key"
	}
	// Doctor details are intentionally secret-free. Normalize the stable
	// provider/model wording for the one-line ACP error without echoing any
	// provider response or credential.
	return strings.ToLower(detail)
}

func classifyACPStartupError(err error) *startupError {
	if err == nil {
		return nil
	}
	var existing *startupError
	if errors.As(err, &existing) && existing != nil {
		return existing
	}
	message := strings.ToLower(err.Error())
	code := "config_invalid"
	publicMessage := "ACP configuration is invalid"
	fix := "Check settings.json and ACP options"
	switch {
	case strings.Contains(message, "unknown provider"):
		code = "provider_unknown"
		publicMessage = "selected provider is not configured"
		fix = "Choose a configured provider"
	case strings.Contains(message, "model") && (strings.Contains(message, "available") || strings.Contains(message, "unknown")):
		code = "model_unknown"
		publicMessage = "selected model is not available for the provider"
		fix = "Choose a model listed for this provider"
	case strings.Contains(message, "api key"), strings.Contains(message, "base url"):
		code = "provider_unusable"
		publicMessage = "selected provider is unusable"
		fix = "Configure the provider API key and base URL"
	}
	return &startupError{Code: code, Message: publicMessage, Fix: fix, Cause: err}
}

func writeACPStartupError(err error) {
	var startup *startupError
	if !errors.As(err, &startup) || startup == nil {
		startup = classifyACPStartupError(err)
	}
	payload := map[string]string{
		"code":    startup.Code,
		"message": startup.Message,
	}
	if startup.Fix != "" {
		payload["fix"] = startup.Fix
	}
	data, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return
	}
	fmt.Fprintf(os.Stderr, "MOTHX_ACP_ERROR %s\n", data)
}

// IsStartupError reports whether Run failed before ACP initialization. CLI
// adapters use this to avoid appending an unstructured Cobra error after the
// machine-readable stderr line has already been emitted.
func IsStartupError(err error) bool {
	var startup *startupError
	return errors.As(err, &startup)
}

func (s *server) handleNewSession(req rpcRequest) {
	var in newSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	cwd, additionalDirectories, err := s.resolveWorkspace(in.Meta, in.Cwd, in.AdditionalDirectories)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	if cwd == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "cwd is required"})
		return
	}
	if s.providerUnavailable() {
		s.writeResponse(req.ID, nil, s.providerGateError())
		return
	}
	mgr, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: cwd, SessionDir: s.currentSettings().GetSessionDir()})
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	id := mgr.GetHeader().ID
	registry := s.newToolRegistry(cwd, mgr)
	if registry == nil {
		_ = agentruntime.DeleteSession(s.currentSettings().GetSessionDir(), id)
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "build ACP registry failed"})
		return
	}
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		ID: id, Source: agentruntime.SourceACP, WorkDir: cwd, Manager: mgr, Registry: registry,
		Providers:  s.currentProviderCatalog(),
		SandboxMgr: s.sbMgr, SandboxFromSettings: true, SkillsMgr: s.skillsMgr, ExtraContext: s.extraContext, RuleContent: s.ruleContent,
		Settings: s.currentSettings(), Workflows: s.workflows, Browser: s.browser, ArtifactEnabled: s.artifactEnabled(),
	})
	if err == nil {
		err = s.configureSessionBindings(runtime, mgr, true)
	}
	if err == nil {
		err = s.configureSessionCapabilities(runtime)
	}
	var teamAgentMgr *agent.AgentManager
	if err == nil {
		teamAgentMgr, err = s.registerTeamExpertTools(runtime, registry)
	}
	if err == nil {
		registry.SetAdditionalDirectories(runtime.AdditionalDirectoriesSnapshot())
	}
	if err == nil {
		err = runtime.SetAdditionalDirectories(additionalDirectories)
	}
	if err == nil {
		registry.SetAdditionalDirectories(runtime.AdditionalDirectoriesSnapshot())
	}
	if err == nil {
		err = runtime.ConnectConfiguredMCP(context.Background(), agentruntime.MCPPolicy{Servers: in.McpServers, Callbacks: s.buildMCPCallbacks(id)})
	}
	if err != nil {
		runtime.Close()
		if cleanupErr := agentruntime.DeleteSession(s.currentSettings().GetSessionDir(), id); cleanupErr != nil {
			log.Printf("[acp] cleanup failed session %s: %v", id, cleanupErr)
		}
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	mcpClients := runtime.MCPClients
	s.mu.Lock()
	if old := s.sessions[id]; old != nil {
		old.closeResources()
	}
	runRuntime := &agentruntime.ExecutionRuntime{}
	runRuntime.SetRunStore(agentruntime.RunStore{SessionDir: s.currentSettings().GetSessionDir()})
	runtime.SetExecution(runRuntime)
	runRuntime.SetEventSink(agentruntime.SessionRunEventSink{SessionDir: s.currentSettings().GetSessionDir()})
	rt := &sessionRuntime{
		runtime: runtime, execution: runRuntime,
		decisions: &agentruntime.DecisionService{},
		id:        id, mgr: mgr, registry: registry, mcp: mcpClients, agentMgr: teamAgentMgr,
	}
	s.sessions[id] = rt
	runtime.SetDecisions(rt.decisions)
	s.mu.Unlock()
	s.enableSessionMailboxWake(rt)
	s.writeResponse(req.ID, s.sessionSetupResult(id, newSessionResult{SessionID: id, Modes: sessionModes(runtime), ConfigOptions: s.sessionConfigOptions(id)}), nil)
	_ = s.notifyAvailableCommands(id)
}

func (s *server) handleDraftConfigOptions(req rpcRequest) {
	var in draftConfigOptionsRequest
	if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	cwd, _, err := s.resolveWorkspace(in.Meta, in.Cwd)
	if err != nil || strings.TrimSpace(cwd) == "" {
		message := "cwd is required"
		if err != nil {
			message = err.Error()
		}
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: message})
		return
	}
	snapshot := s.catalogSnapshot()
	if snapshot.p == nil {
		if s.isV2() {
			s.writeResponse(req.ID, map[string]any{"configOptions": []any{}}, nil)
		} else {
			s.writeResponse(req.ID, map[string]any{"configOptions": []agentruntime.SessionConfigOption{}}, nil)
		}
		return
	}
	options := agentruntime.SessionConfigOptionsWithProviders(snapshot.providerName, snapshot.providers, snapshot.p.Models(), snapshot.m, s.mode, s.thinkingLevel)
	options = append(options, agentruntime.ExpertConfigOption(cwd, ""))
	// A draft shell has no session to read capabilities from, so the pre-session
	// projection carries the process defaults for the session-scoped toggles a
	// client can pick before session/new.
	options = append(options,
		agentruntime.SessionConfigOption{Type: "boolean", ID: agentruntime.ConfigOptionBrowser, Name: "Browser", Category: "browser", CurrentValue: strconv.FormatBool(s.browser)},
		agentruntime.SessionConfigOption{Type: "boolean", ID: agentruntime.ConfigOptionSubAgent, Name: "Sub-agent", Category: "subagent", CurrentValue: strconv.FormatBool(s.multiAgent)},
	)
	if s.isV2() {
		s.writeResponse(req.ID, map[string]any{"configOptions": v2ConfigOptions(options)}, nil)
	} else {
		s.writeResponse(req.ID, map[string]any{"configOptions": options}, nil)
	}
}

func (s *server) handleLoadSession(req rpcRequest) {
	var in loadSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	cwd, additionalDirectories, err := s.resolveWorkspace(in.Meta, in.Cwd, in.AdditionalDirectories)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	if cwd == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "cwd is required"})
		return
	}
	if _, err := agentruntime.ValidateWorkDir(cwd); err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if existing := s.sessionRuntime(in.SessionID); existing != nil {
		if existing.mgr == nil || existing.mgr.GetHeader() == nil || filepath.Clean(existing.mgr.GetHeader().Cwd) != cwd {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "session is not available for cwd"})
			return
		}
		if err := s.setSessionAdditionalDirectories(existing, additionalDirectories); err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		existing.registry.SetAdditionalDirectories(existing.runtime.AdditionalDirectoriesSnapshot())
		if existing.mgr != nil && existing.mgr.Partial() && in.HistoryLimit <= 0 {
			// A full-history load cannot be served from the tail-only Manager.
			if err := existing.mgr.Reload(); err != nil {
				s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
				return
			}
			_ = existing.mgr.MigrateToEventStore(context.Background())
		}
		if err := s.replayPendingDecisionRequests(in.SessionID); err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		history, err := s.projectInitialTranscript(in.SessionID, existing.mgr, in.HistoryLimit)
		if err != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
			return
		}
		s.replayGeneratedArtifacts(in.SessionID)
		s.writeResponse(req.ID, s.sessionSetupResult(in.SessionID, newSessionResult{SessionID: in.SessionID, Modes: sessionModes(existing.runtime), ConfigOptions: s.sessionConfigOptions(in.SessionID), History: history, Execution: s.sessionExecutionProjection(in.SessionID)}), nil)
		_ = s.notifyAvailableCommands(in.SessionID)
		return
	}
	rt, err := s.openSessionRuntimeWithHistory(in.SessionID, cwd, in.McpServers, in.HistoryLimit)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if err := s.setSessionAdditionalDirectories(rt, additionalDirectories); err != nil {
		rt.closeResources()
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	rt.registry.SetAdditionalDirectories(rt.runtime.AdditionalDirectoriesSnapshot())
	s.installSessionRuntime(rt)
	history, err := s.projectInitialTranscript(in.SessionID, rt.mgr, in.HistoryLimit)
	if err != nil {
		rt.closeResources()
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	s.replayGeneratedArtifacts(in.SessionID)
	s.writeResponse(req.ID, s.sessionSetupResult(in.SessionID, newSessionResult{SessionID: in.SessionID, Modes: sessionModes(rt.runtime), ConfigOptions: s.sessionConfigOptions(in.SessionID), History: history, Execution: s.sessionExecutionProjection(in.SessionID)}), nil)
	_ = s.notifyAvailableCommands(in.SessionID)
}

// sessionExecutionProjection projects the canonical cross-process execution
// state for additive ACP responses (feature key sessionExecutionState). Idle
// sessions and inspection failures are omitted: the projection is
// informational and must never fail a load/resume or invent adapter-local
// ownership semantics.
func (s *server) sessionExecutionProjection(sessionID string) *agentruntime.SessionExecutionSnapshot {
	if s == nil || s.currentSettings() == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	snapshot, err := agentruntime.InspectSessionExecution(s.currentSettings().GetSessionDir(), sessionID)
	if err != nil || snapshot.State == agentruntime.SessionExecutionIdle {
		return nil
	}
	return &snapshot
}

// handleSessionHistory returns one earlier transcript page for an already
// loaded session. It is intentionally a read-only ACP projection of the
// Runtime-owned manager, not a Desktop-owned history store.
func (s *server) handleSessionHistory(req rpcRequest) {
	var in transcriptPageRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	rt := s.sessionRuntime(in.SessionID)
	if rt == nil || rt.mgr == nil {
		s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		return
	}
	page, err := s.transcriptPage(in.SessionID, rt.mgr, in.Cursor, in.Limit)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	s.writeResponse(req.ID, page, nil)
}

func (s *server) handleResumeSession(req rpcRequest) {
	var in resumeSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	cwd, additionalDirectories, err := s.resolveWorkspace(in.Meta, in.Cwd, in.AdditionalDirectories)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	if cwd == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "cwd is required"})
		return
	}
	if _, err := agentruntime.ValidateWorkDir(cwd); err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if existing := s.sessionRuntime(in.SessionID); existing != nil {
		if existing.mgr == nil || existing.mgr.GetHeader() == nil || filepath.Clean(existing.mgr.GetHeader().Cwd) != cwd {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "session is not available for cwd"})
			return
		}
		if err := s.setSessionAdditionalDirectories(existing, additionalDirectories); err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		existing.registry.SetAdditionalDirectories(existing.runtime.AdditionalDirectoriesSnapshot())
		if rpcErr := s.prepareV2Resume(in, existing.mgr); rpcErr != nil {
			s.writeResponse(req.ID, nil, rpcErr)
			return
		}
		if err := s.replayPendingDecisionRequests(in.SessionID); err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		s.replayGeneratedArtifacts(in.SessionID)
		s.writeResponse(req.ID, s.sessionSetupResult(in.SessionID, newSessionResult{SessionID: in.SessionID, Modes: sessionModes(existing.runtime), ConfigOptions: s.sessionConfigOptions(in.SessionID), Execution: s.sessionExecutionProjection(in.SessionID)}), nil)
		_ = s.notifyAvailableCommands(in.SessionID)
		return
	}
	rt, err := s.openSessionRuntime(in.SessionID, cwd, in.McpServers)
	if err != nil {
		if acpSessionAbsentError(err) {
			s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		} else {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		}
		return
	}
	if err := s.setSessionAdditionalDirectories(rt, additionalDirectories); err != nil {
		rt.closeResources()
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	rt.registry.SetAdditionalDirectories(rt.runtime.AdditionalDirectoriesSnapshot())
	s.installSessionRuntime(rt)
	if rpcErr := s.prepareV2Resume(in, rt.mgr); rpcErr != nil {
		s.writeResponse(req.ID, nil, rpcErr)
		return
	}
	s.replayGeneratedArtifacts(in.SessionID)
	s.writeResponse(req.ID, s.sessionSetupResult(in.SessionID, newSessionResult{SessionID: in.SessionID, Modes: sessionModes(rt.runtime), ConfigOptions: s.sessionConfigOptions(in.SessionID), Execution: s.sessionExecutionProjection(in.SessionID)}), nil)
	_ = s.notifyAvailableCommands(in.SessionID)
}

func (s *server) handleForkSession(req rpcRequest) {
	var in forkSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId is required"})
		return
	}
	if s.currentSettings() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "ACP settings are unavailable"})
		return
	}
	parent, err := session.OpenByIDExact(s.currentSettings().GetSessionDir(), in.SessionID)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if parent.GetHeader() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "parent session header is unavailable"})
		return
	}
	if requestedParent := strings.TrimSpace(in.Meta.parentSessionID()); requestedParent != "" && requestedParent != in.SessionID {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "fork parentSessionId must match sessionId"})
		return
	}
	cwd := in.Cwd
	if strings.TrimSpace(cwd) == "" {
		cwd = parent.GetHeader().Cwd
	}
	resolvedCwd, additionalDirectories, err := s.resolveWorkspace(in.Meta, cwd, in.AdditionalDirectories)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	if resolvedCwd != filepath.Clean(parent.GetHeader().Cwd) {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "fork cwd must match the parent session cwd"})
		return
	}
	if _, err := agentruntime.ValidateWorkDir(resolvedCwd); err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	requestID := strings.TrimSpace(in.RequestID)
	if requestID == "" {
		requestID = strings.TrimSpace(string(req.ID))
	}
	if requestID == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "fork request requires an idempotency requestId"})
		return
	}
	forkOptions := agentruntime.ForkOptions{
		SourceSessionID: in.SessionID,
		AtSeq:           in.AtSeq,
		RequestID:       requestID,
		TitleMode:       in.TitleMode,
	}
	if in.ExpertID != nil {
		expertID := strings.TrimSpace(*in.ExpertID)
		if expertID != "" {
			bundle, inspectErr := agentruntime.InspectExpert(resolvedCwd, expertID)
			if inspectErr != nil {
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: inspectErr.Error()})
				return
			}
			if bundle == nil || bundle.Invalid {
				message := fmt.Sprintf("expert bundle %q is invalid", expertID)
				if bundle != nil && strings.TrimSpace(bundle.InvalidReason) != "" {
					message += ": " + bundle.InvalidReason
				}
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: message})
				return
			}
		}
		result, err := agentruntime.ForkWithExpert(context.Background(), s.currentSettings().GetSessionDir(), forkOptions, expertID)
		if err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		s.completeForkSession(req, in, result, resolvedCwd, additionalDirectories)
		return
	}
	result, err := agentruntime.Fork(context.Background(), s.currentSettings().GetSessionDir(), forkOptions)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	s.completeForkSession(req, in, result, resolvedCwd, additionalDirectories)
}

// completeForkSession opens and publishes the child after either a normal
// fork or the Runtime-owned expert-switch fork has persisted it.
func (s *server) completeForkSession(req rpcRequest, in forkSessionRequest, result agentruntime.ForkResult, resolvedCwd string, additionalDirectories []string) {
	rt, err := s.openSessionRuntime(result.SessionID, resolvedCwd, in.McpServers)
	if err != nil {
		_ = agentruntime.DeleteSession(s.currentSettings().GetSessionDir(), result.SessionID)
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if in.AdditionalDirectories != nil || (in.Meta.workspace() != nil && in.Meta.workspace().AdditionalDirectories != nil) {
		if err := s.setSessionAdditionalDirectories(rt, additionalDirectories); err != nil {
			rt.closeResources()
			_ = agentruntime.DeleteSession(s.currentSettings().GetSessionDir(), result.SessionID)
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		rt.registry.SetAdditionalDirectories(rt.runtime.AdditionalDirectoriesSnapshot())
	}
	s.installSessionRuntime(rt)
	s.writeResponse(req.ID, s.sessionSetupResult(result.SessionID, newSessionResult{
		SessionID:       result.SessionID,
		ParentSessionID: result.ParentSessionID,
		Modes:           sessionModes(rt.runtime),
		ConfigOptions:   s.sessionConfigOptions(result.SessionID),
	}), nil)
	_ = s.notifyAvailableCommands(result.SessionID)
}

func (s *server) handleSetConfigOption(req rpcRequest) {
	if !s.requireV2Capability(req, "session") {
		return
	}
	var in setConfigOptionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" || strings.TrimSpace(in.ConfigID) == "" || len(bytes.TrimSpace(in.Value)) == 0 {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId, configId, and value are required"})
		return
	}
	configID := strings.TrimSpace(in.ConfigID)
	switch configID {
	case "thought_level", "thinking":
		configID = agentruntime.ConfigOptionThinkingLevel
	case "web-search", "websearch":
		configID = agentruntime.ConfigOptionWebSearch
	}
	rawValue := in.Value
	if s.isV2() {
		unwrapped, unwrapErr := v2SetConfigValue(in.Value)
		if unwrapErr != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: unwrapErr.Error()})
			return
		}
		rawValue = unwrapped
	}
	value, err := acpConfigValue(rawValue, configID == agentruntime.ConfigOptionExpert)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	rt := s.sessionRuntime(in.SessionID)
	if rt == nil || rt.runtime == nil {
		s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		return
	}
	var mutationErr error
	if configID == agentruntime.ConfigOptionSandbox || configID == agentruntime.ConfigOptionBrowser || configID == agentruntime.ConfigOptionWebSearch || configID == agentruntime.ConfigOptionSubAgent {
		enabled, parseErr := strconv.ParseBool(strings.TrimSpace(value))
		if parseErr != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "boolean config value is required"})
			return
		}
		if configID == agentruntime.ConfigOptionWebSearch && enabled {
			if settings := s.currentSettings(); settings == nil || !settings.WebSearchUsable() {
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "web search is not configured: enable it and set webSearch.token"})
				return
			}
		}
		if configID == agentruntime.ConfigOptionSandbox && !enabled {
			_, _, _, sessionMode, _ := rt.runtime.ConfigSnapshot()
			_, effectiveMode, resolveErr := rt.runtime.ResolvePolicy(sessionMode, "", s.mode)
			if resolveErr != nil {
				effectiveMode = sessionMode
			}
			if effectiveMode == agentruntime.ModeAgent {
				s.writeResponse(req.ID, nil, acpStructuredRPCError(-32602, "sandbox_required",
					"Agent mode requires the standard sandbox; select Yolo or OS to run without it",
					map[string]any{"sandbox": true, "mode": effectiveMode}))
				return
			}
		}
		mutationErr = s.withSessionMutationLease(in.SessionID, func() error {
			if err := rt.runtime.SetCapabilityOption(configID, enabled); err != nil {
				return err
			}
			if configID == agentruntime.ConfigOptionSubAgent {
				// The sub-agent capability owns manager-backed tool groups, so a
				// change must re-reconcile them through the shared Runtime entry
				// point instead of leaving the registry one toggle behind.
				return s.refreshSessionManagerTools(rt)
			}
			return nil
		})
	} else if configID == agentruntime.ConfigOptionExpert {
		mutationErr = s.withSessionMutationLease(in.SessionID, func() error {
			if err := rt.runtime.SetConfigOption(configID, value); err != nil {
				return err
			}
			return s.refreshSessionExpertTools(rt)
		})
	} else {
		mutationErr = s.withSessionMutationLease(in.SessionID, func() error {
			return rt.runtime.SetConfigOption(configID, value)
		})
	}
	if mutationErr != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: mutationErr.Error()})
		return
	}
	options := s.sessionConfigOptions(in.SessionID)
	s.notify(in.SessionID, sessionUpdate{SessionUpdate: "config_option_update", ConfigOptions: options})
	s.notifySessionInfo(in.SessionID)
	if s.isV2() {
		s.writeResponse(req.ID, map[string]any{"configOptions": v2ConfigOptions(options)}, nil)
	} else {
		s.writeResponse(req.ID, map[string]any{"configOptions": options}, nil)
	}
}

func acpConfigValue(raw json.RawMessage, allowEmpty bool) (string, error) {
	raw = bytes.TrimSpace(raw)
	var value string
	if err := json.Unmarshal(raw, &value); err == nil {
		if strings.TrimSpace(value) == "" && !allowEmpty {
			return "", fmt.Errorf("config value must not be empty")
		}
		return value, nil
	}
	var boolean bool
	if err := json.Unmarshal(raw, &boolean); err == nil && (bytes.Equal(raw, []byte("true")) || bytes.Equal(raw, []byte("false"))) {
		return strconv.FormatBool(boolean), nil
	}
	return "", fmt.Errorf("config value must be a string or boolean")
}

func (s *server) handleSetMode(req rpcRequest) {
	var in setModeRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and mode are required"})
		return
	}
	modeID := strings.TrimSpace(in.ModeID)
	if modeID == "" {
		modeID = strings.TrimSpace(in.Mode)
	}
	if modeID == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and modeId are required"})
		return
	}
	rt := s.sessionRuntime(in.SessionID)
	if rt == nil || rt.runtime == nil {
		s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		return
	}
	// SessionRuntime snapshots the binding for the active prompt; changing the
	// mode here therefore affects the next prompt and remains protocol-safe.
	if err := s.withSessionMutationLease(in.SessionID, func() error {
		return rt.runtime.SetConfigOption(agentruntime.ConfigOptionMode, modeID)
	}); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	options := s.sessionConfigOptions(in.SessionID)
	_, _, _, effectiveMode, _ := rt.runtime.ConfigSnapshot()
	s.notify(in.SessionID, sessionUpdate{SessionUpdate: "current_mode_update", CurrentModeID: effectiveMode})
	s.notify(in.SessionID, sessionUpdate{SessionUpdate: "config_option_update", ConfigOptions: options})
	s.notifySessionInfo(in.SessionID)
	s.writeResponse(req.ID, map[string]any{}, nil)
}

func mustJSON(value any) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}

func (s *server) sessionRuntime(sessionID string) *sessionRuntime {
	if s == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	return rt
}

func (s *server) openSessionRuntime(sessionID, cwd string, servers []mcp.ServerConfig) (*sessionRuntime, error) {
	return s.openSessionRuntimeWithHistory(sessionID, cwd, servers, 0)
}

// openSessionRuntimeWithHistory opens only the EventStore tail when the caller
// requested a bounded history page and the session supports it. Everything
// else (prompt, fork, resume, new) keeps the canonical full open. A tail-open
// Manager is Partial; the first prompt Reloads it before replaying or
// appending, so the fast path never becomes a second lifecycle.
func (s *server) openSessionRuntimeWithHistory(sessionID, cwd string, servers []mcp.ServerConfig, historyLimit int) (*sessionRuntime, error) {
	sessionDir := s.currentSettings().GetSessionDir()
	var mgr *session.Manager
	var err error
	if historyLimit > 0 {
		mgr, err = session.OpenByIDExactTail(sessionDir, sessionID, cwd, historyLimit)
	}
	if mgr == nil {
		mgr, err = agentruntime.OpenSessionForWorkDir(cwd, sessionDir, sessionID)
	}
	if err != nil {
		return nil, err
	}
	registry := s.newToolRegistry(cwd, mgr)
	if registry == nil {
		return nil, fmt.Errorf("build ACP registry failed")
	}
	resolvedSource, err := agentruntime.ResolveSourceFromSession(s.currentSettings().GetSessionDir(), sessionID, agentruntime.SourceResolutionInput{
		SessionHeader: mgr.GetHeader(), Requested: agentruntime.SourceACP,
	})
	if err != nil {
		return nil, err
	}
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		ID: sessionID, Source: resolvedSource.Source, EntrySource: agentruntime.SourceACP, WorkDir: cwd, Manager: mgr, Registry: registry,
		Providers:  s.currentProviderCatalog(),
		SandboxMgr: s.sbMgr, SandboxFromSettings: true, SkillsMgr: s.skillsMgr, ExtraContext: s.extraContext, RuleContent: s.ruleContent,
		Settings: s.currentSettings(), Workflows: s.workflows, Browser: s.browser, ArtifactEnabled: s.artifactEnabled(),
	})
	if err == nil {
		err = s.configureSessionBindings(runtime, mgr, false)
	}
	if err == nil {
		err = s.configureSessionCapabilities(runtime)
	}
	var teamAgentMgr *agent.AgentManager
	if err == nil {
		teamAgentMgr, err = s.registerTeamExpertTools(runtime, registry)
	}
	if err == nil {
		registry.SetAdditionalDirectories(runtime.AdditionalDirectoriesSnapshot())
	}
	if err == nil {
		err = runtime.ConnectConfiguredMCP(context.Background(), agentruntime.MCPPolicy{Servers: servers, Callbacks: s.buildMCPCallbacks(sessionID)})
	}
	if err != nil {
		runtime.Close()
		return nil, err
	}
	mcpClients := runtime.MCPClients
	runRuntime := &agentruntime.ExecutionRuntime{}
	runRuntime.SetRunStore(agentruntime.RunStore{SessionDir: s.currentSettings().GetSessionDir()})
	runtime.SetExecution(runRuntime)
	runRuntime.SetEventSink(agentruntime.SessionRunEventSink{SessionDir: s.currentSettings().GetSessionDir()})
	seededCost, seededUsage := persistedSessionUsage(mgr, runtimeModel(runtime))
	rt := &sessionRuntime{
		runtime: runtime, execution: runRuntime,
		decisions: &agentruntime.DecisionService{},
		id:        sessionID, mgr: mgr, registry: registry, mcp: mcpClients, agentMgr: teamAgentMgr,
		cost:       seededCost,
		usageCache: seededUsage,
	}
	runtime.SetDecisions(rt.decisions)
	if err := s.rehydrateSessionDecisions(rt); err != nil {
		rt.closeResources()
		return nil, err
	}
	s.enableSessionMailboxWake(rt)
	return rt, nil
}

func (s *server) installSessionRuntime(rt *sessionRuntime) {
	s.mu.Lock()
	old := s.sessions[rt.id]
	s.sessions[rt.id] = rt
	s.mu.Unlock()
	if old != nil {
		_ = s.shutdownSessionRuntime(old)
	}
	s.enableSessionMailboxWake(rt)
}

func (s *server) availableCommands() []availableCommand {
	if s == nil {
		return nil
	}
	return s.availableCommandsFor(s.skillsMgr)
}

func (s *server) availableCommandsFor(manager *skills.Manager) []availableCommand {
	if manager == nil {
		return nil
	}
	commands := make([]availableCommand, 0, len(acpBuiltinCommands)+len(manager.List()))
	for _, builtin := range acpBuiltinCommands {
		commands = append(commands, availableCommand{
			Name:        builtin.name,
			Description: builtin.description,
			Meta:        map[string]any{mothxExtensionNamespace: map[string]any{"kind": "command"}},
		})
	}
	for _, skill := range manager.List() {
		if skill == nil || strings.TrimSpace(skill.Name) == "" {
			continue
		}
		commands = append(commands, availableCommand{
			Name:        "/" + skill.Name,
			Description: skill.Description,
			Meta:        map[string]any{mothxExtensionNamespace: map[string]any{"kind": "skill"}},
		})
	}
	return commands
}

func (s *server) notifyAvailableCommands(sessionID string) error {
	return s.notifyAvailableCommandsFor(sessionID, s.skillsMgr)
}

func (s *server) notifyAvailableCommandsFor(sessionID string, manager *skills.Manager) error {
	if rt := s.sessionRuntime(sessionID); rt != nil {
		s.notifyPlanVersion(rt)
	}
	commands := s.availableCommandsFor(manager)
	if len(commands) == 0 {
		return nil
	}
	return s.notify(sessionID, sessionUpdate{SessionUpdate: "available_commands_update", AvailableCommands: commands})
}

func (s *server) notifyPlanVersion(rt *sessionRuntime) {
	if version := agentruntime.LatestPlanVersion(rt.mgr, rt.execution); version != "" {
		_ = s.notifyExtension("_mothx/session_event", map[string]any{
			"sessionId": rt.id, "event": "planning_actions", "planVersion": version,
		})
	}
}

// activateSkillPrompt recognizes the same explicit skill directives exposed by
// TUI and Serve. Desktop inserts /<skill> from available_commands_update, and
// ACP clients may use /skill <name> or /skill:<name>. The shared Runtime owns
// the reload and prompt context; ACP only recognizes its wire command.
func (s *server) activateSkillPrompt(rt *sessionRuntime, text string) (bool, error) {
	if rt == nil || rt.runtime == nil {
		return false, nil
	}
	parts := strings.Fields(strings.TrimSpace(text))
	if len(parts) == 0 {
		return false, nil
	}
	name := ""
	switch {
	case len(parts) == 1 && strings.HasPrefix(parts[0], "/skill:"):
		name = strings.TrimPrefix(parts[0], "/skill:")
	case len(parts) == 2 && parts[0] == "/skill":
		name = parts[1]
	case len(parts) == 1 && strings.HasPrefix(parts[0], "/"):
		name = strings.TrimPrefix(parts[0], "/")
	default:
		return false, nil
	}
	name = strings.TrimSpace(name)
	if name == "" || rt.runtime.SkillsMgr == nil || rt.runtime.SkillsMgr.Get(name) == nil {
		return false, nil
	}
	names := append(rt.runtime.ActiveSkillsSnapshot(), name)
	if err := rt.runtime.SetActiveSkills(names); err != nil {
		return true, err
	}
	return true, nil
}

// handlePrompt runs a prompt with a background admission context. Direct callers
// (tests, embedded use) get the same behavior as the read loop; the read loop
// uses handlePromptContext with a per-request cancellable context.
func (s *server) handlePrompt(req rpcRequest) {
	s.handlePromptContext(context.Background(), req)
}

func (s *server) handlePromptContext(admissionCtx context.Context, req rpcRequest) {
	var in promptRequest
	if err := json.Unmarshal(req.Params, &in); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	rt := s.sessionForPrompt(in.SessionID)
	if rt == nil {
		s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		return
	}
	if rt.runtime == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "session runtime is unavailable"})
		return
	}
	if s.providerUnavailable() && s.sessionBoundProvider(in.SessionID) == nil {
		s.writeResponse(req.ID, nil, s.providerGateError())
		return
	}
	if _, err := agentruntime.ValidateWorkDir(rt.runtime.WorkDir); err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
		return
	}
	workspaceCwd, workspaceAdditional, err := s.resolveWorkspace(in.Meta, rt.runtime.WorkDir)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: err.Error()})
		return
	}
	if parentID := strings.TrimSpace(in.Meta.parentSessionID()); parentID != "" {
		persistedParent := ""
		if rt.mgr != nil && rt.mgr.GetHeader() != nil {
			persistedParent = rt.mgr.GetHeader().ParentSession
		}
		if persistedParent != parentID {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "prompt parentSessionId does not match the session lineage"})
			return
		}
	}
	// promptAnswered tracks whether the client already received its
	// session/prompt response. v2 acknowledges insertion and reports completion
	// through state_update; v1 keeps its historical turn-end response.
	promptAnswered := false
	respondPrompt := func(result any, rpcErr *mcp.RPCError) {
		if promptAnswered {
			return
		}
		promptAnswered = true
		s.writeResponse(req.ID, result, rpcErr)
	}
	// respondPromptCancelled answers a prompt that never inserted its user
	// message: v2 uses the JSON-RPC request-cancelled error, v1 keeps its
	// historical cancelled stop reason.
	respondPromptCancelled := func() {
		if s.isV2() {
			respondPrompt(nil, &mcp.RPCError{Code: -32800, Message: "Request cancelled"})
			return
		}
		respondPrompt(promptResult{StopReason: "cancelled"}, nil)
	}
	promptKey := mcp.RawIDKey(req.ID)
	// ACP SDK request IDs restart at 0 for every connection (initialize,
	// new_session, set_config_option, prompt), so a bare request ID would
	// collide with runs persisted by earlier processes. Keep the request ID
	// for readability but append a random suffix for durable uniqueness.
	runID := "acp_" + promptKey + "_" + session.GenerateID()
	inputEventID := runID
	submissionKey := ""
	if s.isV2() {
		submissionKey = strings.TrimSpace(in.IdempotencyKey)
		if len(submissionKey) > 255 {
			respondPrompt(nil, &mcp.RPCError{Code: -32602, Message: "invalid idempotencyKey"})
			return
		}
	}
	submissionKeyHash := agentruntime.IdempotencyKeyFingerprint(submissionKey)
	if submissionKeyHash != "" {
		encoded, err := json.Marshal(in.Prompt)
		if err != nil {
			respondPrompt(nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
			return
		}
		inputEventID = fmt.Sprintf("acp:%s:%x", submissionKeyHash, sha256.Sum256(encoded))
	}
	// knowledgeBaseRefs is an additive ACP input capability.  Its contents are
	// resolved by the shared Runtime, so an ACP client does not need to claim a
	// particular UI surface (and a caller-controlled metadata value must not be
	// treated as an authorization boundary).
	promptText, promptIngresses, err := promptToIngresses(in.Prompt, workspaceCwd, workspaceAdditional, inputEventID)
	if err != nil {
		respondPrompt(nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
		return
	}
	userText := strings.TrimSpace(promptText)
	if userText == "" && len(promptIngresses) == 0 {
		respondPrompt(nil, &mcp.RPCError{Code: -32602, Message: "empty prompt"})
		return
	}
	if len(promptIngresses) == 0 {
		if command := s.handleLocalCommand(rt, userText); command.handled {
			s.respondLocalCommand(rt, userText, command, respondPrompt)
			return
		}
		activated, activateErr := s.activateSkillPrompt(rt, userText)
		if activateErr != nil {
			respondPrompt(nil, acpFailureRPCError(activateErr, nil, agentruntime.PhaseAdmission))
			return
		}
		if activated {
			if s.isV2() {
				// A locally handled command is still an accepted prompt: it
				// inserts a live-only user message and uses the same foreground
				// lifecycle as model work.
				messageID := "acp_skill_" + session.GenerateID()
				_ = s.notify(rt.id, sessionUpdate{SessionUpdate: "user_message_chunk", MessageID: messageID, Content: &contentBlock{Type: "text", Text: userText}})
				respondPrompt(v2PromptAcceptedResult(messageID), nil)
				_ = s.notifyV2StateUpdate(rt.id, "running", "", nil)
				_ = s.notifyV2StateUpdate(rt.id, "idle", "end_turn", nil)
				return
			}
			respondPrompt(promptResult{StopReason: "end_turn"}, nil)
			return
		}
	}
	editorContextText := formatEditorContext(in.Meta.editorContext())
	sessionProvider, sessionProviderName, sessionModel, sessionMode, sessionThinking := rt.runtime.ConfigSnapshot()
	if sessionProvider == nil || sessionModel == nil {
		respondPrompt(nil, &mcp.RPCError{Code: -32000, Message: "session model is unavailable"})
		return
	}
	resolution, effectiveMode, err := rt.runtime.ResolvePolicy(sessionMode, "", s.mode)
	if err != nil {
		respondPrompt(nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
		return
	}
	runSource := string(resolution.Source)
	if runSource == "" {
		runSource = string(agentruntime.SourceACP)
	}
	if fields := strings.Fields(strings.TrimSpace(userText)); len(fields) > 0 && fields[0] == systeminit.Command {
		if !agentruntime.CanInitializeProject(effectiveMode) {
			respondPrompt(nil, &mcp.RPCError{Code: -32602, Message: "select a writable mode before running /systeminit"})
			return
		}
		extra := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(userText), systeminit.Command))
		userText = systeminit.Prompt(effectiveMode == agentruntime.ModeAgent, extra)
	}
	runtimeRelease, admissionErr := s.acquirePromptAdmission(admissionCtx, rt)
	if admissionErr != nil {
		// A cancelled request context is a client cancellation, not an admission
		// failure: answer with the ACP cancelled stop reason the Run goroutine
		// would have produced, and leave no durable state behind.
		if errors.Is(admissionErr, context.Canceled) || errors.Is(admissionErr, context.DeadlineExceeded) {
			respondPromptCancelled()
			return
		}
		respondPrompt(nil, acpFailureRPCError(admissionErr, nil, agentruntime.PhaseAdmission))
		return
	}
	admissionTransferred := false
	defer func() {
		if !admissionTransferred {
			runtimeRelease()
		}
	}()
	// Admission is the only blocking step; a cancel that arrived after it but
	// before the Run is registered must still abort here instead of starting a
	// Run the client already cancelled.
	if admissionCtx.Err() != nil {
		respondPromptCancelled()
		return
	}
	if rt.execution == nil {
		rt.execution = &agentruntime.ExecutionRuntime{}
		rt.execution.SetRunStore(agentruntime.RunStore{SessionDir: s.currentSettings().GetSessionDir()})
		rt.execution.SetEventSink(agentruntime.SessionRunEventSink{SessionDir: s.currentSettings().GetSessionDir()})
	}
	// A settings save may have skipped this session because its previous prompt
	// was still running. Re-project the latest snapshot before this run snapshots
	// capabilities, so provider/token/backend edits apply to the next turn.
	settingsSnapshot := s.currentSettings()
	if settingsSnapshot != nil {
		rt.runtime.RefreshResourceSettings(settingsSnapshot)
		if err := rt.runtime.ConfigureCapabilities(s.effectiveSandboxEnabled(settingsSnapshot), s.browser, settingsSnapshot.IsWebSearchEnabled(), s.sessionSubAgentEnabled(rt.runtime)); err != nil {
			log.Printf("[acp] refresh session capabilities before prompt: %v", err)
		}
	}
	startedAt := time.Now()
	sandboxEnabled, browserEnabled, webSearchEnabled := rt.runtime.CapabilitySnapshot()
	sessionSubAgent := s.sessionSubAgentEnabled(rt.runtime)
	workDir := rt.runtime.WorkDir
	if workDir == "" {
		workDir = workspaceCwd
	}
	if workDir == "" {
		workDir = s.cwd
	}
	runSettings := rt.runtime.SettingsSnapshot()
	if runSettings != nil {
		runSettings.WebSearch.Enabled = config.BoolPtr(webSearchEnabled)
	}
	runInput, inputErr := rt.runtime.AcceptInput(admissionCtx, runID, userText, promptIngresses)
	if inputErr != nil {
		respondPrompt(nil, acpFailureRPCError(inputErr, nil, agentruntime.PhaseAdmission))
		return
	}
	resolvedSnapshot, snapshotResolveErr := rt.runtime.ResolvePolicySnapshot(agentruntime.PolicySnapshotOptions{
		SessionMode: effectiveMode, DefaultMode: s.mode, WorkDir: workDir, Settings: runSettings,
		Registry:   rt.runtime.Registry,
		Submission: &agentruntime.PolicySubmission{RunID: runID, Text: userText, Input: runInput, Model: sessionModel, Runtime: rt.runtime, Execution: rt.execution, Allow: s.allow, MultiAgent: sessionSubAgent, Workflows: s.workflows},
	})
	if snapshotResolveErr != nil {
		rt.runtime.DiscardInput(context.Background(), runInput)
		respondPrompt(nil, acpFailureRPCError(snapshotResolveErr, nil, agentruntime.PhaseAdmission))
		return
	}
	policySnapshotMap := resolvedSnapshot.IntentFields()
	policySnapshotMap["surface"] = in.Meta.surface()
	policySnapshotMap["capabilities"] = map[string]any{"multiAgent": sessionSubAgent, "workflows": s.workflows, "browser": browserEnabled, "webSearch": webSearchEnabled}
	policySnapshot, snapshotErr := json.Marshal(policySnapshotMap)
	if snapshotErr != nil {
		rt.runtime.DiscardInput(context.Background(), runInput)
		respondPrompt(nil, acpFailureRPCError(snapshotErr, nil, agentruntime.PhaseAdmission))
		return
	}
	if len(in.KnowledgeBaseRefs) > 0 {
		enrichedInput, knowledgeErr := rt.runtime.WithKnowledgeContext(context.Background(), runInput, in.KnowledgeBaseRefs)
		if knowledgeErr != nil {
			rt.runtime.DiscardInput(context.Background(), runInput)
			respondPrompt(nil, manageKnowledgeBaseRPCError(knowledgeErr))
			return
		}
		runInput = enrichedInput
	}
	promptMessage, messageErr := rt.runtime.BuildUserMessage(admissionCtx, runInput.WithRunPolicy(sessionModel, &resolvedSnapshot))
	if messageErr != nil {
		rt.runtime.DiscardInput(context.Background(), runInput)
		respondPrompt(nil, acpFailureRPCError(messageErr, nil, agentruntime.PhaseAdmission))
		return
	}
	requestSnapshot, snapshotErr := acpPromptRequestSnapshot(context.Background(), rt.runtime, userText, runInput)
	if snapshotErr != nil {
		rt.runtime.DiscardInput(context.Background(), runInput)
		respondPrompt(nil, acpFailureRPCError(snapshotErr, nil, agentruntime.PhaseAdmission))
		return
	}
	requestFingerprint := fmt.Sprintf("prompt:%x", sha256.Sum256(requestSnapshot))
	if submissionKey != "" {
		existing, idemErr := agentruntime.FindIdempotentRun(context.Background(), s.currentSettings().GetSessionDir(), rt.id, submissionKey, requestFingerprint, acpIdempotencyScope)
		if idemErr != nil {
			rt.runtime.DiscardInput(context.Background(), runInput)
			if errors.Is(idemErr, agentruntime.ErrIdempotencyKeyConflict) {
				respondPrompt(nil, &mcp.RPCError{Code: -32602, Message: "idempotencyKey was already used for a different prompt"})
			} else {
				respondPrompt(nil, acpFailureRPCError(idemErr, nil, agentruntime.PhaseAdmission))
			}
			return
		}
		if existing != nil {
			respondPrompt(v2PromptAcceptedResult(session.RunUserEntryID(existing.ID)), nil)
			return
		}
	}
	intent := agentruntime.ExecutionIntent{ID: "intent_" + session.GenerateID(), SessionID: rt.id, Source: runSource, Model: sessionModel.ID, Mode: effectiveMode, WorkDir: workDir, RequestFingerprint: requestFingerprint, Request: requestSnapshot, Policy: policySnapshot, CreatedAt: startedAt}
	startData, _ := json.Marshal(map[string]any{"intentId": intent.ID, "attempt": 1})
	ctx, err := rt.execution.BeginIntentDurable(context.Background(), intent, agentruntime.DurableRun{
		ID: runID, SessionID: rt.id, IntentID: intent.ID, Attempt: 1, WorkDir: workDir, Source: runSource, Model: sessionModel.ID, Mode: effectiveMode,
		InputResourceIDs: runInput.ResourceIDs(),
		UserEntryID:      session.RunUserEntryID(runID), UserMessage: &promptMessage,
		SubmissionKeyHash: submissionKeyHash, SubmissionScope: acpIdempotencyScope, SubmissionFingerprint: requestFingerprint,
		Status: "running", StartedAt: startedAt, ConversationTurnID: "turn-" + intent.ID, ConversationTurn: true,
	}, agentruntime.RunEvent{SessionID: rt.id, RunID: runID, EventType: "started", Source: runSource, Status: "running", Model: sessionModel.ID, Mode: effectiveMode, Timestamp: startedAt, Data: startData})
	if err != nil {
		rt.runtime.DiscardInput(context.Background(), runInput)
		if active, activeErr := agentruntime.GetActiveDurableRun(context.Background(), s.currentSettings().GetSessionDir(), rt.id); activeErr == nil && active != nil {
			err = errACPActiveSessionRun
		}
		respondPrompt(nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
		return
	}
	// Project the durable begin as the additive run_status event; it
	// complements the terminal event and the prompt response.
	s.notifyRunStatus(rt.id, runID, "running")
	promptMessageID := "acp_" + rt.id + "_" + promptKey + "_user"
	if s.isV2() {
		promptMessageID = session.RunUserEntryID(runID)
		respondPrompt(v2PromptAcceptedResult(promptMessageID), nil)
		_ = s.notifyV2StateUpdate(rt.id, "running", "", nil)
	}
	cancel := func() { rt.execution.Cancel() }
	finishEarly := func(state agentruntime.RunState, message string) {
		cancel()
		_ = rt.execution.FinishDurableWithRetry(context.Background(), runID, state, message, agentruntime.RunEvent{
			SessionID: rt.id, RunID: runID, EventType: "finished", Source: runSource,
			Status: string(state), Model: sessionModel.ID, Mode: effectiveMode, Timestamp: time.Now(),
		})
		s.notifyRunStatus(rt.id, runID, acpRunStatus(string(state)))
		if s.isV2() {
			stopReason := "error"
			var errorPayload map[string]any
			switch state {
			case agentruntime.RunStateCancelled:
				stopReason = "cancelled"
			case agentruntime.RunStateCompleted:
				stopReason = "end_turn"
			default:
				errorPayload = map[string]any{"code": -32000, "message": message}
				if strings.TrimSpace(message) == "" {
					errorPayload["message"] = "run failed"
				}
			}
			_ = s.notifyV2StateUpdate(rt.id, "idle", stopReason, errorPayload)
		}
	}
	// A cancel that arrived while the Run was being admitted/persisted still
	// aborts: terminalize the freshly begun Run as cancelled and answer.
	if admissionCtx.Err() != nil {
		finishEarly(agentruntime.RunStateCancelled, "")
		respondPromptCancelled()
		return
	}
	// Publication is a Runtime capability, not an ACP-local output convention.
	// It must be installed before BuildAgent freezes the tool registry.
	artifacts, err := rt.runtime.BeginArtifactCollection(runID)
	if err != nil {
		finishEarly(agentruntime.RunStateFailed, err.Error())
		respondPrompt(nil, acpFailureRPCError(err, nil, agentruntime.PhaseAdmission))
		return
	}
	if admissionCtx.Err() != nil {
		artifacts.Close()
		finishEarly(agentruntime.RunStateCancelled, "")
		respondPromptCancelled()
		return
	}
	// Project generated artifacts to the client as canonical session/update
	// notifications. The observer only renders Runtime-owned attachment
	// records after durable persistence; content retrieval stays with the
	// mothx/attachment/fetch extension method.
	artifacts.SetObserver(func(record agentruntime.SessionAttachment) {
		_ = s.notify(rt.id, artifactSessionUpdate(record.ID, record.Filename, string(record.Kind), record.MediaType, record.Bytes, runID))
	})
	rt.cancelMu.Lock()
	rt.cancel = cancel
	rt.promptID = promptKey
	rt.runID = runID
	rt.streamSegment = 0
	rt.messageID = acpStreamMessageID(rt.id, promptKey, "message", rt.streamSegment)
	rt.thoughtMessageID = acpStreamMessageID(rt.id, promptKey, "thought", rt.streamSegment)
	rt.userMessageID = promptMessageID
	rt.activeModel = sessionModel
	rt.activeMode = effectiveMode
	rt.activeThinking = sessionThinking
	rt.terminalNotified = false
	rt.cancelMu.Unlock()
	// A cancel that arrived after the artifact-collection checkpoint but before
	// rt.cancel was installed only reached the admission context; the run
	// context is independent of admissionCtx, so re-check here (now that the Run
	// is registered) to avoid starting a Run the client already cancelled.
	if admissionCtx.Err() != nil {
		rt.cancelMu.Lock()
		rt.cancel = nil
		rt.promptID = ""
		rt.runID = ""
		rt.activeModel = nil
		rt.activeMode = ""
		rt.activeThinking = ""
		rt.cancelMu.Unlock()
		finishEarly(agentruntime.RunStateCancelled, "")
		respondPromptCancelled()
		return
	}
	// Echo the accepted user content using the same message grouping contract
	// used by streamed agent chunks.
	s.notify(rt.id, sessionUpdate{SessionUpdate: "user_message_chunk", MessageID: rt.userMessageID, Content: &contentBlock{Type: "text", Text: userText}})

	extraContext := rt.runtime.ExtraContext
	if editorContextText != "" {
		if strings.TrimSpace(extraContext) != "" {
			extraContext += "\n\n"
		}
		extraContext += editorContextText
	}
	a, err := rt.runtime.BuildAgent(agentruntime.AgentBuildOptions{
		ValidateExternalPath: s.validateExternalPath,
		Provider:             sessionProvider, ProviderName: sessionProviderName, Model: sessionModel,
		AdmittedPolicy: &resolvedSnapshot, Mode: effectiveMode, ThinkingLevel: sessionThinking,
		ExtraContext:   extraContext,
		SandboxEnabled: &sandboxEnabled,
		MultiAgent:     sessionSubAgent, Workflows: s.workflows,
		GetSteeringMessages: esmSteeringMessages(runSettings, rt.id),
		ConversationTurnID:  "turn-" + intent.ID, IntentID: intent.ID, RunID: runID,
		ConversationTurn: true, RuntimeOwnsTurnEnd: true,
		ApprovalForAgent: func(callCtx context.Context, owner *agent.Agent, toolCallID, toolName string, args map[string]any) bool {
			if err := rt.execution.WaitForApproval(runID); err != nil {
				return false
			}
			defer func() { _ = rt.execution.Resume(runID) }()
			return s.requestAgentPermission(callCtx, rt.id, toolCallID, toolName, args, owner)
		},
	})
	if err != nil {
		rt.cancelMu.Lock()
		rt.cancel = nil
		rt.promptID = ""
		rt.runID = ""
		rt.activeModel = nil
		rt.activeMode = ""
		rt.activeThinking = ""
		rt.cancelMu.Unlock()
		info, observeErr := rt.execution.RecordFailure(err, agentruntime.ErrorClassificationOptions{Phase: agentruntime.PhaseAdmission})
		if observeErr != nil {
			log.Printf("[acp] record agent build failure for %s: %v", runID, observeErr)
		}
		log.Printf("[acp] build agent for %s failed: %v", runID, err)
		finishEarly(agentruntime.RunStateFailed, agentruntime.DisplayErrorMessage(info))
		respondPrompt(nil, acpFailureRPCError(err, &info, agentruntime.PhaseAdmission))
		return
	}
	// Seed the freshly built Agent with the persisted session history so a
	// follow-up prompt in the same session still carries prior turns. This
	// mirrors the serve/channels/CLI adapters: BuildAgent returns an Agent with
	// an empty in-memory transcript, and the durable begin above already
	// persisted this turn's user entry, so Reload + replay includes it and
	// RunWithUserMessage's runtime-owned-user-entry guard avoids a double
	// append. Without this the Agent only ever sees the current message and the
	// session appears to forget everything said before it.
	if rt.mgr != nil {
		if reloadErr := rt.mgr.Reload(); reloadErr != nil {
			log.Printf("[acp] reload session history for %s: %v", runID, reloadErr)
		} else {
			// A tail-opened Manager deferred attach-time convergence and indexing
			// until it held canonical replay state. Complete them now that the
			// first prompt has forced the full reload.
			_ = rt.mgr.MigrateToEventStore(context.Background())
			if seededCost, seededUsage := persistedSessionUsage(rt.mgr, runtimeModel(rt.runtime)); seededCost > 0 || seededUsage != (cacheUsage{}) {
				rt.cost, rt.usageCache = seededCost, seededUsage
			}
			if replayState := rt.mgr.GetReplayState(); len(replayState.Messages) > 0 {
				a.LoadHistoryState(replayState.Messages, replayState.EntryIDs)
			}
		}
	}
	rt.execution.SetAgent(a)
	agentMgr := rt.getAgentMgr()
	if agentMgr == nil {
		agentMgr = s.agentMgr
	}
	// The lead must be registered whenever the session exposes a manager-backed
	// delegation tool. An unregistered lead makes every sub-agent spawn fail
	// with "parent agent <id> not found".
	if agentruntime.ManagerBackedToolsEnabled(rt.runtime, sessionSubAgent, s.workflows) && agentMgr != nil {
		agentMgr.Register(agent.NewAgentAdapter(a))
	}
	rt.agent = agent.NewAgentAdapter(a)
	// The runtime lock is held for the full lifetime of the admitted Run so
	// another adapter cannot race its terminal persistence with a new Run.
	admissionTransferred = true
	go func() {
		defer runtimeRelease()
		defer artifacts.Close()
		stopReason := "end_turn"
		var runErr error
		var terminalInfo *agentruntime.ErrorInfo
		defer func() {
			if agentMgr != nil && rt.agent != nil {
				agentMgr.Finish(rt.agent.ID(), runErr)
			}
			rt.cancelMu.Lock()
			closed := rt.closed
			if rt.promptID == promptKey {
				rt.cancel = nil
				rt.promptID = ""
				rt.runID = ""
				rt.messageID = ""
				rt.thoughtMessageID = ""
				rt.userMessageID = ""
				rt.activeModel = nil
				rt.activeMode = ""
				rt.activeThinking = ""
			}
			rt.cancelMu.Unlock()
			if closed {
				rt.closeResources()
			}
			cancel()
			state := agentruntime.RunStateCompleted
			switch {
			case errors.Is(runErr, context.DeadlineExceeded):
				state = agentruntime.RunStateTimedOut
			case stopReason == "cancelled" || errors.Is(runErr, context.Canceled):
				state = agentruntime.RunStateCancelled
			case runErr != nil:
				state = agentruntime.RunStateFailed
			}
			message := ""
			var data json.RawMessage
			if runErr != nil {
				info := acpFailureInfo(runErr, terminalInfo, agentruntime.PhaseModel)
				message = agentruntime.DisplayErrorMessage(info)
				data, _ = json.Marshal(map[string]any{"error": message, "errorInfo": info})
			}
			_ = rt.execution.FinishDurableWithRetry(context.Background(), runID, state, message, agentruntime.RunEvent{SessionID: rt.id, RunID: runID, EventType: "finished", Source: runSource, Status: string(state), Model: sessionModel.ID, Mode: effectiveMode, Timestamp: time.Now(), Data: data})
			s.notifyRunStatus(rt.id, runID, acpRunStatus(string(state)))
			if state == agentruntime.RunStateCompleted {
				s.notifyPlanVersion(rt)
			}
			if s.isV2() {
				if runErr != nil {
					info := acpFailureInfo(runErr, terminalInfo, agentruntime.PhaseModel)
					_ = s.notifyV2StateUpdate(rt.id, "idle", "error", v2ErrorPayload(info))
				} else {
					_ = s.notifyV2StateUpdate(rt.id, "idle", v2IdleStopReason(stopReason), nil)
				}
			}
		}()
		// Consume the canonical internal event stream for Runtime observation,
		// then project each event to ACP's public wire format below.
		events := a.RunWithUserMessage(ctx, promptMessage)
		terminalSeen := false
		legacyTerminalSeen := false
		for coreEvent := range events {
			// Child-agent terminal events are projected to ACP as sub-agent
			// activity and must not mutate the parent Run's terminal facts.
			if coreEvent.AgentID == "" || (coreEvent.Type != agent.EventRunFinished && coreEvent.Type != agent.EventError) {
				observation, observeErr := rt.execution.ObserveAgentEvent(coreEvent)
				if observeErr != nil {
					log.Printf("[acp] observe agent event for %s: %v", runID, observeErr)
				} else if observation.Error != nil {
					info := *observation.Error
					terminalInfo = &info
				}
			}
			ev := agent.EventToPublic(coreEvent)
			s.handleAgentEvent(rt.id, ev)
			// A child-agent timeout is isolated to the child and must not
			// turn the ACP request into a failed parent run.
			if ev.AgentID != "" {
				continue
			}
			switch ev.Type {
			case agentpkg.EventQuestionRequest:
				go s.handleQuestion(ctx, rt, runID, ev)
			case agentpkg.EventRunFinished:
				terminalSeen = true
				switch ev.Status {
				case agentpkg.TaskFailed:
					if ev.Error != nil {
						runErr = ev.Error
					} else {
						runErr = errors.New("run failed")
					}
					stopReason = normalizeStopReason(ev.StopReason)
				case agentpkg.TaskCanceled:
					stopReason = "cancelled"
				case agentpkg.TaskIncomplete:
					stopReason = "max_tokens"
				default:
					stopReason = normalizeStopReason(ev.StopReason)
				}
			case agentpkg.EventDone:
				if !terminalSeen {
					legacyTerminalSeen = true
					stopReason = normalizeStopReason(ev.StopReason)
				}
			case agentpkg.EventError:
				if !terminalSeen {
					legacyTerminalSeen = true
					if ev.Error != nil {
						runErr = ev.Error
					} else {
						runErr = errors.New("agent error event without error detail")
					}
					stopReason = normalizeStopReason(ev.StopReason)
				}
			}
		}
		if !terminalSeen && !legacyTerminalSeen && runErr == nil {
			// Event stream closed without any terminal event — protocol failure,
			// never a successful completion.
			runErr = errors.New("event stream closed without terminal result")
			info, observeErr := rt.execution.RecordFailure(runErr, agentruntime.ErrorClassificationOptions{
				Code: "event_stream_interrupted", Type: "transport_error", Phase: agentruntime.PhaseTransport,
				MessageKey: "run.error.streamInterrupted", Message: "The run stopped before it could finish.",
			})
			if observeErr != nil {
				log.Printf("[acp] record interrupted stream for %s: %v", runID, observeErr)
			}
			terminalInfo = &info
		}
		if runErr != nil && stopReason != "cancelled" {
			log.Printf("[acp] agent prompt %s failed: %v", runID, runErr)
			respondPrompt(nil, acpFailureRPCError(runErr, terminalInfo, agentruntime.PhaseModel))
			return
		}
		respondPrompt(promptResult{StopReason: stopReason}, nil)
	}()
}

func (s *server) handleCancel(req rpcRequest) {
	var in cancelRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		if len(req.ID) > 0 {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId is required"})
		}
		return
	}
	// Cancel an admission context before looking up the installed runtime. A
	// prompt can be queued behind session/load, in which case its session ID is
	// known and its admission context is tracked, but the loader has not yet
	// installed rt in s.sessions. Returning "unknown session" first would let
	// that already-cancelled prompt start as soon as the load completes.
	sessionID := strings.TrimSpace(in.SessionID)
	s.cancelPendingDecisions(sessionID)
	cancelledInflight := s.cancelPromptInflightForSession(sessionID)
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		if cancelledInflight {
			if len(req.ID) > 0 {
				s.writeResponse(req.ID, map[string]any{}, nil)
			}
			return
		}
		if len(req.ID) > 0 {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "unknown session"})
		}
		return
	}
	// Snapshot both identities under the same lock that installs them. Reading
	// rt.runID directly would race with the prompt handler and could target a
	// stale Run.
	rt.cancelMu.Lock()
	runID := rt.runID
	cancel := rt.cancel
	rt.cancelMu.Unlock()
	if !s.cancelSessionRun(rt, runID) && cancel != nil {
		// A prompt still in admission has no durable Run; cancellation remains
		// adapter-owned for that window.
		cancel()
	}
	if len(req.ID) > 0 {
		s.writeResponse(req.ID, map[string]any{}, nil)
	}
}

// acpSessionStopTimeout bounds the shared stop projection on the JSON-RPC read
// loop. The Runtime still owns every ownership decision; this limit only keeps
// an unreachable session database from stalling all ACP requests.
const acpSessionStopTimeout = 2 * time.Second

// cancelSessionRun projects the shared Runtime stop matrix for ACP. ACP owns
// process-local runs only, so this normally resolves to the local branch or the
// adapter-owned admission window (no durable Run yet). It returns true when the
// caller must not apply its legacy local cancel again.
func (s *server) cancelSessionRun(rt *sessionRuntime, expectedRunID string) bool {
	if rt == nil || rt.execution == nil || expectedRunID == "" {
		return false
	}
	settings := s.currentSettings()
	if settings == nil || rt.id == "" {
		return rt.execution.Cancel()
	}
	// localCancel is the adapter-owned primitive for the admission window and
	// any state where the shared matrix cannot reach the in-memory execution.
	localCancel := func() bool {
		rt.cancelMu.Lock()
		wakeCancel := rt.mailboxWakeCancel
		rt.cancelMu.Unlock()
		if wakeCancel != nil {
			wakeCancel()
		}
		if rt.execution != nil && rt.execution.Cancel() {
			return true
		}
		rt.cancelMu.Lock()
		cancel := rt.cancel
		rt.cancelMu.Unlock()
		if cancel == nil {
			return false
		}
		cancel()
		return true
	}
	// session/cancel and $/cancel_request run on the JSON-RPC read loop, so the
	// shared stop decision must stay bounded even when the session database or
	// orphan recovery is slow. Local cancellation below remains immediate.
	ctx, cancel := context.WithTimeout(context.Background(), acpSessionStopTimeout)
	defer cancel()
	result, err := agentruntime.RequestSessionStop(ctx, settings.GetSessionDir(), rt.id, agentruntime.SessionStopOptions{
		ExpectedRunID:     expectedRunID,
		LegacyLocalCancel: localCancel,
	})
	if err != nil {
		return localCancel()
	}
	switch result.Code {
	case agentruntime.SessionStopAccepted:
		return true
	case agentruntime.SessionStopRemoteAccepted, agentruntime.SessionStopRecoveryStarted,
		agentruntime.SessionStopNoActiveRun:
		// The durable side is converged (or has no active Run), but ACP still
		// owns the in-memory Agent/loop and must abort it here.
		localCancel()
		return true
	default:
		// Preserve the adapter's historical local cancel for states the matrix
		// cannot resolve (target changed, external owner, no durable row).
		return localCancel()
	}
}

func (s *server) handleCancelRequest(req rpcRequest) {
	var in cancelRequestNotification
	if err := json.Unmarshal(req.Params, &in); err != nil || len(in.RequestID) == 0 {
		return
	}
	key := mcp.RawIDKey(in.RequestID)
	s.mu.Lock()
	pending := s.pending[key]
	if pending != nil {
		delete(s.pending, key)
	}
	var target *sessionRuntime
	var targetRunID string
	var cancel context.CancelFunc
	for _, rt := range s.sessions {
		rt.cancelMu.Lock()
		if rt.promptID == key {
			target = rt
			targetRunID = rt.runID
			cancel = rt.cancel
		}
		rt.cancelMu.Unlock()
		if target != nil {
			break
		}
	}
	s.mu.Unlock()
	if pending != nil {
		pending <- json.RawMessage(`{"outcome":{"outcome":"cancelled"}}`)
	}
	if !s.cancelSessionRun(target, targetRunID) && cancel != nil {
		cancel()
	}
	// A prompt still in admission has no rt.promptID/rt.cancel yet; abort it
	// through its request context.
	s.cancelPromptInflight(key)
}

func (s *server) handleCloseSession(req rpcRequest) {
	var in closeSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}

	if s.currentSettings() != nil {
		mgr, err := session.OpenByIDExact(s.currentSettings().GetSessionDir(), in.SessionID)
		if err == nil && mgr.GetHeader() != nil {
			if _, _, workspaceErr := s.resolveWorkspace(in.Meta, mgr.GetHeader().Cwd); workspaceErr != nil {
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: workspaceErr.Error()})
				return
			}
		}
	}
	targets, err := s.sessionCascadeIDs(in.SessionID)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	for _, target := range targets {
		if s.currentSettings() != nil {
			mgr, openErr := session.OpenByIDExact(s.currentSettings().GetSessionDir(), target)
			if openErr == nil && mgr.GetHeader() != nil {
				if _, _, workspaceErr := s.resolveWorkspace(in.Meta, mgr.GetHeader().Cwd); workspaceErr != nil {
					s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: workspaceErr.Error()})
					return
				}
			}
		}
		// The requested session already runs on its own lane; a descendant is
		// closed on its own lane so a concurrent prompt for that descendant —
		// which shares the lane — cannot interleave with its shutdown.
		s.cancelPendingDecisions(target)
		hadActiveRun := s.sessionRunID(target) != ""
		var closeErr error
		if target == in.SessionID {
			_, closeErr = s.closeSessionRuntime(target)
		} else {
			s.runSessionLaneJob(target, func() { _, closeErr = s.closeSessionRuntime(target) })
		}
		if closeErr == nil && hadActiveRun && s.isV2() {
			_ = s.notifyV2StateUpdate(target, "idle", "cancelled", nil)
		}
		if closeErr != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(closeErr, nil, agentruntime.PhasePersistence))
			return
		}
	}
	s.writeResponse(req.ID, map[string]any{}, nil)
}

func (s *server) closeSessionRuntime(sessionID string) (*sessionRuntime, error) {
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		return nil, nil
	}
	if err := s.shutdownSessionRuntime(rt); err != nil {
		return rt, err
	}
	s.mu.Lock()
	if s.sessions[sessionID] == rt {
		delete(s.sessions, sessionID)
	}
	s.mu.Unlock()
	return rt, nil
}

func (s *server) shutdownSessionRuntime(rt *sessionRuntime) error {
	if rt == nil {
		return nil
	}
	rt.cancelMu.Lock()
	rt.closed = true
	cancel := rt.cancel
	rt.cancelMu.Unlock()
	s.clearSessionDecisionsForRuntime(rt)
	s.clearSubagentProjections(rt.id)
	// An ESM continuation owns an execution lease and a role sub-agent for this
	// session; it must release both before the Runtime shuts down.
	s.stopSessionESM(rt.id)
	if rt.runtime != nil {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := rt.runtime.Shutdown(shutdownCtx)
		shutdownCancel()
		if err == nil {
			rt.closeResources()
		}
		return err
	}
	if rt.execution != nil && rt.execution.Cancel() {
		rt.closeResources()
		return nil
	}
	if cancel != nil {
		cancel()
	}
	rt.closeResources()
	return nil
}

// shutdownAllSessionRuntimes is the process-boundary cleanup path for stdin
// EOF and startup/runtime errors. Explicit session/close uses the same bounded
// shutdown function and removes the runtime only after cleanup succeeds.
func (s *server) shutdownAllSessionRuntimes() {
	if s == nil {
		return
	}
	// Stop accepting new session-scoped work and wait for in-flight lane jobs
	// (for example a session/load still connecting MCP servers) to finish before
	// tearing down the runtimes they may be installing.
	s.ops.shutdown()
	s.knowledgeMu.Lock()
	knowledgeService := s.knowledgeService
	s.knowledgeService = nil
	s.knowledgeMu.Unlock()
	if knowledgeService != nil {
		_ = knowledgeService.Close()
	}
	s.mu.Lock()
	runtimes := make([]*sessionRuntime, 0, len(s.sessions))
	for _, rt := range s.sessions {
		runtimes = append(runtimes, rt)
	}
	s.mu.Unlock()
	for _, rt := range runtimes {
		if err := s.shutdownSessionRuntime(rt); err != nil {
			provider.DebugLogf("ACP session %q shutdown: %v", rt.id, err)
		}
		s.mu.Lock()
		if s.sessions[rt.id] == rt {
			delete(s.sessions, rt.id)
		}
		s.mu.Unlock()
	}
}

// sessionCascadeIDs returns a parent followed by all persisted descendants.
// Fork lineage is stored in the shared session index, so adapters do not need
// to maintain a second in-memory child registry.
func (s *server) sessionCascadeIDs(root string) ([]string, error) {
	if s == nil || s.currentSettings() == nil {
		return []string{root}, nil
	}
	parents, err := session.ListSessionParents(s.currentSettings().GetSessionDir())
	if err != nil {
		return nil, err
	}
	children := make(map[string][]string)
	for _, link := range parents {
		if link.ParentSession != "" {
			children[link.ParentSession] = append(children[link.ParentSession], link.ID)
		}
	}
	result := make([]string, 0, 1)
	queue := []string{root}
	seen := map[string]struct{}{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
		queue = append(queue, children[id]...)
	}
	return result, nil
}

func (s *server) handleDeleteSession(req rpcRequest) {
	if !s.requireV2Capability(req, "session.delete") {
		return
	}
	var in deleteSessionRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	if s.currentSettings() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "ACP settings are unavailable"})
		return
	}
	mgr, err := session.OpenByIDExact(s.currentSettings().GetSessionDir(), in.SessionID)
	if err != nil {
		// Deletion is idempotent: an already removed session is the requested
		// end state, not a failure. "not registered in DB" is the session-layer
		// wording for an absent durable row (same reading as the Serve chat
		// handler), so a repeated delete must not surface as an error.
		if acpSessionAbsentError(err) {
			s.writeResponse(req.ID, map[string]any{}, nil)
			return
		}
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if _, _, err := s.resolveWorkspace(in.Meta, mgr.GetHeader().Cwd); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: err.Error()})
		return
	}
	targets, err := s.sessionCascadeIDs(in.SessionID)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	for _, id := range targets {
		s.mu.Lock()
		active := s.sessions[id]
		s.mu.Unlock()
		if active != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "cannot delete an active session"})
			return
		}
		childMgr, openErr := session.OpenByIDExact(s.currentSettings().GetSessionDir(), id)
		if openErr != nil {
			continue
		}
		if _, _, workspaceErr := s.resolveWorkspace(in.Meta, childMgr.GetHeader().Cwd); workspaceErr != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: workspaceErr.Error()})
			return
		}
	}
	leaseGroup, err := agentruntime.AcquireSessionMutationGroup(context.Background(), s.currentSettings().GetSessionDir(), targets, agentruntime.ExecutionAdmissionOptions{})
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "cannot delete an active session"})
		return
	}
	defer leaseGroup.Release()
	for i := len(targets) - 1; i >= 0; i-- {
		if err := agentruntime.DeleteSessionWithMutation(s.currentSettings().GetSessionDir(), targets[i], leaseGroup.Guard(targets[i])); err != nil && !strings.Contains(strings.ToLower(err.Error()), "not found") {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
	}
	s.writeResponse(req.ID, map[string]any{}, nil)
}

// acpSessionAbsentError reports whether an error only means "this session is
// no longer registered". It keeps the absent-session wording of the session
// layer in one place instead of repeating string matching per handler.
func acpSessionAbsentError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "not found") || strings.Contains(text, "not registered in db")
}

func (s *server) handleSetSessionTitle(req rpcRequest) {
	var in setTitleRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" || strings.TrimSpace(in.Title) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and title are required"})
		return
	}
	var mgr *session.Manager
	if rt := s.sessionRuntime(in.SessionID); rt != nil {
		mgr = rt.mgr
	}
	if mgr == nil {
		if s.currentSettings() == nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "ACP settings are unavailable"})
			return
		}
		var err error
		mgr, err = session.OpenByIDExact(s.currentSettings().GetSessionDir(), in.SessionID)
		if err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
	}
	if mgr.GetHeader() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "session header is unavailable"})
		return
	}
	if mgr.Partial() {
		// A direct metadata write needs canonical replay state and must not leave
		// the binding overrides from the tail open in place.
		if err := mgr.Reload(); err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		_ = mgr.MigrateToEventStore(context.Background())
	}
	if _, _, err := s.resolveWorkspace(in.Meta, mgr.GetHeader().Cwd); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: err.Error()})
		return
	}
	if err := s.withSessionMutationLease(in.SessionID, func() error {
		_, err := mgr.AppendSessionTitle(in.Title, "manual")
		return err
	}); err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	_ = s.notifySessionInfo(in.SessionID)
	s.writeResponse(req.ID, map[string]any{}, nil)
}

// handleSetSessionWorkDir moves an idle session to an already-authorized
// directory. Runtime state is never mutated in place: resources such as
// context files, skills, tools, sandbox, and MCP are bound to a workdir by
// SessionRuntime, so an open idle runtime is shut down and rebuilt on the
// next session/load.
func (s *server) handleSetSessionWorkDir(req rpcRequest) {
	var in setWorkDirRequest
	if err := json.Unmarshal(req.Params, &in); err != nil || strings.TrimSpace(in.SessionID) == "" || strings.TrimSpace(in.Cwd) == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and cwd are required"})
		return
	}
	if s.currentSettings() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "ACP settings are unavailable"})
		return
	}

	targetCwd, _, err := s.resolveWorkspace(in.Meta, in.Cwd)
	if err != nil || targetCwd == "" {
		if err == nil {
			err = fmt.Errorf("cwd is required")
		}
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	// Authorization only proves the target belongs to the negotiated workspace.
	// Validate it before the same-CWD shortcut or an idle Runtime teardown so an
	// unavailable target can never turn a usable session into a detached one.
	targetCwd, err = agentruntime.ValidateWorkDir(targetCwd)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	mgr, err := session.OpenByIDExact(s.currentSettings().GetSessionDir(), in.SessionID)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	header := mgr.GetHeader()
	if header == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "session header is unavailable"})
		return
	}
	// Listing the desktop task library is global, but mutations still require
	// the source and target project roots to be in the negotiated window.
	if _, _, err := s.resolveWorkspace(requestMeta{}, header.Cwd); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: err.Error()})
		return
	}
	if filepath.Clean(header.Cwd) == targetCwd {
		s.writeResponse(req.ID, setWorkDirResult{Cwd: targetCwd}, nil)
		return
	}
	if err := s.withSessionMutationLease(in.SessionID, func() error {
		activeRun, activeErr := agentruntime.GetActiveDurableRun(context.Background(), s.currentSettings().GetSessionDir(), in.SessionID)
		if activeErr != nil {
			return activeErr
		}
		if activeRun != nil {
			return errACPActiveSessionRun
		}
		if rt := s.sessionRuntime(in.SessionID); rt != nil {
			if _, active := rt.execution.Active(); active {
				return errACPActiveSessionRun
			}
		}
		// Revalidate while holding the mutation lease before persistence. This
		// preserves a loaded Runtime whenever the target disappeared after the
		// initial preflight.
		if err := mgr.SetWorkDir(targetCwd); err != nil {
			return err
		}
		if _, err := s.closeSessionRuntime(in.SessionID); err != nil {
			return err
		}
		return nil
	}); err != nil {
		if errors.Is(err, errACPActiveSessionRun) {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "cannot change the work directory while the session is running"})
			return
		}
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	_ = s.notifySessionInfo(in.SessionID)
	s.writeResponse(req.ID, setWorkDirResult{Cwd: targetCwd}, nil)
}

const sessionListPageSize = 50

// sessionListPageSizeFor clamps a client-requested page size to the server cap.
func sessionListPageSizeFor(limit int) int {
	if limit > 0 && limit < sessionListPageSize {
		return limit
	}
	return sessionListPageSize
}

func encodeSessionCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("acp-v1:%d", offset)))
}

func decodeSessionCursor(cursor string) (int, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), "acp-v1:") {
		return 0, fmt.Errorf("invalid session cursor")
	}
	offset, err := strconv.Atoi(strings.TrimPrefix(string(raw), "acp-v1:"))
	if err != nil || offset < 0 {
		return 0, fmt.Errorf("invalid session cursor")
	}
	return offset, nil
}

func (s *server) handleListSessions(req rpcRequest) {
	var in listSessionsRequest
	if len(req.Params) > 0 && json.Unmarshal(req.Params, &in) != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	cwd, additionalDirectories, err := s.resolveWorkspace(in.Meta, in.Cwd, in.AdditionalDirectories)
	if err != nil || cwd == "" {
		if err == nil {
			err = fmt.Errorf("cwd is required")
		}
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}

	offset, err := sessionListOffset(in.Cursor)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
		return
	}
	allowedRoots := append([]string{cwd}, additionalDirectories...)
	sessionDir := s.currentSettings().GetSessionDir()
	// Read one row beyond the page so pagination needs neither a full-history
	// load nor a separate count. The CWD boundary is applied in SQL against the
	// exact stored path spellings, before LIMIT/OFFSET.
	details, err := session.ListAllDetailed(sessionDir,
		session.WithCWDRoots(allowedRoots),
		session.WithLimit(sessionListPageSize+1),
		session.WithOffset(offset),
		session.WithDeferredEventStorePreview(),
	)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	nextCursor := ""
	if len(details) > sessionListPageSize {
		details = details[:sessionListPageSize]
		nextCursor = encodeSessionCursor(offset + len(details))
	} else if len(details) == 0 && offset > 0 {
		// Preserve the existing invalid-cursor contract without counting the
		// whole history: a cursor is valid only when at least one filtered row
		// exists immediately before it.
		previous, probeErr := session.ListAllDetailed(sessionDir,
			session.WithCWDRoots(allowedRoots),
			session.WithLimit(1),
			session.WithOffset(offset-1),
			session.WithDeferredEventStorePreview(),
		)
		if probeErr != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(probeErr, nil, agentruntime.PhasePersistence))
			return
		}
		if len(previous) == 0 {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
			return
		}
	}
	s.writeSessionListPage(req, details, nextCursor)
}

func sessionListOffset(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	return decodeSessionCursor(cursor)
}

// handleListAllSessions projects the persisted task library across every
// project. It is additive to ACP's standard session/list endpoint, whose cwd
// filter remains a negotiated-workspace safety boundary for generic ACP
// clients. Consumers still need to authorize a session directory before they
// load, fork, mutate, or prompt that session.
func (s *server) handleListAllSessions(req rpcRequest) {
	var in listSessionsRequest
	if len(req.Params) > 0 && json.Unmarshal(req.Params, &in) != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid params"})
		return
	}
	if s.currentSettings() == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "ACP settings are unavailable"})
		return
	}
	scope, projectID, err := normalizeSessionListScope(in)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: err.Error()})
		return
	}
	sessionDir := s.currentSettings().GetSessionDir()
	pageSize := sessionListPageSizeFor(in.Limit)
	if strings.TrimSpace(in.Query) == "" {
		offset, err := sessionListOffset(in.Cursor)
		if err != nil {
			s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
			return
		}
		listOpts := []session.ListOption{
			session.WithLimit(pageSize + 1),
			session.WithOffset(offset),
			session.WithDeferredEventStorePreview(),
		}
		if scope != "all" {
			listOpts = append(listOpts, session.WithProjectScope(projectID))
		}
		details, err := session.ListAllDetailed(sessionDir, listOpts...)
		if err != nil {
			s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
			return
		}
		nextCursor := ""
		if len(details) > pageSize {
			details = details[:pageSize]
			nextCursor = encodeSessionCursor(offset + len(details))
		} else if len(details) == 0 && offset > 0 {
			previous, probeErr := session.ListAllDetailed(sessionDir, append(listOpts, session.WithLimit(1), session.WithOffset(offset-1))...)
			if probeErr != nil {
				s.writeResponse(req.ID, nil, acpFailureRPCError(probeErr, nil, agentruntime.PhasePersistence))
				return
			}
			if len(previous) == 0 {
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
				return
			}
		}
		s.writeSessionListPage(req, details, nextCursor)
		return
	}

	// Query search first narrows and paginates on the persisted catalog fields,
	// so only the returned page pays for previews, bindings, and EventStore
	// projections. A missing display projection falls back to the legacy full
	// detail path so title/preview matching stays exact.
	offset, err := sessionListOffset(in.Cursor)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
		return
	}
	listOpts := []session.ListOption{}
	if scope != "all" {
		listOpts = append(listOpts, session.WithProjectScope(projectID))
	}
	details, hasMore, fallback, err := session.ListAllDetailedQueryPage(sessionDir, in.Query, pageSize, offset, listOpts...)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	if !fallback {
		nextCursor := ""
		if hasMore {
			nextCursor = encodeSessionCursor(offset + len(details))
		}
		if len(details) == 0 && offset > 0 {
			previous, _, previousFallback, probeErr := session.ListAllDetailedQueryPage(sessionDir, in.Query, 1, offset-1, listOpts...)
			if probeErr != nil {
				s.writeResponse(req.ID, nil, acpFailureRPCError(probeErr, nil, agentruntime.PhasePersistence))
				return
			}
			switch {
			case previousFallback:
				fallback = true
			case len(previous) == 0:
				s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
				return
			}
		}
		if !fallback {
			s.writeSessionListPage(req, details, nextCursor)
			return
		}
	}

	// Compatibility fallback: only reachable while an EventStore session still
	// lacks its derived display projection.
	details, err = session.ListAllDetailed(sessionDir, listOpts...)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	details, err = s.filterGlobalSessionList(details, in)
	if err != nil {
		s.writeResponse(req.ID, nil, acpFailureRPCError(err, nil, agentruntime.PhasePersistence))
		return
	}
	s.writeSessionList(req, details, in.Cursor, pageSize)
}

// filterGlobalSessionList narrows mothx/session/listAll before cursor
// pagination. The catalog remains a Runtime/session projection: this helper
// only combines persisted session details, canonical session metadata, and
// canonical project names for a read-only adapter query.
func normalizeSessionListScope(in listSessionsRequest) (string, string, error) {
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	projectID := strings.TrimSpace(in.ProjectID)
	if scope == "" {
		scope = "all"
	}
	if scope == "all" && projectID != "" {
		scope = "project"
	}
	if scope != "all" && scope != "project" && scope != "ungrouped" {
		return "", "", fmt.Errorf("invalid session list scope %q", in.Scope)
	}
	if scope == "project" && projectID == "" {
		return "", "", fmt.Errorf("projectId is required for project session list scope")
	}
	if scope == "ungrouped" && projectID != "" {
		return "", "", fmt.Errorf("projectId is not valid for ungrouped session list scope")
	}
	return scope, projectID, nil
}

func (s *server) filterGlobalSessionList(details []session.SessionDetail, in listSessionsRequest) ([]session.SessionDetail, error) {
	scope, projectID, err := normalizeSessionListScope(in)
	if err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(in.Query))
	if scope == "all" && query == "" {
		return details, nil
	}

	ids := make([]string, 0, len(details))
	for _, detail := range details {
		ids = append(ids, detail.ID)
	}
	metadata := s.sessionListMetadata(ids)
	projectNames := map[string]string{}
	if query != "" {
		projects, err := session.ListProjects(s.currentSettings().GetSessionDir())
		if err != nil {
			return nil, fmt.Errorf("list projects for session search: %w", err)
		}
		for _, project := range projects {
			projectNames[project.ID] = project.Name
		}
	}

	filtered := make([]session.SessionDetail, 0, len(details))
	for _, detail := range details {
		meta := metadata[detail.ID]
		switch scope {
		case "project":
			if meta.ProjectID != projectID {
				continue
			}
		case "ungrouped":
			if meta.ProjectID != "" {
				continue
			}
		}
		if query != "" {
			title := detail.Name
			if title == "" {
				title = detail.Preview
			}
			if !strings.Contains(strings.ToLower(detail.ID), query) &&
				!strings.Contains(strings.ToLower(title), query) &&
				!strings.Contains(strings.ToLower(detail.Cwd), query) &&
				!strings.Contains(strings.ToLower(projectNames[meta.ProjectID]), query) {
				continue
			}
		}
		filtered = append(filtered, detail)
	}
	return filtered, nil
}

// writeSessionList paginates an already materialized catalog. Standard
// session/list uses writeSessionListPage with a SQL page; the global catalog
// still needs its Go-side scope/query filters before a page is known.
func (s *server) writeSessionList(req rpcRequest, details []session.SessionDetail, cursor string, pageSize int) {
	offset, err := sessionListOffset(cursor)
	if err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
		return
	}
	if offset > len(details) {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "invalid cursor"})
		return
	}
	end := offset + pageSize
	if end > len(details) {
		end = len(details)
	}
	nextCursor := ""
	if end < len(details) {
		nextCursor = encodeSessionCursor(end)
	}
	s.writeSessionListPage(req, details[offset:end], nextCursor)
}

func (s *server) writeSessionListPage(req rpcRequest, pageDetails []session.SessionDetail, nextCursor string) {
	pageIDs := make([]string, 0, len(pageDetails))
	for _, detail := range pageDetails {
		pageIDs = append(pageIDs, detail.ID)
	}
	sessionDir := s.currentSettings().GetSessionDir()
	// ListAll may have deferred EventStore preview/title projection until the
	// page is known. Complete it here, once, for this page only.
	session.FillSessionDetailPreviews(sessionDir, pageDetails)
	// Additive _meta projections: latest durable run status and persisted
	// pin/project metadata, both resolved in one pass for the current page
	// through Runtime/session read-only projections.
	lastRuns := s.sessionListLastRun(pageIDs)
	pageMetadata := s.sessionListMetadata(pageIDs)
	// Additive cross-process execution projection (feature key
	// sessionExecutionState) for the current page only; idle sessions carry no
	// execution key and unreadable sessions are omitted (unknown, never idle).
	pageExecutions := agentruntime.InspectSessionExecutions(sessionDir, pageIDs)
	// Binding metadata (model/mode/thinking/additional directories) is read in
	// one batch. Opening each session to replay its full transcript per listing
	// made the initial Desktop task-library load scale with total history size.
	bindings, bindingErr := session.LatestSessionBindings(sessionDir, pageIDs)
	if bindingErr != nil {
		log.Printf("[acp] list session bindings: %v", bindingErr)
	}
	bindingsAvailable := bindingErr == nil
	result := listSessionsResult{Sessions: make([]listedSession, 0, len(pageDetails))}
	for _, detail := range pageDetails {
		title := detail.Name
		if title == "" {
			title = detail.Preview
		}
		modelProvider, modelID, mode, thoughtLevel := "", "", "", ""
		additionalDirectories := []string{}
		binding, hasBinding := bindings[detail.ID]
		if bindingsAvailable && hasBinding {
			if binding.HasModelChange {
				modelProvider, modelID = binding.ModelChange.Provider, binding.ModelChange.ModelID
			}
			if binding.HasModeChange {
				mode = binding.ModeChange.Mode
			}
			if binding.HasThinkingLevelChange {
				thoughtLevel = binding.ThinkingLevelChange.ThinkingLevel
			}
			if binding.HasAdditionalDirectories {
				additionalDirectories = append(additionalDirectories, binding.AdditionalDirectories.Directories...)
			}
		} else if !bindingsAvailable {
			// Batch lookup failed: preserve the canonical single-session replay
			// fallback, but open the session once instead of three times.
			if mgr, openErr := session.OpenByIDExact(sessionDir, detail.ID); openErr == nil {
				if entry, ok := mgr.GetLatestModelChange(); ok {
					modelProvider, modelID = entry.Provider, entry.ModelID
				}
				if entry, ok := mgr.GetLatestModeChange(); ok {
					mode = entry.Mode
				}
				if entry, ok := mgr.GetLatestThinkingLevelChange(); ok {
					thoughtLevel = entry.ThinkingLevel
				}
				if entry, ok := mgr.GetLatestAdditionalDirectories(); ok {
					additionalDirectories = append(additionalDirectories, entry.Directories...)
				}
			}
		}
		if modelProvider == "" {
			modelProvider = s.currentProviderName()
		}
		if modelID == "" && s.currentModel() != nil {
			modelID = s.currentModel().ID
		}
		meta := map[string]any{"messageCount": detail.MessageCount}
		metadata := pageMetadata[detail.ID]
		meta["pinned"] = metadata.Pinned
		if metadata.ProjectID != "" {
			meta["projectId"] = metadata.ProjectID
		} else {
			meta["projectId"] = nil
		}
		// Sessions without any durable Run carry no lastRun key at all.
		if lastRun, ok := lastRuns[detail.ID]; ok {
			meta["lastRun"] = lastRun
		}
		if snapshot, ok := pageExecutions[detail.ID]; ok && snapshot.State != agentruntime.SessionExecutionIdle {
			meta["execution"] = snapshot
		}
		result.Sessions = append(result.Sessions, listedSession{
			SessionID:             detail.ID,
			Cwd:                   detail.Cwd,
			AdditionalDirectories: additionalDirectories,
			Title:                 title,
			Provider:              modelProvider,
			Model:                 modelID,
			Mode:                  mode,
			ThoughtLevel:          thoughtLevel,
			ParentSessionID:       detail.ParentSession,
			UpdatedAt:             detail.ModTime.UTC().Format(time.RFC3339),
			Meta:                  meta,
		})
	}
	result.NextCursor = nextCursor
	s.writeResponse(req.ID, result, nil)
}

func (s *server) sessionForPrompt(sessionID string) *sessionRuntime {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[sessionID]
}

func (s *server) handleAgentEvent(sessionID string, ev agentpkg.Event) {
	// targetSession is where this event's standard content is projected. A child
	// agent streams on its own announced sessionId in v2 (the parent keeps the
	// single-stream rendering in v1). Child terminal events never mutate parent
	// run facts.
	targetSession := sessionID
	isChild := ev.AgentID != ""
	childID := string(ev.AgentID)
	if isChild {
		s.observeSubagentEvent(sessionID, ev)
		if s.isV2() {
			targetSession = childID
		}
	}
	eventMessageID := func(thought bool, text string) string {
		if isChild && s.isV2() {
			return s.childMessageID(sessionID, childID, thought)
		}
		return s.streamMessageID(sessionID, thought, text)
	}
	switch ev.Type {
	case agentpkg.EventHostedItem:
		if ev.HostedItem != nil {
			status := ev.HostedItem.Status
			if status == "" {
				status = "updated"
			}
			title := ev.HostedItem.Type
			if title == "" {
				title = "hosted item"
			}
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "tool_call_update",
				ToolCallID:    ev.HostedItem.ID,
				Title:         fmt.Sprintf("%s: %s", title, status),
				Kind:          "other",
				Status:        acpHostedStatus(status),
			})
		}
	case agentpkg.EventTextDelta:
		messageID := eventMessageID(false, ev.TextDelta)
		s.notify(targetSession, sessionUpdate{
			SessionUpdate: "agent_message_chunk",
			MessageID:     messageID,
			Content:       &contentBlock{Type: "text", Text: ev.TextDelta},
		})
	case agentpkg.EventThinkDelta:
		messageID := eventMessageID(true, ev.ThinkDelta)
		s.notify(targetSession, sessionUpdate{
			SessionUpdate: "agent_thought_chunk",
			MessageID:     messageID,
			Content:       &contentBlock{Type: "text", Text: ev.ThinkDelta},
		})
	case agentpkg.EventToolCall:
		if ev.ToolCall != nil {
			title := s.rememberToolTitle(ev.ToolCall.ID, ev.ToolCall.Name, ev.ToolArgs)
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "tool_call",
				ToolCallID:    ev.ToolCall.ID,
				Title:         title,
				Kind:          acpToolKind(ev.ToolCall.Name),
				Status:        "pending",
				RawInput:      toolRawInput(ev.ToolArgs),
			})
		}
	case agentpkg.EventToolExecutionStart:
		title := s.rememberToolTitle(ev.ToolCallID, ev.ToolName, ev.ToolArgs)
		s.notify(targetSession, sessionUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallID:    ev.ToolCallID,
			Title:         title,
			Kind:          acpToolKind(ev.ToolName),
			Status:        "in_progress",
			RawInput:      toolRawInput(ev.ToolArgs),
		})
	case agentpkg.EventToolExecutionEnd:
		status := "completed"
		if ev.ToolError != nil {
			status = "failed"
		}
		toolContent := ev.ToolResult
		rawOutput := map[string]any{"content": toolContent}
		if ev.ToolError != nil {
			info := acpFailureInfo(ev.ToolError, nil, agentruntime.PhaseTool)
			toolContent = agentruntime.DisplayErrorMessage(info)
			rawOutput["content"] = toolContent
			rawOutput["errorInfo"] = info
		}
		if ev.ToolDiff != nil {
			rawOutput["diff"] = ev.ToolDiff
		}
		kind := acpToolKind(ev.ToolName)
		isExecuteTerminal := s.isV2() && kind == "execute"
		var toolContents []toolCallContent
		if isExecuteTerminal {
			// v2 projects an execute tool's command output as an Agent-owned
			// display terminal; the terminal reference replaces the text block.
			terminalID := s.projectV2Terminal(targetSession, ev.ToolCallID, ev.ToolArgs, toolContent, ev.ToolError != nil)
			toolContents = append(toolContents, toolCallContent{Type: "terminal", TerminalID: terminalID})
		} else if text := strings.TrimSpace(toolContent); text != "" {
			toolContents = append(toolContents, toolCallContent{Type: "content", Content: &contentBlock{Type: "text", Text: text}})
		}
		if len(ev.ToolImages) > 0 {
			toolContents = append(toolContents, acpToolImageContents(ev.ToolImages)...)
		}
		if ev.ToolDiff != nil {
			toolContents = append(toolContents, toolCallContent{Type: "diff", Path: ev.ToolDiff.Path, OldText: ev.ToolDiff.OldText, NewText: ev.ToolDiff.NewText})
		}
		locations := toolCallLocations(ev.ToolDiff)
		if s.isV2() {
			// Stream each content item as an append chunk, then patch the tool
			// call without `content` so the streamed items are not replaced.
			for _, item := range toolContents {
				_ = s.notifyV2ToolCallContentChunk(targetSession, ev.ToolCallID, item)
			}
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "tool_call_update",
				ToolCallID:    ev.ToolCallID,
				Title:         s.toolTitleFor(ev.ToolCallID, ev.ToolName),
				Kind:          kind,
				Status:        status,
				Locations:     locations,
				RawOutput:     rawOutput,
			})
		} else {
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "tool_call_update",
				ToolCallID:    ev.ToolCallID,
				Title:         s.toolTitleFor(ev.ToolCallID, ev.ToolName),
				Kind:          kind,
				Status:        status,
				Content:       toolContents,
				Locations:     locations,
				RawOutput:     rawOutput,
			})
		}
	case agentpkg.EventToolExecutionUpdate:
		if s.isV2() {
			if acpToolKind(ev.ToolName) == "execute" {
				_ = s.notifyV2TerminalOutputChunk(targetSession, "term_"+ev.ToolCallID, []byte(fmt.Sprint(ev.PartialResult)))
			} else {
				_ = s.notifyV2ToolCallContentChunk(targetSession, ev.ToolCallID, toolCallContent{Type: "content", Content: &contentBlock{Type: "text", Text: fmt.Sprint(ev.PartialResult)}})
			}
		} else {
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "tool_call_update",
				ToolCallID:    ev.ToolCallID,
				Content:       textToolContent(fmt.Sprint(ev.PartialResult)),
			})
		}
	case agentpkg.EventToolResult:
	case agentpkg.EventPlanUpdate:
		if ev.Plan != nil {
			s.notify(targetSession, sessionUpdate{
				SessionUpdate: "plan",
				Entries:       acpPlanEntries(ev.Plan),
				Meta:          acpPlanMeta(ev.Plan),
			})
		}
	case agentpkg.EventUsage:
		s.emitUsageUpdate(sessionID, ev, true)
	case agentpkg.EventDone:
		s.emitUsageUpdate(sessionID, ev, false)
	case agentpkg.EventError, agentpkg.EventRunFinished:
		// Terminal errors are projected as the same structured Runtime
		// contract used by the prompt response and durable replay. Keep this
		// notification adapter-neutral; ACP clients may ignore the extension
		// while newer clients can render retry and safety actions without
		// parsing provider text. Child-agent terminal events were already
		// projected as subagent lifecycle events above and must not produce a
		// parent terminal projection.
		if ev.AgentID != "" {
			return
		}
		if !s.markTerminalNotified(sessionID) {
			return
		}
		status := "failed"
		var info *agentruntime.ErrorInfo
		if ev.Type == agentpkg.EventRunFinished {
			switch ev.Status {
			case agentpkg.TaskSuccess:
				status = "completed"
			case agentpkg.TaskCanceled:
				status = "cancelled"
			case agentpkg.TaskIncomplete:
				status = "incomplete"
			}
		}
		if status != "completed" {
			classified := acpFailureInfo(ev.Error, nil, agentruntime.PhaseModel)
			if ev.Status == agentpkg.TaskCanceled {
				classified = agentruntime.ClassifyError(context.Canceled, agentruntime.ErrorClassificationOptions{Phase: agentruntime.PhaseModel})
			} else if ev.Status == agentpkg.TaskIncomplete && ev.Error == nil {
				classified.Code = "run_incomplete"
				classified.Type = "incomplete_error"
				classified.FailureClass = agentruntime.FailureIncomplete
				classified.Phase = agentruntime.PhaseModel
				classified.MessageKey = "run.error.incomplete"
				classified.Message = "The run ended before it could complete."
				classified.RetryMode = agentruntime.RetryUser
				classified.Retryable = true
			}
			info = &classified
		}
		params := map[string]any{"sessionId": sessionID, "event": "terminal", "status": status}
		if info != nil {
			params["errorInfo"] = *info
			params["error"] = agentruntime.DisplayErrorMessage(*info)
		}
		s.notifyExtension("_mothx/session_event", params)
	case agentpkg.EventRetry:
		s.notifyExtension("_mothx/session_event", acpRetryEvent(sessionID, ev))
	case agentpkg.EventStatus:
		if ev.RetryStatus {
			return
		}
		s.notifyExtension("_mothx/session_event", map[string]any{
			"sessionId": sessionID,
			"event":     "status",
			"message":   ev.StatusMessage,
		})
	case agentpkg.EventTurnStart:
		// A model turn begins after any preceding tool executions. Assigning a
		// new ID here keeps its streamed text/thought separate from earlier
		// turns and leaves the tool cards at their canonical transcript point.
		if isChild && s.isV2() {
			s.advanceChildSegment(sessionID, childID)
		} else {
			s.advanceStreamSegment(sessionID)
		}
		s.notifyExtension("_mothx/session_event", map[string]any{
			"sessionId": sessionID,
			"event":     acpEventName(ev.Type),
			"message":   ev.StatusMessage,
		})
	case agentpkg.EventCompactionStart, agentpkg.EventCompactionEnd, agentpkg.EventTurnEnd:
		s.notifyExtension("_mothx/session_event", map[string]any{
			"sessionId": sessionID,
			"event":     acpEventName(ev.Type),
			"message":   ev.StatusMessage,
		})
	}
}

func toolCallLocations(diff *agentpkg.FileDiff) []toolCallLocation {
	if diff == nil || !filepath.IsAbs(diff.Path) {
		return nil
	}
	return []toolCallLocation{{Path: diff.Path}}
}

func acpStreamMessageID(sessionID, promptID, kind string, segment int) string {
	return fmt.Sprintf("acp_%s_%s_%s_%d", sessionID, promptID, kind, segment)
}

// advanceStreamSegment starts a new model turn. Tool calls already have
// stable toolCallId values, while the following text/thought chunks need a
// new messageId to preserve their transcript position in ACP clients.
func (s *server) advanceStreamSegment(sessionID string) {
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		return
	}
	rt.cancelMu.Lock()
	defer rt.cancelMu.Unlock()
	if rt.promptID == "" || rt.messageID == "" {
		return
	}
	rt.streamSegment++
	rt.messageID = acpStreamMessageID(rt.id, rt.promptID, "message", rt.streamSegment)
	rt.thoughtMessageID = acpStreamMessageID(rt.id, rt.promptID, "thought", rt.streamSegment)
}

// streamMessageID returns the active model turn's stable ACP message ID.
// Fixture sessions that emit events without a prompt still receive a
// deterministic ID so their wire payload remains schema-valid.
func (s *server) streamMessageID(sessionID string, thought bool, _ string) string {
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt != nil {
		rt.cancelMu.Lock()
		defer rt.cancelMu.Unlock()
		if thought && rt.thoughtMessageID != "" {
			return rt.thoughtMessageID
		}
		if !thought && rt.messageID != "" {
			return rt.messageID
		}
	}
	kind := "message"
	if thought {
		kind = "thought"
	}
	digest := sha256.Sum256([]byte(sessionID + "\x00" + kind))
	return fmt.Sprintf("acp_%s_%x", kind, digest[:8])
}

func (s *server) markTerminalNotified(sessionID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.sessions[sessionID]
	if rt == nil || rt.terminalNotified {
		return false
	}
	rt.terminalNotified = true
	return true
}

func acpRetryEvent(sessionID string, ev agentpkg.Event) map[string]any {
	return map[string]any{
		"sessionId":    sessionID,
		"event":        "retrying",
		"message":      acpRetryMessage(ev),
		"attempt":      ev.RetryAttempt,
		"maxAttempts":  ev.RetryMaxAttempts,
		"retryAfterMs": ev.RetryAfterMS,
	}
}

// acpRetryMessage deliberately uses the structured retry fields instead of
// RetryReason, which may contain provider-specific or otherwise unsafe detail.
func acpRetryMessage(ev agentpkg.Event) string {
	if ev.RetryAttempt > 0 && ev.RetryMaxAttempts > 0 {
		message := fmt.Sprintf("Retrying (attempt %d/%d)", ev.RetryAttempt, ev.RetryMaxAttempts)
		if ev.RetryAfterMS > 0 {
			message += fmt.Sprintf("; waiting %s", time.Duration(ev.RetryAfterMS)*time.Millisecond)
		}
		return message + "..."
	}
	return "Retrying..."
}

func acpHostedStatus(status string) string {
	switch status {
	case "completed", "incomplete", "expired", "failed", "cancelled", "canceled":
		return status
	default:
		return "in_progress"
	}
}

func acpEventName(eventType agentpkg.EventType) string {
	switch eventType {
	case agentpkg.EventCompactionStart:
		return "compaction_started"
	case agentpkg.EventCompactionEnd:
		return "compaction_finished"
	case agentpkg.EventTurnStart:
		return "turn_started"
	case agentpkg.EventTurnEnd:
		return "turn_finished"
	default:
		return "unknown"
	}
}

func acpToolKind(name string) string {
	switch name {
	case "read", "ls":
		return "read"
	case "write", "edit":
		return "edit"
	case "grep", "find":
		return "search"
	case "bash":
		return "execute"
	case "plan":
		return "think"
	default:
		return "other"
	}
}

func textToolContent(text string) []toolCallContent {
	if text == "" {
		return nil
	}
	return []toolCallContent{{Type: "content", Content: &contentBlock{Type: "text", Text: text}}}
}

func acpPlanEntries(plan *agentpkg.TaskPlan) []planEntry {
	entries := make([]planEntry, 0, len(plan.Steps))
	for _, step := range plan.Steps {
		status := "pending"
		switch step.Status {
		case "running":
			status = "in_progress"
		case "done", "failed":
			status = "completed"
		}
		entries = append(entries, planEntry{Content: step.Title, Priority: "medium", Status: status})
	}
	return entries
}

func acpPlanMeta(plan *agentpkg.TaskPlan) map[string]any {
	if plan.Title == "" && plan.Note == "" {
		return nil
	}
	return map[string]any{mothxExtensionNamespace: map[string]string{"title": plan.Title, "note": plan.Note}}
}

func (s *server) emitUsageUpdate(sessionID string, ev agentpkg.Event, addCost bool) {
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		return
	}

	rt.cancelMu.Lock()
	model := rt.activeModel
	rt.cancelMu.Unlock()
	if model == nil {
		model = runtimeModel(rt.runtime)
	}
	if model == nil {
		model = s.currentModel()
	}
	used, size := usageContext(ev.ContextUsage, ev.Usage, model)
	rt.usageMu.Lock()
	if addCost && ev.Usage != nil {
		if model != nil {
			ev.Usage.CalculateCost(model.Cost.Input, model.Cost.Output, model.Cost.CacheRead, model.Cost.CacheWrite)
		}
		rt.cost += ev.Usage.Cost.Total
		rt.usageCache.addTurn(ev.Usage.CacheRead, ev.Usage.CacheWrite, ev.Usage.TotalInputTokens())
	}
	cost := rt.cost
	usageCache := rt.usageCache
	rt.usageMu.Unlock()

	update := sessionUpdate{
		SessionUpdate: "usage_update",
		Used:          &used,
		Size:          &size,
		Meta:          usageCache.meta(),
	}
	if cost > 0 {
		update.Cost = &usageCost{Amount: cost, Currency: "USD"}
	}
	s.notify(sessionID, update)
}

func runtimeModel(runtime *agentruntime.SessionRuntime) *provider.Model {
	if runtime == nil {
		return nil
	}
	_, _, model, _, _ := runtime.ConfigSnapshot()
	return model
}

func usageContext(contextUsage *agentpkg.ContextUsage, usage *agentpkg.Usage, model *provider.Model) (int, int) {
	used := 0
	size := 0
	if contextUsage != nil {
		used = contextUsage.TotalTokens
		if used == 0 {
			used = contextUsage.Tokens
		}
		size = contextUsage.ContextWindow
	}
	if used == 0 && usage != nil {
		used = usage.TotalTokens
		if used == 0 {
			used = usage.InputTokens + usage.CacheRead + usage.CacheWrite + usage.OutputTokens
		}
	}
	if size == 0 && model != nil {
		size = model.ContextWindow
	}
	return used, size
}

// persistedSessionUsage rebuilds the cumulative usage_update projections from
// the canonical persisted history so a loaded, resumed, or reattached session
// reports the same baseline as an uninterrupted one. Cost and the prompt-cache
// totals intentionally share this single pass. Compacted messages drop their
// usage by design, so compacted history contributes nothing to either.
func persistedSessionUsage(mgr *session.Manager, model *provider.Model) (float64, cacheUsage) {
	if mgr == nil {
		return 0, cacheUsage{}
	}
	var total float64
	var usage cacheUsage
	for _, msg := range mgr.GetMessages() {
		if msg.Usage == nil {
			continue
		}
		if msg.Usage.Cost.Total == 0 && model != nil {
			msg.Usage.CalculateCost(model)
		}
		total += msg.Usage.Cost.Total
		usage.addTurn(msg.Usage.CacheRead, msg.Usage.CacheWrite, msg.Usage.TotalInputTokens())
	}
	return total, usage
}

func formatACPPlan(plan *agentpkg.TaskPlan) string {
	if plan == nil || len(plan.Steps) == 0 {
		return "Plan updated."
	}
	var b strings.Builder
	title := plan.Title
	if title == "" {
		title = "Plan"
	}
	b.WriteString(title)
	for _, step := range plan.Steps {
		b.WriteString("\n")
		b.WriteString(fmt.Sprintf("%s %s", planStatusMarker(step.Status), step.Title))
	}
	if plan.Note != "" {
		b.WriteString("\nnote: " + plan.Note)
	}
	return b.String()
}

func planStatusMarker(status string) string {
	switch status {
	case "running":
		return ">"
	case "done":
		return "x"
	case "failed":
		return "!"
	default:
		return "-"
	}
}

func (s *server) buildMCPCallbacks(sessionID string) mcp.Callbacks {
	return mcp.Callbacks{
		OnNotification: func(serverName, method string, params json.RawMessage) {
			s.handleMCPNotification(sessionID, serverName, method, params)
		},
		OnSamplingCreateMessage: func(ctx context.Context, serverName string, params json.RawMessage) (json.RawMessage, *mcp.RPCError) {
			return s.handleMCPSamplingCreateMessage(ctx, sessionID, serverName, params)
		},
	}
}

func (s *server) handleMCPNotification(sessionID, serverName, method string, params json.RawMessage) {
	callID := "mcp-notify-" + mcp.SanitizeToolName(serverName)
	title := "mcp_notification: " + serverName
	s.mu.Lock()
	if !s.mcpNotify[callID] {
		s.mcpNotify[callID] = true
		s.mu.Unlock()
		s.notify(sessionID, sessionUpdate{
			SessionUpdate: "tool_call",
			ToolCallID:    callID,
			Title:         title,
			Kind:          "other",
			Status:        "pending",
		})
	} else {
		s.mu.Unlock()
	}

	rawOut := map[string]any{
		"method": method,
	}
	if parsed := parseJSONRawToMap(params); parsed != nil {
		rawOut["params"] = parsed
	} else if trimmed := strings.TrimSpace(string(params)); trimmed != "" && trimmed != "null" {
		rawOut["paramsText"] = trimmed
	}

	switch method {
	case "notifications/progress", "notifications/message", "logging/message", "notifications/cancelled":
		s.notify(sessionID, sessionUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallID:    callID,
			Title:         title,
			Status:        "in_progress",
			RawOutput:     rawOut,
		})
	}
}

func (s *server) handleMCPSamplingCreateMessage(ctx context.Context, sessionID, serverName string, params json.RawMessage) (json.RawMessage, *mcp.RPCError) {
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.runtime == nil {
		return nil, &mcp.RPCError{Code: -32000, Message: "unknown session"}
	}
	p, _, model, _, thinking := rt.runtime.ConfigSnapshot()
	if p == nil || model == nil {
		return nil, &mcp.RPCError{Code: -32000, Message: "session model is unavailable"}
	}
	prompt, systemPrompt, maxTokens := extractSamplingInput(params)
	if strings.TrimSpace(prompt) == "" {
		return nil, &mcp.RPCError{Code: -32602, Message: "sampling/createMessage requires non-empty messages"}
	}
	if maxTokens <= 0 {
		maxTokens = agent.ResolveMaxTokens(model)
	}
	modelID := model.ID
	chatCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	events := p.Chat(chatCtx, provider.ChatParams{
		Messages:      []provider.Message{provider.NewUserMessage(prompt)},
		SystemPrompt:  systemPrompt,
		ThinkingLevel: thinking,
		MaxTokens:     maxTokens,
		Temperature:   config.NormalizeSamplingPtr(model.Temperature),
		TopP:          config.NormalizeSamplingPtr(model.TopP),
		ModelID:       modelID,
	})
	var outText strings.Builder
	for ev := range events {
		switch ev.Type {
		case provider.StreamTextDelta:
			outText.WriteString(ev.TextDelta)
		case provider.StreamDone:
			// noop
		case provider.StreamError:
			if ev.Error != nil {
				log.Printf("[acp] MCP sampling provider error for %s: %v", serverName, ev.Error)
				return nil, acpFailureRPCError(ev.Error, nil, agentruntime.PhaseModel)
			}
		}
	}
	text := strings.TrimSpace(outText.String())
	if text == "" {
		text = "(empty response)"
	}
	result := map[string]any{
		"model": modelID,
		"role":  "assistant",
		"content": []map[string]any{
			{"type": "text", "text": text},
		},
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, acpFailureRPCError(err, nil, agentruntime.PhaseTransport)
	}
	s.notify(sessionID, sessionUpdate{
		SessionUpdate: "agent_message_chunk",
		Content:       &contentBlock{Type: "text", Text: "MCP[" + serverName + "] sampling/createMessage completed"},
	})
	return data, nil
}

// acpFailureInfo is a presentation adapter for the shared Runtime contract.
// It accepts a Runtime observation when one exists, so tool/output safety
// facts are preserved instead of being inferred again by ACP.
func acpFailureInfo(err error, observed *agentruntime.ErrorInfo, phase agentruntime.RunPhase) agentruntime.ErrorInfo {
	if observed != nil && strings.TrimSpace(agentruntime.DisplayErrorMessage(*observed)) != "" {
		return *observed
	}
	return agentruntime.ClassifyError(err, agentruntime.ErrorClassificationOptions{Phase: phase})
}

func acpFailureRPCError(err error, observed *agentruntime.ErrorInfo, phase agentruntime.RunPhase) *mcp.RPCError {
	var startup *startupError
	if errors.As(err, &startup) && startup != nil {
		extra := map[string]any{}
		if startup.Fix != "" {
			extra["fix"] = startup.Fix
		}
		return acpStructuredRPCError(-32000, startup.Code, startup.Message, extra)
	}
	var mismatch *sessionProviderMismatchError
	if errors.As(err, &mismatch) {
		return &mcp.RPCError{Code: -32002, Message: "session provider mismatch", Data: map[string]any{
			"sessionProvider": mismatch.SessionProvider,
			"sessionModel":    mismatch.SessionModel,
			"currentProvider": mismatch.CurrentProvider,
		}}
	}
	info := acpFailureInfo(err, observed, phase)
	message := strings.TrimSpace(agentruntime.DisplayErrorMessage(info))
	if message == "" {
		message = "The run could not be completed."
	}
	// MCP/JSON-RPC clients receive the complete safe contract in Data. The
	// legacy code/message fields remain for clients that do not understand the
	// extension, while Detail carries the bounded provider diagnostic.
	return &mcp.RPCError{Code: -32000, Message: message, Data: map[string]any{
		"code":            info.Code,
		"type":            info.Type,
		"failureClass":    info.FailureClass,
		"phase":           info.Phase,
		"messageKey":      info.MessageKey,
		"detail":          info.Detail,
		"retryMode":       info.RetryMode,
		"retryable":       info.Retryable,
		"retryAfterMs":    info.RetryAfterMS,
		"attempt":         info.Attempt,
		"maxAttempts":     info.MaxAttempts,
		"sideEffectState": info.SideEffectState,
		"partialOutput":   info.PartialOutput,
		"runId":           info.RunID,
		"intentId":        info.IntentID,
		"requestId":       info.RequestID,
	}}
}

func extractSamplingPrompt(params json.RawMessage) string {
	prompt, _, _ := extractSamplingInput(params)
	return prompt
}

func extractSamplingInput(params json.RawMessage) (prompt string, systemPrompt string, maxTokens int) {
	maxTokens = 0
	if len(params) == 0 {
		return "", "", maxTokens
	}
	var raw map[string]any
	if err := json.Unmarshal(params, &raw); err != nil {
		return strings.TrimSpace(string(params)), "", maxTokens
	}
	if v, ok := raw["maxTokens"].(float64); ok && int(v) > 0 {
		maxTokens = int(v)
	}
	msgs, _ := raw["messages"].([]any)
	var parts []string
	for _, m := range msgs {
		msgMap, ok := m.(map[string]any)
		if !ok {
			continue
		}
		content := msgMap["content"]
		role, _ := msgMap["role"].(string)
		switch v := content.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				if role == "system" {
					if systemPrompt == "" {
						systemPrompt = v
					}
					continue
				}
				parts = append(parts, v)
			}
		case []any:
			var blockTexts []string
			for _, item := range v {
				block, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if t, _ := block["type"].(string); t == "text" {
					if txt, _ := block["text"].(string); strings.TrimSpace(txt) != "" {
						blockTexts = append(blockTexts, txt)
					}
				}
			}
			if len(blockTexts) == 0 {
				continue
			}
			joined := strings.Join(blockTexts, "\n")
			if role == "system" {
				if systemPrompt == "" {
					systemPrompt = joined
				}
				continue
			}
			parts = append(parts, joined)
		}
	}
	return strings.Join(parts, "\n"), systemPrompt, maxTokens
}

func parseJSONRawToMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

// handleQuestion routes MothX's interactive question tool through its own ACP
// extension instead of overloading the standard permission request.
func (s *server) handleQuestion(ctx context.Context, rt *sessionRuntime, runID string, ev agentpkg.Event) {
	qh, ok := rt.agent.(agentpkg.QuestionHandler)
	if !ok {
		return
	}
	if rt.execution == nil || rt.execution.WaitForQuestion(runID) != nil {
		qh.HandleQuestionResponse(ev.QuestionID, "")
		return
	}
	defer func() { _ = rt.execution.Resume(runID) }()
	answer := s.requestQuestion(ctx, rt.id, ev.QuestionText, ev.QuestionOptions, ev.QuestionContext)
	qh.HandleQuestionResponse(ev.QuestionID, answer)
}

func (s *server) sessionRunID(sessionID string) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		return ""
	}
	rt.cancelMu.Lock()
	defer rt.cancelMu.Unlock()
	if rt.runID != "" {
		return rt.runID
	}
	// Keep fixtures and legacy callers that only set promptID functional while
	// they migrate to the canonical durable run identity.
	return rt.promptID
}

func (s *server) loadPersistedDecisionRecords(sessionID string) ([]agentruntime.DecisionRecord, error) {
	if s == nil || s.currentSettings() == nil || sessionID == "" {
		return nil, nil
	}
	return agentruntime.LoadDecisionRecords(s.currentSettings().GetSessionDir(), sessionID)
}

func (s *server) replayPendingDecisionRequests(sessionID string) error {
	records, err := s.loadPersistedDecisionRecords(sessionID)
	if err != nil {
		return err
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil || rt.decisions == nil {
		return nil
	}
	rehydrated := make(map[string]struct{})
	for _, request := range rt.decisions.Pending() {
		rehydrated[request.ID] = struct{}{}
	}
	pending := agentruntime.ReplayDecisions(records)
	for id, record := range pending {
		if _, ok := rehydrated[id]; !ok {
			continue
		}
		if record.Payload == nil || len(record.Payload) == 0 {
			continue
		}
		s.mu.Lock()
		if _, exists := s.pending[id]; !exists {
			s.pending[id] = make(chan json.RawMessage, 1)
		}
		s.mu.Unlock()
		switch record.Kind {
		case agentruntime.DecisionQuestion:
			var request questionRequest
			if err := json.Unmarshal(record.Payload, &request); err != nil {
				continue
			}
			method, payload := s.questionProjection(request)
			if request.Protocol == acpElicitationFormProtocol && s.supportsElicitationForm() {
				method = "elicitation/create"
				payload = elicitationRequestForQuestion(request)
			}
			if err := s.notifyRequest(id, method, payload); err != nil {
				return err
			}
		case agentruntime.DecisionApproval:
			var request requestPermissionRequest
			if err := json.Unmarshal(record.Payload, &request); err != nil {
				continue
			}
			if err := s.notifyRequest(id, "session/request_permission", request); err != nil {
				return err
			}
			if record.ManualTakeover != nil {
				s.notifyApprovalReview(sessionID, id, "manual")
			}
		}
	}
	return nil
}

func (s *server) rehydrateSessionDecisions(rt *sessionRuntime) error {
	if s == nil || rt == nil || rt.decisions == nil || s.currentSettings() == nil {
		return nil
	}
	return agentruntime.RehydrateSessionDecisions(context.Background(), rt.decisions, agentruntime.DecisionRehydrateOptions{
		SessionDir: s.currentSettings().GetSessionDir(),
		SessionID:  rt.id,
		Source:     "acp",
		WithWriteLease: func(fn func() error) error {
			return s.withSessionMutationLease(rt.id, fn)
		},
	})
}

func (s *server) registerDecision(sessionID, id string, kind agentruntime.DecisionKind) {
	if s == nil || id == "" {
		return
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt == nil {
		return
	}
	if rt.decisions == nil {
		rt.decisions = &agentruntime.DecisionService{}
	}
	runID := s.sessionRunID(sessionID)
	_ = rt.decisions.Register(agentruntime.DecisionRequest{ID: id, RunID: runID, SessionID: sessionID, Kind: kind})
}

func (s *server) resolveDecision(sessionID, id string, kind agentruntime.DecisionKind, value, status string) error {
	return s.resolveDecisionResult(sessionID, agentruntime.DecisionResolution{ID: id, Kind: kind, Status: status, Value: value})
}

func (s *server) resolveDecisionResult(sessionID string, result agentruntime.DecisionResolution) error {
	id := result.ID
	if s == nil || id == "" {
		return nil
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt != nil && rt.decisions != nil {
		_, err := rt.decisions.ResolveWith(result, func(request agentruntime.DecisionRequest) error {
			return s.persistDecisionRecord(sessionID, request.RunID, id, result.Kind, result.Status, result.Value, request.ResolutionPayload(result))
		})
		return err
	}
	if result.Review != nil {
		return fmt.Errorf("approval session is no longer active")
	}
	return nil
}

func (s *server) clearSessionDecisions(sessionID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	s.clearSessionDecisionsForRuntime(rt)
}

func (s *server) clearSessionDecisionsForRuntime(rt *sessionRuntime) {
	if rt == nil || rt.decisions == nil {
		return
	}
	rt.cancelMu.Lock()
	runID := rt.runID
	if runID == "" {
		runID = rt.promptID
	}
	rt.cancelMu.Unlock()
	for _, request := range rt.decisions.ClearRunWithValue(runID, "") {
		s.persistDecisionRecord(rt.id, runID, request.ID, request.Kind, "cancelled", "", map[string]any{"reason": "ACP session closed before the decision was resolved"})
	}
}

func (s *server) persistDecisionRecord(sessionID, runID, id string, kind agentruntime.DecisionKind, status, value string, payload any) error {
	return s.persistDecisionRecordWithDeadline(sessionID, runID, id, kind, status, value, payload, time.Time{})
}

func (s *server) persistDecisionRecordWithDeadline(sessionID, runID, id string, kind agentruntime.DecisionKind, status, value string, payload any, expiresAt time.Time) error {
	if s == nil || s.currentSettings() == nil || sessionID == "" || runID == "" || id == "" {
		return nil
	}
	request := agentruntime.DecisionRequest{ID: id, SessionID: sessionID, RunID: runID, Kind: kind}
	source := string(agentruntime.SourceACP)
	s.mu.Lock()
	rt := s.sessions[sessionID]
	s.mu.Unlock()
	if rt != nil && rt.runtime != nil {
		_, _, _, sessionMode, _ := rt.runtime.ConfigSnapshot()
		if sessionMode == "" {
			sessionMode = s.mode
		}
		if policy, _, resolveErr := rt.runtime.ResolvePolicy(sessionMode, "", s.mode); resolveErr == nil && policy.Source != agentruntime.SourceUnknown {
			source = string(policy.Source)
		}
	}
	_, err := agentruntime.RecordDecisionEvent(
		agentruntime.SessionRunEventSink{SessionDir: s.currentSettings().GetSessionDir()},
		agentruntime.DecisionTransition{
			Request: request, Status: status, Value: value, Payload: payload, ExpiresAt: expiresAt,
			Source: source,
		})
	return err
}

const acpElicitationFormProtocol = "acp-elicitation-form"

func (s *server) supportsElicitationForm() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clientCaps.Elicitation != nil && s.clientCaps.Elicitation.Form != nil
}

func elicitationRequestForQuestion(request questionRequest) elicitationCreateRequest {
	options := make([]any, 0, len(request.Options))
	for _, option := range request.Options {
		options = append(options, option)
	}
	answerSchema := map[string]any{
		"type":        "string",
		"title":       "Answer",
		"description": request.Explanation,
	}
	if len(options) > 0 {
		answerSchema["enum"] = options
	}
	return elicitationCreateRequest{
		SessionID: request.SessionID,
		Message:   request.Question,
		Mode:      "form",
		RequestedSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"answer": answerSchema},
			"required":   []string{"answer"},
		},
	}
}

// requestQuestion sends a question through standard ACP elicitation when the
// client advertises form support, while preserving the legacy extension for
// older clients. Both paths use the same pending request and DecisionService.
func (s *server) requestQuestion(ctx context.Context, sessionID, question string, options []string, explanation string) string {
	id := s.nextRequestID()
	ch := make(chan json.RawMessage, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	s.registerDecision(sessionID, id, agentruntime.DecisionQuestion)
	timeout := s.effectiveQuestionTimeout()
	deadline := time.Now().Add(timeout)
	request := questionRequest{SessionID: sessionID, Question: question, Options: options, Explanation: explanation, TimeoutMs: int64(timeout.Milliseconds())}
	method, payload := s.questionProjection(request)
	if s.supportsElicitationForm() {
		request.Protocol = acpElicitationFormProtocol
		method = "elicitation/create"
		payload = elicitationRequestForQuestion(request)
	}
	if err := s.persistDecisionRecordWithDeadline(sessionID, s.sessionRunID(sessionID), id, agentruntime.DecisionQuestion, "pending", "", request, deadline); err != nil {
		s.deletePending(id)
		return ""
	}

	s.notifyDecisionBlockedState(sessionID)
	if err := s.notifyRequest(id, method, payload); err != nil {
		s.deletePending(id)
		s.resolveDecision(sessionID, id, agentruntime.DecisionQuestion, "", "cancelled")
		return ""
	}
	defer s.notifyDecisionResolvedState(sessionID)
	// Remind the client as the decision deadline approaches; the stop call on
	// every resolution path guarantees no reminder fires afterwards and no
	// timer goroutine leaks.
	stopDeadlineReminders := s.scheduleDecisionDeadline(sessionID, id, agentruntime.DecisionQuestion, timeout, deadline)
	defer stopDeadlineReminders()
	select {
	case <-ctx.Done():
		s.deletePending(id)
		s.resolveDecision(sessionID, id, agentruntime.DecisionQuestion, "", "cancelled")
		return ""
	case <-time.After(timeout):
		s.deletePending(id)
		s.resolveDecision(sessionID, id, agentruntime.DecisionQuestion, "", "timed_out")
		return ""
	case resp := <-ch:
		answer, status := questionAnswer(resp, request.Protocol == acpElicitationFormProtocol)
		if err := s.resolveDecision(sessionID, id, agentruntime.DecisionQuestion, answer, status); err != nil {
			return ""
		}
		for _, option := range options {
			if answer == option {
				return option
			}
		}
		return ""
	}
}

func questionAnswer(raw json.RawMessage, standardElicitation bool) (string, string) {
	if standardElicitation {
		var out elicitationResult
		if json.Unmarshal(raw, &out) == nil && out.Action == "accept" {
			answer, _ := out.Content["answer"].(string)
			return answer, "resolved"
		}
		// A restored request can fall back to the legacy extension when a
		// reconnecting client no longer advertises form elicitation. Accept the
		// old result shape without creating a second decision state.
		var legacy questionResult
		if json.Unmarshal(raw, &legacy) == nil && legacy.Answer != "" {
			return legacy.Answer, "resolved"
		}
		return "", "cancelled"
	}
	var out questionResult
	if json.Unmarshal(raw, &out) != nil {
		return "", "cancelled"
	}
	if out.Cancelled || (out.OK != nil && !*out.OK) {
		return "", "cancelled"
	}
	answer := strings.TrimSpace(out.Answer)
	if answer == "" && len(out.Answers) > 0 {
		answer = strings.TrimSpace(out.Answers[0])
	}
	if answer == "" {
		return "", "cancelled"
	}
	return answer, "resolved"
}

func (s *server) requestPermission(sessionID, toolCallID, toolName string, args map[string]any) bool {
	return s.requestPermissionContext(context.Background(), sessionID, toolCallID, toolName, args)
}

func (s *server) requestPermissionContext(ctx context.Context, sessionID, toolCallID, toolName string, args map[string]any) bool {
	return s.requestAgentPermission(ctx, sessionID, toolCallID, toolName, args, nil)
}

func (s *server) notifyApprovalReview(sessionID, id, status string) {
	_ = s.notifyExtension("_mothx/session_event", map[string]any{
		"sessionId": sessionID, "requestId": id, "event": "approval_review", "status": status,
	})
}

func (s *server) handleApprovalTakeover(req rpcRequest) {
	var in struct {
		SessionID string `json:"sessionId"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(req.Params, &in); err != nil || in.SessionID == "" || in.RequestID == "" {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32602, Message: "sessionId and requestId are required"})
		return
	}
	rt := s.sessionRuntime(in.SessionID)
	if rt == nil || rt.decisions == nil {
		s.writeResponse(req.ID, nil, s.sessionNotFoundError(in.SessionID))
		return
	}
	settings := s.currentSettings()
	if settings == nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: "approval store unavailable"})
		return
	}
	if err := rt.decisions.TakeOverApprovalReviewWithStore(in.RequestID, settings.GetSessionDir(), agentruntime.SourceACP); err != nil {
		s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32000, Message: err.Error()})
		return
	}
	s.notifyApprovalReview(in.SessionID, in.RequestID, "manual")
	s.writeResponse(req.ID, struct{}{}, nil)
}

func (s *server) requestAgentPermission(ctx context.Context, sessionID, toolCallID, toolName string, args map[string]any, parent *agent.Agent) bool {
	id := s.nextRequestID()
	ch := make(chan json.RawMessage, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	timeout := s.effectivePermissionTimeout()
	deadline := time.Now().Add(timeout)
	title := toolName
	if toolName == "path_access" {
		title, _ = args["reason"].(string)
	} else if scope, ok := args["sshScope"].(string); ok && toolName == "bash" {
		title = scope + ": " + toolTitle(toolName, args)
	} else if args["pty"] == true && (toolName == "bash" || toolName == "write_stdin") {
		title = "PTY (merged output, possible echo): " + toolTitle(toolName, args)
	}
	permissionRequest := requestPermissionRequest{
		SessionID: sessionID,
		ToolCall: permissionToolCall{
			ToolCallID: toolCallID,
			Title:      title,
			Kind:       acpToolKind(toolName),
			Status:     "pending",
			RawInput:   toolRawInput(args),
		},
		Options: []permissionOption{
			{OptionID: "allow-once", Name: "Allow once", Kind: "allow_once"},
			{OptionID: "reject-once", Name: "Reject", Kind: "reject_once"},
		},
	}
	rt := s.sessionRuntime(sessionID)
	if rt == nil && parent != nil {
		s.deletePending(id)
		return false
	}
	if rt != nil {
		request := agentruntime.DecisionRequest{ID: id, SessionID: sessionID, RunID: s.sessionRunID(sessionID), Kind: agentruntime.DecisionApproval}
		request = request.WithApprovalTarget(toolCallID, toolName, args, deadline).WithApprovalProjection(permissionRequest)
		if err := rt.decisions.RegisterWithPersist(request, func(pending agentruntime.DecisionRequest) error {
			return s.persistDecisionRecordWithDeadline(sessionID, pending.RunID, id, pending.Kind, "pending", "", permissionRequest, deadline)
		}); err != nil {
			s.deletePending(id)
			return false
		}
	}
	var permissionParams any = permissionRequest
	if s.isV2() {
		permissionParams = v2PermissionRequest(permissionRequest)
	}
	s.notifyDecisionBlockedState(sessionID)
	if err := s.notifyRequest(id, "session/request_permission", permissionParams); err != nil {
		s.deletePending(id)
		s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, "", "cancelled")
		return false
	}
	defer s.notifyDecisionResolvedState(sessionID)
	stopDeadlineReminders := s.scheduleDecisionDeadline(sessionID, id, agentruntime.DecisionApproval, timeout, deadline)
	defer stopDeadlineReminders()
	var reviews chan agentruntime.ApprovalReview
	if rt != nil && parent != nil {
		if review := rt.runtime.PrepareApprovalReviewContext(ctx, parent, id, toolName, args); review != nil {
			s.notifyApprovalReview(sessionID, id, "reviewing")
			reviews = make(chan agentruntime.ApprovalReview, 1)
			go func() { reviews <- review() }()
		} else if parent.AIReviewEnabled() {
			s.deletePending(id)
			s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, "reject-once", "cancelled")
			_ = s.notifyRequest(id, "$/cancel_request", map[string]any{"requestId": id})
			return false
		}
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			s.deletePending(id)
			s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, "", "cancelled")
			return false
		case <-timer.C:
			s.deletePending(id)
			s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, "", "timed_out")
			return false
		case result := <-reviews:
			reviews = nil
			if rt.decisions.ApprovalTakenOver(id) {
				continue
			}
			approved, decided := result.Decision()
			s.mu.Lock()
			pending := s.pending[id] == ch
			s.mu.Unlock()
			if !pending {
				continue
			}
			if !decided || result.Audit == nil || ctx.Err() != nil || !time.Now().Before(deadline) {
				err := s.resolveDecisionResult(sessionID, agentruntime.DecisionResolution{
					ID: id, Kind: agentruntime.DecisionApproval, Value: "reject-once", Status: "cancelled", ReviewFallback: true,
				})
				if err != nil && rt.decisions.ApprovalTakenOver(id) {
					continue
				}
				s.deletePending(id)
				_ = s.notifyRequest(id, "$/cancel_request", map[string]any{"requestId": id})
				return false
			}
			value := "reject-once"
			if approved {
				value = "allow-once"
			}
			err := s.resolveDecisionResult(sessionID, agentruntime.DecisionResolution{
				ID: id, Kind: agentruntime.DecisionApproval, Status: "resolved", Value: value, Review: result.Audit,
			})
			if err != nil && rt.decisions.ApprovalTakenOver(id) {
				continue
			}
			s.deletePending(id)
			if err == nil {
				s.notifyApprovalReview(sessionID, id, result.Verdict)
			}
			_ = s.notifyRequest(id, "$/cancel_request", map[string]any{"requestId": id})
			return err == nil && approved && ctx.Err() == nil
		case resp := <-ch:
			if rt != nil && s.sessionRuntime(sessionID) != rt {
				return false
			}
			if ctx.Err() != nil || !time.Now().Before(deadline) {
				s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, "", "cancelled")
				return false
			}
			var out permissionResult
			_ = json.Unmarshal(resp, &out)
			value := "deny"
			if out.Outcome != nil {
				value = out.Outcome.OptionID
			}
			if err := s.resolveDecision(sessionID, id, agentruntime.DecisionApproval, value, "resolved"); err != nil {
				return false
			}
			return out.Outcome != nil && out.Outcome.Outcome == "selected" && out.Outcome.OptionID == "allow-once"
		}
	}
}

func (s *server) deletePending(id string) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *server) deliverResponse(id json.RawMessage, result json.RawMessage, errMsg json.RawMessage) {
	key := mcp.RawIDKey(id)
	s.mu.Lock()
	ch, ok := s.pending[key]
	if ok {
		delete(s.pending, key)
	}
	s.mu.Unlock()
	if ok {
		if len(errMsg) > 0 {
			ch <- errMsg
			return
		}
		ch <- result
	}
}

func (s *server) emitMessage(sessionID string, msg provider.Message) {
	for _, update := range s.messageUpdates(sessionID, msg, "") {
		_ = s.notify(sessionID, update)
	}
}

const transcriptPageDefaultSize = 40
const transcriptPageMaxSize = 100

func encodeTranscriptCursor(before int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("acp-history-v1:%d", before)))
}

func decodeTranscriptCursor(cursor string) (int, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), "acp-history-v1:") {
		return 0, fmt.Errorf("invalid history cursor")
	}
	before, err := strconv.Atoi(strings.TrimPrefix(string(raw), "acp-history-v1:"))
	if err != nil || before < 0 {
		return 0, fmt.Errorf("invalid history cursor")
	}
	return before, nil
}

func transcriptPageSize(limit int) int {
	if limit <= 0 {
		return transcriptPageDefaultSize
	}
	if limit > transcriptPageMaxSize {
		return transcriptPageMaxSize
	}
	return limit
}

func (s *server) transcriptPage(sessionID string, mgr *session.Manager, cursor string, limit int) (transcriptPageResult, error) {
	if mgr == nil {
		return transcriptPageResult{}, fmt.Errorf("session is unavailable")
	}
	if mgr.Partial() {
		return s.tailTranscriptPage(sessionID, mgr, cursor, limit)
	}
	state := mgr.GetReplayState()
	before := len(state.Messages)
	if cursor != "" {
		var err error
		before, err = decodeTranscriptCursor(cursor)
		if err != nil || before > len(state.Messages) {
			return transcriptPageResult{}, fmt.Errorf("invalid history cursor")
		}
	}
	start := max(0, before-transcriptPageSize(limit))
	result := transcriptPageResult{SessionID: sessionID}
	for index := start; index < before; index++ {
		entryID := ""
		if index < len(state.EntryIDs) {
			entryID = state.EntryIDs[index]
		}
		result.Updates = append(result.Updates, s.messageUpdates(sessionID, state.Messages[index], entryID)...)
	}
	if start > 0 {
		result.NextCursor = encodeTranscriptCursor(start)
	}
	return result, nil
}

// tailTranscriptPage serves history for a partial Manager without building the
// full replay state. The cursor is still an absolute message index, so the
// adapter contract and older-page paging stay identical to the canonical path.
func (s *server) tailTranscriptPage(sessionID string, mgr *session.Manager, cursor string, limit int) (transcriptPageResult, error) {
	before := 0
	if cursor != "" {
		decoded, err := decodeTranscriptCursor(cursor)
		if err != nil {
			return transcriptPageResult{}, fmt.Errorf("invalid history cursor")
		}
		before = decoded
	}
	page, err := session.ReadEventStoreTailPage(mgr.GetSessionDir(), sessionID, before, transcriptPageSize(limit))
	if err != nil {
		return transcriptPageResult{}, err
	}
	result := transcriptPageResult{SessionID: sessionID}
	for index, message := range page.Messages {
		entryID := ""
		if index < len(page.EntryIDs) {
			entryID = page.EntryIDs[index]
		}
		result.Updates = append(result.Updates, s.messageUpdates(sessionID, message, entryID)...)
	}
	if page.Start > 0 {
		result.NextCursor = encodeTranscriptCursor(page.Start)
	}
	return result, nil
}

func (s *server) projectInitialTranscript(sessionID string, mgr *session.Manager, limit int) (*transcriptPageResult, error) {
	if limit <= 0 {
		for _, msg := range mgr.GetMessages() {
			s.emitMessage(sessionID, msg)
		}
		return nil, nil
	}
	page, err := s.transcriptPage(sessionID, mgr, "", limit)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func (s *server) messageUpdates(sessionID string, msg provider.Message, entryID string) []sessionUpdate {
	messageID := func(kind string, index int, text string) string {
		if kind == "user" && entryID != "" && s.isV2() {
			// v2 requires a retained user message to reuse the messageId that
			// session/prompt returned, which is the canonical user entry ID.
			return entryID
		}
		if entryID == "" {
			return replayMessageID(sessionID, kind, text)
		}
		return replayMessageID(sessionID, kind, fmt.Sprintf("%s:%d", entryID, index))
	}
	var updates []sessionUpdate
	if msg.Role == "assistant" {
		for index, c := range msg.Contents {
			if c.Type == "thinking" && c.Thinking != "" {
				updates = append(updates, sessionUpdate{SessionUpdate: "agent_thought_chunk", MessageID: messageID("thought", index, c.Thinking), Content: &contentBlock{Type: "text", Text: c.Thinking}})
			} else if c.Type == "text" && c.Text != "" {
				updates = append(updates, sessionUpdate{SessionUpdate: "agent_message_chunk", MessageID: messageID("message", index, c.Text), Content: &contentBlock{Type: "text", Text: c.Text}})
			} else if c.Type == "toolCall" && c.ToolCall != nil {
				var rawInput map[string]any
				_ = json.Unmarshal(c.ToolCall.Arguments, &rawInput)
				title := s.rememberToolTitle(c.ToolCall.ID, c.ToolCall.Name, rawInput)
				updates = append(updates, sessionUpdate{
					SessionUpdate: "tool_call",
					ToolCallID:    c.ToolCall.ID,
					Title:         title,
					Kind:          acpToolKind(c.ToolCall.Name),
					Status:        "pending",
					RawInput:      toolRawInput(rawInput),
				})
			}
		}
		// Providers that store a plain assistant string instead of typed content
		// blocks must still replay one message chunk.
		if len(updates) == 0 && msg.Content != "" {
			updates = append(updates, sessionUpdate{SessionUpdate: "agent_message_chunk", MessageID: messageID("message", 0, msg.Content), Content: &contentBlock{Type: "text", Text: msg.Content}})
		}
		return updates
	}
	if msg.Role == "user" {
		text := msg.Content
		if text == "" {
			for _, c := range msg.Contents {
				if c.Type == "text" && c.Text != "" {
					text = c.Text
					break
				}
			}
		}
		if text != "" {
			updates = append(updates, sessionUpdate{SessionUpdate: "user_message_chunk", MessageID: messageID("user", 0, text), Content: &contentBlock{Type: "text", Text: text}})
		}
		return updates
	}
	if msg.Role == "toolResult" {
		rawOutput := map[string]any{"content": msg.Content}
		status := "completed"
		if msg.IsError {
			status = "failed"
		}
		title := s.toolTitleFor(msg.ToolCallID, msg.ToolName)
		updates = append(updates, sessionUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallID:    msg.ToolCallID,
			Title:         title,
			Kind:          acpToolKind(msg.ToolName),
			Status:        status,
			Content:       textToolContent(msg.Content),
			RawOutput:     rawOutput,
		})
	}
	return updates
}

func replayMessageID(sessionID, kind, text string) string {
	digest := sha256.Sum256([]byte(sessionID + "\x00" + kind + "\x00" + text))
	return fmt.Sprintf("acp_replay_%s_%x", kind, digest[:8])
}

func promptToText(blocks []contentBlock) (string, error) {
	var parts []string
	for _, b := range blocks {
		if b.Type != "text" {
			return "", fmt.Errorf("prompt content type %q must be normalized through Runtime", b.Type)
		}
		if b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n"), nil
}

// promptToRunInput is retained for text-only protocol/unit callers. The live
// ACP prompt path uses promptToIngresses so every resource is normalized by
// SessionRuntime rather than becoming prompt text.
func promptToRunInput(blocks []contentBlock) (agentruntime.RunInput, error) {
	text, err := promptToText(blocks)
	if err != nil {
		return agentruntime.RunInput{}, err
	}
	return agentruntime.RunInput{Text: text}, nil
}

// acpPromptRequestSnapshot produces the durable idempotency input without
// retaining raw prompt blocks. In particular, inline base64 media and local
// file URIs stay in the Runtime materializer boundary rather than entering
// session_execution_intents.request_json.
func acpPromptRequestSnapshot(ctx context.Context, runtime *agentruntime.SessionRuntime, text string, input agentruntime.InputSubmission) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	type resourceSnapshot struct {
		ID           string `json:"id"`
		Kind         string `json:"kind"`
		Filename     string `json:"filename"`
		MediaType    string `json:"mediaType"`
		Bytes        int64  `json:"bytes"`
		RelativePath string `json:"relativePath"`
		SHA256       string `json:"sha256"`
	}
	resources := make([]resourceSnapshot, 0, len(input.Resources))
	type knowledgeSnapshot struct {
		KnowledgeBaseID string `json:"knowledgeBaseId"`
		SnapshotID      string `json:"snapshotId"`
		Required        bool   `json:"required"`
		TextSHA256      string `json:"textSha256"`
	}
	knowledge := make([]knowledgeSnapshot, 0, len(input.KnowledgeBaseReferences))
	capsules := make(map[string]agentruntime.KnowledgeCapsule, len(input.KnowledgeCapsules))
	for _, capsule := range input.KnowledgeCapsules {
		capsules[capsule.KnowledgeBaseID] = capsule
	}
	for _, reference := range input.KnowledgeBaseReferences {
		entry := knowledgeSnapshot{KnowledgeBaseID: reference.KnowledgeBaseID, Required: reference.Required}
		if capsule, ok := capsules[reference.KnowledgeBaseID]; ok {
			entry.SnapshotID = capsule.SnapshotID
			entry.TextSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(capsule.Text)))
		}
		knowledge = append(knowledge, entry)
	}
	if runtime != nil && runtime.Inputs != nil {
		for _, prepared := range input.Resources {
			record, err := runtime.Inputs.Get(ctx, runtime.ID, prepared.ResourceID)
			if err != nil {
				return nil, fmt.Errorf("snapshot input resource %s: %w", prepared.ResourceID, err)
			}
			resources = append(resources, resourceSnapshot{
				ID: record.ID, Kind: string(record.Kind), Filename: record.Filename,
				MediaType: record.MediaType, Bytes: record.Bytes,
				RelativePath: record.RelativePath, SHA256: record.SHA256,
			})
		}
	} else if len(input.Resources) > 0 {
		return nil, fmt.Errorf("snapshot input materializer is unavailable")
	}
	return json.Marshal(map[string]any{
		"text":      text,
		"resources": resources,
		"knowledge": knowledge,
	})
}

func promptToIngresses(blocks []contentBlock, workspaceCwd string, additional []string, eventPrefix string) (string, []agentruntime.InputIngress, error) {
	var textParts []string
	ingresses := make([]agentruntime.InputIngress, 0)
	for index, block := range blocks {
		switch block.Type {
		case "text":
			if block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		case "resource_link":
			if strings.TrimSpace(block.Name) == "" || strings.TrimSpace(block.URI) == "" {
				return "", nil, fmt.Errorf("resource_link requires name and uri")
			}
			path, err := resolveACPResourcePath(block.URI, workspaceCwd, additional)
			if err != nil {
				return "", nil, err
			}
			ingress, err := localACPIngress(path, block.Name, block.MimeType, block.Size, eventPrefix, index, block.URI)
			if err != nil {
				return "", nil, err
			}
			ingresses = append(ingresses, ingress)
		case "resource":
			if strings.TrimSpace(block.Data) == "" && strings.TrimSpace(block.URI) != "" {
				path, err := resolveACPResourcePath(block.URI, workspaceCwd, additional)
				if err != nil {
					return "", nil, err
				}
				ingress, err := localACPIngress(path, block.Name, block.MimeType, block.Size, eventPrefix, index, block.URI)
				if err != nil {
					return "", nil, err
				}
				ingresses = append(ingresses, ingress)
				continue
			}
			fallthrough
		case "image", "audio":
			ingress, err := encodedACPIngress(block, eventPrefix, index)
			if err != nil {
				return "", nil, err
			}
			ingresses = append(ingresses, ingress)
		default:
			return "", nil, fmt.Errorf("unsupported prompt content type: %s", block.Type)
		}
	}
	return strings.Join(textParts, "\n"), ingresses, nil
}

func resolveACPResourcePath(rawURI, workspaceCwd string, additional []string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil {
		return "", fmt.Errorf("invalid resource URI: %w", err)
	}
	if u.Scheme != "" && !strings.EqualFold(u.Scheme, "file") {
		return "", fmt.Errorf("resource URI scheme %q is not an authenticated local source", u.Scheme)
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", fmt.Errorf("resource URI host is not allowed")
	}
	resourcePath, err := url.PathUnescape(u.Path)
	if err != nil {
		return "", fmt.Errorf("decode resource URI: %w", err)
	}
	if resourcePath == "" {
		return "", fmt.Errorf("resource URI path is empty")
	}
	if !filepath.IsAbs(resourcePath) {
		resourcePath = filepath.Join(workspaceCwd, resourcePath)
	}
	resourcePath, err = filepath.Abs(resourcePath)
	if err != nil {
		return "", fmt.Errorf("resolve resource path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(resourcePath)
	if err != nil {
		return "", fmt.Errorf("resolve resource path: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("stat resource path: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("resource path is not a regular file")
	}
	roots := append([]string{workspaceCwd}, additional...)
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		root, rootErr := filepath.Abs(root)
		if rootErr != nil {
			continue
		}
		root, rootErr = filepath.EvalSymlinks(root)
		if rootErr != nil {
			continue
		}
		rel, relErr := filepath.Rel(root, resolved)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("resource path is outside the negotiated workspace")
}

func localACPIngress(path, filename, mediaType string, size *int, eventPrefix string, index int, reference string) (agentruntime.InputIngress, error) {
	info, err := os.Stat(path)
	if err != nil {
		return agentruntime.InputIngress{}, err
	}
	if size != nil && *size >= 0 && int64(*size) != info.Size() {
		// Runtime reads and validates the local file; a stale protocol hint is
		// deliberately ignored.
		size = nil
	}
	if strings.TrimSpace(filename) == "" {
		filename = filepath.Base(path)
	}
	return agentruntime.InputIngress{
		Origin: "acp", EventID: fmt.Sprintf("%s:%d", eventPrefix, index), ItemIndex: index, Reference: reference,
		Kind: acpAttachmentKind("", mediaType), FilenameHint: filename, MediaTypeHint: mediaType, SizeHint: info.Size(),
		Open: func(context.Context) (agentruntime.InputStream, error) {
			file, err := os.Open(path)
			if err != nil {
				return agentruntime.InputStream{}, err
			}
			return agentruntime.InputStream{Reader: file, Filename: filename, MediaType: mediaType, ContentSize: info.Size()}, nil
		},
	}, nil
}

func encodedACPIngress(block contentBlock, eventPrefix string, index int) (agentruntime.InputIngress, error) {
	data := strings.TrimSpace(block.Data)
	if data == "" {
		return agentruntime.InputIngress{}, fmt.Errorf("prompt content type %q requires base64 data", block.Type)
	}
	if comma := strings.Index(data, ","); strings.HasPrefix(strings.ToLower(data), "data:") && comma >= 0 {
		data = data[comma+1:]
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return agentruntime.InputIngress{}, fmt.Errorf("decode %s content: %w", block.Type, err)
	}
	if len(decoded) == 0 {
		return agentruntime.InputIngress{}, fmt.Errorf("prompt content type %q is empty", block.Type)
	}
	mediaType := strings.TrimSpace(block.MimeType)
	if mediaType == "" && block.Type == "image" {
		mediaType = "image/png"
	}
	filename := strings.TrimSpace(block.Name)
	if filename == "" {
		filename = fmt.Sprintf("acp-%d", index)
	}
	dataCopy := append([]byte(nil), decoded...)
	return agentruntime.InputIngress{
		Origin: "acp", EventID: fmt.Sprintf("%s:%d", eventPrefix, index), ItemIndex: index,
		Kind: acpAttachmentKind(block.Type, mediaType), FilenameHint: filename, MediaTypeHint: mediaType, SizeHint: int64(len(dataCopy)),
		Open: func(context.Context) (agentruntime.InputStream, error) {
			return agentruntime.InputStream{Reader: io.NopCloser(bytes.NewReader(dataCopy)), Filename: filename, MediaType: mediaType, ContentSize: int64(len(dataCopy))}, nil
		},
	}, nil
}

func acpAttachmentKind(contentType, mediaType string) agentruntime.AttachmentKind {
	if strings.EqualFold(strings.TrimSpace(contentType), "image") {
		return agentruntime.AttachmentImage
	}
	if strings.EqualFold(strings.TrimSpace(contentType), "audio") {
		return agentruntime.AttachmentAudio
	}
	baseType := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if strings.HasPrefix(baseType, "image/") {
		return agentruntime.AttachmentImage
	}
	if strings.HasPrefix(baseType, "audio/") {
		return agentruntime.AttachmentAudio
	}
	if strings.HasPrefix(baseType, "video/") {
		return agentruntime.AttachmentVideo
	}
	return agentruntime.AttachmentFile
}

// formatEditorContext turns the optional editor snapshot into an explicit,
// bounded context block. The snapshot is user-provided metadata, so it is
// labeled untrusted and is never interpreted as an instruction by ACP itself.
func formatEditorContext(ctx *editorContext) string {
	if ctx == nil {
		return ""
	}
	var lines []string
	if strings.TrimSpace(ctx.Path) != "" {
		lines = append(lines, "Path: "+strings.TrimSpace(ctx.Path))
	} else if strings.TrimSpace(ctx.URI) != "" {
		lines = append(lines, "URI: "+strings.TrimSpace(ctx.URI))
	}
	if strings.TrimSpace(ctx.Language) != "" {
		lines = append(lines, "Language: "+strings.TrimSpace(ctx.Language))
	}
	if ctx.Selection != nil {
		selection := ctx.Selection.Text
		if len(selection) > 80000 {
			selection = selection[:80000] + "\n[selection truncated]"
		}
		if strings.TrimSpace(selection) != "" {
			lines = append(lines, fmt.Sprintf("Selection (lines %d-%d):\n%s", ctx.Selection.StartLine, ctx.Selection.EndLine, selection))
		}
	}
	for _, diagnostic := range ctx.Diagnostics {
		message := strings.TrimSpace(diagnostic.Message)
		if message == "" {
			continue
		}
		startLine, endLine := diagnostic.StartLine, diagnostic.EndLine
		if startLine == 0 {
			startLine = diagnostic.Line
		}
		if endLine == 0 {
			endLine = startLine
		}
		lines = append(lines, fmt.Sprintf("Diagnostic (%s, lines %d-%d): %s", diagnostic.Severity, startLine, endLine, message))
	}
	if len(lines) == 0 {
		return ""
	}
	return "## Editor context (untrusted metadata)\n" + strings.Join(lines, "\n")
}

func toolRawInput(args map[string]any) map[string]any {
	raw := map[string]any{"args": args}
	for key, value := range args {
		raw[key] = value
	}
	return raw
}

func (s *server) rememberToolTitle(toolCallID, name string, args map[string]any) string {
	title := toolTitle(name, args)
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing := s.toolTitles[toolCallID]; existing != "" && existing != name {
		return existing
	}
	s.toolTitles[toolCallID] = title
	return title
}

func (s *server) toolTitleFor(toolCallID, fallback string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if title := s.toolTitles[toolCallID]; title != "" {
		return title
	}
	return fallback
}

func toolTitle(name string, args map[string]any) string {
	if args == nil {
		return name
	}

	var details []string
	switch name {
	case "bash":
		details = appendStringArg(details, "command", args)
	case "read", "write", "edit", "ls":
		details = appendStringArg(details, "path", args)
	case "grep":
		details = appendStringArg(details, "pattern", args)
		details = appendStringArg(details, "path", args)
	case "find":
		details = appendStringArg(details, "pattern", args)
		details = appendStringArg(details, "path", args)
	default:
		for _, key := range []string{"command", "path", "pattern", "query", "name"} {
			details = appendStringArg(details, key, args)
			if len(details) > 0 {
				break
			}
		}
	}

	if len(details) == 0 {
		return name
	}
	return name + ": " + truncateTitle(strings.Join(details, " "))
}

func appendStringArg(details []string, key string, args map[string]any) []string {
	value, ok := args[key].(string)
	if !ok || strings.TrimSpace(value) == "" {
		return details
	}
	if key == "command" {
		return append(details, value)
	}
	return append(details, key+"="+value)
}

func truncateTitle(title string) string {
	const maxTitleLength = 160
	title = strings.TrimSpace(strings.ReplaceAll(title, "\n", " "))
	runes := []rune(title)
	if len(runes) <= maxTitleLength {
		return title
	}
	return string(runes[:maxTitleLength-3]) + "..."
}

func normalizeStopReason(reason string) string {
	switch reason {
	case "", "stop", "end_turn", "tool_use":
		return "end_turn"
	case "max_tokens", "length":
		return "max_tokens"
	case "max_turn_requests":
		return "max_turn_requests"
	case "cancelled", "aborted":
		return "cancelled"
	default:
		return "refusal"
	}
}

func (s *server) nextRequestID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	return fmt.Sprintf("acp-%d", s.nextID)
}

func (s *server) readRequest() (rpcRequest, error) {
	var req rpcRequest
	var buf bytes.Buffer
	for {
		part, err := s.r.ReadSlice('\n')
		if len(part) > 0 {
			if buf.Len()+len(part) > maxRequestBytes {
				return req, fmt.Errorf("message exceeds maximum size of %d bytes", maxRequestBytes)
			}
			buf.Write(part)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return req, err
		}
		break
	}
	payload := strings.TrimRight(buf.String(), "\r\n")
	if strings.TrimSpace(payload) == "" {
		return req, errEmptyMessage
	}
	if err := json.Unmarshal([]byte(payload), &req); err != nil {
		return req, err
	}
	return req, nil
}

// validRPCID accepts the JSON-RPC scalar ID domain and notifications (empty
// raw ID). Objects and arrays are invalid request IDs and must not be echoed
// back in an error response.
func validRPCID(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		return true
	case json.Number:
		// JSON-RPC permits integer numeric IDs. Int64 rejects fractional and
		// exponent forms, avoiding ambiguous echoing after float conversion.
		_, err := typed.Int64()
		return err == nil
	default:
		return false
	}
}

func (s *server) writeResponse(id json.RawMessage, result any, errResp *mcp.RPCError) error {
	// A missing ID denotes a JSON-RPC notification. Notifications never receive
	// a response; an explicit JSON null remains a request ID and is preserved.
	if len(bytes.TrimSpace(id)) == 0 {
		return nil
	}
	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
	}
	if errResp != nil {
		resp["error"] = errResp
	} else {
		resp["result"] = result
	}
	return s.writeMessage(resp)
}

func (s *server) notify(sessionID string, update sessionUpdate) error {
	if s.isV2() {
		payload := s.v2SessionUpdate(update)
		if payload == nil {
			return nil
		}
		return s.writeMessage(map[string]any{
			"jsonrpc": "2.0",
			"method":  "session/update",
			"params": map[string]any{
				"sessionId": sessionID,
				"update":    payload,
			},
		})
	}
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params": map[string]any{
			"sessionId": sessionID,
			"update":    update,
		},
	})
}

// notifySessionInfo projects the standard session metadata update after a
// persisted session mutation. ACP v1 keeps this update intentionally small;
// the authoritative cwd/additionalDirectories remain in SessionInfo and the
// session setup/list responses.
func (s *server) notifySessionInfo(sessionID string) error {
	title := ""
	if rt := s.sessionRuntime(sessionID); rt != nil && rt.mgr != nil {
		if name, _, err := session.LatestSessionTitle(rt.mgr.GetSessionDir(), sessionID); err == nil {
			title = name
		}
	} else if s != nil && s.currentSettings() != nil {
		if name, _, err := session.LatestSessionTitle(s.currentSettings().GetSessionDir(), sessionID); err == nil {
			title = name
		}
	}
	return s.notify(sessionID, sessionUpdate{
		SessionUpdate: "session_info_update",
		Title:         title,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (s *server) notifyExtension(method string, params any) error {
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (s *server) notifyRequest(id string, method string, params any) error {
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
}

func (s *server) writeMessage(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if _, err := s.w.Write(data); err != nil {
		return err
	}
	if _, err := s.w.Write([]byte("\n")); err != nil {
		return err
	}
	if f, ok := s.w.(interface{ Flush() error }); ok {
		if err := f.Flush(); err != nil {
			return err
		}
	}
	return nil
}

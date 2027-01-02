package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/ansi"
	"github.com/startvibecoding/mothx-tui/editor"
	"github.com/startvibecoding/mothx-tui/renderutil"
	"github.com/startvibecoding/mothx-tui/style"
	"github.com/startvibecoding/mothx-tui/suggest"
	"github.com/startvibecoding/mothx-tui/timer"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	browserfeature "github.com/oschina/mothx/internal/browser"
	"github.com/oschina/mothx/internal/config"
	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/cron"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/provider"
	serviceruntime "github.com/oschina/mothx/internal/serve/runtime"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skillhub"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/stats"
	"github.com/oschina/mothx/internal/tools"
	composer "github.com/oschina/mothx/internal/tui/components/editor"
	"github.com/oschina/mothx/internal/tui/i18n"
	"github.com/oschina/mothx/internal/ua"
)

var (
	userStyle = style.NewStyle().
			Foreground(style.Color("86")).
			Bold(true)

	assistantStyle = style.NewStyle().
			Foreground(style.Color("15"))

	toolStyle = style.NewStyle().
			Foreground(style.Color("243")).
			Italic(true)

	toolModalStyle = style.NewStyle().
			Border(style.RoundedBorder()).
			BorderForeground(style.Color("63")).
			Padding(0, 1)

	errorStyle = style.NewStyle().
			Foreground(style.Color("196")).
			Bold(true)

	statusStyle = style.NewStyle().
			Foreground(style.Color("240"))

	thinkStyle = style.NewStyle().
			Foreground(style.Color("240")).
			Italic(true)

	// queuedPromptStyle renders the live "N queued" indicator shown while a run
	// owns the session; the item style keeps previews dimmer than the header.
	queuedPromptStyle = style.NewStyle().
				Foreground(style.Color("214")).
				Italic(true)

	queuedPromptItemStyle = style.NewStyle().
				Foreground(style.Color("245"))

	footerStyle = style.NewStyle().
			Foreground(style.Color("240")).
			BorderTop(true).
			BorderForeground(style.Color("240"))

	footerSepStyle = style.NewStyle().
			Foreground(style.Color("237"))

	footerTextStyle = style.NewStyle().
			Foreground(style.Color("240"))

	pasteMarkerStyle = style.NewStyle().
				Foreground(style.Color("214")).
				Bold(true)

	warningStyle = style.NewStyle().
			Foreground(style.Color("214")).
			Bold(true)
)

// InputEvent represents a queued input event
type InputEvent struct {
	msg     mothxui.Msg
	arrived time.Time
}

// queuedPrompt is a user submission accepted before the Runtime session exists
// or before the TUI can hand it to the shared SubmissionCoordinator. Runtime
// submissions live in pendingSubmissions instead; this type is the explicit
// pre-session/headless compatibility bridge and never owns admission.
type queuedPrompt struct {
	text      string
	resources []agentruntime.PreparedInput
}

type queuedPromptStartMsg struct{}

// tuiSessionReadyMsg reports the result of the slow first-submission session
// bootstrap. seq invalidates a result that the user aborted or superseded while
// creation was in flight.
type tuiSessionReadyMsg struct {
	seq   uint64
	sess  *session.Manager
	input string
	err   error
}

type submissionCompletedMsg struct {
	completion agentruntime.ExecutionCompletion
}

type tuiSubmissionAdmittedMsg struct {
	submission *tuiSubmission
	ctx        context.Context
	ready      chan tuiSubmissionStartResult
	echoInput  bool
}

type tuiSubmissionStartResult struct {
	events <-chan agent.Event
	done   <-chan error
	err    error
}

type toolResultStatus string

const (
	toolResultStatusRunning     toolResultStatus = "running"
	toolResultStatusCompleted   toolResultStatus = "completed"
	toolResultStatusInterrupted toolResultStatus = "interrupted"
)

// toolResult stores tool result information
type toolResult struct {
	shell          *agent.ShellView
	block          *agent.ExecutionBlock
	toolCallID     string // Unique tool call ID for precise matching
	toolName       string
	toolArgs       map[string]any // Tool call arguments
	status         toolResultStatus
	summary        string // Short summary for collapsed view
	fullContent    string // Full content for expanded view
	diff           *tools.FileDiff
	toolError      string // Stable presentation error from the tool execution
	executionState string
	msgIndex       int // Index in a.messages where this tool message lives
	expanded       string
	// groupID groups tool calls that ran in parallel (started while a sibling was
	// still running). Rows sharing a non-zero groupID render and commit as one
	// tree block; a lone row keeps its groupID but is rendered on its own.
	groupID int
}

// App is the main TUI application.
type App struct {
	provider            provider.Provider
	backgroundSubmitter serviceruntime.BackgroundSubmitter
	backgroundRuns      map[string]struct{} // run IDs awaiting terminal-state replay (RunID-attributed)
	providerName        string
	model               *provider.Model
	settings            *config.Settings
	translator          i18n.Translator
	tuiLangConfigured   i18n.ConfiguredLanguage
	tuiLangOffset       string
	tuiLangScope        string
	allow               *config.AllowConfig
	session             *session.Manager
	runtime             *agentruntime.SessionRuntime
	run                 *tuiRun
	// runFinalizeWG tracks stop+finish projections that were moved off the
	// UI update loop for aborts/resets. Quit waits for them so a run
	// terminal write cannot be lost during teardown.
	runFinalizeWG sync.WaitGroup
	registry      *tools.Registry
	// mcpRebuildPending records that MCP tools finished connecting while a run
	// was active, so the cached Agent is rebuilt on the next idle submission
	// instead of cancelling the in-flight run just to pick up the new tools.
	mcpRebuildPending bool
	sandboxInfo       string
	cwd               string
	mode              string
	thinkingLevel     provider.ThinkingLevel
	extraContext      string
	ruleContent       string
	skillsMgr         *skills.Manager
	skillHub          *skillhub.Service

	// Skills state: base extraContext (without skill content) is retained only
	// for the pre-Runtime window. Once a SessionRuntime exists, it owns the
	// active skill set and the composed ExtraContext; activeSkills here is a
	// projection used to seed the panel and does not store skill text.
	baseExtraContext string          // pre-session extraContext without skill content
	activeSkills     map[string]bool // active skill names (Runtime projection or pre-session draft)

	// UI Components
	// The composer navigates wrapped rows before falling back to history.
	input      composer.Model
	imeCursor  cursorTarget
	authInput  editor.Model
	envInput   editor.Model
	modelInput editor.Model
	suggest    suggest.Model
	timer      timer.Model

	// State
	messages            []string
	hiddenEventIdx      map[int]bool // full-only event rows hidden by compact mode
	auth                authDialogState
	authFetchGeneration int // invalidates in-flight online-model discovery results
	providerOAuth       oauthFlow
	oauthOpenBrowser    func(string) bool
	envDialog           envDialogState
	thinkDialog         thinkDialogState
	// thinkPersistScope is the settings scope a chained /think confirmation
	// persists its level to. Empty means in-process only (the /model chain and
	// the standalone /think command).
	thinkPersistScope  string
	defaultModelDialog defaultModelDialogState
	sessionsDialog     sessionsDialogState
	sessionsDialogSeq  uint64       // invalidates in-flight session dialog loads
	toolResults        []toolResult // Store tool results for expansion
	toolGroupSeq       int          // monotonic id source for parallel tool-call groups
	isThinking         bool
	// preparingSession marks the first submission of a session whose creation is
	// running off the UI update loop. The live view stays in the waiting
	// state and later submissions queue locally until the Runtime can admit them.
	preparingSession bool
	sessionPrepSeq   uint64
	// spinnerLoopActive prevents a second spinner tick chain when a prompt first
	// waits for session creation and then transitions into the agent run.
	spinnerLoopActive      bool
	manualCompactionActive bool
	compactingContext      bool
	pendingAbortReason     string
	queuedPrompts          []queuedPrompt
	// pendingSubmissions is the adapter projection of Runtime-owned submission
	// handles. It is not a scheduler: the shared SubmissionCoordinator admits
	// the next item, and only this projection decides how the waiting rows render.
	pendingSubmissions []*tuiSubmission
	// sendHook lets headless tests receive asynchronous submission projections
	// without a running MothX UI Program. Production leaves it unset and uses
	// program.Send through notifyAsync.
	sendHook func(mothxui.Msg)
	// runTerminalHandled marks that the current run's canonical terminal event
	// (EventRunFinished) was processed, so legacy EventDone/EventError that
	// follow it are not handled twice.
	runTerminalHandled bool
	agent              *agent.Agent
	eventCh            <-chan agent.Event
	// mailboxWakeProjection marks the single UI update that is
	// rendering a Runtime-owned automatic continuation. Its terminal facts are
	// already persisted by the Runtime, so the adapter must not write a second
	// terminal transition or subscribe the projection to the foreground stream.
	mailboxWakeProjection bool
	width                 int
	height                int
	ready                 bool

	// Paste markers storage
	pasteCounter int
	pastes       map[int]string

	clipboardImageSaver   ClipboardImageSaver
	clipboardImageSource  ClipboardImageSource
	fileOpener            FileOpener
	lastPastedImagePath   string
	pendingInputResources []agentruntime.PreparedInput
	// preparingInputResources belongs to the first prompt of a session whose
	// bootstrap is still in flight. Keeping it separate prevents a later prompt
	// typed during that window from stealing the first prompt's attachments.
	preparingInputResources []agentruntime.PreparedInput

	// Input queue for batching
	inputQueue           []InputEvent
	inputQueueMu         sync.Mutex
	inputQueueTickActive bool
	inputQueueTickID     uint64
	lastInputTime        time.Time
	// lastInputEventTime is the arrival of the most recent input event. Unlike
	// lastInputTime it survives a flush, so a deferred Enter can still tell
	// whether it belongs to the burst that produced the text before it.
	lastInputEventTime time.Time
	// inputQueueTickLate is the worst lateness of an input-queue tick since the
	// last flush. A late tick means the update loop stalled while key events
	// piled up, so their arrival times are processing times instead of terminal
	// times and can no longer separate a paste burst from typing.
	inputQueueTickLate time.Duration
	inputDelay         time.Duration

	// The UI loop owns these blocks until they enter terminal scrollback.
	liveContent string
	printQueue  []string
	printDone   chan struct{}
	// shutdownTimedOut marks an abnormal shutdown: a finalization write may
	// still be in flight, so the main process must not close databases or spawn
	// a reload child on top of it.
	shutdownTimedOut bool
	shuttingDown     bool
	shutdownComplete bool

	// Initial message to display
	initialMessage string

	// Auto-open auth dialog on startup (e.g. when settings.json was just created)
	autoOpenAuthDialog bool

	// Tool output modal
	toolModalOpen         bool
	toolModalOffset       int
	toolModalPinnedBottom bool
	toolModalActive       int
	toolModalCacheValid   bool
	toolModalCacheActive  int
	toolModalCacheVersion int
	toolModalCacheWidth   int
	toolModalVersion      int
	toolModalCacheLines   []string
	// Per-block wrapped-line caches keep a streaming delta from re-wrapping the
	// whole detail transcript; blocks are content-addressed, so an unchanged
	// block is reused as-is.
	toolModalBlockCache    map[int]*toolModalBlockCache
	toolModalAgentBlock    *toolModalBlockCache
	toolModalFallbackBlock *toolModalBlockCache
	toolModalLineHint      int
	// toolModalResultIndex maps a transcript message index to the tool result
	// rendered in its place.
	toolModalResultIndexCache   map[int]int
	toolModalResultIndexVersion int
	toolModalResultIndexLen     int
	toolModalTargetsCache       []toolModalTarget
	toolModalTargetsVersion     int
	toolModalTargetsOrderLen    int

	// SkillHub marketplace overlay.
	skillHubOpen           bool
	skillHubMarket         skillhub.Market
	skillHubView           skillHubView
	skillHubScope          string
	skillHubQuery          string
	skillHubSearchFocused  bool
	skillHubResults        []skillhub.SkillSummary
	skillHubSelected       int
	skillHubPage           int
	skillHubTotal          int64
	skillHubCursor         string
	skillHubNextCursor     string
	skillHubCursorHistory  []string
	skillHubCategories     []skillhub.Category
	skillHubCategory       string
	skillHubSort           string
	skillHubDetail         *skillhub.SkillDetail
	skillHubDetailExpanded bool
	skillHubDetailScroll   int
	skillHubLoading        bool
	skillHubInstalling     bool
	skillHubMessage        string

	// Skill manager overlay: the merged /skills + /skill panel. Space toggles a
	// skill's activation; Enter applies the pending set through the Runtime-owned
	// activation path (SessionRuntime.ActiveSkills/ExtraContext + resetAgent).
	skillMgrOpen     bool
	skillMgrItems    []*skills.Skill
	skillMgrCursor   int
	skillMgrSelected map[string]bool
	skillMgrLocked   map[string]bool
	skillMgrMessage  string

	// MCP manager is the sole TUI surface for editing mcp.json. It deliberately
	// changes configuration only; Runtime-owned MCP clients are refreshed on the
	// next /reload rather than being mutated behind an active session.
	mcpMgr mcpMgrState

	// /btw side-question floating layer
	btwOpen       bool
	btwActive     bool   // a /btw sub-agent is currently running
	btwQuestion   string // the side question being answered
	btwAnswer     string // accumulated answer text (raw)
	btwThink      string // latest think summary (raw, tail-truncated)
	btwErr        error  // error if the side query failed
	btwScroll     int    // scroll offset within the overlay
	btwEventCh    <-chan agent.Event
	btwCancel     context.CancelFunc
	btwGeneration uint64

	// /btw streaming render optimization (mirrors main-agent assistant rendering):
	// accumulate deltas with a Builder, render markdown via a dedicated streaming
	// renderer, and cache the wrapped output so View does not re-wrap every frame.
	btwAnswerBuilder *strings.Builder
	btwThinkBuilder  *strings.Builder
	btwRenderer      *renderutil.MarkdownRenderer
	btwRendered      string // cached rendered+wrapped answer body
	btwRenderWidth   int    // width the cache was built for
	btwAnswerDirty   bool   // answer changed since last render

	// /stats server and overlay state.
	statsServer        *stats.Server
	statsServerDB      *stats.DB
	statsServerURL     string
	statsOverlayOpen   bool
	statsOverlayLines  []string
	statsOverlayScroll int

	// Compact event display mode. The default transcript is intentionally
	// concise; Ctrl+G switches to the complete event projection.
	compactMode bool

	// Context usage
	contextUsage *ctxpkg.ContextUsage
	currentPlan  *tools.TaskPlan

	// Cache usage tracking (cumulative)
	totalInputTokens int
	totalCacheRead   int
	totalCacheWrite  int
	totalCostUSD     float64
	latestUsage      *provider.Usage

	// Enable Supervisor Mode (ESM)
	esmStore           *esm.Store
	esmStoreDir        string
	esmToolsRegistered bool
	esmFooter          string
	esmMu              sync.Mutex
	esmRunSeq          int64
	esmSteering        *esm.SteeringSource
	esmRunTracked      bool
	esmRunSessionID    string
	esmRunID           string
	esmActiveAgentID   agentpkg.AgentID
	// esmRunCancel cancels the supervisor-run context. Background-context
	// supervisors kept spawning roles after an abort because nothing owned their
	// lifetime; the App now does.
	esmRunCancel      context.CancelFunc
	esmRunTokens      int64
	esmSupervisorRun  bool
	esmRoleRunner     esmRoleRunner
	esmPanelOpen      bool
	esmPanelScroll    int
	esmPanelObjective *esm.Objective
	esmPanelErr       error

	// Spinner state
	spinnerIndex int
	title        terminalTitle
	// Task-notification hooks are nil in production; tests inject deterministic
	// system-command lookup/execution and fallback capture.
	taskNotificationLookup   func(taskNotificationMessage) (taskNotificationCommand, bool)
	taskNotificationRun      func(context.Context, taskNotificationCommand) error
	taskNotificationFallback func(taskNotificationMessage)
	requestStart             time.Time
	lastDuration             time.Duration
	// Live output throughput projected in the status bar while a run streams.
	streamRate tokenRateTracker

	// Session history
	sessionMu          sync.Mutex
	historyLoaded      bool
	agentHistoryLoaded bool

	// Prompt input history
	inputHistory         []string
	inputHistoryBrowsing bool
	inputHistoryIndex    int
	inputHistoryDraft    string

	// Render throttling
	lastRender     time.Time
	renderPending  bool
	renderMu       sync.Mutex
	renderInterval time.Duration

	// Approval state
	waitingForApproval bool
	pendingApprovalID  string
	currentApproval    pendingApproval
	currentApprovalIdx int
	approvalCursor     int
	approvalQueue      []pendingApproval

	// Question state
	waitingForQuestion  bool
	questionCustomInput bool // awaiting free-text answer for the custom-input option
	pendingQuestionID   string
	currentQuestion     pendingQuestion
	questionQueue       []pendingQuestion

	// Subagent state
	multiAgent          bool
	workflows           bool
	browserEnabled      bool
	browserSkillInBase  bool
	browserSkillContext string
	activeAgent         agentpkg.AgentID
	agentMgr            *agent.AgentManager
	agentActivities     map[agentpkg.AgentID]*agentActivity
	agentActivityOrder  []agentpkg.AgentID

	// Cron state
	cronStore cron.CronStore
	scheduler *cron.Scheduler

	// Current streaming message indices (-1 = none)
	currentAssistantIdx int
	currentThinkIdx     int
	liveAssistant       liveStreamFrame
	liveThinking        liveStreamFrame
	printedMessageIdx   map[int]bool
	thinkRaw            map[int]string // message index -> raw thinking content

	// Markdown rendering for assistant messages
	mdRenderer        *renderutil.MarkdownRenderer
	assistantRaw      map[int]string // message index -> raw markdown content
	assistantBuilders map[int]*strings.Builder
	assistantRendered map[int]string // message index -> styled and wrapped content
	assistantDirty    map[int]bool   // message index -> needs re-render
	thinkBuilders     map[int]*strings.Builder

	// MothX UI program used to marshal deferred renders back onto the UI goroutine.
	program *mothxui.Program

	// External TUI-only status line state.
	statusLineOutput       string
	statusLineLastError    string
	statusLineInFlight     bool
	statusLineLastSuccess  string
	statusLineLastAttempt  string
	statusLinePending      *statusLineRequest
	statusLineIntervalInit bool
	statusLineGeneration   uint64
	statusLineCancel       context.CancelFunc

	// reloadRequested is set by /reload to ask main to re-exec the process after
	// the TUI exits, giving a clean "fresh process" with a brand-new session.
	reloadRequested bool
}

// ReloadRequested reports whether the user asked to reload via /reload.
func (a *App) ReloadRequested() bool { return a.reloadRequested }

// SetBackgroundSubmitter connects the TUI to the serve-owned durable
// Responses coordinator. Standalone TUI runs leave it unset and use the
// provider's synchronous availability fallback.
func (a *App) SetBackgroundSubmitter(submitter serviceruntime.BackgroundSubmitter) {
	a.backgroundSubmitter = submitter
	if submitter != nil {
		a.trackExistingBackgroundRuns()
		if a.program != nil && len(a.backgroundRuns) > 0 {
			a.program.Send(backgroundRunPollMsg(time.Now()))
		}
	}
}

// SetBrowserEnabled records browser-tool startup state. skillInBase is true
// when the browser skill context has already been included in baseExtraContext.
func (a *App) SetBrowserEnabled(enabled bool, skillInBase bool) {
	a.browserEnabled = enabled
	a.browserSkillInBase = skillInBase
	a.browserSkillContext = ""
	if enabled && a.skillsMgr != nil {
		a.browserSkillContext = a.skillsMgr.BuildSkillContext(browserfeature.SkillName)
	}
	// Before the first session there is no Runtime to own resource assembly, so
	// keep the pre-session context coherent locally.
	if a.runtime == nil {
		a.composePreSessionExtraContext()
	}
}

// pendingApproval holds a queued approval request.
type pendingApproval struct {
	shell      *agent.ShellView
	reviewing  bool
	agentID    agentpkg.AgentID
	approvalID string
	toolName   string
	args       map[string]any
}

// pendingQuestion holds a queued question request.
type pendingQuestion struct {
	questionID string
	question   string
	options    []string
	context    string
}

type statusLineRequest struct {
	hash       string
	force      bool
	payload    []byte
	width      int
	generation uint64
	sessionID  string
	workingDir string
}

// NewApp creates a new TUI application.
func NewApp(p provider.Provider, model *provider.Model, settings *config.Settings, sess *session.Manager, registry *tools.Registry, sandboxInfo string, extraContext string, ruleContent string, skillsMgr *skills.Manager, initialMode string, multiAgent bool, agentMgr *agent.AgentManager, cronStore cron.CronStore, scheduler *cron.Scheduler) *App {
	return NewAppWithWorkflows(p, model, settings, sess, registry, sandboxInfo, extraContext, ruleContent, skillsMgr, initialMode, multiAgent, false, agentMgr, cronStore, scheduler)
}

func NewAppWithWorkflows(p provider.Provider, model *provider.Model, settings *config.Settings, sess *session.Manager, registry *tools.Registry, sandboxInfo string, extraContext string, ruleContent string, skillsMgr *skills.Manager, initialMode string, multiAgent bool, workflows bool, agentMgr *agent.AgentManager, cronStore cron.CronStore, scheduler *cron.Scheduler) *App {
	return NewAppWithWorkflowsAndAllow(p, model, settings, sess, registry, sandboxInfo, extraContext, ruleContent, skillsMgr, initialMode, multiAgent, workflows, agentMgr, cronStore, scheduler, "", config.LoadAllow())
}

// NewAppWithWorkflowsAndAllow creates a new TUI application. providerKey is the
// user-configured settings.json provider key (e.g. "xiaomi", "doubao"); when
// empty the resolved vendor name from p.Name() is used as a fallback.
func NewAppWithWorkflowsAndAllow(p provider.Provider, model *provider.Model, settings *config.Settings, sess *session.Manager, registry *tools.Registry, sandboxInfo string, extraContext string, ruleContent string, skillsMgr *skills.Manager, initialMode string, multiAgent bool, workflows bool, agentMgr *agent.AgentManager, cronStore cron.CronStore, scheduler *cron.Scheduler, providerKey string, allow *config.AllowConfig) *App {
	if settings == nil {
		settings = config.DefaultSettings()
	}
	configured, valid := i18n.ParseConfigured(settings.TUILang)
	if !valid {
		fmt.Fprintf(os.Stderr, "Warning: invalid tuilang %q; using auto\n", settings.TUILang)
	}
	now := time.Now()
	translator := i18n.New(i18n.Resolve(configured, now, time.Local))
	input := composer.New(80).SetPlaceholder(translator.Text(i18n.MsgInputPlaceholder)).SetMaxLines(5)

	// Determine initial mode: use provided mode, fall back to settings default
	mode := initialMode
	if mode == "" {
		mode = settings.DefaultMode
	}
	if mode == "" {
		mode = config.DefaultExecutionMode
	}
	thinkingLevel := provider.ThinkingLevel(settings.DefaultThinkingLevel)
	if thinkingLevel == "" {
		thinkingLevel = provider.ThinkingMedium
	}
	if allow == nil {
		allow = config.LoadAllow()
	}

	providerName := providerKey
	if providerName == "" {
		providerName = safeProviderName(p)
	}
	globalSkillsDir := ""
	officialSkillHandles := []string{config.DefaultSkillHubOfficialHandle}
	if settings != nil {
		globalSkillsDir = settings.GetGlobalSkillsDir()
		if len(settings.SkillHub.OfficialHandles) > 0 {
			officialSkillHandles = settings.SkillHub.OfficialHandles
		}
	}

	app := &App{
		provider:          p,
		providerName:      providerName,
		model:             model,
		settings:          settings,
		translator:        translator,
		tuiLangConfigured: configured,
		tuiLangOffset:     i18n.UTCOffset(now, time.Local),
		tuiLangScope:      configuredTUILangScope(),
		allow:             allow,
		session:           sess,
		registry:          registry,
		sandboxInfo:       sandboxInfo,
		cwd:               currentWorkingDir(sess),
		mode:              mode,
		thinkingLevel:     thinkingLevel,
		extraContext:      extraContext,
		ruleContent:       ruleContent,
		baseExtraContext:  extraContext,
		activeSkills:      make(map[string]bool),
		skillsMgr:         skillsMgr,
		skillHub: skillhub.NewServiceForWorkDir(globalSkillsDir, currentWorkingDir(sess), officialSkillHandles, skillhub.ClientsForSettings(func() config.SkillHubSettings {
			if settings == nil {
				return config.SkillHubSettings{}
			}
			return settings.SkillHub
		}())...),
		input:               input,
		authInput:           editor.New(80).SetPlaceholder("").SetMaxLines(3),
		suggest:             suggest.New(80).SetItems(commandSuggestionItems(translator)),
		timer:               timer.NewWithInterval(time.Second),
		printQueue:          make([]string, 0, 256),
		pastes:              make(map[int]string),
		fileOpener:          systemFileOpener{},
		inputQueue:          make([]InputEvent, 0, 100),
		inputDelay:          16 * time.Millisecond, // quiet window for an ambiguous Enter
		renderInterval:      16 * time.Millisecond, // ~60fps
		currentAssistantIdx: -1,
		currentThinkIdx:     -1,
		currentApprovalIdx:  -1,
		compactMode:         true,
		printedMessageIdx:   make(map[int]bool),
		hiddenEventIdx:      make(map[int]bool),
		thinkRaw:            make(map[int]string),
		thinkBuilders:       make(map[int]*strings.Builder),
		assistantRaw:        make(map[int]string),
		assistantBuilders:   make(map[int]*strings.Builder),
		assistantRendered:   make(map[int]string),
		assistantDirty:      make(map[int]bool),
		multiAgent:          multiAgent,
		workflows:           workflows,
		agentMgr:            agentMgr,
		agentActivities:     make(map[agentpkg.AgentID]*agentActivity),
		cronStore:           cronStore,
		scheduler:           scheduler,
	}

	app.configureMarkdownRenderer()

	return app
}

// SetInitialMessage sets an initial message to display when the TUI starts.
func (a *App) SetInitialMessage(msg string) {
	a.initialMessage = msg
}

// SetAutoOpenAuthDialog tells the TUI to open the /auth dialog automatically
// on startup. This is used when settings.json was just created.
func (a *App) SetAutoOpenAuthDialog(v bool) {
	a.autoOpenAuthDialog = v
}

// SetProgram stores the MothX UI program used for deferred UI updates.
func (a *App) SetProgram(p *mothxui.Program) {
	a.program = p
	a.enableMailboxWake()
	a.printDone = make(chan struct{})
}

var _ mothxui.ScrollbackModel = (*App)(nil)

// DrainScrollback lets MothX UI commit completed blocks and the replacement
// view in one write. The renderer calls it on the UI loop before View.
func (a *App) DrainScrollback() string {
	text := strings.Join(a.printQueue, "\n")
	clear(a.printQueue)
	a.printQueue = a.printQueue[:0]
	return text
}

// After Run the last frame has been flushed, including on EOF and signals.
// Bound the final terminal write so a blocked output cannot hang shutdown.
func (a *App) drainFinalScrollback() {
	if a.printDone == nil {
		return
	}
	done := a.printDone
	if len(a.printQueue) == 0 {
		close(done)
		return
	}
	text := a.DrainScrollback()
	program := a.program
	go func() {
		defer close(done)
		program.Println(text)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		a.shutdownTimedOut = true
	}
}

// LoadHistoryMessages loads messages from session history into TUI display.
func (a *App) LoadHistoryMessages() {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()

	if a.session == nil {
		return
	}

	historyMessages := a.session.GetMessages()
	if len(historyMessages) == 0 {
		return
	}

	a.historyLoaded = true

	// Display history messages in TUI
	pending := make(map[string]json.RawMessage)
	for _, msg := range historyMessages {
		switch msg.Role {
		case "user":
			clear(pending)
			if msg.SystemInjected {
				continue
			}
			a.messages = append(a.messages, userStyle.Render(a.translator.Text(i18n.MsgYouPrefix))+msg.Content)
		case "assistant":
			clear(pending)
			for _, block := range msg.Contents {
				if call := block.ToolCall; call != nil && call.Name == "bash" && call.ID != "" {
					pending[call.ID] = call.Arguments
				}
			}
			// Extract text content from assistant message
			var textContent string
			if msg.Content != "" {
				textContent = msg.Content
			} else if len(msg.Contents) > 0 {
				for _, block := range msg.Contents {
					if block.Type == "text" && block.Text != "" {
						textContent += block.Text
					}
				}
			}
			if textContent != "" {
				idx := len(a.messages)
				a.messages = append(a.messages, "")
				a.assistantRaw[idx] = textContent
				a.assistantDirty[idx] = true
			}
		case "toolResult":
			if args, ok := pending[msg.ToolCallID]; ok && msg.ToolName == "bash" {
				delete(pending, msg.ToolCallID)
				a.appendHistoricalShell(args, msg)
			}
		}
	}
}

// Match calls only within their saved batch. Historical IDs must never absorb
// events from a new run, even when a provider reuses its call IDs.
func (a *App) appendHistoricalShell(args json.RawMessage, msg provider.Message) {
	entry := toolResult{toolName: msg.ToolName, status: toolResultStatusCompleted, msgIndex: len(a.messages),
		block: agent.RecordedExecutionBlock(msg), fullContent: msg.Content}
	if json.Unmarshal(args, &entry.toolArgs) != nil {
		return
	}
	if entry.fullContent == "" {
		for _, part := range msg.Contents {
			if part.Type == "text" {
				entry.fullContent += part.Text
			}
		}
	}
	if msg.IsError {
		entry.executionState = "failed"
	}
	if msg.ShellDialect != "" {
		view := agentruntime.ShellDisplay(strings.TrimSpace(bashCommand(entry)), msg.ShellDialect)
		entry.shell = &view
	}
	entry.summary = a.summarizeToolResult(msg.ToolName, entry.fullContent, nil, entry.toolError)
	a.toolResults = append(a.toolResults, entry)
	a.messages = append(a.messages, a.renderToolResult(entry))
}

// computeContextUsage estimates context usage from the current session's
// messages and the active model. Returns nil when usage cannot be computed
// (no model, no context window, or no session/messages).
func (a *App) computeContextUsage() *ctxpkg.ContextUsage {
	if a.model == nil || a.model.ContextWindow <= 0 || a.session == nil {
		return nil
	}
	messages := a.session.GetMessages()
	if len(messages) == 0 {
		return nil
	}
	compactionSettings := agent.CompactionSettingsFromConfig(a.settings.Compaction)
	estimator := ctxpkg.ResolveTokenEstimator(compactionSettings, a.model)
	usage := ctxpkg.MeasureRequest(messages, estimator, 0, a.model.ContextWindow).ContextUsage
	return &usage
}

// SetWindowSize also lays out the header and history before MothX UI delivers
// its first WindowSizeMsg. Some terminals cannot report their size at startup.
func (a *App) SetWindowSize(width, height int) {
	if width <= 0 || height <= 0 {
		width, height = 80, 24
	}
	oldWidth := a.width
	a.width, a.height, a.ready = width, height, true
	a.input = a.input.SetWidth(width)
	a.authInput = a.authInput.SetWidth(width - 8)
	a.suggest = a.suggest.SetWidth(width - 2)
	if oldWidth != width {
		a.configureMarkdownRenderer()
		a.markAssistantRenderedDirty()
		a.invalidateToolModalCache()
	}
}

// Init implements mothxui.Model.
func (a *App) Init() mothxui.Cmd {
	a.title = newTerminalTitle()
	var cmds []mothxui.Cmd

	// Render header as first message (use width 80 as default before WindowSizeMsg)
	headerW := a.width
	if headerW <= 0 {
		headerW = 80
	}
	providerName := ""
	modelName := "unknown"
	if a.model != nil {
		providerName = a.model.Provider
		modelName = a.model.Name
	}
	cwd := a.currentCwd()
	header := renderHeader(headerW, ua.Version, providerName, modelName, cwd)
	if header != "" {
		a.messages = append(a.messages, header)
	}

	// Show initial message if set
	if a.initialMessage != "" {
		a.messages = append(a.messages, statusStyle.Render(a.initialMessage))
	}

	// Load history messages from session
	a.LoadHistoryMessages()
	a.trackExistingBackgroundRuns()
	a.updateViewportContent()
	for idx := range a.messages {
		a.printMessageOnce(idx)
	}

	if inputCmd := a.input.Init(); inputCmd != nil {
		cmds = append(cmds, inputCmd)
	}

	if a.autoOpenAuthDialog {
		a.openAuthDialog()
	}
	if a.backgroundSubmitter != nil && len(a.backgroundRuns) > 0 {
		cmds = append(cmds, a.backgroundRunPoll())
	}

	// Configured MCP servers are connected in the background for the interactive
	// TUI (a deferred build skipped them), so a slow server cannot freeze the UI.
	if cmd := a.deferredMCPCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}

	return mothxui.Batch(cmds...)
}

func currentWorkingDir(sess *session.Manager) string {
	if sess != nil && sess.GetHeader() != nil && sess.GetHeader().Cwd != "" {
		return sess.GetHeader().Cwd
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		return cwd
	}
	return "."
}

func (a *App) currentCwd() string {
	if a.session != nil && a.session.GetHeader() != nil && a.session.GetHeader().Cwd != "" {
		return a.session.GetHeader().Cwd
	}
	if a.cwd != "" {
		return a.cwd
	}
	return "."
}

// isAgentActive returns true when the agent is actively working — thinking or
// waiting for approval. Tool execution is covered by isThinking while the
// request is active; do not infer activity from historical tool entries,
// because an aborted stream can leave a running entry until its late event is
// drained.
func (a *App) isAgentActive() bool {
	return a.isThinking || a.preparingSession || a.waitingForApproval
}

func (a *App) tick(delay time.Duration, fn func(time.Time) mothxui.Msg) mothxui.Cmd {
	if a.program == nil {
		return mothxui.Tick(delay, fn)
	}
	return mothxui.TickContext(a.program.Context(), delay, fn)
}

func (a *App) processInputQueue(delay time.Duration) mothxui.Cmd {
	a.inputQueueTickID++
	id := a.inputQueueTickID
	return a.tick(delay, func(t time.Time) mothxui.Msg {
		return inputQueueTickMsg{id: id, at: t}
	})
}

// inputQueueTickMsg is sent when the input queue should be processed
type inputQueueTickMsg struct {
	id uint64
	at time.Time
}

// spinnerTickMsg is sent to update the spinner animation
type spinnerTickMsg time.Time

// Spinner characters for the thinking animation
var spinnerChars = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerInterval = 100 * time.Millisecond
const mouseWheelScrollLines = 3
const editBatchWindow = 4 * time.Millisecond
const splitPasteIdleDelay = 120 * time.Millisecond

// splitPasteBurstGap bounds the gap between two events of one pasted burst. A
// terminal delivers a paste in one or more back-to-back writes, so the key
// events of a split paste reach the input queue microseconds apart. A user who
// presses Enter and keeps typing never types that fast, and coalescing those
// keys into a paste would swallow the Enter and append the text that follows
// to the still-unsubmitted input as a pasted newline.
const splitPasteBurstGap = 30 * time.Millisecond

var splitPasteCoalescingEnabled = func() bool {
	return true
}

// tickSpinner returns a command that updates the spinner
func (a *App) tickSpinner() mothxui.Cmd {
	if a.spinnerLoopActive {
		return nil
	}
	a.spinnerLoopActive = true
	return a.tick(spinnerInterval, func(t time.Time) mothxui.Msg {
		return spinnerTickMsg(t)
	})
}

// Update implements mothxui.Model.
func (a *App) Update(msg mothxui.Msg) (mothxui.Model, mothxui.Cmd) {
	if a.shuttingDown {
		return a, nil
	}
	defer a.refreshTerminalTitle()
	var cmds []mothxui.Cmd

	switch msg := msg.(type) {
	case mothxui.WindowSizeMsg:
		oldSkillHubPageSize := a.skillHubPageSize()
		a.SetWindowSize(msg.Width, msg.Height)
		a.updateViewportContent()
		if a.skillHubOpen && oldSkillHubPageSize != a.skillHubPageSize() {
			a.resetSkillHubPaging()
			if cmd := a.loadSkillHub(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		if a.statusLineEnabled() {
			if !a.statusLineIntervalInit {
				a.statusLineIntervalInit = true
				if cmd := a.tickStatusLine(); cmd != nil {
					cmds = append(cmds, cmd)
				}
			}
			a.requestStatusLineRefresh(true)
		}
		return a, mothxui.Batch(cmds...)

	case inputQueueTickMsg:
		a.inputQueueMu.Lock()
		// Tab, Esc or a paste can finish a batch before its timer fires.
		if !a.inputQueueTickActive || msg.id != a.inputQueueTickID {
			a.inputQueueMu.Unlock()
			return a, nil
		}
		now := time.Now()
		if late := now.Sub(msg.at); late > a.inputQueueTickLate {
			a.inputQueueTickLate = late
		}
		if wait := a.inputQueueWaitLocked(now); wait > 0 {
			cmd := a.processInputQueue(wait)
			a.inputQueueMu.Unlock()
			return a, cmd
		}
		a.inputQueueMu.Unlock()
		return a, a.flushInputQueue()

	case spinnerTickMsg:
		// Update timed UI affordances while the agent is active or user input is pending.
		a.spinnerLoopActive = false
		if a.isAgentActive() || a.waitingForQuestion {
			a.spinnerIndex = (a.spinnerIndex + 1) % len(spinnerChars)
			cmds = append(cmds, a.tickSpinner())
		}
		return a, mothxui.Batch(cmds...)

	case backgroundRunPollMsg:
		a.pollBackgroundRuns()
		if len(a.backgroundRuns) > 0 {
			cmds = append(cmds, a.backgroundRunPoll())
		}
		return a, mothxui.Batch(cmds...)

	case timer.TickMsg, timer.StartStopMsg, timer.ResetMsg:
		var timerCmd mothxui.Cmd
		a.timer, timerCmd = a.timer.Update(msg)
		if timerCmd != nil {
			cmds = append(cmds, timerCmd)
		}
		return a, mothxui.Batch(cmds...)

	case renderRequestMsg:
		// Trailing throttled renders land here so the status line refresh runs
		// on the UI loop instead of scheduleRender's timer goroutine.
		a.requestStatusLineRefresh(false)
		a.updateViewportContent()
		return a, nil

	case updateNoticeMsg:
		a.addCommandStatus(string(msg))
		a.updateViewportContent()
		return a, nil

	case sessionsDialogLoadedMsg:
		a.handleSessionsDialogLoaded(msg)
		return a, nil

	case noticeMsg:
		a.addCommandStatus(string(msg))
		a.updateViewportContent()
		return a, nil

	case taskNotificationFallbackMsg:
		a.writeTerminalTaskNotification(msg.message)
		return a, nil

	case backgroundSubmittedMsg:
		if msg.Err != nil {
			a.runtime.DiscardInput(context.Background(), msg.Submission)
			a.addMessage(errorStyle.Render(a.translator.Text(i18n.MsgBackgroundStartFailed)) + activityFailureMessage(msg.Err))
			return a, nil
		}
		if msg.Input != "" {
			a.addMessage(userStyle.Render(a.translator.Text(i18n.MsgYouPrefix)) + msg.Input)
		}
		if a.backgroundRuns == nil {
			a.backgroundRuns = make(map[string]struct{})
		}
		if msg.RunID != "" {
			a.backgroundRuns[msg.RunID] = struct{}{}
		}
		a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgBackgroundSubmitted, msg.RunID)))
		a.scheduleRender()
		return a, a.backgroundRunPoll()

	case backgroundProgressMsg:
		if strings.TrimSpace(msg.Text) != "" {
			a.addMessage(statusStyle.Render(msg.Text))
			a.scheduleRender()
		}
		return a, nil

	case mcpConnectReadyMsg:
		return a, a.handleMCPConnectReady(msg)

	case statusLineRenderedMsg:
		return a, a.handleStatusLineRendered(msg)

	case statusLineTickMsg:
		if a.statusLineEnabled() {
			a.requestStatusLineRefresh(true)
			if cmd := a.tickStatusLine(); cmd != nil {
				return a, cmd
			}
		}
		return a, nil

	case mothxui.MouseMsg:
		return a, a.handleMouse(msg)

	case mothxui.KeyMsg:
		if handled, cmd := a.handleApprovalReviewTakeoverKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleApprovalKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleSessionsKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleDefaultModelKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleThinkKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleEnvKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleMCPMgrKey(msg); handled {
			return a, cmd
		}
		if handled, cmd := a.handleAuthKey(msg); handled {
			return a, cmd
		}
		if a.skillHubOpen {
			return a, a.handleSkillHubKey(msg)
		}
		if a.skillMgrOpen {
			return a, a.handleSkillMgrKey(msg)
		}
		if a.esmPanelOpen {
			switch {
			case msg.Type == mothxui.KeyCtrlC:
				return a, a.quit()
			case msg.Type == mothxui.KeyEsc || msg.Type == mothxui.KeyCtrlE || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "q"):
				a.closeESMPanel()
				a.scheduleRender()
				return a, nil
			case msg.Type == mothxui.KeyUp:
				a.scrollESMPanel(-1)
				return a, nil
			case msg.Type == mothxui.KeyDown:
				a.scrollESMPanel(1)
				return a, nil
			case msg.Type == mothxui.KeyPgUp:
				a.scrollESMPanel(-a.esmPanelPageSize())
				return a, nil
			case msg.Type == mothxui.KeyPgDown:
				a.scrollESMPanel(a.esmPanelPageSize())
				return a, nil
			case msg.Type == mothxui.KeyHome:
				a.esmPanelScroll = 0
				return a, nil
			case msg.Type == mothxui.KeyEnd:
				a.esmPanelScroll = a.maxESMPanelOffset()
				return a, nil
			}
			return a, nil
		}
		if a.btwOpen {
			switch {
			case msg.Type == mothxui.KeyEsc || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "q"):
				a.closeBtw()
				a.scheduleRender()
				return a, nil
			case msg.Type == mothxui.KeyUp:
				a.scrollBtw(-1)
				return a, nil
			case msg.Type == mothxui.KeyDown:
				a.scrollBtw(1)
				return a, nil
			case msg.Type == mothxui.KeyPgUp:
				a.scrollBtw(-10)
				return a, nil
			case msg.Type == mothxui.KeyPgDown:
				a.scrollBtw(10)
				return a, nil
			}
			return a, nil
		}
		if a.statsOverlayOpen {
			switch {
			case msg.Type == mothxui.KeyEsc || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "q"):
				a.closeStatsOverlay()
				a.scheduleRender()
				return a, nil
			case msg.Type == mothxui.KeyUp:
				a.scrollStatsOverlay(-1)
				return a, nil
			case msg.Type == mothxui.KeyDown:
				a.scrollStatsOverlay(1)
				return a, nil
			case msg.Type == mothxui.KeyPgUp:
				a.scrollStatsOverlay(-10)
				return a, nil
			case msg.Type == mothxui.KeyPgDown:
				a.scrollStatsOverlay(10)
				return a, nil
			}
			return a, nil
		}
		if a.toolModalOpen {
			switch {
			case msg.Type == mothxui.KeyEsc || msg.Type == mothxui.KeyCtrlO || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "q"):
				a.closeToolModal()
				return a, nil
			case msg.Type == mothxui.KeyUp:
				a.scrollToolModal(-1)
				return a, nil
			case msg.Type == mothxui.KeyDown:
				a.scrollToolModal(1)
				return a, nil
			case msg.Type == mothxui.KeyLeft:
				a.switchToolModalTarget(-1)
				return a, nil
			case msg.Type == mothxui.KeyRight:
				a.switchToolModalTarget(1)
				return a, nil
			case msg.Type == mothxui.KeyPgUp:
				a.scrollToolModal(-a.toolModalPageSize())
				return a, nil
			case msg.Type == mothxui.KeyPgDown:
				a.scrollToolModal(a.toolModalPageSize())
				return a, nil
			case msg.Type == mothxui.KeyHome:
				a.toolModalOffset = 0
				a.toolModalPinnedBottom = false
				return a, nil
			case msg.Type == mothxui.KeyEnd:
				a.toolModalOffset = a.maxToolModalOffset()
				a.toolModalPinnedBottom = true
				return a, nil
			}
			return a, nil
		}

		// Special keys are processed immediately; regular text input is batched.
		switch msg.Type {
		case mothxui.KeyCtrlC:
			return a, a.quit()
		case mothxui.KeyEsc:
			if a.preparingSession {
				return a, a.cancelSessionPreparation()
			}
			if a.isThinking || a.waitingForApproval || a.waitingForQuestion || a.hasPendingSubmissions() {
				return a, a.abortPendingRequest("user pressed Esc")
			} else {
				a.discardInputEvents()
				a.input.Reset()
				a.updateCommandSuggestions()
				a.resetInputHistoryNavigation()
			}
			return a, nil
		case mothxui.KeyEnter:
			if msg.Alt {
				flushCmd := a.flushInputQueue()
				a.input, _ = a.input.Update(msg)
				a.scheduleRender()
				return a, flushCmd
			}
			if splitPasteCoalescingEnabled() && a.shouldQueueEnterForSplitPaste() {
				cmd := a.queueInput(msg)
				a.resetInputHistoryNavigation()
				return a, cmd
			}

			flushCmd := a.flushInputQueue()
			submitCmd := a.handleInputSubmit()
			return a, mothxui.Batch(flushCmd, submitCmd)
		case mothxui.KeyTab:
			flushCmd := a.flushInputQueue()
			a.handleCommandSuggestionKey(msg)
			return a, flushCmd
		case mothxui.KeyUp:
			flushCmd := a.flushInputQueue()
			if a.handleCommandSuggestionKey(msg) {
				return a, flushCmd
			}
			// Move within wrapped visual lines first; only the first visual line
			// falls back to input history.
			if !a.inputHistoryBrowsing && a.input.MoveVisualUp(a.input.VisualWidth()) {
				a.scheduleRender()
				return a, flushCmd
			}
			if a.inputHistoryBrowsing || a.input.AtFirstLine() {
				if a.navigateInputHistory(-1) {
					return a, flushCmd
				}
			}
			if !a.input.AtFirstLine() {
				a.input, _ = a.input.Update(msg)
				a.scheduleRender()
				return a, flushCmd
			}
		case mothxui.KeyDown:
			flushCmd := a.flushInputQueue()
			if a.handleCommandSuggestionKey(msg) {
				return a, flushCmd
			}
			if a.inputHistoryBrowsing {
				if a.navigateInputHistory(1) {
					return a, flushCmd
				}
			}
			if a.input.MoveVisualDown(a.input.VisualWidth()) {
				a.scheduleRender()
				return a, flushCmd
			}
			if !a.input.AtLastLine() {
				a.input, _ = a.input.Update(msg)
				a.scheduleRender()
				return a, flushCmd
			}
		case mothxui.KeyCtrlO:
			if a.openLatestToolModal() {
				return a, nil
			}
			a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgNoConversationDetails)))
			return a, nil
		case mothxui.KeyCtrlE:
			a.openESMPanel()
			a.scheduleRender()
			return a, nil
		case mothxui.KeyCtrlR:
			return a, a.previewLastPastedImage()
		case mothxui.KeyCtrlG:
			a.compactMode = !a.compactMode
			if !a.compactMode {
				a.printUnrenderedTranscript()
			}
			if a.compactMode {
				a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgCompactToolsOn)))
			} else {
				a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgCompactToolsOff)))
			}
			a.updateViewportContent()
			return a, nil
		case mothxui.KeyCtrlP:
			a.addCommandStatus(a.translator.Text(i18n.MsgMultiAgentConfigured))
			return a, nil
		}

		// Check for paste (multi-line input in a single key event)
		if msg.Type == mothxui.KeyRunes && len(msg.Runes) > 0 {
			input := string(msg.Runes)
			if msg.Paste || strings.Contains(input, "\n") {
				// The parser can deliver preceding typed characters and the paste
				// in one read. Insert them in terminal order.
				cmd := a.flushInputQueue()
				a.handlePaste(input)
				a.updateCommandSuggestions()
				return a, cmd
			}
		}

		cmd := a.queueInput(msg)
		a.resetInputHistoryNavigation()
		return a, cmd

	case tuiSessionReadyMsg:
		// The slow first-submission bootstrap finished. Ignore stale results: the
		// user aborted, or a new submission superseded this one before it landed.
		if msg.seq != a.sessionPrepSeq || !a.preparingSession {
			return a, nil
		}
		firstResources := a.preparingInputResources
		a.preparingInputResources = nil
		a.preparingSession = false
		if msg.err != nil {
			a.failPromptStart()
			a.discardPendingInput()
			a.discardPreparedResources(firstResources)
			a.addCommandError(sessionCreationError(a.translator, msg.err, a.getSessionDir()))
			return a, a.timer.Stop()
		}
		if err := a.activateSession(msg.sess); err != nil {
			a.failPromptStart()
			a.discardPendingInput()
			a.discardPreparedResources(firstResources)
			a.addCommandError(sessionCreationError(a.translator, err, a.getSessionDir()))
			return a, a.timer.Stop()
		}
		if a.backgroundSubmitter != nil && providerResponsesBackgroundEnabled(a.provider) {
			a.pendingInputResources = firstResources
			return a, a.submitBackgroundInput(msg.input)
		}
		if a.program != nil {
			if err := a.submitForeground(msg.input, firstResources, false); err != nil {
				a.discardPreparedResources(firstResources)
				a.failPromptStart()
				a.addCommandError(fmt.Sprintf("Failed to accept input: %v", err))
				// The session is bound, so staged prompts can still run in order
				// instead of being stranded behind the failed first submission.
				a.flushSessionPreparedPrompts()
				return a, a.timer.Stop()
			}
			// The first submission is already registered with the coordinator, so
			// prompts staged during the bootstrap now queue behind it instead of
			// racing it or remaining stranded in the TUI-local queue.
			a.flushSessionPreparedPrompts()
			return a, mothxui.Batch(a.tickSpinner(), a.timer.Reset(), a.timer.Start())
		}
		a.pendingInputResources = firstResources
		return a, a.launchPromptRun(msg.input, false)

	case agentStreamStartMsg:
		if msg.run != nil && msg.run != a.run {
			return a, nil
		}
		a.eventCh = msg.eventCh
		if msg.err != nil || msg.eventCh == nil {
			a.eventCh = nil
			a.isThinking = false
			a.manualCompactionActive = false
			a.finishRequestTimer()
			if msg.run != nil && a.run == msg.run {
				a.runtime.DiscardInput(context.Background(), msg.submission)
				msg.run.finish(agentruntime.RunStateFailed)
				a.run = nil
			}
			if msg.err != nil {
				a.addCommandError(fmt.Sprintf("Failed to start agent run: %v", msg.err))
			} else {
				a.addCommandError("Failed to start agent run: no event stream")
			}
			return a, a.timer.Stop()
		}
		a.isThinking = true
		a.manualCompactionActive = msg.compacting
		a.pendingAbortReason = ""
		a.runTerminalHandled = false
		// A running tool row can only belong to the run that is being replaced:
		// its terminal result can no longer reach this transcript. Commit it now
		// so the new run never renders underneath a stale running row.
		a.finalizeInterruptedTools()
		a.spinnerIndex = 0
		a.requestStart = time.Now()
		a.lastDuration = 0
		a.streamRate.reset(a.requestStart)
		if !msg.compacting && msg.input != "" {
			a.addMessage(userStyle.Render(a.translator.Text(i18n.MsgYouPrefix)) + msg.input)
		}
		cmds := []mothxui.Cmd{a.listenAgentEvents(), a.tickSpinner(), a.timer.Reset(), a.timer.Start()}
		if msg.titleCmd != nil {
			cmds = append(cmds, msg.titleCmd)
		}
		return a, mothxui.Batch(cmds...)

	case queuedPromptStartMsg:
		return a, a.startNextQueuedPrompt()

	case tuiSubmissionAdmittedMsg:
		return a, a.startAdmittedSubmission(msg)

	case submissionCompletedMsg:
		if msg.completion.Error != nil {
			a.addCommandError(fmt.Sprintf("Session submission failed: %v", msg.completion.Error))
			return a, a.timer.Stop()
		}
		return a, nil

	case tuiSubmissionCompletedMsg:
		return a, a.handleSubmissionCompleted(msg)

	case approvalReviewMsg:
		if a.run != msg.run || a.run == nil || !a.approvalIsReviewing(msg.request) {
			return a, nil
		}
		a.finishApprovalReview(msg)
		return a, nil
	case agentEventMsg:
		// Esc can cancel a run while its event channel still has terminal
		// events buffered. Do not let those stale events mutate the next run
		// after it has installed a new channel.
		if msg.eventCh != nil && msg.eventCh != a.eventCh {
			return a, nil
		}
		return a, a.handleAgentEvent(msg.event)

	case mailboxWakeStartedMsg:
		return a.startMailboxWakeRun(msg)

	case mailboxWakeEventMsg:
		if a.run == nil || a.run.id != msg.run.RunID {
			return a, nil
		}
		a.mailboxWakeProjection = true
		return a, a.handleAgentEvent(msg.event)

	case mailboxWakeAgentMsg:
		return a.attachMailboxWakeAgent(msg)

	case mailboxWakeFinishedMsg:
		return a.finishMailboxWakeRun(msg)

	case btwStreamStartMsg:
		if msg.generation != a.btwGeneration {
			return a, nil
		}
		a.btwEventCh = msg.eventCh
		return a, a.listenBtwEvents(msg.generation)

	case btwEventMsg:
		if msg.generation != a.btwGeneration {
			return a, nil
		}
		return a, a.handleBtwEvent(msg.event)

	case btwDoneMsg:
		if msg.generation != a.btwGeneration {
			return a, nil
		}
		a.btwActive = false
		a.btwEventCh = nil
		if msg.err != nil {
			a.btwErr = msg.err
		}
		a.scheduleRender()
		return a, nil

	case statsServerStartedMsg:
		return a, a.handleStatsServerStarted(msg)

	case statsServerStartFailedMsg:
		a.addCommandError(a.translator.Text(i18n.MsgStatsStartFailed, msg.err))
		return a, nil

	case statsServerStoppedMsg:
		a.handleStatsServerStopped(msg)
		return a, nil

	case statsOverlayLoadedMsg:
		a.handleStatsOverlayLoaded(msg)
		a.scheduleRender()
		return a, nil

	case skillHubLoadedMsg:
		a.handleSkillHubLoaded(msg)
		a.scheduleRender()
		return a, nil

	case skillHubDetailLoadedMsg:
		a.handleSkillHubDetailLoaded(msg)
		a.scheduleRender()
		return a, nil

	case skillHubCategoriesLoadedMsg:
		a.handleSkillHubCategoriesLoaded(msg)
		a.scheduleRender()
		return a, nil

	case skillHubInstalledMsg:
		a.handleSkillHubInstalled(msg)
		a.scheduleRender()
		return a, nil

	case oauthMsg:
		cmd := a.handleOAuth(msg)
		a.scheduleRender()
		return a, cmd
	case onlineModelsLoadedMsg:
		a.handleOnlineModelsLoaded(msg)
		a.scheduleRender()
		return a, nil

	case clipboardImageReadyMsg:
		a.applyClipboardImageReady(msg)
		a.scheduleRender()
		return a, nil

	case agentDoneMsg:
		if msg.eventCh != nil && msg.eventCh != a.eventCh {
			return a, nil
		}
		// The event stream ended without a terminal run event, so no tool result
		// can reach the transcript anymore. The run must still be terminalized:
		// leaving a.run set would swallow every later submission into the queue and
		// keep the session's execution lease alive indefinitely.
		a.finalizeInterruptedTools()
		completedRun := a.run
		if a.run != nil {
			a.finalizeAbortedRun()
			a.run.finish(agentruntime.RunStateFailed)
			a.run = nil
		}
		a.isThinking = false
		a.manualCompactionActive = false
		a.finishRequestTimer()
		if msg.err != nil {
			a.addMessage(errorStyle.Render(a.translator.Text(i18n.MsgErrorPrefix)) + activityFailureMessage(msg.err))
		} else if msg.stopReason != "" {
			a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgSessionEndedPrefix)) + msg.stopReason)
		}
		return a, mothxui.Batch(a.timer.Stop(), a.completionCommandForRun(completedRun))
	}

	// Update components
	var inputCmd mothxui.Cmd
	a.input, inputCmd = a.input.Update(msg)

	if inputCmd != nil {
		cmds = append(cmds, inputCmd)
	}

	return a, mothxui.Batch(cmds...)
}

// queueInput adds an input event to the queue and starts the queue tick on demand.
func (a *App) queueInput(msg mothxui.Msg) mothxui.Cmd {
	a.inputQueueMu.Lock()
	defer a.inputQueueMu.Unlock()

	now := time.Now()
	a.inputQueue = append(a.inputQueue, InputEvent{
		msg:     msg,
		arrived: now,
	})
	a.lastInputTime = now
	a.lastInputEventTime = now
	if a.inputQueueTickActive {
		return nil
	}
	a.inputQueueTickActive = true
	return a.processInputQueue(a.inputQueueWaitLocked(now))
}

func (a *App) hasQueuedInput() bool {
	a.inputQueueMu.Lock()
	defer a.inputQueueMu.Unlock()
	return len(a.inputQueue) > 0
}

func (a *App) shouldQueueEnterForSplitPaste() bool {
	if a.commandSuggestionsVisible() {
		return false
	}
	a.inputQueueMu.Lock()
	defer a.inputQueueMu.Unlock()
	if len(a.inputQueue) > 0 {
		return true
	}
	// A paste whose earlier chunks were already flushed still delivers its Enter
	// inside the same burst, so the gap to the previous input event is what
	// separates it from a user pressing Enter after typing. Deferring a human
	// Enter is what lets the keystrokes that follow be coalesced into the
	// still-unsubmitted input as a pasted newline.
	return !a.lastInputEventTime.IsZero() && time.Since(a.lastInputEventTime) <= splitPasteBurstGap
}

// Ordinary edits have a fixed deadline from the first key, even under key
// repeat. Only a possible split paste needs a quiet period after the last key.
func (a *App) inputQueueWaitLocked(now time.Time) time.Duration {
	if len(a.inputQueue) == 0 || a.lastInputTime.IsZero() {
		return 0
	}
	if splitPasteCoalescingEnabled() {
		if queuedInputNeedsPasteWindow(a.inputQueue) {
			return max(a.inputDelay, splitPasteIdleDelay) - now.Sub(a.lastInputTime)
		}
		for _, event := range a.inputQueue {
			if key, ok := event.msg.(mothxui.KeyMsg); ok && key.Type == mothxui.KeyEnter {
				return a.inputDelay - now.Sub(a.lastInputTime)
			}
		}
	}
	return min(a.inputDelay-now.Sub(a.lastInputTime), editBatchWindow-now.Sub(a.inputQueue[0].arrived))
}

// flushInputQueue processes all queued input events
func (a *App) flushInputQueue() mothxui.Cmd {
	a.inputQueueMu.Lock()
	events := make([]InputEvent, len(a.inputQueue))
	copy(events, a.inputQueue)
	a.inputQueue = a.inputQueue[:0]
	a.inputQueueTickActive = false
	a.lastInputTime = time.Time{}
	if len(events) > 0 {
		a.lastInputEventTime = events[len(events)-1].arrived
	}
	// A stalled update loop makes the queued arrival times processing times, so
	// this batch can no longer be told apart from a paste burst. Enter must then
	// submit instead of being coalesced into the input.
	timingReliable := a.inputQueueTickLate <= splitPasteBurstGap
	a.inputQueueTickLate = 0
	a.inputQueueMu.Unlock()

	if len(events) == 0 {
		return nil
	}

	if splitPasteCoalescingEnabled() && timingReliable {
		if text, ok := coalescedSplitPaste(events); ok {
			a.handlePaste(text)
			a.updateCommandSuggestions()
			return nil
		}
	}

	// Process events in batch
	var cmds []mothxui.Cmd
	for _, event := range events {
		// Update input component
		if keyMsg, ok := event.msg.(mothxui.KeyMsg); ok {
			if keyMsg.Type == mothxui.KeyEnter && !keyMsg.Alt {
				a.updateCommandSuggestions()
				if cmd := a.handleInputSubmit(); cmd != nil {
					cmds = append(cmds, cmd)
				}
				continue
			}
			var cmd mothxui.Cmd
			a.input, cmd = a.input.Update(keyMsg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}

	// Schedule render
	a.updateCommandSuggestions()
	a.scheduleRender()

	if len(cmds) > 0 {
		return mothxui.Batch(cmds...)
	}
	return nil
}

func coalescedSplitPaste(events []InputEvent) (string, bool) {
	// Only one machine-speed burst can be a split paste. Slower gaps are the
	// user typing, and coalescing those would swallow a real Enter and append
	// the text that follows it to the still-unsubmitted input.
	if !isSplitPasteBurst(events) {
		return "", false
	}

	var b strings.Builder
	enterCount := 0
	sawEnter := false
	textAfterEnter := false

	for _, event := range events {
		msg, ok := event.msg.(mothxui.KeyMsg)
		if !ok {
			return "", false
		}
		switch msg.Type {
		case mothxui.KeyRunes:
			text := string(msg.Runes)
			if text == "" {
				continue
			}
			text = strings.ReplaceAll(text, "\r\n", "\n")
			text = strings.ReplaceAll(text, "\r", "\n")
			if sawEnter {
				textAfterEnter = true
			}
			enterCount += strings.Count(text, "\n")
			if strings.Contains(text, "\n") {
				sawEnter = true
				textAfterEnter = true
			}
			b.WriteString(text)
		case mothxui.KeySpace:
			if sawEnter {
				textAfterEnter = true
			}
			b.WriteRune(' ')
		case mothxui.KeyEnter, mothxui.KeyCtrlJ:
			if msg.Type == mothxui.KeyEnter && msg.Alt {
				return "", false
			}
			enterCount++
			sawEnter = true
			b.WriteRune('\n')
		default:
			return "", false
		}
	}

	if enterCount == 0 || !textAfterEnter {
		return "", false
	}
	return b.String(), true
}

// isSplitPasteBurst reports whether the queued events arrived as one
// machine-speed burst, which is the only way a split paste reaches the input
// queue. A user typing produces human-speed gaps.
func isSplitPasteBurst(events []InputEvent) bool {
	for i := 1; i < len(events); i++ {
		if events[i].arrived.Sub(events[i-1].arrived) > splitPasteBurstGap {
			return false
		}
	}
	return true
}

// queuedInputNeedsPasteWindow reports whether the queued events still look
// like an in-flight split paste that needs the extended idle window before
// flushing. Newline-bearing rune chunks and Enter keys adjacent to text are
// paste evidence; a lone deferred Enter (or a run of Enters) carries none —
// any preceding chunks were already flushed into the input — so it keeps the
// normal idle window and submits without the extra paste delay. Enter plus
// text only counts as evidence when the batch arrived as one burst, otherwise
// it is the user typing after a real Enter and must submit promptly.
func queuedInputNeedsPasteWindow(events []InputEvent) bool {
	hasEnter := false
	hasText := false
	for _, event := range events {
		msg, ok := event.msg.(mothxui.KeyMsg)
		if !ok {
			continue
		}
		switch msg.Type {
		case mothxui.KeyEnter, mothxui.KeyCtrlJ:
			if msg.Type == mothxui.KeyEnter && msg.Alt {
				continue
			}
			hasEnter = true
		case mothxui.KeyRunes:
			text := string(msg.Runes)
			if strings.ContainsAny(text, "\r\n") {
				return true
			}
			if text != "" {
				hasText = true
			}
		case mothxui.KeySpace:
			hasText = true
		}
	}
	if !hasEnter || !hasText {
		return false
	}
	return isSplitPasteBurst(events)
}

// scheduleRender schedules a render update with throttling.
// If called inside the throttle window, a delayed render is scheduled
// so the pending update is not lost.
func (a *App) scheduleRender() {
	// MothX UI already coalesces View calls. Only the external status line
	// needs a trailing refresh when a program owns the live view.
	if a.program != nil && !a.statusLineEnabled() {
		return
	}
	a.renderMu.Lock()
	defer a.renderMu.Unlock()

	now := time.Now()
	if now.Sub(a.lastRender) < a.renderInterval {
		if !a.renderPending {
			a.renderPending = true
			remaining := a.renderInterval - now.Sub(a.lastRender)
			time.AfterFunc(remaining, func() {
				a.renderMu.Lock()
				wasPending := a.renderPending
				if wasPending {
					a.lastRender = time.Now()
					a.renderPending = false
				}
				a.renderMu.Unlock()
				if wasPending {
					// The status line footer is only refreshed when an actual render
					// is emitted, so event-dense bursts coalesce into a single
					// request instead of re-arming the external status command on
					// every scheduleRender call. The refresh itself runs on the UI
					// loop via renderRequestMsg; this timer goroutine must never
					// touch statusLine* state directly.
					if a.program != nil {
						a.program.Send(renderRequestMsg{})
					}
				}
			})
		}
		return
	}

	// Render now
	a.lastRender = now
	a.renderPending = false
	a.requestStatusLineRefresh(false)
	a.updateViewportContent()
}

type cursorTarget struct {
	below, col int
	active     bool
}

// CursorSource reports the IME position for the frame just rendered by View.
func (a *App) CursorSource() (below, col int, active bool) {
	return a.imeCursor.below, a.imeCursor.col, a.imeCursor.active
}

// View implements mothxui.Model.
func (a *App) View() string {
	a.imeCursor = cursorTarget{}
	if !a.ready {
		return "\n  " + a.translator.Text(i18n.MsgLoading) + "\n"
	}

	footer := a.renderFooter()
	if !a.waitingForApproval && a.toolModalOpen {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderToolModalWithFooter(footer), footer))
	}
	if !a.waitingForApproval && a.btwOpen {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderBtwOverlay(), footer))
	}
	if !a.waitingForApproval && a.statsOverlayOpen {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderStatsOverlay(), footer))
	}
	if !a.waitingForApproval && a.skillHubOpen {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderSkillHub(), footer))
	}
	if !a.waitingForApproval && a.skillMgrOpen {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderSkillMgr(), footer))
	}
	if !a.waitingForApproval && a.mcpMgr.Open {
		return a.renderFixedHeight(style.JoinVertical(style.Left, a.renderMCPMgr(), footer))
	}
	if !a.waitingForApproval && a.esmPanelOpen {
		panelFooter := footer
		if a.height > 0 && a.height < 8 {
			panelFooter = ""
		}
		panel := a.renderESMPanel()
		if panelFooter != "" {
			panel = style.JoinVertical(style.Left, panel, panelFooter)
		}
		return a.renderFixedHeight(panel)
	}

	var parts []string

	// 1. Live transcript (streaming content only when unmanaged output is active)
	if live := a.renderLiveTranscriptContent(); live != "" {
		parts = append(parts, live)
	}

	// 2. Sticky todo list (non-done tasks)
	maxTodoVisible := 5
	if a.height > 0 {
		maxTodoVisible = a.height / 8
		if maxTodoVisible < 3 {
			maxTodoVisible = 3
		}
	}
	if todoList := renderStickyTodoList(a.currentPlan, a.width, maxTodoVisible); todoList != "" {
		parts = append(parts, todoList)
	}

	// 3. Loading indicator (spinner + timer + tokens when thinking)
	if loading := renderLoadingIndicator(a.translator, a.isThinking || a.preparingSession, a.spinnerIndex, a.timer.Elapsed(), a.streamRate.total, a.compactingContext); loading != "" {
		parts = append(parts, loading)
	}
	// Queued submissions waiting for the active run: typing during a run must
	// be visibly acknowledged instead of silently disappearing until the run
	// finishes.
	if queued := a.renderQueuedPrompts(a.width); queued != "" {
		parts = append(parts, queued)
	}
	if activity := a.renderActivitySummary(a.width); activity != "" {
		parts = append(parts, activity)
	}

	// 4. Dialog or input field
	inputPart, cursorRow, cursorCol := -1, -1, 0
	if a.waitingForApproval {
		parts = append(parts, a.renderApprovalDialog())
	} else if a.sessionsDialog.Open {
		parts = append(parts, a.renderSessionsDialog())
	} else if a.defaultModelDialog.Open {
		parts = append(parts, a.renderDefaultModelDialog())
	} else if a.thinkDialog.Open {
		parts = append(parts, a.renderThinkDialog())
	} else if a.envDialog.Open {
		parts = append(parts, a.renderEnvDialog())
	} else if a.auth.Open {
		parts = append(parts, a.renderAuthDialog())
	} else {
		inputGap := style.NewStyle().
			Foreground(style.Color("236")).
			Render(strings.Repeat("▄", a.width))
		parts = append(parts, inputGap)
		input, row, col := a.input.ViewWithCursor()
		inputPart, cursorRow, cursorCol = len(parts), row, col
		parts = append(parts, input)
		if suggestions := a.suggest.View(); suggestions != "" {
			parts = append(parts, suggestions)
		}
	}

	// 5. Footer (status bar)
	parts = append(parts, footer)

	// 6. Agent tab bar (multi-agent mode)
	if tabBar := renderAgentTabBar(a.translator, a.agentMgr, string(a.activeAgent), a.width); tabBar != "" {
		parts = append(parts, tabBar)
	}

	frame := strings.Join(parts, "\n")
	if a.width > 0 {
		lines := strings.Split(frame, "\n")
		cursorLine := -1
		if cursorRow >= 0 {
			cursorLine = cursorRow
			for _, part := range parts[:inputPart] {
				cursorLine += strings.Count(part, "\n") + 1
			}
		}
		changed := false
		for index, line := range lines {
			if ansi.StringWidth(line) > a.width {
				lines[index] = ansi.Hardwrap(line, a.width, true)
				changed = true
			}
		}
		if changed {
			frame = strings.Join(lines, "\n")
		}
		if cursorLine >= 0 && cursorCol < a.width {
			below := len(lines) - 1 - cursorLine
			for _, line := range lines[cursorLine:] {
				below += strings.Count(line, "\n")
			}
			if below < a.height {
				a.imeCursor = cursorTarget{below: below, col: cursorCol, active: true}
			}
		}
	}
	// MothX UI sends overflowing rows to native scrollback. The transcript
	// pump already commits each block in full on completion, so keep even
	// very long drafts and streaming replies entirely in the live area.
	if a.program != nil {
		return lastRows(frame, a.height)
	}
	return frame
}

func lastRows(frame string, height int) string {
	if height <= 0 {
		return frame
	}
	end := len(frame)
	for range height {
		end = strings.LastIndexByte(frame[:end], '\n')
		if end < 0 {
			return frame
		}
	}
	return frame[end+1:]
}

// retireEventStream detaches the UI from the current run's event stream and
// keeps draining it in the background until the producer closes it. Retiring
// (rather than dropping) the channel matters because terminal events
// (EventRunFinished/EventDone/EventAgentEnd) are always sent unconditionally: a
// stream abandoned with a full buffer could still park the aborted run forever,
// leaking its goroutine and leaving its conversation turn open.
func (a *App) retireEventStream() {
	ch := a.eventCh
	a.eventCh = nil
	if ch == nil {
		return
	}
	go func() {
		for range ch {
		}
	}()
}

func (a *App) quit() mothxui.Cmd {
	a.prepareShutdown()
	return mothxui.Quit
}

// Shutdown runs after Program.Run has flushed its last frame. EOF and
// external interrupts bypass Update and also need session finalization.
func (a *App) Shutdown() {
	if a.shutdownComplete {
		return
	}
	a.shutdownComplete = true
	a.prepareShutdown()
	a.drainFinalScrollback()
}

func (a *App) prepareShutdown() {
	if a.shuttingDown {
		return
	}
	a.shuttingDown = true
	a.cancelOAuth()
	if a.providerOAuth != nil {
		a.providerOAuth.Close()
	}
	a.invalidateStatusLineRequests()
	a.finalizeForShutdown()
	if a.reloadRequested {
		a.addCommandStatus(a.translator.Text(i18n.MsgReloading))
	}
}

// finalizeForShutdown terminalizes in-flight work before the process exits. The
// Runtime shutdown that follows only requests cancellation; the loop owner
// (this adapter) must still write the terminal state, otherwise the run is later
// recovered as failed instead of the cancellation the user asked for.
//
// All waits are bounded. The adapter only records the outcome; the main process
// owns CloseDatabases/exit/reexec decisions (see ShutdownTimedOut).
func (a *App) finalizeForShutdown() {
	a.abortActiveESMAgent()
	if a.manualCompactionActive && a.agent != nil {
		// Manual compaction runs on a background context; the agent abort
		// channel is the only cancellation signal compact() observes. Raise it
		// here so quitting does not leave the compaction goroutine streaming
		// and writing session data during process teardown.
		a.agent.Abort()
	}
	// Abort/reset paths finalize off the update loop; wait for them before the
	// process exits so an in-flight cancellation still reaches the durable row.
	if !a.waitForRunFinalization(5 * time.Second) {
		a.shutdownTimedOut = true
	}
	// Cancel an in-flight run and wait briefly so it cannot race
	// Runtime.Close/database shutdown after the UI returns. The reload itself is
	// not context-aware, so the wait is bounded rather than dependent on
	// cancellation alone.
	if a.run != nil {
		a.finalizeAbortedRun()
		run := a.run
		run.stop()
		run.finish(agentruntime.RunStateCancelled)
		a.run = nil
	}
	a.isThinking = false
	a.manualCompactionActive = false
	a.finishRequestTimer()
}

// ShutdownTimedOut reports whether shutdown exceeded its bounded waits. On a
// timeout the main process must skip CloseDatabases and never spawn a reload
// child: exiting releases the database handles and the next start recovers
// orphaned runs.
func (a *App) ShutdownTimedOut() bool {
	return a.shutdownTimedOut
}

func (a *App) abortPendingRequest(reason string) mothxui.Cmd {
	completedRun := a.run
	a.pendingAbortReason = reason
	a.abortActiveESMAgent()
	if completedRun != nil && completedRun.runtimeOwnedTerminal {
		// The automatic continuation owns its own Agent; the cached foreground
		// lead must not be aborted (and invalidated) just because the wake Run
		// was cancelled. resetAgent below still projects the shared stop matrix
		// for the wake Run's ExecutionRuntime.
		a.finalizeAbortedRun()
		a.resetAgent(errors.New("aborted"))
	} else if a.agent != nil {
		a.abortAndResetAgent("aborted")
	} else {
		a.finalizeAbortedRun()
		a.resetAgent(fmt.Errorf("aborted"))
	}
	// No further events from the cancelled stream belong to the active UI run,
	// but the stream must still be consumed: every ordinary send (including the
	// approval/question requests) stops once the run context is done, while the
	// terminal events (EventRunFinished/EventDone/EventError/agentEndEvent) keep
	// their unconditional send. Abandoning a full buffer would park the aborted
	// run on one of those and it could never close its turn.
	a.retireEventStream()
	a.clearApprovalState()
	a.clearQuestionState()
	a.clearQueuedInput()
	a.input.Reset()
	a.resetInputHistoryNavigation()
	a.isThinking = false
	a.manualCompactionActive = false
	a.finishRequestTimer()
	a.addMessage(statusStyle.Render(a.translator.Text(i18n.MsgAborted)))
	// Prompts queued while the aborted run was active must still run: nothing else
	// restarts the queue because the aborted run's terminal event is retired.
	return mothxui.Batch(a.timer.Stop(), a.completionCommandForRun(completedRun))
}

func (a *App) completionCommandForRun(run *tuiRun) mothxui.Cmd {
	if run != nil && run.submission != nil {
		if cmd := run.completionCommand(); cmd != nil {
			return cmd
		}
	}
	// Runtime-owned submissions are promoted by SubmissionCoordinator; this
	// fallback only resumes the explicit pre-session/headless local queue.
	return a.scheduleNextQueuedPrompt()
}

func (a *App) handleMouse(msg mothxui.MouseMsg) mothxui.Cmd {
	if a.esmPanelOpen {
		switch {
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelUp:
			a.scrollESMPanel(-mouseWheelScrollLines)
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelDown:
			a.scrollESMPanel(mouseWheelScrollLines)
		}
		return nil
	}
	if a.statsOverlayOpen {
		switch {
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelUp:
			a.scrollStatsOverlay(-mouseWheelScrollLines)
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelDown:
			a.scrollStatsOverlay(mouseWheelScrollLines)
		}
		return nil
	}
	if a.skillHubOpen {
		return nil
	}
	if a.skillMgrOpen {
		return nil
	}
	if a.mcpMgr.Open {
		return nil
	}
	if a.toolModalOpen {
		switch {
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelUp:
			a.scrollToolModal(-mouseWheelScrollLines)
		case msg.Action == mothxui.MouseActionPress && msg.Button == mothxui.MouseButtonWheelDown:
			a.scrollToolModal(mouseWheelScrollLines)
		}
		return nil
	}

	return nil
}

func (a *App) markAssistantRenderedDirty() {
	a.liveAssistant = liveStreamFrame{}
	if a.assistantDirty == nil {
		a.assistantDirty = make(map[int]bool)
	}
	for idx := range a.assistantRendered {
		a.assistantDirty[idx] = true
	}
}

// Message types
type agentStreamStartMsg struct {
	input      string
	submission agentruntime.InputSubmission
	eventCh    <-chan agent.Event
	err        error
	run        *tuiRun
	compacting bool
	// titleCmd starts the best-effort independent title request captured at
	// admission; nil for paths that did not receive a first user message.
	titleCmd mothxui.Cmd
}
type renderRequestMsg struct{}

type backgroundSubmittedMsg struct {
	Input      string
	Submission agentruntime.InputSubmission
	RunID      string
	Err        error
}

type backgroundProgressMsg struct{ Text string }

func safeProviderName(p provider.Provider) string {
	if p == nil {
		return ""
	}
	return p.Name()
}

func (a *App) activeProviderName() string {
	if a.providerName != "" {
		return a.providerName
	}
	if a.model != nil && a.model.Provider != "" {
		return a.model.Provider
	}
	return safeProviderName(a.provider)
}

func (a *App) syncAgentManagerRuntime() {
	if a == nil || a.agentMgr == nil {
		return
	}
	a.agentMgr.UpdateRuntimeConfig(a.provider, a.activeProviderName(), a.model, a.settings, a.allow)
}

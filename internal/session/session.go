package session

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oschina/mothx/internal/dao"
	database "github.com/oschina/mothx/internal/db"
	"github.com/oschina/mothx/internal/platform"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/util"
)

const CurrentVersion = 3

var ErrSessionModified = errors.New("session was modified by another process")

// ErrSessionContentStoreChanged reports that the session's canonical content
// store changed while this handle was open, so the entry could not be placed on
// the transcript this handle knows. It is deliberately distinct from
// ErrSessionModified: the legacy transcript was retired by a content-store
// migration (this process, another Manager, or another build sharing the session
// root), not written by a competing append, so retrying through the Runtime is
// meaningful and the failure is not an ownership conflict.
var ErrSessionContentStoreChanged = errors.New("session content store changed while the session was open")

// errContentStoreFlipped is the internal signal writeEntry/writeEntries return
// when the persisted content store is the EventStore while this handle appended
// the legacy transcript. appendEntryLocked/AppendMessages adopt the canonical
// view and retry exactly once instead of surfacing a conflict.
var errContentStoreFlipped = errors.New("session content store flipped under this handle")

// ErrSessionIDExists means a new session attempted to reuse an existing ID.
// A duplicate must be rejected: updating the sessions row would merge the new
// header with the old entries and create a forked conversation.
var ErrSessionIDExists = errors.New("session ID already exists")

// Manager manages a single session's state and persistence.
type Manager struct {
	mu         sync.RWMutex
	file       string // path to the session's .db handle file
	header     *Header
	entries    []interface{} // all entry types
	leafID     *string
	cwd        string
	sessionDir string
	subAgent   bool
	// eventStoreMode is set only after a committed EventStore batch exists or
	// when the Runtime explicitly appends through AppendEventStoreEntries.
	eventStoreMode bool
	// convergingEventStore is held while this Manager converges onto its
	// EventStore. Convergence removes the legacy payload duplicate and then
	// reloads, so without this guard the reload would re-enter convergence
	// forever. It is process-local bookkeeping for one call stack, never
	// ownership or authority.
	convergingEventStore bool
	// eventStoreConverged records that this Manager's current in-memory view
	// already ran the full EventStore convergence (duplicate cleanup plus
	// control-plane repair) against the store it loaded. It lets a bind's
	// MigrateToEventStore call reuse the observation the open just made instead
	// of performing the same work, and the same physical scan, a second time.
	// eventStoreConvergedFingerprint is the cheap physical layout identity that
	// convergence ran against, so the reuse is only valid while the bytes on
	// disk are still the ones that were converged.
	// They are never ownership or replay authority: a fresh Manager starts
	// unconverged and a Reload clears both so the reload converges again.
	eventStoreConverged            bool
	eventStoreConvergedFingerprint string
	// partial marks a Manager opened from the EventStore tail for history
	// display only. Bindings are served from the persisted display projection
	// and the first write/replay path must call Reload before using transcript
	// state. A partial Manager never owns canonical replay authority.
	partial          bool
	bindingOverrides *SessionBindings
}

type replayState struct {
	messages []provider.Message
	entryIDs []string
}

// SequencedMessage is a persisted conversation message with its entries.seq cursor.
type SequencedMessage struct {
	Seq     int64
	EntryID string
	Message provider.Message
}

// SequencedSessionRunEvent is a run lifecycle event with its table cursor.
type SequencedSessionRunEvent struct {
	Seq   int64
	Event SessionRunEvent
}

// SequencedSessionCapabilityEvent is a capability event with its table cursor.
type SequencedSessionCapabilityEvent struct {
	Seq   int64
	Event SessionCapabilityEvent
}

// encodePath encodes a directory path for use in a session directory name.
// Uses base64 URL encoding to avoid collisions from different characters mapping
// to the same replacement (e.g. "/" and ":" both mapped to "-").
func encodePath(p string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(p))
}

// New creates a new session manager for a new session.
func New(cwd, sessionDir string) *Manager {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	return &Manager{
		cwd:        cwd,
		sessionDir: sessionDir,
	}
}

// NewSubAgent creates a session manager whose records are stored separately
// from user-continuable sessions.
func NewSubAgent(cwd, sessionDir string) *Manager {
	m := New(cwd, sessionDir)
	m.subAgent = true
	return m
}

func (m *Manager) sessionTable() string {
	if m.subAgent {
		return "sub_session"
	}
	return "sessions"
}

func (m *Manager) entriesTable() string {
	if m.subAgent {
		return "sub_entries"
	}
	return "entries"
}

// Open opens an existing session file.
func Open(path string) (*Manager, error) {
	m := &Manager{file: path}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

// Reload refreshes a manager from the shared SQLite session database.
// Serve entry points may retain a Manager while another UI writes the same
// session; reload after acquiring the session runtime lock so the next append
// uses the current leaf instead of an old optimistic-lock parent.
func (m *Manager) Reload() error {
	if m == nil {
		return fmt.Errorf("session manager is nil")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.file == "" {
		return fmt.Errorf("session manager is not initialized")
	}
	return m.reloadLocked(context.Background())
}

// reloadLocked re-reads this Manager's persisted session into memory. Reload is
// the locking shell; the caller here already holds m.mu (writeEntry's content
// store adoption and Reload both need the same body).
func (m *Manager) reloadLocked(ctx context.Context) error {
	oldHeader, oldEntries, oldLeaf, oldCwd := m.header, m.entries, m.leafID, m.cwd
	m.header = nil
	m.entries = nil
	m.leafID = nil
	// A reload must observe the current log, so it converges again rather than
	// inheriting the previous open's convergence verdict.
	m.eventStoreConverged = false
	m.eventStoreConvergedFingerprint = ""
	// Reload owns m.mu, so it reloads through the locked body. Calling load()
	// here would re-lock the non-reentrant mutex and hang the process.
	if err := m.loadLocked(ctx); err != nil {
		m.header, m.entries, m.leafID, m.cwd = oldHeader, oldEntries, oldLeaf, oldCwd
		return err
	}
	m.partial = false
	m.bindingOverrides = nil
	return nil
}

// ContinueRecent continues the session a person last used in a directory, or
// creates a new one. "Most recent" means last activity, not newest creation, so
// continuing an old but active session does not silently switch to an empty one
// created afterwards.
func ContinueRecent(cwd, sessionDir string) (*Manager, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	sessions, err := ListForDir(cwd, sessionDir)
	if err != nil {
		return nil, err
	}

	if len(sessions) > 0 {
		// ListForDir already orders by last activity; sort again so the choice
		// stays correct for callers that reorder the result themselves.
		sort.SliceStable(sessions, func(i, j int) bool {
			return sessions[i].ModTime.After(sessions[j].ModTime)
		})
		return Open(sessions[0].Path)
	}

	m := New(cwd, sessionDir)
	if err := m.Init(); err != nil {
		return nil, err
	}
	return m, nil
}

// OpenByPathOrID opens a session using either an explicit file path or a
// session ID for the supplied working directory.
func OpenByPathOrID(cwd, sessionDir, value string) (*Manager, error) {
	if value == "" {
		return nil, fmt.Errorf("session value is empty")
	}
	if strings.HasSuffix(value, ".db") || strings.ContainsRune(value, os.PathSeparator) {
		return Open(value)
	}
	return OpenByID(cwd, sessionDir, value)
}

// SessionInfo contains metadata about a session file.
type SessionInfo struct {
	Path string
	// ModTime is when the session was last used (its newest persisted entry),
	// which is what every listing orders and displays. CreatedAt keeps the
	// creation timestamp separately; it names the session handle and never
	// stands in for activity.
	ModTime         time.Time
	CreatedAt       time.Time
	Name            string
	Cwd             string
	ChannelType     string
	ChannelID       string
	ParentSession   string
	ForkBoundarySeq int64
	SeedLength      int64
	ForkKind        string
	ExpertID        string
}

// sessionDirForCwd returns the encoded session directory path for a working directory.
func sessionDirForCwd(cwd, sessionDir string) string {
	encoded := encodePath(cwd)
	return filepath.Join(sessionDir, "--"+encoded+"--")
}

func canonicalDBPath(path string) (string, error) {
	return database.CanonicalPath(path)
}

func sqliteDSN(path string) string {
	return database.DSNForOS(path, false)
}

func sqliteDSNForOS(path string, windows bool) string {
	return database.DSNForOS(path, windows)
}

func cachedDB(path string) (*dao.Database, error) {
	connection, err := database.Open(path, EnsureCurrentSchema)
	if err != nil {
		return nil, err
	}
	return dao.WrapDatabase(connection), nil
}

// OpenStandaloneDB opens a configured standalone Bun connection. It is only
// intended for offline integrity checks; normal runtime code uses OpenRootDB.
func OpenStandaloneDB(path string) (*dao.Database, error) {
	connection, err := database.OpenStandalone(path, EnsureCurrentSchema)
	if err != nil {
		return nil, err
	}
	return dao.WrapStandaloneDatabase(connection), nil
}

// CloseDatabases checkpoints and closes all process-owned session connections.
func CloseDatabases() error {
	return database.CloseAll()
}

func openExistingSessionDB(sessionDir string) (*dao.Database, bool, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	dbPath := filepath.Join(sessionDir, "sessions.db")
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	db, err := cachedDB(dbPath)
	return db, err == nil, err
}

// openExistingSessionDBReadOnly opens an existing sessions database for a
// safety preflight. Unlike openExistingSessionDB it never runs migrations,
// integrity repair, or WAL setup, and the caller must close the returned
// standalone handle.
func openExistingSessionDBReadOnly(sessionDir string) (*dao.Database, bool, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	dbPath := filepath.Join(sessionDir, "sessions.db")
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	connection, err := database.OpenReadOnlyStandalone(dbPath)
	if err != nil {
		return nil, false, err
	}
	return dao.WrapStandaloneDatabase(connection), true, nil
}

// OpenRootDB opens the shared sessions.db through the DAO-owned database
// handle. Callers must not close it; use CloseDatabases for lifecycle control.
func OpenRootDB(sessionDir string) (*dao.Database, error) {
	connection, err := database.Open(rootDBPath(sessionDir), EnsureCurrentSchema)
	if err != nil {
		return nil, err
	}
	return dao.WrapDatabase(connection), nil
}

func rootDBPath(sessionDir string) string {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	return filepath.Join(sessionDir, "sessions.db")
}

func parseSessionTimestamp(timestampStr string) time.Time {
	ts, _ := time.Parse(time.RFC3339Nano, timestampStr)
	if ts.IsZero() {
		ts, _ = time.Parse(time.RFC3339, timestampStr)
	}
	return ts
}

func virtualSessionFile(sessionDir, id string, ts time.Time) string {
	return filepath.Join(sessionDir, fmt.Sprintf("%s_%s.db", ts.Format("20060102-150405"), id))
}

// ListForDir lists session files for a given working directory. The returned
// sessions carry their last activity time, not just their creation time, so a
// caller that continues "the most recent session" continues the one a person
// actually last worked in.
func ListForDir(cwd, sessionDir string) ([]SessionInfo, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}

	records, err := dao.NewSessionDAO(db.Bun()).ListForDir(context.Background(), cwd, sessionCWDFilter())
	if err != nil {
		return nil, err
	}
	return sessionInfosFromRecords(sessionDir, records), nil
}

// sessionCWDFilter reports whether a stored working directory must be matched
// case-insensitively. Windows and macOS paths are case-insensitive file
// systems, so the same directory can arrive spelled differently from a shell, a
// native directory picker, or another entry point. Matching it exactly would
// hide a session from the directory it belongs to.
func sessionCWDFilter() dao.SessionCWDFilter {
	if platform.IsWindows() || platform.IsMacOS() {
		return dao.SessionCWDCaseInsensitive
	}
	return dao.SessionCWDExact
}

// sessionInfosFromRecords projects session rows into SessionInfo. The virtual
// handle path stays keyed by creation time so a session keeps one stable
// identity, while ModTime carries the last activity time every listing already
// treats as "last used".
func sessionInfosFromRecords(sessionDir string, records []dao.SessionRecord) []SessionInfo {
	var sessions []SessionInfo
	for _, record := range records {
		created := parseSessionTimestamp(record.Timestamp)
		lastActive := parseSessionTimestamp(record.LastActiveAt)
		if lastActive.IsZero() {
			lastActive = created
		}
		// Create a virtual file path in the sessionDir directory
		virtualFile := virtualSessionFile(sessionDir, record.ID, created)

		sessions = append(sessions, SessionInfo{
			Path: virtualFile, ModTime: lastActive, CreatedAt: created, Cwd: record.CWD, ChannelType: record.ChannelType, ChannelID: record.ChannelID,
			ParentSession: stringValue(record.ParentSession), ForkBoundarySeq: record.ForkBoundarySeq, SeedLength: record.SeedLength, ForkKind: record.ForkKind, ExpertID: record.ExpertID,
		})
	}
	return sessions
}

// ListAll lists session files across all working directories.
func ListAll(sessionDir string, opts ...ListOption) ([]SessionInfo, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	var opt listOptions
	for _, fn := range opts {
		fn(&opt)
	}

	cwds, err := resolveListCWDs(sessionDir, opt)
	if err != nil {
		return nil, err
	}
	if opt.search != "" {
		// Search has one shared implementation: a single read-only candidate
		// scan that matches cheap fields first and decodes content only for the
		// remaining sessions. Pagination is applied inside that scan. The scan
		// opens the session database itself, so the plain list open below is
		// skipped for searches instead of opening the same database twice.
		details, _, err := searchAllDetailed(sessionDir, opt.search, opt.limit, opt.offset, listSQLFilter(opt, cwds))
		if err != nil {
			return nil, err
		}
		infos := make([]SessionInfo, len(details))
		for i := range details {
			infos[i] = details[i].SessionInfo
		}
		return infos, nil
	}

	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).List(context.Background(), listSQLFilter(opt, cwds))
	if err != nil {
		return nil, err
	}
	sessionListRowsReadCount.Add(uint64(len(records)))
	return sessionInfosFromRecords(sessionDir, records), nil
}

func listSQLFilter(opt listOptions, cwds []string) dao.SessionListFilter {
	return dao.SessionListFilter{
		CWDs:         cwds,
		ProjectID:    opt.projectID,
		Ungrouped:    opt.ungrouped,
		MessagesOnly: opt.messagesOnly,
		Limit:        opt.limit,
		Offset:       opt.offset,
		CWDFilter:    sessionCWDFilter(),
	}
}

// resolveListCWDs maps canonical allowed roots to the exact working-directory
// spellings stored in the session database. Matching happens here, in the shared
// session layer, rather than in a SQL LIKE: a root must authorize that directory
// itself, never a sibling whose name merely shares a prefix. nil means no CWD
// restriction; an empty non-nil slice means no session is visible.
func resolveListCWDs(sessionDir string, opt listOptions) ([]string, error) {
	if !opt.cwdRootsSet {
		return nil, nil
	}
	if len(opt.cwdRoots) == 0 {
		return []string{}, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return []string{}, err
	}
	stored, err := dao.NewSessionDAO(db.Bun()).DistinctCWDs(context.Background())
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(opt.cwdRoots))
	for _, root := range opt.cwdRoots {
		allowed[filepath.Clean(root)] = struct{}{}
	}
	resolved := make([]string, 0, len(stored))
	for _, cwd := range stored {
		if _, ok := allowed[filepath.Clean(cwd)]; ok {
			resolved = append(resolved, cwd)
		}
	}
	return resolved, nil
}

// CountWithMessages returns the number of sessions that contain at least one
// persisted conversation message. Empty sessions can be created transiently
// during startup or request setup and are not user-visible history.
//
// A search count is taken from the same single scan that produces a search
// page, so a caller that needs both does not pay for a second pass. The legacy
// entry point remains; callers that need both should prefer SearchAllDetailed.
func CountWithMessages(sessionDir string, opts ...ListOption) (int, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	var opt listOptions
	opt.messagesOnly = true
	for _, fn := range opts {
		fn(&opt)
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return 0, err
	}
	cwds, err := resolveListCWDs(sessionDir, opt)
	if err != nil {
		return 0, err
	}
	if opt.search != "" {
		scan, scanErr := scanSessionSearch(sessionDir, opt.search, 0, 0, listSQLFilter(opt, cwds))
		if scanErr != nil {
			return 0, scanErr
		}
		return scan.total, nil
	}
	filter := listSQLFilter(opt, cwds)
	filter.Search = opt.search
	return dao.NewSessionDAO(db.Bun()).Count(context.Background(), filter)
}

func CountAll(sessionDir string) (int, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return 0, err
	}
	return dao.NewSessionDAO(db.Bun()).Count(context.Background(), dao.SessionListFilter{})
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

type listOptions struct {
	limit                 int
	offset                int
	messagesOnly          bool
	search                string
	skipEventStorePreview bool
	cwdRoots              []string
	cwdRootsSet           bool
	projectID             string
	ungrouped             bool
}

type ListOption func(*listOptions)

func WithLimit(limit int) ListOption {
	return func(o *listOptions) {
		o.limit = limit
	}
}

func WithOffset(offset int) ListOption {
	return func(o *listOptions) {
		o.offset = offset
	}
}

// WithCWDRoots limits a listing to the directories authorized by the caller.
// Roots are cleaned and matched against the exact stored CWD spellings in SQL,
// so path aliases such as "/work/." remain valid while a sibling prefix such as
// "/work-other" never becomes visible. Calling it with no roots lists nothing.
func WithCWDRoots(roots []string) ListOption {
	return func(o *listOptions) {
		o.cwdRoots = append([]string(nil), roots...)
		o.cwdRootsSet = true
	}
}

// WithProjectScope limits a listing to one project, or to sessions with no
// project when projectID is empty. The DAO applies it as one indexed metadata
// predicate before pagination; adapters never filter a loaded global catalog.
func WithProjectScope(projectID string) ListOption {
	return func(o *listOptions) {
		o.projectID = strings.TrimSpace(projectID)
		o.ungrouped = o.projectID == ""
	}
}

// WithMessagesOnly limits session listings to sessions containing at least one
// persisted conversation message. This avoids loading transient empty sessions
// during history pagination.
func WithMessagesOnly() ListOption {
	return func(o *listOptions) {
		o.messagesOnly = true
	}
}

// WithSearch filters sessions by ID, work directory, channel metadata, or
// persisted message/session-info content. It is intended for session listings.
func WithSearch(search string) ListOption {
	return func(o *listOptions) {
		o.search = strings.TrimSpace(search)
	}
}

// WithDeferredEventStorePreview leaves EventStore preview/title projection to
// the caller's current page. Callers that sort and filter on cheap SQLite
// metadata first can use this to avoid replaying every EventStore transcript
// just to render the first page.
func WithDeferredEventStorePreview() ListOption {
	return func(o *listOptions) {
		o.skipEventStorePreview = true
	}
}

// InitWithBinding initializes a new session with a channel binding.
func (m *Manager) InitWithBinding(channelType, channelID string) error {
	if err := validateBinding(channelType, channelID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.initWithBindingLocked("", channelType, channelID)
}

// InitWithIDAndBinding initializes a session with a specific ID and channel binding.
func (m *Manager) InitWithIDAndBinding(id, channelType, channelID string) error {
	if err := validateBinding(channelType, channelID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.initWithBindingLocked(id, channelType, channelID)
}

func validateBinding(channelType, channelID string) error {
	if channelType == "" {
		channelType = "local"
	}
	if channelType == "local" && channelID != "" {
		return fmt.Errorf("local session cannot have channel ID")
	}
	if channelType != "local" && channelType != "wechat" && channelType != "feishu" && channelType != "qq" {
		return fmt.Errorf("unsupported channel type %q", channelType)
	}
	if channelType != "local" && channelID == "" {
		return fmt.Errorf("channel ID is required for %s session", channelType)
	}
	return nil
}

// Init initializes a new session with an auto-generated session ID.
// Must be called before appending entries.
func (m *Manager) Init() error {
	return m.InitWithID("")
}

// InitWithID initializes a new session using the provided session ID.
// If id is empty, a new random ID is generated.
func (m *Manager) InitWithID(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.initWithIDLocked(id)
}

func (m *Manager) initWithIDLocked(id string) error {
	return m.initWithBindingLocked(id, "local", "")
}

func (m *Manager) initWithBindingLocked(id, channelType, channelID string) error {
	explicitID := id != ""
	for attempt := 0; attempt < 8; attempt++ {
		now := time.Now()
		candidate := id
		if candidate == "" {
			candidate = GenerateID()
		}
		m.header = &Header{
			Type:        EntrySession,
			Version:     CurrentVersion,
			ID:          candidate,
			Timestamp:   now,
			Cwd:         m.cwd,
			ChannelType: channelType,
			ChannelID:   channelID,
		}
		m.entries = nil
		m.leafID = nil

		m.file = filepath.Join(m.sessionDir, fmt.Sprintf("%s_%s.db", now.Format("20060102-150405"), candidate))
		handlePath := ""

		// Write session ID to handle file only for per-channel user session directories.
		if strings.Contains(m.sessionDir, "channels") {
			dir := sessionDirForCwd(m.cwd, m.sessionDir)
			if err := os.MkdirAll(dir, 0700); err != nil {
				return fmt.Errorf("create session dir: %w", err)
			}
			m.file = filepath.Join(dir, fmt.Sprintf("%s_%s.db", now.Format("20060102-150405"), candidate))
			handlePath = m.file
		}

		// Session metadata remains in SQLite; transcript content starts in the
		// EventStore after the Runtime binds this new session.
		err := m.writeEntry(m.header)
		if err == nil {
			if handlePath != "" {
				if err := os.WriteFile(handlePath, []byte(candidate), 0600); err != nil {
					return fmt.Errorf("write session handle file: %w", err)
				}
			}
			return nil
		}
		if explicitID || !errors.Is(err, ErrSessionIDExists) {
			return err
		}
	}
	return fmt.Errorf("generate unique session ID: %w", ErrSessionIDExists)
}

func (m *Manager) ensureInitializedLocked() error {
	if m.file != "" {
		return nil
	}
	return m.initWithIDLocked("")
}

// OpenByID opens the session for cwd whose session ID matches sessionID.
// Supports prefix matching — if sessionID matches multiple sessions, an error is returned.
func OpenByID(cwd, sessionDir, sessionID string) (*Manager, error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}

	dbPath := filepath.Join(sessionDir, "sessions.db")

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("session %s not found for cwd %s", sessionID, cwd)
	}

	db, err := cachedDB(dbPath)
	if err != nil {
		return nil, err
	}

	sessionDAO := dao.NewSessionDAO(db.Bun())
	exactID, err := sessionDAO.FindExact(context.Background(), "sessions", sessionID)
	if err == nil {
		row, headerErr := sessionDAO.Header(context.Background(), "sessions", sessionID)
		if headerErr == nil && row.CWD == cwd {
			return openSessionFromDB(exactID, sessionDir)
		}
	}
	matches, err := sessionDAO.PrefixIDs(context.Background(), "sessions", cwd, sessionID)
	if err != nil {
		return nil, err
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("session %s not found for cwd %s", sessionID, cwd)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("session ID %s is ambiguous for cwd %s", sessionID, cwd)
	}

	return openSessionFromDB(matches[0], sessionDir)
}

// OpenByIDExact opens a session by exact session ID regardless of cwd.
// sessionOpenByIDExactCount counts OpenByIDExact entry into the canonical
// open path. It is package-local test telemetry with no ownership meaning; list
// and search assertions use it to prove that a projection does not fall back to
// replaying every session.
var sessionOpenByIDExactCount atomic.Uint64

func sessionOpenedByIDExactCount() uint64 { return sessionOpenByIDExactCount.Load() }

// sessionListRowsReadCount counts rows materialized by the non-search session
// list SQL. It is package-local test telemetry with no ownership meaning; ACP
// pagination tests use it to prove that a page is read in SQL instead of loading
// the whole catalog and slicing it afterwards.
var sessionListRowsReadCount atomic.Uint64

// SessionListRowsRead reports the cumulative number of session-list rows read by
// this process. Callers should treat it as diagnostic/test telemetry, not state.
func SessionListRowsRead() uint64 { return sessionListRowsReadCount.Load() }

// OpenByIDExactCallCount reports the process-local number of OpenByIDExact
// calls. It is test telemetry used to prove that list/search projections do not
// fall back to replaying every session; it carries no ownership or lifecycle
// meaning and must never be used as production control flow.
func OpenByIDExactCallCount() uint64 { return sessionOpenByIDExactCount.Load() }

func OpenByIDExact(sessionDir, sessionID string) (*Manager, error) {
	sessionOpenByIDExactCount.Add(1)
	if sessionID == "" {
		return nil, fmt.Errorf("session id is empty")
	}
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	dbPath := filepath.Join(sessionDir, "sessions.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	return openSessionFromDB(sessionID, sessionDir)
}

// LatestAdditionalDirectoriesByID reads the replayed directory binding for a
// session without exposing SQLite details to protocol adapters.
func LatestAdditionalDirectoriesByID(sessionDir, sessionID string) ([]string, error) {
	m, err := OpenByIDExact(sessionDir, sessionID)
	if err != nil {
		return nil, err
	}
	entry, ok := m.GetLatestAdditionalDirectories()
	if !ok {
		return []string{}, nil
	}
	return append([]string(nil), entry.Directories...), nil
}

// LatestModelChangeByID reads the replayed provider/model binding for a
// session without exposing SQLite details to protocol adapters.
func LatestModelChangeByID(sessionDir, sessionID string) (ModelChangeEntry, bool, error) {
	m, err := OpenByIDExact(sessionDir, sessionID)
	if err != nil {
		return ModelChangeEntry{}, false, err
	}
	entry, ok := m.GetLatestModelChange()
	return entry, ok, nil
}

// SessionBindings is the latest persisted front-end-neutral binding state of a
// session: provider/model, execution mode, thinking level, and additional
// directory roots. List projections use it instead of replaying a whole
// transcript just to recover a handful of metadata entries.
type SessionBindings struct {
	ModelChange              ModelChangeEntry
	HasModelChange           bool
	ModeChange               ModeChangeEntry
	HasModeChange            bool
	ThinkingLevelChange      ThinkingLevelChangeEntry
	HasThinkingLevelChange   bool
	AdditionalDirectories    AdditionalDirectoriesEntry
	HasAdditionalDirectories bool
}

var sessionBindingEntryTypes = []string{
	string(EntryModelChange),
	string(EntryModeChange),
	string(EntryThinkingChange),
	string(EntryAdditionalDirectories),
}

// LatestSessionBindings reads the newest binding entries for the requested
// sessions without replaying their message transcripts. Legacy SQLite sessions
// are resolved by one indexed metadata query. EventStore sessions use the
// fingerprint-cached read-only display projection (the same one session lists
// use), falling back to the canonical session open only if that projection is
// unavailable. Missing sessions and corrupt metadata rows are omitted rather
// than failing the whole projection.
func LatestSessionBindings(sessionDir string, sessionIDs []string) (map[string]SessionBindings, error) {
	result := make(map[string]SessionBindings, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return result, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return result, nil
	}
	sessionDAO := dao.NewSessionDAO(db.Bun())
	stores, err := sessionDAO.ContentStores(context.Background(), sessionIDs)
	if err != nil {
		return nil, err
	}
	legacyIDs := make([]string, 0, len(sessionIDs))
	eventStoreIDs := make([]string, 0, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		if stores[sessionID] == "event_store" {
			eventStoreIDs = append(eventStoreIDs, sessionID)
			continue
		}
		legacyIDs = append(legacyIDs, sessionID)
	}
	if len(legacyIDs) > 0 {
		records, err := sessionDAO.LatestEntriesByTypes(context.Background(), legacyIDs, sessionBindingEntryTypes)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			state := result[record.SessionID]
			if !applySessionBindingEntry(&state, record.Type, record.Data) {
				continue
			}
			result[record.SessionID] = state
		}
	}
	if len(eventStoreIDs) > 0 {
		resolved := make(map[string]struct{}, len(eventStoreIDs))
		if projections, err := loadDisplayProjections(context.Background(), sessionDir, eventStoreIDs); err == nil {
			for _, sessionID := range eventStoreIDs {
				if state, ok := projections[sessionID]; ok {
					result[sessionID] = state.Bindings
					resolved[sessionID] = struct{}{}
				}
			}
		}
		missing := make([]string, 0, len(eventStoreIDs))
		for _, sessionID := range eventStoreIDs {
			if _, ok := resolved[sessionID]; !ok {
				missing = append(missing, sessionID)
			}
		}
		eventStoreIDs = missing
		prefetchEventStoreDisplays(sessionDir, eventStoreIDs)
	}
	for _, sessionID := range eventStoreIDs {
		if state, ok := loadEventStoreDisplay(sessionDir, sessionID); ok {
			result[sessionID] = state.Bindings
		}
		// A missing derived row is repaired by the bounded background backfill.
		// The list path must never open the canonical EventStore just to read
		// display bindings: that is exactly the page-scoped read this projection
		// exists to avoid.
	}
	return result, nil
}

// applySessionBindingEntry decodes one persisted metadata row into state. It
// reports whether the row was a recognized binding entry with a valid payload.
func applySessionBindingEntry(state *SessionBindings, entryType, data string) bool {
	switch EntryType(entryType) {
	case EntryModelChange:
		var entry ModelChangeEntry
		if json.Unmarshal([]byte(data), &entry) != nil {
			return false
		}
		state.ModelChange, state.HasModelChange = entry, true
	case EntryModeChange:
		var entry ModeChangeEntry
		if json.Unmarshal([]byte(data), &entry) != nil {
			return false
		}
		state.ModeChange, state.HasModeChange = entry, true
	case EntryThinkingChange:
		var entry ThinkingLevelChangeEntry
		if json.Unmarshal([]byte(data), &entry) != nil {
			return false
		}
		state.ThinkingLevelChange, state.HasThinkingLevelChange = entry, true
	case EntryAdditionalDirectories:
		var entry AdditionalDirectoriesEntry
		if json.Unmarshal([]byte(data), &entry) != nil {
			return false
		}
		state.AdditionalDirectories, state.HasAdditionalDirectories = entry, true
	default:
		return false
	}
	return true
}

// findHandleForID finds the .db handle file that contains the given session ID.
func findHandleForID(dir, sessionID string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		// Skip sessions.db itself
		if e.Name() == "sessions.db" || strings.HasPrefix(e.Name(), "sessions.db-") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(data)) == sessionID {
			return path
		}
		// Also check filename pattern: timestamp_id.db
		base := strings.TrimSuffix(e.Name(), ".db")
		if idx := strings.Index(base, "_"); idx >= 0 {
			if strings.HasPrefix(base[idx+1:], sessionID) {
				return path
			}
		}
	}
	return ""
}

// openSessionFromDB reconstructs a Manager directly from the SQLite database
// when no handle file is available.
func openSessionFromDB(sessionID, dir string) (*Manager, error) {
	m := &Manager{
		sessionDir: dir,
	}

	dbPath := filepath.Join(dir, "sessions.db")
	db, err := cachedDB(dbPath)
	if err != nil {
		return nil, err
	}
	timestampStr, err := dao.NewSessionDAO(db.Bun()).Timestamp(context.Background(), "sessions", sessionID)
	if err != nil && err != dao.ErrNoRows {
		provider.DebugLogf("session open %q read timestamp: %v", sessionID, err)
	}

	if timestampStr != "" {
		ts, _ := time.Parse(time.RFC3339Nano, timestampStr)
		if ts.IsZero() {
			ts, _ = time.Parse(time.RFC3339, timestampStr)
		}
		if !ts.IsZero() {
			m.file = filepath.Join(dir, fmt.Sprintf("%s_%s.db", ts.Format("20060102-150405"), sessionID))
		}
	}

	if m.file == "" {
		m.file = filepath.Join(dir, sessionID+".db")
	}

	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

func sessionFileID(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, ".db")
	if idx := strings.Index(base, "_"); idx >= 0 {
		return base[idx+1:]
	}
	if base == "" || base == "active" || base == "sessions" {
		return ""
	}
	if len(base) >= 8 {
		return base
	}
	return ""
}

// persistedContentStoreLocked reports whether the session's *persisted*
// content_store selected the EventStore. The caller holds m.mu.
func (m *Manager) persistedContentStoreLocked(ctx context.Context) (bool, error) {
	if m.header == nil || m.header.ID == "" {
		return false, fmt.Errorf("session header is unavailable")
	}
	var usesEventStore bool
	err := m.withDB(func(db *dao.Database) error {
		uses, err := sessionUsesEventStore(ctx, db, m.header.ID)
		usesEventStore = uses
		return err
	})
	return usesEventStore, err
}

// resolveContentStoreLocked reports whether writes must go to the EventStore,
// adopting the canonical view when the persisted content store changed under
// this handle. The caller holds m.mu.
//
// The persisted column, not the in-memory mode, decides where content lives.
// The read is skipped once this handle already writes the EventStore: a session
// never moves back to the legacy store, so the hot path stays query-free while
// the direction that can actually go stale — a handle loaded before another
// Manager migrated the session — is re-checked before every legacy append.
func (m *Manager) resolveContentStoreLocked(ctx context.Context) (bool, error) {
	if m.eventStoreMode {
		return true, nil
	}
	if m.subAgent {
		// Sub-agent records live in the isolated sub_entries compatibility store
		// and never select the root EventStore.
		return false, nil
	}
	usesEventStore, err := m.persistedContentStoreLocked(ctx)
	if err != nil {
		return false, err
	}
	if !usesEventStore {
		return false, nil
	}
	// The session was migrated while this handle stayed on the legacy transcript.
	// Adopt the committed log before writing so the next entry chains onto the
	// canonical leaf instead of the retired SQLite one.
	if err := m.reloadLocked(ctx); err != nil {
		return false, fmt.Errorf("adopt session event store: %w", err)
	}
	if !m.eventStoreMode {
		return false, ErrSessionContentStoreChanged
	}
	return true, nil
}

// appendEntryLocked persists one entry through the session's authoritative
// content store and records it in the in-memory view. The caller holds m.mu.
//
// build runs after the store has been resolved for this attempt, so the entry
// always chains onto the leaf of the transcript it is about to be written to
// (adopting the EventStore changes that leaf). A store that flips between
// resolution and the legacy leaf check is adopted and retried exactly once; the
// failed attempt committed nothing because the leaf check runs before any insert
// in the same transaction.
func (m *Manager) appendEntryLocked(ctx context.Context, build func(parent *string) (interface{}, error)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for attempt := 0; ; attempt++ {
		usesEventStore, err := m.resolveContentStoreLocked(ctx)
		if err != nil {
			return "", err
		}
		entry, err := build(cloneLeafID(m.leafID))
		if err != nil {
			return "", err
		}
		id, _, _, _ := getEntryMetadata(entry)
		if id == "" {
			return "", fmt.Errorf("session entry has no ID")
		}
		if usesEventStore {
			ids, err := m.appendEventStoreEntriesLocked(ctx, "", "", []interface{}{entry})
			if err != nil {
				return "", err
			}
			return ids[0], nil
		}
		if err := m.writeEntry(entry); err != nil {
			if attempt == 0 && errors.Is(err, errContentStoreFlipped) {
				continue
			}
			return "", err
		}
		m.entries = append(m.entries, entry)
		m.leafID = &id
		return id, nil
	}
}

func cloneLeafID(leaf *string) *string {
	if leaf == nil {
		return nil
	}
	value := *leaf
	return &value
}

// AppendMessage adds a message entry.
func (m *Manager) AppendMessage(msg provider.Message) (string, error) {
	msg, _ = provider.NormalizeMessage(msg)
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return MessageEntry{
			EntryBase: EntryBase{
				Type:      EntryMessage,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			Message: msg,
		}, nil
	})
}

// AppendMessages persists an ordered batch of conversation messages, folding
// one agent iteration's worth of tool results into a bounded number of write
// transactions (see maxEntriesPerTransaction) instead of one transaction per
// message. Entries are chained parent-to-child in order; the lease fence and
// the leaf-conflict check run once per transaction and provide the same
// guarantees AppendMessage provides per entry. On failure no entry of the
// failing transaction is persisted while messages committed by earlier chunk
// transactions stay durable — the same contract as a sequence of
// AppendMessage calls failing halfway through.
func (m *Manager) AppendMessages(msgs []provider.Message) ([]string, error) {
	if len(msgs) == 0 {
		return nil, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return nil, err
	}
	ctx := context.Background()
	// A flip between chunks cannot be retried safely: earlier chunks are already
	// committed to the store this call started on. Only a flip before the first
	// chunk (nothing committed yet) self-heals by adopting the EventStore.
	for attempt := 0; ; attempt++ {
		usesEventStore, err := m.resolveContentStoreLocked(ctx)
		if err != nil {
			return nil, err
		}
		if usesEventStore {
			return m.appendEventStoreMessagesLocked(ctx, msgs)
		}
		ids, err := m.appendLegacyMessageChunksLocked(msgs)
		if err == nil {
			return ids, nil
		}
		if attempt == 0 && len(ids) == 0 && errors.Is(err, errContentStoreFlipped) {
			continue
		}
		return nil, err
	}
}

// appendEventStoreMessagesLocked chains a whole batch onto the canonical leaf
// and commits it as one bounded EventStore append. The caller holds m.mu.
func (m *Manager) appendEventStoreMessagesLocked(ctx context.Context, msgs []provider.Message) ([]string, error) {
	entries := make([]interface{}, len(msgs))
	parent := cloneLeafID(m.leafID)
	now := time.Now()
	for i, msg := range msgs {
		msg, _ = provider.NormalizeMessage(msg)
		id := GenerateID()
		entries[i] = MessageEntry{EntryBase: EntryBase{Type: EntryMessage, ID: id, ParentID: parent, Timestamp: now}, Message: msg}
		entryID := id
		parent = &entryID
	}
	return m.appendEventStoreEntriesLocked(ctx, "", "", entries)
}

// appendLegacyMessageChunksLocked keeps the bounded legacy chunking contract and
// returns the IDs of the chunks that committed. The caller holds m.mu.
func (m *Manager) appendLegacyMessageChunksLocked(msgs []provider.Message) ([]string, error) {
	ids := make([]string, 0, len(msgs))
	for start := 0; start < len(msgs); start += maxEntriesPerTransaction {
		end := min(start+maxEntriesPerTransaction, len(msgs))
		chunk := msgs[start:end]
		batch := make([]MessageEntry, len(chunk))
		chunkIDs := make([]string, len(chunk))
		now := time.Now()
		parent := cloneLeafID(m.leafID)
		for i, msg := range chunk {
			msg, _ = provider.NormalizeMessage(msg)
			id := GenerateID()
			chunkIDs[i] = id
			batch[i] = MessageEntry{
				EntryBase: EntryBase{
					Type:      EntryMessage,
					ID:        id,
					ParentID:  parent,
					Timestamp: now,
				},
				Message: msg,
			}
			// Each entry parents the previous one; copy the ID so a later
			// append reallocating ids cannot alias the pointer.
			entryID := id
			parent = &entryID
		}
		if err := m.writeEntries(batch); err != nil {
			return ids, err
		}
		for i := range batch {
			m.entries = append(m.entries, batch[i])
		}
		ids = append(ids, chunkIDs...)
		lastID := chunkIDs[len(chunkIDs)-1]
		m.leafID = &lastID
	}
	return ids, nil
}

// AppendModelChange records a model change.
func (m *Manager) AppendModelChange(providerName, modelID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return ModelChangeEntry{
			EntryBase: EntryBase{
				Type:      EntryModelChange,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			Provider: providerName,
			ModelID:  modelID,
		}, nil
	})
}

// AppendModeChange records a session execution mode change.
func (m *Manager) AppendModeChange(mode string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return ModeChangeEntry{
			EntryBase: EntryBase{
				Type:      EntryModeChange,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			Mode: mode,
		}, nil
	})
}

// AppendThinkingLevelChange records a thinking level change.
func (m *Manager) AppendThinkingLevelChange(level string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return ThinkingLevelChangeEntry{
			EntryBase: EntryBase{
				Type:      EntryThinkingChange,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			ThinkingLevel: level,
		}, nil
	})
}

// AppendAdditionalDirectories records a complete replacement of the
// session's additional directory roots.
func (m *Manager) AppendAdditionalDirectories(directories []string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return AdditionalDirectoriesEntry{
			EntryBase:   EntryBase{Type: EntryAdditionalDirectories, ID: GenerateID(), ParentID: parent, Timestamp: time.Now()},
			Directories: append([]string(nil), directories...),
		}, nil
	})
}

// AppendCompaction records a context compaction.
func (m *Manager) AppendCompaction(summary, firstKeptEntryID string, tokensBefore int) (string, error) {
	return m.AppendCompactionWithUser(summary, firstKeptEntryID, "", tokensBefore)
}

func (m *Manager) AppendCompactionWithUser(summary, firstKeptEntryID, pinnedUser string, tokensBefore int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	// The version chain is derived from the transcript this attempt writes to,
	// so it is computed after the content store has been resolved (adopting the
	// EventStore changes the in-memory entries).
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		summaryVersion := 1
		previousCompactionID := ""
		if previous, ok := latestCompactionLocked(m.entries); ok {
			previousCompactionID = previous.ID
			if previous.SummaryVersion > 0 {
				summaryVersion = previous.SummaryVersion + 1
			} else {
				summaryVersion = 2
			}
		}
		return CompactionEntry{
			EntryBase: EntryBase{
				Type:      EntryCompaction,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			Summary:              summary,
			FirstKeptEntry:       firstKeptEntryID,
			PinnedUserEntry:      pinnedUser,
			TokensBefore:         tokensBefore,
			SummaryVersion:       summaryVersion,
			PreviousCompactionID: previousCompactionID,
			LastSummarizedEntry:  lastSummarizedEntryIDLocked(m.entries, firstKeptEntryID),
		}, nil
	})
}

// AppendContentOverride records an append-only replacement of a persisted
// message entry's content. Replay substitutes msg for the target entry while
// the original entry stays in the log for audit. It is the durable half of the
// provider content-rejection recovery: when a provider permanently refuses an
// image, the Runtime strips it in memory and records the override so every
// later replay (this process or a reload) never re-sends the refused content.
func (m *Manager) AppendContentOverride(targetEntryID string, msg provider.Message, reason, code string) (string, error) {
	if strings.TrimSpace(targetEntryID) == "" {
		return "", fmt.Errorf("content override target entry ID is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	msg, _ = provider.NormalizeMessage(msg)
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		// Validate against the transcript this attempt writes to: a store flip
		// changes which entries are replayable.
		found := false
		for _, entry := range m.entries {
			if message, ok := entry.(MessageEntry); ok && message.ID == targetEntryID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("content override target %s is not a message entry", targetEntryID)
		}
		return ContentOverrideEntry{
			EntryBase: EntryBase{
				Type:      EntryContentOverride,
				ID:        GenerateID(),
				ParentID:  parent,
				Timestamp: time.Now(),
			},
			TargetEntryID: targetEntryID,
			Message:       cloneMessage(msg),
			Reason:        reason,
			Code:          code,
		}, nil
	})
}

func latestCompactionLocked(entries []interface{}) (CompactionEntry, bool) {
	for i := len(entries) - 1; i >= 0; i-- {
		if entry, ok := entries[i].(CompactionEntry); ok {
			return entry, true
		}
	}
	return CompactionEntry{}, false
}

func lastSummarizedEntryIDLocked(entries []interface{}, firstKeptEntryID string) string {
	state := buildReplayState(entries)
	if firstKeptEntryID == "" {
		for i := len(state.entryIDs) - 1; i >= 0; i-- {
			if state.entryIDs[i] != "" {
				return state.entryIDs[i]
			}
		}
		return ""
	}
	for i, id := range state.entryIDs {
		if id != firstKeptEntryID {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if state.entryIDs[j] != "" {
				return state.entryIDs[j]
			}
		}
		return ""
	}
	return ""
}

// AppendSessionInfo records a session display name. It is retained for
// compatibility; new callers should use AppendSessionTitle with a source.
func (m *Manager) AppendSessionInfo(name string) (string, error) {
	return m.AppendSessionTitle(name, "manual")
}

// AppendSessionTitle records a session display name and its origin.
func (m *Manager) AppendSessionTitle(name, source string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("session title is required")
	}
	if source != "manual" && source != "auto" {
		return "", fmt.Errorf("invalid session title source")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureInitializedLocked(); err != nil {
		return "", err
	}
	return m.appendEntryLocked(context.Background(), func(parent *string) (interface{}, error) {
		return SessionInfoEntry{
			EntryBase: EntryBase{Type: EntrySessionInfo, ID: GenerateID(), ParentID: parent, Timestamp: time.Now()},
			Name:      name,
			Source:    source,
		}, nil
	})
}

// ReplayState is the reconstructed conversation state after applying compactions.
type ReplayState struct {
	Messages []provider.Message
	EntryIDs []string
}

// GetMessages extracts all messages from the current branch.
func (m *Manager) GetMessages() []provider.Message {
	state := m.GetReplayState()
	return state.Messages
}

func (m *Manager) RecentMessagesUntil(stop func(provider.Message) bool) []provider.Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var recent []provider.Message
	for index := len(m.entries) - 1; index >= 0; index-- {
		entry, ok := m.entries[index].(MessageEntry)
		if !ok || entry.Message.SystemInjected || entry.Message.Role == "toolResult" {
			continue
		}
		recent = append(recent, entry.Message)
		if stop(entry.Message) {
			break
		}
	}
	return recent
}

// GetReplayState returns the current branch after applying compaction entries.
func (m *Manager) GetReplayState() ReplayState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	state := buildReplayState(m.entries)
	return ReplayState{
		Messages: state.messages,
		EntryIDs: state.entryIDs,
	}
}

// GetLeafID returns the current leaf entry ID.
func (m *Manager) GetLeafID() *string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.leafID == nil {
		return nil
	}
	leafID := *m.leafID
	return &leafID
}

// GetLatestCompaction returns the newest compaction entry in the current session.
func (m *Manager) GetLatestCompaction() (CompactionEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return latestCompactionLocked(m.entries)
}

// GetLatestModelChange returns the newest model binding in the session.
func (m *Manager) GetLatestModelChange() (ModelChangeEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.bindingOverrides != nil && m.bindingOverrides.HasModelChange {
		return m.bindingOverrides.ModelChange, true
	}
	for i := len(m.entries) - 1; i >= 0; i-- {
		if entry, ok := m.entries[i].(ModelChangeEntry); ok {
			return entry, true
		}
	}
	return ModelChangeEntry{}, false
}

// GetLatestModeChange returns the newest session mode in the session.
func (m *Manager) GetLatestModeChange() (ModeChangeEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.bindingOverrides != nil && m.bindingOverrides.HasModeChange {
		return m.bindingOverrides.ModeChange, true
	}
	for i := len(m.entries) - 1; i >= 0; i-- {
		if entry, ok := m.entries[i].(ModeChangeEntry); ok {
			return entry, true
		}
	}
	return ModeChangeEntry{}, false
}

// GetLatestThinkingLevelChange returns the newest thinking level in the session.
func (m *Manager) GetLatestThinkingLevelChange() (ThinkingLevelChangeEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.bindingOverrides != nil && m.bindingOverrides.HasThinkingLevelChange {
		return m.bindingOverrides.ThinkingLevelChange, true
	}
	for i := len(m.entries) - 1; i >= 0; i-- {
		if entry, ok := m.entries[i].(ThinkingLevelChangeEntry); ok {
			return entry, true
		}
	}
	return ThinkingLevelChangeEntry{}, false
}

// GetLatestAdditionalDirectories returns the latest complete directory-root
// binding persisted in this session.
func (m *Manager) GetLatestAdditionalDirectories() (AdditionalDirectoriesEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.bindingOverrides != nil && m.bindingOverrides.HasAdditionalDirectories {
		entry := m.bindingOverrides.AdditionalDirectories
		entry.Directories = append([]string(nil), entry.Directories...)
		return entry, true
	}
	for i := len(m.entries) - 1; i >= 0; i-- {
		if entry, ok := m.entries[i].(AdditionalDirectoriesEntry); ok {
			entry.Directories = append([]string(nil), entry.Directories...)
			return entry, true
		}
	}
	return AdditionalDirectoriesEntry{}, false
}

// GetLatestSessionInfo returns the newest session title entry.
func (m *Manager) GetLatestSessionInfo() (SessionInfoEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := len(m.entries) - 1; i >= 0; i-- {
		if entry, ok := m.entries[i].(SessionInfoEntry); ok {
			return entry, true
		}
	}
	return SessionInfoEntry{}, false
}

// GetFile returns the session file path.
func (m *Manager) GetFile() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.file
}

// Partial reports whether this Manager currently holds only tail history for
// display. Callers that need canonical replay or an append must Reload first.
func (m *Manager) Partial() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.partial
}

// GetSessionDir returns the root directory containing this manager's shared
// sessions database. Runtime extensions use it for auxiliary session tables.
func (m *Manager) GetSessionDir() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.sessionDir == "" && m.file != "" {
		return filepath.Dir(resolveDBPath(m.file))
	}
	return m.sessionDir
}

// GetHeader returns the session header.
func (m *Manager) GetHeader() *Header {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.header == nil {
		return nil
	}
	header := *m.header
	return &header
}

// StartConversationTurn opens the durable boundary used by Session fork
// resolution. It is intentionally optional on session.Store so transient and
// in-memory agents do not need a SQLite turn index.
func (m *Manager) StartConversationTurn(turnID, intentID, runID string) error {
	if m == nil {
		return fmt.Errorf("session manager is nil")
	}
	m.mu.Lock()
	if err := m.ensureInitializedLocked(); err != nil {
		m.mu.Unlock()
		return err
	}
	sessionDir, sessionID, file := m.sessionDir, m.header.ID, m.file
	usesEventStore, err := m.resolveContentStoreLocked(context.Background())
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if usesEventStore {
		err := m.startEventStoreTurnLocked(context.Background(), ConversationTurn{ID: turnID, SessionID: sessionID, IntentID: intentID, RunID: runID})
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	if sessionDir == "" {
		sessionDir = filepath.Dir(resolveDBPath(file))
	}
	if err := StartConversationTurn(sessionDir, ConversationTurn{ID: turnID, SessionID: sessionID, IntentID: intentID, RunID: runID}); err != nil {
		return err
	}
	if err := m.Reload(); err != nil {
		if cleanupErr := EndConversationTurn(sessionDir, sessionID, turnID, "failed", "turn_reload", time.Now()); cleanupErr != nil {
			return fmt.Errorf("reload session after starting conversation turn: %w (turn cleanup: %v)", err, cleanupErr)
		}
		return err
	}
	return nil
}

// EndConversationTurn closes the durable boundary used by Session fork
// resolution. It is safe for callers to report failed, cancelled and
// incomplete outcomes; all are terminal turn states.
func (m *Manager) EndConversationTurn(turnID, status, stopReason string) error {
	if m == nil {
		return fmt.Errorf("session manager is not initialized")
	}
	m.mu.RLock()
	if m.header == nil {
		m.mu.RUnlock()
		return fmt.Errorf("session manager is not initialized")
	}
	sessionDir, sessionID, file := m.sessionDir, m.header.ID, m.file
	m.mu.RUnlock()
	if sessionDir == "" {
		sessionDir = filepath.Dir(resolveDBPath(file))
	}
	m.mu.Lock()
	usesEventStore, err := m.resolveContentStoreLocked(context.Background())
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if usesEventStore {
		err := m.endEventStoreTurnLocked(context.Background(), turnID, status, stopReason)
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	if err := EndConversationTurn(sessionDir, sessionID, turnID, status, stopReason, time.Now()); err != nil {
		return err
	}
	return m.Reload()
}

func buildReplayState(entries []interface{}) replayState {
	overrides := messageContentOverrides(entries)
	state := replayState{}
	for _, entry := range entries {
		switch e := entry.(type) {
		case MessageEntry:
			msg := e.Message
			if replacement, ok := overrides[e.ID]; ok {
				msg = replacement
			}
			state.messages = append(state.messages, cloneMessage(msg))
			state.entryIDs = append(state.entryIDs, e.ID)
		case CompactionEntry:
			applyCompactionEntry(&state, e)
		}
	}
	return state
}

// messageContentOverrides collects the newest content override for each target
// message entry. The overrides are resolved before any message is appended
// because an override entry is appended after its target, so a single forward
// pass cannot see it in time. Later overrides for the same target win.
func messageContentOverrides(entries []interface{}) map[string]provider.Message {
	overrides := make(map[string]provider.Message)
	for _, entry := range entries {
		e, ok := entry.(ContentOverrideEntry)
		if !ok || e.TargetEntryID == "" {
			continue
		}
		overrides[e.TargetEntryID] = e.Message
	}
	return overrides
}

type sequencedReplayState struct {
	messages []SequencedMessage
	entryIDs []string
}

func applySequencedCompactionEntry(state *sequencedReplayState, entry CompactionEntry, seq int64) {
	if state == nil {
		return
	}

	summary := provider.NewSystemInjectedUserMessage(entry.Summary)
	if entry.FirstKeptEntry == "" {
		state.messages = []SequencedMessage{{
			Seq:     seq,
			EntryID: entry.ID,
			Message: summary,
		}}
		state.entryIDs = []string{entry.ID}
		return
	}

	firstKept := -1
	for i, id := range state.entryIDs {
		if id == entry.FirstKeptEntry {
			firstKept = i
			break
		}
	}
	if firstKept < 0 {
		// Tolerant fallback: the first-kept entry may belong to a different
		// branch. Keep the full history instead of guessing, but surface the
		// skip so silent compaction loss is observable.
		log.Printf("[session] warning: sequenced compaction %s skipped at seq %d, first kept entry %q not found in replay state", entry.ID, seq, entry.FirstKeptEntry)
		return
	}
	if firstKept > len(state.messages) || firstKept > len(state.entryIDs) {
		log.Printf("[session] warning: sequenced compaction %s skipped at seq %d, replay state out of sync (firstKept=%d messages=%d entryIDs=%d)", entry.ID, seq, firstKept, len(state.messages), len(state.entryIDs))
		return
	}

	if entry.PinnedUserEntry != "" {
		user := slices.Index(state.entryIDs[:firstKept], entry.PinnedUserEntry)
		if user < 0 {
			return
		}
		firstKept--
		state.messages[firstKept] = state.messages[user]
		state.entryIDs[firstKept] = entry.PinnedUserEntry
	}
	nextMessages := make([]SequencedMessage, 0, 1+len(state.messages[firstKept:]))
	nextMessages = append(nextMessages, SequencedMessage{
		Seq:     seq,
		EntryID: entry.ID,
		Message: summary,
	})
	for _, msg := range state.messages[firstKept:] {
		cloned := msg
		cloned.Message = cloneMessage(msg.Message)
		cloned.Message.Usage = nil
		nextMessages = append(nextMessages, cloned)
	}

	nextEntryIDs := make([]string, 0, 1+len(state.entryIDs[firstKept:]))
	nextEntryIDs = append(nextEntryIDs, entry.ID)
	nextEntryIDs = append(nextEntryIDs, append([]string(nil), state.entryIDs[firstKept:]...)...)

	state.messages = nextMessages
	state.entryIDs = nextEntryIDs
}

func applyCompactionEntry(state *replayState, entry CompactionEntry) {
	if state == nil {
		return
	}

	summary := provider.NewSystemInjectedUserMessage(entry.Summary)
	if entry.FirstKeptEntry == "" {
		state.messages = []provider.Message{summary}
		state.entryIDs = []string{""}
		return
	}

	firstKept := -1
	for i, id := range state.entryIDs {
		if id == entry.FirstKeptEntry {
			firstKept = i
			break
		}
	}
	if firstKept < 0 {
		// Tolerant fallback: the first-kept entry may belong to a different
		// branch. Keep the full history instead of guessing, but surface the
		// skip so silent compaction loss is observable.
		log.Printf("[session] warning: compaction %s skipped, first kept entry %q not found in replay state", entry.ID, entry.FirstKeptEntry)
		return
	}
	// Guard against message/entryID slices that may be out of sync to avoid
	// slicing out of bounds below.
	if firstKept > len(state.messages) || firstKept > len(state.entryIDs) {
		log.Printf("[session] warning: compaction %s skipped, replay state out of sync (firstKept=%d messages=%d entryIDs=%d)", entry.ID, firstKept, len(state.messages), len(state.entryIDs))
		return
	}

	if entry.PinnedUserEntry != "" {
		user := slices.Index(state.entryIDs[:firstKept], entry.PinnedUserEntry)
		if user < 0 {
			return
		}
		firstKept--
		state.messages[firstKept] = state.messages[user]
		state.entryIDs[firstKept] = entry.PinnedUserEntry
	}
	nextMessages := make([]provider.Message, 0, 1+len(state.messages[firstKept:]))
	nextMessages = append(nextMessages, summary)
	for _, msg := range state.messages[firstKept:] {
		cloned := cloneMessage(msg)
		cloned.Usage = nil
		nextMessages = append(nextMessages, cloned)
	}

	nextEntryIDs := make([]string, 0, 1+len(state.entryIDs[firstKept:]))
	nextEntryIDs = append(nextEntryIDs, "")
	nextEntryIDs = append(nextEntryIDs, append([]string(nil), state.entryIDs[firstKept:]...)...)

	state.messages = nextMessages
	state.entryIDs = nextEntryIDs
}

func cloneMessage(msg provider.Message) provider.Message {
	msg, _ = provider.NormalizeMessage(msg)
	cloned := msg
	if len(msg.Contents) > 0 {
		cloned.Contents = make([]provider.ContentBlock, len(msg.Contents))
		for i, block := range msg.Contents {
			cloned.Contents[i] = cloneContentBlock(block)
		}
	}
	if msg.Usage != nil {
		usage := *msg.Usage
		cloned.Usage = &usage
	}
	return cloned
}

func cloneContentBlock(block provider.ContentBlock) provider.ContentBlock {
	cloned := block
	if block.Image != nil {
		image := *block.Image
		cloned.Image = &image
	}
	if block.Audio != nil {
		audio := *block.Audio
		cloned.Audio = &audio
	}
	if block.Video != nil {
		video := *block.Video
		cloned.Video = &video
	}
	if block.File != nil {
		file := *block.File
		cloned.File = &file
	}
	if block.ToolCall != nil {
		toolCall := *block.ToolCall
		toolCall.Arguments = append([]byte(nil), block.ToolCall.Arguments...)
		cloned.ToolCall = &toolCall
	}
	if block.CacheControl != nil {
		cacheControl := *block.CacheControl
		cloned.CacheControl = &cacheControl
	}
	return cloned
}

// resolveDBPath determines the path to the shared sessions.db for a given session file.
//
// The mapping is heuristic and assumes the on-disk layout owned by this
// package: session handles live either in a per-project directory whose name
// contains "--" (the encoded-cwd convention, sharing one sessions.db in the
// session root) or in a per-user messaging channel directory under a
// "channels" path element (sessions.db beside the handles). A custom
// sessionDir that happens to contain "--" or "/channels/" will resolve to the
// corresponding layout; callers providing non-standard directories must
// follow those layout conventions.
func resolveDBPath(sessionFilePath string) string {
	clean := filepath.Clean(sessionFilePath)
	dir := filepath.Dir(clean)

	// If inside standard session dir --<encoded>--, use the shared DB in the parent session root.
	if strings.Contains(filepath.Base(dir), "--") {
		return filepath.Join(filepath.Dir(dir), "sessions.db")
	}

	// If inside messaging channel per-user sessions dir, use the DB beside active/archive handles.
	if strings.Contains(clean, string(filepath.Separator)+"channels"+string(filepath.Separator)) {
		return filepath.Join(dir, "sessions.db")
	}

	// If dir is "." or empty, or does not exist, use default home fallback if possible
	if dir == "." || dir == "" {
		return filepath.Join(platform.SessionDir(), "sessions.db")
	}

	return filepath.Join(dir, "sessions.db")
}

func (m *Manager) withDB(fn func(*dao.Database) error) error {
	dbPath := resolveDBPath(m.file)
	db, err := cachedDB(dbPath)
	if err != nil {
		return err
	}
	return fn(db)
}

func getEntryMetadata(entry interface{}) (id string, typeStr string, parentID *string, timestamp time.Time) {
	switch e := entry.(type) {
	case *Header:
		return e.ID, string(e.Type), nil, e.Timestamp
	case Header:
		return e.ID, string(e.Type), nil, e.Timestamp
	case *MessageEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case MessageEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *ModelChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case ModelChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *ModeChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case ModeChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *RouterBindingEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case RouterBindingEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *ThinkingLevelChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case ThinkingLevelChangeEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *AdditionalDirectoriesEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case AdditionalDirectoriesEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *CompactionEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case CompactionEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *ContentOverrideEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case ContentOverrideEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *SessionInfoEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case SessionInfoEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *TurnStartEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case TurnStartEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *TurnEndEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case TurnEndEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *BranchSummaryEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case BranchSummaryEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case *LabelEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	case LabelEntry:
		return e.ID, string(e.Type), e.ParentID, e.Timestamp
	default:
		return "", "", nil, time.Now()
	}
}

// load reads a session from the SQLite database using the handle file's session ID.
func (m *Manager) load() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadLocked(context.Background())
}

// loadLocked reads this Manager's persisted session into memory. The caller
// holds m.mu. It is separated from load so EventStore convergence can reload
// through the canonical content source without releasing the lock it already
// owns.
func (m *Manager) loadLocked(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var sessionID string
	idBytes, err := os.ReadFile(m.file)
	if err == nil {
		sessionID = strings.TrimSpace(string(idBytes))
	} else if os.IsNotExist(err) {
		sessionID = sessionFileID(m.file)
	} else {
		return fmt.Errorf("read session handle file: %w", err)
	}

	if sessionID == "" {
		return fmt.Errorf("could not determine session ID from %s", m.file)
	}
	// A manager opened from a virtual handle did not originate through New, so
	// restore its canonical root now. EventStore, attachment, lease, and turn
	// operations must all target the same sessions.db directory rather than
	// relying on individual callers to derive it from the handle.
	if m.sessionDir == "" {
		m.sessionDir = filepath.Dir(resolveDBPath(m.file))
	}

	return m.withDB(func(db *dao.Database) error {
		// Load session metadata
		var cwd, timestamp, parentSession, channelType, channelID, forkKind dao.NullString
		var forkBoundarySeq, seedLength int64
		var version int
		record, err := dao.NewSessionDAO(db.Bun()).Header(context.Background(), m.sessionTable(), sessionID)
		if record != nil {
			cwd.String, cwd.Valid = record.CWD, true
			timestamp.String, timestamp.Valid = record.Timestamp, true
			parentSession.String, parentSession.Valid = stringValue(record.ParentSession), record.ParentSession != nil
			version, channelType.String, channelType.Valid, channelID.String, channelID.Valid = record.Version, record.ChannelType, true, record.ChannelID, true
			forkBoundarySeq, seedLength, forkKind.String, forkKind.Valid = record.ForkBoundarySeq, record.SeedLength, record.ForkKind, true
		}
		if err != nil {
			if err == dao.ErrNoRows {
				return fmt.Errorf("session %q not registered in DB", sessionID)
			}
			return err
		}

		ts, _ := time.Parse(time.RFC3339Nano, timestamp.String)
		m.header = &Header{
			Type:            EntrySession,
			Version:         version,
			ID:              sessionID,
			Timestamp:       ts,
			Cwd:             cwd.String,
			ParentSession:   parentSession.String,
			ChannelType:     channelType.String,
			ChannelID:       channelID.String,
			ForkBoundarySeq: forkBoundarySeq,
			SeedLength:      seedLength,
			ForkKind:        forkKind.String,
			ExpertID:        record.ExpertID,
		}
		m.eventStoreMode = record.ContentStore == "event_store"
		m.cwd = cwd.String

		eventView, err := m.inspectCommittedEventEntries(ctx, sessionID)
		if err != nil {
			return err
		}
		if eventView.useEventStore {
			m.eventStoreMode = true
			m.entries = append(m.entries, eventView.entries...)
			for _, entry := range eventView.entries {
				id, _, _, _ := getEntryMetadata(entry)
				if id != "" {
					m.leafID = &id
				}
			}
			// Loading through the EventStore is not yet the same thing as being
			// converged on it. The session may still carry the legacy payload
			// duplicate that a flip-before-cleanup crash left behind, and a session
			// flipped by an older build still holds `conversation_turns` bounds
			// naming deleted legacy sequences. Convergence is a property of the
			// session rather than of whichever entry point happens to call
			// SessionRuntime.BindSession, so it runs here, where every open path
			// (New, Open, OpenByID, OpenByIDExact, ContinueRecent, Reload) passes.
			// loadLocked holds m.mu, so this is the locked body of
			// ConvergeEventStore. The observation above is handed to it so the
			// open performs exactly one physical EventStore scan instead of
			// re-reading the log for convergence and again for the turn repair.
			return m.convergeEventStoreLocked(ctx, &eventView)
		}

		records, err := dao.NewSessionDAO(db.Bun()).Entries(context.Background(), m.entriesTable(), sessionID)
		if err != nil {
			return err
		}

		var corruptRows int
		for _, record := range records {
			typeStr, dataStr := record.Type, record.Data

			line := []byte(dataStr)
			switch EntryType(typeStr) {
			case EntrySession:
				// Already loaded from sessions table

			case EntryMessage:
				var e MessageEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryModelChange:
				var e ModelChangeEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryModeChange:
				var e ModeChangeEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryRouterBinding:
				var e RouterBindingEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryThinkingChange:
				var e ThinkingLevelChangeEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryAdditionalDirectories:
				var e AdditionalDirectoriesEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				e.Directories = append([]string(nil), e.Directories...)
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryCompaction:
				var e CompactionEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryContentOverride:
				var e ContentOverrideEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntrySessionInfo:
				var e SessionInfoEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryTurnStart:
				var e TurnStartEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryTurnEnd:
				var e TurnEndEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID

			case EntryBranchSummary:
				var e BranchSummaryEntry
				if err := json.Unmarshal(line, &e); err != nil {
					corruptRows++
					continue
				}
				m.entries = append(m.entries, e)
				m.leafID = &e.ID
			}
		}

		if corruptRows > 0 {
			log.Printf("[session] warning: skipped %d corrupt row(s) in %s", corruptRows, m.file)
		}
		return nil
	})
}

// committedEventView is the result of one physical EventStore inspection: the
// replayable transcript it implies, the committed batches that transcript was
// decoded from, and whether the store selected itself as the content source.
//
// An open inspects the log once and passes this view to convergence and to the
// control-plane repair, so neither has to rescan (and re-digest) every segment
// to reach the same conclusion. The view is a read-only observation; it is
// never ownership, authorization, or replay authority.
type committedEventView struct {
	entries       []interface{}
	batches       []EventBatch
	useEventStore bool
}

// hasEvents reports whether the committed log holds replayable content, i.e.
// whether a legacy payload duplicate could exist to clean up.
func (v committedEventView) hasEvents() bool { return len(v.entries) > 0 }

// loadCommittedEventEntries selects the EventStore as the canonical content
// source only when a session has committed event batches. Legacy sessions with
// no event intents continue through the SQLite compatibility path; a session
// with an unusable EventStore fails closed instead of silently falling back to
// a stale SQLite payload copy.
//
// `reconciling` is deliberately *not* fatal here. It means another writer is
// inside the `prepared -> appended -> committed` window, so its bytes are not
// yet canonical; it says nothing about the batches that already committed. The
// proposal specifies this split ("继续展示已有已提交历史，但不接受新的
// side-effecting Run"): replay reads committed history through
// `ReadCommittedEventBatches`, which excludes in-doubt bytes, while every write
// gate (`appendEventStoreEntriesLocked`, `appendEventStoreRunTerminal`, the
// export path) keeps refusing a non-healthy store. Erroring here turned that
// transient window into a hard open failure for any reader racing a live Run.
func (m *Manager) loadCommittedEventEntries(ctx context.Context, sessionID string) ([]interface{}, bool, error) {
	view, err := m.inspectCommittedEventEntries(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}
	return view.entries, view.useEventStore, nil
}

// inspectCommittedEventEntries performs the one EventStore inspection an open
// needs and returns the observation derived from it. Callers that also run
// convergence or the control-plane repair hand the result on instead of
// inspecting the log again.
func (m *Manager) inspectCommittedEventEntries(ctx context.Context, sessionID string) (committedEventView, error) {
	sessionDir := m.sessionDir
	if sessionDir == "" {
		sessionDir = filepath.Dir(resolveDBPath(m.file))
	}
	inspection, err := InspectEventStore(ctx, sessionDir, sessionID)
	if err != nil {
		return committedEventView{}, err
	}
	if len(inspection.Batches) == 0 && len(inspection.Intents) == 0 && !m.eventStoreMode {
		return committedEventView{}, nil
	}
	if len(inspection.Batches) == 0 && len(inspection.Intents) == 0 && m.eventStoreMode {
		// A freshly created or migrated-empty session is intentionally an
		// EventStore session before its first batch. Do not fall back to a
		// legacy payload store merely because there is nothing to replay yet.
		return committedEventView{useEventStore: true}, nil
	}
	if inspection.State != EventStoreHealthy && inspection.State != EventStoreReconciling {
		return committedEventView{}, fmt.Errorf("session event store is %s: %s", inspection.State, inspection.Reason)
	}
	// Reuse the physical batches from the inspection above instead of calling
	// ReadCommittedEventBatches, which would rescan (and re-digest) every
	// event-store segment a second time on every session open.
	batches := committedEventBatches(inspection)
	entries, err := decodeCommittedEventBatches(batches)
	if err != nil {
		return committedEventView{}, err
	}
	return committedEventView{entries: entries, batches: batches, useEventStore: true}, nil
}

// decodeCommittedEventBatches decodes independent committed batches in
// parallel while preserving their canonical order. JSON decoding dominates the
// open cost for long EventStore sessions; the batch boundary is the natural
// unit because each batch's events are already ordered and contiguous.
func decodeCommittedEventBatches(batches []EventBatch) ([]interface{}, error) {
	if len(batches) == 0 {
		return nil, nil
	}
	decoded := make([][]interface{}, len(batches))
	errs := make([]error, len(batches))
	workers := runtime.GOMAXPROCS(0)
	if workers > 4 {
		workers = 4
	}
	if workers > len(batches) {
		workers = len(batches)
	}
	decodeBatch := func(index int) {
		batchEntries := make([]interface{}, 0, len(batches[index].Events))
		for _, event := range batches[index].Events {
			entry, err := DecodeEventRecord(event)
			if err != nil {
				errs[index] = err
				return
			}
			if _, ok := entry.(Header); ok {
				continue
			}
			batchEntries = append(batchEntries, entry)
		}
		decoded[index] = batchEntries
	}
	if workers <= 1 {
		for index := range batches {
			decodeBatch(index)
		}
	} else {
		jobs := make(chan int)
		var wg sync.WaitGroup
		wg.Add(workers)
		for worker := 0; worker < workers; worker++ {
			go func() {
				defer wg.Done()
				for index := range jobs {
					decodeBatch(index)
				}
			}()
		}
		for index := range batches {
			jobs <- index
		}
		close(jobs)
		wg.Wait()
	}
	entries := make([]interface{}, 0)
	for index := range batches {
		if errs[index] != nil {
			return nil, errs[index]
		}
		entries = append(entries, decoded[index]...)
	}
	return entries, nil
}

// sessionChildTables lists every session_id-keyed child table of sessions,
// ordered child-first (tables that reference another child table come before
// their parent) so deletion stays safe even if SQLite foreign key enforcement
// is enabled later. delivery_operations and attachment_deliveries are not
// listed here because they have no session_id column; dao.DeleteSession prunes
// them through their session-owned parents. session_fork_requests uses
// source/child session columns and is handled by the DAO as well.
// request_stats is intentionally excluded: usage statistics survive session
// deletion for billing/stats purposes.
var sessionChildTables = []string{
	"runtime_submissions",    // references session_execution_intents, session_runs
	"input_resource_events",  // references input_resources
	"session_run_recoveries", // references session_runs
	"delivery_intents",       // references session_runs
	"input_resources",
	"session_attachments",
	"session_execution_intents",
	"session_run_events",
	"session_child_runs",
	"session_runs",
	"session_capability_events",
	"session_capabilities",
	"session_esm_objectives",
	"session_esm_guidance",
	"session_metadata",
	"conversation_turns",
	"session_runtime_leases",
	"cron_jobs",
	"response_items",
	"tool_execution_records",
	"response_runs",
	"response_session_state",
	"response_turns",
	"session_channel_tool_generations",
	"session_channel_tools",
	"session_event_projections",
	"session_event_intents",
	"session_content_index_state",
	"session_content_fts",
	"session_display_projection",
	"entries",
}

// deleteSessionDataTx removes every root-session child row before deleting the
// session itself. Keep this list in one place so deletion and integrity tests
// cannot silently drift apart.
func deleteSessionDataTx(tx *dao.Tx, sessionID string) error {
	if tx == nil {
		return fmt.Errorf("delete session transaction is nil")
	}
	return dao.NewSessionDAO(nil).DeleteSession(context.Background(), tx, sessionID, sessionChildTables)
}

// DeleteSession deletes a session only after acquiring its shared mutation
// lease. This keeps a direct caller from deleting a session that another
// process still owns for execution. Callers which already hold a mutation
// lease for a multi-session operation use DeleteSessionWithMutation instead.
func DeleteSession(path string, sessionDir string) error {
	cleanPath, sessionID, err := deleteSessionTarget(path, sessionDir)
	if err != nil {
		return err
	}
	if sessionID == "" {
		return removeSessionHandle(cleanPath)
	}
	guard, err := AcquireMutation(sessionDir, sessionID)
	if err != nil {
		if errors.Is(err, ErrRuntimeSessionNotFound) {
			// The session row is already gone. Retry the idempotent EventStore
			// cleanup (a previous attempt may have failed after committing the DB
			// deletion) and remove the stale handle.
			if removeErr := RemoveEventStore(sessionDir, sessionID); removeErr != nil {
				return removeErr
			}
			return removeSessionHandle(cleanPath)
		}
		return fmt.Errorf("acquire deletion lease for session %s: %w", sessionID, err)
	}
	defer guard.Release()
	return deleteSessionWithMutationTarget(cleanPath, sessionDir, sessionID, guard)
}

// DeleteSessionWithMutation deletes a session while the caller holds its
// Runtime-owned mutation lease. It is for coordinated multi-session operations
// that cannot reacquire the process-local lock per child. The lease identity is
// checked again inside the deletion transaction before any session row is
// removed.
func DeleteSessionWithMutation(path string, sessionDir string, guard *RuntimeLeaseGuard) error {
	cleanPath, sessionID, err := deleteSessionTarget(path, sessionDir)
	if err != nil {
		return err
	}
	return deleteSessionWithMutationTarget(cleanPath, sessionDir, sessionID, guard)
}

// deleteSessionTarget validates a session handle and resolves the session ID it
// names. It deliberately accepts a missing handle: callers may be cleaning up
// an already-removed virtual handle, and the durable row remains authoritative.
func deleteSessionTarget(path string, sessionDir string) (cleanPath, sessionID string, err error) {
	cleanPath, err = filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", "", fmt.Errorf("resolve session path: %w", err)
	}
	cleanSessionDir, err := filepath.Abs(filepath.Clean(sessionDir))
	if err != nil {
		return "", "", fmt.Errorf("resolve session dir: %w", err)
	}
	rel, err := filepath.Rel(cleanSessionDir, cleanPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("session path %s is outside session directory %s", path, sessionDir)
	}
	if filepath.Ext(cleanPath) != ".db" {
		return "", "", fmt.Errorf("session path %s is not a .db file", path)
	}
	base := filepath.Base(cleanPath)
	if base == "sessions.db" || strings.HasPrefix(base, "sessions.db-") {
		return "", "", fmt.Errorf("refusing to delete shared SQLite database %s as a session handle", path)
	}

	idBytes, err := os.ReadFile(cleanPath)
	if err == nil {
		sessionID = strings.TrimSpace(string(idBytes))
	} else if os.IsNotExist(err) {
		sessionID = sessionFileID(cleanPath)
	} else {
		return "", "", fmt.Errorf("read session handle %s: %w", cleanPath, err)
	}
	return cleanPath, sessionID, nil
}

func deleteSessionWithMutationTarget(cleanPath, sessionDir, sessionID string, guard *RuntimeLeaseGuard) error {
	binding := guard.Binding()
	if binding.SessionID != sessionID || binding.Purpose != RuntimeLeasePurposeMutation || binding.RunID != "" ||
		binding.DatabaseIdentity != RuntimeDatabaseIdentity(sessionDir) {
		return ErrRuntimeLeaseLost
	}
	dbPath := resolveDBPath(cleanPath)
	db, err := cachedDB(dbPath)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin deleting session %s: %w", sessionID, err)
	}
	defer tx.Rollback()
	if _, err := validateRuntimeLeaseBindingTx(tx, sessionDir, sessionID, "", RuntimeLeasePurposeMutation); err != nil {
		return fmt.Errorf("validate deletion lease for session %s: %w", sessionID, err)
	}
	if err := deleteSessionDataTx(tx, sessionID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit deleting session %s: %w", sessionID, err)
	}
	if err := RemoveEventStore(sessionDir, sessionID); err != nil {
		return err
	}
	return removeSessionHandle(cleanPath)
}

func removeSessionHandle(path string) error {
	if _, err := os.Stat(path); err == nil {
		return os.Remove(path)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// SessionDetail contains detailed metadata about a session for display.
type SessionDetail struct {
	SessionInfo
	ID           string
	MessageCount int
	Preview      string // first user message (truncated)
}

// SessionCapabilities stores persisted per-session runtime capability state.
type SessionCapabilities struct {
	SessionID   string
	Mode        string
	DisplayMode string
	MultiAgent  bool
	Workflows   bool
	WebSearch   bool
	Browser     bool
	A2AMaster   bool
	UpdatedAt   time.Time
}

// SessionRunEvent records one lifecycle event for a single chat/run execution.
type SessionRunEvent struct {
	ID        string
	SessionID string
	RunID     string
	EventType string
	Source    string
	Status    string
	Model     string
	Mode      string
	Timestamp time.Time
	Data      json.RawMessage
}

// SessionCapabilityEvent records one capability state transition.
type SessionCapabilityEvent struct {
	ID         string
	SessionID  string
	RunID      string
	EventType  string
	Source     string
	Actor      string
	Capability string
	OldValue   string
	NewValue   string
	Timestamp  time.Time
	Data       json.RawMessage
}

// LoadSessionCapabilities loads persisted capabilities for a session.
func LoadSessionCapabilities(sessionDir, sessionID string) (*SessionCapabilities, bool, error) {
	if sessionID == "" {
		return nil, false, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, false, err
	}

	record, err := dao.NewSessionDAO(db.Bun()).Capability(context.Background(), sessionID)
	if err == dao.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if record == nil {
		return nil, false, nil
	}
	caps := SessionCapabilities{SessionID: record.SessionID, Mode: record.Mode, DisplayMode: record.DisplayMode,
		MultiAgent: record.MultiAgent != 0, Workflows: record.Workflows != 0,
		WebSearch: record.WebSearch != 0, Browser: record.Browser != 0, A2AMaster: record.A2AMaster != 0, UpdatedAt: parseSessionTimestamp(record.UpdatedAt)}
	return &caps, true, nil
}

// SaveSessionCapabilities persists per-session runtime capability state.
func SaveSessionCapabilities(sessionDir string, caps SessionCapabilities) error {
	if caps.SessionID == "" {
		return fmt.Errorf("session capability session ID is empty")
	}
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	m := &Manager{file: filepath.Join(sessionDir, caps.SessionID+".db"), sessionDir: sessionDir}
	updatedAt := caps.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	return m.withDB(func(db *dao.Database) error {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := validateRuntimeLeaseTx(tx, sessionDir, caps.SessionID); err != nil {
			return err
		}
		err = dao.NewSessionDAO(db.Bun()).UpsertCapability(context.Background(), tx, &dao.SessionCapabilityRecord{SessionID: caps.SessionID, Mode: caps.Mode, DisplayMode: caps.DisplayMode, MultiAgent: boolToInt(caps.MultiAgent), Workflows: boolToInt(caps.Workflows), WebSearch: boolToInt(caps.WebSearch), Browser: boolToInt(caps.Browser), A2AMaster: boolToInt(caps.A2AMaster), UpdatedAt: updatedAt.Format(time.RFC3339Nano)})
		if err != nil {
			return err
		}
		return tx.Commit()
	})
}

// SaveSessionRunEvent appends a run lifecycle event to the independent run event table.
func SaveSessionRunEvent(sessionDir string, ev SessionRunEvent) (string, error) {
	if ev.SessionID == "" {
		return "", fmt.Errorf("session run event session ID is empty")
	}
	if ev.RunID == "" {
		return "", fmt.Errorf("session run event run ID is empty")
	}
	if ev.EventType == "" {
		return "", fmt.Errorf("session run event type is empty")
	}
	if ev.ID == "" {
		ev.ID = GenerateID()
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	m := &Manager{file: filepath.Join(sessionDir, ev.SessionID+".db"), sessionDir: sessionDir}
	data := normalizeEventData(ev.Data)
	return ev.ID, m.withDB(func(db *dao.Database) error {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := validateRuntimeLeaseTx(tx, sessionDir, ev.SessionID); err != nil {
			return err
		}
		if err := dao.NewSessionDAO(db.Bun()).InsertRunEvent(context.Background(), tx, &dao.SessionRunEventRecord{ID: ev.ID, SessionID: ev.SessionID, RunID: ev.RunID, EventType: ev.EventType, Source: ev.Source, Status: ev.Status, Model: ev.Model, Mode: ev.Mode, Timestamp: ev.Timestamp.Format(time.RFC3339Nano), Data: data}); err != nil {
			return err
		}
		return tx.Commit()
	})
}

// ListSessionRunEvents returns run events for a session, ordered by insertion.
func ListSessionRunEvents(sessionDir, sessionID string) ([]SessionRunEvent, error) {
	return ListSessionRunEventsContext(context.Background(), sessionDir, sessionID)
}

// ListSessionRunEventsContext is the cancellable event replay query used by
// bounded recovery and reconnect paths.
func ListSessionRunEventsContext(ctx context.Context, sessionDir, sessionID string) ([]SessionRunEvent, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if sessionID == "" {
		return nil, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).ListRunEvents(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	var events []SessionRunEvent
	for _, record := range records {
		ev := SessionRunEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Status: record.Status, Model: record.Model, Mode: record.Mode, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}
		events = append(events, ev)
	}
	return events, nil
}

// LatestSessionRunEventSeq returns the durable replay cursor for one Run.
// Callers use it to reconcile a disconnected adapter before requesting only
// the missing portion of the session event stream.
func LatestSessionRunEventSeq(sessionDir, runID string) (int64, error) {
	if runID == "" {
		return 0, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return 0, err
	}
	return dao.NewSessionDAO(db.Bun()).MaxRunEventSeq(context.Background(), runID)
}

// SaveSessionCapabilityEvent appends a capability transition event to the independent event table.
func SaveSessionCapabilityEvent(sessionDir string, ev SessionCapabilityEvent) (string, error) {
	if ev.SessionID == "" {
		return "", fmt.Errorf("session capability event session ID is empty")
	}
	if ev.EventType == "" {
		return "", fmt.Errorf("session capability event type is empty")
	}
	if ev.Capability == "" {
		return "", fmt.Errorf("session capability event capability is empty")
	}
	if ev.ID == "" {
		ev.ID = GenerateID()
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	m := &Manager{file: filepath.Join(sessionDir, ev.SessionID+".db"), sessionDir: sessionDir}
	data := normalizeEventData(ev.Data)
	return ev.ID, m.withDB(func(db *dao.Database) error {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := validateRuntimeLeaseTx(tx, sessionDir, ev.SessionID); err != nil {
			return err
		}
		err = dao.NewSessionDAO(db.Bun()).InsertCapabilityEvent(context.Background(), tx, &dao.SessionCapabilityEventRecord{ID: ev.ID, SessionID: ev.SessionID, RunID: ev.RunID, EventType: ev.EventType, Source: ev.Source, Actor: ev.Actor, Capability: ev.Capability, OldValue: ev.OldValue, NewValue: ev.NewValue, Timestamp: ev.Timestamp.Format(time.RFC3339Nano), Data: data})
		if err != nil {
			return err
		}
		return tx.Commit()
	})
}

// ListSessionCapabilityEvents returns capability events for a session, ordered by insertion.
func ListSessionCapabilityEvents(sessionDir, sessionID string) ([]SessionCapabilityEvent, error) {
	if sessionID == "" {
		return nil, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).ListCapabilityEvents(context.Background(), sessionID)
	if err != nil {
		return nil, err
	}
	var events []SessionCapabilityEvent
	for _, record := range records {
		ev := SessionCapabilityEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Actor: record.Actor, Capability: record.Capability, OldValue: record.OldValue, NewValue: record.NewValue, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}
		events = append(events, ev)
	}
	return events, nil
}

// ListSessionMessagesWithSeq returns the visible replay messages for a session,
// preserving each message row's entries.seq cursor.
func ListSessionMessagesWithSeq(sessionDir, sessionID string) ([]SequencedMessage, error) {
	if sessionID == "" {
		return nil, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	if usesEventStore, err := sessionUsesEventStore(context.Background(), db, sessionID); err != nil {
		return nil, err
	} else if usesEventStore {
		return eventStoreSequencedMessages(context.Background(), sessionDir, sessionID)
	}
	records, err := dao.NewSessionDAO(db.Bun()).Messages(context.Background(), sessionID)
	if err != nil {
		return nil, err
	}
	// Content overrides are appended after their target message, so resolve
	// them up front; a single forward pass cannot see the override in time.
	overrides := make(map[string]provider.Message)
	for _, record := range records {
		if EntryType(record.Type) != EntryContentOverride {
			continue
		}
		var e ContentOverrideEntry
		if err := json.Unmarshal([]byte(record.Data), &e); err != nil {
			continue
		}
		if e.TargetEntryID != "" {
			overrides[e.TargetEntryID] = e.Message
		}
	}
	state := sequencedReplayState{}
	for _, record := range records {
		seq, typeStr, data := record.Seq, record.Type, record.Data
		switch EntryType(typeStr) {
		case EntryMessage:
			var e MessageEntry
			if err := json.Unmarshal([]byte(data), &e); err != nil {
				continue
			}
			msg := e.Message
			if replacement, ok := overrides[e.ID]; ok {
				msg = replacement
			}
			state.messages = append(state.messages, SequencedMessage{
				Seq:     seq,
				EntryID: e.ID,
				Message: cloneMessage(msg),
			})
			state.entryIDs = append(state.entryIDs, e.ID)
		case EntryCompaction:
			var e CompactionEntry
			if err := json.Unmarshal([]byte(data), &e); err != nil {
				continue
			}
			applySequencedCompactionEntry(&state, e, seq)
		}
	}
	return state.messages, nil
}

// ListSessionMessagesAfter returns persisted message rows after entries.seq.
func ListSessionMessagesAfter(sessionDir, sessionID string, afterSeq int64, limit int) ([]SequencedMessage, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	if usesEventStore, err := sessionUsesEventStore(context.Background(), db, sessionID); err != nil {
		return nil, err
	} else if usesEventStore {
		messages, err := eventStoreSequencedMessages(context.Background(), sessionDir, sessionID)
		if err != nil {
			return nil, err
		}
		return eventStoreMessageWindow(messages, afterSeq, 0, false, limit), nil
	}
	records, err := dao.NewSessionDAO(db.Bun()).MessagesAfter(context.Background(), sessionID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	var messages []SequencedMessage
	for _, record := range records {
		seq, data := record.Seq, record.Data
		var e MessageEntry
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			continue
		}
		messages = append(messages, SequencedMessage{
			Seq:     seq,
			EntryID: e.ID,
			Message: cloneMessage(e.Message),
		})
	}
	return messages, nil
}

// ListSessionMessagesLatest returns the latest N message entries (highest seq first).
func ListSessionMessagesLatest(sessionDir, sessionID string, limit int) ([]SequencedMessage, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 1000 {
		limit = 1000
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	if usesEventStore, err := sessionUsesEventStore(context.Background(), db, sessionID); err != nil {
		return nil, err
	} else if usesEventStore {
		messages, err := eventStoreSequencedMessages(context.Background(), sessionDir, sessionID)
		if err != nil {
			return nil, err
		}
		// The legacy path pages with `ORDER BY seq DESC LIMIT n` and reverses,
		// so a non-positive limit is not a full scan there either.
		return eventStoreMessageWindow(messages, 0, 0, true, limit), nil
	}
	records, err := dao.NewSessionDAO(db.Bun()).MessagesLatest(context.Background(), sessionID, limit)
	if err != nil {
		return nil, err
	}
	var messages []SequencedMessage
	for _, record := range records {
		seq, data := record.Seq, record.Data
		var e MessageEntry
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			continue
		}
		messages = append(messages, SequencedMessage{
			Seq:     seq,
			EntryID: e.ID,
			Message: cloneMessage(e.Message),
		})
	}
	// Reverse to ascending order.
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

// ListSessionMessagesBefore returns messages with seq < beforeSeq, newest first limited to `limit`.
func ListSessionMessagesBefore(sessionDir, sessionID string, beforeSeq int64, limit int) ([]SequencedMessage, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 1000 {
		limit = 1000
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	if usesEventStore, err := sessionUsesEventStore(context.Background(), db, sessionID); err != nil {
		return nil, err
	} else if usesEventStore {
		messages, err := eventStoreSequencedMessages(context.Background(), sessionDir, sessionID)
		if err != nil {
			return nil, err
		}
		return eventStoreMessageWindow(messages, 0, beforeSeq, true, limit), nil
	}
	records, err := dao.NewSessionDAO(db.Bun()).MessagesBefore(context.Background(), sessionID, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	var messages []SequencedMessage
	for _, record := range records {
		seq, data := record.Seq, record.Data
		var e MessageEntry
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			continue
		}
		messages = append(messages, SequencedMessage{
			Seq:     seq,
			EntryID: e.ID,
			Message: cloneMessage(e.Message),
		})
	}
	// Reverse to ascending order.
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

func sessionUsesEventStore(ctx context.Context, db *dao.Database, sessionID string) (bool, error) {
	store, err := dao.NewSessionDAO(db.Bun()).ContentStore(ctx, db.Bun(), sessionID)
	if err != nil {
		return false, err
	}
	return store == "event_store", nil
}

func eventStoreSequencedMessages(ctx context.Context, sessionDir, sessionID string) ([]SequencedMessage, error) {
	batches, err := ReadCommittedEventBatches(ctx, sessionDir, sessionID)
	if err != nil {
		return nil, err
	}
	overrides := make(map[string]provider.Message)
	for _, batch := range batches {
		for _, record := range batch.Events {
			if EntryType(record.Kind) != EntryContentOverride {
				continue
			}
			decoded, err := DecodeEventRecord(record)
			if err != nil {
				return nil, err
			}
			override, ok := decoded.(ContentOverrideEntry)
			if ok && override.TargetEntryID != "" {
				overrides[override.TargetEntryID] = override.Message
			}
		}
	}
	state := sequencedReplayState{}
	for _, batch := range batches {
		for index, record := range batch.Events {
			decoded, err := DecodeEventRecord(record)
			if err != nil {
				return nil, err
			}
			seq := batch.SeqFrom + int64(index)
			switch entry := decoded.(type) {
			case MessageEntry:
				message := entry.Message
				if replacement, ok := overrides[entry.ID]; ok {
					message = replacement
				}
				state.messages = append(state.messages, SequencedMessage{Seq: seq, EntryID: entry.ID, Message: cloneMessage(message)})
				state.entryIDs = append(state.entryIDs, entry.ID)
			case CompactionEntry:
				applySequencedCompactionEntry(&state, entry, seq)
			}
		}
	}
	return state.messages, nil
}

// eventStoreMessageWindow projects an EventStore replay onto the same seq
// window the SQLite `entries` table would have returned.
//
// Both stores number their replay cursor from 1 (`eventStoreSeqBase` mirrors
// the legacy AUTOINCREMENT ROWID base), so `afterSeq`/`beforeSeq` mean exactly
// what the SQL predicates `seq > ?` / `seq < ?` mean and zero remains the
// "no cursor yet" sentinel for every entry point. Paging therefore needs no
// store-specific special casing; only the physical source differs.
func eventStoreMessageWindow(messages []SequencedMessage, afterSeq, beforeSeq int64, newestFirst bool, limit int) []SequencedMessage {
	if afterSeq < 0 {
		afterSeq = 0
	}
	if beforeSeq < 0 {
		beforeSeq = 0
	}
	first := 0
	last := len(messages)
	// A zero bound is the shared "no cursor yet" sentinel, exactly like the
	// legacy SQL predicates: `seq > 0` admits every row and `seq < 0` never
	// fires, so an unset bound must stay unbounded rather than filter all.
	if afterSeq > 0 {
		for first < len(messages) && messages[first].Seq <= afterSeq {
			first++
		}
	}
	if beforeSeq > 0 {
		for last > first && messages[last-1].Seq >= beforeSeq {
			last--
		}
	}
	filtered := make([]SequencedMessage, 0, len(messages))
	filtered = append(filtered, messages[first:last]...)
	if limit > 0 && len(filtered) > limit {
		if newestFirst {
			filtered = filtered[len(filtered)-limit:]
		} else {
			filtered = filtered[:limit]
		}
	}
	return filtered
}

// ListSessionRunEventsWithSeq returns run events with their session_run_events.seq cursor.
func ListSessionRunEventsWithSeq(sessionDir, sessionID string) ([]SequencedSessionRunEvent, error) {
	return ListSessionRunEventsAfter(sessionDir, sessionID, 0, 0)
}

// ListSessionRunEventsAfter returns run events after session_run_events.seq.
func ListSessionRunEventsAfter(sessionDir, sessionID string, afterSeq int64, limit int) ([]SequencedSessionRunEvent, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit > 500 {
		limit = 500
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).RunEventsAfter(context.Background(), sessionID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	var events []SequencedSessionRunEvent
	for _, record := range records {
		item := SequencedSessionRunEvent{Seq: record.Seq, Event: SessionRunEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Status: record.Status, Model: record.Model, Mode: record.Mode, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}}
		events = append(events, item)
	}
	return events, nil
}

// ListSessionRunEventsBefore returns up to limit run events with seq < beforeSeq
// (or the latest limit when beforeSeq <= 0), ordered ascending.
func ListSessionRunEventsBefore(sessionDir, sessionID string, beforeSeq int64, limit int) ([]SequencedSessionRunEvent, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	} else if limit > 1000 {
		limit = 1000
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).RunEventsBefore(context.Background(), sessionID, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	events := make([]SequencedSessionRunEvent, 0, len(records))
	for _, record := range records {
		events = append(events, SequencedSessionRunEvent{Seq: record.Seq, Event: SessionRunEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Status: record.Status, Model: record.Model, Mode: record.Mode, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}})
	}
	return events, nil
}

// ListSessionCapabilityEventsBefore returns up to limit capability events with
// seq < beforeSeq (or the latest limit when beforeSeq <= 0), ordered ascending.
func ListSessionCapabilityEventsBefore(sessionDir, sessionID string, beforeSeq int64, limit int) ([]SequencedSessionCapabilityEvent, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	} else if limit > 1000 {
		limit = 1000
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).CapabilityEventsBefore(context.Background(), sessionID, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	events := make([]SequencedSessionCapabilityEvent, 0, len(records))
	for _, record := range records {
		events = append(events, SequencedSessionCapabilityEvent{Seq: record.Seq, Event: SessionCapabilityEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Actor: record.Actor, Capability: record.Capability, OldValue: record.OldValue, NewValue: record.NewValue, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}})
	}
	return events, nil
}

// LatestSessionRunEventSeqForSession returns the highest run-event sequence for
// one session, optionally restricted to approval/question decision events.
func LatestSessionRunEventSeqForSession(sessionDir, sessionID string, decisionOnly bool) (int64, error) {
	if sessionID == "" {
		return 0, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return 0, err
	}
	return dao.NewSessionDAO(db.Bun()).MaxRunEventSeqForSession(context.Background(), sessionID, decisionOnly)
}

// LatestSessionCapabilityEventSeqForSession returns the highest capability
// event sequence for one session.
func LatestSessionCapabilityEventSeqForSession(sessionDir, sessionID string) (int64, error) {
	if sessionID == "" {
		return 0, nil
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return 0, err
	}
	return dao.NewSessionDAO(db.Bun()).MaxCapabilityEventSeqForSession(context.Background(), sessionID)
}

// ListSessionCapabilityEventsWithSeq returns capability events with their seq cursor.
func ListSessionCapabilityEventsWithSeq(sessionDir, sessionID string) ([]SequencedSessionCapabilityEvent, error) {
	return ListSessionCapabilityEventsAfter(sessionDir, sessionID, 0, 0)
}

// ListSessionCapabilityEventsAfter returns capability events after session_capability_events.seq.
func ListSessionCapabilityEventsAfter(sessionDir, sessionID string, afterSeq int64, limit int) ([]SequencedSessionCapabilityEvent, error) {
	if sessionID == "" {
		return nil, nil
	}
	if limit > 500 {
		limit = 500
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil || !ok {
		return nil, err
	}
	records, err := dao.NewSessionDAO(db.Bun()).CapabilityEventsAfter(context.Background(), sessionID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	var events []SequencedSessionCapabilityEvent
	for _, record := range records {
		item := SequencedSessionCapabilityEvent{Seq: record.Seq, Event: SessionCapabilityEvent{ID: record.ID, SessionID: record.SessionID, RunID: record.RunID, EventType: record.EventType, Source: record.Source, Actor: record.Actor, Capability: record.Capability, OldValue: record.OldValue, NewValue: record.NewValue, Timestamp: parseSessionTimestamp(record.Timestamp), Data: json.RawMessage(record.Data)}}
		events = append(events, item)
	}
	return events, nil
}

func normalizeEventData(data json.RawMessage) string {
	if len(data) == 0 {
		return "{}"
	}
	if !json.Valid(data) {
		return "{}"
	}
	return string(data)
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ListForDirDetailed lists sessions with details (ID, message count, preview).
func ListForDirDetailed(cwd, sessionDir string) ([]SessionDetail, error) {
	sessions, err := ListForDir(cwd, sessionDir)
	if err != nil {
		return nil, err
	}
	return buildSessionDetails(sessions, false)
}

// ListAllDetailed lists sessions with details across all working directories.
func ListAllDetailed(sessionDir string, opts ...ListOption) ([]SessionDetail, error) {
	var options listOptions
	for _, fn := range opts {
		fn(&options)
	}
	if options.search != "" {
		// The search scan already produces complete details for the page from a
		// single pass; do not rebuild them through a second list projection.
		cwds, err := resolveListCWDs(sessionDir, options)
		if err != nil {
			return nil, err
		}
		details, _, err := searchAllDetailed(sessionDir, options.search, options.limit, options.offset, listSQLFilter(options, cwds))
		return details, err
	}
	sessions, err := ListAll(sessionDir, opts...)
	if err != nil {
		return nil, err
	}
	return buildSessionDetails(sessions, options.skipEventStorePreview)
}

// ListAllDetailedQueryPage returns one query-filtered catalog page without
// materializing every candidate's detail. Matching runs on the same cheap
// fields the ACP global catalog used before: session identity/location, the
// persisted display projection (title/preview), the project name, and legacy
// session_info/first-user-message payloads. Only the returned page is expanded
// through buildSessionDetails; callers fill EventStore previews for that page
// afterwards.
//
// fallback is true when the SQL projection cannot answer the query correctly,
// currently when an EventStore session still lacks its display projection.
// Callers must then use the legacy full-detail filter so a missing derived row
// cannot silently hide a title or preview match.
func ListAllDetailedQueryPage(sessionDir, query string, limit, offset int, opts ...ListOption) (details []SessionDetail, hasMore bool, fallback bool, err error) {
	if sessionDir == "" {
		sessionDir = platform.SessionDir()
	}
	var options listOptions
	for _, fn := range opts {
		fn(&options)
	}
	cwds, err := resolveListCWDs(sessionDir, options)
	if err != nil {
		return nil, false, false, err
	}
	db, ok, err := openExistingSessionDB(sessionDir)
	if err != nil {
		return nil, false, false, err
	}
	if !ok {
		return nil, false, false, nil
	}
	unprojected, err := dao.NewSessionDisplayProjectionDAO(db.Bun()).
		UnprojectedEventStoreSessionIDs(context.Background(), db.Bun(), 1)
	if err != nil || len(unprojected) > 0 {
		return nil, false, true, nil
	}
	if limit <= 0 {
		limit = 1
	}
	records, err := dao.NewSessionDAO(db.Bun()).
		ListCatalogPage(context.Background(), listSQLFilter(options, cwds), strings.TrimSpace(query), limit+1, offset)
	if err != nil {
		return nil, false, false, err
	}
	if len(records) > limit {
		hasMore = true
		records = records[:limit]
	}
	if len(records) == 0 {
		return nil, hasMore, false, nil
	}
	infos := sessionInfosFromRecords(sessionDir, records)
	details, err = buildSessionDetails(infos, true)
	if err != nil {
		return nil, false, false, err
	}
	return details, hasMore, false, nil
}

// FillSessionDetailPreviews loads EventStore preview/title projection for a
// page of already-listed details. Legacy SQLite previews are already present.
// It is the page-scoped completion step for WithDeferredEventStorePreview and
// is safe to call for sessions that are already complete.
//
// The EventStore scan is CPU/IO bound and dominated by JSON decoding and
// batch digest verification. Loading a page's sessions sequentially made the
// initial Desktop task list wait for the whole page; prefetching with a small
// bounded pool keeps the read path deterministic while cutting startup latency.
func FillSessionDetailPreviews(sessionDir string, details []SessionDetail) {
	ids := make([]string, 0, len(details))
	for i := range details {
		if details[i].MessageCount == 0 || details[i].Preview != "" || details[i].Name != "" {
			continue
		}
		ids = append(ids, details[i].ID)
	}
	if len(ids) == 0 {
		return
	}
	// Prefer the persisted display projection: it removes the EventStore scan
	// from the common list path. Sessions without a row keep the scan fallback,
	// and a row with empty fields is still authoritative (it was projected from
	// complete content).
	resolved := make(map[string]struct{}, len(ids))
	if projections, err := loadDisplayProjections(context.Background(), sessionDir, ids); err == nil {
		for i := range details {
			if details[i].MessageCount == 0 || details[i].Preview != "" || details[i].Name != "" {
				continue
			}
			state, ok := projections[details[i].ID]
			if !ok {
				continue
			}
			details[i].Preview = state.Preview
			details[i].Name = state.Title
			resolved[details[i].ID] = struct{}{}
		}
	}
	missing := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := resolved[id]; !ok {
			missing = append(missing, id)
		}
	}
	prefetchEventStoreDisplays(sessionDir, missing)
	for i := range details {
		if details[i].MessageCount == 0 || details[i].Preview != "" || details[i].Name != "" {
			continue
		}
		if _, ok := resolved[details[i].ID]; ok {
			continue
		}
		if state, ok := loadEventStoreDisplay(sessionDir, details[i].ID); ok {
			details[i].Preview = state.Preview
			details[i].Name = state.Title
		}
	}
}

// prefetchEventStoreDisplays warms the per-session display projection used by
// list rows. loadEventStoreDisplay is safe for concurrent callers (per-session
// locks + fingerprint-checked cache), and the worker count stays bounded so a
// large page cannot saturate the SQLite read pool or the disk.
func prefetchEventStoreDisplays(sessionDir string, sessionIDs []string) {
	if len(sessionIDs) == 0 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > 8 {
		workers = 8
	}
	if workers > len(sessionIDs) {
		workers = len(sessionIDs)
	}
	if workers <= 1 {
		for _, sessionID := range sessionIDs {
			_, _ = loadEventStoreDisplay(sessionDir, sessionID)
		}
		return
	}
	jobs := make(chan string)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for sessionID := range jobs {
				_, _ = loadEventStoreDisplay(sessionDir, sessionID)
			}
		}()
	}
	for _, sessionID := range sessionIDs {
		jobs <- sessionID
	}
	close(jobs)
	wg.Wait()
}

func buildSessionDetails(sessions []SessionInfo, skipEventStorePreview bool) ([]SessionDetail, error) {
	if len(sessions) == 0 {
		return nil, nil
	}

	// Open the shared DB from the first session's path.
	dbPath := resolveDBPath(sessions[0].Path)
	db, err := cachedDB(dbPath)
	if err != nil {
		return nil, err
	}

	// Build session ID list.
	ids := make([]string, len(sessions))
	idPos := make(map[string]int, len(sessions))
	for i, s := range sessions {
		id := sessionFileID(s.Path)
		ids[i] = id
		idPos[id] = i
	}

	details := make([]SessionDetail, len(sessions))
	for i, s := range sessions {
		details[i] = SessionDetail{SessionInfo: s, ID: sessionFileID(s.Path)}
	}

	aggregates, err := dao.NewSessionDAO(db.Bun()).DetailAggregates(context.Background(), ids)
	if err != nil {
		return nil, err
	}
	msgCounts, firstMsgData := aggregates.MessageCounts, aggregates.FirstMessages

	// Populate details from counts and first message data.
	for sessionID, count := range msgCounts {
		if idx, ok := idPos[sessionID]; ok {
			details[idx].MessageCount = count
			if data := firstMsgData[sessionID]; data != "" {
				var entry MessageEntry
				if err := json.Unmarshal([]byte(data), &entry); err == nil && entry.Message.Role == "user" {
					text := entry.Message.Content
					if text == "" {
						for _, b := range entry.Message.Contents {
							if b.Type == "text" && b.Text != "" {
								text = b.Text
								break
							}
						}
					}
					if text != "" {
						details[idx].Preview = util.TruncateWithSuffix(text, 60, "...")
					}
				}
			}
		}
	}

	for sessionID, data := range aggregates.LatestInfos {
		idx, ok := idPos[sessionID]
		if !ok {
			continue
		}
		var entry SessionInfoEntry
		if err := json.Unmarshal([]byte(data), &entry); err == nil {
			details[idx].Name = entry.Name
		}
	}

	// EventStore sessions keep payloads out of SQLite, so preview/name data is
	// reconstructed through the canonical Runtime-owned replay rather than by
	// reintroducing a payload column into the projection table. The persisted
	// display projection answers the common path without touching EventStore
	// bytes; sessions without a row keep the bounded scan fallback. Callers
	// that paginate before rendering use FillSessionDetailPreviews to do this
	// for the current page only.
	if !skipEventStorePreview {
		fillSessionDetailDisplays(filepath.Dir(dbPath), details)
	}
	// Sort by modification time (newest first).
	sort.Slice(details, func(i, j int) bool {
		return details[i].ModTime.After(details[j].ModTime)
	})

	return details, nil
}

// fillSessionDetailDisplays resolves preview/title metadata for details whose
// legacy SQLite aggregates are empty. Persisted display projections answer the
// common path in one bulk read; sessions without a row keep the bounded
// parallel EventStore scan fallback, and only rows still unresolved fall back
// to a canonical open.
func fillSessionDetailDisplays(sessionDir string, details []SessionDetail) {
	indices := make([]int, 0, len(details))
	ids := make([]string, 0, len(details))
	for i := range details {
		if details[i].MessageCount == 0 || details[i].Preview != "" || details[i].Name != "" {
			continue
		}
		indices = append(indices, i)
		ids = append(ids, details[i].ID)
	}
	if len(indices) == 0 {
		return
	}

	resolved := make(map[string]struct{}, len(ids))
	if projections, err := loadDisplayProjections(context.Background(), sessionDir, ids); err == nil {
		for _, idx := range indices {
			state, ok := projections[details[idx].ID]
			if !ok {
				continue
			}
			details[idx].Preview = state.Preview
			details[idx].Name = state.Title
			resolved[details[idx].ID] = struct{}{}
		}
	}

	missingIDs := make([]string, 0, len(ids))
	for _, idx := range indices {
		if _, ok := resolved[details[idx].ID]; ok {
			continue
		}
		missingIDs = append(missingIDs, details[idx].ID)
	}
	if len(missingIDs) == 0 {
		return
	}
	prefetchEventStoreDisplays(sessionDir, missingIDs)

	for _, idx := range indices {
		id := details[idx].ID
		if _, ok := resolved[id]; ok {
			continue
		}
		if state, ok := loadEventStoreDisplay(sessionDir, id); ok {
			details[idx].Preview = state.Preview
			details[idx].Name = state.Title
			continue
		}
		manager, err := OpenByIDExact(sessionDir, id)
		if err != nil {
			continue
		}
		messages := manager.GetMessages()
		for _, message := range messages {
			if message.Role != "user" {
				continue
			}
			text := message.Content
			if text == "" {
				for _, block := range message.Contents {
					if block.Type == "text" && block.Text != "" {
						text = block.Text
						break
					}
				}
			}
			if text != "" {
				details[idx].Preview = util.TruncateWithSuffix(text, 60, "...")
			}
			break
		}
		if info, ok := manager.GetLatestSessionInfo(); ok {
			details[idx].Name = info.Name
		}
	}
}

// RecordUsage records a single LLM request's token usage and timing.
func (m *Manager) RecordUsage(provider, protocol, model string, inputTokens, outputTokens, totalTokens, durationMs int) error {
	m.mu.RLock()
	sessionID := ""
	if m.header != nil {
		sessionID = m.header.ID
	}
	m.mu.RUnlock()

	now := time.Now().Format(time.RFC3339Nano)
	db, err := OpenRootDB(filepath.Dir(resolveDBPath(m.file)))
	if err != nil {
		return err
	}
	return db.RunInTx(context.Background(), nil, func(_ context.Context, tx dao.Tx) error {
		if err := validateRuntimeLeaseTx(&tx, m.GetSessionDir(), sessionID); err != nil {
			return err
		}
		sessionIDValue := sessionID
		return dao.NewStatsDAO(db.Bun()).Insert(context.Background(), tx, &dao.StatsRecord{
			Timestamp: now, SessionID: &sessionIDValue, Provider: provider, Protocol: protocol,
			Model: model, InputTokens: inputTokens, OutputTokens: outputTokens,
			TotalTokens: totalTokens, DurationMs: durationMs,
		})
	})
}

// RecordUsageFromProviderUsage records usage from a provider.Usage struct.
func (m *Manager) RecordUsageFromProviderUsage(provider, protocol, model string, usage *provider.Usage, durationMs int) error {
	if usage == nil {
		return nil
	}
	return m.RecordUsage(provider, protocol, model, usage.TotalInputTokens(), usage.Output, usage.TotalInputTokens()+usage.Output, durationMs)
}

// maxEntriesPerTransaction caps how many session entries one AppendMessages
// batch persists in a single write transaction. It keeps the single-writer
// lock hold time bounded for very large parallel-tool rounds while still
// folding the common case (one iteration's tool results) into one commit.
const maxEntriesPerTransaction = 64

// resolveEntryWriteTarget resolves the session ID for entry writes and creates
// the database directory if needed. It must not open/close the database file
// outside SQLite: on POSIX record-lock platforms (non-OFD) closing any
// descriptor for the file strips every lock this process holds on it.
func (m *Manager) resolveEntryWriteTarget() (dbPath, sessionID string, err error) {
	dbPath = resolveDBPath(m.file)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return "", "", fmt.Errorf("create db dir: %w", err)
	}
	if info, statErr := os.Stat(dbPath); statErr == nil {
		if info.IsDir() {
			return "", "", fmt.Errorf("open session file: %s is a directory", dbPath)
		}
		// Honor an explicitly read-only database file without opening/closing it:
		// any extra close(2) of the database file strips this process's POSIX
		// record locks on non-OFD platforms.
		if info.Mode().Perm()&0o222 == 0 {
			return "", "", fmt.Errorf("open session file: %w", os.ErrPermission)
		}
	}
	if m.header != nil {
		sessionID = m.header.ID
	} else {
		idBytes, readErr := os.ReadFile(m.file)
		if readErr == nil {
			sessionID = strings.TrimSpace(string(idBytes))
		} else if os.IsNotExist(readErr) {
			sessionID = sessionFileID(m.file)
		}
	}
	if sessionID == "" {
		return "", "", fmt.Errorf("no session ID found for writeEntry")
	}
	return dbPath, sessionID, nil
}

// entryContentStoreFlippedTx reports whether the session's persisted content
// store moved to the EventStore. writeEntry/writeEntries call it only after a
// leaf mismatch, so the extra read never touches the healthy path.
func (m *Manager) entryContentStoreFlippedTx(tx *dao.Tx, sessionID string) (bool, error) {
	store, err := dao.NewSessionDAO(nil).ContentStore(context.Background(), tx, sessionID)
	if err != nil {
		return false, err
	}
	return store == "event_store", nil
}

// legacyLeafConflict turns a failed legacy leaf check into the right error:
//
//   - the persisted content store is the EventStore: the handle is stale and the
//     payload it expected was retired by the migration. Report the internal
//     retry signal so the caller adopts the canonical view instead of surfacing
//     a conflict that never happened;
//   - the transcript vanished while the store is still the legacy SQLite one:
//     another build retired it out from under this handle. Report the typed
//     transition error (never a silent re-root of the transcript);
//   - otherwise it is a genuine optimistic-lock race.
func (m *Manager) legacyLeafConflict(tx *dao.Tx, sessionID, expectedLeaf, currentLeaf string) error {
	flipped, err := m.entryContentStoreFlippedTx(tx, sessionID)
	if err != nil {
		return fmt.Errorf("read session content store: %w", err)
	}
	if flipped {
		return errContentStoreFlipped
	}
	if currentLeaf == "" && expectedLeaf != "" {
		return fmt.Errorf("%w: the legacy transcript of session %s was retired while this handle was open (expected leaf %q); reopen the session before writing", ErrSessionContentStoreChanged, sessionID, expectedLeaf)
	}
	return fmt.Errorf("%w: expected leaf %q, current leaf %q; reopen the session before writing", ErrSessionModified, expectedLeaf, currentLeaf)
}

func (m *Manager) writeEntry(entry interface{}) error {
	// Verify handle file or its database is writable to honor file permission settings
	dbPath, sessionID, err := m.resolveEntryWriteTarget()
	if err != nil {
		return err
	}

	id, typeStr, parentID, ts := getEntryMetadata(entry)
	data, err := marshalSessionEntry(entry)
	if err != nil {
		return err
	}

	return m.withDB(func(db *dao.Database) error {
		sessionDAO := dao.NewSessionDAO(db.Bun())
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin writing session entry: %w", err)
		}
		defer tx.Rollback()
		if err := validateRuntimeLeaseTx(tx, filepath.Dir(dbPath), sessionID); err != nil {
			return err
		}

		if typeStr != string(EntrySession) {
			currentLeaf, err := sessionDAO.CurrentLeaf(context.Background(), tx, m.entriesTable(), sessionID, string(EntrySession))
			if err != nil {
				return fmt.Errorf("read current session leaf: %w", err)
			}
			expectedLeaf := ""
			if parentID != nil {
				expectedLeaf = *parentID
			}
			if currentLeaf != expectedLeaf {
				return m.legacyLeafConflict(tx, sessionID, expectedLeaf, currentLeaf)
			}
		}

		// Register session if header is being written
		if typeStr == string(EntrySession) && m.header != nil {
			err = sessionDAO.InsertSession(context.Background(), tx, m.sessionTable(), sessionID, m.cwd, m.header.Timestamp.Format(time.RFC3339Nano), m.header.ParentSession, m.header.Version, m.header.ChannelType, m.header.ChannelID, m.header.ForkBoundarySeq, m.header.SeedLength, m.header.ForkKind, m.header.ExpertID)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "unique constraint failed: "+strings.ToLower(m.sessionTable())+".id") {
					return fmt.Errorf("%w: %s", ErrSessionIDExists, err)
				}
				return fmt.Errorf("register session: %w", err)
			}
		}

		var parentIDVal interface{}
		if parentID != nil {
			parentIDVal = *parentID
		}
		err = sessionDAO.InsertEntry(context.Background(), tx, m.entriesTable(), sessionID, id, typeStr, parentIDVal, ts.Format(time.RFC3339Nano), string(data))
		if err != nil {
			return err
		}
		if !m.subAgent {
			if err := indexSessionSearchEntriesTx(context.Background(), tx, sessionID, []interface{}{entry}); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit session entry: %w", err)
		}
		return nil
	})
}

// writeEntries persists a chain of message entries in a single transaction:
// one lease validation, one leaf check against the first entry's parent, and
// one insert per entry. The caller builds the parent chain in memory (entry i
// parents entry i-1), so under the write lock held since BEGIN IMMEDIATE the
// single head-of-transaction leaf check covers the whole batch exactly like
// the per-entry check in writeEntry covers a single append.
func (m *Manager) writeEntries(batch []MessageEntry) error {
	if len(batch) == 0 {
		return nil
	}
	dbPath, sessionID, err := m.resolveEntryWriteTarget()
	if err != nil {
		return err
	}
	rows := make([][]byte, len(batch))
	for i := range batch {
		data, err := marshalSessionEntry(batch[i])
		if err != nil {
			return err
		}
		rows[i] = data
	}
	return m.withDB(func(db *dao.Database) error {
		sessionDAO := dao.NewSessionDAO(db.Bun())
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin writing session entries: %w", err)
		}
		defer tx.Rollback()
		if err := validateRuntimeLeaseTx(tx, filepath.Dir(dbPath), sessionID); err != nil {
			return err
		}
		currentLeaf, err := sessionDAO.CurrentLeaf(context.Background(), tx, m.entriesTable(), sessionID, string(EntrySession))
		if err != nil {
			return fmt.Errorf("read current session leaf: %w", err)
		}
		expectedLeaf := ""
		if batch[0].ParentID != nil {
			expectedLeaf = *batch[0].ParentID
		}
		if currentLeaf != expectedLeaf {
			return m.legacyLeafConflict(tx, sessionID, expectedLeaf, currentLeaf)
		}
		for i := range batch {
			var parentIDVal interface{}
			if batch[i].ParentID != nil {
				parentIDVal = *batch[i].ParentID
			}
			if err := sessionDAO.InsertEntry(context.Background(), tx, m.entriesTable(), sessionID, batch[i].ID, string(EntryMessage), parentIDVal, batch[i].Timestamp.Format(time.RFC3339Nano), string(rows[i])); err != nil {
				return err
			}
		}
		if !m.subAgent {
			entries := make([]interface{}, len(batch))
			for i := range batch {
				entries[i] = batch[i]
			}
			if err := indexSessionSearchEntriesTx(context.Background(), tx, sessionID, entries); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit session entries: %w", err)
		}
		return nil
	})
}

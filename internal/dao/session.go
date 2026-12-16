package dao

import (
	"context"
	"database/sql"
	"strings"

	"github.com/uptrace/bun"
)

type SessionRecord struct {
	bun.BaseModel   `bun:"table:sessions"`
	ID              string  `bun:"id,pk"`
	CWD             string  `bun:"cwd"`
	Timestamp       string  `bun:"timestamp"`
	LastActiveAt    string  `bun:"last_active_at"`
	ChannelType     string  `bun:"channel_type"`
	ChannelID       string  `bun:"channel_id"`
	ParentSession   *string `bun:"parent_session,nullzero"`
	Version         int     `bun:"version"`
	ForkBoundarySeq int64   `bun:"fork_boundary_seq"`
	SeedLength      int64   `bun:"seed_length"`
	ForkKind        string  `bun:"fork_kind"`
	ExpertID        string  `bun:"expert_id"`
	ContentStore    string  `bun:"content_store"`
}

type SessionCapabilityRecord struct {
	bun.BaseModel `bun:"table:session_capabilities"`
	SessionID     string `bun:"session_id,pk"`
	Mode          string `bun:"mode"`
	DisplayMode   string `bun:"display_mode"`
	DelegateMode  int    `bun:"delegate_mode"`
	MultiAgent    int    `bun:"multi_agent"`
	Workflows     int    `bun:"workflows"`
	WebSearch     int    `bun:"web_search"`
	Browser       int    `bun:"browser"`
	A2AMaster     int    `bun:"a2a_master"`
	UpdatedAt     string `bun:"updated_at"`
}

type SessionCapabilityEventRecord struct {
	bun.BaseModel `bun:"table:session_capability_events"`
	Seq           int64  `bun:"seq"`
	ID            string `bun:"id,pk"`
	SessionID     string `bun:"session_id"`
	RunID         string `bun:"run_id"`
	EventType     string `bun:"event_type"`
	Source        string `bun:"source"`
	Actor         string `bun:"actor"`
	Capability    string `bun:"capability"`
	OldValue      string `bun:"old_value"`
	NewValue      string `bun:"new_value"`
	Timestamp     string `bun:"timestamp"`
	Data          string `bun:"data"`
}

// SessionCWDFilter selects how a session working directory is matched. Windows
// and macOS paths are case-insensitive file systems, so the same directory can
// reach us spelled differently by a shell, a file picker, or another entry
// point; matching it case-sensitively would hide a session from its own
// directory.
type SessionCWDFilter bool

const (
	// SessionCWDExact matches the stored working directory byte-for-byte.
	SessionCWDExact SessionCWDFilter = false
	// SessionCWDCaseInsensitive additionally matches a differently cased path.
	SessionCWDCaseInsensitive SessionCWDFilter = true
)

type SessionListFilter struct {
	CWD, Search   string
	CWDs          []string
	ProjectID     string
	Ungrouped     bool
	CWDFilter     SessionCWDFilter
	MessagesOnly  bool
	Limit, Offset int
}
type SessionDAO struct{ db *bun.DB }

type sessionListRow struct {
	ID            string  `bun:"id"`
	CWD           string  `bun:"cwd"`
	Timestamp     string  `bun:"timestamp"`
	LastActiveAt  string  `bun:"last_active_at"`
	ChannelType   string  `bun:"channel_type"`
	ChannelID     string  `bun:"channel_id"`
	ParentSession *string `bun:"parent_session"`
	Version       int     `bun:"version"`
	ForkBoundary  int64   `bun:"fork_boundary_seq"`
	SeedLength    int64   `bun:"seed_length"`
	ForkKind      string  `bun:"fork_kind"`
	ExpertID      string  `bun:"expert_id"`
	ContentStore  string  `bun:"content_store"`
}

// sessionListColumns is the shared projection of one session row. last_active_at
// is the newest persisted entry, falling back to the creation timestamp, so
// callers order and display sessions by when they were last used rather than by
// when they were created.
const sessionLastActiveOrderExpr = "COALESCE((SELECT MAX(e.timestamp) FROM entries e WHERE e.session_id = s.id), (SELECT MAX(p.timestamp) FROM session_event_projections p WHERE p.session_id = s.id), s.timestamp)"

const sessionLastActiveExpr = sessionLastActiveOrderExpr + " AS last_active_at"

var sessionListColumns = "s.id, s.cwd, s.timestamp, " +
	sessionLastActiveExpr + ", " +
	"s.channel_type, s.channel_id, s.parent_session, s.version, s.fork_boundary_seq, s.seed_length, s.fork_kind, s.expert_id, s.content_store"

type SessionDetailAggregates struct {
	MessageCounts map[string]int
	FirstMessages map[string]string
	LatestInfos   map[string]string
}

// SessionParentRecord is the lightweight fork-lineage projection of one
// session. It deliberately carries no preview, title, or aggregate data, so a
// caller that only needs the parent graph does not replay transcripts.
type SessionParentRecord struct {
	ID            string  `bun:"id"`
	ParentSession *string `bun:"parent_session"`
}

// SessionSearchEntryRecord is one persisted entry payload considered by
// session search. Data stays raw JSON: callers decode the entry structure and
// match its text fields in Go instead of using a SQL LIKE over JSON members.
type SessionSearchEntryRecord struct {
	SessionID string `bun:"session_id"`
	Type      string `bun:"type"`
	Data      string `bun:"data"`
}

// ListParents returns the id/parent_session projection ordered by last use.
// The order mirrors the session list so callers that build a child graph keep
// the same traversal order without loading previews or titles.
func (d *SessionDAO) ListParents(ctx context.Context) ([]SessionParentRecord, error) {
	var rows []SessionParentRecord
	err := d.db.NewSelect().TableExpr("sessions AS s").
		Column("s.id", "s.parent_session").
		OrderExpr(sessionLastActiveOrderExpr+" DESC").
		Scan(ctx, &rows)
	return rows, err
}

// StreamSearchContentEntries walks the searchable payload rows for the
// requested sessions in one ordered query, invoking fn per row without
// materializing the whole result. Only entry kinds whose persisted structure has
// searchable text are selected; matching itself happens in Go on the decoded
// entry, never on the raw JSON envelope. The callback may stop early by
// returning an error.
func (d *SessionDAO) StreamSearchContentEntries(ctx context.Context, sessionIDs []string, fn func(SessionSearchEntryRecord) error) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	rows, err := d.db.NewSelect().Table("entries").
		Column("session_id", "type", "data").
		Where("session_id IN (?)", bun.In(sessionIDs)).
		Where("type IN (?)", bun.In([]string{"message", "compaction", "content_override"})).
		OrderExpr("session_id ASC").
		OrderExpr("seq ASC").
		Rows(ctx)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var record SessionSearchEntryRecord
		if err := rows.Scan(&record.SessionID, &record.Type, &record.Data); err != nil {
			return err
		}
		if err := fn(record); err != nil {
			return err
		}
	}
	return rows.Err()
}

func NewSessionDAO(db *bun.DB) *SessionDAO { return &SessionDAO{db: db} }

func (d *SessionDAO) DetailAggregates(ctx context.Context, sessionIDs []string) (SessionDetailAggregates, error) {
	result := SessionDetailAggregates{MessageCounts: make(map[string]int), FirstMessages: make(map[string]string), LatestInfos: make(map[string]string)}
	if len(sessionIDs) == 0 {
		return result, nil
	}
	var counts []struct {
		SessionID string `bun:"session_id"`
		Count     int    `bun:"message_count"`
	}
	if err := d.db.NewSelect().Table("entries").Column("session_id").ColumnExpr("COUNT(*) AS message_count").Where("session_id IN (?) AND type = ?", bun.In(sessionIDs), "message").Group("session_id").Scan(ctx, &counts); err != nil {
		return result, err
	}
	for _, row := range counts {
		result.MessageCounts[row.SessionID] = row.Count
	}
	var projectedCounts []struct {
		SessionID string `bun:"session_id"`
		Count     int    `bun:"message_count"`
	}
	if err := d.db.NewSelect().Table("session_event_projections").Column("session_id").ColumnExpr("COUNT(*) AS message_count").Where("session_id IN (?) AND type = ?", bun.In(sessionIDs), "message").Group("session_id").Scan(ctx, &projectedCounts); err != nil {
		return result, err
	}
	for _, row := range projectedCounts {
		// EventStore sessions have no payload rows in entries. Prefer the
		// projection when both stores temporarily coexist during migration.
		result.MessageCounts[row.SessionID] = row.Count
	}
	var first []struct {
		SessionID string `bun:"session_id"`
		Data      string `bun:"data"`
	}
	if err := d.db.NewSelect().TableExpr("entries AS e").Column("e.session_id", "e.data").Join("JOIN (SELECT session_id, MIN(seq) AS min_seq FROM entries WHERE type = 'message' AND session_id IN (?) GROUP BY session_id) AS first ON e.session_id = first.session_id AND e.seq = first.min_seq", bun.In(sessionIDs)).Scan(ctx, &first); err != nil {
		return result, err
	}
	for _, row := range first {
		result.FirstMessages[row.SessionID] = row.Data
	}
	var infos []struct {
		SessionID string `bun:"session_id"`
		Data      string `bun:"data"`
	}
	if err := d.db.NewSelect().Table("entries").Column("session_id", "data").Where("session_id IN (?) AND type = ?", bun.In(sessionIDs), "session_info").OrderExpr("seq DESC").Scan(ctx, &infos); err != nil {
		return result, err
	}
	for _, row := range infos {
		if _, ok := result.LatestInfos[row.SessionID]; !ok {
			result.LatestInfos[row.SessionID] = row.Data
		}
	}
	return result, nil
}

// ContentStores returns the persisted content-store mode for each requested
// session ("sqlite" or "event_store"). Callers use it to choose the cheap
// indexed projection path instead of replaying a transcript they do not need.
// Unknown IDs are absent from the result.
func (d *SessionDAO) ContentStores(ctx context.Context, sessionIDs []string) (map[string]string, error) {
	result := make(map[string]string, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		ID           string `bun:"id"`
		ContentStore string `bun:"content_store"`
	}
	if err := d.db.NewSelect().Table("sessions").Column("id", "content_store").Where("id IN (?)", bun.In(sessionIDs)).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ID] = row.ContentStore
	}
	return result, nil
}

// LatestEntriesByTypes returns the persisted payload rows of the requested
// entry types for the requested sessions, in ascending sequence order. Callers
// keep the last row per (session, type); this reads only metadata entries and
// never message payloads, so a session list does not have to replay a whole
// transcript to recover the newest binding.
func (d *SessionDAO) LatestEntriesByTypes(ctx context.Context, sessionIDs, types []string) ([]EntryRecord, error) {
	if len(sessionIDs) == 0 || len(types) == 0 {
		return nil, nil
	}
	var rows []EntryRecord
	err := d.db.NewSelect().Table("entries").
		Column("session_id", "type", "data").
		Where("session_id IN (?)", bun.In(sessionIDs)).
		Where("type IN (?)", bun.In(types)).
		OrderExpr("seq ASC").
		Scan(ctx, &rows)
	return rows, err
}

func (d *SessionDAO) InsertSession(ctx context.Context, executor bun.IDB, table string, id, cwd, timestamp, parent string, version int, channelType, channelID string, boundary, seed int64, kind, expertID string) error {
	_, err := executor.NewRaw("INSERT INTO "+table+" (id,cwd,timestamp,parent_session,version,channel_type,channel_id,fork_boundary_seq,seed_length,fork_kind,expert_id) VALUES (?,?,?,?,?,?,?,?,?,?,?)", id, cwd, timestamp, nullableSessionString(parent), version, channelType, channelID, boundary, seed, kind, expertID).Exec(ctx)
	return err
}

// UpdateSessionExpertID persists a session's expert binding (empty string
// unbinds). It mirrors the channel-binding update pattern.
func (d *SessionDAO) UpdateSessionExpertID(ctx context.Context, executor bun.IDB, table, sessionID, expertID string) error {
	_, err := executor.NewUpdate().Table(table).Set("expert_id = ?", expertID).Where("id = ?", sessionID).Exec(ctx)
	return err
}

// CompareAndSetExpertID fences a binding change against the caller's session header.
func (d *SessionDAO) CompareAndSetExpertID(ctx context.Context, table, id, expected, next string) (bool, error) {
	result, err := d.db.NewUpdate().Table(table).Set("expert_id = ?", next).Where("id = ? AND COALESCE(expert_id, '') = ?", id, expected).Exec(ctx)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// UpdateSessionCWD persists the working directory owned by a session. The
// session row is the canonical header source when a session is re-opened;
// callers must rebuild any runtime resources that were derived from the old
// directory after this succeeds.
func (d *SessionDAO) UpdateSessionCWD(ctx context.Context, executor bun.IDB, table, sessionID, cwd string) error {
	_, err := executor.NewUpdate().Table(table).Set("cwd = ?", cwd).Where("id = ?", sessionID).Exec(ctx)
	return err
}

func (d *SessionDAO) SetContentStore(ctx context.Context, executor bun.IDB, sessionID, contentStore string) error {
	_, err := executor.NewUpdate().Table("sessions").Set("content_store = ?", contentStore).Where("id = ?", sessionID).Exec(ctx)
	return err
}

// ContentStore reads the persisted canonical content-store selection of one
// session ("sqlite" or "event_store"). It is the single authority for content
// write routing: a Manager's in-memory mode is only a cache of this column, and
// another Manager (in this process or another build) can change it at any time.
func (d *SessionDAO) ContentStore(ctx context.Context, executor bun.IDB, sessionID string) (string, error) {
	var store string
	err := executor.NewSelect().Table("sessions").Column("content_store").Where("id = ?", sessionID).Limit(1).Scan(ctx, &store)
	return store, err
}

// ContentStoreFlippedAt returns the unix time the session first selected the
// EventStore, or 0 when no flip was ever recorded. It bounds how long the
// covered legacy duplicate is retained after the flip.
func (d *SessionDAO) ContentStoreFlippedAt(ctx context.Context, executor bun.IDB, sessionID string) (int64, error) {
	var flippedAt int64
	err := executor.NewSelect().Table("sessions").Column("content_store_flipped_at").Where("id = ?", sessionID).Limit(1).Scan(ctx, &flippedAt)
	return flippedAt, err
}

// SetContentStoreFlipped selects the EventStore and records the first flip time.
// Later calls keep the original timestamp: the grace window is measured from the
// irreversible step, not from the last commit.
func (d *SessionDAO) SetContentStoreFlipped(ctx context.Context, executor bun.IDB, sessionID string, now int64) error {
	_, err := executor.NewUpdate().Table("sessions").
		Set("content_store = ?", "event_store").
		Set("content_store_flipped_at = CASE WHEN content_store_flipped_at = 0 THEN ? ELSE content_store_flipped_at END", now).
		Where("id = ?", sessionID).
		Exec(ctx)
	return err
}

// FlipContentStoreOnLease selects the session's canonical content store, but
// only while the caller still holds the exact lease identity that owns the
// session. The single statement is atomic in SQLite, so a concurrent epoch
// takeover makes it affect zero rows instead of writing over the new owner.
// Unlike SetContentStore this is safe to call while a durable Run is active:
// the authority is the lease fence, not an idle-session reservation.
func (d *SessionDAO) FlipContentStoreOnLease(ctx context.Context, executor bun.IDB, sessionID, contentStore, ownerID string, epoch int64, tokenHash string, now int64) (int64, error) {
	result, err := executor.NewUpdate().Table("sessions").
		Set("content_store = ?", contentStore).
		Set("content_store_flipped_at = CASE WHEN content_store_flipped_at = 0 THEN ? ELSE content_store_flipped_at END", now).
		Where("id = ?", sessionID).
		Where("exists (select 1 from session_runtime_leases where session_runtime_leases.session_id = sessions.id and session_runtime_leases.owner_instance_id = ? and session_runtime_leases.epoch = ? and session_runtime_leases.lease_token_hash = ? and session_runtime_leases.state = ?)", ownerID, epoch, tokenHash, "active").
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func nullableSessionString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (d *SessionDAO) CurrentLeaf(ctx context.Context, executor bun.IDB, table, sessionID, excludedType string) (string, error) {
	var id string
	err := executor.NewRaw("SELECT id FROM "+table+" WHERE session_id = ? AND type != ? ORDER BY seq DESC LIMIT 1", sessionID, excludedType).Scan(ctx, &id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

func (d *SessionDAO) InsertEntry(ctx context.Context, executor bun.IDB, table string, sessionID, id, typ string, parent any, timestamp, data string) error {
	_, err := executor.NewRaw("INSERT INTO "+table+" (session_id,id,type,parent_id,timestamp,data) VALUES (?,?,?,?,?,?)", sessionID, id, typ, parent, timestamp, data).Exec(ctx)
	return err
}

// ListForDir lists the sessions of one working directory, ordered by last use.
// Case-insensitive matching keeps a session reachable from its own directory
// when the path was recorded with different casing.
func (d *SessionDAO) ListForDir(ctx context.Context, cwd string, filter SessionCWDFilter) ([]SessionRecord, error) {
	var rows []sessionListRow
	q := d.db.NewSelect().TableExpr("sessions AS s").ColumnExpr(sessionListColumns)
	applySessionCWDFilter(q, "s.cwd", cwd, filter)
	q.OrderExpr("last_active_at DESC")
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	return sessionRecordsFromRows(rows), nil
}

func applySessionCWDFilter(q *bun.SelectQuery, column, cwd string, filter SessionCWDFilter) {
	if cwd == "" {
		return
	}
	if filter == SessionCWDCaseInsensitive {
		q.Where("LOWER("+column+") = LOWER(?)", cwd)
		return
	}
	q.Where(column+" = ?", cwd)
}

// DistinctCWDs returns every persisted working-directory spelling. Callers that
// hold canonical allowed roots use this to resolve them to exact stored values
// before applying a list filter; adapters never construct path SQL themselves.
func (d *SessionDAO) DistinctCWDs(ctx context.Context) ([]string, error) {
	var cwds []string
	err := d.db.NewSelect().Table("sessions").Column("cwd").Distinct().Scan(ctx, &cwds)
	return cwds, err
}

func (d *SessionDAO) List(ctx context.Context, filter SessionListFilter) ([]SessionRecord, error) {
	var rows []sessionListRow
	q := d.db.NewSelect().TableExpr("sessions AS s").ColumnExpr(sessionListColumns)
	applySessionListFilter(q, filter)
	// A stable tie-breaker is required for LIMIT/OFFSET pages: two sessions with
	// the same last-active value must not move between pages.
	q.OrderExpr("last_active_at DESC, s.id ASC")
	if filter.Limit > 0 {
		q.Limit(int64(filter.Limit))
	}
	if filter.Offset > 0 {
		q.Offset(int64(filter.Offset))
	}
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	return sessionRecordsFromRows(rows), nil
}

// ListCatalogPage filters and paginates the session catalog by the same
// cheap fields a list row already projects. It never reads per-session detail
// (preview, message count, bindings) and never opens an EventStore: callers use
// it to find one query page first and then materialize details only for that
// page.
func (d *SessionDAO) ListCatalogPage(ctx context.Context, filter SessionListFilter, query string, limit, offset int) ([]SessionRecord, error) {
	var rows []sessionListRow
	filter.Limit, filter.Offset, filter.Search = 0, 0, ""
	q := d.db.NewSelect().TableExpr("sessions AS s").ColumnExpr(sessionListColumns)
	applySessionListFilter(q, filter)
	if needle := strings.ToLower(strings.TrimSpace(query)); needle != "" {
		q.Where(`(
			instr(lower(s.id), ?) > 0
			OR instr(lower(s.cwd), ?) > 0
			OR EXISTS (SELECT 1 FROM session_display_projection d
				WHERE d.session_id = s.id AND (instr(lower(d.title), ?) > 0 OR instr(lower(d.preview), ?) > 0))
			OR EXISTS (SELECT 1 FROM session_metadata m JOIN projects p ON p.id = m.project_id
				WHERE m.session_id = s.id AND instr(lower(p.name), ?) > 0)
			OR EXISTS (SELECT 1 FROM entries e
				WHERE e.session_id = s.id AND e.type = 'session_info'
					AND e.seq = (SELECT MAX(e2.seq) FROM entries e2 WHERE e2.session_id = s.id AND e2.type = 'session_info')
					AND instr(lower(json_extract(e.data, '$.name')), ?) > 0)
			OR EXISTS (SELECT 1 FROM entries e
				WHERE e.session_id = s.id AND e.type = 'message'
					AND e.seq = (SELECT MIN(e2.seq) FROM entries e2 WHERE e2.session_id = s.id AND e2.type = 'message')
					AND json_extract(e.data, '$.message.role') = 'user'
					AND instr(lower(e.data), ?) > 0)
		)`, needle, needle, needle, needle, needle, needle, needle)
	}
	q.OrderExpr("last_active_at DESC, s.id ASC")
	if limit > 0 {
		q.Limit(int64(limit))
	}
	if offset > 0 {
		q.Offset(int64(offset))
	}
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	return sessionRecordsFromRows(rows), nil
}

func sessionRecordsFromRows(rows []sessionListRow) []SessionRecord {
	result := make([]SessionRecord, len(rows))
	for i, row := range rows {
		lastActive := row.LastActiveAt
		if lastActive == "" {
			lastActive = row.Timestamp
		}
		result[i] = SessionRecord{ID: row.ID, CWD: row.CWD, Timestamp: row.Timestamp, LastActiveAt: lastActive, ChannelType: row.ChannelType, ChannelID: row.ChannelID, ParentSession: row.ParentSession, Version: row.Version, ForkBoundarySeq: row.ForkBoundary, SeedLength: row.SeedLength, ForkKind: row.ForkKind, ExpertID: row.ExpertID, ContentStore: row.ContentStore}
	}
	return result
}
func applySessionListFilter(q *bun.SelectQuery, filter SessionListFilter) {
	applySessionCWDFilter(q, "s.cwd", filter.CWD, filter.CWDFilter)
	if filter.CWDs != nil {
		if len(filter.CWDs) == 0 {
			q.Where("1 = 0")
		} else {
			q.Where("s.cwd IN (?)", bun.In(filter.CWDs))
		}
	}
	if filter.ProjectID != "" {
		q.Where("EXISTS (SELECT 1 FROM session_metadata m WHERE m.session_id = s.id AND m.project_id = ?)", filter.ProjectID)
	}
	if filter.Ungrouped {
		q.Where("NOT EXISTS (SELECT 1 FROM session_metadata m WHERE m.session_id = s.id AND m.project_id IS NOT NULL AND m.project_id != '')")
	}
	if filter.MessagesOnly {
		q.Where("EXISTS (SELECT 1 FROM entries e WHERE e.session_id = s.id AND e.type = 'message') OR EXISTS (SELECT 1 FROM session_event_projections p WHERE p.session_id = s.id AND p.type = 'message')")
	}
	if filter.Search != "" {
		p := "%" + filter.Search + "%"
		q.Where("(s.id LIKE ? COLLATE NOCASE OR s.cwd LIKE ? COLLATE NOCASE OR s.channel_type LIKE ? COLLATE NOCASE OR s.channel_id LIKE ? COLLATE NOCASE OR EXISTS (SELECT 1 FROM entries e WHERE e.session_id = s.id AND e.data LIKE ? COLLATE NOCASE))", p, p, p, p, p)
	}
}

func (d *SessionDAO) Count(ctx context.Context, filter SessionListFilter) (int, error) {
	q := d.db.NewSelect().TableExpr("sessions AS s").ColumnExpr("COUNT(*)")
	applySessionListFilter(q, filter)
	var count int
	return count, q.Scan(ctx, &count)
}

// ExistingIDs returns the subset of sessionIDs that have a row in the sessions
// table. It lets a batch read distinguish a deleted session from one with no
// durable execution rows without issuing one existence query per session.
func (d *SessionDAO) ExistingIDs(ctx context.Context, executor bun.IDB, sessionIDs []string) ([]string, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	var ids []string
	err := executor.NewSelect().Table("sessions").Column("id").Where("id IN (?)", bun.In(sessionIDs)).Scan(ctx, &ids)
	return ids, err
}

// FindListByID returns the session-list projection row for one session, or nil
// when the session does not exist. It reuses the same columns and row mapping as
// the full listing so a single-session read cannot drift from List.
func (d *SessionDAO) FindListByID(ctx context.Context, id string) (*SessionRecord, error) {
	if id == "" {
		return nil, nil
	}
	row := new(sessionListRow)
	err := d.db.NewSelect().TableExpr("sessions AS s").ColumnExpr(sessionListColumns).Where("s.id = ?", id).Limit(1).Scan(ctx, row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	records := sessionRecordsFromRows([]sessionListRow{*row})
	return &records[0], nil
}

func (d *SessionDAO) FindExact(ctx context.Context, table, id string) (string, error) {
	var value string
	err := d.db.NewSelect().Table(table).Column("id").Where("id = ?", id).Limit(1).Scan(ctx, &value)
	return value, err
}
func escapeLikePrefix(prefix string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(prefix)
}

func (d *SessionDAO) PrefixIDs(ctx context.Context, table, cwd, prefix string) ([]string, error) {
	var ids []string
	err := d.db.NewSelect().Table(table).Column("id").Where("cwd = ? AND id LIKE ? ESCAPE '\\'", cwd, escapeLikePrefix(prefix)+"%").Scan(ctx, &ids)
	return ids, err
}
func (d *SessionDAO) Timestamp(ctx context.Context, table, id string) (string, error) {
	var value string
	err := d.db.NewSelect().Table(table).Column("timestamp").Where("id = ?", id).Limit(1).Scan(ctx, &value)
	return value, err
}
func (d *SessionDAO) Header(ctx context.Context, table, id string) (*SessionRecord, error) {
	row := new(SessionRecord)
	err := d.db.NewSelect().Table(table).Column("cwd", "timestamp", "parent_session", "version", "channel_type", "channel_id", "fork_boundary_seq", "seed_length", "fork_kind", "expert_id", "content_store").Where("id = ?", id).Limit(1).Scan(ctx, row)
	return row, err
}
func (d *SessionDAO) Entries(ctx context.Context, table, sessionID string) ([]EntryRecord, error) {
	var rows []EntryRecord
	err := d.db.NewSelect().Table(table).Column("type", "data").Where("session_id = ?", sessionID).OrderExpr("seq ASC").Scan(ctx, &rows)
	return rows, err
}

// TranscriptRows returns every transcript row of one session with its durable
// identity (sequence, ID, type, parent) and payload, ordered by sequence.
// `Entries` deliberately projects only type/data for replay callers; migrating a
// session between content stores additionally needs the legacy sequence each
// `conversation_turns` bound was written against, which is why this reads the
// identity columns as well.
func (d *SessionDAO) TranscriptRows(ctx context.Context, table, sessionID string) ([]EntryRecord, error) {
	var rows []EntryRecord
	err := d.db.NewSelect().Table(table).Column("seq", "id", "type", "parent_id", "data").Where("session_id = ?", sessionID).OrderExpr("seq ASC").Scan(ctx, &rows)
	return rows, err
}

// DeleteSession removes the session row and every child row that references
// it. tables lists the session_id-keyed child tables and must be ordered
// child-first so the delete stays safe if SQLite foreign key enforcement is
// ever enabled. Child tables without a session_id column are pruned through
// their session-owned parents before those parents are deleted.
func (d *SessionDAO) DeleteSession(ctx context.Context, executor bun.IDB, sessionID string, tables []string) error {
	if _, err := executor.NewDelete().Table("session_fork_requests").Where("source_session_id = ? OR child_session_id = ?", sessionID, sessionID).Exec(ctx); err != nil {
		return err
	}
	// delivery_operations has no session_id column; prune it through its
	// session-owned intent parent before delivery_intents is deleted.
	if _, err := executor.NewDelete().Table("delivery_operations").
		Where("intent_id IN (SELECT id FROM delivery_intents WHERE session_id = ?)", sessionID).Exec(ctx); err != nil {
		return err
	}
	// attachment_deliveries has no session_id column; prune it through its
	// session-owned attachment parent before session_attachments is deleted.
	if _, err := executor.NewDelete().Table("attachment_deliveries").
		Where("attachment_id IN (SELECT id FROM session_attachments WHERE session_id = ?)", sessionID).Exec(ctx); err != nil {
		return err
	}
	for _, table := range tables {
		if _, err := executor.NewDelete().Table(table).Where("session_id = ?", sessionID).Exec(ctx); err != nil {
			return err
		}
	}
	_, err := executor.NewDelete().Table("sessions").Where("id = ?", sessionID).Exec(ctx)
	return err
}
func (d *SessionDAO) UpsertCapability(ctx context.Context, executor bun.IDB, row *SessionCapabilityRecord) error {
	_, err := executor.NewInsert().Model(row).On("CONFLICT(session_id) DO UPDATE SET mode=excluded.mode, display_mode=excluded.display_mode, delegate_mode=excluded.delegate_mode, multi_agent=excluded.multi_agent, workflows=excluded.workflows, web_search=excluded.web_search, browser=excluded.browser, a2a_master=excluded.a2a_master, updated_at=excluded.updated_at").Exec(ctx)
	return err
}
func (d *SessionDAO) Capability(ctx context.Context, sessionID string) (*SessionCapabilityRecord, error) {
	row := new(SessionCapabilityRecord)
	err := d.db.NewSelect().Model(row).Where("session_id = ?", sessionID).Limit(1).Scan(ctx)
	return row, err
}
func (d *SessionDAO) InsertRunEvent(ctx context.Context, executor bun.IDB, row *SessionRunEventRecord) error {
	_, err := executor.NewInsert().Model(row).ExcludeColumn("seq").Exec(ctx)
	return err
}
func (d *SessionDAO) ListRunEvents(ctx context.Context, sessionID string) ([]SessionRunEventRecord, error) {
	return d.ListRunEventsFrom(ctx, d.db, sessionID)
}
func (d *SessionDAO) ListRunEventsFrom(ctx context.Context, executor bun.IDB, sessionID string) ([]SessionRunEventRecord, error) {
	var rows []SessionRunEventRecord
	err := executor.NewSelect().Model(&rows).Where("session_id = ?", sessionID).OrderExpr("seq ASC").Scan(ctx)
	return rows, err
}
func (d *SessionDAO) MaxRunEventSeq(ctx context.Context, runID string) (int64, error) {
	var seq int64
	err := d.db.NewSelect().Table("session_run_events").ColumnExpr("COALESCE(MAX(seq), 0)").Where("run_id = ?", runID).Scan(ctx, &seq)
	return seq, err
}
func (d *SessionDAO) InsertCapabilityEvent(ctx context.Context, executor bun.IDB, row *SessionCapabilityEventRecord) error {
	_, err := executor.NewInsert().Model(row).ExcludeColumn("seq").Exec(ctx)
	return err
}
func (d *SessionDAO) ListCapabilityEvents(ctx context.Context, sessionID string) ([]SessionCapabilityEventRecord, error) {
	var rows []SessionCapabilityEventRecord
	err := d.db.NewSelect().Model(&rows).Where("session_id = ?", sessionID).OrderExpr("seq ASC").Scan(ctx)
	return rows, err
}
func (d *SessionDAO) Messages(ctx context.Context, sessionID string) ([]EntryRecord, error) {
	var rows []EntryRecord
	err := d.db.NewSelect().Table("entries").Column("seq", "type", "data").Where("session_id = ? AND type IN (?, ?, ?)", sessionID, "message", "compaction", "content_override").OrderExpr("seq ASC").Scan(ctx, &rows)
	return rows, err
}
func (d *SessionDAO) SimpleEntries(ctx context.Context, sessionID string) ([]EntryRecord, error) {
	var rows []EntryRecord
	err := d.db.NewSelect().Table("entries").Column("seq", "data").Where("session_id = ?", sessionID).OrderExpr("seq ASC").Scan(ctx, &rows)
	return rows, err
}
func (d *SessionDAO) MessagesAfter(ctx context.Context, sessionID string, after int64, limit int) ([]EntryRecord, error) {
	var rows []EntryRecord
	q := d.db.NewSelect().Table("entries").Column("seq", "data").Where("session_id = ? AND type = ? AND seq > ?", sessionID, "message", after).OrderExpr("seq ASC").Limit(int64(limit))
	return rows, q.Scan(ctx, &rows)
}
func (d *SessionDAO) MessagesLatest(ctx context.Context, sessionID string, limit int) ([]EntryRecord, error) {
	var rows []EntryRecord
	q := d.db.NewSelect().Table("entries").Column("seq", "data").Where("session_id = ? AND type = ?", sessionID, "message").OrderExpr("seq DESC").Limit(int64(limit))
	return rows, q.Scan(ctx, &rows)
}
func (d *SessionDAO) MessagesBefore(ctx context.Context, sessionID string, before int64, limit int) ([]EntryRecord, error) {
	var rows []EntryRecord
	q := d.db.NewSelect().Table("entries").Column("seq", "data").Where("session_id = ? AND type = ? AND seq < ?", sessionID, "message", before).OrderExpr("seq DESC").Limit(int64(limit))
	return rows, q.Scan(ctx, &rows)
}
func (d *SessionDAO) RunEventsAfter(ctx context.Context, sessionID string, after int64, limit int) ([]SessionRunEventRecord, error) {
	var rows []SessionRunEventRecord
	q := d.db.NewSelect().Model(&rows).Where("session_id = ? AND seq > ?", sessionID, after).OrderExpr("seq ASC")
	if limit > 0 {
		q.Limit(int64(limit))
	}
	return rows, q.Scan(ctx)
}
func (d *SessionDAO) CapabilityEventsAfter(ctx context.Context, sessionID string, after int64, limit int) ([]SessionCapabilityEventRecord, error) {
	var rows []SessionCapabilityEventRecord
	q := d.db.NewSelect().Model(&rows).Where("session_id = ? AND seq > ?", sessionID, after).OrderExpr("seq ASC")
	if limit > 0 {
		q.Limit(int64(limit))
	}
	return rows, q.Scan(ctx)
}

func reverseRunEventRecords(rows []SessionRunEventRecord) {
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
}

func reverseCapabilityEventRecords(rows []SessionCapabilityEventRecord) {
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
}

func (d *SessionDAO) RunEventsBefore(ctx context.Context, sessionID string, before int64, limit int) ([]SessionRunEventRecord, error) {
	var rows []SessionRunEventRecord
	q := d.db.NewSelect().Model(&rows).Where("session_id = ?", sessionID)
	if before > 0 {
		q.Where("seq < ?", before)
	}
	q.OrderExpr("seq DESC")
	if limit > 0 {
		q.Limit(int64(limit))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	reverseRunEventRecords(rows)
	return rows, nil
}

func (d *SessionDAO) CapabilityEventsBefore(ctx context.Context, sessionID string, before int64, limit int) ([]SessionCapabilityEventRecord, error) {
	var rows []SessionCapabilityEventRecord
	q := d.db.NewSelect().Model(&rows).Where("session_id = ?", sessionID)
	if before > 0 {
		q.Where("seq < ?", before)
	}
	q.OrderExpr("seq DESC")
	if limit > 0 {
		q.Limit(int64(limit))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	reverseCapabilityEventRecords(rows)
	return rows, nil
}

func (d *SessionDAO) MaxRunEventSeqForSession(ctx context.Context, sessionID string, decisionOnly bool) (int64, error) {
	var seq int64
	q := d.db.NewSelect().Table("session_run_events").ColumnExpr("COALESCE(MAX(seq), 0)").Where("session_id = ?", sessionID)
	if decisionOnly {
		q.Where("(lower(event_type) LIKE '%approval%' OR lower(event_type) LIKE '%question%')")
	}
	err := q.Scan(ctx, &seq)
	return seq, err
}

func (d *SessionDAO) MaxCapabilityEventSeqForSession(ctx context.Context, sessionID string) (int64, error) {
	var seq int64
	err := d.db.NewSelect().Table("session_capability_events").ColumnExpr("COALESCE(MAX(seq), 0)").Where("session_id = ?", sessionID).Scan(ctx, &seq)
	return seq, err
}
func IsNoRowsSession(err error) bool { return err == sql.ErrNoRows }

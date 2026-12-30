package desktop

import (
	"strings"
	"testing"
	"time"
)

func setActivityTranscript(a *nativeApp, messages ...*chatMessage) {
	a.messages = messages
	a.messageIndex = make(map[string]*chatMessage, len(messages))
	for _, message := range messages {
		a.messageIndex[message.ID] = message
	}
}

func activityFixture() []*chatMessage {
	return []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "question", Done: true},
		{ID: "thought:t1", Kind: messageThought, Text: "first reasoning", Done: true, ThoughtDuration: 2 * time.Second},
		{ID: "thought:t2", Kind: messageThought, Text: "second reasoning", Done: true, ThoughtDuration: 3 * time.Second},
		{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "completed", Done: true},
		{ID: "tool:b", Kind: messageTool, ToolID: "b", ToolTitle: "bash: test", ToolStatus: "failed", Done: true},
		{ID: "thought:t3", Kind: messageThought, Text: "third reasoning", Done: true, ThoughtDuration: time.Second},
		{ID: "agent:a1", Kind: messageAssistant, Text: "answer", Done: true},
		{ID: "tool:c", Kind: messageTool, ToolID: "c", ToolTitle: "edit", ToolStatus: "completed", Done: true},
		{ID: "plan:p1", Kind: messagePlan, Plan: []planEntry{{Content: "step", Status: "completed"}}, Done: true},
		{ID: "thought:t4", Kind: messageThought, Text: "single reasoning", Done: true, Collapsed: true},
	}
}

func TestTranscriptActivityGroupsOnlyConsecutiveThoughtsAndTools(t *testing.T) {
	a := testApp()
	original := activityFixture()
	setActivityTranscript(a, original...)

	rows := a.transcriptRows()
	if len(rows) != 6 {
		t.Fatalf("rows = %d, want 6: %+v", len(rows), rows)
	}
	header := rows[1]
	if header.Group == nil || !header.Header || header.Key != "activity:thought:t1" {
		t.Fatalf("activity header = %+v", header)
	}
	if len(header.Group.Members) != 5 {
		t.Fatalf("activity members = %d, want 5", len(header.Group.Members))
	}
	if got := activityMeta(header.Group); got != "3 段思考 · 2 个工具 · 1 个失败 · 6s" {
		t.Fatalf("activity meta = %q", got)
	}
	if a.activityExpanded(header.Key) {
		t.Fatalf("activity must start collapsed")
	}
	// An assistant, a single tool, a plan, and a single thought each stay their
	// own row; only the run of adjacent thought/tool blocks is folded.
	for index, want := range map[int]string{2: "agent:a1", 3: "tool:c", 4: "plan:p1", 5: "thought:t4"} {
		if rows[index].Key != want || rows[index].Group != nil || rows[index].Message.ID != want {
			t.Fatalf("row %d = %+v, want %s", index, rows[index], want)
		}
	}
	if len(a.messages) != len(original) {
		t.Fatalf("projection changed message count: %d != %d", len(a.messages), len(original))
	}
	for index, message := range original {
		if a.messages[index] != message {
			t.Fatalf("projection replaced canonical message %d", index)
		}
	}
}

func TestTranscriptActivityExpansionKeepsMemberOrderAndStableRows(t *testing.T) {
	a := testApp()
	setActivityTranscript(a, activityFixture()...)
	rows := a.transcriptRows()
	header := rows[1]
	a.toggleActivity(header.Key)

	expanded := a.transcriptRows()
	if len(expanded) != 11 {
		t.Fatalf("expanded rows = %d, want 11: %+v", len(expanded), expanded)
	}
	if expanded[1].Key != header.Key || !expanded[1].Header {
		t.Fatalf("header must keep its row key: %+v", expanded[1])
	}
	want := []string{"thought:t1", "thought:t2", "tool:a", "tool:b", "thought:t3"}
	for index, key := range want {
		row := expanded[index+2]
		if row.Key != key || row.Group == nil || row.Header || row.Message.ID != key {
			t.Fatalf("expanded member %d = %+v, want %s", index, row, key)
		}
	}
	// The choice is remembered across projections; a replay or repaint does not
	// reset it.
	if !a.activityExpanded(header.Key) {
		t.Fatalf("manual expansion was lost")
	}
	if again := a.transcriptRows(); len(again) != len(expanded) || again[2].Key != want[0] {
		t.Fatalf("second projection changed the expansion: %+v", again)
	}

	a.toggleActivity(header.Key)
	if collapsed := a.transcriptRows(); len(collapsed) != len(rows) || collapsed[1].Key != header.Key {
		t.Fatalf("collapse did not restore the summary rows: %+v", collapsed)
	}
	if len(a.messages) != 10 {
		t.Fatalf("projection mutated the canonical transcript: %d", len(a.messages))
	}
}

func TestTranscriptActivityEmptyThoughtAndHistoryDuration(t *testing.T) {
	a := testApp()
	setActivityTranscript(a,
		&chatMessage{ID: "thought:empty", Kind: messageThought, Done: true, Collapsed: true},
		&chatMessage{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "completed", Done: true},
		&chatMessage{ID: "thought:t1", Kind: messageThought, Text: "reasoning", Done: true, ThoughtDuration: 0},
	)
	rows := a.transcriptRows()
	if len(rows) != 1 || rows[0].Group == nil || len(rows[0].Group.Members) != 3 {
		t.Fatalf("empty thought must stay inside its activity: %+v", rows)
	}
	if got := activityMeta(rows[0].Group); got != "1 段思考 · 1 个工具" {
		t.Fatalf("history meta invented a duration: %q", got)
	}
	if activityActive(rows[0].Group) {
		t.Fatalf("finished history activity must be inactive")
	}
	a.toggleActivity(rows[0].Key)
	expanded := a.transcriptRows()
	if len(expanded) != 3 {
		t.Fatalf("expanded rows = %d, want header + tool + thought: %+v", len(expanded), expanded)
	}
	if expanded[1].Message.Kind != messageTool || expanded[2].Message.Kind != messageThought {
		t.Fatalf("expanded members = %+v", expanded[1:])
	}
}

func TestTranscriptActivityHeadlessExpandCollapseAndProgress(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	thought := &chatMessage{
		ID:   "thought:t1",
		Kind: messageThought,
		Text: "first part " + strings.Repeat("x", 80) + " TAIL",
		Done: false,
		At:   time.Now(),
	}
	setActivityTranscript(a,
		&chatMessage{ID: "u1", Kind: messageUser, Text: "question", Done: true},
		thought,
		&chatMessage{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "in_progress"},
		&chatMessage{ID: "thought:t2", Kind: messageThought, Text: "second reasoning", Done: true},
		&chatMessage{ID: "tool:b", Kind: messageTool, ToolID: "b", ToolTitle: "bash: test", ToolStatus: "failed", Done: true},
	)
	tt := newTestWindow(t, a.view, 1180, 900)
	if !textPresent(tt, "思考中…") {
		t.Fatalf("running activity label missing: %q", tt.Texts())
	}
	meta := "2 段思考 · 2 个工具 · 1 个运行中 · 1 个失败"
	if !textPresent(tt, meta) {
		t.Fatalf("activity meta missing: %q", meta)
	}
	if !textPresent(tt, "read_file") || !textPresent(tt, "bash: test") {
		t.Fatalf("activity tool names missing: %q", tt.Texts())
	}
	if !textPresent(tt, "TAIL") {
		t.Fatalf("collapsed running thought must preview its tail: %q", tt.Texts())
	}
	if tt.HasText("second reasoning") {
		t.Fatalf("collapsed activity must not show full thought bodies: %q", tt.Texts())
	}

	label := "思考中… · " + meta
	if err := tt.Click(label); err != nil {
		t.Fatalf("expand activity: %v", err)
	}
	if !a.activityExpanded("activity:thought:t1") {
		t.Fatalf("click did not expand the activity")
	}
	if !tt.HasText("second reasoning") {
		t.Fatalf("expanded activity must show the thought bodies: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("collapse activity: %v", err)
	}
	if a.activityExpanded("activity:thought:t1") {
		t.Fatalf("second click did not collapse the activity")
	}
	if tt.HasText("second reasoning") {
		t.Fatalf("collapsed activity still shows a thought body: %q", tt.Texts())
	}
}

func TestClippedToolTitleShowsTooltipAndStillExpands(t *testing.T) {
	a := testApp()
	m := &chatMessage{
		ID: "tool:read", Kind: messageTool, ToolID: "read", ToolStatus: "completed",
		ToolTitle: "read: " + strings.Repeat("folder/", 12) + "notes.md", ToolText: "result",
	}
	tt := newTestWindow(t, func() { a.toolCard(a.applyTheme(), m) }, 360, 180)
	// The button's accessible label also contains the title.
	before := countText(tt.Texts(), m.ToolTitle)
	if err := tt.Hover(m.ToolTitle); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := countText(tt.Texts(), m.ToolTitle); got != before+1 {
		t.Fatalf("hover should add one full title tooltip, got %d labels after %d before", got, before)
	}
	if err := tt.Click(m.ToolTitle); err != nil {
		t.Fatal(err)
	}
	if !m.ToolExpanded {
		t.Fatal("clicking the title should expand the tool card")
	}
}

func TestTranscriptActivityEnglishAndToolOnlyLabels(t *testing.T) {
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	SetLocale("en")
	a.currentSession = "s1"
	setActivityTranscript(a,
		&chatMessage{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "completed", Done: true},
		&chatMessage{ID: "tool:b", Kind: messageTool, ToolID: "b", ToolTitle: "edit", ToolStatus: "failed", Done: true},
	)
	tt := newTestWindow(t, a.view, 1180, 900)
	assertNoChineseUI(t, "tool activity", tt.Texts())
	if !textPresent(tt, "Tool activity") || !textPresent(tt, "2 tools") || !textPresent(tt, "1 failed") {
		t.Fatalf("English tool activity labels = %q", tt.Texts())
	}
}

func TestTranscriptActivityDigestJumpUsesDisplayRowIndex(t *testing.T) {
	a := testApp()
	setActivityTranscript(a,
		&chatMessage{ID: "u1", Kind: messageUser, Text: "first", Done: true},
		&chatMessage{ID: "thought:t1", Kind: messageThought, Text: "reasoning", Done: true},
		&chatMessage{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "completed", Done: true},
		&chatMessage{ID: "u2", Kind: messageUser, Text: "second", Done: true},
	)
	rows := a.transcriptRows()
	user := a.messageByID("u2")
	if index := a.transcriptRowIndex(rows, user); index != 2 {
		t.Fatalf("collapsed display index = %d, want 2", index)
	}
	a.toggleActivity("activity:thought:t1")
	rows = a.transcriptRows()
	if index := a.transcriptRowIndex(rows, user); index != 4 {
		t.Fatalf("expanded display index = %d, want 4", index)
	}
	tt := newTestWindow(t, a.view, 1180, 900)
	if !a.jumpToDigestTurn("u2") {
		t.Fatalf("digest jump lost its user anchor")
	}
	_ = tt
}

func TestTranscriptActivityToolOnlyRunningIsNotThinking(t *testing.T) {
	a := testApp()
	setActivityTranscript(a,
		&chatMessage{ID: "thought:t1", Kind: messageThought, Text: "finished reasoning", Done: true},
		&chatMessage{ID: "tool:a", Kind: messageTool, ToolID: "a", ToolTitle: "read_file", ToolStatus: "in_progress"},
	)
	group := a.transcriptRows()[0].Group
	if group == nil {
		t.Fatalf("expected an activity group")
	}
	if got := activityLabel(group); got != T("正在运行工具…") {
		t.Fatalf("tool-only running label = %q, want %q", got, T("正在运行工具…"))
	}
	if got := activityMeta(group); got != "1 段思考 · 1 个工具 · 1 个运行中" {
		t.Fatalf("tool-only running meta = %q", got)
	}
}

func TestTranscriptActivityExpansionTravelsWithSessionSnapshot(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	setActivityTranscript(a,
		&chatMessage{ID: "thought:a", Kind: messageThought, Text: "one", Done: true},
		&chatMessage{ID: "thought:b", Kind: messageThought, Text: "two", Done: true},
	)
	header := a.transcriptRows()[0].Key
	a.toggleActivity(header)
	snapshot := a.snapshotSession()

	a.clearSessionState("s2")
	setActivityTranscript(a,
		&chatMessage{ID: "thought:c", Kind: messageThought, Text: "three", Done: true},
		&chatMessage{ID: "thought:d", Kind: messageThought, Text: "four", Done: true},
	)
	if a.activityExpanded("activity:thought:c") {
		t.Fatalf("a new session must not inherit the previous expansion")
	}

	a.restoreSession(snapshot)
	if !a.activityExpanded(header) {
		t.Fatalf("restoring s1 must restore its own activity expansion")
	}
	if a.currentSession != "s1" || len(a.messages) != 2 {
		t.Fatalf("restored session state = %q with %d messages", a.currentSession, len(a.messages))
	}
}

func TestBoundedActivityNames(t *testing.T) {
	names := []string{"read_file", "bash: test", "edit", "grep", "find", "write", "workflow_lint"}
	got := boundedActivityNames(names, 20)
	if runes := []rune(got); len(runes) != 21 || runes[20] != '…' {
		t.Fatalf("bounded names = %q (%d runes)", got, len(runes))
	}
	if got := boundedActivityNames([]string{"read_file"}, 20); got != "read_file" {
		t.Fatalf("short names must stay intact: %q", got)
	}
}

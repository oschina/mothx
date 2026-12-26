package desktop

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func transcriptTextUpdate(kind, id, text string) sessionUpdate {
	return sessionUpdate{
		SessionUpdate: kind,
		MessageID:     id,
		Content:       json.RawMessage(`{"type":"text","text":"` + text + `"}`),
	}
}

// Loading older messages is driven by scrolling to the top of the transcript.
// A page in flight disarms the next load, and only scrolling away from the top
// arms it again, so one gesture cannot chain through the whole history. A
// transcript shorter than its view keeps filling.
func TestTranscriptOlderPageDue(t *testing.T) {
	cases := []struct {
		name         string
		first, last  int
		atEnd, armed bool
		cursor       string
		loading      bool
		failed, want bool
	}{
		{name: "at the top", first: 0, last: 12, armed: true, cursor: "c", want: true},
		{name: "not at the top", first: 1, last: 12, armed: true, cursor: "c"},
		{name: "disarmed until scrolled away", first: 0, last: 12, cursor: "c"},
		{name: "short transcript keeps filling", first: 0, last: 4, atEnd: true, cursor: "c", want: true},
		{name: "failed automatic fill does not retry", first: 0, last: 4, atEnd: true, cursor: "c", failed: true},
		{name: "an armed scroll retries after a failure", first: 0, last: 12, armed: true, cursor: "c", failed: true, want: true},
		{name: "no older page", first: 0, last: 12, armed: true},
		{name: "already loading", first: 0, last: 12, armed: true, cursor: "c", loading: true},
		{name: "nothing laid out", first: 0, last: -1, armed: true, cursor: "c"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transcriptOlderPageDue(tc.first, tc.last, tc.atEnd, tc.armed, tc.cursor, tc.loading, tc.failed)
			if got != tc.want {
				t.Fatalf("transcriptOlderPageDue = %v, want %v", got, tc.want)
			}
		})
	}
}

// A page request started while the transcript was building must request the
// next frame itself: the loading/retry row was built before the list, so the
// state this frame changed would otherwise wait for an unrelated repaint.
func TestAutoloadOlderTranscriptPaintsItsState(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.setFeatures(map[string]bool{"sessionHistoryPaging": true})
	for i := 0; i < 4; i++ {
		a.appendMessage(&chatMessage{ID: fmt.Sprintf("m%d", i), Kind: messageUser, Text: fmt.Sprintf("message %d", i), Done: true})
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	// Let the first frame lay the list out and settle any motion, so the
	// measured frame is the only one that can start the request.
	tt.Advance(time.Second)
	a.transcriptNextCursor = "cursor"
	repaintAll()
	tt.Frame()
	if !a.transcriptOlderFailed {
		t.Fatal("a short transcript at its end did not request an older page")
	}
	if !tt.HasText(T("加载失败，点击重试")) {
		t.Fatalf("automatic paging did not paint its retry state: %q", tt.Texts())
	}
}

// Scrolling to the top of the visible transcript is what loads the next older
// page; there is no button to click. The test sees the load gate disarm, which
// happens before the request (this shell has no ACP client).
func TestScrollingToTopRequestsOlderTranscript(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.currentSession = "s1"
	a.setFeatures(map[string]bool{"sessionHistoryPaging": true})
	a.transcriptNextCursor = "cursor"
	for i := 0; i < 60; i++ {
		a.appendMessage(&chatMessage{
			ID:   fmt.Sprintf("m%d", i),
			Kind: messageUser,
			Text: fmt.Sprintf("message %d", i),
			Done: true,
		})
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	newest, ok := tt.Find("message 59")
	if !ok {
		t.Fatalf("newest message not rendered: %v", tt.Texts())
	}
	tt.Scroll(ui.Point{X: newest.X + newest.W/2, Y: newest.Y + newest.H/2}, 0, -20000)
	repaintAll()
	tt.Frame()
	if a.transcriptOlderArmed {
		t.Fatal("reaching the top of the transcript did not request an older page")
	}
	// The page arrives and the list arms the next explicit scroll.
	a.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "older-a", "older a"),
		transcriptTextUpdate("agent_message_chunk", "older-b", "older b"),
	}, NextCursor: "older-2"}, true)
	repaintAll()
	tt.Frame()
	repaintAll()
	tt.Frame()
	if a.transcriptOlderArmed && a.transcriptLoading {
		t.Fatal("a prepended page chained into a loading request")
	}
}

// A failed page is retried only by an explicit reader action, never by the
// automatic short-transcript fill. The retry starts a fresh load and leaves
// the automatic gate disarmed while that request owns the loading flag.
func TestRetryOlderTranscriptClearsFailure(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"sessionHistoryPaging": true})
	a.currentSession = "s1"
	a.transcriptNextCursor = "cursor"
	a.transcriptOlderFailed = true
	a.transcriptOlderArmed = false
	a.setClient(newACPClient(nil, nil, nil))
	a.retryOlderTranscript()
	if a.transcriptOlderFailed || a.transcriptOlderArmed {
		t.Fatalf("retry state = failed:%v armed:%v, want a fresh disarmed retry", a.transcriptOlderFailed, a.transcriptOlderArmed)
	}
	if !a.transcriptLoading || a.transcriptLoadingSession != "s1" {
		t.Fatalf("retry did not start a tracked load: loading=%v owner=%q", a.transcriptLoading, a.transcriptLoadingSession)
	}
}

// Without a client the page cannot be requested. That must disarm the
// automatic fill instead of retrying on every frame.
func TestOlderTranscriptWithoutClientDisarmsAutoFill(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"sessionHistoryPaging": true})
	a.currentSession = "s1"
	a.transcriptNextCursor = "cursor"
	a.transcriptOlderArmed = true
	a.loadOlderTranscript()
	if !a.transcriptOlderFailed || a.transcriptOlderArmed {
		t.Fatalf("state = failed:%v armed:%v, want a disarmed failure", a.transcriptOlderFailed, a.transcriptOlderArmed)
	}
	if a.transcriptLoading {
		t.Fatal("a request that was never sent must not stay loading")
	}
}

// A response that lands after the person switched away clears the cached
// loading flag of the session that requested it.
func TestStaleOlderPageClearsCachedLoading(t *testing.T) {
	a := testApp()
	a.currentSession = "s2"
	a.sessionStates["s1"] = sessionSnapshot{ID: "s1", TranscriptLoading: true}
	a.transcriptLoadingSession = "s1"
	a.clearTranscriptLoadingFor("s1")
	if a.sessionStates["s1"].TranscriptLoading {
		t.Fatal("the background session stayed in loading state")
	}
	if a.transcriptLoadingSession != "" {
		t.Fatalf("loading owner = %q, want cleared", a.transcriptLoadingSession)
	}
}

// Restoring a snapshot whose loading flag belongs to an expired request must
// not revive the loading line forever.
func TestRestoreDropsStaleTranscriptLoading(t *testing.T) {
	a := testApp()
	a.transcriptLoadingSession = "s2"
	a.restoreSession(sessionSnapshot{ID: "s1", TranscriptLoading: true, TranscriptOlderArmed: true})
	if a.transcriptLoading {
		t.Fatal("a stale loading flag was restored")
	}
}

func TestApplyTranscriptPageInitialAndPrepend(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyTranscriptPage("s1", &transcriptPageResult{
		SessionID:  "s1",
		Updates:    []sessionUpdate{transcriptTextUpdate("agent_message_chunk", "m2", "newer")},
		NextCursor: "older-1",
	}, false)
	if len(a.messages) != 1 || a.messages[0].Text != "newer" || a.transcriptNextCursor != "older-1" {
		t.Fatalf("initial page = %+v cursor=%q", a.messages, a.transcriptNextCursor)
	}

	a.applyTranscriptPage("s1", &transcriptPageResult{
		SessionID: "s1",
		Updates: []sessionUpdate{
			transcriptTextUpdate("agent_message_chunk", "m1", "older"),
			transcriptTextUpdate("agent_message_chunk", "m2", "duplicate"),
		},
		NextCursor: "",
	}, true)
	if len(a.messages) != 2 {
		t.Fatalf("prepend dedupe = %+v", a.messages)
	}
	if a.messages[0].ID != "agent:m1" || a.messages[0].Text != "older" {
		t.Fatalf("older message = %+v", a.messages[0])
	}
	if a.messages[1].ID != "agent:m2" || a.messages[1].Text != "newer" {
		t.Fatalf("newer message must stay authoritative: %+v", a.messages[1])
	}
	if a.transcriptNextCursor != "" {
		t.Fatalf("cursor = %q", a.transcriptNextCursor)
	}
	if a.messageByID("agent:m1") != a.messages[0] {
		t.Fatal("message index was not rebuilt")
	}
}

func TestTranscriptPagingStaysOnTheCurrentSession(t *testing.T) {
	a := testApp()
	a.currentSession = "s2"
	a.applyTranscriptPage("s1", &transcriptPageResult{
		SessionID:  "s1",
		Updates:    []sessionUpdate{transcriptTextUpdate("agent_message_chunk", "x", "other")},
		NextCursor: "c",
	}, false)
	if len(a.messages) != 0 || a.transcriptNextCursor != "" {
		t.Fatalf("stale page landed: %+v cursor=%q", a.messages, a.transcriptNextCursor)
	}
}

func TestResetTranscriptInvalidatesOlderLoad(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.transcriptNextCursor = "cursor"
	a.transcriptLoading = true
	seq := a.transcriptSeq
	a.resetTranscript()
	if a.transcriptNextCursor != "" || a.transcriptLoading {
		t.Fatalf("transcript paging state leaked: cursor=%q loading=%v", a.transcriptNextCursor, a.transcriptLoading)
	}
	if a.transcriptSeq <= seq {
		t.Fatalf("reset must invalidate in-flight paging: %d -> %d", seq, a.transcriptSeq)
	}
}

// Live streaming delivers deltas: every chunk appends, even when the next
// delta happens to start with everything received so far. A prefix heuristic
// used to swallow such chunks and corrupt code fences and repeated tokens.
func TestLiveStreamChunksAlwaysAppend(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	// Chunk text goes through a real encoder: these chunks contain newlines
	// and quotes that the concatenating helper above cannot carry.
	stream := func(id string, chunks ...string) {
		for _, chunk := range chunks {
			content, _ := json.Marshal(map[string]any{"type": "text", "text": chunk})
			a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: sessionUpdate{
				SessionUpdate: "agent_message_chunk", MessageID: id, Content: content,
			}})
		}
	}
	stream("fence", "`", "`", "`", "go\nfmt.Println(1)\n", "```")
	if got := a.messageByID("agent:fence").Text; got != "```go\nfmt.Println(1)\n```" {
		t.Fatalf("streamed code fence = %q", got)
	}
	// A horizontal rule streamed as three dashes, and a repeated short token.
	stream("rule", "-", "-", "-")
	if got := a.messageByID("agent:rule").Text; got != "---" {
		t.Fatalf("streamed horizontal rule = %q", got)
	}
	stream("repeat", "好", "好的")
	if got := a.messageByID("agent:repeat").Text; got != "好好的" {
		t.Fatalf("streamed repeated token = %q", got)
	}
}

// Switching back to a task replays its history onto the cached transcript.
// Live messages carry stream ids the page never reuses, so replaying used to
// append every live turn a second time.
func TestInitialPageMergeDoesNotDuplicateLiveTurn(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	first := &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("user_message_chunk", "acp_replay_user_1", "hi"),
		transcriptTextUpdate("agent_message_chunk", "acp_replay_message_1", "hello"),
	}}
	a.applyTranscriptPage("s1", first, false)

	// A live turn streams in under the Runtime's stream ids.
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("user_message_chunk", "acp_s1_p2_user", "again")})
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("agent_message_chunk", "acp_s1_p2_message_0", "wor")})
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("agent_message_chunk", "acp_s1_p2_message_0", "ld")})
	a.markRunDone("end_turn")

	// Switch away and back: the cached transcript is restored, then loaded.
	a.saveActiveSession()
	a.selectSessionState("s1")
	reloaded := &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("user_message_chunk", "acp_replay_user_1", "hi"),
		transcriptTextUpdate("agent_message_chunk", "acp_replay_message_1", "hello"),
		transcriptTextUpdate("user_message_chunk", "acp_replay_user_2", "again"),
		transcriptTextUpdate("agent_message_chunk", "acp_replay_message_2", "world"),
	}}
	a.applyTranscriptPage("s1", reloaded, false)

	want := []struct{ id, text string }{
		{"user:acp_replay_user_1", "hi"},
		{"agent:acp_replay_message_1", "hello"},
		{"user:acp_replay_user_2", "again"},
		{"agent:acp_replay_message_2", "world"},
	}
	if len(a.messages) != len(want) {
		names := make([]string, 0, len(a.messages))
		for _, m := range a.messages {
			names = append(names, m.ID+"="+m.Text)
		}
		t.Fatalf("merged transcript has %d messages, want %d: %v", len(a.messages), len(want), names)
	}
	for i, expected := range want {
		if a.messages[i].ID != expected.id || a.messages[i].Text != expected.text {
			t.Fatalf("message %d = %s %q, want %s %q", i, a.messages[i].ID, a.messages[i].Text, expected.id, expected.text)
		}
		if a.messageByID(expected.id) != a.messages[i] {
			t.Fatalf("message %d is not indexed under its canonical id", i)
		}
	}

	// Loading the same page again changes nothing.
	a.applyTranscriptPage("s1", reloaded, false)
	if len(a.messages) != len(want) || a.messages[3].Text != "world" {
		t.Fatalf("re-applying the page changed the transcript: %d messages", len(a.messages))
	}
}

// Two different turns with identical text are two messages; position, not
// text alone, decides what a replayed message stands for.
func TestInitialPageMergeKeepsIdenticalTurns(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("agent_message_chunk", "stream_a", "好的")})
	a.markRunDone("end_turn")
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("agent_message_chunk", "stream_b", "好的")})
	a.markRunDone("end_turn")

	a.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "replay_a", "好的"),
		transcriptTextUpdate("agent_message_chunk", "replay_b", "好的"),
	}}, false)
	if len(a.messages) != 2 {
		t.Fatalf("identical turns collapsed: %d messages", len(a.messages))
	}
	if a.messages[0].ID != "agent:replay_a" || a.messages[1].ID != "agent:replay_b" {
		t.Fatalf("canonical ids = %q, %q", a.messages[0].ID, a.messages[1].ID)
	}
}

// A message that is still streaming is never mistaken for a replay of an
// older message with the same text.
func TestInitialPageMergeLeavesStreamingMessagesAlone(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate("agent_message_chunk", "stream_new", "好的")})
	if a.messageByID("agent:stream_new").Done {
		t.Fatal("a streamed message must still be open before the run ends")
	}
	a.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "replay_old", "好的"),
	}}, false)
	if len(a.messages) != 2 || a.messages[0].ID != "agent:stream_new" || a.messages[1].ID != "agent:replay_old" {
		t.Fatalf("streaming message was adopted by an older replay: %d messages", len(a.messages))
	}
}

// A task is reloaded from its cached transcript only when the Runtime pages
// history. Without paging the whole transcript is replayed as notifications
// under ids derived from the text, which is only idempotent on an empty
// transcript.
func TestSelectSessionRestoresCacheOnlyWithTranscriptPaging(t *testing.T) {
	s := listedSession{SessionID: "s1", Cwd: "/work", Title: "task"}

	a := testApp()
	a.currentSession = "s1"
	a.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "m1", "cached"),
	}}, false)
	a.saveActiveSession()
	a.currentSession = ""
	a.setFeatures(map[string]bool{"sessionHistoryPaging": true})
	a.selectSession(s)
	if len(a.messages) != 1 || a.messages[0].Text != "cached" {
		t.Fatalf("paged runtime must restore the cached transcript: %d messages", len(a.messages))
	}

	b := testApp()
	b.currentSession = "s1"
	b.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "m1", "cached"),
	}}, false)
	b.saveActiveSession()
	b.currentSession = ""
	b.setFeatures(map[string]bool{})
	b.selectSession(s)
	if len(b.messages) != 0 {
		t.Fatalf("unpaged runtime must start from a clean transcript: %d messages", len(b.messages))
	}
	if _, cached := b.sessionStates["s1"]; cached {
		t.Fatal("the stale cache must be dropped so a later switch cannot restore it")
	}
}

// Re-selecting a task reloads its newest page. That page overlaps the cached
// transcript, so it must not rewind the older cursor back to the newest page's
// boundary: doing so made every already-loaded older page cost a full scroll
// gesture that fetched nothing new.
func TestReloadDoesNotRewindOlderCursor(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	newest := &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "m2", "newer"),
	}, NextCursor: "older-1"}
	a.applyTranscriptPage("s1", newest, false)
	if a.transcriptNextCursor != "older-1" {
		t.Fatalf("initial cursor = %q", a.transcriptNextCursor)
	}

	a.applyTranscriptPage("s1", &transcriptPageResult{SessionID: "s1", Updates: []sessionUpdate{
		transcriptTextUpdate("agent_message_chunk", "m1", "older"),
	}}, true)
	if a.transcriptNextCursor != "" {
		t.Fatalf("prepending the last page must clear the cursor: %q", a.transcriptNextCursor)
	}

	a.applyTranscriptPage("s1", newest, false)
	if a.transcriptNextCursor != "" {
		t.Fatalf("an overlapping reload rewound the older cursor to %q", a.transcriptNextCursor)
	}
	if len(a.messages) != 2 || a.messages[0].ID != "agent:m1" || a.messages[1].ID != "agent:m2" {
		t.Fatalf("overlapping reload changed the transcript: %+v", a.messages)
	}
}

package openaiapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/provider"
)

func TestRunWebSocketReplayPaginatesAllMessages(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	const sessionID = "ws-replay-many"
	sess, err := srv.getOrCreateSession(sessionID, srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	const total = 510 // beyond the historical single-page limit of 200
	msgs := make([]provider.Message, 0, total)
	for i := 0; i < total; i++ {
		msgs = append(msgs, provider.NewUserMessage("message"))
	}
	if _, err := sess.Manager.AppendMessages(msgs); err != nil {
		t.Fatalf("append messages: %v", err)
	}
	count := 0
	cursor := sessionStreamCursor{}
	if err := srv.writeRunWebSocketReplay(func(any) error {
		count++
		return nil
	}, sessionID, &cursor); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if count != total {
		t.Fatalf("replayed events = %d, want %d", count, total)
	}
	if cursor.EntrySeq == 0 {
		t.Fatal("replay did not advance the entry cursor")
	}
	w := httptest.NewRecorder()
	srv.StreamSession(w, httptest.NewRequest(http.MethodGet, "/stream?after_entry_seq=0", nil), sessionID)
	if got := strings.Count(w.Body.String(), "event: transcript\n"); got != total {
		t.Fatalf("SSE replayed %d messages, want %d", got, total)
	}
}

func TestTranscriptReplayResumesPartialAssistantEntry(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	const id = "split-transcript"
	sess, err := srv.getOrCreateSession(id, srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	message := provider.NewAssistantMessage([]provider.ContentBlock{
		{Type: "thinking", Thinking: "look up the file", Signature: "replay-only"},
		{Type: "redacted_thinking", Data: "opaque-block"},
		{Type: "toolCall", ToolCall: &provider.ToolCallBlock{ID: "c1", Name: "read"}},
	})
	if _, err := sess.Manager.AppendMessage(message); err != nil {
		t.Fatal(err)
	}
	disconnected := errors.New("disconnected")
	var cursor sessionStreamCursor
	var first TranscriptStreamEvent
	err = srv.writeRunWebSocketReplay(func(frame any) error {
		event := frame.(runWebSocketEvent).Data.(TranscriptStreamEvent)
		if first.Message != nil {
			return disconnected
		}
		first = event
		return nil
	}, id, &cursor)
	if !errors.Is(err, disconnected) || cursor.EntrySeq != 0 || !first.MoreForSeq || first.Message.Seq == 0 {
		t.Fatalf("partial replay advanced: cursor=%+v first=%+v err=%v", cursor, first, err)
	}
	w := httptest.NewRecorder()
	if err := srv.replaySessionStream(w, w, id, &cursor, true); err != nil {
		t.Fatal(err)
	}
	body := w.Body.String()
	if cursor.EntrySeq != first.Message.Seq || strings.Count(body, "event: transcript\n") != 2 || strings.Count(body, `"moreForSeq":true`) != 1 || !strings.Contains(body, `"toolCallId":"c1"`) {
		t.Fatalf("incomplete SSE replay: %s", body)
	}
	if !strings.Contains(body, "look up the file") || strings.Contains(body, "replay-only") || strings.Contains(body, "opaque-block") {
		t.Fatalf("unexpected reasoning projection: %s", body)
	}
}

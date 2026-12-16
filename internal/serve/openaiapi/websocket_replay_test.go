package openaiapi

import (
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
}

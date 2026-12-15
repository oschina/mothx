package openaiapi

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"golang.org/x/net/websocket"
)

func TestRunWebSocketLiveOnlySkipsReplay(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	srv.cfg.DefaultMode = "yolo"
	p := newScriptedToolProvider()
	srv.provider = p
	srv.model = p.models[0]
	srv.eventBroker = NewEventBroker()

	const sessionID = "ws-live-only"
	sess, err := srv.getOrCreateSession(sessionID, srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatalf("getOrCreateSession: %v", err)
	}
	if _, err := sess.Manager.AppendMessage(provider.NewUserMessage("replayed history")); err != nil {
		t.Fatalf("append message: %v", err)
	}
	persisted, err := session.ListSessionMessagesAfter(srv.settings.GetSessionDir(), sessionID, 0, 200)
	if err != nil {
		t.Fatalf("ListSessionMessagesAfter: %v", err)
	}
	if len(persisted) == 0 {
		t.Fatal("expected durable transcript before live-only subscription")
	}

	wsSrv := httptest.NewServer(srv.RunWebSocketHandler())
	defer wsSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http")
	ws, err := websocket.Dial(wsURL, "", "http://localhost/")
	if err != nil {
		t.Fatalf("websocket dial: %v", err)
	}
	defer ws.Close()
	if err := ws.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	subscribe := map[string]any{
		"type": "subscribe",
		"subscriptions": []map[string]any{{
			"sessionId": sessionID,
			"cursor":    map[string]any{"entrySeq": 0, "runSeq": 0, "capabilitySeq": 0},
			"liveOnly":  true,
		}},
	}
	if err := websocket.JSON.Send(ws, subscribe); err != nil {
		t.Fatalf("send subscribe: %v", err)
	}

	sawSubscribed := false
	for i := 0; i < 8 && !sawSubscribed; i++ {
		var ev runWebSocketEvent
		if err := websocket.JSON.Receive(ws, &ev); err != nil {
			t.Fatalf("receive subscribe response: %v", err)
		}
		if ev.Type == "session_event" && ev.Event == "transcript" {
			t.Fatalf("live-only subscription replayed transcript: %#v", ev)
		}
		if ev.Type == "subscribed" && ev.SessionID == sessionID {
			sawSubscribed = true
		}
	}
	if !sawSubscribed {
		t.Fatal("did not receive subscribed frame")
	}

	srv.getEventBroker().PublishTranscriptEvent(sessionID, "run-live", messageTranscriptEvent(SessionMessageEntry{
		Role:    "assistant",
		Content: "live only",
	}))
	for {
		var ev runWebSocketEvent
		if err := websocket.JSON.Receive(ws, &ev); err != nil {
			t.Fatalf("receive live event: %v", err)
		}
		if ev.Type == "session_event" && ev.Event == "transcript" {
			if !strings.Contains(fmt.Sprint(ev.Data), "live only") {
				t.Fatalf("unexpected live transcript: %#v", ev)
			}
			return
		}
	}
}

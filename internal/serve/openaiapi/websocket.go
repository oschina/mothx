package openaiapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/session"
	"golang.org/x/net/websocket"
)

type runWebSocketMessage struct {
	Type          string                     `json:"type"`
	ClientID      string                     `json:"clientId,omitempty"`
	Subscriptions []runWebSocketSubscription `json:"subscriptions,omitempty"`
	SessionIDs    []string                   `json:"sessionIds,omitempty"`
	// Replay fields
	SessionID string              `json:"sessionId,omitempty"`
	Cursor    sessionStreamCursor `json:"cursor,omitempty"`
}

type runWebSocketSubscription struct {
	SessionID string              `json:"sessionId"`
	Cursor    sessionStreamCursor `json:"cursor"`
	// LiveOnly skips durable replay and only forwards events published from
	// this subscription onward. Hidden WebUI sessions use it to avoid replaying
	// full transcripts for every session in the list; the runtime snapshot is
	// still sent so execution and pending-decision state stays current.
	LiveOnly bool `json:"liveOnly,omitempty"`
}

type runWebSocketEvent struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionId,omitempty"`
	RunID     string `json:"runId,omitempty"`
	Stream    string `json:"stream,omitempty"`
	Event     string `json:"event,omitempty"`
	Seq       int64  `json:"seq,omitempty"`
	Data      any    `json:"data,omitempty"`
}

func (s *Server) RunWebSocketHandler() websocket.Handler {
	return websocket.Handler(func(ws *websocket.Conn) {
		s.runWebSocketLoop(ws)
	})
}

// HandleRunWebSocket serves the durable session/run event protocol used by WebUI.
// Disconnecting this socket only removes subscriptions; it never cancels a run.
func (s *Server) HandleRunWebSocket(w http.ResponseWriter, r *http.Request) {
	s.RunWebSocketHandler().ServeHTTP(w, r)
}

func (s *Server) runWebSocketLoop(ws *websocket.Conn) {
	if s == nil || ws == nil {
		return
	}
	// WebSocket streams are long-lived; clear the inherited HTTP deadlines.
	_ = ws.SetDeadline(time.Time{})
	socketDone := make(chan struct{})
	defer close(socketDone)
	var writeMu sync.Mutex
	write := func(value any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return websocket.JSON.Send(ws, value)
	}
	type subscription struct {
		sessionID string
		cancel    func()
		stop      func()
	}
	subs := make(map[string]subscription)
	defer func() {
		for _, sub := range subs {
			sub.cancel()
			sub.stop()
		}
	}()

	for {
		var msg runWebSocketMessage
		if err := websocket.JSON.Receive(ws, &msg); err != nil {
			return
		}
		switch msg.Type {
		case "hello":
			if err := write(map[string]any{"type": "ready", "protocol": 1, "clientId": msg.ClientID}); err != nil {
				return
			}
		case "subscribe":
			for _, item := range msg.Subscriptions {
				if item.SessionID == "" {
					continue
				}
				// Validate session access before subscribing. Sessions created
				// client-side (e.g. the Web UI) do not exist yet — subscribe
				// without replay so events flow once the session is created.
				_, found, err := s.findSessionWorkDir(item.SessionID)
				if err != nil {
					_ = write(runWebSocketEvent{Type: "error", SessionID: item.SessionID, Data: "session not found or access denied"})
					continue
				}
				if old, ok := subs[item.SessionID]; ok {
					old.cancel()
					old.stop()
				}
				// Subscribe and capture the replay boundary atomically. Events with
				// broker sequence <= boundary are covered by durable replay; later
				// events remain in the live stream even while replay is writing.
				events, resync, replayBoundary, cancel := s.getEventBroker().SubscribeWithResyncAndSeq(item.SessionID)
				done := make(chan struct{})
				var stopOnce sync.Once
				stop := func() { stopOnce.Do(func() { close(done) }) }
				subs[item.SessionID] = subscription{sessionID: item.SessionID, cancel: cancel, stop: stop}
				// A broker overflow means this connection missed live state. Close the
				// socket so the client reconnects and replays durable SQLite cursors.
				// Ordinary unsubscribe closes the subscription's own done channel; it
				// must not close resync, which is reserved for overflow detection.
				go watchRunWebSocketResync(resync, done, socketDone, func() { _ = ws.Close() })
				cursor := item.Cursor
				if found {
					if item.LiveOnly {
						// No replay means no already-covered prefix: forward every event
						// published after the subscription, including ones that raced
						// with the boundary capture above.
						replayBoundary = 0
					} else if err := s.writeRunWebSocketReplay(write, item.SessionID, &cursor); err != nil {
						cancel()
						stop()
						delete(subs, item.SessionID)
						_ = write(runWebSocketEvent{Type: "error", SessionID: item.SessionID, Data: websocketReplayError(err)})
						continue
					}
					// Approval and question requests are held in the live session
					// runtime, while replay only contains durable transcript and run
					// events. Send a snapshot so a request emitted before this
					// subscription (especially a newly-created WebUI session) cannot
					// leave the client waiting forever with no prompt.
					s.writeRunWebSocketRuntimeSnapshot(write, item.SessionID)
				}
				go s.forwardRunWebSocketEvents(write, item.SessionID, events, &cursor, replayBoundary)
				_ = write(runWebSocketEvent{Type: "subscribed", SessionID: item.SessionID})
			}
		case "unsubscribe":
			for _, id := range msg.SessionIDs {
				if sub, ok := subs[id]; ok {
					sub.cancel()
					sub.stop()
					delete(subs, id)
				}
			}
		case "replay":
			if msg.SessionID != "" {
				cursor := msg.Cursor
				if err := s.writeRunWebSocketReplay(write, msg.SessionID, &cursor); err != nil {
					_ = write(runWebSocketEvent{Type: "error", SessionID: msg.SessionID, Data: websocketReplayError(err)})
					continue
				}
				s.writeRunWebSocketRuntimeSnapshot(write, msg.SessionID)
			}
		default:
			_ = write(map[string]any{"type": "error", "error": "unknown websocket message type"})
		}
	}
}

// watchRunWebSocketResync ties one broker subscription to its own lifecycle.
// resync remains reserved for broker overflow; subscriptionDone retires only
// this watcher so repeated subscribe/unsubscribe cycles cannot accumulate
// goroutines for the lifetime of the socket.
func watchRunWebSocketResync(resync, subscriptionDone, socketDone <-chan struct{}, closeSocket func()) {
	select {
	case <-resync:
		closeSocket()
	case <-subscriptionDone:
	case <-socketDone:
	}
}

// writeRunWebSocketRuntimeSnapshot projects the current in-memory runtime
// after durable replay. Decision requests are intentionally runtime-owned and
// therefore are not reconstructed by the transcript/run event cursor alone.
// Snapshot failures are best-effort: the live broker remains authoritative.
func (s *Server) writeRunWebSocketRuntimeSnapshot(write func(any) error, sessionID string) {
	if s == nil || write == nil || sessionID == "" {
		return
	}
	snapshot, err := s.GetSessionRuntime(sessionID)
	if err != nil || snapshot == nil {
		return
	}
	runID := ""
	if snapshot.ActiveRun != nil {
		runID = snapshot.ActiveRun.RunID
	}
	_ = write(runWebSocketEvent{
		Type: "session_event", SessionID: sessionID, RunID: runID,
		Stream: "runtime", Event: "runtime_event", Data: snapshot,
	})
}

func websocketReplayError(err error) agentruntime.ErrorInfo {
	info := agentruntime.ClassifyError(err, agentruntime.ErrorClassificationOptions{
		Phase: agentruntime.PhasePersistence, Type: "server_error", MessageKey: "run.error.persistence",
	})
	info.RetryMode = agentruntime.RetryReconcile
	info.Retryable = true
	return info
}

func (s *Server) writeRunWebSocketReplay(write func(any) error, sessionID string, cursor *sessionStreamCursor) error {
	if _, found, err := s.findSessionWorkDir(sessionID); err != nil {
		return err
	} else if !found {
		return ErrSessionNotFound
	}
	sessionDir := s.settings.GetSessionDir()
	const pageSize = 500
	for {
		messages, err := session.ListSessionMessagesAfter(sessionDir, sessionID, cursor.EntrySeq, pageSize)
		if err != nil {
			return err
		}
		if len(messages) == 0 {
			break
		}
		advanced := false
		for _, item := range messages {
			for _, entry := range providerMessageToSessionEntries(item.Message, item.Seq, item.EntryID) {
				if err := write(runWebSocketEvent{Type: "session_event", SessionID: sessionID, Stream: "transcript", Event: "transcript", Seq: item.Seq, Data: messageTranscriptEvent(entry)}); err != nil {
					return err
				}
			}
			if item.Seq > cursor.EntrySeq {
				cursor.EntrySeq = item.Seq
				advanced = true
			}
		}
		if len(messages) < pageSize || !advanced {
			break
		}
	}
	for {
		runEvents, err := session.ListSessionRunEventsAfter(sessionDir, sessionID, cursor.RunSeq, pageSize)
		if err != nil {
			return err
		}
		if len(runEvents) == 0 {
			break
		}
		advanced := false
		for _, item := range runEvents {
			if err := write(runWebSocketEvent{Type: "session_event", SessionID: sessionID, RunID: item.Event.RunID, Stream: "run", Event: item.Event.EventType, Seq: item.Seq, Data: sessionRunEventToEntry(item.Event, item.Seq)}); err != nil {
				return err
			}
			if item.Seq > cursor.RunSeq {
				cursor.RunSeq = item.Seq
				advanced = true
			}
		}
		if len(runEvents) < pageSize || !advanced {
			break
		}
	}
	for {
		capEvents, err := session.ListSessionCapabilityEventsAfter(sessionDir, sessionID, cursor.CapabilitySeq, pageSize)
		if err != nil {
			return err
		}
		if len(capEvents) == 0 {
			break
		}
		advanced := false
		for _, item := range capEvents {
			if err := write(runWebSocketEvent{Type: "session_event", SessionID: sessionID, RunID: item.Event.RunID, Stream: "capability", Event: item.Event.EventType, Seq: item.Seq, Data: sessionCapabilityEventToEntry(item.Event, item.Seq)}); err != nil {
				return err
			}
			if item.Seq > cursor.CapabilitySeq {
				cursor.CapabilitySeq = item.Seq
				advanced = true
			}
		}
		if len(capEvents) < pageSize || !advanced {
			break
		}
	}
	return nil
}

func (s *Server) forwardRunWebSocketEvents(write func(any) error, sessionID string, events <-chan BrokerEvent, cursor *sessionStreamCursor, replayBoundary int64) {
	for ev := range events {
		// Skip events that were already covered by the SQLite replay.
		// replayBoundary is the EventBroker seq captured before subscribing.
		// Events with seq <= replayBoundary were persisted before the subscription
		// and should have been sent during the replay phase.
		if replayBoundary > 0 && ev.Seq <= replayBoundary {
			continue
		}
		if err := write(runWebSocketEvent{
			Type:      "session_event",
			SessionID: ev.SessionID,
			RunID:     ev.RunID,
			Stream:    ev.Stream,
			Event:     ev.Event,
			Seq:       ev.Seq,
			Data:      ev.Data,
		}); err != nil {
			return
		}
	}
}

package openaiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
)

// recordingProvider captures the messages sent to the provider on each Chat call.
type recordingProvider struct {
	*provider.MockProvider
	mu       sync.Mutex
	requests [][]provider.Message
}

func (p *recordingProvider) Chat(ctx context.Context, params provider.ChatParams) <-chan provider.StreamEvent {
	p.mu.Lock()
	p.requests = append(p.requests, append([]provider.Message(nil), params.Messages...))
	p.mu.Unlock()
	return p.MockProvider.Chat(ctx, params)
}

func (p *recordingProvider) snapshot() [][]provider.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([][]provider.Message, len(p.requests))
	copy(out, p.requests)
	return out
}

func TestServeSessionRetainsHistoryAcrossTurns(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()

	rec := &recordingProvider{MockProvider: provider.NewMockProvider("test", []*provider.Model{{ID: "m1", Name: "Model 1"}}, []provider.StreamEvent{
		{Type: provider.StreamStart},
		{Type: provider.StreamTextDelta, TextDelta: "ok"},
		{Type: provider.StreamDone, StopReason: "stop"},
	})}
	srv.provider = rec
	srv.model = &provider.Model{ID: "m1", Name: "Model 1"}

	doTurn := func(text string) {
		body, _ := json.Marshal(map[string]any{
			"model":  "m1",
			"stream": false,
			"messages": []map[string]any{
				{"role": "user", "content": text},
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.handleChatCompletions(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("turn %q status = %d body=%s", text, w.Code, w.Body.String())
		}
	}

	doTurn("My favorite fruit is mango")
	doTurn("What fruit did I just mention?")

	reqs := rec.snapshot()
	if len(reqs) < 2 {
		t.Fatalf("expected >=2 provider requests, got %d", len(reqs))
	}
	last := reqs[len(reqs)-1]
	found := false
	for _, m := range last {
		if strings.Contains(m.Content, "My favorite fruit is mango") {
			found = true
		}
		for _, c := range m.Contents {
			if c.Type == "text" && strings.Contains(c.Text, "My favorite fruit is mango") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("SECOND serve turn did not carry first turn's history — context lost within one serve session.\nmessages: %#v", last)
	}
}

// TestServeRunSubmitRetainsHistoryAcrossTurns drives the real WebUI chat path
// (POST /api/sessions/{id}/runs, async background execution) for two durable
// turns and asserts the second turn's provider request still carries the first
// turn's conversation. Unlike TestSubmitRunReplaysSessionHistory, history here
// is produced by the real durable conversation-turn persistence, not seeded via
// AppendMessage.
func TestServeRunSubmitRetainsHistoryAcrossTurns(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()
	srv.cfg.DefaultMode = "yolo"
	p := newHistoryRecordingProvider()
	srv.provider = p
	srv.model = p.models[0]

	sessionID := "webui-two-turn-session"
	sess, err := srv.getOrCreateSession(sessionID, srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatalf("getOrCreateSession: %v", err)
	}

	submit := func(text string) {
		body, _ := json.Marshal(map[string]any{"message": text, "transcript": true})
		deadline := time.Now().Add(10 * time.Second)
		for {
			req := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sessionID+"/runs", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			srv.HandleSubmitRun(w, req)
			if w.Code == http.StatusAccepted {
				var accepted struct {
					RunID string `json:"runId"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &accepted); err != nil || accepted.RunID == "" {
					t.Fatalf("invalid submit response: %s", w.Body.String())
				}
				select {
				case <-sess.executionRuntime().Completion(accepted.RunID):
				case <-time.After(10 * time.Second):
					t.Fatalf("run %s did not complete", accepted.RunID)
				}
				run, err := agentruntime.GetDurableRun(t.Context(), srv.settings.GetSessionDir(), accepted.RunID)
				if err != nil || run == nil || run.Status != "completed" {
					t.Fatalf("run %s did not succeed: %+v, err=%v", accepted.RunID, run, err)
				}
				return
			}
			// The previous turn's background run may still hold the short-lived
			// session reservation (or report its active run just before the
			// terminal bookkeeping settles); retry until released, mirroring a
			// user waiting for the reply before typing again.
			bodyText := w.Body.String()
			busy := strings.Contains(bodyText, "session_reserved") || strings.Contains(bodyText, "session_run_active")
			if w.Code == http.StatusConflict && busy && time.Now().Before(deadline) {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			t.Fatalf("submit %q status = %d body=%s", text, w.Code, w.Body.String())
		}
	}

	const first = "My favorite fruit is mango"
	const second = "What fruit did I just mention?"
	submit(first)
	submit(second)
	for _, call := range p.recordedCalls() {
		messages := call.Messages
		if len(messages) == 0 || !strings.Contains(messageText(messages[len(messages)-1]), second) {
			continue
		}
		for _, msg := range messages[:len(messages)-1] {
			if msg.Role == "user" && strings.Contains(messageText(msg), first) {
				return
			}
		}
		t.Fatalf("second WebUI turn lost first turn history: %#v", messages)
	}
	t.Fatal("missing second WebUI provider request")
}

// TestDeferredWebUISessionProjectsEmptyInsteadOfNotFound verifies that a
// server-issued session id (allocated via /api/session-id but not yet persisted
// by its first run) does not 404 on the read-only projections the WebUI loads
// when opening a new chat. An arbitrary unknown id must still report
// ErrSessionNotFound so typos/deleted sessions are not masked.
func TestDeferredWebUISessionProjectsEmptyInsteadOfNotFound(t *testing.T) {
	srv := newTestServer(t)
	defer srv.pool.Stop()

	id, err := srv.AllocateSessionID()
	if err != nil {
		t.Fatalf("AllocateSessionID: %v", err)
	}

	if _, err := srv.GetSessionRuntime(id); errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("GetSessionRuntime(%q) = ErrSessionNotFound for a freshly allocated WebUI session, want empty runtime", id)
	} else if err != nil {
		t.Fatalf("GetSessionRuntime(%q): %v", id, err)
	}

	traj, err := srv.GetSessionTrajectory(id, "", 50)
	if errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("GetSessionTrajectory(%q) = ErrSessionNotFound for a freshly allocated WebUI session, want empty trajectory", id)
	} else if err != nil {
		t.Fatalf("GetSessionTrajectory(%q): %v", id, err)
	}
	if traj == nil || len(traj.Records) != 0 {
		t.Fatalf("expected empty trajectory for deferred session, got %#v", traj)
	}

	// An arbitrary unknown id is still rejected.
	if _, err := srv.GetSessionRuntime("never-allocated-unknown-id"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("GetSessionRuntime(unknown) = %v, want ErrSessionNotFound", err)
	}
	if _, err := srv.GetSessionTrajectory("never-allocated-unknown-id", "", 50); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("GetSessionTrajectory(unknown) = %v, want ErrSessionNotFound", err)
	}
}

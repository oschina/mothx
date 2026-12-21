package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/serve/openaiapi"
	"golang.org/x/net/websocket"
)

type approvalWireEvent struct {
	Type      string          `json:"type"`
	SessionID string          `json:"sessionId"`
	RunID     string          `json:"runId"`
	Stream    string          `json:"stream"`
	Event     string          `json:"event"`
	Data      json.RawMessage `json:"data"`
}

func TestServeHTTPProcessApprovalClients(test *testing.T) {
	for _, actions := range [][2]string{{"approve_once", "deny_once"}, {"approve_once", "approve_once"}, {"deny_once", "deny_once"}} {
		test.Run(strings.Join(actions[:], "-"), func(test *testing.T) {
			checkApprovalClients(test, actions)
		})
	}
}

func checkApprovalClients(test *testing.T, actions [2]string) {
	test.Helper()
	const sessionID = "approval-clients"
	var reviews, submissions, continuations atomic.Int32
	reviewStarted := make(chan struct{})
	reviewCancelled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Background bool   `json:"background"`
			Previous   string `json:"previous_response_id"`
			Tools      []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if request.Method != http.MethodPost || request.URL.Path != "/v1/responses" || json.NewDecoder(request.Body).Decode(&body) != nil {
			test.Error("unexpected upstream request")
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if !body.Background {
			if len(body.Tools) != 2 || body.Tools[0].Name != "submit_approval_review" || body.Tools[1].Name != "inspect_approval_target" || reviews.Add(1) != 1 {
				test.Error("unexpected or repeated review")
				writer.WriteHeader(http.StatusConflict)
				return
			}
			close(reviewStarted)
			select {
			case <-request.Context().Done():
				close(reviewCancelled)
			case <-time.After(15 * time.Second):
				test.Error("review still active after takeover")
			}
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		switch body.Previous {
		case "":
			submissions.Add(1)
			_, _ = writer.Write([]byte(`{"id":"resp-tool","status":"completed","output":[{"type":"function_call","id":"fc-once","call_id":"call-once","name":"bash","arguments":"{\"command\":\"printf once >> marker\"}"}]}`))
		case "resp-tool":
			continuations.Add(1)
			_, _ = writer.Write([]byte(`{"id":"resp-done","status":"completed","output":[{"type":"message","id":"msg-done","content":[{"type":"output_text","text":"finished"}]}]}`))
		default:
			test.Error("unexpected continuation")
			writer.WriteHeader(http.StatusConflict)
		}
	}))
	test.Cleanup(upstream.Close)
	settings, workspace, start := responsesProcessFixture(test, upstream.URL)
	settings.Approval.BashBlacklist = []string{"printf "}
	settings.Approval.AIAutoReview = true
	if err := config.SaveGlobalSettings(settings); err != nil {
		test.Fatal(err)
	}
	process, base := start()
	client := func() *http.Client {
		connection := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}
		test.Cleanup(connection.CloseIdleConnections)
		return connection
	}
	first, second := client(), client()
	read := func(socket *websocket.Conn, stream, event string) approvalWireEvent {
		test.Helper()
		_ = socket.SetReadDeadline(time.Now().Add(8 * time.Second))
		for {
			var frame approvalWireEvent
			if err := websocket.JSON.Receive(socket, &frame); err != nil || frame.Type == "error" || frame.SessionID != sessionID {
				test.Fatalf("reading %s/%s: type %q, session %q, %v", stream, event, frame.Type, frame.SessionID, err)
			}
			if frame.Stream == stream && frame.Event == event {
				return frame
			}
		}
	}
	connect := func() *websocket.Conn {
		test.Helper()
		socket, err := websocket.Dial("ws"+strings.TrimPrefix(base, "http")+"/ws/runs", "", base)
		if err != nil {
			test.Fatal(err)
		}
		test.Cleanup(func() { _ = socket.Close() })
		if err := websocket.JSON.Send(socket, map[string]any{"type": "subscribe", "subscriptions": []map[string]string{{"sessionId": sessionID}}}); err != nil {
			test.Fatal(err)
		}
		return socket
	}
	left, right := connect(), connect()
	for _, socket := range []*websocket.Conn{left, right} {
		if read(socket, "", "").Type != "subscribed" {
			test.Fatal("subscription not acknowledged")
		}
	}
	url := base + "/api/sessions/" + sessionID
	submitted, err := first.Post(url+"/runs", "application/json", strings.NewReader(`{"message":"Append once to marker","mode":"agent","transcript":true}`))
	if err != nil {
		test.Fatal(err)
	}
	var accepted struct{ RunID string }
	err = json.NewDecoder(submitted.Body).Decode(&accepted)
	_ = submitted.Body.Close()
	if err != nil || accepted.RunID == "" || submitted.StatusCode != http.StatusAccepted {
		test.Fatalf("submit: HTTP %d, %v", submitted.StatusCode, err)
	}
	var approvalID string
	for _, socket := range []*websocket.Conn{left, right} {
		frame := read(socket, "approval", "approval_request")
		var pending openaiapi.SessionApprovalRequest
		if err := json.Unmarshal(frame.Data, &pending); err != nil || frame.RunID != accepted.RunID || pending.RunID != accepted.RunID || pending.ToolCallID != "call-once" ||
			pending.ApprovalID == "" || (approvalID != "" && approvalID != pending.ApprovalID) || !pending.Reviewing || !slices.Contains(pending.Actions, "take_over") {
			test.Fatalf("review: run %q, envelope %q, request run %q, call %q, reviewing %v, actions %v, error %v", accepted.RunID, frame.RunID, pending.RunID, pending.ToolCallID, pending.Reviewing, pending.Actions, err)
		}
		approvalID = pending.ApprovalID
	}
	select {
	case <-reviewStarted:
	case <-time.After(5 * time.Second):
		test.Fatal("review not started")
	}
	_ = right.Close()
	type reply struct {
		openaiapi.SessionApprovalResolution
		code int
	}
	answer := func(connection *http.Client, action string) reply {
		response, err := connection.Post(url+"/approvals/"+approvalID, "application/json", strings.NewReader(`{"action":"`+action+`"}`))
		if err != nil {
			test.Error(err)
			return reply{}
		}
		defer response.Body.Close()
		var result reply
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			test.Error(err)
		}
		result.code = response.StatusCode
		return result
	}
	takeover := answer(first, "take_over")
	if takeover.code != http.StatusOK || takeover.ApprovalID != approvalID || takeover.Status != "pending" {
		test.Fatalf("takeover: %d %s", takeover.code, takeover.Status)
	}
	if takeover.SessionID != sessionID || takeover.RunID != accepted.RunID {
		test.Error("takeover lost run identity")
	}
	select {
	case <-reviewCancelled:
	case <-time.After(5 * time.Second):
		test.Fatal("takeover failed to stop review")
	}
	right = connect()
	var snapshot openaiapi.SessionRuntimeSnapshot
	snapshotFrame := read(right, "runtime", "runtime_event")
	if snapshotFrame.RunID != accepted.RunID || json.Unmarshal(snapshotFrame.Data, &snapshot) != nil || len(snapshot.PendingApprovals) != 1 {
		test.Fatal("missing pending request on reconnect")
	}
	pending := snapshot.PendingApprovals[0]
	if pending.ApprovalID != approvalID || pending.RunID != accepted.RunID || pending.Reviewing || !slices.Equal(pending.Actions, []string{"approve_once", "deny_once"}) {
		test.Fatal("reconnect changed approval identity, reviewer or scope")
	}
	if answer(second, "take_over").code != http.StatusConflict || answer(second, "remember_prefix").code != http.StatusConflict {
		test.Fatal("duplicate takeover or remembered a one-time request")
	}
	ready := make(chan struct{})
	results := make(chan reply, 2)
	go func() { <-ready; results <- answer(first, actions[0]) }()
	go func() { <-ready; results <- answer(second, actions[1]) }()
	close(ready)
	winner, other := <-results, <-results
	if winner.code != http.StatusOK {
		winner, other = other, winner
	}
	if winner.code != http.StatusOK || other.code != http.StatusConflict || winner.Status != "resolved" || winner.ApprovalID != approvalID || winner.Attempt == nil || winner.Attempt.ReasonCode != "manual_takeover" {
		test.Fatalf("expected one manual resolution: HTTP %d/%d", winner.code, other.code)
	}
	if winner.SessionID != sessionID || winner.RunID != accepted.RunID || !slices.Contains(actions[:], winner.Action) {
		test.Fatal("resolution lost run identity or changed the answer")
	}
	for _, socket := range []*websocket.Conn{left, right} {
		frame := read(socket, "approval", "approval_resolved")
		var resolution openaiapi.SessionApprovalResolution
		if json.Unmarshal(frame.Data, &resolution) != nil || resolution.ApprovalID != approvalID || resolution.Action != winner.Action || frame.RunID != accepted.RunID || resolution.RunID != frame.RunID {
			test.Error("live decision lost identity or disagreed with the committed response")
		}
		_ = socket.Close()
	}
	if answer(second, winner.Action).code != http.StatusConflict {
		test.Error("accepted a late answer")
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		run, err := agentruntime.GetDurableRun(test.Context(), settings.SessionDir, accepted.RunID)
		if err != nil || run == nil || time.Now().After(deadline) {
			test.Fatalf("original run did not finish: %v", err)
		}
		if run.Status == "completed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	reconnected := connect()
	var final openaiapi.SessionRuntimeSnapshot
	if json.Unmarshal(read(reconnected, "runtime", "runtime_event").Data, &final) != nil || len(final.PendingApprovals) != 0 {
		test.Error("reconnect revived a decision")
	}
	_ = reconnected.Close()
	if err := process.Process.Signal(os.Interrupt); err != nil {
		test.Fatal(err)
	}
	if err := process.Wait(); err != nil {
		test.Fatal(err)
	}
	records, err := agentruntime.LoadRunDecisionRecords(settings.SessionDir, sessionID, accepted.RunID)
	if err != nil || len(records) != 3 || records[0].ID != approvalID || records[1].ID != approvalID || records[2].ID != approvalID || records[0].ExpiresAt.IsZero() ||
		!records[1].ExpiresAt.Equal(records[0].ExpiresAt) || records[1].ManualTakeover == nil || records[2].Value != winner.Action || len(agentruntime.ReplayDecisions(records)) != 0 {
		test.Errorf("unexpected decision history: %d transitions, %v", len(records), err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "marker"))
	if (winner.Action == "approve_once" && (err != nil || string(data) != "once")) || (winner.Action == "deny_once" && !os.IsNotExist(err)) ||
		reviews.Load() != 1 || submissions.Load() != 1 || continuations.Load() != 1 {
		test.Errorf("unexpected execution: %s, marker %q, reviews %d, submissions %d, continuations %d", winner.Action, data, reviews.Load(), submissions.Load(), continuations.Load())
	}
}

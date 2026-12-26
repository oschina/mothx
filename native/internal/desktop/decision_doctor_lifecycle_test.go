package desktop

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/native/internal/feature/hosttest"
)

func TestExternalPathPermissionProjection(t *testing.T) {
	app := testApp()
	queue := installDispatchQueue(app)
	app.currentSession = "s1"
	app.handleReverse(app.client(), incoming{
		ID: json.RawMessage(`7`), Method: "session/request_permission",
		Params: json.RawMessage(`{"sessionId":"s1","toolCall":{"title":"Write once in /other","rawInput":{"workDir":"/other","command":"go test ./..."}},"options":[{"optionId":"allow-once","kind":"allow_once"}]}`),
	})
	queue.drain()
	for _, message := range app.messages {
		if card := message.Decision; card != nil && card.Title == "Write once in /other" && card.Prompt == "go test ./..." && len(card.Options) == 1 && card.Options[0].Kind == "allow_once" {
			return
		}
	}
	t.Fatal("missing one-time permission with directory and command")
}

// A finished run has no live decision left: the Runtime terminalized them with
// the run. Their cards must close, or a late click reports a choice that
// nothing will act on.
func TestRunEndClosesPendingDecisions(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	pending := &decision{
		ID:      json.RawMessage(`7`),
		Kind:    "permission",
		Title:   "rm -rf build",
		Options: []decisionOption{{ID: "allow_once", Label: "允许一次", Kind: "allow_once"}},
	}
	answered := &decision{ID: json.RawMessage(`8`), Kind: "permission", Resolved: true, ResolvedValue: "已选择：允许一次"}
	a.appendMessage(&chatMessage{ID: "decision:7", Kind: messageDecision, Decision: pending})
	a.appendMessage(&chatMessage{ID: "decision:8", Kind: messageDecision, Decision: answered})

	a.markRunDone("cancelled")

	if !pending.Resolved || pending.ResolvedValue != T("已取消") {
		t.Fatalf("a pending decision outlived its run: resolved=%v value=%q", pending.Resolved, pending.ResolvedValue)
	}
	if answered.ResolvedValue != "已选择：允许一次" {
		t.Fatalf("an answered decision was rewritten to %q", answered.ResolvedValue)
	}
}

// Reconnecting while a diagnosis is running must not leave the button busy
// until the app restarts, and the old run must not publish into the panel of
// the new connection.
func TestReconnectDuringDoctorRunKeepsTheButtonUsable(t *testing.T) {
	a, queue := connectTestApp(t)
	got, release := hosttest.SignalFiles(t)
	t.Setenv(hosttest.EnvHold, "mothx/doctor")
	setLaunchBinaryOverride(acpChildShim(t, "hold"))
	go a.connect()
	if !queue.runUntil(t, 20*time.Second, func() bool {
		return a.conn == connReady && connectAttemptsIdle(a) && a.client() != nil
	}) {
		t.Fatalf("the runtime never connected: conn=%d err=%q", a.conn, a.connErr)
	}
	a.setFeatures(map[string]bool{"doctor": true})

	a.runDoctor()
	if !a.runtime.DoctorLoading {
		t.Fatal("the diagnosis must be in flight")
	}
	hosttest.WaitForFile(t, got)

	// The person reconnects while the diagnosis is still running.
	a.invalidateDoctorPanel()
	if a.runtime.DoctorLoading {
		t.Fatal("reconnecting must release the busy flag")
	}

	// The old run is answered only now; it belongs to the previous connection.
	hosttest.Release(t, release)
	hosttest.WaitForFile(t, got+".done")
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		queue.drain()
		time.Sleep(10 * time.Millisecond)
	}
	if a.runtime.DoctorLoading {
		t.Fatal("a stale diagnosis left the button busy")
	}
	if a.runtime.Doctor != nil || a.runtime.DoctorStatus != "" {
		t.Fatalf("a stale diagnosis published into the new panel: %+v", a.runtime)
	}

	// The button works again.
	if err := os.Remove(got + ".done"); err != nil {
		t.Fatal(err)
	}
	a.runDoctor()
	if !a.runtime.DoctorLoading {
		t.Fatal("a new diagnosis must be able to start")
	}
	hosttest.WaitForFile(t, got+".done")
	if !queue.runUntil(t, 20*time.Second, func() bool { return !a.runtime.DoctorLoading }) {
		t.Fatal("the new diagnosis never finished")
	}
	if a.runtime.Doctor == nil {
		t.Fatal("the new diagnosis must publish its result")
	}
}

func TestApprovalReviewTerminalStatusSurvivesCancelRequest(t *testing.T) {
	for _, tc := range []struct{ status, label string }{
		{"allow", "AI 已允许本次操作"},
		{"deny", "AI 已拒绝本次操作"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			a := testApp()
			queue := installDispatchQueue(a)
			client := newACPClient(nil, nil, nil)
			a.setClient(client)
			a.currentSession = "s1"
			d := &decision{ID: json.RawMessage(`"req-1"`), Kind: "permission", Session: "s1", Title: "bash", ReviewStatus: "reviewing"}
			a.appendMessage(&chatMessage{ID: "decision:req-1", Kind: messageDecision, Decision: d})

			a.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "approval_review", RequestID: "req-1", Status: tc.status})
			if !d.Resolved || d.ResolvedValue != T(tc.label) || d.ReviewStatus != tc.status {
				t.Fatalf("review %s did not terminalize the card: %+v", tc.status, d)
			}

			a.handleIncoming(client, incoming{
				Method: "$/cancel_request",
				Params: json.RawMessage(`{"requestId":"req-1"}`),
			})
			queue.drain()
			if !d.Resolved || d.ResolvedValue != T(tc.label) {
				t.Fatalf("cancel_request rewrote a terminal review: %+v", d)
			}
		})
	}
}

func TestApprovalCancelRequestStillClosesPendingCard(t *testing.T) {
	a := testApp()
	queue := installDispatchQueue(a)
	client := newACPClient(nil, nil, nil)
	a.setClient(client)
	a.currentSession = "s1"
	d := &decision{ID: json.RawMessage(`"req-2"`), Kind: "permission", Session: "s1", Title: "bash", ReviewStatus: "manual"}
	a.appendMessage(&chatMessage{ID: "decision:req-2", Kind: messageDecision, Decision: d})

	a.handleIncoming(client, incoming{
		Method: "$/cancel_request",
		Params: json.RawMessage(`{"requestId":"req-2"}`),
	})
	queue.drain()
	if !d.Resolved || d.ResolvedValue != T("已取消") {
		t.Fatalf("cancel_request no longer closes a pending card: %+v", d)
	}
}

func TestApprovalTakeoverRequestUsesOriginalIDs(t *testing.T) {
	request := approvalTakeoverRequest("s1", "req-1")
	if len(request) != 2 || request["sessionId"] != "s1" || request["requestId"] != "req-1" {
		t.Fatalf("takeover request = %#v", request)
	}
}

func TestApprovalTakeoverKeepsCardPendingWithoutBlocking(t *testing.T) {
	a, queue := connectTestApp(t)
	got, release := hosttest.SignalFiles(t)
	t.Setenv(hosttest.EnvHold, "mothx/approval/takeover")
	setLaunchBinaryOverride(acpChildShim(t, "hold"))
	go a.connect()
	if !queue.runUntil(t, 20*time.Second, func() bool {
		return a.conn == connReady && a.client() != nil && connectAttemptsIdle(a)
	}) {
		t.Fatalf("the runtime never connected: conn=%d err=%q", a.conn, a.connErr)
	}
	client := a.client()
	a.setFeatures(map[string]bool{"approvalTakeover": true})
	a.currentSession = "s1"
	d := &decision{
		ID:           json.RawMessage(`"req-1"`),
		Kind:         "permission",
		Session:      "s1",
		Title:        "bash",
		ReviewStatus: "reviewing",
		client:       client,
		Options:      []decisionOption{{ID: "allow_once", Label: "允许一次", Kind: "allow_once"}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-1", Kind: messageDecision, Decision: d})

	a.takeoverApproval(d)
	if !d.takingOver || d.Resolved {
		t.Fatalf("takeover must return immediately and keep the card pending: %+v", d)
	}
	hosttest.WaitForFile(t, got)
	if d.Resolved || d.Error != "" {
		t.Fatalf("the in-flight takeover changed the card: %+v", d)
	}

	hosttest.Release(t, release)
	if !queue.runUntil(t, 20*time.Second, func() bool { return !d.takingOver }) {
		t.Fatal("the takeover request never completed")
	}
	if d.Resolved || d.ReviewStatus != "manual" || len(a.toasts) != 0 {
		t.Fatalf("takeover resolved or failed the card: %+v toasts=%+v", d, a.toasts)
	}
}

func TestApprovalTakeoverButtonRequiresFeatureAndReviewing(t *testing.T) {
	a := testApp()
	a.dark = true
	a.themeSet = true
	client := newACPClient(nil, nil, nil)
	a.setClient(client)
	a.currentSession = "s1"
	d := &decision{
		ID:           json.RawMessage(`"req-1"`),
		Kind:         "permission",
		Session:      "s1",
		Title:        "bash",
		ReviewStatus: "reviewing",
		client:       client,
		Options:      []decisionOption{{ID: "allow_once", Label: "允许一次", Kind: "allow_once"}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-1", Kind: messageDecision, Decision: d})
	a.setFeatures(map[string]bool{"approvalTakeover": true})

	tt := newTestWindow(t, a.view, 1180, 900)
	if !textPresent(tt, T("接管审批")) {
		t.Fatalf("reviewing permission is missing the takeover button: %q", tt.Texts())
	}

	d.ReviewStatus = "manual"
	tt.Close()
	tt = newTestWindow(t, a.view, 1180, 900)
	if textPresent(tt, T("接管审批")) {
		t.Fatalf("manual review still offers takeover: %q", tt.Texts())
	}

	d.ReviewStatus = "reviewing"
	a.setFeatures(nil)
	tt.Close()
	tt = newTestWindow(t, a.view, 1180, 900)
	if textPresent(tt, T("接管审批")) {
		t.Fatalf("takeover rendered without approvalTakeover: %q", tt.Texts())
	}
}

func TestApprovalTakeoverFailsWithOriginalConnectionBinding(t *testing.T) {
	a := testApp()
	current := newACPClient(nil, nil, nil)
	a.setClient(current)
	a.currentSession = "s1"
	d := &decision{ID: json.RawMessage(`"req-1"`), Kind: "permission", Session: "s1", Title: "bash", ReviewStatus: "reviewing", client: newACPClient(nil, nil, nil)}
	a.takeoverApproval(d)
	if d.Resolved || d.takingOver {
		t.Fatalf("an unbound takeover changed the card: %+v", d)
	}
	if len(a.toasts) != 1 || !a.toasts[0].Error || !strings.Contains(a.toasts[0].Text, T("接管审批失败：")) {
		t.Fatalf("takeover failure was not surfaced: %+v", a.toasts)
	}
}

func TestApprovalTakeoverCopyIsBilingual(t *testing.T) {
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	if got := T("接管审批"); got != "Take over approval" {
		t.Fatalf("takeover label = %q", got)
	}
	if got := T("接管审批失败："); got != "Approval takeover failed: " {
		t.Fatalf("takeover failure prefix = %q", got)
	}
}

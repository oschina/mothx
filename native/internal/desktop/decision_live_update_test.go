package desktop

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

func mountTranscriptShell(t *testing.T, a *nativeApp) *ui.Tester {
	t.Helper()
	tt := newTestWindow(t, func() {
		ui.DynamicOn(func() int { return kit.RepaintSignal().Get() }, func(int) {
			p := a.applyTheme()
			rows := ui.NewSignalFunc(a.transcriptRows(), nil)
			a.visibleRows = rows
			ui.OnCleanup(func() {
				if a.visibleRows == rows {
					a.visibleRows = nil
				}
			})
			ui.List(rows, func(row transcriptRow) string { return row.Key }, func(row transcriptRow, _ ui.ListRow) {
				a.transcriptRow(p, row)
			})
		})
	}, 1180, 900)
	tt.Frame()
	return tt
}

func hasRenderedText(tt *ui.Tester, want string) bool {
	return textPresent(tt, want)
}

func TestDecisionCardRefreshesOnLocalResolveAndCancellation(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.setFeatures(map[string]bool{"approvalTakeover": true})
	d := &decision{
		ID: json.RawMessage(`"req-card"`), Kind: "permission", Session: "s1", Title: "bash",
		ReviewStatus: "reviewing", client: a.client(),
		Options: []decisionOption{{ID: "allow_once", Label: "允许一次", Kind: "allow_once"}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-card", Kind: messageDecision, Decision: d})

	tt := mountTranscriptShell(t, a)
	if !hasRenderedText(tt, T("接管审批")) {
		t.Fatalf("initial reviewing card missing takeover button: %q", tt.Texts())
	}

	// Local takeover completion must drop the takeover button without reopening the window.
	d.takingOver = true
	d.touchView()
	tt.Frame()
	if !hasRenderedText(tt, T("接管中…")) {
		t.Fatalf("takingOver card should show busy label: %q", tt.Texts())
	}
	d.takingOver = false
	d.ReviewStatus = "manual"
	d.touchView()
	tt.Frame()
	if hasRenderedText(tt, T("接管审批")) || !hasRenderedText(tt, T("AI 已转人工确认")) {
		t.Fatalf("manual review card did not refresh in place: %q", tt.Texts())
	}

	// Sending a manual answer shows the busy state and then the resolved value.
	d.sending = true
	d.touchView()
	tt.Frame()
	if !hasRenderedText(tt, T("提交中…")) || hasRenderedText(tt, T("允许一次")) {
		t.Fatalf("sending card still offers answer buttons: %q", tt.Texts())
	}
	d.sending = false
	d.Resolved = true
	d.ResolvedValue = T("已选择：允许一次")
	d.touchView()
	tt.Frame()
	if hasRenderedText(tt, T("取消此次确认")) || !hasRenderedText(tt, "已选择：允许一次") {
		t.Fatalf("resolved card kept interactive controls: %q", tt.Texts())
	}

	// A runtime cancellation on a second card must also refresh in place.
	d2 := &decision{
		ID: json.RawMessage(`"req-cancel"`), Kind: "question", Session: "s1", Title: "Question",
		Options: []decisionOption{{ID: "yes", Label: "好的", Kind: ""}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-cancel", Kind: messageDecision, Decision: d2})
	kit.Repaint()
	tt.Frame()
	if !hasRenderedText(tt, "好的") {
		t.Fatalf("question card missing option: %q", tt.Texts())
	}
	a.cancelDecisionCardByRequestID("req-cancel")
	kit.Repaint()
	tt.Frame()
	if hasRenderedText(tt, "好的") {
		t.Fatalf("cancelled question card still shows answer buttons: %q", tt.Texts())
	}
}

func TestApprovalReviewVerdictClosesMountedCard(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.setFeatures(map[string]bool{"approvalTakeover": true})
	d := &decision{
		ID: json.RawMessage(`"req-ai"`), Kind: "permission", Session: "s1", Title: "bash",
		ReviewStatus: "reviewing", client: a.client(),
		Options: []decisionOption{{ID: "allow_once", Label: "允许一次", Kind: "allow_once"}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-ai", Kind: messageDecision, Decision: d})
	tt := mountTranscriptShell(t, a)
	if !hasRenderedText(tt, T("接管审批")) {
		t.Fatalf("expected takeover button initially: %q", tt.Texts())
	}
	a.applyApprovalReview(sessionEvent{SessionID: "s1", Event: "approval_review", RequestID: "req-ai", Status: "deny"})
	tt.Frame()
	if hasRenderedText(tt, T("接管审批")) || !hasRenderedText(tt, T("AI 已拒绝本次操作")) {
		t.Fatalf("deny verdict did not update mounted card: %q", tt.Texts())
	}
}

func TestExpandedActivityRowsStayMountedAcrossStreamDeltas(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.appendMessage(&chatMessage{ID: "thought:t1", Kind: messageThought, Text: "step one", Done: false})
	a.appendMessage(&chatMessage{ID: "tool:tc1", Kind: messageTool, ToolID: "tc1", ToolTitle: "bash: ls", ToolStatus: "completed", Done: false})
	a.activityOpen = map[string]bool{"activity:thought:t1": true}

	before := a.transcriptRows()
	if len(before) != 3 || before[0].Group == nil {
		t.Fatalf("expected expanded group of 3 rows, got %d", len(before))
	}
	// Stream a new assistant message after the group, then update the group's
	// own thought text. Unchanged rows must compare equal so ui.List keeps them.
	a.applyStreamUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update:    sessionUpdate{SessionUpdate: "agent_message_chunk", MessageID: "m1", Content: json.RawMessage(`{"type":"text","text":"reply"}`)},
	})
	after := a.transcriptRows()
	for i := 0; i < 3; i++ {
		if before[i] != after[i] {
			t.Fatalf("row %d changed during unrelated assistant delta: %+v != %+v", i, before[i], after[i])
		}
	}

	// Completing the run closes the open thought so the header summary and
	// member rows transition to their terminal presentation.
	headerSigBefore := finalHeaderSignature(a)
	a.markRunDone("completed")
	final := a.transcriptRows()
	if final[0].signature == headerSigBefore {
		t.Fatalf("expected group header summary to update after run completion")
	}
	for _, row := range final[1:] {
		if row.Message != nil && !row.done {
			t.Fatalf("expected done flag on final member row: %+v", row)
		}
	}
}

func finalHeaderSignature(a *nativeApp) string {
	return a.transcriptRows()[0].signature
}

package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// The task monitor's summary ("会话信息") and digest ("对话摘要") cards pin their
// refined layout here: no squeezed or clipped card content, no deformed turn
// rows, and heights that derive from the content instead of fixed guesses.

// hoverTaskMonitorDigest moves the pointer onto the digest card and lets the
// expand spring settle.
func hoverTaskMonitorDigest(t *testing.T, tt *ui.Tester) {
	t.Helper()
	digest, ok := tt.Find(T("对话摘要"))
	if !ok {
		t.Fatalf("digest card missing: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: digest.X + digest.W/2, Y: digest.Y + 10})
	tt.Advance(800 * time.Millisecond)
	repaintAll()
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	repaintAll()
	tt.Frame()
}

// taskMonitorOnly renders the dock alone at its real width so digest texts are
// unique label matches (the transcript would otherwise shadow them).
func taskMonitorOnly(t *testing.T, a *nativeApp) *ui.Tester {
	t.Helper()
	return newTestWindow(t, func() {
		ui.Dynamic(func() {
			kit.RepaintSignal().Get()
			p := a.applyTheme()
			a.taskMonitorView(p)
		})
	}, float32(nativeTaskMonitorWidth), 760)
}

func TestDigestCardHeightMatchesContent(t *testing.T) {
	// Empty: one padded line, hover changes nothing.
	if got := digestCardHeight(nil, false); got != 64 {
		t.Fatalf("empty card height = %v, want 64", got)
	}
	if got := digestCardHeight(nil, true); got != 64 {
		t.Fatalf("empty card must ignore hover: %v", got)
	}
	turns := []conversationDigestTurn{
		{UserID: "u1", User: "a"},
		{UserID: "u2", User: "b", Assistant: "c"},
		{UserID: "u3", User: "d", Assistant: "e"},
	}
	// Collapsed shows one 27px one-liner regardless of the turn count.
	if got := digestCardHeight(turns, false); got != 68 {
		t.Fatalf("collapsed card height = %v, want 68", got)
	}
	// Expanded: 21px per user row, +16 with the AI row, 5px turn gaps.
	if got := digestCardHeight(turns, true); got != 158 {
		t.Fatalf("expanded card height = %v, want 158", got)
	}
}

func TestTaskMonitorDigestRowsAlignAndStayInsideCard(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: strings.Repeat("长", 70), Done: true},
		{ID: "a1", Kind: messageAssistant, Text: strings.Repeat("答", 120), Done: true},
		{ID: "u2", Kind: messageUser, Text: "好，收尾", Done: true},
		{ID: "a2", Kind: messageAssistant, Text: "已收尾", Done: true},
	}
	turns := a.conversationDigest(3)
	if len(turns) != 2 {
		t.Fatalf("digest turns = %+v", turns)
	}
	tt := taskMonitorOnly(t, a)
	hoverTaskMonitorDigest(t, tt)

	var buttonRight float32
	for _, n := range tt.AccessAll() {
		if n.Name == T("跳转到该轮开始") && n.Bounds.X+n.Bounds.W > buttonRight {
			buttonRight = n.Bounds.X + n.Bounds.W
		}
	}
	if buttonRight == 0 {
		t.Fatalf("digest turn buttons missing: %q", tt.Texts())
	}

	// Every turn row starts at the same text column, long or short: a
	// shrink-wrapped ButtonBase child used to center short turns. The 我 and
	// AI chips differ in width, so user and assistant rows align separately.
	var userX, assistantX float32 = -1, -1
	for _, turn := range turns {
		for _, row := range []struct {
			text  string
			col   *float32
			scope string
		}{{turn.User, &userX, "user"}, {turn.Assistant, &assistantX, "assistant"}} {
			if row.text == "" {
				continue
			}
			r, ok := tt.Find(row.text)
			if !ok {
				t.Fatalf("digest text %q missing: %q", row.text, tt.Texts())
			}
			if *row.col < 0 {
				*row.col = r.X
			} else if r.X != *row.col {
				t.Fatalf("digest %s rows misaligned: %q at x=%.1f, want x=%.1f", row.scope, row.text, r.X, *row.col)
			}
			// Long rows ellipsize inside the row padding instead of running
			// into the card border.
			if r.X+r.W > buttonRight {
				t.Fatalf("digest text %q overflows its row: right=%.1f > %.1f", row.text, r.X+r.W, buttonRight)
			}
		}
	}

	// The expanded card hugs its content: the section below keeps normal
	// spacing instead of a fixed-height dead gap.
	env, ok := tt.Find(T("环境信息"))
	if !ok {
		t.Fatalf("environment section missing: %q", tt.Texts())
	}
	last, ok := tt.Find(turns[len(turns)-1].Assistant)
	if !ok {
		t.Fatalf("last digest text missing: %q", tt.Texts())
	}
	if slack := env.Y - (last.Y + last.H); slack < 15 || slack > 40 {
		t.Fatalf("expanded digest slack below content = %.1f, want 15..40", slack)
	}
}

func TestTaskMonitorDigestCollapsedLineKeepsPadding(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "帮我看一下回调", Done: true},
		{ID: "a1", Kind: messageAssistant, Text: "已写入 notes.md", Done: true},
	}
	tt := taskMonitorOnly(t, a)
	line := a.conversationDigest(3)[0].Assistant
	r, ok := tt.Find(line)
	if !ok {
		t.Fatalf("collapsed digest line missing: %q", tt.Texts())
	}
	// The rect covers the 15px line plus its 12px bottom padding; a shorter
	// rect means the card height squeezed the line again.
	if r.H < 26 {
		t.Fatalf("collapsed digest line clipped: height %.1f, want the full 27", r.H)
	}
	env, ok := tt.Find(T("环境信息"))
	if !ok {
		t.Fatalf("environment section missing: %q", tt.Texts())
	}
	if env.Y < r.Y+r.H {
		t.Fatalf("collapsed digest card overlaps the section below: line bottom %.1f, env %.1f", r.Y+r.H, env.Y)
	}
}

func TestTaskMonitorSummaryTitleClampsAtTwoLines(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.currentTitle = strings.Repeat("会话标题需要两行才能完整显示", 4)
	tt := taskMonitorOnly(t, a)
	r, ok := tt.Find(a.currentTitle)
	if !ok {
		t.Fatalf("summary title missing: %q", tt.Texts())
	}
	if r.H < 30 || r.H > 40 {
		t.Fatalf("long title height = %.1f, want two clamped lines", r.H)
	}

	tt.Close()
	a.currentTitle = "短标题"
	tt = taskMonitorOnly(t, a)
	r, ok = tt.Find("短标题")
	if !ok {
		t.Fatalf("short title missing: %q", tt.Texts())
	}
	if r.H > 25 {
		t.Fatalf("short title height = %.1f, want one line", r.H)
	}
}

func TestTaskMonitorDigestRailStaysClearOfDock(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "第一个问题", Done: true},
		{ID: "a1", Kind: messageAssistant, Text: "回答", Done: true},
	}
	pips := a.conversationUserPips(12)
	if len(pips) != 1 {
		t.Fatalf("pips = %+v", pips)
	}
	pipRight := func(tt *ui.Tester) (float32, bool) {
		var right float32
		found := false
		for _, n := range tt.AccessAll() {
			if n.Name == pips[0].User && n.Bounds.X+n.Bounds.W > right {
				right = n.Bounds.X + n.Bounds.W
				found = true
			}
		}
		return right, found
	}

	tt := newTestWindow(t, a.view, 1180, 760)
	tt.Advance(time.Second)
	repaintAll()
	tt.Frame()
	right, ok := pipRight(tt)
	if !ok {
		t.Fatalf("digest pip missing: %q", tt.Texts())
	}
	if right > 1180-nativeTaskMonitorWidth {
		t.Fatalf("pip rail overlaps the task monitor dock: right=%.1f", right)
	}

	// With the dock closed the rail hugs the window edge again.
	a.taskMonitor = false
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)
	repaintAll()
	tt.Frame()
	right, ok = pipRight(tt)
	if !ok {
		t.Fatalf("digest pip missing after closing the dock: %q", tt.Texts())
	}
	if right < 1150 {
		t.Fatalf("pip rail no longer hugs the window edge: right=%.1f", right)
	}
}

func TestDigestPipHoverShowsQuestionPreview(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = []*chatMessage{{ID: "question", Kind: messageUser, Text: "Preview this question", Done: true}}
	tt := newTestWindow(t, func() { a.digestFloatingPanel(a.applyTheme()) }, 1180, 760)
	if err := tt.Hover("Preview this question"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(T("点击跳转到该轮")) {
		t.Fatal("hover did not show the question preview")
	}
	tt.MoveTo(ui.Point{})
	if tt.HasText(T("点击跳转到该轮")) {
		t.Fatal("preview stayed open after pointer left")
	}
}

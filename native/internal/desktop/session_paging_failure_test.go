package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/native/internal/kit"
)

// A failed sidebar page request must be terminal for the automatic fill. Its
// ensure* helper runs on every rebuilt frame, so leaving Loaded false after a
// failure would start another request each frame, and each failure repaints the
// shell into another frame: an unbounded repaint storm that freezes the window
// after switching sessions. This pins the disarm.
func TestFailedSidebarPageRequestDisarmsAutomaticFill(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"sessionListAll": true, "projects": true})
	a.sessionsLoaded = true
	a.projectsLoaded = true
	a.taskMonitor = false
	client := newACPClient(nil, nil, nil)
	client.Close() // every Call fails immediately
	a.setClient(client)
	queue := installDispatchQueue(a)

	tt := newTestWindow(t, a.view, 1180, 760)
	tt.SetSystemMenus(true)
	tt.Frame()
	if !queue.runUntil(t, 5*time.Second, func() bool {
		return a.sessionPageByKey(sessionPageUngrouped).Loaded
	}) {
		t.Fatal("sidebar page request did not finish")
	}

	page := a.sessionPageByKey(sessionPageUngrouped)
	if !page.Loaded || page.Err == "" {
		t.Fatalf("failed page = %+v, want Loaded with an Err so the fill is disarmed", page)
	}

	base := kit.RepaintSignal().Peek()
	for i := 0; i < 10; i++ {
		repaintAll()
		tt.Frame()
		queue.drain()
	}
	if got := kit.RepaintSignal().Peek() - base; got > 200 {
		t.Fatalf("failed page kept re-requesting: %d repaints for 10 frames", got)
	}
}

// The explicit retry is the way back: it clears the failure and requests the
// page again, keeping the page Loaded so the automatic fill cannot race it.
func TestRetrySessionScopePageReArmsTheBranch(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"sessionListAll": true})
	page := newSessionPage(sessionPageUngrouped, "ungrouped", "")
	page.Loaded = true
	page.Err = "读取会话分页失败：boom"
	a.setSessionPage(page)

	a.retrySessionScopePage(sessionPageUngrouped)
	if got := a.sessionPageByKey(sessionPageUngrouped); got.Err != "" {
		t.Fatalf("retry did not clear the terminal failure: %+v", got)
	}
}

// The failure row must offer that retry instead of only showing the error.
func TestFailedPageRendersRetryAction(t *testing.T) {
	a := sidebarTestApp(t)
	a.setFeatures(map[string]bool{"projects": true, "sessionMeta": true, "sessionListAll": true})
	page := newSessionPage(sessionPageUngrouped, "ungrouped", "")
	page.Loaded = true
	page.Err = "读取会话分页失败：boom"
	a.setSessionPage(page)

	tt := newTestWindow(t, a.view, 1180, 760)
	tt.SetSystemMenus(true)
	if !textPresent(tt, "重试加载会话分页") {
		t.Fatalf("failed branch has no retry action: %q", tt.Texts())
	}
	if err := tt.Click("重试加载会话分页"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	if strings.Contains(a.sessionPageByKey(sessionPageUngrouped).Err, "boom") {
		t.Fatalf("retry left the failure in place: %+v", a.sessionPageByKey(sessionPageUngrouped))
	}
}

package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSurfaceDirectionFollowsSidebarOrder(t *testing.T) {
	cases := []struct {
		from, to string
		want     int
	}{
		{"home", "skills", 1},
		{"home", "automation", 1},
		{"automation", "home", -1},
		{"library", "settings", 1},
		{"experts", "library", 1},
		{"settings", "chat", -1},
		{"history", "history", 0},
		{"chat", "unknown", 0},
	}
	for _, tc := range cases {
		if got := surfaceDirection(tc.from, tc.to); got != tc.want {
			t.Errorf("surfaceDirection(%q, %q) = %d, want %d", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestSwitchingSessionsClearsPreviousSlideDirection(t *testing.T) {
	a := testApp()
	a.page = "home"
	tt := ui.NewTester(a.view, 1180, 760)
	tt.Frame()
	a.page = ""
	a.currentSession = "first"
	repaintAll()
	tt.Frame()
	if a.surfaceDir == 0 {
		t.Fatal("expected a slide from home to chat")
	}
	a.currentSession = "second"
	repaintAll()
	tt.Frame()
	if a.surfaceDir != 0 {
		t.Fatalf("session switch retained direction %d", a.surfaceDir)
	}
}

func TestSurfaceNameMirrorsRenderedPage(t *testing.T) {
	a := testApp()
	if got := a.surfaceName(); got != "chat" {
		t.Errorf("initial surface = %q, want chat", got)
	}
	a.page = "skills"
	if got := a.surfaceName(); got != "skills" {
		t.Errorf("skills surface = %q", got)
	}
	a.historyOpen = true
	if got := a.surfaceName(); got != "history" {
		t.Errorf("history surface = %q", got)
	}
	a.historyOpen = false
	a.settingsOpen = true
	if got := a.surfaceName(); got != "settings" {
		t.Errorf("settings surface = %q", got)
	}
}

// TestSidebarCollapseSpringsTheColumnWidth pins the geometry of the shell
// spring: the first frame after a collapse is on its way instead of snapping,
// a later frame is further along, and the shell settles at the rail width.
func TestSidebarCollapseSpringsTheColumnWidth(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)
	tt.Frame()
	tt.Advance(time.Second)

	before, ok := tt.Find(T(nativeChineseSlogan))
	if !ok {
		t.Fatalf("empty-state tagline missing: %q", tt.Texts())
	}
	// The tagline is centred in the surface, which starts where the column
	// ends, so a column that narrows by d moves its left edge by d/2.
	collapsed := before.X - float32(nativeSidebarWidth-nativeSidebarRailWidth)/2

	a.sidebar = false
	repaintAll()
	tt.Frame()
	got, ok := tt.Find(T(nativeChineseSlogan))
	if !ok {
		t.Fatal("the tagline vanished as the column started collapsing")
	}
	if !tt.Animating() {
		t.Fatal("collapsing the sidebar started no width motion")
	}
	if got.X <= collapsed+0.5 || got.X >= before.X-0.5 {
		t.Fatalf("the first frame x = %.1f, want a width on the way between %.1f and %.1f", got.X, collapsed, before.X)
	}

	tt.Advance(80 * time.Millisecond)
	mid, ok := tt.Find(T(nativeChineseSlogan))
	if !ok {
		t.Fatal("the tagline vanished while the column collapsed")
	}
	if mid.X <= collapsed+0.5 || mid.X >= before.X-0.5 {
		t.Fatalf("mid-spring x = %.1f, want between %.1f and %.1f", mid.X, collapsed, before.X)
	}

	tt.Advance(time.Second)
	settled, ok := tt.Find(T(nativeChineseSlogan))
	if !ok {
		t.Fatal("the tagline vanished after the collapse settled")
	}
	if settled.X < collapsed-0.5 || settled.X > collapsed+0.5 {
		t.Fatalf("settled x = %.1f, want %.1f", settled.X, collapsed)
	}
	if tt.Animating() {
		t.Fatal("the column kept moving after it settled")
	}

	a.sidebar = true
	repaintAll()
	tt.Frame()
	// The rail stays until the column has opened past it, so expanding never
	// shows an empty strip before the full content joins the clip.
	if !tt.HasText(T("展开侧栏")) {
		t.Fatal("the rail left before the column opened")
	}
	tt.Advance(80 * time.Millisecond)
	if !tt.HasText(T("搜索会话")) {
		t.Fatal("the full sidebar did not join the opening column")
	}
	tt.Advance(time.Second)
	if back, _ := tt.Find(T(nativeChineseSlogan)); back.X < before.X-0.5 || back.X > before.X+0.5 {
		t.Fatalf("expanded x = %.1f, want %.1f", back.X, before.X)
	}
}

// TestShellCollapseAnimatesWithoutLosingTheShell checks the sidebar host
// springs between widths: a collapse asks for more frames, a frame mid-flight
// still builds the rail, and the shell settles with no animation pending.
func TestShellCollapseAnimatesWithoutLosingTheShell(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)

	if !tt.HasText(T("本地模式 · ACP")) {
		t.Fatal("the expanded sidebar did not render")
	}
	a.sidebar = false
	repaintAll()
	tt.Frame()
	if a.surfaceKey != "chat" {
		t.Fatalf("surface key = %q, want chat", a.surfaceKey)
	}
	tt.Advance(time.Second)
	if tt.HasText(T("本地模式 · ACP")) {
		t.Fatal("the expanded sidebar is still projected after collapsing")
	}

	a.sidebar = true
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText(T("本地模式 · ACP")) {
		t.Fatal("the expanded sidebar did not come back")
	}
}

// TestSurfaceTransitionFollowsNavigationOrder checks that a page entered lower
// in the sidebar slides up and one entered higher slides down, and that
// clicking within the same surface does not start a new direction.
func TestSurfaceTransitionFollowsClickedRow(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)

	a.page = "library"
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)
	// Experts sits above Library in the sidebar, even though it opens the
	// Settings surface below it: the transition follows the click.
	a.noteNavPress(nativeSurfaceOrder["experts"])
	a.settingsOpen = true
	repaintAll()
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("experts from library: dir %d, want -1", a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.settingsOpen = false
	a.page = "library"
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)
	// Settings sits below Library, so the same surface entered from its own
	// row moves the other way.
	a.noteNavPress(nativeSurfaceOrder["settings"])
	a.settingsOpen = true
	repaintAll()
	tt.Frame()
	if a.surfaceDir != 1 {
		t.Fatalf("settings from library: dir %d, want 1", a.surfaceDir)
	}
}

// Clicking a row that opens the surface already shown still records that row:
// Experts and Settings share one surface, and a later change must be measured
// from the row the person actually clicked last.
func TestSurfaceTransitionRemembersTheLastRowOnTheSameSurface(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)

	a.noteNavPress(nativeSurfaceOrder["experts"])
	a.settingsOpen = true
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)

	a.noteNavPress(nativeSurfaceOrder["settings"])
	repaintAll()
	tt.Frame()
	tt.Advance(time.Second)
	if a.surfaceRow != nativeSurfaceOrder["settings"] {
		t.Fatalf("surface row = %d, want the clicked settings row %d", a.surfaceRow, nativeSurfaceOrder["settings"])
	}

	a.settingsOpen = false
	a.page = "library"
	a.noteNavPress(nativeSurfaceOrder["library"])
	repaintAll()
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("settings row to library: dir %d, want -1", a.surfaceDir)
	}
}

func TestSurfaceTransitionFollowsNavigationOrder(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)

	a.page = "skills"
	repaintAll()
	tt.Frame()
	if a.surfaceKey != "skills" || a.surfaceDir != 1 {
		t.Fatalf("into skills: key %q dir %d, want skills and 1", a.surfaceKey, a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.page = "automation"
	repaintAll()
	tt.Frame()
	if a.surfaceKey != "automation" || a.surfaceDir != 1 {
		t.Fatalf("into automation: key %q dir %d, want automation and 1", a.surfaceKey, a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.page = "home"
	repaintAll()
	tt.Frame()
	if a.surfaceKey != "home" || a.surfaceDir != -1 {
		t.Fatalf("back to home: key %q dir %d, want home and -1", a.surfaceKey, a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.page = "home"
	repaintAll()
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("re-entering home changed the direction to %d", a.surfaceDir)
	}
	if tt.Timers() > 0 {
		t.Fatal("re-entering the same surface started an animation")
	}
}

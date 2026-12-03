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

// TestSurfaceTransitionLeavesLayoutToTheSidebar guards the fix for a page
// transition that chased the sidebar: MyGo animates position and size by
// default when a transition selects no properties, which made the workspace
// lag every sidebar spring and appear to queue one animation behind another.
func TestSurfaceTransitionLeavesLayoutToTheSidebar(t *testing.T) {
	tr := nativeSurfaceTransition
	if tr.Position || tr.Size || tr.Width || tr.Height {
		t.Fatal("the surface transition animates layout; the page must follow the sidebar width immediately")
	}
	if !tr.Colors {
		t.Fatal("the surface transition must select its properties explicitly")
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
	tt.Frame()
	if a.surfaceKey != "chat" {
		t.Fatalf("surface key = %q, want chat", a.surfaceKey)
	}
	if !tt.FramePending() {
		t.Fatal("collapsing the sidebar asked for no animation frame")
	}
	tt.Advance(120 * time.Millisecond)
	if !tt.FramePending() {
		t.Fatal("the width spring settled before half its duration")
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("the collapsed shell keeps asking for frames")
	}
	if tt.HasText(T("本地模式 · ACP")) {
		t.Fatal("the expanded sidebar is still projected after collapsing")
	}

	a.sidebar = true
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expanding the sidebar asked for no animation frame")
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("the expanded shell keeps asking for frames")
	}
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
	tt.Frame()
	tt.Advance(time.Second)
	// Experts sits above Library in the sidebar, even though it opens the
	// Settings surface below it: the transition follows the click.
	a.noteNavPress(nativeSurfaceOrder["experts"])
	a.settingsOpen = true
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("experts from library: dir %d, want -1", a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.settingsOpen = false
	a.page = "library"
	tt.Frame()
	tt.Advance(time.Second)
	// Settings sits below Library, so the same surface entered from its own
	// row moves the other way.
	a.noteNavPress(nativeSurfaceOrder["settings"])
	a.settingsOpen = true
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
	tt.Frame()
	tt.Advance(time.Second)

	a.noteNavPress(nativeSurfaceOrder["settings"])
	tt.Frame()
	tt.Advance(time.Second)
	if a.surfaceRow != nativeSurfaceOrder["settings"] {
		t.Fatalf("surface row = %d, want the clicked settings row %d", a.surfaceRow, nativeSurfaceOrder["settings"])
	}

	a.settingsOpen = false
	a.page = "library"
	a.noteNavPress(nativeSurfaceOrder["library"])
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("settings row to library: dir %d, want -1", a.surfaceDir)
	}
}

func TestSurfaceTransitionFollowsNavigationOrder(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1180, 760)

	a.page = "skills"
	tt.Frame()
	if a.surfaceKey != "skills" || a.surfaceDir != 1 {
		t.Fatalf("into skills: key %q dir %d, want skills and 1", a.surfaceKey, a.surfaceDir)
	}
	if !tt.FramePending() {
		t.Fatal("the surface change asked for no animation frame")
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("the surface transition keeps asking for frames")
	}

	a.page = "automation"
	tt.Frame()
	if a.surfaceKey != "automation" || a.surfaceDir != 1 {
		t.Fatalf("into automation: key %q dir %d, want automation and 1", a.surfaceKey, a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.page = "home"
	tt.Frame()
	if a.surfaceKey != "home" || a.surfaceDir != -1 {
		t.Fatalf("back to home: key %q dir %d, want home and -1", a.surfaceKey, a.surfaceDir)
	}
	tt.Advance(time.Second)

	a.page = "home"
	tt.Frame()
	if a.surfaceDir != -1 {
		t.Fatalf("re-entering home changed the direction to %d", a.surfaceDir)
	}
	if tt.FramePending() {
		t.Fatal("re-entering the same surface started an animation")
	}
}

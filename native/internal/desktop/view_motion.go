package desktop

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file owns the shell's non-linear motion: the sidebar's spring collapse
// and expand, and the direction-aware surface transition. Motion is
// presentation only; it never decides navigation, session, or run state.

const (
	// nativeSurfaceSlide is how far, in DIPs, a surface starts from when it
	// enters: the outgoing one leaves as far the other way.
	nativeSurfaceSlide float32 = 10
)

var (
	// nativeSidebarAnimation springs the sidebar column between its expanded
	// and rail widths. A critically damped spring (Bounce 0) arrives quickly
	// without overshooting into a clipped strip, and a 0.5 DIP precision drops
	// the sub-pixel tail that would otherwise keep the shell rendering motion
	// long after the eye sees it stop.
	nativeSidebarAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0, Precision: 0.5},
	}
	// nativeSidebarContentAnimation fades the full sidebar out as the rail
	// takes over the column. The rail itself enters opaque: the outgoing
	// projection fades over it, so the handoff never shows an empty strip.
	nativeSidebarContentAnimation = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.EaseInOut,
	}
	// nativeSidebarContentTransition leaves the full sidebar by fading out.
	// It has no Enter: expanding reveals it with the growing clip, a wipe that
	// never waits for an opacity ramp.
	nativeSidebarContentTransition = s.Of(
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: nativeSidebarContentAnimation, Opacity: true}),
	)
	// nativeSurfaceAnimation is the curve of a surface entering and leaving.
	nativeSurfaceAnimation = ui.Animation{
		Duration: 220 * time.Millisecond,
		Ease:     ui.EaseOut,
	}
	// settingsPaneAnimation carries the Settings detail pane in when a
	// category or section changes. It is a curve, like the surface change it
	// sits inside, and intentionally shorter than the shell's springs.
	settingsPaneAnimation = ui.Animation{
		Duration: 180 * time.Millisecond,
		Ease:     ui.EaseOut,
	}
	// settingsSelectionAnimation slides the active-row pill in the two
	// Settings rails. A small bounce keeps a long jump from reading as a
	// teleport without overshooting past the row's clip.
	settingsSelectionAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.1, Precision: 0.5},
	}
)

const (
	// settingsPaneSlide is how far, in DIPs, a Settings detail pane starts
	// from when it enters; the leaving one is not kept, so it does not slide
	// the other way.
	settingsPaneSlide float32 = 9
	// The two Settings rails share one row rhythm so the active pill can be
	// placed by index without measuring the laid-out rows.
	settingsNavRowHeight float32 = 30
	settingsNavRowGap    float32 = 3
)

// nativeSurfaceOrder lists the sidebar's navigation entries from top to
// bottom. The surface transition uses it to decide whether the user moved up
// or down the list, so a page entered below rises from the bottom and one
// entered above comes down from the top. Chat is not a sidebar row; it sits
// above the list so leaving history for a conversation reads as moving up the
// list rather than into a sibling page. Experts and Settings share the
// Settings surface but keep distinct rows, so the direction follows the row
// the user actually clicked.
var nativeSurfaceOrder = map[string]int{
	"chat":       0,
	"home":       1,
	"skills":     2,
	"history":    3,
	"automation": 4,
	"experts":    5,
	"library":    6,
	"settings":   7,
}

// surfaceName is the navigation surface the shell is projecting right now. It
// mirrors the branch order of renderSurface so the transition key and the
// rendered page always agree.
func (a *nativeApp) surfaceName() string {
	switch {
	case a.settingsOpen:
		return "settings"
	case a.historyOpen:
		return "history"
	case a.page == "home":
		return "home"
	case a.page == "skills":
		return "skills"
	case a.page == "automation":
		return "automation"
	case a.page == "library":
		return "library"
	}
	return "chat"
}

// rowDirection is 1 when to sits below from in the sidebar, -1 when it sits
// above, and 0 when they are the same row.
func rowDirection(from, to int) int {
	switch {
	case to > from:
		return 1
	case to < from:
		return -1
	}
	return 0
}

// surfaceDirection is rowDirection for two surface names, using their
// canonical sidebar rows.
func surfaceDirection(from, to string) int {
	fromIndex, fromOK := nativeSurfaceOrder[from]
	toIndex, toOK := nativeSurfaceOrder[to]
	if !fromOK || !toOK {
		return 0
	}
	return rowDirection(fromIndex, toIndex)
}

// noteNavPress records the sidebar row a click activated, so the transition
// follows that row rather than the surface it opens (Experts and Settings open
// the same page from different rows).
func (a *nativeApp) noteNavPress(row int) {
	a.navPress = row
}

// syncSurfaceTransition records the direction of a surface change in the
// frame it happens, before the transition is built.
func (a *nativeApp) syncSurfaceTransition() {
	name := a.surfaceName()
	if name == a.surfaceKey {
		// A click on the surface already shown must not steer a later,
		// unrelated transition, but the row it activated is still the last
		// navigation row: Experts and Settings share one surface.
		if a.navPress != 0 {
			a.surfaceRow = a.navPress
		}
		a.navPress = 0
		return
	}
	target := nativeSurfaceOrder[name]
	if a.navPress != 0 {
		target = a.navPress
	}
	a.surfaceDir = rowDirection(a.surfaceRow, target)
	a.surfaceRow = target
	a.surfaceKey = name
	a.navPress = 0
}

// nativeSidebarSwapWidth is the column width where the full sidebar hands
// over to the rail. It sits just past the rail so the swap happens near the
// end of the collapse, when little of the outgoing content is still visible,
// and at the start of the expand, so the full content is revealed by the
// growing clip instead of popping in at once.
const nativeSidebarSwapWidth float32 = nativeSidebarRailWidth + 16

// sidebarTargetWidth is where the column rests: the full sidebar or the rail.
func (a *nativeApp) sidebarTargetWidth() float32 {
	if a.sidebar {
		return nativeSidebarWidth
	}
	return nativeSidebarRailWidth
}

// sidebarExpandedVisible reports which sidebar projection the current column
// width shows. It follows the motion rather than the open flag so the
// content swaps while the clip is already mostly closed.
func (a *nativeApp) sidebarExpandedVisible() bool {
	if a.sidebarAnim == nil {
		return a.sidebar
	}
	return a.sidebarAnim.Get() > nativeSidebarSwapWidth
}

// sidebarHost animates the shell's sidebar column. The expanded sidebar and
// the rail are separate children: one enters as the other leaves, while the
// column width springs between 220 and 52 DIPs. The width is an Animated value
// rather than a style transition because the host's children are fixed-width
// absolute panels: only the column is clipped, never reflowed.
func (a *nativeApp) sidebarHost(p palette) {
	target := a.sidebarTargetWidth()
	if a.sidebarAnim != nil && a.sidebarAnim.Target() != target {
		a.sidebarAnim.Set(target)
	}
	host := ui.Column().Key("shell-sidebar").Style(s.Height(s.Fill), s.Overflow(s.ClipX), s.Background(p.Sidebar), s.BorderColor(p.T.Border), s.BorderWidth(0, 1, 0, 0))
	host.Style(s.Width(func() float32 {
		if a.sidebarAnim == nil {
			return target
		}
		return a.sidebarAnim.Get()
	}))
	host.Children(func() {
		ui.Show(a.sidebarExpandedVisible, func() {
			full := ui.Column().Key("shell-sidebar-expanded").
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(nativeSidebarWidth))
			full.Style(nativeSidebarContentTransition)
			full.Children(func() { a.sidebarView(p) })
		}, func() {
			rail := ui.Column().Key("shell-sidebar-rail").
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(nativeSidebarRailWidth))
			rail.Children(func() { a.sidebarRail(p) })
		})
	})
}

// Keep incoming content visible from the first frame, including rapid switches.
func (a *nativeApp) surfaceHost(p palette, progress *ui.Animated) {
	dir := float32(a.surfaceDir)
	host := ui.Column().Key("shell-surface").Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.ClipY))
	host.Children(func() {
		page := ui.Column().Key(a.surfaceKey).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
			t := progress.Get()
			return s.Of(s.Opacity(0.88+0.12*t), s.Y(nativeSurfaceSlide*dir*(1-t)))
		}))
		page.Children(func() { a.renderSurface(p) })
	})
}

// renderSurface dispatches the active page. The branch order must match
// surfaceName.
func (a *nativeApp) renderSurface(p palette) {
	switch {
	case a.settingsOpen:
		a.settingsPage(p)
	case a.historyOpen:
		a.historyView(p)
	case a.page == "home":
		a.homePage(p)
	case a.page == "skills":
		a.skillsPage(p)
	case a.page == "automation":
		a.automationPage(p)
	case a.page == "library":
		a.libraryPage(p)
	default:
		a.mainView(p)
	}
}

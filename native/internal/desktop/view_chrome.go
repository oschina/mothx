package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// titleBar draws the window chrome instead of the system title bar. It follows
// Desktop's projection: macOS keeps its native traffic lights and centers the
// tagline, while other platforms get app-drawn window controls. A Linux window
// is frameless, so its outer pixels resize it and the bar insets its controls
// and drag area clear of that strip.
func (a *nativeApp) titleBar(p palette, bar ui.TitleBar) {
	// controlHeight is the room the drawn controls take; the bar is that plus
	// the inset it keeps from the window's resizing edges and the rule it draws
	// under itself, so the controls sit clear of both.
	controlHeight := float32(nativeTitleBarHeightOther)
	left := float32(12)
	var top, right float32
	switch {
	case nativeIsMac:
		controlHeight = nativeTitleBarHeightMac
		if bar.Height > controlHeight {
			controlHeight = bar.Height
		}
		left = bar.Left
		if left < 78 {
			left = 78
		}
	case nativeIsLinux:
		top, right = nativeResizeInset, nativeResizeInset
	}
	ui.Row().Style(s.Height(nativeTitleBarChromeHeight(bar)), s.Padding(top, right, 0, left), s.Align(s.Center), s.Gap(8), s.Background(p.Sidebar), s.BorderColor(p.T.Border), s.BorderWidth(0, 0, nativeTitleBarBorder, 0)).
		DragWindow().Children(func() {
		mothxLogoView(20)
		ui.Text("MothX").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.T.Text))
		ui.Box().Style(s.Padding(1, 6), s.Radius(6), s.Background(p.Hover)).Children(func() {
			ui.Text("v"+a.version()).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
		})
		ui.Spacer()
		iconButton(p, iconPanelRight, "任务监控", 14, func() { a.toggleTaskMonitor() })
		if nativeIsMac {
			ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center)).
				HitTest(func(x, y float32, r ui.Rect) bool { return false }).Children(func() {
				ui.Text("Make OSCHINA Tokens Harness eXecution").
					Style(s.FontSize(12), s.LetterSpacing(0.2), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			})
			return
		}
		ui.Row().Style(s.Height(controlHeight), s.Gap(0), s.Align(s.Center)).Children(func() {
			a.windowControlButton(p, "titlebar-minimize", iconMinimize, "最小化", controlHeight, false, a.minimizeWindow)
			maxIcon, maxLabel := maximizeControl(a.windowMaximized())
			a.windowControlButton(p, "titlebar-maximize", maxIcon, maxLabel, controlHeight, false, a.toggleMaximizeWindow)
			a.windowControlButton(p, "titlebar-close", iconX, "关闭窗口", controlHeight, true, a.closeWindow)
		})
	})
}

// nativeTitleBarChromeHeight is the height the app-drawn title bar reserves in
// window coordinates: the control row plus the Linux resize inset and the rule
// under the bar. Overlays anchored below the chrome, such as the plan panel,
// read the same value instead of re-deriving it from a platform constant.
func nativeTitleBarChromeHeight(bar ui.TitleBar) float32 {
	controlHeight := float32(nativeTitleBarHeightOther)
	var inset float32
	switch {
	case nativeIsMac:
		controlHeight = nativeTitleBarHeightMac
		if bar.Height > controlHeight {
			controlHeight = bar.Height
		}
	case nativeIsLinux:
		inset = nativeResizeInset
	}
	return controlHeight + inset + nativeTitleBarBorder
}

func (a *nativeApp) windowControlButton(p palette, key string, icon *ui.SVG, label string, height float32, danger bool, action func()) {
	hover := s.Background(p.Hover)
	if danger {
		hover = s.Background(s.Hex("#e81123"))
	}
	b := ui.ButtonBase().Key(key).Style(s.Width(46), s.Height(height), s.Justify(s.Center), s.Align(s.Center), s.Hover(hover))
	hovered := ui.NewSignal(false)
	b.OnHover(hovered.Set)
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13), s.Dynamic(func() s.Attr {
			color := p.T.TextMuted
			if hovered.Get() {
				color = p.T.Text
				if danger {
					color = s.Hex("#ffffff")
				}
			}
			return s.TextColor(color)
		}))
	})
	b.Label(T(label)).Tooltip(T(label))
	b.OnClick(func() {
		action()

		a.repaint()
	})
}

func (a *nativeApp) minimizeWindow() {
	if a.win != nil {
		a.win.Minimize()
	}
}

func (a *nativeApp) toggleMaximizeWindow() {
	if a.win != nil {
		a.win.ToggleMaximize()
	}
}

// windowMaximized reports the window's current maximize state. Headless tests
// have no window and render the normal-state control.
func (a *nativeApp) windowMaximized() bool {
	return a.win != nil && a.win.IsMaximized()
}

// maximizeControl projects the maximize button for the window's state: a
// maximized window offers restore, and a normal one offers maximize.
func maximizeControl(maximized bool) (icon *ui.SVG, label string) {
	if maximized {
		return iconRestore, "向下还原"
	}
	return iconMaximize, "最大化"
}

func (a *nativeApp) closeWindow() {
	if a.win != nil {
		a.win.Close()
	}
}

func (a *nativeApp) toggleTheme() {
	a.dark = !a.dark
	if a.dark {
		a.themeMode = "dark"
	} else {
		a.themeMode = "light"
	}
	a.themeSet = true
	a.saveNativePreferences()
}

func (a *nativeApp) toggleLocale() {
	if CurrentLocale() == "en" {
		SetNativeLocale("zh")
	} else {
		SetNativeLocale("en")
	}
	a.refreshTrayMenu()
	a.saveNativePreferences()
}

func (a *nativeApp) appearanceIcon() *ui.SVG {
	if a.dark {
		return iconSun
	}
	return iconMoon
}

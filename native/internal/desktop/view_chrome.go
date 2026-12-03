package desktop

import (
	"github.com/egoist/mygo/ui"
)

// titleBar draws the window chrome instead of the system title bar. It follows
// Desktop's projection: macOS keeps its native traffic lights and centers the
// tagline, while other platforms get app-drawn window controls. A Linux window
// is frameless, so its outer pixels resize it and the bar insets its controls
// and drag area clear of that strip.
func (a *nativeApp) titleBar(c *ui.Context, p palette, bar ui.TitleBar) {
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
	ui.Row(c).Height(nativeTitleBarChromeHeight(bar)).Padding(top, right, 0, left).AlignItems(ui.Center).Gap(8).
		Background(p.Sidebar).BorderWidth(0, 0, nativeTitleBarBorder, 0).BorderColor(p.T.Border).
		DragWindow().Children(func() {
		mothxLogoView(c, 20)
		ui.Text(c, "MothX").FontSize(12.5).FontWeight(600).TextColor(p.T.Text)
		ui.Box(c).Padding(1, 6).Radius(6).Background(p.Hover).Children(func() {
			ui.Text(c, "v"+a.version()).FontSize(10).TextColor(p.T.TextMuted)
		})
		ui.Spacer(c)
		iconButton(c, p, iconPanelRight, "任务监控", 14, func() { a.toggleTaskMonitor() })
		if nativeIsMac {
			ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).
				Justify(ui.Center).AlignItems(ui.Center).
				HitTest(func(x, y float32, r ui.Rect) bool { return false }).Children(func() {
				ui.Text(c, "Make OSCHINA Tokens Harness eXecution").
					FontSize(12).LetterSpacing(0.2).TextColor(p.T.TextMuted).SingleLine()
			})
			return
		}
		ui.Row(c).Height(controlHeight).Gap(0).AlignItems(ui.Center).Children(func() {
			a.windowControlButton(c, p, "titlebar-minimize", iconMinimize, "最小化", controlHeight, false, a.minimizeWindow)
			maxIcon, maxLabel := maximizeControl(a.windowMaximized())
			a.windowControlButton(c, p, "titlebar-maximize", maxIcon, maxLabel, controlHeight, false, a.toggleMaximizeWindow)
			a.windowControlButton(c, p, "titlebar-close", iconX, "关闭窗口", controlHeight, true, a.closeWindow)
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

func (a *nativeApp) windowControlButton(c *ui.Context, p palette, key string, icon *ui.SVG, label string, height float32, danger bool, action func()) {
	b := ui.ButtonBase(c.Key(key)).Width(46).Height(height).Justify(ui.Center).AlignItems(ui.Center)
	hovered := b.Hovered()
	if hovered {
		if danger {
			b.Background(ui.Hex("#e81123"))
		} else {
			b.Background(p.Hover)
		}
	}
	b.Children(func() {
		color := p.T.TextMuted
		if hovered {
			color = p.T.Text
			if danger {
				color = ui.Hex("#ffffff")
			}
		}
		ui.Icon(c, icon).FontSize(13).TextColor(color)
	})
	b.Label(T(label)).Tooltip(T(label))
	if b.Clicked() {
		action()
	}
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
	a.saveNativePreferences()
}

func (a *nativeApp) appearanceIcon() *ui.SVG {
	if a.dark {
		return iconSun
	}
	return iconMoon
}

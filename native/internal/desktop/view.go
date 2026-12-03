package desktop

import (
	"github.com/egoist/mygo/ui"
)

// This file owns the root view and theme projection. Chrome, sidebar, pages,
// chat, transcript, message cards, and composer render in view_*.go.

func (a *nativeApp) applyTheme(c *ui.Context) palette {
	a.services = c.Services()
	if !a.themeSet {
		switch a.themeMode {
		case "dark":
			a.dark = true
		case "light":
			a.dark = false
		default:
			a.dark = c.Theme().Dark
		}
		a.themeSet = true
	}
	t := ui.DarkTheme()
	if !a.dark {
		t = ui.LightTheme()
	}
	t.FontSize = 13
	t.Radius = 8
	t.Spacing = 4
	t.Accent = ui.Hex("#4d6bfe")
	t.AccentHover = ui.Hex("#6480ff")
	t.AccentPressed = ui.Hex("#3f5ce8")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = t.Accent
	t.Focus = ui.RGBA(77, 107, 254, 0.65)
	t.Selection = ui.RGBA(77, 107, 254, 0.30)
	t.Scrollbar = ui.RGBA(127, 133, 148, 0.45)
	if a.dark {
		t.Background = ui.Hex("#191a1f")
		t.Surface = ui.Hex("#24262d")
		t.SurfaceHover = ui.Hex("#2c2e36")
		t.SurfacePressed = ui.Hex("#343740")
		t.Border = ui.Hex("#30323b")
		t.Text = ui.Hex("#eceef4")
		t.TextMuted = ui.Hex("#8d929e")
		t.Danger = ui.Hex("#ff6b6b")
		t.Warning = ui.Hex("#f4b860")
		t.Success = ui.Hex("#5ad19a")
	} else {
		t.Background = ui.Hex("#ffffff")
		t.Surface = ui.Hex("#f4f4f6")
		t.SurfaceHover = ui.Hex("#ececef")
		t.SurfacePressed = ui.Hex("#e2e2e6")
		t.Border = ui.Hex("#e6e6ea")
		t.Text = ui.Hex("#1b1c20")
		t.TextMuted = ui.Hex("#6c707a")
		t.Danger = ui.Hex("#d92d20")
		t.Warning = ui.Hex("#c77700")
		t.Success = ui.Hex("#14875a")
	}
	c.SetTheme(t)
	p := palette{T: t, Dark: a.dark}
	if a.dark {
		p.Sidebar = ui.Hex("#121318")
		p.Bubble = ui.Hex("#2a2c34")
		p.Hover = ui.Hex("#23252c")
		p.Composer = ui.Hex("#202127")
		p.Chip = ui.Hex("#2a2c34")
		p.Thought = ui.Hex("#1d1f25")
		p.Active = ui.RGBA(77, 107, 254, 0.18)
		p.ErrorBg = ui.RGBA(255, 107, 107, 0.10)
		p.WarnBg = ui.RGBA(244, 184, 96, 0.10)
		p.OkBg = ui.RGBA(90, 209, 154, 0.10)
		// 设置画布比卡片暗一档，深色下接近近黑，卡片用 Surface 抬高。
		p.Canvas = ui.Hex("#15161b")
	} else {
		p.Sidebar = ui.Hex("#f7f7f9")
		p.Bubble = ui.Hex("#f1f2f4")
		p.Hover = ui.Hex("#ececef")
		p.Composer = ui.Hex("#ffffff")
		p.Chip = ui.Hex("#f0f0f3")
		p.Thought = ui.Hex("#f7f7f9")
		p.Active = ui.RGBA(77, 107, 254, 0.10)
		p.ErrorBg = ui.RGBA(217, 45, 32, 0.07)
		p.WarnBg = ui.RGBA(199, 119, 0, 0.08)
		p.OkBg = ui.RGBA(20, 135, 90, 0.08)
		// 设置画布：带一点蓝调的低一档灰，纯白卡片在其上浮起。
		p.Canvas = ui.Hex("#eef1f6")
	}
	return p
}

func (a *nativeApp) view(c *ui.Context) {
	p := a.applyTheme(c)
	appBackground := a.appBackgroundActive()
	// Keep the background layers in the shell tree whenever a background image
	// is configured, even while they are invisible. Building them only while the
	// image is visible shifted every following node's structural identity, which
	// reset the settings detail pane's scroll to the top when the opacity slider
	// crossed zero (or the scope changed back to the app-wide background).
	shellBackground := a.home.backgroundImage != nil
	var veil ui.Color
	if appBackground {
		veil = p.T.Background.Alpha(a.homeVeilAlpha())
		p = p.Veiled()
	}
	bar := c.TitleBar()
	rootBackground := p.T.Background
	if appBackground {
		// The image + veil layer below is the shell surface; an opaque root
		// would hide it entirely.
		rootBackground = ui.Color{}
	}
	ui.Column(c).Fill().Background(rootBackground).Children(func() {
		if shellBackground {
			a.backgroundLayer(c, veil, appBackground, 0)
		}
		a.titleBar(c, p, bar)
		ui.Row(c).Grow(1).Children(func() {
			a.sidebarHost(c, p)
			// Sidebar clicks apply their navigation state while the
			// sidebar builds, so the surface key is resolved after it.
			a.syncSurfaceTransition()
			a.surfaceHost(c, p)
			a.taskMonitorHost(c, p)
		})
	})
	if a.previewOpen {
		a.artifactPreviewDialog(c, p)
	}
	if a.settingsOpen {
		a.settingsProviderDialogs(c, p)
		a.settingsMCPDialogs(c, p)
		a.settingsExpertsDialogs(c, p)
	}
	if a.settingsOpen || a.page == "library" {
		a.settingsKnowledgeDialogs(c, p)
	}
	if a.settingsOpen || a.page == "skills" {
		a.settingsSkillHubDialogs(c, p)
	}
	if a.settingsOpen || a.page == "automation" {
		a.settingsCronDialogs(c, p)
	}
	if a.historyPanel.DialogOpen || a.historyPanel.ProjectDialogOpen {
		a.historyDialogs(c, p)
	}
	if a.worktree.Open {
		a.worktreeDialog(c, p)
	}
	if a.subagent.Open {
		a.subagentDialog(c, p)
	}
	a.modelPickerDialog(c, p)
	a.toastView(c, p)
}

// backgroundLayer paints the user background across its parent with a
// theme-colored veil, mirroring Desktop's homeBackgroundScope: the app scope
// paints it at the shell root (top 0), the home scope paints it over the Home
// surface body (empty state and composer) below the chat header. top skips a
// fixed chrome band that stays opaque above the image. It is presentation
// only and never intercepts input.
func (a *nativeApp) backgroundLayer(c *ui.Context, veil ui.Color, active bool, top float32) {
	opacity := float32(a.home.backgroundOpacity)
	if !active {
		opacity = 0
	}
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}
	x, y := a.homeObjectPosition()
	// MyGo paints absolute children above flow siblings; a negative ZIndex
	// puts the veil under the shell while staying above the root
	// background, so the chrome renders on top of it.
	ui.Image(c, a.home.backgroundImage).Absolute().Left(0).Top(top).Right(0).Bottom(0).
		Fit(a.homeFit()).ObjectPosition(x, y).Opacity(opacity).
		Blur(float32(a.home.backgroundBlur)).ZIndex(-2).
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
	ui.Box(c).Absolute().Left(0).Top(top).Right(0).Bottom(0).Background(veil).ZIndex(-1).
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
}

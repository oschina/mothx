package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/oschina/mothx/native/internal/kit"
)

func (a *nativeApp) view() {
	// A virtual list updates its own signals during layout. Tracking them here
	// would remount the entire window, including the list and pointer targets.
	type shellState struct {
		revision int
		bar      ui.TitleBar
	}
	progress := ui.NewAnimated(1, nativeSurfaceAnimation)
	// The sidebar column owns its spring for the window's lifetime, so a
	// click mid-flight changes the target instead of restarting from a snap.
	a.sidebarAnim = ui.NewAnimated(a.sidebarTargetWidth(), nativeSidebarAnimation)
	a.taskMonitorAnim = ui.NewAnimated(a.taskMonitorTargetWidth(), nativeSidebarAnimation)
	a.settingsPaneAnim = ui.NewAnimated(1, settingsPaneAnimation)
	a.settingsCategoryMarker = ui.NewAnimated(a.settingsCategoryMarkerTarget(), settingsSelectionAnimation)
	a.settingsSectionMarker = ui.NewAnimated(a.settingsSectionMarkerTarget(), settingsSelectionAnimation)
	previous := ""
	bar := ui.Current().TitleBar()
	ui.DynamicOn(func() shellState { return shellState{kit.RepaintSignal().Get(), bar.Get()} }, func(state shellState) {
		identity := a.surfaceName()
		switch identity {
		case "chat":
			identity += "/" + a.currentSession
		case "settings":
			identity += "/" + a.settingsCategory + "/" + a.settingsTab
		}
		if previous != "" && previous != identity {
			if a.surfaceName() == a.surfaceKey {
				a.surfaceDir = 0
			}
			progress.Jump(0)
			progress.Set(1)
		}
		previous = identity
		a.viewBody(state.bar, progress)
	})
}

// This file owns the root view and theme projection. Chrome, sidebar, pages,
// chat, transcript, message cards, and composer render in view_*.go.

func (a *nativeApp) applyTheme() palette {
	c := ui.Current()
	if !a.themeSet {
		switch a.themeMode {
		case "dark":
			a.dark = true
		case "light":
			a.dark = false
		default:
			a.dark = ui.Untrack(func() bool { return c.Theme().Dark })
		}
		a.themeSet = true
	}
	t := ui.DarkTheme()
	if !a.dark {
		t = ui.LightTheme()
	}
	t.FontSize = baseFontSize
	t.Font = a.fonts.InterfaceFont
	c.SetZoom(a.fonts.zoom(a.display))
	a.md.Theme.Font = a.fonts.chatFamily()
	a.md.Theme.FontSize = a.fonts.chatSize()
	t.Radius = 8
	t.Spacing = 4
	t.Accent = s.Hex("#4d6bfe")
	t.AccentHover = s.Hex("#6480ff")
	t.AccentPressed = s.Hex("#3f5ce8")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = t.Accent
	t.Focus = s.RGBA(77, 107, 254, 0.65)
	t.Selection = s.RGBA(77, 107, 254, 0.30)
	t.Scrollbar = s.RGBA(127, 133, 148, 0.45)
	if a.dark {
		t.Background = s.Hex("#191a1f")
		t.Surface = s.Hex("#24262d")
		t.SurfaceHover = s.Hex("#2c2e36")
		t.SurfacePressed = s.Hex("#343740")
		t.Border = s.Hex("#30323b")
		t.Text = s.Hex("#eceef4")
		t.TextMuted = s.Hex("#8d929e")
		t.Danger = s.Hex("#ff6b6b")
		t.Warning = s.Hex("#f4b860")
		t.Success = s.Hex("#5ad19a")
	} else {
		t.Background = s.Hex("#ffffff")
		t.Surface = s.Hex("#f4f4f6")
		t.SurfaceHover = s.Hex("#ececef")
		t.SurfacePressed = s.Hex("#e2e2e6")
		t.Border = s.Hex("#e6e6ea")
		t.Text = s.Hex("#1b1c20")
		t.TextMuted = s.Hex("#6c707a")
		t.Danger = s.Hex("#d92d20")
		t.Warning = s.Hex("#c77700")
		t.Success = s.Hex("#14875a")
	}
	c.SetTheme(t)
	p := palette{T: t, Dark: a.dark}
	if a.dark {
		p.Sidebar = s.Hex("#121318")
		p.Bubble = s.Hex("#2a2c34")
		p.Hover = s.Hex("#23252c")
		p.Composer = s.Hex("#202127")
		p.Chip = s.Hex("#2a2c34")
		p.Thought = s.Hex("#1d1f25")
		p.Active = s.RGBA(77, 107, 254, 0.18)
		p.ErrorBg = s.RGBA(255, 107, 107, 0.10)
		p.WarnBg = s.RGBA(244, 184, 96, 0.10)
		p.OkBg = s.RGBA(90, 209, 154, 0.10)
		// 设置画布比卡片暗一档，深色下接近近黑，卡片用 Surface 抬高。
		p.Canvas = s.Hex("#15161b")
	} else {
		p.Sidebar = s.Hex("#f7f7f9")
		p.Bubble = s.Hex("#f1f2f4")
		p.Hover = s.Hex("#ececef")
		p.Composer = s.Hex("#ffffff")
		p.Chip = s.Hex("#f0f0f3")
		p.Thought = s.Hex("#f7f7f9")
		p.Active = s.RGBA(77, 107, 254, 0.10)
		p.ErrorBg = s.RGBA(217, 45, 32, 0.07)
		p.WarnBg = s.RGBA(199, 119, 0, 0.08)
		p.OkBg = s.RGBA(20, 135, 90, 0.08)
		// 设置画布：带一点蓝调的低一档灰，纯白卡片在其上浮起。
		p.Canvas = s.Hex("#eef1f6")
	}
	return p
}

func (a *nativeApp) viewBody(bar ui.TitleBar, progress *ui.Animated) {
	p := a.applyTheme()
	appBackground := a.appBackgroundActive()
	// Keep the background layers in the shell tree whenever a background image
	// is configured, even while they are invisible. Building them only while the
	// image is visible shifted every following node's structural identity, which
	// reset the settings detail pane's scroll to the top when the opacity slider
	// crossed zero (or the scope changed back to the app-wide background).
	shellBackground := a.home.backgroundImage != nil
	// The root keeps the opaque theme color: it is the base the user image
	// blends with at partial opacity. Veiled chrome surfaces sit above it on
	// their own translucent layers, so removing the old full-surface scrim
	// never exposes the window's black/transparent backing.
	rootBackground := p.T.Background
	if appBackground {
		p = p.Veiled()
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(rootBackground)).Children(func() {
		if shellBackground {
			a.backgroundLayer(appBackground, 0)
		}
		a.titleBar(p, bar)
		ui.Row().Style(s.Grow(1)).Children(func() {
			a.sidebarHost(p)
			// Sidebar clicks apply their navigation state while the
			// sidebar builds, so the surface key is resolved after it.
			a.syncSurfaceTransition()
			a.surfaceHost(p, progress)
			a.taskMonitorHost(p)
		})
	})
	if a.previewOpen {
		a.artifactPreviewDialog(p)
	}
	if a.settingsOpen {
		a.settingsProviderDialogs(p)
		a.settingsMCPDialogs(p)
		a.settingsExpertsDialogs(p)
	}
	if a.settingsOpen || a.page == "library" {
		a.settingsKnowledgeDialogs(p)
	}
	if a.settingsOpen || a.page == "skills" {
		a.settingsSkillHubDialogs(p)
	}
	if a.settingsOpen || a.page == "automation" {
		a.settingsCronDialogs(p)
	}
	if a.historyPanel.DialogOpen || a.historyPanel.ProjectDialogOpen {
		a.historyDialogs(p)
	}
	if a.worktree.Open {
		a.worktreeDialog(p)
	}
	if a.subagent.Open {
		a.subagentDialog(p)
	}
	a.modelPickerDialog(p)
	a.toastView(p)
}

// overImageText keeps text painted directly on a user background readable
// without a full-surface scrim. A thin glyph outline in the theme base color
// gives light text a dark halo on the dark theme and dark text a light one on
// the light theme, even when the picture has the text's own color. The
// attribute inherits into child text, so one heading row carries it.
func overImageText(p palette) s.Attr {
	return ui.TextStroke(1.5, p.T.Background)
}

// backgroundBrightnessAmount returns the image's RGB multiplier, in [0,2],
// and whether the tint effect is needed: 100% leaves the picture untouched.
func backgroundBrightnessAmount(brightness float64) (float32, bool) {
	if brightness < 0 {
		brightness = 0
	}
	if brightness > 2 {
		brightness = 2
	}
	if brightness == 1 {
		return 1, false
	}
	return float32(brightness), true
}

// nativeBackgroundBrightness is compiled once. It scales the picture's
// premultiplied RGB and clamps it to the alpha, so a brightened semi-transparent
// pixel never gains more opacity than it had.
var nativeBackgroundBrightness = shader.MustCompile(`package main

var Amount float

func ColorEffect(pos vec2, color vec4) vec4 {
	return vec4(min(color.r*Amount, color.a), min(color.g*Amount, color.a), min(color.b*Amount, color.a), color.a)
}
`)

// backgroundLayer paints the user background across its parent, mirroring
// Desktop's homeBackgroundScope: the app scope paints it at the shell root (top
// 0), the home scope paints it over the Home surface body (empty state and
// composer) below the chat header. top skips a fixed chrome band that stays
// opaque above the image. The image's opacity is its real alpha over the opaque
// theme root; there is no extra full-surface veil. Brightness scales the image
// colors and blur remains independent, on separate layers because MyGo's Effect
// and Blur share one element layer. It is presentation only and never intercepts
// input.
func (a *nativeApp) backgroundLayer(active bool, top float32) {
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
	blur := float32(a.home.backgroundBlur)
	if blur < 0 {
		blur = 0
	}
	amount, tinted := backgroundBrightnessAmount(a.home.backgroundBrightness)
	x, y := a.homeObjectPosition()
	noHit := func(x, y float32, r ui.Rect) bool { return false }
	// MyGo paints absolute children above flow siblings; a negative ZIndex
	// puts the image under the shell while staying above the root background,
	// so the chrome renders on top of it.
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(top), s.Right(0), s.Bottom(0), s.Opacity(opacity), s.ZIndex(-2)).
		HitTest(noHit).Children(func() {
		// The effect and the blur live on separate nodes: MyGo keeps one layer
		// per element, so Effect and Blur on the same node would exclude each
		// other. The middle layer is always present to keep the background
		// subtree's structure stable across slider changes.
		layer := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).HitTest(noHit)
		if tinted {
			layer = layer.Effect(nativeBackgroundBrightness.Effect(shader.Options{
				Uniforms: map[string]any{"Amount": amount},
			}))
		}
		layer.Children(func() {
			image := ui.Image(func() ui.ImageSource { return a.home.backgroundImage }).
				Fit(a.homeFit()).ObjectPosition(x, y).
				Style(s.Width(s.Fill), s.Height(s.Fill)).HitTest(noHit)
			if blur > 0 {
				image = image.Blur(blur)
			}
		})
	})
}

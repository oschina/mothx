package desktop

import (
	"image/color"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// settingsTestApp prepares a deterministic settings page. It assigns the
// navigation state directly so no ACP request is started while rendering.
func settingsTestApp(t *testing.T, features map[string]bool, category, tab string) *nativeApp {
	t.Helper()
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.setFeatures(features)
	a.settingsOpen = true
	a.settingsCategory = category
	a.settingsTab = tab
	a.settingsView = fullApplicationSettingsView()
	a.settingsForm = applicationSettingsFormFromView(a.settingsView)
	a.ensureSettingsTabVisible()
	return a
}

func textPresent(tt *ui.Tester, want string) bool {
	if tt.HasText(want) {
		return true
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, want) {
			return true
		}
	}
	return false
}

func TestSettingsStandaloneThreePaneView(t *testing.T) {
	a := settingsTestApp(t, map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageKnowledgeBases":      true,
		"manageSkills":              true,
		"manageSkillHub":            true,
		"manageExperts":             true,
		"manageEnv":                 true,
	}, "agent", "application")

	tt := newTestWindow(t, a.view, 860, 760)

	// Three panes: category rail, section rail, and scrollable detail content.
	for _, want := range []string{
		"分类", "条目",
		"外观", "Agent", "集成", "自动化", "系统",
		"应用", "供应商", "知识库", "技能", "SkillHub", "主角团", "环境变量",
		"返回对话", "应用设置", "默认模式与审批", "保存", "取消",
	} {
		if !textPresent(tt, want) {
			t.Fatalf("settings page missing %q; texts = %q", want, tt.Texts())
		}
	}

	// The settings page replaces the chat workspace, but the primary sidebar
	// stays available for returning to conversations.
	if tt.HasText(nativeChineseSlogan) {
		t.Fatalf("chat empty state should not render behind settings: %q", tt.Texts())
	}
	if !tt.HasText("新会话") {
		t.Fatalf("primary sidebar missing while settings page is shown: %q", tt.Texts())
	}
	if tt.HasText("Enter 发送 · Shift + Enter 换行") {
		t.Fatalf("chat composer leaked into the settings page: %q", tt.Texts())
	}
}

func TestSettingsCapabilityGatesAndFallbacks(t *testing.T) {
	wantFeatures := map[string]string{
		"application":     "manageApplicationSettings",
		"providers":       "manageProviders",
		"knowledge":       "manageKnowledgeBases",
		"skills":          "manageSkills",
		"skillhub":        "manageSkillHub",
		"experts":         "manageExperts",
		"env":             "manageEnv",
		"channels":        "manageChannels",
		"mcp":             "manageMcp",
		"memory":          "manageMemory",
		"cron":            "manageCron",
		"serve":           "manageServeConfig",
		"stats":           "manageStats",
		"appearance":      "",
		"fonts":           "",
		"home-appearance": "",
		"runtime":         "",
		"about":           "",
	}
	a := testApp()
	for id, feature := range wantFeatures {
		sec, ok := a.settingsSectionByID(id)
		if !ok {
			t.Fatalf("missing settings section %q", id)
		}
		if sec.Feature != feature {
			t.Errorf("section %q feature = %q, want %q", id, sec.Feature, feature)
		}
		if feature == "" && !a.sectionEnabled(sec) {
			t.Errorf("local section %q must always be enabled", id)
		}
	}

	// Only the advertised agent sections are visible.
	a.setFeatures(map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
	})
	agent, _ := a.settingsCategoryByID("agent")
	var enabledIDs []string
	for _, sec := range a.enabledSections(agent) {
		enabledIDs = append(enabledIDs, sec.ID)
	}
	if len(enabledIDs) != 2 || enabledIDs[0] != "providers" || enabledIDs[1] != "application" {
		t.Fatalf("enabled agent sections = %v", enabledIDs)
	}

	// A selected tab that loses its capability falls back to the first visible
	// section instead of rendering or calling an unsupported panel.
	a.settingsCategory = "agent"
	a.settingsTab = "knowledge"
	a.ensureSettingsTabVisible()
	if a.settingsCategory != "agent" || a.settingsTab != "providers" {
		t.Fatalf("capability fallback = category %q tab %q", a.settingsCategory, a.settingsTab)
	}

	// A category with no visible sections falls back to the always-local
	// appearance page.
	b := testApp()
	b.settingsCategory = "agent"
	b.settingsTab = "application"
	b.ensureSettingsTabVisible()
	if b.settingsCategory != "appearance" || b.settingsTab != "appearance" {
		t.Fatalf("empty-category fallback = category %q tab %q", b.settingsCategory, b.settingsTab)
	}
}

func TestSettingsCategorySwitchSlidesRailAndPane(t *testing.T) {
	a := settingsTestApp(t, map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageKnowledgeBases":      true,
		"manageSkills":              true,
		"manageSkillHub":            true,
		"manageExperts":             true,
		"manageEnv":                 true,
	}, "appearance", "appearance")
	tt := newTestWindow(t, a.view, 860, 760)
	tt.Advance(time.Second)

	if got := a.settingsCategoryMarker.Peek(); got != settingsMarkerY(0) {
		t.Fatalf("appearance pill rests at %.1f, want %.1f", got, settingsMarkerY(0))
	}
	if err := tt.Click("Agent"); err != nil {
		t.Fatalf("open Agent category: %v", err)
	}
	if a.settingsCategory != "agent" || a.settingsPaneDir != 1 {
		t.Fatalf("Agent switch = category %q dir %d, want agent and 1", a.settingsCategory, a.settingsPaneDir)
	}
	if !a.settingsCategoryChanged {
		t.Fatal("the section rail did not join the category motion")
	}
	if !tt.Animating() {
		t.Fatal("changing category started no animation")
	}

	tt.Advance(40 * time.Millisecond)
	mid := a.settingsCategoryMarker.Peek()
	if mid <= settingsMarkerY(0) || mid >= settingsMarkerY(1) {
		t.Fatalf("mid-slide pill = %.1f, want between %.1f and %.1f", mid, settingsMarkerY(0), settingsMarkerY(1))
	}
	if progress := a.settingsPaneAnim.Peek(); progress <= 0 || progress >= 1 {
		t.Fatalf("mid-slide pane progress = %.2f, want between 0 and 1", progress)
	}

	tt.Advance(time.Second)
	if got := a.settingsCategoryMarker.Peek(); got != settingsMarkerY(1) {
		t.Fatalf("Agent pill rests at %.1f, want %.1f", got, settingsMarkerY(1))
	}
	if got := a.settingsPaneAnim.Peek(); got != 1 {
		t.Fatalf("pane rests at %.2f, want 1", got)
	}
	if tt.Animating() {
		t.Fatal("settings kept moving after it settled")
	}
}

func TestSettingsSectionSwitchSlidesPaneBothWays(t *testing.T) {
	a := settingsTestApp(t, nil, "system", "runtime")
	tt := newTestWindow(t, a.view, 860, 760)
	tt.Advance(time.Second)

	if err := tt.Click("关于"); err != nil {
		t.Fatalf("open About section: %v", err)
	}
	if a.settingsTab != "about" || a.settingsPaneDir != 1 {
		t.Fatalf("About switch = tab %q dir %d, want about and 1", a.settingsTab, a.settingsPaneDir)
	}
	if a.settingsCategoryChanged {
		t.Fatal("a section switch must not reanimate the section rail")
	}
	tt.Advance(40 * time.Millisecond)
	if progress := a.settingsPaneAnim.Peek(); progress <= 0 || progress >= 1 {
		t.Fatalf("mid-slide pane progress = %.2f, want between 0 and 1", progress)
	}
	tt.Advance(time.Second)

	if err := tt.Click("运行时"); err != nil {
		t.Fatalf("open Runtime section: %v", err)
	}
	if a.settingsTab != "runtime" || a.settingsPaneDir != -1 {
		t.Fatalf("Runtime switch = tab %q dir %d, want runtime and -1", a.settingsTab, a.settingsPaneDir)
	}
}

func TestSettingsCategoryChangeSelectsFirstVisibleSection(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"manageMcp": true})

	a.setSettingsCategory("integrations")
	if a.settingsCategory != "integrations" || a.settingsTab != "mcp" {
		t.Fatalf("integrations selection = category %q tab %q", a.settingsCategory, a.settingsTab)
	}

	a.setFeatures(nil)
	a.setSettingsCategory("system")
	if a.settingsCategory != "system" || a.settingsTab != "runtime" {
		t.Fatalf("local system selection = category %q tab %q", a.settingsCategory, a.settingsTab)
	}

	a.setFeatures(map[string]bool{"manageMemory": true})
	a.setSettingsTab("mcp")
	if a.settingsTab == "mcp" {
		t.Fatalf("disabled tab must not become active, got %q", a.settingsTab)
	}
}

func TestSettingsManagedPaneNamesServiceWithoutLoading(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.setFeatures(map[string]bool{"manageFuturePanel": true})

	// The managed placeholder is the fallback for a capability-gated section
	// whose panel has not been migrated yet. Every shipped section now has a
	// real pane, so exercise the fallback directly with a synthetic section.
	render := func() {
		p := a.applyTheme()
		ui.Column().Children(func() {
			a.settingsManagedPane(p, settingsSection{
				ID: "futurePanel", Label: "未来面板", Description: "尚未迁移的面板",
				Icon: iconDoc, Feature: "manageFuturePanel",
			})
		})
	}
	tt := newTestWindow(t, render, 860, 760)
	for _, want := range []string{"该设置项由 ACP-backed 服务管理", "mothx/manage/futurePanel", "不会调用该服务"} {
		if !textPresent(tt, want) {
			t.Fatalf("managed pane missing %q; texts = %q", want, tt.Texts())
		}
	}
	if a.settingsLoading || a.settingsView != nil {
		t.Fatalf("managed tab must not start a load: loading=%v view=%v", a.settingsLoading, a.settingsView)
	}
}

func TestSettingsAppearanceTabs(t *testing.T) {
	a := settingsTestApp(t, nil, "appearance", "appearance")
	tt := newTestWindow(t, a.view, 860, 760)
	for _, tc := range []struct{ label, tab, visible, hidden string }{
		{"字体与缩放", "fonts", "4K 自动缩放", "实时预览"},
		{"首页与背景", "home-appearance", "首页背景", "4K 自动缩放"},
		{"主题与语言", "appearance", "实时预览", "首页背景"},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if a.settingsTab != tc.tab || !tt.HasText(tc.visible) || tt.HasText(tc.hidden) {
			t.Fatalf("%s selected %q with %q", tc.label, a.settingsTab, tt.Texts())
		}
	}
}

func TestSettingsAppearancePageSelectsTheme(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"

	tt := newTestWindow(t, a.view, 860, 760)
	for _, want := range []string{"主题", "跟随系统或固定深色/浅色", "跟随系统", "深色", "浅色"} {
		if !textPresent(tt, want) {
			t.Fatalf("appearance page missing %q; texts = %q", want, tt.Texts())
		}
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click light theme: %v", err)
	}
	if a.dark {
		t.Fatal("appearance page did not apply the light theme")
	}
}

// TestAppearanceOpacityToggleKeepsSettingsScroll pins the settings scroll when
// the appearance opacity slider crosses zero. The app-wide background layer used
// to be added to (and removed from) the shell root, which shifted every following
// node's structural identity and reset the detail pane's scroll to the top.
func TestAppearanceOpacityToggleKeepsSettingsScroll(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "home-appearance"
	a.home.backgroundImage = reviewImage(t, 4, 4, color.RGBA{R: 255, G: 0, B: 255, A: 255})
	a.home.backgroundScope = "app"
	a.home.backgroundOpacity = 1

	tt := newTestWindow(t, a.view, 860, 760)
	before, ok := tt.Find("首页背景")
	if !ok {
		t.Fatalf("appearance page missing background card: %q", tt.Texts())
	}
	// Stay within the shorter Home pane's scroll range to avoid overscroll bounce.
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 160)
	scrolled, ok := tt.Find("首页背景")
	if !ok {
		t.Fatalf("background card disappeared after scrolling: %q", tt.Texts())
	}
	if scrolled.Y >= before.Y {
		t.Fatalf("detail pane did not scroll: before %.1f, after %.1f", before.Y, scrolled.Y)
	}

	// The slider reaching zero deactivates the app-wide background.
	a.home.backgroundOpacity = 0
	repaintAll()
	tt.Frame()
	after, ok := tt.Find("首页背景")
	if !ok {
		t.Fatalf("background card disappeared at zero opacity: %q", tt.Texts())
	}
	if math.Abs(float64(after.Y-scrolled.Y)) > 1 {
		t.Fatalf("zero opacity reset the settings scroll: %.1f -> %.1f", scrolled.Y, after.Y)
	}

	a.home.backgroundOpacity = 0.5
	repaintAll()
	tt.Frame()
	restored, ok := tt.Find("首页背景")
	if !ok {
		t.Fatalf("background card disappeared at restored opacity: %q", tt.Texts())
	}
	if math.Abs(float64(restored.Y-scrolled.Y)) > 1 {
		t.Fatalf("non-zero opacity reset the settings scroll: %.1f -> %.1f", scrolled.Y, restored.Y)
	}
}

// TestAppearanceBackgroundOpacitySliderDragReachesEnd pins the slider binding:
// repainting from OnChange while the pointer is down destroyed the window and
// the pointer capture, so a multi-frame drag stopped at the first frame's
// value. The release now commits once, with the value the pointer reached.
func TestAppearanceBackgroundOpacitySliderDragReachesEnd(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "home-appearance"
	a.prefsPath = filepath.Join(t.TempDir(), nativePreferencesFile)
	a.home.backgroundImage = reviewImage(t, 8, 8, color.RGBA{R: 40, G: 180, B: 90, A: 255})
	a.home.backgroundScope = "app"
	a.home.backgroundOpacity = 0.2

	tt := newTestWindow(t, a.view, 1180, 760)
	sliders := scrollToBackgroundSliders(t, tt)
	opacity := sliders[0]
	card, ok := tt.Find("首页背景")
	if !ok {
		t.Fatalf("appearance page missing background card: %q", tt.Texts())
	}

	start := sliderPoint(opacity, a.home.backgroundOpacity)
	tt.Press(start, 0)
	end := start
	for i := 1; i <= 6; i++ {
		end = sliderPoint(opacity, float64(i)/6)
		tt.MoveTo(end)
	}
	tt.Release(end)
	tt.Frame()

	if math.Abs(a.home.backgroundOpacity-1) > 1e-6 {
		t.Fatalf("opacity after drag = %v, want 1", a.home.backgroundOpacity)
	}
	if !a.appBackgroundActive() {
		t.Fatal("100% opacity did not activate the app background")
	}
	if !textPresent(tt, Tf("%s 100%%", T("不透明度"))) {
		t.Fatalf("opacity label did not follow the drag: %q", tt.Texts())
	}
	prefs, ok := loadNativePreferences(a.prefsPath)
	if !ok || prefs.HomeBackgroundOpacity == nil || math.Abs(*prefs.HomeBackgroundOpacity-1) > 1e-6 {
		t.Fatalf("persisted opacity = %+v, want 1", prefs.HomeBackgroundOpacity)
	}
	if after, ok := tt.Find("首页背景"); !ok || math.Abs(float64(after.Y-card.Y)) > 1 {
		t.Fatalf("release reset the settings scroll: %.1f -> %.1f (%v)", card.Y, after.Y, ok)
	}

	// The keyboard path has no press, so it commits at once instead of waiting
	// for a release. The slider kept the focus from the drag.
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if a.home.backgroundOpacity != 0 {
		t.Fatalf("keyboard Home did not reach 0%%: %v", a.home.backgroundOpacity)
	}
	if a.appBackgroundActive() {
		t.Fatal("0% opacity still paints the app background")
	}
	if !textPresent(tt, Tf("%s 0%%", T("不透明度"))) {
		t.Fatalf("opacity label did not follow the keyboard: %q", tt.Texts())
	}
	prefs, ok = loadNativePreferences(a.prefsPath)
	if !ok || prefs.HomeBackgroundOpacity == nil || *prefs.HomeBackgroundOpacity != 0 {
		t.Fatalf("persisted opacity after Home = %+v, want 0", prefs.HomeBackgroundOpacity)
	}
}

// scrollToBackgroundSliders scrolls the appearance detail pane until the three
// Home Background sliders show and returns their bounds from top to bottom.
func scrollToBackgroundSliders(t *testing.T, tt *ui.Tester) []ui.Rect {
	t.Helper()
	for step := 0; step <= 8; step++ {
		if step > 0 {
			tt.Scroll(ui.Point{X: 700, Y: 500}, 0, 200)
		}
		var rects []ui.Rect
		for _, n := range tt.AccessAll() {
			if n.Role != ui.RoleSlider {
				continue
			}
			if r := n.Bounds; r.H > 0 && r.Y >= 0 && r.Y+r.H <= 760 {
				rects = append(rects, r)
			}
		}
		if len(rects) >= 3 {
			sort.Slice(rects, func(i, j int) bool { return rects[i].Y < rects[j].Y })
			return rects[:3]
		}
	}
	t.Fatalf("background sliders not visible: %q", tt.Texts())
	return nil
}

func sliderPoint(r ui.Rect, fraction float64) ui.Point {
	return ui.Point{X: r.X + 10 + (r.W-20)*float32(fraction), Y: r.Y + r.H/2}
}

// TestAppearanceBackgroundPreviewClipsToCardWidth pins the Home Background
// thumbnail to the card's usable width. A wide picture used to paint with its
// intrinsic width from the card's left edge to the window edge, covering the
// controls below it, while portrait and tiny pictures only took their own
// width. The clipped cover thumbnail fills the card's width at every aspect.
func TestAppearanceBackgroundPreviewClipsToCardWidth(t *testing.T) {
	for _, windowW := range []float32{860, 1180} {
		t.Run(strconv.Itoa(int(windowW)), func(t *testing.T) {
			var widths []float32
			for _, tc := range []struct {
				name string
				w, h int
			}{
				{"wide", 2600, 200},
				{"portrait", 200, 2600},
				{"tiny", 40, 30},
			} {
				width, right, saveRight := appearanceBackgroundPreview(t, windowW, tc.name, tc.w, tc.h)
				t.Logf("window %.0f %s preview width=%.1f right=%.1f saveRight=%.1f", windowW, tc.name, width, right, saveRight)
				if right > saveRight+1 {
					t.Fatalf("window %.0f %s preview right %.1f overflows the card's right padding (save button right %.1f)", windowW, tc.name, right, saveRight)
				}
				widths = append(widths, width)
			}
			for i := 1; i < len(widths); i++ {
				if math.Abs(float64(widths[i]-widths[0])) > 1 {
					t.Fatalf("window %.0f preview widths differ by aspect ratio: %v", windowW, widths)
				}
			}
		})
	}
}

// appearanceBackgroundPreview scrolls the appearance page to the Home
// Background card and returns the thumbnail's width and right edge together
// with the right edge of the card's save button (the same right padding line).
func appearanceBackgroundPreview(t *testing.T, windowW float32, name string, w, h int) (width, right, saveRight float32) {
	t.Helper()
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "home-appearance"
	a.home.backgroundImage = reviewImage(t, w, h, color.RGBA{R: 255, G: 0, B: 255, A: 255})
	a.home.backgroundScope = "home"
	a.home.backgroundOpacity = 1

	tt := newTestWindow(t, a.view, windowW, 760)
	defer tt.Close()
	if _, ok := tt.Find("首页背景"); !ok {
		t.Fatalf("%s: appearance page missing background card: %q", name, tt.Texts())
	}
	preview, ok := tt.Find("图片")
	if !ok {
		t.Fatalf("%s: background preview missing: %q", name, tt.Texts())
	}
	save, ok := tt.Find("保存首页外观")
	if !ok {
		t.Fatalf("%s: background card save button missing: %q", name, tt.Texts())
	}
	// The picture paints inside the preview, and nothing of it reaches past the
	// card's right padding line.
	centerY := int(preview.Y + preview.H/2)
	img := tt.Image()
	center := img.RGBAAt(int(preview.X+preview.W/2), centerY)
	if center.R < 230 || center.G > 25 || center.B < 230 {
		t.Fatalf("%s: preview center is (%d,%d,%d), want the magenta picture", name, center.R, center.G, center.B)
	}
	outside := img.RGBAAt(int(save.X+save.W)+6, centerY)
	if outside.R > 200 && outside.G < 60 && outside.B > 200 {
		t.Fatalf("%s: picture overflows the card past the padding line: (%d,%d,%d)", name, outside.R, outside.G, outside.B)
	}
	return preview.W, preview.X + preview.W, save.X + save.W
}

func TestSettingsRuntimePageShowsLaunchTimeSelection(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mothx-native-test")
	t.Setenv("MOTHX_BIN", bin)
	abs, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}

	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "system"
	a.settingsTab = "runtime"

	tt := newTestWindow(t, a.view, 860, 760)
	for _, want := range []string{"解析的运行时", "解析来源", "MOTHX_BIN", abs, "选择 mothx 二进制"} {
		if !textPresent(tt, want) {
			t.Fatalf("runtime page missing %q; texts = %q", want, tt.Texts())
		}
	}
}

func TestSettingsAboutPageShowsVersionConnectionAndFeatureCount(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.conn = connReady
	a.setFeatures(map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageStats":               false,
	})
	a.settingsOpen = true
	a.settingsCategory = "system"
	a.settingsTab = "about"

	tt := newTestWindow(t, a.view, 860, 760)
	for _, want := range []string{a.version(), "已连接", "可用能力数"} {
		if !textPresent(tt, want) {
			t.Fatalf("about page missing %q; texts = %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("2"); !ok {
		t.Fatalf("about page feature count should be 2; texts = %q", tt.Texts())
	}
}

func TestSettingsBackRestoresChatShellAndState(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"
	a.currentSession = "s1"
	a.currentTitle = "保留的会话"
	a.messages = []*chatMessage{{ID: "m1", Kind: messageAssistant, Text: "会话内容仍然保留", Done: true}}
	a.messageIndex = map[string]*chatMessage{"m1": a.messages[0]}

	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("返回对话") {
		t.Fatalf("settings page missing back control: %q", tt.Texts())
	}
	if err := tt.Click("返回对话"); err != nil {
		t.Fatalf("click back control: %v", err)
	}
	if a.settingsOpen {
		t.Fatal("back control did not leave the settings page")
	}
	if a.currentSession != "s1" || a.currentTitle != "保留的会话" || len(a.messages) != 1 {
		t.Fatalf("chat state lost: session=%q title=%q messages=%d", a.currentSession, a.currentTitle, len(a.messages))
	}

	repaintAll()
	tt.Frame()
	if tt.HasText("返回对话") {
		t.Fatalf("settings header still rendered after returning: %q", tt.Texts())
	}
	for _, want := range []string{"新会话", "会话内容仍然保留"} {
		if !tt.HasText(want) {
			t.Fatalf("chat shell missing %q; texts = %q", want, tt.Texts())
		}
	}
	// The send hint belongs to a fresh new-session draft, not to an opened
	// session that already has content.
	if tt.HasText("Enter 发送 · Shift + Enter 换行") {
		t.Fatalf("send hint leaked into an existing session: %q", tt.Texts())
	}
}

func TestSidebarNewChatLeavesSettingsPage(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"

	tt := newTestWindow(t, a.view, 1180, 760)
	if err := tt.Click("新会话"); err != nil {
		t.Fatalf("click sidebar new chat: %v", err)
	}
	if a.settingsOpen {
		t.Fatal("sidebar new chat did not return to the chat workspace")
	}
}

func TestEnglishSettingsPagesRenderTranslatedState(t *testing.T) {
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	SetLocale("en")
	a.themeSet = true
	a.settingsOpen = true
	a.setFeatures(map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageKnowledgeBases":      true,
		"manageSkills":              true,
		"manageSkillHub":            true,
		"manageExperts":             true,
		"manageEnv":                 true,
		"manageChannels":            true,
		"manageMcp":                 true,
		"manageMemory":              true,
		"manageCron":                true,
		"manageServeConfig":         true,
		"manageStats":               true,
	})
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"
	tt := newTestWindow(t, a.view, 1180, 900)
	for _, want := range []string{"Appearance", "Theme", "System", "Dark", "Light", "Home & background", "Fonts and scaling"} {
		if !textPresent(tt, want) {
			t.Fatalf("english appearance missing %q: %q", want, tt.Texts())
		}
	}
	for _, tab := range []struct{ id, control string }{
		{"fonts", "Automatic 4K scaling"},
		{"home-appearance", "Home Logo"},
	} {
		a.setSettingsTab(tab.id)
		repaintAll()
		tt.Frame()
		if !textPresent(tt, tab.control) {
			t.Fatalf("English %s missing %q: %q", tab.id, tab.control, tt.Texts())
		}
	}
	a.settingsCategory = "system"
	a.settingsTab = "runtime"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"Resolved runtime", "Resolution source", "Main-process diagnostics", "Run diagnostics"} {
		if !textPresent(tt, want) {
			t.Fatalf("english runtime missing %q: %q", want, tt.Texts())
		}
	}
	a.settingsTab = "about"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"About & credits", "Runtime binary", "Platform"} {
		if !textPresent(tt, want) {
			t.Fatalf("english about missing %q: %q", want, tt.Texts())
		}
	}
	// Section and category labels are part of the persistent settings rail, so
	// they must stay translated on every page, not only in the initial shell.
	a.settingsCategory = "agent"
	a.settingsTab = "application"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"Agent", "Application", "Provider", "Knowledge bases", "Skills", "SkillHub", "Expert teams"} {
		if !textPresent(tt, want) {
			t.Fatalf("english agent settings missing %q: %q", want, tt.Texts())
		}
	}
	a.settingsCategory = "integrations"
	a.settingsTab = "channels"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"Integrations", "Channels", "MCP", "Memory", "Channel artifacts", "Save artifact settings"} {
		if !textPresent(tt, want) {
			t.Fatalf("english integration settings missing %q: %q", want, tt.Texts())
		}
	}
	a.settingsCategory = "automation"
	a.settingsTab = "cron"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"Automation", "Scheduled tasks"} {
		if !textPresent(tt, want) {
			t.Fatalf("english automation settings missing %q: %q", want, tt.Texts())
		}
	}
	a.settingsCategory = "system"
	a.settingsTab = "stats"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"System", "Services", "Runtime", "Statistics", "About", "Usage statistics"} {
		if !textPresent(tt, want) {
			t.Fatalf("english system settings missing %q: %q", want, tt.Texts())
		}
	}
	a.settingsTab = "runtime"
	repaintAll()
	tt.Frame()
	for _, want := range []string{"Restart connection", "Connection"} {
		if !textPresent(tt, want) {
			t.Fatalf("english runtime actions missing %q: %q", want, tt.Texts())
		}
	}
}

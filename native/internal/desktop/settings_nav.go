package desktop

import (
	"github.com/oschina/mothx/native/internal/kit"
	"os"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsSection is one leaf of the settings navigation tree. Feature is the
// ACP capability key that must be advertised for the section to be selectable;
// empty Feature means the page is rendered locally without calling ACP.
type settingsSection struct {
	ID          string
	Label       string
	Description string
	Icon        *ui.SVG
	Feature     string
}

// settingsCategory groups related sections in the left-most rail.
type settingsCategory struct {
	ID       string
	Label    string
	Icon     *ui.SVG
	Sections []settingsSection
}

// managedServiceName returns a stable ACP service path for the section, used in
// the capability-aware placeholder so users know which backend owns the panel.
func (s settingsSection) managedServiceName() string {
	switch s.ID {
	case "knowledge":
		return "mothx/manage/knowledge-bases"
	default:
		return "mothx/manage/" + s.ID
	}
}

// settingsCategories mirrors the desktop/core/settings-nav.ts information
// architecture while keeping the native palette and typography.
func settingsCategories() []settingsCategory {
	return []settingsCategory{
		{
			ID: "appearance", Label: "外观", Icon: iconSun,
			Sections: []settingsSection{
				{ID: "appearance", Label: "主题与语言", Description: "选择界面语言和主题模式", Icon: iconSun},
				{ID: "fonts", Label: "字体与缩放", Description: "界面字号同时缩放控件。聊天字号单独应用于消息正文和输入框。", Icon: iconSettings},
				{ID: "home-appearance", Label: "首页与背景", Description: "自定义首页 Logo 和背景图片", Icon: iconImage},
			},
		},
		{
			ID: "agent", Label: "Agent", Icon: iconCpu,
			Sections: []settingsSection{
				{ID: "providers", Label: "供应商", Description: "模型供应商与连接配置", Icon: iconCpu, Feature: "manageProviders"},
				{ID: "application", Label: "应用", Description: "全局应用设置与默认行为", Icon: iconSettings, Feature: "manageApplicationSettings"},
				{ID: "knowledge", Label: "知识库", Description: "知识库索引与 MCP 接入", Icon: iconBook, Feature: "manageKnowledgeBases"},
				{ID: "skills", Label: "技能", Description: "本地与全局技能开关", Icon: iconSpark, Feature: "manageSkills"},
				{ID: "skillhub", Label: "SkillHub", Description: "技能市场与订阅", Icon: iconShop, Feature: "manageSkillHub"},
				{ID: "experts", Label: "主角团", Description: "主角团与成员绑定", Icon: iconUsers, Feature: "manageExperts"},
				{ID: "env", Label: "环境变量", Description: "持久化环境变量", Icon: iconTerminal, Feature: "manageEnv"},
			},
		},
		{
			ID: "integrations", Label: "集成", Icon: iconGlobe,
			Sections: []settingsSection{
				{ID: "channels", Label: "消息通道", Description: "微信、飞书、QQ 消息通道", Icon: iconGlobe, Feature: "manageChannels"},
				{ID: "mcp", Label: "MCP", Description: "MCP 服务器配置", Icon: iconGlobe, Feature: "manageMcp"},
				{ID: "memory", Label: "记忆", Description: "全局记忆文本", Icon: iconBook, Feature: "manageMemory"},
			},
		},
		{
			ID: "automation", Label: "自动化", Icon: iconClock,
			Sections: []settingsSection{
				{ID: "cron", Label: "定时任务", Description: "Cron 任务与计划执行", Icon: iconClock, Feature: "manageCron"},
			},
		},
		{
			ID: "system", Label: "系统", Icon: iconServer,
			Sections: []settingsSection{
				{ID: "serve", Label: "服务", Description: "mothx serve 监听与接口配置", Icon: iconServer, Feature: "manageServeConfig"},
				{ID: "runtime", Label: "运行时", Description: "当前 Native 可执行文件解析状态", Icon: iconRefresh},
				{ID: "stats", Label: "统计", Description: "使用统计与指标", Icon: iconList, Feature: "manageStats"},
				{ID: "about", Label: "关于", Description: "版本与 ACP 连接信息", Icon: iconDoc},
			},
		},
	}
}

func (a *nativeApp) settingsCategoryByID(id string) (settingsCategory, bool) {
	for _, cat := range settingsCategories() {
		if cat.ID == id {
			return cat, true
		}
	}
	return settingsCategory{}, false
}

func (a *nativeApp) settingsSectionByID(id string) (settingsSection, bool) {
	for _, cat := range settingsCategories() {
		for _, sec := range cat.Sections {
			if sec.ID == id {
				return sec, true
			}
		}
	}
	return settingsSection{}, false
}

// sectionEnabled reports whether a section is currently selectable. Local pages
// are always enabled; managed tabs require their advertised ACP feature.
// SkillHub spans two feature keys: configuration is manageSkillHub, while the
// session-bound market catalogue is manageSkillHubCatalog. Either projection
// makes the section useful, so the panel renders the available half without
// pretending the other capability exists.
func (a *nativeApp) sectionEnabled(sec settingsSection) bool {
	if sec.ID == "skillhub" {
		return a.featureEnabled("manageSkillHub") || a.featureEnabled("manageSkillHubCatalog")
	}
	if sec.ID == "providers" {
		// Desktop keeps the Providers tab available in degraded runtimes that
		// expose manageSettings; the panel then offers test/default/set-key
		// without the full provider editor.
		return a.featureEnabled("manageProviders") || a.featureEnabled("manageSettings")
	}
	if sec.Feature == "" {
		return true
	}
	return a.featureEnabled(sec.Feature)
}

func (a *nativeApp) enabledSections(cat settingsCategory) []settingsSection {
	out := make([]settingsSection, 0, len(cat.Sections))
	for _, sec := range cat.Sections {
		if a.sectionEnabled(sec) {
			out = append(out, sec)
		}
	}
	return out
}

// settingsCategoryIndex returns the rail position of a category, -1 when it
// is not a known category.
func settingsCategoryIndex(id string) int {
	for i, cat := range settingsCategories() {
		if cat.ID == id {
			return i
		}
	}
	return -1
}

// settingsSectionIndex returns the position of id in cat's visible section
// list, the same order the section rail draws.
func settingsSectionIndex(a *nativeApp, cat settingsCategory, id string) int {
	for i, sec := range a.enabledSections(cat) {
		if sec.ID == id {
			return i
		}
	}
	return -1
}

// settingsMarkerY is the top of a rail row at index, in DIPs.
func settingsMarkerY(index int) float32 {
	if index < 0 {
		return 0
	}
	return float32(index) * (settingsNavRowHeight + settingsNavRowGap)
}

// settingsCategoryMarkerTarget is the pill position for the active category.
func (a *nativeApp) settingsCategoryMarkerTarget() float32 {
	return settingsMarkerY(settingsCategoryIndex(a.settingsCategory))
}

// settingsSectionMarkerTarget is the pill position for the active section.
func (a *nativeApp) settingsSectionMarkerTarget() float32 {
	cat, ok := a.settingsCategoryByID(a.settingsCategory)
	if !ok {
		return 0
	}
	return settingsMarkerY(settingsSectionIndex(a, cat, a.settingsTab))
}

// ensureSettingsTabVisible falls back to the first visible section of the
// current category when the selected tab is hidden by capability gating. It
// never issues an ACP call.
func (a *nativeApp) ensureSettingsTabVisible() {
	cat, ok := a.settingsCategoryByID(a.settingsCategory)
	if !ok {
		cat = settingsCategories()[0]
		a.settingsCategory = cat.ID
	}
	enabled := a.enabledSections(cat)
	if len(enabled) == 0 {
		// Appearance is always visible; use it as a safe fallback.
		cat = settingsCategories()[0]
		a.settingsCategory = cat.ID
		enabled = cat.Sections
	}
	for _, sec := range enabled {
		if sec.ID == a.settingsTab {
			return
		}
	}
	previousTab := a.settingsTab
	a.settingsTab = enabled[0].ID
	if previousTab == "providers" && a.settingsTab != "providers" {
		a.invalidateProviderPanel()
	}
	if previousTab == "knowledge" && a.settingsTab != "knowledge" {
		a.invalidateKnowledgePanel()
	}
	if previousTab == "mcp" && a.settingsTab != "mcp" {
		a.invalidateMCPPanel()
	}
	if previousTab == "skills" && a.settingsTab != "skills" {
		a.invalidateSkillsPanel()
	}
	if previousTab == "skillhub" && a.settingsTab != "skillhub" {
		a.invalidateSkillHubPanel()
	}
	if previousTab == "experts" && a.settingsTab != "experts" {
		a.invalidateExpertsPanel()
	}
	if previousTab == "env" && a.settingsTab != "env" {
		a.invalidateEnvPanel()
	}
	if previousTab == "stats" && a.settingsTab != "stats" {
		a.invalidateStatsPanel()
	}
	if previousTab == "memory" && a.settingsTab != "memory" {
		a.invalidateMemoryPanel()
	}
	if previousTab == "cron" && a.settingsTab != "cron" {
		a.invalidateCronPanel()
	}
	if previousTab == "channels" && a.settingsTab != "channels" {
		a.invalidateChannelsPanel()
	}
	if previousTab == "serve" && a.settingsTab != "serve" {
		a.invalidateServePanel()
	}
}

func (a *nativeApp) setSettingsCategory(id string) {
	cat, ok := a.settingsCategoryByID(id)
	if !ok {
		return
	}
	if a.settingsTab == "providers" {
		a.invalidateProviderPanel()
	}
	if a.settingsTab == "knowledge" {
		a.invalidateKnowledgePanel()
	}
	if a.settingsTab == "mcp" {
		a.invalidateMCPPanel()
	}
	if a.settingsTab == "skills" {
		a.invalidateSkillsPanel()
	}
	if a.settingsTab == "skillhub" {
		a.invalidateSkillHubPanel()
	}
	if a.settingsTab == "experts" {
		a.invalidateExpertsPanel()
	}
	if a.settingsTab == "env" {
		a.invalidateEnvPanel()
	}
	if a.settingsTab == "stats" {
		a.invalidateStatsPanel()
	}
	if a.settingsTab == "memory" {
		a.invalidateMemoryPanel()
	}
	if a.settingsTab == "cron" {
		a.invalidateCronPanel()
	}
	if a.settingsTab == "channels" {
		a.invalidateChannelsPanel()
	}
	if a.settingsTab == "serve" {
		a.invalidateServePanel()
	}
	a.settingsCategory = cat.ID
	a.settingsTab = ""
	a.ensureSettingsTabVisible()
	a.maybeLoadActiveSettingsTab()
}

func (a *nativeApp) setSettingsTab(id string) {
	sec, ok := a.settingsSectionByID(id)
	if !ok || !a.sectionEnabled(sec) {
		return
	}
	if a.settingsTab == "providers" && id != "providers" {
		a.invalidateProviderPanel()
	}
	if a.settingsTab == "knowledge" && id != "knowledge" {
		a.invalidateKnowledgePanel()
	}
	if a.settingsTab == "mcp" && id != "mcp" {
		a.invalidateMCPPanel()
	}
	if a.settingsTab == "skills" && id != "skills" {
		a.invalidateSkillsPanel()
	}
	if a.settingsTab == "skillhub" && id != "skillhub" {
		a.invalidateSkillHubPanel()
	}
	if a.settingsTab == "experts" && id != "experts" {
		a.invalidateExpertsPanel()
	}
	if a.settingsTab == "env" && id != "env" {
		a.invalidateEnvPanel()
	}
	if a.settingsTab == "stats" && id != "stats" {
		a.invalidateStatsPanel()
	}
	if a.settingsTab == "memory" && id != "memory" {
		a.invalidateMemoryPanel()
	}
	if a.settingsTab == "cron" && id != "cron" {
		a.invalidateCronPanel()
	}
	if a.settingsTab == "channels" && id != "channels" {
		a.invalidateChannelsPanel()
	}
	if a.settingsTab == "serve" && id != "serve" {
		a.invalidateServePanel()
	}
	for _, cat := range settingsCategories() {
		for _, s := range cat.Sections {
			if s.ID == id {
				a.settingsCategory = cat.ID
				a.settingsTab = id
				a.maybeLoadActiveSettingsTab()
				return
			}
		}
	}
}

func (a *nativeApp) openSettingsTab(tabID string) {
	a.settingsOpen = true
	a.setSettingsTab(tabID)
	a.ensureSettingsTabVisible()
	a.maybeLoadActiveSettingsTab()
}

// panelVisible reports whether a managed panel is currently mounted, either
// through Settings or through the dedicated main view for that feature.
func (a *nativeApp) panelVisible(page, tab string) bool {
	return (a.settingsOpen && a.settingsTab == tab) || (a.page == page)
}

// activeSettingsSection returns the currently selected section after applying
// capability fallback. It is safe to call from the UI thread.
func (a *nativeApp) activeSettingsSection() settingsSection {
	a.ensureSettingsTabVisible()
	sec, _ := a.settingsSectionByID(a.settingsTab)
	return sec
}

// maybeLoadActiveSettingsTab starts loading the active managed tab. It only
// issues ACP calls for sections whose feature is advertised.
func (a *nativeApp) maybeLoadActiveSettingsTab() {
	if !a.settingsOpen {
		return
	}
	sec := a.activeSettingsSection()
	if !a.sectionEnabled(sec) {
		return
	}
	switch sec.ID {
	case "application":
		if a.settingsView != nil || a.settingsLoading {
			return
		}
		seq := atomic.AddInt64(&a.settingsSeq, 1)
		a.settingsLoading = true
		a.settingsErr = ""
		a.settingsForm = newApplicationSettingsForm()
		go a.loadApplicationSettings(seq)
	case "providers":
		if a.providers.Loaded || a.providers.Loading {
			return
		}
		a.startProviderPanelLoad()
	case "knowledge":
		if a.knowledge.Loaded || a.knowledge.Loading {
			return
		}
		a.startKnowledgePanelLoad()
	case "mcp":
		if a.mcp.Loaded || a.mcp.Loading {
			return
		}
		a.startMCPPanelLoad()
	case "skills":
		if a.skills.Loaded || a.skills.Loading {
			return
		}
		a.startSkillsPanelLoad()
	case "skillhub":
		a.startSkillHubPanelLoad()
	case "experts":
		if a.experts.Loaded || a.experts.Loading {
			return
		}
		a.startExpertsPanelLoad()
	case "env":
		if a.env.Loaded || a.env.Loading {
			return
		}
		a.startEnvPanelLoad()
	case "stats":
		if a.stats.Loaded || a.stats.Loading {
			return
		}
		a.startStatsPanelLoad()
	case "memory":
		if a.memory.Loaded || a.memory.Loading {
			return
		}
		a.startMemoryPanelLoad()
	case "cron":
		if a.cron.Loaded || a.cron.Loading {
			return
		}
		a.startCronPanelLoad()
	case "channels":
		if a.channels.Loaded || a.channels.Loading {
			return
		}
		a.startChannelsPanelLoad()
	case "serve":
		if a.serve.Loaded || a.serve.Loading {
			return
		}
		a.startServePanelLoad()
	}
}

func (a *nativeApp) openSettings() {
	if a.settingsOpen {
		return
	}
	a.historyOpen = false
	a.history = false
	a.invalidateHistoryPanel()
	a.closeSubagentPanel()
	a.closeWorktreePanel()
	a.settingsOpen = true
	a.settingsCategory = "agent"
	a.settingsTab = "providers"
	a.settingsErr = ""
	a.settingsStatus = ""
	a.settingsView = nil
	a.settingsSaving = false
	a.settingsLoading = false
	a.settingsSecurityOpen = false
	a.settingsToolsOpen = false
	a.settingsContextOpen = false
	a.settingsOtherOpen = false
	a.ensureSettingsTabVisible()
	a.maybeLoadActiveSettingsTab()
}

func (a *nativeApp) closeSettings() {
	a.settingsOpen = false
	a.settingsLoading = false
	a.settingsSaving = false
	atomic.AddInt64(&a.settingsSeq, 1)
	a.invalidateProviderPanel()
	a.invalidateKnowledgePanel()
	a.invalidateMCPPanel()
	a.invalidateSkillsPanel()
	a.invalidateSkillHubPanel()
	a.invalidateExpertsPanel()
	a.invalidateEnvPanel()
	a.invalidateStatsPanel()
	a.invalidateMemoryPanel()
	a.invalidateCronPanel()
	a.invalidateChannelsPanel()
	a.invalidateServePanel()
	switch a.page {
	case "skills":
		a.startSkillsPanelLoad()
		a.startSkillHubPanelLoad()
	case "automation":
		a.startCronPanelLoad()
	case "library":
		a.startKnowledgePanelLoad()
	}
}

func (a *nativeApp) retryLoadSettings() {
	if !a.settingsOpen || a.settingsLoading {
		return
	}
	sec := a.activeSettingsSection()
	if sec.ID != "application" || !a.sectionEnabled(sec) {
		return
	}
	seq := atomic.AddInt64(&a.settingsSeq, 1)
	a.settingsLoading = true
	a.settingsErr = ""
	go a.loadApplicationSettings(seq)
}

// settingsPage renders the full Settings View inside the native content area.
// The primary chat sidebar stays visible so the user can return to chats from
// there; an explicit back control is also provided in the page header.
func (a *nativeApp) settingsPage(p palette) {
	right := float32(12)
	left := float32(18)
	if a.settingsPaneAnim == nil {
		a.settingsPaneAnim = ui.NewAnimated(1, settingsPaneAnimation)
	}
	a.ensureSettingsTabVisible()
	a.syncSettingsPaneTransition()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.T.Background)).Children(func() {
		a.settingsPageHeader(p, left, right)
		ui.Row().Style(style.Grow(1)).Children(func() {
			a.settingsCategoryRail(p)
			a.settingsSectionRail(p)
			a.settingsDetailPane(p)
		})
	})
}

func (a *nativeApp) settingsPageHeader(p palette, left, right float32) {
	ui.Row().Style(style.Height(52), style.Padding(0, right, 0, left), style.Align(style.Center), style.Gap(10), style.BorderColor(p.T.Border), style.Background(p.T.Background), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		btn := ui.ButtonBase().Key("settings-back").Style(style.Height(30), style.Padding(6, 10), style.Radius(8), style.Gap(6), style.Align(style.Center), style.Background(p.Chip), style.BorderWidth(1), style.BorderColor(p.T.Border))
		btn.Style(style.Hover(style.Background(p.Hover)))
		btn.Children(func() {
			ui.Icon(iconArrowLeft).Style(style.FontSize(14), style.TextColor(p.T.TextMuted))
			ui.Text(T("返回对话")).Style(style.FontSize(12), style.TextColor(p.T.Text))
		})
		btn.Label(T("返回对话")).Tooltip(T("返回当前对话"))
		btn.OnClick(func() {
			a.closeSettings()

			a.repaint()
		})
		ui.Icon(iconSettings).Style(style.FontSize(16), style.TextColor(p.T.Accent))
		ui.Text(T("应用设置")).Style(style.FontSize(14), style.FontWeight(650), style.TextColor(p.T.Text), style.Grow(1))
	})
}

// settingsSelectionPill draws the sliding active-row highlight behind a
// rail's buttons. The marker follows index changes on a spring, so selecting
// another category or section reads as one continuous move instead of two
// rows swapping backgrounds.
func (a *nativeApp) settingsSelectionPill(p palette, marker *ui.Animated, index int) {
	if marker == nil || index < 0 {
		return
	}
	if target := settingsMarkerY(index); marker.Target() != target {
		marker.Set(target)
	}
	ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(settingsNavRowHeight), style.Radius(8), style.Background(p.Active), style.ZIndex(-1)).
		Style(style.Dynamic(func() style.Attr { return style.Top(marker.Get()) }))
}

func (a *nativeApp) settingsCategoryRail(p palette) {
	a.ensureSettingsTabVisible()
	currentCat, _ := a.settingsCategoryByID(a.settingsCategory)
	activeIndex := settingsCategoryIndex(currentCat.ID)
	if a.settingsCategoryMarker == nil {
		a.settingsCategoryMarker = ui.NewAnimated(settingsMarkerY(activeIndex), settingsSelectionAnimation)
	}
	ui.Column().Style(style.Width(130), style.Height(style.Fill), style.Background(p.Sidebar), style.BorderColor(p.T.Border), style.Padding(8, 6), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		a.settingsRailHeader(p, "分类")
		ui.Column().Style(style.Gap(settingsNavRowGap)).Children(func() {
			a.settingsSelectionPill(p, a.settingsCategoryMarker, activeIndex)
			for i, entry := range settingsCategories() {
				entry := entry
				a.settingsNavButton(p, "settings-cat:"+entry.ID, entry.Label, entry.Icon, entry.ID == currentCat.ID, a.settingsCategoryMarker, i, func() {
					a.setSettingsCategory(entry.ID)
				})
			}
		})
	})
}

func (a *nativeApp) settingsSectionRail(p palette) {
	currentCat, _ := a.settingsCategoryByID(a.settingsCategory)
	active := a.activeSettingsSection()
	activeIndex := settingsSectionIndex(a, currentCat, active.ID)
	if a.settingsSectionMarker == nil {
		a.settingsSectionMarker = ui.NewAnimated(settingsMarkerY(activeIndex), settingsSelectionAnimation)
	}
	ui.Column().Style(style.Width(150), style.Height(style.Fill), style.Background(p.Canvas), style.BorderColor(p.T.Border), style.Padding(8, 6), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		a.settingsRailHeader(p, "条目")
		ui.Column().Style(style.Gap(settingsNavRowGap), style.Dynamic(func() style.Attr {
			// A new category replaces the whole list. Fade and slide it in with
			// the same curve as the detail pane; a section change within one
			// category leaves the list alone.
			t := float32(1)
			if a.settingsCategoryChanged && a.settingsPaneAnim != nil {
				t = a.settingsPaneAnim.Get()
			}
			return style.Of(style.Opacity(0.70+0.30*t), style.Y(settingsPaneSlide*float32(a.settingsPaneDir)*(1-t)))
		})).Children(func() {
			a.settingsSelectionPill(p, a.settingsSectionMarker, activeIndex)
			for i, sec := range a.enabledSections(currentCat) {
				sec := sec
				a.settingsNavButton(p, "settings-sec:"+sec.ID, sec.Label, sec.Icon, sec.ID == active.ID, a.settingsSectionMarker, i, func() {
					a.setSettingsTab(sec.ID)
				})
			}
		})
	})
}

func (a *nativeApp) settingsRailHeader(p palette, title string) {
	ui.Text(T(title)).Style(style.FontSize(10), style.FontWeight(700), style.LetterSpacing(0.5), style.TextColor(p.T.TextMuted), style.Padding(6, 4, 8, 4))
}

// settingsMarkerPull is how strongly the sliding pill marks a row: 1 while it
// rests on the row, fading to 0 one row away, so the accent text and the pill
// travel together rather than switching in one frame.
func settingsMarkerPull(markerY, rowY float32) float32 {
	d := markerY - rowY
	if d < 0 {
		d = -d
	}
	pull := 1 - d/(settingsNavRowHeight+settingsNavRowGap)
	if pull < 0 {
		return 0
	}
	if pull > 1 {
		return 1
	}
	return pull
}

func (a *nativeApp) settingsNavButton(p palette, key, label string, icon *ui.SVG, active bool, marker *ui.Animated, index int, action func()) {
	// 扁平导航行（沿用旧版参考设计）：无边框、无卡片底、无渐变条与图标芯片；
	// 激活态由滑动的 pill 提供，图标与文字随 pill 的远近渐变强调色，悬停只换底色。
	b := ui.ButtonBase().Key(key).Style(style.Height(settingsNavRowHeight), style.Padding(5, 7), style.Radius(8), style.Gap(6), style.Align(style.Center), style.Justify(style.Start))
	if !active {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		rowY := settingsMarkerY(index)
		color := func(base style.Color) style.Attr {
			if marker == nil {
				if active {
					return style.TextColor(p.T.Accent)
				}
				return style.TextColor(base)
			}
			return style.Dynamic(func() style.Attr {
				return style.TextColor(base.Mix(p.T.Accent, settingsMarkerPull(marker.Get(), rowY)))
			})
		}
		ui.Icon(icon).Style(style.FontSize(15), color(p.T.TextMuted))
		ui.Text(T(label)).Style(style.FontSize(11.5), style.SingleLine(true), style.Grow(1), color(p.T.Text))
	})
	b.Label(T(label)).Tooltip(T(label))
	b.OnClick(func() {
		action()

		a.repaint()
	})
}

// knownRowDirection is rowDirection with unknown rows (-1) measuring as no
// direction.
func knownRowDirection(from, to int) int {
	if from < 0 || to < 0 {
		return 0
	}
	return rowDirection(from, to)
}

// syncSettingsPaneTransition records the direction of a category or section
// change in the frame it happens, before the detail pane is built.
func (a *nativeApp) syncSettingsPaneTransition() {
	sec := a.activeSettingsSection()
	key := a.settingsCategory + "/" + sec.ID
	if key == a.settingsPaneKey {
		return
	}
	had := a.settingsPaneKey != ""
	dir := 0
	categoryChanged := false
	if had {
		if a.settingsPaneCategory == a.settingsCategory {
			if cat, ok := a.settingsCategoryByID(a.settingsCategory); ok {
				dir = knownRowDirection(settingsSectionIndex(a, cat, a.settingsPaneSection), settingsSectionIndex(a, cat, sec.ID))
			}
		} else {
			categoryChanged = true
			dir = knownRowDirection(settingsCategoryIndex(a.settingsPaneCategory), settingsCategoryIndex(a.settingsCategory))
		}
	}
	a.settingsCategoryChanged = categoryChanged
	a.settingsPaneKey = key
	a.settingsPaneCategory = a.settingsCategory
	a.settingsPaneSection = sec.ID
	a.settingsPaneDir = dir
	if had && a.settingsPaneAnim != nil {
		a.settingsPaneAnim.Jump(0)
		a.settingsPaneAnim.Set(1)
	}
}

func (a *nativeApp) settingsDetailPane(p palette) {
	sec := a.activeSettingsSection()
	host := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Background(p.Canvas), style.Overflow(style.ClipY))
	host.Children(func() {
		pane := ui.Column().Key("settings-detail:"+a.settingsPaneKey).Style(
			style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
			style.Dynamic(func() style.Attr {
				t := a.settingsPaneAnim.Get()
				return style.Of(style.Opacity(0.90+0.10*t), style.Y(settingsPaneSlide*float32(a.settingsPaneDir)*(1-t)))
			}))
		pane.Children(func() {
			ui.Column().Style(style.Padding(16, 20, 14, 20), style.Gap(2), style.MaxWidth(860), style.Width(style.Percent(96)), style.Margin(0, style.AutoMargin)).Children(func() {
				ui.Text(T(sec.Label)).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.T.Text))
				ui.Text(T(sec.Description)).Style(style.FontSize(11.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.45))
			})
			if a.settingsScroll == nil {
				a.settingsScroll = ui.NewScrollState()
			}
			ui.ScrollView().TrackScroll(a.settingsScroll).Style(style.Grow(1)).Children(func() {
				ui.Column().Style(style.Padding(16, 20, 24, 20), style.Gap(18), style.MaxWidth(860), style.Width(style.Percent(96)), style.Margin(0, style.AutoMargin)).Children(func() {
					switch sec.ID {
					case "application":
						a.settingsApplicationPane(p)
					case "providers":
						a.settingsProvidersPane(p)
					case "knowledge":
						a.settingsKnowledgePane(p)
					case "mcp":
						a.settingsMCPPane(p)
					case "skills":
						a.settingsSkillsPane(p)
					case "skillhub":
						a.settingsSkillHubPane(p)
					case "experts":
						a.settingsExpertsPane(p)
					case "env":
						a.settingsEnvPane(p)
					case "stats":
						a.settingsStatsPane(p)
					case "memory":
						a.settingsMemoryPane(p)
					case "cron":
						a.settingsCronPane(p)
					case "channels":
						a.settingsChannelsPane(p)
					case "serve":
						a.settingsServePane(p)
					case "appearance":
						a.settingsThemePane(p)
					case "fonts":
						a.fontSettings(p)
					case "home-appearance":
						a.settingsHomeAppearancePane(p)
					case "runtime":
						a.settingsRuntimePane(p)
					case "about":
						a.settingsAboutPane(p)
					default:
						a.settingsManagedPane(p, sec)
					}
				})
			})
		})
	})
}

func (a *nativeApp) settingsManagedPane(p palette, sec settingsSection) {
	a.settingsCard(p, sec.Label, "该设置项由 ACP-backed 服务管理。", func() {
		ui.Column().Style(style.Gap(10)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(sec.Icon).Style(style.FontSize(18), style.TextColor(p.T.Accent))
				ui.Text(sec.managedServiceName()).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.T.Text))
			})
			if sec.Feature != "" {
				a.settingsRuntimeRow(p, "已公开的 ACP 能力", sec.Feature)
			}
			ui.Text(Tf("%s 面板将在后续迁移中实现。当前版本仅保持导航架构完整，不会调用该服务。", T(sec.Label))).
				Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.LineHeight(1.45))
		})
	})
}

// appearanceBackgroundSlider binds one of the Home Background sliders to its
// preference. kit.FloatSlider already writes the pointed value in its own
// OnChange; this helper only decides when to persist and rebuild the window.
// A repaint while the pointer is down destroys the window and with it the
// slider's pointer capture, so a drag used to stop at the value reached by the
// first frame. OnPress reports the press before the built-in value update and
// the release after it, so the release commits the value the pointer reached;
// keyboard and other unpressed changes commit at once. The value is persisted
// only when it actually changed.
func (a *nativeApp) appearanceBackgroundSlider(value *float64, lo, hi float64) ui.Element {
	last := *value
	held := false
	commit := func() {
		if *value == last {
			return
		}
		last = *value
		a.saveNativePreferences()
		a.repaint()
	}
	slider := kit.FloatSlider(value, lo, hi).Style(style.Width(180))
	slider.OnPress(func(down bool) {
		if down {
			held = true
			last = *value
			return
		}
		held = false
		commit()
	})
	slider.OnChange(func() {
		if held {
			// The slider redraws itself as the pointer drags; keeping the
			// window intact keeps the pointer capture until Release.
			return
		}
		commit()
	})
	return slider
}

func (a *nativeApp) settingsThemePane(p palette) {
	a.settingsCard(p, "语言", "切换 Native 界面语言；选择由 shell 保存，重启后保持。", func() {
		groupRows(p, func() {
			settingRow(p, iconGlobe, "界面语言", "", func() {
				ui.Row().Style(style.Gap(6)).Children(func() {
					a.appearanceLanguageButton(p, "appearance-lang-zh", "中文", "zh")
					a.appearanceLanguageButton(p, "appearance-lang-en", "English", "en")
				})
			})
		})
	})
	a.settingsCard(p, "主题", "跟随系统或固定深色/浅色；选择会写入本机 Native 外观偏好，重启后保持。", func() {
		groupRows(p, func() {
			settingRow(p, iconSun, "主题模式", "", func() {
				ui.Row().Style(style.Gap(6)).Children(func() {
					a.appearanceThemeModeButton(p, "appearance-system", "跟随系统", "system")
					a.appearanceThemeModeButton(p, "appearance-dark", "深色", "dark")
					a.appearanceThemeModeButton(p, "appearance-light", "浅色", "light")
				})
			})
		})
	})
	a.settingsCard(p, "实时预览", "随选择即时更新", func() {
		ui.Row().Style(style.Padding(14), style.Gap(14), style.Align(style.Center)).Children(func() {
			a.settingsLivePreview(p)
			ui.Column().Style(style.Gap(3), style.Grow(1)).Children(func() {
				ui.Text(T("实时预览")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.T.Text))
				ui.Text(T("随选择即时更新")).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.LineHeight(1.5))
			})
		})
	})
}

func (a *nativeApp) settingsHomeAppearancePane(p palette) {
	a.settingsCard(p, "首页 Logo", "使用自定义图片替换首页默认 MothX 标志。", func() {
		logoDesc := T("当前使用默认 MothX 标志。")
		if a.home.logoPath != "" {
			logoDesc = a.home.logoPath
		}
		groupRows(p,
			func() {
				settingRow(p, iconSpark, "显示首页 Logo", "", func() {
					kit.BoolSwitch(&a.home.logoVisible, "").Key("appearance-logo-visible")
				})
			},
			func() {
				settingRow(p, iconImage, "Logo 文件", logoDesc, func() {
					ui.Row().Style(style.Gap(6)).Children(func() {
						pillButton(p, "appearance-logo-choose", "选择图片…", func() { a.chooseHomeLogo() })
						if a.home.logoPath != "" {
							pillButton(p, "appearance-logo-clear", "恢复默认", func() { a.clearHomeLogo() })
						}
					})
				})
			},
		)
	})
	a.settingsCard(p, "首页背景", "背景图可作用于整个应用或仅新会话首页；作用范围与图片一起保存。", func() {
		if a.home.backgroundImage != nil {
			// The preview fills the card instead of taking the picture's intrinsic
			// width: a wide panorama used to paint past the card's right edge and
			// cover the controls below it. The clipping box owns the rounded border
			// and a fixed height; the image itself fills it in cover mode.
			ui.Column().Style(style.Padding(14, 14, 0, 14)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(96), style.Radius(10), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Overflow(style.Clip)).Children(func() {
					ui.Image(func() ui.ImageSource { return a.home.backgroundImage }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(T("图片"))
				})
			})
		}
		bgDesc := T("当前没有首页背景图。")
		if a.home.backgroundPath != "" {
			bgDesc = a.home.backgroundPath
		}
		groupRows(p,
			func() {
				settingRow(p, iconImage, "背景文件", bgDesc, func() {
					ui.Row().Style(style.Gap(6)).Children(func() {
						pillButton(p, "appearance-bg-choose", "选择背景…", func() { a.chooseHomeBackground() })
						if a.home.backgroundPath != "" {
							pillButton(p, "appearance-bg-clear", "移除背景", func() { a.clearHomeBackground() })
						}
					})
				})
			},
			func() {
				settingRow(p, iconSliders, "作用范围", "", func() {
					ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
						for _, option := range []struct{ label, value string }{
							{"整个应用", "app"}, {"仅首页", "home"},
						} {
							option := option
							a.appearanceChoiceButton(p, "bg-scope:"+option.value, option.label, a.home.backgroundScope == option.value, func() {
								a.home.backgroundScope = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
			func() {
				settingRow(p, iconSliders, Tf("%s %d%%", T("不透明度"), int(a.home.backgroundOpacity*100)), "", func() {
					a.appearanceBackgroundSlider(&a.home.backgroundOpacity, 0, 1)
				})
			},
			func() {
				settingRow(p, iconSun, Tf("%s %d%%", T("亮度"), int(a.home.backgroundBrightness*100)), "", func() {
					a.appearanceBackgroundSlider(&a.home.backgroundBrightness, 0, 2)
				})
			},
			func() {
				settingRow(p, iconCpu, Tf("%s %.1f", T("模糊"), a.home.backgroundBlur), "", func() {
					a.appearanceBackgroundSlider(&a.home.backgroundBlur, 0, 20)
				})
			},
			func() {
				settingRow(p, iconImage, "缩放", "", func() {
					ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
						for _, option := range []struct{ label, value string }{
							{"覆盖", "cover"}, {"完整显示", "contain"}, {"拉伸", "fill"}, {"原始尺寸", "scaledown"},
						} {
							option := option
							a.appearanceChoiceButton(p, "bg-fit:"+option.value, option.label, a.home.backgroundFit == option.value, func() {
								a.home.backgroundFit = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
			func() {
				settingRow(p, iconPin, "位置", "", func() {
					ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
						for _, option := range []struct{ label, value string }{
							{"居中", "center"}, {"顶部", "top"}, {"底部", "bottom"}, {"左侧", "left"}, {"右侧", "right"},
							{"左上", "topleft"}, {"右上", "topright"}, {"左下", "bottomleft"}, {"右下", "bottomright"},
						} {
							option := option
							a.appearanceChoiceButton(p, "bg-pos:"+option.value, option.label, a.home.backgroundPosition == option.value, func() {
								a.home.backgroundPosition = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
		)
		ui.Row().Style(style.Padding(12, 14), style.Justify(style.End)).Children(func() {
			darkButton(p, "appearance-save", "保存首页外观", func() {
				if err := a.saveNativePreferences(); err != nil {
					return
				}
				a.showToast("外观偏好已保存")
			})
		})
	})
}

// appearanceChoiceButton is a compact single-select control whose click action
// writes the underlying presentation field immediately.
func (a *nativeApp) appearanceChoiceButton(p palette, key, label string, active bool, action func()) {
	b := ui.ButtonBase().Key(key).Style(style.Height(28), style.Padding(0, 10), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Chip))
	if active {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if active {
			color = p.T.Accent
		}
		ui.Text(T(label)).Style(style.FontSize(10.5), style.TextColor(color))
	})
	b.Label(T(label))
	b.OnClick(func() {
		action()

		a.repaint()
	})
}

func (a *nativeApp) appearanceLanguageButton(p palette, key, label, locale string) {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 14), style.Radius(8), style.Gap(6), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Chip))
	if CurrentLocale() == locale {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if CurrentLocale() == locale {
			color = p.T.Accent
		}
		ui.Text(T(label)).Style(style.FontSize(12), style.TextColor(color))
	})
	b.Label(T(label)).Tooltip(T(label))
	b.OnClick(func() {
		if CurrentLocale() != locale {
			SetNativeLocale(locale)
			a.refreshTrayMenu()
			a.saveNativePreferences()

		}

		a.repaint()
	})
}

func (a *nativeApp) appearanceThemeModeButton(p palette, key, label, mode string) {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 14), style.Radius(8), style.Gap(6), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Chip))
	if a.themeMode == mode {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if a.themeMode == mode {
			color = p.T.Accent
		}
		ui.Text(T(label)).Style(style.FontSize(12), style.TextColor(color))
	})
	b.Label(T(label)).Tooltip(T(label))
	b.OnClick(func() {
		a.themeMode = mode
		a.themeSet = false
		if mode == "dark" {
			a.dark = true
		} else if mode == "light" {
			a.dark = false
		}
		a.saveNativePreferences()

		a.repaint()
	})
}

func (a *nativeApp) settingsRuntimeRow(p palette, label, value string) {
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Text(T(label)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
		if value != "" {
			ui.Text(T(value)).Style(style.FontSize(11.5), style.TextColor(p.T.Text)).Selectable()
		} else {
			ui.Text(T("未解析")).Style(style.FontSize(11.5), style.TextColor(p.T.TextMuted))
		}
	})
}

// chooseRuntimeBinary lets the shell persist a local runtime executable. It is
// client launch state only; validation is executable-bit/path existence and the
// actual Runtime decides whether the binary can serve ACP.
func (a *nativeApp) chooseRuntimeBinary() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: T("选择 mothx 可执行文件")})
		if err != nil || len(paths) == 0 {
			return
		}
		path := strings.TrimSpace(paths[0])
		info, statErr := os.Stat(path)
		if statErr != nil || info.IsDir() {
			a.dispatch(func() { a.showErrorToast("所选运行时不是可执行文件") })
			return
		}
		a.dispatch(func() {
			// Desktop rolls a failed binary switch back to the previous
			// runtime; remember it until the new child proves it can serve.
			a.binaryRollbackPrevious = getRuntimeBinaryPreference()
			a.binaryRollbackPending = true
			setRuntimeBinaryPreference(path, true)
			addDiagnostic("info", "runtime binary preference set: "+path)
			a.showToast("运行时已切换，正在重新连接")
			a.reconnectACP()
		})
	}()
}

package desktop

import (
	"os"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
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
				{ID: "appearance", Label: "外观", Description: "选择深色或浅色主题", Icon: iconSun},
			},
		},
		{
			ID: "agent", Label: "Agent", Icon: iconCpu,
			Sections: []settingsSection{
				{ID: "application", Label: "应用", Description: "全局应用设置与默认行为", Icon: iconSettings, Feature: "manageApplicationSettings"},
				{ID: "providers", Label: "供应商", Description: "模型供应商与连接配置", Icon: iconCpu, Feature: "manageProviders"},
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
				{ID: "channels", Label: "消息通道", Description: "微信、飞书等消息通道", Icon: iconGlobe, Feature: "manageChannels"},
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
	a.settingsTab = "application"
	a.settingsErr = ""
	a.settingsStatus = ""
	a.settingsView = nil
	a.settingsSaving = false
	a.settingsLoading = false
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
func (a *nativeApp) settingsPage(c *ui.Context, p palette) {
	right := float32(12)
	left := float32(18)
	ui.Column(c).Fill().Background(p.T.Background).Children(func() {
		a.settingsPageHeader(c, p, left, right)
		ui.Row(c).Grow(1).Children(func() {
			a.settingsCategoryRail(c, p)
			a.settingsSectionRail(c, p)
			a.settingsDetailPane(c, p)
		})
	})
}

func (a *nativeApp) settingsPageHeader(c *ui.Context, p palette, left, right float32) {
	ui.Row(c).Height(52).Padding(0, right, 0, left).AlignItems(ui.Center).Gap(10).
		BorderWidth(0, 0, 1, 0).BorderColor(p.T.Border).Background(p.T.Background).Children(func() {
		btn := ui.ButtonBase(c.Key("settings-back")).Height(30).Padding(6, 10).Radius(8).Gap(6).
			AlignItems(ui.Center).Background(p.Chip).Border(1, p.T.Border)
		if btn.Hovered() {
			btn.Background(p.Hover)
		}
		btn.Children(func() {
			ui.Icon(c, iconArrowLeft).FontSize(14).TextColor(p.T.TextMuted)
			ui.Text(c, T("返回对话")).FontSize(12).TextColor(p.T.Text)
		})
		btn.Label(T("返回对话")).Tooltip(T("返回当前对话"))
		if btn.Clicked() {
			a.closeSettings()
		}
		ui.Icon(c, iconSettings).FontSize(16).TextColor(p.T.Accent)
		ui.Text(c, T("应用设置")).FontSize(14).FontWeight(650).TextColor(p.T.Text).Grow(1)
	})
}

func (a *nativeApp) settingsCategoryRail(c *ui.Context, p palette) {
	a.ensureSettingsTabVisible()
	currentCat, _ := a.settingsCategoryByID(a.settingsCategory)
	ui.Column(c).Width(130).FillHeight().Background(p.Sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(p.T.Border).Padding(8, 6).Children(func() {
		a.settingsRailHeader(c, p, "分类")
		ui.Column(c).Gap(3).Children(func() {
			for _, entry := range settingsCategories() {
				entry := entry
				a.settingsNavButton(c, p, "settings-cat:"+entry.ID, entry.Label, entry.Icon, entry.ID == currentCat.ID, func() {
					a.setSettingsCategory(entry.ID)
				})
			}
		})
	})
}

func (a *nativeApp) settingsSectionRail(c *ui.Context, p palette) {
	currentCat, _ := a.settingsCategoryByID(a.settingsCategory)
	active := a.activeSettingsSection()
	ui.Column(c).Width(150).FillHeight().Background(p.Canvas).
		BorderWidth(0, 1, 0, 0).BorderColor(p.T.Border).Padding(8, 6).Children(func() {
		a.settingsRailHeader(c, p, "条目")
		ui.Column(c).Gap(3).Children(func() {
			for _, sec := range a.enabledSections(currentCat) {
				sec := sec
				a.settingsNavButton(c, p, "settings-sec:"+sec.ID, sec.Label, sec.Icon, sec.ID == active.ID, func() {
					a.setSettingsTab(sec.ID)
				})
			}
		})
	})
}

func (a *nativeApp) settingsRailHeader(c *ui.Context, p palette, title string) {
	ui.Text(c, T(title)).FontSize(10).FontWeight(700).LetterSpacing(0.5).
		TextColor(p.T.TextMuted).Padding(6, 4, 8, 4)
}

func (a *nativeApp) settingsNavButton(c *ui.Context, p palette, key, label string, icon *ui.SVG, active bool, action func()) {
	// 导航行按参考语言做成白色小卡片：非激活白底细边，激活为 Accent 淡染+描边。
	navBg := p.Composer
	if p.Dark {
		navBg = p.T.Surface
	}
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(5, 7).Radius(8).Gap(6).
		AlignItems(ui.Center).Justify(ui.Start).Background(navBg).Border(1, p.T.Border)
	if active {
		b.Background(p.Active)
		b.Border(1, p.T.Accent.Alpha(0.55))
	} else if b.Hovered() {
		b.Background(p.Hover)
		b.Border(1, p.T.Accent.Alpha(0.35))
	}
	b.Children(func() {
		color := p.T.TextMuted
		textColor := p.T.Text
		chip := p.Chip
		barFrom, barTo := p.T.Border.Alpha(0), p.T.Border.Alpha(0)
		if active {
			color = p.T.Accent
			textColor = p.T.Accent
			chip = p.Active
			barFrom, barTo = p.T.Accent, p.T.AccentHover
		}
		ui.Box(c).Width(3).Height(16).Radius(2).
			LinearGradient(ui.LinearGradient{From: barFrom, To: barTo, Angle: 180})
		ui.Box(c).Width(22).Height(22).Radius(7).Background(chip).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(12).TextColor(color)
		})
		ui.Text(c, T(label)).FontSize(11.5).TextColor(textColor).SingleLine().Grow(1)
	})
	b.Label(T(label)).Tooltip(T(label))
	if b.Clicked() {
		action()
	}
}

func (a *nativeApp) settingsDetailPane(c *ui.Context, p palette) {
	sec := a.activeSettingsSection()
	ui.Column(c).Grow(1).FillHeight().Background(p.Canvas).Children(func() {
		ui.Column(c).Padding(16, 20, 14, 20).Gap(2).MaxWidth(860).WidthPercent(96).Margin(0, ui.Auto).Children(func() {
			ui.Text(c, T(sec.Label)).FontSize(18).FontWeight(700).TextColor(p.T.Text)
			ui.Text(c, T(sec.Description)).FontSize(11.5).TextColor(p.T.TextMuted).LineHeight(1.45)
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(16, 20, 24, 20).Gap(18).MaxWidth(860).WidthPercent(96).Margin(0, ui.Auto).Children(func() {
				switch sec.ID {
				case "application":
					a.settingsApplicationPane(c, p)
				case "providers":
					a.settingsProvidersPane(c, p)
				case "knowledge":
					a.settingsKnowledgePane(c, p)
				case "mcp":
					a.settingsMCPPane(c, p)
				case "skills":
					a.settingsSkillsPane(c, p)
				case "skillhub":
					a.settingsSkillHubPane(c, p)
				case "experts":
					a.settingsExpertsPane(c, p)
				case "env":
					a.settingsEnvPane(c, p)
				case "stats":
					a.settingsStatsPane(c, p)
				case "memory":
					a.settingsMemoryPane(c, p)
				case "cron":
					a.settingsCronPane(c, p)
				case "channels":
					a.settingsChannelsPane(c, p)
				case "serve":
					a.settingsServePane(c, p)
				case "appearance":
					a.settingsAppearancePane(c, p)
				case "runtime":
					a.settingsRuntimePane(c, p)
				case "about":
					a.settingsAboutPane(c, p)
				default:
					a.settingsManagedPane(c, p, sec)
				}
			})
		})
	})
}

func (a *nativeApp) settingsManagedPane(c *ui.Context, p palette, sec settingsSection) {
	a.settingsCard(c, p, sec.Label, "该设置项由 ACP-backed 服务管理。", func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, sec.Icon).FontSize(18).TextColor(p.T.Accent)
				ui.Text(c, sec.managedServiceName()).FontSize(12).FontWeight(600).TextColor(p.T.Text)
			})
			if sec.Feature != "" {
				a.settingsRuntimeRow(c, p, "已公开的 ACP 能力", sec.Feature)
			}
			ui.Text(c, Tf("%s 面板将在后续迁移中实现。当前版本仅保持导航架构完整，不会调用该服务。", T(sec.Label))).
				FontSize(11).TextColor(p.T.TextMuted).LineHeight(1.45)
		})
	})
}

func (a *nativeApp) settingsAppearancePane(c *ui.Context, p palette) {
	a.settingsCard(c, p, "语言", "切换 Native 界面语言；选择由 shell 保存，重启后保持。", func() {
		groupRows(c, p, func() {
			settingRow(c, p, iconGlobe, "界面语言", "", func() {
				ui.Row(c).Gap(6).Children(func() {
					a.appearanceLanguageButton(c, p, "appearance-lang-zh", "中文", "zh")
					a.appearanceLanguageButton(c, p, "appearance-lang-en", "English", "en")
				})
			})
		})
	})
	a.settingsCard(c, p, "主题", "跟随系统或固定深色/浅色；选择会写入本机 Native 外观偏好，重启后保持。", func() {
		groupRows(c, p, func() {
			settingRow(c, p, iconSun, "主题模式", "", func() {
				ui.Row(c).Gap(6).Children(func() {
					a.appearanceThemeModeButton(c, p, "appearance-system", "跟随系统", "system")
					a.appearanceThemeModeButton(c, p, "appearance-dark", "深色", "dark")
					a.appearanceThemeModeButton(c, p, "appearance-light", "浅色", "light")
				})
			})
		})
	})
	a.settingsCard(c, p, "实时预览", "随选择即时更新", func() {
		ui.Row(c).Padding(14).Gap(14).AlignItems(ui.Center).Children(func() {
			a.settingsLivePreview(c, p)
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, T("实时预览")).FontSize(12).FontWeight(600).TextColor(p.T.Text)
				ui.Text(c, T("随选择即时更新")).FontSize(11).TextColor(p.T.TextMuted).LineHeight(1.5)
			})
		})
	})
	a.settingsCard(c, p, "首页 Logo", "使用自定义图片替换首页默认 MothX 标志。", func() {
		logoDesc := T("当前使用默认 MothX 标志。")
		if a.home.logoPath != "" {
			logoDesc = a.home.logoPath
		}
		groupRows(c, p,
			func() {
				settingRow(c, p, iconSpark, "显示首页 Logo", "", func() {
					ui.Switch(c.Key("appearance-logo-visible"), &a.home.logoVisible)
				})
			},
			func() {
				settingRow(c, p, iconImage, "Logo 文件", logoDesc, func() {
					ui.Row(c).Gap(6).Children(func() {
						pillButton(c, p, "appearance-logo-choose", "选择图片…", func() { a.chooseHomeLogo() })
						if a.home.logoPath != "" {
							pillButton(c, p, "appearance-logo-clear", "恢复默认", func() { a.clearHomeLogo() })
						}
					})
				})
			},
		)
	})
	a.settingsCard(c, p, "首页背景", "背景图可作用于整个应用或仅新会话首页；作用范围与图片一起保存。", func() {
		if a.home.backgroundImage != nil {
			ui.Column(c).Padding(14, 14, 0, 14).Children(func() {
				ui.Image(c, a.home.backgroundImage).Height(96).Radius(10).Fit(ui.Cover).
					Border(1, p.T.Border)
			})
		}
		bgDesc := T("当前没有首页背景图。")
		if a.home.backgroundPath != "" {
			bgDesc = a.home.backgroundPath
		}
		groupRows(c, p,
			func() {
				settingRow(c, p, iconImage, "背景文件", bgDesc, func() {
					ui.Row(c).Gap(6).Children(func() {
						pillButton(c, p, "appearance-bg-choose", "选择背景…", func() { a.chooseHomeBackground() })
						if a.home.backgroundPath != "" {
							pillButton(c, p, "appearance-bg-clear", "移除背景", func() { a.clearHomeBackground() })
						}
					})
				})
			},
			func() {
				settingRow(c, p, iconSliders, "作用范围", "", func() {
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, option := range []struct{ label, value string }{
							{"整个应用", "app"}, {"仅首页", "home"},
						} {
							option := option
							a.appearanceChoiceButton(c, p, "bg-scope:"+option.value, option.label, a.home.backgroundScope == option.value, func() {
								a.home.backgroundScope = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
			func() {
				settingRow(c, p, iconSliders, Tf("%s %d%%", T("不透明度"), int(a.home.backgroundOpacity*100)), "", func() {
					slider := ui.Slider(c, &a.home.backgroundOpacity, 0, 1).Width(180)
					if slider.Changed() {
						a.saveNativePreferences()
					}
				})
			},
			func() {
				settingRow(c, p, iconSun, Tf("%s %d%%", T("亮度"), int(a.home.backgroundBrightness*100)), "", func() {
					slider := ui.Slider(c, &a.home.backgroundBrightness, 0, 2).Width(180)
					if slider.Changed() {
						a.saveNativePreferences()
					}
				})
			},
			func() {
				settingRow(c, p, iconCpu, Tf("%s %.1f", T("模糊"), a.home.backgroundBlur), "", func() {
					slider := ui.Slider(c, &a.home.backgroundBlur, 0, 20).Width(180)
					if slider.Changed() {
						a.saveNativePreferences()
					}
				})
			},
			func() {
				settingRow(c, p, iconImage, "缩放", "", func() {
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, option := range []struct{ label, value string }{
							{"覆盖", "cover"}, {"完整显示", "contain"}, {"拉伸", "fill"}, {"原始尺寸", "scaledown"},
						} {
							option := option
							a.appearanceChoiceButton(c, p, "bg-fit:"+option.value, option.label, a.home.backgroundFit == option.value, func() {
								a.home.backgroundFit = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
			func() {
				settingRow(c, p, iconPin, "位置", "", func() {
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, option := range []struct{ label, value string }{
							{"居中", "center"}, {"顶部", "top"}, {"底部", "bottom"}, {"左侧", "left"}, {"右侧", "right"},
							{"左上", "topleft"}, {"右上", "topright"}, {"左下", "bottomleft"}, {"右下", "bottomright"},
						} {
							option := option
							a.appearanceChoiceButton(c, p, "bg-pos:"+option.value, option.label, a.home.backgroundPosition == option.value, func() {
								a.home.backgroundPosition = option.value
								a.saveNativePreferences()
							})
						}
					})
				})
			},
		)
		ui.Row(c).Padding(12, 14).Justify(ui.End).Children(func() {
			darkButton(c, p, "appearance-save", "保存首页外观", func() {
				a.saveNativePreferences()
				a.showToast("外观偏好已保存")
			})
		})
	})
}

// appearanceChoiceButton is a compact single-select control whose click action
// writes the underlying presentation field immediately.
func (a *nativeApp) appearanceChoiceButton(c *ui.Context, p palette, key, label string, active bool, action func()) {
	b := ui.ButtonBase(c.Key(key)).Height(28).Padding(0, 10).Radius(8).
		AlignItems(ui.Center).Justify(ui.Center).Background(p.Chip)
	if active {
		b.Background(p.Active)
	} else if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		color := p.T.Text
		if active {
			color = p.T.Accent
		}
		ui.Text(c, T(label)).FontSize(10.5).TextColor(color)
	})
	b.Label(T(label))
	if b.Clicked() {
		action()
	}
}

func (a *nativeApp) appearanceLanguageButton(c *ui.Context, p palette, key, label, locale string) {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 14).Radius(8).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Background(p.Chip)
	if CurrentLocale() == locale {
		b.Background(p.Active)
	} else if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		color := p.T.Text
		if CurrentLocale() == locale {
			color = p.T.Accent
		}
		ui.Text(c, T(label)).FontSize(12).TextColor(color)
	})
	b.Label(T(label)).Tooltip(T(label))
	if b.Clicked() && CurrentLocale() != locale {
		SetNativeLocale(locale)
		a.saveNativePreferences()
	}
}

func (a *nativeApp) appearanceThemeModeButton(c *ui.Context, p palette, key, label, mode string) {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 14).Radius(8).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Background(p.Chip)
	if a.themeMode == mode {
		b.Background(p.Active)
	} else if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		color := p.T.Text
		if a.themeMode == mode {
			color = p.T.Accent
		}
		ui.Text(c, T(label)).FontSize(12).TextColor(color)
	})
	b.Label(T(label)).Tooltip(T(label))
	if b.Clicked() {
		a.themeMode = mode
		a.themeSet = false
		if mode == "dark" {
			a.dark = true
		} else if mode == "light" {
			a.dark = false
		}
		a.saveNativePreferences()
	}
}

func (a *nativeApp) settingsRuntimeRow(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, T(label)).FontSize(10.5).FontWeight(600).TextColor(p.T.TextMuted)
		if value != "" {
			ui.Text(c, T(value)).FontSize(11.5).TextColor(p.T.Text).Selectable()
		} else {
			ui.Text(c, T("未解析")).FontSize(11.5).TextColor(p.T.TextMuted)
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

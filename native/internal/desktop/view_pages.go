package desktop

import (
	"fmt"
	"github.com/oschina/mothx/native/internal/kit"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) openPage(page string) {
	if a.settingsOpen {
		a.closeSettings()
	}
	a.historyOpen = false
	a.history = false
	a.page = page
	switch page {
	case "skills":
		a.startSkillsPanelLoad()
		a.startSkillHubPanelLoad()
		a.skillhub.EnsureResults(a)
	case "automation":
		a.startCronPanelLoad()
	case "library":
		a.startKnowledgePanelLoad()
	}
}

// reloadVisiblePagePanels re-requests the page-hosted panels after the
// capability snapshot becomes available (or after a reconnect invalidated
// them). Page panels load on entry, so a page that stays open across initialize
// or a reconnect would otherwise render an empty shell forever.
func (a *nativeApp) reloadVisiblePagePanels() {
	if a.settingsOpen || a.client() == nil || !a.featuresInitialized() {
		return
	}
	switch a.page {
	case "skills":
		a.startSkillsPanelLoad()
		a.startSkillHubPanelLoad()
		a.skillhub.EnsureResults(a)
	case "automation":
		a.startCronPanelLoad()
	case "library":
		a.startKnowledgePanelLoad()
	}
}

// openHome starts the same new-session draft as the New Task action so the
// home surface never continues the previous conversation. Unlike New Task it
// keeps the visible working directory and never opens the directory picker.
func (a *nativeApp) openHome() {
	// Clicking Home while the home draft is already showing must not reset it:
	// that would discard text and attachments the person is still editing. The
	// initial empty shell is the same draft before it gains an explicit page.
	if !a.historyOpen && (a.page == "home" ||
		(a.page == "" && a.currentSession == "" && len(a.messages) == 0)) {
		if a.settingsOpen {
			a.closeSettings()
		}
		a.page = "home"
		return
	}
	cwd := a.workspace
	if cwd == "" {
		cwd = a.draftCwd
	}
	if !a.resetNewChatDraft(cwd) {
		return
	}
	a.historyOpen = false
	a.history = false
	a.page = "home"
}

// homeNavActive mirrors Desktop's view highlight: the home surface is selected
// when explicitly opened or when the shell is showing an empty new-task draft.
func (a *nativeApp) homeNavActive() bool {
	if a.settingsOpen {
		return false
	}
	if a.page == "home" {
		return true
	}
	return a.page == "" && a.currentSession == "" && len(a.messages) == 0
}

func (a *nativeApp) homePage(p palette) {
	// The home-scope background covers the whole Home surface body — empty
	// state and composer — so the input box sits on the image exactly like it
	// does over the app-wide background (same veiled surface palette).
	homeBG := a.homeBackgroundActive()
	var veil s.Color
	if homeBG {
		veil = p.T.Background.Alpha(a.homeVeilAlpha())
		p = p.Veiled()
	}
	ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		if a.home.backgroundImage != nil {
			a.backgroundLayer(veil, homeBG, 0)
		}
		a.emptyState(p)
		a.composer(p)
	})
}

// pageHeader mirrors Desktop's PageHead: a wide title block inside the page
// scroll area, not a fixed toolbar above it.
// pageContent is Desktop's PageInner: a centered 880px column with 24px top
// and 48px bottom padding. Pages keep their title and action rows inside it.
func (a *nativeApp) skillsPage(p palette) {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Background(p.T.Background)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			a.pageContent(1120, func() {
				a.pageHeader(p, "技能 · 指令", "来自 ACP available_commands_update：项目技能与内置指令，点击注入到输入框。")
				a.skillsPageActions(p)
				a.skillsCommandGrid(p)
				a.skillsPageMarket(p)
			})
		})
	})
}

// skillsPageActions exposes the two management areas that Desktop keeps in
// Settings. The Skills main page stays a command/market projection rather than
// embedding the settings forms.
func (a *nativeApp) skillsPageActions(p palette) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(iconSpark).Style(s.FontSize(14), s.TextColor(p.T.Accent))
		ui.Text(T("本地技能与市场配置在设置中管理；本页只负责发现与注入。")).
			Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.Grow(1))
		if a.skillsCapable() {
			ui.Button(T("管理本地技能")).Key("skills-page-manage").OnClick(func() {
				a.openSettingsTab("skills")

				a.repaint()
			})
		}
		if a.skillHubConfigCapable() || a.skillHubCatalogCapable() {
			ui.Button(T("市场配置")).Key("skills-page-market-config").OnClick(func() {
				a.openSettingsTab("skillhub")

				a.repaint()
			})
		}
	})
}

// skillsCommandGrid is the Desktop SkillsView card projection: one card per
// available command, clicking it injects the command into the Runtime-owned
// composer and returns to chat.
func (a *nativeApp) skillsCommandGrid(p palette) {
	ui.Column().Style(s.Padding(14), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text(T("指令卡片")).Style(s.FontSize(12), s.FontWeight(650))
				ui.Text(T("来自当前会话 available_commands_update 投影；点击即可注入 Composer。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			})
			kit.StringInput(&a.skillsPageQuery).
				Placeholder(T("搜索指令…")).Key("skills-page-search").Style(s.FontSize(11), s.Height(30), s.Padding(0, 8), s.MaxWidth(220), s.Background(p.T.Background), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border))
		})
		query := strings.ToLower(strings.TrimSpace(a.skillsPageQuery))
		commands := make([]command, 0, len(a.commands))
		for _, command := range a.commands {
			if query != "" {
				haystack := strings.ToLower(command.Name + " " + command.Description)
				if !strings.Contains(haystack, query) {
					continue
				}
			}
			commands = append(commands, command)
		}
		if len(commands) == 0 {
			ui.Text(T("当前会话没有可用指令。打开会话或加载历史后再回来查看。")).
				Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.Padding(8, 4))
			return
		}
		ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
			for _, command := range commands {
				command := command
				name := strings.TrimPrefix(strings.TrimSpace(command.Name), "/")
				if name == "" {
					continue
				}
				b := ui.ButtonBase().Key("skills-command:"+name).Style(s.Width(250), s.Padding(10, 11), s.Radius(10), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Background(p.T.Background), s.Align(s.Start), s.Gap(7))
				b.Style(s.Hover(s.Background(p.Hover)), s.BorderWidth(1), s.BorderColor(p.T.Accent))
				b.Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						kind := commandKind(command)
						icon := iconSlash
						kindLabel := "指令"
						if kind == "skill" {
							icon = iconSpark
							kindLabel = "技能"
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Icon(icon).Style(s.FontSize(14), s.TextColor(p.T.Accent))
							ui.Text(name).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.SingleLine(true))
							badge(p, kindLabel)
						})
						description := command.Description
						if description == "" {
							description = "无描述"
						}
						ui.Text(T(description)).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.LineHeight(1.35), s.MaxLines(3))
						ui.Text(T("使用")).Style(s.FontSize(9.5), s.TextColor(p.T.Accent), s.Margin(2, 0, 0, 0))
					})
				})
				b.Label(name)
				b.OnClick(func() {
					a.insertComposerText("/" + name + " ")
					a.page = ""
					a.showToast("已注入指令 /" + name)

					a.repaint()
				})
			}
		})
	})
}

func (a *nativeApp) automationPage(p palette) {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Background(p.T.Background)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			a.pageContent(880, func() {
				a.pageHeader(p, "自动化 · 定时任务", "让 Agent 按计划自动运行（cron 调度随桌面在线生效）。")
				enabled := 0
				for _, job := range a.cron.Jobs {
					if job.Enabled {
						enabled++
					}
				}
				state := "未启用"
				if a.cron.Enabled {
					state = "已启用"
				}
				ui.Row().Style(s.Wrap(true), s.Gap(10)).Children(func() {
					a.pageStat(p, "定时任务", fmt.Sprintf("%d", len(a.cron.Jobs)), "Runtime 调度")
					a.pageStat(p, "启用中", fmt.Sprintf("%d", enabled), "已开启的任务")
					a.pageStat(p, "调度器", state, "由 Runtime 持有")
				})
				a.automationPageList(p)
			})
		})
	})
}

// automationPageList is Desktop's AutomationView row list: a page action row,
// canonical cron rows, and empty/loading/error states. Create/edit dialogs are
// still the Runtime-backed cron dialogs used by Settings.
func (a *nativeApp) automationPageList(p palette) {
	panel := &a.cron
	ui.Column().Style(s.Padding(14), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconClock).Style(s.FontSize(15), s.TextColor(p.T.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text(T("定时任务")).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(p.T.Text))
				ui.Text(T("调度随 Native/ACP 在线生效；任务持久化在共享 Cron 存储，由 Runtime 执行。")).
					Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.LineHeight(1.35))
			})
			refresh := ui.Button(T("刷新")).Key("automation-page-refresh")
			refresh.Label(T("刷新定时任务列表"))
			refresh.Disabled(panel.Loading || a.cronBusy())
			refresh.OnClick(func() {
				if !panel.Loading && !a.cronBusy() {
					a.startCronPanelRefresh()

				}

				a.repaint()
			})
			add := ui.PrimaryButton(T("新建任务")).Key("automation-page-new")
			add.Label(T("新建定时任务"))
			add.Disabled(!a.cronCapable() || panel.Loading || a.cronBusy())
			add.OnClick(func() {
				if a.cronCapable() && !panel.Loading && !a.cronBusy() {
					a.openCronNewDraft()

				}

				a.repaint()
			})
		})
		if !a.cronCapable() {
			a.pageGapCard(p, iconClock, T("定时任务不可用"),
				T("当前运行时未声明 manageCron；升级或切换到支持该能力的 runtime 后可直接使用。"))
			return
		}
		if panel.Loading && !panel.Loaded {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconRefresh).Style(s.FontSize(13), s.TextColor(p.T.TextMuted))
				ui.Text(T("正在读取定时任务…")).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted))
			})
			return
		}
		if panel.Err != "" {
			a.cronErrorCard(p, panel.Err)
			if !panel.Loaded {
				return
			}
		}
		if panel.Status != "" {
			a.cronStatusBanner(p)
		}
		if panel.Loading && panel.Loaded {
			ui.Text(T("正在刷新定时任务…")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
		}
		if len(panel.Jobs) == 0 {
			ui.Column().Style(s.Padding(16), s.Radius(10), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(4)).Children(func() {
				ui.Text(T("还没有定时任务")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.T.Text))
				ui.Text(T("新建任务后，Native 会通过 ACP 管理共享 Cron 调度器。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			})
			return
		}
		ui.Column().Style(s.Gap(6)).Children(func() {
			for index := range panel.Jobs {
				index := index
				a.cronJobRow(p, index)
			}
		})
	})
}

func (a *nativeApp) libraryPage(p palette) {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Background(p.T.Background)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			a.pageContent(880, func() {
				a.pageHeader(p, "知识库", "管理目录索引、扫描状态与 MCP 使用配置。")
				indexed := 0
				files := 0
				for _, view := range a.knowledge.Views {
					if view.Status == "ready" || view.Status == "active" {
						indexed++
					}
					if view.Snapshot != nil {
						files += view.Snapshot.FileCount
					}
				}
				ui.Row().Style(s.Wrap(true), s.Gap(10)).Children(func() {
					a.pageStat(p, "知识库", fmt.Sprintf("%d", len(a.knowledge.Views)), "本机管理的索引")
					a.pageStat(p, "已就绪", fmt.Sprintf("%d", indexed), "可查询快照")
					a.pageStat(p, "索引文件", fmt.Sprintf("%d", files), "当前活动快照")
				})
				a.libraryPageList(p)
			})
		})
	})
}

// libraryPageList is Desktop's read-only LibraryView projection. Editing and
// indexing lifecycle stay in the Settings knowledge panel so the main page
// never duplicates configuration or scan controls.
func (a *nativeApp) libraryPageList(p palette) {
	k := &a.knowledge
	ui.Column().Style(s.Padding(14), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
			ui.Icon(iconBook).Style(s.FontSize(15), s.TextColor(p.T.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text(T("知识库")).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(p.T.Text))
				ui.Text(T("只读索引状态；创建、扫描、删除与 MCP 接入在设置中管理。")).
					Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.LineHeight(1.35))
			})
			if a.knowledgeCapable() {
				manage := ui.Button(T("管理知识库")).Key("library-manage")
				manage.Label(T("在设置中管理知识库"))
				manage.OnClick(func() {
					a.openSettingsTab("knowledge")

					a.repaint()
				})
			}
		})
		if !a.knowledgeCapable() {
			a.pageGapCard(p, iconBook, T("知识库不可用"),
				T("当前运行时未声明 manageKnowledgeBases；升级或切换到支持该能力的 runtime 后可直接使用。"))
			return
		}
		if k.Loading && !k.Loaded {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconRefresh).Style(s.FontSize(13), s.TextColor(p.T.TextMuted))
				ui.Text(T("正在读取知识库配置与索引状态…")).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted))
			})
			return
		}
		if k.Err != "" {
			a.knowledgeErrorCard(p, k.Err)
			if !k.Loaded {
				return
			}
		}
		if k.Status != "" {
			a.knowledgeStatusBanner(p)
		}
		if len(k.Views) == 0 {
			ui.Column().Style(s.Padding(16), s.Radius(10), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(4)).Children(func() {
				ui.Text(T("还没有知识库")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.T.Text))
				ui.Text(T("创建后可立即扫描，并在设置中查看索引状态与 MCP 接入。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			})
			return
		}
		ui.Column().Style(s.Gap(7)).Children(func() {
			for index := range k.Views {
				index := index
				a.libraryRow(p, index)
			}
		})
	})
}

func (a *nativeApp) libraryRow(p palette, index int) {
	k := &a.knowledge
	if index < 0 || index >= len(k.Views) {
		return
	}
	view := k.Views[index]
	base := view.KnowledgeBase
	name := strings.TrimSpace(base.Name)
	if name == "" {
		name = base.ID
	}
	ui.Column().Style(s.Padding(10), s.Radius(9), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconBook).Style(s.FontSize(15), s.TextColor(p.T.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(name).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.SingleLine(true))
					if base.Enabled {
						badge(p, "已启用")
					} else {
						badge(p, "已停用")
					}
					if view.Indexing != nil && view.Indexing.Running {
						badge(p, "索引中")
					}
				})
				ui.Text(T(knowledgeStatusText(view))).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.SingleLine(true))
				if stats := knowledgeStatsText(view.Snapshot); stats != "" {
					ui.Text(T(stats)).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
				}
				if view.Indexing != nil && view.Indexing.Running && view.Indexing.FilesTotal > 0 {
					ui.Textf("%d/%d", view.Indexing.FilesDone, view.Indexing.FilesTotal).
						Style(s.FontSize(9.5), s.TextColor(p.T.Accent), s.SingleLine(true))
				}
			})
		})
	})
}

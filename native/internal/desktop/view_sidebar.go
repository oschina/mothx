package desktop

import (
	"github.com/oschina/mothx/native/internal/kit"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// nativeSidebarWidth is the shell's fixed sidebar column width; the transcript
// width estimate subtracts it when the sidebar is open.
const nativeSidebarWidth float32 = 220

// nativeSidebarRailWidth is the narrow icon strip that replaces the sidebar
// while it is collapsed. It keeps the navigation reachable from every surface.
const nativeSidebarRailWidth float32 = 52

// projectBranchAnimation opens and closes a project's session branch. The
// spring makes the disclosure non-linear: the branch starts moving at once and
// settles into place instead of growing at a constant rate. It is critically
// damped so the height never overshoots into blank space below the content.
var projectBranchAnimation = ui.Animation{
	Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0, Precision: 0.001},
}

// sidebarView is the expanded sidebar content. The host owns the column's
// background and right border, so the content stays transparent at the edges
// and the border moves with the clip instead of drawing a second line.
func (a *nativeApp) sidebarView(p palette) {
	ui.Column().Style(style.Width(nativeSidebarWidth), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Padding(10, 12, 8, 12), style.Grow(1)).Children(func() {
			a.newChatButton(p)
			a.navRow(p, "search", iconSearch, "搜索会话", a.searching, func() {
				a.searching = !a.searching
				a.history = false
				if a.searching {
					a.searchFocusPending = true
				} else {
					a.search = ""
					a.searchFocusPending = false
				}
			})
			// Navigation order mirrors Desktop's canonical sidebar projection:
			// home → skills → history → automation → experts → library. Extra
			// Native-only entries (search, settings) sit outside that sequence.
			a.navRow(p, "home", iconSpark, "首页", a.homeNavActive(), a.openHome)
			a.navRow(p, "skills", iconZap, "技能", a.page == "skills" && !a.settingsOpen, func() { a.openPage("skills") })
			a.navRow(p, "history", iconList, "会话历史", a.history, a.openHistory)
			if count := a.backgroundAttentionCount(); count > 0 {
				ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Padding(0, 10, 4, 36)).Children(func() {
					ui.Box().Style(style.Padding(1, 6), style.Radius(5), style.BorderWidth(1), style.BorderColor(p.T.Warning)).Children(func() {
						ui.Text(Tf("%d 个后台会话待处理", count)).Style(style.FontSize(9), style.FontWeight(600), style.TextColor(p.T.Warning), style.SingleLine(true))
					})
				})
			}
			a.navRow(p, "automation", iconClock, "自动化", a.page == "automation" && !a.settingsOpen, func() { a.openPage("automation") })
			if a.featureEnabled("manageExperts") {
				// Desktop never highlights this entry (it opens the Settings tab),
				// so the row stays inactive while still exposing the shortcut.
				a.navRow(p, "experts", iconUsers, "主角团", false, func() { a.openSettingsTab("experts") })
			}
			a.navRow(p, "library", iconBook, "资料库", a.page == "library" && !a.settingsOpen, func() { a.openPage("library") })
			a.navRow(p, "settings", iconSettings, "应用设置", a.settingsOpen, a.openSettings)
			ui.Box().Style(style.Height(1), style.Background(p.T.Border), style.Margin(10, 2, 8, 2))
			if a.searching {
				search := ui.NewSignal(a.search)
				input := kit.StringInput(&a.search).
					Placeholder(T("搜索会话或工作区")).Key("session-search").Label(T("搜索会话")).
					Style(style.FontSize(12), style.Height(30), style.Padding(0, 8), style.Margin(2, 2, 6, 2), style.Background(p.Chip), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
				if a.searchFocusPending {
					a.searchFocusPending = false
					input.AutoFocus()
				}
				// The task tree filters from a.search while typing. The field's own
				// binding runs first; this signal then refreshes only the list, so the
				// key handler keeps its focus instead of rebuilding the shell.
				input.OnChange(func() { search.Set(a.search) })
				ui.DynamicOn(search.Get, func(string) { a.sessionList(p) })
			} else {
				a.sessionList(p)
			}
			a.sidebarFooter(p)
		})
	})
}

// sidebarRail is the collapsed projection of the sidebar: the same navigation
// as compact icon buttons, minus search. The expand control shares the bottom
// footer with the locale, appearance, and connection indicators, mirroring where
// the expanded sidebar keeps its collapse control. The host decides when this
// projection shows; the rail does not consult the open flag, so it can stay
// visible while the column is still opening.
func (a *nativeApp) sidebarRail(p palette) {
	ui.Column().Style(style.Width(nativeSidebarRailWidth), style.Height(style.Fill), style.Padding(8, 6), style.Gap(3)).Children(func() {
		a.railNewChatButton(p)
		a.railButton(p, "home", iconSpark, "首页", a.homeNavActive(), a.openHome)
		a.railButton(p, "skills", iconZap, "技能", a.page == "skills" && !a.settingsOpen, func() { a.openPage("skills") })
		a.railButton(p, "history", iconList, "会话历史", a.history, a.openHistory)
		a.railButton(p, "automation", iconClock, "自动化", a.page == "automation" && !a.settingsOpen, func() { a.openPage("automation") })
		if a.featureEnabled("manageExperts") {
			a.railButton(p, "experts", iconUsers, "主角团", false, func() { a.openSettingsTab("experts") })
		}
		a.railButton(p, "library", iconBook, "资料库", a.page == "library" && !a.settingsOpen, func() { a.openPage("library") })
		a.railButton(p, "settings", iconSettings, "应用设置", a.settingsOpen, a.openSettings)
		ui.Spacer()
		ui.Box().Style(style.Height(1), style.Background(p.T.Border), style.Margin(6, 4, 6, 4))
		a.railButton(p, "locale", iconGlobe, "切换语言", false, func() { a.toggleLocale() })
		a.railButton(p, "appearance", a.appearanceIcon(), "切换外观", false, func() { a.toggleTheme() })
		a.railButton(p, "expand", iconPanelLeft, "展开侧栏", false, func() { a.sidebar = true })
		ui.Row().Style(style.Height(22), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			a.connectionDot(p)
		})
	})
}

// railNewChatButton keeps the primary new-session action reachable while the
// sidebar is collapsed. It sits above the navigation, mirroring the expanded
// sidebar's new-session button, and stays available on every surface.
func (a *nativeApp) railNewChatButton(p palette) {
	b := ui.ButtonBase().Key("rail:new-chat").Style(style.Height(34), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Chip), style.BorderWidth(1), style.BorderColor(p.T.Border))
	b.Style(style.Hover(style.Background(p.T.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconPlus).Style(style.FontSize(16), style.TextColor(p.T.Accent))
	})
	b.Label(T("新建会话")).Tooltip(T("开始新任务并选择工作目录"))
	b.OnClick(func() {
		a.startNewTask()

		a.repaint()
	})
}

// railButton is the icon-only projection of one sidebar nav row.
func (a *nativeApp) railButton(p palette, key string, icon *ui.SVG, label string, active bool, action func()) {
	b := ui.ButtonBase().Key("rail:"+key).Style(style.Height(34), style.Radius(8), style.Align(style.Center), style.Justify(style.Center))
	if active {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.TextMuted
		if active {
			color = p.T.Accent
		}
		ui.Icon(icon).Style(style.FontSize(16), style.TextColor(color))
	})
	b.Label(T(label)).Tooltip(T(label))
	b.OnClick(func() {
		if row, ok := nativeSurfaceOrder[key]; ok {
			a.noteNavPress(row)
		}
		action()

		a.repaint()
	})
}

func (a *nativeApp) newChatButton(p palette) {
	b := ui.ButtonBase().Key("new-chat").Style(style.Height(38), style.Radius(10), style.Gap(7), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Chip), style.BorderWidth(1), style.BorderColor(p.T.Border))
	b.Style(style.Hover(style.Background(p.T.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconPlus).Style(style.FontSize(15), style.TextColor(p.T.Text))
		ui.Text(T("新会话")).Style(style.FontSize(12.5), style.FontWeight(550), style.TextColor(p.T.Text))
	})
	b.Label(T("新会话")).Tooltip(T("开始新任务并选择工作目录"))
	b.OnClick(func() {
		a.startNewTask()

		a.repaint()
	})
}

func (a *nativeApp) navRow(p palette, key string, icon *ui.SVG, label string, active bool, action func()) {
	b := ui.ButtonBase().Key("nav:"+key).Style(style.Height(32), style.Padding(6, 8), style.Radius(8), style.Gap(8), style.Align(style.Center), style.Justify(style.Start), style.Margin(3, 0, 0, 0))
	if active {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.TextMuted
		if active {
			color = p.T.Accent
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(8), style.Width(3), style.Height(16), style.Radius(2), style.Background(p.T.Accent))
		}
		ui.Icon(icon).Style(style.FontSize(15), style.TextColor(color))
		ui.Text(T(label)).Style(style.FontSize(12.5), style.TextColor(p.T.Text))
	})
	b.Label(T(label))
	b.OnClick(func() {
		if row, ok := nativeSurfaceOrder[key]; ok {
			a.noteNavPress(row)
		}
		action()

		a.repaint()
	})
}

func (a *nativeApp) taskSectionHeader(p palette, title, addLabel string, add func()) {
	ui.Row().Style(style.Align(style.Center), style.Height(26), style.Padding(8, 4, 2, 4), style.Gap(2)).Children(func() {
		ui.Text(T(title)).Style(style.FontSize(10.5), style.FontWeight(600), style.LetterSpacing(0.5), style.TextColor(p.T.TextMuted))
		ui.Spacer()
		if add != nil {
			iconButton(p, iconPlus, addLabel, 13, add)
		}
	})
}

func (a *nativeApp) sessionList(p palette) {
	ui.ScrollView().Style(style.Grow(1), style.Margin(0, -4, 0, -4), style.Padding(0, 4, 0, 4)).Children(func() {
		tree := a.taskTree()
		a.ensureUngroupedPageLoaded()
		if !a.sessionsLoaded && !a.projectsLoaded {
			ui.Text(T("正在读取任务…")).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.Padding(8, 8))
			return
		}
		if a.sessionsErr != "" {
			ui.Text(T("会话列表不可用")).Style(style.FontSize(11), style.TextColor(p.T.Danger), style.Padding(8, 8))
		}

		if a.historyProjectsCapable() {
			add := func() { a.openProjectDialog(projectDialogCreate, "") }
			a.taskSectionHeader(p, "项目", "新建项目", add)
			if a.projectsErr != "" {
				ui.Text(T(a.projectsErr)).Style(style.FontSize(10), style.TextColor(p.T.Danger), style.Padding(2, 20), style.LineHeight(1.35))
			}
			if len(tree.Projects) == 0 {
				text := "尚未创建项目"
				if !a.projectsLoaded {
					text = "正在读取项目…"
				}
				ui.Text(T(text)).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.Padding(6, 20))
			}
			for _, branch := range tree.Projects {
				a.projectBranchRow(p, branch)
			}
		}

		if len(tree.Recent) > 0 {
			a.taskSectionHeader(p, "最近", "", nil)
			for _, session := range tree.Recent {
				a.sessionRow(p, session, "recent")
			}
		}

		a.taskSectionHeader(p, "未归类", "", nil)
		if len(tree.Ungrouped) == 0 {
			text := "没有未归类的会话"
			if a.search != "" {
				text = "没有匹配的会话"
			}
			ui.Text(T(text)).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.Padding(6, 20))
		}
		for _, session := range tree.Ungrouped {
			a.sessionRow(p, session, "ungrouped")
		}
		a.sessionPageFooter(p, sessionPageUngrouped, tree.UngroupedPage, func() { a.loadMoreUngroupedSessions() })

		if len(tree.Projects) == 0 && len(tree.Recent) == 0 && len(tree.Ungrouped) == 0 && a.sessionsErr == "" {
			ui.Text(T("还没有会话")).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.Padding(8, 8))
		}
	})
}

func (a *nativeApp) projectBranchRow(p palette, branch sidebarProjectBranch) {
	project := branch.Project
	expanded := a.expandedProjects[project.ID]
	// The animated progress lives on the always-built branch root, so it keeps
	// its value while the panel is fully collapsed and an expansion can start
	// from zero again.
	root := ui.Column().Key("project-branch:" + project.ID).Style(style.NoShrink(true))
	target := float32(0)
	if expanded {
		target = 1
	}
	progress := target
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	root.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(1), style.Margin(2, 0, 1, 0)).Children(func() {
			b := ui.ButtonBase().Key("project:"+project.ID).Style(style.Grow(1), style.Height(28), style.Padding(4, 6), style.Radius(7), style.Gap(6), style.Align(style.Center))
			b.Style(style.Hover(style.Background(p.Hover)))
			b.Children(func() {
				// One chevron turns a quarter turn along the same progress instead
				// of swapping glyphs, so the arrow follows the branch's motion.
				ui.Icon(iconChevronRight).Style(style.FontSize(11), style.TextColor(p.T.TextMuted)).Style(style.Rotate(90 * progress))
				ui.Icon(iconFolder).Style(style.FontSize(14), style.TextColor(p.T.TextMuted))
				ui.Text(project.Name).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.T.Text), style.SingleLine(true), style.Grow(1)).HighlightText(a.sidebarTextHighlight())
				count := len(branch.Sessions)
				if project.SessionCount != nil {
					count = *project.SessionCount
				}
				ui.Textf("%d", count).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted))
			})
			b.Label(T("项目") + " " + project.Name)
			b.OnClick(func() {
				a.expandedProjects[project.ID] = !expanded

				a.repaint()
			})
			a.projectMenu(p, project, "sidebar")
		})
		if !expanded && progress == 0 {
			return
		}
		if expanded && !branch.Page.Loaded && !branch.Page.Loading {
			a.ensureProjectPageLoaded(project.ID)
		}
		// The panel is clipped to the spring value times the height its content
		// had in the last frame, as a disclosure group grows its content into
		// view. Once fully open it keeps its natural height, so late rows are
		// laid out without a one-frame lag.
		panel := ui.Column().Key("project-panel:"+project.ID).Style(style.NoShrink(true), style.Overflow(style.ClipY))
		var inner ui.Element
		panel.Children(func() {
			// The inner column must be built inside the clip, or it would be
			// laid out beside it and the branch would grow by its content on
			// top of the animated height.
			inner = ui.Column().Style(style.NoShrink(true), style.Opacity(progress))
			inner.Children(func() {
				if len(branch.Sessions) == 0 {
					ui.Text(T("该项目还没有会话")).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.Padding(6, 24))
				}
				for _, session := range branch.Sessions {
					a.sessionRow(p, session, "project:"+project.ID)
				}
				a.sessionPageFooter(p, sessionProjectPageKey(project.ID), branch.Page, func() { a.loadMoreProjectSessions(project.ID) })
			})
		})
		if progress < 1 {
			panel.Style(style.Height(progress * inner.Bounds().H))
		}
	})
}

// sessionPageFooter renders one branch's pagination state. Loading/error rows
// stay inside the branch so a failed project page never blanks the task tree.
// retryKey is the branch page key; a failure offers an explicit retry because
// the automatic fill is disarmed after it (see loadSessionScopePage).
func (a *nativeApp) sessionPageFooter(p palette, retryKey string, page sessionPageStatus, loadMore func()) {
	if page.Err != "" {
		ui.Text(T(page.Err)).Style(style.FontSize(9.5), style.TextColor(p.T.Danger), style.Padding(2, 24), style.LineHeight(1.3))
		retry := ui.Button(T("重试")).Key("session-retry:" + retryKey).Label(T("重试加载会话分页"))
		retry.Style(style.Height(22), style.Padding(0, 8), style.Radius(6), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Align(style.Center))
		retry.OnClick(func() {
			a.retrySessionScopePage(retryKey)

			a.repaint()
		})
		// The failure row replaces the paging row: the cursor the failed request
		// was for must not also show as a "load more" action beside it.
		return
	}
	if !page.Loaded && !page.Loading && page.NextCursor == "" {
		return
	}
	if page.Loading {
		ui.Row().Style(style.Align(style.Center), style.Gap(5), style.Padding(3, 24)).Children(func() {
			ui.Icon(iconRefresh).Style(style.FontSize(10), style.TextColor(p.T.TextMuted))
			ui.Text(T("正在加载更多…")).Style(style.FontSize(9.5), style.TextColor(p.T.TextMuted))
		})
		return
	}
	if page.NextCursor == "" {
		return
	}
	b := ui.Button(T("加载更多")).Key("session-more:" + page.NextCursor).Label(T("加载更多会话"))
	b.OnClick(func() {
		loadMore()

		a.repaint()
	})
}

func (a *nativeApp) sessionRow(p palette, s listedSession, scope string) {
	active := s.SessionID == a.currentSession
	ui.Row().Style(style.Align(style.Center), style.Gap(1), style.Margin(0, 0, 1, 0)).Children(func() {
		b := ui.ButtonBase().Key("session:"+scope+":"+s.SessionID).Style(style.Grow(1), style.Height(30), style.Padding(5, 7), style.Radius(8), style.Gap(6), style.Align(style.Center))
		if active {
			b.Style(style.Background(p.Active))
		} else {
			b.Style(style.Hover(style.Background(p.Hover)))
		}
		b.Children(func() {
			sessionStatusDot(p, a.sessionStatusKind(s))
			title := sessionDisplayTitle(s.Title)
			if title == "" {
				title = T("未命名会话")
			}
			textColor := p.T.Text
			if active {
				textColor = p.T.Accent
			}
			// Mark the title where it is shown: the row button skips its own
			// label, so a mark on the row would leave MyGo's nested button text
			// plain.
			ui.Text(title).Style(style.FontSize(12), style.TextColor(textColor), style.SingleLine(true), style.Grow(1)).HighlightText(a.sidebarTextHighlight())
			if s.Meta.Pinned {
				ui.Icon(iconPin).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted))
			}
			if t := relativeTime(s.UpdatedAt); t != "" {
				ui.Text(t).Style(style.FontSize(9.5), style.TextColor(p.T.TextMuted), style.SingleLine(true))
			}
		})
		b.Label(sessionDisplayTitle(s.Title)).Tooltip(s.Cwd)
		b.OnClick(func() {
			a.selectSession(s)

			a.repaint()
		})
		a.sessionMenu(p, s, scope)
	})
}

// sidebarFooter holds the sidebar's own chrome: the collapse control, locale and
// appearance toggles (the workspace header no longer duplicates them), and the
// connection dot. The collapsed rail pins the same three status controls to its
// bottom.
func (a *nativeApp) sidebarFooter(p palette) {
	ui.Box().Style(style.Height(1), style.Background(p.T.Border), style.Margin(8, 2, 6, 2))
	ui.Row().Style(style.Align(style.Center), style.Gap(4), style.Padding(5, 6)).Children(func() {
		ui.Text(T("本地模式 · ACP")).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.SingleLine(true), style.Grow(1))
		iconButton(p, iconGlobe, "切换语言", 14, func() { a.toggleLocale() })
		iconButton(p, a.appearanceIcon(), "切换外观", 14, func() { a.toggleTheme() })
		iconButton(p, iconPanelLeft, "收起侧栏", 14, func() { a.sidebar = false })
		a.connectionDot(p)
	})
}

// connectionDot draws the connection indicator with its canonical state on
// hover, so the tiny light is not the only way to read it. The padded box keeps
// the pointer target comfortable while the 6 DIP light stays visually small.
func (a *nativeApp) connectionDot(p palette) {
	dot := ui.Box().Style(style.Width(14), style.Height(14), style.Justify(style.Center), style.Align(style.Center))
	dot.Tooltip(a.connectionLabel())
	dot.Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(a.connectionDotColor(p)))
	})
}

// connectionDotColor is the canonical connection state color shared by the
// sidebar footer and its collapsed rail.
func (a *nativeApp) connectionDotColor(p palette) style.Color {
	dot := p.T.Success
	switch a.conn {
	case connFailed:
		dot = p.T.Danger
	case connStarting:
		dot = p.T.Warning
	}
	return dot
}

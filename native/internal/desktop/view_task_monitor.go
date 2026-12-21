package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// nativeTaskMonitorWidth is the right dock's fixed width; the host springs
// between it and zero exactly like the shell sidebar.
const nativeTaskMonitorWidth float32 = 320

// nativeTaskMonitorSwapWidth is where the dock's content joins the motion:
// just past zero, so opening wipes the panel in from its left edge and
// closing fades it once almost all of it is already clipped away.
const nativeTaskMonitorSwapWidth float32 = 24

// taskMonitorTargetWidth is where the dock column rests.
func (a *nativeApp) taskMonitorTargetWidth() float32 {
	if a.taskMonitor {
		return nativeTaskMonitorWidth
	}
	return 0
}

// taskMonitorHost mirrors sidebarHost: a keyed column whose width springs
// between 0 and the dock width. The panel is a fixed-width absolute child so
// the spring clips it instead of reflowing its rows.
func (a *nativeApp) taskMonitorHost(p palette) {
	target := a.taskMonitorTargetWidth()
	if a.taskMonitorAnim != nil && a.taskMonitorAnim.Target() != target {
		a.taskMonitorAnim.Set(target)
	}
	host := ui.Column().Key("shell-task-monitor").Style(style.Height(style.Fill), style.Overflow(style.ClipX), style.Background(p.Sidebar), style.BorderColor(p.T.Border), style.Dynamic(func() style.Attr {
		border := float32(0)
		if a.taskMonitorVisible() {
			border = 1
		}
		return style.BorderWidth(0, 0, 0, border)
	}))
	host.Style(style.Width(func() float32 {
		if a.taskMonitorAnim == nil {
			return target
		}
		return a.taskMonitorAnim.Get()
	}))
	host.Children(func() {
		ui.Show(a.taskMonitorVisible, func() {
			panel := ui.Column().Key("shell-task-monitor-panel").
				Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(nativeTaskMonitorWidth))
			panel.Style(nativeSidebarContentTransition)
			panel.Children(func() { a.taskMonitorView(p) })
		})
	})
}

// taskMonitorVisible reports whether the dock is wide enough to show its
// content. It follows the motion so closing keeps the panel in the tree while
// the clip still has room for it.
func (a *nativeApp) taskMonitorVisible() bool {
	if a.taskMonitorAnim == nil {
		return a.taskMonitor
	}
	return a.taskMonitorAnim.Get() > nativeTaskMonitorSwapWidth
}

func (a *nativeApp) taskMonitorView(p palette) {
	ui.Column().Style(style.Width(nativeTaskMonitorWidth), style.Height(style.Fill), style.Background(p.Sidebar)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Padding(10, 12, 8, 14)).Children(func() {
			ui.Text(T("任务监控")).Style(style.FontSize(12), style.FontWeight(650), style.TextColor(p.T.Text), style.SingleLine(true), style.Grow(1))
			iconButton(p, iconRefresh, "刷新监控数据", 13, func() { a.refreshTaskMonitorCatalogs() })
			iconButton(p, iconPanelRight, "隐藏任务监控", 13, func() { a.toggleTaskMonitor() })
		})
		ui.Box().Style(style.Height(1), style.Background(p.T.Border))
		ui.ScrollView().Style(style.Grow(1), style.Padding(8, 14, 24, 14)).Children(func() {
			a.taskMonitorSummary(p)
			ui.DynamicOn(a.digestReply.Get, func(*chatMessage) { a.taskMonitorConversationDigest(p) })
			a.taskMonitorEnvironment(p)
			a.taskMonitorSubagentSection(p)
			a.taskMonitorProcessSection(p)
			a.taskMonitorCatalogSection(p)
			a.taskMonitorArtifactSection(p)
			a.taskMonitorFileChangeSection(p)
		})
	})
}

func (a *nativeApp) taskMonitorSummary(p palette) {
	ui.Column().Style(style.Padding(14, 16, 14, 16), style.Radius(14), style.Background(p.T.Surface), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Gap(8)).Children(func() {
		title := a.sessionTitle()
		if title == "" {
			title = T("未命名会话")
		}
		// Real session titles run long: two lines then ellipsis keep the card
		// from squeezing every title into one hard-truncated line.
		ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.T.Text), style.LineHeight(1.35), style.MaxLines(2))
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			if a.running {
				statusPill(p, "running")
			} else {
				badge(p, "空闲")
			}
			if perms := a.activeRunPermissions(); perms != nil {
				badge(p, a.modeValueLabel(perms.Mode))
				if next := a.runPermissionNextModeLabel(); next != "" {
					badge(p, Tf("下次模式 · %s", next))
				}
			} else if a.mode != "" {
				badge(p, a.mode)
			}
		})
		// The meta rows share one icon+ellipsized-line anatomy so no value can
		// ride into the card's padding edge.
		ui.Column().Style(style.Gap(5)).Children(func() {
			if a.modelLabel != "" {
				taskMonitorMetaRow(p, iconCpu, a.modelLabel)
			}
			if a.usageSize > 0 {
				line := Tf("上下文 %d / %d", a.usageUsed, a.usageSize)
				if a.usageCost > 0 {
					line += " · " + Tf("费用 %.4f %s", a.usageCost, a.usageCurrency)
				}
				taskMonitorMetaRow(p, iconList, line)
			}
		})
	})
}

// taskMonitorMetaRow is one muted metadata line in the summary card: a small
// icon and one ellipsized line that stays inside the card's padding.
func taskMonitorMetaRow(p palette, icon *ui.SVG, text string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
		ui.Icon(icon).Style(style.FontSize(10), style.TextColor(p.T.TextMuted))
		ui.Text(text).Style(style.FontSize(9.5), style.TextColor(p.T.TextMuted), style.SingleLine(true), style.Grow(1))
	})
}

// taskMonitorConversationDigest 渲染"对话摘要"悬浮卡：平时收起为一行最新
// AI 摘要；鼠标悬浮时弹簧展开为最近三轮「我/AI」对照，帮助在同一会话里快速
// 找回上下文与区分双方发言。纯会话内容投影，不产生新状态。
func (a *nativeApp) taskMonitorConversationDigest(p palette) {
	turns := a.conversationDigest(3)
	card := ui.Column().Key("tm-digest").Style(style.Radius(12), style.Background(p.T.Surface), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Overflow(style.ClipY), style.Gap(6), style.Margin(12, 0, 0, 0))
	card.OnHover(func(in bool) {
		if a.tmDigestHover != in {
			a.tmDigestHover = in
			a.repaint()
		}
	})
	card.Style(style.Height(digestCardHeight(turns, a.tmDigestHover)))
	card.Children(func() {
		hovered := a.tmDigestHover
		ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Padding(12, 14, 4, 14)).Children(func() {
			ui.Icon(iconChat).Style(style.FontSize(13), style.TextColor(p.T.Accent))
			ui.Text(T("对话摘要")).Style(style.FontSize(11), style.LineHeight(1.5), style.FontWeight(650), style.TextColor(p.T.Text), style.Grow(1))
			hint := T("悬停展开")
			if hovered {
				hint = T("最近三轮")
			}
			ui.Text(hint).Style(style.FontSize(9), style.TextColor(p.T.TextMuted.Alpha(0.85)))
		})
		if len(turns) == 0 {
			ui.Text(T("暂无对话内容")).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(p.T.TextMuted), style.Padding(0, 12, 8, 12))
			return
		}
		if !hovered {
			last := turns[len(turns)-1]
			ui.Text(func() string {
				if last.Assistant == "" {
					return last.User
				}
				return last.assistantLabel()
			}).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(p.T.TextMuted), style.SingleLine(true), style.Padding(0, 14, 12, 14))
			return
		}
		ui.Column().Style(style.Padding(0, 10, 12, 10), style.Gap(5)).Children(func() {
			for _, turn := range turns {
				turn := turn
				// 每一轮是可点击的锚点：点击把转录滚到该轮用户消息所在行。
				// 按钮子节点填满行宽并左对齐：短轮次不再被 ButtonBase 居中，
				// 长文本在内边距内省略号截断，而不是顶到卡片边缘。
				b := ui.ButtonBase().Key("digest-dock-jump:"+turn.UserID).Style(style.Padding(3, 5), style.Radius(7), style.Gap(2), style.Justify(style.Start))
				b.Style(style.Hover(style.Background(p.Hover)))
				b.Children(func() {
					ui.Column().Style(style.Gap(1), style.Grow(1)).Children(func() {
						ui.Row().Style(style.Align(style.Start), style.Gap(7)).Children(func() {
							ui.Box().Style(style.Padding(1, 5), style.Radius(5), style.Background(p.Active)).Children(func() {
								ui.Text(T("我")).Style(style.FontSize(8.5), style.FontWeight(700), style.TextColor(p.T.Accent))
							})
							ui.Text(turn.User).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(p.T.Text), style.SingleLine(true), style.Grow(1))
						})
						if turn.Assistant != "" {
							ui.Row().Style(style.Align(style.Start), style.Gap(7)).Children(func() {
								ui.Box().Style(style.Padding(1, 5), style.Radius(5), style.Background(p.OkBg)).Children(func() {
									ui.Text("AI").Style(style.FontSize(8.5), style.FontWeight(700), style.TextColor(p.T.Success))
								})
								ui.Text(turn.assistantLabel).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(p.T.TextMuted), style.SingleLine(true), style.Grow(1))
							})
						}
					})
				})
				b.Label(T("跳转到该轮开始")).Tooltip(T("跳转到该轮开始"))
				b.OnClick(func() {
					a.jumpToDigestTurn(turn.UserID)

					a.repaint()
				})
			}
		})
	})
}

// digestCardHeight derives the hover card's target height from the same
// metrics its children lay out with (single lines at 1.5×font), so the
// collapsed card never clips its bottom padding and the expanded card never
// leaves dead space. Keep in sync with taskMonitorConversationDigest.
func digestCardHeight(turns []conversationDigestTurn, hovered bool) float32 {
	const (
		border = 2  // the 1px border top and bottom
		header = 33 // the header row: Padding(12,14,4,14) around a 17px title line
		gap    = 6  // the card's child gap
	)
	body := float32(27) // the collapsed one-liner: 15px line + 12px bottom padding
	switch {
	case len(turns) == 0:
		body = 23 // "暂无对话内容": 15px line + 8px bottom padding
	case hovered:
		body = 12 // the turns column's bottom padding (0,10,12,10)
		for i, turn := range turns {
			if i > 0 {
				body += 5 // the turns column gap
			}
			body += 21 // the turn button padding + one 15px row
			if turn.Assistant != "" {
				body += 16 // the AI row plus the row gap
			}
		}
	}
	return border + header + gap + body
}

func (a *nativeApp) taskMonitorEnvironment(p palette) {
	taskMonitorSectionHeader(p, "环境信息", 0)
	cwd := a.taskMonitorCwd()
	if cwd == "" {
		taskMonitorEmpty(p, "暂无环境信息")
		return
	}
	a.taskMonitorRow(p, "tm-env-cwd", iconFolder, p.T.TextMuted, cwd, "", nil, cwd, nil)
	if rows := a.runPermissionRows(); len(rows) > 0 {
		for rowIndex, row := range rows {
			a.taskMonitorRow(p, fmt.Sprintf("tm-env-permissions:%d", rowIndex), iconSliders, p.T.TextMuted, row, "", nil, row, nil)
		}
	} else if a.mode != "" {
		a.taskMonitorRow(p, "tm-env-mode", iconSliders, p.T.TextMuted, T("模式")+" · "+a.mode, "", nil, a.mode, nil)
	}
	if a.modelLabel != "" {
		a.taskMonitorRow(p, "tm-env-model", iconCpu, p.T.TextMuted, T("模型")+" · "+a.modelLabel, "", nil, a.modelLabel, nil)
	}
	state := T("空闲")
	if a.running {
		state = T("正在此进程执行")
	}
	a.taskMonitorRow(p, "tm-env-run", iconServer, p.T.TextMuted, T("执行状态")+" · "+state, "", nil, state, nil)
}

func (a *nativeApp) taskMonitorSubagentSection(p palette) {
	if !a.subagentCapable() {
		return
	}
	agents := a.taskMonitorSubagents()
	taskMonitorSectionHeader(p, "子智能体", len(agents))
	if len(agents) == 0 {
		taskMonitorEmpty(p, "暂无子智能体")
		return
	}
	for i, ag := range agents {
		name := ag.MemberDisplayName
		if name == "" {
			name = ag.AgentID
		}
		if ag.MemberRole != "" {
			name += " · " + ag.MemberRole
		}
		status := ag.Status
		if status == "started" || ag.Active {
			status = "in_progress"
		}
		agentID := ag.AgentID
		a.taskMonitorRow(p, fmt.Sprintf("tm-agent:%s:%d", agentID, i), iconUsers, p.T.Accent, name, status, nil, name, func() {
			a.openSubagentPanelFor(agentID)
		})
	}
}

func (a *nativeApp) taskMonitorProcessSection(p palette) {
	procs := a.taskMonitorProcesses()
	taskMonitorSectionHeader(p, "后台进程", len(procs))
	if len(procs) == 0 {
		taskMonitorEmpty(p, "暂无后台进程")
		return
	}
	shown := procs
	if !a.taskMonitorProcsExpanded && len(shown) > 6 {
		shown = shown[len(shown)-6:]
	}
	for i, m := range shown {
		text := strings.TrimPrefix(m.ToolTitle, "bash: ")
		a.taskMonitorRow(p, fmt.Sprintf("tm-proc:%s:%d", m.ToolID, i), iconTerminal, p.T.TextMuted, text, m.ToolStatus, nil, m.ToolTitle, nil)
	}
	if len(procs) > 6 {
		label := Tf("查看更多 (%d)", len(procs)-6)
		if a.taskMonitorProcsExpanded {
			label = T("收起")
		}
		b := ui.ButtonBase().Key("tm-procs-more").Style(style.Height(24), style.Padding(2, 8), style.Radius(6))
		b.Style(style.Hover(style.Background(p.Hover)))
		b.Children(func() {
			ui.Text(label).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted))
		})
		b.OnClick(func() {
			a.taskMonitorProcsExpanded = !a.taskMonitorProcsExpanded

			a.repaint()
		})
	}
}

func (a *nativeApp) taskMonitorCatalogSection(p palette) {
	skillsFeature := a.featureEnabled("manageSkills")
	mcpFeature := a.featureEnabled("manageMcp")
	if !skillsFeature && !mcpFeature {
		return
	}
	cats := a.taskMonitorCatalogs
	fresh := cats.Loaded && cats.SessionID == a.currentSession && cats.Cwd == a.taskMonitorCwd()
	total := 0
	if fresh {
		if skillsFeature {
			total += len(cats.Skills)
		}
		if mcpFeature {
			total += len(cats.GlobalServers) + len(cats.ProjectServers)
		}
	}
	taskMonitorSectionHeader(p, "技能与 MCP", total)
	if !fresh {
		taskMonitorEmpty(p, "正在读取…")
		return
	}
	failed := false
	for _, errText := range []string{cats.SkillsErr, cats.GlobalMCPErr, cats.ProjectMCPErr} {
		if errText == "" {
			continue
		}
		failed = true
		ui.Text(T(errText)).Style(style.FontSize(10), style.TextColor(p.T.Danger), style.Padding(4, 8, 6, 8), style.LineHeight(1.35))
	}
	count := 0
	if skillsFeature {
		for i, s := range cats.Skills {
			label, bg, fg := T("已停用"), p.Chip, p.T.TextMuted
			if skillEnabled(s) {
				if skillActivated(s) {
					label, bg, fg = T("已启用"), p.OkBg, p.T.Success
				} else {
					label, fg = T("已加载"), p.T.Text
				}
			}
			trail := func() { taskMonitorChip(p, label, bg, fg) }
			a.taskMonitorRow(p, fmt.Sprintf("tm-skill:%s:%d", s.Name, i), iconZap, p.T.TextMuted, s.Name, "", trail, s.Name, nil)
			count++
		}
	}
	if mcpFeature {
		count += a.taskMonitorMCPRows(p, cats.GlobalServers, "global", "全局 MCP")
		count += a.taskMonitorMCPRows(p, cats.ProjectServers, "project", "项目 MCP")
	}
	if count == 0 && !failed {
		taskMonitorEmpty(p, "暂无技能与 MCP")
	}
}

// taskMonitorMCPRows renders one MCP scope's servers. The row carries the same
// enabled/disabled vocabulary as skills, and the scope stays in the tooltip so
// a global and a project entry with the same name remain distinguishable.
func (a *nativeApp) taskMonitorMCPRows(p palette, servers []taskMonitorServer, scopeKey, scopeLabel string) int {
	for i, s := range servers {
		label, bg, fg := T("已停用"), p.Chip, p.T.TextMuted
		if mcpServerEnabled(s) {
			label, bg, fg = T("已启用"), p.OkBg, p.T.Success
		}
		trail := func() { taskMonitorChip(p, label, bg, fg) }
		tooltip := s.Name + " · " + T(scopeLabel)
		a.taskMonitorRow(p, fmt.Sprintf("tm-mcp:%s:%s:%d", scopeKey, s.Name, i), iconServer, p.T.TextMuted, s.Name, "", trail, tooltip, nil)
	}
	return len(servers)
}

func (a *nativeApp) taskMonitorArtifactSection(p palette) {
	arts := a.taskMonitorArtifacts()
	taskMonitorSectionHeader(p, "制品", len(arts))
	if len(arts) == 0 {
		taskMonitorEmpty(p, "暂无制品")
		return
	}
	for i, m := range arts {
		icon, color := taskMonitorFileIcon(p, m.Filename, m.MediaType)
		var trail func()
		if m.ArtifactSize > 0 {
			size := humanBytes(int64(m.ArtifactSize))
			trail = func() { taskMonitorValue(p, size) }
		}
		msg := m
		var action func()
		if !m.ArtifactFromToolCall {
			action = func() { a.openArtifactPreview(msg) }
		}
		a.taskMonitorRow(p, fmt.Sprintf("tm-artifact:%s:%d", m.ArtifactID, i), icon, color, m.Filename, "", trail, m.Filename, action)
	}
}

// taskMonitorFileChangeSection renders the current worktree changes read
// directly from `git status` in the session cwd. It is a live projection of
// the working tree, not a persisted run ledger.
func (a *nativeApp) taskMonitorFileChangeSection(p palette) {
	cats := a.taskMonitorCatalogs
	currentCwd := a.taskMonitorCwd()
	if currentCwd == "" {
		taskMonitorSectionHeader(p, "变更", 0)
		taskMonitorEmpty(p, "暂无变更")
		return
	}
	fresh := cats.Loaded && cats.Cwd == currentCwd
	count := 0
	if fresh {
		count = len(cats.Changes)
	}
	taskMonitorSectionHeader(p, "变更", count)
	if !fresh {
		taskMonitorEmpty(p, "正在读取…")
		return
	}
	if cats.ChangesNotRepo {
		taskMonitorEmpty(p, "当前工作目录不是 Git 仓库")
		return
	}
	if cats.ChangesErr != "" {
		ui.Text(T("读取 Git 变更失败：")+cats.ChangesErr).Style(style.FontSize(10), style.TextColor(p.T.Danger), style.Padding(4, 8, 6, 8), style.LineHeight(1.35))
		return
	}
	if count == 0 {
		taskMonitorEmpty(p, "暂无变更")
		return
	}
	for i, file := range cats.Changes {
		icon, color := taskMonitorFileIcon(p, file.Path, "")
		var trail func()
		change := file.Change
		trail = func() { taskMonitorChangeChip(p, change) }
		a.taskMonitorRow(p, fmt.Sprintf("tm-file:%d:%s", i, file.Path), icon, color, filepath.Base(file.Path), "", trail, file.Path, nil)
	}
}

// taskMonitorChangeChip maps a git status change kind to a semantic chip.
func taskMonitorChangeChip(p palette, change string) {
	switch change {
	case "added":
		taskMonitorChip(p, T("新增文件"), p.OkBg, p.T.Success)
	case "modified":
		taskMonitorChip(p, T("修改文件"), p.WarnBg, p.T.Warning)
	case "deleted":
		taskMonitorChip(p, T("删除文件"), p.ErrorBg, p.T.Danger)
	case "renamed":
		taskMonitorChip(p, T("重命名文件"), p.Chip, p.T.Accent)
	case "conflict":
		taskMonitorChip(p, T("冲突文件"), p.ErrorBg, p.T.Danger)
	default:
		taskMonitorChip(p, change, p.Chip, p.T.TextMuted)
	}
}

// taskMonitorFileIcon gives each produced content type its own mark and color.
func taskMonitorFileIcon(p palette, name, mediaType string) (*ui.SVG, style.Color) {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case strings.HasPrefix(mediaType, "image/"), ext == ".png", ext == ".jpg", ext == ".jpeg", ext == ".gif", ext == ".webp", ext == ".svg", ext == ".bmp":
		return iconImage, p.T.Success
	case ext == ".md", ext == ".markdown", ext == ".txt":
		return iconDoc, p.T.Accent
	case ext == ".doc", ext == ".docx":
		return iconDoc, p.T.AccentHover
	case ext == ".pdf":
		return iconFile, p.T.Danger
	case ext == ".xls", ext == ".xlsx", ext == ".csv":
		return iconList, p.T.Success
	case ext == ".ppt", ext == ".pptx":
		return iconSpark, p.T.Warning
	case ext == ".zip", ext == ".tar", ext == ".gz", ext == ".7z", ext == ".rar":
		return iconFolder, p.T.Warning
	case ext == ".py", ext == ".sh", ext == ".js", ext == ".ts", ext == ".go", ext == ".java", ext == ".rs":
		return iconTerminal, p.T.TextMuted
	default:
		return iconFile, p.T.TextMuted
	}
}

func taskMonitorEmpty(p palette, text string) {
	ui.Text(T(text)).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.Padding(6, 10, 10, 10))
}

func taskMonitorStatusIcon(p palette, status string) {
	switch status {
	case "completed":
		ui.Icon(iconCheck).Style(style.FontSize(12), style.TextColor(p.T.Success))
	case "failed":
		ui.Icon(iconAlert).Style(style.FontSize(12), style.TextColor(p.T.Danger))
	case "cancelled":
		ui.Icon(iconX).Style(style.FontSize(12), style.TextColor(p.T.TextMuted))
	default:
		ui.Icon(iconClock).Style(style.FontSize(12), style.TextColor(p.T.Warning))
	}
}

// taskMonitorValue 是行尾的弱化读数文本（大小等）。
func taskMonitorValue(p palette, text string) {
	ui.Text(text).Style(style.FontSize(9.5), style.TextColor(p.T.TextMuted), style.SingleLine(true))
}

// taskMonitorChip 是行尾状态小胶囊：浅染底 + 语义色文字，与徽标同一词汇。
func taskMonitorChip(p palette, label string, bg, fg style.Color) {
	ui.Box().Style(style.Padding(1, 6), style.Radius(999), style.Background(bg)).Children(func() {
		ui.Text(label).Style(style.FontSize(9), style.FontWeight(600), style.TextColor(fg))
	})
}

// taskMonitorRow mirrors sessionRow: an icon chip, one ellipsized line, and an
// optional trailing status icon or trail renderer. Rows without an action stay
// plain rows so they never offer a click affordance they cannot honor.
func (a *nativeApp) taskMonitorRow(p palette, key string, icon *ui.SVG, iconColor style.Color, text, status string, trail func(), tooltip string, action func()) {
	children := func() {
		ui.Row().Style(style.Width(22), style.Height(22), style.Radius(6), style.Background(p.Chip), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Icon(icon).Style(style.FontSize(12), style.TextColor(iconColor))
		})
		ui.Text(text).Style(style.FontSize(11.5), style.TextColor(p.T.Text), style.SingleLine(true), style.Grow(1))
		if status != "" {
			taskMonitorStatusIcon(p, status)
		} else if trail != nil {
			trail()
		}
	}
	if action == nil {
		ui.Row().Style(style.Height(32), style.Padding(6, 8), style.Radius(9), style.Gap(11), style.Margin(0, 0, 2, 0), style.Align(style.Center)).Children(children)
		return
	}
	b := ui.ButtonBase().Key(key).Style(style.Height(32), style.Padding(6, 8), style.Radius(9), style.Gap(11), style.Margin(0, 0, 2, 0), style.Align(style.Center))
	b.Style(style.Hover(style.Background(p.Hover)))
	b.Children(children)
	b.Label(text).Tooltip(tooltip)
	b.OnClick(func() {
		action()

		a.repaint()
	})
}

// digestFloatingPanel 是对话区右侧的"提问小点轨"：每个我发给 AI 的消息渲染为
// 一个独立小点（上下留间隔，整轨在会话右侧垂直居中），不展示 AI 内容；悬停某点
// 在该点旁展开我的提问，点击小点把转录精确滚到该轮对话的开始。
func (a *nativeApp) digestFloatingPanel(p palette) {
	pips := a.conversationUserPips(12)
	if len(pips) == 0 {
		return
	}
	shadow := style.RGBA(0, 0, 0, 0.18)
	if a.dark {
		shadow = style.RGBA(0, 0, 0, 0.42)
	}
	ui.Overlay(func() {
		// The rail hugs the chat area's right edge: it must stay clear of the
		// task monitor dock instead of floating over its cards, so the inset
		// follows the dock's spring.
		inset := float32(12)
		if a.taskMonitor {
			inset += nativeTaskMonitorWidth
		}
		rail := ui.Column().Key("digest-rail").Style(style.Position(style.Absolute), style.Top(style.Percent(
			50)), style.Gap(10), style.Align(style.Center)).Style(style.TranslatePercent(0, -50))
		rail.Style(style.Right(inset))
		rail.Children(func() {
			for _, pipTurn := range pips {
				pipTurn := pipTurn
				b := ui.ButtonBase().Key("digest-pip:"+pipTurn.UserID).Style(style.Width(18), style.Height(18), style.Radius(9), style.Justify(style.Center), style.Align(style.Center))
				hovered := ui.NewSignal(false)
				b.OnHover(hovered.Set)
				b.Style(style.Hover(style.Background(p.Active)))
				b.Children(func() {
					ui.Box().Style(style.Dynamic(func() style.Attr {
						color := p.T.TextMuted.Alpha(0.55)
						size := float32(10)
						if hovered.Get() {
							color = p.T.Accent
							size = 12
						}
						return style.Of(style.Width(size), style.Height(size), style.Radius(size/2), style.Background(color))
					}))
				})
				b.Label(pipTurn.User).Tooltip(T("悬停查看我发给 AI 的内容"))
				if pipTurn.User != "" {
					ui.Show(hovered, func() {
						// 展开锚定在悬浮点左侧并纵向居中于该点，只显示我的提问内容。
						ui.Column().Key("digest-peek:"+pipTurn.UserID).Style(style.Position(style.Absolute), style.Right(24), style.Top(style.Percent(50)), style.Width(240), style.Padding(10, 12), style.Gap(4), style.Radius(10), style.Background(p.Composer), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: shadow})).Style(style.TranslatePercent(0, -50)).
							Material(kit.PopupSurface(p.Composer)).
							HitTest(func(x, y float32, r ui.Rect) bool { return false }).
							Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
									ui.Icon(iconChat).Style(style.FontSize(11), style.TextColor(p.T.Accent))
									ui.Text(T("我发给 AI 的内容")).Style(style.FontSize(9.5), style.FontWeight(650), style.TextColor(p.T.TextMuted))
								})
								ui.Text(pipTurn.User).Style(style.FontSize(11), style.TextColor(p.T.Text), style.LineHeight(1.45), style.MaxLines(4))
								ui.Text(T("点击跳转到该轮")).Style(style.FontSize(9), style.TextColor(p.T.TextMuted.Alpha(0.8)))
							})
					})
				}
				b.OnClick(func() {
					a.jumpToDigestTurn(pipTurn.UserID)

					a.repaint()
				})
			}
		})
	})
}

// taskMonitorSectionHeader 是任务监控 dock 的专用分区标题：标题 + 数量小胶囊，
// 比侧栏分区更宽松的上下留白，让监控卡片之间有呼吸感。
func taskMonitorSectionHeader(p palette, title string, count int) {
	ui.Row().Style(style.Align(style.Center), style.Height(30), style.Padding(14, 8, 6, 8), style.Gap(6)).Children(func() {
		ui.Text(T(title)).Style(style.FontSize(11), style.FontWeight(650), style.LetterSpacing(0.4), style.TextColor(p.T.TextMuted))
		if count > 0 {
			ui.Box().Style(style.Padding(1, 6), style.Radius(999), style.Background(p.Chip)).Children(func() {
				ui.Textf("%d", count).Style(style.FontSize(9), style.FontWeight(650), style.TextColor(p.T.TextMuted))
			})
		}
	})
}

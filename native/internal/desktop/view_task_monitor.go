package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// nativeTaskMonitorWidth is the right dock's fixed width; the host springs
// between it and zero exactly like the shell sidebar.
const nativeTaskMonitorWidth float32 = 320

// taskMonitorHost mirrors sidebarHost: a keyed column whose width springs
// between 0 and the dock width. The panel is a fixed-width absolute child so
// the spring clips it instead of reflowing its rows.
func (a *nativeApp) taskMonitorHost(c *ui.Context, p palette) {
	target := float32(0)
	border := float32(0)
	if a.taskMonitor {
		target = nativeTaskMonitorWidth
		border = 1
	}
	host := ui.Column(c).Key("shell-task-monitor").FillHeight().ClipX().
		Background(p.Sidebar).BorderWidth(0, 0, 0, border).BorderColor(p.T.Border)
	host.Width(host.AnimateTo("width", target, nativeSidebarAnimation))
	host.Children(func() {
		if !a.taskMonitor {
			return
		}
		panel := ui.Column(c).Key("shell-task-monitor-panel").
			Absolute().Right(0).Top(0).Bottom(0).Width(nativeTaskMonitorWidth)
		panel.Transition(nativeSidebarContentTransition)
		panel.Children(func() { a.taskMonitorView(c, p) })
	})
}

func (a *nativeApp) taskMonitorView(c *ui.Context, p palette) {
	ui.Column(c).Width(nativeTaskMonitorWidth).FillHeight().Background(p.Sidebar).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(10, 12, 8, 14).Children(func() {
			ui.Text(c, T("任务监控")).FontSize(12).FontWeight(650).TextColor(p.T.Text).SingleLine().Grow(1)
			iconButton(c, p, iconRefresh, "刷新监控数据", 13, func() { a.refreshTaskMonitorCatalogs() })
			iconButton(c, p, iconPanelRight, "隐藏任务监控", 13, func() { a.toggleTaskMonitor() })
		})
		ui.Box(c).Height(1).Background(p.T.Border)
		ui.Scroll(c).Grow(1).Padding(8, 14, 24, 14).Children(func() {
			a.taskMonitorSummary(c, p)
			a.taskMonitorConversationDigest(c, p)
			a.taskMonitorEnvironment(c, p)
			a.taskMonitorSubagentSection(c, p)
			a.taskMonitorProcessSection(c, p)
			a.taskMonitorCatalogSection(c, p)
			a.taskMonitorArtifactSection(c, p)
			a.taskMonitorFileChangeSection(c, p)
		})
	})
}

func (a *nativeApp) taskMonitorSummary(c *ui.Context, p palette) {
	ui.Column(c).Padding(14, 16, 14, 16).Radius(14).Background(p.T.Surface).Border(1, p.T.Border).Gap(8).Children(func() {
		title := a.sessionTitle()
		if title == "" {
			title = T("未命名会话")
		}
		// Real session titles run long: two lines then ellipsis keep the card
		// from squeezing every title into one hard-truncated line.
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.T.Text).LineHeight(1.35).MaxLines(2)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if a.running {
				statusPill(c, p, "running")
			} else {
				badge(c, p, "空闲")
			}
			if a.mode != "" {
				badge(c, p, a.mode)
			}
		})
		// The meta rows share one icon+ellipsized-line anatomy so no value can
		// ride into the card's padding edge.
		ui.Column(c).Gap(5).Children(func() {
			if a.modelLabel != "" {
				taskMonitorMetaRow(c, p, iconCpu, a.modelLabel)
			}
			if a.usageSize > 0 {
				line := Tf("上下文 %d / %d", a.usageUsed, a.usageSize)
				if a.usageCost > 0 {
					line += " · " + Tf("费用 %.4f %s", a.usageCost, a.usageCurrency)
				}
				taskMonitorMetaRow(c, p, iconList, line)
			}
		})
	})
}

// taskMonitorMetaRow is one muted metadata line in the summary card: a small
// icon and one ellipsized line that stays inside the card's padding.
func taskMonitorMetaRow(c *ui.Context, p palette, icon *ui.SVG, text string) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Icon(c, icon).FontSize(10).TextColor(p.T.TextMuted)
		ui.Text(c, text).FontSize(9.5).TextColor(p.T.TextMuted).SingleLine().Grow(1)
	})
}

// taskMonitorConversationDigest 渲染"对话摘要"悬浮卡：平时收起为一行最新
// AI 摘要；鼠标悬浮时弹簧展开为最近三轮「我/AI」对照，帮助在同一会话里快速
// 找回上下文与区分双方发言。纯会话内容投影，不产生新状态。
func (a *nativeApp) taskMonitorConversationDigest(c *ui.Context, p palette) {
	turns := a.conversationDigest(3)
	card := ui.Column(c).Key("tm-digest").Radius(12).Background(p.T.Surface).Border(1, p.T.Border).ClipY().Gap(6).
		Margin(12, 0, 0, 0)
	card.Height(card.AnimateTo("digest-height", digestCardHeight(turns, card.Hovered()), nativeSidebarAnimation))
	card.Children(func() {
		hovered := card.Hovered()
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(12, 14, 4, 14).Children(func() {
			ui.Icon(c, iconChat).FontSize(13).TextColor(p.T.Accent)
			ui.Text(c, T("对话摘要")).FontSize(11).LineHeight(1.5).FontWeight(650).TextColor(p.T.Text).Grow(1)
			hint := T("悬停展开")
			if hovered {
				hint = T("最近三轮")
			}
			ui.Text(c, hint).FontSize(9).TextColor(p.T.TextMuted.Alpha(0.85))
		})
		if len(turns) == 0 {
			ui.Text(c, T("暂无对话内容")).FontSize(10).LineHeight(1.5).TextColor(p.T.TextMuted).Padding(0, 12, 8, 12)
			return
		}
		if !hovered {
			last := turns[len(turns)-1]
			line := last.Assistant
			if line == "" {
				line = last.User
			}
			ui.Text(c, line).FontSize(10).LineHeight(1.5).TextColor(p.T.TextMuted).SingleLine().Padding(0, 14, 12, 14)
			return
		}
		ui.Column(c).Padding(0, 10, 12, 10).Gap(5).Children(func() {
			for _, turn := range turns {
				turn := turn
				// 每一轮是可点击的锚点：点击把转录滚到该轮用户消息所在行。
				// 按钮子节点填满行宽并左对齐：短轮次不再被 ButtonBase 居中，
				// 长文本在内边距内省略号截断，而不是顶到卡片边缘。
				b := ui.ButtonBase(c.Key("digest-dock-jump:"+turn.UserID)).Padding(3, 5).Radius(7).Gap(2).
					Justify(ui.Start)
				if b.Hovered() {
					b.Background(p.Hover)
				}
				b.Children(func() {
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Row(c).AlignItems(ui.Start).Gap(7).Children(func() {
							ui.Box(c).Padding(1, 5).Radius(5).Background(p.Active).Children(func() {
								ui.Text(c, T("我")).FontSize(8.5).FontWeight(700).TextColor(p.T.Accent)
							})
							ui.Text(c, turn.User).FontSize(10).LineHeight(1.5).TextColor(p.T.Text).SingleLine().Grow(1)
						})
						if turn.Assistant != "" {
							ui.Row(c).AlignItems(ui.Start).Gap(7).Children(func() {
								ui.Box(c).Padding(1, 5).Radius(5).Background(p.OkBg).Children(func() {
									ui.Text(c, "AI").FontSize(8.5).FontWeight(700).TextColor(p.T.Success)
								})
								ui.Text(c, turn.Assistant).FontSize(10).LineHeight(1.5).TextColor(p.T.TextMuted).SingleLine().Grow(1)
							})
						}
					})
				})
				b.Label(T("跳转到该轮开始")).Tooltip(T("跳转到该轮开始"))
				if b.Clicked() {
					a.jumpToDigestTurn(turn.UserID)
				}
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

func (a *nativeApp) taskMonitorEnvironment(c *ui.Context, p palette) {
	taskMonitorSectionHeader(c, p, "环境信息", 0)
	cwd := a.taskMonitorCwd()
	if cwd == "" {
		taskMonitorEmpty(c, p, "暂无环境信息")
		return
	}
	a.taskMonitorRow(c, p, "tm-env-cwd", iconFolder, p.T.TextMuted, cwd, "", nil, cwd, nil)
	if a.mode != "" {
		a.taskMonitorRow(c, p, "tm-env-mode", iconSliders, p.T.TextMuted, T("模式")+" · "+a.mode, "", nil, a.mode, nil)
	}
	if a.modelLabel != "" {
		a.taskMonitorRow(c, p, "tm-env-model", iconCpu, p.T.TextMuted, T("模型")+" · "+a.modelLabel, "", nil, a.modelLabel, nil)
	}
	state := T("空闲")
	if a.running {
		state = T("正在此进程执行")
	}
	a.taskMonitorRow(c, p, "tm-env-run", iconServer, p.T.TextMuted, T("执行状态")+" · "+state, "", nil, state, nil)
}

func (a *nativeApp) taskMonitorSubagentSection(c *ui.Context, p palette) {
	if !a.subagentCapable() {
		return
	}
	agents := a.taskMonitorSubagents()
	taskMonitorSectionHeader(c, p, "子智能体", len(agents))
	if len(agents) == 0 {
		taskMonitorEmpty(c, p, "暂无子智能体")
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
		a.taskMonitorRow(c, p, fmt.Sprintf("tm-agent:%s:%d", agentID, i), iconUsers, p.T.Accent, name, status, nil, name, func() {
			a.openSubagentPanelFor(agentID)
		})
	}
}

func (a *nativeApp) taskMonitorProcessSection(c *ui.Context, p palette) {
	procs := a.taskMonitorProcesses()
	taskMonitorSectionHeader(c, p, "后台进程", len(procs))
	if len(procs) == 0 {
		taskMonitorEmpty(c, p, "暂无后台进程")
		return
	}
	shown := procs
	if !a.taskMonitorProcsExpanded && len(shown) > 6 {
		shown = shown[len(shown)-6:]
	}
	for i, m := range shown {
		text := strings.TrimPrefix(m.ToolTitle, "bash: ")
		a.taskMonitorRow(c, p, fmt.Sprintf("tm-proc:%s:%d", m.ToolID, i), iconTerminal, p.T.TextMuted, text, m.ToolStatus, nil, m.ToolTitle, nil)
	}
	if len(procs) > 6 {
		label := Tf("查看更多 (%d)", len(procs)-6)
		if a.taskMonitorProcsExpanded {
			label = T("收起")
		}
		b := ui.ButtonBase(c.Key("tm-procs-more")).Height(24).Padding(2, 8).Radius(6)
		if b.Hovered() {
			b.Background(p.Hover)
		}
		b.Children(func() {
			ui.Text(c, label).FontSize(10.5).TextColor(p.T.TextMuted)
		})
		if b.Clicked() {
			a.taskMonitorProcsExpanded = !a.taskMonitorProcsExpanded
		}
	}
}

func (a *nativeApp) taskMonitorCatalogSection(c *ui.Context, p palette) {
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
	taskMonitorSectionHeader(c, p, "技能与 MCP", total)
	if !fresh {
		taskMonitorEmpty(c, p, "正在读取…")
		return
	}
	failed := false
	for _, errText := range []string{cats.SkillsErr, cats.GlobalMCPErr, cats.ProjectMCPErr} {
		if errText == "" {
			continue
		}
		failed = true
		ui.Text(c, T(errText)).FontSize(10).TextColor(p.T.Danger).Padding(4, 8, 6, 8).LineHeight(1.35)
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
			trail := func() { taskMonitorChip(c, p, label, bg, fg) }
			a.taskMonitorRow(c, p, fmt.Sprintf("tm-skill:%s:%d", s.Name, i), iconZap, p.T.TextMuted, s.Name, "", trail, s.Name, nil)
			count++
		}
	}
	if mcpFeature {
		count += a.taskMonitorMCPRows(c, p, cats.GlobalServers, "global", "全局 MCP")
		count += a.taskMonitorMCPRows(c, p, cats.ProjectServers, "project", "项目 MCP")
	}
	if count == 0 && !failed {
		taskMonitorEmpty(c, p, "暂无技能与 MCP")
	}
}

// taskMonitorMCPRows renders one MCP scope's servers. The row carries the same
// enabled/disabled vocabulary as skills, and the scope stays in the tooltip so
// a global and a project entry with the same name remain distinguishable.
func (a *nativeApp) taskMonitorMCPRows(c *ui.Context, p palette, servers []taskMonitorServer, scopeKey, scopeLabel string) int {
	for i, s := range servers {
		label, bg, fg := T("已停用"), p.Chip, p.T.TextMuted
		if mcpServerEnabled(s) {
			label, bg, fg = T("已启用"), p.OkBg, p.T.Success
		}
		trail := func() { taskMonitorChip(c, p, label, bg, fg) }
		tooltip := s.Name + " · " + T(scopeLabel)
		a.taskMonitorRow(c, p, fmt.Sprintf("tm-mcp:%s:%s:%d", scopeKey, s.Name, i), iconServer, p.T.TextMuted, s.Name, "", trail, tooltip, nil)
	}
	return len(servers)
}

func (a *nativeApp) taskMonitorArtifactSection(c *ui.Context, p palette) {
	arts := a.taskMonitorArtifacts()
	taskMonitorSectionHeader(c, p, "制品", len(arts))
	if len(arts) == 0 {
		taskMonitorEmpty(c, p, "暂无制品")
		return
	}
	for i, m := range arts {
		icon, color := taskMonitorFileIcon(p, m.Filename, m.MediaType)
		var trail func()
		if m.ArtifactSize > 0 {
			size := humanBytes(int64(m.ArtifactSize))
			trail = func() { taskMonitorValue(c, p, size) }
		}
		msg := m
		var action func()
		if !m.ArtifactFromToolCall {
			action = func() { a.openArtifactPreview(msg) }
		}
		a.taskMonitorRow(c, p, fmt.Sprintf("tm-artifact:%s:%d", m.ArtifactID, i), icon, color, m.Filename, "", trail, m.Filename, action)
	}
}

// taskMonitorFileChangeSection renders the current worktree changes read
// directly from `git status` in the session cwd. It is a live projection of
// the working tree, not a persisted run ledger.
func (a *nativeApp) taskMonitorFileChangeSection(c *ui.Context, p palette) {
	cats := a.taskMonitorCatalogs
	currentCwd := a.taskMonitorCwd()
	if currentCwd == "" {
		taskMonitorSectionHeader(c, p, "变更", 0)
		taskMonitorEmpty(c, p, "暂无变更")
		return
	}
	fresh := cats.Loaded && cats.Cwd == currentCwd
	count := 0
	if fresh {
		count = len(cats.Changes)
	}
	taskMonitorSectionHeader(c, p, "变更", count)
	if !fresh {
		taskMonitorEmpty(c, p, "正在读取…")
		return
	}
	if cats.ChangesNotRepo {
		taskMonitorEmpty(c, p, "当前工作目录不是 Git 仓库")
		return
	}
	if cats.ChangesErr != "" {
		ui.Text(c, T("读取 Git 变更失败：")+cats.ChangesErr).FontSize(10).TextColor(p.T.Danger).Padding(4, 8, 6, 8).LineHeight(1.35)
		return
	}
	if count == 0 {
		taskMonitorEmpty(c, p, "暂无变更")
		return
	}
	for i, file := range cats.Changes {
		icon, color := taskMonitorFileIcon(p, file.Path, "")
		var trail func()
		change := file.Change
		trail = func() { taskMonitorChangeChip(c, p, change) }
		a.taskMonitorRow(c, p, fmt.Sprintf("tm-file:%d:%s", i, file.Path), icon, color, filepath.Base(file.Path), "", trail, file.Path, nil)
	}
}

// taskMonitorChangeChip maps a git status change kind to a semantic chip.
func taskMonitorChangeChip(c *ui.Context, p palette, change string) {
	switch change {
	case "added":
		taskMonitorChip(c, p, T("新增文件"), p.OkBg, p.T.Success)
	case "modified":
		taskMonitorChip(c, p, T("修改文件"), p.WarnBg, p.T.Warning)
	case "deleted":
		taskMonitorChip(c, p, T("删除文件"), p.ErrorBg, p.T.Danger)
	case "renamed":
		taskMonitorChip(c, p, T("重命名文件"), p.Chip, p.T.Accent)
	case "conflict":
		taskMonitorChip(c, p, T("冲突文件"), p.ErrorBg, p.T.Danger)
	default:
		taskMonitorChip(c, p, change, p.Chip, p.T.TextMuted)
	}
}

// taskMonitorFileIcon gives each produced content type its own mark and color.
func taskMonitorFileIcon(p palette, name, mediaType string) (*ui.SVG, ui.Color) {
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

func taskMonitorEmpty(c *ui.Context, p palette, text string) {
	ui.Text(c, T(text)).FontSize(10.5).TextColor(p.T.TextMuted).Padding(6, 10, 10, 10)
}

func taskMonitorStatusIcon(c *ui.Context, p palette, status string) {
	switch status {
	case "completed":
		ui.Icon(c, iconCheck).FontSize(12).TextColor(p.T.Success)
	case "failed":
		ui.Icon(c, iconAlert).FontSize(12).TextColor(p.T.Danger)
	case "cancelled":
		ui.Icon(c, iconX).FontSize(12).TextColor(p.T.TextMuted)
	default:
		ui.Icon(c, iconClock).FontSize(12).TextColor(p.T.Warning)
	}
}

// taskMonitorValue 是行尾的弱化读数文本（大小等）。
func taskMonitorValue(c *ui.Context, p palette, text string) {
	ui.Text(c, text).FontSize(9.5).TextColor(p.T.TextMuted).SingleLine()
}

// taskMonitorChip 是行尾状态小胶囊：浅染底 + 语义色文字，与徽标同一词汇。
func taskMonitorChip(c *ui.Context, p palette, label string, bg, fg ui.Color) {
	ui.Box(c).Padding(1, 6).Radius(999).Background(bg).Children(func() {
		ui.Text(c, label).FontSize(9).FontWeight(600).TextColor(fg)
	})
}

// taskMonitorRow mirrors sessionRow: an icon chip, one ellipsized line, and an
// optional trailing status icon or trail renderer. Rows without an action stay
// plain rows so they never offer a click affordance they cannot honor.
func (a *nativeApp) taskMonitorRow(c *ui.Context, p palette, key string, icon *ui.SVG, iconColor ui.Color, text, status string, trail func(), tooltip string, action func()) {
	children := func() {
		ui.Row(c).Width(22).Height(22).Radius(6).Background(p.Chip).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(12).TextColor(iconColor)
		})
		ui.Text(c, text).FontSize(11.5).TextColor(p.T.Text).SingleLine().Grow(1)
		if status != "" {
			taskMonitorStatusIcon(c, p, status)
		} else if trail != nil {
			trail()
		}
	}
	if action == nil {
		ui.Row(c).Height(32).Padding(6, 8).Radius(9).Gap(11).Margin(0, 0, 2, 0).AlignItems(ui.Center).Children(children)
		return
	}
	b := ui.ButtonBase(c.Key(key)).Height(32).Padding(6, 8).Radius(9).Gap(11).Margin(0, 0, 2, 0).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(children)
	b.Label(text).Tooltip(tooltip)
	if b.Clicked() {
		action()
	}
}

// digestFloatingPanel 是对话区右侧的"提问小点轨"：每个我发给 AI 的消息渲染为
// 一个独立小点（上下留间隔，整轨在会话右侧垂直居中），不展示 AI 内容；悬停某点
// 在该点旁展开我的提问，点击小点把转录精确滚到该轮对话的开始。
func (a *nativeApp) digestFloatingPanel(c *ui.Context, p palette) {
	pips := a.conversationUserPips(12)
	if len(pips) == 0 {
		return
	}
	shadow := ui.RGBA(0, 0, 0, 0.18)
	if a.dark {
		shadow = ui.RGBA(0, 0, 0, 0.42)
	}
	ui.Overlay(c, func() {
		// The rail hugs the chat area's right edge: it must stay clear of the
		// task monitor dock instead of floating over its cards, so the inset
		// follows the dock's spring.
		inset := float32(12)
		if a.taskMonitor {
			inset += nativeTaskMonitorWidth
		}
		rail := ui.Column(c).Key("digest-rail").Absolute().
			TopPercent(50).TranslatePercent(0, -50).Gap(10).AlignItems(ui.Center)
		rail.Right(rail.AnimateTo("digest-rail-right", inset, nativeSidebarAnimation))
		rail.Children(func() {
			for _, pipTurn := range pips {
				pipTurn := pipTurn
				b := ui.ButtonBase(c.Key("digest-pip:"+pipTurn.UserID)).Size(18, 18).Radius(9).
					Justify(ui.Center).AlignItems(ui.Center)
				hovered := b.Hovered()
				if hovered {
					b.Background(p.Active)
				}
				b.Children(func() {
					color := p.T.TextMuted.Alpha(0.55)
					size := float32(10)
					if hovered {
						color = p.T.Accent
						size = 12
					}
					ui.Box(c).Width(size).Height(size).Radius(size / 2).Background(color)
				})
				b.Label(pipTurn.User).Tooltip(T("悬停查看我发给 AI 的内容"))
				if hovered && pipTurn.User != "" {
					// 展开锚定在悬浮点左侧并纵向居中于该点，只显示我的提问内容。
					ui.Column(c).Key("digest-peek:"+pipTurn.UserID).Absolute().Right(24).TopPercent(50).
						TranslatePercent(0, -50).Width(240).Padding(10, 12).Gap(4).Radius(10).
						Background(p.Composer).Border(1, p.T.Border).
						Shadow(0, 10, 28, 0, shadow).
						Material(kit.PopupSurface(c, p.Composer)).
						HitTest(func(x, y float32, r ui.Rect) bool { return false }).
						Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Icon(c, iconChat).FontSize(11).TextColor(p.T.Accent)
								ui.Text(c, T("我发给 AI 的内容")).FontSize(9.5).FontWeight(650).TextColor(p.T.TextMuted)
							})
							ui.Text(c, pipTurn.User).FontSize(11).TextColor(p.T.Text).LineHeight(1.45).MaxLines(4)
							ui.Text(c, T("点击跳转到该轮")).FontSize(9).TextColor(p.T.TextMuted.Alpha(0.8))
						})
				}
				if b.Clicked() {
					a.jumpToDigestTurn(pipTurn.UserID)
				}
			}
		})
	})
}

// taskMonitorSectionHeader 是任务监控 dock 的专用分区标题：标题 + 数量小胶囊，
// 比侧栏分区更宽松的上下留白，让监控卡片之间有呼吸感。
func taskMonitorSectionHeader(c *ui.Context, p palette, title string, count int) {
	ui.Row(c).AlignItems(ui.Center).Height(30).Padding(14, 8, 6, 8).Gap(6).Children(func() {
		ui.Text(c, T(title)).FontSize(11).FontWeight(650).LetterSpacing(0.4).TextColor(p.T.TextMuted)
		if count > 0 {
			ui.Box(c).Padding(1, 6).Radius(999).Background(p.Chip).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", count)).FontSize(9).FontWeight(650).TextColor(p.T.TextMuted)
			})
		}
	})
}

package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// subagentDialog projects the read-only child-agent roster and transcript.
func (a *nativeApp) subagentDialog(c *ui.Context, p palette) {
	if !a.subagentCapable() || !a.subagent.Open {
		return
	}
	panel := &a.subagent
	dialog := kit.Dialog(c, "subagent-panel", &panel.Open, func(backdrop, dialog ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.55))
		dialog.Width(760).Padding(18).Radius(14).Background(p.T.Background).
			Border(1, p.T.Border).Gap(10)
		dialog.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconUsers).FontSize(16).TextColor(p.T.Accent)
				ui.Column(c).Gap(1).Grow(1).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, T("子代理")).FontSize(14).FontWeight(650).TextColor(p.T.Text)
						badge(c, p, "只读")
						if running, total := subagentRunSummary(panel.Agents); total > 0 {
							ui.Text(c, Tf("%d 个成员 · %d 运行中", total, running)).
								FontSize(10).TextColor(p.T.TextMuted)
						}
					})
					ui.Text(c, T("只读投影：子代理列表与已发生的子会话事件；不会创建或驱动子代理。")).FontSize(10).TextColor(p.T.TextMuted)
				})
				refresh := ui.Button(c.Key("subagent-refresh"), T("刷新")).Label(T("刷新子代理"))
				refresh.Disabled(panel.Loading || panel.LoadingMsg)
				if refresh.Clicked() && !panel.Loading && !panel.LoadingMsg {
					a.loadSubagents()
				}
				closeBtn := ui.Button(c.Key("subagent-close"), T("关闭")).Label(T("关闭子代理面板"))
				if closeBtn.Clicked() {
					a.closeSubagentPanel()
				}
			})
			if panel.Loading && !panel.Loaded {
				ui.Text(c, T("正在读取子代理…")).FontSize(11).TextColor(p.T.TextMuted)
				return
			}
			if panel.Err != "" {
				ui.Column(c).Padding(10).Radius(9).Background(p.ErrorBg).
					Border(1, ui.RGBA(255, 107, 107, 0.28)).Children(func() {
					ui.Text(c, T(panel.Err)).FontSize(11).TextColor(p.T.Danger).Selectable()
				})
			}
			if len(panel.Agents) == 0 {
				ui.Text(c, T("当前会话没有子代理或团队成员记录。")).FontSize(11.5).TextColor(p.T.TextMuted).Padding(12, 4)
				return
			}
			ui.Row(c).Grow(1).AlignItems(ui.Start).Gap(12).Children(func() {
				ui.Column(c).Width(220).Gap(5).Children(func() {
					ui.Text(c, T("成员")).FontSize(10).FontWeight(700).TextColor(p.T.TextMuted)
					ui.Scroll(c).Height(300).Children(func() {
						ui.Column(c).Gap(4).Children(func() {
							for _, agent := range panel.Agents {
								a.subagentRow(c, p, agent)
							}
						})
					})
				})
				ui.Column(c).Grow(1).Gap(5).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						if info, ok := a.subagentSelectedInfo(); ok {
							ui.Text(c, subagentDisplayName(info)).FontSize(12).FontWeight(650).TextColor(p.T.Text).Grow(1).SingleLine()
							statusPill(c, p, info.Status)
						} else {
							ui.Text(c, T("选择一个子代理")).FontSize(11).TextColor(p.T.TextMuted).Grow(1)
						}
						if panel.LoadingMsg {
							statusPill(c, p, "running")
						}
					})
					if panel.Status != "" {
						ui.Text(c, T(panel.Status)).FontSize(10).TextColor(p.T.Danger).SingleLine()
					}
					ui.Scroll(c).Height(300).Children(func() {
						ui.Column(c).Gap(10).Children(func() {
							messages := panel.Messages
							if len(messages) == 0 && len(panel.Updates) > 0 {
								messages = reduceSubagentUpdates(panel.SessionID, panel.Updates)
							}
							if len(messages) == 0 && !panel.LoadingMsg {
								ui.Text(c, T("没有可显示的子代理事件")).FontSize(11).TextColor(p.T.TextMuted)
								return
							}
							for _, message := range messages {
								a.messageRow(c, p, message)
							}
						})
					})
				})
			})
		})
	})
	if dialog.Dismissed() {
		a.closeSubagentPanel()
	}
}

func (a *nativeApp) subagentRow(c *ui.Context, p palette, agent subagentInfoView) {
	panel := &a.subagent
	active := panel.Selected == agent.AgentID
	b := ui.ButtonBase(c.Key("subagent:"+agent.AgentID)).WidthPercent(100).Padding(7, 9).Radius(8).
		AlignItems(ui.Center).Gap(7).Border(1, p.T.Border)
	if active {
		b.Background(p.Active)
	} else if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Icon(c, iconUsers).FontSize(13).TextColor(p.T.Accent)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, subagentDisplayName(agent)).FontSize(11).FontWeight(600).TextColor(p.T.Text).SingleLine()
			meta := strings.TrimSpace(agent.MemberRole)
			if meta == "" {
				meta = Tf("%d 条消息", agent.MessageCount)
			}
			ui.Text(c, meta).FontSize(9.5).TextColor(p.T.TextMuted).SingleLine()
		})
		statusPill(c, p, agent.Status)
	})
	b.Label(Tf("查看子代理 %s", subagentDisplayName(agent)))
	if b.Clicked() {
		a.selectSubagent(agent.AgentID)
	}
}

// subagentCard projects one canonical child lifecycle event inline in the
// transcript, mirroring Desktop's SubagentCard. Clicking it opens the
// read-only panel focused on that child; the Runtime stays the transcript
// and status authority.
func (a *nativeApp) subagentCard(c *ui.Context, p palette, m *chatMessage) {
	b := ui.ButtonBase(c.Key(m.ID)).WidthPercent(100).MaxWidth(780).Margin(0, ui.Auto).
		Radius(10).Background(p.Thought).Border(1, p.T.Border).Padding(8, 12)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Column(c).WidthPercent(100).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, iconUsers).FontSize(14).TextColor(p.T.Accent)
				ui.Text(c, T("子代理")+" · "+m.SubagentTitle).FontSize(11.5).FontWeight(600).
					TextColor(p.T.Text).Grow(1).SingleLine()
				statusPill(c, p, m.SubagentStatus)
			})
			detail := make([]string, 0, 2)
			if m.SubagentRole != "" {
				detail = append(detail, m.SubagentRole)
			}
			if m.SubagentExpertID != "" {
				detail = append(detail, m.SubagentExpertID)
			}
			if len(detail) > 0 {
				ui.Text(c, strings.Join(detail, " · ")).FontSize(10).TextColor(p.T.TextMuted).SingleLine()
			}
		})
	})
	b.Label(Tf("查看子代理 %s", m.SubagentTitle))
	if b.Clicked() {
		a.openSubagentPanelFor(m.SubagentID)
	}
}

// subagentSummaryButton is the header entry with Desktop's live counts: the
// running/total projection comes from the canonical event roster, and a
// failed child adds a danger dot. Without children it stays a plain icon.
func (a *nativeApp) subagentSummaryButton(c *ui.Context, p palette) {
	total, running, failed := a.subagentSummary(a.currentSession)
	label := T("子代理")
	if total > 0 {
		if running > 0 {
			label = Tf("子代理 %d/%d 运行中", running, total)
		} else {
			label = Tf("子代理 %d", total)
		}
	}
	b := ui.ButtonBase(c.Key("subagent-summary")).Height(28).Padding(0, 7).Radius(7).
		Gap(5).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Icon(c, iconUsers).FontSize(15).TextColor(p.T.TextMuted)
		if total > 0 {
			ui.Text(c, label).FontSize(9.5).TextColor(p.T.TextMuted).SingleLine()
			if failed > 0 {
				ui.Box(c).Size(5, 5).Radius(3).Background(p.T.Danger)
			}
		}
	})
	b.Label(label).Tooltip(T("子代理"))
	if b.Clicked() {
		a.openSubagentPanel()
	}
}

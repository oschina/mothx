package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// subagentDialog projects the read-only child-agent roster and transcript.
func (a *nativeApp) subagentDialog(p palette) {
	if !a.subagentCapable() || !a.subagent.Open {
		return
	}
	panel := &a.subagent
	kit.Dialog("subagent-panel", &panel.Open, a.closeSubagentPanel, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(760)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(p.T.Background)).Style(s.BorderWidth(1), s.BorderColor(p.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconUsers).Style(s.FontSize(16), s.TextColor(p.T.Accent))
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(T("子代理")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(p.T.Text))
						badge(p, "只读")
						if running, total := subagentRunSummary(panel.Agents); total > 0 {
							ui.Text(Tf("%d 个成员 · %d 运行中", total, running)).
								Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
						}
					})
					ui.Text(T("只读投影：子代理列表与已发生的子会话事件；不会创建或驱动子代理。")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
				})
				refresh := ui.Button(T("刷新")).Key("subagent-refresh").Label(T("刷新子代理"))
				refresh.Disabled(panel.Loading || panel.LoadingMsg)
				refresh.OnClick(func() {
					if !panel.Loading && !panel.LoadingMsg {
						a.loadSubagents()

					}

					a.repaint()
				})
				closeBtn := ui.Button(T("关闭")).Key("subagent-close").Label(T("关闭子代理面板"))
				closeBtn.OnClick(func() {
					a.closeSubagentPanel()

					a.repaint()
				})
			})
			if panel.Loading && !panel.Loaded {
				ui.Text(T("正在读取子代理…")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				return
			}
			if panel.Err != "" {
				ui.Column().Style(s.Padding(10), s.Radius(9), s.Background(p.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28))).Children(func() {
					ui.Text(T(panel.Err)).Style(s.FontSize(11), s.TextColor(p.T.Danger)).Selectable()
				})
			}
			if len(panel.Agents) == 0 {
				ui.Text(T("当前会话没有子代理或团队成员记录。")).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted), s.Padding(12, 4))
				return
			}
			ui.Row().Style(s.Grow(1), s.Align(s.Start), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Width(220), s.Gap(5)).Children(func() {
					ui.Text(T("成员")).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(p.T.TextMuted))
					ui.ScrollView().Style(s.Height(300)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							for _, agent := range panel.Agents {
								a.subagentRow(p, agent)
							}
						})
					})
				})
				ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						if info, ok := a.subagentSelectedInfo(); ok {
							ui.Text(subagentDisplayName(info)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.Grow(1), s.SingleLine(true))
							statusPill(p, info.Status)
						} else {
							ui.Text(T("选择一个子代理")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted), s.Grow(1))
						}
						if panel.LoadingMsg {
							statusPill(p, "running")
						}
					})
					if panel.Status != "" {
						ui.Text(T(panel.Status)).Style(s.FontSize(10), s.TextColor(p.T.Danger), s.SingleLine(true))
					}
					ui.ScrollView().Style(s.Height(300)).Children(func() {
						ui.Column().Style(s.Gap(10)).Children(func() {
							messages := panel.Messages
							if len(messages) == 0 && len(panel.Updates) > 0 {
								messages = reduceSubagentUpdates(panel.SessionID, panel.Updates)
							}
							if len(messages) == 0 && !panel.LoadingMsg {
								ui.Text(T("没有可显示的子代理事件")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
								return
							}
							for _, message := range messages {
								a.messageRow(p, message)
							}
						})
					})
				})
			})
		})
	})
}

func (a *nativeApp) subagentRow(p palette, agent subagentInfoView) {
	panel := &a.subagent
	active := panel.Selected == agent.AgentID
	b := ui.ButtonBase().Key("subagent:"+agent.AgentID).Style(s.Width(s.Percent(100)), s.Padding(7, 9), s.Radius(8), s.Align(s.Center), s.Gap(7), s.BorderWidth(1), s.BorderColor(p.T.Border))
	if active {
		b.Style(s.Background(p.Active))
	} else {
		b.Style(s.Hover(s.Background(p.Hover)))
	}
	b.Children(func() {
		ui.Icon(iconUsers).Style(s.FontSize(13), s.TextColor(p.T.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(subagentDisplayName(agent)).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.T.Text), s.SingleLine(true))
			meta := strings.TrimSpace(agent.MemberRole)
			if meta == "" {
				meta = Tf("%d 条消息", agent.MessageCount)
			}
			ui.Text(meta).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
		})
		statusPill(p, agent.Status)
	})
	b.Label(Tf("查看子代理 %s", subagentDisplayName(agent)))
	b.OnClick(func() {
		a.selectSubagent(agent.AgentID)

		a.repaint()
	})
}

// subagentCard projects one canonical child lifecycle event inline in the
// transcript, mirroring Desktop's SubagentCard. Clicking it opens the
// read-only panel focused on that child; the Runtime stays the transcript
// and status authority.
func (a *nativeApp) subagentCard(p palette, m *chatMessage) {
	b := ui.ButtonBase().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Padding(8, 12))
	b.Style(s.Hover(s.Background(p.Hover)))
	b.Children(func() {
		ui.Column().Style(s.Width(s.Percent(100)), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(iconUsers).Style(s.FontSize(14), s.TextColor(p.T.Accent))
				ui.Text(T("子代理")+" · "+m.SubagentTitle).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.T.Text), s.Grow(1), s.SingleLine(true))
				statusPill(p, m.SubagentStatus)
			})
			detail := make([]string, 0, 2)
			if m.SubagentRole != "" {
				detail = append(detail, m.SubagentRole)
			}
			if m.SubagentExpertID != "" {
				detail = append(detail, m.SubagentExpertID)
			}
			if len(detail) > 0 {
				ui.Text(strings.Join(detail, " · ")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			}
		})
	})
	b.Label(Tf("查看子代理 %s", m.SubagentTitle))
	b.OnClick(func() {
		a.openSubagentPanelFor(m.SubagentID)

		a.repaint()
	})
}

// subagentSummaryButton is the header entry with Desktop's live counts: the
// running/total projection comes from the canonical event roster, and a
// failed child adds a danger dot. Without children it stays a plain icon.
func (a *nativeApp) subagentSummaryButton(p palette) {
	total, running, failed := a.subagentSummary(a.currentSession)
	label := T("子代理")
	if total > 0 {
		if running > 0 {
			label = Tf("子代理 %d/%d 运行中", running, total)
		} else {
			label = Tf("子代理 %d", total)
		}
	}
	b := ui.ButtonBase().Key("subagent-summary").Style(s.Height(28), s.Padding(0, 7), s.Radius(7), s.Gap(5), s.Align(s.Center), s.Justify(s.Center))
	b.Style(s.Hover(s.Background(p.Hover)))
	b.Children(func() {
		ui.Icon(iconUsers).Style(s.FontSize(15), s.TextColor(p.T.TextMuted))
		if total > 0 {
			ui.Text(label).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			if failed > 0 {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(p.T.Danger))
			}
		}
	})
	b.Label(label).Tooltip(T("子代理"))
	b.OnClick(func() {
		a.openSubagentPanel()

		a.repaint()
	})
}

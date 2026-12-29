package desktop

import (
	"github.com/oschina/mothx/native/internal/kit"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the timer local to the mounted row. A scroll or resolution disposes
// the timer along with its label, even if the deadline has not elapsed.
func decisionCountdown(p palette, deadline time.Time) {
	ctx := ui.Current()
	label := ui.NewSignal(decisionDeadlineLabel(deadline))
	ui.Text(label).Style(s.FontSize(10.5), s.TextColor(p.T.Warning), s.SingleLine(true))
	var cancel func()
	var tick func()
	tick = func() {
		label.Set(decisionDeadlineLabel(deadline))
		if time.Now().Before(deadline) {
			cancel = ctx.After(time.Second, tick)
		}
	}
	cancel = ctx.After(time.Second, tick)
	ui.OnCleanup(func() { cancel() })
}

// decisionCard projects an Approval/Question reverse request inline in the
// transcript. Resolution stays first-response-wins on the Runtime side; this
// client only keeps the card's local resolved label and sends the canonical
// JSON-RPC response.
func (a *nativeApp) decisionCard(p palette, message *chatMessage) {
	d := message.Decision
	if d == nil {
		return
	}
	id := decisionIDString(d.ID)
	border := p.T.Warning
	if d.Resolved {
		border = p.T.Border
	}
	ui.Column().Key(message.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(border), s.Gap(8), s.Padding(10, 12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			icon := iconAlert
			if d.Kind == "question" || d.Kind == "elicitation" {
				icon = iconSpark
			}
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(border))
			ui.Text(T(d.Title)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.Grow(1), s.SingleLine(true))
			if !d.Resolved {
				d.deadlineChanged = ui.NewSignal(d.Deadline)
				ui.DynamicOn(d.deadlineChanged.Get, func(deadline time.Time) {
					if !deadline.IsZero() {
						decisionCountdown(p, deadline)
					}
				})
			}
		})
		if d.Prompt != "" {
			ui.Text(d.Prompt).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted)).Selectable()
		}
		if d.Kind == "permission" {
			switch d.ReviewStatus {
			case "reviewing":
				if !d.Resolved {
					label := T("AI 正在代理审批中…")
					ui.Column().Style(s.Gap(7), s.Padding(10, 12), s.Radius(8), s.Background(p.Active)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
							ui.Icon(iconSpark).Style(s.FontSize(16), s.TextColor(p.T.Accent))
							ui.Text(label).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.T.Text))
						})
						ui.ProgressBar(-1.0).Label(label).Style(s.Width(s.Percent(100)), s.Height(6), s.Background(p.T.Border), s.TextColor(p.T.Accent))
					})
				}
			case "manual":
				ui.Text(T("AI 已转人工确认")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
			case "allow":
				if !d.Resolved {
					ui.Text(T("AI 已允许本次操作")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				}
			case "deny":
				if !d.Resolved {
					ui.Text(T("AI 已拒绝本次操作")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				}
			}
			if input := prettyToolInput(d.RawInput); input != "" {
				ui.Text(input).Style(s.Font("monospace"), s.FontSize(10), s.Padding(7, 9), s.Radius(7), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border), s.MaxLines(12)).Selectable()
			}
		}
		if d.sending || d.takingOver {
			label := T("提交中…")
			if d.takingOver {
				label = T("接管中…")
			}
			ui.Text(label).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
			return
		}
		if d.Resolved {
			ui.Text(d.ResolvedValue).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			return
		}
		if d.Error != "" {
			ui.Text(d.Error).Style(s.FontSize(10.5), s.TextColor(p.T.Danger)).Selectable()
		}
		if d.client != nil && (d.client != a.client() || d.client.Closed()) {
			ui.Text(T("尚未连接到 MothX ACP")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			return
		}
		if d.Multi {
			for _, option := range d.Options {
				if ptr := d.Choices[option.ID]; ptr != nil {
					kit.BoolCheckbox(ptr, option.Label).Style(s.FontSize(11.5))
				}
			}
		} else if len(d.Fields) > 0 {
			// Multi-property elicitation form: one input or enum choice per
			// property; values are submitted as content keyed by name.
			for i := range d.Fields {
				field := &d.Fields[i]
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(field.Title).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(p.T.TextMuted))
					if field.Description != "" {
						ui.Text(field.Description).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.3))
					}
					if len(field.Options) > 0 {
						ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
							for _, option := range field.Options {
								option := option
								b := ui.Button(option.Label).Key("decision:" + id + ":field:" + field.Name + ":" + option.ID)
								if field.Value == option.ID {
									b.Style(s.Background(p.Active))
								}
								b.OnClick(func() {
									field.Value = option.ID

									a.repaint()
								})
							}
						})
					} else {
						input := kit.StringInput(&field.Value).
							Placeholder(T("输入回答…")).Key("decision:"+id+":field:"+field.Name).
							Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(p.T.Background), s.Radius(7), s.BorderWidth(1), s.BorderColor(p.T.Border))
						input.Label(field.Title)
					}
				})
			}
		} else if d.Kind != "permission" {
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				for _, option := range d.Options {
					option := option
					ui.Button(option.Label).Key("decision:" + id + ":option:" + option.ID).OnClick(func() {
						a.answerDecision(d, option.ID)

						a.repaint()
					})
				}
			})
		}
		if d.Kind != "permission" && len(d.Fields) == 0 {
			input := kit.StringInput(&d.Answer).
				Placeholder(T("输入回答…")).Key("decision:"+id+":answer").
				Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(p.T.Background), s.Radius(7), s.BorderWidth(1), s.BorderColor(p.T.Border))
			input.Label(T("回答"))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			cancel := ui.Button(T("取消")).Key("decision:" + id + ":cancel").Label(T("取消此次确认"))
			cancel.OnClick(func() {
				a.cancelDecision(d)

				a.repaint()
			})
			ui.Spacer()
			if d.Kind == "permission" {
				if d.ReviewStatus == "reviewing" && a.featureEnabled("approvalTakeover") {
					ui.Button(T("接管审批")).Key("decision:" + id + ":takeover").OnClick(func() {
						a.takeoverApproval(d)

						a.repaint()
					})
				}
				for _, option := range d.Options {
					option := option
					label := option.Label
					if option.Kind == "allow_once" || option.Kind == "allow" {
						ui.PrimaryButton(label).Key("decision:" + id + ":allow:" + option.ID).OnClick(func() {
							a.answerDecision(d, option.ID)

							a.repaint()
						})
					} else {
						ui.Button(label).Key("decision:" + id + ":deny:" + option.ID).OnClick(func() {
							a.answerDecision(d, option.ID)
							a.repaint()
						})
					}
				}
				return
			}
			if d.Multi || d.Kind == "elicitation" || len(d.Options) > 0 {
				ui.PrimaryButton(T("确认")).Key("decision:" + id + ":submit").OnClick(func() {
					a.answerDecision(d, "")

					a.repaint()
				})
			}
		})
	})
}

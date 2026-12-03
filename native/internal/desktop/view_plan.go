package desktop

import (
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// This file owns the plan-progress projection: the header entry that toggles it
// and the window-anchored panel that shows it. Plan content stays Runtime-owned;
// the floating panel is presentation only and never decides plan or run state.

const (
	// nativePlanPanelWidth matches the composer-adjacent floating panel width
	// of the other management panels; the shared progress bar fits inside it.
	nativePlanPanelWidth float32 = 288
	// nativePlanPanelMaxHeight bounds a long plan; the step list scrolls
	// inside the panel instead of growing past the window.
	nativePlanPanelMaxHeight float32 = 420
)

// planSummaryButton is the header entry that controls the floating panel. It
// stays visible while a plan exists so progress is one click away even after
// the user dismisses the panel.
func (a *nativeApp) planSummaryButton(c *ui.Context, p palette, plan *chatMessage) {
	completed, total := planCounts(plan)
	label := T("展开计划进度")
	if a.planOpen {
		label = T("收起计划进度")
	}
	b := ui.ButtonBase(c.Key("plan-summary")).Height(28).Padding(0, 8).Radius(7).
		Gap(5).AlignItems(ui.Center).Justify(ui.Center)
	if a.planOpen {
		b.Background(p.Active)
	} else if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		color := p.T.TextMuted
		if a.planOpen {
			color = p.T.Accent
		}
		ui.Icon(c, iconList).FontSize(15).TextColor(color)
		ui.Text(c, Tf("%d/%d", completed, total)).FontSize(9.5).TextColor(color).SingleLine()
	})
	b.Label(label).Tooltip(T("计划进度"))
	if b.Clicked() {
		a.planOpen = !a.planOpen
	}
}

func planCounts(plan *chatMessage) (completed, total int) {
	if plan == nil {
		return 0, 0
	}
	for _, entry := range plan.Plan {
		if entry.Status == "completed" {
			completed++
		}
	}
	return completed, len(plan.Plan)
}

// nativePlanPanelTop is where the floating panel starts: directly under the
// app-drawn title bar and the chat header, in window coordinates.
func nativePlanPanelTop(c *ui.Context) float32 {
	height := float32(nativeTitleBarHeightOther)
	if nativeIsMac {
		height = nativeTitleBarHeightMac
		if bar := c.TitleBar(); bar.Height > height {
			height = bar.Height
		}
	}
	return height + nativeChatHeaderHeight + 10
}

// nativePlanPanelHeight sizes the panel to its steps when they fit and to the
// available window space when they do not.
func nativePlanPanelHeight(c *ui.Context, plan *chatMessage) float32 {
	_, windowHeight := c.Size()
	maxHeight := windowHeight - nativePlanPanelTop(c) - 18
	if maxHeight > nativePlanPanelMaxHeight {
		maxHeight = nativePlanPanelMaxHeight
	}
	if maxHeight < 160 {
		maxHeight = 160
	}
	// Vertical padding, header row, gaps, and the progress bar.
	estimate := float32(10+12+22+8+8+8) + float32(len(plan.Plan))*24
	if plan.PlanNote != "" {
		estimate += 20
	}
	if estimate < 150 {
		estimate = 150
	}
	if estimate > maxHeight {
		estimate = maxHeight
	}
	return estimate
}

// planFloatingPanel projects the active plan over the transcript's top-right
// corner. It is called outside the transcript column so opening and closing it
// never reflows the conversation.
func (a *nativeApp) planFloatingPanel(c *ui.Context, p palette) {
	if !a.planOpen {
		return
	}
	plan := a.activePlanMessage()
	if plan == nil {
		return
	}
	completed, total := planCounts(plan)
	title := plan.PlanTitle
	if title == "" {
		title = T("计划进度")
	}
	shadow := ui.RGBA(0, 0, 0, 0.18)
	if a.dark {
		shadow = ui.RGBA(0, 0, 0, 0.42)
	}
	ui.Overlay(c, func() {
		panel := ui.Column(c).Key("plan-float").Absolute().
			Right(16).Top(nativePlanPanelTop(c)).
			Width(nativePlanPanelWidth).Height(nativePlanPanelHeight(c, plan)).
			Padding(10, 12).Gap(8).Radius(12).
			Background(p.Composer).Border(1, p.T.Border).
			Shadow(0, 14, 36, 0, shadow).TransformOrigin(1, 0).ClipY()
		panel.Material(kit.PopupSurface(c, p.Composer))
		transition := kit.PopupTransition()
		transition.Enter.Y = -10
		panel.Transition(transition)
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Icon(c, iconSpark).FontSize(13).TextColor(p.T.Accent)
				ui.Text(c, title).FontSize(11.5).FontWeight(650).TextColor(p.T.Text).Grow(1).SingleLine()
				ui.Text(c, Tf("%d/%d 已完成", completed, total)).FontSize(9.5).TextColor(p.T.TextMuted)
				closeButton := ui.ButtonBase(c.Key("plan-float-close")).Size(20, 20).Radius(5).
					Justify(ui.Center).AlignItems(ui.Center)
				if closeButton.Hovered() {
					closeButton.Background(p.Hover)
				}
				closeButton.Children(func() {
					ui.Icon(c, iconX).FontSize(11).TextColor(p.T.TextMuted)
				})
				closeButton.Label(T("关闭计划进度")).Tooltip(T("关闭计划进度"))
				if closeButton.Clicked() {
					a.planOpen = false
				}
			})
			if plan.PlanNote != "" {
				ui.Text(c, plan.PlanNote).FontSize(10).TextColor(p.T.TextMuted).LineHeight(1.35).MaxLines(3)
			}
			planProgressBar(c, p, completed, total)
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(7).Children(func() {
					for _, entry := range plan.Plan {
						entry := entry
						ui.Row(c).AlignItems(ui.Start).Gap(6).Children(func() {
							planStepMarker(c, p, entry.Status)
							t := ui.Text(c, entry.Content).FontSize(10.5).TextColor(p.T.Text).Grow(1).LineHeight(1.35)
							if entry.Status == "completed" {
								t.Strikethrough().TextColor(p.T.TextMuted)
							}
						})
					}
				})
			})
		})
	})
}

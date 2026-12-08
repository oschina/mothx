package desktop

import (
	s "github.com/egoist/mygo/style"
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
func (a *nativeApp) planSummaryButton(p palette, plan *chatMessage) {
	completed, total := planCounts(plan)
	label := T("展开计划进度")
	if a.planOpen {
		label = T("收起计划进度")
	}
	b := ui.ButtonBase().Key("plan-summary").Style(s.Height(28), s.Padding(0, 8), s.Radius(7), s.Gap(5), s.Align(s.Center), s.Justify(s.Center))
	if a.planOpen {
		b.Style(s.Background(p.Active))
	} else {
		b.Style(s.Hover(s.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.TextMuted
		if a.planOpen {
			color = p.T.Accent
		}
		ui.Icon(iconList).Style(s.FontSize(15), s.TextColor(color))
		ui.Text(Tf("%d/%d", completed, total)).Style(s.FontSize(9.5), s.TextColor(color), s.SingleLine(true))
	})
	b.Label(label).Tooltip(T("计划进度"))
	b.OnClick(func() {
		a.planOpen = !a.planOpen

		a.repaint()
	})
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
func nativePlanPanelTop() float32 {
	c := ui.Current()
	return nativeTitleBarChromeHeight(c.TitleBar().Peek()) + nativeChatHeaderHeight + 10
}

// nativePlanPanelHeight sizes the panel to its steps when they fit and to the
// available window space when they do not.
func nativePlanPanelHeight(plan *chatMessage) float32 {
	c := ui.Current()
	windowHeight := c.Size().Peek().Height
	maxHeight := windowHeight - nativePlanPanelTop() - 18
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
func (a *nativeApp) planFloatingPanel(p palette) {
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
	shadow := s.RGBA(0, 0, 0, 0.18)
	if a.dark {
		shadow = s.RGBA(0, 0, 0, 0.42)
	}
	ui.Overlay(func() {
		panel := ui.Column().Key("plan-float").Style(s.Position(s.Absolute), s.Right(16), s.Top(nativePlanPanelTop()), s.Width(nativePlanPanelWidth), s.Height(nativePlanPanelHeight(plan)), s.Padding(10, 12), s.Gap(8), s.Radius(12), s.Background(p.Composer), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 36, Spread: 0, Color: shadow}), s.Overflow(s.ClipY)).Style(s.Origin(1, 0))
		panel.Material(kit.PopupSurface(p.Composer))
		panel.Style(kit.PopupTransition())
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(iconSpark).Style(s.FontSize(13), s.TextColor(p.T.Accent))
				ui.Text(title).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(p.T.Text), s.Grow(1), s.SingleLine(true))
				ui.Text(Tf("%d/%d 已完成", completed, total)).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted))
				closeButton := ui.ButtonBase().Key("plan-float-close").Style(s.Width(20), s.Height(20), s.Radius(5), s.Justify(s.Center), s.Align(s.Center))
				closeButton.Style(s.Hover(s.Background(p.Hover)))
				closeButton.Children(func() {
					ui.Icon(iconX).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				})
				closeButton.Label(T("关闭计划进度")).Tooltip(T("关闭计划进度"))
				closeButton.OnClick(func() {
					a.planOpen = false

					a.repaint()
				})
			})
			if plan.PlanNote != "" {
				ui.Text(plan.PlanNote).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.LineHeight(1.35), s.MaxLines(3))
			}
			planProgressBar(p, completed, total)
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Gap(7)).Children(func() {
					for _, entry := range plan.Plan {
						entry := entry
						ui.Row().Style(s.Align(s.Start), s.Gap(6)).Children(func() {
							planStepMarker(p, entry.Status)
							t := ui.Text(entry.Content).Style(s.FontSize(10.5), s.TextColor(p.T.Text), s.Grow(1), s.LineHeight(1.35))
							if entry.Status == "completed" {
								t.Style(s.Strikethrough(true)).Style(s.TextColor(p.T.TextMuted))
							}
						})
					}
				})
			})
		})
	})
}

package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// transcriptRow renders one projected transcript row. Standalone rows keep
// their original message renderer; an activity header is its own compact row
// and its expanded members are rendered as separate rows.
func (a *nativeApp) transcriptRow(p palette, row transcriptRow) {
	if row.Group == nil {
		a.messageRow(p, row.Message)
		return
	}
	if row.Header {
		a.activityRow(p, row.Group)
		return
	}
	switch row.Message.Kind {
	case messageThought:
		a.activityThought(p, row.Message)
	case messageTool:
		a.toolCard(p, row.Message)
	}
}

// activityRow is the in-place summary of consecutive reasoning and tool
// blocks. It stays collapsed by default so a finished turn leaves one quiet
// line; a still-running thought previews its bounded tail under the header.
func (a *nativeApp) activityRow(p palette, group *chatActivity) {
	expanded := a.activityExpanded(group.Key)
	// One pass supplies the label, preview, counts, and tool names. The
	// collapsed row must not re-count the same members for each part it draws.
	summary := summarizeActivity(group)
	meta := activitySummaryMeta(summary)
	label := activitySummaryLabel(summary)
	metaColor := p.T.TextMuted
	if summary.toolFailed > 0 {
		metaColor = p.T.Danger
	} else if summary.toolRunning > 0 {
		metaColor = p.T.Accent
	}
	icon := iconSpark
	if !summary.hasThought {
		icon = iconWrench
	}
	ui.Column().Key(group.Key).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Gap(2)).Children(func() {
		b := ui.ButtonBase().Key("activity-toggle:"+group.Key).Style(s.Padding(1, 0), s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Gap(5), s.HitSlopY(2)).KeepFocus()
		b.Children(func() {
			if expanded {
				ui.Icon(iconChevronDown).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
			} else {
				ui.Icon(iconChevronRight).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
			}
			ui.Icon(icon).Style(s.FontSize(12), s.TextColor(p.T.TextMuted))
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			if meta != "" {
				ui.Text(meta).Style(s.FontSize(9.5), s.TextColor(metaColor), s.SingleLine(true), s.Grow(1))
			}
		})
		buttonLabel := label
		if meta != "" {
			buttonLabel += " · " + meta
		}
		b.Label(buttonLabel)
		b.OnClick(func() {
			a.toggleActivity(group.Key)
			a.repaint()
		})
		if !expanded {
			if preview := summary.runningThought; preview != nil {
				ui.Text(thoughtPreview(preview.Text)).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.LineHeight(1.3), s.Padding(0, 0, 0, 18))
			}
			if names := boundedActivityNames(summary.toolNames, 96); names != "" {
				ui.Text(names).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.Padding(0, 0, 0, 18))
			}
		}
	})
}

// activityThought renders an expanded reasoning member as streaming or final
// Markdown, in the same quiet card as a single thought's expanded body.
func (a *nativeApp) activityThought(p palette, m *chatMessage) {
	ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Padding(9, 12), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
		a.activityThoughtBody(p, m)
	})
}

// activityThoughtBody is the shared Markdown renderer for an expanded thought,
// whether it is a single standalone block or a member of an activity group.
func (a *nativeApp) activityThoughtBody(p palette, m *chatMessage) {
	if m.Text == "" {
		return
	}
	if m.Done {
		markdown.View(m.Text, &a.md)
		return
	}
	markdown.Stream(m.Text, m.Done, &a.md)
}

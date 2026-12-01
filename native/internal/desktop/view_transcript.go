package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) activePlanMessage() *chatMessage {
	if a.planMessageID == "" {
		return nil
	}
	m := a.messageByID(a.planMessageID)
	if m == nil || m.Kind != messagePlan || len(m.Plan) == 0 {
		return nil
	}
	return m
}

func (a *nativeApp) transcriptWindow() ([]*chatMessage, int) {
	if len(a.messages) <= transcriptRenderWindow {
		return a.messages, 0
	}
	return a.messages[len(a.messages)-transcriptRenderWindow:], len(a.messages) - transcriptRenderWindow
}

func (a *nativeApp) transcript(c *ui.Context, p palette) {
	window, hidden := a.transcriptWindow()
	a.list.Key = func(i int) any { return window[i].ID }
	a.list.FollowEnd = true
	a.list.FollowAnimation = &ui.Smooth
	ui.Column(c).Grow(1).Children(func() {
		if hidden > 0 {
			ui.Row(c).Justify(ui.Center).Padding(2, 24).Children(func() {
				ui.Text(c, Tf("仅显示最近 %d 条消息", transcriptRenderWindow)).
					FontSize(9.5).TextColor(p.T.TextMuted)
			})
		}
		if a.transcriptPagingEnabled() && (a.transcriptNextCursor != "" || a.transcriptLoading) {
			ui.Row(c).Justify(ui.Center).Padding(0, 24, 4, 24).Children(func() {
				label := T("加载更早消息")
				if a.transcriptLoading {
					label = T("正在加载更早消息…")
				}
				b := ui.Button(c.Key("transcript-older"), label).Label(T("加载更早的消息"))
				b.Disabled(a.transcriptLoading || a.transcriptNextCursor == "")
				if b.Clicked() && !a.transcriptLoading {
					a.loadOlderTranscript()
				}
			})
		}
		ui.List(c, &a.list, len(window), func(i int) {
			a.messageRow(c, p, window[i])
		}).Grow(1).Padding(22, 24, 10, 24).Gap(18)
	})
}

// transcriptPlainText is the full canonical transcript projection for copying.
// It includes every message in a.messages, not just the render window.
func (a *nativeApp) transcriptPlainText() string {
	var b strings.Builder
	for _, m := range a.messages {
		switch m.Kind {
		case messageUser:
			b.WriteString("## User\n\n")
			b.WriteString(m.Text)
		case messageAssistant:
			b.WriteString("## Assistant\n\n")
			b.WriteString(m.Text)
		case messageThought:
			b.WriteString("## Reasoning\n\n")
			b.WriteString(m.Text)
		case messageTool:
			b.WriteString("## Tool: ")
			b.WriteString(m.ToolTitle)
			b.WriteString("\n\n")
			b.WriteString(m.ToolText)
		case messagePlan:
			b.WriteString("## Plan")
			if m.PlanTitle != "" {
				b.WriteString(": ")
				b.WriteString(m.PlanTitle)
			}
			b.WriteString("\n\n")
			if m.PlanNote != "" {
				b.WriteString(m.PlanNote)
				b.WriteString("\n\n")
			}
			for _, entry := range m.Plan {
				b.WriteString("- [")
				b.WriteString(entry.Status)
				b.WriteString("] ")
				b.WriteString(entry.Content)
				b.WriteString("\n")
			}
		case messageSubagent:
			b.WriteString("## Sub-agent: ")
			b.WriteString(m.SubagentTitle)
			b.WriteString(" — ")
			b.WriteString(m.SubagentStatus)
		case messageStatus, messageSystem, messageError:
			b.WriteString(m.Text)
		case messageArtifact:
			b.WriteString("## Artifact: ")
			b.WriteString(m.Filename)
		}
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

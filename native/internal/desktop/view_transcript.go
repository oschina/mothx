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

func (a *nativeApp) transcript(c *ui.Context, p palette) {
	// The List builds only the rows in view, so the whole canonical transcript
	// can stay in the list: older pages stay visible after they are prepended,
	// and a page cannot fall outside a render window and strand the user at the
	// top of it.
	a.list.Key = func(i int) any { return a.messages[i].ID }
	a.list.FollowEnd = true
	a.list.FollowAnimation = &ui.Smooth
	ui.Column(c).Grow(1).Children(func() {
		if a.transcriptPagingEnabled() {
			// Keep the slot while idle so a page loading or finishing at the top
			// of the transcript does not shift the rows being read.
			ui.Row(c).Justify(ui.Center).Height(18).Children(func() {
				if a.transcriptLoading {
					ui.Text(c, T("正在加载更早消息…")).FontSize(9.5).TextColor(p.T.TextMuted)
				} else if a.transcriptOlderFailed {
					// A failed automatic fill must not retry every frame. This
					// explicit retry is the only way back without scrolling.
					ui.Text(c, T("加载失败，点击重试")).FontSize(9.5).TextColor(p.T.Danger).
						Cursor(ui.CursorPointer).OnClick(a.retryOlderTranscript)
				}
			})
		}
		ui.List(c, &a.list, len(a.messages), func(i int) {
			a.messageRow(c, p, a.messages[i])
		}).Grow(1).Padding(22, 24, 10, 24).Gap(18)
	})
	// Reaching the top of the loaded transcript is the request for older
	// messages; the list keeps its keyed place as the page is prepended.
	a.autoloadOlderTranscript(c)
}

// transcriptPlainText renders every message the shell has loaded, including
// older pages fetched by scrolling, for copying.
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

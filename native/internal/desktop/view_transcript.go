package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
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

func (a *nativeApp) transcript(p palette) {
	// The List builds only the rows in view, so the whole canonical transcript
	// can stay in the list: older pages stay visible after they are prepended,
	// and a page cannot fall outside a render window and strand the user at the
	// top of it.
	ui.Column().Style(s.Grow(1)).Children(func() {
		if a.transcriptPagingEnabled() {
			// Keep the slot while idle so a page loading or finishing at the top
			// of the transcript does not shift the rows being read.
			ui.Row().Style(s.Justify(s.Center), s.Height(18)).Children(func() {
				if a.transcriptLoading {
					ui.Text(T("正在加载更早消息…")).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted))
				} else if a.transcriptOlderFailed {
					// A failed automatic fill must not retry every frame. This
					// explicit retry is the only way back without scrolling.
					ui.Text(T("加载失败，点击重试")).Style(s.FontSize(9.5), s.TextColor(p.T.Danger), s.Cursor(s.CursorPointer)).OnClick(a.retryOlderTranscript)
				}
			})
		}
		ctx := ui.Current()
		pending := false
		active := true
		ui.OnCleanup(func() { active = false })
		rows := ui.NewSignalFunc(a.transcriptRows(), nil)
		a.visibleRows = rows
		ui.OnCleanup(func() {
			if a.visibleRows == rows {
				a.visibleRows = nil
			}
		})
		a.list = ui.List(rows, func(row transcriptRow) string { return row.Key }, func(row transcriptRow, _ ui.ListRow) {
			if active && !pending && a.transcriptNextCursor != "" {
				pending = true
				ctx.Post(func() {
					pending = false
					if active {
						a.autoloadOlderTranscript()
					}
				})
			}
			a.transcriptRow(p, row)
		}).FollowEnd().Style(s.Grow(1), s.Padding(22, 24, 10, 24), s.Gap(18))
	})
	// Reaching the top of the loaded transcript is the request for older
	// messages; the list keeps its keyed place as the page is prepended.
	a.autoloadOlderTranscript()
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

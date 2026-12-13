package tui

import (
	"strings"
	"testing"
)

// A single logical Markdown line that exceeds the wrap width must wrap into
// contiguous rows. gsm's default theme sets LineSpacing to 1, which used to
// insert a blank row between every wrapped segment of a paragraph, list item,
// or block quote.
func TestAssistantWrappedMarkdownHasNoBlankRowsBetweenSegments(t *testing.T) {
	cases := map[string]string{
		"paragraph": "Some **bold** text " + strings.Repeat("lorem ipsum dolor sit amet ", 20),
		"list":      "- item " + strings.Repeat("lorem ipsum dolor sit amet ", 20),
		"quote":     "> quote " + strings.Repeat("lorem ipsum dolor sit amet ", 20),
		"cjk":       "这是一段很长的中文文本" + strings.Repeat("用来测试换行", 30),
	}
	for _, width := range []int{40, 60, 100, 140} {
		for name, raw := range cases {
			t.Run(name, func(t *testing.T) {
				app := &App{
					width:               width,
					assistantRaw:        map[int]string{0: raw},
					assistantRendered:   make(map[int]string),
					assistantDirty:      map[int]bool{0: true},
					currentAssistantIdx: 0,
					currentThinkIdx:     -1,
				}
				app.configureMarkdownRenderer()

				rendered := stripANSI(app.renderAssistantMessage(0))
				rows := strings.Split(rendered, "\n")
				if len(rows) < 2 {
					t.Fatalf("expected the line to wrap at width %d, got %d row(s): %q", width, len(rows), rendered)
				}
				for i, row := range rows {
					if strings.TrimSpace(row) == "" {
						t.Fatalf("blank row %d between wrapped segments at width %d:\n%s", i, width, rendered)
					}
				}
			})
		}
	}
}

func TestBtwAnswerWrappedMarkdownHasNoBlankRowsBetweenSegments(t *testing.T) {
	const innerWidth = 60
	app := &App{
		width:           80,
		btwAnswer:       "Some **bold** text " + strings.Repeat("lorem ipsum dolor sit amet ", 20),
		btwAnswerDirty:  true,
		btwRenderWidth:  0,
		currentThinkIdx: -1,
	}

	body := stripANSI(app.btwAnswerBody(innerWidth))
	rows := strings.Split(body, "\n")
	if len(rows) < 2 {
		t.Fatalf("expected the answer to wrap, got %d row(s): %q", len(rows), body)
	}
	for i, row := range rows {
		if strings.TrimSpace(row) == "" {
			t.Fatalf("blank row %d between wrapped segments:\n%s", i, body)
		}
	}
}

package tui

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tui/i18n"
	"github.com/oschina/mothx/internal/tui/renderutil"
)

func newToolModalCacheApp() *App {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	a := NewApp(nil, &provider.Model{Name: "test"}, settings, nil, nil, "", "", "", nil, "agent", true, nil, nil, nil)
	a.ready = true
	a.width = 80
	a.height = 24
	return a
}

// referenceToolModalLines reproduces the pre-cache algorithm: join every
// non-empty block with a blank separator line and wrap the whole content once.
func referenceToolModalLines(a *App, width int) []string {
	var parts []string
	for i := range a.messages {
		if msg := a.renderExpandedMessageAt(i); strings.TrimSpace(msg) != "" {
			parts = append(parts, msg)
		}
	}
	if len(parts) == 0 {
		return strings.Split(renderutil.WrapANSI(a.translator.Text(i18n.MsgToolModalNoConversation), width), "\n")
	}
	var lines []string
	for i, part := range parts {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, strings.Split(part, "\n")...)
	}
	return strings.Split(renderutil.WrapANSI(strings.Join(lines, "\n"), width), "\n")
}

func toolModalTestBlocks() []string {
	return []string{
		"plain block with trailing spaces   ",
		toolStyle.Render("styled block that is long enough to wrap across several lines"),
		"",
		"中文内容很长需要折行处理才能验证宽度计算",
		"   ",
		"tab\tseparated\tvalues",
	}
}

func TestToolModalBlockCacheMatchesWholeContentWrap(t *testing.T) {
	a := newToolModalCacheApp()
	a.messages = toolModalTestBlocks()
	width := toolModalContentWidth(toolModalWidth(a.width))

	got := a.toolModalLines(a.toolModalTargets())
	want := referenceToolModalLines(a, width)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("block-assembled lines differ from whole-content wrap:\n got=%q\nwant=%q", got, want)
	}
}

func TestToolModalBlockCacheTracksMutations(t *testing.T) {
	a := newToolModalCacheApp()
	a.messages = toolModalTestBlocks()
	width := toolModalContentWidth(toolModalWidth(a.width))
	a.toolModalLines(a.toolModalTargets())

	// A streaming delta appends to one block and invalidates the modal; only the
	// changed block may be re-wrapped, and the result must still match a full
	// wrap of the current content.
	a.messages[0] += " and more streamed text that has to wrap"
	a.invalidateToolModalCache()
	got := a.toolModalLines(a.toolModalTargets())
	want := referenceToolModalLines(a, width)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines after streaming delta differ:\n got=%q\nwant=%q", got, want)
	}

	// Width changes must invalidate every block.
	a.width = 40
	got = a.toolModalLines(a.toolModalTargets())
	want = referenceToolModalLines(a, toolModalContentWidth(toolModalWidth(a.width)))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines after width change differ:\n got=%q\nwant=%q", got, want)
	}
}

func TestToolModalReflectsChangesMadeWhileClosed(t *testing.T) {
	a := newToolModalCacheApp()
	a.messages = toolModalTestBlocks()
	a.openLatestToolModal()
	a.toolModalLines(a.toolModalTargets())
	a.closeToolModal()

	// Content mutated while the modal is closed must not surface a stale view.
	a.toolResults = append(a.toolResults, toolResult{
		toolName:    "bash",
		toolArgs:    map[string]any{"command": "echo hi"},
		status:      toolResultStatusCompleted,
		summary:     "hi",
		fullContent: "hi",
		msgIndex:    len(a.messages),
	})
	a.messages = append(a.messages, "")
	if !a.openLatestToolModal() {
		t.Fatal("openLatestToolModal = false, want true")
	}
	lines := strings.Join(a.toolModalLines(a.toolModalTargets()), "\n")
	if !strings.Contains(stripANSI(lines), "echo hi") {
		t.Fatalf("modal content is stale after mutation while closed:\n%s", stripANSI(lines))
	}
}

func TestToolModalInvalidateWhileClosedKeepsVersionMonotonic(t *testing.T) {
	a := newToolModalCacheApp()
	before := a.toolModalVersion
	a.invalidateToolModalCache()
	if a.toolModalVersion != before+1 {
		t.Fatalf("toolModalVersion = %d, want %d", a.toolModalVersion, before+1)
	}
	if a.toolModalCacheValid {
		t.Fatal("assembled cache marked valid after invalidation")
	}
}

func BenchmarkToolModalStreamingDelta(b *testing.B) {
	settings := config.DefaultSettings()
	settings.TUILang = "en"
	a := NewApp(nil, &provider.Model{Name: "test"}, settings, nil, nil, "", "", "", nil, "agent", true, nil, nil, nil)
	a.ready = true
	a.width = 120
	a.height = 40
	for i := 0; i < 40; i++ {
		a.toolResults = append(a.toolResults, toolResult{
			toolName:    "bash",
			toolArgs:    map[string]any{"command": "cat big.log"},
			status:      toolResultStatusCompleted,
			summary:     "ok",
			fullContent: strings.Repeat("tool output line with some content to wrap around the terminal width\n", 200),
			msgIndex:    len(a.messages),
		})
		a.messages = append(a.messages, "collapsed tool row")
	}
	a.messages = append(a.messages, "")
	a.currentAssistantIdx = len(a.messages) - 1
	a.assistantRaw[a.currentAssistantIdx] = ""
	a.openLatestToolModal()
	a.renderToolModal()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Simulate one streaming delta: the tail block grows and the modal cache
		// is invalidated, exactly like handleAgentEvent does.
		a.assistantRaw[a.currentAssistantIdx] += "delta "
		a.invalidateToolModalCache()
		a.renderToolModal()
	}
}

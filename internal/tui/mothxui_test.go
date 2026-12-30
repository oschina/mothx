package tui

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/renderutil"

	"github.com/oschina/mothx/internal/agent"
)

func TestMothxUIInputOrder(t *testing.T) {
	a := newInterruptTestApp(t)
	a.Update(mothxui.WindowSizeMsg{Width: 60, Height: 12})
	msgs, rest := mothxui.ParseInput([]byte("prefix \x1b[200~一\r\n二\x1b[201~xy\x1b[D!\x1b\r尾"))
	if len(rest) != 0 {
		t.Fatalf("unparsed input %q", rest)
	}
	for _, msg := range msgs {
		a.Update(msg)
	}
	a.flushInputQueue()
	if got, want := a.input.Value(), "prefix 一\n二x!\n尾y"; got != want {
		t.Fatalf("input = %q, want %q", got, want)
	}
}

func TestContinuousEditingFlushesOnFirstDeadline(t *testing.T) {
	a := newInterruptTestApp(t)
	a.SetWindowSize(80, 24)
	// The last key is still fresh when the first key's tick arrives. Holding
	// backspace or an arrow must also update the next visible frame.
	a.inputDelay = time.Hour
	for _, seq := range []string{"字a", "b\x7f", "\x1b[D!"} {
		keys, _ := mothxui.ParseInput([]byte(seq))
		for _, key := range keys {
			a.Update(key)
		}
		a.inputQueue[0].arrived = time.Now().Add(-2 * a.inputDelay)
		a.Update(inputQueueTickMsg{id: a.inputQueueTickID, at: time.Now()})
		if a.hasQueuedInput() || a.inputQueueTickActive {
			t.Fatalf("edits held past the first deadline for %q", seq)
		}
	}
	if got := a.input.Value(); got != "字!a" {
		t.Fatalf("edited draft = %q", got)
	}
}

func TestEscDiscardsUnpaintedDraft(t *testing.T) {
	a := newInterruptTestApp(t)
	a.Update(keyMsgForTest("/mo"))
	stale := inputQueueTickMsg{id: a.inputQueueTickID, at: time.Now().Add(-time.Second)}
	a.Update(specialKeyMsgForTest(mothxui.KeyEsc))
	if a.hasQueuedInput() || a.input.Value() != "" || a.commandSuggestionsVisible() {
		t.Fatal("an input tick restored a cleared draft or command menu")
	}
	a.Update(keyMsgForTest("next"))
	if _, cmd := a.Update(stale); cmd != nil || a.inputQueueTickLate != 0 {
		t.Fatal("a stale edit timer interfered with the next batch")
	}
}

func BenchmarkLiveReplyFrame(b *testing.B) {
	for _, kind := range []string{"plain", "markdown", "thinking", "history"} {
		b.Run(kind, func(b *testing.B) {
			a := newToolModalCacheApp()
			a.program = mothxui.NewProgram(a, mothxui.WithInput(nil), mothxui.WithOutput(io.Discard))
			a.SetWindowSize(100, 32)
			if kind == "history" {
				for i := range 1000 {
					a.messages = append(a.messages, "tool")
					a.toolResults = append(a.toolResults, toolResult{msgIndex: i})
				}
			} else {
				line := "A stream of 中文 characters with a few words of wrapping text.\n\n"
				if kind == "markdown" {
					line = "**Result** " + line
				}
				body := strings.Repeat(line, 1000)
				a.messages = []string{""}
				if kind == "thinking" {
					a.currentThinkIdx = 0
					a.thinkRaw[0] = body
				} else {
					a.currentAssistantIdx = 0
					a.assistantRaw[0] = body
					a.assistantDirty[0] = true
				}
			}
			_ = a.View()
			b.ReportAllocs()
			for b.Loop() {
				a.spinnerIndex = (a.spinnerIndex + 1) % len(spinnerChars)
				_ = a.View()
			}
		})
	}
}

func BenchmarkLiveReplyAppend(b *testing.B) {
	for _, kind := range []string{"plain", "markdown", "thinking"} {
		b.Run(kind, func(b *testing.B) {
			a := newToolModalCacheApp()
			a.program = mothxui.NewProgram(a, mothxui.WithInput(nil), mothxui.WithOutput(io.Discard))
			a.SetWindowSize(100, 32)
			line := "A stream of 中文 characters with a few words of wrapping text.\n\n"
			if kind == "markdown" {
				line = "**Result** " + line
			}
			appendDelta := func(text string) {
				if kind == "thinking" {
					a.currentThinkIdx = 0
					a.appendThinkDelta(0, text)
				} else {
					a.currentAssistantIdx = 0
					a.appendAssistantDelta(0, text)
					a.assistantDirty[0] = true
				}
			}
			a.messages = []string{""}
			appendDelta(strings.Repeat(line, 1000))
			_ = a.View()
			b.ReportAllocs()
			for b.Loop() {
				appendDelta("next 中文\n")
				_ = a.View()
			}
		})
	}
}

func TestMothxUIStreamFramesMatchFullRender(t *testing.T) {
	for _, thinking := range []bool{false, true} {
		a := newInterruptTestApp(t)
		a.resetTranscriptState()
		for _, delta := range []string{
			strings.Repeat("开头 long line with wrapping\n\n", 20) + "一\n  \n\t\n",
			"二\n三", "\n\x1b[31mcolor\n" + strings.Repeat("text\n", 32) + "\x1b[0m", "\n\n**bold**",
		} {
			if thinking {
				a.handleAgentEvent(agent.Event{Type: agent.EventThinkDelta, ThinkDelta: delta})
			} else {
				a.handleAgentEvent(agent.Event{Type: agent.EventTextDelta, TextDelta: delta})
			}
			for _, size := range [][2]int{{24, 10}, {42, 10}, {42, 18}, {42, 80}} {
				a.SetWindowSize(size[0], size[1])
				got := a.renderLiveTranscriptContent()
				if repeat := a.renderLiveTranscriptContent(); repeat != got {
					t.Fatal("repeated render changed the frame")
				}
				want := lastRows(a.renderTranscriptContent(), a.height)
				if got != want {
					t.Fatalf("thinking=%v size=%v\ngot %q\nwant %q", thinking, size, got, want)
				}
			}
		}
		a.resetTranscriptState()
		if a.liveAssistant.raw != "" || a.liveThinking.raw != "" || a.renderLiveTranscriptContent() != "" {
			t.Fatal("clearing the transcript retained a live reply")
		}
	}
}

func TestMothxUILiveRowsStayOutOfScrollbackUntilCommitted(t *testing.T) {
	a := newInterruptTestApp(t)
	a.Update(mothxui.WindowSizeMsg{Width: 52, Height: 10})
	a.handleAgentEvent(agent.Event{Type: agent.EventTextDelta, TextDelta: "stream-start\n" + strings.Repeat("中间行\n", 30) + "stream-end"})
	for _, height := range []int{10, 8, 14} {
		a.Update(mothxui.WindowSizeMsg{Width: 52, Height: height})
		live := stripANSI(a.View())
		if strings.Count(live, "\n")+1 > height || strings.Contains(live, "stream-start") || !strings.Contains(live, "stream-end") {
			t.Fatalf("unexpected live rows at height %d: %q", height, live)
		}
	}
	if got := queuedPrints(a); got != "" {
		t.Fatalf("uncommitted stream in history: %q", got)
	}
	a.commitActiveStream()
	a.commitActiveStream()
	got := queuedPrints(a)
	if strings.Count(got, "stream-start") != 1 || strings.Count(got, "中间行") != 30 || strings.Count(got, "stream-end") != 1 {
		t.Fatalf("committed history: %q", got)
	}
	if strings.Contains(a.View(), "stream-end") {
		t.Fatal("committed stream still visible in live area")
	}
}

func TestMothxUIMarkdownStreamsResizeIndependently(t *testing.T) {
	a := newInterruptTestApp(t)
	a.Update(mothxui.WindowSizeMsg{Width: 54, Height: 16})
	for _, delta := range []string{"**主回答** " + strings.Repeat("中文 ", 15) + "\n\n", "| key | value |\n| --- | --- |\n| name | mothx |\n"} {
		a.handleAgentEvent(agent.Event{Type: agent.EventTextDelta, TextDelta: delta})
		a.btwAnswer += "### Side answer\n\n" + strings.Repeat("**side** ", 8) + "\n\n"
		a.btwAnswerDirty = true
		for _, width := range []int{54, 38, 98} {
			a.Update(mothxui.WindowSizeMsg{Width: width, Height: 16})
			idx := a.currentAssistantIdx
			raw := a.assistantRaw[idx]
			bodyWidth := a.assistantMarkdownWidth()
			if containsMarkdownTable(raw) {
				bodyWidth = a.assistantFullWidth()
			}
			a.renderAssistantMessage(idx)
			if want := renderutil.WrapANSI(renderutil.RenderMarkdown(raw, bodyWidth), bodyWidth); a.assistantRendered[idx] != want {
				t.Fatalf("stale main answer at width %d", width)
			}
			innerWidth := width - 8
			if want := renderutil.WrapANSI(renderutil.RenderMarkdown(a.btwAnswer, innerWidth), innerWidth); a.btwAnswerBody(innerWidth) != want {
				t.Fatalf("stale side answer at width %d", width)
			}
		}
	}
}

func TestMothxUIDrainReadyBlocksInOrder(t *testing.T) {
	a := newInterruptTestApp(t)
	a.printQueue = []string{"first", "second\nnext", "三"}
	var out bytes.Buffer
	p := mothxui.NewProgram(a, mothxui.WithInput(nil), mothxui.WithOutput(&out))
	a.SetProgram(p)
	a.Shutdown()
	if got := out.String(); got != "first\r\nsecond\r\nnext\r\n三\r\n" {
		t.Fatalf("scrollback = %q", got)
	}
}

// Start with a full-height live frame, then finish the turn before the
// next frame deadline. The prompt must follow the committed answer directly.
func TestMothxUICompletionDoesNotRepaintStreamBelowScrollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		quit mothxui.Msg
	}{
		{"ctrl-c", mothxui.KeyMsg{Type: mothxui.KeyCtrlC}},
		{"eof", mothxui.QuitMsg{}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkCompletedStream(t, tc.quit) })
	}
}

func checkCompletedStream(t *testing.T, quit mothxui.Msg) {
	t.Setenv("TERM", "dumb")
	a := newInterruptTestApp(t)
	a.resetTranscriptState()
	a.SetWindowSize(64, 12)
	a.input = a.input.SetValue("next draft")
	var out bytes.Buffer
	p := mothxui.NewProgram(a, mothxui.WithInput(nil), mothxui.WithOutput(&out), mothxui.WithFrameInterval(time.Hour))
	a.SetProgram(p)
	defer a.Shutdown()
	defer a.ClearTerminalTitle()
	events := make(chan agent.Event)
	defer close(events)
	a.eventCh = events
	p.Send(agentEventMsg{event: agent.Event{Type: agent.EventTextDelta, TextDelta: "start-reply\n" + strings.Repeat("body line\n", 24) + "tail-reply"}})
	p.Send(mothxui.Repaint())
	p.Send(agentEventMsg{event: agent.Event{Type: agent.EventTurnEnd}})
	p.Send(quit)
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if len(a.printQueue) != 0 {
		t.Fatal("last frame left completed text queued until shutdown")
	}
	a.Shutdown()
	got := stripANSI(out.String())
	before, after, found := strings.Cut(got, "start-reply")
	if !strings.Contains(before, "tail-reply") {
		t.Fatal("missing live frame before completion")
	}
	if !found || strings.Count(after, "tail-reply") != 1 {
		t.Fatalf("completed tail rendered %d times after scrollback (start present %t)", strings.Count(after, "tail-reply"), found)
	}
	if !strings.Contains(after, "next draft") {
		t.Fatal("missing draft below committed reply")
	}
}

func TestMothxUIEOFDrainsTranscriptAndCancelsRun(t *testing.T) {
	a, _, sessionID, sessionDir := newAbortTestApp(t)
	run := beginDurableTestRun(t, a, sessionID, sessionDir)
	p := mothxui.NewProgram(a, mothxui.WithInput(strings.NewReader("")), mothxui.WithOutput(io.Discard))
	a.SetWindowSize(0, 0)
	if !a.ready || a.width != 80 || a.height != 24 {
		t.Fatal("terminal without size information did not get a usable layout")
	}
	a.SetProgram(p)
	defer a.ClearTerminalTitle()
	defer a.Shutdown()
	tick := a.tick(time.Hour, func(time.Time) mothxui.Msg { return "expired" })
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	a.Shutdown()
	a.Shutdown()
	if a.run != nil || a.ShutdownTimedOut() || len(a.printQueue) != 0 {
		t.Fatal("shutdown left work pending")
	}
	select {
	case <-a.printDone:
	default:
		t.Fatal("transcript drain still running")
	}
	if status := durableRunStatus(t, sessionDir, sessionID, run.id); status != "cancelled" {
		t.Fatalf("durable run status = %q", status)
	}
	if p.Context().Err() == nil || tick() != nil {
		t.Fatal("pending tick outlived the program")
	}
}

func TestIMEFrameCursor(t *testing.T) {
	a := newInterruptTestApp(t)
	a.SetWindowSize(60, 16)
	var out bytes.Buffer
	w := a.CursorOutput(&out)
	a.input = a.input.SetValue("中文a")
	frame := a.View()
	below := strings.Count(frame[strings.Index(frame, "中文a"):], "\n")
	end := "\x1b[0m\x1b[?7h"
	up := fmt.Sprintf("\x1b[%dA", below)
	down := fmt.Sprintf("\x1b[%dB", below)
	io.WriteString(w, end)
	if got := out.String(); got != end+up+"\x1b[7G" {
		t.Fatalf("first frame %q", got)
	}
	out.Reset()
	a.Update(specialKeyMsgForTest(mothxui.KeyLeft))
	a.flushInputQueue()
	a.View()
	io.WriteString(w, end)
	if got := out.String(); got != down+end+up+"\x1b[6G" {
		t.Fatalf("moved cursor %q", got)
	}
	out.Reset()
	a.SetWindowSize(60, 1)
	a.View()
	io.WriteString(w, end)
	if got := out.String(); got != down+end {
		t.Fatalf("clipped composer %q", got)
	}
}

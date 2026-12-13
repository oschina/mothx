package desktop

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
)

func subagentTestApp(t *testing.T) *nativeApp {
	t.Helper()
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.setFeatures(map[string]bool{
		"subagentPanel": true,
		"expertTeams":   true,
	})
	a.currentSession = "s1"
	a.subagent.Open = true
	a.subagent.SessionID = "s1"
	a.subagent.Loaded = true
	a.subagent.Agents = []subagentInfoView{
		{AgentID: "a1", MemberDisplayName: "架构师", MemberEmoji: "🧭", MemberRole: "architect", Status: "completed", MessageCount: 12},
		{AgentID: "a2", Status: "running", MessageCount: 3, MemberRole: "critic"},
	}
	a.subagent.Selected = "a1"
	a.subagent.Updates = []sessionUpdate{
		{SessionUpdate: "agent_message_chunk", Content: json.RawMessage(`{"type":"text","text":"已审阅接口"}`)},
		{SessionUpdate: "agent_thought_chunk", Content: json.RawMessage(`{"type":"text","text":"检查边界"}`)},
		{SessionUpdate: "tool_call", ToolCallID: "tc1", Title: "grep", Status: "completed", RawOutput: map[string]any{"content": "3 matches"}},
	}
	return a
}

func TestSubagentUpdateLines(t *testing.T) {
	line := subagentUpdateLine(sessionUpdate{SessionUpdate: "agent_message_chunk", Content: json.RawMessage(`{"type":"text","text":"完成"}`)})
	if line != "Agent：完成" {
		t.Fatalf("agent line = %q", line)
	}
	line = subagentUpdateLine(sessionUpdate{SessionUpdate: "tool_call", Title: "bash", Status: "completed", RawOutput: map[string]any{"content": "ok"}})
	if !strings.Contains(line, "工具：bash") || !strings.Contains(line, "ok") {
		t.Fatalf("tool line = %q", line)
	}
	if line := subagentUpdateLine(sessionUpdate{SessionUpdate: "usage_update"}); line != "" {
		t.Fatalf("unhandled update should render empty, got %q", line)
	}
	planned := subagentUpdateLine(sessionUpdate{SessionUpdate: "plan", Entries: []planEntry{
		{Content: "一"}, {Content: "二"},
	}})
	if planned != "计划：一; 二" {
		t.Fatalf("plan line = %q", planned)
	}
}

func TestSubagentDisplayAndDialog(t *testing.T) {
	a := subagentTestApp(t)
	if got := subagentDisplayName(a.subagent.Agents[0]); got != "🧭 架构师" {
		t.Fatalf("display name = %q", got)
	}
	if got := subagentDisplayName(a.subagent.Agents[1]); got != "critic" {
		t.Fatalf("role display name = %q", got)
	}
	info, ok := a.subagentSelectedInfo()
	if !ok || info.AgentID != "a1" {
		t.Fatalf("selected info = %+v", info)
	}
	tt := ui.NewTester(a.view, 1180, 900)
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"子代理", "🧭 架构师", "critic", "已审阅接口", "已思考", "grep"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("subagent dialog missing %q: %s", want, texts)
		}
	}
}

func TestSubagentCapabilityGating(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.currentSession = "s1"
	a.setFeatures(map[string]bool{})
	a.openSubagentPanel()
	if a.subagent.Open {
		t.Fatalf("subagent panel must be gated by subagentPanel")
	}
	a.setFeatures(map[string]bool{"subagentPanel": true})
	a.openSubagentPanel()
	if !a.subagent.Open || a.subagent.SessionID != "s1" {
		t.Fatalf("subagent panel did not open: %+v", a.subagent)
	}
	a.closeSubagentPanel()
	if a.subagent.Open {
		t.Fatalf("subagent panel did not close")
	}
}

func TestSubagentSelectionAbandonsInFlightTranscript(t *testing.T) {
	a := testApp()
	a.subagent.Open = true
	a.subagent.SessionID = "s1"
	a.subagent.Selected = "a1"
	a.subagent.LoadingMsg = true
	seq := atomic.LoadInt64(&a.subagent.MessagesSeq)

	a.selectSubagent("a2")

	if a.subagent.Selected != "a2" {
		t.Fatalf("selected = %q", a.subagent.Selected)
	}
	if a.subagent.LoadingMsg {
		t.Fatal("selecting another child must release the previous transcript load mark")
	}
	if atomic.LoadInt64(&a.subagent.MessagesSeq) == seq {
		t.Fatal("selecting another child must bump the transcript generation")
	}
}

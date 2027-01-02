package desktop

import (
	"strings"
	"testing"
)

func TestESMEventProjectsCanonicalObjectivePerSession(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyESMEvent(sessionEvent{
		SessionID: "s1", Event: "esm", Status: "active", ESMID: "esm-1", Revision: 2,
		Objective: "ship the native slash commands", Phase: "worker", TokensUsed: 1500,
		ProgressSummary: "half done", RemainingWork: []string{"finish tests"},
	})
	obj, ok := a.currentESMObjective()
	if !ok || obj.Status != "active" || obj.Objective != "ship the native slash commands" || obj.TokensUsed != 1500 {
		t.Fatalf("projected objective = %#v ok=%v", obj, ok)
	}
	if len(obj.RemainingWork) != 1 || obj.RemainingWork[0] != "finish tests" {
		t.Fatalf("remaining work = %#v", obj.RemainingWork)
	}
	if line := a.esmSummaryLine(); !strings.Contains(line, "ESM") || !strings.Contains(line, "worker") || !strings.Contains(line, "1.5k tokens") {
		t.Fatalf("summary line = %q", line)
	}

	// A background session's objective must not replace the visible one.
	a.applyESMEvent(sessionEvent{SessionID: "s2", Event: "esm", Status: "paused", Objective: "other"})
	if obj, _ := a.currentESMObjective(); obj.Status != "active" {
		t.Fatalf("background objective leaked into the open task: %#v", obj)
	}

	// A terminal or cleared objective drops the projection instead of leaving a
	// stale hint behind.
	a.applyESMEvent(sessionEvent{SessionID: "s1", Event: "esm", Status: "none"})
	if _, ok := a.currentESMObjective(); ok {
		t.Fatal("cleared objective still projected")
	}
	if line := a.esmSummaryLine(); line != "" {
		t.Fatalf("summary line after clear = %q, want empty", line)
	}
}

func TestESMSummaryLineStaysQuietForTerminalObjectives(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	for _, status := range []string{"", "none", "complete"} {
		a.applyESMEvent(sessionEvent{SessionID: "s1", Event: "esm", Status: status, Objective: "done"})
		if line := a.esmSummaryLine(); line != "" {
			t.Fatalf("status %q summary line = %q, want empty", status, line)
		}
	}
}

func TestEnglishESMSummaryLineHasNoUntranslatedChinese(t *testing.T) {
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	SetLocale("en")
	a.currentSession = "s1"
	for _, status := range []string{"active", "paused", "blocked", "usage_limited", "complete_candidate"} {
		a.applyESMEvent(sessionEvent{SessionID: "s1", Event: "esm", Status: status, Objective: "ship", BlockedCount: 2})
		line := a.esmSummaryLine()
		if line == "" {
			t.Fatalf("status %q produced no summary line", status)
		}
		assertNoChineseUI(t, "esm summary "+status, []string{line})
	}
}

func TestComposerCommandMenuRendersCanonicalNamesOnce(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.commands = []command{
		{Name: "/browser", Description: "Toggle the browser tool"},
		{Name: "/esm", Description: "Enable Supervisor Mode"},
		{Name: "systeminit", Description: "Initialize project guidance"},
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	tt.SetSystemMenus(true)
	if err := tt.Click("+"); err != nil {
		t.Fatalf("open attachment menu: %v", err)
	}
	for _, want := range []string{"/browser", "/esm", "/systeminit"} {
		if !textPresent(tt, want) {
			t.Fatalf("command menu missing %q: %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "//") {
			t.Fatalf("command menu rendered a doubled slash: %q", text)
		}
	}
}

func TestCapabilitiesMenuProjectsSubagentToggle(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.configOptions = []configOption{
		{ID: "browser", Name: "Browser", CurrentValue: "false"},
		{ID: "subagent", Name: "Sub-agent", CurrentValue: "true"},
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	tt.SetSystemMenus(true)
	if err := tt.Click(T("能力")); err != nil {
		t.Fatalf("open capabilities menu: %v", err)
	}
	if !textPresent(tt, T("子代理")) && !textPresent(tt, "Sub-agent") {
		t.Fatalf("capabilities menu missing the sub-agent toggle: %q", tt.Texts())
	}
}

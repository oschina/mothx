package desktop

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

func testApp() *nativeApp {
	SetLocale("zh")
	a := newNativeApp()
	a.conn = connReady
	a.win = nil
	// Geometry fixtures assume the classic sidebar+surface shell; the task
	// monitor dock ships open in the product but stays closed here so width
	// assertions keep their original meaning.
	a.taskMonitor = false
	return a
}

func repaintAll() { kit.Repaint() }

func newTestWindow(test *testing.T, view func(), width, height float32) *ui.Tester {
	test.Helper()
	window := ui.NewTester(view, width, height)
	test.Cleanup(window.Close)
	return window
}

func TestWindowCleanupUnsubscribesFromRepaint(test *testing.T) {
	updates := 0
	disposed := false
	test.Cleanup(func() {
		before := updates
		repaintAll()
		if !disposed || updates != before {
			test.Errorf("finished window: disposed=%v, updates=%d, want %d", disposed, updates, before)
		}
	})
	newTestWindow(test, func() {
		ui.OnCleanup(func() { disposed = true })
		ui.Effect(func() {
			kit.RepaintSignal().Get()
			updates++
		})
	}, 64, 64)
	before := updates
	repaintAll()
	if disposed || updates != before+1 {
		test.Errorf("live window: disposed=%v, updates=%d, want %d", disposed, updates, before+1)
	}
}

func TestUpdateReducerAggregatesChunks(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update: sessionUpdate{
			SessionUpdate: "user_message_chunk",
			MessageID:     "u1",
			Content:       json.RawMessage(`{"type":"text","text":"hello"}`),
		},
	})
	a.applyUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update: sessionUpdate{
			SessionUpdate: "agent_thought_chunk",
			MessageID:     "t1",
			Content:       json.RawMessage(`{"type":"text","text":"considering"}`),
		},
	})
	a.applyUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update: sessionUpdate{
			SessionUpdate: "agent_message_chunk",
			MessageID:     "m1",
			Content:       json.RawMessage(`{"type":"text","text":"Hi "}`),
		},
	})
	a.applyUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update: sessionUpdate{
			SessionUpdate: "agent_message_chunk",
			MessageID:     "m1",
			Content:       json.RawMessage(`{"type":"text","text":"there"}`),
		},
	})
	if len(a.messages) != 3 {
		t.Fatalf("messages = %d, want 3: %+v", len(a.messages), a.messages)
	}
	if got := a.messages[0].Text; got != "hello" {
		t.Errorf("user text = %q", got)
	}
	if got := a.messages[1].Text; got != "considering" {
		t.Errorf("thought text = %q", got)
	}
	if got := a.messages[2].Text; got != "Hi there" {
		t.Errorf("assistant text = %q", got)
	}
	a.markRunDone("end_turn")
	for _, m := range a.messages {
		if !m.Done {
			t.Errorf("%s not done after run", m.ID)
		}
	}
}

func TestUserEchoReplacesOptimisticMessage(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	local := a.appendMessage(&chatMessage{ID: "user:local:1", Kind: messageUser, Text: "hello", Done: true})
	a.awaitingUserEcho = true
	a.localUserMessageID = local.ID
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: sessionUpdate{
		SessionUpdate: "user_message_chunk",
		MessageID:     "u1",
		Content:       json.RawMessage(`{"type":"text","text":"hello"}`),
	}})
	if len(a.messages) != 1 {
		t.Fatalf("messages = %d, want 1: %+v", len(a.messages), a.messages)
	}
	if a.messages[0].Text != "hello" || a.awaitingUserEcho {
		t.Fatalf("echo state = %+v, awaiting %v", a.messages[0], a.awaitingUserEcho)
	}
}

func TestBashDescriptionSurvivesTitleUpdate(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	input := map[string]any{"command": "go test", "description": "检查改动"}
	update := sessionUpdate{SessionUpdate: "tool_call", ToolCallID: "c1", Title: "bash: go test", Kind: "execute", RawInput: input}
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: update})
	if got := a.messages[0].ToolTitle; got != "bash: 检查改动 → go test" {
		t.Fatal(got)
	}
	update.SessionUpdate, update.Status, update.RawInput = "tool_call_update", "completed", nil
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: update})
	if got := a.messages[0].ToolTitle; got != "bash: 检查改动 → go test" {
		t.Fatal(got)
	}
	if got := permissionPrompt(input); got != "检查改动\ngo test" {
		t.Fatal(got)
	}
}

func TestToolCallMergesUpdates(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: sessionUpdate{
		SessionUpdate: "tool_call",
		ToolCallID:    "c1",
		Title:         "bash",
		Kind:          "execute",
		Status:        "pending",
		RawInput:      map[string]any{"command": "go test ./..."},
	}})
	a.applyUpdate(sessionUpdateNotification{SessionID: "s1", Update: sessionUpdate{
		SessionUpdate: "tool_call_update",
		ToolCallID:    "c1",
		Status:        "completed",
		Content:       raw(`[{"type":"content","content":{"type":"text","text":"ok"}}]`),
	}})
	if len(a.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(a.messages))
	}
	m := a.messages[0]
	if m.Kind != messageTool || m.ToolStatus != "completed" || m.ToolText != "ok" {
		t.Fatalf("tool message = %+v", m)
	}
	if !strings.Contains(m.ToolTitle, "go test") {
		t.Errorf("tool title = %q", m.ToolTitle)
	}
	if !m.Done {
		t.Error("tool not marked done")
	}
}

func TestSidebarTaskTreeGroupsProjectsRecentAndUngrouped(t *testing.T) {
	a := testApp()
	a.sessions = []listedSession{
		{SessionID: "1", Cwd: "/work/old", Title: "Old", UpdatedAt: "2026-11-09T10:00:00Z"},
		{SessionID: "2", Cwd: "/work/current", Title: "Current", UpdatedAt: "2026-11-01T10:00:00Z"},
		{SessionID: "3", Cwd: "/work/old", Title: "Grouped", UpdatedAt: "2026-11-10T10:00:00Z", Meta: sessionMeta{ProjectID: "p1"}},
	}
	a.projects = []projectView{{ID: "p1", Name: "MothX"}}
	tree := a.taskTree()
	if len(tree.Projects) != 1 || len(tree.Projects[0].Sessions) != 1 || tree.Projects[0].Sessions[0].SessionID != "3" {
		t.Fatalf("project tree = %+v", tree.Projects)
	}
	if len(tree.Recent) != 3 || tree.Recent[0].SessionID != "3" {
		t.Fatalf("recent tree = %+v", tree.Recent)
	}
	if len(tree.Ungrouped) != 2 {
		t.Fatalf("ungrouped tree = %+v", tree.Ungrouped)
	}
	a.search = "grouped"
	tree = a.taskTree()
	if len(tree.Projects) != 1 || len(tree.Projects[0].Sessions) != 1 {
		t.Fatalf("filtered project tree = %+v", tree.Projects)
	}
	if len(tree.Ungrouped) != 0 {
		t.Fatalf("filtered ungrouped tree = %+v", tree.Ungrouped)
	}
}

func TestEmptyViewRendersNativeChatShell(t *testing.T) {
	a := testApp()
	a.dark = true
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText(nativeChineseSlogan) {
		t.Fatalf("empty state tagline missing: %q", tt.Texts())
	}
	if !tt.HasText("新会话") || !tt.HasText("应用设置") {
		t.Fatalf("sidebar labels missing: %q", tt.Texts())
	}
	if !tt.HasText("Enter 发送 · Shift + Enter 换行") {
		t.Fatalf("composer hint missing: %q", tt.Texts())
	}
}

func TestChatViewRendersMessages(t *testing.T) {
	a := testApp()
	a.dark = true
	a.currentSession = "s1"
	a.currentTitle = "认识 MothX Native"
	a.messages = []*chatMessage{
		{ID: "u", Kind: messageUser, Text: "你好", Done: true},
		{ID: "a", Kind: messageAssistant, Text: "你好，这是 **原生** 回复。", Done: true},
	}
	a.messageIndex = map[string]*chatMessage{"u": a.messages[0], "a": a.messages[1]}
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("认识 MothX Native") {
		t.Fatalf("session title missing: %q", tt.Texts())
	}
	if !tt.HasText("你好，这是") {
		t.Fatalf("assistant markdown missing: %q", tt.Texts())
	}
}

// TestChatViewPreservesSoftLineBreaks pins the transcript's markdown
// options: a soft break inside a paragraph renders as its own line, as
// the TUI's streaming renderer does, instead of collapsing into a space.
func TestChatViewPreservesSoftLineBreaks(t *testing.T) {
	a := testApp()
	a.dark = true
	a.currentSession = "s1"
	a.messages = []*chatMessage{
		{ID: "a", Kind: messageAssistant, Text: "First line\nSecond line", Done: true},
	}
	a.messageIndex = map[string]*chatMessage{"a": a.messages[0]}
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("First line\nSecond line") {
		t.Fatalf("soft break collapsed: %q", tt.Texts())
	}
	if tt.HasText("First line Second line") {
		t.Fatalf("soft break rendered as a space: %q", tt.Texts())
	}
}

func TestNativeWindowOptionsHideSystemTitleBar(t *testing.T) {
	oldMac, oldLinux := nativeIsMac, nativeIsLinux
	t.Cleanup(func() { nativeIsMac, nativeIsLinux = oldMac, oldLinux })

	nativeIsMac, nativeIsLinux = true, false
	mac := nativeWindowOptions()
	if mac.TitleBarStyle != mygo.TitleBarHidden {
		t.Fatalf("macOS title bar style = %q, want hidden", mac.TitleBarStyle)
	}
	if mac.HideWindowButtons {
		t.Fatal("macOS must keep native traffic lights")
	}
	if mac.TrafficLightPosition == nil || mac.TrafficLightPosition.X != 12 || mac.TrafficLightPosition.Y != 12 {
		t.Fatalf("macOS traffic light position = %+v", mac.TrafficLightPosition)
	}
	if mac.Frameless || mac.DisableShadow {
		t.Fatalf("macOS window = frameless %v, disable shadow %v; want native frame", mac.Frameless, mac.DisableShadow)
	}

	nativeIsMac, nativeIsLinux = false, true
	linux := nativeWindowOptions()
	if !linux.Frameless {
		t.Fatal("Linux window must be frameless so no compositor decoration is added")
	}
	if !linux.DisableShadow {
		t.Fatal("Linux window must disable GTK's client-side decoration shadow")
	}
	if linux.TitleBarStyle != "" {
		t.Fatalf("Linux title bar style = %q, want empty for a frameless window", linux.TitleBarStyle)
	}
	if linux.HideWindowButtons {
		t.Fatal("Linux window must not set HideWindowButtons: a frameless window draws its own controls")
	}
	if linux.TitleBarHeight != 0 {
		t.Fatalf("Linux title bar height = %d, want 0 for a frameless window", linux.TitleBarHeight)
	}

	nativeIsMac, nativeIsLinux = false, false
	other := nativeWindowOptions()
	if other.TitleBarStyle != mygo.TitleBarHidden {
		t.Fatalf("non-macOS title bar style = %q, want hidden", other.TitleBarStyle)
	}
	if !other.HideWindowButtons {
		t.Fatal("non-macOS must draw its own window controls")
	}
	if other.TitleBarHeight != nativeTitleBarHeightOther {
		t.Fatalf("non-macOS title bar height = %d, want %d", other.TitleBarHeight, nativeTitleBarHeightOther)
	}
	if other.Frameless || other.DisableShadow {
		t.Fatalf("non-Linux window = frameless %v, disable shadow %v; want a hidden title bar", other.Frameless, other.DisableShadow)
	}
}

func TestTitleBarDistinguishesMacAndOtherPlatforms(t *testing.T) {
	oldMac, oldLinux := nativeIsMac, nativeIsLinux
	t.Cleanup(func() { nativeIsMac, nativeIsLinux = oldMac, oldLinux })

	// The other-platform projection is the hidden title bar (Windows), which
	// keeps its own frame, so no in-app resize strip is inset here.
	nativeIsMac, nativeIsLinux = false, false
	a := testApp()
	a.dark = true
	tester := newTestWindow(t, a.view, 1180, 760)
	if !tester.HasText("MothX") {
		t.Fatalf("title bar brand missing: %q", tester.Texts())
	}
	if _, ok := tester.Find("最小化"); !ok {
		t.Fatal("non-macOS title bar must draw a minimize control")
	}
	if _, ok := tester.Find("最大化"); !ok {
		t.Fatal("non-macOS title bar must draw a maximize control")
	}
	if _, ok := tester.Find("关闭窗口"); !ok {
		t.Fatal("non-macOS title bar must draw a close control")
	}

	nativeIsMac = true
	a = testApp()
	a.dark = true
	tester.Close()
	tester = newTestWindow(t, a.view, 1180, 760)
	tester.SetTitleBar(ui.TitleBar{Height: nativeTitleBarHeightMac, Left: 78})
	if !tester.HasText("Make OSCHINA Tokens Harness eXecution") {
		t.Fatalf("macOS title bar tagline missing: %q", tester.Texts())
	}
	if _, ok := tester.Find("关闭窗口"); ok {
		t.Fatal("macOS must use native traffic lights, not drawn controls")
	}
	brand, ok := tester.Find("MothX")
	if !ok || brand.X < 70 {
		t.Fatalf("macOS title bar did not clear the traffic lights: %+v (%v)", brand, ok)
	}
}

func TestTitleBarChromeHeightIncludesInsetAndBorder(t *testing.T) {
	oldMac, oldLinux := nativeIsMac, nativeIsLinux
	t.Cleanup(func() { nativeIsMac, nativeIsLinux = oldMac, oldLinux })

	nativeIsMac, nativeIsLinux = false, false
	if got, want := nativeTitleBarChromeHeight(ui.TitleBar{}), float32(nativeTitleBarHeightOther+nativeTitleBarBorder); got != want {
		t.Fatalf("non-Linux chrome height = %v, want %v", got, want)
	}

	nativeIsLinux = true
	if got, want := nativeTitleBarChromeHeight(ui.TitleBar{}), float32(nativeTitleBarHeightOther+nativeResizeInset+nativeTitleBarBorder); got != want {
		t.Fatalf("Linux chrome height = %v, want %v", got, want)
	}

	nativeIsLinux = false
	nativeIsMac = true
	if got, want := nativeTitleBarChromeHeight(ui.TitleBar{Height: 50}), float32(50+nativeTitleBarBorder); got != want {
		t.Fatalf("macOS chrome height = %v, want %v", got, want)
	}
}

func TestMaximizeControlDependsOnWindowState(t *testing.T) {
	icon, label := maximizeControl(false)
	if icon != iconMaximize || label != "最大化" {
		t.Fatalf("normal window control = %v %q, want maximize", icon != nil, label)
	}
	icon, label = maximizeControl(true)
	if icon != iconRestore || label != "向下还原" {
		t.Fatalf("maximized window control = %v %q, want restore", icon != nil, label)
	}
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	if got := T("向下还原"); got != "Restore Down" {
		t.Fatalf("restore label translation = %q, want Restore Down", got)
	}
}

// TestLinuxTitleBarClearsResizeStrip keeps the app-drawn title bar inside the
// outer pixels of a frameless Linux window: MyGo resizes such a window from
// its edges, so a control or drag handle under that strip would resize the
// window instead of receiving the click.
func TestLinuxTitleBarClearsResizeStrip(t *testing.T) {
	oldMac, oldLinux := nativeIsMac, nativeIsLinux
	t.Cleanup(func() { nativeIsMac, nativeIsLinux = oldMac, oldLinux })

	nativeIsMac, nativeIsLinux = false, true
	a := testApp()
	a.dark = true
	const width, height = 1180, 760
	tester := newTestWindow(t, a.view, float32(width), float32(height))

	close, ok := tester.Find("关闭窗口")
	if !ok {
		t.Fatal("Linux title bar must draw a close control")
	}
	if close.Y < float32(nativeResizeInset) {
		t.Fatalf("close control starts at y=%.1f, want at least %d clear of the top resize strip", close.Y, nativeResizeInset)
	}
	if close.X+close.W > float32(width-nativeResizeInset) {
		t.Fatalf("close control ends at x=%.1f, want at most %d clear of the right resize strip", close.X+close.W, width-nativeResizeInset)
	}
	brand, ok := tester.Find("MothX")
	if !ok {
		t.Fatal("Linux title bar brand missing")
	}
	if brand.Y < float32(nativeResizeInset) {
		t.Fatalf("title bar content starts at y=%.1f, want at least %d clear of the top resize strip", brand.Y, nativeResizeInset)
	}
	if brand.X < 12 {
		t.Fatalf("title bar content starts at x=%.1f, want at least 12 clear of the left resize strip", brand.X)
	}
}

func TestVersionFollowsRuntimeAndStripsTagPrefix(t *testing.T) {
	a := testApp()
	if got := a.version(); got != strings.TrimPrefix(NativeBuildVersion, "v") {
		t.Fatalf("version before connecting = %q, want build version %q", got, NativeBuildVersion)
	}
	a.runtimeVersion = "v1.3.108"
	if got := a.version(); got != "1.3.108" {
		t.Fatalf("version = %q, want 1.3.108", got)
	}
	a.dark = true
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("v1.3.108") {
		t.Fatalf("title bar did not follow the runtime version: %q", tt.Texts())
	}
}

func TestGlobeButtonTogglesLocale(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.dark = true
	tester := newTestWindow(t, a.view, 1180, 760)
	if _, ok := tester.Find("切换语言"); !ok {
		t.Fatalf("language globe missing: %q", tester.Texts())
	}
	if err := tester.Click("切换语言"); err != nil {
		t.Fatalf("click language globe: %v", err)
	}
	if CurrentLocale() != "en" {
		t.Fatalf("locale after globe click = %q, want en", CurrentLocale())
	}
	if _, ok := tester.Find("Switch language"); !ok {
		t.Fatalf("globe tooltip did not follow the locale: %q", tester.Texts())
	}
}

func TestLocalePreferenceRoundTrip(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.prefsPath = filepath.Join(t.TempDir(), nativePreferencesFile)
	SetLocale("en")
	a.saveNativePreferences()
	prefs, ok := loadNativePreferences(a.prefsPath)
	if !ok || prefs.Locale != "en" {
		t.Fatalf("saved locale preference = %+v", prefs)
	}
	SetLocale("zh")
	restored := testApp()
	restored.prefsPath = a.prefsPath
	restored.applyNativePreferences(prefs)
	if CurrentLocale() != "en" {
		t.Fatalf("restored locale = %q, want en", CurrentLocale())
	}
}

func TestThoughtHeaderShowsElapsedTime(t *testing.T) {
	a := testApp()
	a.dark = true
	a.currentSession = "s1"
	a.currentTitle = "思考"
	a.messages = []*chatMessage{
		{ID: "t", Kind: messageThought, Text: "reasoning", Done: true, Collapsed: true, ThoughtDuration: 12 * time.Second},
	}
	a.messageIndex = map[string]*chatMessage{"t": a.messages[0]}
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("已思考 · 12s") {
		t.Fatalf("thought header missing elapsed time: %q", tt.Texts())
	}
}

func TestFormatThoughtDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{40 * time.Millisecond, "<0.1s"},
		{450 * time.Millisecond, "0.5s"},
		{12 * time.Second, "12s"},
		{time.Minute, "1m"},
		{65 * time.Second, "1m 05s"},
	}
	for _, tc := range cases {
		if got := formatThoughtDuration(tc.in); got != tc.want {
			t.Errorf("formatThoughtDuration(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseQuestionOptionsShapes(t *testing.T) {
	opts := parseQuestionOptions(json.RawMessage(`[{"id":"pg","label":"PostgreSQL"},{"id":"lite","label":"SQLite"}]`))
	if len(opts) != 2 || opts[0].ID != "pg" || opts[1].Label != "SQLite" {
		t.Fatalf("object options = %+v", opts)
	}
	opts = parseQuestionOptions(json.RawMessage(`["A","B"]`))
	if len(opts) != 2 || opts[1].ID != "B" {
		t.Fatalf("string options = %+v", opts)
	}
}

func TestFileURIEscapesReservedPathCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mothx #?% 文件.txt")
	raw := fileURI(path)
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse file URI %q: %v", raw, err)
	}
	if parsed.Scheme != "file" || parsed.RawQuery != "" || parsed.Fragment != "" {
		t.Fatalf("file URI = %#v, want a path-only file URI", parsed)
	}
	if !strings.Contains(raw, "%23") || !strings.Contains(raw, "%3F") || !strings.Contains(raw, "%25") {
		t.Fatalf("file URI %q did not escape reserved path characters", raw)
	}
}

func TestNewChatInCanDetachWhileAnotherSessionRuns(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.messageIndex = make(map[string]*chatMessage)
	a.sessionStates = make(map[string]sessionSnapshot)
	a.workspace = "/work/active"
	a.draftCwd = "/work/active"
	a.running = true

	a.newChatIn("/work/other")

	if a.currentSession != "" || a.running {
		t.Fatalf("new chat did not detach: session=%q running=%v", a.currentSession, a.running)
	}
	if a.workspace != "/work/other" || a.draftCwd != "/work/other" {
		t.Fatalf("new chat workspace = %q draft = %q", a.workspace, a.draftCwd)
	}
	if state, ok := a.sessionStates["s1"]; !ok || !state.Running {
		t.Fatalf("previous session was not preserved: %+v", state)
	}
}

func TestApplicationSettingsPatchShapeIsMinimal(t *testing.T) {
	view := &applicationSettingsView{
		Defaults: applicationSettingsDefaults{DefaultMode: "yolo", EnablePlanTool: true, EnableArtifact: true, EnableACPArtifact: true, Authored: true, UpdateCheck: true},
	}
	form := applicationSettingsFormFromView(view)
	form.DefaultMode = "os"
	form.EnableArtifact = false
	form.UpdateCheck = false
	patch := applicationSettingsPatch(view, &form)
	if len(patch) != 1 {
		t.Fatalf("patch top-level keys = %d, want 1", len(patch))
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	defaultsObj, ok := decoded["defaults"].(map[string]any)
	if !ok {
		t.Fatalf("patch.defaults type = %T", decoded["defaults"])
	}
	wantKeys := []string{"defaultMode", "enablePlanTool", "enableArtifact", "enableACPArtifact", "authored", "updateCheck"}
	for _, k := range wantKeys {
		if _, exists := defaultsObj[k]; !exists {
			t.Fatalf("patch.defaults missing %q: %#v", k, defaultsObj)
		}
	}
	if len(defaultsObj) != len(wantKeys) {
		t.Fatalf("patch.defaults keys = %d, want %d: %#v", len(defaultsObj), len(wantKeys), defaultsObj)
	}
}

func TestApplicationSettingsDecodeIgnoresSecretSections(t *testing.T) {
	raw := json.RawMessage(`{
		"defaults": {"defaultMode": "agent", "enablePlanTool": true, "enableArtifact": false, "enableACPArtifact": true, "authored": false, "updateCheck": true},
		"imageGeneration": {"token": "sk-SUPERSECRET", "tokenConfigured": true},
		"webSearch": {"token": "web-SECRET"}
	}`)
	var view applicationSettingsView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Defaults.DefaultMode != "agent" {
		t.Errorf("defaultMode = %q", view.Defaults.DefaultMode)
	}
	if !view.Defaults.EnablePlanTool || view.Defaults.EnableArtifact || !view.Defaults.EnableACPArtifact || view.Defaults.Authored || !view.Defaults.UpdateCheck {
		t.Fatalf("defaults booleans = %+v", view.Defaults)
	}
}

func TestSettingsFeatureGateFallsBackWhenApplicationUnavailable(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"sessionListAll": true})
	a.openSettings()
	if !a.settingsOpen {
		t.Fatal("settings page did not open")
	}
	if a.settingsLoading {
		t.Fatal("settings should not load when feature is unavailable")
	}
	if a.settingsErr != "" {
		t.Fatalf("unexpected error when feature is missing: %q", a.settingsErr)
	}
	// The application tab is hidden, so navigation falls back to the
	// always-visible appearance section and never issues an ACP call.
	if a.settingsCategory != "appearance" || a.settingsTab != "appearance" {
		t.Fatalf("expected fallback to appearance, got category=%q tab=%q", a.settingsCategory, a.settingsTab)
	}
	a.retryLoadSettings()
	if a.settingsLoading {
		t.Fatal("retry must not call an unadvertised settings capability")
	}
}

func TestSettingsOpenStartsWithProvidersAndFallsBack(t *testing.T) {
	cases := []struct {
		name     string
		features map[string]bool
		category string
		tab      string
	}{
		{name: "providers", features: map[string]bool{"manageProviders": true}, category: "agent", tab: "providers"},
		{name: "settings", features: map[string]bool{"manageSettings": true}, category: "agent", tab: "providers"},
		{name: "application only", features: map[string]bool{"manageApplicationSettings": true}, category: "agent", tab: "application"},
		{name: "providers before application", features: map[string]bool{"manageProviders": true, "manageApplicationSettings": true}, category: "agent", tab: "providers"},
		{name: "none", features: map[string]bool{"sessionListAll": true}, category: "appearance", tab: "appearance"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			a.setFeatures(tc.features)
			a.openSettings()
			if a.settingsCategory != tc.category || a.settingsTab != tc.tab {
				t.Fatalf("open settings = category %q tab %q, want %q/%q", a.settingsCategory, a.settingsTab, tc.category, tc.tab)
			}
		})
	}
}

func TestSaveApplicationSettingsWithoutChangesShowsNoDirtyMessage(t *testing.T) {
	a := testApp()
	a.setFeatures(map[string]bool{"manageApplicationSettings": true})
	a.settingsOpen = true
	a.settingsView = &applicationSettingsView{
		Defaults: applicationSettingsDefaults{DefaultMode: "yolo", EnablePlanTool: true, EnableArtifact: true, EnableACPArtifact: true, Authored: true, UpdateCheck: true},
	}
	a.settingsForm = applicationSettingsFormFromView(a.settingsView)
	a.saveApplicationSettings()
	if a.settingsStatus != "没有需要保存的变更" {
		t.Fatalf("status = %q", a.settingsStatus)
	}
}

func TestSettingsPageRendersNativeApplicationForm(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{"manageApplicationSettings": true})
	a.settingsOpen = true
	a.settingsCategory = "agent"
	a.settingsTab = "application"
	a.settingsView = &applicationSettingsView{
		Defaults: applicationSettingsDefaults{DefaultMode: "yolo", EnablePlanTool: true, EnableArtifact: true, EnableACPArtifact: false, Authored: true, UpdateCheck: true},
	}
	a.settingsForm = applicationSettingsFormFromView(a.settingsView)
	tt := newTestWindow(t, a.view, 1180, 760)
	want := []string{
		"应用设置",
		"默认模式与审批", "默认模式", "高级安全设置",
		"工具与扩展", "上下文与重试", "其他",
		"保存", "取消",
	}
	for _, text := range want {
		if !tt.HasText(text) {
			t.Fatalf("settings page missing %q: %q", text, tt.Texts())
		}
	}
	if tt.HasText("启用 Plan 工具") || tt.HasText("沙箱级别") || tt.HasText("Agent AI 自动审批") {
		t.Fatal("collapsed controls or Agent review shown by default")
	}
	a.settingsForm.DefaultMode = "agent"
	a.settingsForm.HasAIReview = true
	repaintAll()
	tt.Frame()
	if !tt.HasText("Agent AI 自动审批") {
		t.Fatalf("Agent review missing: %q", tt.Texts())
	}
	if tt.HasText("沙箱级别") || tt.HasText("启用 Plan 工具") {
		t.Fatal("security and group controls must stay collapsed by default")
	}
	if err := tt.Click("展开 · 工具与扩展"); err != nil {
		t.Fatalf("expand tools group: %v", err)
	}
	repaintAll()
	tt.Frame()
	for _, text := range []string{
		"启用 Plan 工具", "启用 TUI/CLI 制品发布", "启用 Desktop (ACP) 制品发布",
		"启用 Web 搜索", "工具执行方式", "清除已保存的 Token", "搜索后端", "工具最大并发数",
		"启用图像生成", "图像 API Token",
	} {
		if !tt.HasText(text) {
			t.Fatalf("expanded tools missing %q: %q", text, tt.Texts())
		}
	}
	a.settingsForm.ExtraFiles = "draft.md"
	a.settingsForm.EnablePlanTool = true
	if err := tt.Click("收起 · 工具与扩展"); err != nil {
		t.Fatalf("collapse tools group: %v", err)
	}
	repaintAll()
	tt.Frame()
	if a.settingsForm.ExtraFiles != "draft.md" || !a.settingsForm.EnablePlanTool {
		t.Fatalf("collapsing a group lost the draft")
	}
	if tt.HasText("启用 Plan 工具") {
		t.Fatal("collapsed tools controls are still visible")
	}
	if err := tt.Click("展开 · 工具与扩展"); err != nil {
		t.Fatalf("re-expand tools group: %v", err)
	}
	repaintAll()
	tt.Frame()
	if !tt.HasText("启用 Plan 工具") {
		t.Fatal("re-expanded tools controls are not available")
	}
	if err := tt.Click("收起 · 工具与扩展"); err != nil {
		t.Fatalf("collapse tools group again: %v", err)
	}
	repaintAll()
	tt.Frame()
	if err := tt.Click("展开 · 上下文与重试"); err != nil {
		t.Fatalf("expand context group: %v", err)
	}
	repaintAll()
	tt.Frame()
	for _, text := range []string{
		"加载上下文文件", "启用上下文压缩", "重试模型请求", "额外上下文文件（每行一个）", "模型请求最大重试次数",
	} {
		if !tt.HasText(text) {
			t.Fatalf("expanded context settings missing %q: %q", text, tt.Texts())
		}
	}
	if err := tt.Click("收起 · 上下文与重试"); err != nil {
		t.Fatalf("collapse context group: %v", err)
	}
	repaintAll()
	tt.Frame()
	if err := tt.Click("展开 · 其他"); err != nil {
		t.Fatalf("expand other group: %v", err)
	}
	repaintAll()
	tt.Frame()
	for _, text := range []string{"使用作者模式", "启动时检查更新", "任务完成系统提醒"} {
		if !tt.HasText(text) {
			t.Fatalf("expanded other settings missing %q: %q", text, tt.Texts())
		}
	}
	a.settingsSecurityOpen = true
	repaintAll()
	tt.Frame()
	if !tt.HasText("沙箱级别") || !tt.HasText("写入前要求确认") || tt.HasText("允许网络访问") {
		t.Fatalf("unexpected security controls: %q", tt.Texts())
	}
}

func TestSettingsViewIsThreePane(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageKnowledgeBases":      true,
		"manageSkills":              true,
		"manageSkillHub":            true,
		"manageExperts":             true,
		"manageEnv":                 true,
		"manageChannels":            true,
		"manageMcp":                 true,
		"manageMemory":              true,
		"manageCron":                true,
		"manageServeConfig":         true,
		"manageStats":               true,
	})
	a.openSettings()
	tt := newTestWindow(t, a.view, 1180, 760)
	for _, text := range []string{"分类", "条目", "返回对话", "应用设置"} {
		if !tt.HasText(text) {
			t.Fatalf("settings shell missing %q: %q", text, tt.Texts())
		}
	}
	for _, cat := range []string{"外观", "Agent", "集成", "自动化", "系统"} {
		if !tt.HasText(cat) {
			t.Fatalf("settings category rail missing %q: %q", cat, tt.Texts())
		}
	}
}

func TestSettingsViewFiltersSectionsByCapability(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{
		"manageApplicationSettings": true,
		"manageKnowledgeBases":      true,
	})
	a.openSettings()
	a.setSettingsCategory("agent")
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("应用") {
		t.Fatalf("application section should be visible: %q", tt.Texts())
	}
	if !tt.HasText("知识库") {
		t.Fatalf("knowledge section should be visible: %q", tt.Texts())
	}
}

func TestSettingsLocalPagesAreReal(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{})
	a.openSettings()
	tt := newTestWindow(t, a.view, 1180, 760)

	a.setSettingsTab("appearance")
	repaintAll()
	tt.Frame()
	if !tt.HasText("主题") || !tt.HasText("深色") || !tt.HasText("浅色") {
		t.Fatalf("appearance page missing theme controls: %q", tt.Texts())
	}

	a.setSettingsTab("runtime")
	repaintAll()
	tt.Frame()
	if !tt.HasText("解析的运行时") || !tt.HasText("解析来源") {
		t.Fatalf("runtime page missing launch-time state: %q", tt.Texts())
	}

	a.setSettingsTab("about")
	repaintAll()
	tt.Frame()
	if !tt.HasText("关于与致谢") || !tt.HasText(a.version()) {
		t.Fatalf("about page missing version or connection info: %q", tt.Texts())
	}
}

func TestSettingsProvidersPanelIsReal(t *testing.T) {
	a := settingsTestApp(t, map[string]bool{
		"manageApplicationSettings": true,
		"manageProviders":           true,
		"manageProviderConfig":      true,
		"manageSettings":            true,
	}, "agent", "providers")
	installProviderFixture(a)
	// A directly selected provider tab must not start a load during rendering.
	a.providers.Loading = false

	tt := newTestWindow(t, a.view, 1180, 760)
	for _, want := range []string{
		"供应商目录", "默认供应商与模型", "保存默认值",
		"选择默认供应商和模型，保存后用于新会话。",
		"新建供应商", "保存供应商", "测试连接", "连接", "模型", "高级", "API 密钥",
	} {
		if !tt.HasText(want) {
			t.Fatalf("providers panel missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("默认模式") {
		t.Fatalf("providers pane must not reuse application form fields: %q", tt.Texts())
	}
	if tt.HasText("该设置项由 ACP-backed 服务管理") {
		t.Fatalf("providers pane must not render the management placeholder: %q", tt.Texts())
	}
}

func TestSettingsBackToChatRestoresChatShell(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{"manageApplicationSettings": true})
	a.openSettings()
	a.settingsView = &applicationSettingsView{
		Defaults: applicationSettingsDefaults{DefaultMode: "yolo", EnablePlanTool: true, EnableArtifact: true, EnableACPArtifact: true, Authored: true, UpdateCheck: true},
	}
	a.settingsForm = applicationSettingsFormFromView(a.settingsView)
	tt := newTestWindow(t, a.view, 1180, 760)
	if !tt.HasText("应用设置") {
		t.Fatalf("settings did not open: %q", tt.Texts())
	}

	if err := tt.Click("返回对话"); err != nil {
		t.Fatalf("click 返回对话: %v", tt.Texts())
	}

	if a.settingsOpen {
		t.Fatal("settings should be closed after returning to chat")
	}
	if !tt.HasText(nativeChineseSlogan) {
		t.Fatalf("chat shell not restored: %q", tt.Texts())
	}
	if tt.HasText("分类") {
		t.Fatalf("settings rail leaked into chat shell: %q", tt.Texts())
	}
}

func TestSettingsAndHistoryViewsAreMutuallyExclusive(t *testing.T) {
	a := testApp()
	a.history = true
	a.historyOpen = true
	a.openSettings()
	if !a.settingsOpen || a.historyOpen || a.history {
		t.Fatalf("opening settings must close history: settings=%v historyOpen=%v history=%v", a.settingsOpen, a.historyOpen, a.history)
	}
	a.closeSettings()
	a.historyOpen = true
	if a.settingsOpen && a.historyOpen {
		t.Fatal("settings and history must not be active together")
	}
}

func TestToolUpdateKeepsInputDiffAndLocations(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	a.applyUpdate(sessionUpdateNotification{
		SessionID: "s1",
		Update: sessionUpdate{
			SessionUpdate: "tool_call",
			ToolCallID:    "t1",
			Title:         "edit",
			Kind:          "edit",
			Status:        "completed",
			RawInput:      map[string]any{"path": "main.go", "command": "go test"},
			Locations:     []toolLocation{{Path: "main.go"}, {Path: "view.go"}},
			Content:       json.RawMessage(`[{"type":"diff","path":"main.go","oldText":"old line","newText":"new line"}]`),
		},
	})
	if len(a.messages) != 1 {
		t.Fatalf("messages = %d", len(a.messages))
	}
	m := a.messages[0]
	if m.ToolInput["command"] != "go test" {
		t.Fatalf("tool input = %#v", m.ToolInput)
	}
	if len(m.ToolDiffs) != 1 || m.ToolDiffs[0].OldText != "old line" || m.ToolDiffs[0].NewText != "new line" {
		t.Fatalf("tool diffs = %#v", m.ToolDiffs)
	}
	if len(m.ToolLocations) != 2 || m.ToolLocations[1] != "view.go" {
		t.Fatalf("tool locations = %#v", m.ToolLocations)
	}
	if text := toolDiffText(m.ToolDiffs[0]); !strings.Contains(text, "- old line") || !strings.Contains(text, "+ new line") {
		t.Fatalf("diff text = %q", text)
	}
}

func TestPlanActionsOnlyAttachToLatestAssistant(t *testing.T) {
	app := testApp()
	app.currentSession = "s1"
	message := app.appendMessage(&chatMessage{ID: "plan", Kind: messageAssistant, Done: true})
	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "planning_actions", PlanVersion: "first"})
	if message.PlanVersion != "first" {
		t.Fatal("missing plan actions")
	}
	app.appendMessage(&chatMessage{ID: "next", Kind: messageUser, Done: true})
	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "planning_actions", PlanVersion: "late"})
	if message.PlanVersion != "first" {
		t.Fatal("late projection replaced another turn")
	}
}

func TestDecisionDeadlineUpdatesInlineCard(t *testing.T) {
	a := testApp()
	a.currentSession = "s1"
	d := &decision{ID: json.RawMessage(`"req-1"`), Kind: "permission", Title: "bash", RawInput: map[string]any{"command": "go test"}}
	a.appendMessage(&chatMessage{ID: "decision:req-1", Kind: messageDecision, Decision: d})
	for _, status := range []string{"reviewing", "manual"} {
		a.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "approval_review", RequestID: "req-1", Status: status})
		if d.ReviewStatus != status || d.Resolved {
			t.Fatalf("review did not retain the pending card: %+v", d)
		}
	}
	remaining := 1500
	a.applyDecisionDeadline(sessionEvent{
		Event:     "decision_deadline",
		RequestID: "req-1",
		Kind:      "approval",
		Remaining: &remaining,
	})
	if d.Deadline.IsZero() {
		t.Fatal("deadline was not projected")
	}
	if label := decisionDeadlineLabel(d.Deadline); label == "" {
		t.Fatal("deadline label is empty")
	}
	// Numeric JSON-RPC ids must not be mistaken for strings.
	if got := decisionIDString(json.RawMessage(`42`)); got != "42" {
		t.Fatalf("numeric id = %q", got)
	}
}

func TestDecisionCardRendersInlineAndResolves(t *testing.T) {
	a := testApp()
	a.dark = true
	a.themeSet = true
	a.currentSession = "s1"
	d := &decision{
		ID:      json.RawMessage(`"req-2"`),
		Kind:    "question",
		Session: "s1",
		Title:   "继续吗",
		Prompt:  "请确认是否继续",
		Options: []decisionOption{{ID: "yes", Label: "继续"}, {ID: "no", Label: "停止"}},
	}
	a.appendMessage(&chatMessage{ID: "decision:req-2", Kind: messageDecision, Decision: d})
	tt := newTestWindow(t, a.view, 1180, 900)
	for _, want := range []string{"继续吗", "请确认是否继续", "继续", "停止"} {
		if !textPresent(tt, want) {
			t.Fatalf("decision card missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("继续"); err != nil {
		t.Fatalf("click question option: %v", err)
	}
	if d.Resolved || d.Error == "" {
		t.Fatalf("offline decision must remain retryable: %+v", d)
	}
	if !textPresent(tt, d.Error) {
		t.Fatalf("response error missing: %q", tt.Texts())
	}
}

func TestUsageLabelProjectsContextAndCost(t *testing.T) {
	a := testApp()
	if got := a.usageLabel(); got != "" {
		t.Fatalf("empty usage label = %q", got)
	}
	a.usageUsed = 2500
	a.usageSize = 10000
	a.usageCost = 0.0123
	a.usageCurrency = "USD"
	want := "2500 / 10000 (25%) · $0.0123"
	if got := a.usageLabel(); got != want {
		t.Fatalf("usage label = %q, want %q", got, want)
	}
}

func TestPathWithinDirectoryKeepsAttachmentBoundary(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "notes.txt")
	outside := filepath.Join(filepath.Dir(root), "outside.txt")
	if !pathWithinDirectory(root, inside) {
		t.Fatal("file inside the workspace must stay a resource_link")
	}
	if pathWithinDirectory(root, outside) {
		t.Fatal("file outside the workspace must be embedded")
	}
	if pathWithinDirectory("", outside) {
		t.Fatal("empty workspace must embed")
	}
}

func TestBackgroundRenameDuringSessionLoad(t *testing.T) {
	a := testApp()
	a.currentSession, a.loadingSession, a.currentTitle = "B", "B", "visible"
	a.sessions = []listedSession{{SessionID: "A"}}
	a.applyUpdate(sessionUpdateNotification{SessionID: "A", Update: sessionUpdate{SessionUpdate: "session_info_update", Title: "renamed"}})
	if !a.sessionLoadCurrent("B", 0, 0) || a.currentTitle != "visible" || a.sessions[0].Title != "renamed" {
		t.Fatalf("load=%q title=%q catalog=%q", a.loadingSession, a.currentTitle, a.sessions[0].Title)
	}
}

func TestReplacedClientQueuedSessionNotifications(t *testing.T) {
	a := testApp()
	q := installDispatchQueue(a)
	old := newACPClient(nil, nil, nil)
	a.setClient(old)
	a.currentSession, a.running = "B", true
	a.handleIncoming(old, incoming{Method: "session/update", Params: json.RawMessage(`{"sessionId":"B","update":{"sessionUpdate":"session_info_update","title":"old"}}`)})
	a.handleIncoming(old, incoming{Method: "_mothx/session_event", Params: json.RawMessage(`{"sessionId":"B","event":"terminal"}`)})
	a.setClient(newACPClient(nil, nil, nil))
	q.drain()
	if !a.running || a.currentTitle == "old" {
		t.Fatal("old notifications changed the active session")
	}
}

func TestStreamAndApprovalKeepMountedChatInteractive(t *testing.T) {
	a := testApp()
	a.post = func(fn func()) { fn() }
	a.currentSession, a.running = "s1", true
	a.taskMonitor = true
	for i := range 60 {
		a.appendMessage(&chatMessage{ID: strconv.Itoa(i), Kind: messageUser, Text: "history " + strconv.Itoa(i), Done: true})
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	list := a.list
	send := func(method string, params any) {
		t.Helper()
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		a.handleIncoming(a.client(), incoming{Method: method, Params: raw})
		tt.Frame()
		if a.list != list {
			t.Fatalf("%s remounted the transcript", method)
		}
	}
	delta := func(kind, text string) {
		send("session/update", sessionUpdateNotification{SessionID: "s1", Update: transcriptTextUpdate(kind, "msg", text)})
	}
	delta("agent_thought_chunk", "first")
	delta("agent_thought_chunk", " second")
	if !tt.HasText("first second") {
		t.Fatalf("missing thought preview: %q", tt.Texts())
	}
	delta("agent_message_chunk", "hello")
	delta("agent_message_chunk", " world")
	tt.Advance(time.Second)
	if !tt.HasText("hello world") || !a.list.AtEnd() || tt.HasText("思考中…") {
		t.Fatalf("missing live reply: %q", tt.Texts())
	}
	a.queueDecision(a.client(), decision{ID: json.RawMessage(`"req"`), Kind: "permission", Session: "s1", Title: "bash"})
	tt.Frame()
	review := sessionEvent{SessionID: "s1", Event: "approval_review", RequestID: "req", Status: "reviewing"}
	send("_mothx/session_event", review)
	remaining := 60000
	send("_mothx/session_event", sessionEvent{SessionID: "s1", Event: "decision_deadline", RequestID: "req", Remaining: &remaining})
	tt.Advance(2 * time.Second)
	if !tt.HasText("AI 正在代理审批中…") || a.list != list {
		t.Fatalf("approval countdown disturbed the chat: %q", tt.Texts())
	}
	review.Status = "manual"
	send("_mothx/session_event", review)
	if tt.HasText("AI 正在代理审批中…") || !tt.HasText("AI 已转人工确认") {
		t.Fatalf("review state did not settle: %q", tt.Texts())
	}
	bounds := list.Bounds()
	// Drag the vertical thumb while the live row grows between pointer moves.
	thumb := ui.Point{X: bounds.X + bounds.W - 5, Y: bounds.Y + bounds.H - 10}
	tt.MoveTo(thumb)
	tt.Press(thumb, 0)
	before, _ := list.Visible()
	for range 5 {
		delta("agent_message_chunk", " more")
		thumb.Y -= bounds.H / 10
		tt.MoveTo(thumb)
	}
	tt.Release(thumb)
	first, _ := list.Visible()
	if list.AtEnd() || first >= before-5 {
		t.Fatalf("thumb drag did not move through history: row %d to %d", before, first)
	}
	settings, ok := tt.Find("应用设置")
	if !ok {
		t.Fatal("settings missing")
	}
	point := ui.Point{X: settings.X + settings.W/2, Y: settings.Y + settings.H/2}
	tt.Press(point, 0)
	for range 8 {
		delta("agent_message_chunk", " more")
	}
	if now, _ := list.Visible(); now != first || list.AtEnd() {
		t.Fatalf("stream moved reader from row %d to %d", first, now)
	}
	tt.Release(point)
	tt.Frame()
	if !a.settingsOpen {
		t.Fatal("stream interrupted the settings click")
	}
	revision := kit.RepaintSignal().Peek()
	delta("agent_message_chunk", " while settings are open")
	if kit.RepaintSignal().Peek() != revision || a.visibleRows != nil {
		t.Fatal("incoming text rebuilt settings or retained the hidden transcript")
	}
}

func TestDispatchedSessionUpdatesReachMountedChat(t *testing.T) {
	a := testApp()
	a.post = func(fn func()) { fn() }
	tt := newTestWindow(t, a.view, 1180, 760)
	tt.Frame()
	session := listedSession{SessionID: "async-session", Title: "Async session title"}
	a.dispatch(func() { a.sessionsLoaded = true; a.sessions = []listedSession{session} })
	tt.Frame()
	if !tt.HasText(session.Title) {
		t.Fatal("catalog response did not refresh the sidebar")
	}
	a.selectSession(session)
	a.historyOpen = true
	a.selectSession(session)
	if a.surfaceName() != "chat" {
		t.Fatal("selecting the active session did not leave history")
	}
	a.dispatch(func() {
		a.messages = []*chatMessage{{ID: "reply", Kind: messageAssistant, Text: "Loaded transcript reply", Done: true}}
	})
	tt.Frame()
	if !tt.HasText("Loaded transcript reply") {
		t.Fatal("transcript response did not refresh the chat")
	}
}

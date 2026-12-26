package desktop

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func taskMonitorTestApp(t *testing.T) *nativeApp {
	t.Helper()
	a := testApp()
	a.themeSet = true
	a.taskMonitor = true
	a.currentSession = "s1"
	a.cwd = "/work/alpha"
	a.workspace = "/work/alpha"
	a.mode = "yolo"
	a.modelLabel = "gpt-5"
	a.setFeatures(map[string]bool{
		"subagentPanel": true,
		"manageSkills":  true,
		"manageMcp":     true,
	})
	truth, falsity := true, false
	a.messages = []*chatMessage{
		{ID: "t1", Kind: messageTool, ToolID: "t1", ToolKind: "execute", ToolTitle: "bash: mvn test", ToolStatus: "completed"},
		{ID: "t2", Kind: messageTool, ToolID: "t2", ToolKind: "execute", ToolTitle: "bash: git status", ToolStatus: "failed"},
		{ID: "t4", Kind: messageTool, ToolID: "t4", ToolKind: "read", ToolTitle: "read: path=/work/alpha/a.go", ToolStatus: "completed"},
		{ID: "t5", Kind: messageTool, ToolID: "t5", ToolKind: "edit", ToolTitle: "edit: path=/work/alpha/notes.md", ToolStatus: "completed", ToolLocations: []string{"/work/alpha/notes.md"}},
		{ID: "a1", Kind: messageArtifact, ArtifactID: "a1", Filename: "report.md", MediaType: "text/markdown", ArtifactSize: 2048},
	}
	a.subagentRosters = map[string][]subagentInfoView{
		"s1": {{AgentID: "ag1", MemberDisplayName: "Explorer", MemberRole: "search", Status: "completed"}},
	}
	a.taskMonitorCatalogs = taskMonitorCatalogs{
		SessionID: "s1",
		Cwd:       "/work/alpha",
		Loaded:    true,
		Skills: []taskMonitorSkill{
			{Name: "java-architect-standards"},
			{Name: "rust-review", Enabled: &falsity},
			{Name: "deploy", Active: true},
		},
		GlobalServers:  []taskMonitorServer{{Name: "knowledge", Enabled: &truth}},
		ProjectServers: []taskMonitorServer{{Name: "context", Enabled: &falsity}},
		Changes: []taskMonitorChangedFile{
			{Path: "notes.md", Change: "modified"},
			{Path: "out/shell-generated.docx", Change: "added"},
		},
	}
	return a
}

func TestTaskMonitorRendersCanonicalSections(t *testing.T) {
	a := taskMonitorTestApp(t)
	tt := newTestWindow(t, a.view, 1180, 760)
	for _, want := range []string{
		"任务监控", "环境信息", "/work/alpha", "子智能体", "Explorer", "后台进程", "mvn test",
		"技能与 MCP", "java-architect-standards", "deploy", "knowledge", "context", "已加载", "已启用", "已停用", "制品", "report.md",
	} {
		if !textPresent(tt, want) {
			t.Fatalf("task monitor missing %q: %q", want, tt.Texts())
		}
	}
}

// TestTaskMonitorCatalogStaleSnapshotShowsLoading pins the freshness rule: a
// snapshot from another session/cwd never leaks its rows, and the dock asks the
// user to wait instead of claiming there is nothing configured.
func TestTaskMonitorCatalogStaleSnapshotShowsLoading(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.taskMonitorCatalogs.SessionID = "s2"
	tt := newTestWindow(t, a.view, 1180, 760)
	if !textPresent(tt, "正在读取…") {
		t.Fatalf("stale snapshot did not render loading: %q", tt.Texts())
	}
	if textPresent(tt, "java-architect-standards") {
		t.Fatalf("stale skill rows leaked into a different session: %q", tt.Texts())
	}
}

// TestTaskMonitorCatalogNotConnectedIsExplicit keeps "nothing configured" and
// "never connected" distinct in both locales.
func TestTaskMonitorCatalogNotConnectedIsExplicit(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.taskMonitorCatalogs.SkillsErr = "尚未连接到 MothX ACP。"
	a.taskMonitorCatalogs.GlobalMCPErr = "尚未连接到 MothX ACP。"
	tt := newTestWindow(t, func() {
		p := a.applyTheme()
		a.taskMonitorView(p)
	}, 320, 760)
	if !textPresent(tt, "尚未连接到 MothX ACP。") {
		t.Fatalf("not-connected state missing: %q", tt.Texts())
	}
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	tt.Close()
	tt = newTestWindow(t, func() {
		p := a.applyTheme()
		a.taskMonitorView(p)
	}, 320, 760)
	if !textPresent(tt, "Not connected to MothX ACP.") {
		t.Fatalf("English not-connected state missing: %q", tt.Texts())
	}
}

func TestTaskMonitorProjectionsFilterCanonicalKinds(t *testing.T) {
	a := taskMonitorTestApp(t)
	if procs := a.taskMonitorProcesses(); len(procs) != 2 {
		t.Fatalf("execute tool calls projected as processes: got %d, want 2", len(procs))
	}
	if arts := a.taskMonitorArtifacts(); len(arts) != 1 || arts[0].Filename != "report.md" {
		t.Fatalf("artifact projection: got %d entries", len(arts))
	}
	if agents := a.taskMonitorSubagents(); len(agents) != 1 || agents[0].AgentID != "ag1" {
		t.Fatalf("subagent roster projection: got %d entries", len(agents))
	}
}

func TestTaskMonitorGitChangesSection(t *testing.T) {
	a := taskMonitorTestApp(t)
	tt := newTestWindow(t, a.view, 1180, 760)
	for _, want := range []string{"制品", "变更", "notes.md", "shell-generated.docx", "新增文件", "修改文件"} {
		if !textPresent(tt, want) {
			t.Fatalf("outputs section missing %q: %q", want, tt.Texts())
		}
	}
	files := a.taskMonitorChangedFiles()
	if len(files) != 2 {
		t.Fatalf("git status projection: got %d files, want 2: %+v", len(files), files)
	}
}

func TestTaskMonitorGitChangesNonRepositoryState(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.taskMonitorCatalogs.Changes = nil
	a.taskMonitorCatalogs.ChangesNotRepo = true
	tt := newTestWindow(t, a.view, 1180, 760)
	if !textPresent(tt, "当前工作目录不是 Git 仓库") {
		t.Fatalf("missing non-repository state: %q", tt.Texts())
	}
}

func TestTaskMonitorSubagentRowFromCanonicalEvent(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.subagentRosters = nil
	a.handleSessionEvent(sessionEvent{
		Event:             "subagent",
		SessionID:         "s1",
		AgentID:           "ag9",
		MemberDisplayName: "Reviewer",
		MemberRole:        "critic",
		Status:            "started",
	})
	if agents := a.taskMonitorSubagents(); len(agents) != 1 || agents[0].AgentID != "ag9" {
		t.Fatalf("canonical subagent event did not reach the monitor roster: %+v", agents)
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	if !textPresent(tt, "Reviewer · critic") {
		t.Fatalf("monitor missing subagent row: %q", tt.Texts())
	}
	if err := tt.Click("Reviewer · critic"); err != nil {
		t.Fatalf("open subagent panel from monitor row: %v", err)
	}
	if !a.subagent.Open || a.subagent.Selected != "ag9" {
		t.Fatalf("monitor row did not open the canonical subagent panel: %+v", a.subagent)
	}
}

// TestTaskMonitorCloseSpringsTheDock pins the dock's motion: hiding it keeps
// the panel in the clipped column while the width springs away, so the content
// slides out instead of vanishing in one frame, and it leaves once the column
// rests at zero.
func TestTaskMonitorCloseSpringsTheDock(t *testing.T) {
	a := taskMonitorTestApp(t)
	tt := newTestWindow(t, a.view, 1180, 760)
	tt.Advance(time.Second)
	before, ok := tt.Find("环境信息")
	if !ok {
		t.Fatalf("dock section missing while open: %q", tt.Texts())
	}

	a.taskMonitor = false
	repaintAll()
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("hiding the dock started no width motion")
	}
	first, ok := tt.Find("环境信息")
	if !ok {
		t.Fatal("the panel left before the dock finished closing")
	}
	if first.X <= before.X || first.X >= before.X+nativeTaskMonitorWidth-1 {
		t.Fatalf("the first frame x = %.1f, want a dock on its way out of %.1f", first.X, before.X)
	}

	tt.Advance(80 * time.Millisecond)
	mid, ok := tt.Find("环境信息")
	if !ok {
		t.Fatal("the panel left while the dock still had width")
	}
	if mid.X <= first.X {
		t.Fatalf("mid-spring x = %.1f, want further out than %.1f", mid.X, first.X)
	}

	tt.Advance(time.Second)
	if tt.HasText("环境信息") {
		t.Fatalf("dock sections still rendered after closing: %q", tt.Texts())
	}
}

func TestTaskMonitorToggleHidesDockAndPersists(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.prefsPath = filepath.Join(t.TempDir(), "native-preferences.json")
	tt := newTestWindow(t, a.view, 1180, 760)
	if !textPresent(tt, "环境信息") {
		t.Fatalf("dock sections missing while open: %q", tt.Texts())
	}
	if err := tt.Click("隐藏任务监控"); err != nil {
		t.Fatalf("hide dock: %v", err)
	}
	repaintAll()
	tt.Frame()
	// The dock springs closed: its panel stays in the tree while the clip
	// still covers it, then leaves.
	tt.Advance(time.Second)
	if a.taskMonitor {
		t.Fatal("toggle did not close the dock")
	}
	if tt.HasText("环境信息") {
		t.Fatalf("dock sections still rendered after hide: %q", tt.Texts())
	}
	prefs, ok := loadNativePreferences(a.prefsPath)
	if !ok || prefs.TaskMonitorVisible == nil || *prefs.TaskMonitorVisible {
		t.Fatalf("hidden dock not persisted: %+v", prefs)
	}
	restored := testApp()
	restored.applyNativePreferences(prefs)
	if restored.taskMonitor {
		t.Fatal("preference did not restore the hidden dock")
	}
	if err := tt.Click("任务监控"); err != nil {
		t.Fatalf("reopen dock from title bar: %v", err)
	}
	repaintAll()
	tt.Frame()
	if !a.taskMonitor || !textPresent(tt, "环境信息") {
		t.Fatalf("title bar toggle did not reopen the dock: %q", tt.Texts())
	}
}

func TestSettingsAppearanceLivePreviewRepaintsOnThemeChoice(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"
	tt := newTestWindow(t, a.view, 1180, 760)
	for _, want := range []string{"实时预览", "随选择即时更新", "主题", "浅色"} {
		if !textPresent(tt, want) {
			t.Fatalf("appearance bento missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("choose dark theme: %v", err)
	}
	repaintAll()
	tt.Frame()
	if !a.dark {
		t.Fatal("theme choice did not repaint the shell")
	}
	if !textPresent(tt, "实时预览") {
		t.Fatalf("live preview disappeared after theme switch: %q", tt.Texts())
	}
}

func TestSettingsAppearanceEnglishHasNoChinese(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "appearance"
	a.settingsTab = "appearance"
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	tt := newTestWindow(t, func() {
		p := a.applyTheme()
		a.settingsPage(p)
	}, 1180, 760)
	assertNoChineseUI(t, "settings appearance", tt.Texts())
}

func TestTaskMonitorEnglishHasNoChinese(t *testing.T) {
	a := taskMonitorTestApp(t)
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	tt := newTestWindow(t, func() {
		p := a.applyTheme()
		a.taskMonitorView(p)
	}, 320, 760)
	assertNoChineseUI(t, "task monitor", tt.Texts())
	for _, want := range []string{"Task Monitor", "Environment", "Sub-agents", "Background processes", "Skills & MCP", "Artifact"} {
		if !textPresent(tt, want) {
			t.Fatalf("English task monitor missing %q: %q", want, tt.Texts())
		}
	}
}

func TestTaskMonitorConversationDigestHoverCard(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = []*chatMessage{
		{ID: "u1", Kind: messageUser, Text: "帮我看一下回调 JSON", Done: true},
		{ID: "a1", Kind: messageAssistant, Text: "回调JSON证实UMS不回传原值，方案A排除。", Done: true},
		{ID: "u2", Kind: messageUser, Text: "再跑一次测试", Done: true},
		{ID: "a2", Kind: messageAssistant, Text: "测试通过，生成报告在 notes.md", Done: true},
	}
	turns := a.conversationDigest(3)
	if len(turns) != 2 || turns[1].User == "" || turns[1].Assistant == "" {
		t.Fatalf("digest pairing wrong: %+v", turns)
	}
	// 每轮携带该轮用户消息锚点；点击摘要轮应定位到该轮开始而非会话顶部。
	if turns[1].UserID != "u2" {
		t.Fatalf("digest anchor wrong: %+v", turns[1])
	}
	if !a.jumpToDigestTurn("u1") || !a.jumpToDigestTurn("u2") {
		t.Fatal("digest jump anchor not found in transcript")
	}
	if a.jumpToDigestTurn("missing") {
		t.Fatal("unknown anchor must not jump")
	}
	tt := newTestWindow(t, a.view, 1180, 760)
	if !textPresent(tt, "对话摘要") || !textPresent(tt, "悬停展开") {
		t.Fatalf("digest card missing: %q", tt.Texts())
	}
	if !textPresent(tt, "测试通过，生成报告在 notes.md") {
		t.Fatalf("collapsed digest missing latest AI line: %q", tt.Texts())
	}
}

func TestConversationUserPipsOrderingAndCap(t *testing.T) {
	a := taskMonitorTestApp(t)
	a.messages = nil
	for i := 0; i < 16; i++ {
		a.messages = append(a.messages,
			&chatMessage{ID: fmt.Sprintf("u%d", i), Kind: messageUser, Text: fmt.Sprintf("问题 %d", i), Done: true},
			&chatMessage{ID: fmt.Sprintf("a%d", i), Kind: messageAssistant, Text: fmt.Sprintf("回答 %d", i), Done: true},
		)
	}
	pips := a.conversationUserPips(12)
	if len(pips) != 12 || pips[0].UserID != "u4" || pips[11].UserID != "u15" {
		t.Fatalf("pip cap/order wrong: len=%d first=%s last=%s", len(pips), pips[0].UserID, pips[len(pips)-1].UserID)
	}
	if pips[0].User == "" || pips[0].Assistant != "" {
		t.Fatalf("pips must carry only my prompt content: %+v", pips[0])
	}
	if got := a.conversationUserPips(3); len(got) != 3 || got[2].UserID != "u15" {
		t.Fatalf("pip limit wrong: %+v", got)
	}
}

func TestSettingsStatsNewUIRendersKPIsShareRingAndBreakdown(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "system"
	a.settingsTab = "stats"
	a.setFeatures(map[string]bool{"manageStats": true})
	a.stats.Loaded = true
	a.stats.Days = 7
	a.stats.Group = "day"
	a.stats.Summary = statsSummaryView{Sessions: 12, Runs: 48, Tokens: statsTokensView{Input: 900000, Output: 300000}, Cost: 0.12}
	points := make([]statsPointView, 0, 7)
	for i := 0; i < 7; i++ {
		runs := 4 + i
		points = append(points, statsPointView{Date: fmt.Sprintf("12-0%d", i+1), Runs: runs, Tokens: int64(runs) * 24000})
	}
	a.stats.Points = points
	tt := newTestWindow(t, a.view, 1180, 900)
	for _, want := range []string{"Tokens 构成", "较前半段", "明细", "运行趋势", "统计窗口"} {
		if !textPresent(tt, want) {
			t.Fatalf("stats new UI missing %q: %q", want, tt.Texts())
		}
	}
}

package desktop

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"
)

func fullApplicationSettingsView() *applicationSettingsView {
	return &applicationSettingsView{
		Defaults: applicationSettingsDefaults{
			DefaultMode:       "yolo",
			EnablePlanTool:    true,
			EnableArtifact:    true,
			EnableACPArtifact: true,
			Authored:          true,
			UpdateCheck:       true,
		},
		ContextFiles: applicationContextFilesView{
			Enabled:    true,
			ExtraFiles: []string{".mothx/context.md"},
		},
		Compaction: applicationCompactionView{
			Enabled:          true,
			ReserveTokens:    2048,
			KeepRecentTokens: 1024,
			Tokenizer:        "tiktoken",
			TokenizerModel:   "cl100k_base",
			Template:         "summarize",
		},
		ToolExecution: applicationToolExecutionView{
			Mode:           "parallel",
			MaxConcurrency: 10,
		},
		WebSearch: applicationWebSearchView{
			Enabled:         true,
			Backend:         "deepseek",
			Provider:        "deepseek",
			BaseURL:         "https://api.deepseek.com",
			TokenConfigured: true,
		},
		ImageGeneration: applicationImageGenerationView{
			Enabled:         false,
			Provider:        "",
			APIType:         "",
			BaseURL:         "",
			Model:           "",
			TokenConfigured: false,
		},
		Retry: applicationRetryView{
			Enabled:     true,
			MaxRetries:  3,
			BaseDelayMs: 500,
		},
		StatusLine: applicationStatusLineView{
			Enabled:         false,
			Type:            "",
			Command:         "",
			Padding:         0,
			RefreshInterval: 0,
			TimeoutMs:       0,
			Fallback:        "",
		},
		Sandbox: applicationSandboxView{
			Enabled:      false,
			Level:        "none",
			BwrapPath:    "",
			AllowNetwork: false,
			AllowedRead:  []string{},
			AllowedWrite: []string{},
			DeniedPaths:  []string{},
			TmpSize:      "",
			ProtectGit:   false,
		},
		Approval: applicationApprovalView{
			BashWhitelist:      []string{"git status", "go test"},
			BashBlacklist:      []string{"rm -rf /"},
			ConfirmBeforeWrite: false,
		},
	}
}

func TestApplicationSettingsFormDefaultsToAgentMode(t *testing.T) {
	form := newApplicationSettingsForm()
	if form.DefaultMode != "agent" {
		t.Fatalf("DefaultMode = %q, want agent", form.DefaultMode)
	}
}

func TestFormFromViewDecodesAllSections(t *testing.T) {
	view := fullApplicationSettingsView()
	f := applicationSettingsFormFromView(view)

	if f.DefaultMode != "yolo" {
		t.Errorf("DefaultMode = %q", f.DefaultMode)
	}
	if !f.EnablePlanTool || !f.EnableArtifact || !f.EnableACPArtifact || !f.Authored || !f.UpdateCheck {
		t.Errorf("defaults booleans = %+v", f)
	}
	if !f.ContextEnabled || f.ExtraFiles != ".mothx/context.md" {
		t.Errorf("contextFiles = %+v", f)
	}
	if f.ReserveTokens != "2048" || f.KeepRecentTokens != "1024" || f.Tokenizer != "tiktoken" {
		t.Errorf("compaction = %+v", f)
	}
	if f.ToolMode != "parallel" || f.ToolConcurrency != "10" {
		t.Errorf("toolExecution = %+v", f)
	}
	if !f.WebSearchEnabled || f.WebSearchBackend != "deepseek" || !f.WebSearchTokenConfigured {
		t.Errorf("webSearch = %+v", f)
	}
	if f.WebSearchToken != "" {
		t.Errorf("webSearch token must be blank after decode, got %q", f.WebSearchToken)
	}
	if f.ImageToken != "" {
		t.Errorf("image token must be blank after decode, got %q", f.ImageToken)
	}
	if f.MaxRetries != "3" || f.BaseDelay != "500" {
		t.Errorf("retry = %+v", f)
	}
	if f.BashWhitelist != "git status\ngo test" {
		t.Errorf("bashWhitelist joined = %q", f.BashWhitelist)
	}
}

func TestPatchOmitsUnchangedSections(t *testing.T) {
	view := fullApplicationSettingsView()
	form := applicationSettingsFormFromView(view)
	patch := applicationSettingsPatch(view, &form)
	if len(patch) != 0 {
		t.Fatalf("unchanged patch = %#v", patch)
	}
}

func TestPatchIncludesEachModifiedSection(t *testing.T) {
	view := fullApplicationSettingsView()
	form := applicationSettingsFormFromView(view)

	form.EnablePlanTool = false
	form.ContextEnabled = false
	form.ReserveTokens = "4096"
	form.ToolMode = "sequential"
	form.WebSearchEnabled = false
	form.ImageEnabled = true
	form.MaxRetries = "5"
	form.SandboxLevel = "standard"
	form.ConfirmWrite = true

	patch := applicationSettingsPatch(view, &form)
	wantSections := []string{"defaults", "contextFiles", "compaction", "toolExecution", "webSearch", "imageGeneration", "retry", "sandbox", "approval"}
	for _, section := range wantSections {
		if _, ok := patch[section]; !ok {
			t.Fatalf("patch missing %q: %#v", section, patch)
		}
	}
	if len(patch) != len(wantSections) {
		t.Fatalf("patch sections = %d, want %d: %#v", len(patch), len(wantSections), patch)
	}
}

func TestPatchOmitsTokensUnlessSetOrCleared(t *testing.T) {
	view := fullApplicationSettingsView()
	view.WebSearch.TokenConfigured = true
	view.ImageGeneration.TokenConfigured = true

	// Unchanged form: no token fields.
	form := applicationSettingsFormFromView(view)
	patch := applicationSettingsPatch(view, &form)
	web, ok := patch["webSearch"].(map[string]any)
	if ok {
		if _, exists := web["token"]; exists {
			t.Fatalf("webSearch patch should omit token when unchanged: %#v", web)
		}
	}

	// Explicitly set token.
	form = applicationSettingsFormFromView(view)
	form.WebSearchToken = "sk-new"
	form.ImageToken = "img-new"
	patch = applicationSettingsPatch(view, &form)
	web = patch["webSearch"].(map[string]any)
	img := patch["imageGeneration"].(map[string]any)
	if web["token"] != "sk-new" {
		t.Fatalf("webSearch token = %#v", web["token"])
	}
	if img["token"] != "img-new" {
		t.Fatalf("image token = %#v", img["token"])
	}

	// Explicitly clear token.
	form = applicationSettingsFormFromView(view)
	form.ClearWebSearchToken = true
	form.ClearImageToken = true
	patch = applicationSettingsPatch(view, &form)
	web = patch["webSearch"].(map[string]any)
	img = patch["imageGeneration"].(map[string]any)
	if web["token"] != "" {
		t.Fatalf("webSearch token should be empty string when cleared, got %#v", web["token"])
	}
	if img["token"] != "" {
		t.Fatalf("image token should be empty string when cleared, got %#v", img["token"])
	}
}

func TestWebSearchBackendSwitchClearsEndpointAndToken(t *testing.T) {
	a := testApp()
	a.settingsForm = applicationSettingsForm{
		WebSearchBackend:    "deepseek",
		WebSearchBaseURL:    "https://api.deepseek.com",
		WebSearchToken:      "sk-old",
		ClearWebSearchToken: false,
	}

	a.onWebSearchBackendChanged("yuanbao")

	if a.settingsForm.WebSearchBackend != "yuanbao" {
		t.Errorf("backend = %q", a.settingsForm.WebSearchBackend)
	}
	if a.settingsForm.WebSearchBaseURL != "" {
		t.Errorf("baseUrl = %q", a.settingsForm.WebSearchBaseURL)
	}
	if a.settingsForm.WebSearchToken != "" {
		t.Errorf("token = %q", a.settingsForm.WebSearchToken)
	}
	if !a.settingsForm.ClearWebSearchToken {
		t.Error("clearWebSearchToken should be true")
	}
}

func TestWebSearchBackendSelectClickClearsEndpointAndToken(t *testing.T) {
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.settingsForm = applicationSettingsForm{
		WebSearchBackend:    "deepseek",
		WebSearchBaseURL:    "https://api.deepseek.com",
		WebSearchToken:      "sk-old",
		ClearWebSearchToken: false,
	}
	render := func() {
		p := a.applyTheme()
		a.settingsBackendSelect(p)
	}
	tt := ui.NewTester(render, 860, 760)
	if a.settingsForm.WebSearchBackend != "deepseek" || a.settingsForm.WebSearchBaseURL != "https://api.deepseek.com" || a.settingsForm.WebSearchToken != "sk-old" {
		t.Fatalf("render changed the draft: %#v", a.settingsForm)
	}
	if !tt.HasText("deepseek") {
		t.Fatalf("select did not show the current backend: %q", tt.Texts())
	}
	if err := tt.Click("deepseek"); err != nil {
		t.Fatalf("click current backend: %v", err)
	}
	if err := tt.Click("yuanbao"); err != nil {
		t.Fatalf("click yuanbao: %v", err)
	}
	if a.settingsForm.WebSearchBackend != "yuanbao" {
		t.Fatalf("backend = %q", a.settingsForm.WebSearchBackend)
	}
	if a.settingsForm.WebSearchBaseURL != "" {
		t.Fatalf("baseUrl = %q", a.settingsForm.WebSearchBaseURL)
	}
	if a.settingsForm.WebSearchToken != "" {
		t.Fatalf("token = %q", a.settingsForm.WebSearchToken)
	}
	if !a.settingsForm.ClearWebSearchToken {
		t.Fatal("clearWebSearchToken should be true")
	}
}

func TestApplicationLinesFiltersBlankLines(t *testing.T) {
	got := applicationLines("  a  \n\nb\n\n  \nc \r\n")
	// Entry text is preserved exactly; only blank lines and the line
	// terminator are dropped.
	want := []string{"  a  ", "b", "c "}
	if len(got) != len(want) {
		t.Fatalf("lines = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestApplicationIntRespectsMin(t *testing.T) {
	if got := applicationInt("5", 0); got != 5 {
		t.Errorf("int(5,0) = %d", got)
	}
	if got := applicationInt("-3", 0); got != 0 {
		t.Errorf("int(-3,0) = %d", got)
	}
	if got := applicationInt("abc", 1); got != 1 {
		t.Errorf("int(abc,1) = %d", got)
	}
	if got := applicationInt("", 1); got != 1 {
		t.Errorf("int(empty,1) = %d", got)
	}
}

func TestSettingsModePreservesSecurity(t *testing.T) {
	view := fullApplicationSettingsView()
	view.Sandbox.Enabled = true
	view.Sandbox.Level = "strict"
	review := true
	view.Approval.AIAutoReview = &review
	form := applicationSettingsFormFromView(view)
	form.DefaultMode = "os"
	patch := applicationSettingsPatch(view, &form)
	if patch["sandbox"] != nil || patch["approval"] != nil || !form.AIAutoReview {
		t.Fatalf("mode changed security preferences: %#v", patch)
	}
	form.SandboxLevel = "auto"
	security := applicationSettingsPatch(view, &form)["sandbox"].(map[string]any)
	if security["enabled"] != false || security["level"] != "none" || security["allowNetwork"] != nil {
		t.Fatalf("follow mode patch: %#v", security)
	}
}

func TestPatchValidationDomains(t *testing.T) {
	view := fullApplicationSettingsView()
	form := applicationSettingsFormFromView(view)

	// Server will validate these; the client should send matching values.
	form.DefaultMode = "agent"
	form.ToolMode = "sequential"
	form.SandboxLevel = "standard"
	form.ToolConcurrency = "1"
	form.ReserveTokens = "0"

	patch := applicationSettingsPatch(view, &form)
	defaults := patch["defaults"].(map[string]any)
	if defaults["defaultMode"] != "agent" {
		t.Errorf("defaultMode = %v", defaults["defaultMode"])
	}
	te := patch["toolExecution"].(map[string]any)
	if te["mode"] != "sequential" || te["maxConcurrency"] != 1 {
		t.Errorf("toolExecution = %#v", te)
	}
	sb := patch["sandbox"].(map[string]any)
	if sb["level"] != "standard" || sb["enabled"] != true {
		t.Errorf("sandbox level = %v", sb["level"])
	}
}

func TestLegacyStrictSandboxStaysReadOnlyOnUnrelatedSave(t *testing.T) {
	view := fullApplicationSettingsView()
	view.Sandbox.Enabled = true
	view.Sandbox.Level = "strict"
	form := applicationSettingsFormFromView(view)
	if form.SandboxLevel != "strict" {
		t.Fatalf("legacy strict selection = %q", form.SandboxLevel)
	}

	form.AllowedWrite = "/srv"
	form.EnablePlanTool = false
	patch := applicationSettingsPatch(view, &form)
	sandbox := patch["sandbox"].(map[string]any)
	if _, ok := sandbox["level"]; ok {
		t.Fatalf("unrelated save rewrote legacy strict level: %#v", sandbox)
	}
	if _, ok := sandbox["enabled"]; ok {
		t.Fatalf("unrelated save rewrote legacy strict enabled flag: %#v", sandbox)
	}
}

func TestPatchOmitsTUIOnlySettings(t *testing.T) {
	view := fullApplicationSettingsView()
	view.StatusLine.Enabled = true
	view.StatusLine.Type = "command"
	view.StatusLine.Command = "ccstatusline"
	view.StatusLine.Fallback = "builtin"
	view.Sandbox.BwrapPath = "/opt/bwrap"
	view.Sandbox.TmpSize = "200m"
	view.Sandbox.AllowedRead = []string{"/etc"}
	form := applicationSettingsFormFromView(view)
	form.AllowedWrite = "/srv"
	form.ProtectGit = true

	patch := applicationSettingsPatch(view, &form)
	if _, ok := patch["statusLine"]; ok {
		t.Fatalf("TUI-only status line must not be written: %#v", patch)
	}
	sandbox, ok := patch["sandbox"].(map[string]any)
	if !ok {
		t.Fatalf("sandbox change missing: %#v", patch)
	}
	for _, hidden := range []string{"bwrapPath", "tmpSize", "allowedRead"} {
		if _, present := sandbox[hidden]; present {
			t.Fatalf("hidden sandbox field %q was rewritten: %#v", hidden, sandbox)
		}
	}
	if sandbox["allowedWrite"] == nil || sandbox["protectGit"] != true {
		t.Fatalf("visible sandbox fields missing: %#v", sandbox)
	}
}

func TestAIAutoReviewPreservesLegacyServerAndWritesExplicitFalse(t *testing.T) {
	view := fullApplicationSettingsView()
	form := applicationSettingsFormFromView(view)
	if form.HasAIReview {
		t.Fatal("legacy server response should not synthesize an AI review preference")
	}

	form.ConfirmWrite = true
	form.AIAutoReview = true
	patch := applicationSettingsPatch(view, &form)
	approval := patch["approval"].(map[string]any)
	if _, ok := approval["aiAutoReview"]; ok {
		t.Fatalf("legacy server response must not be overwritten: %#v", approval)
	}

	disabled := false
	view.Approval.AIAutoReview = &disabled
	form = applicationSettingsFormFromView(view)
	form.ConfirmWrite = true
	patch = applicationSettingsPatch(view, &form)
	approval = patch["approval"].(map[string]any)
	if approval["aiAutoReview"] != false {
		t.Fatalf("explicit false was not written back: %#v", approval)
	}
}

func TestPatchWebSearchBackendSwitchSubmitsClearToken(t *testing.T) {
	view := fullApplicationSettingsView()
	view.WebSearch.TokenConfigured = true
	form := applicationSettingsFormFromView(view)
	form.WebSearchBackend = "yuanbao"
	form.WebSearchBaseURL = ""
	form.WebSearchToken = ""
	form.ClearWebSearchToken = true

	patch := applicationSettingsPatch(view, &form)
	web := patch["webSearch"].(map[string]any)
	if web["token"] != "" {
		t.Fatalf("backend switch should clear token, got %#v", web["token"])
	}
}

func TestDecodeIgnoresTokenValues(t *testing.T) {
	raw := json.RawMessage(`{
		"defaults": {"defaultMode": "agent", "enablePlanTool": true, "enableArtifact": false, "enableACPArtifact": true, "authored": false, "updateCheck": true},
		"webSearch": {"enabled": true, "backend": "deepseek", "token": "web-SECRET", "tokenConfigured": true},
		"imageGeneration": {"enabled": true, "provider": "openai", "token": "sk-SUPERSECRET", "tokenConfigured": true}
	}`)
	var view applicationSettingsView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Defaults.DefaultMode != "agent" {
		t.Errorf("defaultMode = %q", view.Defaults.DefaultMode)
	}
	if !view.WebSearch.TokenConfigured {
		t.Error("expected webSearch tokenConfigured true")
	}
	if !view.ImageGeneration.TokenConfigured {
		t.Error("expected imageGeneration tokenConfigured true")
	}
}

func TestPatchEmptyWhenNoChanges(t *testing.T) {
	view := fullApplicationSettingsView()
	form := applicationSettingsFormFromView(view)
	patch := applicationSettingsPatch(view, &form)
	if len(patch) != 0 {
		t.Fatalf("expected empty patch, got %#v", patch)
	}
}

func TestFormRoundTripResetsTokenFields(t *testing.T) {
	view := fullApplicationSettingsView()
	view.WebSearch.TokenConfigured = true
	view.ImageGeneration.TokenConfigured = true

	form := applicationSettingsFormFromView(view)
	// Simulate user typing a token then cancelling.
	form.WebSearchToken = "typed"
	form.ImageToken = "typed"
	// After a fresh fromView (like after save response), tokens are blanked.
	form2 := applicationSettingsFormFromView(view)
	if form2.WebSearchToken != "" || form2.ImageToken != "" {
		t.Errorf("fresh form retained tokens: web=%q img=%q", form2.WebSearchToken, form2.ImageToken)
	}
	if !form2.WebSearchTokenConfigured || !form2.ImageTokenConfigured {
		t.Error("tokenConfigured flags should persist")
	}
}

// An approval prefix keeps its trailing space: "go " and "go " without it are
// different rules for the Runtime's HasPrefix match. The form must not report
// an untouched list as dirty, or every unrelated save would widen the rules.
func TestApprovalEntriesKeepTrailingSpaces(t *testing.T) {
	view := fullApplicationSettingsView()
	view.Approval.BashWhitelist = []string{"go ", "npm "}
	view.Approval.BashBlacklist = []string{"git push", "rm "}
	view.Sandbox.AllowedWrite = []string{"/srv/data "}
	form := applicationSettingsFormFromView(view)
	if form.BashWhitelist != "go \nnpm " {
		t.Fatalf("whitelist textarea = %q", form.BashWhitelist)
	}
	if approvalDirty(view.Approval, &form) {
		t.Fatal("an untouched approval list must not be dirty")
	}
	if sandboxDirty(view.Sandbox, &form) {
		t.Fatal("an untouched path list must not be dirty")
	}

	// An unrelated change must not rewrite the approval list.
	form.EnablePlanTool = !form.EnablePlanTool
	patch := applicationSettingsPatch(view, &form)
	if _, ok := patch["approval"]; ok {
		t.Fatalf("unrelated save rewrote the approval list: %#v", patch["approval"])
	}

	// An explicit edit sends every entry unchanged, spaces included.
	form.BashWhitelist = "go \nnpm \ngit status"
	patch = applicationSettingsPatch(view, &form)
	approval, ok := patch["approval"].(map[string]any)
	if !ok {
		t.Fatalf("edited approval list missing from patch: %#v", patch)
	}
	if _, present := approval["aiAutoReview"]; present {
		t.Fatal("older ACP servers must not receive unknown approval fields")
	}
	whitelist, _ := approval["bashWhitelist"].([]string)
	if !applicationStringListsEqual([]string{"go ", "npm ", "git status"}, whitelist) {
		t.Fatalf("whitelist patch = %#v, want trailing spaces preserved", whitelist)
	}
	blacklist, _ := approval["bashBlacklist"].([]string)
	if !applicationStringListsEqual([]string{"git push", "rm "}, blacklist) {
		t.Fatalf("blacklist patch = %#v, want trailing spaces preserved", blacklist)
	}
}

func TestApplicationSettingsAIReview(t *testing.T) {
	view := fullApplicationSettingsView()
	view.Defaults.DefaultMode = "os"
	disabled := false
	view.Approval.AIAutoReview = &disabled
	form := applicationSettingsFormFromView(view)
	if form.DefaultMode != "os" {
		t.Fatalf("test must exercise a non-agent default mode, got %q", form.DefaultMode)
	}
	if !form.HasAIReview || form.AIAutoReview || approvalDirty(view.Approval, &form) {
		t.Fatal("invalid initial review preference")
	}
	form.AIAutoReview = true
	patch := applicationSettingsPatch(view, &form)
	if approval, _ := patch["approval"].(map[string]any); approval["aiAutoReview"] != true {
		t.Fatal("AI review toggle missing from patch")
	}
}

func TestApplicationSettingsShowsAIReviewOutsideAgentMode(t *testing.T) {
	app := testApp()
	app.dark = true
	app.setFeatures(map[string]bool{"manageApplicationSettings": true})
	app.settingsOpen = true
	app.settingsCategory = "agent"
	app.settingsTab = "application"
	view := fullApplicationSettingsView()
	view.Defaults.DefaultMode = "os"
	enabled := true
	view.Approval.AIAutoReview = &enabled
	app.settingsView = view
	app.settingsForm = applicationSettingsFormFromView(view)
	tester := ui.NewTester(app.view, 1180, 760)
	if !tester.HasText("Agent AI 自动审批") {
		t.Fatalf("AI review switch missing outside Agent mode: %q", tester.Texts())
	}
}

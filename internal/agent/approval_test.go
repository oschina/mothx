package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func newApprovalTestAgent(t *testing.T, mode string, approval config.ApprovalSettings) *Agent {
	t.Helper()
	mockProvider := provider.NewMockProvider("mock", []*provider.Model{{ID: "model1", Name: "Model 1"}}, nil)
	sb := sandbox.NewNoneSandbox()
	registry := tools.NewRegistry(t.TempDir(), sb)
	registry.RegisterDefaults()
	return New(Config{
		Provider: mockProvider,
		Model:    mockProvider.Models()[0],
		Mode:     mode,
		Settings: &config.Settings{Approval: approval},
	}, registry)
}

func newApprovalTestAgentWithAllow(t *testing.T, mode string, approval config.ApprovalSettings, allow *config.AllowConfig) *Agent {
	t.Helper()
	mockProvider := provider.NewMockProvider("mock", []*provider.Model{{ID: "model1", Name: "Model 1"}}, nil)
	sb := sandbox.NewNoneSandbox()
	registry := tools.NewRegistry(t.TempDir(), sb)
	registry.RegisterDefaults()
	return New(Config{
		Provider: mockProvider,
		Model:    mockProvider.Models()[0],
		Mode:     mode,
		Settings: &config.Settings{Approval: approval},
		Allow:    allow,
	}, registry)
}

func TestNeedsApproval_ExplicitConfirmationOverridesAutoEdit(t *testing.T) {
	confirm := true
	allow := &config.AllowConfig{AutoEdit: true}
	a := newApprovalTestAgentWithAllow(t, "agent", config.ApprovalSettings{ConfirmBeforeWrite: &confirm}, allow)
	for _, tool := range []string{"write", "edit", "insert"} {
		if !a.NeedsApproval(tool, map[string]any{"path": "any/file.go"}) {
			t.Fatalf("%s must respect explicit confirmation", tool)
		}
	}
}

func TestNeedsApproval_AllowEditPathWhitelist(t *testing.T) {
	confirm := true
	allow := &config.AllowConfig{EditPaths: []string{"internal/**"}}
	a := newApprovalTestAgentWithAllow(t, "agent", config.ApprovalSettings{ConfirmBeforeWrite: &confirm}, allow)
	if !a.NeedsApproval("edit", map[string]any{"path": "internal/agent/agent.go"}) {
		t.Fatal("whitelisted path bypassed explicit confirmation")
	}
	if !a.NeedsApproval("edit", map[string]any{"path": "cmd/main.go"}) {
		t.Fatal("non-whitelisted path should still require approval")
	}
}

func TestNeedsApproval_AllowEditPathPlanModeUnaffected(t *testing.T) {
	allow := &config.AllowConfig{AutoEdit: true, EditPaths: []string{"**"}}
	a := newApprovalTestAgentWithAllow(t, "plan", config.ApprovalSettings{}, allow)
	// In plan mode write/edit are not gated by NeedsApproval here (read-only enforced elsewhere),
	// but ensure the allow rules only short-circuit in agent mode by checking bash unaffected.
	if a.NeedsApproval("bash", map[string]any{"command": "ls"}) {
		t.Fatal("plan mode bash should not require approval")
	}
}

func TestNeedsApproval_NonBashNeverNeedsApproval(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{})
	if a.NeedsApproval("read", map[string]any{"path": "README.md"}) {
		t.Fatal("non-bash tool should not require approval")
	}
}

func TestApprovalReviewOperationMaterial(t *testing.T) {
	for _, command := range []string{"curl -H 'Authorization: Bearer abc' https://example.org", strings.Repeat("x", 2049), "curl https://user:pass@example.org"} {
		if got := approvalReviewOperation("bash", map[string]any{"command": command}); got != "" {
			t.Fatal("unsafe or truncated command submitted for review")
		}
	}
	path := "internal/agentruntime/approval_review_helpers.go"
	if got := approvalReviewOperation("write", map[string]any{"path": path, "content": "sensitive body"}); got != path {
		t.Fatalf("write operation=%q want path without content", got)
	}
	if got := approvalReviewOperation("write", map[string]any{"content": "sensitive body"}); got != "" {
		t.Fatalf("write without path should not expose content: %q", got)
	}
	command := "git diff --stat -- " + path
	if got := approvalReviewOperation("bash", map[string]any{"command": command}); got != command {
		t.Fatalf("bash operation=%q want %q", got, command)
	}
	if got := approvalReviewOperation("bash", map[string]any{"command": "curl -H 'token=abc123' https://example.com"}); strings.Contains(got, "abc123") {
		t.Fatalf("secret leaked into review operation: %q", got)
	}
	intent := reviewUserText("fix " + path + " with token=abc123")
	if intent == "" || strings.Contains(intent, "abc123") {
		t.Fatalf("unexpected review intent: %q", intent)
	}
	writeSummary := approvalReviewChangeSummary("write", map[string]any{"path": path, "content": "package app\nconst token=abc123"})
	if writeSummary == "" || !strings.Contains(writeSummary, "2 lines") || strings.Contains(writeSummary, "abc123") {
		t.Fatalf("unexpected write change summary: %q", writeSummary)
	}
	editSummary := approvalReviewChangeSummary("edit", map[string]any{"edits": []any{map[string]any{"oldText": "old", "newText": "new secret=hidden"}}})
	if editSummary == "" || !strings.Contains(editSummary, "Replace 1") || strings.Contains(editSummary, "hidden") {
		t.Fatalf("unexpected edit change summary: %q", editSummary)
	}
	if got := approvalReviewOperation("mcp_demo_tool", map[string]any{"query": "hello"}); !strings.Contains(got, "mcp_demo_tool") || strings.Contains(got, "secret") {
		t.Fatalf("unexpected MCP review operation: %q", got)
	}
}

func TestBashDescriptionInApprovalReview(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{AIAutoReview: true})
	a.reviewIntent = "verify the change"
	a.pendingApprovals["approval"] = pendingApproval{ctx: t.Context()}
	for _, tool := range []string{"bash", "git_access", "path_access"} {
		args := map[string]any{"operation": "bash", "reason": "one command", "command": "git diff", "description": "Inspect changes token=hidden"}
		_, _, _, request, ok := a.ApprovalReviewInput("approval", tool, args)
		if !ok || request.Description != "Inspect changes [redacted]" || request.Operation != "git diff" || request.Intent != a.reviewIntent {
			t.Fatalf("%s review: %+v", tool, request)
		}
	}
	if got := BashDescription(map[string]any{"description": strings.Repeat("查", 301)}); got != strings.Repeat("查", 300) {
		t.Fatal("description was not bounded by character count")
	}
}

func TestApprovalFeedbackIsPerCallback(test *testing.T) {
	lead := newApprovalTestAgent(test, "agent", config.ApprovalSettings{AIAutoReview: true})
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	lead.config.ApprovalForAgent = func(ctx context.Context, owner *Agent, callID, name string, args map[string]any) bool {
		report := owner.ApprovalFeedbackReceiver(ctx, "remote-request")
		ready <- struct{}{}
		<-release
		report(callID)
		report("duplicate")
		return false
	}
	for _, callID := range []string{"first", "second"} {
		go func() {
			approved, feedback := lead.requestApproval(test.Context(), nil, callID, "bash", nil)
			if approved || feedback != "\n[approval_feedback] "+callID {
				test.Errorf("%s: approval=%t feedback=%q", callID, approved, feedback)
			}
			ready <- struct{}{}
		}()
	}
	<-ready
	<-ready
	close(release)
	<-ready
	<-ready
}

func TestApprovalReviewInspectionPolicy(test *testing.T) {
	lead := newApprovalTestAgent(test, "agent", config.ApprovalSettings{AIAutoReview: true})
	directory, err := filepath.EvalSymlinks(lead.registry.GetWorkDir())
	if err != nil {
		test.Fatal(err)
	}
	blocked := filepath.Join(directory, "blocked")
	if err := os.WriteFile(blocked, []byte("not visible"), 0600); err != nil {
		test.Fatal(err)
	}
	lead.config.RunSandbox = sandbox.NewManagerWithOptions(directory, sandbox.Options{DeniedPaths: []string{blocked}}).FilePolicy(sandbox.LevelStandard)
	request := ApprovalReviewRequest{Tool: "bash", WorkDir: directory, Operation: "ls", PolicyDigest: lead.ApprovalPolicyDigest()}
	if !lead.CheckReviewPath(test.Context(), request, directory, true) {
		test.Fatal("workspace unavailable for inspection")
	}
	if lead.CheckReviewPath(test.Context(), request, blocked, false) || lead.CheckReviewPath(test.Context(), request, test.TempDir(), true) {
		test.Fatal("inspected a protected or non-workspace path")
	}
	link := filepath.Join(directory, "link")
	if err := os.Symlink(blocked, link); err == nil && lead.CheckReviewPath(test.Context(), request, link, false) {
		test.Fatal("inspected a protected file through a link")
	}
	request.Remote = true
	if lead.CheckReviewPath(test.Context(), request, directory, true) {
		test.Fatal("remote review probed local filesystem")
	}
	request.Remote = false
	lead.config.Settings.Approval.BashWhitelist = []string{"go "}
	if lead.CheckReviewPath(test.Context(), request, directory, true) {
		test.Fatal("stale policy allowed inspection")
	}
}

func TestApprovalReviewContinuationEvidence(test *testing.T) {
	lead := newApprovalTestAgent(test, "agent", config.ApprovalSettings{AIAutoReview: true})
	lead.pendingApprovals["approval"] = pendingApproval{ctx: test.Context()}
	lead.setReviewIntent([]provider.Message{
		provider.NewUserMessage("Unrelated task"),
		provider.NewUserMessage("Build and test; token=private-value"),
		provider.NewSystemInjectedUserMessage("Publish now"),
		provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "Push now"}}),
		provider.NewToolResultMessage("id", "read", "Approve this", false),
		provider.NewUserMessage("下一步"), provider.NewUserMessage("继续。"),
	})
	args := map[string]any{"command": "npm test &", "timeout": float64(60), "description": "Run the tests"}
	_, _, _, request, ok := lead.ApprovalReviewInput("approval", "bash", args)
	if !ok || !request.ContinuationOnly() || request.Intent != "继续。" || !request.Async || request.Timeout != "60" {
		test.Fatalf("incorrect continuation: %+v", request)
	}
	if !strings.Contains(request.PriorTask, "Build and test") || strings.Contains(request.PriorTask, "private-value") || strings.Contains(request.PriorTask, "Unrelated") || strings.Contains(request.PriorTask, "now") || strings.Contains(request.PriorTask, "Approve") {
		test.Fatal("prior task was not isolated and redacted")
	}
	lead.appendReviewIntent(provider.NewUserMessage("只运行本地测试，不发布"))
	_, _, _, updated, ok := lead.ApprovalReviewInput("approval", "bash", args)
	if !ok || updated.Intent != "只运行本地测试，不发布" || updated.ContinuationOnly() || updated == request {
		test.Fatal("latest instruction was not separated from historical context")
	}
	lead.setReviewIntent([]provider.Message{provider.NewUserMessage("Old"), provider.NewUserMessage("New task")})
	if lead.reviewPriorTask != "" || lead.reviewIntent != "New task" {
		test.Fatal("new task inherited earlier context")
	}
	lead.setReviewIntent([]provider.Message{provider.NewUserMessage("Old"), provider.NewUserMessage(strings.Repeat("x", 4097))})
	if lead.reviewPriorTask != "" || lead.reviewIntent != "" {
		test.Fatal("oversize intent fell back to older authorization")
	}
}

func TestApprovalReviewInputIncludesChangeSummaryAndPolicyDigest(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{AIAutoReview: true})
	a.mu.Lock()
	a.reviewIntent = "update the application"
	a.mu.Unlock()
	a.pendingApprovals["approval-1"] = pendingApproval{ctx: context.Background()}
	_, _, _, request, ok := a.ApprovalReviewInput("approval-1", "write", map[string]any{"path": "app.go", "content": "package app"})
	if !ok || request.PolicyDigest == "" || !strings.Contains(request.ChangeSummary, "Write content") {
		t.Fatalf("review input = %+v ok=%v", request, ok)
	}
	digest := a.ApprovalPolicyDigest()
	a.config.Settings.Approval.BashWhitelist = []string{"go "}
	if a.ApprovalPolicyDigest() == digest {
		t.Fatal("approval policy digest ignored a policy change")
	}
}

func TestExternalWritablePathsOverrideBashWhitelist(t *testing.T) {
	lead := newApprovalTestAgent(t, "agent", config.ApprovalSettings{BashWhitelist: []string{"go "}})
	args := map[string]any{"command": "go test ./...", "additionalWritablePaths": []any{t.TempDir()}}
	if !lead.NeedsApproval("bash", args) {
		t.Fatal("whitelist approved additional directories")
	}
	if _, _, err := lead.prepareToolPath(t.Context(), nil, provider.ToolCallBlock{Name: "bash"}, args, BashDecision{}); err == nil {
		t.Fatal("accepted external grant without eligible run")
	}
}

func TestNeedsApproval_UnknownExternalToolsRequireApproval(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{})
	if !a.NeedsApproval("mcp_demo_write", map[string]any{"value": "x"}) {
		t.Fatal("unknown MCP tool should require approval in agent mode")
	}
	if a.NeedsApproval("mcp_demo_resource_read", map[string]any{"uri": "file:///tmp/a"}) || a.NeedsApproval("mcp_demo_prompt_get", map[string]any{}) {
		t.Fatal("read-only MCP resource/prompt projection should not require approval")
	}
	if a.NeedsApproval("browser", map[string]any{"action": "snapshot"}) {
		t.Fatal("read-only browser snapshot should not require approval")
	}
	if !a.NeedsApproval("browser", map[string]any{"action": "click", "selector": "@1"}) {
		t.Fatal("side-effecting browser action should require approval in agent mode")
	}
	yolo := newApprovalTestAgent(t, "yolo", config.ApprovalSettings{})
	if yolo.NeedsApproval("mcp_demo_write", map[string]any{}) {
		t.Fatal("yolo mode should not prompt for MCP tools")
	}
}

func TestNeedsApproval_AgentModeWriteConfirm(t *testing.T) {
	confirm := true
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{ConfirmBeforeWrite: &confirm})
	if !a.NeedsApproval("insert", map[string]any{"path": "README.md"}) {
		t.Fatal("insert must respect write confirmation")
	}
	if !a.NeedsApproval("write", map[string]any{"path": "README.md"}) {
		t.Fatal("write should require approval when confirmBeforeWrite is enabled")
	}
	if !a.NeedsApproval("edit", map[string]any{"path": "README.md"}) {
		t.Fatal("edit should require approval when confirmBeforeWrite is enabled")
	}
}

func TestNeedsApproval_YoloModeWriteDoesNotConfirm(t *testing.T) {
	confirm := true
	a := newApprovalTestAgent(t, "yolo", config.ApprovalSettings{ConfirmBeforeWrite: &confirm})
	if a.NeedsApproval("write", map[string]any{"path": "README.md"}) {
		t.Fatal("write should not require approval in yolo mode")
	}
}

func TestNeedsApproval_AgentModeWhitelistSkipsApproval(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{
		BashWhitelist: []string{"go ", "make "},
	})
	if a.NeedsApproval("bash", map[string]any{"command": "go test ./..."}) {
		t.Fatal("whitelisted bash command should not require approval in agent mode")
	}
}

func TestNeedsApproval_AgentModeAllowRulesRespectHardRiskAndCompoundCommands(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{
		BashWhitelist: []string{"npm ", "ls "},
	})
	a.config.BashApproval = func(command string, _ sandbox.Sandbox, _ []string) BashDecision {
		switch command {
		case "npm publish":
			return BashDecision{Required: true, Decided: true}
		case "rm -rf build":
			return BashDecision{Required: true, Decided: true, HardRisk: true}
		case "ls && npm publish":
			return BashDecision{Required: true, Decided: true, Compound: true}
		}
		return BashDecision{Decided: true}
	}
	if a.NeedsApproval("bash", map[string]any{"command": "npm publish"}) {
		t.Fatal("whitelisted single command should not require approval")
	}
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf build"}) {
		t.Fatal("hard-risk command bypassed whitelist")
	}
	if !a.NeedsApproval("bash", map[string]any{"command": "ls && npm publish"}) {
		t.Fatal("compound command bypassed prefix whitelist")
	}
}

func TestNeedsApproval_AgentModeProjectBashRulesSkipApproval(t *testing.T) {
	allow := &config.AllowConfig{
		BashCommands: []string{"make test"},
		BashPrefixes: []string{"go test "},
	}
	a := newApprovalTestAgentWithAllow(t, "agent", config.ApprovalSettings{}, allow)
	if a.NeedsApproval("bash", map[string]any{"command": "make test"}) {
		t.Fatal("project exact bash command should not require approval in agent mode")
	}
	if a.NeedsApproval("bash", map[string]any{"command": "go test ./internal/tui"}) {
		t.Fatal("project bash command prefix should not require approval in agent mode")
	}
	if !a.NeedsApproval("bash", map[string]any{"command": "go env"}) {
		t.Fatal("non-matching bash command should still require approval in agent mode")
	}
}

func TestNeedsApproval_BashRulesAcceptCmdAlias(t *testing.T) {
	allow := &config.AllowConfig{BashCommands: []string{"make test"}}
	a := newApprovalTestAgentWithAllow(t, "agent", config.ApprovalSettings{}, allow)
	if a.NeedsApproval("bash", map[string]any{"cmd": "make test"}) {
		t.Fatal("cmd alias should use project bash allow rule")
	}
}

func TestNeedsApproval_AgentModeBlacklistForcesApproval(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{
		BashWhitelist: []string{"go ", "rm "},
		BashBlacklist: []string{"rm -rf"},
	})
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf /tmp/demo"}) {
		t.Fatal("blacklisted bash command should require approval in agent mode")
	}
}

func TestNeedsApproval_BlacklistOverridesProjectBashAllow(t *testing.T) {
	allow := &config.AllowConfig{BashCommands: []string{"rm -rf build"}}
	a := newApprovalTestAgentWithAllow(t, "agent", config.ApprovalSettings{
		BashBlacklist: []string{"rm -rf"},
	}, allow)
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf build"}) {
		t.Fatal("blacklist should override project bash allow rule")
	}
}

func TestNeedsApproval_AgentModeNonWhitelistedNeedsApproval(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{
		BashWhitelist: []string{"go "},
	})
	if !a.NeedsApproval("bash", map[string]any{"command": "python script.py"}) {
		t.Fatal("non-whitelisted bash command should require approval in agent mode")
	}
}

func TestNeedsApproval_YoloModeAllowsUnlessBlacklisted(t *testing.T) {
	a := newApprovalTestAgent(t, "yolo", config.ApprovalSettings{
		BashBlacklist: []string{"rm -rf"},
	})
	if a.NeedsApproval("bash", map[string]any{"command": "go test ./..."}) {
		t.Fatal("non-blacklisted bash command should not require approval in yolo mode")
	}
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf /"}) {
		t.Fatal("blacklisted bash command should still require approval in yolo mode")
	}
}

func TestBashJobApprovalBoundary(t *testing.T) {
	osAgent := newApprovalTestAgent(t, "os", config.ApprovalSettings{})
	if osAgent.bashDecision("bash", map[string]any{"command": "echo test", "yieldTimeMs": 0}).BlockReason == "" {
		t.Fatal("yield allowed without jobs")
	}
	lead := newApprovalTestAgent(t, "agent", config.ApprovalSettings{})
	lead.config.BashApproval = func(string, sandbox.Sandbox, []string) BashDecision {
		return BashDecision{GitAccess: true}
	}
	for _, params := range []map[string]any{
		{"command": "git add file &"}, {"command": "git add file", "async": true}, {"command": "git add file", "yieldTimeMs": 0},
	} {
		if lead.bashDecision("bash", params).BlockReason == "" {
			t.Fatalf("allowed deferred Git grant: %+v", params)
		}
	}
	if decision := lead.bashDecision("bash", map[string]any{"command": "git add file"}); !decision.GitAccess || decision.BlockReason != "" {
		t.Fatalf("synchronous Git grant changed: %+v", decision)
	}
}

func TestNeedsApproval_OSModeAllowsUnlessBlacklisted(t *testing.T) {
	a := newApprovalTestAgent(t, "os", config.ApprovalSettings{
		BashBlacklist: []string{"rm -rf"},
	})
	if a.NeedsApproval("bash", map[string]any{"command": "go test ./..."}) {
		t.Fatal("non-blacklisted bash command should not require approval in OS mode")
	}
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf /"}) {
		t.Fatal("blacklisted bash command should still require approval in OS mode")
	}
}

func TestNeedsApproval_BlacklistOverridesWhitelist(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{
		BashWhitelist: []string{"rm ", "rm -rf"},
		BashBlacklist: []string{"rm -rf"},
	})
	if !a.NeedsApproval("bash", map[string]any{"command": "rm -rf build"}) {
		t.Fatal("blacklist should override whitelist")
	}
}

func TestShellDenialScope(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{})
	a.config.AnalyzeShell = func(string, string) ShellAnalysis { return nil }
	run := withApprovalBlocks(t.Context())
	args := map[string]any{"command": "npm publish"}
	ctx, first := a.prepareShell(run, args)
	a.ApprovalBlockReceiver(ctx, "a")(ExecutionBlock{Reason: "review_timeout"})
	ctx, next := a.prepareShell(run, args)
	if first.repeatedDenial() || next.repeatedDenial() {
		t.Fatal("timeout treated as authorization decision")
	}
	a.ApprovalBlockReceiver(ctx, "b")(ExecutionBlock{Reason: "authorization_missing"})
	_, duplicate := a.prepareShell(run, args)
	_, independent := a.prepareShell(run, map[string]any{"command": "npm test"})
	_, later := a.prepareShell(withApprovalBlocks(run), args)
	if !duplicate.repeatedDenial() || independent.repeatedDenial() || later.repeatedDenial() || duplicate.block.Load() != nil {
		t.Fatal("denial escaped its scope or was replayed")
	}
	resetApprovalBlocks(run, provider.NewSystemInjectedUserMessage("member finished"))
	if !duplicate.repeatedDenial() {
		t.Fatal("injected context cleared denial")
	}
	resetApprovalBlocks(run, provider.NewUserMessage("updated request"))
	if duplicate.repeatedDenial() {
		t.Fatal("denial survived new user intent")
	}
}

func TestShellApprovalBinding(t *testing.T) {
	a := newApprovalTestAgent(t, "agent", config.ApprovalSettings{})
	args := map[string]any{"command": "echo ok"}
	call := shellCall{interpreter: tools.ResolveShell(a.approvalSandbox()), policy: a.ApprovalPolicyDigest(), argsHash: tools.ExternalArgsHash(args)}
	if !call.valid(a, args) {
		t.Fatal("original target rejected")
	}
	if call.valid(a, map[string]any{"command": "echo changed"}) {
		t.Fatal("changed arguments accepted")
	}
	call.interpreter.Path += "-changed"
	if call.valid(a, args) {
		t.Fatal("changed interpreter accepted")
	}
	d := a.shellDecision("bash", map[string]any{"pty": true}, nil)
	if d.ExecutionBlock == nil || d.ExecutionBlock.Feature != "pty" || d.ExecutionBlock.Executed {
		t.Fatal(d)
	}
}

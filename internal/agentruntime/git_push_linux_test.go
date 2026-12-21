package agentruntime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

func TestApprovedGitPushInSandbox(test *testing.T) {
	for _, tool := range []string{"git", "ssh", "bwrap"} {
		if _, err := exec.LookPath(tool); err != nil {
			test.Skip(err)
		}
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("SHELL", "/bin/bash")
	test.Setenv("SSH_AUTH_SOCK", "/tmp/unused-agent")
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT", "VIBECODING_SANDBOX_PASS_ENV"} {
		test.Setenv(key, "")
	}
	if _, err := sandbox.NewManager(test.TempDir()).GetForLevel(sandbox.LevelStandard); err != nil {
		test.Skip(err)
	}
	for _, sample := range []struct {
		name, configJSON string
		maskPasswd       bool
	}{
		{"default", `{}`, false},
		{"saved-default", `{"sandbox":{"deniedPaths":["/etc/shadow","/etc/gshadow","/etc/passwd","/root"]}}`, false},
		{"custom-mask", `{"sandbox":{"deniedPaths":["/etc/shadow","/etc/gshadow","/etc/passwd","/root","private"]}}`, true},
	} {
		test.Run(sample.name, func(test *testing.T) {
			test.Setenv("MOTHX_DIR", test.TempDir())
			if err := os.WriteFile(config.GlobalSettingsPath(), []byte(sample.configJSON), 0600); err != nil {
				test.Fatal(err)
			}
			checkApprovedGitPush(test, sample.maskPasswd)
		})
	}
}

func checkApprovedGitPush(test *testing.T, maskPasswd bool) {
	test.Helper()
	if !maskPasswd {
		if info, err := os.Stat("/etc/passwd"); err != nil || info.Size() == 0 {
			test.Skip("host /etc/passwd is masked or unavailable")
		}
	}
	shared, _ := nativeTitleRuntime(test)
	settings, err := config.LoadSettingsFor(shared.WorkDir)
	if err != nil {
		test.Fatal(err)
	}
	shared.Registry.RegisterDefaults()
	git := func(args ...string) string {
		test.Helper()
		cmd := exec.CommandContext(test.Context(), "git", args...)
		cmd.Dir = shared.WorkDir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			test.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "--template=", "-b", "main")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "--allow-empty", "-m", "fixture")
	git("remote", "add", "origin", "git@example.invalid:offline.git")
	git("config", "ssh.variant", "ssh")
	git("config", "core.sshCommand", "sh ./offline-ssh")
	const transport = `set -eu
test -z "${SSH_AUTH_SOCK:-}"
test ! -w .
ssh -F /dev/null -T -G git@example.invalid >/dev/null
test -s /etc/passwd
remote=$(mktemp -d /tmp/offline-git.XXXXXXXX)
git init -q --bare --template= "$remote"
exec git receive-pack "$remote"
`
	if err := os.WriteFile(filepath.Join(shared.WorkDir, "offline-ssh"), []byte(transport), 0600); err != nil {
		test.Fatal(err)
	}
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}, responses: [][]provider.StreamEvent{
		{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "push", Name: "bash", Arguments: json.RawMessage(`{"command":"git push origin main","description":"Push main to origin"}`),
		}}, {Type: provider.StreamDone, StopReason: "toolUse"}},
		{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "review", Name: reviewToolName, Arguments: json.RawMessage(`{"risk":"high","authorization":"high","restriction":"requires_explicit","summary":"Requested push to origin"}`),
		}}, {Type: provider.StreamDone, StopReason: "toolUse"}},
		{{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "done"}, {Type: provider.StreamDone, StopReason: "stop"}},
	}}
	lead, err := shared.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings})
	if err != nil {
		test.Fatal(err)
	}
	if backend, err := lead.RunSandbox(); err != nil || backend == nil || backend.Level() != sandbox.LevelStandard {
		test.Fatalf("expected standard sandbox: %v", err)
	}
	var approvals int
	var output string
	for event := range lead.Run(test.Context(), "Push main to origin") {
		switch event.Type {
		case agent.EventToolApprovalRequest:
			approvals++
			approved, err := shared.ReviewUnattendedApproval(test.Context(), lead, "offline", event)
			lead.HandleApprovalResponse(event.ApprovalID, approved)
			if event.ApprovalTool != "git_access" || err != nil || !approved {
				test.Fatalf("approval=%s approved=%t err=%v", event.ApprovalTool, approved, err)
			}
		case agent.EventToolExecutionEnd:
			output = event.ToolResult
		}
	}
	tracking := git("branch", "-r", "--points-at", "HEAD")
	if approvals != 1 {
		test.Fatalf("approvals=%d result=%s", approvals, output)
	}
	if maskPasswd {
		if tracking != "" || !strings.Contains(output, `"retrySafe":false`) || !strings.Contains(output, "[exit_code]\n128") {
			test.Fatalf("expected a non-retryable UID failure: %s", output)
		}
		if strings.Contains(output, "No user exists for uid ") && (!strings.Contains(output, "[git_ssh_hint]") || !strings.Contains(output, "sandbox.deniedPaths")) {
			test.Fatalf("missing SSH guidance: %s", output)
		}
	} else if tracking != "origin/main" || !strings.Contains(output, "[exit_code]\n0") {
		test.Fatalf("expected an offline push: %s", output)
	}
}

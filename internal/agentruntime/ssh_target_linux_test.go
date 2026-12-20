package agentruntime

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

func TestSSHTargetNoFallback(t *testing.T) {
	t.Setenv("MOTHX_SSH_RESIDENT", "")
	const target, workspace = "build@lab.invalid", "/srv/remote"
	for _, test := range []struct {
		name, host, dir, local, resident string
		extraDeny                        bool
	}{
		{"missing target", "", workspace, "", "", false},
		{"missing workspace", target, "", "", "", false},
		{"invalid target", "-build@lab.invalid", workspace, "", "", false},
		{"noncanonical workspace", target, "/srv/../remote", "", "", false},
		{"local server", target, workspace, "/usr/bin/runner", "", false},
		{"local resident", target, workspace, "", "1", false},
		{"custom policy", target, workspace, "", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("MOTHX_SSH_TARGET", test.host)
			t.Setenv("MOTHX_SSH_WORKSPACE", test.dir)
			t.Setenv("MOTHX_EXEC_SERVER", test.local)
			t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", test.resident)
			settings := config.DefaultSettings()
			if test.extraDeny {
				settings.Sandbox.DeniedPaths = append(settings.Sandbox.DeniedPaths, t.TempDir())
			}
			backend, err := new(SessionRuntime).resolveRunSandbox(ModeAgent, t.TempDir(), settings, nil, nil, true)
			if err == nil || backend == nil || backend.IsAvailable() || backend.Level() != sandbox.LevelStandard {
				t.Fatalf("expected file-only standard policy and error, got %T, %v", backend, err)
			}
		})
	}
}

func TestSSHTargetApproval(t *testing.T) {
	t.Run("on-demand", func(test *testing.T) { testSSHTargetApproval(test, "") })
	t.Run("resident", func(test *testing.T) { testSSHTargetApproval(test, "1") })
}

func TestSSHResidentOfflineJobs(test *testing.T) {
	if _, err := os.Stat("/usr/bin/ssh"); err != nil {
		test.Skip(err)
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("MOTHX_EXEC_SERVER", "")
	test.Setenv("MOTHX_EXEC_SERVER_PTY", "")
	test.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "")
	test.Setenv("MOTHX_SSH_TARGET", "build@lab.invalid")
	test.Setenv("MOTHX_SSH_WORKSPACE", "/srv/remote")
	test.Setenv("MOTHX_SSH_RESIDENT", "1")
	current, _ := nativeTitleRuntime(test)
	current.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings()})
	if err != nil {
		test.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Read the cached job list")); err != nil {
		test.Fatal(err)
	}
	backend, err := lead.RunSandbox()
	if err != nil || sandbox.RemoteTarget(backend) == nil || current.execResidence == nil || lead.ApprovalPolicyDigest() == "" {
		test.Fatalf("missing SSH residence: %v", err)
	}
	current.execResidence.Close()
	if backend.IsAvailable() || lead.ApprovalPolicyDigest() != "" {
		test.Fatal("closed service still available for execution")
	}
	ctx := sandbox.ContextWithRunTasks(test.Context(), "run")
	for _, step := range []struct{ id, name, args, want string }{
		{"offline", "jobs", `{}`, "No background jobs."},
		{"blocked", "bash", `{"command":"pwd"}`, "exec-server unavailable"},
		{"changed", "jobs", `{}`, "requires a bound operation"},
	} {
		if step.id == "changed" {
			test.Setenv("MOTHX_SSH_TARGET", "other@lab.invalid")
		}
		var end agent.Event
		for event := range lead.ExecuteBackgroundToolCall(ctx, provider.ToolCallBlock{ID: step.id, Name: step.name, Arguments: json.RawMessage(step.args)}, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				lead.HandleApprovalResponse(event.ApprovalID, false)
				test.Error("unexpected approval")
			case agent.EventToolExecutionEnd:
				end = event
			}
		}
		if (end.ToolError == nil) != (step.id == "offline") || !strings.Contains(end.ToolResult, step.want) {
			test.Errorf("%s: %q %v", step.id, end.ToolResult, end.ToolError)
		}
	}
}

func testSSHTargetApproval(t *testing.T, resident string) {
	t.Setenv("MOTHX_SSH_RESIDENT", resident)
	if _, err := os.Stat("/usr/bin/ssh"); err != nil {
		t.Skip(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("MOTHX_EXEC_SERVER", "")
	t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "")
	t.Setenv("MOTHX_SSH_TARGET", "build@lab.invalid")
	t.Setenv("MOTHX_SSH_WORKSPACE", "/srv/remote")
	current, _ := nativeTitleRuntime(t)
	current.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	settings := config.DefaultSettings()
	settings.Approval.BashWhitelist = []string{"pwd "}
	lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings, ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) {
		t.Error("looked up a previous remote decision")
		return false, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	backend, err := lead.RunSandbox()
	if err != nil || sandbox.RemoteTarget(backend) == nil {
		t.Fatalf("missing SSH sandbox: %v", err)
	}
	snapshot, err := PolicyForSource(SourceCLI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Backend: backend, Registry: current.Registry, Settings: settings, WorkDir: current.WorkDir})
	if err != nil || snapshot.Sandbox.Capabilities.SSH.Workspace != "/srv/remote" || slices.Contains(snapshot.Tools.Effective, "write_stdin") {
		t.Fatalf("unexpected SSH policy: %+v %v", snapshot.Sandbox, err)
	}
	if services := snapshot.Sandbox.Capabilities.Services; services == nil || !slices.Equal(services.Diagnostics, []string{"docker", "podman"}) || services.Queries == nil || len(services.Queries) != 0 {
		t.Fatalf("unexpected SSH service capabilities: %+v", services)
	}
	if snapshot.Sandbox.Capabilities.SSH.Resident != (resident == "1") || (snapshot.Sandbox.Capabilities.Hosting == "exec-server-resident") != (resident == "1") {
		t.Fatal("missing SSH hosting mode")
	}
	for _, tool := range current.Registry.RunTools(ModeAgent, backend) {
		if tool.Name == "bash" && (!strings.Contains(tool.Description, "build@lab.invalid") || strings.Contains(string(tool.Parameters), "workDir")) {
			t.Fatal("incorrect remote tool definition")
		}
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Check the working directory on build@lab.invalid")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = sandbox.ContextWithRunTasks(ctx, "run")
	for _, step := range []struct {
		id, args string
		want     int
	}{
		{"deny", `{"command":"pwd"}`, 1},
		{"inject", `{"command":"pwd","sshTarget":"other"}`, 0},
		{"cwd", `{"command":"pwd","workDir":"/other"}`, 0},
		{"stdin", `{"command":"pwd","stdin":true}`, 0},
		{"change", `{"command":"pwd"}`, 1},
	} {
		count, finished := 0, false
		for event := range lead.ExecuteBackgroundToolCall(ctx, provider.ToolCallBlock{ID: step.id, Name: "bash", Arguments: json.RawMessage(step.args)}, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				count++
				_, _, _, review, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
				if !eligible || review.WorkDir != "/srv/remote" || !strings.Contains(review.Sandbox, "build@lab.invalid") || event.ApprovalArgs["sshTarget"] != "build@lab.invalid" {
					t.Fatalf("incomplete SSH review: %+v", review)
				}
				if strings.Contains(review.Sandbox, "session resident") != (resident == "1") {
					t.Fatalf("incorrect resident label: %q", review.Sandbox)
				}
				if step.id == "change" {
					if resident != "" {
						t.Setenv("MOTHX_SSH_RESIDENT", "")
					} else {
						t.Setenv("MOTHX_SSH_TARGET", "other@lab.invalid")
					}
				}
				lead.HandleApprovalResponse(event.ApprovalID, step.id == "change")
			case agent.EventToolExecutionEnd:
				finished = true
				if event.ToolError == nil || step.id == "change" && !strings.Contains(event.ToolResult, "policy changed") {
					t.Fatalf("%s: %q %v", step.id, event.ToolResult, event.ToolError)
				}
			}
		}
		if count != step.want || !finished {
			t.Fatalf("%s: approvals=%d finished=%v", step.id, count, finished)
		}
	}
}

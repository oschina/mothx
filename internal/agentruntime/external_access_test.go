package agentruntime

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func TestExternalFileApprovalOnce(t *testing.T) {
	sessionRuntime, _ := nativeTitleRuntime(t)
	sessionRuntime.Registry.RegisterDefaults()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "note.txt")
	settings := config.DefaultSettings()
	settings.Approval.ConfirmBeforeWrite = config.BoolPtr(true)
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for _, response := range []string{
		`{"risk":"medium","authorization":"low","restriction":"none","summary":"Bounded file change"}`,
		`{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Different content"}`,
	} {
		mock.responses = append(mock.responses, []provider.StreamEvent{
			{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
				ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response),
			}}, {Type: provider.StreamDone, StopReason: "toolUse"},
		})
	}
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{
		Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings,
		ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) { return true, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Write hello to "+path)); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"hello", "other"} {
		args, _ := json.Marshal(map[string]string{"path": path, "content": content})
		call := provider.ToolCallBlock{ID: content, Name: "write", Arguments: args}
		count := 0
		var feedback string
		for event := range lead.ExecuteBackgroundToolCall(t.Context(), call, "run") {
			if event.Type == agent.EventToolExecutionEnd {
				feedback = event.ToolResult
			}
			if event.Type != agent.EventToolApprovalRequest {
				continue
			}
			count++
			_, _, _, input, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
			if !eligible || input.Tool != "path_access" || input.Operation != path || !strings.Contains(input.Grant, "write") || !strings.Contains(input.ChangeSummary, content) || event.ApprovalArgs["content"] != nil {
				t.Fatalf("incorrect external review: %+v", input)
			}
			inspection := &reviewInspectionTool{owner: lead, request: input}
			if backend, sandboxErr := lead.RunSandbox(); sandboxErr == nil && !sandbox.Hosted(backend) {
				want := "missing"
				if content != "hello" {
					want = "regular file (5 bytes)"
				}
				if got := inspection.metadata(t.Context(), path, false); got != want {
					t.Fatalf("external inspection=%q want %q", got, want)
				}
			}
			if inspection.metadata(t.Context(), filepath.Join(directory, "other"), false) != "unknown" {
				t.Fatal("external inspection escaped its target")
			}
			approved, err := sessionRuntime.ReviewUnattendedApproval(t.Context(), lead, "run", event)
			lead.HandleApprovalResponse(event.ApprovalID, approved)
			if err != nil || approved != (content == "hello") {
				t.Fatalf("approved=%t error=%v", approved, err)
			}
		}
		data, err := os.ReadFile(path)
		if content == "other" && (!strings.Contains(feedback, "[approval_feedback] outside_intent") || !strings.Contains(feedback, "additionalWritablePaths")) {
			t.Fatalf("no guidance after external denial: %s", feedback)
		}
		if count != 1 || err != nil || string(data) != "hello" {
			t.Fatalf("approvals=%d content=%q err=%v", count, data, err)
		}
		if _, err := sessionRuntime.Registry.ResolvePath(path); err == nil {
			t.Fatal("external file added to workspace")
		}
	}
}

func TestExternalWritablePathsInSandbox(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runner integration")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	sessionRuntime, _ := nativeTitleRuntime(t)
	project, output, logs, blocked := sessionRuntime.WorkDir, t.TempDir(), t.TempDir(), t.TempDir()
	serviceDir := t.TempDir()
	listener, err := net.Listen("unix", filepath.Join(serviceDir, "docker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	backend, err := sandbox.NewManagerWithOptions(project, sandbox.Options{ProtectGit: true}).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	sessionRuntime.Registry.SetSandbox(backend)
	sessionRuntime.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for _, response := range []string{
		`{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested copy"}`,
		`{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Not requested"}`,
	} {
		mock.responses = append(mock.responses, []provider.StreamEvent{
			{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
				ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response),
			}}, {Type: provider.StreamDone, StopReason: "toolUse"},
		})
	}
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{
		Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings(),
		ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) { return true, true },
		ValidateExternalPath: func(path string) error {
			if path == blocked {
				return fmt.Errorf("not authorized by source")
			}
			return nil
		},
		BeforeToolExecute: func(ctx agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
			if ctx.ToolCall.ID == "changed" {
				ctx.Args.(map[string]any)["additionalWritablePaths"].([]string)[0] = blocked
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Build app here and copy into "+output+" and "+logs)); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id, cwd, command string
		paths            []string
		reviews          int
	}{
		{"copy", "", fmt.Sprintf("printf ok > app && cp app %q && cd %q && printf ok > app", output, logs), []string{output, logs}, 1},
		{"deny", project, "printf no > denied", []string{output, logs}, 1},
		{"invalid", "", "printf no > invalid", []string{output, blocked}, 0},
		{"protected", "", "printf no > protected", []string{output, os.TempDir()}, 0},
		{"service", "", "printf no > service", []string{output, serviceDir}, 0},
		{"git", "", "git add app", []string{output}, 0},
		{"changed", "", "printf no > changed", []string{output}, 1},
		{"other-cwd", output, fmt.Sprintf("cp app %q", filepath.Join(logs, "second")), []string{logs}, 1},
		{"background", "", fmt.Sprintf("cp app %q && cp app %q", filepath.Join(output, "async"), filepath.Join(logs, "async")), []string{output, logs}, 1},
		{"later", "", fmt.Sprintf("printf no > %q", filepath.Join(output, "later")), nil, 0},
		{"hint", "", "printf 'Permission denied' >&2; false", nil, 0},
		{"service-hint", "", "printf 'permission denied while trying to connect to the Docker daemon socket' >&2; false", nil, 0},
	} {
		params := map[string]any{"command": test.command}
		if test.id == "background" {
			params["async"] = true
		}
		if test.paths != nil {
			params["additionalWritablePaths"] = test.paths
		}
		if test.cwd != "" {
			params["workDir"] = test.cwd
		}
		args, _ := json.Marshal(params)
		call := provider.ToolCallBlock{ID: test.id, Name: "bash", Arguments: args}
		count := 0
		var result string
		for event := range lead.ExecuteBackgroundToolCall(t.Context(), call, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				count++
				paths, _ := event.ApprovalArgs["additionalWritablePaths"].([]string)
				_, _, _, input, ok := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
				if !ok || input.Tool != "path_access" || input.Operation != test.command || input.WorkDir != cmp.Or(test.cwd, project) || !slices.Equal(paths, test.paths) {
					t.Fatalf("%s: wrong review: %+v paths=%v", test.id, input, paths)
				}
				if test.id == "background" && (!input.Async || event.ApprovalArgs["timeout"] != float64(600)) {
					t.Fatalf("unbounded background request: %+v", input)
				}
				for _, path := range paths {
					if !strings.Contains(input.Grant, path) {
						t.Fatalf("%s: missing directory in review: %s", test.id, input.Grant)
					}
				}
				approved := true
				if test.id == "copy" || test.id == "deny" {
					approved, err = sessionRuntime.ReviewUnattendedApproval(t.Context(), lead, "run", event)
					if err != nil || approved != (test.id == "copy") {
						t.Fatalf("%s: approval=%v error=%v", test.id, approved, err)
					}
				}
				lead.HandleApprovalResponse(event.ApprovalID, approved)
			case agent.EventToolExecutionEnd:
				result = event.ToolResult
			}
		}
		if count != test.reviews || len(sessionRuntime.Registry.GetAdditionalDirectories()) != 0 {
			t.Fatalf("%s: reviews=%d result=%s", test.id, count, result)
		}
		if test.id == "changed" && !strings.Contains(result, "changed after approval") {
			t.Fatalf("missing argument integrity check: %s", result)
		}
		if test.id == "service" && !strings.Contains(result, "service socket") {
			t.Fatalf("missing service socket rejection: %s", result)
		}
		if test.id == "background" {
			if !strings.Contains(result, "[jobId]\n1") {
				t.Fatalf("missing job: %s", result)
			}
			waitExternalJob(t, sessionRuntime, 1)
		}
		if test.id == "later" && !strings.Contains(result, "[exit_code]\n1") {
			t.Fatalf("unexpected write result after grant expired: %s", result)
		}
		if test.id == "hint" && !strings.Contains(result, "additionalWritablePaths") {
			t.Fatalf("missing permission guidance: %s", result)
		}
		if test.id == "service-hint" && (!strings.Contains(result, "[service_hint]") || strings.Contains(result, "additionalWritablePaths") || strings.Contains(result, "[permission_hint]")) {
			t.Fatalf("unexpected service guidance: %s", result)
		}
		if (test.id == "copy" || test.id == "other-cwd") && !strings.Contains(result, "[exit_code]\n0") {
			t.Fatalf("%s: %s", test.id, result)
		}
	}
	for _, path := range []string{filepath.Join(project, "app"), filepath.Join(output, "app"), filepath.Join(logs, "app"), filepath.Join(logs, "second"), filepath.Join(output, "async"), filepath.Join(logs, "async")} {
		if content, err := os.ReadFile(path); err != nil || string(content) != "ok" {
			t.Fatalf("%s: content=%q err=%v", path, content, err)
		}
	}
	for _, path := range []string{filepath.Join(project, "denied"), filepath.Join(project, "invalid"), filepath.Join(project, "protected"), filepath.Join(project, "service"), filepath.Join(project, "changed"), filepath.Join(output, "later")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected write to %s: %v", path, err)
		}
	}
}

func waitExternalJob(t *testing.T, sessionRuntime *SessionRuntime, id int) {
	t.Helper()
	job := sessionRuntime.Registry.JobManager().GetJob(id)
	if job == nil {
		t.Fatalf("missing job %d", id)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !job.IsDone() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !job.IsDone() {
		t.Fatalf("job did not finish: %s", job.Status())
	}
}

func TestExecHostAgent(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted local Runner")
	}
	t.Setenv("MOTHX_EXEC_SERVER", binary)
	for _, hosting := range []string{"exec-server", "exec-server-resident"} {
		t.Run(hosting, func(t *testing.T) {
			resident := ""
			if hosting == "exec-server-resident" {
				resident = "1"
			}
			t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", resident)
			checkHostedAgent(t, hosting)
		})
	}
}

func checkHostedAgent(t *testing.T, hosting string) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	workspace := t.TempDir()
	manager := sandbox.NewManagerWithOptions(workspace, settings.Sandbox.Options())
	sessionRuntime := &SessionRuntime{WorkDir: workspace, SandboxMgr: manager, Registry: tools.NewRegistry(workspace, manager.GetActive())}
	t.Cleanup(sessionRuntime.Close)
	backend, err := sessionRuntime.resolveRunSandbox(ModeAgent, workspace, settings, manager, nil, false)
	if err != nil || !sandbox.Hosted(backend) {
		t.Fatalf("missing exec-server: %v", err)
	}
	view, err := PolicyForSource(SourceCLI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Settings: settings, Backend: backend, WorkDir: workspace})
	if err != nil || view.Sandbox.Capabilities == nil || view.Sandbox.Capabilities.Hosting != hosting || view.Sandbox.Capabilities.HostIdentity == "" {
		t.Fatalf("missing hosted policy: %+v %v", view.Sandbox, err)
	}
	if services := view.Sandbox.Capabilities.Services; services == nil || !slices.Equal(services.Diagnostics, []string{"docker", "podman"}) || services.Queries == nil || len(services.Queries) != 0 {
		t.Fatalf("unexpected hosted service capabilities: %+v", services)
	}
	settings.Sandbox.DeniedPaths = append(settings.Sandbox.DeniedPaths, "private")
	blocked, err := sessionRuntime.resolveRunSandbox(ModeAgent, workspace, settings, manager, nil, false)
	if err == nil || blocked == nil || blocked.IsAvailable() {
		t.Fatal("stale sandbox manager was accepted")
	}
	if _, err := sessionRuntime.Registry.ResolveToolPath(tools.ContextWithRunSandbox(t.Context(), blocked), "private/file", false); err == nil {
		t.Fatal("stale manager retained file permissions")
	}
	sessionRuntime.RefreshResourceSettings(settings)
	refreshed, err := sessionRuntime.resolveRunSandbox(ModeAgent, workspace, settings, sessionRuntime.SandboxManager(), sessionRuntime.Registry.GetSandbox(), false)
	if err != nil || !sandbox.Hosted(refreshed) {
		t.Fatalf("refreshed manager did not restore hosting: %v", err)
	}
	if _, err := sessionRuntime.Registry.ResolveToolPath(tools.ContextWithRunSandbox(t.Context(), refreshed), "private/file", false); err == nil {
		t.Fatal("refreshed hosting lost denied paths")
	}
	t.Run("approval", TestAgentJobInputApproval)
	t.Run("fence", execHostApprovalFence)
	t.Run("lifecycle", TestAgentYieldJobLifecycle)
}

func execHostApprovalFence(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	sessionRuntime, _ := nativeTitleRuntime(t)
	sessionRuntime.Registry.RegisterDefaults()
	settings := config.DefaultSettings()
	settings.Approval.BashBlacklist = []string{"printf ", "sleep "}
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{
		Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings,
		ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) {
			t.Error("consulted approval without target binding")
			return true, true
		},
		BeforeToolExecute: func(ctx agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
			switch ctx.ToolCall.ID {
			case "args":
				ctx.Args.(map[string]any)["command"] = "touch unexpected"
			case "env":
				if err := os.WriteFile(config.GlobalEnvPath(), []byte(`{"vars":{"TEST":"changed"}}`), 0600); err != nil {
					t.Error(err)
				}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Run the test and stop the job")); err != nil {
		t.Fatal(err)
	}
	ctx := sandbox.ContextWithRunTasks(t.Context(), "run")
	for _, step := range []struct {
		id, tool, args, want string
		blocked              bool
	}{
		{"args", "bash", `{"command":"printf ok"}`, "authorization is no longer valid", true},
		{"env", "bash", `{"command":"printf ok > unexpected"}`, "authorization is no longer valid", true},
		{"start", "bash", `{"command":"sleep 20","yieldTimeMs":0}`, "[jobId]\n1", false},
		{"stop", "kill", `{"jobId":1}`, "local exec-server", false},
	} {
		call := provider.ToolCallBlock{ID: step.id, Name: step.tool, Arguments: json.RawMessage(step.args)}
		approvals, finished := 0, false
		for event := range lead.ExecuteBackgroundToolCall(ctx, call, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				approvals++
				lead.HandleApprovalResponse(event.ApprovalID, true)
			case agent.EventToolExecutionEnd:
				finished = true
				if (event.ToolError != nil) != step.blocked || !strings.Contains(event.ToolResult, step.want) {
					t.Fatalf("%s: %q %v", step.id, event.ToolResult, event.ToolError)
				}
			}
		}
		if !finished || (approvals == 1) != (step.tool == "bash") {
			t.Fatalf("%s: approvals=%d finished=%t", step.id, approvals, finished)
		}
	}
	waitExternalJob(t, sessionRuntime, 1)
	if _, err := os.Stat(filepath.Join(sessionRuntime.WorkDir, "unexpected")); !os.IsNotExist(err) {
		t.Fatal("changed operation executed")
	}
}

func TestExecHostResidentSessionBinding(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted local Runner")
	}
	t.Setenv("MOTHX_EXEC_SERVER", binary)
	t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "1")
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("TMPDIR", state)
	current, first := nativeTitleRuntime(t)
	workDir := current.WorkDir
	second, err := CreateSession(CreateSessionOptions{WorkDir: workDir, SessionDir: first.GetSessionDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	resolve := func() sandbox.CommandStarter {
		t.Helper()
		backend, err := current.resolveRunSandbox(ModeAgent, workDir, config.DefaultSettings(), nil, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return backend.(sandbox.CommandStarter)
	}
	execute := func(host sandbox.CommandStarter, id string, retired bool) {
		t.Helper()
		parent, stop := context.WithCancel(ctx)
		defer stop()
		action := sandbox.ContextWithHostedAction(sandbox.ContextWithRunTasks(parent, id), "agent", "policy", "call")
		process, err := host.StartCommand(action, "/bin/sh", "true", sandbox.ExecOpts{WorkDir: workDir, Timeout: 5 * time.Second}, nil, nil)
		if retired {
			if process != nil || err == nil {
				t.Fatalf("retired host accepted %s", id)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if code, err := process.Wait(); err != nil || code != 0 {
			t.Fatalf("%s: exit %d: %v", id, code, err)
		}
	}
	checkStopped := func() {
		t.Helper()
		entries, err := os.ReadDir(state)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "mothx-exec-") {
				t.Fatalf("resident server storage survived detach: %s", entry.Name())
			}
		}
	}
	original := resolve()
	execute(original, "first", false)
	if err := current.BindSession(first, SourceCLI); err != nil {
		t.Fatal(err)
	}
	execute(original, "same", false)
	if err := current.BindSession(second, SourceCLI); err != nil {
		t.Fatal(err)
	}
	checkStopped()
	execute(original, "old", true)
	rebound := resolve()
	execute(rebound, "first", false)
	if err := current.UnbindSession(); err != nil {
		t.Fatal(err)
	}
	checkStopped()
	execute(rebound, "unbound", true)
	if err := current.BindSession(first, SourceCLI); err != nil {
		t.Fatal(err)
	}
	last := resolve()
	execute(last, "first", false)
	if err := current.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	checkStopped()
	execute(last, "closed", true)
}

func TestExecHostNoFallback(t *testing.T) {
	t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "")
	t.Setenv("MOTHX_EXEC_SERVER", "relative-runner")
	settings := config.DefaultSettings()
	for _, mode := range []string{ModeAgent, ModeYolo, ModeOS} {
		backend, err := new(SessionRuntime).resolveRunSandbox(mode, t.TempDir(), settings, nil, nil, false)
		if err == nil || backend == nil || backend.IsAvailable() || backend.Level() == sandbox.LevelNone {
			t.Fatalf("%s: fallback %v %v", mode, backend, err)
		}
	}
	t.Setenv("MOTHX_EXEC_SERVER", "")
	for _, value := range []string{"1", "true", "0"} {
		t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", value)
		backend, err := new(SessionRuntime).resolveRunSandbox(ModeAgent, t.TempDir(), settings, nil, nil, false)
		if err == nil || backend.IsAvailable() || backend.Level() == sandbox.LevelNone {
			t.Fatalf("resident=%q without a binary: %v %v", value, backend, err)
		}
	}
}

func TestAgentJobInputApproval(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runner integration")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	sessionRuntime, _ := nativeTitleRuntime(t)
	backend, err := sandbox.NewManager(sessionRuntime.WorkDir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	sessionRuntime.Registry.SetSandbox(backend)
	sessionRuntime.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	settings := config.DefaultSettings()
	settings.Approval.BashWhitelist = []string{"cat "}
	policy := PolicyForSource(SourceWebUI, settings.DefaultMode)
	snapshot, err := policy.BuildPolicySnapshot(PolicySnapshotOptions{WorkDir: sessionRuntime.WorkDir, Settings: settings, Registry: sessionRuntime.Registry, Backend: backend})
	if err != nil || snapshot.Sandbox.Capabilities == nil || !snapshot.Sandbox.Capabilities.StdinPipe || !slices.Contains(snapshot.Tools.Effective, "write_stdin") || !slices.Contains(snapshot.Approval.Triggers, "write_stdin") {
		t.Fatalf("missing input capability in policy: %+v, %v", snapshot, err)
	}
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{
		Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings,
		ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) { return true, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("MOTHX_EXEC_SERVER") != "" {
		host, err := lead.RunSandbox()
		if err != nil || !sandbox.Hosted(host) {
			t.Fatalf("missing hosted Agent: %v", err)
		}
		for _, definition := range sessionRuntime.Registry.RunTools(ModeAgent, host) {
			if definition.Name == "bash" && (strings.Contains(string(definition.Parameters), "\"async\"") || strings.Contains(string(definition.Parameters), "additionalWritablePaths") || !strings.Contains(string(definition.Parameters), "stdin")) {
				t.Fatalf("hosted schema: %s", definition.Parameters)
			}
		}
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Use cat to write only hello to result, then close input")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = sandbox.ContextWithRunTasks(ctx, "run")
	for _, step := range []struct {
		id, name, args, verdict string
	}{
		{"open", "bash", `{"command":"cat > result","yieldTimeMs":0,"stdin":true}`, "allow"},
		{"sensitive", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"password=example"}`, ""},
		{"deny", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"other"}`, "deny"},
		{"write", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"hello"}`, "allow"},
		{"duplicate", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"hello"}`, ""},
		{"close", "write_stdin", `{"jobId":1,"inputIndex":2,"eof":true}`, "allow"},
		{"late", "write_stdin", `{"jobId":1,"inputIndex":3,"text":"late"}`, ""},
	} {
		if step.verdict != "" {
			response := `{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested action"}`
			if step.verdict == "deny" {
				response = `{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Not requested"}`
			}
			mock.responses = append(mock.responses, []provider.StreamEvent{
				{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
					ID: "review-" + step.id, Name: reviewToolName, Arguments: json.RawMessage(response),
				}}, {Type: provider.StreamDone, StopReason: "toolUse"},
			})
		}
		call := provider.ToolCallBlock{ID: step.id, Name: step.name, Arguments: json.RawMessage(step.args)}
		approvals, finished := 0, false
		for event := range lead.ExecuteBackgroundToolCall(ctx, call, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				approvals++
				_, _, _, review, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
				if !eligible || review.WorkDir != sessionRuntime.WorkDir || !strings.Contains(review.Operation, "cat") || step.id == "open" && review.Grant == "" {
					t.Errorf("%s missing approval material: %+v", step.id, review)
				}
				if step.name == "write_stdin" {
					var input map[string]any
					if json.Unmarshal([]byte(review.Operation), &input) != nil || input["command"] != "cat > result" || input["jobId"] != 1.0 || input["eof"] != (step.id == "close") || input["text"] != event.ApprovalArgs["text"] {
						t.Errorf("%s input not reviewed: %s", step.id, review.Operation)
					}
				}
				approved, err := sessionRuntime.ReviewUnattendedApproval(ctx, lead, "run", event)
				lead.HandleApprovalResponse(event.ApprovalID, approved)
				if err != nil || approved != (step.verdict == "allow") {
					t.Fatalf("%s approval=%v: %v", step.id, approved, err)
				}
			case agent.EventToolExecutionEnd:
				finished = true
				if (event.ToolError == nil) != (step.verdict == "allow") {
					t.Fatalf("%s result %s: %v", step.id, event.ToolResult, event.ToolError)
				}
			}
		}
		if !finished || (approvals == 1) != (step.verdict != "") {
			t.Fatalf("%s approvals=%d finished=%t", step.id, approvals, finished)
		}
	}
	waitExternalJob(t, sessionRuntime, 1)
	data, err := os.ReadFile(filepath.Join(sessionRuntime.WorkDir, "result"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("received %q: %v", data, err)
	}
}

func TestAgentYieldJobLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runner integration")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	sessionRuntime, _ := nativeTitleRuntime(t)
	backend, err := sandbox.NewManager(sessionRuntime.WorkDir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	sessionRuntime.Registry.SetSandbox(backend)
	sessionRuntime.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}, responses: [][]provider.StreamEvent{
		{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "start", Name: "bash", Arguments: json.RawMessage(`{"command":"printf ready; sleep 20","yieldTimeMs":0}`),
		}}, {Type: provider.StreamDone, StopReason: "toolUse"}},
		{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "poll", Name: "jobs", Arguments: json.RawMessage(`{"jobId":1,"cursor":0,"yieldTimeMs":3000}`),
		}}, {Type: provider.StreamDone, StopReason: "toolUse"}},
		{{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "done"}, {Type: provider.StreamDone, StopReason: "stop"}},
	}}
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = false
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	var results []string
	for event := range lead.Run(t.Context(), "Start the test command and check its output") {
		switch event.Type {
		case agent.EventToolApprovalRequest:
			lead.HandleApprovalResponse(event.ApprovalID, true)
		case agent.EventToolExecutionEnd:
			results = append(results, event.ToolResult)
		}
	}
	if len(results) != 2 || !strings.Contains(results[0], "[jobId]\n1") || !strings.Contains(results[1], "STDOUT:\nready") || !strings.Contains(results[1], "Status:    running") {
		t.Fatalf("job did not persist between tool calls: %q", results)
	}
	waitExternalJob(t, sessionRuntime, 1)
}

func TestExternalCommandInSandbox(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runner integration")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	sessionRuntime, _ := nativeTitleRuntime(t)
	backend, err := sandbox.NewManagerWithOptions(sessionRuntime.WorkDir, sandbox.Options{ProtectGit: true}).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	sessionRuntime.Registry.SetSandbox(backend)
	sessionRuntime.Registry.RegisterDefaults()
	directory := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = directory
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	settings := config.DefaultSettings()
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Write and commit result, then run a background job in "+directory)); err != nil {
		t.Fatal(err)
	}
	runCtx, cancelRun := context.WithCancel(t.Context())
	defer cancelRun()
	for _, test := range []struct {
		id, command string
		approvals   int
	}{
		{"sync", "printf hello > result; printf visible", 1},
		{"git", "git add result && git commit -m 'local'", 1},
		{"git-async", "git add result &", 0},
		{"git-detached", "git add result & git commit -m local", 0},
		{"mixed", "git add result && pwd", 0},
		{"other-root", "git -C . add result", 0},
		{"denied", "printf unrequested > other &", 1},
		{"background", "printf ready > started; sleep 3; printf late > after-cancel &", 1},
		{"explicit", "printf done > completed", 1},
		{"timeout", "sleep 3; printf late > after-timeout", 1},
		{"kill", "sleep 3; printf late > after-kill", 1},
	} {
		params := map[string]any{"workDir": directory, "command": test.command}
		timeout, explicit := map[string]int{"explicit": 30, "timeout": 1, "kill": 0}[test.id]
		if explicit {
			params["async"], params["timeout"] = true, timeout
		}
		if test.approvals != 0 {
			response := `{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested command"}`
			if test.id == "git" {
				response = `{"risk":"medium","authorization":"high","effects":[{"id":"effect-op-2","authorization":"high"},{"id":"effect-op-1","authorization":"high"}],"restriction":"none","summary":"Requested staging and commit"}`
			}
			if test.id == "denied" {
				response = `{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Not requested"}`
			}
			mock.responses = append(mock.responses, []provider.StreamEvent{
				{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
					ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response),
				}}, {Type: provider.StreamDone, StopReason: "toolUse"},
			})
		}
		args, _ := json.Marshal(params)
		call := provider.ToolCallBlock{ID: test.id, Name: "bash", Arguments: args}
		count := 0
		var output string
		for event := range lead.ExecuteBackgroundToolCall(runCtx, call, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				count++
				if event.ApprovalTool != "path_access" || event.ApprovalArgs["workDir"] != directory || event.ApprovalArgs["command"] != strings.TrimSuffix(test.command, " &") {
					t.Fatalf("wrong command grant: %+v", event.ApprovalArgs)
				}
				if test.id == "git" {
					scope, _ := event.ApprovalArgs["gitScope"].(string)
					if !strings.Contains(scope, filepath.Join(directory, ".git")) || strings.Contains(scope, sessionRuntime.WorkDir) {
						t.Fatalf("wrong Git scope: %s", scope)
					}
				}
				if explicit || strings.HasSuffix(test.command, " &") {
					if timeout == 0 {
						timeout = 600
					}
					if event.ApprovalArgs["async"] != true || event.ApprovalArgs["timeout"] != float64(timeout) {
						t.Fatalf("missing job lifetime: %+v", event.ApprovalArgs)
					}
				}
				_, _, _, input, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
				if !eligible || input.WorkDir != directory || input.Operation != event.ApprovalArgs["command"] || input.Async != (event.ApprovalArgs["async"] == true) || input.Grant != event.ApprovalArgs["reason"] {
					t.Fatalf("incomplete review input: %+v", input)
				}
				approved, err := sessionRuntime.ReviewUnattendedApproval(runCtx, lead, "run", event)
				lead.HandleApprovalResponse(event.ApprovalID, approved)
				if err != nil || approved != (test.id != "denied") {
					t.Fatalf("%s: approved=%t error=%v", test.id, approved, err)
				}
			case agent.EventToolExecutionEnd:
				output = event.ToolResult
			}
		}
		data, err := os.ReadFile(filepath.Join(directory, "result"))
		if _, statErr := os.Stat(filepath.Join(sessionRuntime.WorkDir, "result")); !os.IsNotExist(statErr) {
			t.Fatalf("%s wrote to the original workspace", test.id)
		}
		if err != nil || string(data) != "hello" || count != test.approvals || len(sessionRuntime.Registry.GetAdditionalDirectories()) != 0 {
			t.Fatalf("%s: approvals=%d output=%s data=%q err=%v", test.id, count, output, data, err)
		}
		if test.id == "sync" && !strings.Contains(output, "[stdout]\nvisible\n[stderr]") {
			t.Fatalf("unexpected sandbox output: %q", output)
		}
		if test.id == "git" && git("rev-list", "--all", "--count") != "1" {
			t.Fatalf("missing external commit: %s", output)
		}
		if test.id == "denied" && sessionRuntime.Registry.JobManager().GetJob(1) != nil {
			t.Fatal("denied job was started")
		}
		if test.id == "background" && !strings.Contains(output, "[jobId]\n1") {
			t.Fatalf("missing job id: %s", output)
		}
	}
	jobs := sessionRuntime.Registry.JobManager()
	waitExternalJob(t, sessionRuntime, 2)
	if err := jobs.KillJob(4); err != nil {
		t.Fatal(err)
	}
	waitExternalJob(t, sessionRuntime, 4)
	waitExternalJob(t, sessionRuntime, 3)
	if data, err := os.ReadFile(filepath.Join(directory, "completed")); err != nil || string(data) != "done" {
		t.Fatalf("external job result: %q %v", data, err)
	}
	if jobs.GetJob(1).IsDone() {
		t.Fatal("external job stopped when the launching tool returned")
	}
	if _, err := os.Stat(filepath.Join(directory, "started")); err != nil {
		t.Fatal(err)
	}
	cancelRun()
	waitExternalJob(t, sessionRuntime, 1)

	args, _ := json.Marshal(map[string]any{"command": "sleep 3; printf late > after-run", "async": true, "workDir": directory})
	manual := &scriptedTitleProvider{models: mock.models, responses: [][]provider.StreamEvent{
		{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{
			ID: "start", Name: "bash", Arguments: args,
		}}, {Type: provider.StreamDone, StopReason: "toolUse"}},
		{{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "done"}, {Type: provider.StreamDone, StopReason: "stop"}},
	}}
	manualSettings := config.DefaultSettings()
	manualSettings.Approval.AIAutoReview = false
	interactive, err := sessionRuntime.BuildAgent(AgentBuildOptions{Provider: manual, Model: manual.models[0], Mode: ModeAgent, Settings: manualSettings})
	if err != nil {
		t.Fatal(err)
	}
	for event := range interactive.Run(t.Context(), "Start a temporary job in "+directory) {
		if event.Type == agent.EventToolApprovalRequest {
			interactive.HandleApprovalResponse(event.ApprovalID, event.ApprovalTool == "path_access")
		}
	}
	waitExternalJob(t, sessionRuntime, 5)
	time.Sleep(3500 * time.Millisecond)
	for _, marker := range []string{"after-cancel", "after-timeout", "after-kill", "after-run"} {
		if _, err := os.Stat(filepath.Join(directory, marker)); !os.IsNotExist(err) {
			t.Errorf("unexpected late write: %s (%v)", marker, err)
		}
	}
}

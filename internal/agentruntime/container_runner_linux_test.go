//go:build mothx_runner_container

package agentruntime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func TestContainerPodmanRuntime(t *testing.T) {
	image := os.Getenv("MOTHX_RUNNER_TEST_PODMAN_IMAGE_ID")
	if image == "" {
		t.Skip("requires a local Podman test image")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "engine.sock")
	service := exec.CommandContext(ctx, "podman", "system", "service", "--time=0", "unix://"+socket)
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = service.Wait() }()
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	spec := sandbox.LocalContainerInputs{
		Target: "builder", Engine: "podman", Socket: socket, PeerUID: uint32(os.Getuid()), PeerPID: int32(service.Process.Pid),
	}
	current, _ := nativeTitleRuntime(t)
	script := filepath.Join(current.WorkDir, "test.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nset -eu\ntest -f marker\necho ok > result.tmp\nexit 7\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current.WorkDir, "marker"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	settings := config.DefaultSettings()
	manager := sandbox.NewManagerWithOptions(current.WorkDir, settings.Sandbox.Options())
	if err := manager.SetLevel(sandbox.LevelStandard); err != nil {
		t.Fatal(err)
	}
	current.BindSandboxManager(manager, sandbox.LevelStandard, settings.Sandbox)
	if err := current.ApplyRegistryHooks([]RegistryHook{LocalContainerTest(spec)}); err != nil {
		t.Fatal(err)
	}
	host := current.Registry.GetSandbox().(sandbox.ContainerBackend)
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}, responses: [][]provider.StreamEvent{{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "review", Name: reviewToolName, Arguments: json.RawMessage(`{"risk":"medium","authorization":"high","restriction":"none","summary":"Run test"}`)}}, {Type: provider.StreamDone, StopReason: "toolUse"}}}}
	lead, runCtx := beginServiceRun(t, current, host, AgentBuildOptions{Settings: settings, Provider: mock, Model: mock.models[0]}, tools.ContainerTestName, "Run ./test.sh using Podman on builder")
	ref := os.Getenv("MOTHX_RUNNER_TEST_PODMAN_IMAGE_REF")
	if ref == "" {
		ref = image
	}
	args, _ := json.Marshal(map[string]any{"image": ref, "argv": []string{"./test.sh"}, "inputs": []string{"test.sh", "marker"}})
	call := provider.ToolCallBlock{ID: "test", Name: tools.ContainerTestName, Arguments: args}
	var reviews, ends int
	for attempt := range 2 {
		for event := range lead.ExecuteBackgroundToolCall(runCtx, call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				reviews++
				if event.ApprovalArgs["image"] != ref || event.ApprovalArgs["imageId"] != image || event.ApprovalArgs["inputs"] != "[\"test.sh\",\"marker\"]" || event.ApprovalArgs["plan"] == "" {
					t.Fatal("incomplete approval")
				}
				if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 9\n"), 0755); err != nil {
					t.Fatal(err)
				}
				if attempt != 0 || reviews != 1 {
					t.Fatal("unexpected approval")
				}
				approved, err := current.ReviewUnattendedApproval(runCtx, lead, "query-run", event)
				if err != nil || !approved {
					t.Fatalf("review: %v %v", approved, err)
				}
				lead.HandleApprovalResponse(event.ApprovalID, approved)
			case agent.EventToolExecutionEnd:
				ends++
				if event.ToolError == nil || strings.Contains(event.ToolError.Error(), "exit 7, cleanup confirmed: true") != (attempt == 0) {
					t.Fatalf("attempt %d: %v", attempt, event.ToolError)
				}
			}
		}
	}
	inspect, _ := json.Marshal(map[string]string{"operation": "image inspect", "image": ref})
	inspected := false
	for event := range lead.ExecuteBackgroundToolCall(runCtx, provider.ToolCallBlock{ID: "inspect", Name: tools.ContainerTestName, Arguments: inspect}, "turn") {
		switch event.Type {
		case agent.EventToolApprovalRequest:
			if event.ApprovalArgs["image"] != ref {
				t.Fatal("missing image reference")
			}
			lead.HandleApprovalResponse(event.ApprovalID, true)
		case agent.EventToolExecutionEnd:
			inspected = event.ToolError == nil && strings.Contains(event.ToolResult, image)
		}
	}
	if !inspected {
		t.Fatal("image inspection failed")
	}
	if reviews != 1 || ends != 2 {
		t.Fatalf("reviews=%d ends=%d", reviews, ends)
	}
	if _, err := os.Stat(filepath.Join(current.WorkDir, "result.tmp")); !os.IsNotExist(err) {
		t.Fatal("unexpected workspace output")
	}
}

func TestContainerClientRuntime(t *testing.T) {
	if os.Getenv("MOTHX_TEST_CONTAINER_CLIENTS") != "1" {
		t.Skip("requires Podman Compose and Docker CLI")
	}
	current, _ := nativeTitleRuntime(t)
	settings := config.DefaultSettings()
	manager := sandbox.NewManagerWithOptions(current.WorkDir, settings.Sandbox.Options())
	if err := manager.SetLevel(sandbox.LevelStandard); err != nil {
		t.Fatal(err)
	}
	current.BindSandboxManager(manager, sandbox.LevelStandard, settings.Sandbox)
	registerContainerClient(current)
	file := filepath.Join(current.WorkDir, "compose.yaml")
	if err := os.WriteFile(file, []byte("services:\n  example:\n    image: example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	lead, ctx := beginServiceRun(t, current, manager.GetActive(), AgentBuildOptions{Settings: settings}, tools.ContainerTestName, "List Podman Compose services and check Docker CLI version")
	for _, tc := range []struct{ engine, operation, want string }{{"podman", "compose config --services", "example"}, {"docker", "--version", "Docker version"}} {
		args := map[string]string{"engine": tc.engine, "operation": tc.operation}
		if tc.engine == "podman" {
			args["file"] = "compose.yaml"
		}
		data, _ := json.Marshal(args)
		call := provider.ToolCallBlock{ID: tc.engine, Name: tools.ContainerTestName, Arguments: data}
		reviewed, ended := false, false
		for event := range lead.ExecuteBackgroundToolCall(ctx, call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				if reviewed || event.ApprovalArgs["engine"] != tc.engine || event.ApprovalArgs["operation"] != tc.operation {
					t.Fatal("incorrect client approval")
				}
				reviewed = true
				if err := os.WriteFile(file, []byte("invalid: ["), 0600); err != nil {
					t.Fatal(err)
				}
				lead.HandleApprovalResponse(event.ApprovalID, true)
			case agent.EventToolExecutionEnd:
				ended = true
				if event.ToolError != nil || !strings.Contains(event.ToolResult, tc.want) {
					t.Fatalf("%s: %v %s", tc.engine, event.ToolError, event.ToolResult)
				}
			}
		}
		if !reviewed || !ended {
			t.Fatal("incomplete client action")
		}
	}
}

func TestContainerClientBuilder(t *testing.T) {
	for _, source := range []RuntimeSource{SourceCLI, SourceTUI, SourceWebUI} {
		settings := config.DefaultSettings()
		settings.ContextFiles.Enabled = false
		current, err := (Builder{Settings: settings, SandboxLevel: sandbox.LevelStandard}).Build(t.Context(), BuildOptions{Source: source, WorkDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(current.Close)
		_, registered := current.Registry.Get(tools.ContainerTestName)
		if registered != (source != SourceWebUI) {
			t.Fatalf("source %s: registered=%t", source, registered)
		}
	}
}

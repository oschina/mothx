package agentruntime

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-runner/runner"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

type disconnectWriter struct {
	afterOutput bool
}

func (writer disconnectWriter) Write(frame []byte) (int, error) {
	var response struct {
		Result struct {
			Data []byte          `json:"dataBase64"`
			Exit json.RawMessage `json:"exit"`
		} `json:"result"`
	}
	if err := json.Unmarshal(frame, &response); err != nil {
		return 0, err
	}
	if response.Result.Exit != nil {
		return 0, io.ErrClosedPipe
	}
	count, err := os.Stdout.Write(frame)
	if writer.afterOutput && len(response.Result.Data) != 0 {
		return count, io.ErrClosedPipe
	}
	return count, err
}

func TestExecHostDisconnectHelper(test *testing.T) {
	args := flag.Args()
	if len(args) == 0 || args[0] != "exec-server" {
		return
	}
	defer os.Stdout.Close()
	output := disconnectWriter{afterOutput: os.Getenv("MOTHX_TEST_DROP") == "output"}
	runner.RunExecServerCLI(test.Context(), args[1:], os.Stdin, output, io.Discard)
}

func TestExecHostDisconnect(test *testing.T) {
	for _, stage := range []string{"output", "status"} {
		test.Run(stage, func(test *testing.T) {
			home := test.TempDir()
			test.Setenv("HOME", home)
			test.Setenv("MOTHX_DIR", test.TempDir())
			test.Setenv("SHELL", "/bin/bash")
			for _, key := range []string{"MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
				test.Setenv(key, "")
			}
			current, _ := nativeTitleRuntime(test)
			if _, err := sandbox.NewManager(current.WorkDir).GetForLevel(sandbox.LevelStandard); err != nil {
				test.Skip(err)
			}
			if err := os.Symlink(os.Args[0], filepath.Join(home, "helper")); err != nil {
				test.Fatal(err)
			}
			binary := filepath.Join(home, "server")
			script := `#!/bin/sh
printf start >> "$HOME/starts"
export MOTHX_TEST_DROP=` + stage + `
exec "$HOME/helper" -test.run='^TestExecHostDisconnectHelper$' -- "$@"
`
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				test.Fatal(err)
			}
			test.Setenv("MOTHX_EXEC_SERVER", binary)
			current.Registry.RegisterDefaults()
			mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
			lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings()})
			if err != nil {
				test.Fatal(err)
			}
			if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Record one marker and show the output")); err != nil {
				test.Fatal(err)
			}
			run := sandbox.ContextWithRunTasks(test.Context(), "run")
			execute := func(id, name, args string, recoverCall bool) agent.Event {
				test.Helper()
				call := provider.ToolCallBlock{ID: id, Name: name, Arguments: json.RawMessage(args)}
				invoke, ctx := lead.ExecuteBackgroundToolCall, run
				if recoverCall {
					invoke = lead.ExecuteBackgroundToolCallRecovering
					ctx = sandbox.ContextWithRunTasks(test.Context(), "run")
				}
				var end agent.Event
				for event := range invoke(ctx, call, "turn") {
					switch event.Type {
					case agent.EventToolApprovalRequest:
						lead.HandleApprovalResponse(event.ApprovalID, true)
					case agent.EventToolExecutionEnd:
						end = event
					}
				}
				return end
			}
			args := `{"command":"printf once >> marker && printf received && printf warning >&2"}`
			if stage == "output" {
				args = `{"command":"printf once >> marker && printf received && sleep 15","yieldTimeMs":0}`
			}
			start := execute("start", "bash", args, false)
			result := start
			if stage == "output" {
				if !strings.Contains(start.ToolResult, "[jobId]\n1") {
					test.Fatalf("missing job: %s", start.ToolResult)
				}
				waitExternalJob(test, current, 1)
				result = execute("page", "jobs", `{"jobId":1}`, false)
				if result.ToolError != nil || !strings.Contains(result.ToolResult, "[cursor]\n8\n[more]\nfalse") || !strings.Contains(result.ToolResult, "STDOUT:\nreceived\n") {
					test.Errorf("output page: %s", result.ToolResult)
				}
				list := execute("list", "jobs", `{}`, false)
				if list.ToolError != nil || !strings.Contains(list.ToolResult, "exit unconfirmed") {
					test.Errorf("misleading jobs: %s", list.ToolResult)
				}
				stop := execute("stop", "kill", `{"jobId":1}`, false)
				if stop.ToolError == nil || !strings.Contains(stop.ToolResult, "exit unconfirmed") || !strings.Contains(stop.ToolResult, `"retrySafe":false`) {
					test.Errorf("misleading kill: %s", stop.ToolResult)
				}
			} else if start.ToolError == nil || !strings.Contains(start.ToolResult, "[stdout]\nreceived\n[stderr]\nwarning\n[exit_code]\nunknown") {
				test.Errorf("sync result: %s", start.ToolResult)
			}
			for _, want := range []string{`"reason":"delivery-unknown"`, `"exitUnconfirmed":true`, `"retrySafe":false`, "do not retry"} {
				if !strings.Contains(result.ToolResult, want) {
					test.Errorf("missing %q in %s", want, result.ToolResult)
				}
			}
			replayed := execute("start", "bash", args, true)
			if replayed.ToolExecutionState == "" || replayed.ToolResult != start.ToolResult {
				test.Errorf("did not recover stored result: %s", replayed.ToolResult)
			}
			if data, err := os.ReadFile(filepath.Join(current.WorkDir, "marker")); err != nil || string(data) != "once" {
				test.Fatalf("unexpected marker: %q %v", data, err)
			}
			if data, err := os.ReadFile(filepath.Join(home, "starts")); err != nil || string(data) != "start" {
				test.Fatalf("unexpected host launch count: %q %v", data, err)
			}
		})
	}
}

package agentruntime

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

func TestPTYApproval(test *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		test.Skip("requires a trusted local Runner")
	}
	test.Setenv("MOTHX_EXEC_SERVER", binary)
	test.Setenv("MOTHX_EXEC_SERVER_PTY", "1")
	test.Setenv("SHELL", "/bin/bash")
	for _, mode := range []string{"on-demand", "resident"} {
		test.Run(mode, func(test *testing.T) {
			test.Setenv("MOTHX_DIR", test.TempDir())
			test.Setenv("HOME", test.TempDir())
			test.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "")
			if mode == "resident" {
				test.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "1")
			}
			current, _ := nativeTitleRuntime(test)
			current.Registry.RegisterDefaults()
			mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
			lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings(), ApprovalDecisionLookup: func(string, string, map[string]any) (bool, bool) { return true, true }})
			if err != nil {
				test.Fatal(err)
			}
			backend, err := lead.RunSandbox()
			if err != nil || !sandbox.Hosted(backend) || !sandbox.Capabilities(backend).PTY {
				test.Fatalf("missing PTY: %v", err)
			}
			for _, def := range current.Registry.RunTools(ModeAgent, backend) {
				if def.Name == "bash" && (!json.Valid(def.Parameters) || !strings.Contains(string(def.Parameters), `"pty"`)) {
					test.Fatalf("schema: %s", def.Parameters)
				}
			}
			if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Use a local PTY to echo the line hello")); err != nil {
				test.Fatal(err)
			}
			ctx, cancel := context.WithCancel(test.Context())
			defer cancel()
			ctx = sandbox.ContextWithRunTasks(ctx, "run")
			for _, step := range []struct {
				id, name, args  string
				review, success bool
			}{
				{"missing", "bash", `{"command":"true","pty":true,"yieldTimeMs":0}`, false, false},
				{"open", "bash", `{"command":"test -t 0 && test -t 1 && test -t 2 && read -r line && printf 'seen:%s' \"$line\" && printf ' stderr\\033' >&2","stdin":true,"pty":true,"yieldTimeMs":0}`, true, true},
				{"control", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"\u0003\n"}`, false, false},
				{"multi", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"one\ntwo\n"}`, false, false},
				{"eof", "write_stdin", `{"jobId":1,"inputIndex":1,"eof":true}`, false, false},
				{"denied", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"other\n"}`, true, false},
				{"allow", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"hello\n"}`, true, true},
				{"stale", "write_stdin", `{"jobId":1,"inputIndex":1,"text":"hello\n"}`, false, false},
				{"output", "jobs", `{"jobId":1}`, false, true},
			} {
				if step.id == "output" {
					waitExternalJob(test, current, 1)
				}
				reviewed, finished := false, false
				for event := range lead.ExecuteBackgroundToolCall(ctx, provider.ToolCallBlock{ID: step.id, Name: step.name, Arguments: json.RawMessage(step.args)}, "run") {
					switch event.Type {
					case agent.EventToolApprovalRequest:
						_, _, _, review, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
						if reviewed || event.ApprovalArgs["pty"] != true || !eligible || !strings.Contains(review.Grant, "PTY") {
							test.Errorf("%s: incomplete review %+v", step.id, review)
						}
						reviewed = true
						lead.HandleApprovalResponse(event.ApprovalID, step.success)
					case agent.EventToolExecutionEnd:
						finished = true
						if (event.ToolError == nil) != step.success {
							test.Fatalf("%s: %s %v", step.id, event.ToolResult, event.ToolError)
						}
						if step.id == "output" && (!strings.Contains(event.ToolResult, "seen:hello stderr?") || strings.Contains(event.ToolResult, "\x1b")) {
							test.Fatalf("output: %q", event.ToolResult)
						}
					}
				}
				if !finished || reviewed != step.review {
					test.Fatalf("%s: reviewed=%v finished=%v", step.id, reviewed, finished)
				}
			}
		})
	}
}

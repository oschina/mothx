package agentruntime

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

func TestShellRecoveryDependencies(t *testing.T) {
	for _, dialect := range []string{"bash", "sh", "ash", "zsh", "ksh", "fish", "powershell"} {
		t.Run(dialect, func(t *testing.T) {
			const source = "cd '工作目录' && cat report | grep result || echo failed; pwd"
			a := analyzeShell(source, dialect)
			block := a.DescribeBlock(&agent.ExecutionBlock{OperationID: "op-2.2"})
			if block.Plan == nil || block.Plan.Total != 5 || block.Plan.Segment != 3 || source[block.Start:block.End] != "grep result" {
				t.Fatalf("unexpected coordinates: %+v", block)
			}
			s := block.Plan.Steps
			if s[0].CwdFrom != "" || s[1].ConditionOn != s[0].OperationID || s[2].Connector != "&&" || s[2].Stage != 2 || s[2].InputID != s[1].OperationID || s[2].CwdFrom != s[0].OperationID || s[3].ConditionOn != s[2].PipelineID || s[3].Connector != "||" || s[4].ConditionOn != "" || s[4].CwdFrom != s[0].OperationID {
				t.Fatalf("lost dependencies: %+v", s)
			}
			data, _ := json.Marshal(block)
			if strings.Contains(string(data), "工作目录") || strings.Contains(string(data), "grep") {
				t.Fatal("source leaked into recovery metadata")
			}
		})
	}
	for dialect, command := range map[string]string{
		"bash": "MODE=debug; echo $MODE", "sh": "export MODE=debug; echo $MODE",
		"fish": "set -gx MODE debug; echo $MODE", "powershell": "$env:MODE = 'debug'; Write-Output $env:MODE",
	} {
		a := analyzeShell(command, dialect)
		block := a.DescribeBlock(&agent.ExecutionBlock{})
		if block.Plan == nil || len(block.Plan.Steps) != 2 || block.Plan.Steps[1].EnvFrom == "" || block.Plan.Steps[1].EnvFrom != block.Plan.Steps[0].OperationID {
			t.Errorf("%s environment dependency: %+v", dialect, block.Plan)
		}
	}
	a := analyzeShell("echo $(cat file | grep foo) & echo data | cat < other", "bash")
	steps := a.DescribeBlock(&agent.ExecutionBlock{}).Plan.Steps
	if len(steps) != 5 || !steps[2].Nested || !steps[2].Background || steps[2].InputID != steps[1].OperationID || steps[4].InputID != "" || steps[4].Stage != 2 || steps[4].Background {
		t.Fatalf("unexpected dependencies: %+v", steps)
	}
	long := strings.Repeat("echo ok; ", 30) + "rm -rf generated; pwd"
	a = analyzeShell(long, "bash")
	block := a.DescribeBlock(shellGuard(a).ExecutionBlock)
	plan := block.Plan
	if plan.Total != 32 || !plan.Truncated || len(plan.Steps) != maxShellEvidence || plan.Segment != 31 || plan.Steps[len(plan.Steps)-2].OperationID != block.OperationID || long[block.Start:block.End] != "rm -rf generated" {
		t.Fatalf("lost late blocker: %+v", plan)
	}
}

func TestShellUnattendedContinuation(t *testing.T) {
	for _, source := range []RuntimeSource{SourceCLI, SourceCron, SourceWeChat, SourceFeishu, SourceUnknown} {
		t.Run(string(source), func(t *testing.T) {
			shared, _ := nativeTitleRuntime(t)
			shared.Source = source
			schema := tools.NewRegistry("", nil)
			schema.Register(tools.NewBashTool(schema))
			stub := &replayBash{definition: schema.ModeTools(ModeAgent)[0]}
			registry := tools.NewRegistry(t.TempDir(), reviewTestSandbox{})
			registry.Register(stub)
			mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "replay"}}}
			const unsafe = "go test ./... && rm -rf generated && echo done"
			for _, call := range []struct{ id, command string }{{"blocked", unsafe}, {"safe", "go test ./..."}} {
				args, _ := json.Marshal(map[string]string{"command": call.command})
				mock.responses = append(mock.responses, []provider.StreamEvent{
					{Type: provider.StreamStart},
					{Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: call.id, Name: "bash", Arguments: args}},
					{Type: provider.StreamDone, StopReason: "toolUse"},
				})
			}
			mock.responses = append(mock.responses, []provider.StreamEvent{{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "Verified"}, {Type: provider.StreamDone, StopReason: "stop"}})
			lead, err := shared.BuildTransientAgent(registry, AgentBuildOptions{Provider: mock, Model: mock.models[0], Settings: config.DefaultSettings(), Mode: ModeYolo, MinimalContext: true, MaxIterations: 4})
			if err != nil {
				t.Fatal(err)
			}
			var ends []string
			var finished int
			var block *agent.ExecutionBlock
			for event := range lead.Run(t.Context(), "Run local tests only.") {
				switch event.Type {
				case agent.EventToolApprovalRequest:
					lead.HandleApprovalResponse(event.ApprovalID, false)
					t.Error("unexpected approval request")
				case agent.EventToolExecutionEnd:
					ends = append(ends, event.ToolCallID)
					if event.ToolCallID == "blocked" {
						block = event.ExecutionBlock
					} else if event.ExecutionBlock != nil || event.ToolError != nil {
						t.Error("unexpected failure of independent work")
					}
				case agent.EventRunFinished:
					if event.Status.IsSuccessful() {
						finished++
					}
				}
			}
			if finished != 1 || !slices.Equal(ends, []string{"blocked", "safe"}) || !slices.Equal(stub.commands, []string{"go test ./..."}) || mock.callCount() != 3 {
				t.Fatalf("finished=%d ends=%v simulated executions=%v", finished, ends, stub.commands)
			}
			if block == nil || block.Executed || block.Plan == nil || block.Plan.Segment != 2 || unsafe[block.Start:block.End] != "rm -rf generated" || block.Plan.Steps[2].ConditionOn != block.OperationID {
				t.Fatalf("missing blocked operation: %+v", block)
			}
			msgs := mock.request(1).Messages
			var result provider.Message
			for _, msg := range msgs {
				if msg.Role == "toolResult" && msg.ToolCallID == "blocked" {
					result = msg
				}
			}
			text := result.Content
			if text == "" && len(result.Contents) == 1 {
				text = result.Contents[0].Text
			}
			_, data, ok := strings.Cut(text, "[execution_block] ")
			var feedback agent.ExecutionBlock
			if !ok || !strings.Contains(text, "No step ran") || json.Unmarshal([]byte(data), &feedback) != nil || !reflect.DeepEqual(block, &feedback) || !reflect.DeepEqual(block, agent.RecordedExecutionBlock(result)) {
				t.Fatalf("missing or mismatched provider feedback: id=%q rich=%d bytes=%d metadata=%d", result.ToolCallID, len(result.Contents), len(result.Content), len(result.ExecutionBlock))
			}
		})
	}
}

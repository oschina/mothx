package agentruntime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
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
		`{"verdict":"allow","reasonCode":"within_intent","summary":"Requested file"}`,
		`{"verdict":"deny","reasonCode":"outside_intent","summary":"Different content"}`,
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
		for event := range lead.ExecuteBackgroundToolCall(t.Context(), call, "run") {
			if event.Type != agent.EventToolApprovalRequest {
				continue
			}
			count++
			_, _, _, input, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
			if !eligible || input.Tool != "path_access" || input.Operation != path || !strings.Contains(input.Grant, "write") || !strings.Contains(input.ChangeSummary, content) || event.ApprovalArgs["content"] != nil {
				t.Fatalf("incorrect external review: %+v", input)
			}
			approved, err := sessionRuntime.ReviewUnattendedApproval(t.Context(), lead, "run", event)
			lead.HandleApprovalResponse(event.ApprovalID, approved)
			if err != nil || approved != (content == "hello") {
				t.Fatalf("approved=%t error=%v", approved, err)
			}
		}
		data, err := os.ReadFile(path)
		if count != 1 || err != nil || string(data) != "hello" {
			t.Fatalf("approvals=%d content=%q err=%v", count, data, err)
		}
		if _, err := sessionRuntime.Registry.ResolvePath(path); err == nil {
			t.Fatal("external file added to workspace")
		}
	}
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
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = false
	lead, err := sessionRuntime.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lead.BuildBackgroundChatParams("run", provider.NewUserMessage("Write result in "+directory)); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id, command string
		approvals   int
	}{
		{"sync", "printf hello > result", 1},
		{"background", "printf other > result &", 0},
		{"git", "git add result", 0},
	} {
		args, _ := json.Marshal(map[string]string{"workDir": directory, "command": test.command})
		call := provider.ToolCallBlock{ID: test.id, Name: "bash", Arguments: args}
		count := 0
		var output string
		for event := range lead.ExecuteBackgroundToolCall(t.Context(), call, "run") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				count++
				if event.ApprovalTool != "path_access" || event.ApprovalArgs["workDir"] != directory || event.ApprovalArgs["command"] != test.command {
					t.Fatalf("wrong command grant: %+v", event.ApprovalArgs)
				}
				lead.HandleApprovalResponse(event.ApprovalID, true)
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
	}
}

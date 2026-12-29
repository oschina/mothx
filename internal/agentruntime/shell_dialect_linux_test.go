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

func TestInstalledShellDialects(t *testing.T) {
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		t.Setenv(key, "")
	}
	if _, err := sandbox.NewManager(t.TempDir()).GetForLevel(sandbox.LevelStandard); err != nil {
		t.Skip(err)
	}
	for _, tc := range []struct{ binary, dialect, read string }{
		{"pwsh", "powershell", "Get-Content -LiteralPath './fixture.txt'"},
		{"fish", "fish", "cat ./fixture.txt"},
		{"ksh", "ksh", "cat ./fixture.txt"},
	} {
		t.Run(tc.binary, func(t *testing.T) {
			path, err := exec.LookPath(tc.binary)
			if err != nil {
				t.Skip(err)
			}
			t.Setenv("SHELL", path)
			t.Setenv("MOTHX_DIR", t.TempDir())
			current, _ := nativeTitleRuntime(t)
			current.Registry.RegisterDefaults()
			if err := os.WriteFile(filepath.Join(current.WorkDir, "fixture.txt"), []byte("fixture-value\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(current.WorkDir, "项目 说明.txt"), []byte("quoted-path\n"), 0600); err != nil {
				t.Fatal(err)
			}
			mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
			lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings()})
			if err != nil {
				t.Fatal(err)
			}
			if sb, err := lead.RunSandbox(); err != nil || sb == nil || sb.Level() != sandbox.LevelStandard {
				t.Fatalf("expected standard sandbox: %v", err)
			}
			for _, sample := range []struct{ id, command, output, code string }{
				{"read", tc.read, "fixture-value", "0"},
				{"quoted", "cat '项目 说明.txt'", "quoted-path", "0"},
				{"chain", "echo first && echo second", "first\nsecond", "0"},
				{"short", "cat missing-file && echo skipped", "(no output)", "1"},
			} {
				args, _ := json.Marshal(map[string]string{"command": sample.command})
				call := provider.ToolCallBlock{ID: sample.id, Name: "bash", Arguments: args}
				var starts, ends int
				for event := range lead.ExecuteBackgroundToolCall(t.Context(), call, "run") {
					switch event.Type {
					case agent.EventToolApprovalRequest:
						lead.HandleApprovalResponse(event.ApprovalID, false)
						t.Errorf("%s requested approval", sample.id)
					case agent.EventToolExecutionStart:
						starts++
						if event.Shell == nil || event.Shell.Dialect != tc.dialect {
							t.Errorf("unexpected dialect: %+v", event.Shell)
						}
					case agent.EventToolExecutionEnd:
						ends++
						if event.ExecutionBlock != nil || !strings.Contains(event.ToolResult, "[stdout]\n"+sample.output) || !strings.Contains(event.ToolResult, "[exit_code]\n"+sample.code) {
							t.Errorf("%s: %s", sample.id, event.ToolResult)
						}
					}
				}
				if starts != 1 || ends != 1 {
					t.Errorf("%s: starts=%d ends=%d", sample.id, starts, ends)
				}
			}
		})
	}
}

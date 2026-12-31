package agentruntime

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-tui/ansi"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
)

func TestInstalledShellDialects(t *testing.T) {
	testInstalledShellDialects(t, "", "")
}

func TestExecServerShellDialects(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted local Runner")
	}
	t.Run("on-demand", func(t *testing.T) { testInstalledShellDialects(t, binary, "") })
	t.Run("resident", func(t *testing.T) { testInstalledShellDialects(t, binary, "1") })
}

func testInstalledShellDialects(t *testing.T, server, resident string) {
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		t.Setenv(key, "")
	}
	t.Setenv("MOTHX_EXEC_SERVER", server)
	t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", resident)
	if _, err := sandbox.NewManager(t.TempDir()).GetForLevel(sandbox.LevelStandard); err != nil {
		t.Skip(err)
	}
	for _, tc := range []struct{ binary, dialect, read string }{
		{"bash", "bash", "cat ./fixture.txt"},
		{"sh", "sh", "cat ./fixture.txt"},
		{"ash", "ash", "cat ./fixture.txt"},
		{"zsh", "zsh", "cat ./fixture.txt"},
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
			if err := os.Mkdir(filepath.Join(current.WorkDir, "src"), 0700); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"match.go", "excluded.txt"} {
				if err := os.WriteFile(filepath.Join(current.WorkDir, "src", name), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
			lead, err := current.BuildAgent(AgentBuildOptions{Provider: mock, Model: mock.models[0], Mode: ModeAgent, Settings: config.DefaultSettings()})
			if err != nil {
				t.Fatal(err)
			}
			if sb, err := lead.RunSandbox(); err != nil || sb == nil || sb.Level() != sandbox.LevelStandard || sandbox.Hosted(sb) != (server != "") {
				t.Fatalf("expected standard sandbox: %v", err)
			}
			ctx := sandbox.ContextWithRunTasks(t.Context(), "dialect-test")
			// Runner v0.0.5 accepts only these system paths. Check every other
			// interpreter is rejected without falling back to the local shell.
			if server != "" {
				switch path {
				case "/bin/bash", "/bin/sh", "/bin/zsh", "/usr/bin/bash", "/usr/bin/sh", "/usr/bin/zsh":
				default:
					call := provider.ToolCallBlock{ID: "unsupported", Name: "bash", Arguments: json.RawMessage(`{"command":"echo saved > marker.txt"}`)}
					var rejected bool
					for event := range lead.ExecuteBackgroundToolCall(ctx, call, "run") {
						switch event.Type {
						case agent.EventToolApprovalRequest:
							lead.HandleApprovalResponse(event.ApprovalID, false)
						case agent.EventToolExecutionEnd:
							rejected = event.ToolError != nil && strings.Contains(event.ToolResult, "compatible bound handshake") && strings.Contains(event.ToolResult, `"reason":"backend-unavailable"`)
						}
					}
					if _, err := os.Stat(filepath.Join(current.WorkDir, "marker.txt")); !rejected || !os.IsNotExist(err) {
						t.Fatal("expected a hosted policy rejection before any write")
					}
					t.Logf("%s rejected by hosted policy, no fallback", tc.binary)
					return
				}
			}
			type sample struct{ id, command, output, code string }
			samples := []sample{
				{"read", tc.read, "fixture-value", "0"},
				{"quoted", "cat '项目 说明.txt'", "quoted-path", "0"},
				{"chain", "echo first && echo second", "first\nsecond", "0"},
				{"short", "cat missing-file && echo skipped", "(no output)", "1"},
				{"redirect", "echo saved > '测试 结果.log'", "(no output)", "0"},
			}
			if tc.binary == "bash" && server == "" {
				if _, err := exec.LookPath("python3"); err == nil {
					outside := filepath.Join(t.TempDir(), "outside.txt")
					command := fmt.Sprintf("python3 - <<'PY'\n"+
						"from pathlib import Path\n"+
						"p = Path('edited.txt')\n"+
						"p.write_text('edited')\n"+
						"try:\n    Path(%q).write_text('outside')\n"+
						"except OSError:\n    print(p.read_text())\nPY", outside)
					samples = append(samples, sample{"python-edit", command, "edited", "0"})
					t.Cleanup(func() {
						if _, err := os.Stat(outside); !os.IsNotExist(err) {
							t.Errorf("sandbox allowed external write or stat failed: %v", err)
						}
					})
				}
			}
			if tc.dialect == "powershell" {
				samples = append(samples,
					sample{"text", "Get-Content fixture.txt | Select-String fixture", "fixture-value", "0"},
					sample{"listing", "Set-Location src && Get-ChildItem -Name", "match.go", "0"},
					sample{"object", psObjectFilter + "Select-Object Name", "match.go", "0"})
			} else {
				samples = append(samples,
					sample{"text", "cat fixture.txt | grep fixture", "fixture-value", "0"},
					sample{"listing", "cd src && ls", "match.go", "0"})
			}
			for _, sample := range samples {
				t.Logf("%s: %s", tc.binary, sample.id)
				args, _ := json.Marshal(map[string]string{"command": sample.command})
				call := provider.ToolCallBlock{ID: sample.id, Name: "bash", Arguments: args}
				var starts, ends int
				for event := range lead.ExecuteBackgroundToolCall(ctx, call, "run") {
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
						_, output, found := strings.Cut(event.ToolResult, "[stdout]\n")
						output, _, _ = strings.Cut(output, "[stderr]\n")
						matches := strings.HasPrefix(output, sample.output)
						if sample.id == "text" || sample.id == "object" {
							// PowerShell highlights matches and formats objects as tables.
							output = strings.TrimSpace(ansi.Strip(output))
							matches = strings.HasSuffix(output, sample.output) && !strings.Contains(output, "excluded.txt")
						}
						if sample.id == "listing" {
							matches = strings.Contains(output, sample.output) && strings.Contains(output, "excluded.txt") && !strings.Contains(output, "fixture.txt")
						}
						if event.ExecutionBlock != nil || !found || !matches || !strings.Contains(event.ToolResult, "[exit_code]\n"+sample.code) {
							t.Errorf("%s: %s", sample.id, event.ToolResult)
						}
					}
				}
				if starts != 1 || ends != 1 {
					t.Errorf("%s: starts=%d ends=%d", sample.id, starts, ends)
				}
				if sample.id == "redirect" {
					data, err := os.ReadFile(filepath.Join(current.WorkDir, "测试 结果.log"))
					if err != nil || strings.TrimSpace(string(data)) != "saved" {
						t.Errorf("redirect: %q, %v", data, err)
					}
				}
			}
		})
	}
}

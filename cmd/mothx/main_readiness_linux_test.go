package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
	"github.com/startvibecoding/mothx-runner/runner"
)

func TestManagedReadinessCLI(test *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		test.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted v0.0.5+ executable")
	}
	home, workspace := test.TempDir(), test.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		test.Fatal(err)
	}
	installed := filepath.Join(home, "mothx")
	source, err := os.Open(binary)
	if err != nil {
		test.Fatal(err)
	}
	defer source.Close()
	file, err := os.OpenFile(installed, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		test.Fatal(err)
	}
	_, err = io.Copy(file, source)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		test.Fatalf("install: %v %v", err, closeErr)
	}
	test.Setenv("MOTHX_EXEC_SERVER", installed)
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("HOME", home)
	test.Setenv("SHELL", "/bin/sh")
	for _, key := range []string{"MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		test.Setenv(key, "")
	}
	settings := config.DefaultSettings()
	settings.SessionDir = test.TempDir()
	settings.SkillsDir = test.TempDir()
	settings.ContextFiles.Enabled = false
	manager, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: workspace, SessionDir: settings.SessionDir})
	if err != nil {
		test.Fatal(err)
	}
	mock := &printReviewProvider{MockProvider: provider.NewMockProvider("mock", []*provider.Model{{ID: "model", ContextWindow: 128000}}, nil)}
	setup := func(scope string, wantError bool) runtimeSetup {
		test.Helper()
		result, err := setupAgentRuntime(test.Context(), mock, "mock", mock.Models()[0], settings, runOptions{print: true, serviceReadiness: scope}, manager, manager.GetHeader().ID, workspace)
		if err == nil {
			test.Cleanup(result.cleanup)
		}
		if (err != nil) != wantError {
			test.Fatalf("scope %q wantError=%v: %v", scope, wantError, err)
		}
		return result
	}
	const scope = "builder:docker,podman"
	setup(scope, true)
	socket := filepath.Join(home, "ping.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		test.Fatal(err)
	}
	var probes atomic.Int32
	service := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		probes.Add(1)
		if request.Method != "GET" || request.RequestURI != "/_ping" {
			test.Error("unexpected service request")
		}
		_, _ = io.WriteString(writer, "OK")
	})}
	go service.Serve(listener)
	test.Cleanup(func() { _ = service.Close() })
	profile := installed + ".readiness.json"
	legacy := fmt.Sprintf(`{"version":1,"docker":{"socket":%q,"uid":%d,"pid":%d,"instance":%q}}`, socket, os.Geteuid(), os.Getpid(), strings.Repeat("a", 64))
	if err := os.WriteFile(profile, []byte(legacy), 0600); err != nil {
		test.Fatal(err)
	}
	if _, err := runner.LoadExecReadiness(profile, workspace); err != nil {
		test.Fatal(err)
	}
	setup(scope, true)
	if err := os.Remove(profile); err != nil {
		test.Fatal(err)
	}
	publishReadinessFixture := func() *runner.ReadinessPublication {
		test.Helper()
		publication, err := runner.PublishExecReadiness(profile, workspace, runner.ReadinessServices{Docker: &runner.ReadinessService{Socket: socket, UID: uint32(os.Geteuid()), PID: int32(os.Getpid())}})
		if err != nil {
			test.Fatal(err)
		}
		test.Cleanup(func() {
			if err := publication.Revoke(); err != nil {
				test.Error(err)
			}
		})
		return publication
	}
	publication := publishReadinessFixture()
	if err := os.Chmod(home, 0770); err != nil {
		test.Fatal(err)
	}
	setup(scope, true)
	if err := os.Chmod(home, 0700); err != nil {
		test.Fatal(err)
	}
	if _, exists := setup("", false).runtime.Registry.Get(tools.ReadinessToolName); exists {
		test.Fatal("registered without opt-in")
	}
	setup("builder:podman", true)
	for _, mode := range []string{"yolo", "plan", "os"} {
		if result, err := setupAgentRuntime(test.Context(), mock, "mock", mock.Models()[0], settings, runOptions{mode: mode, serviceReadiness: scope}, nil, "", workspace); err == nil {
			result.cleanup()
			test.Fatalf("accepted readiness in %s mode", mode)
		}
	}
	for _, key := range []string{"MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET"} {
		test.Setenv(key, "1")
		setup(scope, true)
		test.Setenv(key, "")
	}
	interactive, err := setupAgentRuntime(test.Context(), mock, "mock", mock.Models()[0], settings, runOptions{serviceReadiness: scope}, nil, "", workspace)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(interactive.cleanup)
	if err := interactive.runtime.BindSession(manager, agentruntime.SourceTUI); err != nil {
		test.Fatal(err)
	}
	lead, err := interactive.runtime.BuildAgent(agentruntime.AgentBuildOptions{Mode: "agent", Settings: settings, Provider: mock, Model: mock.Models()[0]})
	if err != nil {
		test.Fatal(err)
	}
	chat, err := lead.BuildBackgroundChatParams("turn", provider.NewUserMessage("Is Docker ready on builder?"))
	if err != nil || !slices.ContainsFunc(chat.Tools, func(tool provider.ToolDefinition) bool { return tool.Name == tools.ReadinessToolName }) {
		test.Fatalf("missing readiness after lazy session creation: %v", err)
	}
	other, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: workspace, SessionDir: settings.SessionDir})
	if err != nil {
		test.Fatal(err)
	}
	if err := interactive.runtime.BindSession(other, agentruntime.SourceTUI); err != nil {
		test.Fatal(err)
	}
	if _, exists := interactive.runtime.Registry.Get(tools.ReadinessToolName); exists || probes.Load() != 0 {
		test.Fatal("readiness survived a session switch or contacted the service")
	}
	active := setup(scope, false)
	for _, step := range []struct {
		name        string
		wantQueries int32
	}{
		{"deny", 0}, {"allow", 1}, {"rotate", 1}, {"stale", 1}, {"renew", 2},
	} {
		if step.name == "renew" {
			active = setup(scope, false)
		}
		before := probes.Load()
		mock.calls = 0
		mock.first = func(params provider.ChatParams) *provider.ToolCallBlock {
			found := false
			for _, tool := range params.Tools {
				if tool.Name == tools.ReadinessToolName {
					found = true
					if !strings.Contains(string(tool.Parameters), `["docker"]`) || strings.Contains(tool.Description, home) {
						test.Error("unexpected readiness scope")
					}
				}
			}
			if found != (step.name != "stale") {
				test.Errorf("%s: readiness advertised=%v", step.name, found)
			}
			if !found {
				return nil
			}
			return &provider.ToolCallBlock{ID: step.name, Name: tools.ReadinessToolName, Arguments: []byte(`{"service":"docker"}`)}
		}
		mock.verdict = `{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested"}`
		if step.name == "deny" {
			mock.verdict = `{"risk":"high","authorization":"low","restriction":"unclear_scope","summary":"Unclear"}`
		}
		mock.review = func() {
			if probes.Load() != before {
				test.Error("probe before approval")
			}
			if step.name == "rotate" {
				if err := publication.Revoke(); err != nil {
					test.Error(err)
				}
				publication = publishReadinessFixture()
			}
		}
		if err := runPrint([]string{"Check Docker readiness on builder"}, mock, "mock", mock.Models()[0], "agent", provider.ThinkingOff, settings, active.runtime.Registry, manager, "", "", false, false, false, active.agentManager, active.runtime); err != nil {
			test.Fatal(err)
		}
		if probes.Load() != step.wantQueries || step.name != "stale" && mock.calls != 3 {
			test.Fatalf("%s: calls=%d probes=%d", step.name, mock.calls, probes.Load())
		}
	}
	if err := active.runtime.UnbindSession(); err != nil {
		test.Fatal(err)
	}
	if _, exists := active.runtime.Registry.Get(tools.ReadinessToolName); exists {
		test.Fatal("readiness survived unbind")
	}
}

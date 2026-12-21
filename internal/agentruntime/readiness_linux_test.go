package agentruntime

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

type readinessPublisherFixture struct {
	revoke func()
	crash  func()
}

func publishReadinessFixture(test *testing.T, home, workspace string) readinessPublisherFixture {
	test.Helper()
	path := filepath.Join(home, "target.json")
	publisher := os.Getenv("MOTHX_TEST_READINESS_PUBLISHER")
	var fixture readinessPublisherFixture
	if publisher == "" {
		var instance [32]byte
		rand.Read(instance[:])
		data := fmt.Sprintf(`{"version":1,"docker":{"socket":%q,"uid":%d,"pid":%d,"instance":%q}}`, filepath.Join(home, "ping.sock"), os.Geteuid(), os.Getpid(), hex.EncodeToString(instance[:]))
		if err := config.WritePrivateFileAtomic(path, []byte(data)); err != nil {
			test.Fatal(err)
		}
		fixture.revoke = func() {
			if err := os.Remove(path); err != nil {
				test.Error(err)
			}
		}
	} else {
		command := exec.Command(publisher, home, workspace)
		input, err := command.StdinPipe()
		if err != nil {
			test.Fatal(err)
		}
		output, err := command.StdoutPipe()
		if err != nil {
			test.Fatal(err)
		}
		if err := command.Start(); err != nil {
			test.Fatal(err)
		}
		timer := time.AfterFunc(30*time.Second, func() { _ = command.Process.Kill() })
		crashed := false
		fixture.revoke = sync.OnceFunc(func() {
			defer timer.Stop()
			_ = input.Close()
			if err := command.Wait(); (err != nil) != crashed {
				test.Errorf("publisher: %v", err)
			}
		})
		fixture.crash = func() {
			if err := command.Process.Kill(); err != nil {
				test.Fatal(err)
			}
			crashed = true
			fixture.revoke()
		}
		test.Cleanup(fixture.revoke)
		if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "published\n" {
			test.Fatalf("publish: %q %v", line, err)
		}
	}
	return fixture
}

func TestServiceReadinessHosted(test *testing.T) {
	binary := os.Getenv("MOTHX_TEST_READINESS_SERVER")
	if binary == "" {
		test.Skip("requires testdata/readiness built with Runner SDK v0.0.4 or newer")
	}
	home := test.TempDir()
	if err := os.Chmod(home, 0700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("HOME", home)
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("SHELL", "/bin/sh")
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		test.Setenv(key, "")
	}
	var requests atomic.Int32
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if request.Method != "GET" || request.RequestURI != "/_ping" || request.Host != "localhost" || !request.Close || request.ContentLength != 0 {
			test.Error("unexpected readiness request")
		}
		mode, err := os.ReadFile(filepath.Join(home, "probe-mode"))
		if err != nil {
			test.Error(err)
			return
		}
		switch string(mode) {
		case "timeout":
			<-request.Context().Done()
		case "oversized":
			_, _ = io.WriteString(writer, strings.Repeat("private", 16))
		default:
			_, _ = io.WriteString(writer, "OK")
		}
	})
	startService := func() *http.Server {
		test.Helper()
		listener, err := net.Listen("unix", filepath.Join(home, "ping.sock"))
		if err != nil {
			test.Fatal(err)
		}
		server := &http.Server{Handler: handler}
		go server.Serve(listener)
		test.Cleanup(func() { _ = server.Close() })
		return server
	}
	server := startService()
	current, _ := nativeTitleRuntime(test)
	workspace := current.Registry.GetWorkDir()
	publication := publishReadinessFixture(test, home, workspace)
	loadIdentity := func() string {
		test.Helper()
		identity, err := exec.CommandContext(test.Context(), binary, "identity", workspace).Output()
		if err != nil {
			test.Fatal(err)
		}
		return string(identity)
	}
	setMode := func(mode string) {
		test.Helper()
		if err := os.WriteFile(filepath.Join(home, "probe-mode"), []byte(mode), 0600); err != nil {
			test.Fatal(err)
		}
	}
	calls := func(want int) {
		test.Helper()
		if got := int(requests.Load()); got != want {
			test.Fatalf("want %d probes, got %d", want, got)
		}
	}
	settings := config.DefaultSettings()
	manager := sandbox.NewManagerWithOptions(current.Registry.GetWorkDir(), settings.Sandbox.Options())
	backend, err := manager.GetForLevel(sandbox.LevelStandard)
	if err != nil {
		test.Fatal(err)
	}
	host, err := sandbox.WithExecServer(backend, binary, nil)
	if err != nil {
		test.Fatal(err)
	}
	target := loadIdentity()
	if legacy := os.Getenv("MOTHX_TEST_READINESS_LEGACY_SERVER"); legacy != "" && publication.crash != nil {
		command := exec.CommandContext(test.Context(), legacy, "identity", workspace)
		if output, err := command.Output(); err == nil || command.ProcessState == nil || command.ProcessState.ExitCode() != 2 || len(output) != 0 {
			test.Fatal("legacy server did not reject the managed profile")
		}
	}
	for _, mode := range []string{"changed", "disabled"} {
		setMode(mode)
		if _, err := sandbox.WithLocalReadiness(test.Context(), host, target); err == nil {
			test.Fatalf("accepted %s", mode)
		}
	}
	setMode("ready")
	endpoint, err := sandbox.WithLocalReadiness(test.Context(), host, target)
	if err != nil {
		test.Fatal(err)
	}
	caps := sandbox.Capabilities(endpoint)
	if !slices.Equal(caps.Services.Queries, []string{"docker.readiness.v1"}) || caps.HostIdentity == sandbox.Capabilities(host).HostIdentity || len(sandbox.Capabilities(host).Services.Queries) != 0 {
		test.Fatal("unexpected capabilities")
	}
	calls(0)
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for _, response := range []string{`{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Not requested"}`, `{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested check"}`} {
		mock.responses = append(mock.responses, []provider.StreamEvent{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response)}}, {Type: provider.StreamDone, StopReason: "toolUse"}})
	}
	options := AgentBuildOptions{ID: "lead", RunID: "query-run", Mode: ModeAgent, Provider: mock, Model: mock.models[0], Settings: settings}
	lead, runCtx := beginReadinessRun(test, current, endpoint, options)
	count := 0
	for _, step := range []struct {
		id, mode               string
		review, probe, success bool
	}{
		{"manual-deny", "ready", true, false, false},
		{"ai-deny", "ready", true, false, false},
		{"changed", "changed", true, false, false},
		{"expanded", "expanded", true, false, false},
		{"manual-allow", "ready", true, true, true},
		{"ai-allow", "ready", true, true, true},
		{"oversized", "oversized", true, true, false},
		{"timeout", "timeout", true, true, false},
		{"timeout", "ready", false, false, false},
		{"disconnect", "disconnect", true, true, false},
		{"disconnect", "ready", false, false, false},
		{"fresh", "ready", true, true, true},
		{"restart", "restart", true, false, false},
		{"restart", "rebind", false, false, false},
		{"after-deny", "ready", true, false, false},
		{"after-allow", "ready", true, true, true},
		{"replace", "replace", true, false, false},
		{"replace", "rebind", false, false, false},
		{"replacement-deny", "ready", true, false, false},
		{"replacement-allow", "ready", true, true, true},
		{"crash", "crash", true, false, false},
		{"crash", "rebind", false, false, false},
		{"crash-deny", "ready", true, false, false},
		{"crash-allow", "ready", true, true, true},
	} {
		if strings.HasPrefix(step.id, "crash") && publication.crash == nil {
			continue
		}
		beforeRestart := lead.ApprovalPolicyDigest()
		if step.mode == "rebind" {
			if step.id == "crash" {
				publisher := os.Getenv("MOTHX_TEST_READINESS_PUBLISHER")
				if err := exec.CommandContext(runCtx, publisher, "cleanup", home, workspace).Run(); err != nil {
					test.Fatal(err)
				}
				publication = publishReadinessFixture(test, home, workspace)
			}
			fresh := loadIdentity()
			if fresh == target {
				test.Fatal("restart reused the previous target")
			}
			if _, err := sandbox.WithLocalReadiness(test.Context(), host, target); err == nil {
				test.Fatal("accepted stale target")
			}
			replacement, err := sandbox.WithLocalReadiness(test.Context(), host, fresh)
			if err != nil {
				test.Fatal(err)
			}
			current.Registry.SetSandbox(replacement)
			target = fresh
			current.Registry.Register(&tools.ReadinessTool{Target: "builder", HostIdentity: sandbox.Capabilities(replacement).HostIdentity, Docker: true, Podman: true})
		}
		if !step.review {
			lead, err = current.BuildAgent(options)
			if err != nil {
				test.Fatal(err)
			}
			if step.mode == "rebind" && (lead.ApprovalPolicyDigest() == "" || lead.ApprovalPolicyDigest() == beforeRestart) {
				test.Fatal("approval policy did not rotate")
			}
		}
		call := provider.ToolCallBlock{ID: step.id, Name: tools.ReadinessToolName, Arguments: json.RawMessage(`{"service":"docker"}`)}
		reviewed, ended := false, false
		for event := range lead.ExecuteBackgroundToolCall(runCtx, call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				calls(count)
				if reviewed || !step.review {
					test.Fatalf("%s: unexpected review", step.id)
				}
				reviewed = true
				setMode(step.mode)
				if step.mode == "crash" {
					publication.crash()
					if _, err := os.Lstat(filepath.Join(home, "target.json")); err != nil {
						test.Fatal("missing crash residue")
					}
					if _, err := sandbox.WithLocalReadiness(test.Context(), host, target); err == nil {
						test.Fatal("abandoned target accepted")
					}
					calls(count)
				}
				if step.mode == "restart" || step.mode == "replace" {
					publication.revoke()
					if _, err := os.Lstat(filepath.Join(home, "target.json")); !os.IsNotExist(err) {
						test.Fatal("old configuration not revoked")
					}
					if _, err := sandbox.WithLocalReadiness(test.Context(), host, target); err == nil {
						test.Fatal("handshake accepted during revocation")
					}
					calls(count)
					if step.mode == "replace" {
						if err := server.Close(); err != nil {
							test.Fatal(err)
						}
						server = startService()
					}
					publication = publishReadinessFixture(test, home, workspace)
				}
				if strings.HasPrefix(step.id, "ai-") {
					allowed, err := current.ReviewUnattendedApproval(runCtx, lead, "query-run", event)
					if err != nil || allowed != step.success {
						test.Fatalf("%s: approved=%v err=%v", step.id, allowed, err)
					}
					lead.HandleApprovalResponse(event.ApprovalID, allowed)
					continue
				}
				decision := DecisionRequest{ID: event.ApprovalID, SessionID: current.ID, RunID: "query-run", Kind: DecisionApproval}
				decision = decision.WithApprovalTarget(step.id, event.ApprovalTool, event.ApprovalArgs, time.Now().Add(time.Minute))
				if err := current.Decisions.Register(decision); err != nil {
					test.Fatal(err)
				}
				if err := current.Decisions.Bind(decision.ID, func(value string) error {
					lead.HandleApprovalResponse(decision.ID, value == "approve_once")
					return nil
				}); err != nil {
					test.Fatal(err)
				}
				value := "approve_once"
				if strings.HasSuffix(step.id, "-deny") {
					value = "deny_once"
				}
				if _, err := current.Decisions.Resolve(DecisionResolution{ID: decision.ID, Kind: DecisionApproval, Value: value}); err != nil {
					test.Fatal(err)
				}
			case agent.EventToolExecutionEnd:
				ended = true
				if strings.Contains(event.ToolResult, "private") || (event.ToolError == nil) != step.success || step.success && event.ToolResult != `{"target":"builder","status":"ready"}` {
					test.Fatalf("%s: %s %v", step.id, event.ToolResult, event.ToolError)
				}
			}
		}
		if !ended || reviewed != step.review {
			test.Fatalf("%s: ended=%v reviewed=%v", step.id, ended, reviewed)
		}
		if step.probe {
			count++
		}
		calls(count)
	}
	publication.revoke()
}

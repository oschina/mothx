package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

type memoryReadiness struct {
	reviewTestSandbox
	identity string
	queries  []string
	calls    []string
	status   sandbox.ReadinessStatus
	err      error
	wait     bool
}

func (endpoint *memoryReadiness) ExecutionCapabilities() *sandbox.ExecutionCapabilities {
	return &sandbox.ExecutionCapabilities{HostIdentity: endpoint.identity, Target: "local", Services: &sandbox.ServiceCapabilities{Queries: endpoint.queries}}
}

func (endpoint *memoryReadiness) CheckServiceReadiness(ctx context.Context, identity, service string) (sandbox.ReadinessStatus, error) {
	if identity != "host-1" || identity != endpoint.identity || service != "docker" && service != "podman" || !slices.Contains(endpoint.queries, service+".readiness.v1") {
		return "", errors.New("invalid target or service")
	}
	endpoint.calls = append(endpoint.calls, service)
	if endpoint.wait {
		<-ctx.Done()
	}
	return endpoint.status, endpoint.err
}

func TestServiceReadinessPolicy(test *testing.T) {
	endpoint := &memoryReadiness{identity: "host-1", queries: []string{"docker.readiness.v1", "podman.readiness.v2"}}
	registry := tools.NewRegistry(test.TempDir(), endpoint)
	scope := &tools.ReadinessTool{Target: "builder", HostIdentity: "host-1", Docker: true, Podman: true}
	check := func(source RuntimeSource, mode string, backend sandbox.Sandbox, planning, allowed bool) PolicySnapshot {
		test.Helper()
		snapshot, err := PolicyForSource(source, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Registry: registry, Backend: backend, RequestedMode: mode, Planning: planning})
		if err != nil || slices.Contains(snapshot.Tools.Effective, tools.ReadinessToolName) != allowed || slices.Contains(snapshot.Approval.Triggers, tools.ReadinessToolName) != allowed || (snapshot.Tools.Readiness != nil) != allowed {
			test.Fatalf("source=%s mode=%s planning=%v: %+v %v", source, mode, planning, snapshot, err)
		}
		return snapshot
	}
	check(SourceCLI, ModeAgent, endpoint, false, false)
	registry.Register(scope)
	for _, source := range []RuntimeSource{SourceCLI, SourceACP, SourceTUI, SourceWebUI} {
		snapshot := check(source, ModeAgent, endpoint, false, true)
		if !snapshot.Tools.Readiness.Docker || snapshot.Tools.Readiness.Podman || strings.Contains(string(snapshot.Tools.Readiness.Parameters()), "podman") {
			test.Fatal("schema not restricted to supported queries")
		}
	}
	check(SourceCLI, ModeAgent, endpoint, true, false)
	check(SourceCLI, ModeYolo, endpoint, false, false)
	check(SourceCLI, ModePlan, endpoint, false, false)
	check(SourceCron, ModeAgent, endpoint, false, false)
	check(SourceWeChat, ModeAgent, endpoint, false, false)
	check(SourceCLI, ModeAgent, capabilitySandbox{capabilities: *endpoint.ExecutionCapabilities()}, false, false)
	check(SourceCLI, ModeAgent, reviewTestSandbox{}, false, false)
	before := check(SourceCLI, ModeAgent, endpoint, false, true)
	scope.Target = "other"
	after := check(SourceCLI, ModeAgent, endpoint, false, true)
	if before.Tools.Readiness.Target != "builder" || before.Digest == after.Digest || before.Digest != policySnapshotDigest(before) {
		test.Fatal("readiness scope not frozen into policy")
	}
	scope.Target = "https://invalid"
	check(SourceCLI, ModeAgent, endpoint, false, false)
	scope.Target, scope.Docker = "builder", false
	check(SourceCLI, ModeAgent, endpoint, false, false)
	scope.Docker, scope.HostIdentity = true, "host-2"
	check(SourceCLI, ModeAgent, endpoint, false, false)
	if len(endpoint.calls) != 0 {
		test.Fatal("policy resolution probed the endpoint")
	}
}

func readinessRun(test *testing.T, endpoint *memoryReadiness, options AgentBuildOptions) (*SessionRuntime, *agent.Agent) {
	test.Helper()
	current, _ := nativeTitleRuntime(test)
	lead, _ := beginReadinessRun(test, current, endpoint, options)
	return current, lead
}

func beginReadinessRun(test *testing.T, current *SessionRuntime, endpoint sandbox.ReadinessBackend, options AgentBuildOptions) (*agent.Agent, context.Context) {
	test.Helper()
	current.Registry.Register(&tools.ReadinessTool{Target: "builder", HostIdentity: sandbox.Capabilities(endpoint).HostIdentity, Docker: true, Podman: true})
	return beginServiceRun(test, current, endpoint, options, tools.ReadinessToolName, "Is Docker ready on builder?")
}

func beginServiceRun(test *testing.T, current *SessionRuntime, endpoint sandbox.Sandbox, options AgentBuildOptions, name, intent string) (*agent.Agent, context.Context) {
	test.Helper()
	manager := current.Manager
	current.Registry.SetSandbox(endpoint)
	current.SetDecisions(&DecisionService{})
	guard, err := session.AcquireExecutionAdmission(manager.GetSessionDir(), current.ID)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { guard.Release() })
	execution := &ExecutionRuntime{}
	execution.SetRunStore(RunStore{SessionDir: manager.GetSessionDir()})
	execution.SetEventSink(SessionRunEventSink{SessionDir: manager.GetSessionDir()})
	current.SetExecution(execution)
	options.RunID, options.Mode, options.ID = "query-run", ModeAgent, "lead"
	runCtx, err := execution.BeginDurable(test.Context(), DurableRun{ID: options.RunID, SessionID: current.ID, Status: string(RunStateRunning), StartedAt: time.Now()}, RunEvent{EventType: "started", Timestamp: time.Now()})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		if err := execution.FinishDurable(options.RunID, RunStateCompleted, "", RunEvent{EventType: "completed", Timestamp: time.Now()}); err != nil {
			test.Error(err)
		}
	})
	if options.Provider == nil {
		options.Model = &provider.Model{ID: "test"}
		options.Provider = &scriptedTitleProvider{models: []*provider.Model{options.Model}}
	}
	options.ApprovalDecisionLookup = func(string, string, map[string]any) (bool, bool) {
		test.Error("consulted historic decision")
		return true, true
	}
	lead, err := current.BuildAgent(options)
	if err != nil {
		test.Fatal(err)
	}
	chat, err := lead.BuildBackgroundChatParams("turn", provider.NewUserMessage(intent))
	if err != nil || !slices.ContainsFunc(chat.Tools, func(def provider.ToolDefinition) bool { return def.Name == name }) {
		test.Fatalf("tools=%v err=%v", chat.Tools, err)
	}
	return lead, runCtx
}

func TestServiceReadinessManualAndFences(test *testing.T) {
	endpoint := &memoryReadiness{identity: "host-1", queries: []string{"docker.readiness.v1", "podman.readiness.v1"}, status: sandbox.ServiceReady}
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = false
	current, lead := readinessRun(test, endpoint, AgentBuildOptions{Settings: settings, BeforeToolExecute: func(hook agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
		switch hook.ToolCall.ID {
		case "late-change":
			hook.Args.(map[string]any)["service"] = "docker"
		case "late-target":
			endpoint.identity = "replaced"
		}
		return nil
	}})
	const valid = `{"service":"podman"}`
	check := func(id, args string, wantReview, wantCall bool, wantStatus string) {
		test.Helper()
		before := len(endpoint.calls)
		ctx, cancel := context.WithCancel(test.Context())
		defer cancel()
		call := provider.ToolCallBlock{ID: id, Name: tools.ReadinessToolName, Arguments: json.RawMessage(args)}
		var reviewed, ended bool
		for event := range lead.ExecuteBackgroundToolCallOrdered(ctx, call, "turn", id == "recovery", nil) {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				if !wantReview || reviewed || len(endpoint.calls) != before || event.ApprovalArgs["target"] != "builder" || event.ApprovalArgs["service"] != "podman" {
					test.Fatalf("%s: unexpected approval: %+v", id, event.ApprovalArgs)
				}
				reviewed = true
				decision := DecisionRequest{ID: event.ApprovalID, SessionID: current.ID, RunID: "query-run", Kind: DecisionApproval}
				decision = decision.WithApprovalTarget(id, event.ApprovalTool, event.ApprovalArgs, time.Now().Add(time.Minute))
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
				switch id {
				case "deny":
					value = "deny_once"
				case "target":
					endpoint.identity = "replaced"
				case "request":
					event.ApprovalArgs["target"] = "other"
				case "cancel":
					cancel()
				case "policy":
					current.Registry.SetAdditionalDirectories([]string{test.TempDir()})
				}
				if _, err := current.Decisions.Resolve(DecisionResolution{ID: decision.ID, Kind: DecisionApproval, Value: value}); err != nil {
					test.Fatal(err)
				}
			case agent.EventToolExecutionEnd:
				ended = true
				if wantStatus != "" {
					if event.ToolError != nil || event.ToolResult != `{"target":"builder","status":"`+wantStatus+`"}` {
						test.Fatalf("%s: %s %v", id, event.ToolResult, event.ToolError)
					}
				} else if event.ToolError == nil || strings.Contains(event.ToolResult, "private") {
					test.Fatalf("%s: unfiltered result %s", id, event.ToolResult)
				}
			}
		}
		if reviewed != wantReview || !ended && id != "cancel" || wantCall && !slices.Equal(endpoint.calls[before:], []string{"podman"}) || !wantCall && len(endpoint.calls) != before {
			test.Fatalf("%s: reviewed=%v ended=%v calls=%v", id, reviewed, ended, endpoint.calls[before:])
		}
		endpoint.identity = "host-1"
	}
	check("", valid, false, false, "")
	check("extra", `{"service":"podman","url":"http://invalid"}`, false, false, "")
	check("unknown", `{"service":"other"}`, false, false, "")
	check("operation", `{"service":"podman","operation":"list"}`, false, false, "")
	check("recovery", valid, false, false, "")
	for _, id := range []string{"deny", "request", "cancel", "policy", "target", "late-change", "late-target"} {
		check(id, valid, true, false, "")
	}
	check("deny", valid, false, false, "")
	for _, status := range []sandbox.ReadinessStatus{sandbox.ServiceReady, sandbox.ServiceAccessDenied, sandbox.ServiceUnreachable, sandbox.ServiceUnknown} {
		endpoint.status = status
		check(string(status), valid, true, true, string(status))
	}
	check("ready", valid, false, false, "")
	endpoint.status = "private response"
	check("invalid", valid, true, true, "")
	endpoint.err = errors.New("private endpoint detail")
	check("disconnect", valid, true, true, "")
	endpoint.err, endpoint.wait, endpoint.status = nil, true, sandbox.ServiceReady
	check("timeout", valid, true, true, "")
	check("timeout", valid, false, false, "")
}

func TestServiceReadinessDurableClaim(test *testing.T) {
	endpoint := &memoryReadiness{identity: "host-1", queries: []string{"docker.readiness.v1", "podman.readiness.v1"}, status: sandbox.ServiceReady}
	model := &provider.Model{ID: "test"}
	options := AgentBuildOptions{ID: "lead", RunID: "query-run", Mode: ModeAgent, Model: model, Provider: &scriptedTitleProvider{models: []*provider.Model{model}}}
	current, lead := readinessRun(test, endpoint, options)
	for index, service := range []string{"docker", "docker", "podman"} {
		if index > 0 {
			rebuilt, err := current.BuildAgent(options)
			if err != nil {
				test.Fatal(err)
			}
			lead = rebuilt
		}
		args, _ := json.Marshal(map[string]string{"service": service})
		call := provider.ToolCallBlock{ID: "same-call", Name: tools.ReadinessToolName, Arguments: args}
		ended := false
		for event := range lead.ExecuteBackgroundToolCall(test.Context(), call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				if index != 0 {
					test.Error("repeated approval for a claimed call")
				}
				lead.HandleApprovalResponse(event.ApprovalID, true)
			case agent.EventToolExecutionEnd:
				ended = true
				if (event.ToolError == nil) != (index == 0) {
					test.Fatalf("attempt %d: %s %v", index, event.ToolResult, event.ToolError)
				}
			}
		}
		if !ended || !slices.Equal(endpoint.calls, []string{"docker"}) {
			test.Fatalf("attempt %d: ended=%v calls=%v", index, ended, endpoint.calls)
		}
	}
}

func TestServiceReadinessAIReview(test *testing.T) {
	endpoint := &memoryReadiness{identity: "host-1", queries: []string{"docker.readiness.v1"}, status: sandbox.ServiceReady}
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for _, response := range []string{`{"risk":"medium","authorization":"high","restriction":"none","summary":"Requested check"}`, `{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Not requested"}`} {
		mock.responses = append(mock.responses, []provider.StreamEvent{
			{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response)}}, {Type: provider.StreamDone, StopReason: "toolUse"},
		})
	}
	current, lead := readinessRun(test, endpoint, AgentBuildOptions{Provider: mock, Model: mock.models[0], Settings: config.DefaultSettings()})
	for _, callID := range []string{"allow", "deny"} {
		call := provider.ToolCallBlock{ID: callID, Name: tools.ReadinessToolName, Arguments: json.RawMessage(`{"service":"docker"}`)}
		var ended, reviewed bool
		for event := range lead.ExecuteBackgroundToolCall(test.Context(), call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				_, _, _, input, eligible := lead.ApprovalReviewInput(event.ApprovalID, event.ApprovalTool, event.ApprovalArgs)
				if !eligible || input.Operation != "docker readiness on builder (status only)" || input.PolicyDigest == "" || event.ApprovalArgs["toolCallId"] != callID || event.ApprovalArgs["agentId"] != "lead" || event.ApprovalArgs["runId"] != "query-run" {
					test.Fatalf("bad review: %+v %+v", input, event.ApprovalArgs)
				}
				approved, err := current.ReviewUnattendedApproval(test.Context(), lead, "query-run", event)
				lead.HandleApprovalResponse(event.ApprovalID, approved)
				if err != nil || approved != (callID == "allow") || reviewed {
					test.Fatalf("approved=%v error=%v", approved, err)
				}
				reviewed = true
			case agent.EventToolExecutionEnd:
				ended = true
				if callID == "allow" && event.ToolResult != `{"target":"builder","status":"ready"}` || callID == "deny" && event.ToolError == nil {
					test.Fatalf("result: %s %v", event.ToolResult, event.ToolError)
				}
			}
		}
		if !ended || !reviewed || !slices.Equal(endpoint.calls, []string{"docker"}) {
			test.Fatalf("ended=%v reviewed=%v calls=%v", ended, reviewed, endpoint.calls)
		}
	}
	records, err := LoadDecisionRecords(current.Manager.GetSessionDir(), current.ID)
	if err != nil || len(records) != 4 || records[1].Value != "approve_once" || records[3].Value != "deny_once" || !strings.Contains(string(records[1].Payload), "service_readiness_once") {
		test.Fatalf("unexpected review audit: %+v %v", records, err)
	}
}

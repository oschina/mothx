package agentruntime

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

type testContainerBackend struct {
	reviewTestSandbox
	plan  sandbox.ContainerPlan
	calls int
}

func (b *testContainerBackend) ExecutionCapabilities() *sandbox.ExecutionCapabilities {
	return &sandbox.ExecutionCapabilities{HostIdentity: b.plan.HostIdentity, Target: "local", Services: &sandbox.ServiceCapabilities{Operations: []string{"podman.run-test.v1"}}}
}
func (b *testContainerBackend) ContainerPlan() sandbox.ContainerPlan { return b.plan }
func (b *testContainerBackend) RunContainerTest(ctx context.Context, p sandbox.ContainerPlan, key string) (sandbox.ContainerResult, error) {
	if key == "" || p != b.plan || ctx.Err() != nil {
		return sandbox.ContainerResult{}, sandbox.ErrPolicyRejected
	}
	b.calls++
	return sandbox.ContainerResult{CleanupConfirmed: true}, nil
}
func TestContainerPolicy(t *testing.T) {
	root := t.TempDir()
	original := sandbox.ContainerPlan{
		Target: "builder", Engine: "podman", Workspace: root,
		HostIdentity: strings.Repeat("a", 64), ImageID: strings.Repeat("b", 64), Digest: strings.Repeat("c", 64),
		InputSummary: `["test.sh"]`, ArgvJSON: `["./test.sh"]`,
	}
	endpoint := &testContainerBackend{plan: original}
	registry := tools.NewRegistry(root, endpoint)
	check := func(mode string, planning, want bool) {
		t.Helper()
		snapshot, err := PolicyForSource(SourceCLI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Registry: registry, Backend: endpoint, RequestedMode: mode, Planning: planning})
		if err != nil || (snapshot.Tools.Container != nil) != want || slices.Contains(snapshot.Tools.Effective, tools.ContainerTestName) != want || slices.Contains(snapshot.Approval.Triggers, tools.ContainerTestName) != want {
			t.Fatalf("mode=%s planning=%t want=%t err=%v", mode, planning, want, err)
		}
	}
	check(ModeAgent, false, false)
	registry.Register(&tools.ContainerTool{})
	check(ModeAgent, false, true)
	check(ModeAgent, true, false)
	check(ModeYolo, false, false)
	check(ModePlan, false, false)
	endpoint.plan.ArgvJSON = `["test","--pass\u0077ord=example"]`
	check(ModeAgent, false, false)
	endpoint.plan = original
	endpoint.plan.InputSummary = `["credentials.json"]`
	check(ModeAgent, false, false)
	endpoint.plan = original
	caps := endpoint.ExecutionCapabilities()
	caps.Services.Operations = nil
	if registry.ResolveContainer(endpoint, caps) != nil {
		t.Fatal("missing engine capability")
	}
}

func TestContainerApprovalAndFences(t *testing.T) {
	current, _ := nativeTitleRuntime(t)
	original := sandbox.ContainerPlan{Target: "builder", HostIdentity: strings.Repeat("a", 64), ImageID: strings.Repeat("b", 64), Digest: strings.Repeat("c", 64), Workspace: current.Registry.GetWorkDir(), Engine: "podman", InputSummary: `["test.sh"]`, ArgvJSON: `["./test.sh"]`}
	endpoint := &testContainerBackend{plan: original}
	current.Registry.Register(&tools.ContainerTool{})
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for _, response := range []string{`{"risk":"high","authorization":"low","restriction":"requires_explicit","summary":"Unrequested"}`, `{"risk":"medium","authorization":"high","restriction":"none","summary":"Run test"}`} {
		mock.responses = append(mock.responses, []provider.StreamEvent{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "review", Name: reviewToolName, Arguments: json.RawMessage(response)}}, {Type: provider.StreamDone, StopReason: "toolUse"}})
	}
	options := AgentBuildOptions{Provider: mock, Model: mock.models[0], Settings: config.DefaultSettings(), BeforeToolExecute: func(h agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
		if h.ToolCall.ID == "late" {
			endpoint.plan.ImageID = strings.Repeat("e", 64)
		}
		return nil
	}}
	lead, ctx := beginServiceRun(t, current, endpoint, options, tools.ContainerTestName, "Run ./test.sh using Podman on builder")
	for _, step := range []struct {
		id              string
		review, success bool
	}{{"unknown", false, false}, {"recover", false, false}, {"deny", true, false}, {"changed", true, false}, {"late", true, false}, {"allow", true, true}, {"allow", false, false}} {
		endpoint.plan = original
		before := endpoint.calls
		args := map[string]string{"plan": original.Digest}
		if step.id == "unknown" {
			args["command"] = "other"
		}
		data, _ := json.Marshal(args)
		call := provider.ToolCallBlock{ID: step.id, Name: tools.ContainerTestName, Arguments: data}
		reviewed, ended := false, false
		for event := range lead.ExecuteBackgroundToolCallOrdered(ctx, call, "turn", step.id == "recover", nil) {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				if !step.review || reviewed || event.ApprovalArgs["plan"] != original.Digest || event.ApprovalArgs["argv"] != original.ArgvJSON || endpoint.calls != before {
					t.Fatalf("unexpected review %s", step.id)
				}
				reviewed = true
				approved := true
				if step.id == "changed" {
					endpoint.plan.Digest = strings.Repeat("f", 64)
				}
				if step.id == "deny" || step.id == "allow" {
					var err error
					approved, err = current.ReviewUnattendedApproval(ctx, lead, "query-run", event)
					if err != nil || approved != step.success {
						t.Fatalf("%s: %v %v", step.id, approved, err)
					}
				}
				lead.HandleApprovalResponse(event.ApprovalID, approved)
			case agent.EventToolExecutionEnd:
				ended = true
				if (event.ToolError == nil) != step.success {
					t.Fatalf("%s: %v %s", step.id, event.ToolError, event.ToolResult)
				}
			}
		}
		if !ended || reviewed != step.review || (endpoint.calls == before+1) != step.success {
			t.Fatalf("%s: ended=%v review=%v calls=%d", step.id, ended, reviewed, endpoint.calls)
		}
	}
}

type projectTestPlanner struct {
	*testContainerBackend
	image  string
	frozen *testContainerBackend
}

func (p *projectTestPlanner) PrepareClient(context.Context, string, string, string) (sandbox.ContainerBackend, error) {
	return nil, sandbox.ErrPolicyRejected
}

func (p *projectTestPlanner) PrepareContainer(ctx context.Context, image string, argv, inputs []string) (sandbox.ContainerBackend, error) {
	if image == "denied:latest" {
		return nil, sandbox.ErrContainerDenied
	}
	if ctx.Err() != nil || image != p.image || !slices.Equal(argv, []string{"./check"}) || !slices.Equal(inputs, []string{"check"}) {
		return nil, sandbox.ErrPolicyRejected
	}
	plan := p.plan
	plan.ImageRef = image
	plan.ImageID = image
	plan.Digest = strings.Repeat("d", 64)
	plan.ArgvJSON = `["./check"]`
	plan.InputSummary = `["check"]`
	p.frozen = &testContainerBackend{plan: plan}
	return p.frozen, nil
}

func TestContainerProjectApproval(t *testing.T) {
	current, _ := nativeTitleRuntime(t)
	planner := &projectTestPlanner{image: strings.Repeat("b", 64), testContainerBackend: &testContainerBackend{plan: sandbox.ContainerPlan{
		Target: "builder", Engine: "podman", HostIdentity: strings.Repeat("a", 64), Workspace: current.WorkDir,
	}}}
	current.Registry.Register(&tools.ContainerTool{})
	options := AgentBuildOptions{Settings: config.DefaultSettings(), BeforeToolExecute: func(h agent.BeforeToolExecuteContext) *agent.ToolCallBlockResult {
		if h.ToolCall.ID == "changed" {
			h.Args.(map[string]any)["argv"] = []string{"./other"}
		}
		return nil
	}}
	lead, ctx := beginServiceRun(t, current, planner, options, tools.ContainerTestName, "Run ./check using Podman")
	for _, id := range []string{"denied", "unlisted", "changed", "allow"} {
		image := planner.image
		if id == "denied" {
			image = "denied:latest"
		}
		if id == "unlisted" {
			image = strings.Repeat("e", 64)
		}
		args, _ := json.Marshal(map[string]any{"image": image, "argv": []string{"./check"}, "inputs": []string{"check"}})
		call := provider.ToolCallBlock{ID: id, Name: tools.ContainerTestName, Arguments: args}
		reviewed, ended := false, false
		for event := range lead.ExecuteBackgroundToolCall(ctx, call, "turn") {
			switch event.Type {
			case agent.EventToolApprovalRequest:
				if id == "unlisted" || planner.frozen == nil || event.ApprovalArgs["plan"] != planner.frozen.plan.Digest {
					t.Fatalf("unexpected approval for %s", id)
				}
				reviewed = true
				lead.HandleApprovalResponse(event.ApprovalID, true)
			case agent.EventToolExecutionEnd:
				ended = true
				if id == "denied" && !strings.Contains(event.ToolResult, sandbox.ErrContainerDenied.Error()) {
					t.Fatal("missing engine denial")
				}
				if (event.ToolError == nil) != (id == "allow") {
					t.Fatalf("%s: %v", id, event.ToolError)
				}
			}
		}
		if !ended || reviewed != (id == "changed" || id == "allow") || planner.calls != 0 || (planner.frozen != nil && planner.frozen.calls != 0) != (id == "allow") {
			t.Fatalf("unexpected execution for %s", id)
		}
	}
}

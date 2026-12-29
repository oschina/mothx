package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

const ContainerTestName = "run_container_test"

func IsBoundService(name string) bool {
	return name == ReadinessToolName || name == ContainerTestName
}

var containerDigest = regexp.MustCompile("^[a-f0-9]{64}$")
var privateContainerText = regexp.MustCompile(`(?i)password|passwd|secret|bearer|token|api[_ -]?key|credential|authorization|cookie|密码|密钥|口令|[A-Za-z0-9_-]{24,}|://[^/[:space:]]+@|[[:cntrl:]]`)

// Validate decoded values before exposing them in tool descriptions or reviews.
func publicContainerList(raw string, limit int) bool {
	var values []*string
	if len(raw) > limit || json.Unmarshal([]byte(raw), &values) != nil || len(values) == 0 || len(values) > 128 || values[0] == nil || strings.TrimSpace(*values[0]) == "" {
		return false
	}
	for _, value := range values {
		if value == nil || privateContainerText.MatchString(*value) {
			return false
		}
	}
	return true
}

type ContainerTool struct {
	Plan    sandbox.ContainerPlan
	Client  bool
	Dynamic bool `json:"dynamic,omitempty"`
}

func (r *Registry) ResolveContainer(backend sandbox.Sandbox, caps *sandbox.ExecutionCapabilities) *ContainerTool {
	registered, _ := r.Get(ContainerTestName)
	if _, ok := registered.(*ContainerTool); !ok {
		return nil
	}
	host, ok := backend.(sandbox.ContainerBackend)
	if !ok || !host.IsAvailable() || host.Level() != sandbox.LevelStandard || caps == nil || caps.Services == nil || caps.Target != "local" || caps.SSH != nil || caps.PTY {
		return nil
	}
	plan := host.ContainerPlan()
	if plan.Workspace != r.GetWorkDir() || plan.Workspace == "" || !readinessAlias.MatchString(plan.Target) || privateContainerText.MatchString(plan.Target) || !containerDigest.MatchString(plan.HostIdentity) || caps.HostIdentity != plan.HostIdentity {
		return nil
	}
	if plan.Engine == "" && plan.Digest == "" {
		if _, ok := host.(sandbox.ContainerPlanner); ok && slices.Contains(caps.Services.Operations, "docker.client.v1") && slices.Contains(caps.Services.Operations, "podman.client.v1") {
			return &ContainerTool{Plan: plan, Dynamic: true, Client: true}
		}
		return nil
	}
	if (plan.Engine != sandbox.ServiceDocker && plan.Engine != sandbox.ServicePodman) || !slices.Contains(caps.Services.Operations, plan.Engine+".run-test.v1") {
		return nil
	}
	if _, ok := host.(sandbox.ContainerPlanner); ok && plan.Digest == "" {
		return &ContainerTool{Plan: plan, Dynamic: true, Client: slices.Contains(caps.Services.Operations, plan.Engine+".client.v1")}
	}
	if !containerDigest.MatchString(plan.Digest) || !containerDigest.MatchString(plan.ImageID) || !publicContainerList(plan.ArgvJSON, 2048) || !publicContainerList(plan.InputSummary, 512) {
		return nil
	}
	return &ContainerTool{Plan: plan}
}

func (*ContainerTool) Name() string { return ContainerTestName }
func (t *ContainerTool) Description() string {
	if t.Dynamic && t.Plan.Engine == "" {
		return "Query a native Docker or Podman client. For compose config operations supply one project-relative Compose file. It is parsed from stdin in a private directory with no host credentials or engine socket."
	}
	if t.Dynamic {
		return fmt.Sprintf("Run one %s test on %s with host networking in /workspace. Supply a local image reference, argv and project-relative regular files. Or request a native client operation. For compose config operations provide one Compose file, parsed from stdin in a private directory. Review covers a temporary snapshot. No directories, hidden files or links.", t.Plan.Engine, t.Plan.Target)
	}
	return fmt.Sprintf("Run the prepared %s test on %s with image %s once, with host networking and a temporary copy in /workspace. Command: %s. Inputs: %s. Requires one-time review.", t.Plan.Engine, t.Plan.Target, t.Plan.ImageID, t.Plan.ArgvJSON, t.Plan.InputSummary)
}
func (*ContainerTool) PromptSnippet() string {
	return "Run a container test or inspect a native container client"
}
func (*ContainerTool) PromptGuidelines() []string                            { return nil }
func (*ContainerTool) ExecutionTimeout(map[string]any) (time.Duration, bool) { return 0, true }
func (t *ContainerTool) Parameters() json.RawMessage {
	if t.Dynamic {
		properties := map[string]any{}
		var variants []any
		required := func(names ...string) map[string]any {
			return map[string]any{"required": names, "maxProperties": len(names)}
		}
		if t.Plan.Engine != "" {
			properties["image"] = map[string]string{"type": "string"}
			for _, key := range []string{"argv", "inputs"} {
				properties[key] = map[string]any{"type": "array", "minItems": 1, "maxItems": 128, "items": map[string]string{"type": "string"}, "uniqueItems": key == "inputs"}
			}
			variants = append(variants, required("image", "argv", "inputs"))
		}
		if t.Client {
			keys := []string{"operation"}
			if t.Plan.Engine == "" {
				properties["engine"] = map[string]any{"type": "string", "enum": []string{"docker", "podman"}}
				keys = append(keys, "engine")
			}
			operations := slices.Concat(composeQueries, containerClientOperations)
			if t.Plan.Engine != "" {
				operations = append(operations, "image inspect")
				inspect := required("operation", "image")
				inspect["properties"] = map[string]any{"operation": map[string]string{"const": "image inspect"}}
				variants = append(variants, inspect)
			}
			properties["operation"] = map[string]any{"type": "string", "enum": operations}
			properties["file"] = map[string]string{"type": "string"}
			query := required(keys...)
			query["properties"] = map[string]any{"operation": map[string]any{"enum": containerClientOperations}}
			compose := required(append(keys, "file")...)
			compose["properties"] = map[string]any{"operation": map[string]any{"enum": composeQueries}}
			variants = append(variants, query, compose)
		}
		data, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "properties": properties, "oneOf": variants})
		return data
	}
	return fmt.Appendf(nil, `{"type":"object","additionalProperties":false,"required":["plan"],"properties":{"plan":{"type":"string","enum":[%q]}}}`, t.Plan.Digest)
}

var composeQueries = []string{"compose config", "compose config --services", "compose config --images"}

var containerClientOperations = []string{"compose version", "--version", "compose --help", "image --help", "container --help", "network --help", "volume --help", "build --help"}
var imageReference = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.:_/@-]{0,511}$`)

func (t *ContainerTool) Allows(params map[string]any) bool {
	if t != nil && t.Dynamic {
		if raw, ok := params["operation"]; ok {
			if !t.Client {
				return false
			}
			count := 1
			if t.Plan.Engine == "" {
				engine, _ := params["engine"].(string)
				if engine != "docker" && engine != "podman" {
					return false
				}
				count++
			}
			op, _ := raw.(string)
			if op == "image inspect" {
				image, _ := params["image"].(string)
				return t.Plan.Engine != "" && len(params) == 2 && imageReference.MatchString(image)
			}
			if slices.Contains(composeQueries, op) {
				file, _ := params["file"].(string)
				return len(params) == count+1 && file != "" && len(file) <= 256 && !privateContainerText.MatchString(file)
			}
			return len(params) == count && slices.Contains(containerClientOperations, op)
		}
		image, _ := params["image"].(string)
		if t.Plan.Engine == "" || len(params) != 3 || !imageReference.MatchString(image) {
			return false
		}
		argv, _ := json.Marshal(params["argv"])
		inputs, _ := json.Marshal(params["inputs"])
		return publicContainerList(string(argv), 2048) && publicContainerList(string(inputs), 512)
	}
	return t != nil && len(params) == 1 && params["plan"] == t.Plan.Digest
}

func (t *ContainerTool) Prepare(ctx context.Context, backend sandbox.Sandbox, params map[string]any) (sandbox.ContainerBackend, error) {
	host, ok := backend.(sandbox.ContainerBackend)
	if !ok || !t.Allows(params) || host.ContainerPlan() != t.Plan {
		return nil, sandbox.ErrPolicyRejected
	}
	if !t.Dynamic {
		return host, nil
	}
	planner, ok := host.(sandbox.ContainerPlanner)
	if !ok {
		return nil, sandbox.ErrPolicyRejected
	}
	if op, ok := params["operation"].(string); ok {
		file, _ := params["file"].(string)
		engine := t.Plan.Engine
		if engine == "" {
			engine, _ = params["engine"].(string)
		}
		input := file
		if op == "image inspect" {
			input, _ = params["image"].(string)
		}
		frozen, err := planner.PrepareClient(ctx, engine, op, input)
		if err != nil || frozen == nil {
			return nil, sandbox.ErrPolicyRejected
		}
		plan := frozen.ContainerPlan()
		expected := t.Plan
		expected.Engine = engine
		if op == "image inspect" {
			expected.ImageRef = input
		}
		expected.Digest, expected.ClientOperation = plan.Digest, op
		var inputs []string
		if file != "" {
			inputs = []string{file}
		}
		if !containerDigest.MatchString(plan.Digest) {
			return nil, sandbox.ErrPolicyRejected
		}
		var actual []string
		if json.Unmarshal([]byte(plan.InputSummary), &actual) != nil || !slices.Equal(inputs, actual) {
			return nil, sandbox.ErrPolicyRejected
		}
		expected.InputSummary = plan.InputSummary
		if plan != expected {
			return nil, sandbox.ErrPolicyRejected
		}
		return frozen, nil
	}
	var request struct {
		Image        string
		Argv, Inputs []string
	}
	data, err := json.Marshal(params)
	if err != nil || json.Unmarshal(data, &request) != nil {
		return nil, sandbox.ErrPolicyRejected
	}
	frozen, err := planner.PrepareContainer(ctx, request.Image, request.Argv, request.Inputs)
	if errors.Is(err, sandbox.ErrContainerDenied) {
		return nil, sandbox.ErrContainerDenied
	}
	if err != nil || frozen == nil {
		return nil, sandbox.ErrPolicyRejected
	}
	plan := frozen.ContainerPlan()
	expected := t.Plan
	expected.Digest, expected.ImageID, expected.ImageRef = plan.Digest, plan.ImageID, request.Image
	if !containerDigest.MatchString(plan.ImageID) {
		return nil, sandbox.ErrPolicyRejected
	}
	expected.ArgvJSON, expected.InputSummary = plan.ArgvJSON, plan.InputSummary
	var argv, inputs []string
	if plan != expected || !containerDigest.MatchString(plan.Digest) || json.Unmarshal([]byte(plan.ArgvJSON), &argv) != nil || json.Unmarshal([]byte(plan.InputSummary), &inputs) != nil || !slices.Equal(argv, request.Argv) || !slices.Equal(inputs, request.Inputs) {
		return nil, sandbox.ErrPolicyRejected
	}
	return frozen, nil
}

type containerGrantKey struct{}
type containerGrant struct {
	frozen   sandbox.ContainerBackend
	argsHash string
	plan     sandbox.ContainerPlan
	used     atomic.Bool
}

func (t *ContainerTool) ApprovedContext(ctx context.Context, frozen sandbox.ContainerBackend, argsHash string) context.Context {
	return context.WithValue(ctx, containerGrantKey{}, &containerGrant{plan: frozen.ContainerPlan(), frozen: frozen, argsHash: argsHash})
}
func (t *ContainerTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	grant, _ := ctx.Value(containerGrantKey{}).(*containerGrant)
	host, ok := ctx.Value(runSandboxKey{}).(sandbox.ContainerBackend)
	operation, claimed := OperationIDFromContext(ctx)
	if !ok || !claimed || !t.Allows(params) || grant == nil || grant.argsHash != ExternalArgsHash(params) || grant.plan != grant.frozen.ContainerPlan() || host.ContainerPlan() != t.Plan || !grant.used.CompareAndSwap(false, true) {
		return ToolResult{}, errors.New("container test requires a matching one-time approval")
	}
	if err := ctx.Err(); err != nil {
		return ToolResult{}, err
	}
	plan := grant.plan
	result, err := grant.frozen.RunContainerTest(ctx, plan, operation)
	if errors.Is(err, sandbox.ErrContainerDenied) {
		return ToolResult{}, fmt.Errorf("%w (cleanup confirmed: %t). Stop this operation and continue independent work.", sandbox.ErrContainerDenied, result.CleanupConfirmed)
	}
	if err != nil || result.ExitCode < 0 || result.ExitCode > 255 {
		return ToolResult{}, fmt.Errorf("container test outcome unknown (cleanup confirmed: %t), do not replay", result.CleanupConfirmed)
	}
	summary := fmt.Sprintf("%s on %s, image %s, plan %s: exit %d, cleanup confirmed: %t", plan.Engine, plan.Target, plan.ImageID, plan.Digest, result.ExitCode, result.CleanupConfirmed)
	if plan.ClientOperation != "" {
		summary = fmt.Sprintf("%s %s on %s: exit %d", plan.Engine, plan.ClientOperation, plan.Target, result.ExitCode)
		if result.Output != "" {
			summary += "\n" + result.Output
		}
	}
	if result.ExitCode != 0 || !result.CleanupConfirmed {
		return NewTextToolResult(summary), errors.New(summary)
	}
	return NewTextToolResult(summary), nil
}

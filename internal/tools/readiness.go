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

const ReadinessToolName = "service_readiness"

var readinessAlias = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

type ReadinessTool struct {
	Target       string `json:"target"`
	HostIdentity string `json:"hostIdentity"`
	Docker       bool   `json:"docker"`
	Podman       bool   `json:"podman"`
}

func ParseReadinessScope(value string) (*ReadinessTool, error) {
	alias, services, _ := strings.Cut(value, ":")
	scope := &ReadinessTool{Target: alias}
	if readinessAlias.MatchString(alias) {
		switch services {
		case sandbox.ServiceDocker:
			scope.Docker = true
		case sandbox.ServicePodman:
			scope.Podman = true
		case "docker,podman", "podman,docker":
			scope.Docker, scope.Podman = true, true
		}
	}
	if !scope.Docker && !scope.Podman {
		return nil, errors.New("service readiness requires alias:docker, alias:podman or alias:docker,podman")
	}
	return scope, nil
}

func (registry *Registry) ResolveReadiness(backend sandbox.Sandbox, caps *sandbox.ExecutionCapabilities) *ReadinessTool {
	registered, _ := registry.Get(ReadinessToolName)
	configured, ok := registered.(*ReadinessTool)
	if !ok || configured == nil || !readinessAlias.MatchString(configured.Target) || configured.HostIdentity == "" {
		return nil
	}
	if _, ok := backend.(sandbox.ReadinessBackend); !ok || backend.Level() != sandbox.LevelStandard || !backend.IsAvailable() {
		return nil
	}
	if caps == nil || caps.Services == nil || caps.HostIdentity != configured.HostIdentity || (caps.Target != "local" && caps.Target != "ssh") {
		return nil
	}
	if caps.Target == "ssh" && (caps.SSH == nil || caps.SSH.Name == "" || caps.SSH.Workspace == "") || caps.Target == "local" && caps.SSH != nil {
		return nil
	}
	scope := *configured
	scope.Docker = scope.Docker && slices.Contains(caps.Services.Queries, sandbox.ServiceDocker+"."+sandbox.ReadinessQuery)
	scope.Podman = scope.Podman && slices.Contains(caps.Services.Queries, sandbox.ServicePodman+"."+sandbox.ReadinessQuery)
	if !scope.Docker && !scope.Podman {
		return nil
	}
	return &scope
}

func (*ReadinessTool) Name() string { return ReadinessToolName }
func (tool *ReadinessTool) Description() string {
	return "Check container service readiness once on target " + tool.Target + ". Status only. Requires separate approval; never retry or use shell fallback."
}
func (*ReadinessTool) PromptSnippet() string      { return "Check service readiness on a fixed target" }
func (*ReadinessTool) PromptGuidelines() []string { return nil }
func (*ReadinessTool) ExecutionTimeout(map[string]any) (time.Duration, bool) {
	return 3 * time.Second, true
}

func (tool *ReadinessTool) Parameters() json.RawMessage {
	var services []string
	if tool.Docker {
		services = append(services, sandbox.ServiceDocker)
	}
	if tool.Podman {
		services = append(services, sandbox.ServicePodman)
	}
	values, _ := json.Marshal(services)
	return fmt.Appendf(nil, `{"type":"object","additionalProperties":false,"required":["service"],"properties":{"service":{"type":"string","enum":%s}}}`, values)
}

func (tool *ReadinessTool) Allows(params map[string]any) bool {
	service, _ := params["service"].(string)
	return len(params) == 1 && (service == sandbox.ServiceDocker && tool.Docker || service == sandbox.ServicePodman && tool.Podman)
}

type readinessKey struct{}
type readinessGrant struct {
	scope   ReadinessTool
	service string
	used    atomic.Bool
}

func (tool *ReadinessTool) ApprovedContext(ctx context.Context, service string) context.Context {
	return context.WithValue(ctx, readinessKey{}, &readinessGrant{scope: *tool, service: service})
}

func (tool *ReadinessTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	grant, _ := ctx.Value(readinessKey{}).(*readinessGrant)
	backend, ok := ctx.Value(runSandboxKey{}).(sandbox.ReadinessBackend)
	_, claimed := OperationIDFromContext(ctx)
	if !ok || !claimed || grant == nil || grant.scope != *tool || !tool.Allows(params) || grant.service != params["service"] || !grant.used.CompareAndSwap(false, true) {
		return ToolResult{}, errors.New("service readiness requires a bound one-time approval")
	}
	if err := ctx.Err(); err != nil {
		return ToolResult{}, err
	}
	status, err := backend.CheckServiceReadiness(ctx, tool.HostIdentity, grant.service)
	if ctx.Err() != nil {
		return ToolResult{}, ctx.Err()
	}
	if err != nil {
		return ToolResult{}, errors.New("service readiness check failed; do not retry")
	}
	switch status {
	case sandbox.ServiceReady, sandbox.ServiceUnreachable, sandbox.ServiceAccessDenied, sandbox.ServiceUnknown:
		return NewTextToolResult(fmt.Sprintf(`{"target":%q,"status":%q}`, tool.Target, status)), nil
	default:
		return ToolResult{}, errors.New("invalid service readiness response; do not retry")
	}
}

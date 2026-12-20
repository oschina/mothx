package sandbox

import (
	"context"
	"encoding/hex"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
)

type readinessHost struct {
	*execHost
	target  string
	queries []string
	managed bool
}

type managedReadiness struct {
	base    string
	target  string
	queries []string
}

func (host *execHost) managedProfile() (*runner.ExecReadiness, error) {
	if host.ssh != nil || host.residence != nil || host.pty || os.Getenv("MOTHX_EXEC_SERVER") != host.binary {
		return nil, ErrPolicyRejected
	}
	return runner.LoadManagedExecReadiness(host.binary+".readiness.json", host.projectDir)
}

func configuredServices(profile *runner.ExecReadiness) []string {
	var services []string
	if profile.Docker != nil {
		services = append(services, ServiceDocker)
	}
	if profile.Podman != nil {
		services = append(services, ServicePodman)
	}
	return services
}

func (host *execHost) inspectManagedReadiness() ReadinessDiagnostic {
	profile, err := host.managedProfile()
	if err == nil {
		return ReadinessDiagnostic{Code: "valid", Configured: configuredServices(profile)}
	}
	if err == ErrPolicyRejected {
		return ReadinessDiagnostic{Code: "unsupported_host"}
	}
	if parent, err := os.Lstat(filepath.Dir(host.binary)); err != nil || !parent.IsDir() || parent.Mode().Perm()&0022 != 0 {
		return ReadinessDiagnostic{Code: "unsafe_directory"}
	}
	info, err := os.Lstat(host.binary + ".readiness.json")
	switch {
	case os.IsNotExist(err):
		return ReadinessDiagnostic{Code: "profile_missing"}
	case err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0:
		return ReadinessDiagnostic{Code: "unsafe_profile"}
	default:
		return ReadinessDiagnostic{Code: "profile_rejected"}
	}
}

func (host *execHost) negotiateManagedReadiness(ctx context.Context) (ManagedReadiness, error) {
	profile, err := host.managedProfile()
	if err != nil {
		return nil, ErrPolicyRejected
	}
	var queries []string
	for _, service := range configuredServices(profile) {
		queries = append(queries, service+"."+ReadinessQuery)
	}
	policy := &managedReadiness{base: host.identity, target: profile.HostIdentity, queries: queries}
	endpoint := host.bindReadiness(policy.target, true)
	endpoint.queries = queries
	if err := endpoint.negotiate(ctx); err != nil {
		return nil, err
	}
	return policy, nil
}

func (policy *managedReadiness) Bind(backend Sandbox) ReadinessBackend {
	host, ok := backend.(*execHost)
	if !ok || host.identity != policy.base {
		return nil
	}
	endpoint := host.bindReadiness(policy.target, true)
	endpoint.queries = policy.queries
	if !endpoint.current() {
		return nil
	}
	return endpoint
}

func (host *readinessHost) current() bool {
	if !host.managed {
		return true
	}
	if os.Getenv("MOTHX_EXEC_SERVER") != host.binary || os.Getenv("MOTHX_EXEC_SERVER_RESIDENT") != "" || os.Getenv("MOTHX_SSH_TARGET") != "" || os.Getenv("MOTHX_SSH_WORKSPACE") != "" || os.Getenv("MOTHX_SSH_RESIDENT") != "" {
		return false
	}
	profile, err := host.managedProfile()
	return err == nil && profile.HostIdentity == host.target
}

func WithLocalReadiness(ctx context.Context, backend Sandbox, target string) (ReadinessBackend, error) {
	host, ok := backend.(*execHost)
	if !ok || host.ssh != nil || host.residence != nil || len(target) != 64 || strings.ToLower(target) != target {
		return nil, ErrPolicyRejected
	}
	if _, err := hex.DecodeString(target); err != nil {
		return nil, ErrPolicyRejected
	}
	endpoint := host.bindReadiness(target, false)
	if err := endpoint.negotiate(ctx); err != nil {
		return nil, err
	}
	return endpoint, nil
}

func (host *execHost) bindReadiness(target string, managed bool) *readinessHost {
	bound := *host
	bound.identity = execDigest(host.identity, ReadinessQuery, target)
	return &readinessHost{execHost: &bound, target: target, managed: managed}
}

func (endpoint *readinessHost) negotiate(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	action := hostedAction{agentID: "capabilities", policy: ReadinessQuery, callID: "hello"}
	queries, err := endpoint.exchangeReadiness(ContextWithRunTasks(probe, ""), action, "", nil)
	if err != nil {
		return err
	}
	endpoint.queries = queries
	return nil
}

func (host *readinessHost) ExecutionCapabilities() *ExecutionCapabilities {
	caps := host.execHost.ExecutionCapabilities()
	if host.current() {
		caps.Services.Queries = slices.Clone(host.queries)
	}
	return caps
}

func (host *readinessHost) CheckServiceReadiness(ctx context.Context, identity, service string) (ReadinessStatus, error) {
	if identity != host.identity || !slices.Contains(host.queries, service+"."+ReadinessQuery) || !host.current() {
		return "", ErrPolicyRejected
	}
	action, _ := ctx.Value(hostedActionKey{}).(hostedAction)
	query, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var result struct {
		Status ReadinessStatus `json:"status"`
	}
	if _, err := host.exchangeReadiness(query, action, service, &result); err != nil {
		return "", err
	}
	switch result.Status {
	case ServiceReady, ServiceUnreachable, ServiceAccessDenied, ServiceUnknown:
		return result.Status, nil
	default:
		return "", errExecUnknown
	}
}

func (host *readinessHost) exchangeReadiness(ctx context.Context, action hostedAction, service string, result any) ([]string, error) {
	binding, err := host.binding(ctx, action, host.CommandShell(), ExecOpts{WorkDir: host.projectDir, Timeout: 3 * time.Second})
	if err != nil {
		return nil, err
	}
	binding.ParentEnv = []string{}
	binding.EnvAllow = nil
	data, digest, err := host.encodeBinding(binding)
	if err != nil {
		return nil, err
	}
	client, process, err := host.openPipe(binding.RunID, host.managed)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() {
		_ = client.input.Close()
		_ = client.output.Close()
		select {
		case <-process.done:
		case <-time.After(250 * time.Millisecond):
			_ = process.process.Kill()
		}
	})
	defer stop()
	defer client.Close()
	hello, err := client.bind(ctx, host.execHost, binding.RunID, data, digest)
	if err != nil {
		return nil, err
	}
	queries, err := host.validateServices(hello)
	if err != nil {
		return nil, err
	}
	if service != "" {
		request := execMessage{Op: ReadinessQuery, CallID: execDigest(action.callID), Service: service, HostIdentity: host.target}
		if err := client.call(ctx, request, result); err != nil {
			return nil, err
		}
	}
	if err := client.Close(); err != nil {
		return nil, errExecUnknown
	}
	return queries, ctx.Err()
}

func (host *readinessHost) validateServices(hello *execHello) ([]string, error) {
	var services struct {
		HostIdentity string   `json:"hostIdentity"`
		Queries      []string `json:"queries"`
	}
	if json.Unmarshal(hello.Services, &services, json.RejectUnknownMembers(true)) != nil || services.HostIdentity != host.target || len(services.Queries) == 0 || len(services.Queries) > 2 {
		return nil, errBoundHandshake
	}
	slices.Sort(services.Queries)
	for index, query := range services.Queries {
		if query != ServiceDocker+"."+ReadinessQuery && query != ServicePodman+"."+ReadinessQuery || index > 0 && query == services.Queries[index-1] {
			return nil, errBoundHandshake
		}
	}
	if host.queries != nil && !slices.Equal(host.queries, services.Queries) {
		return nil, errBoundHandshake
	}
	return services.Queries, nil
}

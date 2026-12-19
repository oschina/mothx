package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/startvibecoding/mothx-runner/runner"
)

type execHost struct {
	*runnerSandbox
	binary    string
	file      os.FileInfo
	root      os.FileInfo
	identity  string
	boundary  runner.Policy
	parent    []string
	residence *ExecResidence
	ssh       *SSHTarget
	pty       bool
}

func (*execHost) hosted() {}

func (backend *runnerSandbox) withExecServer(executable string, residence *ExecResidence, pty bool) (Sandbox, error) {
	if backend.level != LevelStandard || !backend.options.ProtectGit || len(backend.options.AllowedWrite) != 0 || !backend.IsAvailable() {
		return nil, errors.New("requires a standard sandbox with Git protection and no extra write roots")
	}
	binary, root, err := execServerPaths(executable, backend.projectDir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(binary)
	if err != nil || info.Mode().Perm()&0022 != 0 || root != backend.projectDir {
		return nil, errors.New("invalid workspace or group/world writable Runner")
	}
	workspace, err := os.Stat(root)
	if err != nil || !workspace.IsDir() {
		return nil, errors.New("invalid exec-server workspace")
	}
	id, err := fileIdentity(binary, info)
	if err != nil {
		return nil, err
	}
	boundary, err := backend.policy(context.Background(), ExecOpts{})
	if err != nil || !hostPolicySupported(boundary, root) {
		return nil, ErrPolicyRejected
	}
	parent, err := hostParentEnv(boundary.EnvAllow)
	if err != nil {
		return nil, err
	}
	host := &execHost{runnerSandbox: backend, binary: binary, file: info, root: workspace, boundary: boundary, parent: parent}
	policyData, err := json.Marshal(boundary)
	if err != nil {
		return nil, ErrPolicyRejected
	}
	host.identity = execDigest(binary, id, info.ModTime().String(), fmt.Sprint(info.Size()), string(policyData))
	if pty {
		host.pty = true
		host.identity = execDigest(host.identity, "pty-line-v1")
	}
	if residence != nil {
		rootID, err := fileIdentity(root, workspace)
		if err != nil {
			return nil, err
		}
		host.residence = residence
		host.identity = execDigest("resident", host.identity, rootID, execDigest(parent...))
		if err := host.AvailabilityError(); err != nil {
			return nil, err
		}
	}
	return host, nil
}

func (host *execHost) AvailabilityError() error {
	if value := os.Getenv("MOTHX_EXEC_SERVER_PTY"); host.pty && value != "1" || !host.pty && value != "" {
		return ErrPolicyRejected
	}
	if host.ssh != nil {
		if os.Getenv("MOTHX_SSH_TARGET") != host.ssh.Name || os.Getenv("MOTHX_SSH_WORKSPACE") != host.ssh.Workspace || os.Getenv("MOTHX_EXEC_SERVER") != "" || os.Getenv("MOTHX_EXEC_SERVER_RESIDENT") != "" {
			return ErrPolicyRejected
		}
		resident := os.Getenv("MOTHX_SSH_RESIDENT")
		if host.residence == nil {
			if resident != "" {
				return ErrPolicyRejected
			}
			return nil
		}
		if resident != "1" {
			return ErrPolicyRejected
		}
	}
	if host.residence == nil {
		return host.runnerSandbox.AvailabilityError()
	}
	host.residence.mu.Lock()
	defer host.residence.mu.Unlock()
	return host.residence.checkLocked(host.identity)
}

func (host *execHost) IsAvailable() bool { return host.AvailabilityError() == nil }

func (host *execHost) ExecutionCapabilities() *ExecutionCapabilities {
	var caps *ExecutionCapabilities
	if host.ssh != nil {
		caps = &ExecutionCapabilities{SSH: host.remoteTarget(), Target: "ssh", Platform: "linux", WriteScope: true, DenyEntries: true, ProcessTree: true, StreamOutput: true}
		caps.Services = RunnerServiceCapabilities()
	} else {
		caps = host.runnerSandbox.ExecutionCapabilities()
	}
	caps.Hosting = "exec-server"
	if host.residence != nil {
		caps.Hosting = "exec-server-resident"
	}
	caps.HostIdentity = host.identity
	caps.PTY = host.pty
	return caps
}

func execDigest(fields ...string) string {
	data, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type execBinding struct {
	Version        int               `json:"version"`
	RunID          string            `json:"runId"`
	Workspace      string            `json:"workspace"`
	Owner          string            `json:"owner"`
	Shell          string            `json:"shell"`
	CredentialMask []string          `json:"credentialMask"`
	EnvAllow       []string          `json:"envAllow"`
	ParentEnv      []string          `json:"parentEnv"`
	Env            map[string]string `json:"env"`
	PTY            bool              `json:"pty,omitempty"`
}

func (host *execHost) binding(ctx context.Context, action hostedAction, shell string, opts ExecOpts) (execBinding, error) {
	scope := RunScopeFromContext(ctx)
	if opts.PTY && (!opts.HostedInput || !host.pty) || host.AvailabilityError() != nil {
		return execBinding{}, ErrPolicyRejected
	}
	if scope == nil || ctx.Done() == nil || ctx.Err() != nil || action.agentID == "" || action.policy == "" || action.callID == "" ||
		opts.Stdin != nil || opts.ExternalRoot || len(opts.ExternalWritablePaths) != 0 || opts.ExternalGitScope != "" || GitAccessFromContext(ctx) || len(opts.WritablePaths) != 0 || len(opts.ReadOnlyPaths) != 0 || opts.Timeout < time.Millisecond || opts.Timeout > 600*time.Second || opts.Timeout%time.Millisecond != 0 {
		return execBinding{}, ErrPolicyRejected
	}
	info, err := os.Stat(host.projectDir)
	if err != nil || !os.SameFile(info, host.root) {
		return execBinding{}, ErrPolicyRejected
	}
	if host.ssh != nil {
		if host.AvailabilityError() != nil || shell != "/bin/sh" || opts.WorkDir != host.ssh.Workspace || opts.HostedInput || len(opts.EnvVars) != 0 {
			return execBinding{}, ErrPolicyRejected
		}
		return execBinding{Version: 1, RunID: execDigest(scope.id), Workspace: host.ssh.Workspace, Owner: execDigest(action.agentID, action.policy, host.identity)}, nil
	}
	if err := host.CheckFileAccess(opts.WorkDir, false); err != nil {
		return execBinding{}, ErrPolicyRejected
	}
	dir, err := filepath.EvalSymlinks(opts.WorkDir)
	if err != nil || dir != opts.WorkDir || !pathContains(host.projectDir, dir) {
		return execBinding{}, ErrPolicyRejected
	}
	policy, err := host.policy(ctx, opts)
	if err != nil || !reflect.DeepEqual(policy, host.boundary) {
		return execBinding{}, ErrPolicyRejected
	}
	parent, err := hostParentEnv(policy.EnvAllow)
	if err != nil || !slices.Equal(parent, host.parent) {
		return execBinding{}, ErrPolicyRejected
	}
	for key, value := range opts.EnvVars {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return execBinding{}, ErrPolicyRejected
		}
	}
	return execBinding{
		Version: 1, RunID: execDigest(scope.id), Workspace: host.projectDir,
		Owner: execDigest(action.agentID, action.policy, host.identity), Shell: shell,
		CredentialMask: policy.CredentialMask, EnvAllow: append(slices.Clone(policy.EnvAllow), "TMPDIR"),
		ParentEnv: parent, Env: opts.EnvVars, PTY: host.pty,
	}, nil
}

func hostParentEnv(allow []string) ([]string, error) {
	parent := make([]string, 0, len(allow))
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if (slices.Contains(allow, key) || key == "TMPDIR") && key != "MOTHX_EXEC_SERVER" {
			if !utf8.ValidString(entry) {
				return nil, ErrPolicyRejected
			}
			parent = append(parent, entry)
		}
	}
	slices.Sort(parent)
	return parent, nil
}

func hostPolicySupported(policy runner.Policy, root string) bool {
	if len(policy.ExtraWritable) == 0 {
		policy.ExtraWritable = nil
	}
	expected := runner.Policy{Mode: runner.ModeStandard, FailMode: runner.FailRequire, WorkspaceRoots: []string{root}, ProtectGit: true, EnvMode: "allowlist", EnvAllow: policy.EnvAllow, CredentialMask: policy.CredentialMask}
	return len(policy.CredentialMask) > 0 && reflect.DeepEqual(policy, expected)
}

func (host *execHost) StartCommand(ctx context.Context, shell, command string, opts ExecOpts, stdout, stderr io.Writer) (Process, error) {
	action, _ := ctx.Value(hostedActionKey{}).(hostedAction)
	binding, err := host.binding(ctx, action, shell, opts)
	if err != nil || !utf8.ValidString(command) {
		return nil, ErrPolicyRejected
	}
	run := ctx.Value(runTasksKey{}).(*runTasks)
	client, err := run.hostClient(ctx, host, action.agentID, binding)
	if err != nil {
		return nil, err
	}
	startedJob := false
	defer func() {
		if !startedJob {
			run.users.Done()
		}
	}()
	request := execMessage{Op: "start", CallID: execDigest(action.callID), Command: command, WorkDir: opts.WorkDir, TimeoutMS: opts.Timeout.Milliseconds(), Stdin: opts.HostedInput}
	request.PTY = opts.PTY
	var started struct {
		PTY        bool   `json:"pty"`
		Handle     string `json:"handle"`
		InputIndex *int   `json:"inputIndex"`
	}
	if err := client.call(ctx, request, &started); err != nil {
		return nil, err
	}
	expectedIndex := 0
	if opts.HostedInput {
		expectedIndex = 1
	}
	if started.PTY != opts.PTY || started.Handle == "" || started.InputIndex == nil || *started.InputIndex != expectedIndex {
		return nil, client.fail()
	}
	process := &execProcess{ctx: ctx, client: client, handle: started.Handle, stdout: stdout, stderr: stderr, host: host, action: action, opts: opts, shell: shell, done: make(chan struct{})}
	startedJob = true
	go func() {
		defer run.users.Done()
		process.follow()
	}()
	return process, nil
}

func (host *execHost) probeHosting(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := host.AvailabilityError(); err != nil {
		return err
	}
	ctx = ContextWithRunTasks(ctx, "")
	directory := host.projectDir
	if host.ssh != nil {
		directory = host.ssh.Workspace
	}
	action := hostedAction{agentID: "doctor", policy: "probe", callID: "hello"}
	binding, err := host.binding(ctx, action, host.CommandShell(), ExecOpts{WorkDir: directory, Timeout: time.Second})
	if err != nil {
		return err
	}
	binding.ParentEnv = []string{}
	data, digest, err := host.encodeBinding(binding)
	if err != nil {
		return err
	}
	client, err := host.connect(ctx, binding.RunID, action.agentID, data, digest)
	switch {
	case ctx.Err() != nil:
		if client != nil {
			_ = client.Close()
		}
		return ctx.Err()
	case errors.Is(err, ErrPolicyRejected):
		return errors.New("exec-server rejected the binding or channel")
	case errors.Is(err, errBoundHandshake), errors.Is(err, errExecUnknown):
		return errors.New("missing or incompatible bound exec-server v1 handshake")
	case err != nil:
		return errors.New("cannot start exec-server transport")
	}
	if err := client.Close(); err != nil {
		return errors.New("exec-server probe connection did not close cleanly")
	}
	return nil
}

func (host *execHost) encodeBinding(binding execBinding) ([]byte, string, error) {
	data, err := host.bindingData(binding)
	if err != nil || len(data) >= execHelloLimit {
		return nil, "", ErrPolicyRejected
	}
	return data, fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func (run *runTasks) hostClient(ctx context.Context, host *execHost, agent string, binding execBinding) (*execClient, error) {
	data, digest, err := host.encodeBinding(binding)
	if err != nil {
		return nil, err
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.ctx.Done() == nil || run.ctx.Err() != nil || ctx.Err() != nil {
		return nil, ErrPolicyRejected
	}
	for _, entry := range run.entries {
		if entry.hostAgent != agent {
			continue
		}
		client, ok := entry.host.(*execClient)
		if !ok || client.digest != digest {
			return nil, ErrPolicyRejected
		}
		run.users.Add(1)
		return client, nil
	}
	client, err := host.connect(ctx, binding.RunID, agent, data, digest)
	if errors.Is(err, ErrDeliveryUnknown) {
		err = errBoundHandshake
	}
	if len(run.entries) == 0 {
		context.AfterFunc(run.ctx, run.close)
	}
	entry := runTask{hostAgent: agent, close: func() error { return nil }}
	if err == nil {
		entry.host = client
		entry.close = client.Close
		run.users.Add(1)
	}
	run.entries = append(run.entries, entry)
	return client, err
}

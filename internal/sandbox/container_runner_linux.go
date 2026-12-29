//go:build mothx_runner_container

package sandbox

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
)

// LocalContainerInputs binds a trusted endpoint and optionally a fixed test.
type LocalContainerInputs struct {
	Target, Engine, Socket, ImageID string
	PeerUID                         uint32
	PeerPID                         int32
	Argv                            []string
	Files                           []runner.ContainerInput
}

type containerHost struct {
	*runnerSandbox
	spec        LocalContainerInputs
	plan        ContainerPlan
	prepared    *runner.LocalContainerPlan
	clientInput []byte
	root        os.FileInfo
	masks       []string
}

func WithLocalContainer(backend Sandbox, spec LocalContainerInputs) (ContainerBackend, error) {
	sb, ok := backend.(*runnerSandbox)
	if !ok || !sb.IsAvailable() || sb.Level() != LevelStandard || !sb.options.ProtectGit || len(sb.options.AllowedWrite) > 0 {
		return nil, ErrPolicyRejected
	}
	root, err := os.Stat(sb.projectDir)
	if err != nil {
		return nil, err
	}
	masks, err := sb.maskedPaths()
	if err != nil || len(masks) == 0 {
		return nil, ErrPolicyRejected
	}
	if spec.ImageID == "" {
		if spec.Engine == "" && spec.Target == "" && spec.Socket == "" && spec.PeerPID == 0 && len(spec.Argv) == 0 && len(spec.Files) == 0 {
			plan := ContainerPlan{Target: "local", Workspace: sb.projectDir, HostIdentity: execDigest("native-client-v1", sb.projectDir)}
			return &containerHost{runnerSandbox: sb, plan: plan, root: root, masks: masks}, nil
		}
		if spec.PeerPID <= 0 || len(spec.Argv) != 0 || len(spec.Files) != 0 {
			return nil, ErrPolicyRejected
		}
		target, err := runner.NewUnixReadinessProbe(spec.Socket, spec.PeerUID)
		if err != nil {
			return nil, ErrPolicyRejected
		}

		plan := ContainerPlan{Target: spec.Target, Engine: spec.Engine, HostIdentity: target.Identity(), Workspace: sb.projectDir}
		return &containerHost{runnerSandbox: sb, spec: spec, plan: plan, root: root, masks: masks}, nil
	}
	names := make([]string, 0, len(spec.Files))
	for _, file := range spec.Files {
		names = append(names, file.Name)
	}
	inputs, err := json.Marshal(names)
	if err != nil || len(inputs) > 512 {
		return nil, ErrPolicyRejected
	}
	argv, err := json.Marshal(spec.Argv)
	if err != nil {
		return nil, ErrPolicyRejected
	}
	prepared, err := runner.PrepareLocalContainer(spec.Engine, spec.Socket, spec.PeerUID, spec.PeerPID, spec.ImageID, spec.Argv, spec.Files)
	if err != nil {
		return nil, err
	}
	plan := ContainerPlan{Target: spec.Target, Engine: spec.Engine, HostIdentity: prepared.HostIdentity(), Digest: prepared.Digest(), ImageID: spec.ImageID, ArgvJSON: string(argv), InputSummary: string(inputs), Workspace: sb.projectDir}
	return &containerHost{runnerSandbox: sb, prepared: prepared, plan: plan, root: root, masks: masks}, nil
}
func (h *containerHost) ContainerPlan() ContainerPlan { return h.plan }
func (h *containerHost) ExecutionCapabilities() *ExecutionCapabilities {
	caps := h.runnerSandbox.ExecutionCapabilities()
	if caps != nil {
		caps.HostIdentity = h.plan.HostIdentity
		if h.plan.Engine == "" {
			caps.Services.Operations = []string{"docker.client.v1", "podman.client.v1"}
		} else {
			caps.Services.Operations = []string{h.plan.Engine + ".run-test.v1", h.plan.Engine + ".client.v1"}
		}
	}
	return caps
}

func (h *containerHost) RunContainerTest(ctx context.Context, plan ContainerPlan, operation string) (ContainerResult, error) {
	var result ContainerResult
	scope := RunScopeFromContext(ctx)
	action, _ := ctx.Value(hostedActionKey{}).(hostedAction)
	root, statErr := os.Stat(h.projectDir)
	masks, err := h.maskedPaths()
	if (h.prepared == nil && plan.ClientOperation == "") || ctx.Err() != nil || scope == nil || operation == "" || action.agentID == "" || action.callID == "" || action.policy == "" {
		return result, ErrPolicyRejected
	}
	if statErr != nil || !os.SameFile(root, h.root) || err != nil || !slices.Equal(masks, h.masks) || plan != h.plan {
		return result, ErrPolicyRejected
	}
	b := execBinding{Version: 1, RunID: execDigest(scope.id), Workspace: h.projectDir, Owner: execDigest(action.agentID, action.policy, operation), Shell: "/bin/sh", CredentialMask: masks, ParentEnv: []string{}}
	call := execDigest(action.callID)
	binding := runner.ContainerTestBinding{ClientOnly: plan.ClientOperation != "", RunID: b.RunID, Owner: b.Owner, Workspace: b.Workspace, CallID: call, HostIdentity: plan.HostIdentity, PlanDigest: plan.Digest, Engine: plan.Engine, Expires: time.Now().Add(10 * time.Second)}
	var grant *runner.ExecContainerTest
	if plan.ClientOperation != "" {
		grant, err = runner.NewExecContainerTest(binding, func(run context.Context) (runner.ContainerTestResult, error) {
			if plan.ClientOperation == "image inspect" {
				id, err := runner.ResolveLocalImage(run, h.spec.Socket, h.spec.PeerUID, h.spec.PeerPID, plan.HostIdentity, plan.ImageRef)
				if errors.Is(err, runner.ErrContainerDenied) {
					return runner.ContainerTestResult{CleanupConfirmed: true}, err
				}
				if err != nil {
					return runner.ContainerTestResult{ExitCode: 1, CleanupConfirmed: true, Output: "Could not resolve this image on the bound engine."}, nil
				}
				return runner.ContainerTestResult{Output: id, CleanupConfirmed: true}, nil
			}
			return runner.RunContainerClient(run, plan.Engine, plan.ClientOperation, h.clientInput)
		})
	} else {
		grant, err = h.prepared.Bind(binding)
	}
	if err != nil {
		return result, ErrPolicyRejected
	}
	data, digest, err := (&execHost{}).encodeBinding(b)
	if err != nil {
		return result, err
	}
	input, send, err := os.Pipe()
	if err != nil {
		return result, err
	}
	defer send.Close()
	defer input.Close()
	read, output, err := os.Pipe()
	if err != nil {
		return result, err
	}
	defer read.Close()
	defer output.Close()
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer output.Close()
		defer input.Close()
		_ = runner.ServeBoundExec(run, h.engine.StateDir(), runner.ExecServerOptions{RunID: b.RunID, Workspace: b.Workspace, Mode: runner.ModeStandard, ContainerTest: grant}, input, output)
	}()
	client := execClient{containerOnly: true, input: send, output: read, reader: bufio.NewReaderSize(read, execHelloLimit), runID: b.RunID, digest: digest, stop: sync.OnceValue(send.Close)}
	defer func() { cancel(); _ = client.Close(); <-done }()
	if send.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
		return result, ErrBackendUnavailable
	}
	if _, err = send.Write(append(data, 10)); err != nil {
		return result, ErrBackendUnavailable
	}
	var hello struct {
		execHello
		ContainerTests struct {
			Version    int      `json:"version"`
			Host       string   `json:"hostIdentity"`
			Operations []string `json:"operations"`
		} `json:"containerTests"`
	}
	if client.call(ctx, execMessage{Op: "hello"}, &hello) != nil || !hello.matches(b.Workspace, b.RunID, digest, false) || hello.Target != "local" || hello.StdinPipe || hello.Resident || hello.ContainerTests.Version != 1 || hello.ContainerTests.Host != plan.HostIdentity || !slices.Equal(hello.ContainerTests.Operations, []string{binding.Operation()}) {
		return result, errBoundHandshake
	}
	client.instance = hello.Instance
	var receipt struct {
		Handle string `json:"handle"`
	}
	if err = client.call(ctx, execMessage{Op: "container.start.v1", PlanDigest: plan.Digest, Service: plan.Engine, HostIdentity: plan.HostIdentity, CallID: call}, &receipt); err != nil || receipt.Handle == "" {
		return result, errExecUnknown
	}
	return waitContainer(ctx, &client, receipt.Handle)
}

func waitContainer(ctx context.Context, client *execClient, handle string) (ContainerResult, error) {
	var result ContainerResult
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		var status struct {
			Output  string `json:"output"`
			Done    *bool  `json:"done"`
			Exit    *int   `json:"exitCode"`
			Cleanup bool   `json:"cleanupConfirmed"`
			Reason  string `json:"reason"`
		}
		if err := client.call(ctx, execMessage{Op: "status", Handle: handle}, &status); err != nil || status.Done == nil {
			return result, errExecUnknown
		}
		if *status.Done {
			result.CleanupConfirmed = status.Cleanup
			if status.Reason == "engine_denied" && status.Exit == nil {
				return result, ErrContainerDenied
			}
			if status.Exit == nil || status.Reason != "" {
				return result, errExecUnknown
			}
			result.ExitCode = *status.Exit
			result.Output = status.Output
			var released struct {
				Released bool `json:"released"`
			}
			if client.call(ctx, execMessage{Op: "release", Handle: handle}, &released) != nil || !released.Released {
				return result, errExecUnknown
			}
			return result, nil
		}
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (h *containerHost) PrepareContainer(ctx context.Context, image string, argv, names []string) (ContainerBackend, error) {
	if h.plan.Digest != "" || len(names) == 0 || len(names) > 128 {
		return nil, ErrPolicyRejected
	}
	root, err := os.Open(h.projectDir)
	if err != nil {
		return nil, ErrPolicyRejected
	}
	defer root.Close()
	info, err := root.Stat()
	if err != nil || !os.SameFile(info, h.root) {
		return nil, ErrPolicyRejected
	}
	spec := h.spec
	spec.ImageID, err = runner.ResolveLocalImage(ctx, spec.Socket, spec.PeerUID, spec.PeerPID, h.plan.HostIdentity, image)
	if errors.Is(err, runner.ErrContainerDenied) {
		return nil, ErrContainerDenied
	}
	if err != nil {
		return nil, ErrPolicyRejected
	}
	spec.Argv = argv
	remaining := int64(32 << 20)
	for _, name := range names {
		data, executable, err := h.containerInput(ctx, root, name, remaining)
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(data))
		spec.Files = append(spec.Files, runner.ContainerInput{Name: name, Data: data, Executable: executable})
	}
	frozen, err := WithLocalContainer(h.runnerSandbox, spec)
	if err != nil || frozen.ContainerPlan().HostIdentity != h.plan.HostIdentity {
		return nil, ErrPolicyRejected
	}
	host := frozen.(*containerHost)
	if !os.SameFile(host.root, h.root) || !slices.Equal(host.masks, h.masks) {
		return nil, ErrPolicyRejected
	}
	host.plan.ImageRef = image
	return host, nil
}

func (h *containerHost) PrepareClient(ctx context.Context, engine, operation, input string) (ContainerBackend, error) {
	if h.plan.Digest != "" || ctx.Err() != nil || (engine != ServiceDocker && engine != ServicePodman) || (h.plan.Engine != "" && h.plan.Engine != engine) {
		return nil, ErrPolicyRejected
	}
	frozen := *h
	frozen.plan.Engine = engine
	inputs := []string{}
	if operation == "image inspect" {
		if h.spec.Socket == "" || input == "" {
			return nil, ErrPolicyRejected
		}
		frozen.plan.ImageRef = input
	} else if operation == "compose config --services" || operation == "compose config" || operation == "compose config --images" {
		root, err := os.Open(h.projectDir)
		if err != nil {
			return nil, ErrPolicyRejected
		}
		defer root.Close()
		info, err := root.Stat()
		if err != nil || !os.SameFile(info, h.root) {
			return nil, ErrPolicyRejected
		}
		frozen.clientInput, _, err = h.containerInput(ctx, root, input, 1<<20)
		if err != nil || len(frozen.clientInput) == 0 {
			return nil, ErrPolicyRejected
		}
		inputs = []string{input}
	} else if input != "" {
		return nil, ErrPolicyRejected
	}
	summary, err := json.Marshal(inputs)
	if err != nil {
		return nil, ErrPolicyRejected
	}
	frozen.plan.InputSummary = string(summary)
	frozen.plan.ClientOperation = operation
	frozen.plan.Digest = execDigest("container-client-v1", engine, h.plan.HostIdentity, operation, input, fmt.Sprintf("%x", sha256.Sum256(frozen.clientInput)))
	return &frozen, nil
}

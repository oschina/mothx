//go:build linux || darwin || windows

package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/platform"
	"github.com/startvibecoding/mothx-runner/runner"
)

type runnerSandbox struct {
	filePolicy
	init   sync.Once
	engine *runner.Runner
	shell  string
	err    error
}

func newPlatformSandboxWithOptions(projectDir string, level Level, opts Options) Sandbox {
	policy := newFilePolicy(projectDir, level, opts)
	return &runnerSandbox{filePolicy: policy, err: policy.err}
}

func (backend *runnerSandbox) GitWriteProtected() bool { return backend.options.ProtectGit }

func (backend *runnerSandbox) Name() string {
	switch runtime.GOOS {
	case "linux":
		return "bwrap"
	case "windows":
		return "windows-token"
	default:
		return "sandbox-exec"
	}
}
func (backend *runnerSandbox) AvailabilityError() error {
	backend.init.Do(backend.probe)
	return backend.err
}
func (backend *runnerSandbox) IsAvailable() bool { return backend.AvailabilityError() == nil }

func (backend *runnerSandbox) probe() {
	if backend.err != nil {
		return
	}
	options := runner.Options{
		WaitDelay: 100 * time.Millisecond,
		Env: func(key string) string {
			if runtime.GOOS == "windows" && key == "SHELL" {
				return ""
			}
			if runtime.GOOS == "darwin" && key == "TMPDIR" {
				return ""
			}
			return os.Getenv(key)
		},
	}
	if runtime.GOOS == "windows" {
		options.BusyboxPath, _ = platform.WindowsBusyboxPath()
		options.ParentEnv = os.Environ()
		for index, entry := range options.ParentEnv {
			key, value, _ := strings.Cut(entry, "=")
			if strings.EqualFold(key, "PATH") || strings.EqualFold(key, "MOTHX_BUSYBOX") {
				options.ParentEnv[index] = strings.ToUpper(key) + "=" + value
			}
		}
		if exe, err := os.Executable(); err == nil {
			helper := filepath.Join(filepath.Dir(exe), "mothx-runner.exe")
			if info, err := os.Stat(helper); err == nil && info.Mode().IsRegular() {
				options.HelperPath = helper
			}
		}
	}
	backend.engine, backend.err = runner.New(options)
	if backend.err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, err := backend.engine.Doctor(ctx)
	if err != nil {
		backend.err = err
		return
	}
	if runtime.GOOS == "windows" {
		backend.shell = report.SelectedShell
		if backend.shell == "" {
			backend.err = fmt.Errorf("mothx-runner: no usable Windows shell")
			return
		}
	}
	for _, candidate := range report.Backends {
		if candidate.Name == backend.Name() {
			if !candidate.Available {
				backend.err = fmt.Errorf("mothx-runner: %s unavailable: %s", candidate.Name, candidate.ProbeError)
			}
			return
		}
	}
	backend.err = fmt.Errorf("mothx-runner: %s unavailable", backend.Name())
}

func (backend *runnerSandbox) CommandShell() string {
	if runtime.GOOS == "windows" && backend.IsAvailable() {
		return backend.shell
	}
	return platform.CommandShell()
}

func (backend *runnerSandbox) GitWriteScope() (string, error) {
	_, scope, err := backend.gitGrant(backend.projectDir)
	return scope, err
}

func (backend *runnerSandbox) ExternalGitWriteScope(root string) (string, error) {
	if err := backend.CheckExternalAccess(root, true, true); err != nil {
		return "", err
	}
	entry := filepath.Join(root, ".git")
	info, err := os.Lstat(entry)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("external Git access requires a repository root with its own .git directory")
	}
	_, scope, err := backend.gitGrant(root)
	return scope, err
}

func (backend *runnerSandbox) gitGrant(root string) ([]string, string, error) {
	if backend.level == LevelStrict {
		return nil, "", fmt.Errorf("legacy strict sandbox is read-only; migrate to standard to enable project writes")
	}
	paths, err := gitWritePaths(root)
	if err != nil {
		return nil, "", err
	}
	masks, err := backend.maskedPaths()
	if err != nil {
		return nil, "", err
	}
	for _, denied := range masks {
		for _, path := range append(paths, filepath.Join(root, ".git")) {
			if pathsOverlap(denied, path) {
				return nil, "", fmt.Errorf("Git access conflicts with a denied path")
			}
		}
	}
	data, err := json.Marshal(paths)
	return paths, string(data), err
}

func nestedGitMasks(ctx context.Context, root string) ([]string, error) {
	var masks []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !strings.EqualFold(entry.Name(), ".git") {
			return nil
		}
		if filepath.Dir(path) != root {
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("cannot isolate symlinked Git metadata in %q", path)
			}
			masks = append(masks, path)
		}
		if entry.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	return masks, err
}

func (backend *runnerSandbox) policy(ctx context.Context, opts ExecOpts) (runner.Policy, error) {
	masks, err := backend.maskedPaths()
	if err != nil {
		return runner.Policy{}, err
	}
	gitAccess := GitAccessFromContext(ctx)
	policy := runner.Policy{
		Mode:           runner.Mode(backend.level.String()),
		FailMode:       runner.FailRequire,
		WorkspaceRoots: []string{backend.projectDir},
		ExtraWritable:  append([]string{}, backend.options.AllowedWrite...),
		CredentialMask: masks,
		ProtectGit:     backend.options.ProtectGit,
		EnvMode:        "inherit",
	}
	policy.ExtraWritable = append(policy.ExtraWritable, opts.WritablePaths...)
	if opts.ExternalRoot {
		root, err := canonicalSandboxPath(opts.WorkDir)
		if err != nil || root != opts.WorkDir || gitAccess || len(opts.WritablePaths) != 0 {
			return runner.Policy{}, fmt.Errorf("invalid external command scope")
		}
		if err := backend.CheckExternalAccess(root, true, true); err != nil {
			return runner.Policy{}, err
		}
		policy.WorkspaceRoots = []string{root}
		policy.ExtraWritable = nil
		policy.ProtectGit = true
		if opts.ExternalGitScope != "" {
			scope, err := backend.ExternalGitWriteScope(root)
			if err != nil || scope != opts.ExternalGitScope {
				return runner.Policy{}, fmt.Errorf("external Git scope changed after approval")
			}
			nested, err := nestedGitMasks(ctx, root)
			if err != nil {
				return runner.Policy{}, fmt.Errorf("isolate nested Git metadata: %w", err)
			}
			policy.CredentialMask = append(policy.CredentialMask, nested...)
			policy.ProtectGit = false
		}
	} else if opts.ExternalGitScope != "" {
		return runner.Policy{}, fmt.Errorf("external Git scope requires a matching directory grant")
	}
	if len(opts.ExternalWritablePaths) != 0 {
		if gitAccess || opts.ExternalGitScope != "" || len(opts.ExternalWritablePaths) > MaxExternalWritablePaths {
			return runner.Policy{}, fmt.Errorf("invalid multi-directory command scope")
		}
		for _, path := range opts.ExternalWritablePaths {
			resolved, err := canonicalSandboxPath(path)
			if err != nil || resolved != path {
				return runner.Policy{}, fmt.Errorf("additional writable directory changed after approval")
			}
			if err := backend.CheckExternalAccess(path, true, true); err != nil {
				return runner.Policy{}, err
			}
		}
		policy.ProtectGit = true
		policy.ExtraWritable = append(policy.ExtraWritable, opts.ExternalWritablePaths...)
	}
	if gitAccess {
		paths, scope, err := backend.gitGrant(backend.projectDir)
		if err != nil {
			return runner.Policy{}, err
		}
		if scope != GitScope(ctx) {
			return runner.Policy{}, fmt.Errorf("Git write scope changed after approval")
		}
		if paths[0] == filepath.Join(backend.projectDir, ".git") {
			policy.ProtectGit = false
		}
		for _, path := range paths {
			if !pathContains(backend.projectDir, path) {
				policy.ExtraWritable = append(policy.ExtraWritable, path)
			}
		}
	}
	if runtime.GOOS == "linux" {
		policy.EnvMode = "allowlist"
		policy.EnvAllow = append(platform.DefaultEnvVars(), "NPM_CONFIG_PREFIX")
		policy.EnvAllow = append(policy.EnvAllow, backend.options.PassEnv...)
		for _, key := range strings.Split(os.Getenv("VIBECODING_SANDBOX_PASS_ENV"), ",") {
			if key = strings.TrimSpace(key); key != "" {
				policy.EnvAllow = append(policy.EnvAllow, key)
			}
		}
	}
	return policy, nil
}

type runTasksKey struct{}

type runTasks struct {
	mu      sync.Mutex
	users   sync.WaitGroup
	runID   string
	ctx     context.Context
	entries []runTask
}

type runTask struct {
	backend *runnerSandbox
	policy  runner.Policy
	task    *runner.Task
}

func ContextWithRunTasks(ctx context.Context, runID string) context.Context {
	if current, ok := ctx.Value(runTasksKey{}).(*runTasks); ok && runID != "" && current.runID == runID {
		return ctx
	}
	return context.WithValue(ctx, runTasksKey{}, &runTasks{runID: runID, ctx: ctx})
}

func (backend *runnerSandbox) acquireTask(ctx context.Context, policy runner.Policy, opts ExecOpts) (*runner.Task, func() error, error) {
	run, ok := ctx.Value(runTasksKey{}).(*runTasks)
	if !ok || run.ctx.Done() == nil || opts.ExternalRoot || len(opts.ExternalWritablePaths) != 0 || GitAccessFromContext(ctx) {
		task, err := backend.engine.Task("mothx-"+rand.Text(), policy)
		if err != nil {
			return nil, nil, err
		}
		return task, func() error { return task.Close(true) }, nil
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	if err := run.ctx.Err(); err != nil {
		return nil, nil, err
	}
	for _, entry := range run.entries {
		if entry.backend == backend && reflect.DeepEqual(entry.policy, policy) {
			return run.acquire(entry.task)
		}
	}
	task, err := backend.engine.Task("mothx-"+rand.Text(), policy)
	if err != nil {
		return nil, nil, err
	}
	if len(run.entries) == 0 {
		context.AfterFunc(run.ctx, run.close)
	}
	run.entries = append(run.entries, runTask{backend: backend, policy: policy, task: task})
	return run.acquire(task)
}

func (run *runTasks) acquire(task *runner.Task) (*runner.Task, func() error, error) {
	run.users.Add(1)
	return task, func() error {
		run.users.Done()
		return nil
	}, nil
}

func (run *runTasks) close() {
	run.mu.Lock()
	entries := run.entries
	run.entries = nil
	run.mu.Unlock()
	run.users.Wait()
	for _, entry := range entries {
		_ = entry.task.Close(true)
	}
}

func (backend *runnerSandbox) StartCommand(ctx context.Context, shell, command string, opts ExecOpts, stdout, stderr io.Writer) (Process, error) {
	if err := backend.AvailabilityError(); err != nil {
		return nil, err
	}
	policy, err := backend.policy(ctx, opts)
	if err != nil {
		return nil, err
	}
	task, release, err := backend.acquireTask(ctx, policy, opts)
	if err != nil {
		return nil, err
	}
	request := runner.Request{
		WorkDir: opts.WorkDir,
		Env:     opts.EnvVars,
		Stdout:  stdout,
		Stderr:  stderr,
		Limits:  runner.Limits{Timeout: opts.Timeout},
	}
	if runtime.GOOS == "windows" {
		request.Command, request.Shell = command, shell
		request.Env = platform.WindowsCommandEnv(opts.EnvVars)
	} else {
		request.Argv = append([]string{shell}, platform.ShellArgs(shell, command)...)
	}
	var job *runner.Job
	if runtime.GOOS == "linux" && (opts.ExternalRoot || len(opts.ExternalWritablePaths) != 0) {
		job, err = startExternalLinuxCommand(ctx, task, request)
	} else {
		job, err = task.Start(ctx, request)
	}
	if err != nil {
		_ = release()
		return nil, err
	}
	return &runnerProcess{sync.OnceValue(release), job}, nil
}

type launchOutput struct {
	ready chan struct{}
	sink  io.Writer
}

func (output *launchOutput) Write(data []byte) (int, error) {
	if output.ready != nil && len(data) > 0 {
		if len(data) != 1 || data[0] != 0 {
			return 0, fmt.Errorf("unexpected sandbox startup output")
		}
		close(output.ready)
		output.ready = nil
		return 1, nil
	}
	if output.sink == nil {
		return len(data), nil
	}
	return output.sink.Write(data)
}

func startExternalLinuxCommand(ctx context.Context, task *runner.Task, request runner.Request) (*runner.Job, error) {
	input, release, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer input.Close()
	defer release.Close()
	ready := make(chan struct{})
	request.Stdin = input
	request.Stdout = &launchOutput{ready: ready, sink: request.Stdout}
	request.Argv = append([]string{"/bin/sh", "-c", `printf '\000' && read -r start && [ "$start" = run ] && exec "$@"`, "mothx-launch"}, request.Argv...)
	job, err := task.Start(ctx, request)
	if err != nil {
		return nil, err
	}
	select {
	case <-ready:
		if ctx.Err() == nil {
			if _, err := io.WriteString(release, "run\n"); err == nil {
				return job, nil
			}
		}
	case <-ctx.Done():
	case <-job.Done():
		return job, nil
	case <-time.After(10 * time.Second):
	}
	_ = release.Close()
	job.Kill()
	job.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("mothx-runner: external sandbox failed to confirm startup")
}

func (backend *runnerSandbox) maskedPaths() ([]string, error) {
	dir, err := canonicalSandboxPath(platform.ConfigDir())
	if err != nil {
		return nil, err
	}
	masks := append([]string(nil), backend.options.DeniedPaths...)
	var busybox string
	if runtime.GOOS == "windows" {
		busybox, _ = platform.WindowsBusyboxPath()
	}
	if busybox == "" && !pathContains(filepath.Join(dir, "worktrees"), backend.projectDir) {
		return append(masks, dir), nil
	}
	var visit func(string) error
	visit = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if path == backend.projectDir || path == busybox {
				continue
			}
			if pathContains(path, backend.projectDir) || (busybox != "" && pathContains(path, busybox)) {
				if err := visit(path); err != nil {
					return err
				}
			} else {
				masks = append(masks, path)
			}
		}
		return nil
	}
	err = visit(dir)
	return masks, err
}

type runnerProcess struct {
	release func() error
	*runner.Job
}

func (process *runnerProcess) PermissionDenied() bool {
	return process.Job.Wait().Denied
}

func (process *runnerProcess) Wait() (int, error) {
	result := process.Job.Wait()
	err := process.release()
	if result.Reason != runner.TermExited || result.LauncherFailed {
		return result.ExitCode, fmt.Errorf("mothx-runner: %s (exit %d, signal %d): %s", result.Reason, result.ExitCode, result.Signal, result.LaunchError)
	}
	return result.ExitCode, err
}

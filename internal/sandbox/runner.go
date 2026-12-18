//go:build linux || darwin || windows

package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	_, scope, err := backend.gitGrant()
	return scope, err
}

func (backend *runnerSandbox) gitGrant() ([]string, string, error) {
	if backend.level == LevelStrict {
		return nil, "", fmt.Errorf("legacy strict sandbox is read-only; migrate to standard to enable project writes")
	}
	paths, err := gitWritePaths(backend.projectDir)
	if err != nil {
		return nil, "", err
	}
	masks, err := backend.maskedPaths()
	if err != nil {
		return nil, "", err
	}
	for _, denied := range masks {
		for _, path := range append(paths, filepath.Join(backend.projectDir, ".git")) {
			if pathsOverlap(denied, path) {
				return nil, "", fmt.Errorf("Git access conflicts with a denied path")
			}
		}
	}
	data, err := json.Marshal(paths)
	return paths, string(data), err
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
	if gitAccess {
		paths, scope, err := backend.gitGrant()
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

func (backend *runnerSandbox) StartCommand(ctx context.Context, shell, command string, opts ExecOpts, stdout, stderr io.Writer) (Process, error) {
	if err := backend.AvailabilityError(); err != nil {
		return nil, err
	}
	policy, err := backend.policy(ctx, opts)
	if err != nil {
		return nil, err
	}
	task, err := backend.engine.Task("mothx-"+rand.Text(), policy)
	if err != nil {
		return nil, err
	}
	if opts.WorkDir != "" && opts.WorkDir != backend.projectDir {
		if err := task.SetCwd(opts.WorkDir); err != nil {
			_ = task.Close(true)
			return nil, err
		}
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
	job, err := task.Start(ctx, request)
	if err != nil {
		_ = task.Close(true)
		return nil, err
	}
	return &runnerProcess{task, job}, nil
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
	task *runner.Task
	*runner.Job
}

func (process *runnerProcess) Wait() (int, error) {
	result := process.Job.Wait()
	err := process.task.Close(true)
	if result.Reason != runner.TermExited || result.LauncherFailed {
		return result.ExitCode, fmt.Errorf("mothx-runner: %s (exit %d, signal %d): %s", result.Reason, result.ExitCode, result.Signal, result.LaunchError)
	}
	return result.ExitCode, err
}

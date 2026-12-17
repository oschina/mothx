//go:build linux || darwin || windows

package sandbox

import (
	"context"
	"crypto/rand"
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
	level      Level
	projectDir string
	options    Options
	init       sync.Once
	engine     *runner.Runner
	err        error
}

func newPlatformSandboxWithOptions(projectDir string, level Level, opts Options) Sandbox {
	root, err := canonicalSandboxPath(projectDir)
	return &runnerSandbox{projectDir: root, level: level, options: opts, err: err}
}

func (backend *runnerSandbox) Level() Level            { return backend.level }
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
			if runtime.GOOS == "darwin" && key == "TMPDIR" {
				return ""
			}
			return os.Getenv(key)
		},
	}
	if runtime.GOOS == "windows" {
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
		ProtectGit:     backend.options.ProtectGit && !gitAccess,
		EnvMode:        "inherit",
	}
	policy.ExtraWritable = append(policy.ExtraWritable, opts.WritablePaths...)
	if gitAccess && backend.level == LevelStrict {
		policy.ExtraWritable = append(policy.ExtraWritable, backend.projectDir)
		policy.ExtraWritable = append(policy.ExtraWritable, protectedGitPaths(backend.projectDir)...)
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
	job, err := task.Start(ctx, runner.Request{
		Argv:    append([]string{shell}, platform.ShellArgs(shell, command)...),
		WorkDir: opts.WorkDir,
		Env:     opts.EnvVars,
		Stdout:  stdout,
		Stderr:  stderr,
		Limits:  runner.Limits{Timeout: opts.Timeout},
	})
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

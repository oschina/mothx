package agentruntime

import (
	"fmt"
	"os"
	"reflect"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
)

type hostingConfig struct {
	executable, resident, sshResident string
	pty                               string
	remote                            sandbox.SSHTarget
}

func configuredHosting() hostingConfig {
	return hostingConfig{
		executable: os.Getenv("MOTHX_EXEC_SERVER"), resident: os.Getenv("MOTHX_EXEC_SERVER_RESIDENT"),
		sshResident: os.Getenv("MOTHX_SSH_RESIDENT"),
		pty:         os.Getenv("MOTHX_EXEC_SERVER_PTY"),
		remote:      sandbox.SSHTarget{Name: os.Getenv("MOTHX_SSH_TARGET"), Workspace: os.Getenv("MOTHX_SSH_WORKSPACE")},
	}
}

func (hosting hostingConfig) ssh() bool {
	return hosting.remote.Name != "" || hosting.remote.Workspace != "" || hosting.sshResident != ""
}

func (runtime *SessionRuntime) resolveRunSandbox(mode, directory string, settings *config.Settings, manager *sandbox.Manager, current sandbox.Sandbox, enabled bool) (sandbox.Sandbox, error) {
	return runtime.resolveSandboxWithHosting(mode, directory, settings, manager, current, enabled, configuredHosting())
}

func (runtime *SessionRuntime) resolveSandboxWithHosting(mode, directory string, settings *config.Settings, manager *sandbox.Manager, current sandbox.Sandbox, enabled bool, hosting hostingConfig) (sandbox.Sandbox, error) {
	level := settings.Sandbox.EffectiveLevel()
	if current != nil && current.Level() < level {
		level = current.Level()
	}
	if manager != nil && manager.GetActive().Level() < level {
		level = manager.GetActive().Level()
	}
	if level == sandbox.LevelNone && (enabled || mode == ModeAgent || manager != nil && manager.FallbackError() != nil) {
		level = sandbox.LevelStandard
	}
	if hosting != (hostingConfig{}) {
		executable, resident := hosting.executable, hosting.resident
		remote, sshResident, useSSH := hosting.remote, hosting.sshResident, hosting.ssh()
		if manager == nil {
			manager = sandbox.NewManagerWithOptions(directory, settings.Sandbox.Options())
		}
		var residence *sandbox.ExecResidence
		if hosting.pty != "" && (hosting.pty != "1" || executable == "" || useSSH) {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("PTY requires local MOTHX_EXEC_SERVER and MOTHX_EXEC_SERVER_PTY=1")
		}
		if useSSH && (executable != "" || resident != "") {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("cannot combine SSH with local exec-server hosting")
		}
		if resident != "" || sshResident != "" {
			if useSSH && (sshResident != "1" || remote.Name == "" || remote.Workspace == "") {
				return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("resident SSH requires a target, workspace and MOTHX_SSH_RESIDENT=1")
			}
			if !useSSH && (resident != "1" || executable == "") {
				return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("resident hosting requires MOTHX_EXEC_SERVER and MOTHX_EXEC_SERVER_RESIDENT=1")
			}
			runtime.mu.Lock()
			if runtime.closed || !sameSandboxProjectDir(directory, runtime.WorkDir) {
				runtime.mu.Unlock()
				return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("resident exec-server requires the active session workspace")
			}
			if runtime.execResidence == nil {
				runtime.execResidence = new(sandbox.ExecResidence)
			}
			residence = runtime.execResidence
			runtime.mu.Unlock()
		}
		options, err := sandbox.NormalizeOptions(directory, settings.Sandbox.Options())
		if err != nil || !sameSandboxProjectDir(directory, manager.ProjectDir()) || !reflect.DeepEqual(options, manager.Options()) {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("exec-server workspace or sandbox settings mismatch")
		}
		if mode != ModeAgent || level != sandbox.LevelStandard {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("exec-server requires Agent mode and standard sandbox")
		}
		if useSSH {
			backend, err := manager.SSHBackend(remote, residence)
			if err != nil {
				return manager.FilePolicy(level), fmt.Errorf("SSH unavailable: %w", err)
			}
			return backend, nil
		}
		backend, err := manager.GetForLevel(level)
		if err == nil {
			backend, err = sandbox.WithConfiguredExecServer(backend, executable, residence, hosting.pty == "1")
		}
		if err != nil {
			return manager.FilePolicy(level), fmt.Errorf("local exec-server unavailable: %w", err)
		}
		return backend, nil
	}
	if level == sandbox.LevelNone {
		return sandbox.NewNoneSandbox(), nil
	}
	if current != nil && current.Level() == level && current.IsAvailable() {
		return current, nil
	}
	if manager == nil {
		manager = sandbox.NewManagerWithOptions(directory, settings.Sandbox.Options())
	}
	backend, err := manager.GetForLevel(level)
	if err != nil {
		return manager.FilePolicy(level), fmt.Errorf("bash requires %s sandbox: %w", level, err)
	}
	return backend, nil
}

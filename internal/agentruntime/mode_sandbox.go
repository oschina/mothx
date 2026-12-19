package agentruntime

import (
	"fmt"
	"os"
	"reflect"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
)

func (runtime *SessionRuntime) resolveRunSandbox(mode, directory string, settings *config.Settings, manager *sandbox.Manager, current sandbox.Sandbox, enabled bool) (sandbox.Sandbox, error) {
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
	executable, resident := os.Getenv("MOTHX_EXEC_SERVER"), os.Getenv("MOTHX_EXEC_SERVER_RESIDENT")
	remote := sandbox.SSHTarget{Name: os.Getenv("MOTHX_SSH_TARGET"), Workspace: os.Getenv("MOTHX_SSH_WORKSPACE")}
	useSSH := remote.Name != "" || remote.Workspace != ""
	if executable != "" || resident != "" || useSSH {
		if manager == nil {
			manager = sandbox.NewManagerWithOptions(directory, settings.Sandbox.Options())
		}
		var residence *sandbox.ExecResidence
		if useSSH && (executable != "" || resident != "") {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("cannot combine SSH with local exec-server hosting")
		}
		if resident != "" {
			if resident != "1" || executable == "" {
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
			backend, err := manager.SSHBackend(remote)
			if err != nil {
				return manager.FilePolicy(level), fmt.Errorf("SSH unavailable: %w", err)
			}
			return backend, nil
		}
		backend, err := manager.GetForLevel(level)
		if err == nil {
			backend, err = sandbox.WithExecServer(backend, executable, residence)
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

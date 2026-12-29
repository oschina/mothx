package agentruntime

import (
	"context"
	"fmt"
	"os"
	"reflect"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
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

func (hosting hostingConfig) supportsReadiness() bool {
	return hosting.executable != "" && !hosting.ssh() && hosting.resident == "" && hosting.pty == ""
}

func (runtime *SessionRuntime) configureReadiness(ctx context.Context, value, requestedMode string) error {
	scope, err := tools.ParseReadinessScope(value)
	if err != nil {
		return err
	}
	mode, err := PolicyForSource(runtime.Source, runtime.resourceSettings.DefaultMode).ResolveMode(runtime.Mode, requestedMode)
	if err != nil {
		return err
	}
	if mode != ModeAgent {
		return fmt.Errorf("service readiness requires Agent mode")
	}
	hosting := configuredHosting()
	if runtime.Source != SourceTUI && runtime.Source != SourceCLI || !hosting.supportsReadiness() {
		return fmt.Errorf("service readiness requires a local on-demand MOTHX_EXEC_SERVER without PTY")
	}
	backend, err := runtime.resolveSandboxWithHosting(mode, runtime.WorkDir, runtime.resourceSettings, runtime.SandboxMgr, runtime.Registry.GetSandbox(), true, hosting)
	if err != nil {
		return err
	}
	policy, err := sandbox.NegotiateManagedReadiness(ctx, backend)
	if err != nil {
		return fmt.Errorf("managed service readiness unavailable: check the installed v2 profile and exec-server")
	}
	endpoint := policy.Bind(backend)
	caps := sandbox.Capabilities(endpoint)
	if caps == nil {
		return fmt.Errorf("managed service readiness target changed")
	}
	scope.HostIdentity = caps.HostIdentity
	runtime.Registry.Register(scope)
	if runtime.Registry.ResolveReadiness(endpoint, caps) == nil {
		return fmt.Errorf("no requested service is available for readiness checks")
	}
	runtime.readiness = policy
	return nil
}

func (runtime *SessionRuntime) clearReadinessLocked() {
	if runtime.readiness != nil {
		runtime.readiness = nil
		runtime.Registry.Remove(tools.ReadinessToolName)
	}
}

func (runtime *SessionRuntime) SandboxManager() *sandbox.Manager {
	runtime.mu.RLock()
	defer runtime.mu.RUnlock()
	return runtime.SandboxMgr
}

func (runtime *SessionRuntime) BindSandboxManager(manager *sandbox.Manager, floor sandbox.Level, settings config.SandboxSettings) {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.closed || manager == nil || !sameSandboxProjectDir(runtime.WorkDir, manager.ProjectDir()) {
		return
	}
	if runtime.resourceSettings != nil {
		updated := *runtime.resourceSettings
		updated.Sandbox = settings
		runtime.resourceSettings = &updated
	}
	runtime.sandboxFloor = &floor
	runtime.SandboxMgr = manager
	if runtime.Registry != nil {
		runtime.Registry.SetSandbox(manager.GetActive())
	}
}

func (runtime *SessionRuntime) syncSandboxLocked() {
	manager := runtime.SandboxMgr
	if manager == nil || runtime.Registry == nil {
		return
	}
	level := manager.GetActive().Level()
	if runtime.sandboxFloor != nil {
		level = *runtime.sandboxFloor
	}
	if runtime.SandboxEnabled {
		level = min(level, sandbox.LevelStandard)
	}
	if settings := runtime.resourceSettings; settings != nil {
		level = min(level, settings.Sandbox.EffectiveLevel())
		directory := runtime.Registry.GetWorkDir()
		if manager.GetActive().Level() != level || !matchesSandboxSettings(manager, directory, settings) {
			manager = sandbox.NewManagerWithOptions(directory, settings.Sandbox.Options())
			if err := manager.SetLevel(level); err != nil {
				runtime.Registry.SetSandbox(manager.FilePolicy(level))
				return
			}
			runtime.SandboxMgr = manager
		}
	}
	backend, err := manager.GetForLevel(level)
	if err != nil {
		backend = manager.FilePolicy(level)
	}
	runtime.Registry.SetSandbox(backend)
}

func matchesSandboxSettings(manager *sandbox.Manager, directory string, settings *config.Settings) bool {
	options, err := sandbox.NormalizeOptions(directory, settings.Sandbox.Options())
	return err == nil && sameSandboxProjectDir(directory, manager.ProjectDir()) && reflect.DeepEqual(options, manager.Options())
}

func (runtime *SessionRuntime) resolveRunSandbox(mode, directory string, settings *config.Settings, manager *sandbox.Manager, current sandbox.Sandbox, enabled bool) (sandbox.Sandbox, error) {
	hosting := configuredHosting()
	backend, err := runtime.resolveSandboxWithHosting(mode, directory, settings, manager, current, enabled, hosting)
	if err == nil && mode == ModeAgent && hosting == (hostingConfig{}) && backend != nil && backend.Level() == sandbox.LevelStandard {
		backend = runtime.containerClientBackend(backend)
	}
	if err == nil && mode == ModeAgent && sandbox.Hosted(backend) {
		runtime.mu.RLock()
		policy := runtime.readiness
		runtime.mu.RUnlock()
		if policy != nil {
			if endpoint := policy.Bind(backend); endpoint != nil {
				return endpoint, nil
			}
		}
	}
	return backend, err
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
	if level == sandbox.LevelNone && hosting == (hostingConfig{}) {
		return sandbox.NewNoneSandbox(), nil
	}
	if manager != nil && !matchesSandboxSettings(manager, directory, settings) {
		manager = sandbox.NewManagerWithOptions(directory, settings.Sandbox.Options())
		if hosting != (hostingConfig{}) {
			return manager.FilePolicy(min(level, sandbox.LevelStandard)), fmt.Errorf("exec-server workspace or sandbox settings mismatch")
		}
		current = nil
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

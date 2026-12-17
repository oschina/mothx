package agentruntime

import (
	"fmt"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
)

func resolveRunSandbox(mode, directory string, settings *config.Settings, manager *sandbox.Manager, current sandbox.Sandbox, enabled bool) (sandbox.Sandbox, error) {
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

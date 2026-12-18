//go:build !linux && !darwin && !windows

package sandbox

import "context"

func RunScopeFromContext(ctx context.Context) *RunScope { return nil }

func ContextWithRunTasks(ctx context.Context, runID string) context.Context {
	return ctx
}

func newPlatformSandbox(projectDir string, level Level) Sandbox {
	return newPlatformSandboxWithOptions(projectDir, level, Options{})
}

func newPlatformSandboxWithOptions(projectDir string, level Level, opts Options) Sandbox {
	return newFilePolicy(projectDir, level, opts)
}

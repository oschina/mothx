//go:build !linux && !darwin && !windows

package sandbox

func newPlatformSandbox(projectDir string, level Level) Sandbox {
	return newPlatformSandboxWithOptions(projectDir, level, Options{})
}

func newPlatformSandboxWithOptions(projectDir string, level Level, opts Options) Sandbox {
	return newFilePolicy(projectDir, level, opts)
}

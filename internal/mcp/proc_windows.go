//go:build windows

package mcp

import "os/exec"

// configureMCPProcess is a no-op on Windows; cancellation falls back to
// killing the direct child process.
func configureMCPProcess(*exec.Cmd) {}

func terminateMCPProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

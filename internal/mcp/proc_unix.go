//go:build !windows

package mcp

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// configureMCPProcess places the stdio MCP child in its own process group so
// Close/cancellation can terminate wrapper scripts together with their
// descendants instead of orphaning them.
func configureMCPProcess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return terminateMCPProcess(cmd) }
	cmd.WaitDelay = 2 * time.Second
}

func terminateMCPProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return cmd.Process.Kill()
	}
	return nil
}

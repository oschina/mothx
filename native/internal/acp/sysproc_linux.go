//go:build linux

package acp

import (
	"os/exec"
	"syscall"
)

// configureACPCommand asks the kernel to terminate the ACP child if the Native
// parent dies unexpectedly, so a crashed UI cannot leave an orphaned runtime.
func configureACPCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
}

//go:build windows

package acp

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW from winbase.h. The Windows syscall
// package does not export it, and the child must not allocate a console at all:
// the Native shell is built with -H=windowsgui and therefore has none to
// inherit.
const createNoWindow = 0x08000000

// configureACPCommand stops Windows from allocating a visible console for the
// console-subsystem mothx child. Without CREATE_NO_WINDOW a GUI-subsystem
// parent's child receives a fresh console window, and closing that window
// terminates the ACP process. HideWindow is kept as a fallback for the first
// window the child itself might create; stdio stays on the pipes the client
// owns, so no console is needed for the protocol.
func configureACPCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

//go:build !windows && !linux

package acp

import "os/exec"

// configureACPCommand is a no-op outside Windows and Linux, where process
// creation has no console-window or parent-death attribute to set.
func configureACPCommand(*exec.Cmd) {}

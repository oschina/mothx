//go:build !windows

package acp

import "os/exec"

// configureACPCommand is a no-op outside Windows, where process creation has
// no console-window attribute to set.
func configureACPCommand(*exec.Cmd) {}

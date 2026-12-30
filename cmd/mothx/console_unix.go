//go:build !windows

package main

const terminalInputDevice = "/dev/tty"

func initConsole() error {
	return nil
}

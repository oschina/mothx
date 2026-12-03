//go:build windows

package acp

import (
	"os/exec"
	"testing"
)

func TestConfigureACPCommandSuppressesConsoleWindow(t *testing.T) {
	cmd := exec.Command("mothx")
	configureACPCommand(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr is nil: a GUI-subsystem parent would get a console window for the child")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("CreationFlags = %#x, want CREATE_NO_WINDOW (%#x)", cmd.SysProcAttr.CreationFlags, createNoWindow)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow is false, want the fallback window suppression")
	}
}

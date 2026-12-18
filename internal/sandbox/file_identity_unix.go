//go:build linux || darwin

package sandbox

import (
	"fmt"
	"os"
	"syscall"
)

func fileIdentity(path string, info os.FileInfo) (string, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("cannot identify file %q", path)
	}
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino), nil
}

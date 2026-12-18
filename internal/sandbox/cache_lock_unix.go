//go:build linux || darwin

package sandbox

import (
	"os"

	"golang.org/x/sys/unix"
)

func tryCacheLock(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK {
		return false, nil
	}
	return err == nil, err
}

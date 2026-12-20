package sandbox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
	"golang.org/x/sys/unix"
)

type gitWatch struct {
	file     *os.File
	fd       int
	children map[int]map[string]bool
}

func newGitScopeGuard(grant *gitAccessPaths) (gitScopeGuard, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	watch := &gitWatch{file: os.NewFile(uintptr(fd), "git-scope"), fd: fd, children: make(map[int]map[string]bool)}
	if err := watch.file.SetReadDeadline(time.Time{}); err != nil {
		watch.close()
		return nil, err
	}
	for _, entry := range grant.guarded {
		if err := watch.add(grant, entry); err != nil {
			watch.close()
			return nil, err
		}
	}
	return watch, nil
}

func (watch *gitWatch) add(grant *gitAccessPaths, entry gitMetadata) error {
	flags := uint32(unix.IN_DONT_FOLLOW | unix.IN_MOVE_SELF | unix.IN_DELETE_SELF)
	var children map[string]bool
	switch entry.path {
	case grant.common, grant.writable[0]:
		children = map[string]bool{
			"objects": true, "refs": true, "logs": true, "hooks": true, "modules": true, "worktrees": true,
			"config": true, "config.worktree": true, "commondir": true, "gitdir": true, "packed-refs": true, "reftable": true,
		}
	case filepath.Join(grant.common, "objects"):
		children = map[string]bool{"info": true, "pack": true}
	case filepath.Join(grant.common, "objects", "info"):
		children = map[string]bool{"alternates": true, "http-alternates": true}
	}
	if children != nil {
		flags |= unix.IN_CREATE | unix.IN_DELETE | unix.IN_MOVED_FROM | unix.IN_MOVED_TO
	}
	if entry.info.IsDir() {
		flags |= unix.IN_ONLYDIR
	} else {
		flags |= unix.IN_MODIFY | unix.IN_ATTRIB
	}
	wd, err := unix.InotifyAddWatch(watch.fd, entry.path, flags)
	if err != nil {
		return err
	}
	info, err := os.Lstat(entry.path)
	if err != nil || !os.SameFile(info, entry.info) {
		return fmt.Errorf("Git metadata changed while installing watch on %q", entry.path)
	}
	watch.children[wd] = children
	return nil
}

func (watch *gitWatch) events(data []byte) error {
	for len(data) > 0 {
		var event unix.InotifyEvent
		if _, err := binary.Decode(data, binary.NativeEndian, &event); err != nil {
			return err
		}
		data = data[unix.SizeofInotifyEvent:]
		if event.Len == 0 || uint64(event.Len) > uint64(len(data)) {
			return errors.New("Git metadata changed or watch lost")
		}
		name := unix.ByteSliceToString(data[:event.Len])
		data = data[event.Len:]
		if name == "logs" && event.Mask&unix.IN_CREATE != 0 && event.Mask&unix.IN_ISDIR != 0 {
			continue
		}
		children, known := watch.children[int(event.Wd)]
		if !known || children[name] {
			return fmt.Errorf("Git metadata entry %q changed", name)
		}
	}
	return nil
}

func (watch *gitWatch) check() error {
	pending, err := unix.IoctlGetInt(watch.fd, unix.TIOCINQ)
	if err != nil {
		return err
	}
	var buffer [4096]byte
	for pending > 0 {
		count, err := unix.Read(watch.fd, buffer[:])
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if err := watch.events(buffer[:count]); err != nil {
			return err
		}
		pending -= count
	}
	return nil
}

func (watch *gitWatch) readEvents() error {
	var buffer [4096]byte
	for {
		count, err := watch.file.Read(buffer[:])
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return watch.check()
		}
		if err != nil {
			return err
		}
		if err := watch.events(buffer[:count]); err != nil {
			return err
		}
	}
}

func (watch *gitWatch) monitor(job *runner.Job) func() error {
	result := make(chan error, 1)
	go func() {
		err := watch.readEvents()
		if err != nil {
			job.Kill()
		}
		result <- err
	}()
	finished := make(chan error, 1)
	go func() {
		<-job.Done()
		_ = watch.file.SetReadDeadline(time.Now())
		err := <-result
		watch.close()
		finished <- err
	}()
	return func() error { return <-finished }
}

func (watch *gitWatch) close() {
	_ = watch.file.Close()
}

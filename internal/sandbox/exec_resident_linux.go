package sandbox

import (
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type execService struct {
	process *os.Process
	done    chan struct{}
	err     error
}

func (service *execService) wait() error {
	timer := time.AfterFunc(6*time.Second, func() { _ = service.process.Kill() })
	defer timer.Stop()
	<-service.done
	return service.err
}

type ExecResidence struct {
	mu       sync.Mutex
	closed   bool
	identity string
	control  *os.File
	service  *execService
	remote   *sshSession
}

func (residence *ExecResidence) Close() {
	residence.mu.Lock()
	defer residence.mu.Unlock()
	if residence.closed {
		return
	}
	residence.closed = true
	if residence.remote != nil {
		residence.remote.close()
	}
	if residence.control != nil {
		_ = residence.control.Close()
		_ = residence.service.wait()
	}
}

func (residence *ExecResidence) checkLocked(identity string) error {
	if residence.closed {
		return ErrBackendUnavailable
	}
	if residence.identity != "" && residence.identity != identity {
		return ErrPolicyRejected
	}
	if residence.service != nil {
		select {
		case <-residence.service.done:
			return ErrBackendUnavailable
		default:
		}
	}
	return nil
}

func (residence *ExecResidence) open(host *execHost, runID, agent string) (*execClient, error) {
	residence.mu.Lock()
	defer residence.mu.Unlock()
	if err := residence.checkLocked(host.identity); err != nil {
		return nil, err
	}
	if residence.service == nil {
		residence.closed = true
		pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
		if err != nil {
			return nil, ErrBackendUnavailable
		}
		control := os.NewFile(uintptr(pair[0]), "exec-control")
		child := os.NewFile(uintptr(pair[1]), "exec-service")
		defer child.Close()
		service, err := host.startServer("", child, nil, false)
		if err != nil {
			_ = control.Close()
			return nil, err
		}
		residence.control, residence.service = control, service
		residence.identity, residence.closed = host.identity, false
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	defer unix.Close(pair[1])
	lease := []byte(runID + " " + execDigest(runID, agent))
	if err := unix.Sendmsg(int(residence.control.Fd()), lease, unix.UnixRights(pair[1]), nil, unix.MSG_NOSIGNAL|unix.MSG_DONTWAIT); err != nil {
		_ = unix.Close(pair[0])
		return nil, ErrBackendUnavailable
	}
	channel := os.NewFile(uintptr(pair[0]), "exec-channel")
	return &execClient{input: channel, output: channel, stop: sync.OnceValue(channel.Close)}, nil
}

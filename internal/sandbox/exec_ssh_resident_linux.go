package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"sync"
	"time"
)

type sshSession struct {
	mu   sync.Mutex
	pipe *execClient
	done <-chan struct{}
}

func (residence *ExecResidence) openSSH(ctx context.Context, host *execHost, runID, agent string, binding []byte) (*execClient, error) {
	residence.mu.Lock()
	defer residence.mu.Unlock()
	if err := residence.checkLocked(host.identity); err != nil {
		return nil, err
	}
	if residence.service == nil {
		residence.closed = true
		pipe, service, err := host.openPipe("", false)
		if err != nil {
			return nil, err
		}
		pipe.reader = bufio.NewReaderSize(pipe.output, execHelloLimit)
		residence.remote = &sshSession{pipe: pipe, done: service.done}
		residence.service = service
		residence.identity, residence.closed = host.identity, false
		go residence.remote.heartbeat()
	}
	session := residence.remote
	id := execDigest(runID, agent)
	frame := append([]byte("+"+id+" "), binding...)
	reply, err := session.exchange(ctx, frame, time.Now().Add(10*time.Second))
	if err != nil {
		return nil, err
	}
	if bytes.Equal(reply, []byte("denied\n")) {
		return nil, ErrPolicyRejected
	}
	if !bytes.Equal(reply, []byte("ok\n")) {
		session.close()
		return nil, ErrBackendUnavailable
	}
	client := &execClient{remote: session, channel: id}
	client.stop = sync.OnceValue(func() error {
		client.mu.Lock()
		defer client.mu.Unlock()
		client.channel = ""
		reply, err := session.exchange(context.Background(), []byte("-"+id), time.Now().Add(10*time.Second))
		if err != nil || !bytes.Equal(reply, []byte("ok\n")) {
			session.close()
			return errExecUnknown
		}
		return nil
	})
	return client, nil
}

func (session *sshSession) exchange(ctx context.Context, data []byte, deadline time.Time) ([]byte, error) {
	session.mu.Lock()
	defer session.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if time.Now().After(deadline) {
		return nil, context.DeadlineExceeded
	}
	frame, err := session.pipe.exchange(data, deadline)
	return bytes.Clone(frame), err
}

func (session *sshSession) close() { _ = session.pipe.Close() }

func (session *sshSession) heartbeat() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-session.done:
			return
		case <-ticker.C:
			reply, err := session.exchange(context.Background(), []byte("ping"), time.Now().Add(10*time.Second))
			if err != nil || !bytes.Equal(reply, []byte("pong\n")) {
				session.close()
				return
			}
		}
	}
}

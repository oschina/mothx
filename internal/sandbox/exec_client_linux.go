package sandbox

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var errExecUnknown = errors.New("exec-server disconnected or sent an invalid reply; side effects unknown, do not retry")

type execMessage struct {
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Op        string `json:"op"`
	RunID     string `json:"runId"`
	Instance  string `json:"instance,omitempty"`
	Binding   string `json:"binding,omitempty"`
	CallID    string `json:"callId,omitempty"`
	Handle    string `json:"handle,omitempty"`
	Command   string `json:"command,omitempty"`
	WorkDir   string `json:"workDir,omitempty"`
	TimeoutMS int64  `json:"timeoutMs,omitzero"`
	Stdin     bool   `json:"stdin,omitzero"`
	Stream    string `json:"stream,omitempty"`
	Cursor    int64  `json:"cursor,omitzero"`
	Index     int    `json:"inputIndex,omitzero"`
	Text      string `json:"text,omitempty"`
	EOF       bool   `json:"eof,omitzero"`
}

type execClient struct {
	mu                      sync.Mutex
	runID, instance, digest string
	input, output           *os.File
	reader                  *bufio.Reader
	stop                    func() error
}

func (host *execHost) startServer(runID string, requests, replies *os.File) (*execService, error) {
	binary, err := os.Open(host.binary)
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	defer binary.Close()
	info, err := binary.Stat()
	if err != nil || !os.SameFile(info, host.file) || info.ModTime() != host.file.ModTime() || info.Size() != host.file.Size() || info.Mode() != host.file.Mode() {
		return nil, ErrPolicyRejected
	}
	base, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil || !filepath.IsAbs(base) || pathContains(host.projectDir, base) {
		return nil, ErrPolicyRejected
	}
	state, err := os.MkdirTemp(base, "mothx-exec-*")
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	args := []string{"exec-server", "--workspace", host.projectDir, "--state-dir", state}
	if host.ssh != nil {
		args = host.ssh.arguments()
	} else if host.residence != nil {
		args = append(args, "--resident")
	} else {
		args = append(args, "--bound", "--run-id", runID)
	}
	cmd := exec.Command("/proc/self/fd/3", args...)
	if host.ssh != nil {
		cmd.Args[0] = "ssh"
	}
	cmd.ExtraFiles = []*os.File{binary}
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + os.Getenv("HOME"), "LANG=C"}
	cmd.Dir = state
	cmd.Stdin = requests
	if replies != nil {
		cmd.Stdout = replies
	}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(state)
		return nil, ErrBackendUnavailable
	}
	service := &execService{process: cmd.Process, done: make(chan struct{})}
	go func() {
		service.err = errors.Join(cmd.Wait(), os.RemoveAll(state))
		close(service.done)
	}()
	return service, nil
}

func (host *execHost) openClient(runID, agent string) (*execClient, error) {
	if host.residence != nil {
		return host.residence.open(host, runID, agent)
	}
	requests, input, err := os.Pipe()
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	defer requests.Close()
	output, replies, err := os.Pipe()
	if err != nil {
		_ = input.Close()
		return nil, ErrBackendUnavailable
	}
	defer replies.Close()
	service, err := host.startServer(runID, requests, replies)
	if err != nil {
		_ = input.Close()
		_ = output.Close()
		return nil, err
	}
	client := &execClient{input: input, output: output}
	client.stop = sync.OnceValue(func() error {
		_ = input.Close()
		_ = output.Close()
		return service.wait()
	})
	return client, nil
}

func (host *execHost) connect(ctx context.Context, runID, agent string, binding []byte, digest string) (*execClient, error) {
	client, err := host.openClient(runID, agent)
	if err != nil {
		return nil, err
	}
	client.runID, client.digest = runID, digest
	client.reader = bufio.NewReaderSize(client.output, execHelloLimit)
	var hello execHello
	if client.input.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
		return nil, client.fail()
	}
	if _, err := client.input.Write(append(binding, '\n')); err != nil {
		return nil, client.fail()
	}
	if err := client.call(ctx, execMessage{Op: "hello"}, &hello); err != nil || !host.accepts(hello, runID, digest) {
		_ = client.Close()
		return nil, fmt.Errorf("%w: exec-server requires a compatible bound handshake", ErrBackendUnavailable)
	}
	client.instance = hello.Instance
	return client, nil
}

func (client *execClient) Close() error { return client.stop() }

func (client *execClient) fail() error {
	_ = client.Close()
	return errExecUnknown
}

func (client *execClient) call(ctx context.Context, message execMessage, result any) error {
	client.mu.Lock()
	defer client.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	message.Version, message.ID, message.RunID = 1, rand.Text(), client.runID
	if message.Op != "hello" {
		message.Instance, message.Binding = client.instance, client.digest
	}
	data, err := json.Marshal(message)
	if err != nil || len(data) >= execHelloLimit {
		return ErrPolicyRejected
	}
	deadline := time.Now().Add(10 * time.Second)
	if earlier, ok := ctx.Deadline(); ok && earlier.Before(deadline) {
		deadline = earlier
	}
	if client.input.SetWriteDeadline(deadline) != nil || client.output.SetReadDeadline(deadline) != nil {
		return client.fail()
	}
	if _, err := client.input.Write(append(data, '\n')); err != nil {
		return client.fail()
	}
	frame, err := client.reader.ReadSlice('\n')
	if err != nil {
		return client.fail()
	}
	var response struct {
		Version int            `json:"version"`
		ID      string         `json:"id"`
		Error   string         `json:"error"`
		Result  jsontext.Value `json:"result"`
	}
	if json.Unmarshal(frame, &response) != nil || response.Version != 1 || response.ID != message.ID {
		return client.fail()
	}
	switch response.Error {
	case "":
		if response.Result.Kind() != '{' || json.Unmarshal(response.Result, result) != nil {
			return client.fail()
		}
		return nil
	case "invalid_command", "invalid_workdir", "workspace_changed", "job_limit", "record_limit", "invalid_input", "stale_input", "stdin_closed", "stdin_unavailable", "request_conflict", "call_conflict":
		return fmt.Errorf("%w: exec-server %s", ErrPolicyRejected, response.Error)
	case "start_failed":
		return errors.New("exec-server failed to start sandbox command")
	case "delivery_unknown":
		return errors.New("exec-server input delivery uncertain, do not retry")
	default:
		return client.fail()
	}
}

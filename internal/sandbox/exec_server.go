package sandbox

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const execHelloLimit = 64 << 10

type execHelloOutput struct {
	data   []byte
	cancel context.CancelFunc
}

func (output *execHelloOutput) Write(chunk []byte) (int, error) {
	if len(chunk) > execHelloLimit-len(output.data) {
		output.cancel()
		return 0, errors.New("exec-server response too large")
	}
	output.data = append(output.data, chunk...)
	return len(chunk), nil
}

func ProbeHosting(ctx context.Context, backend Sandbox) error {
	host, ok := backend.(interface{ probeHosting(context.Context) error })
	if !ok {
		return errors.New("no hosted command backend configured")
	}
	probe, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return host.probeHosting(probe)
}

func ProbeExecServer(ctx context.Context, executable, workspace string) error {
	if runtime.GOOS != "linux" {
		return errors.New("local exec-server requires Linux")
	}
	binary, root, err := execServerPaths(executable, workspace)
	if err != nil {
		return err
	}
	state, err := os.MkdirTemp("", "mothx-exec-probe-*")
	if err != nil {
		return errors.New("cannot create private exec-server probe directory")
	}
	defer os.RemoveAll(state)
	probe, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	output := execHelloOutput{cancel: cancel}
	cmd := exec.CommandContext(probe, binary, "exec-server", "--workspace", root, "--run-id", "doctor", "--mode", "standard", "--state-dir", state)
	cmd.Dir = state
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "HOME=" + state}
	cmd.Stdin = strings.NewReader(`{"version":1,"op":"hello","id":"hello","runId":"doctor"}` + "\n")
	cmd.Stdout = &output
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if errors.Is(probe.Err(), context.DeadlineExceeded) {
			return errors.New("exec-server handshake timed out")
		}
		return errors.New("exec-server handshake failed; check Runner version and bwrap availability")
	}
	if !validExecHello(output.data, root) {
		return errors.New("incompatible exec-server v1 handshake or sandbox capabilities")
	}
	return nil
}

func execServerPaths(executable, workspace string) (string, string, error) {
	if !filepath.IsAbs(executable) {
		return "", "", errors.New("provide an absolute path to a trusted mothx-runner executable")
	}
	root, err := filepath.EvalSymlinks(workspace)
	if err != nil || !filepath.IsAbs(root) || root == filepath.Dir(root) {
		return "", "", errors.New("invalid exec-server workspace")
	}
	binary, err := filepath.EvalSymlinks(executable)
	if err != nil || pathContains(root, executable) || pathContains(root, binary) {
		return "", "", errors.New("use an installed mothx-runner outside the workspace")
	}
	info, err := os.Stat(binary)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", "", errors.New("mothx-runner must be an executable file")
	}
	if info.Mode().Perm()&0022 != 0 {
		return "", "", errors.New("exec-server executable must not be group or world writable")
	}
	return binary, root, nil
}

type execHello struct {
	Instance       string         `json:"instance"`
	RunID          string         `json:"runId"`
	Workspace      string         `json:"workspace"`
	Target         string         `json:"target"`
	Platform       string         `json:"platform"`
	Backend        string         `json:"backend"`
	Mode           string         `json:"mode"`
	Scope          string         `json:"scope"`
	ProtectGit     bool           `json:"protectGit"`
	FailMode       string         `json:"failMode"`
	Network        string         `json:"network"`
	StdinPipe      bool           `json:"stdinPipe"`
	SeparateStderr bool           `json:"separateStderr"`
	PTY            *bool          `json:"pty"`
	Binding        string         `json:"binding"`
	Resident       bool           `json:"resident"`
	SSHTarget      string         `json:"sshTarget"`
	Services       jsontext.Value `json:"services"`
}

func validExecHello(data []byte, root string) bool {
	if !bytes.HasSuffix(data, []byte("\n")) || bytes.Count(data, []byte("\n")) != 1 {
		return false
	}
	var response struct {
		Version int       `json:"version"`
		ID      string    `json:"id"`
		Error   any       `json:"error"`
		Result  execHello `json:"result"`
	}
	if json.Unmarshal(data, &response) != nil || response.Version != 1 || response.ID != "hello" || response.Error != nil {
		return false
	}
	return !response.Result.Resident && response.Result.valid(root, "doctor", "", false)
}

func (hello execHello) valid(root, runID, binding string, pty bool) bool {
	return hello.Target == "local" && hello.SSHTarget == "" && hello.StdinPipe && hello.matches(root, runID, binding, pty)
}

func (hello execHello) matches(root, runID, binding string, pty bool) bool {
	return strings.TrimSpace(hello.Instance) != "" && hello.RunID == runID && hello.Workspace == root && hello.Binding == binding &&
		hello.Platform == "linux" && hello.Backend == "bwrap" &&
		hello.Mode == "standard" && hello.Scope == "command" && hello.ProtectGit && hello.FailMode == "require" &&
		hello.Network == "not-isolated" && hello.SeparateStderr && hello.PTY != nil && *hello.PTY == pty
}

package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
)

func TestPTYHandshake(test *testing.T) {
	host := &execHost{runnerSandbox: &runnerSandbox{filePolicy: filePolicy{projectDir: "/work"}}, pty: true}
	hello := execHello{Instance: "instance", RunID: "run", Workspace: "/work", Target: "local", Platform: "linux", Backend: "bwrap", Mode: "standard", Scope: "command", ProtectGit: true, FailMode: "require", Network: "not-isolated", StdinPipe: true, SeparateStderr: true, Binding: "binding"}
	if host.accepts(hello, "run", "binding") {
		test.Fatal("accepted missing PTY capability")
	}
	enabled := false
	hello.PTY = &enabled
	if host.accepts(hello, "run", "binding") {
		test.Fatal("accepted pipe-only server")
	}
	enabled = true
	if !host.accepts(hello, "run", "binding") {
		test.Fatal("rejected negotiated PTY")
	}
	host.pty = false
	if host.accepts(hello, "run", "binding") {
		test.Fatal("accepted unsolicited PTY capability")
	}
}

func TestPTYOutputPages(test *testing.T) {
	data := []byte("A中文\x1b[31m\r\u009b\n\t\xff\xe4")
	for split := range len(data) + 1 {
		process := new(execProcess)
		first := process.terminalOutput(append([]byte(nil), data[:split]...), false)
		last := process.terminalOutput(append([]byte(nil), data[split:]...), true)
		if got := string(first) + string(last); got != "A中文?[31m???\n\t??" || len(got) != len(data) {
			test.Fatalf("split %d: %q", split, got)
		}
	}
}

func TestExecHostPolicy(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MOTHX_DIR", t.TempDir())
	backend := NewManagerWithOptions(root, Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	policy, err := backend.policy(t.Context(), ExecOpts{})
	if err != nil || !hostPolicySupported(policy, root) {
		t.Fatalf("ordinary policy rejected: %v", err)
	}
	for _, mutate := range []func(*runner.Policy){
		func(policy *runner.Policy) { policy.Deny = []string{"/unrepresented"} },
		func(policy *runner.Policy) { policy.ExtraWritable = []string{"/extra"} },
		func(policy *runner.Policy) { policy.CredentialMask = nil },
		func(policy *runner.Policy) { policy.EnvMode = "inherit" },
		func(policy *runner.Policy) { policy.ProtectGit = false },
		func(policy *runner.Policy) { policy.Mode = runner.ModeNone },
	} {
		changed := policy
		mutate(&changed)
		if hostPolicySupported(changed, root) {
			t.Fatal("accepted an unsupported policy")
		}
	}
}

func TestExecLostExitReceipt(test *testing.T) {
	for _, cause := range []error{errExecUnknown, ErrPolicyRejected, context.DeadlineExceeded} {
		process := &execProcess{ctx: test.Context(), done: make(chan struct{}), err: cause}
		close(process.done)
		code, err := process.Wait()
		diagnostic := process.Diagnostic()
		if code != -1 || !errors.Is(err, cause) || !errors.Is(err, ErrDeliveryUnknown) || !diagnostic.ExitUnconfirmed || diagnostic.ReleaseUnconfirmed || diagnostic.Reason != "delivery-unknown" || diagnostic.RetrySafe {
			test.Fatalf("exit %d: %+v %v", code, diagnostic, err)
		}
	}
}

func TestExecLostReleaseReceipt(test *testing.T) {
	for code, reason := range map[int]string{0: "exited", 9: "nonzero-exit"} {
		process := &execProcess{
			ctx: test.Context(), done: make(chan struct{}), err: errExecUnknown,
			result: runner.Result{Reason: runner.TermExited, ExitCode: code, Backend: "bwrap", Enforcement: runner.EnforcementFull},
		}
		close(process.done)
		if actual, err := process.Wait(); actual != code || err != nil {
			test.Fatalf("confirmed exit %d changed to %d: %v", code, actual, err)
		}
		diagnostic := process.Diagnostic()
		if !diagnostic.ReleaseUnconfirmed || diagnostic.ExitUnconfirmed || diagnostic.Reason != reason || diagnostic.Backend != "bwrap" || diagnostic.RetrySafe {
			test.Fatalf("exit %d: %+v", code, diagnostic)
		}
	}
}

func TestExecLostStartReceipt(test *testing.T) {
	requests, input, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	defer requests.Close()
	defer input.Close()
	output, replies, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	defer output.Close()
	if err := replies.Close(); err != nil {
		test.Fatal(err)
	}
	client := &execClient{input: input, output: output, reader: bufio.NewReader(output), stop: input.Close}
	err = client.call(test.Context(), execMessage{Op: "start", Command: "echo once"}, &struct{}{})
	if !errors.Is(err, ErrDeliveryUnknown) || errors.Is(err, ErrBackendUnavailable) {
		test.Fatalf("lost start receipt: %v", err)
	}
	if err := requests.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		test.Fatal(err)
	}
	decoder := json.NewDecoder(requests)
	var sent execMessage
	if err := decoder.Decode(&sent); err != nil || sent.Op != "start" || sent.Command != "echo once" {
		test.Fatalf("start request: %+v %v", sent, err)
	}
	if err := decoder.Decode(&sent); !errors.Is(err, io.EOF) {
		test.Fatalf("expected disconnect without resend, got %v", err)
	}
}

func TestExecHostRejectsUnboundServer(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	directory := t.TempDir()
	binary := filepath.Join(directory, "old-runner")
	script := `#!/bin/sh
set -eu
log="` + directory + `/requests"
IFS= read -r binding
IFS= read -r hello
printf 'hello\n' >> "$log"
id=$(printf '%s' "$hello" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
printf '{"version":1,"id":"%s","result":{"instance":"old"}}\n' "$id"
if read -r extra; then printf 'unexpected\n' >> "$log"; fi
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	backend, err := NewManagerWithOptions(root, Options{ProtectGit: true}).GetForLevel(LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	bound, err := WithExecServer(backend, binary, nil)
	if err != nil {
		t.Fatal(err)
	}
	run := ContextWithRunTasks(t.Context(), "run")
	for _, call := range []string{"first", "second"} {
		ctx := ContextWithHostedAction(run, "agent", "policy", call)
		process, err := bound.(CommandStarter).StartCommand(ctx, "/bin/bash", "touch unexpected", ExecOpts{WorkDir: root, Timeout: time.Second * 5}, nil, nil)
		if process != nil || err == nil {
			t.Fatal("accepted an unbound handshake")
		}
		if call == "first" && (!errors.Is(err, ErrBackendUnavailable) || errors.Is(err, ErrDeliveryUnknown)) {
			t.Fatalf("handshake failed before start: %v", err)
		}
	}
	if log, err := os.ReadFile(filepath.Join(directory, "requests")); err != nil || string(log) != "hello\n" {
		t.Fatalf("expected one handshake and no retry: %q %v", log, err)
	}
	if _, err := os.Stat(filepath.Join(root, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unbound command executed locally")
	}
}

func TestExecHostIntegration(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted Runner binary")
	}
	root, configDir := t.TempDir(), t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HOST_PERMITTED", "parent")
	t.Setenv("HOST_OMITTED", "must-not-pass")
	t.Setenv("TMPDIR", t.TempDir())
	for _, name := range []string{".git", "sub", "restricted"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "restricted", "private"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithOptions(root, Options{ProtectGit: true, DeniedPaths: []string{"restricted"}, PassEnv: []string{"HOST_PERMITTED"}})
	backend, err := manager.GetForLevel(LevelStandard)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := WithExecServer(backend, binary, nil)
	if err != nil {
		t.Fatal(err)
	}
	host := bound.(*execHost)
	if !Hosted(bound) || Capabilities(bound).HostIdentity == "" || Hosted(backend) {
		t.Fatal("hosting not isolated from default backend")
	}
	parent, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	run := ContextWithRunTasks(parent, "run")
	action := func(agent, call string) context.Context { return ContextWithHostedAction(run, agent, "policy", call) }
	opts := ExecOpts{WorkDir: root, Timeout: 8 * time.Second, EnvVars: map[string]string{"HOST_OVERRIDE": "overlay"}}
	runCommand := func(ctx context.Context, command string, options ExecOpts) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		process, err := host.StartCommand(ctx, "/bin/bash", command, options, &stdout, &stderr)
		if err != nil {
			t.Fatal(err)
		}
		if code, err := process.Wait(); err != nil || code != 0 {
			t.Fatalf("hosted job: %d %v %s", code, err, stderr.String())
		}
		if diagnostic := process.(*execProcess).Diagnostic(); diagnostic.Backend != "bwrap" || diagnostic.Reason != "exited" {
			t.Fatalf("diagnostic: %+v", diagnostic)
		}
		return stdout.String()
	}
	const cache = `printf %s "$XDG_CACHE_HOME"`
	command := `test -n "$BASH_VERSION" && test "$HOST_PERMITTED:$HOST_OVERRIDE:$HOST_OMITTED" = parent:overlay: && test ! -e restricted/private && ! test -w .git && touch "$XDG_CACHE_HOME/created" && ` + cache
	first := runCommand(action("agent", "first"), command, opts)
	if first == "" || pathContains(root, first) {
		t.Fatal("invalid cache location")
	}
	sub := opts
	sub.WorkDir = filepath.Join(root, "sub")
	if got := runCommand(action("agent", "second"), `test "$(basename "$PWD")" = sub && test -e "$XDG_CACHE_HOME/created" && `+cache, sub); got != first {
		t.Fatal("same agent lost cache")
	}
	if got := runCommand(action("child", "first"), `test ! -e "$XDG_CACHE_HOME/created" && `+cache, opts); got == first {
		t.Fatal("shared cache with another agent")
	}
	reject := func(ctx context.Context, options ExecOpts) {
		t.Helper()
		if process, err := host.StartCommand(ctx, "/bin/bash", "touch unexpected", options, nil, nil); err == nil || process != nil {
			t.Fatal("unexpected hosted start")
		}
	}
	reject(run, opts)
	reject(action("agent", "first"), opts)
	reject(ContextWithGitAccess(action("agent", "git"), true), opts)
	reject(ContextWithHostedAction(run, "agent", "changed", "third"), opts)
	changed := opts
	changed.EnvVars = map[string]string{"HOST_OVERRIDE": "other"}
	reject(action("agent", "overlay"), changed)
	changed = opts
	changed.WorkDir = configDir
	reject(action("agent", "outside"), changed)
	var stderr bytes.Buffer
	process, err := host.StartCommand(action("agent", "fail"), "/bin/bash", "printf failure >&2; exit 9", opts, nil, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if code, err := process.Wait(); err != nil || code != 9 || stderr.String() != "failure" || process.(*execProcess).Diagnostic().Reason != "nonzero-exit" {
		t.Fatalf("nonzero: %d %s %v", code, stderr.String(), err)
	}
	ctx, stop := context.WithCancel(action("agent", "sleep"))
	sleeping, err := host.StartCommand(ctx, "/bin/bash", "sleep 20", opts, nil, nil)
	stop()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sleeping.Wait(); err == nil || sleeping.(*execProcess).Diagnostic().Reason != "canceled" {
		t.Fatalf("cancel: %v", err)
	}
	if err := sleeping.(*execProcess).client.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := host.StartCommand(action("agent", "disconnected"), "/bin/bash", "touch unexpected", opts, nil, nil); !errors.Is(err, errExecUnknown) {
		t.Fatalf("reconnected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("rejected action ran")
	}
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		entries, err := os.ReadDir(os.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		remaining := false
		for _, entry := range entries {
			remaining = remaining || strings.HasPrefix(entry.Name(), "mothx-exec-")
		}
		if !remaining {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("leaked server state")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

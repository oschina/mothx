package sandbox

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/platform"
)

type sshOutputSignal chan string

func (signal sshOutputSignal) Write(data []byte) (int, error) {
	signal <- string(data)
	return len(data), nil
}

func TestSSHPolicyCompatibility(test *testing.T) {
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("VIBECODING_SANDBOX_PASS_ENV", "")
	project := test.TempDir()
	seedGitMetadata(test, project)
	previous := []string{"/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"}
	for _, sample := range []struct {
		denied       []string
		remoteOK     bool
		passwdMasked bool
	}{
		{platform.DeniedPaths(), true, false},
		{previous, true, true},
		{append(previous, filepath.Join(project, ".ssh")), false, true},
	} {
		if sshDeniedPathsSupported(sample.denied) != sample.remoteOK {
			test.Fatalf("unexpected remote compatibility for %v", sample.denied)
		}
		manager := NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: sample.denied})
		backend := manager.sandboxes[LevelStandard].(*runnerSandbox)
		scope, err := backend.GitWriteScope(test.Context())
		if err != nil {
			test.Fatal(err)
		}
		policy, err := backend.policy(ContextWithGitScope(test.Context(), scope), ExecOpts{})
		if err != nil {
			test.Fatal(err)
		}
		if slices.Contains(policy.CredentialMask, "/etc/passwd") != sample.passwdMasked || slices.Contains(policy.EnvAllow, "SSH_AUTH_SOCK") {
			test.Fatal("Git approval changed the UID mask or granted agent access")
		}
		for _, path := range append(slices.Clone(sample.denied), "/etc/shadow", "/etc/gshadow", "/root") {
			if !slices.Contains(policy.CredentialMask, path) {
				test.Errorf("lost mask for %s", path)
			}
		}
	}
}

func TestSSHTransport(t *testing.T) {
	t.Run("on-demand", func(test *testing.T) { testSSHTransport(test, nil, false) })
	t.Run("resident", func(test *testing.T) { testSSHTransport(test, new(ExecResidence), false) })
}

func testSSHTransport(t *testing.T, residence *ExecResidence, loopback bool) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted local Runner")
	}
	local, remote, directory := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("MOTHX_EXEC_SERVER", "")
	t.Setenv("MOTHX_EXEC_SERVER_RESIDENT", "")
	t.Setenv("LOCAL_TEST_VALUE", "local-only")
	account, err := user.Current()
	if err != nil || account.Uid == "0" {
		t.Skip("requires a non-root account")
	}
	target := SSHTarget{Name: account.Username + "@lab.invalid", Workspace: remote, Resident: residence != nil}
	if loopback {
		target.Name = account.Username + "@127.0.0.1"
	}
	flags := ""
	t.Setenv("MOTHX_SSH_RESIDENT", "")
	if residence != nil {
		defer residence.Close()
		t.Setenv("MOTHX_SSH_RESIDENT", "1")
		flags = " --resident"
	}
	t.Setenv("MOTHX_SSH_TARGET", target.Name)
	t.Setenv("MOTHX_SSH_WORKSPACE", remote)
	manager := NewManagerWithOptions(local, Options{ProtectGit: true, DeniedPaths: platform.DeniedPaths()})
	backend, err := manager.SSHBackend(target, residence)
	if err != nil {
		t.Fatal(err)
	}
	host := backend.(*execHost)
	stub := filepath.Join(directory, "ssh")
	log := filepath.Join(directory, "calls")
	command := "'" + binary + "' exec-server" + flags + " --ssh-target '" + target.Name + "' --workspace '" + remote + "'"
	if loopback {
		command = loopbackSSH(t, target, command)
	}
	script := "#!/bin/sh\nset -eu\nprintf '%s\\n' \"$*\" >> '" + log + "'\nexec " + command + "\n"
	if err := os.WriteFile(stub, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	host.binary = stub
	host.file, err = os.Stat(stub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(remote, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	probe := *host
	if residence != nil {
		probe.residence = new(ExecResidence)
		defer probe.residence.Close()
	}
	if err := ProbeHosting(ctx, &probe); err != nil {
		t.Fatal(err)
	}
	if probe.residence != nil {
		probe.residence.Close()
	}
	if entries, err := os.ReadDir(remote); err != nil || len(entries) != 1 || entries[0].Name() != ".git" {
		t.Fatalf("probe modified workspace: %v %v", entries, err)
	}
	if args, err := os.ReadFile(log); err != nil || string(args) != strings.Join(target.arguments(), " ")+"\n" {
		t.Fatalf("unexpected probe: %q %v", args, err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	run := ContextWithRunTasks(ctx, "run")
	action := func(call string) context.Context { return ContextWithHostedAction(run, "agent", "policy", call) }
	opts := ExecOpts{WorkDir: remote, Timeout: 8 * time.Second}
	if host.CommandShell() != "/bin/sh" {
		t.Fatal("SSH must use the remote POSIX shell")
	}
	if process, err := host.StartCommand(action("wrong-shell"), "/bin/bash", "touch unexpected", opts, nil, nil); !errors.Is(err, ErrPolicyRejected) || process != nil {
		t.Fatal("accepted an unbound remote interpreter")
	}
	for _, bad := range []ExecOpts{{WorkDir: local, Timeout: time.Second}, {WorkDir: remote, Timeout: time.Second, HostedInput: true}, {WorkDir: remote, Timeout: time.Second, EnvVars: map[string]string{"LOCAL_TEST_VALUE": "local-only"}}} {
		if process, err := host.StartCommand(action("bad"), "/bin/sh", "touch unexpected", bad, nil, nil); err == nil || process != nil {
			t.Fatal("accepted unsupported SSH options")
		}
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("invalid options opened transport")
	}
	var stdout, stderr bytes.Buffer
	process, err := host.StartCommand(action("start"), "/bin/sh", `test -z "$LOCAL_TEST_VALUE" && test ! -w .git && printf ok | cat > '中文 日志' && cat '中文 日志' > marker && pwd`, opts, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if code, err := process.Wait(); code != 0 || err != nil || strings.TrimSpace(stdout.String()) != remote {
		t.Fatalf("exit %d: %v %q %q", code, err, stdout.String(), stderr.String())
	}
	if content, err := os.ReadFile(filepath.Join(remote, "marker")); err != nil || string(content) != "ok" {
		t.Fatal("remote output missing")
	}
	if _, err := os.Stat(filepath.Join(local, "marker")); !os.IsNotExist(err) {
		t.Fatal("local file changed")
	}
	job, stop := context.WithCancel(action("stop"))
	sleeping, err := host.StartCommand(job, "/bin/sh", "sleep 30", opts, nil, nil)
	stop()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sleeping.Wait(); err == nil || sleeping.(*execProcess).Diagnostic().Reason != "canceled" {
		t.Fatalf("cancel: %v", err)
	}
	if residence != nil {
		first := process.(*execProcess).client
		second := ContextWithHostedAction(ContextWithRunTasks(ctx, "second"), "agent", "policy", "start")
		partial := make(sshOutputSignal, 1)
		active, err := host.StartCommand(second, "/bin/sh", "printf x && sleep 30", opts, partial, nil)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case data := <-partial:
			if data != "x" {
				t.Fatalf("unexpected output: %q", data)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		next := active.(*execProcess).client
		if first.instance == next.instance || first.remote != next.remote || first.channel == next.channel {
			t.Fatal("expected independent channels on a single connection")
		}
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}
		duplicate := ContextWithHostedAction(ContextWithRunTasks(ctx, "run"), "agent", "policy", "again")
		if _, err := host.StartCommand(duplicate, "/bin/sh", "touch unexpected", opts, nil, nil); !errors.Is(err, ErrPolicyRejected) {
			t.Fatalf("duplicate lease: %v", err)
		}
		check := ContextWithHostedAction(second, "agent", "policy", "check")
		other, err := host.StartCommand(check, "/bin/sh", "true", opts, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if code, err := other.Wait(); code != 0 || err != nil {
			t.Fatalf("sibling failed: %d %v", code, err)
		}
		residence.Close()
		if _, err := active.Wait(); !errors.Is(err, errExecUnknown) || host.IsAvailable() || residence.service.err != nil {
			t.Fatalf("session close: %v service=%v", err, residence.service.err)
		}
		if diagnostic := active.(*execProcess).Diagnostic(); !diagnostic.ExitUnconfirmed || diagnostic.RetrySafe || diagnostic.ReleaseUnconfirmed {
			t.Fatalf("lost exit after partial SSH output: %+v", diagnostic)
		}
	}
	if err := process.(*execProcess).client.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := host.StartCommand(action("late"), "/bin/sh", "touch unexpected", opts, nil, nil); !errors.Is(err, errExecUnknown) && !(target.Resident && errors.Is(err, ErrPolicyRejected)) {
		t.Fatalf("disconnect: %v", err)
	}
	args, err := os.ReadFile(log)
	if err != nil || string(args) != strings.Join(target.arguments(), " ")+"\n" || strings.Contains(string(args), remote) {
		t.Fatalf("unexpected SSH invocation: %q %v", args, err)
	}
	if _, err := os.Stat(filepath.Join(remote, "unexpected")); !os.IsNotExist(err) {
		t.Fatal("replayed after disconnect")
	}
}

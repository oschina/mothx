package sandbox

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/platform"
)

func TestSSHTransport(t *testing.T) {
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
	target := SSHTarget{Name: account.Username + "@lab.invalid", Workspace: remote}
	t.Setenv("MOTHX_SSH_TARGET", target.Name)
	t.Setenv("MOTHX_SSH_WORKSPACE", remote)
	manager := NewManagerWithOptions(local, Options{ProtectGit: true, DeniedPaths: platform.DeniedPaths()})
	backend, err := manager.SSHBackend(target)
	if err != nil {
		t.Fatal(err)
	}
	host := backend.(*execHost)
	stub := filepath.Join(directory, "ssh")
	log := filepath.Join(directory, "calls")
	script := "#!/bin/sh\nset -eu\nprintf '%s\\n' \"$*\" >> '" + log + "'\nexec '" + binary + "' exec-server --ssh-target '" + target.Name + "' --workspace '" + remote + "'\n"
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
	run := ContextWithRunTasks(ctx, "run")
	action := func(call string) context.Context { return ContextWithHostedAction(run, "agent", "policy", call) }
	opts := ExecOpts{WorkDir: remote, Timeout: 8 * time.Second}
	for _, bad := range []ExecOpts{{WorkDir: local, Timeout: time.Second}, {WorkDir: remote, Timeout: time.Second, HostedInput: true}, {WorkDir: remote, Timeout: time.Second, EnvVars: map[string]string{"LOCAL_TEST_VALUE": "local-only"}}} {
		if process, err := host.StartCommand(action("bad"), "/bin/sh", "touch unexpected", bad, nil, nil); err == nil || process != nil {
			t.Fatal("accepted unsupported SSH options")
		}
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("invalid options opened transport")
	}
	var stdout, stderr bytes.Buffer
	process, err := host.StartCommand(action("start"), "/bin/sh", `test -z "$LOCAL_TEST_VALUE" && test ! -w .git && printf ok > marker && pwd`, opts, &stdout, &stderr)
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
	if err := process.(*execProcess).client.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := host.StartCommand(action("late"), "/bin/sh", "touch unexpected", opts, nil, nil); !errors.Is(err, errExecUnknown) {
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

package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testExecHello = `{"version":1,"id":"hello","result":{"instance":"server-test","runId":"doctor","workspace":"/work","target":"local","platform":"linux","backend":"bwrap","mode":"standard","scope":"command","protectGit":true,"failMode":"require","network":"not-isolated","stdinPipe":true,"separateStderr":true,"pty":false}}` + "\n"

func TestExecServerHandshake(t *testing.T) {
	if !validExecHello([]byte(testExecHello), "/work") {
		t.Fatal("valid handshake rejected")
	}
	for _, change := range [][2]string{
		{`"version":1`, `"version":2`}, {`"id":"hello"`, `"id":"other"`},
		{`"result"`, `"error":"denied","result"`}, {`"server-test"`, `""`},
		{"doctor", "another"}, {"/work", "/other"}, {"local", "remote"}, {"linux", "windows"},
		{"bwrap", "none"}, {"standard", "none"}, {"command", "session"}, {"require", "allow"},
		{`"protectGit":true`, `"protectGit":false`}, {`"pty":false`, `"pty":true`},
		{`,"pty":false`, ""}, {"not-isolated", "unknown"}, {`"stdinPipe":true`, `"stdinPipe":false`},
		{`"separateStderr":true`, `"separateStderr":false`}, {`"version":1`, `"version":2,"version":1`},
		{"\n", ""}, {"\n", "\n" + testExecHello},
	} {
		if validExecHello([]byte(strings.Replace(testExecHello, change[0], change[1], 1)), "/work") {
			t.Errorf("accepted %q", change)
		}
	}
}

func TestExecServerProbe(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("local Linux only")
	}
	workspace, install, temp := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("MOTHX_PROBE_PRIVATE", "private")
	binary := filepath.Join(install, "runner")
	write := func(path, script string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	script := `[ "$1" = exec-server ] && [ "$2" = --workspace ] || exit 1
[ "$HOME" = "$PWD" ] && ! printenv MOTHX_PROBE_PRIVATE || exit 1
IFS= read -r request
[ "$request" = '{"version":1,"op":"hello","id":"hello","runId":"doctor"}' ]
if read -r extra; then exit 1; fi
printf '%s\n' '` + strings.TrimSpace(strings.Replace(testExecHello, "/work", workspace, 1)) + `'
`
	write(binary, script)
	if err := ProbeExecServer(t.Context(), binary, workspace); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(workspace, "runner")
	write(local, script)
	link := filepath.Join(install, "alias")
	if err := os.Symlink(local, link); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"runner", workspace, local, link} {
		if err := ProbeExecServer(t.Context(), invalid, workspace); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
	for _, invalid := range []string{"printf private >&2; printf private; exit 1", "head -c 65537 /dev/zero", script + "exit 1"} {
		write(binary, invalid)
		if err := ProbeExecServer(t.Context(), binary, workspace); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("unsafe probe result: %v", err)
		}
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatalf("probe state: %v %v", entries, err)
	}
}

func TestExecServerRunnerIntegration(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted local Runner binary")
	}
	if err := ProbeExecServer(t.Context(), binary, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

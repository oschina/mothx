package main

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestEmbeddedExecServer(test *testing.T) {
	if runtime.GOOS != "linux" {
		checkExecServerCommand(test, []string{"--workspace", test.TempDir(), "--run-id", "test"}, 125, "exec-server unavailable")
		return
	}
	checkExecServerCommand(test, []string{"--help"}, 0, "ssh-target")
	checkExecServerCommand(test, []string{"--workspace", test.TempDir(), "--mode", "none", "--run-id", "test"}, 2, "Usage")
	checkExecServerCommand(test, []string{"--resident", "--ssh-target", "builder@lab", "--workspace", test.TempDir(), "--state-dir", test.TempDir()}, 2, "Usage")
	checkExecServerCommand(test, []string{"--workspace", test.TempDir(), "--run-id", "test", "--bound"}, 125, "binding")
}

func checkExecServerCommand(test *testing.T, args []string, wantCode int, wantDiagnostic string) {
	test.Helper()
	root := newRootCommand(nil, nil)
	root.SetArgs(append([]string{"exec-server"}, args...))
	root.SetIn(strings.NewReader(""))
	var output, diagnostic strings.Builder
	root.SetOut(&output)
	root.SetErr(&diagnostic)
	err := root.ExecuteContext(test.Context())
	var status execServerExit
	if err != nil && !errors.As(err, &status) {
		test.Fatal(err)
	}
	if int(status) != wantCode || output.Len() != 0 || !strings.Contains(diagnostic.String(), wantDiagnostic) || strings.Contains(diagnostic.String(), "Error: exec-server exited") {
		test.Fatalf("%v: status=%d stdout=%q stderr=%q", args, int(status), output.String(), diagnostic.String())
	}
}

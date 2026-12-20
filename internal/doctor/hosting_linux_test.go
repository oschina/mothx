package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
)

func checkHosting(cwd string, settings *config.Settings, probe bool) Check {
	return hostingCheck(agentruntime.InspectHosting(context.Background(), cwd, settings, probe))
}

func hostingWorkspace(test *testing.T) string {
	test.Helper()
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		test.Setenv(key, "")
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	return test.TempDir()
}

func TestHostingConfiguration(test *testing.T) {
	cwd := hostingWorkspace(test)
	settings := config.DefaultSettings()
	if check := checkHosting(cwd, settings, false); check.Status != StatusOK || !strings.Contains(check.Detail, "default") {
		test.Fatal(check)
	}
	test.Setenv("MOTHX_SSH_TARGET", "user@private.invalid")
	test.Setenv("MOTHX_SSH_WORKSPACE", "/srv/private")
	test.Setenv("MOTHX_SSH_RESIDENT", "1")
	if _, err := os.Stat("/usr/bin/ssh"); err == nil {
		check := checkHosting(cwd, settings, false)
		if check.Status != StatusOK || !strings.Contains(check.Detail, "target=ssh, resident=true, configuration only") || strings.Contains(check.Detail, "private") {
			test.Fatal(check)
		}
	}
	test.Setenv("MOTHX_EXEC_SERVER", "/private")
	if check := checkHosting(cwd, settings, true); check.Status != StatusError || !strings.Contains(check.Detail, "cannot combine") || strings.Contains(check.Detail, "private") {
		test.Fatal(check)
	}
}

func TestHostingOptIn(test *testing.T) {
	cwd := hostingWorkspace(test)
	install := test.TempDir()
	executable := filepath.Join(install, "runner")
	log := filepath.Join(install, "calls")
	script := "#!/bin/sh\nhead -n 2 > '" + log + "'\nprintf 'private-error' >&2\nprintf 'private-output\\n'\n"
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("MOTHX_EXEC_SERVER", executable)
	settings := config.DefaultSettings()
	if check := checkHosting(cwd, settings, false); check.Status != StatusOK {
		test.Skip(check.Detail)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		test.Fatal("started runner during configuration check")
	}
	check := checkHosting(cwd, settings, true)
	if check.Status != StatusError || check.Fix == "" || strings.Contains(check.Detail, "private") {
		test.Fatal(check)
	}
	if _, err := os.Stat(log); err != nil {
		test.Fatal(err)
	}
}

func TestHostingLocalIntegration(test *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		test.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted Runner")
	}
	cwd := hostingWorkspace(test)
	test.Setenv("MOTHX_EXEC_SERVER", binary)
	for _, resident := range []string{"", "1"} {
		test.Setenv("MOTHX_EXEC_SERVER_RESIDENT", resident)
		for _, terminal := range []string{"", "1"} {
			test.Setenv("MOTHX_EXEC_SERVER_PTY", terminal)
			check := checkHosting(cwd, config.DefaultSettings(), true)
			if check.Status != StatusOK || !strings.Contains(check.Detail, "bound v1 handshake verified") || strings.Contains(check.Detail, "resident=true") != (resident == "1") || strings.Contains(check.Detail, "pty=line") != (terminal == "1") {
				test.Fatal(check)
			}
		}
	}
}

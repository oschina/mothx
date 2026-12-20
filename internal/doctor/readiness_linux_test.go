package doctor

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/startvibecoding/mothx-runner/runner"
	"golang.org/x/sys/unix"
)

func TestManagedReadinessDiagnostic(test *testing.T) {
	workspace := hostingWorkspace(test)
	directory := test.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		test.Fatal(err)
	}
	binary := filepath.Join(directory, "runner")
	marker := filepath.Join(directory, "started")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("MOTHX_EXEC_SERVER", binary)
	if check := checkByID(test, Run(workspace, "test"), "sandbox.hosting"); check.Status != StatusOK {
		test.Skip(check.Detail)
	}
	inspect := func(cwd, code string, configured ...string) {
		test.Helper()
		report := RunWithOptions(Options{CWD: cwd, CheckReadiness: true, Version: "test"})
		check := checkByID(test, report, "sandbox.readiness")
		if check.Readiness == nil || check.Readiness.Code != code || !slices.Equal(check.Readiness.Configured, configured) {
			test.Fatalf("want %s %v, got %+v (%s)", code, configured, check.Readiness, check.Detail)
		}
		if code == "valid" {
			if check.Status != StatusOK || !strings.Contains(check.Detail, "readiness unknown") {
				test.Fatal(check)
			}
		} else if report.OK || check.Status != StatusError || check.Fix == "" {
			test.Fatal(check)
		}
		encoded, err := json.Marshal(check)
		if err != nil || strings.Contains(string(encoded), directory) || strings.Contains(string(encoded), "private-socket") || strings.Contains(string(encoded), "hostIdentity") {
			test.Fatal("diagnostic must not expose target data")
		}
		services := checkByID(test, report, "sandbox.services")
		if services.Status != StatusSkip || services.Services == nil || len(services.Services.Queries) != 0 {
			test.Fatal("configuration check granted a service capability")
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			test.Fatal("passive check started exec-server")
		}
	}
	inspect(workspace, "profile_missing")
	for _, key := range []string{"MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET"} {
		test.Setenv(key, "1")
		inspect(workspace, "unsupported_host")
		test.Setenv(key, "")
	}
	profile := binary + ".readiness.json"
	if err := os.Symlink(binary, profile); err != nil {
		test.Fatal(err)
	}
	inspect(workspace, "unsafe_profile")
	if err := os.Remove(profile); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(profile, []byte(`{"version":1,"socket":"private-socket"}`), 0600); err != nil {
		test.Fatal(err)
	}
	inspect(workspace, "profile_rejected")
	if err := os.Remove(profile); err != nil {
		test.Fatal(err)
	}
	socket := filepath.Join(directory, "private-socket")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	publication, err := runner.PublishExecReadiness(profile, workspace, runner.ReadinessServices{Podman: &runner.ReadinessService{
		Socket: socket, UID: uint32(os.Geteuid()), PID: int32(os.Getpid()),
	}})
	if err != nil {
		test.Fatal(err)
	}
	defer publication.Revoke()
	inspect(workspace, "valid", "podman")
	inspect(test.TempDir(), "profile_rejected")
	if err := os.Chmod(directory, 0770); err != nil {
		test.Fatal(err)
	}
	inspect(workspace, "unsafe_directory")
	if err := os.Chmod(directory, 0700); err != nil {
		test.Fatal(err)
	}
	if err := publication.Revoke(); err != nil {
		test.Fatal(err)
	}
	inspect(workspace, "profile_missing")
	file, err := listener.File()
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	if count, err := unix.Poll([]unix.PollFd{{Fd: int32(file.Fd()), Events: unix.POLLIN}}, 0); err != nil || count != 0 {
		test.Fatalf("unexpected service connection: count=%d err=%v", count, err)
	}
}

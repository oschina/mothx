package sandbox

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecHostResident(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		t.Skip("set MOTHX_TEST_EXEC_SERVER to a trusted Runner binary")
	}
	workspace, state := t.TempDir(), t.TempDir()
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", state)
	backend, err := NewManagerWithOptions(workspace, Options{ProtectGit: true}).GetForLevel(LevelStandard)
	if err != nil {
		t.Fatal(err)
	}
	residence := new(ExecResidence)
	t.Cleanup(residence.Close)
	resolve := func() *execHost {
		t.Helper()
		bound, err := WithExecServer(backend, binary, residence)
		if err != nil {
			t.Fatal(err)
		}
		return bound.(*execHost)
	}
	first := resolve()
	once, err := WithExecServer(backend, binary, nil)
	if err != nil || Capabilities(once).HostIdentity == Capabilities(first).HostIdentity || residence.service != nil {
		t.Fatalf("missing distinct, lazy resident backend: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	begin := func(id string) (context.Context, context.CancelFunc) {
		parent, stop := context.WithCancel(ctx)
		return ContextWithRunTasks(parent, id), stop
	}
	opts := ExecOpts{WorkDir: workspace, Timeout: 10 * time.Second}
	run := func(host *execHost, scope context.Context, id, command string) (string, *execClient) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		process, err := host.StartCommand(ContextWithHostedAction(scope, "agent", "policy", id), "/bin/sh", command, opts, &stdout, &stderr)
		if err != nil {
			t.Fatal(err)
		}
		if code, err := process.Wait(); code != 0 || err != nil {
			t.Fatalf("exit %d: %v %q", code, err, stderr.String())
		}
		return stdout.String(), process.(*execProcess).client
	}
	reject := func(host *execHost, id string) {
		t.Helper()
		scope, stop := begin(id)
		defer stop()
		process, err := host.StartCommand(ContextWithHostedAction(scope, "agent", "policy", "other"), "/bin/sh", "touch unexpected", opts, nil, nil)
		if err == nil || process != nil {
			t.Fatalf("accepted %s", id)
		}
	}
	scope, stop := begin("one")
	const cache = `printf %s "$XDG_CACHE_HOME"`
	before, initial := run(first, scope, "call", `touch "$XDG_CACHE_HOME/probe" && `+cache)
	service := residence.service
	if before == "" || service == nil {
		t.Fatal("missing service or cache")
	}
	stop()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(before); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cache survived run end")
		}
		time.Sleep(time.Millisecond * 10)
	}
	reject(first, "one")
	second := resolve()
	scope, stop = begin("two")
	defer stop()
	after, next := run(second, scope, "call", `test ! -e "$XDG_CACHE_HOME/probe" && `+cache)
	if after == "" || before == after || next.instance == initial.instance || service != residence.service {
		t.Fatal("service not reused or run state shared")
	}
	changed := *second
	changed.identity = "other"
	if changed.IsAvailable() {
		t.Fatal("incompatible target advertised as available")
	}
	reject(&changed, "changed")
	process, err := second.StartCommand(ContextWithHostedAction(scope, "agent", "policy", "job"), "/bin/sh", "sleep 30", opts, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	residence.Close()
	residence.Close()
	if _, err := process.Wait(); !errors.Is(err, errExecUnknown) || service.err != nil {
		t.Fatalf("close during job: %v, service: %v", err, service.err)
	}
	reject(second, "closed")
	if second.IsAvailable() {
		t.Fatal("closed service advertised as available")
	}
	if entries, err := os.ReadDir(state); err != nil || len(entries) != 0 {
		t.Fatalf("leaked service state: %v %v", entries, err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected side effect")
	}
}

func TestExecHostResidentFailedService(t *testing.T) {
	root, directory := t.TempDir(), t.TempDir()
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	binary := filepath.Join(directory, "old-runner")
	log := filepath.Join(directory, "starts")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\necho started >> '"+log+"'\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	backend, err := NewManagerWithOptions(root, Options{ProtectGit: true}).GetForLevel(LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	var residence ExecResidence
	defer residence.Close()
	host, err := WithExecServer(backend, binary, &residence)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"first", "again"} {
		ctx := ContextWithHostedAction(ContextWithRunTasks(t.Context(), run), "agent", "policy", "call")
		process, err := host.(CommandStarter).StartCommand(ctx, "/bin/bash", "touch unexpected", ExecOpts{WorkDir: root, Timeout: 5 * time.Second}, nil, nil)
		if err == nil || process != nil {
			t.Fatal("continued after service failure")
		}
	}
	select {
	case <-residence.service.done:
	case <-time.After(3 * time.Second):
		t.Fatal("failed service not reaped")
	}
	if host.IsAvailable() {
		t.Fatal("failed service advertised as available")
	}
	if _, err := WithExecServer(backend, binary, &residence); !errors.Is(err, ErrBackendUnavailable) {
		t.Fatalf("failure not surfaced on next resolution: %v", err)
	}
	if starts, err := os.ReadFile(log); err != nil || strings.Count(string(starts), "started") != 1 {
		t.Fatalf("expected exactly one startup: %q %v", starts, err)
	}
	if _, err := os.Stat(filepath.Join(root, "unexpected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("fell back to local command")
	}
}

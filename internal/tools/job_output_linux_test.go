package tools

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestHostedJobOutputIntegration(test *testing.T) {
	binary := os.Getenv("MOTHX_TEST_EXEC_SERVER")
	if binary == "" {
		test.Skip("requires a trusted local exec-server")
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("SHELL", "/bin/bash")
	root := test.TempDir()
	backend, err := sandbox.NewManagerWithOptions(root, sandbox.Options{ProtectGit: true}).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		test.Fatal(err)
	}
	host, err := sandbox.WithExecServer(backend, binary, nil)
	if err != nil {
		test.Fatal(err)
	}
	registry := NewRegistry(root, host)
	environment, err := registry.HostedCommandEnv(host)
	if err != nil {
		test.Fatal(err)
	}
	parent, cancel := context.WithTimeout(test.Context(), 15*time.Second)
	defer cancel()
	run := sandbox.ContextWithRunTasks(ContextWithRunSandbox(parent, host), "run")
	launch := sandbox.ContextWithHostedAction(environment.Bind(run), "agent", "policy", "launch")
	bash := NewBashTool(registry)
	jobs := NewJobsTool(registry, bash)
	command := `head -c 2097152 /dev/zero | tr '\000' x`
	result, err := bash.Execute(launch, map[string]any{"command": command, "yieldTimeMs": 0, "timeout": 10.0})
	if err != nil || !strings.Contains(result.Text, "[jobId]\n1\n") {
		test.Fatalf("start: %v", err)
	}
	job := bash.GetJobManager().GetJob(1)
	select {
	case <-job.finished:
	case <-parent.Done():
		test.Fatal(parent.Err())
	}
	var cursor, received int
	for {
		ctx := sandbox.ContextWithHostedAction(run, "agent", "policy", fmt.Sprintf("read-%d", cursor))
		page, err := jobs.Execute(ctx, map[string]any{"jobId": job.ID, "cursor": cursor})
		if err != nil || page.Diagnostic == nil || page.Diagnostic.Reason != "exited" {
			test.Fatalf("cursor %d: %+v %v", cursor, page.Diagnostic, err)
		}
		var next, dropped int
		var more bool
		if _, err := fmt.Sscanf(page.Text, "[jobId]\n1\n[cursor]\n%d\n[more]\n%t", &next, &more); err != nil {
			test.Fatal(err)
		}
		if _, gap, found := strings.Cut(page.Text, "[dropped_bytes]\n"); found {
			if _, err := fmt.Sscan(gap, &dropped); err != nil {
				test.Fatal(err)
			}
		}
		_, payload, _ := strings.Cut(page.Text, "STDOUT:\n")
		payload = strings.TrimSuffix(payload, "\n")
		if len(payload) > jobPageSize || strings.Trim(payload, "x") != "" || next <= cursor || next != cursor+dropped+len(payload) {
			test.Fatalf("cursor %d -> %d, dropped %d, received %d bytes", cursor, next, dropped, len(payload))
		}
		cursor = next
		received += len(payload)
		if !more {
			break
		}
	}
	if cursor != 2<<20 || received != jobOutputLimit {
		test.Fatalf("cursor %d, received %d, dropped %d", cursor, received, cursor-received)
	}
}

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestHostedJobOutputGap(t *testing.T) {
	output := newJobOutput(16)
	writer := output.writer(false).(jobWriter)
	_, _ = writer.Write([]byte("head"))
	writer.DropBytes(50)
	_, _ = writer.Write([]byte("tail"))
	page, err := output.read(t.Context(), 4, 16, 0)
	if err != nil || page.Dropped != 50 || page.Next != 58 || string(page.Stdout) != "tail" {
		t.Fatalf("gap: %+v %v", page, err)
	}
}

func TestHostedJobOutputKeepsPagesAcrossGaps(test *testing.T) {
	output := newJobOutput(16)
	stdout, stderr := output.writer(false).(jobWriter), output.writer(true).(jobWriter)
	io.WriteString(stdout, "head")
	io.WriteString(stderr, "warn")
	stdout.DropBytes(50)
	stdout.DropBytes(2)
	io.WriteString(stdout, "body")
	stderr.DropBytes(3)
	io.WriteString(stderr, "end")
	output.finish()

	for _, sample := range []struct {
		cursor, next, dropped int64
		stdout, stderr        string
		more                  bool
	}{
		{0, 8, 0, "head", "warn", true},
		{8, 64, 52, "body", "", true},
		{10, 64, 50, "body", "", true},
		{64, 70, 3, "", "end", false},
		{70, 70, 0, "", "", false},
	} {
		page, err := output.read(test.Context(), sample.cursor, jobPageSize, 0)
		if err != nil || !page.Done || page.More != sample.more || page.Dropped != sample.dropped || page.Next != sample.next || string(page.Stdout) != sample.stdout || string(page.Stderr) != sample.stderr {
			test.Errorf("cursor %d: %+v, %v", sample.cursor, page, err)
		}
	}
}

func TestHostedJobOutputWrapAndTrailingGap(test *testing.T) {
	output := newJobOutput(6)
	stdout := output.writer(false).(jobWriter)
	io.WriteString(stdout, "abcd")
	stdout.DropBytes(20)
	io.WriteString(stdout, "1234")
	page, err := output.read(test.Context(), 0, 6, 0)
	if err != nil || page.Dropped != 2 || page.Next != 4 || !page.More || string(page.Stdout) != "cd" {
		test.Fatalf("wrapped data before gap: %+v %v", page, err)
	}
	io.WriteString(stdout, "5678")
	stdout.DropBytes(10)
	output.finish()
	page, err = output.read(test.Context(), page.Next, 6, 0)
	if err != nil || page.Dropped != 22 || page.Next != 32 || !page.More || string(page.Stdout) != "345678" {
		test.Fatalf("gap plus expired data: %+v %v", page, err)
	}
	last, err := output.read(test.Context(), page.Next, 6, 0)
	if err != nil || last.Dropped != 10 || last.Next != 42 || last.More || !last.Done || len(last.Stdout) != 0 {
		test.Fatalf("trailing gap: %+v %v", last, err)
	}
}

func TestHostedJobOwner(t *testing.T) {
	ctx := sandbox.ContextWithRunTasks(t.Context(), "run")
	if sandbox.RunScopeFromContext(ctx) == nil {
		t.Skip("requires run-scoped tasks")
	}
	job := NewJobManager().addOwnedJob(nil, 0, "cat", nil, newJobOutput(8), sandbox.RunScopeFromContext(ctx), nil, inputOwner{"lead", "policy"}, "local exec-server")
	if job.visible(ctx) || job.visible(sandbox.ContextWithHostedAction(ctx, "child", "policy", "read")) || job.visible(sandbox.ContextWithHostedAction(ctx, "lead", "other", "kill")) || !job.visible(sandbox.ContextWithHostedAction(ctx, "lead", "policy", "read")) {
		t.Fatal("wrong hosted job visibility")
	}
}

func TestJobOutputCursor(t *testing.T) {
	output := newJobOutput(6)
	stdout, stderr := output.writer(false), output.writer(true)
	io.WriteString(stdout, "abcd")
	io.WriteString(stderr, "EFG")
	page, err := output.read(t.Context(), 0, 4, 0)
	if err != nil || string(page.Stdout) != "bcd" || string(page.Stderr) != "E" || page.Dropped != 1 || page.Next != 5 || !page.More || page.Done {
		t.Fatalf("first page: %+v %v", page, err)
	}
	io.WriteString(stdout, "0123456789")
	output.finish()
	last, err := output.read(t.Context(), page.Next, 100, time.Hour)
	if err != nil || string(last.Stdout) != "456789" || last.Dropped != 6 || last.Next != 17 || last.More || !last.Done || string(page.Stdout) != "bcd" {
		t.Fatalf("last page: %+v %v", last, err)
	}
	for _, cursor := range []int64{-1, 18} {
		if _, err := output.read(t.Context(), cursor, 10, 0); err == nil {
			t.Fatalf("accepted cursor %d", cursor)
		}
	}
}

func TestJobOutputUTF8Page(t *testing.T) {
	output := newJobOutput(jobPageSize + 10)
	prefix := strings.Repeat("x", jobPageSize-1)
	io.WriteString(output.writer(false), prefix)
	io.WriteString(output.writer(true), "完成")
	output.finish()
	first, err := output.read(t.Context(), 0, jobPageSize, 0)
	if err != nil || !first.More || first.Next != int64(len(prefix)) || len(first.Stderr) != 0 || string(first.Stdout) != prefix {
		t.Fatalf("split first page: cursor=%d stderr=%q err=%v", first.Next, first.Stderr, err)
	}
	last, err := output.read(t.Context(), first.Next, jobPageSize, 0)
	if err != nil || last.More || string(last.Stderr) != "完成" || last.Next != int64(len(prefix)+len("完成")) {
		t.Fatalf("second page: %+v, %v", last, err)
	}
}

func TestJobOutputLiveUTF8(test *testing.T) {
	for _, character := range []string{"é", "你", "🦋"} {
		for split := 1; split < len(character); split++ {
			output := newJobOutput(32)
			io.WriteString(output.writer(false), "ok"+character[:split])
			io.WriteString(output.writer(true), "err")
			first, err := output.read(test.Context(), 0, jobPageSize, 0)
			if err != nil || first.Next != 5 || first.More || first.Done || string(first.Stdout) != "ok" || string(first.Stderr) != "err" {
				test.Fatalf("%q split at %d: %+v %v", character, split, first, err)
			}
			for index := split; index < len(character); index++ {
				io.WriteString(output.writer(false), character[index:index+1])
			}
			last, err := output.read(test.Context(), first.Next, jobPageSize, 0)
			if err != nil || last.Next != 5+int64(len(character)) || last.More || last.Dropped != 0 || string(last.Stdout) != character || len(last.Stderr) != 0 {
				test.Fatalf("%q split at %d: %+v %v", character, split, last, err)
			}
		}
	}
}

func TestJobOutputUnfinishedUTF8(test *testing.T) {
	output := newJobOutput(16)
	io.WriteString(output.writer(true), "\xe4\xb8")
	page, err := output.read(test.Context(), 0, 16, 0)
	if err != nil || page.Next != 0 || page.More || len(page.Stderr) != 0 {
		test.Fatalf("incomplete rune: %+v %v", page, err)
	}
	output.finish()
	last, err := output.read(test.Context(), 0, 16, 0)
	if err != nil || last.Next != 2 || !last.Done || string(last.Stderr) != "\xe4\xb8" {
		test.Fatalf("unflushed bytes: %+v %v", last, err)
	}
}

func TestJobOutputUTF8Gap(test *testing.T) {
	output := newJobOutput(16)
	stdout, stderr := output.writer(false).(jobWriter), output.writer(true).(jobWriter)
	io.WriteString(stdout, "\xe4\xb8")
	io.WriteString(stderr, "\xe4\xb8")
	stdout.DropBytes(7)
	io.WriteString(stderr, "\xad")
	io.WriteString(stdout, "tail")
	page, err := output.read(test.Context(), 0, 16, 0)
	if err != nil || page.Next != 16 || page.Dropped != 9 || string(page.Stdout) != "tail" || string(page.Stderr) != "中" {
		test.Fatalf("cross-stream gap: %+v %v", page, err)
	}
}

func TestJobOutputReaders(t *testing.T) {
	for _, action := range []string{"cancel", "write", "finish"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			output := newJobOutput(100)
			results := make(chan error, 3)
			for range 3 {
				go func() {
					page, err := output.read(ctx, 0, 10, 5*time.Second)
					if action == "cancel" && errors.Is(err, context.Canceled) {
						results <- nil
						return
					}
					if err != nil || (action == "finish") != page.Done || (action == "write") != (string(page.Stdout) == "ok") || action == "cancel" {
						results <- fmt.Errorf("unexpected read: %+v %v", page, err)
						return
					}
					results <- nil
				}()
			}
			switch action {
			case "cancel":
				cancel()
			case "write":
				io.WriteString(output.writer(false), "ok")
			case "finish":
				output.finish()
			}
			for range 3 {
				select {
				case err := <-results:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("reader blocked")
				}
			}
		})
	}
}

func TestBashJobSchema(t *testing.T) {
	registry := NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	registry.RegisterDefaults()
	check := func(mode string, wantYield bool) {
		t.Helper()
		for _, definition := range registry.ModeTools(mode) {
			if definition.Name == "bash" {
				var schema struct {
					Properties map[string]json.RawMessage
					Required   []string
				}
				if err := json.Unmarshal(definition.Parameters, &schema); err != nil {
					t.Fatal(err)
				}
				wantDescription := mode == "agent"
				if (schema.Properties["description"] != nil) != wantDescription || slices.Contains(schema.Required, "description") != wantDescription || !slices.Contains(schema.Required, "command") {
					t.Fatalf("unexpected %s bash parameters: %s", mode, definition.Parameters)
				}
				if (schema.Properties["yieldTimeMs"] != nil) != wantYield {
					t.Fatalf("unexpected %s schema: %s", mode, definition.Parameters)
				}
				return
			}
		}
		t.Fatalf("missing bash in %s", mode)
	}
	check("agent", true)
	check("os", false)
	registry.Remove("jobs")
	check("agent", false)
	check("yolo", false)
}

func TestBashJobInvalidOptions(t *testing.T) {
	registry := NewRegistry(t.TempDir(), sandbox.NewNoneSandbox())
	bash := NewBashTool(registry)
	jobs := NewJobsTool(registry, bash)
	gitCtx := sandbox.ContextWithGitAccess(sandbox.ContextWithRunTasks(t.Context(), "git"), true)
	for _, params := range []map[string]any{{"command": "echo test &"}, {"command": "echo test", "yieldTimeMs": 1}} {
		if _, err := bash.Execute(gitCtx, params); err == nil {
			t.Fatalf("temporary Git grant outlived its call: %+v", params)
		}
	}
	for _, params := range []map[string]any{
		{"yieldTimeMs": 0}, {"yieldTimeMs": 30001}, {"yieldTimeMs": -1}, {"yieldTimeMs": 0.5}, {"yieldTimeMs": 0, "async": true},
	} {
		params["command"] = "echo test"
		if _, err := bash.Execute(t.Context(), params); err == nil {
			t.Fatalf("accepted %+v", params)
		}
	}
	for _, params := range []map[string]any{{"cursor": 1}, {"yieldTimeMs": 1}, {"jobId": 1, "cleanup": true}, {"jobId": 0.1}} {
		if _, err := jobs.Execute(t.Context(), params); err == nil {
			t.Fatalf("accepted %+v", params)
		}
	}
	if len(bash.GetJobManager().ListJobs()) != 0 {
		t.Fatal("invalid request started a job")
	}
}

func TestServiceSignal(test *testing.T) {
	for _, sample := range []struct {
		reason, stderr, service, signal string
	}{
		{"nonzero-exit", "Cannot connect to the Docker daemon at unix:///private/docker.sock. Is the docker daemon running?", "docker", "unreachable"},
		{"nonzero-exit", "permission denied while trying to connect to the Docker API at unix:///private/docker.sock", "docker", "access-denied"},
		{"nonzero-exit", "Cannot connect to Podman.\nError: dial unix /private/podman.sock: connect: permission denied", "podman", "access-denied"},
		{"nonzero-exit", "Error: dial unix /private/podman.sock: connect: connection refused", "podman", "unreachable"},
		{"nonzero-exit", "dial unix /private/docker.sock: connect: no such file or directory", "docker", "unreachable"},
		{"nonzero-exit", "docker build: open Dockerfile: permission denied", "", ""},
		{"nonzero-exit", "permission denied: /private/podman.sock", "", ""},
		{"nonzero-exit", "Cannot connect to database", "", ""},
		{"timeout", "Cannot connect to Podman", "", ""},
		{"sandbox-violation", "Cannot connect to Podman", "", ""},
		{"exited", "Cannot connect to Podman", "", ""},
	} {
		diagnostic := &sandbox.ExecutionDiagnostic{Reason: sample.reason}
		addServiceSignal(diagnostic, []byte(sample.stderr))
		encoded, err := json.Marshal(diagnostic)
		if err != nil || strings.Contains(string(encoded), "/private") || diagnostic.Reason != sample.reason || diagnostic.Service != sample.service || diagnostic.ServiceSignal != sample.signal || diagnostic.RetrySafe || diagnostic.PermissionSignal {
			test.Errorf("%s: %s (%v)", sample.stderr, encoded, err)
		}
	}
}

func TestJobServiceSignal(test *testing.T) {
	output := newJobOutput(jobOutputLimit)
	job := NewJobManager().addJob(nil, 0, "example", nil, output, nil, nil)
	io.WriteString(output.writer(false), "Cannot connect to Podman\n"+strings.Repeat("x", jobPageSize))
	io.WriteString(output.writer(true), "dial unix /private/docker.sock: connect: ")
	io.WriteString(output.writer(true), "permission denied")
	job.markDone(1, nil, &sandbox.ExecutionDiagnostic{Reason: "nonzero-exit", PermissionSignal: true})
	for _, cursor := range []int64{0, jobPageSize} {
		page, err := output.read(test.Context(), cursor, jobPageSize, 0)
		if err != nil {
			test.Fatal(err)
		}
		result := formatJobDetail(job, page)
		if result.Diagnostic == nil || result.Diagnostic.Service != "docker" || result.Diagnostic.ServiceSignal != "access-denied" || !result.PermissionDenied || !strings.Contains(result.Text, "[service_hint]") {
			test.Fatalf("cursor %d: %+v", cursor, result.Diagnostic)
		}
	}
}

func TestJobServiceSignalAcrossGaps(test *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		output := newJobOutput(jobOutputLimit)
		job := NewJobManager().addJob(nil, 0, "example", nil, output, nil, nil)
		io.WriteString(output.writer(true), "dial unix /private/docker.sock: connect: ")
		output.writer(stream == "stderr").(jobWriter).DropBytes(12)
		io.WriteString(output.writer(true), "permission denied")
		io.WriteString(output.writer(false), strings.Repeat("x", jobPageSize+1))
		diagnostic := &sandbox.ExecutionDiagnostic{Reason: "nonzero-exit"}
		job.markDone(1, nil, diagnostic)
		if stream == "stdout" && diagnostic.ServiceSignal != "access-denied" || stream == "stderr" && diagnostic.ServiceSignal != "" {
			test.Fatalf("%s gap: %+v", stream, diagnostic)
		}
	}
}

func TestCommandReleaseDiagnostic(test *testing.T) {
	diagnostic := &sandbox.ExecutionDiagnostic{Reason: "exited", ReleaseUnconfirmed: true}
	result, err := withDiagnostic(NewTextToolResult("output"), nil, diagnostic)
	if err != nil || !strings.Contains(result.Text, `"releaseUnconfirmed":true`) || !strings.HasPrefix(result.Text, "output") {
		test.Fatalf("lost cleanup warning: %q %v", result.Text, err)
	}
}

func TestJobYieldExitUnconfirmed(test *testing.T) {
	for _, size := range []int{8, jobPageSize + 8} {
		manager := NewJobManager()
		output := newJobOutput(jobOutputLimit)
		job := manager.addOwnedJob(nil, 0, "build", nil, output, nil, nil, inputOwner{"lead", "policy"}, "local exec-server")
		io.WriteString(output.writer(false), strings.Repeat("x", size))
		job.markDone(-1, sandbox.ErrDeliveryUnknown, &sandbox.ExecutionDiagnostic{Reason: "delivery-unknown", Backend: "exec-server", ExitUnconfirmed: true})
		launch := jobLaunch{ctx: test.Context(), yield: true, wait: time.Second}
		result, err := launch.result(manager, job, "bash", "/workspace")
		if !errors.Is(err, sandbox.ErrDeliveryUnknown) || manager.GetJob(job.ID) != job || result.Diagnostic == nil || !result.Diagnostic.ExitUnconfirmed {
			test.Fatalf("size %d: lost job or error: %+v %v", size, result.Diagnostic, err != nil)
		}
		prefix := fmt.Sprintf("[jobId]\n1\n[cursor]\n%d\n[more]\n%t", min(size, jobPageSize), size > jobPageSize)
		if !strings.Contains(err.Error(), prefix) || !strings.Contains(err.Error(), `"exitUnconfirmed":true`) || !strings.Contains(err.Error(), "STDOUT:\nxxxxxxxx") {
			test.Fatalf("size %d: incomplete launch error", size)
		}
		last, err := output.read(test.Context(), int64(size-8), jobPageSize, 0)
		if err != nil || !last.Done || last.More || last.Next != int64(size) || string(last.Stdout) != "xxxxxxxx" {
			test.Fatalf("size %d: final page %+v %v", size, last, err)
		}
	}
}

func TestCommandDiagnosticReasons(t *testing.T) {
	for cause, reason := range map[error]string{
		fmt.Errorf("lost start receipt: %w", sandbox.ErrDeliveryUnknown): "delivery-unknown",
		sandbox.ErrPolicyRejected: "policy-rejected", sandbox.ErrBackendUnavailable: "backend-unavailable", context.Canceled: "canceled", context.DeadlineExceeded: "timeout", errors.New("permission denied"): "launch-failed",
	} {
		result, err := commandStartError(cause)
		if reason == "delivery-unknown" && (result.Diagnostic == nil || result.Diagnostic.Backend != "exec-server" || result.Diagnostic.ExitUnconfirmed) {
			t.Fatalf("missing hosted backend: %+v", result.Diagnostic)
		}
		if !errors.Is(err, cause) || !strings.Contains(err.Error(), reason) || result.Diagnostic == nil || result.Diagnostic.Reason != reason || result.Diagnostic.RetrySafe || result.PermissionDenied {
			t.Fatalf("diagnostic: %+v %v", result, err)
		}
	}
}

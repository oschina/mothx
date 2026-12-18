package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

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
				if !json.Valid(definition.Parameters) || strings.Contains(string(definition.Parameters), "yieldTimeMs") != wantYield {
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

func TestCommandDiagnosticReasons(t *testing.T) {
	for cause, reason := range map[error]string{
		sandbox.ErrPolicyRejected: "policy-rejected", sandbox.ErrBackendUnavailable: "backend-unavailable", context.Canceled: "canceled", context.DeadlineExceeded: "timeout", errors.New("permission denied"): "launch-failed",
	} {
		result, err := commandStartError(cause)
		if !errors.Is(err, cause) || !strings.Contains(err.Error(), reason) || result.Diagnostic == nil || result.Diagnostic.Reason != reason || result.Diagnostic.RetrySafe || result.PermissionDenied {
			t.Fatalf("diagnostic: %+v %v", result, err)
		}
	}
}

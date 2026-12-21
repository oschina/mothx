//go:build linux || darwin

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestBashInputPipe(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	dir := t.TempDir()
	backend, err := sandbox.NewManager(dir).GetForLevel(sandbox.LevelStandard)
	if err != nil || !jobInputAvailable(backend) {
		t.Skip("requires runner with stdin support")
	}
	registry := NewRegistry(dir, backend)
	registry.RegisterDefaults()
	check := func(mode string, want bool) {
		t.Helper()
		var declared, available bool
		for _, def := range registry.ModeTools(mode) {
			if def.Name == "bash" {
				declared = strings.Contains(string(def.Parameters), `"stdin"`)
			}
			available = available || def.Name == "write_stdin"
		}
		if declared != want || available != want {
			t.Fatalf("mode %s declaration=%t tool=%t", mode, declared, available)
		}
	}
	check("agent", true)
	check("yolo", false)
	check("os", false)
	check("plan", false)
	bash, _ := registry.Get("bash")
	jobs, _ := registry.Get("jobs")
	input, _ := registry.Get("write_stdin")
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := sandbox.ContextWithRunTasks(parent, "run")
	launch := ContextWithJobInput(ctx, "lead", "digest")
	params := map[string]any{"command": "cat", "stdin": true, "yieldTimeMs": 0}
	for _, invalid := range []context.Context{ctx, sandbox.ContextWithGitAccess(launch, true), ContextWithExternalPath(launch, ExternalPath{}), ContextWithRunSandbox(launch, sandbox.NewNoneSandbox())} {
		if _, err := bash.Execute(invalid, params); err == nil {
			t.Fatal("invalid interactive start")
		}
	}
	start, err := bash.Execute(launch, params)
	if err != nil || !strings.Contains(start.Text, "[inputIndex]\n1") {
		t.Fatalf("start: %s %v", start.Text, err)
	}
	write := map[string]any{"jobId": 1, "inputIndex": 1, "text": "hello\n", "eof": true}
	approved, _, err := registry.JobManager().PrepareJobInput(ctx, write, "lead", "digest")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := input.Execute(approved, write); err != nil {
		t.Fatal(err)
	}
	select {
	case <-registry.JobManager().GetJob(1).finished:
	case <-time.After(3 * time.Second):
		t.Fatal("EOF did not stop cat")
	}
	last, err := jobs.Execute(ctx, map[string]any{"jobId": 1})
	if err != nil || !strings.Contains(last.Text, "STDOUT:\nhello") || strings.Contains(last.Text, "[inputIndex]") {
		t.Fatalf("output: %s %v", last.Text, err)
	}
	if _, err := bash.Execute(launch, params); err != nil {
		t.Fatal(err)
	}
	active := registry.JobManager().GetJob(2)
	cancel()
	select {
	case <-active.finished:
		if active.input.nextIndex() != 0 {
			t.Fatal("input not closed on cancellation")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked reader outlived run")
	}
	registry.Remove("write_stdin")
	check("agent", false)
}

func TestBashYieldAndLiveOutput(t *testing.T) {
	for _, level := range []sandbox.Level{sandbox.LevelNone, sandbox.LevelStandard} {
		t.Run(level.String(), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("MOTHX_DIR", t.TempDir())
			t.Setenv("SHELL", "/bin/sh")
			dir := t.TempDir()
			backend, err := sandbox.NewManager(dir).GetForLevel(level)
			if err != nil {
				t.Skip(err)
			}
			registry := NewRegistry(dir, backend)
			bash := NewBashTool(registry)
			jobs, kill := NewJobsTool(registry, bash), NewKillTool(registry, bash)
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx := sandbox.ContextWithRunTasks(parent, "run")
			other := sandbox.ContextWithRunTasks(parent, "other")
			params := map[string]any{"command": "printf ready; while [ ! -f resume ]; do sleep 0.02; done; printf done >&2; exit 7", "yieldTimeMs": 0, "timeout": 10.0}
			if timeout, ok := bash.ExecutionTimeout(params); !ok || timeout != 0 {
				t.Fatal("outer deadline would kill a yielded process")
			}
			started, err := bash.Execute(ctx, params)
			if err != nil || !strings.Contains(started.Text, "[jobId]\n1") || !strings.Contains(started.Text, "Status:    running") {
				t.Fatalf("start: %s %v", started.Text, err)
			}
			first, err := jobs.Execute(ctx, map[string]any{"jobId": 1, "cursor": 0, "yieldTimeMs": 5000})
			if err != nil || !strings.Contains(first.Text, "STDOUT:\nready") || !strings.Contains(first.Text, "[cursor]\n5") {
				t.Fatalf("read: %s %v", first.Text, err)
			}
			if _, err := jobs.Execute(other, map[string]any{"jobId": 1}); err == nil {
				t.Fatal("cross-run read")
			}
			if _, err := kill.Execute(other, map[string]any{"jobId": 1.0}); err == nil {
				t.Fatal("cross-run kill")
			}
			if list, err := jobs.Execute(other, nil); err != nil || list.Text != "No background jobs." {
				t.Fatalf("list: %s %v", list.Text, err)
			}
			if _, err := kill.Execute(ctx, map[string]any{"jobId": 1.5}); err == nil {
				t.Fatal("fractional kill ID accepted")
			}
			poll, err := jobs.Execute(ctx, map[string]any{"jobId": 1, "cursor": 5, "yieldTimeMs": 10})
			if err != nil || strings.Contains(poll.Text, "STDOUT:") || !strings.Contains(poll.Text, "Status:    running") {
				t.Fatalf("poll: %s %v", poll.Text, err)
			}
			if err := os.WriteFile(filepath.Join(dir, "resume"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			job := bash.GetJobManager().GetJob(1)
			select {
			case <-job.finished:
			case <-time.After(5 * time.Second):
				t.Fatal("job blocked")
			}
			if _, err := jobs.Execute(other, map[string]any{"cleanup": true}); err != nil {
				t.Fatal(err)
			}
			last, err := jobs.Execute(ctx, map[string]any{"jobId": 1, "cursor": 5})
			if err != nil || !strings.Contains(last.Text, "STDERR:\ndone") || !strings.Contains(last.Text, "exit code 7") || strings.Contains(last.Text, "STDOUT:") {
				t.Fatalf("done: %s %v", last.Text, err)
			}
			if level == sandbox.LevelStandard && (last.Diagnostic == nil || last.Diagnostic.Reason != "nonzero-exit" || last.Diagnostic.Backend == "" || last.Diagnostic.Enforcement == "" || last.PermissionDenied) {
				t.Fatalf("diagnostic: %+v", last.Diagnostic)
			}
			fast, err := bash.Execute(ctx, map[string]any{"command": "printf fast", "yieldTimeMs": 5000})
			if err != nil || !strings.Contains(fast.Text, "[stdout]\nfast") || !strings.Contains(fast.Text, "[exit_code]\n0") {
				t.Fatalf("fast: %s %v", fast.Text, err)
			}
			if bash.GetJobManager().GetJob(2) != nil {
				t.Fatal("fast command retained a hidden job")
			}
			if _, err := bash.Execute(ctx, map[string]any{"command": "sleep 30", "yieldTimeMs": 0}); err != nil {
				t.Fatal(err)
			}
			active := bash.GetJobManager().GetJob(3)
			cancel()
			select {
			case <-active.finished:
			case <-time.After(5 * time.Second):
				t.Fatal("job outlived run")
			}
			if active.exitCode == 0 {
				t.Fatal("cancelled job reported success")
			}
		})
	}
}

func TestGitSSHFailureHint(test *testing.T) {
	for _, sample := range []struct{ stderr, want string }{
		{"No user exists for uid 1000\r\nfatal: Could not read from remote repository.", "sandbox.deniedPaths"},
		{"git@example.invalid: Permission denied (publickey,password).", "ssh-agent"},
		{"Host key verification failed.\r\n", "fingerprint"},
		{"fatal: cannot lock ref: Permission denied", ""},
		{"! [rejected] main -> main (non-fast-forward)", ""},
		{"fatal: Could not read from remote repository.", ""},
	} {
		hint := gitSSHFailureHint([]byte(sample.stderr))
		if (sample.want == "") != (hint == "") || !strings.Contains(hint, sample.want) || strings.Contains(hint, "example.invalid") {
			test.Errorf("stderr=%q hint=%q", sample.stderr, hint)
		}
	}
}

func TestRunnerBash(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	dir := t.TempDir()
	backend, err := sandbox.NewManager(dir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	tool := NewBashTool(NewRegistry(dir, backend))
	if capabilities := sandbox.Capabilities(backend); capabilities == nil || !capabilities.StreamOutput || capabilities.Target != "local" || capabilities.Platform == "" {
		t.Fatalf("runner capabilities: %+v", capabilities)
	}
	denied, err := tool.Execute(t.Context(), map[string]any{"command": "printf 'Permission denied' >&2; exit 1"})
	if err != nil || denied.Diagnostic == nil || denied.Diagnostic.Reason != "nonzero-exit" || !denied.PermissionDenied || denied.Diagnostic.RetrySafe {
		t.Fatalf("permission signal: %+v %v", denied, err)
	}
	result, err := tool.Execute(t.Context(), map[string]any{"command": `echo hello; echo message >&2; exit 7`})
	if err != nil || !strings.Contains(result.Text, "[stdout]\nhello\n[stderr]\nmessage\n[exit_code]\n7") {
		t.Fatalf("shell result: %s, %v", result.Text, err)
	}
	if _, err := tool.Execute(t.Context(), map[string]any{"command": "sleep 30", "async": true}); err != nil {
		t.Fatal(err)
	}
	manager := tool.GetJobManager()
	job := manager.GetJob(1)
	if job == nil || job.PID <= 0 {
		t.Fatal("missing runner job")
	}
	if err := manager.KillJob(job.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !job.IsDone() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !job.IsDone() || job.exitCode == 0 {
		t.Fatalf("cancellation: %s", job.Status())
	}
	ctx := sandbox.ContextWithRunTasks(t.Context(), "timeout")
	timed, err := tool.Execute(ctx, map[string]any{"command": "sleep 15", "timeout": 1.0, "yieldTimeMs": 4000})
	if err == nil || timed.Diagnostic == nil || timed.Diagnostic.Reason != "timeout" {
		t.Fatalf("process timeout lost: %+v, %v", timed, err)
	}
}

//go:build linux || darwin

package tools

import (
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestRunnerBash(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	dir := t.TempDir()
	backend, err := sandbox.NewManager(dir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	tool := NewBashTool(NewRegistry(dir, backend))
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
}

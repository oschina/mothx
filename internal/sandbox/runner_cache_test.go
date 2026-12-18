//go:build linux || darwin || windows

package sandbox

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/startvibecoding/mothx-runner/runner"
)

func TestCacheOwnerProcess(t *testing.T) {
	root := os.Getenv("MOTHX_TEST_CACHE_ROOT")
	if root == "" {
		return
	}
	engine, err := runner.New(runner.Options{StateDir: root})
	if err != nil {
		t.Fatal(err)
	}
	backend := &runnerSandbox{engine: engine}
	task, closeTask, err := backend.newRunTask(runner.Policy{Mode: runner.ModeStandard, WorkspaceRoots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(task.ID())
	_, _ = bufio.NewReader(os.Stdin).ReadByte()
	runtime.KeepAlive(closeTask)
}

func TestCacheCleanupAcrossProcesses(t *testing.T) {
	root := t.TempDir()
	engine, err := runner.New(runner.Options{StateDir: root})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCacheOwnerProcess$")
	cmd.Env = append(os.Environ(), "MOTHX_TEST_CACHE_ROOT="+root)
	cmd.Stderr = os.Stderr
	gate, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewScanner(output)
	if !reader.Scan() || !ownedTaskID.MatchString(reader.Text()) {
		t.Fatalf("cache helper: %s %v", reader.Text(), reader.Err())
	}
	id := reader.Text()
	marker := filepath.Join(root, id+".owner")
	foreign, err := engine.Task("mothx-run-"+rand.Text(), runner.Policy{Mode: runner.ModeStandard, WorkspaceRoots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	backend := &runnerSandbox{engine: engine, cacheTasks: []string{id, foreign.ID()}}
	backend.init.Do(func() {})
	check := func(clean bool, want int) {
		t.Helper()
		report, err := backend.inspectCache(clean)
		if err != nil || report.Removed != want || report.Tasks != 2 {
			t.Fatalf("clean=%v report=%+v err=%v", clean, report, err)
		}
		if _, err := os.Stat(filepath.Join(root, "tasks", foreign.ID(), "task.json")); err != nil {
			t.Fatal(err)
		}
	}
	age := func(stamp time.Time) {
		t.Helper()
		if err := os.Chtimes(marker, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	age(old)
	check(true, 0)
	gate.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	age(time.Now())
	check(true, 0)
	age(old)
	check(false, 0)
	dir := filepath.Join(root, "tasks", id)
	if err := os.Rename(dir, dir+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task.json"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true, 0)
	if err := os.Rename(dir, dir+"-other"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+"-original", dir); err != nil {
		t.Fatal(err)
	}
	check(true, 1)
	for _, path := range []string{marker, dir} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("residual %q: %v", path, err)
		}
	}
}

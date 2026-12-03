package agentruntime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/db"
	"github.com/oschina/mothx/internal/session"
)

// 快照差分的三类效果与忽略目录/不完整快照语义。
func TestFileSnapshotDiffAndIgnoreRules(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("keep.txt", "same")
	write("gone.txt", "bye")
	write("node_modules/pkg/index.js", "ignored")
	write(".git/config", "ignored")
	before := captureFileSnapshot(context.Background(), root)
	if _, ok := before.entries["node_modules/pkg/index.js"]; ok {
		t.Fatal("node_modules must be ignored")
	}
	if _, ok := before.entries[".git/config"]; ok {
		t.Fatal(".git must be ignored")
	}
	write("new.md", "hello")
	write("keep.txt", "same-size-changed-mtime")
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	after := captureFileSnapshot(context.Background(), root)
	effects := diffFileSnapshots(before, after)
	got := map[string]string{}
	for _, effect := range effects {
		got[effect.Path] = effect.Change
	}
	if got["new.md"] != session.FileEffectAdded || got["gone.txt"] != session.FileEffectDeleted {
		t.Fatalf("added/deleted diff wrong: %v", got)
	}
	if got["keep.txt"] != session.FileEffectModified {
		t.Fatalf("size change must be modified: %v", got)
	}
	if _, ok := got["node_modules/pkg/index.js"]; ok {
		t.Fatalf("ignored dir leaked into diff: %v", got)
	}
	truncatedBefore := fileSnapshot{entries: before.entries, truncated: true}
	for _, effect := range diffFileSnapshots(truncatedBefore, after) {
		if effect.Change == session.FileEffectDeleted {
			t.Fatalf("truncated baseline must not infer deletions: %+v", effect)
		}
	}
}

// waitFileEffectBaselineReady 等待异步基线采集落定，让测试对
// "run 期间写入" 的观测窗口保持确定性。
func waitFileEffectBaselineReady(t *testing.T, r *ExecutionRuntime, runID string) {
	t.Helper()
	r.fileEffectMu.Lock()
	b := r.fileEffectBaselines[runID]
	r.fileEffectMu.Unlock()
	if b == nil {
		t.Fatalf("baseline for %s was not started", runID)
	}
	select {
	case <-b.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("baseline capture never finished")
	}
}

// begin/finish 挂点端到端：基线异步采集 → 终态后差分 → 会话台账可读。
func TestFileEffectHooksPersistLedgerAfterFinish(t *testing.T) {
	sessionDir := t.TempDir()
	t.Cleanup(func() { _ = db.Close(filepath.Join(sessionDir, "sessions.db")) })
	mgr := session.New(t.TempDir(), sessionDir)
	if err := mgr.InitWithID("session-effect-hooks"); err != nil {
		t.Fatal(err)
	}
	sessionID := mgr.GetHeader().ID
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "base.txt"), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &ExecutionRuntime{sessionDir: sessionDir}
	r.startFileEffectBaseline(DurableRun{ID: "run-hook", SessionID: sessionID, WorkDir: cwd})
	// 基线是异步采集：必须等 walk 完成后再模拟 run 期间写出的文件，否则写入
	// 可能被吸收进基线（真实运行中的已知观测窗口），差分就观测不到。
	waitFileEffectBaselineReady(t, r, "run-hook")
	// 模拟 run 期间 shell 直接写出的文件（不经任何工具 locations）。
	if err := os.WriteFile(filepath.Join(cwd, "shell-output.docx"), []byte("docx"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.completeFileEffects("run-hook")
	deadline := time.Now().Add(5 * time.Second)
	for {
		effects, err := session.ListSessionFileEffects(context.Background(), sessionDir, sessionID, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(effects) == 1 && effects[0].Path == "shell-output.docx" && effects[0].Change == session.FileEffectAdded {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ledger never recorded the shell-written file: %+v", effects)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

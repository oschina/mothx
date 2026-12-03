package session

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/oschina/mothx/internal/db"
)

// 台账读写往返：批量写入、每路径取最新、限量与枚举校验。
func TestFileEffectsRoundTripLatestPerPathAndLimit(t *testing.T) {
	sessionDir := t.TempDir()
	// 进程级 DB 缓存以 sessions.db 路径为键持有句柄，测试结束前关闭才能清理临时目录。
	t.Cleanup(func() { _ = db.Close(filepath.Join(sessionDir, "sessions.db")) })
	mgr := New(t.TempDir(), sessionDir)
	if err := mgr.InitWithID("session-effects"); err != nil {
		t.Fatal(err)
	}
	sessionID := mgr.GetHeader().ID
	ctx := context.Background()
	if err := RecordFileEffects(ctx, sessionDir, sessionID, "run-1", []FileEffect{
		{Path: "a.txt", Change: FileEffectAdded, Bytes: 1},
		{Path: "b.txt", Change: FileEffectAdded, Bytes: 2},
	}); err != nil {
		t.Fatal(err)
	}
	if err := RecordFileEffects(ctx, sessionDir, sessionID, "run-2", []FileEffect{
		{Path: "a.txt", Change: FileEffectModified, Bytes: 3},
		{Path: "c.txt", Change: FileEffectDeleted},
	}); err != nil {
		t.Fatal(err)
	}
	effects, err := ListSessionFileEffects(ctx, sessionDir, sessionID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 3 {
		t.Fatalf("latest-per-path dedup: got %d effects, want 3: %+v", len(effects), effects)
	}
	byPath := map[string]FileEffect{}
	for _, effect := range effects {
		byPath[effect.Path] = effect
	}
	if byPath["a.txt"].Change != FileEffectModified || byPath["a.txt"].Bytes != 3 || byPath["a.txt"].RunID != "run-2" {
		t.Fatalf("a.txt must keep the latest run-2 row: %+v", byPath["a.txt"])
	}
	if byPath["c.txt"].Change != FileEffectDeleted {
		t.Fatalf("c.txt delete row missing: %+v", byPath["c.txt"])
	}
	limited, err := ListSessionFileEffects(ctx, sessionDir, sessionID, 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limit not applied: %d effects, err %v", len(limited), err)
	}
	if err := RecordFileEffects(ctx, sessionDir, sessionID, "run-3", []FileEffect{{Path: "x", Change: "renamed"}}); err == nil {
		t.Fatal("unknown change enum must be rejected")
	}
	other, err := ListSessionFileEffects(ctx, sessionDir, "session-missing", 10)
	if err != nil || len(other) != 0 {
		t.Fatalf("foreign session must stay empty: %+v err %v", other, err)
	}
}

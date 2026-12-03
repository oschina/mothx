package agentruntime

import (
	"context"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/session"
)

// 会话文件效果台账的 Runtime 记录器：run 开始时异步采集会话 cwd 的有界基线
// 快照，终态事务成功之后再采集一次并差分，把新增/修改/删除文件写入会话台账。
// 台账是 best-effort 只读追溯投影（监控面板"产出"的文件清单），不是制品/附件
// 记录：不携带内容字节、不参与交付链路、失败不影响 run 终态语义。
// 客户端禁止自行推断文件产出，一切文件效果都以这里的 canonical 记录为准。

const (
	// fileEffectMaxEntries 单次快照最多观测的文件数，超出标记 truncated。
	fileEffectMaxEntries = 8000
	// fileEffectMaxDepth 快照的最大路径层级（含文件名的组件数）。
	fileEffectMaxDepth = 6
	// fileEffectWalkBudget 单次快照的时间预算，超预算标记 truncated 并停止。
	fileEffectWalkBudget = 500 * time.Millisecond
	// fileEffectBaselineWait 终态后等待基线就绪的上限；超时放弃本次追溯。
	fileEffectBaselineWait = 2 * time.Second
)

// fileEffectIgnoreDirs 快照跳过的目录名：构建产物/依赖/版本库元数据不属于
// 用户产出，跳过它们既有界又避免噪声。
var fileEffectIgnoreDirs = map[string]bool{
	".git": true, "node_modules": true, "dist": true, "build": true, "bin": true,
	".venv": true, "venv": true, "__pycache__": true, "target": true, ".next": true,
	".mygo": true, ".idea": true, ".vscode": true,
}

// fileStat 快照观测到的单个文件元数据（不含内容）。
type fileStat struct {
	size    int64
	mtimeNS int64
}

// fileSnapshot 一次有界 cwd 快照；truncated 表示观测不完整，差分据此放弃
// 删除判定，避免把"没看到"误报成"被删除"。
type fileSnapshot struct {
	entries   map[string]fileStat
	truncated bool
}

// fileEffectBaseline 一个 durable run 的基线快照与就绪信号。roots 是该 run
// 可观测的写入根集合：会话 cwd + 会话 canonical 附加目录（额外工作区）。
type fileEffectBaseline struct {
	workDir   string
	sessionID string
	roots     []string
	snap      fileSnapshot
	ready     chan struct{}
}

// fileEffectRoots 解析快照根：cwd 在前，附加目录随后（去重、限量 4 个）。
// 附加目录来自会话 canonical 记录，属于共享 Runtime 数据，客户端不参与。
func fileEffectRoots(sessionDir, sessionID, workDir string) []string {
	roots := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(root string) {
		root = strings.TrimSpace(root)
		if root == "" || len(roots) >= 4 {
			return
		}
		clean := filepath.Clean(root)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		seen[key] = true
		roots = append(roots, clean)
	}
	add(workDir)
	if sessionDir != "" && sessionID != "" {
		if dirs, err := session.LatestAdditionalDirectoriesByID(sessionDir, sessionID); err == nil {
			for _, dir := range dirs {
				add(dir)
			}
		}
	}
	return roots
}

// captureRootsSnapshot 对多个写入根做有界快照并合并：首个根（cwd）保留相对
// 路径，其余根以正斜杠绝对路径记录，避免跨根同名文件互相覆盖。
func captureRootsSnapshot(ctx context.Context, roots []string) fileSnapshot {
	combined := fileSnapshot{entries: map[string]fileStat{}}
	for index, root := range roots {
		part := captureFileSnapshot(ctx, root)
		if part.truncated {
			combined.truncated = true
		}
		for path, stat := range part.entries {
			key := path
			if index > 0 {
				key = filepath.ToSlash(filepath.Join(root, filepath.FromSlash(path)))
			}
			combined.entries[key] = stat
		}
	}
	return combined
}

// captureFileSnapshot 在时间预算与数量/深度上限内观测 root 下的常规文件。
// 不可读条目跳过而不中断；符号链接不跟随。
func captureFileSnapshot(ctx context.Context, root string) fileSnapshot {
	snap := fileSnapshot{entries: map[string]fileStat{}}
	if strings.TrimSpace(root) == "" {
		return snap
	}
	ctx, cancel := context.WithTimeout(ctx, fileEffectWalkBudget)
	defer cancel()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			snap.truncated = true
			return filepath.SkipAll
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil || rel == "." {
			return nil
		}
		if d.IsDir() {
			if fileEffectIgnoreDirs[d.Name()] {
				return filepath.SkipDir
			}
			if strings.Count(rel, string(filepath.Separator))+1 >= fileEffectMaxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if len(snap.entries) >= fileEffectMaxEntries {
			snap.truncated = true
			return filepath.SkipAll
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		snap.entries[filepath.ToSlash(rel)] = fileStat{size: info.Size(), mtimeNS: info.ModTime().UnixNano()}
		return nil
	})
	return snap
}

// diffFileSnapshots 计算基线到终态快照的文件效果，按路径排序保证确定性。
// 任一侧快照不完整时不做删除判定。
func diffFileSnapshots(before, after fileSnapshot) []session.FileEffect {
	effects := make([]session.FileEffect, 0, 16)
	for path, st := range after.entries {
		prev, ok := before.entries[path]
		switch {
		case !ok:
			effects = append(effects, session.FileEffect{Path: path, Change: session.FileEffectAdded, Bytes: st.size, MtimeNS: st.mtimeNS})
		case prev.size != st.size || prev.mtimeNS != st.mtimeNS:
			effects = append(effects, session.FileEffect{Path: path, Change: session.FileEffectModified, Bytes: st.size, MtimeNS: st.mtimeNS})
		}
	}
	if !before.truncated && !after.truncated {
		for path := range before.entries {
			if _, ok := after.entries[path]; !ok {
				effects = append(effects, session.FileEffect{Path: path, Change: session.FileEffectDeleted})
			}
		}
	}
	sort.Slice(effects, func(i, j int) bool { return effects[i].Path < effects[j].Path })
	return effects
}

// startFileEffectBaseline 在 run admit 成功后立即异步采集基线，尽量缩小
// "基线就绪前产生的文件" 的观测窗口；不阻塞提交路径。已知语义：基线 walk
// 完成之前写出的文件会被吸收进基线而漏记（台账是 best-effort 追溯数据，
// 缺失行表示"未观测到"，不表示"未发生"）。附加目录解析（一次 SQLite 读）
// 也留在后台，不给提交路径加同步延迟。
func (r *ExecutionRuntime) startFileEffectBaseline(run DurableRun) {
	if r == nil || run.WorkDir == "" || run.SessionID == "" {
		return
	}
	b := &fileEffectBaseline{
		workDir:   run.WorkDir,
		sessionID: run.SessionID,
		ready:     make(chan struct{}),
	}
	r.fileEffectMu.Lock()
	if r.fileEffectBaselines == nil {
		r.fileEffectBaselines = map[string]*fileEffectBaseline{}
	}
	r.fileEffectBaselines[run.ID] = b
	r.fileEffectMu.Unlock()
	go func() {
		b.roots = fileEffectRoots(r.runtimeSessionDir(), run.SessionID, run.WorkDir)
		b.snap = captureRootsSnapshot(context.Background(), b.roots)
		close(b.ready)
	}()
}

// completeFileEffects 在终态事务成功之后差分并写入台账；由 finishInMemory
// 在每个终态退休路径（FinishDurable/FinishWithState/FinishWithEvent、shutdown、
// lease 丢失、canonical 终态收养）统一收口，幂等且无基线时是空操作。在锁外
// 异步执行，任何失败都只放弃追溯记录，绝不回写或重试 run 终态。
func (r *ExecutionRuntime) completeFileEffects(runID string) {
	if r == nil {
		return
	}
	r.fileEffectMu.Lock()
	b := r.fileEffectBaselines[runID]
	delete(r.fileEffectBaselines, runID)
	r.fileEffectMu.Unlock()
	if b == nil {
		return
	}
	sessionDir := r.runtimeSessionDir()
	if sessionDir == "" {
		return
	}
	go func() {
		select {
		case <-b.ready:
		case <-time.After(fileEffectBaselineWait):
			return
		}
		after := captureRootsSnapshot(context.Background(), b.roots)
		effects := diffFileSnapshots(b.snap, after)
		if len(effects) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = session.RecordFileEffects(ctx, sessionDir, b.sessionID, runID, effects)
	}()
}

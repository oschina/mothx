package session

import (
	"context"
	"fmt"
	"time"

	"github.com/oschina/mothx/internal/dao"
)

// FileEffect 是会话文件效果台账的只读业务投影：一次 run 前后差分观测到的
// 新增/修改/删除文件。它服务于监控面板的可追溯文件清单，不是制品/附件，
// 也不携带内容字节；所有 SQL 仍留在 DAO。
type FileEffect struct {
	// Path 观测到的文件路径（正斜杠）：会话 cwd 下的文件为相对路径，
	// 附加目录（额外工作区）下的文件为绝对路径。
	Path string
	// Change 效果类型枚举：added=新增、modified=修改、deleted=删除。
	Change string
	// Bytes 快照观测字节数；deleted 为 0。
	Bytes int64
	// MtimeNS 快照观测修改时间（Unix 纳秒）；deleted 为 0。
	MtimeNS int64
	// RunID 产生该效果的 durable run ID。
	RunID string
	// RecordedAt 台账写入时间。
	RecordedAt time.Time
}

// 台账效果类型枚举的合法取值；业务边界拒绝未知值，避免脏投影进入面板。
const (
	FileEffectAdded    = "added"
	FileEffectModified = "modified"
	FileEffectDeleted  = "deleted"
)

// fileEffectTimeLayout 是台账写入时间的固定精度文本格式：RFC3339 的定长
// 纳秒形式，保证文本排序与时间排序一致（RFC3339Nano 的可变小数位会破坏
// recorded_at 的字典序），仍可被 parseSessionTimestamp 的 RFC3339Nano 解析。
const fileEffectTimeLayout = "2006-01-02T15:04:05.000000000Z07:00"

// RecordFileEffects 批量写入一次 run 差分产生的文件效果。空切片直接返回；
// 未知 change 值在写入前拒绝。台账是 best-effort 追溯记录，调用方（Runtime）
// 在终态事务之外写入，失败不影响 run 终态语义。
func RecordFileEffects(ctx context.Context, sessionDir, sessionID, runID string, effects []FileEffect) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if sessionID == "" || len(effects) == 0 {
		return nil
	}
	records := make([]dao.FileEffectRecord, 0, len(effects))
	now := time.Now().UTC().Format(fileEffectTimeLayout)
	for _, effect := range effects {
		switch effect.Change {
		case FileEffectAdded, FileEffectModified, FileEffectDeleted:
		default:
			return fmt.Errorf("unknown file effect change %q", effect.Change)
		}
		if effect.Path == "" {
			return fmt.Errorf("file effect path is required")
		}
		recordedAt := now
		if !effect.RecordedAt.IsZero() {
			recordedAt = effect.RecordedAt.UTC().Format(fileEffectTimeLayout)
		}
		records = append(records, dao.FileEffectRecord{
			SessionID:  sessionID,
			RunID:      runID,
			Path:       effect.Path,
			Change:     effect.Change,
			ByteSize:   effect.Bytes,
			MtimeNS:    effect.MtimeNS,
			RecordedAt: recordedAt,
		})
	}
	db, err := OpenRootDB(sessionDir)
	if err != nil {
		return err
	}
	return dao.NewFileEffectDAO(db.Bun()).InsertBatch(ctx, db.Bun(), records)
}

// ListSessionFileEffects 返回会话级台账：每路径最新一行，按记录时间倒序限量。
// limit <= 0 时使用默认上限 200，避免无界结果进入适配器投影。
func ListSessionFileEffects(ctx context.Context, sessionDir, sessionID string, limit int) ([]FileEffect, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	db, err := OpenRootDB(sessionDir)
	if err != nil {
		return nil, err
	}
	records, err := dao.NewFileEffectDAO(db.Bun()).ListLatestBySession(ctx, sessionID, limit)
	if err != nil {
		return nil, err
	}
	effects := make([]FileEffect, 0, len(records))
	for _, record := range records {
		effects = append(effects, FileEffect{
			Path:       record.Path,
			Change:     record.Change,
			Bytes:      record.ByteSize,
			MtimeNS:    record.MtimeNS,
			RunID:      record.RunID,
			RecordedAt: parseSessionTimestamp(record.RecordedAt),
		})
	}
	return effects, nil
}

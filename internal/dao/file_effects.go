package dao

import (
	"context"

	"github.com/uptrace/bun"
)

// FileEffectRecord 是会话文件效果台账的一行：Runtime 在 run 开始/结束对会话
// cwd 做有界差分快照后记录的新增/修改/删除文件。它是只读追溯投影的数据源，
// 不是制品/附件记录，也不参与交付链路。
type FileEffectRecord struct {
	bun.BaseModel `bun:"table:session_file_effects"`
	// ID 自增主键，仅用于行排序与取每路径最新行。
	ID int64 `bun:"id,pk,autoincrement"`
	// SessionID 所属会话 ID（应用层维护归属，不做物理外键）。
	SessionID string `bun:"session_id"`
	// RunID 产生该效果的 durable run ID。
	RunID string `bun:"run_id"`
	// Path 观测到的文件路径（正斜杠）：会话 cwd 下的文件为相对路径，
	// 附加目录下的文件为绝对路径。
	Path string `bun:"path"`
	// Change 效果类型枚举：added=新增、modified=修改、deleted=删除。
	Change string `bun:"change"`
	// ByteSize 快照观测到的文件字节数；deleted 行记 0。
	ByteSize int64 `bun:"byte_size"`
	// MtimeNS 快照观测到的修改时间（ Unix 纳秒）；deleted 行记 0。
	MtimeNS int64 `bun:"mtime_ns"`
	// RecordedAt 台账写入时间（RFC3339Nano 文本）。
	RecordedAt string `bun:"recorded_at"`
}

type FileEffectDAO struct{ db *bun.DB }

func NewFileEffectDAO(db *bun.DB) *FileEffectDAO { return &FileEffectDAO{db: db} }

// InsertBatch 在一个语句内批量写入一次 run 差分产生的全部效果行。
func (d *FileEffectDAO) InsertBatch(ctx context.Context, executor bun.IDB, records []FileEffectRecord) error {
	if len(records) == 0 {
		return nil
	}
	_, err := executor.NewInsert().Model(&records).Exec(ctx)
	return err
}

// ListLatestBySession 返回会话级台账：每个路径只保留最新一行（MAX(id)），
// 按记录时间倒序限量返回，供监控面板"产出"分区做可追溯文件清单。
func (d *FileEffectDAO) ListLatestBySession(ctx context.Context, sessionID string, limit int) ([]FileEffectRecord, error) {
	var records []FileEffectRecord
	err := d.db.NewSelect().Model(&records).
		Where("session_id = ?", sessionID).
		Where("id IN (SELECT MAX(id) FROM session_file_effects WHERE session_id = ? GROUP BY path)", sessionID).
		OrderExpr("recorded_at DESC, id DESC").
		Limit(limit).
		Scan(ctx)
	return records, err
}

// ListByRun 返回单次 run 的全部效果行，按写入顺序，供测试与 run 级投影。
func (d *FileEffectDAO) ListByRun(ctx context.Context, sessionID, runID string) ([]FileEffectRecord, error) {
	var records []FileEffectRecord
	err := d.db.NewSelect().Model(&records).
		Where("session_id = ? AND run_id = ?", sessionID, runID).
		OrderExpr("id ASC").
		Scan(ctx)
	return records, err
}

package db

import (
	"strings"

	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/schema"
)

// sqliteDialect keeps Bun v1.2's handling of NUL bytes in string values.
//
// Bun v1.3 rejects NUL-containing strings by injecting a formatting error into
// the generated SQL. MothX legitimately persists such text: session search
// indexes message and tool output verbatim, and persisted knowledge graph
// normalized labels are built from path and label parts that are joined with
// NUL before normalization. Bun v1.2 silently stripped NUL bytes on write, so
// do the same explicitly here rather than breaking those paths on upgrade. All
// other Bun v1.3 behavior is unchanged.
type sqliteDialect struct {
	*sqlitedialect.Dialect
	tables *schema.Tables
}

func newSQLiteDialect() *sqliteDialect {
	d := &sqliteDialect{Dialect: sqlitedialect.New()}
	d.tables = schema.NewTables(d)
	return d
}

func (d *sqliteDialect) Tables() *schema.Tables { return d.tables }

func (d *sqliteDialect) AppendString(b []byte, value string) []byte {
	return d.Dialect.AppendString(b, strings.ReplaceAll(value, "\x00", ""))
}

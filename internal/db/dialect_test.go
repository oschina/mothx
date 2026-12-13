package db

import (
	"database/sql"
	"testing"

	"github.com/uptrace/bun"
)

type nulProbeRecord struct {
	bun.BaseModel `bun:"table:nul_probe"`
	ID            string `bun:"id,pk"`
	Text          string `bun:"text"`
}

func TestSQLiteDialectAppendStringStripsNUL(t *testing.T) {
	dialect := newSQLiteDialect()
	got := string(dialect.AppendString(nil, "a\x00b'c"))
	if want := "'ab''c'"; got != want {
		t.Fatalf("AppendString = %q, want %q", got, want)
	}
}

// TestSQLiteDialectWritesNULContainingStrings pins the Bun v1.2 compatibility
// behavior restored by sqliteDialect: text coming from transcripts and
// knowledge labels may contain NUL bytes, which Bun v1.3 otherwise rejects by
// emitting invalid SQL. The write must succeed with the NUL bytes removed.
func TestSQLiteDialectWritesNULContainingStrings(t *testing.T) {
	sqlDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	bunDB := bun.NewDB(sqlDB, newSQLiteDialect())
	defer bunDB.Close()

	ctx := t.Context()
	if _, err := bunDB.NewCreateTable().Model((*nulProbeRecord)(nil)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := bunDB.NewInsert().Model(&nulProbeRecord{ID: "probe", Text: "left\x00right"}).Exec(ctx); err != nil {
		t.Fatalf("insert NUL-containing string: %v", err)
	}

	var got string
	if err := bunDB.NewSelect().Table("nul_probe").Column("text").Where("id = ?", "probe").Scan(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if got != "leftright" {
		t.Fatalf("stored text = %q, want %q", got, "leftright")
	}
}

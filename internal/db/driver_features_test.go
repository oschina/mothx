package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sqlite "modernc.org/sqlite"
)

// TestDriverFeatureDefaults pins the shipped defaults: OFD locking, strict
// pragmas and defensive mode are on, and fdatasync stays opt-in because the
// system call on every commit is observable to a seccomp allowlist.
func TestDriverFeatureDefaults(t *testing.T) {
	status := DriverFeatureStatus()

	if envEnabled(EnvStrictPragmas, true) && !status.StrictPragmas {
		t.Error("strict pragmas are off; a multi-statement _pragma value would run as SQL text")
	}
	if envEnabled(EnvDefensive, true) && !status.Defensive {
		t.Error("defensive mode is off; the DSNs this package builds must enable it")
	}
	if status.Fdatasync {
		t.Error("fdatasync is on by default; it must stay opt-in")
	}
	if runtime.GOOS == "linux" && envEnabled(EnvOFDLocking, true) && !status.OFDLocking {
		t.Error("OFD locking is not in effect on Linux; a foreign close of the database file would strip SQLite's writer lock")
	}
}

func TestEnvEnabled(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{value: "", want: true},
		{value: "1", want: true},
		{value: "true", want: true},
		{value: "ON", want: true},
		{value: "0", want: false},
		{value: "false", want: false},
		{value: " Off ", want: false},
		{value: "maybe", want: true},
	} {
		t.Setenv("MOTHX_TEST_SWITCH", tc.value)
		if got := envEnabled("MOTHX_TEST_SWITCH", true); got != tc.want {
			t.Errorf("envEnabled(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

// TestDefensiveDSN proves the switch reaches both DSN shapes this package
// builds, and that turning it off removes the parameter rather than sending a
// value the driver would reject.
func TestDefensiveDSN(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.db")

	t.Setenv(EnvDefensive, "1")
	for name, dsn := range map[string]string{
		"managed":   DSNForOS(path, false),
		"read-only": readOnlyDSN(path),
	} {
		if !strings.Contains(dsn, "_defensive=1") {
			t.Errorf("%s DSN = %q, want the defensive parameter", name, dsn)
		}
	}

	t.Setenv(EnvDefensive, "0")
	for name, dsn := range map[string]string{
		"managed":   DSNForOS(path, false),
		"read-only": readOnlyDSN(path),
	} {
		if strings.Contains(dsn, "_defensive") {
			t.Errorf("%s DSN = %q, want no defensive parameter", name, dsn)
		}
	}
}

// TestStrictPragmasRejectsMultiStatementPragma proves the hardening is active:
// a _pragma value carrying a second statement fails the connection before any
// parameter is applied.
func TestStrictPragmasRejectsMultiStatementPragma(t *testing.T) {
	if !DriverFeatureStatus().StrictPragmas {
		t.Skip("strict pragmas are disabled")
	}
	path := filepath.Join(t.TempDir(), "strict.db")
	// The semicolon is percent-encoded because a raw one is rejected by the
	// query parser before the driver ever sees the value.
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(1000)%3BATTACH%20'x.db'%20AS%20x"
	connection, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer connection.Close()
	err = connection.Ping()
	if err == nil {
		t.Fatal("a multi-statement _pragma value opened a connection")
	}
	if !errors.Is(err, sqlite.ErrMultiStatementPragma) {
		t.Fatalf("Ping error = %v, want one wrapping ErrMultiStatementPragma", err)
	}
}

// TestDefensiveModeKeepsFTS5Usable guards the knowledge-base and session-search
// FTS5 tables: writes through the virtual table must keep working under
// defensive mode, while a direct write to a shadow table must not.
func TestDefensiveModeKeepsFTS5Usable(t *testing.T) {
	if !defensiveMode() {
		t.Skip("defensive mode is disabled")
	}
	path := filepath.Join(t.TempDir(), "fts.db")
	connection, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer connection.Close()

	if _, err := connection.Exec(`CREATE VIRTUAL TABLE docs USING fts5(title, body)`); err != nil {
		t.Fatalf("create fts5 table: %v", err)
	}
	if _, err := connection.Exec(`INSERT INTO docs(title, body) VALUES ('hello', 'world of sqlite')`); err != nil {
		t.Fatalf("insert through the virtual table: %v", err)
	}
	if _, err := connection.Exec(`UPDATE docs SET body = 'updated world of sqlite' WHERE title = 'hello'`); err != nil {
		t.Fatalf("update through the virtual table: %v", err)
	}
	var matches int
	if err := connection.QueryRow(`SELECT count(*) FROM docs WHERE docs MATCH 'sqlite'`).Scan(&matches); err != nil {
		t.Fatalf("fts5 match: %v", err)
	}
	if matches != 1 {
		t.Fatalf("fts5 matches = %d, want 1", matches)
	}
	if _, err := connection.Exec(`DELETE FROM docs WHERE title = 'hello'`); err != nil {
		t.Fatalf("delete through the virtual table: %v", err)
	}
	if _, err := connection.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatalf("enable WAL under defensive mode: %v", err)
	}
	if _, err := connection.Exec(`REINDEX`); err != nil {
		t.Fatalf("reindex under defensive mode: %v", err)
	}

	if _, err := connection.Exec(`INSERT INTO docs_data(id, block) VALUES (99, x'00')`); err == nil {
		t.Fatal("defensive mode allowed a direct write to an FTS5 shadow table")
	}
}

// TestOFDLockingSurvivesForeignFileClose is the regression test for the
// cross-process hazard: a plain open+close of the database file while this
// process holds the writer lock must not let another process write.
//
// The other process is this test binary re-executed as a helper, because POSIX
// record locks belong to the (process, inode) pair and only a second process
// can observe that the lock was dropped.
func TestOFDLockingSurvivesForeignFileClose(t *testing.T) {
	if !DriverFeatureStatus().OFDLocking {
		t.Skip("OFD locking is not in effect")
	}
	path := filepath.Join(t.TempDir(), "ofd.db")
	connection, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer connection.Close()

	ctx := context.Background()
	if _, err := connection.ExecContext(ctx, `CREATE TABLE lock_probe(id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	writer, err := connection.Conn(ctx)
	if err != nil {
		t.Fatalf("writer connection: %v", err)
	}
	defer writer.Close()
	// _txlock=immediate makes this plain BeginTx take the writer lock up front.
	tx, err := writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO lock_probe(v) VALUES ('holder')`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// The hazard under test: internal/session's write-permission probe and this
	// package's migration-failure snapshot both open the database file with a
	// plain os.OpenFile while SQLite holds the writer lock.
	file, err := os.OpenFile(path, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatalf("open database file: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close database file: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestOFDWriterHelperProcess$", "-test.count=1")
	cmd.Env = append(os.Environ(), "MOTHX_TEST_OFD_WRITER_DB="+path)
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		// The helper exits 0 only when its write was refused with SQLITE_BUSY.
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 3:
		t.Fatalf("another process wrote while this process held the writer lock; the foreign close stripped it\n%s", output)
	default:
		t.Fatalf("helper process failed: %v\n%s", err, output)
	}
}

// TestOFDWriterHelperProcess is the other-process half of
// TestOFDLockingSurvivesForeignFileClose. It exits 0 when its write is refused
// with SQLITE_BUSY, 3 when it wrote anyway, and 4 on any other error.
func TestOFDWriterHelperProcess(t *testing.T) {
	path := os.Getenv("MOTHX_TEST_OFD_WRITER_DB")
	if path == "" {
		t.Skip("helper process")
	}
	connection, err := sql.Open("sqlite", testDSNWithBusyTimeout(path, 500*time.Millisecond))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(4)
	}
	defer connection.Close()
	if _, err := connection.Exec(`INSERT INTO lock_probe(v) VALUES ('other process')`); err != nil {
		if isSQLiteBusy(err) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(4)
	}
	os.Exit(3)
}

// TestReadOnlyDSNStaysReadOnly keeps the defensive parameter from changing what
// the safety preflight connection may do.
func TestReadOnlyDSNStaysReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ro.db")
	parsed, err := url.Parse(readOnlyDSN(path))
	if err != nil {
		t.Fatalf("parse read-only DSN: %v", err)
	}
	if got := parsed.Query().Get("mode"); got != "ro" {
		t.Fatalf("mode = %q, want ro", got)
	}
}

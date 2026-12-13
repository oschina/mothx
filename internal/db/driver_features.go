package db

import (
	"log"
	"os"
	"strings"

	// This package owns the driver for the whole process: it registers the
	// "sqlite" driver every managed and standalone connection uses, and it is
	// the only production package that imports it. The switches below are the
	// driver-level capabilities (modernc.org/sqlite v1.56–v1.64) this package
	// turns on before the first connection is opened.
	sqlite "modernc.org/sqlite"
)

// Environment switches for the driver capabilities internal/db enables.
//
// Every switch is read once, at package initialization, because the driver
// capabilities they toggle are process-wide and (for OFD locking) may only be
// changed before the first database file lock. They follow the existing
// MOTHX_SQLITE_SYNCHRONOUS convention: a deployment that must fall back to the
// stock driver behavior sets the variable to 0 without changing code.
const (
	// EnvOFDLocking toggles Linux Open File Description locks for database
	// files. Default: on.
	//
	// A POSIX record lock belongs to the (process, inode) pair, so the kernel
	// drops every POSIX lock this process holds on a file at any close(2) of
	// any descriptor of that file. MothX opens the canonical session database
	// with a plain os.OpenFile outside SQLite (the write-permission probe in
	// internal/session's resolveEntryWriteTarget, the migration-failure
	// snapshot copy in this package), so under POSIX locks that close silently
	// strips SQLite's own writer lock and leaves the database unprotected
	// against the other MothX processes that share one session directory. An
	// OFD lock belongs to the open file description and survives such a close.
	//
	// The switch is process-wide by necessity: POSIX and OFD locks taken by
	// one process are different owners to the kernel, so every connection to a
	// given database file inside one process must use the same kind. Locks
	// taken by a process using the other kind still conflict, so a directory
	// shared with an older MothX build keeps mutual exclusion. Where OFD locks
	// do not exist (every platform but Linux, kernels older than 3.15,
	// filesystems that reject them) the driver falls back to POSIX locks and
	// DriverFeatureStatus reports it. The locks coordinating WAL mode through
	// the -shm file stay POSIX locks either way.
	EnvOFDLocking = "MOTHX_SQLITE_OFD_LOCK"

	// EnvStrictPragmas toggles the driver's rejection of a _pragma DSN value
	// that holds more than one SQL statement. Default: on.
	//
	// A _pragma value runs as SQL text, so everything after a ';' runs too.
	// MothX builds its DSNs from code constants, a database path and one
	// validated environment value, so no current DSN can carry a second
	// statement; the switch keeps that a property of the DSN builder rather
	// than of every future caller that assembles one.
	EnvStrictPragmas = "MOTHX_SQLITE_STRICT_PRAGMAS"

	// EnvDefensive toggles SQLite's defensive connection mode on every DSN
	// this package builds. Default: on.
	//
	// Defensive mode turns PRAGMA writable_schema=ON, PRAGMA journal_mode=OFF
	// and PRAGMA schema_version=N into silent no-ops and refuses direct writes
	// to a virtual table's shadow tables and to sqlite_dbpage. MothX uses none
	// of those: FTS5 content is written through the virtual table, WAL is
	// enabled with PRAGMA journal_mode=WAL, and the integrity path uses
	// quick_check, REINDEX and VACUUM INTO, all of which stay available. It is
	// a hardening measure against a damaged or hostile database file, not a
	// sandbox.
	EnvDefensive = "MOTHX_SQLITE_DEFENSIVE"

	// EnvFdatasync toggles committing with fdatasync(2) instead of fsync(2).
	// Default: off (opt-in).
	//
	// The default synchronous mode is WAL + NORMAL, where a commit does not
	// sync at all and the sync happens at checkpoint time, so the saving is
	// limited to checkpoints and to deployments that set
	// MOTHX_SQLITE_SYNCHRONOUS=FULL. Measured on this project's development
	// filesystem (f2fs) the per-commit difference was about 3%; on a
	// journaling filesystem such as ext4 the driver documents up to half the
	// commit time. It stays opt-in because the system call on every commit is
	// observable: a seccomp allowlist that permits fsync but not fdatasync
	// would turn every commit into a disk I/O error.
	EnvFdatasync = "MOTHX_SQLITE_FDATASYNC"
)

// DriverFeatures reports the driver capabilities in effect for this process.
type DriverFeatures struct {
	// OFDLocking reports whether Linux Open File Description locks are in
	// effect for database files. False means POSIX record locks, either
	// because the switch is off or because the platform, kernel or filesystem
	// made the driver fall back.
	OFDLocking bool
	// StrictPragmas reports whether a multi-statement _pragma DSN value is
	// rejected while opening a connection.
	StrictPragmas bool
	// Defensive reports whether the DSNs this package builds enable SQLite's
	// defensive connection mode.
	Defensive bool
	// Fdatasync reports whether a commit syncs with fdatasync(2).
	Fdatasync bool
}

// driverFeatures is applied during package initialization, before any caller
// can open a connection, which is the only point at which OFD locking may be
// switched on.
var driverFeatures = applyDriverFeatures()

func applyDriverFeatures() DriverFeatures {
	if envEnabled(EnvOFDLocking, true) {
		if _, err := sqlite.OFDLocking(true); err != nil && envSet(EnvOFDLocking) {
			// The default is a silent fallback: OFD locks simply do not exist
			// on most platforms. An explicit request that cannot be honored is
			// a deployment mistake worth reporting.
			log.Printf("[db] %s=1 could not be applied: %v", EnvOFDLocking, err)
		}
	}
	if envEnabled(EnvStrictPragmas, true) {
		sqlite.StrictPragmas(true)
	}
	if envEnabled(EnvFdatasync, false) {
		if _, err := sqlite.Fdatasync(true); err != nil {
			log.Printf("[db] %s=1 could not be applied: %v", EnvFdatasync, err)
		}
	}
	return DriverFeatureStatus()
}

// DriverFeatureStatus reports the driver capabilities in effect right now.
//
// It queries the driver rather than the requested configuration: OFD locking
// can fall back to POSIX locks on the first lock attempt, and the operator
// needs to see the mode the connections actually use.
func DriverFeatureStatus() DriverFeatures {
	return DriverFeatures{
		OFDLocking:    sqlite.OFDLockingEnabled(),
		StrictPragmas: sqlite.StrictPragmasEnabled(),
		Defensive:     defensiveMode(),
		Fdatasync:     sqlite.FdatasyncEnabled(),
	}
}

// defensiveMode reports whether the DSNs this package builds enable SQLite's
// defensive connection mode. It is read per DSN so a test or an embedded host
// can observe both shapes without restarting the process; the driver switches
// above stay process-wide.
func defensiveMode() bool {
	return envEnabled(EnvDefensive, true)
}

// envEnabled reads a boolean switch, returning def when the variable is unset
// or holds a value that is not a boolean.
func envEnabled(name string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "":
		return def
	case "1", "true", "on", "yes":
		return true
	case "0", "false", "off", "no":
		return false
	default:
		return def
	}
}

// envSet reports whether an operator set the variable at all, which
// distinguishes an explicit request from the package default.
func envSet(name string) bool {
	return strings.TrimSpace(os.Getenv(name)) != ""
}

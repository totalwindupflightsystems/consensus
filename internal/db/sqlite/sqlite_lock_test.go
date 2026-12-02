// Regression tests for DF-CONSENSUS-074: a planning-style transaction that
// reads first and writes later must not lose its snapshot to a concurrent
// writer, and write-intent transactions must provide that guarantee.
package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

type codedError interface{ Code() int }

func errorCode(err error) int {
	var c codedError
	if errors.As(err, &c) {
		return c.Code()
	}
	return 0
}

func openTestStore(t *testing.T, busyTimeoutMs int) (*DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lock.db")
	store, err := Open(context.Background(), db.Config{URL: "sqlite://" + path, BusyTimeoutMs: busyTimeoutMs})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Exec(context.Background(), `CREATE TABLE lock_probe (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	return store, path
}

// TestDeferredTransactionLosesSnapshotToConcurrentCommit documents the defect
// on the raw driver: a deferred transaction that reads first, while another
// connection commits, cannot upgrade its write and fails with
// SQLITE_BUSY_SNAPSHOT (517) — a code busy_timeout cannot wait out. This is
// the shape the planning run had before DF-CONSENSUS-074.
func TestDeferredTransactionLosesSnapshotToConcurrentCommit(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t, 0)

	tx, err := store.BeginTx(ctx)
	if err != nil {
		t.Fatalf("begin deferred tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Read first: this pins the WAL snapshot.
	if _, err := tx.Query(ctx, `SELECT COUNT(*) FROM lock_probe`); err != nil {
		t.Fatalf("read in tx: %v", err)
	}
	// A concurrent writer commits in the window (API rate-limit accounting,
	// a mid-turn message POST).
	if err := store.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('concurrent')`); err != nil {
		t.Fatalf("concurrent write: %v", err)
	}
	// The upgrade can only fail: waiting cannot repair a stale snapshot.
	err = tx.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('planning')`)
	if err == nil {
		t.Fatal("expected the deferred read→write upgrade to fail, got nil")
	}
	if code := errorCode(err); code&0xff != 5 {
		t.Fatalf("expected a SQLITE_BUSY-family code (5/517), got code %d from %v", code, err)
	}
}

// TestBeginWriteTxSurvivesConcurrentCommit is the fix's regression test: a
// write-intent transaction (BEGIN IMMEDIATE) started after a concurrent commit
// can read and then write without losing a snapshot, because it holds the
// write lock from BEGIN to COMMIT.
func TestBeginWriteTxSurvivesConcurrentCommit(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t, 0)

	// A writer commits immediately before the planning-style transaction opens.
	if err := store.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('before')`); err != nil {
		t.Fatalf("prior write: %v", err)
	}

	tx, err := store.BeginWriteTx(ctx)
	if err != nil {
		t.Fatalf("begin write tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.SetSessionContext(ctx, "session-1"); err != nil {
		t.Fatalf("session context: %v", err)
	}

	if _, err := tx.Query(ctx, `SELECT COUNT(*) FROM lock_probe`); err != nil {
		t.Fatalf("read in write tx: %v", err)
	}
	if err := tx.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('planning')`); err != nil {
		t.Fatalf("write in write tx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit write tx: %v", err)
	}
	if tx.IsActive() {
		t.Error("write tx still active after commit")
	}

	rows, err := store.Query(ctx, `SELECT COUNT(*) AS n FROM lock_probe`)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if got := rows[0]["n"]; got != int64(2) {
		t.Errorf("row count = %v, want 2 (both writes durable)", got)
	}
}

// TestBeginWriteTxHoldsTheWriteLock proves the single-writer discipline behind
// the fix: while a write-intent transaction is open, another connection's
// write is refused after its busy_timeout (SQLITE_BUSY, 5) instead of failing
// a snapshot upgrade, and succeeds once the transaction commits.
func TestBeginWriteTxHoldsTheWriteLock(t *testing.T) {
	ctx := context.Background()
	store, dbPath := openTestStore(t, 0)
	// A second handle with a short busy_timeout keeps the test fast.
	other, err := Open(ctx, db.Config{URL: "sqlite://" + dbPath, BusyTimeoutMs: 250})
	if err != nil {
		t.Fatalf("open second handle: %v", err)
	}
	defer func() { _ = other.Close() }()

	tx, err := store.BeginWriteTx(ctx)
	if err != nil {
		t.Fatalf("begin write tx: %v", err)
	}
	if err := tx.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('holding')`); err != nil {
		t.Fatalf("write in tx: %v", err)
	}

	err = other.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('blocked')`)
	if err == nil {
		t.Fatal("expected the concurrent write to be refused while the write lock is held")
	}
	if code := errorCode(err); code&0xff != 5 {
		t.Fatalf("expected SQLITE_BUSY (5) family while lock is held, got code %d from %v", code, err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := other.Exec(ctx, `INSERT INTO lock_probe (v) VALUES ('after-commit')`); err != nil {
		t.Fatalf("write after commit: %v", err)
	}
}

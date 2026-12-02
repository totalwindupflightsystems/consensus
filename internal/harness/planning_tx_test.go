// DF-CONSENSUS-074: the planning transaction must open on its first WRITE, as
// a write-intent transaction, so it never upgrades a read snapshot taken before
// the LLM call. Reads that precede the first write ride the pool.
package harness

import (
	"context"
	"errors"
	"testing"

	"github.com/wojons/consensus/internal/db"
)

type lazyTxDB struct {
	backend         db.Backend
	poolQueries     int
	poolExecs       int
	beginTxCalls    int
	beginWriteCalls int
	tx              *lazyTx
}

func (d *lazyTxDB) BeginTx(context.Context) (db.Tx, error) {
	d.beginTxCalls++
	d.tx = &lazyTx{}
	return d.tx, nil
}

func (d *lazyTxDB) BeginWriteTx(context.Context) (db.Tx, error) {
	d.beginWriteCalls++
	d.tx = &lazyTx{}
	return d.tx, nil
}

func (d *lazyTxDB) Exec(context.Context, string, ...any) error { d.poolExecs++; return nil }
func (d *lazyTxDB) Query(context.Context, string, ...any) ([]db.Row, error) {
	d.poolQueries++
	return []db.Row{{"source": "pool"}}, nil
}
func (d *lazyTxDB) QueryRow(context.Context, string, ...any) (db.Row, error) {
	d.poolQueries++
	return db.Row{"source": "pool"}, nil
}
func (d *lazyTxDB) Backend() db.Backend { return d.backend }
func (d *lazyTxDB) Close() error        { return nil }

type lazyTx struct {
	execs       int
	queries     int
	commits     int
	rollbacks   int
	active      bool
	sessionID   string
	execErr     error
	setContexts int
}

func (tx *lazyTx) Exec(context.Context, string, ...any) error { tx.execs++; return tx.execErr }
func (tx *lazyTx) Query(context.Context, string, ...any) ([]db.Row, error) {
	tx.queries++
	return []db.Row{{"source": "tx"}}, nil
}
func (tx *lazyTx) QueryRow(context.Context, string, ...any) (db.Row, error) {
	tx.queries++
	return db.Row{"source": "tx"}, nil
}
func (tx *lazyTx) SetSessionContext(_ context.Context, sessionID string) error {
	tx.sessionID = sessionID
	tx.setContexts++
	return nil
}
func (tx *lazyTx) Commit() error   { tx.commits++; return nil }
func (tx *lazyTx) Rollback() error { tx.rollbacks++; return nil }
func (tx *lazyTx) IsActive() bool  { return tx.active }

func TestPlanningTxOpensWriteIntentOnFirstWrite(t *testing.T) {
	ctx := context.Background()
	database := &lazyTxDB{backend: db.BackendSQLite}
	tx := newPlanningTx(database)
	if err := tx.SetSessionContext(ctx, "session-1"); err != nil {
		t.Fatalf("set session context: %v", err)
	}

	// Reads before the first write ride the pool: the transaction holds no
	// state, so there is no snapshot to pin before the LLM call.
	if row, err := tx.QueryRow(ctx, `SELECT 1`); err != nil || row["source"] != "pool" {
		t.Fatalf("pre-write QueryRow = %v, %v; want the pool", row, err)
	}
	if rows, err := tx.Query(ctx, `SELECT 1`); err != nil || rows[0]["source"] != "pool" {
		t.Fatalf("pre-write Query = %v, %v; want the pool", rows, err)
	}
	if database.beginWriteCalls != 0 || database.beginTxCalls != 0 {
		t.Fatalf("read opened a transaction: write=%d deferred=%d", database.beginWriteCalls, database.beginTxCalls)
	}

	// The first write opens the write-intent transaction exactly once.
	if err := tx.Exec(ctx, `UPDATE sessions SET status = 'planning'`); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if database.beginWriteCalls != 1 {
		t.Fatalf("write-intent begins = %d, want 1", database.beginWriteCalls)
	}
	if database.beginTxCalls != 0 {
		t.Fatalf("deferred begins = %d, want 0", database.beginTxCalls)
	}
	if database.tx.setContexts != 1 || database.tx.sessionID != "session-1" {
		t.Fatalf("session context not applied on open: contexts=%d id=%q", database.tx.setContexts, database.tx.sessionID)
	}

	// After it is open, reads must see the transaction's own writes.
	if row, err := tx.QueryRow(ctx, `SELECT 1`); err != nil || row["source"] != "tx" {
		t.Fatalf("post-open QueryRow = %v, %v; want the tx", row, err)
	}
	if err := tx.Exec(ctx, `UPDATE sessions SET status = 'idle'`); err != nil {
		t.Fatalf("second write: %v", err)
	}
	if database.beginWriteCalls != 1 {
		t.Fatalf("transaction re-opened on the second write: begins=%d", database.beginWriteCalls)
	}
	if database.tx.execs != 2 {
		t.Fatalf("tx execs = %d, want 2", database.tx.execs)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if database.tx.commits != 1 {
		t.Fatalf("tx commits = %d, want 1", database.tx.commits)
	}
	if tx.IsActive() {
		t.Error("planning tx still active after commit")
	}
	if err := tx.Commit(); err != nil {
		t.Errorf("second commit should be a no-op, got %v", err)
	}
}

func TestPlanningTxNeverOpensWithoutAWrite(t *testing.T) {
	ctx := context.Background()
	database := &lazyTxDB{backend: db.BackendSQLite}
	tx := newPlanningTx(database)

	if _, err := tx.Query(ctx, `SELECT 1`); err != nil {
		t.Fatalf("query: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if database.beginWriteCalls != 0 || database.beginTxCalls != 0 {
		t.Fatalf("a read-only run opened a transaction (write=%d deferred=%d)", database.beginWriteCalls, database.beginTxCalls)
	}
	if tx.IsActive() {
		t.Error("planning tx still active after rollback")
	}
}

func TestPlanningTxReopenStartsFreshTransaction(t *testing.T) {
	ctx := context.Background()
	database := &lazyTxDB{backend: db.BackendSQLite}
	tx := newPlanningTx(database)

	if err := tx.Exec(ctx, `UPDATE t SET v = 1`); err != nil {
		t.Fatalf("write: %v", err)
	}
	first := database.tx
	tx.reopen()
	if err := tx.Exec(ctx, `UPDATE t SET v = 2`); err != nil {
		t.Fatalf("write after reopen: %v", err)
	}
	if database.beginWriteCalls != 2 {
		t.Fatalf("write-intent begins = %d, want 2 (a fresh tx after reopening)", database.beginWriteCalls)
	}
	if database.tx == first {
		t.Fatal("reopen reused the failed transaction")
	}
}

// Postgres keeps the original behavior: the transaction opens on the first
// operation (read or write) through the deferred BeginTx, preserving RLS
// session context for reads.
func TestPlanningTxPostgresOpensOnFirstRead(t *testing.T) {
	ctx := context.Background()
	database := &lazyTxDB{backend: db.BackendPostgres}
	tx := newPlanningTx(database)
	if err := tx.SetSessionContext(ctx, "session-pg"); err != nil {
		t.Fatalf("set session context: %v", err)
	}
	if _, err := tx.Query(ctx, `SELECT 1`); err != nil {
		t.Fatalf("query: %v", err)
	}
	if database.beginTxCalls != 1 || database.beginWriteCalls != 0 {
		t.Fatalf("postgres begin (deferred=%d write=%d), want one deferred begin", database.beginTxCalls, database.beginWriteCalls)
	}
	if database.tx.sessionID != "session-pg" {
		t.Fatalf("postgres session context = %q, want session-pg", database.tx.sessionID)
	}
}

func TestPlanningTxPropagatesBeginErrors(t *testing.T) {
	ctx := context.Background()
	database := &failingBeginDB{err: errors.New("begin refused")}
	tx := newPlanningTx(database)
	if err := tx.Exec(ctx, `UPDATE t SET v = 1`); err == nil {
		t.Fatal("expected the write to surface the begin error")
	}
	if tx.IsActive() != true {
		t.Fatal("an unopened transaction has nothing to commit; it stays active until commit/rollback")
	}
}

type failingBeginDB struct{ err error }

func (d *failingBeginDB) BeginTx(context.Context) (db.Tx, error) { return nil, d.err }
func (d *failingBeginDB) BeginWriteTx(context.Context) (db.Tx, error) {
	return nil, d.err
}
func (d *failingBeginDB) Exec(context.Context, string, ...any) error              { return nil }
func (d *failingBeginDB) Query(context.Context, string, ...any) ([]db.Row, error) { return nil, nil }
func (d *failingBeginDB) QueryRow(context.Context, string, ...any) (db.Row, error) {
	return nil, nil
}
func (d *failingBeginDB) Backend() db.Backend { return db.BackendSQLite }
func (d *failingBeginDB) Close() error        { return nil }

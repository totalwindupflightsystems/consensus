// Package sqlite implements the db.DB interface for SQLite via modernc.org/sqlite.
//
// SQLite is the local-first backend for single-user and air-gapped deployments.
// Uses database/sql with modernc.org/sqlite driver (pure Go, no CGO).
//
// axiom:trace work_item=runtime-harness-01 spec=specs/003-database.md,specs/021-repository-layout.md plan=phase-1/task-1-1/step-1-1-2
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure-Go SQLite driver

	"github.com/wojons/consensus/internal/db"
)

// DB is a SQLite-backed implementation of db.DB.
type DB struct {
	conn *sql.DB
}

// Open creates a new SQLite connection.
// The connection URL format is "sqlite://path/to/file.db" or "sqlite://:memory:".
func Open(ctx context.Context, cfg db.Config) (*DB, error) {
	path := strings.TrimPrefix(cfg.URL, "sqlite://")
	if path == "" {
		return nil, fmt.Errorf("sqlite: empty path in URL %q", cfg.URL)
	}

	// SQLite does not create parent directories for a new database file, and
	// the default URL lives under ~/.consensus which does not exist on a fresh
	// machine (C-GAP-026). Create the parent up-front so the first open
	// succeeds. 0700: the database may hold sensitive agent state. Skip
	// :memory: and file: URIs, which have no filesystem parent.
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("sqlite: create parent directory %q: %w", dir, err)
			}
		}
	}

	// Resolve busy timeout (default: 5000ms)
	busyTO := cfg.BusyTimeoutMs
	if busyTO <= 0 {
		busyTO = 5000
	}
	busyPragma := fmt.Sprintf("_pragma=busy_timeout(%d)", busyTO)

	// Add query parameters for WAL mode, busy timeout, and foreign keys
	dsn := path
	if !strings.Contains(dsn, "?") {
		dsn += "?_pragma=journal_mode(WAL)&" + busyPragma + "&_pragma=foreign_keys(on)"
	} else {
		if !strings.Contains(dsn, "_pragma=journal_mode") {
			dsn += "&_pragma=journal_mode(WAL)"
		}
		if !strings.Contains(dsn, "_pragma=busy_timeout") {
			dsn += "&" + busyPragma
		}
		if !strings.Contains(dsn, "_pragma=foreign_keys") {
			dsn += "&_pragma=foreign_keys(on)"
		}
	}

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open failed: %w", err)
	}

	// Verify connection
	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("sqlite: ping failed: %w", err)
	}

	// Explicitly enable WAL mode and busy timeout (driver may not honor DSN pragmas)
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA journal_mode=WAL; PRAGMA busy_timeout=%d; PRAGMA foreign_keys=ON", busyTO)); err != nil {
		slog.Warn("sqlite: explicit pragmas failed", "error", err)
	}

	// WAL mode allows concurrent readers alongside one writer.
	// Set higher to let heartbeat + planning + event polling coexist.
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 4
	}
	conn.SetMaxOpenConns(maxOpen)

	return &DB{conn: conn}, nil
}

// Backend returns the database backend type.
func (d *DB) Backend() db.Backend {
	return db.BackendSQLite
}

// BeginTx starts a SQLite transaction.
func (d *DB) BeginTx(ctx context.Context) (db.Tx, error) {
	tx, err := d.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin tx: %w", err)
	}
	return &Tx{tx: tx, active: true}, nil
}

// BeginWriteTx opens a transaction that already holds SQLite's write lock
// (BEGIN IMMEDIATE) instead of the deferred BEGIN database/sql issues.
//
// DF-CONSENSUS-074: a deferred transaction that reads first takes a WAL
// snapshot at that read; when another connection (the API's per-request
// rate-limit accounting, a message POSTed mid-turn) commits before this
// transaction's first write, SQLite refuses the upgrade with
// SQLITE_BUSY_SNAPSHOT (517). The busy handler is never invoked for 517 —
// waiting cannot repair a stale snapshot — so busy_timeout cannot rescue it,
// which is how every planning turn used to end in a WARN + retry.
//
// BEGIN IMMEDIATE queues on busy_timeout instead (writer-vs-writer is a
// waitable state) and makes the transaction the writer from birth, so no
// later statement can lose a snapshot race. Callers whose first statement is
// a write should use this; read-only transactions keep BeginTx so a reader
// never excludes writers.
func (d *DB) BeginWriteTx(ctx context.Context) (db.Tx, error) {
	// database/sql cannot issue a custom BEGIN for Tx, so own a connection
	// explicitly: every statement on this connection runs inside the
	// transaction until COMMIT/ROLLBACK.
	conn, err := d.conn.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("sqlite: begin write tx: acquire connection: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("sqlite: begin write tx: %w", err)
	}
	return &writeTx{conn: conn, active: true}, nil
}

// Exec executes a query without returning rows.
func (d *DB) Exec(ctx context.Context, query string, args ...any) error {
	_, err := d.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("sqlite: exec: %w", err)
	}
	return nil
}

// Query executes a query that returns rows.
func (d *DB) Query(ctx context.Context, query string, args ...any) ([]db.Row, error) {
	rows, err := d.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanRows(rows)
}

// QueryRow executes a query that returns at most one row.
func (d *DB) QueryRow(ctx context.Context, query string, args ...any) (db.Row, error) {
	rows, err := d.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query row: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, fmt.Errorf("sqlite: no rows in result")
	}

	row, err := scanSingleRow(rows)
	if err != nil {
		return nil, err
	}

	if rows.Next() {
		return nil, fmt.Errorf("sqlite: multiple rows returned")
	}

	return row, rows.Err()
}

// Close closes the database connection.
func (d *DB) Close() error {
	return d.conn.Close()
}

// ============================================================================
// Transaction
// ============================================================================

// Tx wraps a database/sql transaction.
type Tx struct {
	tx        *sql.Tx
	sessionID string
	active    bool
}

// Exec executes a query within the transaction.
func (tx *Tx) Exec(ctx context.Context, query string, args ...any) error {
	_, err := tx.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("sqlite tx: exec: %w", err)
	}
	return nil
}

// Query executes a query that returns rows within the transaction.
func (tx *Tx) Query(ctx context.Context, query string, args ...any) ([]db.Row, error) {
	rows, err := tx.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite tx: query: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanRows(rows)
}

// QueryRow executes a query that returns at most one row within the transaction.
func (tx *Tx) QueryRow(ctx context.Context, query string, args ...any) (db.Row, error) {
	rows, err := tx.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite tx: query row: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, fmt.Errorf("sqlite tx: no rows in result")
	}

	row, err := scanSingleRow(rows)
	if err != nil {
		return nil, err
	}

	if rows.Next() {
		return nil, fmt.Errorf("sqlite tx: multiple rows returned")
	}

	return row, rows.Err()
}

// SetSessionContext stores the session ID for Go-layer RLS enforcement.
// SQLite doesn't have native RLS, so session-filtering happens in Go hooks.
func (tx *Tx) SetSessionContext(ctx context.Context, sessionID string) error {
	tx.sessionID = sessionID
	return nil
}

// Commit commits the transaction.
func (tx *Tx) Commit() error {
	tx.active = false
	return tx.tx.Commit()
}

// Rollback aborts the transaction.
func (tx *Tx) Rollback() error {
	tx.active = false
	return tx.tx.Rollback()
}

// IsActive returns true if the transaction has not been committed or rolled back.
func (tx *Tx) IsActive() bool {
	return tx.active
}

// ============================================================================
// Write-intent transaction (BEGIN IMMEDIATE)
// ============================================================================

// writeTx is a transaction begun with BEGIN IMMEDIATE by BeginWriteTx. It
// owns a dedicated connection for its whole life (database/sql's Tx cannot
// issue SQL before BEGIN), so its statements all run inside the transaction
// and nothing can interleave on that connection.
type writeTx struct {
	conn      *sql.Conn
	sessionID string
	active    bool
}

// Exec executes a query within the transaction.
func (tx *writeTx) Exec(ctx context.Context, query string, args ...any) error {
	_, err := tx.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("sqlite tx: exec: %w", err)
	}
	return nil
}

// Query executes a query that returns rows within the transaction.
func (tx *writeTx) Query(ctx context.Context, query string, args ...any) ([]db.Row, error) {
	rows, err := tx.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite tx: query: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanRows(rows)
}

// QueryRow executes a query that returns at most one row within the transaction.
func (tx *writeTx) QueryRow(ctx context.Context, query string, args ...any) (db.Row, error) {
	rows, err := tx.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite tx: query row: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, fmt.Errorf("sqlite tx: no rows in result")
	}

	row, err := scanSingleRow(rows)
	if err != nil {
		return nil, err
	}

	if rows.Next() {
		return nil, fmt.Errorf("sqlite tx: multiple rows returned")
	}

	return row, rows.Err()
}

// SetSessionContext stores the session ID for Go-layer RLS enforcement.
// SQLite doesn't have native RLS, so session-filtering happens in Go hooks.
func (tx *writeTx) SetSessionContext(_ context.Context, sessionID string) error {
	tx.sessionID = sessionID
	return nil
}

// Commit commits the transaction and releases its connection. The context is
// always Background: a cancelled caller must not leave the connection bound to
// an open write transaction (database/sql's Tx rolls back on context cancel;
// an explicitly-owned connection has nobody else to do it).
func (tx *writeTx) Commit() error {
	if !tx.active {
		return nil
	}
	tx.active = false
	_, err := tx.conn.ExecContext(context.Background(), "COMMIT")
	closeErr := tx.conn.Close()
	if err != nil {
		return fmt.Errorf("sqlite tx: commit: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("sqlite tx: release connection: %w", closeErr)
	}
	return nil
}

// Rollback aborts the transaction and releases its connection.
func (tx *writeTx) Rollback() error {
	if !tx.active {
		return nil
	}
	tx.active = false
	_, err := tx.conn.ExecContext(context.Background(), "ROLLBACK")
	closeErr := tx.conn.Close()
	if err != nil {
		return fmt.Errorf("sqlite tx: rollback: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("sqlite tx: release connection: %w", closeErr)
	}
	return nil
}

// IsActive returns true if the transaction has not been committed or rolled back.
func (tx *writeTx) IsActive() bool { return tx.active }

// ============================================================================
// Row scanning helpers
// ============================================================================

func scanRows(rows *sql.Rows) ([]db.Row, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("scan: columns: %w", err)
	}

	var results []db.Row
	for rows.Next() {
		row, err := scanRow(rows, columns)
		if err != nil {
			return nil, err
		}
		results = append(results, row)
	}
	return results, rows.Err()
}

func scanSingleRow(rows *sql.Rows) (db.Row, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("scan: columns: %w", err)
	}
	return scanRow(rows, columns)
}

func scanRow(rows *sql.Rows, columns []string) (db.Row, error) {
	values := make([]any, len(columns))
	valuePtrs := make([]any, len(columns))
	for i := range values {
		valuePtrs[i] = &values[i]
	}

	if err := rows.Scan(valuePtrs...); err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}

	row := make(db.Row, len(columns))
	for i, col := range columns {
		row[col] = normalizeValue(values[i])
	}
	return row, nil
}

// normalizeValue converts driver-specific types to standard Go types.
// TEXT must pass through byte-for-byte: content columns are raw user text,
// never parsed or re-encoded (DF-CONSENSUS-45 — a JSON-decode pass here made
// a shim message like "Reply with \"quoted\" text" land in memory_events as a
// JSON-quoted string, so the read side re-encoded what the write side stored).
func normalizeValue(v any) any {
	switch val := v.(type) {
	case []byte:
		return string(val)
	case int64:
		return val
	case float64:
		return val
	case bool:
		return val
	case nil:
		return nil
	default:
		return val
	}
}

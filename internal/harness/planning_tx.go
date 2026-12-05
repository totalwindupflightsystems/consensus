// Planning transaction: the one transaction a planning run is allowed to hold.
//
// axiom:trace work_item=DF-CONSENSUS-074
package harness

import (
	"context"
	"fmt"

	"github.com/wojons/consensus/internal/db"
)

// planningTx is the planning run's write-transaction handle, opened lazily
// on its first write and committed at every conversational turn boundary.
//
// HARDEN-PLAN-01 keeps ONE transaction per conversational turn so the
// staged work and the user-message consumption stamps of that turn commit
// atomically. Opening that transaction up-front as a deferred transaction
// (the old shape) made the run's first write an upgrade of a read snapshot
// taken BEFORE the LLM call. Any committed write in that window — the API's
// per-request rate-limit accounting on a status poll, a message POSTed
// mid-turn — made SQLite answer the upgrade with SQLITE_BUSY_SNAPSHOT (517),
// which busy_timeout cannot repair (the busy handler is not invoked for a
// stale snapshot). Every turn therefore ended in a WARN and a rollback/retry
// (DF-CONSENSUS-074).
//
// The transaction opens on the first WRITE, through db.WriteTxBeginner
// (SQLite: BEGIN IMMEDIATE), so it is the writer from birth and never
// upgrades a snapshot. Reads issued before the first write ride the pool:
// the transaction holds no uncommitted state yet, so there is nothing it
// could show that the pool would not.
//
// INT-CI-017: the turn's transaction is committed at the turn boundary
// (CommitBurst), before the next h.LLMClient.Call, and reopens lazily on the
// next write. The previous shape kept BEGIN IMMEDIATE open from turn 1's
// first write (markUserMessagesRead) until the terminal action — one
// session therefore held SQLite's single write lock across EVERY LLM call
// in the planning loop, and every other session's pool writes (the atomic
// claim UPDATE, the respond reply insert) failed after busy_timeout with
// "database is locked (5)". The write lock is now held only for the short
// post-response write burst of each turn — never across LLM latency. The
// durable planning prefix (consumption stamps, staged rows, executed
// effects) commits at each boundary; terminal handlers promote staged rows
// by status (committed / rolled_back / failed), so the externally visible
// commit/rollback outcome is preserved without holding the lock.
//
// On backends without write-intent transactions (Postgres) the transaction
// opens on the first operation, read or write, keeps its single long-lived
// shape (CommitBurst is a no-op), and the deferred/RLS behavior is
// unchanged — Postgres has no single-writer lock to release.
type planningTx struct {
	database db.DB

	tx        db.Tx
	sessionID string
	done      bool
}

func newPlanningTx(database db.DB) *planningTx {
	return &planningTx{database: database}
}

// open starts the transaction. writeIntent selects BEGIN IMMEDIATE-capable
// begin when the backend supports it; reads that precede the first write on
// SQLite are deliberately NOT opened (they use the pool).
func (p *planningTx) open(ctx context.Context, writeIntent bool) error {
	if p.tx != nil {
		return nil
	}
	var (
		tx  db.Tx
		err error
	)
	// The transaction is intentionally detached from the caller's context:
	// database/sql's BeginTx rolls the transaction back when its context
	// fires, and the planning deadline spans long LLM calls. Statements keep
	// their own (caller) contexts.
	if writeIntent {
		if w, ok := p.database.(db.WriteTxBeginner); ok {
			tx, err = w.BeginWriteTx(context.Background())
		} else {
			tx, err = p.database.BeginTx(context.Background())
		}
	} else {
		tx, err = p.database.BeginTx(context.Background())
	}
	if err != nil {
		return fmt.Errorf("planning: begin tx: %w", err)
	}
	p.tx = tx
	if p.sessionID != "" {
		if ctxErr := p.tx.SetSessionContext(ctx, p.sessionID); ctxErr != nil {
			_ = p.tx.Rollback()
			p.tx = nil
			return fmt.Errorf("planning: set session context: %w", ctxErr)
		}
	}
	return nil
}

// Exec runs a write. The first write opens the transaction as a write-intent
// transaction, which is the whole point of this type.
func (p *planningTx) Exec(ctx context.Context, query string, args ...any) error {
	if err := p.open(ctx, true); err != nil {
		return err
	}
	return p.tx.Exec(ctx, query, args...)
}

// Query runs a read. Before the first write (SQLite only) it rides the pool;
// after the transaction is open it must see the transaction's own writes.
func (p *planningTx) Query(ctx context.Context, query string, args ...any) ([]db.Row, error) {
	if p.tx == nil {
		if p.database.Backend() != db.BackendSQLite {
			if err := p.open(ctx, false); err != nil {
				return nil, err
			}
			return p.tx.Query(ctx, query, args...)
		}
		return p.database.Query(ctx, query, args...)
	}
	return p.tx.Query(ctx, query, args...)
}

// QueryRow runs a single-row read with the same routing as Query.
func (p *planningTx) QueryRow(ctx context.Context, query string, args ...any) (db.Row, error) {
	if p.tx == nil {
		if p.database.Backend() != db.BackendSQLite {
			if err := p.open(ctx, false); err != nil {
				return nil, err
			}
			return p.tx.QueryRow(ctx, query, args...)
		}
		return p.database.QueryRow(ctx, query, args...)
	}
	return p.tx.QueryRow(ctx, query, args...)
}

// SetSessionContext records the RLS identity; it is applied when the
// transaction opens.
func (p *planningTx) SetSessionContext(ctx context.Context, sessionID string) error {
	p.sessionID = sessionID
	if p.tx == nil {
		return nil
	}
	return p.tx.SetSessionContext(ctx, sessionID)
}

// Commit commits the transaction. A run that never wrote has nothing to
// commit.
func (p *planningTx) Commit() error {
	p.done = true
	if p.tx == nil {
		return nil
	}
	err := p.tx.Commit()
	p.tx = nil
	return err
}

// CommitBurst commits the open transaction WITHOUT ending the run: the
// wrapper resets so the next write opens a fresh write-intent transaction.
// This is the INT-CI-017 turn-boundary commit — it releases SQLite's write
// lock before the next LLM call while keeping the turn's durable prefix
// (consumption stamps, staged rows, executed effects) committed. A no-op
// when no transaction is open, and a no-op on Postgres, which keeps its
// single long-lived transaction (no single-writer lock to release).
func (p *planningTx) CommitBurst() error {
	if p.database.Backend() != db.BackendSQLite {
		return nil
	}
	if p.tx == nil {
		return nil
	}
	if err := p.tx.Commit(); err != nil {
		return fmt.Errorf("planning: turn-boundary commit: %w", err)
	}
	p.tx = nil
	return nil
}

// Rollback aborts the transaction (a no-op when it was never opened).
func (p *planningTx) Rollback() error {
	p.done = true
	if p.tx == nil {
		return nil
	}
	err := p.tx.Rollback()
	p.tx = nil
	return err
}

// IsActive reports whether the run still owns an uncommitted transaction.
func (p *planningTx) IsActive() bool { return !p.done }

// reopen discards a failed transaction so the next operation starts a fresh
// one. Used by the SQLite busy retry: once a write could not be applied, the
// transaction's state cannot be trusted and must be replaced.
func (p *planningTx) reopen() {
	if p.tx != nil {
		_ = p.tx.Rollback()
		p.tx = nil
	}
	p.done = false
}

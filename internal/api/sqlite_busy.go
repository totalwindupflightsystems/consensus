// Package api: INT-CI-017 residual (S9 soak attempt7, 8 busy errors) — the
// message-admission write path's bounded SQLite busy-retry seam.
//
// Attempt7 attribution: every remaining "database is locked" in serve.log was
// API-layer — 7x the memory_events INSERT and 1x the wake-session CAS in
// handleSessionMessage (internal/api/sessions.go). Both are single pool
// statements racing the planning loop's writer bursts; a busy attempt never
// applied, so each retry is a clean re-attempt and the handler semantics are
// unchanged (500 only after the budget is exhausted). busy_timeout itself is
// NOT widened: each attempt still waits at most the configured 5000ms, and
// the budget/backoff arithmetic mirrors the harness seam exactly
// (internal/harness/planning.go retryOnSQLiteBusy / claimSessionWithRetry:
// 6 retries, 10ms doubling base ≈ 35s worst-case protection). This file
// lives in api (not a harness import) because an api → harness import would
// cycle (internal/api/server.go).
package api

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	// apiSQLiteBusyMaxRetries bounds the seam's re-attempts on busy-class
	// errors. Mirrors sqliteBusyMaxRetries in internal/harness/planning.go
	// so both writers survive the same starvation window (S9 soak attempt6:
	// ≥14.6s waits; 6 retries ≈ 35s of busy_timeout protection).
	apiSQLiteBusyMaxRetries = 6
	// apiSQLiteBusyBackoffBase is the doubling base between attempts.
	// Mirrors sqliteBusyBackoffBase in internal/harness/planning.go.
	apiSQLiteBusyBackoffBase = 10 * time.Millisecond
)

// sqliteBusyCoder is the driver error surface the busy seam classifies on:
// modernc.org/sqlite's *sqlite.Error implements Code() int, and the
// SQLITE_BUSY family is code 5 (SQLITE_BUSY 5, SQLITE_BUSY_SNAPSHOT 517 —
// 517&0xff == 5, matching the harness seam's classification).
type sqliteBusyCoder interface {
	Code() int
}

// isSQLiteBusyError reports whether err is a busy-class SQLite error.
// Same classification as internal/harness/planning.go isSQLiteBusyError.
func isSQLiteBusyError(err error) bool {
	var codeErr sqliteBusyCoder
	return errors.As(err, &codeErr) && codeErr.Code()&0xff == 5
}

// transitionToThinkingWithBusyRetry routes the wake CAS through the bounded
// busy-retry seam (INT-CI-017 residual). Only the busy class retries — a
// busy attempt never applied, so re-running the compare-and-set is a clean
// re-attempt with unchanged semantics; a non-busy error (or exhausted
// budget) returns the last error, and a clean miss (transitioned=false,
// another writer owned the row) is not an error and never retried.
func transitionToThinkingWithBusyRetry(ctx context.Context, q sessionStatusQuerier, sessionID, observedStatus string, observedIteration int64, now string) (bool, error) {
	transitioned := false
	err := retryOnSQLiteBusy(ctx, sessionID, "wake session for message", func() error {
		applied, attemptErr := transitionToThinkingIfUnchanged(ctx, q, sessionID, observedStatus, observedIteration, now)
		transitioned = applied
		return attemptErr
	})
	return transitioned, err
}

// retryOnSQLiteBusy re-runs op up to apiSQLiteBusyMaxRetries times when it
// fails with a busy-class error, backing off apiSQLiteBusyBackoffBase<<attempt
// between attempts (same bounded seam as the harness planning writes). Any
// other error, or budget exhaustion, returns the last error to the caller for
// its normal failure path. The ctx cancellation arm releases the backoff
// timer promptly on shutdown.
func retryOnSQLiteBusy(ctx context.Context, sessionID, op string, fn func() error) error {
	for attempt := 0; ; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		if !isSQLiteBusyError(err) || attempt >= apiSQLiteBusyMaxRetries {
			return err
		}
		delay := apiSQLiteBusyBackoffBase << attempt
		slog.Debug("api: retrying statement after sqlite busy",
			"session_id", sessionID, "op", op, "attempt", attempt+1, "backoff", delay, "error", err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

# INT-CI-CONSENSUS-005 / BUG014 — waiter starvation under host load: stale thinking overwrite

Worktree: `wt/INT-CI-CONSENSUS-005-R4` (isolated), base `ad0104e3` (origin/main tip at
dispatch; origin advanced 3 commits during the session — the work was NOT rebased, per
the worker brief's dispatch-base rule). All timestamps local (UTC-05:00), 2026-12-05.

ch:trace row=INT-CI-CONSENSUS-005 spec=none:board-task test=internal/api/message_transition_cas_test.go,internal/shim/opencode/bug014_stale_overwrite_test.go doc=docs/testing/INT-CI-CONSENSUS-005.md evidence=docs/testing/INT-CI-CONSENSUS-005.md witness=none:worker-local-load-rig verdict=none:pending commit=none:pending memory=none:pending

## Verdict

**Root cause (confirmed interleaving defect, deterministic reproduction):** the
idle/booting → thinking transition on every message-admission path was a blind UPDATE
keyed on nothing but the session id, applied with the status+iteration read BEFORE the
user_message insert. A turn that completed inside the insert→update window settled the
session back to idle at an advanced iteration; the delayed UPDATE then overwrote that
settled idle back to `thinking`. The opencode shim's synchronous waiter only accepts a
`text_block` while the session is `idle`, so it refused the already-present answer and
spun until its context budget expired — the full-suite-only 504s.

**Fix:** the transition is now a single-statement compare-and-set
(`UPDATE ... WHERE id AND status = observed AND iteration = observed ... RETURNING id`)
on all three api admission paths, and the `thinking` event is published only when the
CAS actually transitioned the row. No timing, polling-interval, or budget values were
touched (2s test 200-arm, 100ms 504-arm, 90s default all unchanged).

## Mechanism (file:line, pre-fix)

Contended resource: the `sessions` row's `(status, iteration)` pair.

1. `internal/api/service.go:465` — `MessageService.SendMessage` reads
   `status, iteration` (`getSessionStatus`).
2. `internal/api/service.go:478-484` — the `user_message` row is inserted.
3. `internal/api/service.go:491-493` (pre-fix) — the unconditional
   `UPDATE sessions SET status='thinking', iteration=iteration+1 WHERE id=$2`
   runs with the STALE read from step 1; between steps 2 and 3 there is no guard.
4. A fast publisher (in production: a planning turn claiming the session) observes the
   inserted message, persists its reply, and settles the session:
   `internal/harness/planning.go:821-826` (`handleCommitV2`) and
   `internal/harness/planning.go:854-860` (`handleRespond`) both settle
   `status='idle', iteration=iteration+1` in the same transaction as the `text_block`.
5. The delayed step-3 UPDATE then clobbers `idle` → `thinking`. The waiter,
   `internal/shim/opencode/service_adapter.go:154-160`, accepts a `text_block` only
   `if status == "idle"` — so it spins on the present-but-refused answer until
   `ctx.Done()` (`service_adapter.go:168-171`). Host load widens the step-2→3 window
   (goroutine scheduling), which is why the starvation appeared only in full-suite runs
   under load and never solo.

Why the CAS removes it: the completed turn's settle ADVANCES `iteration`
(monotonic counter), so the post-settle row can never satisfy
`status = observed AND iteration = observed`. The UPDATE ... RETURNING then matches
zero rows atomically at write time — there is no check-then-act window left — and no
`thinking` event is published for a transition that did not happen. A missed CAS is
always safe: the session has an owner (a sibling send's successful transition, an
in-flight turn, or a completed turn whose settle already answered the message), and
`requeueArrivedUserMessages` (`internal/harness/executor.go:1099-1147`, DF-CONSENSUS-084)
re-arms any mid-run arrival the settling turn did not consume.

## The change

- `internal/api/service.go` — `SendMessage` transition routed through the new named
  helper `transitionToThinkingIfUnchanged` (service method → package-level function
  taking a `sessionStatusQuerier`, so `db.Tx` callers share it); `thinking` event only
  on an applied transition; a failed transition logs a WARN instead of the pre-fix
  silent `_ =`.
- `internal/api/sessions.go` (same defect class, native REST surfaces):
  `handleSessionMessage` (idle/booting/failed arm) uses the same CAS; a missed CAS
  reports `queued: true` (the session has an owner) instead of publishing a phantom
  `thinking` event. `handleIdempotentSessionMessage` runs the CAS inside its open
  transaction (`wakeSession = transitioned`), which is correct on Postgres
  READ COMMITTED: the statement sees the latest committed row at execution time.
  The shared statement also resets `completed_at` (the failed-recovery arm's existing
  semantic; a no-op for idle/booting rows, where it is always NULL).
- Regression tests (deterministic, no goroutine races):
  `internal/api/message_transition_cas_test.go` — CAS unit arms (applies when the row
  is untouched / skips when the observed pair is stale) plus a full-`SendMessage` test
  that forces the exact interleaving at the `db.DB` seam (the wrapped connection
  completes the turn the instant the user_message INSERT lands, before the transition).
  `internal/shim/opencode/bug014_stale_overwrite_test.go` — adapter-level: the forced
  interleaving must still let the waiter return the completed turn's `text_block` and
  leave the session `idle`.

## RED proof (pre-fix tree, this session)

- `TestBUG014_CompletedTurnSurvivesStaleThinkingTransition` (pre-fix):
  `SendMessage: waiting for agent response for session s1: context deadline exceeded`
  at the 2s budget arm — the production starvation signature, deterministically.
- `TestSendMessage_CompletedTurnCannotBeOverwrittenByStaleTransition` (pre-fix):
  `completed publisher was overwritten: status="thinking" (iteration 2), want idle/1` —
  the same assertion string the prior tick's removed forced-interleaving probe produced.

## Measured runs (post-fix, this worktree)

- `go build ./...` — clean. `go vet ./internal/api ./internal/shim/opencode` — clean.
- Targeted pair, 5 consecutive runs
  (`TestBUG014_IterationDriftBetweenCaptureAndResponseResolves|TestSendMessageStoresRawUserText`):
  0.427s / 0.365s / 0.363s / 0.361s / 0.361s, all PASS (ambient loadavg ~10).
- Package suite: `go test -short -count=1 ./internal/shim/opencode ./internal/api` —
  PASS (13.986s / 1.804s).
- Host-load run: 10+8 bounded `timeout 150s yes > /dev/null` CPU hogs
  (script: `docs/testing/evidence/intci005-load-hogs.sh`, self-terminating; `pgrep yes`
  confirms none left behind). Targeted pair PASS in 0.362s at loadavg
  **26.79 → 28.49** (01:25:54 → 01:25:57).

## Honest scope notes

- **The in-suite starvation was NOT re-captured this attempt.** Three full-package
  pre-fix runs under load (loadavg 30.21, 26.82, ~19; runs 2 and 3 captured to file)
  each failed ONLY the new deterministic regression test — the two originally-starving
  tests passed in every pre-fix attempt. The original starvation needs the whole repo
  suite (all packages, not just the shim package) plus fleet-level ambient load to
  widen the window; per the row's instruction this is stated plainly rather than
  faked. The defect itself is proven by the deterministic RED reproductions above,
  which fail on the exact pre-fix overwrite string and the exact 2s starvation
  signature.
- The first pre-fix full-package run (loadavg 30.21, 21.676s) FAILED but its per-test
  failure names were not captured (output truncated by a WARN flood); runs 2 and 3
  were captured and each name only the new regression test.
- **Residual sibling surface (not changed, semantics differ):**
  `internal/mcp/tools.go:290-294` (`toolSendMessage`) has the same read→insert→update
  shape, but its wake does not advance `iteration` and deliberately wakes `paused`
  sessions — a CAS there is a semantic change beyond this row. It also feeds no
  synchronous waiter. Flagging for a follow-up row rather than widening this fix.

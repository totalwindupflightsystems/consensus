# INT-CI-016 — paused mock integration tests: root cause, hardening, measured runs

Worktree: `wt/INT-CI-016-R2` (isolated), base `5f160c8f` (origin/main tip at dispatch).
Host: 16 cores; synthetic load rig = 20 `yes` spinners on top of the ambient fleet load;
1-minute loadavg held at **25.66–37.09** across every measured run (per-run values below).
All runs executed in a clean environment (`env -i PATH HOME TERM LANG`) — nothing from
`~/.hermes/.env` or the ambient fleet environment is sourced; `DEEPSEEK_API_KEY` is absent,
so `TestDemo_FullAgentHarness` skips by its own design (`DEEPSEEK_API_KEY not set`).
All timestamps local (UTC-05:00), 2026-11-28.

ch:trace row=INT-CI-016 spec=none:board-task test=demo/pause_hardening_test.go doc=docs/testing/INT-CI-016.md evidence=docs/testing/INT-CI-016.md witness=none:worker-local-load-rig verdict=none:pending commit=none:pending memory=none:pending

## Verdict

**Root cause (measured, three layers):**

1. **The stall itself — consecutive-error circuit breaker, not the HITL approval wall.**
   The smoke config sets `max_consecutive_errors: 2`. Under host load the planning-entry
   steps that run BEFORE the first LLM call (atomic claim `thinking→planning`,
   `ReadActiveContext`, `BeginTx` on SQLite) fail on busy/lock timeouts; two consecutive
   failures trip the breaker and the harness parks the session
   (`internal/harness/planning.go` `handleLLMPlanningError` → `UPDATE sessions SET status =
   'paused'`; same breaker in `internal/harness/executor.go` `pollAndDispatch`). That is
   exactly the measured tier-1 signature *"session stuck in \"paused\" with 0 mocked LLM
   call(s)"* — zero calls because both failures landed before any mock request. This
   corroborates `docs/testing/scn-025-s2-flake.md`, which already flags that a `paused`
   status has two live causes (approval wall AND circuit breaker).

2. **The load amplifier — an infinite no-op planning churn in the mocked-LLM wiring
   (product × fixture interaction).** The old smoke fixture returned an all-empty
   `AgentOutput`. The planner classifies that as `no_op` every turn; after `MaxTurns=10`
   it logs "max turns reached with no productive work" and that path **rolls back the
   transaction** — discarding the turn-1 user-message consumption stamps
   (`markUserMessagesReadWithRetry` writes `display_modes` rows inside the planning tx).
   `requeueArrivedUserMessages` (DF-CONSENSUS-084, `internal/harness/executor.go`) then
   sees an "unconsumed" user message, flips idle→thinking and re-dispatches: the same 10
   no-op turns run again, forever. Live probe (17:34, healthy load): one smoke session
   re-planned ~20+ times → **250–440 mocked LLM calls per run** (tier-1-era evidence from
   2026-10-12 shows "after 1 mocked LLM call(s)" — the churn arrived with the DF-084
   requeue path). Every churn cycle hammers SQLite (staging-buffer reads, usage flushes,
   requeue queries), which is what pushes the pre-LLM dispatch steps into busy-timeouts
   under loadavg ≥ 20 and arms layer 1.

3. **The burn — the tests polled already-lost sessions for their full budgets.** A paused
   session never recovers by polling, but `TestSmokeKeyless` kept polling until its 45s
   budget expired (measured 47.26s in tier-1), and `TestDemo_FullAgentHarness`'s
   crash-recovery setup waited out four sequential 30s `waitForStatus` budgets (~121s
   measured) with a bare message that named neither the session nor the cause.

## Measured blocker: the mandated invocation cannot run the two tests

The acceptance criteria command is

    go test -short -count=1 ./cmd/consensus/ -run TestSmokeKeyless -run TestDemo_FullAgentHarness

Both tests live in the `./demo/` package (`demo/smoke_test.go`, `demo/demo_test.go`);
`./cmd/consensus/` contains no test with either name. Additionally Go's flag parsing is
last-wins for repeated `-run` flags, so the second `-run` deselects `TestSmokeKeyless`
even in the right package. Measured three times under load (clean env):

```
RUN mandated-1  start 2026-11-28T17:40:11-05:00  end 2026-11-28T17:40:14-05:00  loadavg 25.66 29.62 17.99  exit 0
ok  	github.com/wojons/consensus/cmd/consensus	0.010s [no tests to run]

RUN mandated-2  start 2026-11-28T17:40:14-05:00  end 2026-11-28T17:40:16-05:00  loadavg 26.49 29.73 18.08  exit 0
ok  	github.com/wojons/consensus/cmd/consensus	0.011s [no tests to run]

RUN mandated-3  start 2026-11-28T17:40:16-05:00  end 2026-11-28T17:40:17-05:00  loadavg 26.49 29.73 18.08  exit 0
ok  	github.com/wojons/consensus/cmd/consensus	0.013s [no tests to run]
```

Per the row's own REJECTS clause these are zero-test runs, so the exact AC command cannot
be satisfied as written; per the worker brief the blocker is documented here instead of
fabricating success. The AC's *intent* — "the two paused mock integration tests, three
consecutive times, load ≥ 20, pass or fail fast with attribution" — is measured below
with the corrected invocation
`go test -short -count=1 ./demo/ -run 'TestSmokeKeyless|TestDemo_FullAgentHarness'`.
A control run also demonstrates the double-flag deselect inside the correct package:
`go test -short -count=1 -v ./demo/ -run TestSmokeKeyless -run TestDemo_FullAgentHarness`
(17:40:18→17:40:22, loadavg 26.77, exit 0) runs **only** `TestDemo_FullAgentHarness`
(`--- SKIP: TestDemo_FullAgentHarness (0.00s)`; `TestSmokeKeyless` deselected), proving
the last-wins flag semantics independently of the package path.

## Measured runs: corrected invocation, hardened tree, load ≥ 20

Three consecutive clean-env runs of the corrected command on this host under the load rig:

```
RUN corrected-1  start 2026-11-28T17:40:22-05:00  end 2026-11-28T17:40:29-05:00  loadavg 27.35 29.80 18.23  exit 0
ok  	github.com/wojons/consensus/demo	4.541s

RUN corrected-2  start 2026-11-28T17:40:29-05:00  end 2026-11-28T17:40:38-05:00  loadavg 28.46 29.96 18.41  exit 0
ok  	github.com/wojons/consensus/demo	7.328s

RUN corrected-3  start 2026-11-28T17:40:38-05:00  end 2026-11-28T17:40:46-05:00  loadavg 33.06 30.90 18.84  exit 0
ok  	github.com/wojons/consensus/demo	6.468s
```

Each run executes exactly two tests: `TestSmokeKeyless` **PASS** (3.2–3.4s; wall time
includes the per-run server-binary build in `TestMain` under load) and
`TestDemo_FullAgentHarness` **SKIP** (0.00s, `DEEPSEEK_API_KEY not set` — provider
credential is deliberately absent from the clean environment; this is a provider-
availability skip, not a deselected/zero-test run). No run burned a lifecycle budget.
Focused whole-package suite under peak load (loadavg 37.09, 17:40:47→17:41:03, exit 0):
`ok github.com/wojons/consensus/demo 13.143s` — includes the four new regression tests.

## The hardening (this worktree)

Test-side only; no product behavior changed.

1. **Converged smoke fixture** (`demo/smoke_test.go`): the mocked `AgentOutput` now
   answers with `system_actions:["respond"]` + non-empty `message_to_user`. The respond
   path commits the planning transaction (`handleRespond`), so the turn-1 consumption
   stamps persist, `requeueArrivedUserMessages` finds nothing to requeue, and the loop
   converges on turn 1. Measured: 250–440 mocked calls pre-fix → **2 calls** post-fix
   (the second is the designed DF-CONSENSUS-084 follow-up turn: the smoke's wake message
   lands while the first dispatch is in flight and gets its own billed turn).
2. **Fail-fast paused verdict** (`pollSmokeOutcome`, `demo/smoke_test.go`): the smoke
   poll loop returns an attributed verdict the moment the session is observed `paused` —
   message names the paused session id, the mocked-call count, the breaker cause and the
   server-log tail — instead of polling a parked session for the remaining 45s budget.
   The timeout verdict keeps full attribution (session id, stuck status, call count,
   session JSON, log tail). Pass contract unchanged (`calls >= 1` and completed/idle).
3. **Churn regression guard**: after a smoke pass, more than `smokePassBudget` (6)
   mocked calls fails the test with a pointer to this report — the churn cannot silently
   return.
4. **`waitForStatus` fail-fast** (`demo/demo_test.go`): `paused` returns false
   immediately with an attributed log line, so the crash-recovery setup no longer waits
   out sequential 30s budgets on a parked session; its fatal now names the session and
   last observed status.
5. **Regression coverage** (`demo/pause_hardening_test.go`): unit tests pin the
   fail-fast paused verdict (<10s), the attributed timeout verdict, and the
   `waitForStatus` paused early-exit; `TestSmokePausedSessionFailsFastEndToEnd`
   reproduces the tier-1 stall shape against the real server binary (LLM endpoint
   refuses every request with HTTP 400 → non-retryable → breaker `max_consecutive_errors: 1`
   parks the session → smoke poll must return the fail-fast paused verdict naming the
   session). All four pass; the end-to-end reproduction ran 4.27s standalone and green
   inside the 13.1s focused suite at loadavg 37.09.

## Honest scope notes

- The exact "paused with 0 mocked LLM calls" stall is intermittent (the first INT-CI-016
  dispatch reproduced clean-env smoke *passes* under synthetic load); it was not
  reproduced live in this session. The mechanism is established from the code paths above,
  the deterministic end-to-end breaker-pause regression, the churn live-probe (the load
  amplifier), and the tier-1 stall strings quoted on the board row.
- In the clean environment `TestDemo_FullAgentHarness` cannot run by design (it needs a
  real `DEEPSEEK_API_KEY`); its 121s tier-1 burn is hardened by the `waitForStatus` +
  crash-fatal attribution changes, verified by the `waitForStatus` regression test.
- **Follow-up for the foreman (product-side, NOT fixed here to keep this change
  minimal):** the no-productive-work planning path rolls back the transaction that holds
  the user-message consumption stamps, so any no-op-terminated iteration re-triggers the
  DF-CONSENSUS-084 requeue and re-plans forever. The fixture fix removes the smoke's
  exposure, but a real model that returns an empty turn would churn the same way (10 LLM
  calls per cycle until the breaker or budget catches it). Suggested repair shape: persist
  the consumption stamps pool-level after the tx resolves (the DF-CONSENSUS-27 usage-flush
  pattern), or exclude messages whose stamps were written in the same rolled-back
  iteration from the requeue check.

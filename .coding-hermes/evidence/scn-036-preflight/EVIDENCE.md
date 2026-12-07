# SCN-CONSENSUS-036 evidence — provider-health preflight in harness-scenarios.sh

Date: 2026-12-07 (UTC-05)
Branch: wt/SCN-CONSENSUS-036
Baseline HEAD captured: `726987f6` (the pre-fix runner, fetched from
`git show HEAD:scripts/e2e/harness-scenarios.sh` before the fix was written).

## What was fixed

`scripts/e2e/harness-scenarios.sh` now performs a provider-health preflight
before it boots the throwaway server or starts any scenario. The probe is the
same OpenAI-compatible path the scenarios use
(`POST {HARNESS_PROVIDER_BASE_URL}/chat/completions`, bearer
`HARNESS_PROVIDER_KEY` or the `DEEPSEEK_API_KEY` fallback, model
`HARNESS_MODEL` → `CONSENSUS_MODEL` → the shipped `deepseek-v4-flash`,
`max_tokens=1`, `stream=false`).

- Non-2xx (401/402/429/5xx) or network failure: one
  `PROVIDER-HEALTH: FAIL status=... body=... base_url=... model=...` line and
  the runner exits **3** (a new, distinct exit code documented in the header
  and `--help`). No scenario starts.
- 2xx: one `PROVIDER-HEALTH: OK status=...` line and the normal run proceeds.
- `HARNESS_PROVIDER_HEALTH_TIMEOUT` (default 45) bounds the probe; a
  non-integer value is itself a provider-health FAIL with `status=ignored`.
- ATTACH mode prints `PROVIDER-HEALTH: SKIP`: the provider belongs to the
  caller-owned server and is not visible to the runner process.
- Scenario failure semantics, ordering and the breaker logic are unchanged:
  when the preflight passes, scenarios run exactly as before.

Regression script: `scripts/e2e/test-provider-preflight.sh`, using
`scripts/e2e/provider_health_stub.py` (`ok`, `fail402`, `fail401`, `fail429`,
`fail500`; Authorization is logged redacted only).

## Proof A — dead provider fails fast, BEFORE any scenario

The pre-fix baseline uses a 402 stub, the exact live defect shape from
`docs/evidence/scn-hardening-2026-12-07-provider-402.md`:

- `pre-fix-runner-output.log` — command
  `HARNESS_PROVIDER_BASE_URL=http://127.0.0.1:45659/v1 bash <HEAD copy of harness-scenarios.sh> --scenarios s1`.
  Result: scenario s1 ran, failed through the consecutive-error circuit
  breaker, and recorded **“no error text recorded (no audit_logs.error_message,
  no is_error=1 tool_results)”; baseline_exit_code=1.**
- `pre-fix-stub.log` — the stub saw the provider request that caused it.

The fixed runner reproduces the same dead endpoint and fails at the preflight:

- `proof-a-fixed-exit3-stub.log`
- `proof-a-fixed-exit3-runner-output.log` — command
  `HARNESS_PROVIDER_KEY=stub-key-not-real HARNESS_PROVIDER_BASE_URL=http://127.0.0.1:40115/v1 HARNESS_MODEL=stub-model bash scripts/e2e/harness-scenarios.sh --scenarios s1`
  (port varies per run; the log names it). Result:

```
PROVIDER-HEALTH: FAIL status=402 body="{\"error\": {\"message\": \"Insufficient Balance (request_id: scn-036-proof-stub)\", \"type\": \"insufficient_balance_error\", \"param\": null, \"code\": \"insufficient_balance_error\"}}" base_url=http://127.0.0.1:40115/v1 model=stub-model
runner_exit_code=3
```

No `--- s1_write_file` line and no emitted scenario JSON exist in that log:
the preflight refused the run before any scenario started, well inside the
probe timeout.

## Proof B — healthy provider path is unchanged

- `proof-b-healthy-s1-runner-output.log` — command
  `HARNESS_PROVIDER_KEY=stub-key-not-real HARNESS_PROVIDER_BASE_URL=http://127.0.0.1:46771/v1 HARNESS_MODEL=stub-model bash scripts/e2e/harness-scenarios.sh --scenarios s1 --auto-approve`
  against a local `ok` stub (a real, valid HTTP 200 chat-completion shape), and
  the stub also serves the scenario’s planning turns so the run can complete
  end to end.  Result:
  1. `PROVIDER-HEALTH: OK status=200 ... model=stub-model` is printed BEFORE
     `--- s1_write_file`;
  2. scenario s1 starts and passes
     (`wrote .../scn1.txt`);
  3. `runner_exit_code=0`.
- `proof-b-healthy-s1-stub.log` is the stub-side log for that run.

Disclosure: **Proof B was run against the local healthy stub, not a funded
provider.** As of the background evidence the harness DeepSeek key was still
402-billed (owner action), so no funded-provider run exists here; the healthy
arm proves the preflight does not change the normal boot/run path and does not
introduce a non-zero exit where there used to be none. The full 11-scenario
real-provider run remains outside this row by scope.

## Other gates run from this worktree

`gates.txt` records the full output of:

- `bash -n scripts/e2e/harness-scenarios.sh` → rc 0
- `bash -n scripts/e2e/test-provider-preflight.sh` → rc 0
- `python3 -m py_compile scripts/e2e/provider_health_stub.py` → rc 0
- `bash scripts/battery/scenario_selector_selfproof.sh` → 17 passed, 0 failed
- `bash scripts/e2e/test-s9.sh` → rc 0
- `bash scripts/e2e/test-s15.sh` → rc 0
- `bash scripts/e2e/test-provider-preflight.sh` → 5 passed, 0 failed
- `go build ./... && go vet ./...` → rc 0
- `go test ./... -count=1 -short -parallel 4` → recorded at the bottom of
  `gates.txt`.

## Files

- `scripts/e2e/harness-scenarios.sh` — the additive preflight, `--help`, exit 3.
- `scripts/e2e/provider_health_stub.py` — local provider stub used by the tests.
- `scripts/e2e/test-provider-preflight.sh` — Proof A/B regression.
- This directory — baseline + fixed runner outputs, stub logs, gate output.

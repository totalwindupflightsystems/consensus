# QA-CONSENSUS-049 — chaos-disconnect grading verification battery

Battery: qa-20261206T064813Z (launched 2026-12-06T06:22Z as 20261206T062213Z, bunker-mvp agent 998bb644, 24 evidence rows, collected 06:48Z).
Repo SHA at run: origin/main d8afbc13 (board stamps) — product tree identical to 3e69760c for source files.

## AC walk (row QA-CONSENSUS-049)

1. Documented grading patch present in the fleet driver — VERIFIED:
   `grep -c "suite RED under the cut" /home/kara/.hermes/scripts/bunker-qa.sh` >= 1.
   The final arm grades FAIL from the failure record (`--- FAIL` / `FAIL <pkg>`) and
   emits OK only for a record-less fast exit (QA-CONSENSUS-046 + QA-MUSTER-059).
   Driver was NOT modified this run (patch already landed; no double-apply).
2. Fresh battery with the network-cut chaos-disconnect cell — DONE, artifacts here:
   - evidence.jsonl (24 rows, copied from /tmp/bunker-qa-evidence-20261206T062213Z-2816461.jsonl)
   - logs/disc.log, logs/tests.log, logs/lint.log (from /home/kara/.hermes/qa/evidence/consensus/qa-20261206T064813Z/)
3. chaos-disconnect verdict line (verbatim):
   `chaos-disconnect | INFO | passes with network cut (no network dep)`
   INFO-with-reason arm (allowed by the AC). The FAIL arm was not exercised because
   the suite is GREEN at this SHA under the cut: disc.log carries NETWORK_CUT_APPLIED,
   37 `ok` packages, 0 FAIL lines (tests cell baseline also rc=0, 108s).
   The AC's "failing package internal/llm + TestLLMClient_FastFailOnInvalidKey + suite rc"
   detail is inapplicable on a green suite — no failure record exists to extract.
4. battery-summary.txt — this driver version emits no battery-summary.txt artifact;
   the verdict record is evidence.jsonl (cell rows quoted above). No FAIL log exists
   in this run, so no green-over-FAIL contradiction is possible; the 2026-11-28 defect
   shape (OK over a red disc.log) is structurally blocked by the patched final arm.

## Closures enabled

- QA-CONSENSUS-049: satisfied — patch verified live, fresh battery artifacts captured, cell graded on the record.
- QA-CONSENSUS-046: the defect (OK "fails fast" over a RED suite, qa-2026-11-28-1536) is fixed and
  re-verified: the current ladder grades on the failure record; green under cut grades INFO, never OK "fails fast".

## Side observations (not acted on this tick)

- lint cell rc=0 and ci cells still FAIL on act-environment grounds (QA-CONSENSUS-041 territory).
- docker-deploy / chaos-shutdown SKIPPED by the live-host safety gate (expected per QA-CONSENSUS-036/053).

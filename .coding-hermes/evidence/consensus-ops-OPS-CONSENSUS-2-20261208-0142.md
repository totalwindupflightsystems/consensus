# Consensus ops evidence — OPS-CONSENSUS-2 — tick consensus-ops-2026-12-08-01-37-10

- Measured: 2026-12-08T01:38–01:41Z
- measured_head: aa5a303eab9986be5142fee44aa3232f1c93d585 (consensus origin/main; HEAD == origin/main, worktree clean, fetch rc=0 immediately before probes)
- Row: OPS-CONSENSUS-2 (pending, defer_review_by 2026-12-21) — verification fire per the frozen-row next-fire contract; annotation unlocked by ONE new material fact (see §3).

## 1. Deployed-artifact gate (row acceptance arm 2)

Command: `bash scripts/check-deployed-artifact.sh` in /home/kara/totalwindupflightsystems/consensus

```
=== dexdat-consensus deployed-artifact check (DEPLOY-CONSENSUS-1) ===
repo                  : /home/kara/totalwindupflightsystems/consensus
container             : dexdat-core-consensus-1 (state: exited)
image                 : sha256:457d36f5d0bb0296885101eefdb2603a9773c84622d51b0586facaa11aaa7bc7 (created 2026-11-17T13:20:45.664049152-05:00)
deployed stamp        : bcf2338a07a25c8af1332d45d964689123da1833  [source: image-label:org.opencontainers.image.revision]
recorded deployment   : bcf2338a07a25c8af1332d45d964689123da1833  (deploy/deployed-artifact.json)
master                : aa5a303eab9986be5142fee44aa3232f1c93d585  (policy: equal, ref: @{upstream})
commits behind master : 541
drift repair in image : present
verdict               : RED
reason                : drift: deployed bcf2338... is 541 commits behind master aa5a303e... (policy=equal)
GATE_RC=1
```

Drift series (commits behind origin/main): 194 -> 224 -> 237 -> 251 -> 286 -> 326 -> 328 -> 417 (PM 12-02) -> 473 (ops 12-06) -> **541 (this fire)**.

## 2. Container family state (contract probe: restart/rebuild signature)

Command: `docker ps -a --filter name=consensus ...` and `docker inspect <c> --format '{{.State.FinishedAt}} {{.RestartCount}}'`

```
dexdat-core-consensus-1   Exited (1) 2 weeks ago   FinishedAt 2026-11-23T13:37:53.229230787Z  RestartCount 38
df1120-consensus-1        Exited (1) 2 weeks ago   FinishedAt 2026-11-23T13:37:54.105341816Z  RestartCount 38
dexdat-core-postgres-1    Exited (137) 2 weeks ago FinishedAt 2026-11-23T13:35:26.081230466Z  RestartCount 44
df1120-postgres-1         Exited (137) 2 weeks ago FinishedAt 2026-11-23T13:35:21.51945698Z   RestartCount 38
```

All four FinishedAt values are byte-identical to the published 11-29 event reading -> NO restart, NO recreate, NO new image since 11-23. No listener on :8380 or :18380 (`ss -ltn | grep -E ':(8380|18380)'` -> none). Host `/home/kara/dexdat/dexdat-core/.env` mtime still 2026-11-22 08:59:11 -0500 (stat). Deliberate-stop finding unchanged.

## 3. NEW MATERIAL FACT — 12-02 PM credential claim independently confirmed (hash-only probes)

The 12-06 ops tick carried forward: "Prior PM cleared claimed credential blocker; not independently reverified." Resolved this fire without reading, displaying, or copying any key material:

- Container env line identity: `docker inspect dexdat-core-consensus-1 --format '{{range .Config.Env}}...' | grep '^DEEPSEEK_API_KEY=' | sha256sum` = `7e1c56f0d8e99fc1d65344d9972824624a096dbec31e44f23e016f19dbcca86b`; the same line-hash over `/home/kara/.hermes/.env`'s `DEEPSEEK_API_KEY=` line = `7e1c56f0...` — IDENTICAL. The container is configured with exactly the key that lives in the Hermes env.
- Value digest match with the PM's published figure: `... | sed 's/^DEEPSEEK_API_KEY=//' | sha256sum` (value WITH trailing newline) = `1ae16ca930ff7ae22e125844a9e3d8111b9a5b620ecd5c8a2fb33bbb697c7fa1` — equals the 12-02 PM tick's published sha256 exactly. (Value WITHOUT trailing newline hashes `7c529e19...`; the three differing digests across notes are prefix/newline methodology, not different keys.)

Verdict: the "dead 401 key" premise is gone — the container env carries the working key (independently confirmed by the PM tick's live demo billing run, revalidated here by identity only). Remaining blockers for the row are unchanged and purely deploy engineering: restore the compose-project Postgres first (both Exited(137) since 11-23), rebuild at current main for BOTH compose projects (dexdat-core :8380, df1120 :18380), record, gate, then the arm-5 succeeding-planning-burst window.

## 4. Contract compliance

- Selfproof NOT re-run: `git diff --stat 3f0ddf27..HEAD -- scripts/check-deployed-artifact.sh scripts/battery/deploy_artifact_check_selfproof.sh deploy/deployed-artifact.json` is empty (scripts unchanged since the 12-06 measured tip).
- No restart/redeploy performed: production compose surface, owner-gated boundary and defer_review_by 2026-12-21 stand; a restart is not a probe.
- Status NOT changed; acceptance criteria untouched; note appended only.

## 5. Sanitization

No key material, env values, or unhashed credentials appear in this artifact — only SHA256 digests of hashed comparisons. Commands embed no secrets (inspect/grep piped straight to sha256sum).

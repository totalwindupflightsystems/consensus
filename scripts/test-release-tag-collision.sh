#!/usr/bin/env bash
#
# scripts/test-release-tag-collision.sh — automated pin for the release.sh
# preflight [6/6] tag-collision gate (board row CHORE-RELEASE-011-TEST).
#
# Why: Release.sh check [6/6] validates that the cut tag exists on NEITHER
# the local refs NOR origin before any release (judge run 1fc36f5b for
# RELEASE-CONSENSUS-011 named this as its one uncovered failure path — no
# test exercised scripts/release.sh, so a refactor could silently drop the
# check and reintroduce the false green that certified re-cutting an
# already-shipped tag).
#
# The full release.sh preflight requires network state (a green CI run on
# HEAD, real origin tags), so the harness runs release.sh in a throwaway
# git repository with stubbed `git`/`gh` on PATH that control the two
# tag-collision surfaces per scenario:
#
#   1. local-collision   — refs/tags/v0.1.0 exists locally  → REFUSED, rc != 0
#   2. origin-collision  — tag exists on origin             → REFUSED, rc != 0
#   3. free              — tag absent on both surfaces      → rc 0, OK [6/6],
#                           dry-run creates no tag (no false refusal)
#   4. network-fail      — ls-remote errors (rc 128)        → fail closed rc != 0
#
# Checked invariants on every scenario: refusals never reach the result
# banner, the tag stub refuses any `git tag -a` attempt (dry-run must never
# cut), and the harness itself exits 0 only when every scenario passed.
#
# Usage: bash scripts/test-release-tag-collision.sh   (exit 0 = pass)

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RELEASE_SH="${SCRIPT_DIR}/release.sh"
if [ ! -f "$RELEASE_SH" ]; then
  echo "FATAL: scripts/release.sh not found next to this test at ${RELEASE_SH}" >&2
  exit 1
fi

REAL_GIT="$(command -v git)"
VERSION_UNDER_TEST="0.1.0"
FAILURES=0
PASS_LINES=0

cleanup() { [ -n "${TMPROOT:-}" ] && rm -rf "$TMPROOT"; }
trap cleanup EXIT
TMPROOT="$(mktemp -d "${TMPDIR:-/tmp}/release-tag-collision-test.XXXXXX")"

record() { # record <pass|fail> <scenario> <detail>
  local verdict="$1" scenario="$2" detail="$3"
  if [ "$verdict" = "pass" ]; then
    echo "PASS $scenario: $detail"; PASS_LINES=$((PASS_LINES + 1))
  else
    echo "FAIL $scenario: $detail"; FAILURES=$((FAILURES + 1))
  fi
}

# Stubbed binaries live in their own PATH-first dir per scenario.
STUBBIN="${TMPROOT}/stubbin"
mkdir -p "$STUBBIN"

cat > "${STUBBIN}/git" <<'STUB'
#!/usr/bin/env bash
# Controlled git stub. Scenario knobs (exported by the harness):
#   STUB_LOCAL_TAG_RC   rc of `show-ref --verify refs/tags/<tag>` (0 = local tag exists)
#   STUB_ORIGIN_TAG_RC  rc of `ls-remote --tags --exit-code origin <tag>` (0 = on origin,
#                       2 = absent, other = network failure)
# Everything else is delegated to the real git.
REAL_GIT="${STUB_REAL_GIT:?}"
case "$1" in
  remote)
    if [ "$2" = "get-url" ] && [ "$3" = "origin" ]; then
      printf 'https://github.com/totalwindupflightsystems/consensus-fixture.git\n'
      exit 0
    fi
    exec "$REAL_GIT" "$@" ;;
  show-ref)
    if [ "$2" = "--verify" ] && [ "$3" = "--quiet" ] && [ "$4" != "" ] ; then
      # $4 carries refs/tags/<TAG>: local existence is scenario-controlled.
      if [ "${STUB_LOCAL_TAG_RC:-1}" -eq 0 ]; then
        printf 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa refs/tags/collision\n'
        exit 0
      fi
      exit 1
    fi
    exec "$REAL_GIT" "$@" ;;
  ls-remote)
    case "${STUB_ORIGIN_TAG_RC:-2}" in
      0) printf 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\trefs/tags/collision\n'; exit 0 ;;
      2) exit 2 ;;
      *) echo "stub: simulated ls-remote failure" >&2; exit 128 ;;
    esac ;;
  rev-parse)
    if [ "$2" = "HEAD" ] || [ "$2" = "origin/main" ]; then
      printf '%s' "${STUB_HEAD_SHA:?}"
      exit 0
    fi
    exec "$REAL_GIT" "$@" ;;
  fetch) # `git fetch origin main` — parity stub, always succeeds
    exit 0 ;;
  tag)
    if [ "$1" = "tag" ] && [ "$2" = "-a" ]; then
      echo "TEST STUB: tag creation attempted (release.sh must never cut while stubbing)" >&2
      exit 99
    fi
    exec "$REAL_GIT" "$@" ;;
  *) exec "$REAL_GIT" "$@" ;;
esac
STUB
chmod +x "${STUBBIN}/git"

cat > "${STUBBIN}/gh" <<'STUB'
#!/usr/bin/env bash
# gh stub: only release.sh's `run list` query is needed; always answer with a
# successful run id so the harness isolates the [6/6] gate.
if [ "$1" = "run" ] && [ "$2" = "list" ]; then
  if [ "${STUB_GH_RC:-0}" -ne 0 ]; then exit "${STUB_GH_RC}"; fi
  printf '9999999999\n'
  exit 0
fi
echo "TEST STUB gh: unexpected invocation: $*" >&2
exit 97
STUB
chmod +x "${STUBBIN}/gh"

setup_repo() { # setup_repo <dir> — throwaway repo with a promotable VERSION
  local dir="$1"
  mkdir -p "$dir"
  git -C "$dir" init -q
  git -C "$dir" config user.email test@example.invalid
  git -C "$dir" config user.name "tag-collision-test"
  printf '%s\n' "$VERSION_UNDER_TEST" > "$dir/VERSION"
  printf '%s\n\n%s\n' \
    '## [Unreleased]' \
    '## [0.1.0] — 2026-01-01' > "$dir/CHANGELOG.md"
  mkdir -p "$dir/docs/release"
  printf '# consensus v%s\n' "$VERSION_UNDER_TEST" > "$dir/docs/release/v${VERSION_UNDER_TEST}-notes.md"
  printf '# throwaway repo\n' > "$dir/README.md"
  git -C "$dir" add VERSION CHANGELOG.md README.md docs/release
  git -C "$dir" commit -q -m "test: seed release preflight fixture"
}

run_scenario() { # run_scenario <label> <local_tag_rc> <origin_tag_rc> <assert_fn>
  local label="$1" local_rc="$2" origin_rc="$3" assert_fn="$4"
  local repo="${TMPROOT}/repo-${label}"
  setup_repo "$repo"
  STUB_HEAD_SHA="$("$REAL_GIT" -C "$repo" rev-parse HEAD)"
  export STUB_HEAD_SHA
  cd "$repo"
  PATH="${STUBBIN}:${PATH}" STUB_LOCAL_TAG_RC="$local_rc" STUB_ORIGIN_TAG_RC="$origin_rc" \
  STUB_REAL_GIT="$REAL_GIT" \
  bash "$RELEASE_SH" --dry-run > "${TMPROOT}/out-${label}.txt" 2> "${TMPROOT}/err-${label}.txt"
  local rc=$?
  "$assert_fn" "$label" "$rc" "${repo}"
}

# --- Scenario 1: local tag collision -----------------------------------------
assert_local_collision() {
  local label="$1" rc="$2" repo="$3"
  local err; err="$(cat "${TMPROOT}/err-${label}.txt")"
  if [ "$rc" -eq 0 ]; then
    record fail "$label" "dry-run exited 0 while a local tag exists (false green)"
    return
  fi
  local ok=1
  grep -q 'REFUSED' "${TMPROOT}/err-${label}.txt" || ok=0
  grep -q 'already exists locally' "${TMPROOT}/err-${label}.txt" || ok=0
  grep -q "${TAG_NAME:-v0.1.0}" "${TMPROOT}/err-${label}.txt" || ok=0
  grep -q 'Preflight passed' "${TMPROOT}/out-${label}.txt" && ok=0
  if [ "$ok" -eq 1 ]; then
    record pass "$label" "exit $rc; REFUSED names the colliding tag; no result banner"
  else
    record fail "$label" "expected REFUSED naming tag, got rc=$rc err=[${err:0:200}]"
  fi
}

# --- Scenario 2: origin tag collision ----------------------------------------
assert_origin_collision() {
  local label="$1" rc="$2" repo="$3"
  local err; err="$(cat "${TMPROOT}/err-${label}.txt")"
  if [ "$rc" -eq 0 ]; then
    record fail "$label" "dry-run exited 0 while origin holds the tag (false green)"
    return
  fi
  local ok=1
  grep -q 'REFUSED' "${TMPROOT}/err-${label}.txt" || ok=0
  grep -q 'already exists on origin' "${TMPROOT}/err-${label}.txt" || ok=0
  grep -q 'Preflight passed' "${TMPROOT}/out-${label}.txt" && ok=0
  if [ "$ok" -eq 1 ]; then
    record pass "$label" "exit $rc; REFUSED names the origin collision; no result banner"
  else
    record fail "$label" "expected origin-collision REFUSED, got rc=$rc err=[${err:0:200}]"
  fi
}

# --- Scenario 3: tag free on both surfaces — must NOT false-refuse -----------
assert_free() {
  local label="$1" rc="$2" repo="$3"
  local out; out="$(cat "${TMPROOT}/out-${label}.txt")"
  if [ "$rc" -ne 0 ]; then
    local err; err="$(cat "${TMPROOT}/err-${label}.txt")"
    record fail "$label" "absent-surface tag false-refused (exit $rc): err=[${err:0:200}]"
    return
  fi
  local ok=1
  grep -q 'OK  \[6/6\]' "${TMPROOT}/out-${label}.txt" || ok=0
  grep -q 'Preflight passed' "${TMPROOT}/out-${label}.txt" || ok=0
  grep -q 'Dry run: no tag was created' "${TMPROOT}/out-${label}.txt" || ok=0
  if [ "$ok" -eq 1 ] \
     && ! $REAL_GIT -C "$repo" show-ref --verify --quiet "refs/tags/v${VERSION_UNDER_TEST}"; then
    record pass "$label" "exit 0; OK [6/6]; dry-run created no tag"
  else
    record fail "$label" "expected dry-run pass with no tag: out=[${out:0:200}]"
  fi
}

# --- Scenario 4: ls-remote failure — fail closed -----------------------------
assert_network_fail() {
  local label="$1" rc="$2" repo="$3"
  local err; err="$(cat "${TMPROOT}/err-${label}.txt")"
  if [ "$rc" -ne 0 ] && grep -q 'REFUSED' "${TMPROOT}/err-${label}.txt" \
     && grep -q 'network or auth error' "${TMPROOT}/err-${label}.txt" \
     && ! grep -q 'Preflight passed' "${TMPROOT}/out-${label}.txt"; then
    record pass "$label" "exit $rc; fails closed naming the ls-remote failure"
  else
    record fail "$label" "expected fail-closed REFUSED, got rc=$rc err=[${err:0:200}]"
  fi
}

if ! bash -n "$RELEASE_SH"; then
  echo "FATAL: scripts/release.sh has a bash syntax error" >&2
  exit 1
fi

run_scenario local-collision 0 2  assert_local_collision
run_scenario origin-collision 1 0  assert_origin_collision
run_scenario free-tag-free    1 2  assert_free
run_scenario lsremote-error   1 128 assert_network_fail

echo "---"
echo "scenarios passed: ${PASS_LINES}/4"
if [ "$FAILURES" -gt 0 ]; then
  echo "tag-collision gate pin FAILED ($FAILURES failure(s))" >&2
  exit 1
fi
echo "tag-collision gate [6/6] pinned: refusals and no-false-refuse verified"
exit 0

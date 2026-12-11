#!/usr/bin/env bash
# Exercise release.sh's release-notes preflight in disposable repositories.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RELEASE_SH="${SCRIPT_DIR}/release.sh"
REAL_GIT="$(command -v git)"
TMPROOT="$(mktemp -d "${TMPDIR:-/tmp}/release-notes-test.XXXXXX")"
trap 'rm -rf "$TMPROOT"' EXIT
STUBBIN="$TMPROOT/stubbin"
mkdir -p "$STUBBIN"

cat > "$STUBBIN/git" <<'STUB'
#!/usr/bin/env bash
case "$1" in
  remote) printf 'https://github.com/example/fixture.git\n';;
  fetch) exit 0;;
  rev-parse)
    if [ "$2" = HEAD ] || [ "$2" = origin/main ]; then
      printf '%s\n' "$STUB_HEAD_SHA"
    else
      exec "$STUB_REAL_GIT" "$@"
    fi;;
  show-ref) exit 1;;
  ls-remote) exit 2;;
  tag) echo 'TEST STUB: unexpected tag creation' >&2; exit 99;;
  *) exec "$STUB_REAL_GIT" "$@";;
esac
STUB
cat > "$STUBBIN/gh" <<'STUB'
#!/usr/bin/env bash
if [ "$1" = run ] && [ "$2" = list ]; then
  printf '9999999999\n'
else
  echo "TEST STUB: unexpected gh invocation: $*" >&2
  exit 97
fi
STUB
chmod +x "$STUBBIN/git" "$STUBBIN/gh"

FAILURES=0
PASS_LINES=0
run_scenario() {
  local label="$1" content="$2" expected="$3" repo="$TMPROOT/repo-$1" rc=0
  mkdir -p "$repo/docs/release"
  "$REAL_GIT" -C "$repo" init -q
  "$REAL_GIT" -C "$repo" config user.email test@example.invalid
  "$REAL_GIT" -C "$repo" config user.name release-notes-test
  printf '0.2.0\n' > "$repo/VERSION"
  printf '## [Unreleased]\n\n## [0.2.0] — 2026-01-01\n' > "$repo/CHANGELOG.md"
  if [ "$content" != missing ]; then
    printf '%s\n' "$content" > "$repo/docs/release/v0.2.0-notes.md"
  fi
  "$REAL_GIT" -C "$repo" add VERSION CHANGELOG.md docs/release
  "$REAL_GIT" -C "$repo" -c core.hooksPath=/dev/null commit -q -m 'test: seed fixture'
  local sha
  sha="$("$REAL_GIT" -C "$repo" rev-parse HEAD)"
  (cd "$repo" && PATH="$STUBBIN:$PATH" STUB_REAL_GIT="$REAL_GIT" STUB_HEAD_SHA="$sha" \
    bash "$RELEASE_SH" --dry-run) > "$TMPROOT/$label.out" 2>&1 || rc=$?
  if [ "$expected" = refusal ]; then
    if [ "$rc" -ne 0 ] && grep -Fq "REFUSED: check 'release notes' failed" "$TMPROOT/$label.out" \
       && ! grep -Fq 'Preflight passed' "$TMPROOT/$label.out"; then
      echo "PASS $label: exit $rc; release notes refused; no result banner"
      PASS_LINES=$((PASS_LINES + 1)); return
    fi
  elif [ "$rc" -eq 0 ] && grep -Fq 'OK  [4/6] release notes docs/release/v0.2.0-notes.md match v0.2.0' "$TMPROOT/$label.out" \
       && ! grep -Fq 'REFUSED:' "$TMPROOT/$label.out" \
       && ! "$REAL_GIT" -C "$repo" show-ref --verify --quiet refs/tags/v0.2.0; then
    echo "PASS $label: exit 0; OK [4/6]; dry-run created no tag"
    PASS_LINES=$((PASS_LINES + 1)); return
  fi
  echo "FAIL $label: unexpected exit $rc or output" >&2
  cat "$TMPROOT/$label.out" >&2
  FAILURES=$((FAILURES + 1))
}

run_scenario notes-missing missing refusal
run_scenario notes-stale '# consensus v0.1.0' refusal
run_scenario notes-present-and-matching $'# consensus v0.2.0\nPreviously v0.1.0' success
run_scenario notes-newer $'# consensus v0.2.0\nFuture v0.10.0' refusal
run_scenario notes-no-version '# consensus release' refusal
echo '---'
echo "scenarios passed: ${PASS_LINES}/5"
if [ "$FAILURES" -ne 0 ]; then
  echo "release notes gate FAILED ($FAILURES failure(s))" >&2
  exit 1
fi
echo 'release notes gate [4/6] pinned: refusals and matching draft verified'

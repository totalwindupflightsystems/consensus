#!/usr/bin/env python3
"""Unit tests for scripts/audit/wirecheck.py (WIRE-CONSENSUS-3).

Run: python3 scripts/audit/test_wirecheck.py

Stdlib only (the repository carries no pytest suite). Every case builds a
throwaway repository tree and drives the REAL command line, so the thing under
test is the exit code CI gates on — not a helper re-implementation of it.

Coverage:
  * an orphan read (a table some production file reads, nobody writes) fails
    the run and names both the table and its reader;
  * giving that same table a production writer turns the run green (the check
    measures pairing, not the existence of a read);
  * --only=table-pair makes the exit code depend on the table-pair section
    alone, so the pre-existing STUB debt cannot mask a regression either way;
  * an unknown section name is a usage error (rc 2), never a silent pass;
  * on THIS tree, memory_pages / projects / routing_rules are not reported as
    orphan reads — the regression guard for the DF-CONSENSUS-67 writers.
    Deleting a writer (e.g. internal/api/registries.go) without replacing it
    puts the table back in this test's failure message;
  * WIRE-CONSENSUS-6: ratchet stub keys are a STABLE identity (file,
    containing function, occurrence index, normalized marker) — proven in
    both directions against the real gate: inserting blank lines above an
    accepted stub is a no-op, while a genuine move (new containing function
    at the same line, or a second identical marker) still fails.
"""
import os
import subprocess
import sys
import tempfile
import textwrap
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "wirecheck.py")
REPO_ROOT = os.path.dirname(os.path.dirname(HERE))

# The three tables WIRE-CONSENSUS-3 closed. Each one must keep a production
# writer; the row is only satisfied while none of them is an orphan read.
RESOLVED_TABLES = ("memory_pages", "projects", "routing_rules")


def run_wirecheck(root, *extra):
    """Run the real script and return (exit_code, combined_output)."""
    proc = subprocess.run(
        [sys.executable, SCRIPT, root] + list(extra),
        capture_output=True,
        text=True,
    )
    return proc.returncode, proc.stdout + proc.stderr


def write(path, content):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(textwrap.dedent(content).lstrip("\n"))


def build_fixture_repo(root, with_writer):
    """A minimal repo whose only table is read by production code."""
    write(
        os.path.join(root, "internal", "migrate", "migrations", "001_widgets.sql"),
        """
        CREATE TABLE widgets (
            id INTEGER PRIMARY KEY,
            name TEXT NOT NULL
        );
        """,
    )
    write(
        os.path.join(root, "internal", "store", "read.go"),
        """
        package store

        func widgetNames() string {
        \treturn `SELECT name FROM widgets ORDER BY name`
        }
        """,
    )
    if with_writer:
        write(
            os.path.join(root, "internal", "store", "write.go"),
            """
            package store

            func insertWidget(name string) string {
            \treturn `INSERT INTO widgets (name) VALUES ('` + name + `')`
            }
            """,
        )


def build_refusal_fixture_repo(root):
    """The two shapes WIRE-CONSENSUS-2 established as legal, and nothing else.

    (1) a marker handed to an explicit failure writer — the caller receives 501;
    (2) a marker that is provably not a dispatch return — the served UI's HTML
        placeholder attribute, allowlisted by exact file + exact string.
    """
    build_fixture_repo(root, with_writer=True)
    write(
        os.path.join(root, "internal", "shim", "opencode", "server.go"),
        """
        package opencode

        import (
        \t"encoding/json"
        \t"net/http"
        )

        func writeNotImplemented(w http.ResponseWriter, operation string) {
        \tw.WriteHeader(http.StatusNotImplemented)
        \tdata, _ := json.Marshal(map[string]string{"error": "not_implemented", "operation": operation})
        \t_, _ = w.Write(data)
        }

        func handlePty(w http.ResponseWriter, r *http.Request) {
        \twriteNotImplemented(w, "pty.create is not implemented")
        \t_, _ = w, r
        }
        """,
    )
    write(
        os.path.join(root, "internal", "web", "server.go"),
        """
        package web

        const sessionsPage = `<input id="ca" placeholder="researcher"/>`
        """,
    )


def build_allowlist_scope_fixture_repo(root):
    """The allowlisted STRING in a file the allowlist does not name.

    Proves the exemption is scoped to (file, string): moving the same HTML
    attribute into a sibling file must fail the run, otherwise the allowlist
    would be a blanket word-ban rather than a narrow, auditable exemption.
    """
    build_fixture_repo(root, with_writer=True)
    write(
        os.path.join(root, "internal", "web", "other.go"),
        """
        package web

        const memoryPage = `<input id="m" placeholder="search memory"/>`
        """,
    )


def build_unclassified_text_fixture_repo(root):
    """A marker in plain text nobody classifies — neither refusal nor return.

    The section must not pass it: an unclassifiable marker is a finding until a
    human proves what it is (refusal) or allowlists it with a reason.
    """
    build_fixture_repo(root, with_writer=True)
    write(
        os.path.join(root, "internal", "store", "codes.go"),
        """
        package store

        const envelopeCode = "not_implemented"
        """,
    )


def build_stub_fixture_repo(root):
    """A healthy table pair plus an unrelated dispatch-path STUB finding."""
    build_fixture_repo(root, with_writer=True)
    write(
        os.path.join(root, "internal", "store", "stub.go"),
        """
        package store

        func placeholderDispatch() string {
        \treturn "not implemented"
        }
        """,
    )


class WirecheckStubSectionTest(unittest.TestCase):
    """WIRE-CONSENSUS-2: the law is 'never a success for work not done'.

    The STUB section must pass a marker that hands the caller an error status
    (a refusal) and fail one that can reach a caller as a return, while the
    allowlist stays narrow enough that the same string in another file still
    fails.
    """

    def test_refusal_and_allowlisted_marker_pass(self):
        with tempfile.TemporaryDirectory() as root:
            build_refusal_fixture_repo(root)
            code, out = run_wirecheck(root, "--only=stub")
            self.assertEqual(code, 0, out)
            self.assertIn("refusals: 2", out)
            self.assertIn("allowlisted: 1", out)
            self.assertIn(os.path.join("internal", "web", "server.go"), out)
            self.assertIn("RESULT: PASS", out)

    def test_returned_marker_fails(self):
        with tempfile.TemporaryDirectory() as root:
            build_stub_fixture_repo(root)
            code, out = run_wirecheck(root, "--only=stub")
            self.assertEqual(code, 1, out)
            self.assertIn("!! placeholderDispatch", out)
            self.assertIn("RESULT: FAIL", out)

    def test_unclassified_marker_text_fails(self):
        with tempfile.TemporaryDirectory() as root:
            build_unclassified_text_fixture_repo(root)
            code, out = run_wirecheck(root, "--only=stub")
            self.assertEqual(code, 1, out)
            self.assertIn('"not_implemented"', out)
            self.assertIn("RESULT: FAIL", out)

    def test_allowlist_is_scoped_to_the_named_file(self):
        # The exact allowlisted string, one file over: still a finding. This is
        # what stops the allowlist from decaying into a blanket word-ban.
        with tempfile.TemporaryDirectory() as root:
            build_allowlist_scope_fixture_repo(root)
            code, out = run_wirecheck(root, "--only=stub")
            self.assertEqual(code, 1, out)
            self.assertIn(os.path.join("internal", "web", "other.go"), out)
            self.assertIn("RESULT: FAIL", out)

    def test_this_tree_has_no_returned_stub_marker(self):
        # Regression guard on the real repository: every surviving marker is a
        # refusal or a justified allowlist entry. A new handler that returns a
        # marker string puts its file and line in this failure message.
        code, out = run_wirecheck(REPO_ROOT, "--only=stub")
        self.assertEqual(code, 0, out)
        self.assertNotIn("!!", out)


class WirecheckTablePairTest(unittest.TestCase):
    def test_orphan_read_fails_and_names_table_and_reader(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=False)
            code, out = run_wirecheck(root, "--only=table-pair")
            self.assertEqual(code, 1, out)
            self.assertIn("!! widgets", out)
            self.assertIn("reader: " + os.path.join("internal", "store", "read.go"), out)
            self.assertIn("RESULT: FAIL", out)

    def test_production_writer_turns_the_pair_green(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=True)
            code, out = run_wirecheck(root, "--only=table-pair")
            self.assertEqual(code, 0, out)
            self.assertNotIn("!! widgets", out)
            self.assertIn("RESULT: PASS", out)

    def test_only_selects_the_sections_that_judge_the_exit_code(self):
        with tempfile.TemporaryDirectory() as root:
            build_stub_fixture_repo(root)
            # Default run: the STUB finding fails it (unchanged behaviour).
            code_all, out_all = run_wirecheck(root)
            self.assertEqual(code_all, 1, out_all)
            self.assertIn("== 2 STUB", out_all)
            # table-pair only: the stub is not even inspected, so a healthy
            # table pair passes. The opposite direction (an orphan read under
            # --only=stub) must pass too, otherwise --only would be cosmetic.
            code_only, out_only = run_wirecheck(root, "--only=table-pair")
            self.assertEqual(code_only, 0, out_only)
            self.assertNotIn("== 2 STUB", out_only)

    def test_orphan_read_is_invisible_to_stub_only_runs(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=False)
            code, out = run_wirecheck(root, "--only=stub")
            self.assertEqual(code, 0, out)
            self.assertNotIn("!! widgets", out)

    def test_unknown_section_is_a_usage_error(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=True)
            code, out = run_wirecheck(root, "--only=tablepair")
            self.assertEqual(code, 2, out)
            self.assertIn("unknown section name", out)

    def test_missing_root_is_a_usage_error(self):
        code, out = run_wirecheck("--json")
        self.assertEqual(code, 2, out)


class ResolvedTablesRegressionTest(unittest.TestCase):
    """The three WIRE-CONSENSUS-3 tables must never become orphan reads again."""

    def test_resolved_tables_have_production_writers_on_this_tree(self):
        code, out = run_wirecheck(REPO_ROOT, "--only=table-pair")
        self.assertEqual(code, 0, out)
        offender_lines = [ln for ln in out.splitlines() if ln.strip().startswith("!!")]
        for table in RESOLVED_TABLES:
            self.assertFalse(
                any(ln.startswith("   !! " + table + " ") for ln in offender_lines),
                "table %r is an orphan read again:\n%s" % (table, out),
            )


class WirecheckBaselineModeTest(unittest.TestCase):
    """WIRE-CONSENSUS-4: the ratchet fails only on NEW findings.

    Every case drives the REAL command line: a baseline is recorded with
    --write-baseline (the same helper CI's committed baseline was built with),
    the tree is then mutated, and the --baseline gate is re-run against the
    committed file.
    """

    BASELINE_NAME = "ratchet_baseline.txt"

    def build_two_orphan_repo(self, root):
        """The widgets orphan plus a second one (gadgets) in the same repo."""
        build_fixture_repo(root, with_writer=False)
        write(
            os.path.join(root, "internal", "migrate", "migrations", "002_gadgets.sql"),
            """
            CREATE TABLE gadgets (
                id INTEGER PRIMARY KEY,
                label TEXT NOT NULL
            );
            """,
        )
        write(
            os.path.join(root, "internal", "store", "read_gadgets.go"),
            """
            package store

            func gadgetLabels() string {
            \treturn `SELECT label FROM gadgets ORDER BY label`
            }
            """,
        )

    def record_baseline(self, root):
        baseline = os.path.join(root, self.BASELINE_NAME)
        code, out = run_wirecheck(root, "--write-baseline", baseline)
        self.assertEqual(code, 0, out)
        self.assertIn("baseline written:", out)
        return baseline

    def test_equal_set_exits_0(self):
        with tempfile.TemporaryDirectory() as root:
            self.build_two_orphan_repo(root)
            baseline = self.record_baseline(root)
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assertIn("baseline accepts: 2", out)
            self.assertIn("current findings: 2", out)
            self.assertIn("RESULT: PASS", out)
            self.assertNotIn("RATCHET VIOLATION", out)

    def test_strict_superset_exits_1_and_names_the_new_finding(self):
        with tempfile.TemporaryDirectory() as root:
            # Baseline recorded on the widgets-only tree; adding a gadgets
            # orphan afterwards makes the current set a strict superset.
            build_fixture_repo(root, with_writer=False)
            baseline = self.record_baseline(root)
            write(
                os.path.join(root, "internal", "migrate", "migrations", "002_gadgets.sql"),
                """
                CREATE TABLE gadgets (
                    id INTEGER PRIMARY KEY,
                    label TEXT NOT NULL
                );
                """,
            )
            write(
                os.path.join(root, "internal", "store", "read_gadgets.go"),
                """
                package store

                func gadgetLabels() string {
                \treturn `SELECT label FROM gadgets ORDER BY label`
                }
                """,
            )
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 1, out)
            self.assertIn("RATCHET VIOLATION", out)
            self.assertIn("table-pair:gadgets", out)
            self.assertIn("RESULT: FAIL", out)

    def test_subset_exits_0_and_notes_the_baseline_can_be_tightened(self):
        with tempfile.TemporaryDirectory() as root:
            self.build_two_orphan_repo(root)
            baseline = self.record_baseline(root)
            # Remove the gadgets reader: gadgets leaves the finding set, so
            # the current set is a strict subset of the baseline. This must
            # NOT fail — but the note must tell a human the baseline is stale.
            os.remove(os.path.join(root, "internal", "store", "read_gadgets.go"))
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assertIn("RESULT: PASS", out)
            self.assertIn("no longer occur", out)
            self.assertIn("--write-baseline", out)

    def test_missing_baseline_file_is_a_usage_error(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=True)
            code, out = run_wirecheck(root, "--baseline", os.path.join(root, "nope.txt"))
            self.assertEqual(code, 2, out)
            self.assertIn("baseline file unreadable", out)

    def test_annotations_are_never_part_of_the_comparison(self):
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=False)
            baseline = self.record_baseline(root)
            # Rewrite the finding line with a different annotation: the gate
            # compares keys only, so a richer annotation must not look NEW.
            with open(baseline, encoding="utf-8") as handle:
                text = handle.read()
            self.assertIn("table-pair:widgets", text)
            with open(baseline, "w", encoding="utf-8") as handle:
                handle.write(
                    text.replace(
                        "table-pair:widgets",
                        "table-pair:widgets  # row=WIRE-CONSENSUS-3 annotation override",
                    )
                )
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)

    def test_this_tree_is_within_the_committed_baseline(self):
        # Regression guard on the real repository: no gate-able finding may
        # appear that the committed baseline does not accept. A new orphan
        # read or returned stub puts its key in this failure message.
        committed = os.path.join(HERE, "wirecheck.baseline")
        self.assertTrue(os.path.isfile(committed), committed)
        code, out = run_wirecheck(REPO_ROOT, "--baseline", committed)
        self.assertEqual(code, 0, out)
        self.assertNotIn("RATCHET VIOLATION", out)


class WirecheckStableStubIdentityTest(unittest.TestCase):
    """WIRE-CONSENSUS-6: the ratchet keys stub findings by STABLE identity.

    file:line keys flapped: inserting a line above an accepted stub rekeyed
    it (old line read as resolved + new line read as NEW) and failed CI on a
    pure shift. The identity is now (file, containing function, occurrence
    index, marker text). Both directions are proven against the REAL gate:

    * a shift — blank lines inserted above the stub, inside the function and
      above it — must exit 0 with neither a NEW nor a resolved entry;
    * a genuine move — the marker under a different function name at the
      SAME line number, or a second identical marker in one function — must
      still exit 1 and show the resolved/NEW pair.
    """

    BASELINE_NAME = "ratchet_baseline.txt"
    STUB_REL = os.path.join("internal", "store", "stub.go")

    def stub_go_path(self, root):
        return os.path.join(root, self.STUB_REL)

    def build_single_stub_repo(self, root):
        build_fixture_repo(root, with_writer=True)
        write(
            self.stub_go_path(root),
            """
            package store

            func placeholderDispatch() string {
            \treturn "not implemented"
            }
            """,
        )

    def rewrite_stub_go(self, root, source):
        with open(self.stub_go_path(root), "w", encoding="utf-8") as handle:
            handle.write(source)

    def read_stub_go(self, root):
        with open(self.stub_go_path(root), encoding="utf-8") as handle:
            return handle.read()

    def stable_key(self, func, occurrence, marker='"not implemented"'):
        return "stub:%s:%s:%d:%s" % (self.STUB_REL, func, occurrence, marker)

    def record_baseline(self, root):
        baseline = os.path.join(root, self.BASELINE_NAME)
        code, out = run_wirecheck(root, "--write-baseline", baseline)
        self.assertEqual(code, 0, out)
        self.assertIn("(1 finding(s))", out)
        with open(baseline, encoding="utf-8") as handle:
            key_lines = [
                ln.split("#", 1)[0].strip()
                for ln in handle.read().splitlines()
                if ln.split("#", 1)[0].strip()
            ]
        # The recorded key is the STABLE identity: file, containing function,
        # occurrence, marker — no line number anywhere in it.
        self.assertEqual(key_lines, [self.stable_key("placeholderDispatch", 1)])
        return baseline

    def assert_no_ratchet_movement(self, out):
        # Neither direction may fire: no NEW violation AND no resolved entry
        # (the spurious resolved+NEW pair is exactly what file:line keys
        # produced for a pure line shift).
        self.assertNotIn("RATCHET VIOLATION", out)
        self.assertNotIn("resolved:", out)
        self.assertNotIn("no longer occur", out)
        self.assertIn("RESULT: PASS", out)

    def test_inserting_blank_line_above_accepted_stub_is_a_no_op(self):
        with tempfile.TemporaryDirectory() as root:
            self.build_single_stub_repo(root)
            baseline = self.record_baseline(root)
            source = self.read_stub_go(root)
            # Round 1: a blank line directly above the stub return, INSIDE
            # the containing function — the exact case file:line keys got
            # wrong. Line numbers shift by one; the identity must not.
            shifted = source.replace(
                '\treturn "not implemented"', '\n\treturn "not implemented"'
            )
            self.assertNotEqual(shifted, source)
            self.rewrite_stub_go(root, shifted)
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assert_no_ratchet_movement(out)
            # Round 2: also a blank line above the function declaration —
            # a second shift on top of the first. Still a no-op.
            self.rewrite_stub_go(root, "\n" + shifted)
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assert_no_ratchet_movement(out)

    def test_genuinely_moved_marker_still_fails(self):
        with tempfile.TemporaryDirectory() as root:
            self.build_single_stub_repo(root)
            baseline = self.record_baseline(root)
            # Move the marker into a DIFFERENT containing function while
            # keeping every line number IDENTICAL: the gate must fail on the
            # identity change, proving the failure is semantic, not line
            # arithmetic.
            source = self.read_stub_go(root)
            moved = source.replace(
                "func placeholderDispatch(", "func relocatedDispatch("
            )
            self.assertNotEqual(moved, source)
            self.rewrite_stub_go(root, moved)
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 1, out)
            self.assertIn("RATCHET VIOLATION", out)
            self.assertIn("RESULT: FAIL", out)
            self.assertIn(self.stable_key("relocatedDispatch", 1), out)
            # The old accepted identity is shown as resolved in the same
            # failure: both sides of the move are visible to a human.
            self.assertIn(
                "resolved: " + self.stable_key("placeholderDispatch", 1), out
            )

    def test_second_identical_marker_in_the_same_function_still_fails(self):
        # The occurrence index keeps the ratchet honest for duplicates: the
        # second identical marker in one function is occurrence #2, a key the
        # baseline (which accepts only #1) cannot cover, so a copy-pasted
        # stub cannot hide behind its accepted twin.
        with tempfile.TemporaryDirectory() as root:
            self.build_single_stub_repo(root)
            baseline = self.record_baseline(root)
            source = self.read_stub_go(root)
            doubled = source.replace(
                '\treturn "not implemented"',
                '\t_ = "not implemented"\n\treturn "not implemented"',
            )
            self.assertNotEqual(doubled, source)
            self.rewrite_stub_go(root, doubled)
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 1, out)
            self.assertIn("RATCHET VIOLATION", out)
            self.assertIn(self.stable_key("placeholderDispatch", 2), out)

    def test_marker_containing_hash_survives_the_baseline_round_trip(self):
        # read_baseline compares the text before a line's FIRST '#'; a raw
        # '#' inside a marker key would be truncated on read-back and read
        # as NEW forever. The key percent-encodes it, so the gate stays a
        # no-op across runs.
        with tempfile.TemporaryDirectory() as root:
            build_fixture_repo(root, with_writer=True)
            write(
                os.path.join(root, "internal", "store", "ticket.go"),
                """
                package store

                func ticketNote() string {
                \treturn "see issue #123, still not implemented"
                }
                """,
            )
            baseline = os.path.join(root, self.BASELINE_NAME)
            code, out = run_wirecheck(root, "--write-baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assertIn("(1 finding(s))", out)
            with open(baseline, encoding="utf-8") as handle:
                text = handle.read()
            key_line = next(ln for ln in text.splitlines() if ln.startswith("stub:"))
            key_part = key_line.split("#", 1)[0].strip()
            self.assertIn("ticketNote:1:", key_part)
            self.assertIn("%23", key_part)  # '#' percent-encoded in the key
            self.assertNotIn("#", key_part)  # so the comment split cannot cut it
            code, out = run_wirecheck(root, "--baseline", baseline)
            self.assertEqual(code, 0, out)
            self.assert_no_ratchet_movement(out)


if __name__ == "__main__":
    unittest.main(verbosity=2)

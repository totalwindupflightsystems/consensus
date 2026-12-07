// SCN-CONSENSUS-035 — agent-authored audit_logs.result domain mapping.
//
// Soak run scn-033-034-20261207 (session 1167b81d) terminal-failed an
// iteration when a model-authored memory_state_change wrote
//
//	INSERT INTO audit_logs (..., result) VALUES (..., 'ok')
//
// and the schema's CHECK (result IN ('committed', 'rolled_back')) rejected
// it, aborting the whole iteration transaction.
//
// POLICY CHOSEN — DML mapping (option 1 of the task brief): the SQL policy
// layer rewrites the `result` literal of agent-authored INSERT INTO
// audit_logs statements into the schema's domain BEFORE execution:
//
//   - 'committed' / 'rolled_back'  → left untouched (already canonical)
//   - success synonyms ('ok', 'success', 'done', 'complete', 'pass', …)
//     → 'committed'   — truthful: an agent-authored audit row only survives
//     if the enclosing harness transaction commits, so a success-intent
//     value lands on the only reachable positive outcome.
//   - recognised failure synonyms ('failed', 'error', 'aborted', 'rollback', …)
//     → 'rolled_back'
//   - ANYTHING ELSE (unrecognised) → 'rolled_back' — conservative: an outcome
//     the policy does not understand never claims 'committed'.
//
// SEMANTICS NOTE (binding): this mapping does NOT weaken the audit trail.
// The column's committed/rolled_back domain is unchanged (no migration);
// the harness's own audit rows still record the REAL transaction outcome via
// FinalizeIteration. The mapping only translates an agent's free-text outcome
// word into the canonical vocabulary, never the reverse, and never lets a
// non-domain value reach the database.
//
// Scope: INSERT INTO audit_logs only (the shape agents actually write —
// audit rows are append-only). UPDATEs and non-literal expressions (bind
// parameters, casts) are left for the database to judge. The mapping is
// applied inside prepareStatementForExecution so the commit path
// (executeStatement) and the staged path (executeStagedEntry) can never
// drift — same construction as REVIEW-CONSENSUS-20261205-01.

package harness

import (
	"regexp"
	"strings"
)

// auditLogInsertHeadRe matches the head of an INSERT INTO audit_logs
// statement up to and including the opening paren of the VALUES tuple,
// capturing the column list. Tolerates an optional schema qualifier, mixed
// case, quoting, and newlines inside the statement.
var auditLogInsertHeadRe = regexp.MustCompile(
	`(?is)^\s*insert\s+into\s+(?:[A-Za-z_][A-Za-z0-9_]*\s*\.\s*)?["']?audit_logs["']?\s*\(([^()]*)\)\s*values\s*\(`)

// auditResultSuccessSynonyms are free-text outcome words agents emit that
// unambiguously mean "this turn succeeded".
var auditResultSuccessSynonyms = map[string]bool{
	"ok": true, "okay": true, "success": true, "succeeded": true,
	"successful": true, "complete": true, "completed": true, "done": true,
	"pass": true, "passed": true, "applied": true, "saved": true,
}

// auditResultFailureSynonyms are free-text outcome words that map onto the
// rolled_back side of the domain.
var auditResultFailureSynonyms = map[string]bool{
	"rolled_back": true, "rolledback": true, "rollback": true, "rolled back": true,
	"aborted": true, "abort": true, "reverted": true, "revert": true,
	"failed": true, "failure": true, "error": true, "errored": true,
	"cancelled": true, "canceled": true,
}

// mapAuditLogResultDomain rewrites the `result` literal of an agent-authored
// INSERT INTO audit_logs statement into the schema's committed/rolled_back
// domain. Returns the (possibly rewritten) statement and whether anything
// changed. Statements that are not audit-log INSERTs, that have no `result`
// column, or whose `result` value is not a simple string literal are
// returned byte-identical and unchanged.
func mapAuditLogResultDomain(stmt string) (string, bool) {
	m := auditLogInsertHeadRe.FindStringSubmatchIndex(stmt)
	if m == nil {
		return stmt, false
	}
	colsStart, colsEnd := m[2], m[3]
	openIdx := m[1] - 1 // the '(' that opens the VALUES tuple

	// Locate the `result` column position in the column list.
	resultPos := -1
	for i, col := range strings.Split(stmt[colsStart:colsEnd], ",") {
		name := strings.Trim(strings.TrimSpace(col), `"`)
		if strings.EqualFold(name, "result") {
			if resultPos >= 0 {
				// Duplicate column — malformed; let the database reject it.
				return stmt, false
			}
			resultPos = i
		}
	}
	if resultPos < 0 {
		return stmt, false
	}

	spans, _, ok := splitTopLevelTuple(stmt, openIdx)
	if !ok || resultPos >= len(spans) {
		return stmt, false
	}

	lit := strings.TrimSpace(stmt[spans[resultPos][0]:spans[resultPos][1]])
	if len(lit) < 2 || lit[0] != '\'' || lit[len(lit)-1] != '\'' {
		// Not a simple string literal (bind parameter, cast, expression):
		// out of mapping scope — the database is the judge.
		return stmt, false
	}
	inner := strings.ReplaceAll(lit[1:len(lit)-1], "''", "'")
	mapped := mapAuditResultToken(inner)
	if mapped == strings.ToLower(strings.TrimSpace(inner)) {
		return stmt, false // already canonical — byte-identical, no change
	}
	return stmt[:spans[resultPos][0]] + "'" + mapped + "'" + stmt[spans[resultPos][1]:], true
}

// mapAuditResultToken translates a free-text outcome word into the
// committed/rolled_back domain. Unrecognised values conservatively map to
// 'rolled_back' — an unknown outcome never claims 'committed' (see the
// semantics note at the top of this file).
func mapAuditResultToken(v string) string {
	t := strings.ToLower(strings.TrimSpace(v))
	switch t {
	case "committed":
		return "committed"
	}
	if auditResultFailureSynonyms[t] {
		return "rolled_back"
	}
	if auditResultSuccessSynonyms[t] {
		return "committed"
	}
	return "rolled_back"
}

// splitTopLevelTuple walks the VALUES tuple that opens at index `open`
// (which must point at '(') and returns the byte spans of its top-level
// comma-separated values plus the index of the tuple's closing paren.
// String literals (single-quoted, ”-escaped) and double-quoted identifiers
// are respected — commas and parens inside them do not split or nest.
func splitTopLevelTuple(s string, open int) ([][2]int, int, bool) {
	if open >= len(s) || s[open] != '(' {
		return nil, -1, false
	}
	depth := 0
	inSingle, inDouble := false, false
	var spans [][2]int
	start := -1
	for i := open; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' { // escaped content quote
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
			if depth == 1 && start < 0 {
				start = i
			}
		case '"':
			inDouble = true
			if depth == 1 && start < 0 {
				start = i
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				if start >= 0 {
					spans = append(spans, [2]int{start, i})
				}
				return spans, i, true
			}
		case ',':
			if depth == 1 {
				if start >= 0 {
					spans = append(spans, [2]int{start, i})
				}
				start = -1
			}
		default:
			if depth == 1 && start < 0 {
				switch c {
				case ' ', '\t', '\n', '\r':
					continue
				}
				start = i
			}
		}
	}
	return nil, -1, false // unterminated tuple — leave for the database
}

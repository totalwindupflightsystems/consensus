# Consensus — Build targets
# axiom:trace work_item=repo-bootstrap-01 spec=specs/021-repository-layout.md plan=phase-1/task-1/step-4
# axiom:trace work_item=WI-016 spec=specs/018-openapi-contract.md plan=phase-5/task-5-2/step-5-2-1

BINARY    := bin/consensus
PKG       := ./...
GO        := go
CGO_FLAGS := CGO_ENABLED=0

.PHONY: build fresh dev dev-pg test test-short test-df65-tool-handoff audit-wire test-opencode-upstream smoke fmt-check lint clean run docker

# --- Build ---

build:
	$(CGO_FLAGS) $(GO) build -o $(BINARY) ./cmd/consensus

# Rebuild from the current tree and remove the stale gitignored repo-root
# binary (C-GAP-023). `./consensus` at the repo root predates recent fixes
# and must never be run; run `make fresh` after every pull.
fresh:
	rm -f consensus
	$(CGO_FLAGS) $(GO) build -o $(BINARY) ./cmd/consensus

# --- Development ---

dev:
	$(GO) run ./cmd/consensus serve --db-url sqlite://dev.db

dev-pg:
	$(GO) run ./cmd/consensus serve --db-url postgres://localhost:5432/consensus

# --- Test ---

test:
	$(CGO_FLAGS) $(GO) test $(PKG) -v -count=1

test-short:
	$(CGO_FLAGS) $(GO) test $(PKG) -v -short -count=1

# M0 frontdoor: real provider, exact file write/read, and DF-68 claim recovery.
# Requires DEEPSEEK_API_KEY (the script also reads the standard Hermes env file).
.PHONY: test-e2e-frontdoor
test-e2e-frontdoor:
	bash scripts/e2e/frontdoor.sh

# DF-CONSENSUS-65 real-binary regression gate.
#
# TestDF65ToolCallHandoffRealBinary is the ONLY regression test for the P0 wedge
# fixed in 73d3c972 (the planning path must persist tool_requests atomically
# before switching the session to tool_exec). It opens with a `testing.Short()`
# skip, so `make test-short` — CI's fast path — never executes it and a revert of
# the fix would leave CI green. This target runs that test NON-short (never add
# -short here) so the fix cannot silently regress.
#
# Cheap and hermetic: no API key, no Postgres, no network egress. The test builds
# ./cmd/consensus itself, serves the real binary on a loopback port against a
# throwaway SQLite DB, and points it at an in-process fake OpenAI-compatible
# upstream, then asserts the durable tool_requests/tool_results rows.
#
# `make test` (non-short, ./...) already covers this test, so it is deliberately
# not duplicated there.
test-df65-tool-handoff:
	$(CGO_FLAGS) $(GO) test ./internal/api/ -run 'TestDF65ToolCallHandoffRealBinary' -count=1 -v

# Static wiring gate (WIRE-CONSENSUS-3).
#
# wirecheck's TABLE-PAIR section fails when a table that production code READS
# has zero production writers — the class that let memory_pages, projects and
# routing_rules answer every request correctly while nothing could ever
# populate them (a route-coverage artifact counts those as served). The four
# writers now live in internal/api/registries.go; this target is what stops
# the next one from rotting silently.
#
# The checker's own tests run FIRST: a gate that cannot be shown to fail must
# not be trusted to pass. `--only=table-pair` scopes the exit code to this
# section so the separately-tracked STUB debt (see the full report) does not
# leave the target permanently red.
#
# Cheap and hermetic: stdlib Python, no keys, no database, no egress.
audit-wire:
	python3 scripts/audit/test_wirecheck.py
	python3 scripts/audit/wirecheck.py . --only=table-pair

# Ratchet gate (WIRE-CONSENSUS-4): fails only on NEW gate-able findings
# (orphan reads / returned stub markers) relative to the committed baseline
# scripts/audit/wirecheck.baseline. Findings that disappear never fail —
# tighten the baseline with --write-baseline and commit the smaller file.
# Cheap and hermetic: stdlib Python, no keys, no database, no egress.
audit-wire-ratchet:
	python3 scripts/audit/wirecheck.py . --baseline scripts/audit/wirecheck.baseline

# Opt-in direct execution of the pinned upstream OpenCode TypeScript suites.
# Requires a running Consensus opencode shim and a live base URL; unlike the
# ordinary Go test targets this target may fetch the pinned upstream checkout.
test-opencode-upstream:
	@if [ -z "$$CONSENSUS_OPENCODE_BASE_URL" ]; then \
		echo "ERROR: CONSENSUS_OPENCODE_BASE_URL is required (for example http://127.0.0.1:8090)" >&2; \
		exit 2; \
	fi
	sh scripts/test-opencode-upstream.sh --base-url "$$CONSENSUS_OPENCODE_BASE_URL"

# Keyless end-to-end smoke (C-GAP-019): real server + mocked LLM, no API key.
# Validates the install in under 60 seconds. See demo/README.md.
smoke:
	timeout 60 $(GO) test -run Smoke ./demo/

# Fail when any tracked Go source is not gofmt-formatted.
fmt-check:
	@files=$$(git ls-files '*.go'); \
	if [ -z "$$files" ]; then exit 0; fi; \
	bad=$$(printf '%s\n' "$$files" | xargs -r gofmt -l); \
	if [ -n "$$bad" ]; then \
		echo "Unformatted Go files:" >&2; printf '%s\n' "$$bad" >&2; exit 1; \
	fi

# --- Lint ---
#
# Reproducible lint toolchain (QA-CONSENSUS-047). golangci-lint v2.15.0 is a
# standalone analyzer built with go1.26.10; when a NEWER ambient Go toolchain
# selects the module's sources (GOTOOLCHAIN=auto picks the first Go on PATH),
# the analyzer panics with "file requires newer Go version" and the gate stops
# being reproducible. `make lint` therefore always analyzes with the SAME
# toolchain go.mod declares (toolchain go1.26.11): GOTOOLCHAIN defaults to the
# version read out of go.mod below, so the gate depends on the declared
# toolchain and never on whatever Go happens to be installed first on PATH.
# An explicit GOTOOLCHAIN from the environment still wins (?= does not
# override an env var) — GOTOOLCHAIN=local make lint is fine when the local Go
# IS the declared toolchain, and GOTOOLCHAIN=go1.26.11 make lint pins it
# explicitly. The recipe fails closed if the version cannot be derived, and
# the contract test in internal/chronicle (TestLintToolchainPin) asserts the
# derivation stays in sync with go.mod.
GOTOOLCHAIN ?= $(shell sed -n 's/^toolchain \(go[0-9][0-9.]*\)$$/\1/p' go.mod)

lint:
	@if ! command -v golangci-lint >/dev/null 2>&1; then \
		echo "ERROR: golangci-lint is required for make lint; install it from https://golangci-lint.run/docs/welcome/install/" >&2; \
		exit 1; \
	fi
	@if [ -z "$(GOTOOLCHAIN)" ]; then \
		echo "ERROR: could not derive the lint toolchain from go.mod (expected a 'toolchain goX.Y.Z' line); refusing to run golangci-lint against an ambient Go version" >&2; \
		exit 1; \
	fi
	GOTOOLCHAIN=$(GOTOOLCHAIN) golangci-lint run $(PKG)

# --- Clean ---

clean:
	rm -rf bin/
	rm -f dev.db

# --- Docker ---

docker:
	docker build -t consensus .

# --- OpenAPI Spec (SPEC-018) ---

.OPENAPI_SPEC := specs/openapi/openapi.yaml
.OPENAPI_BUNDLED := specs/openapi/bundled.yaml

.PHONY: bundle-spec lint-spec check-spec-parity contract-test

# Bundle split OpenAPI files into single output file (SPEC-018 §5.1)
bundle-spec:
	@echo "==> Bundling OpenAPI spec..."
	if command -v npx &>/dev/null && npx --yes @redocly/cli bundle $(.OPENAPI_SPEC) --output $(.OPENAPI_BUNDLED) 2>/dev/null; then \
		echo "==> Spec bundled to $(.OPENAPI_BUNDLED)"; \
	elif command -v yq &>/dev/null; then \
		echo "Warning: redocly not available; attempting yq merge..."; \
		yq eval-all '. as $$item ireduce ({}; . * $$item)' specs/openapi/paths/*.yaml > specs/openapi/_merged_paths.yaml && \
		echo "==> Partial merge complete. Install redocly for full bundle: npm install -g @redocly/cli"; \
	else \
		echo "==> Skipping bundle (no bundler available). Install redocly: npm install -g @redocly/cli"; \
	fi

# Validate the bundled spec (SPEC-018 §5.1)
lint-spec:
	@echo "==> Linting OpenAPI spec..."
	@if command -v npx &>/dev/null; then \
		npx --yes @redocly/cli lint $(.OPENAPI_BUNDLED) || true; \
	else \
		echo "redocly not available. Install: npm install -g @redocly/cli"; \
	fi

# Declared-vs-served OpenAPI path parity (specs/024 §A.3, SHIM-SOURCE-003).
# axiom:trace work_item=SHIM-SOURCE-003 spec=specs/024-shim-support-matrix.md impl=Makefile test=internal/api/openapi_parity_test.go
# Builds a scratch binary from this tree, serves it on a free loopback port
# with a throwaway SQLite DB (GET /openapi.json needs no API key), then compares
# the AUTHORED split spec (specs/openapi/openapi.yaml + paths/*.yaml) against the
# served document AND the runtime route table, per path+method. Exits non-zero
# naming every drifted path (MISSING / EXTRA / ORPHAN / UNANSWERED) and records
# the commit it ran at; x-not-implemented path items are exempt by contract.
# The same check runs in-process as `go test -run TestSpecParityGuard ./internal/api/`.
check-spec-parity:
	@bash scripts/check-spec-parity.sh

# Shim coverage artifact (specs/024 §A.3, SHIM-GAP-008). Runs the existing
# declared-vs-served comparator
# (scripts/compare-opencode-declared-served.py) into a temporary directory —
# never overwriting the checked-in artifact
# specs/openapi/upstream/opencode-declared-vs-served-1.18.33.json — and
# publishes coverage_pct=<n.nn> computed from the comparator's counts, with
# the protocol pin (specs/openapi/opencode-pin.yaml) and the commit it ran at.
# Regression proof: bash scripts/shim-coverage-test.sh
.PHONY: shim-coverage
shim-coverage:
	@bash scripts/shim-coverage.sh

# Run contract tests against a running server (SPEC-018 §6)
# Requires: consensus server running, API key in CONSENSUS_API_KEY env var
contract-test: build
	@echo "==> Running contract tests..."
	@chmod +x bin/contract-test.sh 2>/dev/null || true
	@if [ -z "$$CONSENSUS_API_KEY" ]; then \
		echo "ERROR: CONSENSUS_API_KEY environment variable required"; \
		echo "Usage: CONSENSUS_API_KEY=cs_ak_... make contract-test"; \
		exit 1; \
	fi
	@SERVER_URL="http://localhost:8090"; \
	echo "Testing $$SERVER_URL..."; \
	\
	echo "  [1/5] GET /api/v1/health..."; \
	HEALTH=$$(curl -s -o /dev/null -w "%{http_code}" "$$SERVER_URL/api/v1/health" 2>/dev/null); \
	if [ "$$HEALTH" = "200" ]; then echo "    ✓ Health endpoint (200)"; else echo "    ✗ Health endpoint: $$HEALTH (expected 200)"; fi; \
	\
	echo "  [2/5] POST /api/v1/sessions (no auth)..."; \
	NOAUTH=$$(curl -s -o /dev/null -w "%{http_code}" -X POST "$$SERVER_URL/api/v1/sessions" -H "Content-Type: application/json" -d '{}' 2>/dev/null); \
	if [ "$$NOAUTH" = "401" ]; then echo "    ✓ Unauthenticated rejected (401)"; else echo "    ✗ Expected 401, got $$NOAUTH"; fi; \
	\
	echo "  [3/5] GET /api/v1/sessions (with auth)..."; \
	SESSIONS=$$(curl -s -o /dev/null -w "%{http_code}" "$$SERVER_URL/api/v1/sessions" -H "Authorization: Bearer $$CONSENSUS_API_KEY" 2>/dev/null); \
	if [ "$$SESSIONS" = "200" ]; then echo "    ✓ Sessions list (200)"; else echo "    ✗ Expected 200, got $$SESSIONS"; fi; \
	\
	echo "  [4/5] POST /api/v1/sessions (create)..."; \
	CREATE=$$(curl -s -o /tmp/_contract_create.json -w "%{http_code}" -X POST "$$SERVER_URL/api/v1/sessions" -H "Authorization: Bearer $$CONSENSUS_API_KEY" -H "Content-Type: application/json" -d '{"agent_name":"test","goal":"contract test"}' 2>/dev/null); \
	if [ "$$CREATE" = "201" ] || [ "$$CREATE" = "200" ]; then \
		echo "    ✓ Session created ($$CREATE)"; \
		cat /tmp/_contract_create.json 2>/dev/null | head -c 200; echo; \
	else echo "    ✗ Expected 201/200, got $$CREATE"; fi; \
	\
	echo "  [5/5] OpenAPI spec serving..."; \
	SPEC=$$(curl -s -o /dev/null -w "%{http_code}" "$$SERVER_URL/openapi.yaml" 2>/dev/null); \
	if [ "$$SPEC" = "200" ]; then echo "    ✓ OpenAPI spec served (200)"; else echo "    ✗ Expected 200, got $$SPEC"; fi; \
	\
	echo ""; \
	echo "==> Contract test complete."

# --- Postgres Integration Tests ---
# Requires: docker compose up -d (starts postgres:16)
# Runs: Postgres-specific migration bootstrap test (skips gracefully when PG unavailable)
.PHONY: test-pg
test-pg:
	CONSENSUS_TEST_POSTGRES_URL=postgres://consensus:consensus_test_pw@localhost:5432/consensus_test?sslmode=disable \
		$(CGO_FLAGS) $(GO) test ./internal/migrate -run TestPostgres -v -count=1

# Full Postgres integration test — applies all migrations, verifies tables/indexes/triggers,
# exercises CRUD, FK constraints, and append-only enforcement.
# Requires: docker compose up -d (postgres:16-alpine on port 5432) — unless the
# caller exports CONSENSUS_TEST_POSTGRES_URL, which then wins. CI exports it:
# it names the container it started on the host port that container got, so the
# test no longer depends on host port 5432 being free.
# axiom:trace work_item=WI-postgres-full-integration spec=specs/003-database.md plan=phase-1/task-1/step-1
.PHONY: test-pg-full
# DF-CONSENSUS-081: the pattern also runs TestPostgresMigration034BuiltinRepair,
# the Postgres-only coverage for migration 034's five reserved builtin rows
# (the PG runner applies a whole migration in one Exec, so the SQLite tests
# cannot prove that path). Both tests skip when CONSENSUS_TEST_POSTGRES_URL
# is unset; the CI 'Postgres Integration' job always sets it.
test-pg-full:
	CONSENSUS_TEST_POSTGRES_URL="$${CONSENSUS_TEST_POSTGRES_URL:-postgres://consensus:consensus@localhost:5432/consensus?sslmode=disable}" \
		$(CGO_FLAGS) $(GO) test ./internal/migrate -run 'TestPostgresFullIntegration|TestPostgresMigration034BuiltinRepair' -v -count=1

# --- Run built binary ---

run: build
	$(BINARY)

# --- Release ---
# Release preflight (RELEASE-CONSENSUS-4): runs scripts/release.sh --dry-run.
# Verifies clean tree, 0/0 remote parity, VERSION == newest CHANGELOG heading,
# and a green CI run for HEAD — then prints the exact tag command. Never tags
# or pushes. The full procedure is documented in docs/release.md.
.PHONY: release-dry
release-dry:
	@bash scripts/release.sh --dry-run

# --- GitReins ---
# One-command setup: pip install gitreins && make gitreins-install
# Tier 1: make gitreins-guard     (secrets, vet, test-short — fast, no LLM)
# Tier 2: make gitreins-eval       (LLM judge — costs tokens, takes 2-4 min)
# Full:   make gitreins            (guard first, eval after — block on guard fail)

.PHONY: gitreins-install gitreins-guard gitreins-eval gitreins

# Install the pre-commit hook and verify setup
# Delegates to scripts/install-hooks.sh: writes the COMMON hooks dir (works from a
# linked worktree), refuses a relative core.hooksPath, and is idempotent.
gitreins-install:
	@echo "==> Installing GitReins pre-commit hook..."
	@bash scripts/install-hooks.sh
	@if [ -z "$$GITREINS_LLM_API_KEY" ]; then \
		echo "⚠ GITREINS_LLM_API_KEY not set — Tier 2 evaluator won't run"; \
		echo "  Set it in ~/.hermes/.env or export it for Tier 2"; \
	fi
	@echo "✓ GitReins installed — run 'make gitreins-guard' to verify"

# Tier 1: Static guards only — fast, no LLM tokens
gitreins-guard:
	@echo "━━━ GitReins Tier 1: Static Guards ━━━"
	@bash .gitreins/pre-commit

# Tier 2: Agentic evaluator — LLM judges work against criteria
# Usage: make gitreins-eval TASK=build-gate
#         make gitreins-eval TASK=all
gitreins-eval:
	@if [ -z "$(TASK)" ]; then echo "Usage: make gitreins-eval TASK=<task-id|all> [BUDGET=200k]"; echo "Tasks: build-gate, db-migrations, secrets-hygiene, all"; exit 1; fi
	@if [ ! -d ~/gitreins-poc ]; then \
		echo "GitReins engine not found. Cloning..."; \
		git clone https://github.com/totalwindupflightsystems/gitreins.git ~/gitreins-poc; \
	fi
	@if [ "$(TASK)" = "all" ]; then \
		cd ~/gitreins-poc && PYTHONPATH=. python3 "$(CURDIR)/.gitreins/eval-runner.py" --all "$(BUDGET)"; \
	else \
		cd ~/gitreins-poc && PYTHONPATH=. python3 "$(CURDIR)/.gitreins/eval-runner.py" $(TASK) "$(BUDGET)"; \
	fi

# Full pipeline: guard first, then evaluate
gitreins: gitreins-guard
	@echo ""
	@echo "━━━ GitReins Tier 2: Agentic Evaluator (all tasks) ━━━"
	@cd ~/gitreins-poc && PYTHONPATH=. python3 "$(CURDIR)/.gitreins/eval-runner.py" --all

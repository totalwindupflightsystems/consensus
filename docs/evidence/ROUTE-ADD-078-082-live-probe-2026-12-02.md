# ROUTE-ADD-078..082 — workspace sibling routes live probe (2026-12-02)

Rows: ROUTE-ADD-078 (GET /experimental/workspace/adapter), ROUTE-ADD-079 (GET /experimental/workspace/status),
ROUTE-ADD-080 (POST /experimental/workspace/sync-list), ROUTE-ADD-081 (POST /experimental/workspace/warp),
ROUTE-ADD-082 (DELETE /experimental/workspace/{id}).

Implementation: internal/shim/opencode/experimental_workspace_siblings.go (registrations server.go:732-757),
worker commit e550b74d, product merge 06feeb6f, merged tip af6750db. Parity artifact
specs/openapi/upstream/opencode-declared-vs-served-1.18.33.json classifies the family: adapter.list/status/
syncList/warp under covered[], remove under narrowed_error_contract_only (no workspace registry exists in
this runtime — the declared 200 Workspace arm is honestly narrowed to the declared 400 error contract, the
same disposition as session.unshare/experimental.workspace.create).

## Live probe (scratch instance, fresh sqlite boot, mock LLM, port 18477)

```
ready_check_sessions_list=200
--- with auth (expect declared arms) ---
adapter GET 200
adapter GET (api-prefixed) 404
status  GET 200
synclist POST 204
warp POST 400
remove DELETE (bad id) 400
remove DELETE (wrk id) 400
--- no auth (expect 401) ---
status GET noauth 401
synclist POST noauth 401
--- blank selector (expect 400) ---
status GET blank-dir 400
```

Reading against the declared contracts: adapter 200 (empty registry truth), status 200 + 400 on a blank
selector + 401 unauthenticated, sync-list 204 + 401 unauthenticated, warp 400 (documented no-store
narrowing, message names the missing adapter/store), remove 400 on both a malformed id and a well-formed
wrk id (no registry — narrowed contract). Undeclared-method 405 and exact-path shape are covered by
TestExperimentalWorkspace{Adapter,Status,SyncList,Warp,Remove}ServesDeclaredErrorContract in
experimental_workspace_siblings_test.go (303 lines, green in `go test -short ./internal/shim/opencode/`).

## Verdict source

Independently corroborated by the ROUTE-ADD-038 judge run b65f8c1d (pass_class=judged), which freshly
re-ran the parity comparison (exit 0), confirmed the committed artifact matches the fresh run field-for-
field, and validated the shim family's wiring from cmd/consensus/main.go.

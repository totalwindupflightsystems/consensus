// Command consensus is the unified binary for the Consensus runtime.
//
// The binary contains the harness loop, REST API, MCP server, CLI management
// commands, and protocol shims. It connects to PostgreSQL or SQLite via a
// driver interface; one binary, two backends.
//
// When invoked with subcommands (consensus session list, consensus status),
// it acts as a thin REST client to a running server. Without subcommands,
// it starts the server (equivalent to consensus serve).
//
// axiom:trace work_item=runtime-dev-bootstrap-auth-01 spec=specs/016-cli-interface.md,specs/015-api-and-mcp.md plan=.memory-bank/work-items/runtime-dev-bootstrap-auth-01/plan.md impl=cmd/consensus/main.go test=internal/bootstrap/admin_key_test.go evidence=.memory-bank/work-items/runtime-dev-bootstrap-auth-01/verification.md
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/wojons/consensus/internal/api"
	"github.com/wojons/consensus/internal/billing"
	"github.com/wojons/consensus/internal/bootstrap"
	"github.com/wojons/consensus/internal/chronicle"
	"github.com/wojons/consensus/internal/cli"
	"github.com/wojons/consensus/internal/compression"
	"github.com/wojons/consensus/internal/config"
	"github.com/wojons/consensus/internal/db"
	dbdriver "github.com/wojons/consensus/internal/db/driver"
	"github.com/wojons/consensus/internal/db/postgres"
	"github.com/wojons/consensus/internal/harness"
	"github.com/wojons/consensus/internal/hitl"
	"github.com/wojons/consensus/internal/llm"
	"github.com/wojons/consensus/internal/llmcompat"
	"github.com/wojons/consensus/internal/mcp"
	"github.com/wojons/consensus/internal/migrate"
	"github.com/wojons/consensus/internal/modelsync"
	"github.com/wojons/consensus/internal/quarantine"
	"github.com/wojons/consensus/internal/shim/h3"
	"github.com/wojons/consensus/internal/shim/opencode"
	"github.com/wojons/consensus/internal/web"
	"github.com/wojons/consensus/internal/webhook"
)

// Build stamps set at release time by .goreleaser.yaml ldflags
// (-X main.version={{ .Version }} -X main.commit={{ .Commit }} -X main.date={{ .Date }}).
// Defaults cover plain `go build` output: the version surfaces keep reporting
// the embedded VERSION file content (C-GAP-027) until a stamped build adopts
// these values via cli.SetBuildInfo (RELEASE-CONSENSUS-1).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// RELEASE-CONSENSUS-1: adopt the goreleaser build stamps into the CLI's
	// shared version var BEFORE any command runs (cobra serves --version from
	// the same var). On a release build the CLI version surfaces report the
	// stamped string; on a plain `go build` these defaults are inert and
	// the VERSION-file default stays authoritative.
	if version != "dev" {
		cli.SetBuildInfo(version, commit, date)
	}

	// Wire CLI stubs to actual server functions (SPEC-016 §5.1, §5.2).
	cli.InitFunc = runInit // alias for server startup (also runs auto-migrate)
	cli.ServerFunc = runServer
	cli.MigrateFunc = runMigrate   // direct DB migration mode
	cli.MCPStdioFunc = runMCPStdio // MCP stdio transport (SPEC-015 §5.4)

	// Route: if subcommands provided, use CLI client mode.
	// Otherwise, start the server.
	if len(os.Args) > 1 {
		os.Exit(cli.Execute())
	}

	runServer()
}

func runServer() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	// CONFIG-INERT-1: logging.level / logging.format are effective. The handler
	// installed above covers errors raised while loading; now that the file is
	// read, replace it with the configured one (default text/info is unchanged).
	slog.SetDefault(slog.New(cfg.Logging.SlogHandler(os.Stderr)))

	// Pre-flight port probe (C-GAP-038): if something already occupies the
	// effective listen port, fail fast with an actionable diagnostic naming
	// the occupant class instead of a bare EADDRINUSE deep in startup.
	// Read-only — never touches the occupant. cfg.Server is authoritative
	// (flags → CONSENSUS_PORT env → consensus.yaml port → default 8090) and
	// covers BOTH the bare-binary path (main → runServer) and the
	// `consensus serve` path (cli.ServerFunc → runServer).
	if res := cli.ProbePort(cfg.Server.Hostname, cfg.Server.Port); res.Occupied {
		fmt.Fprintln(os.Stderr, res.Diagnostic())
		os.Exit(1)
	}

	// Startup validation (C-GAP-002, C-GAP-003, DF-CONSENSUS-58): correct
	// non-fatal misconfigurations (compression on a provider without
	// embeddings) and surface runtime-fatal ones (missing LLM API key).
	warns, err := cfg.ApplyStartupValidations()
	if err != nil {
		fmt.Fprintf(os.Stderr, "consensus: startup failed: %v\n", err)
		os.Exit(1)
	}
	for _, w := range warns {
		slog.Warn("consensus: " + w)
	}

	database, err := dbdriver.Open(ctx, cfg.Database)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = database.Close() }()

	// Admin DB bypasses RLS for migrations + bootstrap (table owner, not agent_role)
	adminDB := dbdriver.AdminDB(database)

	// Auto-migrate schema on startup (SPEC-009 §6)
	migrator := migrate.New(adminDB)
	migrated, err := migrator.AutoMigrate(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
	if migrated {
		slog.Info("consensus: schema migrations applied")
	}
	adminKey, err := bootstrap.EnsureFirstAdminKey(ctx, adminDB, bootstrap.GetBootstrapKeyTTL())
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: %v\n", err)
		os.Exit(1)
	}
	// Bootstrap output: admin key goes to stdout (machine-parseable, SPEC-016 §3).
	// Errors and operational logs stay on stderr.
	// axiom:trace work_item=bootstrap-output-stream-01 spec=specs/016-cli-interface.md impl=cmd/consensus/main.go
	// axiom:trace work_item=bootstrap-admin-key-policy-01 spec=specs/015-api-and-mcp.md#req-bootstrap-ttl-002 impl=cmd/consensus/main.go
	for _, line := range bootstrap.FormatResult(adminKey) {
		fmt.Println(line)
	}

	// Start heartbeat task poller (SPEC-008 §Heartbeat, SPEC-009 §3)
	llmCfg := &llm.Config{
		Provider:    llm.Provider(cfg.LLM.Provider),
		BaseURL:     resolveLLMBaseURL(cfg),
		APIKey:      cfg.LLM.APIKey,
		Model:       cfg.LLM.DefaultModel,
		MaxTokens:   cfg.LLM.MaxOutput,
		Temperature: 0.0,
		EnableCache: true,
	}
	if llmCfg.Model == "" {
		llmCfg.Model = "gpt-4o"
	}
	if llmCfg.MaxTokens <= 0 {
		llmCfg.MaxTokens = 16384
	}

	llmClient, err := llm.NewClient(llmCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "consensus: llm client init failed: %v\n", err)
		os.Exit(1)
	}
	// ENV-CONSENSUS-1: probe the configured LLM key BEFORE the harness takes
	// traffic. A dead key mimics a product defect (no assistant reply, empty
	// ledger) and must fail loudly here, naming the key's last 4 characters —
	// never later as "the product is broken". Startup-only: no probe exists
	// on request paths.
	runLLMKeyProbe(llmCfg.Provider, llmCfg.BaseURL, llmCfg.APIKey, llmCfg.Model)
	h := harness.New(database, llmClient)
	if cfg.Harness.HeartbeatIntervalSec > 0 {
		h.HeartbeatConfig.Interval = time.Duration(cfg.Harness.HeartbeatIntervalSec) * time.Second
	}
	if cfg.Harness.MaxConsecutiveErrors > 0 {
		h.MaxConsecutiveErrors = cfg.Harness.MaxConsecutiveErrors
	}
	// CONFIG-INERT-1: harness.planning_timeout_seconds becomes the planning
	// deadline (PlanningConfig.Timeout) for every dispatched planning session.
	// <= 0 keeps the compiled 180s default.
	if cfg.Harness.PlanningTimeoutSec > 0 {
		h.PlanningTimeout = time.Duration(cfg.Harness.PlanningTimeoutSec) * time.Second
	}
	// DF-CONSENSUS-48: the async ToolExecutor must run in production, not just
	// in probes — without it, agent-issued tool_requests sit pending forever
	// (SPEC-006 §Two-Phase Execution Phase 2). Polls tool_requests every 500ms
	// and executes them with sandbox isolation (WI-005).
	//
	// DF-CONSENSUS-68: it is constructed BEFORE the heartbeat loop because the
	// claim reaper needs it in both directions — it wakes the executor when a
	// recovered session still owns outstanding tool work, and the executor
	// wakes the planner when the last tool result lands. h.ToolExecutor was a
	// declared-but-unwired field until now, so the reaper's executor wake had
	// no consumer.
	toolExecutor := harness.NewToolExecutor(database, harness.DefaultToolExecutorConfig())
	toolExecutor.SetSessionWake(h.RequestWake)
	h.ToolExecutor = toolExecutor

	go h.StartHeartbeatLoop(ctx)
	toolExecutor.Start(ctx)
	defer toolExecutor.Stop()

	// PERF-CONSENSUS-11: loopback-only pprof debug listener for goroutine
	// dumps / heap profiles on the serve binary. Address comes from
	// server.pprof_addr (default 127.0.0.1:8095, empty disables). The
	// public API router never mounts /debug/pprof (unauthenticated —
	// DF-CONSENSUS-19 exposure class).
	if pprofLn := api.StartPprofListener(cfg.Server.PprofAddr); pprofLn != nil {
		defer func() { _ = pprofLn.Close() }()
	}

	// Compression Worker (WI-012, CS-GAP-001) — background memory compression pipeline.
	// SPAN: SPEC-002 §8, SPEC-011 §10
	if cfg.Compression.Enabled {
		// Embedding client uses the same API key as the main LLM client by default
		embCfg := llm.EmbeddingConfig{
			BaseURL: embeddingBaseURL(cfg), // embeddings use /v1/embeddings, not /v1/chat/completions
			APIKey:  cfg.LLM.APIKey,
			Model:   cfg.Compression.EmbeddingModel,
		}
		// Embedding endpoint shares the LLM provider host; when no base URL is
		// configured the provider default applies (see embeddingBaseURL).

		embedClient := llm.NewEmbeddingClient(embCfg)

		// Summarizer uses the same API config
		summBaseURL := embeddingBaseURL(cfg)
		summarizer := compression.NewOpenAISummarizer(summBaseURL, cfg.LLM.APIKey)

		// Configure compression worker
		workerCfg := compression.DefaultWorkerConfig()
		workerCfg.PollInterval = time.Duration(cfg.Compression.PollIntervalSeconds) * time.Second
		workerCfg.BatchSize = cfg.Compression.BatchSize
		workerCfg.CosineThreshold = cfg.Compression.CosineThreshold
		if cfg.Compression.EmbeddingModel != "" {
			workerCfg.EmbeddingModel = cfg.Compression.EmbeddingModel
		}

		compWorker := compression.NewWorker(database, embedClient, summarizer, workerCfg)

		// Wire billing tracker
		bt := billing.NewTracker(database)
		compWorker.SetBillingTracker(func(ctx context.Context, sessionID string, iteration int64, modelID, category string, promptTokens, completionTokens int64, costUSD float64) {
			bt.RecordBilling(ctx, sessionID, iteration, modelID, category, promptTokens, completionTokens, 0, 0, costUSD)
		})

		compWorker.Start(ctx)
		slog.Info("consensus: compression worker enabled",
			"model", workerCfg.EmbeddingModel,
			"interval", workerCfg.PollInterval,
			"threshold", workerCfg.CosineThreshold,
		)
	}

	// API Server (REST endpoints + SSE) — declared early so the quarantine service
	// can reference its EventBus. Constructed fully after HITL setup.
	var apiSrv *api.Server

	// Cognitive Firewall (Quarantine Scanner) — SPEC-005 §Cognitive Firewall, WI-004
	// Wire the quarantine service into both the API server and the webhook handler.
	quarantineSvc := quarantine.NewQuarantineService(database, func(sessionID, eventType string, eventData any) {
		if apiSrv != nil && apiSrv.EventBus() != nil {
			apiSrv.EventBus().PublishQuarantineEvent(sessionID, eventType, eventData)
		}
	})

	// Wire cognitive firewall scanner into webhook handler (WI-004)
	whStore := webhook.New(database)
	scannerAdapter := quarantine.NewWebhookScannerAdapter()
	whStore.SetQuarantineScanner(scannerAdapter)
	whStore.SetQuarantineInserter(quarantine.NewQuarantineInserter(quarantineSvc))
	// DF-CONSENSUS-46: a routed wake flips the target session to 'thinking';
	// without this signal the session waits for the next heartbeat tick
	// before any iteration is dispatched.
	whStore.SetWake(h.RequestWake)

	// Start Go-level event routing loop — polls pending events, matches rules,
	// wakes target sessions (SPEC-013 §5).
	go whStore.StartRoutingLoop(ctx, 5*time.Second)

	// HITL Manager — wire into server and start cron (SPEC-014 §5.3, sweep-017)
	hitlMgr := hitl.New(database)
	// APPROV-GATE-001: the HITL decision paths now WRITE tool outcomes, not
	// just session status. The rejection callback cancels the linked
	// tool_requests (status='failed' + tool_result is_error=1) so the agent
	// sees the refusal instead of resuming as if nothing happened; the
	// approve path re-queues the parked request (approved → pending → next
	// PollOnce claims it). Both helpers read the approval row's target_tool
	// and decision themselves, keyed by approvalID.
	hitlMgr.SetRejectionCallback(func(ctx context.Context, approvalID, sessionID, reviewerID, reviewNotes string) error {
		return harness.RejectToolRequestsForApproval(ctx, database, approvalID, sessionID, reviewNotes)
	})
	hitlMgr.SetApprovalCallback(func(ctx context.Context, approvalID, sessionID string) error {
		_, err := harness.ResumeApprovedToolRequestsByApproval(ctx, database, approvalID)
		return err
	})
	// Initialize the global HITL config from the YAML/env configuration
	// (CONFIG-INERT-1). Before this the startup write used
	// hitl.DefaultConfiguration() unconditionally, so the four hitl.* keys
	// were parsed and ignored. Idempotent — migration 008 also inserts
	// defaults, and the write runs at every start either way.
	if err := hitlMgr.SetConfiguration(ctx, hitlConfigurationFromConfig(cfg.HITL)); err != nil {
		slog.Warn("consensus: failed to init default HITL config", "error", err)
	}
	// Start expiry cron — every 5 minutes, expires stale pending approvals
	hitlMgr.StartExpiryCron(ctx, 5*time.Minute)
	slog.Info("consensus: HITL manager started", "expiry_interval", "5m")

	// API Server (REST endpoints + SSE)
	apiSrv = api.NewServer(api.ServerConfig{
		Addr:              addrString(cfg.Server),
		DB:                database,
		AdminDB:           adminDB,
		HITL:              hitlMgr,
		QuarantineService: quarantineSvc,
		AdminRate:         cfg.APIRate.AdminLimit,
		SessionRate:       cfg.APIRate.SessionLimit,
		ReadonlyRate:      cfg.APIRate.ReadonlyLimit,
		WebhookRate:       cfg.APIRate.WebhookLimit,
		// PERF-CONSENSUS-11 fire-on-message wake: the POST message handler
		// signals the heartbeat loop to dispatch the session immediately
		// instead of waiting up to one full tick. Non-blocking on the
		// harness side; duplicates are prevented by the inFlight guard.
		Wake: h.RequestWake,
		// DF-CONSENSUS-50: reject session creation with an actionable 400
		// when no LLM API key is configured, instead of letting the session
		// boot and fail opaquely at its first LLM dispatch. Same predicate
		// as ApplyStartupValidations' C-GAP-003 warning: empty or unexpanded
		// ${...} template means no key. Reports CONFIGURED (true = allow).
		RequireLLMKey: func() bool {
			return cfg.LLM.APIKey != "" && !strings.HasPrefix(cfg.LLM.APIKey, "${")
		},
		// DF-CONSENSUS-109: the resolved provider decides whether the
		// MISSING_LLM_CONFIG gate applies at all. provider=mock needs no
		// credential (the mock client is in-process; CONSENSUS_MOCK_LLM=1
		// is enforced when that client is built), so a keyless fresh user
		// in mock mode can create sessions.
		LLMProvider: cfg.LLM.Provider,
		// DF-CONSENSUS-076: report the operator-configured default model on
		// session creation — the same value the harness LLM client serves.
		// llmCfg.Model (not cfg.LLM.DefaultModel) so the compile-time
		// "gpt-4o" fallback at client-build time is reported too.
		DefaultModelID: llmCfg.Model,
	})

	// DF-CONSENSUS-56: the harness applies terminal status transitions by SQL
	// only (executor.go NextStatus apply + breaker/planning pauses); without a
	// publisher, SSE clients on GET /api/v1/events never observe the terminal
	// transition of a turn. internal/api depends (transitively) on the harness
	// package, so the publisher is injected as the harness-side EventPublisher
	// interface — *api.EventBus satisfies it implicitly. Set AFTER NewServer,
	// which owns the EventBus.
	h.EventPublisher = apiSrv.EventBus()

	// models.dev auto-sync (--auto-sync flag)
	if autoSyncInterval := os.Getenv("CONSENSUS_AUTO_SYNC"); autoSyncInterval != "" {
		dur, err := time.ParseDuration(autoSyncInterval)
		if err != nil {
			fmt.Fprintf(os.Stderr, "consensus: invalid --auto-sync duration %q: %v\n", autoSyncInterval, err)
		} else {
			modelSyncer := modelsync.New(database)
			go modelSyncer.AutoSyncLoop(ctx, dur)
			apiSrv.Service().Sessions.SetModelSyncer(modelSyncer)
			slog.Info("consensus: models.dev auto-sync enabled", "interval", dur)
		}
	}

	// Wire real-time event streams based on backend type (SPEC-015 §4).
	// Postgres: LISTEN/NOTIFY triggers → NotificationListener → EventBus.
	// SQLite: polling goroutine → EventBus.
	switch database.Backend() {
	case db.BackendPostgres:
		// Postgres: Use NotificationListener with dedicated connection for LISTEN/NOTIFY.
		// The NotificationListener subscribes to session_events and approval_events
		// channels and forwards parsed notifications to the EventBus.
		if pgDB, ok := database.(*postgres.DB); ok {
			listener := postgres.NewNotificationListener(pgDB.Pool())
			listener.AddChannel("session_events")
			listener.AddChannel("approval_events")
			listener.SetHandler(func(n postgres.Notification) {
				handler := api.PostgresNotificationHandler(apiSrv.EventBus())
				handler(n.Channel, n.Payload)
			})
			if err := listener.Start(); err != nil {
				slog.Warn("consensus: postgres event listener failed to start", "error", err)
			} else {
				slog.Info("consensus: postgres LISTEN/NOTIFY event bridge started")
				// Clean up listener on shutdown
				go func() {
					<-ctx.Done()
					listener.Stop()
				}()
			}
		}
	case db.BackendSQLite:
		// SQLite: Start polling goroutine that checks audit_logs and approval_requests.
		// Wrap database.Query to convert []db.Row to []map[string]any for the poller.
		queryFn := func(ctx interface{}, query string, args ...any) ([]map[string]any, error) {
			rows, err := database.Query(context.Background(), query, args...)
			if err != nil {
				return nil, err
			}
			result := make([]map[string]any, len(rows))
			for i, row := range rows {
				result[i] = map[string]any(row)
			}
			return result, nil
		}
		stopPoller := api.StartSQliteEventPoller(ctx, apiSrv.EventBus(), queryFn)
		slog.Info("consensus: SQLite event polling started")
		_ = stopPoller // kept for future explicit stop if needed
	}

	// Build an EventBus bridge for the shim to use for SSE streaming.
	// This wraps the API server's EventBus so the shim gets real-time events
	// without importing the api package directly.
	shimEvents := &shimEventBridge{srv: apiSrv}

	// MCP Server (tools, resources, prompts via JSON-RPC over SSE)
	mcpSrv := mcp.NewServer(database)

	// Combined handler tree: API handles /api/..., MCP handles /mcp/...
	// chi.Router provides both ServeHTTP and Handle methods for sub-path mounting.
	// Note: chi v5's "/mcp/*" wildcard matches subpaths but not the bare
	// "/mcp" path, so both registrations are required. The inner mux registers
	// absolute paths (/mcp/sse, /mcp/message), so no StripPrefix wrapper is used
	// here (C-GAP-005).
	apiMux := apiSrv.Handler().(chi.Router)
	apiMux.Handle("/mcp/*", mcpSrv.Handler())
	apiMux.Handle("/mcp", mcpSrv.Handler())

	// Webhook ingestion endpoint (SPEC-013 §4)
	// Mount the source-bearing subtree — no API key required (HMAC signature verification instead).
	apiMux.Handle("/webhooks/*", whStore)

	// Web Admin UI (SPEC-016 §12) — dark-themed dashboard for sessions, memory, health.
	// Served at /ui/ — the UI proxies API calls through its own /api/ path.
	// QA-CONSENSUS-29: the mount uses the /* wildcard (chi matches a bare
	// "/ui/" pattern only exactly, so /ui/dashboard previously fell through
	// to NotFound), bare /ui redirects to /ui/, and the UI's own links are
	// prefix-relative so navigation never leaves the /ui prefix. The wiring
	// lives in mountUI so tests exercise the production mount shape.
	webUI := web.NewServer("http://" + addrString(cfg.Server))
	mountUI(apiMux, webUI.Handler())

	// Chronicle Investigation Workbench (SPEC-026) — dark-theme operational
	// dashboard for AI-powered investigations. Served at /chronicle/.
	chronicleUI := chronicle.NewServer("http://" + addrString(cfg.Server))
	apiMux.Handle("/chronicle/*", http.StripPrefix("/chronicle", chronicleUI.Handler()))
	apiMux.Handle("/chronicle", http.RedirectHandler("/chronicle/", http.StatusMovedPermanently))

	// opencode Protocol Shim (SPEC-017) — translates opencode server protocol
	// into native Consensus API calls. Enabled by default.
	if cfg.Adapters.OpenCode.Enabled {
		shimService := opencode.NewServiceAdapter(apiSrv.Service())
		// BUG-013: raise the shim's synchronous message-response budget from
		// deployment config. Zero keeps the shim's compiled 90s default; the
		// CONSENSUS_MESSAGE_RESPONSE_TIMEOUT env var (read by the shim at
		// construction, docs/CONFIG.md §5.10) wins over this file value.
		shimSrv := opencode.NewServer(database, cfg.Adapters.OpenCode.AdminKey, shimEvents, shimService,
			opencode.WithMessageResponseTimeout(time.Duration(cfg.Adapters.OpenCode.MessageResponseTimeoutSec)*time.Second))
		// MCP-DIRECT-001: an MCP client that speaks to the shim's bare /mcp
		// mount (a URL guessable from the documented /mcp/sse route) must
		// reach the real MCP handler, not the shim's 501 stub.
		shimSrv.SetMCPHandler(mcpSrv.Handler())
		// Mount shim at root — it handles paths like /session, /config, /event, etc.
		// Use /* wildcards for sub-path routes (chi v5 trailing-slash prefix can be unreliable).
		for _, pattern := range opencode.MountPatterns {
			apiMux.Handle(pattern, shimSrv.Handler())
		}
		slog.Info("consensus: opencode shim enabled")
	}

	// OpenAI-compatible LLM transport pass-through (SPEC-018 §3 planned
	// surface, DF-CONSENSUS-39): POST /v1/chat/completions forwards to the
	// configured llm.base_url. The upstream opencode suite's fixture calls
	// its own fake LLM over this path; an out-of-process shim cannot
	// reproduce that ephemeral endpoint, so the shim's transport surface
	// must exist and pass bytes through untouched.
	for _, pattern := range llmcompat.MountPatterns {
		apiMux.Handle(pattern, llmcompat.NewPassThrough(cfg.LLM.BaseURL))
	}

	// H3 Protocol Shim — serves the get-h3 H3 protocol (health/process/result/
	// sessions/cancel) for Hermes h3-plugin clients. Enabled by default.
	// The ServiceAdapter bridges the synchronous H3 protocol onto Consensus's
	// asynchronous heartbeat agent loop.
	if cfg.Adapters.H3.Enabled {
		h3Srv := h3.NewServer(database, h3.NewServiceAdapter(apiSrv.Service(), database))
		for _, pattern := range h3.MountPatterns {
			apiMux.Handle(pattern, h3Srv.Handler())
		}
		slog.Info("consensus: H3 shim enabled")
	}

	backend, _ := db.DetectBackend(cfg.Database.URL)
	slog.Info("consensus: starting", "addr", addrString(cfg.Server), "backend", backend)

	// Start API server (which now serves both API and MCP routes)
	// Use StartContext so SIGTERM/SIGINT triggers a graceful drain
	// (5s grace for in-flight requests) instead of killing them.
	go func() {
		if err := apiSrv.StartContext(ctx); err != nil {
			// Normal shutdown path: Shutdown() makes ListenAndServe return
			// ErrServerClosed — not a failure, exit 0 as before.
			if errors.Is(err, http.ErrServerClosed) {
				return
			}
			fmt.Fprintf(os.Stderr, "consensus: %v\n", err)
			// C-GAP-038: a server-start failure must exit non-zero (it
			// previously printed and exited 0), and when the port is
			// occupied the error should be actionable. This fallback also
			// covers the race where an occupant appears between the
			// pre-flight probe and the bind.
			if errors.Is(err, syscall.EADDRINUSE) {
				if res := cli.ProbePort(cfg.Server.Hostname, cfg.Server.Port); res.Occupied {
					fmt.Fprintln(os.Stderr, res.Diagnostic())
				}
			}
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("consensus: shutting down")
}

// runMCPStdio starts the MCP server in stdio transport mode.
// Reads JSON-RPC 2.0 from stdin, writes responses to stdout.
// Logs go to stderr.
// axiom:trace work_item=WI-015 spec=specs/015-api-and-mcp.md plan=phase-5/task-5-1/step-5-1-1 impl=cmd/consensus/main.go
func runMCPStdio() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	// CONFIG-INERT-1: the stdio transport honours the same logging.level /
	// logging.format handler as serve. Logs stay on stderr; stdout is the
	// JSON-RPC channel.
	slog.SetDefault(slog.New(cfg.Logging.SlogHandler(os.Stderr)))

	database, err := dbdriver.Open(ctx, cfg.Database)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = database.Close() }()

	// Admin DB bypasses RLS for migrations + bootstrap (table owner, not agent_role)
	adminDB := dbdriver.AdminDB(database)

	// Auto-migrate schema on startup (SPEC-009 §6)
	migrator := migrate.New(adminDB)
	migrated, err := migrator.AutoMigrate(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
	if migrated {
		slog.Info("consensus: schema migrations applied")
	}

	// Ensure bootstrap admin key exists
	adminKey, err := bootstrap.EnsureFirstAdminKey(ctx, adminDB, bootstrap.GetBootstrapKeyTTL())
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap: %v\n", err)
		os.Exit(1)
	}
	// Print admin key info to stderr (not stdout — MCP client reads stdout)
	for _, line := range bootstrap.FormatResult(adminKey) {
		slog.Info("bootstrap", "info", line)
	}

	// Create MCP server and start stdio transport
	mcpSrv := mcp.NewServer(database)
	// DOGFOOD-106: honor the process-configured API key. mcp_stdio.go
	// forwards the resolved --api-key / CONSENSUS_API_KEY / config-file
	// value into CONSENSUS_API_KEY; the stdio transport injects it into
	// the initialize handshake so the documented invocation
	// (`consensus mcp-stdio --api-key cs_ak_...`) authenticates.
	if key := os.Getenv("CONSENSUS_API_KEY"); key != "" {
		mcpSrv.SetAPIKey(key)
	}
	slog.Info("consensus: starting MCP stdio transport")

	if err := mcpSrv.ServeStdio(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "consensus: mcp stdio: %v\n", err)
		os.Exit(1)
	}

	slog.Info("consensus: MCP stdio transport shut down")
}

// runMigrate runs database migrations directly against a database (specified by --db-url).
// This enables offline migration without a running server (CS-GAP-014).
// axiom:trace work_item=WI-010 spec=specs/016-cli-interface.md impl=cmd/consensus/main.go
func runMigrate(action string, dbURL string) error {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if dbURL != "" {
		cfg.Database.URL = dbURL
	}

	database, err := dbdriver.Open(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer func() { _ = database.Close() }()

	adminDB := dbdriver.AdminDB(database)

	m := migrate.New(adminDB)

	switch action {
	case "up":
		if err := m.Bootstrap(ctx); err != nil {
			return fmt.Errorf("migrate bootstrap: %w", err)
		}
		if err := m.LoadMigrations(); err != nil {
			return fmt.Errorf("migrate load: %w", err)
		}
		applied, err := m.Up(ctx)
		if err != nil {
			return err
		}
		if len(applied) > 0 {
			fmt.Printf("Applied %d migration(s):\n", len(applied))
			for _, fn := range applied {
				fmt.Printf("  - %s\n", fn)
			}
		} else {
			fmt.Println("Schema is current — no pending migrations.")
		}

	case "down":
		result, err := m.Down(ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)

	case "status":
		if err := m.Bootstrap(ctx); err != nil {
			return fmt.Errorf("migrate bootstrap: %w", err)
		}
		if err := m.LoadMigrations(); err != nil {
			return fmt.Errorf("migrate load: %w", err)
		}
		state, err := m.GetState(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Schema version: %d\n", state.CurrentVersion)
		for _, checksum := range state.Checksums {
			fmt.Printf("  %03d: %s\n", checksum.Version, checksum.Status)
		}
		if len(state.AppliedMigrations) > 0 {
			fmt.Printf("Applied: %d\n", len(state.AppliedMigrations))
		}
		if len(state.PendingMigrations) > 0 {
			fmt.Printf("Pending: %d\n", len(state.PendingMigrations))
		}
		if state.DriftDetected {
			fmt.Printf("DRIFT DETECTED:\n%s\n", state.DriftDetails)
		}

	default:
		return fmt.Errorf("unknown migrate action: %s (expected up, down, or status)", action)
	}

	return nil
}

// runInit is the init command implementation (SPEC-016 §5.2).
func runInit(dbURL string) error {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if dbURL != "" {
		cfg.Database.URL = dbURL
	}

	database, err := dbdriver.Open(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer func() { _ = database.Close() }()

	migrated, err := migrate.New(database).AutoMigrate(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	result, err := bootstrap.EnsureFirstAdminKey(ctx, database, bootstrap.GetBootstrapKeyTTL())
	if err != nil {
		return err
	}

	fmt.Println("consensus: init")
	fmt.Printf("Database:      %s\n", cfg.Database.URL)
	if migrated {
		fmt.Println("Migrations:    applied")
	} else {
		fmt.Println("Migrations:    current")
	}
	// Bootstrap output: admin key uses consistent machine-parseable format (SPEC-016 §3).
	// axiom:trace work_item=bootstrap-output-stream-01 spec=specs/016-cli-interface.md impl=cmd/consensus/main.go
	// axiom:trace work_item=bootstrap-admin-key-policy-01 spec=specs/015-api-and-mcp.md#req-bootstrap-ttl-002 impl=cmd/consensus/main.go
	for _, line := range bootstrap.FormatResult(result) {
		fmt.Println(line)
	}
	if !result.Created {
		fmt.Println("Existing admin secrets cannot be recovered; create or rotate keys via the API if needed.")
	}
	fmt.Printf("Server URL:    http://%s\n", addrString(cfg.Server))
	fmt.Println("Config file:   ./consensus.yaml or ~/.consensus/config.yaml")
	// Bootstrap the .memory-bank/ agent-memory skeleton (C-GAP-013):
	// gitignored and absent on fresh checkouts, yet AGENTS.md requires it.
	// Idempotent — existing files are never overwritten.
	// axiom:trace work_item=c-gap-013 spec=specs/016-cli-interface.md impl=cmd/consensus/main.go
	if _, err := bootstrap.EnsureMemoryBank("."); err != nil {
		return err
	}
	fmt.Println("Memory bank:   ready")
	return nil
}

func addrString(sc config.ServerConfig) string {
	return fmt.Sprintf("%s:%d", sc.Hostname, sc.Port)
}

// hitlConfigurationFromConfig maps the YAML/env hitl section onto the
// configuration the HITL manager operates with (CONFIG-INERT-1).
//
// The four keys that exist in the config surface are taken from the resolved
// configuration; the two settings with no YAML key — require_approval_for_external_tools
// and notify_on_pause — keep the shipped defaults from hitl.DefaultConfiguration,
// so enabling the wiring changes nothing an operator did not set. A zero /
// absent numeric value keeps the shipped default rather than disabling the
// protection: max_consecutive-errors-style "0 means default" is the harness
// convention these values follow.
func hitlConfigurationFromConfig(c config.HITLConfig) hitl.Configuration {
	effective := hitl.DefaultConfiguration()
	effective.Scope = hitl.ScopeGlobal
	if c.AutoPauseOnErrorThreshold > 0 {
		effective.AutoPauseOnErrorThreshold = c.AutoPauseOnErrorThreshold
	}
	if c.ApprovalTimeoutMinutes > 0 {
		effective.ApprovalTimeoutMinutes = c.ApprovalTimeoutMinutes
	}
	// Booleans are unambiguous: the loader always resolves them (compiled
	// default true) so the resolved value is the operator's intent.
	effective.RequireApprovalForDestructive = c.RequireApprovalForDestructive
	effective.RequireApprovalForSchemaChanges = c.RequireApprovalForSchemaChanges
	return effective
}

// resolveLLMBaseURL returns the effective LLM provider base URL.
//
// Precedence is resolved once, in internal/config (applyEnvOverrides), so the
// ladder is identical for every caller:
//
//	CONSENSUS_LLM_BASE_URL > OPENROUTER_BASE_URL > config llm.base_url
//	> provider default (applied by the client factory when this is empty)
//
// This function must NOT re-read the environment. Doing so here is what made
// the config-file pin defeat both documented overrides: the config value was
// returned first, so the env lookups below it were dead code (DF-CONSENSUS-1).
func resolveLLMBaseURL(cfg config.Config) string {
	return cfg.LLM.BaseURL
}

// embeddingBaseURL returns the base URL for the OpenAI-compatible embedding
// and summarization endpoints (same host as the LLM provider), falling back to
// the provider default when no base URL is configured. Kept separate from
// resolveLLMBaseURL because the fallback must follow cfg.LLM.Provider — the
// LLM client factory applies that default internally, but the embedding client
// defaults to OpenAI regardless of provider.
func embeddingBaseURL(cfg config.Config) string {
	if v := resolveLLMBaseURL(cfg); v != "" {
		return v
	}
	if cfg.LLM.Provider == "openrouter" {
		return "https://openrouter.ai/api/v1"
	}
	return "https://api.openai.com/v1"
}

// shimEventBridge adapts the api.Server's EventBus to the opencode shim's
// EventBus interface, so the shim can receive and emit real-time events
// without importing the api package directly.
type shimEventBridge struct {
	srv *api.Server
}

func (b *shimEventBridge) Listen(sessionID string, listener opencode.EventListener) func() {
	if b.srv == nil || b.srv.EventBus() == nil {
		return func() {} // no-op
	}

	id, ch := b.srv.EventBus().Subscribe(sessionID)

	// Start a goroutine to forward events to the listener
	// EventListener signature: func(sessionID string, eventType string, data any)
	go func() {
		for event := range ch {
			listener(event.SessionID, event.Type, event.Data)
		}
	}()

	return func() {
		b.srv.EventBus().Unsubscribe(sessionID, id)
	}
}

func (b *shimEventBridge) Emit(sessionID string, eventType string, data any) {
	if b.srv == nil || b.srv.EventBus() == nil {
		return
	}
	b.srv.EventBus().Publish(sessionID, api.Event{
		SessionID: sessionID,
		Type:      eventType,
		Data:      data,
	})
}

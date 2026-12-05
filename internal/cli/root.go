// Root CLI command with global flags and subcommand registration.
//
// axiom:trace work_item=spec-016-hardening-01 spec=specs/016-cli-interface.md plan=phase-1/task-1/step-1 impl=internal/cli/root.go
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/wojons/consensus"
)

// Global CLI options, set by root command flags.
var (
	optServer string
	optAPIKey string
	optFormat string
	optQuiet  bool
	optConfig string
)

// defaultServerURL is the built-in default --server value (SPEC-016 §4).
// It lives in one place so the flag help, the fallback resolution and the
// PersistentPreRunE identity check cannot drift apart.
const defaultServerURL = "http://localhost:8090"

// version is the build version reported by `consensus --version`. It
// defaults to the repo-root VERSION file content (embedded at build time
// via the module-root package, see version.go) — the same version the
// /api/v1/health endpoint reports — and can be overridden at build time
// via -ldflags:
//
//	go build -ldflags "-X github.com/wojons/consensus/internal/cli.version=0.1.0" -o bin/consensus ./cmd/consensus
//
// (C-GAP-023: the version flag lets users confirm they are not running a
// stale binary. C-GAP-027: the default tracks the VERSION file, so the
// README stale-binary check works on a plain `go build`.)
//
// Release builds take the second path: cmd/consensus declares the goreleaser
// ldflags targets (main.version/commit/date) and adopts them here via
// SetBuildInfo before dispatch (RELEASE-CONSENSUS-1).
var version = consensus.Version

// buildCommit / buildDate hold the goreleaser stamps after SetBuildInfo
// adoption; empty until then, so unstamped builds print only the version.
var (
	buildCommit string
	buildDate   string
)

// Version returns the shared build version the version surfaces report
// (tests and the main-package adoption path read it; RELEASE-CONSENSUS-1).
func Version() string { return version }

// SetBuildInfo adopts release-build stamps into the shared version surface
// (RELEASE-CONSENSUS-1): `consensus --version` and `consensus version`
// report the stamped release string instead of the embedded VERSION-file
// default. (/api/v1/health reads the module-root consensus.Version and is
// intentionally untouched; for a release tag the two strings coincide.)
// The binary's main package
// calls it before command dispatch when the goreleaser ldflags landed.
// Each stamp is adopted only when non-default, so a partial stamp (or a
// stray call) never blanks an existing value.
func SetBuildInfo(ver, commit, date string) {
	if ver != "" && ver != "dev" {
		version = ver
	}
	if commit != "" && commit != "none" {
		buildCommit = commit
	}
	if date != "" && date != "unknown" {
		buildDate = date
	}
}

// NewRootCommand creates the root `consensus` command with all subcommands.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:     "consensus",
		Short:   "Consensus — database-native cognitive architecture for AI agents",
		Version: version,
		Long: `Consensus is a database-native cognitive architecture for AI agents.

The CLI is a management tool for the Consensus runtime. It handles
operational tasks: starting the server, managing sessions, reviewing
approvals, running migrations, and inspecting system state.`,
		SilenceUsage:  true,
		SilenceErrors: true,

		// UX-011 — Pre-flight server identity check. Catches the case where
		// a non-Consensus service (e.g., Dagger Engine) is squatting on the
		// default port 8090 by calling VerifyIdentity() before any subcommand
		// executes. Subcommands that don't need a running server (serve, init)
		// are skipped, and users who explicitly point --server at a custom URL
		// (or set CONSENSUS_SERVER) are trusted to know what they're doing.
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// DF-CONSENSUS-33: resolve the flag > env > config-file fallback
			// chain HERE, after flag parsing — pflag's bind calls reset the
			// opt vars to their defaults at construction time, so any value
			// pre-written before NewRootCommand() was silently dropped (an
			// exported CONSENSUS_API_KEY never reached the wire).
			if err := applyResolvedDefaults(cmd); err != nil {
				return err
			}

			// Skip for subcommands that don't need a running server: serve IS
			// the server, init is first-time setup, version is offline metadata.
			name := cmd.Name()
			switch name {
			case "serve", "init", "mcp-stdio", "completion", "help", "consensus", "version":
				return nil
			}
			// DOC-034: a non-empty --db-url means direct (offline) database
			// mode — the command never talks to a server, so verifying the
			// default server's identity here would kill e.g. `consensus
			// migrate run --db-url ...` with a bogus "cannot connect" error
			// before direct mode could run. (`migrate version` only worked
			// by accident: "version" is in the name skip-list above.)
			if directDBURL(cmd) != "" {
				return nil
			}
			// Skip when the user explicitly pointed at a non-default server.
			// Default URL + no env override = "user is using the implicit
			// localhost:8090", which is exactly the case we want to verify.
			if optServer != defaultServerURL || os.Getenv("CONSENSUS_SERVER") != "" {
				return nil
			}
			client := newClient()
			return client.VerifyIdentity()
		},
	}

	// Global flags (SPEC-016 §4). Defaults are neutral here: the effective
	// values come from resolveDefaults() in PersistentPreRunE AFTER parsing
	// (flag > env > config file) — binding a pre-resolved default into these
	// vars is what dropped the CONSENSUS_* env values before (DF-CONSENSUS-33).
	// The --server help still documents its default below.
	root.PersistentFlags().StringVar(&optServer, "server", "",
		"Consensus server base URL (env: CONSENSUS_SERVER, default: "+defaultServerURL+")")
	root.PersistentFlags().StringVar(&optAPIKey, "api-key", "",
		"API key for authentication (env: CONSENSUS_API_KEY)")
	root.PersistentFlags().StringVar(&optFormat, "format", "table",
		"Output format: table, json, yaml")
	root.PersistentFlags().BoolVar(&optQuiet, "quiet", false,
		"Suppress non-essential output")
	root.PersistentFlags().StringVar(&optConfig, "config", "",
		"Config file path (default: ./consensus.yaml or ~/.consensus/config.yaml)")

	// Register all command groups
	root.AddCommand(
		newServeCmd(),
		newInitCmd(),
		newMCPStdioCmd(),
		newSessionCmd(),
		newApproveCmd(),
		newRejectCmd(),
		newMigrateCmd(),
		newConfigCmd(),
		newModelsCmd(),
		newStatusCmd(),
		newMemoryCmd(),
		newToolCmd(),
		newSkillCmd(),
		newCompletionCmd(),
		newVersionCmd(),
	)

	return root
}

// cliConfig represents the CLI-relevant portion of the consensus config file.
type cliConfig struct {
	Server struct {
		URL    string `yaml:"url"`
		APIKey string `yaml:"api_key"`
	} `yaml:"server"`
}

// loadCLIConfig loads config from the priority chain: --config flag > ./consensus.yaml >
// ~/.consensus/config.yaml > /etc/consensus/config.yaml. Returns nil if no config found.
func loadCLIConfig() *cliConfig {
	homeDir, _ := os.UserHomeDir()
	configPath := resolveConfigPath(homeDir)
	if configPath == "" {
		return nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}

	var cfg cliConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	return &cfg
}

// resolveConfigPath returns the first existing config file from the priority chain.
func resolveConfigPath(homeDir string) string {
	candidates := []string{}

	// 1. Explicit --config flag takes highest priority
	if optConfig != "" {
		candidates = append(candidates, optConfig)
	}

	// 2. Project-level
	candidates = append(candidates, "consensus.yaml")

	// 3. User-level
	if homeDir != "" {
		candidates = append(candidates, filepath.Join(homeDir, ".consensus", "config.yaml"))
	}

	// 4. System-level (Linux only)
	candidates = append(candidates, filepath.Join("/etc", "consensus", "config.yaml"))

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// newFlagSetForResolution builds an empty pflag.FlagSet carrying the same
// string flags whose fallbacks we resolve (--server, --api-key), so
// resolveDefaults can read pflag's Changed() bookkeeping without a live
// command. Only Changed() matters here — defaults are neutral and unused.
func newFlagSetForResolution() *pflag.FlagSet {
	fs := pflag.NewFlagSet("resolution", pflag.ContinueOnError)
	fs.String("server", "", "")
	fs.String("api-key", "", "")
	return fs
}

// resolveDefaults applies the flag > env > config-file fallback chain for
// the --server and --api-key options and returns the effective values
// (DF-CONSENSUS-33).
//
// fs must be the root command's flag set AFTER parsing; a flag the user
// actually passed wins outright (Changed() is true). Anything the user left
// unset falls back to the CONSENSUS_* environment variable, then to the
// config file (cfg may be nil). The returned URL defaults to
// defaultServerURL when every source is empty.
func resolveDefaults(fs *pflag.FlagSet, cfg *cliConfig) (server, apiKey string) {
	serverFlag, _ := fs.GetString("server")
	apiKeyFlag, _ := fs.GetString("api-key")

	// Server: flag > env > config file > default.
	if fs.Changed("server") {
		server = serverFlag
	} else if v := os.Getenv("CONSENSUS_SERVER"); v != "" {
		server = v
	} else if cfg != nil && cfg.Server.URL != "" {
		server = cfg.Server.URL
	} else {
		server = defaultServerURL
	}

	// API key: flag > env > config file > empty.
	if fs.Changed("api-key") {
		apiKey = apiKeyFlag
	} else if v := os.Getenv("CONSENSUS_API_KEY"); v != "" {
		apiKey = v
	} else if cfg != nil && cfg.Server.APIKey != "" {
		apiKey = cfg.Server.APIKey
	}

	return server, apiKey
}

// applyResolvedDefaults resolves the post-parse fallback chain for the
// --server and --api-key globals into the opt vars (DF-CONSENSUS-33).
// Runs first in the root PersistentPreRunE so every subcommand — including
// the server-skipping ones — sees fully resolved values; the config file is
// read exactly once per execution.
func applyResolvedDefaults(cmd *cobra.Command) error {
	if cmd == nil || cmd.Root() == nil {
		return nil
	}
	// The root's flag set is the authoritative home of the persistent
	// --server/--api-key flags; their Changed() bits reflect the parse.
	optServer, optAPIKey = resolveDefaults(cmd.Root().Flags(), loadCLIConfig())
	return nil
}

// applyConfigOverrides resolves the config-file fallback for the --server and
// --api-key globals against the opt vars (kept under its historical name —
// unit tests call it directly; the Execute path uses applyResolvedDefaults
// instead, which performs the same adoption after flag parsing): a
// consensus.yaml value is adopted only where neither the flag nor the env
// var provided one.
func applyConfigOverrides() {
	cfg := loadCLIConfig()
	if cfg == nil {
		return
	}

	if optServer == "" && os.Getenv("CONSENSUS_SERVER") == "" && cfg.Server.URL != "" {
		optServer = cfg.Server.URL
	}
	if optAPIKey == "" && os.Getenv("CONSENSUS_API_KEY") == "" && cfg.Server.APIKey != "" {
		optAPIKey = cfg.Server.APIKey
	}
}

// Execute runs the root command and returns an exit code.
func Execute() int {
	cmd := NewRootCommand()
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "consensus: %v\n", err)
		return exitCode(err)
	}
	return 0
}

// newClient creates an API client from global flags.
func newClient() *Client {
	return NewClient(optServer, optAPIKey)
}

// newFormatter creates an output formatter from global flags.
func newFormatter() *Formatter {
	f := Format(string(optFormat))
	if f != FormatJSON && f != FormatYAML && f != FormatTable {
		fmt.Fprintf(os.Stderr, "consensus: unknown format %q, falling back to table\n", optFormat)
		f = FormatTable
	}
	return NewFormatter(os.Stdout, f, optQuiet)
}

// exitCode maps errors to SPEC-016 §8 exit codes.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	msg := err.Error()

	switch {
	case strings.Contains(msg, "connection refused"), strings.Contains(msg, "no such host"),
		strings.Contains(msg, "i/o timeout"), strings.Contains(msg, "server unreachable"):
		return 3
	case strings.Contains(msg, "UNAUTHENTICATED"), strings.Contains(msg, "invalid or expired"):
		return 4
	case strings.Contains(msg, "NOT_FOUND"), strings.Contains(msg, "not found"):
		return 5
	case strings.Contains(msg, "CONFLICT"), strings.Contains(msg, "SESSION_PAUSED"):
		return 6
	case strings.Contains(msg, "RATE_LIMITED"):
		return 7
	case strings.Contains(msg, "unknown"), strings.Contains(msg, "invalid"),
		strings.Contains(msg, "required"), strings.Contains(msg, "missing"),
		strings.Contains(msg, "accepts"), strings.Contains(msg, "unsupported"):
		return 2
	default:
		return 1
	}
}

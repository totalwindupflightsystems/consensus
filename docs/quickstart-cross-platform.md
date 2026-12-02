# Cross-Platform Quickstart Guide

This guide covers Consensus setup on **Linux**, **macOS**, and **Windows (WSL2)**. Each platform has its own gotchas — read the section matching your OS.

---

## Quick Reference

| Platform | Docker (GHCR access required) | Go Binary | Primary Gotcha |
|----------|-------------------------------|-----------|----------------|
| Linux | Authenticated `docker run` | `git clone` + `go build` | Port 8090 conflicts, `init` reports wrong port |
| macOS | Authenticated Docker Desktop | `git clone` + Homebrew Go | Docker resource limits, Apple Silicon architecture |
| Windows | Authenticated Docker Desktop (WSL2) | Git + Go in WSL2 | WSL2 networking, Firewall blocks, line endings |

---

## Prerequisites (All Platforms)

Before you start:

1. **API Key**: You need a [DeepSeek API key](https://platform.deepseek.com/api_keys) (or OpenRouter key)
2. **Go 1.26+** for the recommended source build (the README's
   "Installing Go 1.26 on a bare Debian/Ubuntu agent" section has the exact
   commands; go.mod targets `go 1.26.0` / toolchain `go1.26.11`)
3. **Git** and **~50 MB** for the binary + sources
4. **Docker** is optional, but the GHCR image currently requires authenticated package access

---

## Option 1: Build from the public repository (Recommended)

This is the working fresh-user path on Linux, macOS, and WSL2. The repository
is anonymously cloneable, and its shipped config explicitly pins
`database.max_open_conns: 10` (raised from 5, which saturated under
concurrent load):

```bash
git clone https://github.com/totalwindupflightsystems/consensus.git
cd consensus
export DEEPSEEK_API_KEY="sk-..."
go build -o bin/consensus ./cmd/consensus/
./bin/consensus init --config consensus.yaml
./bin/consensus serve --config consensus.yaml
```

**Measured cold-start reference:** on the 8-core bunker-mvp agent
`dogfood-cons-1016`, a shallow `git clone --depth 1` took 3m40s, the
`go build -o bin/consensus ./cmd/consensus/` step took 1m36s, and `init`
took ~1s. Clone to healthy server took ~5m20s. These are observations, not
a guarantee; the documented clone command above is not the shallow clone used
for that measurement.

A system Go older than the module toolchain can bootstrap the build when
automatic toolchain downloads are enabled and available. In that run, system
Go 1.22.2 automatically downloaded go1.26.5 without intervention. That was
the toolchain used for the measurement, not the current pin: go.mod now pins
go1.26.11.

Save the one-time admin key printed by `init`. In a second terminal:

```bash
curl http://localhost:8090/api/v1/health
# → {"status":"ok",...}
```

The config-file path is recommended because the pool limit is explicit and
reviewable. An environment-only launch now relies on the safe default pool of
8 connections, so it is supported when a separate config file is inconvenient:

```bash
CONSENSUS_DB_URL="sqlite:///tmp/consensus.db" ./bin/consensus init
CONSENSUS_DB_URL="sqlite:///tmp/consensus.db" CONSENSUS_PORT=8124 \
  ./bin/consensus serve
```

---

## Option 2: Docker (Currently Requires Registry Access)

CI publishes `ghcr.io/totalwindupflightsystems/consensus:latest` — the image
path follows the repository, which lives at
`github.com/totalwindupflightsystems/consensus`. Anonymous GHCR pulls of it
currently return HTTP 401, so prefer the source build above. If your GitHub
account already has package access, log in first — username is your GitHub
username, password is a personal access token (PAT) with the `read:packages`
scope:

```bash
docker login ghcr.io
```

### Step 1: Pull the image

```bash
docker pull ghcr.io/totalwindupflightsystems/consensus:latest
```

> ⚠️ **Gotcha:** First pull downloads ~300 MB. On slow connections this can take several minutes. You'll see progress bars — wait for them to complete.

### Step 2: Run

```bash
docker run -d \
  --name consensus \
  -p 8090:8090 \
  -v consensus-data:/home/consensus/data \
  -e DEEPSEEK_API_KEY="$DEEPSEEK_API_KEY" \
  ghcr.io/totalwindupflightsystems/consensus:latest
```

### Step 3: Verify

```bash
curl http://localhost:8090/api/v1/health
# → {"status":"ok","version":"0.1.0","uptime_seconds":7,"api_latency_ms":0,
#    "db_latency_ms":0.128,"llm_latency_ms":0,"error_rate_pct":0,
#    "db_backend":"sqlite","db_path":".../dev.db","db_size_mb":0.45,
#    "db_tables":37,"db_migrations":22,"schema_version":23,
#    "active_connections":{...},"system_log":[]}
```

### Step 4: Open Chronicle

```bash
# macOS
open http://localhost:8090/chronicle/

# Linux (with desktop)
xdg-open http://localhost:8090/chronicle/

# Windows (WSL2)
/mnt/c/Windows/System32/cmd.exe /c start http://localhost:8090/chronicle/
```

---

## Platform-Specific Docker Gotchas

### Linux

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **Port 8090 already in use** | `docker: port is already allocated` | Use `CONSENSUS_PORT=8095`: `docker run -e CONSENSUS_PORT=8095 -p 8095:8095 ...` |
| **Docker daemon not running** | `Cannot connect to the Docker daemon` | `sudo systemctl start docker` (systemd), or `sudo service docker start` (SysVinit) |
| **`$DEEPSEEK_API_KEY` empty** | Container starts but API calls fail | `export DEEPSEEK_API_KEY="sk-..."` before the docker run command |
| **DNS resolution in container** | `lookup api.deepseek.com: no such host` | Check `/etc/docker/daemon.json` DNS settings; try `--dns 8.8.8.8` |
| **SELinux blocking volume mount** | Permission denied on `/home/consensus/data` | Add `:Z` suffix to volume: `-v consensus-data:/home/consensus/data:Z` |
| **snap-installed Docker** | Path differences | Use full path `/snap/bin/docker` or add to PATH |

### macOS

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **Docker Desktop not running** | `docker: Cannot connect` | Start Docker Desktop from Applications |
| **Resource starvation** | Container exits or is slow | Docker Desktop → Settings → Resources: allocate ≥4 GB RAM and ≥2 CPUs |
| **Apple Silicon (M1/M2/M3/M4)** | Image platform mismatch warning | Image is multi-arch (amd64/arm64) — warning is cosmetic, runs fine |
| **`docker-credential-desktop` not found** | `error getting credentials` | Reinstall Docker Desktop or run `docker login ghcr.io` explicitly |
| **macOS firewall blocking** | `curl: (7) Failed to connect` | System Settings → Network → Firewall → allow Docker |
| **File sharing permissions** | Volume mount fails | Docker Desktop → Settings → Resources → File Sharing → add `/Users` |

### Windows (WSL2)

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **WSL2 not installed** | `wsl: command not found` | `wsl --install` from PowerShell (Admin), reboot |
| **Docker Desktop WSL2 integration disabled** | `docker: command not found` in WSL | Docker Desktop → Settings → Resources → WSL Integration → enable for your distro |
| **Windows Firewall blocks port** | Browser can't reach `localhost:8090` | Allow port 8090 in Windows Defender Firewall: `netsh advfirewall firewall add rule name="Consensus" dir=in action=allow protocol=TCP localport=8090` |
| **`curl` not installed in WSL** | `curl: command not found` | `sudo apt install curl -y` (Ubuntu/Debian) |
| **Line endings (CRLF)** | `env: '\r': No such file or directory` when sourcing env files | Use `dos2unix` or configure git: `git config --global core.autocrlf input` |
| **WSL2 IP changes on reboot** | Docker port forwarding breaks | Use `localhost` (not WSL2 IP). Docker Desktop auto-forwards. |
| **Docker volume persistence across WSL restarts** | Data lost after `wsl --shutdown` | Docker volumes persist — data is safe. Only `tmpfs` data is lost. |

---

## Installing Go (if needed)

go.mod targets `go 1.26.0` (toolchain `go1.26.11`). Install Go, then return to
[Option 1](#option-1-build-from-the-public-repository-recommended)
for the clone, build, config-file init, and serve commands.

> **Debian/Ubuntu: do not rely on `apt install golang-go` alone.** The distro
> package may be years older than 1.26. An older Go can bootstrap the pinned
> toolchain when automatic downloads work; otherwise use the upstream tarball
> (the README's "Installing Go
> 1.26 on a bare Debian/Ubuntu agent" section):

```bash
# Linux (Debian/Ubuntu — upstream tarball; on arm64 swap amd64 → arm64)
curl -fLO https://go.dev/dl/go1.26.5.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.26.5.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile && source ~/.profile

# macOS
brew install go

# Windows (WSL2): same tarball steps as Debian/Ubuntu above
```

Verify: `go version` should show Go 1.26.x; an older supported bootstrap Go
can auto-download the currently pinned `go1.26.11` toolchain on first build.

---

## Platform-Specific Go Binary Gotchas

### Linux

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **Port 8090 occupied** | `serve` prints an actionable diagnostic naming the occupant class and the `CONSENSUS_PORT`/`--port` override (instead of a bare `bind: address already in use`) | `CONSENSUS_PORT=8095 ./bin/consensus serve` |
| **Non-Consensus service on port 8090** | `curl` returns 404 or unexpected response | Verify with `ss -tlnp \| grep 8090`. Use `CONSENSUS_PORT` to pick a different port. |
| **Missing C compiler for SQLite** | `go build` fails with CGO errors | `CGO_ENABLED=0 go build ...` uses pure-Go SQLite driver |
| **Go not in PATH** | `go: command not found` | Add `export PATH=$PATH:/usr/local/go/bin` to `~/.bashrc` |
| **Old Go version** | `go: go.mod requires go >= 1.23` | Update: `sudo apt install golang-1.23` or use `snap refresh go --channel=1.23/stable` |

### macOS

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **Xcode Command Line Tools missing** | `xcrun: error: invalid active developer path` | `xcode-select --install` |
| **Homebrew Go vs official Go** | Version mismatch | Prefer `brew install go` — it auto-updates |
| **Gatekeeper blocks binary** | `"consensus" cannot be opened because the developer cannot be verified` | `xattr -d com.apple.quarantine bin/consensus` |
| **Apple Silicon arch mismatch** | Built for arm64, running on amd64 | `GOARCH=amd64 go build` for Intel Macs |

### Windows (WSL2)

| Gotcha | Symptom | Fix |
|--------|---------|-----|
| **Git not installed in WSL** | `git: command not found` | `sudo apt install git -y` |
| **Repo cloned to Windows filesystem** | `go build` fails with permission errors | Clone inside WSL filesystem (`/home/<user>/`, NOT `/mnt/c/`) |
| **WSL2 clock drift** | TLS certificate errors on `go build` | `sudo hwclock -s` to sync clock |
| **File permission issues** | `init` can't create files | `chmod -R u+w .` in the consensus directory |

---

## Post-Setup: First Steps

Once Consensus is running:

1. **Health check**: `curl http://localhost:8090/api/v1/health`
2. **Chronicle UI**: Open `http://localhost:8090/chronicle/` in your browser
3. **Create a session**: Use the Chronicle UI or the API
4. **Run the demo** (Go binary only):
   ```bash
   DEEPSEEK_API_KEY=$DEEPSEEK_API_KEY go test -v -run TestDemo -timeout 300s ./demo/
   ```

---

## Troubleshooting Matrix

| Symptom | Most Likely Cause | Check |
|---------|------------------|-------|
| `connection refused` | Server not running | `docker ps` or `ps aux | grep consensus` |
| `404 Not Found` on `/api/v1/health` | Wrong port or non-Consensus service on 8090 | `ss -tlnp \| grep 8090` |
| `401 Unauthorized` on protected API routes | Missing or wrong Consensus API key | Send the key printed by `init` as `Authorization: Bearer $CONSENSUS_API_KEY` |
| `500 Internal Server Error` | Database migration failed | Check logs: `docker logs consensus` or `journalctl -u consensus` |
| Chronicle page blank | Static assets not served | Check browser console for 404s on CSS/JS files |
| Docker exits immediately | `DEEPSEEK_API_KEY` not set | Container requires the env var — check `docker logs consensus` |

---

## Environment Variable Quick Reference

| Variable | Required | Default | Notes |
|----------|----------|---------|-------|
| `DEEPSEEK_API_KEY` | Yes | — | Starts with `sk-`. Get from platform.deepseek.com |
| `OPENROUTER_API_KEY` | No | — | Alternative: use OpenRouter instead of DeepSeek direct |
| `LM_STUDIO_BASE_URL` | No | unset (fallback disabled) | Optional OpenAI-compatible LM Studio fallback; see [LM Studio fallback routing](#lm-studio-fallback-routing) |
| `CONSENSUS_PORT` | No | `8090` | Change if port 8090 is occupied |
| `CONSENSUS_DB_URL` | No | `sqlite://...` | PostgreSQL: `postgres://user:pass@host/db?sslmode=require` |
| `CONSENSUS_API_KEY` | No | — | **Not an LLM key**: rank 1 of the `llm.api_key` ladder, so it shadows `DEEPSEEK_API_KEY` and a `cs_ak_...` value 401s. Leave unset on the server; use it in CLI/curl clients only |
| `CONSENSUS_AUTO_SYNC` | No | — | Auto-refresh model registry (e.g., `24h`) |

### LM Studio fallback routing

`LM_STUDIO_BASE_URL` configures a secondary, OpenAI-compatible endpoint for
LLM calls. It does not override the primary provider or endpoint:
`CONSENSUS_LLM_PROVIDER` still selects the primary client, while the primary
base URL follows `CONSENSUS_LLM_BASE_URL` → `OPENROUTER_BASE_URL` →
`llm.base_url` in `consensus.yaml` → the selected provider's default. The LM
Studio URL is independent of that precedence chain and is used only after a
retryable network or HTTP 5xx failure exhausts the initial primary request and
three retries. Non-retryable failures, such as authentication errors, return
immediately without using the fallback.

Point the variable at LM Studio's OpenAI-compatible `/v1` base URL; Consensus
appends `/chat/completions`:

```bash
export LM_STUDIO_BASE_URL="http://localhost:1234/v1"
./bin/consensus serve --config consensus.yaml
```

The configured primary model name is also sent to LM Studio, so the local
server must expose a compatible model identifier. When the variable is unset
or empty, fallback is disabled: primary routing is unchanged and Consensus
returns the exhausted primary-provider error.

---

> **Verified on:** Linux (Ubuntu 24.04, Go 1.26.5, Docker 29.1.3) — 2026-07-22
> **Needs verification:** macOS, Windows (WSL2) — these sections are based on known platform behaviors; report any issues via GitHub Issues.

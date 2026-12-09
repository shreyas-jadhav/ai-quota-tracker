# Contributing to `ai-quota-tracker` (`aiq`)

Thanks for helping developers track live coding agent quotas without guesswork!

## Architecture Guardrails

1. **Live Extraction Only (No Stale Log Heuristics):**
   Every adapter in `internal/adapters/` must extract live quota/availability directly from the tool's official quota endpoint or documented CLI commands (`/usage`, `/status`, `models`), with optional 1-token on-demand probes (`ProbeModel`) for unmetered free tiers.
2. **Three Unified Statuses Only:**
   Every model and tool maps strictly to `AVAILABLE`, `EXHAUSTED`, or `NOT_LOGGED_IN` (`internal/core/types.go`).
3. **100% Decoupled UI Layer:**
   UIs (`internal/tui`, `apps/macos-menubar`, future Web/Mobile clients) must talk solely to the daemon's `/api/v1` REST + SSE contract (`api/openapi.yaml`) and never import `internal/adapters` or `internal/store`.

## Adding a New Coding Agent Adapter

1. Create `internal/adapters/<tool>.go` implementing the `Adapter` interface (`ID`, `Name`, `Binary`, `FetchLive`, `ProbeModel`).
2. Register your adapter in `DefaultAdapters()` in `internal/adapters/adapter.go`.
3. Add its install/login command and free-tier details to `KnownCodingTools()` in `internal/core/tips.go`.
4. Add unit tests for its output/JSON parser and run:
   ```bash
   CGO_ENABLED=0 go test -v ./...
   ```

## Building & Testing Locally

```bash
make test
make build
./aiq status --live
```

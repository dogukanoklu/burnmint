# AGENTS.md — burnmint

## 1. Purpose & Scope
`burnmint` is a local-first, zero-telemetry CLI and visual report generator for AI coding assistant usage logs.
It is a single-binary Go application following Effective Go conventions.

Core capabilities:
- Terminal usage tables, rolling windows, tool breakdowns, and live `+delta` watch stream (`watch`).
- Shareable, Spotify Wrapped–style visual summary cards (`wrapped`).
- Optional self-contained local HTML dashboard (`dashboard`) embedded via `//go:embed`.

**Provider-agnostic rule:** Never couple core analytics, pricing, rendering, or CLI routing to Claude Code's `.jsonl` format. Every AI coding tool lives behind an isolated adapter under `internal/provider/` and emits normalized domain types.

## 2. Go Standards & Tooling
- **Language & Style:** Target `go 1.26` and follow *Effective Go* strictly (clear naming, small cohesive packages, explicit error handling with context wrapping via `%w`, no unnecessary abstractions or premature interfaces).
- **Formatting & Static Checks:** Before finalizing any Go changes, run:
  - `gofmt -w .` (or `goimports -w .`)
  - `go vet ./...`
  - `go test ./...`
  - `golangci-lint run` (if installed in the environment)
- **Zero-dependency bias:** Prefer Go standard library (`encoding/json`, `bufio`, `flag` or minimal CLI routing, `embed`, `net/http`, `text/csv`, `time`). Add third-party packages only with a clear, justified need.
- **Code language:** Write all Go identifiers, comments, logs, error messages, and CLI help text in English.

## 3. Target Architecture
```text
burnmint/
├── cmd/burnmint/main.go          # CLI flag parsing, subcommand routing, exit codes
├── internal/
│   ├── model/                    # Normalized structs (Session, Turn, Usage, ToolCall)
│   ├── provider/                 # Provider interface + registry
│   │   ├── claude/               # ~/.claude/projects/**/*.jsonl adapter
│   │   ├── codex/                # Future adapter
│   │   ├── gemini/               # Future adapter
│   │   └── cursor/               # Future adapter
│   ├── pricing/                  # Embedded default rates + --prices JSON override
│   ├── analytics/                # Aggregations, cache hit/savings, rolling windows, bloat
│   ├── persona/                  # Deterministic Wrapped badges/archetypes
│   ├── render/
│   │   ├── term/                 # ANSI tables, ASCII bars, live +delta watch output
│   │   ├── export/               # JSON and CSV writers
│   │   └── web/                  # //go:embed HTML/SVG dashboard & wrapped templates
│   └── watch/                    # Polling loop with (mtime, size) signature cache
├── configs/
│   └── pricing.example.json
├── testdata/                     # Anonymized .jsonl fixtures for unit tests
└── AGENTS.md
```

## 4. Normalized Data Contract
Every provider adapter must map raw logs into these structs before handing data to `internal/analytics`:

- `Usage`: `InputTokens`, `OutputTokens`, `CacheWriteTokens` (all cache writes), `CacheWrite1hTokens` (the 1h-lifetime part of `CacheWriteTokens`), `CacheReadTokens` (`int64`)
- `Turn`: `Timestamp` (UTC `time.Time`), `Model`, `Usage`, `ToolNames []string`, `IsCompaction bool`
- `Session`: `ID`, `Provider`, `Project`, `StartedAt`, `LastActiveAt`, `Turns`, `PeakContext`, `Over150k`, `Over200k`, `Compactions`, `Usage`, `ByModel`, `ToolCounts`

Rules:
- Deduplicate repeated message/request IDs inside each adapter.
- Skip malformed or truncated JSON lines gracefully without aborting the file scan.
- Store all timestamps in UTC internally; convert to local time only at render time.
- Never silently report `$0.00` for unpriced models; mark cost as partial or `n/a`.

## 5. Provider Interface
```go
type ParseOptions struct {
    Since       time.Time
    ModelFilter string
}

type Provider interface {
    Name() string
    DiscoverFiles(projectOnly bool) ([]string, error)
    ParseFile(path string, opts ParseOptions) (model.Session, error)
}
```
Adding a new tool requires only:
1. Implementing `Provider` under `internal/provider/<name>/`.
2. Registering it in `provider.Registry()`.
3. Adding default rates in `internal/pricing/` if needed.

## 6. Design System (`burnmint` Visual Identity)
Applies to `wrapped` cards and the embedded `dashboard` HTML/SVG templates:
- **Palette:**
  - Background: `#0a0a0b` / `#0F0F12` (matte dark)
  - Borders: crisp 1px grid lines (`#1f2421`)
  - Primary mint accent: `#4ADE80` / `#2D4E2F`
  - Warning / cost accent: `#FBBF24` (amber)
  - Muted secondary text: `#9CA3AF`
- **Aesthetic:** Clean, dense, engineering-focused layout. Minimal decoration, sharp alignment, zero generic marketing filler.
- **Wrapped Card Hierarchy:**
  1. Period + active provider badge(s) (e.g., `2026 WRAPPED · CLAUDE`)
  2. Hero metric: total tokens burned & API equivalent cost
  3. Cache efficiency callout: hit `%` + money saved
  4. Top model, top tool, peak context, total turns / longest session
  5. Single-line deterministic persona badge

## 7. Wrapped Persona Rules
Keep badge assignment deterministic in `internal/persona/`:
- `Cache Alchemist` — overall cache hit >= 90%
- `Context Hoarder` — >= 25% of turns exceed 200k context
- `Midnight Compiler` — peak activity between 00:00 and 05:00 local time
- `Tool Maestro` — top tool accounts for >= 35% of total calls
- `Sprint Burner` — single-day spend exceeds 40% of period total

## 8. CLI & Operational Constraints
- Subcommands:
  - `latest`, `sessions`, `projects`, `tools`, `window`, `today`, `week`, `all`, `watch`
  - New: `wrapped`, `dashboard`
- Flags: `-p/--project`, `-s/--session`, `-n/--limit`, `--sort {date,cost,tokens}`, `--since YYYY-MM-DD`, `--model`, `--hours`, `-i/--interval`, `--alert-cost`, `--alert-ctx`, `--prices`, `--json`, `--csv`, `--no-color`.
- **Performance:** In `watch` mode, compare `(modTime, size)` before re-parsing files; emit only single-line `+delta` updates when counts change.
- **Terminal hygiene:** Strip ANSI codes automatically when `NO_COLOR` is set, when `--json`/`--csv` is active, or when stdout is not a TTY.
- **Privacy:** Local-only execution. No network requests, no telemetry, no external uploads.

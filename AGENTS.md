# AGENTS.md — burnmint

## 1. Purpose & Scope
`burnmint` is a local-first, zero-telemetry CLI and visual report generator for AI coding assistant usage logs.
It is a single-binary Go application following Effective Go conventions.

Core capabilities:
- Terminal usage tables, rolling windows, tool breakdowns, and live `+delta` watch stream (`watch`).
- Shareable, Spotify Wrapped–style set of cards (`mintmark`) as PNG, JPEG, GIF, or SVG, with an optional HTML gallery.
- Self-contained static HTML report (`report`) built from templates embedded via `//go:embed`.
- The same report served on the local machine, which follows the logs (`live`).
- Usage limits of subscriptions, asked from the installed tools (`limits`, and opt-in in `live`).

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
│   │   ├── antigravity/          # ~/.gemini/antigravity*/conversations/*.db adapter, see FORMAT.md
│   │   ├── codex/                # Future adapter
│   │   ├── gemini/               # Future adapter
│   │   └── cursor/               # Future adapter
│   ├── sqlite/                   # Minimal read-only SQLite reader (tables and WAL)
│   │   └── sqlitetest/           # Writes small databases for tests
│   ├── pricing/                  # Embedded default rates + --prices JSON override
│   ├── analytics/                # Aggregations, cache hit/savings, rolling windows, bloat
│   ├── limits/                   # When to ask tools for their usage limits, and the pace
│   ├── persona/                  # Deterministic Mintmark badges/archetypes
│   ├── render/
│   │   ├── term/                 # ANSI tables, ASCII bars, live +delta watch output
│   │   ├── export/               # JSON and CSV writers
│   │   ├── i18n/                 # Report translations and number formats
│   │   └── web/                  # //go:embed HTML/SVG report & mintmark templates
│   ├── settings/                 # Saved preferences in config.json
│   ├── live/                     # In-memory session store and loopback server of `live`
│   └── watch/                    # Polling loop with (mtime, size) signature cache
├── assets/brand/                 # Embedded logo and badge SVGs
├── configs/
│   └── pricing.example.json
├── testdata/                     # Anonymized or mock logs for unit tests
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
    Title() string           // for display
    At(root string) Provider // reads logs under root, for --logs
    DiscoverFiles(projectOnly bool) ([]string, error)
    ParseFile(path string, opts ParseOptions) (model.Session, error)
}
```
A provider whose logs only grow should also implement the optional `Follower`, so that `live` reads only what was added.
A provider whose tool can tell the usage limits should implement the optional `Limiter`, and emit `model.LimitPool`.

Adding a new tool requires only:
1. Implementing `Provider` under `internal/provider/<name>/`.
2. Registering it in `provider.Registry()`.
3. Adding default rates in `internal/pricing/` if needed.

## 6. Design System (`burnmint` Visual Identity)
Applies to the `mintmark` cards and the HTML `report`:
- **Palette:**
  - Background: `#0a0a0b` / `#0F0F12` (matte dark)
  - Borders: crisp 1px grid lines (`#1f2421`)
  - Primary mint accent: `#4ADE80` / `#2D4E2F`
  - Warning / cost accent: `#FBBF24` (amber)
  - Muted secondary text: `#9CA3AF`
- **Aesthetic:** Clean, dense, engineering-focused layout. Minimal decoration, sharp alignment, zero generic marketing filler.
- **Mintmark cards:** nine story cards, one summary poster, two cards about models, one that compares tools if several were used, and last a two-sided animated banknote, specified in `DESIGN.md` §4.

### Languages
User-visible text of the report and cards exists in `en`, `tr`, `kmr`, and `ckb`. The terminal, errors, and help are English only.
- **All four at once:** add or change a text in `internal/render/i18n/` in every language in the same change. Never write text into templates or scripts.
- **Test:** `go test ./internal/render/i18n/...` checks keys, placeholders, alphabets, and leftover English. Extend its exceptions only for loanwords and names.
- **Use sources, not intuition:**
  - `en`: Unicode CLDR; short, active UI wording.
  - `tr`: TDK Güncel Türkçe Sözlük, TBD Bilişim Terimleri Sözlüğü. No apostrophe before the endings of common nouns ("tokenlar").
  - `kmr`: Enstîtuya Kurdî ya Parîsê and ya Amedê, Wîkîferheng, and the Kurmanji translations of WordPress, Firefox, Debian, and KDE. CLDR calls the language `ku`.
  - `ckb`: Kurdish Academy, KurdIT Group, ZKurd, Wîkîferheng, and the Sorani translations of WordPress and Firefox; CLDR `ckb`.
- **Sorani letters:** `ک` U+06A9 (not `ك`), `ی` U+06CC (not `ي` or `ى`), `ە` U+06D5 for the vowel (`ه` U+0647 only for the consonant h), and `ڕ`, `ڵ`, `ێ`, `ۆ` as single code points. Digits are Latin. Wrap Latin text and signed or suffixed numbers in U+2066…U+2069, or use `Locale.Isolate`.
- **Kurmanji letters:** the Hawar alphabet with `ç ê î ş û`, never `ı ğ ö ü`.
- **Unsure:** if sources disagree or have no entry, keep the current text and add it to the "Unconfirmed" comment above the `kmr` or `ckb` texts. Remove an entry only after a source or a native speaker confirms it.

## 7. Mintmark Persona Rules
Keep badge assignment deterministic in `internal/persona/`:
- `Cache Alchemist` — overall cache hit >= 90%
- `Context Hoarder` — >= 25% of turns exceed 200k context
- `Midnight Compiler` — peak activity between 00:00 and 05:00 local time
- `Tool Maestro` — top tool accounts for >= 35% of total calls
- `Sprint Burner` — single-day spend exceeds 40% of period total, with at least 2 active days

## 8. CLI & Operational Constraints
- Subcommands:
  - `latest`, `sessions`, `projects`, `tools`, `window`, `today`, `week`, `all`, `watch`
  - `limits` (asks the tools once and prints their usage limits)
  - `live` (serves the report until stopped; starts with live updates on)
  - `mintmark` (writes a directory of cards), `report` (writes one file); see `-o/--out`, `--open`, `--lang`, and `--theme`
  - `config` (shows saved settings), `config set NAME VALUE`, `config unset NAME`
  - `help [command]`, `version`
- Flags: `-p/--project`, `-s/--session`, `-n/--limit`, `--sort {date,cost,tokens}`, `--since {YYYY-MM-DD,7d,2w,today,yesterday}`, `--model`, `--provider`, `--logs NAME=DIR`, `--hours`, `-i/--interval`, `--port`, `--limits`, `--alert-cost`, `--alert-ctx`, `--prices`, `-f/--format`, `--json`, `--csv`, `--no-color`.
- **Performance:** In `watch` mode, compare `(modTime, size)` before re-parsing files; emit only single-line `+delta` updates when counts change.
- **Live report:** `live` reads all logs once and then only what changed.
  - The store keeps normalized sessions in memory, never log content, and there is no database or cache on disk. Read at most `maxReaders` logs at a time, and reuse line buffers.
  - The server has no timer. It looks for changes only when a page asks, and pages ask only while the switch is on and the tab is visible. Without changes it answers 204, otherwise with the changed sessions only.
  - The one page that asks while hidden is a page with warnings about usage limits turned on, once a minute and only for `/limits`.
  - After a change to the store or to parsing, check memory with real logs: about 25 MB in use and a 50 MB peak for 600 MB of logs, and no growth while a log is being written.
- **Port of `live`:** `--port`, then the saved setting, then `settings.DefaultPorts`. Ports are tried in order, never at random, so that the address stays the same. If all are in use, `--port` fails, and the others warn and take any free port.
  - A page of an earlier run may still be open on the same port. Requests carry the ID of the run, and the page reloads if it differs.
- **Usage limits:** they are not in the logs, so `Limiter` runs the tool of the vendor, which contacts the vendor.
  - Off unless asked for: by `burnmint limits`, `live --limits`, or the setting `limits`. Flags take precedence over the setting. `report` files and `mintmark` never have them.
  - Run only commands that call no model, and check the answer: after one that did, do not ask that tool again in the same run (`provider.ErrBilled`).
  - Read no credentials, call no vendor API from burnmint, and never disguise requests or work around refusals: back off instead.
  - `live` asks in the background when a page wants the values and a tool is due: at most once a minute if it was used since, otherwise every 10 minutes. After failures the wait doubles from 1 to 10 minutes. The page does not wait.
  - Tests must not run the real tools: set `app.limiters` or the fields of `limitTools`, and give `app` its own settings file.
- **Settings:** `config.json` in `os.UserConfigDir()/burnmint`, written only by `config`. Read it only in commands that use a setting. Flags take precedence. Report a damaged file with its path instead of ignoring it; `config set` and `config unset` back it up and start over. Add a setting to `settings.Settings` and to the `configurable` table.
- **Terminal hygiene:** Strip ANSI codes automatically when `NO_COLOR` is set, when `--json`/`--csv` is active, or when stdout is not a TTY.
- **Formats:** one flag, `-f/--format`, selects the file type; do not add a flag per type. `mintmark` takes `png` (default), `jpeg`, `gif` (animated cards only), `svg`, and `html` (gallery), also several separated by commas; `report` takes `html`; other commands take `table` (default), `json`, and mostly `csv`. `--json` and `--csv` are shorthands.
- **Flags:** declare each flag once in the `options` table in `args.go`, with the commands it applies to. Parsing, errors, and help follow from it.
- **Report script:** `templates/report.js` aggregates in the browser, because its filters combine freely. It must match `internal/analytics` and `internal/render/i18n`; `TestReportScript` and `TestReportPage` compare them in a browser. Persona badges are always computed in Go. Generic controls live in `templates/controls.js`, and styles shared with the gallery in `templates/base.css`.
- **Image export:** `png`, `jpeg`, and `gif` run an installed Chromium-based browser headless, with a temporary profile and name resolution disabled. Do not add an SVG rasterizer dependency.
- **Privacy and network:** Everything works without a connection, except updating the usage limits. burnmint makes no outgoing connections of its own: no telemetry, no external uploads, and no checks whether the network is there.
  - The usage limits above are the one case where a program that burnmint starts goes online. The user has to ask for it, and burnmint itself still connects nowhere.
  - The only listener is the server of `live`. It listens on `127.0.0.1` only, never on other interfaces, and only while the command runs.
  - It answers only requests with its own `Host`, is read-only, and sends no CORS headers, so that websites cannot read it. There is no key in the address: other users of the same computer can open the report while it runs. Its page may connect only to it (`connect-src 'self'`).
  - Files written by `report` and `mintmark` make no requests at all.

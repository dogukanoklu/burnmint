# burnmint

See where your AI coding assistant tokens go. `burnmint` reads the session logs
already on your machine and reports usage, API-equivalent cost, and cache
efficiency in the terminal.

- Usage by session, project, model, tool, and day
- Live view with per-turn deltas and cost or context alerts
- Cache misses and the most expensive turns of each session
- JSON and CSV output
- Single binary with no dependencies and no telemetry

It supports Claude Code logs (`~/.claude/projects`).

## Install

Requires Go 1.26 or later. In a clone of this repository, run:

```bash
go build ./cmd/burnmint
```

This creates the `burnmint` binary in the current directory.

## Usage

```bash
burnmint                            # most recent session
burnmint -s a1b2c3d4                # a specific session, by ID prefix
burnmint sessions -n 20 --sort cost # most expensive sessions
burnmint projects                   # usage by project
burnmint tools                      # tool call counts
burnmint window --hours 5           # rolling window
burnmint week --model opus          # daily usage; also: today, all
burnmint all --json                 # machine-readable output
```

Run `burnmint --help` for all commands and flags.

### Live view

```bash
burnmint watch --alert-cost 50 --alert-ctx 200000
```

```text
[02:22:55] +1 turn | +2 in | +245 out | +300 cw | +100.0k cr | +$0.03  -> total 200.8k ($0.53, hit 49.9%)
[02:22:57] +1 turn | +2 in | +245 out | +140.0k cw | +20.0k cr | +$0.71 [cache miss]  -> total 361.0k ($1.24, hit 33.3%)
```

`cw` and `cr` are cache writes and reads. `[cache miss]` marks a turn that had
to rewrite context that was cached before, usually after a long pause.

## Costs

Costs are estimates based on standard API prices, not your actual bill. They
exclude fast mode, batch discounts, regional pricing, and web search fees. `~`
marks a total that leaves out models without a known price.

To change or add prices, pass a JSON file in the format of
[configs/pricing.example.json](configs/pricing.example.json):

```bash
burnmint --prices prices.json
```

## Development

```bash
go vet ./...
go test ./...
```

Each supported tool is an adapter in `internal/provider/` that converts its logs
to a common model. See [AGENTS.md](AGENTS.md) for the architecture and
conventions.

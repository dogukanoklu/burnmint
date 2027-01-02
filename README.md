<p align="center"><img src="assets/brand/logo-wordmark-v2-animated.svg" alt="burnmint" width="420" /></p>

# burnmint

See where your AI coding assistant tokens go. `burnmint` reads the session logs
already on your machine and reports usage, API-equivalent cost, and cache
efficiency in the terminal, as shareable cards, or as an HTML report.

- Usage by session, project, model, tool, and day
- Live view with per-turn deltas and cost or context alerts
- Cache misses and the most expensive turns of each session
- Shareable set of cards as images
- Interactive HTML report in a single file, with filters by tool, period,
  project, and model
- The same report live in the browser, updated while you work
- Usage limits of your subscription, in the terminal and the live report, with
  warnings, if you [turn them on](#usage-limits)
- Cards and report in English, Turkish, and Kurdish (Kurmanji and Sorani)
- JSON and CSV output
- Single binary with no dependencies and no telemetry

It supports these tools:

| Tool | `--provider` | Logs |
|---|---|---|
| Claude Code | `claude` | `~/.claude/projects` |
| Google Antigravity (app, IDE, and CLI) | `antigravity` | `~/.gemini/antigravity*/conversations/*.db` |

All commands read the logs of both tools, as far as they exist.

Older Antigravity versions stored encrypted `.pb` files, which are not included.
The format is described in [FORMAT.md](internal/provider/antigravity/FORMAT.md).

## Languages

The cards and the report are available in four languages:

| Language | `--lang` |
|---|---|
| English (default) | `en` |
| Turkish (Türkçe) | `tr` |
| Kurdish, Kurmanji (Kurmancî) | `kmr` |
| Kurdish, Sorani (سۆرانی) | `ckb` |

Sorani is laid out from right to left. Terminal output is in English.

## Install

Requires Go 1.26 or later:

```bash
go install github.com/dogukanoklu/burnmint/cmd/burnmint@latest
```

Or, in a clone of this repository:

```bash
go install ./cmd/burnmint
```

Both put `burnmint` into `$(go env GOPATH)/bin`, which must be in your `PATH`.

## Usage

```bash
burnmint                            # most recent session
burnmint -s a1b2c3d4                # a specific session, by ID prefix
burnmint sessions -n 20 --sort cost # most expensive sessions
burnmint projects                   # usage by project
burnmint tools                      # tool call counts
burnmint window --hours 5           # rolling window
burnmint limits                     # usage limits of your subscriptions
burnmint week --model opus          # daily usage; also: today, all
burnmint sessions --since 7d        # also: a date, today, yesterday
burnmint projects -f csv            # table, json, or csv
burnmint week --provider claude     # logs of one tool only
burnmint all --logs claude=DIR      # logs in another folder
```

`--logs NAME=DIR` replaces the default folder of one tool and can be repeated.
`DIR` takes the place of `~/.claude/projects` for `claude`, and of `~/.gemini`
for `antigravity`. Use it for backups or logs copied from another computer.

Run `burnmint help` for all commands and `burnmint help COMMAND` for the flags of
one.

### Live view

```bash
burnmint watch --alert-cost 50 --alert-ctx 200000
```

```text
[02:22:55] +1 turn | +2 in | +245 out | +300 cw | +100.0k cr | +$0.03  -> total 200.8k ($0.53, hit 49.9%)
[02:22:57] +1 turn | +2 in | +245 out | +140.0k cw | +20.0k cr | +$0.71 [cache miss]  -> total 361.0k ($1.24, hit 33.3%)
```

`cw` and `cr` are cache writes and reads. `[cache miss]` marks a turn that had
to send context again that was cached before, usually after a long pause. It
read back less than half of the previous context and sent at least 20,000 tokens
anew, as cache writes or as plain input. Antigravity records only the latter.

### Live report

```bash
burnmint live --open             # open the report and keep it up to date
burnmint live --open -i 10       # look for changes every 10 seconds instead of 3
```

`live` serves the report until you press Ctrl+C. It reads all logs once and then
only what was added. The **Live** switch in the header pauses the updates. While
it is off, or the tab is in the background, `burnmint` does not touch the disk,
unless the page is asked to [warn you](#usage-limits).

The address is `http://127.0.0.1:5715/`, so you can bookmark it. If that port is in
use, `live` tries 5787, 8757, 8715, 1587, and 1557, and then any free port. To
choose your own ports, save them, or pass `--port` for one start:

```bash
burnmint config                       # show the settings and their file
burnmint config set port 9000         # one port
burnmint config set port 9000,8080    # several, tried in this order
burnmint config unset port            # back to the default
burnmint live --port 8080             # only this time; fails if it is in use
```

Other computers and websites cannot read the page. Other users of the same
computer can, while `live` is running. `--since` counts from the start of the command and
does not move on while it runs; use the period filters of the page for that. To share a report, use `burnmint report`.

### Usage limits

The logs do not tell how much of a subscription's limits is left, so `burnmint`
asks the installed tool:

| Tool | Command it runs | Needs |
|---|---|---|
| Claude Code | `claude -p /usage` | a subscription login; the command of the VS Code, Cursor, or Windsurf extension also works |
| Antigravity | `agy usage --json` | the Antigravity CLI, `agy` 1.5.22 or later, with a Google login |

```bash
burnmint limits                   # ask once and print them; also: --json
burnmint live --open --limits     # show them in the live report
burnmint config set limits on     # always show them in the live report
burnmint live --limits=false      # but not this time
```

They are off in `live` until you ask for them, because these tools contact their
vendor to answer. Until you choose `on` or `off`, `live` names the setting when it
starts. `burnmint` itself still makes no outgoing connection and reads
no credentials; for Claude Code it reads the values that the command saved in
`~/.claude.json`. Neither command calls a model, so asking does not count against
your limits. Neither vendor documents these outputs for other programs, so a new
version of a tool may stop them from working.

The header of the live report then shows the fullest short and weekly limit.
A click lists all of them, the tool closest to a limit first, with the time until they reset, when they are full at
the current pace, and which projects on this computer used them. The limits are
those of your account, so use on other computers counts too. A tool is asked
about once a minute while you use it and every 10 minutes otherwise. After a
failure the wait doubles from one minute up to 10.

Without a connection the report works as before, but the limits cannot be
updated: the last values stay, dimmed and marked as not updated, and come back
within 10 minutes of the connection. A tool without earlier values shows that it
could not be read.

At 80% the title and icon of the tab change. Turn on the warning at 90% in the
list to also get a system notification, or a card with a sound if the browser
may not send one. It works while the page is open, also in the background, where
it then asks once a minute. A report file from `burnmint report` has no limits.

### Cards and report

```bash
burnmint mintmark                    # 14 PNG cards in burnmint-mintmark/
burnmint mintmark -f gif             # the two animated banknotes
burnmint mintmark -f svg,jpeg        # png, jpeg, gif, svg, or html
burnmint mintmark -f png,html --open # with a gallery page to browse the cards
burnmint mintmark --lang tr -o cards
burnmint mintmark --theme burnmint   # banknotes in mint instead of their original colors
burnmint report --open               # burnmint-report.html, opened in the browser
burnmint report --lang kmr           # en, tr, kmr, or ckb
```

The report is one HTML file that works offline. It has four views: an overview
with usage over time, projects, models, and tools; the sessions and the
costliest turns; activity by day and hour; and cache efficiency and context
sizes. It opens with the last 30 days, compared with the 30 before, and the
period button shows any other range. Click a project, a model, or a day to
filter the page. The address keeps the view and the filters, so you can bookmark
them. Badges follow only the source, and the cards always cover the whole
report.

The set has 15 cards if you used both Claude Code and Antigravity, because one
card compares the two tools, and 14 otherwise.

The report opens the same cards from its MintMark button. The banknotes are also
animated as SVG. PNG, JPEG, and GIF need an installed Chrome, Edge, Chromium, or
Brave. Without one, `mintmark` writes SVG files unless you ask for a format.

### Before you share

- **Cards** show project folder names, but no paths.
- **The report** contains project paths. Your home directory appears as `~`, but
  other paths stay as they are, such as home directories in WSL, on a remote
  machine, or in logs from another computer.
- **JSON and CSV** output contains full paths, including your home directory and
  thus usually your user name.

## Costs

A model that is not in the price table, but has `fable`, `opus`, `sonnet`, or
`haiku` in its name, is priced like the latest known model of that family. Treat
such costs as guesses, or set the price with `--prices`.

Gemini models have built-in prices too, except for those without a published
price, such as Gemini 3 Pro. Announced price changes apply from their date
on: Gemini 3.6 to 3.8 Flash cost twice as much from January 1, 2027.

Costs are estimates based on standard API prices, not your actual bill. They
exclude fast mode, batch discounts, regional pricing, and web search fees. `~`
marks a total that leaves out models without a known price, and `n/a` usage
without any known price. In JSON and CSV, `cost_is_partial` marks both. Cache
savings are net of the higher price of cache writes, so they can be negative.

To change or add prices, pass a JSON file in the format of
[configs/pricing.example.json](configs/pricing.example.json):

```bash
burnmint --prices prices.json
```

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
go test -short ./...                               # without the tests that start a browser
go test -run '^$' -fuzz FuzzScan ./internal/sqlite # damaged databases, until stopped
```

The tests of images and of the report's script need an installed Chrome, Edge,
Chromium, or Brave, and are skipped without one.

All logs in `testdata` are invented. To see a report of them, without your own:

```bash
burnmint report --open --logs claude=testdata/claude/projects --logs antigravity=testdata/antigravity
```

Leave out one of the `--logs` flags to mix the mock data of the other tool with
your own logs.

Each supported tool is an adapter in `internal/provider/` that converts its logs
to a common model. See [AGENTS.md](AGENTS.md) for the architecture and
conventions.

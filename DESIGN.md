# DESIGN.md — burnmint Visual System

Applies to `wrapped` shareable cards and the embedded `dashboard` HTML/SVG templates (`internal/render/web/`).

## 1. Visual Direction
- **Aesthetic:** Minimal, crisp, engineering-focused, data-dense.
- **Layout:** 1px grid shell, sharp alignment, generous negative space around hero metrics.
- **Avoid:** Heavy gradients, neon glow clutter, stock illustrations, generic marketing copy.

## 2. Color Palette
| Token | Hex | Usage |
|---|---|---|
| `bg-base` | `#0a0a0b` | Page / card canvas background |
| `bg-surface` | `#0F0F12` | Elevated cards and panels |
| `border` | `#1f2421` | 1px structural grid lines |
| `accent-mint` | `#4ADE80` | Primary metric highlight, cache hit, positive deltas |
| `accent-mint-dim` | `#2D4E2F` | Subtle fills, chart bars, badges |
| `accent-amber` | `#FBBF24` | API equivalent cost, threshold warnings |
| `accent-danger` | `#EF4444` | 300k+ context / budget alerts |
| `text-primary` | `#F3F4F6` | Hero numbers and headings |
| `text-muted` | `#9CA3AF` | Labels, units, timestamps |

## 3. Typography
- **Numbers / Metrics / Code:** Monospace (`ui-monospace`, `JetBrains Mono`, `Cascadia Code`, `monospace`) with `font-variant-numeric: tabular-nums`.
- **Headings / Body:** Clean sans-serif (`Inter`, system-ui, sans-serif).

## 4. Wrapped Card Hierarchy
The shareable `wrapped` card must be readable in under 3 seconds:
1. **Header:** Period + active provider badge(s) (e.g., `2026 WRAPPED · CLAUDE`) + `burnmint` wordmark.
2. **Hero Row:** Total tokens burned + API equivalent cost.
3. **Efficiency Row:** Cache hit `%` + estimated money saved.
4. **Stats Grid (2x2):** Top Model · Top Tool · Peak Context · Total Turns.
5. **Footer:** Single-line deterministic persona badge + subtle subtitle.

## 5. Persona Badges (`internal/persona/`)
Evaluate in priority order (or display primary + secondary tags):
- `Cache Alchemist` — overall cache hit >= 90%
- `Context Hoarder` — >= 25% of turns exceed 200k context
- `Midnight Compiler` — peak activity between 00:00 and 05:00 local time
- `Tool Maestro` — top tool accounts for >= 35% of total calls
- `Sprint Burner` — single-day spend exceeds 40% of the period total

## 6. Dashboard Components (`internal/render/web/`)
- **Top Strip:** Rolling 5h window progress bar with burn-rate indicator + `Today / 7D / All` and provider/model filters.
- **Bento Grid:**
  - KPI row (`Peak Ctx`, `Cache Hit %`, `Cache Saved`, `API Equiv.`).
  - Live delta feed (newest turn on top: `+1 turn | +245 out | +$0.04`).
  - Turn-by-turn context line chart with dashed `150k` / `200k` thresholds and vertical compaction markers.
  - Tool usage horizontal bars.
- **Zero external runtime assets:** Inline CSS/SVG and embed via `//go:embed` so the dashboard works offline.

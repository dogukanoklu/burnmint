# DESIGN.md — burnmint Visual System

Applies to the shareable `wrapped` cards and the static HTML `report` (`internal/render/web/`).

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

- **Wrapped cards:** `Poppins` (900 for titles), `Lora` italic for asides, and `Space Mono` for receipts, each with system fallbacks. Fonts are not embedded, so text shrinks to fit an estimated width.

## 4. Wrapped Cards
Twelve SVG cards, one template each in `internal/render/web/templates/cards/`. Cards 1-10 are 1080x1920, the banknotes 2000x1000. Each makes a single point:
1. **Intro:** coin with the period.
2. **Total:** tokens burned, sessions, turns.
3. **Top project:** record sleeve with five facts.
4. **Guess:** which project had the costliest turn.
5. **Awards:** the answer and three more winners.
6. **Persona:** primary badge, clock of last activity, three meters.
7. **Receipt:** cost by project, cache discount, amount due.
8. **Library:** tokens as novels.
9. **Share:** ticket with the key numbers.
10. **Summary:** poster with ranking, cost, persona, and timeline.
11. **Banknote:** the total as its value, with an owl portrait.
12. **Banknote, back:** projects as buildings, as tall as their tokens.

The banknotes have two themes. `original`, the default, uses terracotta `#D97757`, blue `#6A9BCC`, and olive `#788C5D` on `#EAE6D8` and `#141413`. `burnmint` uses the palette of §2. The banknotes are animated in CSS. Every animation must repeat within `web.Loop`, so that the GIF has no visible seam, and take its delay from `--delay`, so that single frames can be drawn.

Cards 1-9 share a header with a progress bar and the logo. Backgrounds alternate between `bg-base`, `text-primary`, and the accents. On light or accent backgrounds, text is `bg-base` or `accent-mint-dim`; large hero numbers in `text-primary` need a dark shadow. Projects beyond the top three are combined as "Others".

## 5. Persona Badges (`internal/persona/`)
Evaluate in priority order (or display primary + secondary tags):
- `Cache Alchemist` — overall cache hit >= 90%
- `Context Hoarder` — >= 25% of turns exceed 200k context
- `Midnight Compiler` — peak activity between 00:00 and 05:00 local time
- `Tool Maestro` — top tool accounts for >= 35% of total calls
- `Sprint Burner` — single-day spend exceeds 40% of the period total, with at least 2 active days

## 6. Report Components
- **Page frame:** faint vertical rails at the content edges, full-width 1px rules between sections, and section labels in bracketed mono capitals (`[ OVERVIEW ]`).
- **Filters:** a sticky bar with source, period, dates, project, and model. All sections follow it, except the wrapped cards. Badges follow only the source.
- **Hero:** the exact token total, the period, and chips for cost, cache savings, hit rate, and the last 24 hours.
- **Sources compared:** one panel per tool, only if the report covers several. A click selects the tool.
- **Dashboard:** one panel of cells separated by 1px lines: top projects, activity calendar with streaks, daily usage (tokens, cost, or turns, stacked by model or source), models, tools, projects by day, and a grid of weekdays and hours. Projects, models, and days filter the page on click.
- **Cache and context:** token mix, hit rate over time, turns by context size (amber from 150k, danger from 300k), and the largest contexts.
- **Costliest turns:** the top ten, linked to their sessions.
- **Charts:** inline SVG on one axis, always left to right, with tooltips. The daily chart also has a table view.
- **Series colors:** mint, amber, and white for the three largest models of the selected source, gray for all others. They do not change with the other filters. Keep the gap between segments, because mint and amber are close for some color-blind readers.
- **Heat levels:** five steps from `#17191b` to mint.
- **Persona badges:** artwork from `assets/brand/badges/`, one SVG per badge. Badges that are not earned are dimmed.
- **Sessions table:** sortable and searchable. Details show the context over time with compactions (dashed line) and cache misses (amber square), models, tools, costliest turns, and cache misses.

## 7. Output Rules
- **Zero external runtime assets:** inline all CSS, SVG, and scripts, so every file works offline.
- **Logo:** use the v2 mark and wordmark from `assets/brand/`.
- **Languages:** `en` (default), `tr`, `kmr`, and `ckb` in `internal/render/i18n/`. See §8 for layout.
- **Gallery:** `wrapped -f html` writes `index.html`, a carousel in the same style with links to the image files. The report embeds the same gallery as a dialog, where cards can be saved as PNG or SVG.
- **Privacy:** the `wrapped` cards show the folder name of a project, never its path or the name of a home folder. The report shows the home directory as `~`.

## 8. Languages and Direction
**Right to left (`ckb`)**
- **Mirrored:** page layout, filter bar, tables, ranking bars, arrows, and the cards, including their progress bars, timeline, and both sides of the banknote. In CSS use logical properties (`margin-inline`, `text-align: start`); on cards place text with `.Text` and shapes in a group with `.Mirror`.
- **Not mirrored:** chart axes (time and values run left to right), heatmaps, clocks, and logos.
- **Always left to right:** numbers, prices, percentages, dates, model names, IDs, and paths. Isolate them, so that `~`, `$`, `%`, and `-` stay on the correct side.
- **Alignment:** text aligns to the start and numbers to the end of a column. Long paths lose their beginning, not the folder name.
- **Joined script:** no letter spacing, italics, capitals, or cut words. Use numbers for months where space is short.

**Text length**
- Expect translations to be up to twice as long as English. Do not size a box for the English text.
- On cards, give every text a width that ends inside its box; `.Text` shrinks it to fit, down to 12px. Fonts vary by system, so the estimate assumes the widest common fallback.
- In the report, labels wrap, and names of projects and models are cut with an ellipsis. Reserve space for axis labels by the longest label, not by a constant.

**Narrow screens**
- The page itself never scrolls sideways. Wide tables and charts scroll in their own container, and charts open at the latest data in both directions.

**Check:** look at all twelve cards and the report, wide and at 390px, in `ckb` and in the language with the longest text.

# DESIGN.md — burnmint Visual System

Applies to the shareable `mintmark` cards and the static HTML `report` (`internal/render/web/`).

## 1. Visual Direction
- **Aesthetic:** Minimal, crisp, engineering-focused, data-dense.
- **Report:** between a developer tool and a consumer app, like Linear, Raycast, or Vercel: cards on a dark page, hairline borders, and color only for data, state, and focus.
- **Layout:** sharp alignment on a grid, with the key figures in one low row at the top, so that the chart is visible without scrolling.
- **Avoid:** Gradients, heavy shadows (only popovers and tooltips have one), decorative grids and rules, neon glow clutter, stock illustrations, generic marketing copy.

## 2. Color Palette
| Token | Hex | Usage |
|---|---|---|
| `bg-base` | `#0a0a0b` | Page / card canvas background |
| `bg-surface` | `#0F0F12` | Elevated cards and panels |
| `bg-raised` | `#1b1c20` | Selected and hovered controls, tooltips |
| `border` | `#1f2421` | 1px lines around cards and between cells |
| `border-strong` | `#333a36` | Borders of hovered controls, popovers, and dialogs |
| `accent-mint` | `#4ADE80` | Primary metric highlight, cache hit, positive deltas |
| `accent-mint-dim` | `#2D4E2F` | Subtle fills, chart bars, badges |
| `accent-amber` | `#FBBF24` | API equivalent cost, threshold warnings |
| `accent-danger` | `#EF4444` | 300k+ context / budget alerts |
| `text-primary` | `#F3F4F6` | Hero numbers and headings |
| `text-muted` | `#9CA3AF` | Labels, units, timestamps |

## 3. Typography
- **Headline figures of the report:** heavy sans-serif with tabular figures.
- **Numbers / Metrics / Code:** Monospace (`ui-monospace`, `JetBrains Mono`, `Cascadia Code`, `monospace`) with `font-variant-numeric: tabular-nums`.
- **Headings / Body:** Clean sans-serif (`Inter`, system-ui, sans-serif).
- **Mintmark cards:** `Poppins` (900 for titles), `Lora` italic for asides, and `Space Mono` for receipts, each with system fallbacks. Fonts are not embedded, so text shrinks to fit an estimated width.

### Corners and motion
CSS variables in `templates/base.css`. An element that touches the padding of its container has the radius of the container minus its border and padding; all others use the radius of their kind.

| Variable | Radius | Usage |
|---|---|---|
| `--card` | 12px | Cards, tables, and dialogs |
| `--inner` | 8px | Metric blocks, popovers, and panels inside of cards |
| `--control` | 6px | Buttons, inputs, segments, tags of values, and tooltips |
| `--pill` | 9999px | Counts, source tags, dots, and tracks |

Hover, active, and open states change over `--ease` (150ms), and not at all if the system asks for reduced motion.

## 4. Mintmark Cards
Fifteen SVG cards, one template each in `internal/render/web/templates/cards/`. The banknotes are 2000x1000, all others 1080x1920. Each makes a single point:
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
11. **Top model:** coin with the initials of the model, its share, turns, cost, and busiest day.
12. **Models:** up to four models as stacks of coins, with tokens, cost, and cache hit rate.
13. **Tools:** the two tools with the most tokens as mints, with tokens, sessions, and top model. Without two used tools it is left out, and the banknotes become 13 and 14.
14. **Banknote:** the total as its value, with an owl portrait.
15. **Banknote, back:** projects as buildings, as tall as their tokens.

The banknotes have two themes. `original`, the default, uses terracotta `#D97757`, blue `#6A9BCC`, and olive `#788C5D` on `#EAE6D8` and `#141413`. `burnmint` uses the palette of §2. The banknotes are animated in CSS. Every animation must repeat within `web.Loop`, so that the GIF has no visible seam, and take its delay from `--delay`, so that single frames can be drawn.

Cards 1-9 share a header with a progress bar and the logo. Backgrounds alternate between `bg-base`, `text-primary`, and the accents. On light or accent backgrounds, text is `bg-base` or `accent-mint-dim`; large hero numbers in `text-primary` need a dark shadow. With more than four projects or models, those beyond the top three are combined as "Others". Cards 11-13 show the period instead of the progress bar. Every coin of card 12 stands for the same share, and a share too small for one gets a thin coin.

## 5. Persona Badges (`internal/persona/`)
Evaluate in priority order (or display primary + secondary tags):
- `Cache Alchemist` — overall cache hit >= 90%
- `Context Hoarder` — >= 25% of turns exceed 200k context
- `Midnight Compiler` — peak activity between 00:00 and 05:00 local time
- `Tool Maestro` — top tool accounts for >= 35% of total calls
- `Sprint Burner` — single-day spend exceeds 40% of the period total, with at least 2 active days

## 6. Report Components
- **Header:** one sticky row with the logo, the views (Overview, Sessions, Activity, Cache and context), the period, the filters, and the `MintMark` button. A live report (`live`) also has a switch for live updates, with a mint dot while on, gray while off, and amber if the connection is lost. Updates keep filters, the open session, scroll positions, and the focus, and wait while a menu is open. Nothing else on the page shows or promotes the cards.
- **Usage limits** (`live` with limits only): a meter in the header between the views and the period, boxed like the controls. To make room for it, the period and the filter button join into one toolbar, and the dates of the period are left to its popover. It has one row for the short window and one for the week: tool, window, a thin track with a mark for the time that has passed, and percent, with `+N` for the others. By default the fullest of each length shows; limits of different pools are never averaged. Amber from 80%, danger from 90%, gray after a reset until the next answer, dimmed if the last request failed, which the list also says. If the header gets too narrow, it drops the tracks, then takes its own row. A click opens all limits by tool, the one closest to a limit first, to pick those of the header; the `i` of a limit shows when it resets and the projects and top model on this computer. Warnings at 90% are a switch in the list, off by default: one system notification per window and reset, or without permission a card in the bottom corner at the inline end with two short tones, never both.
- **Footer:** opens with the milled edge of a coin: one groove per day for 120 days (60 on narrow screens) up to the last active one, in the heat levels. Like the calendar, it follows the filters but the period. Under the pointer the grooves swell up and down alike, from 14px to at most 30px, and a card over the nearest one shows the day, its tokens and cost, and its top project and turns. The cursor stays as it is. It has no labels, and needs none to work: the calendar has the same figures for keyboards and screen readers. Below are the mark with the version, the time of the report, the note on estimates, and a link to the repository, the only one that leaves the page. It loads nothing until it is clicked and sends no referrer.
- **Filters:** the period button offers the last 7, 30, and 90 days, everything, and any range in one popover. Source (if there are several), project, and model are behind one button, which counts the active ones. Each active one is also a chip below the header, removed with one click; without filters the row takes no space. The page opens with the last 30 days if there is something older and newer to compare. All views follow the filters, except the mintmark cards. Badges follow only the source.
- **Controls:** no native selects, date inputs, or `title` tooltips, because the browser draws them in its own style and language. `templates/controls.js` has the dropdown, the date range picker, and the tooltip. It knows nothing about usage data. All of them work with the keyboard.
- **Tiles:** tokens, cost, cache savings, hit rate, and turns in one row, with the change against the period before. Tokens are mint and cost amber, with a coin in the corner; the other three are plain. A click makes a tile the metric of the chart and the rankings, and fills it.
- **Overview:** the chart (stacked by model or source, with the period before behind it, and a table view), four highlights (busiest day, costliest session and turn, largest context), and cards for projects, models, latest sessions, and tools. Days, projects, and models filter on click.
- **Sessions:** a sortable and searchable table and the ten costliest turns. A click on a session opens a drawer with its context over time, compactions (dashed line) and cache misses (amber square), models, tools, costliest turns, and cache misses, which steps through the list.
- **Activity:** the calendar with streaks, the grid of weekdays and hours, projects by day, and badges.
- **Cache and context:** token mix, hit rate over time, turns by context size (amber from 150k, danger from 300k), the largest contexts, and, with several tools, a table that compares them.
- **Charts:** inline SVG on one axis, always left to right. Tooltips are above the mark, or below it without space, and never leave the window. The daily chart also has a table view.
- **Series colors:** three colors for the three largest models of the selected source, and gray for all others: shades of mint on the overview, shades of amber there while the metric is money, and mint, amber, and white on the other views. They do not change with the other filters. Keep the gap between segments.
- **Heat levels:** five steps from `#17191b` to mint.
- **Persona badges:** artwork from `assets/brand/badges/`, one SVG per badge. Badges that are not earned are dimmed.
- **Tables:** numbers in mono at the end of the column, hairlines between rows, and a sticky header.

## 7. Output Rules
- **Zero external runtime assets:** inline all CSS, SVG, and scripts, so every file works offline. Only the page of `live` makes requests, and only to its own local server.
- **Logo:** use the v2 mark and wordmark from `assets/brand/`.
- **Languages:** `en` (default), `tr`, `kmr`, and `ckb` in `internal/render/i18n/`. See §8 for layout.
- **Gallery:** `mintmark -f html` writes `index.html`, a carousel in the same style with links to the image files. The report embeds the same gallery as a dialog. It opens at the card for sharing, and each card can be copied or saved as PNG or SVG. `Esc`, the close button, and a click outside close it. `report.html#mintmark` opens it directly.
- **Privacy:** the `mintmark` cards show the folder name of a project, never its path or the name of a home folder. The report shows the home directory as `~`.

## 8. Languages and Direction
**Right to left (`ckb`)**
- **Mirrored:** page layout, header, popovers, the drawer, the date picker, tables, ranking bars, arrows, and the cards, including their progress bars, timeline, and both sides of the banknote. In CSS use logical properties (`margin-inline`, `text-align: start`); on cards place text with `.Text` and shapes in a group with `.Mirror`.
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

**Check:** look at all cards and the report, wide and at 390px, in `ckb` and in the language with the longest text.

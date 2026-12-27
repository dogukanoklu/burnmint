# Antigravity conversation format

Google does not document how Antigravity stores conversations. This page lists
what the adapter relies on and how well each part is established. Nothing here
was checked against a real installation by this project. State: December 2026.

## Sources

- **[CB]** [CodeBurn](https://github.com/getagentseal/codeburn/blob/main/docs/providers/antigravity.md):
  field numbers from the descriptors embedded in Antigravity's language server
- **[PH]** [Pharos](https://github.com/Pythia-Software/pharos/pull/22): the same method
- **[TT]** [tokentelemetry](https://github.com/VasiHemanth/tokentelemetry/pull/405): decoder with tests
- **[CW]** [clocwork, issue 85](https://github.com/nicktoumpelis/clocwork/issues/85) and
  [pull request 86](https://github.com/nicktoumpelis/clocwork/pull/86): probes of the CLI 1.2.8

## Files

| Path below `~/.gemini` | Content | Used |
|---|---|---|
| `antigravity/`, `antigravity-ide/`, `antigravity-cli/` | folders of the app, the IDE, and the CLI | yes |
| `<app>/conversations/<id>.db`, `<app>/implicit/<id>.db` | one SQLite database per conversation, in WAL mode [CB, TT] | yes |
| `<app>/conversations/<id>.pb` | encrypted conversations of older versions | no |
| `<app>/conversation_summaries.db` | titles and workspaces | if the conversation names no workspace |
| `<app>/brain/<id>/` | artifacts and transcripts, without token counts [TT] | no |
| `antigravity-backup/` | copies | no |

A conversation can exist in several folders. The adapter reads the largest copy.

## Tables and fields

All `data` and `metadata` columns are protobuf messages. `a.b` is field `b` in field `a`.

| Location | Meaning | Sources |
|---|---|---|
| `gen_metadata.data` | one row per model call | CB, PH, TT |
| ` 1.4.2` | input tokens without cached ones | CB, PH, CW |
| ` 1.4.3` | output tokens with thinking (`1.4.9` + `1.4.10`) | CB, PH, TT |
| ` 1.4.4`, `1.4.5` | cache write and cache read tokens | CB, PH |
| ` 1.4.11` | response ID, used to drop duplicates | CB, PH |
| ` 1.9.4` | time of the call; newer versions omit it | CB, TT |
| ` 1.19`, `1.21` | model ID and label | CB, TT |
| ` 1.20` | key-value list with `model_enum` | CB |
| ` 2` | indices of the steps that the call produced | CB, PH |
| `steps.metadata` `1` | time of the step | CB, TT |
| ` 4.2` | name of a called tool | CB |
| ` 9`, `24` | usage and model of a compaction (`step_type` 23) | CB |
| `trajectory_metadata_blob.data` `1.1`, `1.2`, `7` | URI of the workspace | CB |

## Unconfirmed

- **Gemini cache reads.** All sources add them to the input. [CW] confirmed this
  for Claude models only and saw no cache read of a Gemini model. If it is wrong,
  see [Changing an assumption](#changing-an-assumption).
- **Cache writes** were never seen [CW]. They appear to be part of the input, so
  cache savings of Claude models may be slightly too high.
- **Field `1.4.1`** is the model according to [CB, PH], but system prompt tokens
  according to [TT]. The adapter ignores it.
- **Placeholders** such as `MODEL_PLACEHOLDER_M16` come from a list by [CB] for
  version 2.19. Later versions may assign them to other models.
- **Retries** (`1.17`) may have used more tokens [CB] or repeat the usage [PH].
  The adapter ignores them.
- **Forks** copy calls into a new conversation. The adapter reads each file on
  its own, so it counts such calls twice.

## Changing an assumption

`usage` in `parse.go` is the only place that interprets token counts, for calls
and compactions alike. Costs, hit rates, context sizes, cache misses, and the
report all follow from its result, so nothing else has to change.

To check on real data whether cache reads are separate, look for calls with more
cache reads (`1.4.5`) than input (`1.4.2`). A single one proves that they are.
If instead the input is never smaller than the cache reads, it probably includes
them. Then subtract them:

```go
InputTokens: max(0, stats.count(2)-stats.count(5)),
```

Adapt `TestUsageCountsCacheReadsApart` and the totals in `TestParseFixture`,
because `generate.py` writes the mock data with separate counts.

## Mock data

`testdata/antigravity/generate.py` writes conversations with the fields above.
All projects, sizes, times, and IDs are invented. The column lists are reduced,
and column types beyond those in the sources are assumptions.

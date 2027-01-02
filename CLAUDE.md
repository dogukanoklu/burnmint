@AGENTS.md

## Session Workflow
- Read `AGENTS.md` first for project scope and architecture.
- Read `DESIGN.md` only when working on the `mintmark` cards or the HTML `report`.
- For any user-visible text, follow "Languages" in `AGENTS.md` §6 (sources, Sorani letters, unconfirmed terms) and `DESIGN.md` §8 (direction, text length). Texts and formats are in `internal/render/i18n/`, layout in `internal/render/web/`.

## Verification Commands
Run these before completing any Go task:
```bash
gofmt -w .
go vet ./...
go test ./...
```
After changing texts, formats, or layout, also run the following, and repeat the last command with `tr`, `kmr`, and `ckb`:
```bash
go test -v ./internal/render/i18n/... ./internal/render/web/...
go test -run TestReport ./cmd/burnmint
go run ./cmd/burnmint report --lang en --logs claude=testdata --logs antigravity=testdata/antigravity -o report.html
```
Look at the result, then delete it. If `golangci-lint` is available:
```bash
golangci-lint run
```

## Boundaries
- Do not add third-party dependencies unless explicitly requested.
- Do not modify default pricing rates without keeping `--prices <file.json>` override support intact.
- Keep all code, comments, and CLI output in English.
- When asked for a demo, prototype, or experiment, always follow `.claude/skills/lab-demo/SKILL.md` and isolate all files inside `.lab/<name>/`.
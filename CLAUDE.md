@AGENTS.md

## Session Workflow
- Read `AGENTS.md` first for project scope and architecture.
- Read `DESIGN.md` only when working on `wrapped` cards, SVG/HTML templates, or the `dashboard` UI.

## Verification Commands
Run these before completing any Go task:
```bash
gofmt -w .
go vet ./...
go test ./...
```
If `golangci-lint` is available:
```bash
golangci-lint run
```

## Boundaries
- Do not add third-party dependencies unless explicitly requested.
- Do not modify default pricing rates without keeping `--prices <file.json>` override support intact.
- Keep all code, comments, and CLI output in English.
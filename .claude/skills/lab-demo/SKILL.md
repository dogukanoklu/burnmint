---
name: lab-demo
description: Build an isolated, self-contained experiment under .lab/<name>/ without touching the main source code. Use when the user asks for a demo, prototype, or experiment ("demo", "prototip", "deneme") of a feature, UI design, CLI output, or technical idea.
---

# Lab demo

## Rules
1. **Do not touch the main source.** Never create, edit, move, or delete anything in `cmd/`, `internal/`, `pkg/`, or any other part of the project outside `.lab/`. Reading it is fine.
2. **Isolate everything** under `.lab/<name>/` in the project root. `<name>` is a short English name in kebab-case. If that folder already exists and belongs to another experiment, pick a new name.
3. **Make it self-contained**, so that it runs on its own or opens directly:
   - Go: its own minimal `main.go` with a temporary `go.mod` in the same folder, independent of the main module. It runs with `go run -C .lab/<name> .`.
   - HTML or SVG: a single preview file with styles, scripts, and assets inline.
4. **Add a `README.md`** of 3 to 5 lines to the folder: how to run it and what it tests.
5. **Do not commit.** Run no `git commit`, and do not stage the demo.

## Report
Reply with only the created `.lab/...` path and how to run or open it.

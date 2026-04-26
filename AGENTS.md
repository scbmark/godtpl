# Repository Guide

This repository contains `godtpl`, a Go ODT templating library built around Go's standard `text/template` engine.

It is conceptually derived from `python-odt-template`. For ODT/XML behavior, use the Python project as the reference model when possible, especially for shorthand handling, XML patching, list behavior, and structural block rendering.

## Current Repository Reality

Document and reason from the current workspace state, which includes:

- `RenderWithOptions(...)` with `RenderOptions{AutoEscape: true}`
- `GetUndeclaredVariables()`
- shorthand support for `{%tr`, `{%tc`, `{%p`, `{%s`, `{%li`, and `{{block ...}}`
- post-render XML well-formed validation
- `Listing`, `RichText`, `RichTextParagraph`
- `InlineImage` with proportional size inference
- `Subdoc`
- `StructuredBlock`, `NumberedListStyle`, `BulletListStyle`, paragraph indent styles

Do not describe the project as if it only supports the older pre-parity baseline.

## Where To Look First

Inspect these files before changing behavior:

- `template.go` for the main render pipeline and public template API
- `patch.go` and `resolve.go` for XML manipulation and loop/list post-processing
- `structured_block.go` for mixed paragraph/list generation
- `image.go` and `subdoc.go` for embedded document assets
- `template_test.go`, `render_parity_test.go`, and `structured_block_test.go` for expected behavior

## Working Rules

- Prefer extending existing logic over introducing a new XML handling model.
- For ODT internals, copy the established approach from the Python reference project when that is faster and safer.
- Keep changes tightly scoped to the requested behavior.
- Do not revert unrelated user changes in a dirty worktree.
- If public API, template syntax, or user-visible behavior changes, sync:
  - `README.md`
  - `README.zh-TW.md`
  - this file and `CLAUDE.md` if the agent guidance would otherwise become stale

## Validation Expectations

Minimum validation command:

```bash
env GOCACHE=/tmp/gocache go test -count=1 ./...
```

Run that command after behavior or documentation changes that affect the described public state.

## Notes For Agent Work

- Keep both `CLAUDE.md` and `AGENTS.md` in English.
- `CLAUDE.md` is the Claude-oriented handoff guide.
- `AGENTS.md` is the Codex-oriented working guide.
- They should stay factually aligned even if phrasing differs.

## Project

`godtpl` is a Go package for generating OpenDocument Text (`.odt`) files with Go's standard `text/template` engine.

This repository is a Go-port lineage of `python-odt-template`. When working on ODT/XML behavior, prefer following the Python project's proven approach rather than redesigning the internals from scratch.

## Current Feature Snapshot

The current workspace state includes these major capabilities:

- `Template.Render()` and `Template.RenderWithOptions(...)`
- `RenderOptions{AutoEscape: true}` for escaping plain string values
- `Template.GetUndeclaredVariables()` for root-level variable discovery
- ODT shorthand handling for `{%tr`, `{%tc`, `{%p`, `{%s`, `{%li`, and `{{block ...}}`
- post-render XML well-formed validation with shorthand guidance in errors
- `Listing` support for `\n`, `\t`, `\a`, and `\f`
- `RichText` / `RichTextParagraph`
- `InlineImage`, including proportional size inference when only width or height is provided
- `Subdoc` embedding with style-prefixing and image merging
- `StructuredBlock` for mixed paragraphs, nested lists, custom list styles, and paragraph indent styles

Treat the current workspace behavior as the source of truth for agent handoff unless the user explicitly says otherwise.

## Important Files

- `template.go`: top-level render flow, render options, undeclared-variable detection, ZIP read/write, XML validation
- `patch.go`: pre-render XML patching and element shorthand stripping
- `resolve.go`: post-render XML fixes such as listing resolution and list numbering behavior
- `structured_block.go`: `StructuredBlock`, list-style builders, paragraph/list rendering helpers
- `autostyle.go`: automatic text, paragraph, and list style registries and XML injection
- `image.go`: inline image embedding and proportional size handling
- `subdoc.go`: subdocument loading, prefixing, and merge behavior
- `template_test.go`, `render_parity_test.go`, `structured_block_test.go`: main regression coverage

## Working Guidance

- Prefer Python parity over Go-native reinvention for ODT/XML manipulation.
- Follow existing XML string-processing patterns unless there is a clear correctness issue.
- Keep exported behavior, template syntax, and README examples aligned.
- If you change public template syntax or API behavior, update both `README.md` and `README.zh-TW.md`.
- Assume the git worktree may already be dirty. Do not revert user changes unless explicitly asked.

## Verification

Minimum validation command:

```bash
env GOCACHE=/tmp/gocache go test -count=1 ./...
```

Use that command before claiming the repository state is updated or consistent.

# godtpl

A Go package for generating OpenDocument Text (`.odt`) files using Go's standard `text/template` engine.

English | [繁體中文](README.zh-TW.md)

> [!WARNING]
> This project was developed with AI assistance (Vibe Coding). The code has not been fully reviewed by a human and may contain bugs, security vulnerabilities, or unexpected behavior. **Do not use in production environments. Use at your own risk.** Issues and PRs to improve the project are welcome.

## Overview

`godtpl` lets you create `.odt` documents by writing them as Go templates in LibreOffice Writer (or any ODT-compatible editor), then rendering them with data at runtime. It handles the XML patching needed to work around how editors fragment template tags across multiple XML elements.

## Features

- Use standard Go `text/template` syntax inside ODT files
- Loop over table rows, cells, paragraphs, spans, and list items
- Rich text formatting (bold, italic, color, font size, etc.)
- Multi-line text with newlines, tabs, and paragraph breaks
- Embed inline images
- Embed sub-documents (merge multiple ODT files)
- Build mixed paragraphs and nested lists with `StructuredBlock`
- Inspect undeclared root variables before rendering
- No external dependencies — standard library only

## Installation

```sh
go get github.com/scbmark/godtpl
```

## Quick Start

1. Create a template in LibreOffice Writer with placeholders like `{{ .name }}`, save it as `template.odt`.
2. Render it from Go:

```go
package main

import (
    "github.com/scbmark/godtpl"
    "log"
)

func main() {
    tpl, err := godtpl.New("template.odt")
    if err != nil {
        log.Fatal(err)
    }

    err = tpl.Render(map[string]any{
        "company": "ACME Corp",
        "year":    2024,
    })
    if err != nil {
        log.Fatal(err)
    }

    err = tpl.SaveTo("output.odt")
    if err != nil {
        log.Fatal(err)
    }
}
```

## Template Syntax

Templates use standard Go `text/template` syntax. Write directly inside your ODT document.

### Variable substitution

```
{{ .name }}
{{ .address }}
{{ .order.total }}        {{/* nested field / map key access */}}
```

### Template variables

Declare local variables with `:=`:

```
{{ $label := .firstName }}
Hello, {{ $label }}!

{{ $count := len .items }}
Total: {{ $count }}
```

### Conditionals

```
{{ if .isPremium }}Premium customer{{ end }}

{{ if .isPremium }}
  Premium
{{ else }}
  Standard
{{ end }}

{{ if gt .score 90 }}Excellent{{ else if gt .score 60 }}Pass{{ else }}Fail{{ end }}
```

### Loops

#### Loop over a slice

```
{{ range .items }}
  {{ .name }}: {{ .price }}
{{ end }}
```

Access the loop index with `$i`:

```
{{ range $i, $item := .items }}
  {{ $i }}: {{ $item.name }}
{{ end }}
```

#### Loop over a map (`map[string]string` / `map[string]any`)

Pass a map value in your context:

```go
err = tpl.Render(map[string]any{
    "attrs": map[string]string{
        "color": "red",
        "size":  "large",
    },
})
```

Then iterate over it in the template:

```
{{ range $key, $value := .attrs }}
  {{ $key }}: {{ $value }}
{{ end }}
```

> Keys are iterated in **alphabetical order** (Go's standard map range behaviour).

#### Loop over ODT structural elements

Use shorthand prefixes when a template action should control the whole surrounding ODT XML element:

| Prefix  | Strips element         |
|---------|------------------------|
| `{%tr`  | `<table:table-row>`    |
| `{%tc`  | `<table:table-cell>`   |
| `{%p`   | `<text:p>`             |
| `{%s`   | `<text:span>`          |
| `{%li`  | `<text:list-item>`     |
| `{{block` | placeholder `<text:p>` |

In your ODT table, put the loop control in the first cell of a row:

```
{%tr range .items %}  {%tr end %}
```

The row element itself is stripped; only the template statement remains.

Combining with map range:

```
{%tr range $key, $value := .attrs %}
  (first cell) {{ $key }}   (second cell) {{ $value }}
{%tr end %}
```

List-item loop example:

```
{%li range .items %}  {{ . }}  {%li end %}
```

Block placeholder example:

```
{{block .content }}
```

Use `{{block ...}}` when the replacement value emits its own mix of `<text:p>` / `<text:list>` XML rather than inline text.

### Escaping literal `{{` and `}}`

If you need literal braces in output, use the escape sequences:

| Write in template | Output |
|-------------------|--------|
| `{_{`             | `{{`   |
| `}_}`             | `}}`   |

### Built-in template functions

| Function     | Description                                    |
|--------------|------------------------------------------------|
| `xml_escape` | Escapes a string for safe insertion into XML   |
| `xml_safe`   | Pass-through for values already valid as XML   |

```
{{ xml_escape .userInput }}
```

## API Reference

### Loading a template

```go
// From a file path
tpl, err := godtpl.New("template.odt")

// From an io.Reader
tpl, err := godtpl.NewFromReader(r)
```

### Rendering and saving

```go
// Render with a context map
err = tpl.Render(map[string]any{ ... })

// Render with options (for example: auto-escape plain strings)
err = tpl.RenderWithOptions(
    map[string]any{ ... },
    godtpl.RenderOptions{AutoEscape: true},
)

// Save to a file
err = tpl.SaveTo("output.odt")

// Save to an io.Writer
err = tpl.Save(w)

// Inspect undeclared root variables referenced by content.xml
vars, err := tpl.GetUndeclaredVariables()
```

The same `Template` instance can be rendered multiple times with different contexts.

### Multi-line text — `Listing`

`Listing` handles newlines and special characters inside a single ODT text node.

```go
listing := godtpl.NewListing("Line one\nLine two\nLine three")
```

| Escape | ODT output                     |
|--------|--------------------------------|
| `\n`   | `<text:line-break/>`           |
| `\t`   | `<text:tab/>`                  |
| `\a`   | New paragraph (same style)     |
| `\f`   | Soft page break + new paragraph|

Use in template:
```
{{ .description }}
```

where `ctx["description"] = godtpl.NewListing("...")`.

### Rich text — `RichText` / `R`

`RichText` (alias `R`) builds inline-formatted text programmatically.

```go
rt := godtpl.NewRichText(tpl)
rt.Add("Hello ", godtpl.TextProps{Bold: true})
rt.Add("world", godtpl.TextProps{Color: "#FF0000", Size: 14})
rt.AddStyled("Important", "Emphasis")  // use a named style from the ODT
```

**`TextProps` fields:**

| Field         | Type     | Description                        |
|---------------|----------|------------------------------------|
| `Bold`        | `bool`   | Bold                               |
| `Italic`      | `bool`   | Italic                             |
| `Underline`   | `string` | `""`, `"solid"`, `"dotted"`, etc.  |
| `Strike`      | `bool`   | Strikethrough                      |
| `Color`       | `string` | Hex color, e.g. `"#FF0000"`        |
| `Size`        | `float64`| Font size in points                |
| `Font`        | `string` | Font family name                   |
| `Superscript` | `bool`   | Superscript                        |
| `Subscript`   | `bool`   | Subscript                          |

```go
ctx["title"] = rt
```

### Rich text paragraphs — `RichTextParagraph` / `RP`

`RichTextParagraph` (alias `RP`) builds block-level paragraphs with optional paragraph styles.

```go
rp := godtpl.NewRichTextParagraph(tpl)
rp.Add(rt, "Heading_20_2")  // second arg is an optional paragraph style name
rp.Add(rt2, "")             // no paragraph style
```

### Inline images — `InlineImage`

```go
// From a file
img, err := godtpl.NewInlineImage(tpl, "logo.png")

// From an io.Reader
img, err := godtpl.NewInlineImageFromReader(tpl, r, "png")

img.Width  = "4cm"
img.Height = "2cm"
```

```
{{ .logo }}
```

Supported formats: PNG, JPG, GIF, BMP, SVG, TIFF, WEBP.

If only `Width` or `Height` is set, `InlineImage` computes the other dimension proportionally when the image format exposes intrinsic pixel size.

### Sub-documents — `Subdoc`

Embed a separate ODT file inside the output document.

```go
sd, err := tpl.NewSubdoc("chapter.odt")
ctx["chapter"] = sd
```

```
{{p .chapter }}
```

Styles from sub-documents are automatically prefixed to avoid name collisions.

### Structured content — `StructuredBlock`

`StructuredBlock` builds mixed paragraphs and nested lists on the Go side, then injects the result with `{{block ...}}`.

```go
block := godtpl.NewStructuredBlock(tpl)
_ = block.AddParagraph("Findings:", godtpl.ParagraphOptions{})
_ = block.AddListItem("Authentication", godtpl.ListItemOptions{Level: 1})
_ = block.AddParagraph("Password reset flow", godtpl.ParagraphOptions{InListItem: true})
_ = block.AddListItem("SMS fallback", godtpl.ListItemOptions{Level: 2})

ctx["content"] = block
```

Available building blocks:

- `StructuredBlock`
- `ParagraphOptions`
- `ListItemOptions`
- `NumberedListStyle`
- `BulletListStyle`
- `LevelSpec`
- `BulletLevelSpec`
- `LabelFollowedBy`

Paragraph indent styles and programmatic list styles are auto-registered into `office:automatic-styles` during render.

## Requirements

- Go 1.21+
- No external dependencies

## License

[MIT](LICENSE)

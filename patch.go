package godtpl

import (
	"regexp"
	"strings"
)

// patchXML patches an ODF XML string so that Go's text/template can render it.
//
// LibreOffice / OpenOffice may split a single template tag like {{ .variable }}
// across several <text:span> elements. This function stitches those fragments
// back together.
//
// Template syntax used in ODT files (Go text/template):
//
//	{{ .variable }}              simple variable output
//	{{ range .items }} … {{ end }}   loop
//	{{ if .show }} … {{ end }}        conditional
//
// Shorthand prefixes for controlling the surrounding ODF element:
//
//	{%tr STATEMENT %}  or  {{tr STATEMENT }}  →  strips <table:table-row>,  emits {{ STATEMENT }}
//	{%tc STATEMENT %}  or  {{tc STATEMENT }}  →  strips <table:table-cell>, emits {{ STATEMENT }}
//	{%p  STATEMENT %}  or  {{p  STATEMENT }}  →  strips <text:p>,           emits {{ STATEMENT }}
//	{%s  STATEMENT %}  or  {{s  STATEMENT }}  →  strips <text:span>,        emits {{ STATEMENT }}
//
// Example: to loop over table rows, place in one row:
//
//	{%tr range .items %}
//
// and in the closing row:
//
//	{%tr end %}
func patchXML(xml string) string {
	// Step 1 – remove stray XML tags immediately adjacent to {{ / {%
	xml = reStep1A.ReplaceAllString(xml, "{$2")
	xml = reStep1B.ReplaceAllString(xml, "$1}")

	// Step 2 – strip embedded XML tags inside {{ … }} and {% … %} blocks
	xml = stripTagsInTemplateBlocks(xml)

	// Step 3 – handle {%tr/%tc/%p/%s and {{tr/{{tc/{{p/{{s shorthands
	xml = applyShorthands(xml)
	xml = applyListRestartMarkers(xml)

	// Step 4 – whitespace-trimming markers: remove span boundaries near {{- / -}}
	xml = reStep4GoStart.ReplaceAllString(xml, "{{-")
	xml = reStep4GoEnd.ReplaceAllString(xml, "-}}")
	// Also handle Jinja2-style {%- / -%} (convert to Go {{- / -}})
	xml = reStep4JinjaStart.ReplaceAllString(xml, "{{-")
	xml = reStep4JinjaEnd.ReplaceAllString(xml, "-}}")

	// Step 5 – remove orphaned </text:span> closing tags
	xml = removeOrphanedSpanClosings(xml)

	// Step 6 – unescape HTML entities / smart-quotes inside {{ … }} / {% … %}
	xml = unescapeInTemplateTags(xml)

	return xml
}

// ── Step 1 regexes ──────────────────────────────────────────────────────────
// Python original uses lookbehind/lookahead; Go RE2 doesn't support those.
// We use capture groups instead.

var (
	// { <tag(s)> { | % | #  →  keep the surrounding chars, drop the tags
	reStep1A = regexp.MustCompile(`\{((?:<[^>]*>)+)([{%#])`)
	// % | } | # <tag(s)> }  →  keep the surrounding chars, drop the tags
	reStep1B = regexp.MustCompile(`([%}#])((?:<[^>]*>)+)\}`)
)

// ── Step 2 helper ────────────────────────────────────────────────────────────

var reStripXMLTags = regexp.MustCompile(`<[^>]+>`)

// stripTagsInTemplateBlocks finds every {{ … }} and {% … %} block and removes
// all embedded XML tags from within it.
func stripTagsInTemplateBlocks(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if i+1 < len(s) && s[i] == '{' {
			var endDelim string
			switch s[i+1] {
			case '{':
				endDelim = "}}"
			case '%':
				endDelim = "%}"
			}
			if endDelim != "" {
				end := strings.Index(s[i+2:], endDelim)
				if end >= 0 {
					end = i + 2 + end + len(endDelim)
					block := reStripXMLTags.ReplaceAllString(s[i:end], "")
					b.WriteString(block)
					i = end
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// ── Step 3 shorthands ────────────────────────────────────────────────────────

type tagMapping struct {
	shorthand string
	xmlTag    string
}

var tagMappings = []tagMapping{
	{"tr", "table:table-row"},
	{"tc", "table:table-cell"},
	{"p", "text:p"},
	{"s", "text:span"},
	{"li", "text:list-item"},
	{"block", "text:p"},
}

// applyShorthands applies all tag-level shorthands.
func applyShorthands(xml string) string {
	for _, m := range tagMappings {
		xml = applyTagShorthand(xml, m.shorthand, m.xmlTag)
	}
	return xml
}

// applyTagShorthand strips the surrounding <xmlTag> element from any
// occurrence of the shorthand ({%shorthand … %} or {{shorthand … }}) and
// replaces the entire element with the template statement.
//
// Example (shorthand="tr", xmlTag="table:table-row"):
//
//	<table:table-row>…{%tr range .items %}…</table:table-row>
//	→  {{ range .items }}
//
// Implementation: linear scan with depth tracking so that nested same-tag
// elements are handled correctly without requiring regex lookaheads (which
// Go's RE2 engine does not support).
func applyTagShorthand(src, shorthand, xmlTag string) string {
	openPrefix := "<" + xmlTag // e.g. "<table:table-row"
	closeTag := "</" + xmlTag + ">"

	// Shorthand marker variants: {%shorthand ‥ %} and {{shorthand ‥ }}
	type marker struct{ prefix, closeDelim string }
	markers := []marker{
		{"{%" + shorthand + " ", "%}"},
		{"{{" + shorthand + " ", "}}"},
	}

	var b strings.Builder
	b.Grow(len(src))
	pos := 0

	for pos < len(src) {
		// Find the next occurrence of our opening tag prefix.
		rel := strings.Index(src[pos:], openPrefix)
		if rel < 0 {
			b.WriteString(src[pos:])
			return b.String()
		}
		openStart := pos + rel

		// Make sure it's a real tag (the char after the name is >, space, /,
		// or a newline – not a longer tag name like <table:table-row-group).
		afterName := openStart + len(openPrefix)
		if afterName < len(src) {
			c := src[afterName]
			if c != '>' && c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '/' {
				// Not a tag boundary – write up to and including the '<' and continue.
				b.WriteString(src[pos : openStart+1])
				pos = openStart + 1
				continue
			}
		}

		// Find the end of the opening tag (the '>').
		gtRel := strings.Index(src[openStart:], ">")
		if gtRel < 0 {
			b.WriteString(src[pos:])
			return b.String()
		}
		openEnd := openStart + gtRel + 1 // position after the '>'

		// Find the matching </xmlTag> with depth tracking.
		closeStart := matchingClose(src, openEnd, openPrefix, closeTag)
		if closeStart < 0 {
			// No matching close – write up to end of opening tag and continue.
			b.WriteString(src[pos:openEnd])
			pos = openEnd
			continue
		}

		// Check whether the element's content contains a shorthand marker.
		content := src[openEnd:closeStart]
		replaced := false
		for _, m := range markers {
			mIdx := strings.Index(content, m.prefix)
			if mIdx < 0 {
				continue
			}
			after := content[mIdx+len(m.prefix):]
			cIdx := strings.Index(after, m.closeDelim)
			if cIdx < 0 {
				continue
			}
			stmt := after[:cIdx+len(m.closeDelim)]
			// Normalise %} → }} so the result is valid Go text/template.
			if strings.HasSuffix(stmt, "%}") {
				stmt = stmt[:len(stmt)-2] + "}}"
			}
			b.WriteString(src[pos:openStart])
			if shorthand == "li" && strings.Contains(src[openStart:openEnd], `text:start-value=`) {
				b.WriteString(listRestartMarker)
			}
			b.WriteString("{{ ")
			b.WriteString(stmt)
			pos = closeStart + len(closeTag)
			replaced = true
			break
		}

		if !replaced {
			// No shorthand found – write up through the opening tag and continue
			// scanning from inside the element.
			b.WriteString(src[pos:openEnd])
			pos = openEnd
		}
	}
	return b.String()
}

// matchingClose returns the index of the </closeTag> that matches the depth
// of the element opened before position start.  Returns -1 if not found.
func matchingClose(src string, start int, openPrefix, closeTag string) int {
	depth := 0
	pos := start
	for pos < len(src) {
		oRel := strings.Index(src[pos:], openPrefix)
		cRel := strings.Index(src[pos:], closeTag)

		if cRel < 0 {
			return -1
		}
		if oRel >= 0 && oRel < cRel {
			// Verify it's a real tag boundary before counting it as a nested open.
			afterName := pos + oRel + len(openPrefix)
			if afterName < len(src) {
				c := src[afterName]
				if c == '>' || c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' {
					depth++
				}
			}
			pos += oRel + len(openPrefix)
		} else {
			if depth == 0 {
				return pos + cRel
			}
			depth--
			pos += cRel + len(closeTag)
		}
	}
	return -1
}

// ── Step 4 regexes ────────────────────────────────────────────────────────────
var (
	// Go-template style: {{-  and  -}}
	reStep4GoStart = regexp.MustCompile(`(?s)</text:span>.*?\{\{-`)
	reStep4GoEnd   = regexp.MustCompile(`(?s)-\}\}.*?<text:span[^>]*>`)
	// Jinja2-style: {%- and -%}  (convert to Go style)
	reStep4JinjaStart = regexp.MustCompile(`(?s)</text:span>.*?\{%-`)
	reStep4JinjaEnd   = regexp.MustCompile(`(?s)-%%\}.*?<text:span[^>]*>`)
)

// ── Step 5 helper ─────────────────────────────────────────────────────────────

var (
	reSpanSplitter  = regexp.MustCompile(`(<text:span(?:\s[^>]*)?>|<text:span\s*/>|</text:span>)`)
	reSpanOpenFull  = regexp.MustCompile(`^<text:span(?:\s[^>]*)?>$`)
	reSpanSelfClose = regexp.MustCompile(`^<text:span\s*/>$`)
)

// removeOrphanedSpanClosings discards </text:span> closing tags that have no
// matching opening tag (left behind when Step 1 removed their opener).
func removeOrphanedSpanClosings(s string) string {
	parts := reSpanSplitter.Split(s, -1)
	tokens := reSpanSplitter.FindAllString(s, -1)

	// Interleave: parts[0], tokens[0], parts[1], tokens[1], …, parts[n]
	var b strings.Builder
	depth := 0

	writeNext := func(idx int) {
		if idx < len(parts) {
			b.WriteString(parts[idx])
		}
	}

	writeNext(0)
	for i, tok := range tokens {
		switch {
		case reSpanOpenFull.MatchString(tok):
			depth++
			b.WriteString(tok)
		case reSpanSelfClose.MatchString(tok):
			b.WriteString(tok) // self-closing, depth unchanged
		case tok == "</text:span>":
			if depth > 0 {
				depth--
				b.WriteString(tok)
			}
			// else: orphaned closer — discard
		default:
			b.WriteString(tok)
		}
		writeNext(i + 1)
	}
	return b.String()
}

// ── Step 6 helper ─────────────────────────────────────────────────────────────

// reStep6 captures the opening delimiter, the inner content, and the closing
// delimiter.  Python used lookbehind/lookahead; we use capture groups.
var reStep6 = regexp.MustCompile(`([{][{%])(.*?)([}%][}])`)

func unescapeInTemplateTags(s string) string {
	return reStep6.ReplaceAllStringFunc(s, func(match string) string {
		subs := reStep6.FindStringSubmatch(match)
		if len(subs) < 4 {
			return match
		}
		inner := subs[2]
		inner = strings.ReplaceAll(inner, "&#8216;", "'")
		inner = strings.ReplaceAll(inner, "&lt;", "<")
		inner = strings.ReplaceAll(inner, "&gt;", ">")
		inner = strings.ReplaceAll(inner, "\u201c", `"`)
		inner = strings.ReplaceAll(inner, "\u201d", `"`)
		inner = strings.ReplaceAll(inner, "\u2018", "'")
		inner = strings.ReplaceAll(inner, "\u2019", "'")
		return subs[1] + inner + subs[3]
	})
}

var reListRestartParts = regexp.MustCompile(`(<text:list\b[^>]*>|</text:list>|` + regexp.QuoteMeta(listRestartMarker) + `)`)
var reListOpenFull = regexp.MustCompile(`^<text:list\b[^>]*>$`)
var reContinueTrue = regexp.MustCompile(`\s*text:continue-numbering="(?:true|1)"`)

func applyListRestartMarkers(xml string) string {
	if !strings.Contains(xml, listRestartMarker) {
		return xml
	}
	parts := reListRestartParts.Split(xml, -1)
	tokens := reListRestartParts.FindAllString(xml, -1)
	stack := make([]int, 0, 8)

	for idx, tok := range tokens {
		switch {
		case tok == listRestartMarker:
			if len(stack) > 0 {
				openIdx := stack[len(stack)-1]
				tokens[openIdx] = reContinueTrue.ReplaceAllString(tokens[openIdx], "")
			}
			tokens[idx] = ""
		case tok == "</text:list>":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case reListOpenFull.MatchString(tok):
			stack = append(stack, idx)
		}
	}

	var b strings.Builder
	b.WriteString(parts[0])
	for i, tok := range tokens {
		b.WriteString(tok)
		if i+1 < len(parts) {
			b.WriteString(parts[i+1])
		}
	}
	return b.String()
}

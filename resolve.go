package godtpl

import (
	"regexp"
	"strings"
)

// resolveListing replaces special characters emitted by Listing objects with
// the appropriate ODF inline elements.
//
//   - \n  →  <text:line-break/>
//   - \t  →  <text:tab/>
//   - \a  →  closes and reopens <text:p> (inheriting the same style)
//   - \f  →  soft page break + new <text:p>
//
// The substitution is performed on text nodes inside <text:p> elements.
func resolveListing(xml string) string {
	return reTextP.ReplaceAllStringFunc(xml, func(para string) string {
		// Extract the paragraph's attribute string (e.g. ` text:style-name="P1"`)
		attrMatch := reTextPOpen.FindStringSubmatch(para)
		paraAttrs := ""
		if len(attrMatch) >= 2 {
			paraAttrs = attrMatch[1]
		}

		// Replace text nodes (between > and <) that contain special characters.
		// Python used (?<=>)([^<]+)(?=<); we use (>)([^<]+) to avoid lookbehind.
		return reTextNode.ReplaceAllStringFunc(para, func(m string) string {
			// m is ">TEXT" — we want to process TEXT and keep the ">"
			if len(m) < 1 {
				return m
			}
			prefix := string(m[0]) // ">"
			text := m[1:]
			if !containsSpecial(text) {
				return m
			}
			return prefix + fixSpecial(text, paraAttrs)
		})
	})
}

var (
	// Match an entire <text:p …>…</text:p> element (lazy, dot-all).
	reTextP = regexp.MustCompile(`(?s)<text:p[^>]*>.*?</text:p>`)
	// Capture the attribute portion of a <text:p> opening tag.
	reTextPOpen = regexp.MustCompile(`<text:p([^>]*)>`)
	// Match ">" followed by one or more non-"<" characters (a text node prefix).
	reTextNode = regexp.MustCompile(`>([^<]+)`)
)

func containsSpecial(s string) bool {
	for _, c := range s {
		if c == '\n' || c == '\t' || c == '\a' || c == '\f' {
			return true
		}
	}
	return false
}

func fixSpecial(text, paraAttrs string) string {
	text = strings.ReplaceAll(text, "\t", "<text:tab/>")
	text = strings.ReplaceAll(text, "\a",
		"</text:p><text:p"+paraAttrs+">")
	text = strings.ReplaceAll(text, "\f",
		"</text:p><text:p><text:soft-page-break/></text:p><text:p"+paraAttrs+">")
	text = strings.ReplaceAll(text, "\n", "<text:line-break/>")
	return text
}

// mergeConsecutiveLists merges adjacent <text:list> elements that share the
// same text:style-name.  When a {{ range }} loop expands inside a list item,
// each iteration produces its own <text:list> wrapper, resetting numbering.
// Merging adjacent same-style lists restores correct auto-numbering.
func mergeConsecutiveLists(xml string) string {
	// Tokenise on list open/close tags only.
	tokens := reListSplitter.Split(xml, -1)
	listTags := reListSplitter.FindAllString(xml, -1)

	var b strings.Builder
	b.Grow(len(xml))

	depth := 0
	styleStack := make([]string, 0, 8)
	pendingCloseStyle := "" // style of the most-recently-closed outer list
	pendingCloseWritten := false

	writeToken := func(idx int) {
		if idx < len(tokens) {
			b.WriteString(tokens[idx])
		}
	}

	flushPending := func() {
		if pendingCloseStyle != "" {
			b.WriteString("</text:list>")
			pendingCloseStyle = ""
			pendingCloseWritten = false
		}
	}

	writeToken(0)
	for i, tok := range listTags {
		switch {
		case reListOpen.MatchString(tok):
			style := ""
			if sm := reListStyleAttr.FindStringSubmatch(tok); len(sm) >= 2 {
				style = sm[1]
			}
			if pendingCloseStyle != "" && depth == 0 && style == pendingCloseStyle {
				// Adjacent same-style outer list → merge: drop buffered </text:list>
				// and this opening tag.
				pendingCloseStyle = ""
				pendingCloseWritten = false
			} else {
				flushPending()
				b.WriteString(tok)
			}
			styleStack = append(styleStack, style)
			depth++

		case tok == "</text:list>":
			depth--
			closedStyle := ""
			if len(styleStack) > 0 {
				closedStyle = styleStack[len(styleStack)-1]
				styleStack = styleStack[:len(styleStack)-1]
			}
			if depth == 0 {
				// Buffer so we can peek at the next sibling.
				if pendingCloseStyle != "" {
					b.WriteString("</text:list>")
				}
				pendingCloseStyle = closedStyle
				pendingCloseWritten = true
			} else {
				flushPending()
				b.WriteString(tok)
			}
		}

		// Write the interleaved text token after each list tag.
		nextText := tokens[i+1]
		if pendingCloseStyle != "" && pendingCloseWritten && strings.TrimSpace(nextText) != "" {
			// Real content between lists — flush.
			flushPending()
		}
		writeToken(i + 1)
	}
	flushPending()
	return b.String()
}

var (
	reListSplitter  = regexp.MustCompile(`(<text:list\b(?:\s[^>]*)?>|</text:list>)`)
	reListOpen      = regexp.MustCompile(`^<text:list\b`)
	reListStyleAttr = regexp.MustCompile(`\btext:style-name="([^"]*)"`)
)

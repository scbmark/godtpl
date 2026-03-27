package godtpl

import "html"

// Listing wraps multi-line / tabulated text for use in an ODF template.
//
// After template rendering, special characters in the text are converted
// to proper ODF inline elements by the template engine:
//
//   - \n  →  <text:line-break/>  (soft line break inside the same paragraph)
//   - \t  →  <text:tab/>
//   - \a  →  closes and reopens <text:p> (new paragraph, same style)
//   - \f  →  soft page break + new <text:p>
//
// Usage in Go code:
//
//	context["body"] = godtpl.NewListing("Line one\nLine two")
//
// Usage in the .odt template:
//
//	{{ .body }}
type Listing struct {
	xml string
}

// NewListing creates a Listing from a plain text string.
// HTML special characters (<, >, &) are escaped so they are safe in XML.
// The control characters \n, \t, \a, \f are preserved for later conversion.
func NewListing(text string) *Listing {
	return &Listing{xml: html.EscapeString(text)}
}

// String implements fmt.Stringer for use with text/template.
func (l *Listing) String() string {
	return l.xml
}

package godtpl

import (
	"fmt"
	"html"
	"strings"
)

// RichText builds an inline rich-text fragment for use inside an existing
// ODF paragraph.  It implements fmt.Stringer so that text/template inserts
// the generated XML verbatim.
//
// Usage:
//
//	rt := godtpl.NewRichText(tpl)
//	rt.Add("Hello ", TextProps{Bold: true})
//	rt.Add("world", TextProps{Color: "#FF0000"})
//	context["greeting"] = rt
//
// In the .odt template:
//
//	{{ .greeting }}
type RichText struct {
	tpl       *Template
	fragments []rtFragment
}

type rtFragment struct {
	text          string     // HTML-escaped
	explicitStyle string     // named style from the template document, or ""
	props         *TextProps // dynamic auto-style props, or nil
}

// NewRichText creates a new empty RichText associated with the given template.
func NewRichText(tpl *Template) *RichText {
	return &RichText{tpl: tpl}
}

// Add appends a text run with the given formatting properties.
// If props is zero-valued, the text is inserted without any style wrapper.
func (rt *RichText) Add(text string, props TextProps) *RichText {
	escaped := html.EscapeString(text)
	if isZeroProps(props) {
		rt.fragments = append(rt.fragments, rtFragment{text: escaped})
	} else {
		p := props
		rt.fragments = append(rt.fragments, rtFragment{text: escaped, props: &p})
	}
	return rt
}

// AddPlain appends unstyled text.
func (rt *RichText) AddPlain(text string) *RichText {
	rt.fragments = append(rt.fragments, rtFragment{text: html.EscapeString(text)})
	return rt
}

// AddStyled appends text wrapped in a named character style from the ODT template.
func (rt *RichText) AddStyled(text, style string) *RichText {
	rt.fragments = append(rt.fragments, rtFragment{
		text:          html.EscapeString(text),
		explicitStyle: style,
	})
	return rt
}

// Merge appends all fragments from another RichText into rt.
func (rt *RichText) Merge(other *RichText) *RichText {
	rt.fragments = append(rt.fragments, other.fragments...)
	return rt
}

func isZeroProps(p TextProps) bool {
	return !p.Bold && !p.Italic && p.Underline == "" && !p.Strike &&
		p.Color == "" && p.Size == 0 && p.Font == "" && !p.Superscript && !p.Subscript
}

func (rt *RichText) build() string {
	var sb strings.Builder
	for _, f := range rt.fragments {
		switch {
		case f.explicitStyle != "":
			fmt.Fprintf(&sb, `<text:span text:style-name="%s">%s</text:span>`,
				f.explicitStyle, f.text)
		case f.props != nil:
			name := rt.tpl.registerTextStyle(*f.props)
			fmt.Fprintf(&sb, `<text:span text:style-name="%s">%s</text:span>`,
				name, f.text)
		default:
			sb.WriteString(f.text)
		}
	}
	return sb.String()
}

// String implements fmt.Stringer. Called by text/template during rendering.
func (rt *RichText) String() string {
	return rt.build()
}

// RichTextParagraph builds one or more complete <text:p> paragraphs for
// block-level insertion.  Use with the {{p ...}} shorthand in the template.
//
// Usage:
//
//	rp := godtpl.NewRichTextParagraph(tpl)
//	rt := godtpl.NewRichText(tpl)
//	rt.Add("Bold heading", godtpl.TextProps{Bold: true})
//	rp.Add(rt, "Heading_20_2")
//	context["header"] = rp
//
// In the .odt template (block-level, strips surrounding <text:p>):
//
//	{{p .header }}
type RichTextParagraph struct {
	tpl *Template
	xml string
}

// NewRichTextParagraph creates a new empty RichTextParagraph.
func NewRichTextParagraph(tpl *Template) *RichTextParagraph {
	return &RichTextParagraph{tpl: tpl}
}

// Add appends a paragraph.  content may be a *RichText or any fmt.Stringer.
// paraStyle is an optional named paragraph style from the template document.
func (rp *RichTextParagraph) Add(content fmt.Stringer, paraStyle string) {
	styleAttr := ""
	if paraStyle != "" {
		styleAttr = fmt.Sprintf(` text:style-name="%s"`, paraStyle)
	}
	rp.xml += fmt.Sprintf(`<text:p%s>%s</text:p>`, styleAttr, content.String())
}

// String implements fmt.Stringer.
func (rp *RichTextParagraph) String() string {
	return rp.xml
}

// R is a convenience alias for RichText (mirrors the Python docxtpl naming).
type R = RichText

// RP is a convenience alias for RichTextParagraph.
type RP = RichTextParagraph

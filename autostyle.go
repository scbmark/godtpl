package godtpl

import (
	"fmt"
	"sort"
	"strings"
)

// TextProps holds character formatting properties for a RichText run.
type TextProps struct {
	Bold        bool
	Italic      bool
	Underline   string // "" = none, "solid", "dotted", etc.
	Strike      bool
	Color       string  // hex color with or without leading "#"
	Size        float64 // font size in points, 0 = unset
	Font        string  // font family, "" = unset
	Superscript bool
	Subscript   bool
}

// styleKey returns a canonical string key for deduplicating auto-styles.
func styleKey(p TextProps) string {
	var parts []string
	if p.Bold {
		parts = append(parts, "bold")
	}
	if p.Italic {
		parts = append(parts, "italic")
	}
	if p.Underline != "" {
		parts = append(parts, "underline="+p.Underline)
	}
	if p.Strike {
		parts = append(parts, "strike")
	}
	if p.Color != "" {
		parts = append(parts, "color="+p.Color)
	}
	if p.Size > 0 {
		parts = append(parts, fmt.Sprintf("size=%.2f", p.Size))
	}
	if p.Font != "" {
		parts = append(parts, "font="+p.Font)
	}
	if p.Superscript {
		parts = append(parts, "superscript")
	}
	if p.Subscript {
		parts = append(parts, "subscript")
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

// registerTextStyle registers a TextProps and returns the generated style name.
// Subsequent calls with equivalent props return the same name.
func (t *Template) registerTextStyle(props TextProps) string {
	key := styleKey(props)
	if name, ok := t.styleKeyToName[key]; ok {
		return name
	}
	t.autoStyleSeq++
	name := fmt.Sprintf("odttpl_T%d", t.autoStyleSeq)
	t.styleKeyToName[key] = name
	t.styleNameProps[name] = props
	return name
}

// buildAutoStylesXML returns XML fragments for all registered auto text styles.
func (t *Template) buildAutoStylesXML() string {
	if len(t.styleKeyToName) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, name := range t.styleKeyToName {
		props := t.styleNameProps[name]
		var tp []string

		if props.Bold {
			tp = append(tp, `fo:font-weight="bold" fo:font-weight-asian="bold" fo:font-weight-complex="bold"`)
		}
		if props.Italic {
			tp = append(tp, `fo:font-style="italic" fo:font-style-asian="italic" fo:font-style-complex="italic"`)
		}
		if props.Underline != "" {
			uStyle := props.Underline
			if uStyle == "single" {
				uStyle = "solid"
			}
			tp = append(tp, fmt.Sprintf(
				`style:text-underline-style="%s" style:text-underline-width="auto" style:text-underline-color="font-color"`,
				uStyle,
			))
		}
		if props.Strike {
			tp = append(tp, `style:text-line-through-style="solid"`)
		}
		if props.Color != "" {
			c := props.Color
			if !strings.HasPrefix(c, "#") {
				c = "#" + c
			}
			tp = append(tp, fmt.Sprintf(`fo:color="%s"`, c))
		}
		if props.Size > 0 {
			tp = append(tp, fmt.Sprintf(
				`fo:font-size="%.1fpt" style:font-size-asian="%.1fpt" style:font-size-complex="%.1fpt"`,
				props.Size, props.Size, props.Size,
			))
		}
		if props.Font != "" {
			tp = append(tp, fmt.Sprintf(
				`fo:font-family="%s" style:font-family-asian="%s" style:font-family-complex="%s"`,
				props.Font, props.Font, props.Font,
			))
		}
		if props.Superscript {
			tp = append(tp, `style:text-position="super 58%"`)
		}
		if props.Subscript {
			tp = append(tp, `style:text-position="sub 58%"`)
		}

		fmt.Fprintf(&sb,
			`<style:style style:name="%s" style:family="text"><style:text-properties %s/></style:style>`,
			name,
			strings.Join(tp, " "),
		)
	}
	return sb.String()
}

// injectAutoStyles injects automatic text styles into content.xml.
func (t *Template) injectAutoStyles(contentXML string) string {
	stylesXML := t.buildAutoStylesXML()
	if stylesXML == "" {
		return contentXML
	}
	// Handle self-closing form: <office:automatic-styles/>
	contentXML = strings.ReplaceAll(
		contentXML,
		"<office:automatic-styles/>",
		"<office:automatic-styles>"+stylesXML+"</office:automatic-styles>",
	)
	// Handle expanded form: insert before closing tag
	contentXML = strings.Replace(
		contentXML,
		"</office:automatic-styles>",
		stylesXML+"</office:automatic-styles>",
		1,
	)
	return contentXML
}

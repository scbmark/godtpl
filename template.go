// Package godtpl renders OpenDocument Text (.odt) files as Go templates.
//
// An ODT file is a ZIP archive whose main content lives in content.xml.
// This package treats that XML as a Go text/template, renders it with a
// user-supplied context map, and writes the result back into a new ZIP.
//
// # Basic usage
//
//	tpl, err := godtpl.New("template.odt")
//	if err != nil { ... }
//	err = tpl.Render(map[string]any{
//	    "company": "ACME",
//	    "items":   []map[string]any{...},
//	})
//	if err != nil { ... }
//	err = tpl.SaveTo("output.odt")
//
// # Template syntax
//
// Templates use Go's text/template syntax.  Variables in the context map are
// accessed with a leading dot:
//
//	{{ .company }}          simple substitution
//	{{ range .items }}      loop
//	  {{ .name }}
//	{{ end }}
//	{{ if .show }} … {{ end }}   conditional
//
// To escape a literal {{ write {_{ and }_} for }}:
//
//	{_{ and }_}  →  {{ and }}  in the output
//
// # Shorthand prefixes
//
// To control an entire ODF element (e.g. a table row) from a template tag,
// add a shorthand prefix to strip the surrounding element:
//
//	{%tr range .items %}   or   {{tr range .items }}   →  {{ range .items }}  (strips <table:table-row>)
//	{%tr end %}            or   {{tr end }}             →  {{ end }}
//	{%tc STMT %}           or   {{tc STMT }}             →  controls <table:table-cell>
//	{%p  STMT %}           or   {{p  STMT }}             →  controls <text:p>
//	{%s  STMT %}           or   {{s  STMT }}             →  controls <text:span>
//
// # Special context types
//
//   - [NewListing]       – multi-line text with \n, \t, \a, \f support
//   - [NewRichText]      – inline text with bold, italic, color, etc.
//   - [NewRichTextParagraph] – block-level formatted paragraphs
//   - [NewInlineImage]   – embed an image
//   - [(*Template).NewSubdoc] – embed another ODT file
package godtpl

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

// Template is the central object.  It holds the original ODT bytes and
// accumulates rendering state.  A single Template may be rendered multiple
// times with different contexts.
type Template struct {
	templateData []byte // original ODT ZIP bytes, never mutated

	// per-render state (reset at the start of each Render call)
	modifiedFiles  map[string][]byte
	extraImages    map[string][]byte // image filename → bytes
	styleKeyToName map[string]string // styleKey(props) → style name
	styleNameProps map[string]TextProps
	listStyleXML   map[string]string
	paraKeyToName  map[string]string
	paraNameProps  map[string]ParagraphStyleProps
	autoStyleSeq   int
	subdocList     []*Subdoc
	subdocCounter  int

	IsRendered bool
}

// RenderOptions controls optional render behavior.
type RenderOptions struct {
	AutoEscape bool
}

// New loads an ODT template from a file.
func New(path string) (*Template, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("godtpl: reading %q: %w", path, err)
	}
	return newFromBytes(data), nil
}

// NewFromReader loads an ODT template from an io.Reader.
func NewFromReader(r io.Reader) (*Template, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("godtpl: reading template: %w", err)
	}
	return newFromBytes(data), nil
}

func newFromBytes(data []byte) *Template {
	return &Template{
		templateData:   data,
		modifiedFiles:  make(map[string][]byte),
		extraImages:    make(map[string][]byte),
		styleKeyToName: make(map[string]string),
		styleNameProps: make(map[string]TextProps),
		listStyleXML:   make(map[string]string),
		paraKeyToName:  make(map[string]string),
		paraNameProps:  make(map[string]ParagraphStyleProps),
	}
}

// ── ZIP helpers ───────────────────────────────────────────────────────────────

func (t *Template) zipReader() (*zip.Reader, error) {
	return zip.NewReader(bytes.NewReader(t.templateData), int64(len(t.templateData)))
}

func (t *Template) readZipEntry(name string) (string, error) {
	r, err := t.zipReader()
	if err != nil {
		return "", err
	}
	for _, f := range r.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}
	return "", fmt.Errorf("godtpl: %q not found in archive", name)
}

func (t *Template) hasZipEntry(name string) bool {
	r, err := t.zipReader()
	if err != nil {
		return false
	}
	for _, f := range r.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

// ContentXML returns the raw content.xml from the template (before patching).
func (t *Template) ContentXML() (string, error) {
	return t.readZipEntry("content.xml")
}

// StylesXML returns the raw styles.xml from the template (before patching).
func (t *Template) StylesXML() (string, error) {
	return t.readZipEntry("styles.xml")
}

// ── Subdoc registry ───────────────────────────────────────────────────────────

func (t *Template) registerSubdoc(sd *Subdoc) {
	for _, existing := range t.subdocList {
		if existing == sd {
			return
		}
	}
	t.subdocList = append(t.subdocList, sd)
}

// ── Rendering ────────────────────────────────────────────────────────────────

// Render renders the template with the supplied context map and stores the
// result internally.  Call SaveTo or Save afterwards to write the output.
func (t *Template) Render(ctx map[string]any) error {
	return t.RenderWithOptions(ctx, RenderOptions{})
}

// RenderWithOptions renders the template with the supplied context map and options.
func (t *Template) RenderWithOptions(ctx map[string]any, opts RenderOptions) error {
	// Reset per-render state.
	t.modifiedFiles = make(map[string][]byte)
	t.extraImages = make(map[string][]byte)
	t.styleKeyToName = make(map[string]string)
	t.styleNameProps = make(map[string]TextProps)
	t.listStyleXML = make(map[string]string)
	t.paraKeyToName = make(map[string]string)
	t.paraNameProps = make(map[string]ParagraphStyleProps)
	t.autoStyleSeq = 0
	t.subdocList = nil
	t.subdocCounter = 1

	// Reset any Subdoc objects found in the context.
	resetContextSubdocs(ctx)
	renderCtx := prepareContext(ctx, opts.AutoEscape).(map[string]any)

	// ── content.xml ──────────────────────────────────────────────────────────
	contentXML, err := t.buildXMLPart("content.xml", renderCtx)
	if err != nil {
		return fmt.Errorf("godtpl: rendering content.xml: %w", err)
	}

	// Inject auto-styles generated during rendering (e.g. by RichText).
	if len(t.styleKeyToName) > 0 || len(t.listStyleXML) > 0 || len(t.paraNameProps) > 0 {
		contentXML = t.injectAutoStyles(contentXML)
	}

	// Merge auto-styles and images from any embedded Subdocs.
	for _, sd := range t.subdocList {
		if s := sd.getAutoStylesXML(); s != "" {
			contentXML = strings.Replace(contentXML,
				"</office:automatic-styles>",
				s+"</office:automatic-styles>",
				1,
			)
		}
		for path, data := range sd.renderedImages {
			fname := strings.TrimPrefix(path, "Pictures/")
			t.extraImages[fname] = data
		}
	}
	t.modifiedFiles["content.xml"] = []byte(contentXML)

	// ── styles.xml (optional) ────────────────────────────────────────────────
	if t.hasZipEntry("styles.xml") {
		stylesXML, err := t.buildXMLPart("styles.xml", renderCtx)
		if err != nil {
			return fmt.Errorf("godtpl: rendering styles.xml: %w", err)
		}
		t.modifiedFiles["styles.xml"] = []byte(stylesXML)
	}

	// ── META-INF/manifest.xml (images) ───────────────────────────────────────
	if len(t.extraImages) > 0 && t.hasZipEntry("META-INF/manifest.xml") {
		manifestXML, err := t.readZipEntry("META-INF/manifest.xml")
		if err == nil {
			t.modifiedFiles["META-INF/manifest.xml"] =
				[]byte(updateManifest(manifestXML, t.extraImages))
		}
	}

	t.IsRendered = true
	return nil
}

// buildXMLPart reads, patches and renders a single XML part (content.xml or
// styles.xml).
func (t *Template) buildXMLPart(name string, ctx map[string]any) (string, error) {
	raw, err := t.readZipEntry(name)
	if err != nil {
		return "", err
	}
	patched := patchXML(raw)
	rendered, err := t.renderXML(patched, ctx)
	if err != nil {
		return "", err
	}
	if err := checkWellFormed(rendered, name); err != nil {
		return "", err
	}
	return rendered, nil
}

// renderXML executes the Go text/template on the patched XML string.
func (t *Template) renderXML(src string, ctx map[string]any) (string, error) {
	// Insert newlines before <text:p for better error line numbers.
	src = strings.ReplaceAll(src, "<text:p ", "\n<text:p ")
	src = strings.ReplaceAll(src, "<text:p>", "\n<text:p>")
	src = markLoopIterations(src)

	funcMap := template.FuncMap{
		// xml_escape: escape a string for safe insertion into XML.
		"xml_escape": html.EscapeString,
		// xml_safe: no-op identity for values that are already valid XML.
		"xml_safe": func(s string) string { return s },
	}

	tmpl, err := template.New("odt").Option("missingkey=zero").Funcs(funcMap).Parse(src)
	if err != nil {
		return "", fmt.Errorf("parse error: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("execute error: %w", err)
	}

	dst := buf.String()

	// Replace "<no value>" that text/template emits for nil values with an
	// empty string.  A nil context value should produce no output, not the
	// literal string "<no value>" which is invalid inside XML.
	dst = strings.ReplaceAll(dst, "<no value>", "")

	// Remove the helper newlines we added before <text:p.
	dst = strings.ReplaceAll(dst, "\n<text:p ", "<text:p ")
	dst = strings.ReplaceAll(dst, "\n<text:p>", "<text:p>")

	// Restore escaped literals: {_{ → {{, }_} → }}, {_% → {%, %_} → %}
	dst = strings.ReplaceAll(dst, "{_{", "{{")
	dst = strings.ReplaceAll(dst, "}_}", "}}")
	dst = strings.ReplaceAll(dst, "{_%", "{%")
	dst = strings.ReplaceAll(dst, "%_}", "%}")

	dst = resolveListing(dst)
	dst = continueNumberingInLoopLists(dst)
	dst = mergeConsecutiveLists(dst)
	dst = removeOrphanedSpanClosings(dst)
	return dst, nil
}

func checkWellFormed(xmlText, partName string) error {
	dec := xml.NewDecoder(strings.NewReader(xmlText))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf(
				"rendered %s is not well-formed XML: %v. A common cause is a template tag that crosses an ODF element boundary. Use the element-level shorthands to align loop boundaries with the repeated element: {%%tr %%} for <table:table-row>, {%%tc %%} for <table:table-cell>, {%%p %%} for <text:p>, {%%s %%} for <text:span>, {%%li %%} for <text:list-item>",
				partName,
				err,
			)
		}
	}
}

type escapedString string

func (s escapedString) String() string {
	return string(s)
}

func prepareContext(v any, autoEscape bool) any {
	if !autoEscape || v == nil {
		return v
	}
	if _, ok := v.(fmt.Stringer); ok {
		return v
	}
	switch val := v.(type) {
	case string:
		return escapedString(html.EscapeString(val))
	case map[string]any:
		cloned := make(map[string]any, len(val))
		for k, item := range val {
			cloned[k] = prepareContext(item, autoEscape)
		}
		return cloned
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = prepareContext(rv.Index(i).Interface(), autoEscape)
		}
		return out
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return v
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			out[iter.Key().String()] = prepareContext(iter.Value().Interface(), autoEscape)
		}
		return out
	default:
		return v
	}
}

var reRootVariable = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])\.\s*([A-Za-z_][A-Za-z0-9_]*)`)

// GetUndeclaredVariables returns sorted root-level variable names referenced by content.xml.
func (t *Template) GetUndeclaredVariables() ([]string, error) {
	raw, err := t.readZipEntry("content.xml")
	if err != nil {
		return nil, err
	}
	patched := patchXML(raw)
	seen := make(map[string]bool)
	for _, block := range extractTemplateBlocks(patched) {
		for _, match := range reRootVariable.FindAllStringSubmatch(block, -1) {
			if len(match) >= 2 {
				seen[match[1]] = true
			}
		}
	}

	var vars []string
	for name := range seen {
		vars = append(vars, name)
	}
	sort.Strings(vars)
	return vars, nil
}

func extractTemplateBlocks(src string) []string {
	var blocks []string
	for i := 0; i < len(src); i++ {
		if i+1 >= len(src) || src[i] != '{' {
			continue
		}
		endDelim := ""
		switch src[i+1] {
		case '{':
			endDelim = "}}"
		case '%':
			endDelim = "%}"
		case '#':
			endDelim = "#}"
		}
		if endDelim == "" {
			continue
		}
		end := strings.Index(src[i+2:], endDelim)
		if end < 0 {
			continue
		}
		end = i + 2 + end + len(endDelim)
		blocks = append(blocks, src[i:end])
		i = end - 1
	}
	return blocks
}

// ── Save ──────────────────────────────────────────────────────────────────────

// SaveTo writes the rendered ODT to path.
func (t *Template) SaveTo(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("godtpl: creating %q: %w", path, err)
	}
	defer f.Close()
	return t.Save(f)
}

// Save writes the rendered ODT to w.
func (t *Template) Save(w io.Writer) error {
	r, err := t.zipReader()
	if err != nil {
		return fmt.Errorf("godtpl: reading template ZIP: %w", err)
	}

	zw := zip.NewWriter(w)
	defer zw.Close()

	existing := make(map[string]bool, len(r.File))
	for _, f := range r.File {
		existing[f.Name] = true
	}

	// Write all original entries, substituting modified ones.
	for _, f := range r.File {
		if modified, ok := t.modifiedFiles[f.Name]; ok {
			// Write modified content via CreateHeader (re-compresses).
			fw, err := zw.CreateHeader(&f.FileHeader)
			if err != nil {
				return err
			}
			if _, err := fw.Write(modified); err != nil {
				return err
			}
		} else {
			// Copy unmodified entries verbatim (raw) so that the mimetype
			// entry keeps its original flags: no data descriptor, no extra
			// field, CRC in the local header – as required by the ODF spec.
			rc, err := f.OpenRaw()
			if err != nil {
				return err
			}
			fw, err := zw.CreateRaw(&f.FileHeader)
			if err != nil {
				return err
			}
			if _, err = io.Copy(fw, rc); err != nil {
				return err
			}
		}
	}

	// Append any new image files.
	for imgName, imgData := range t.extraImages {
		path := "Pictures/" + imgName
		if existing[path] {
			continue
		}
		fw, err := zw.Create(path)
		if err != nil {
			return err
		}
		if _, err := fw.Write(imgData); err != nil {
			return err
		}
	}

	return nil
}

// ── Utility ───────────────────────────────────────────────────────────────────

// resetContextSubdocs resets all *Subdoc values found anywhere in ctx so they
// get fresh render prefixes.
func resetContextSubdocs(ctx map[string]any) {
	for _, v := range ctx {
		resetValue(v)
	}
}

func resetValue(v any) {
	switch val := v.(type) {
	case *Subdoc:
		val.reset()
	case []any:
		for _, item := range val {
			resetValue(item)
		}
	case map[string]any:
		resetContextSubdocs(val)
	}
}

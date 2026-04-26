package godtpl_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scbmark/godtpl"
)

// ── Helpers ───────────────────────────────────────────────────────────────────

const contentXMLTmpl = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content
    xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
    xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
    xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
    xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
    xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
    office:version="1.3">
  <office:automatic-styles>%s</office:automatic-styles>
  <office:body>
    <office:text>%s</office:text>
  </office:body>
</office:document-content>`

const manifestXML = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
                   manifest:version="1.3">
  <manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>
  <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`

// makeODT builds a minimal in-memory ODT file.
func makeODT(body, autoStyles string) []byte {
	content := fmt.Sprintf(contentXMLTmpl, autoStyles, body)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, data string) {
		w, _ := zw.Create(name)
		io.WriteString(w, data)
	}
	add("mimetype", "application/vnd.oasis.opendocument.text")
	add("content.xml", content)
	add("META-INF/manifest.xml", manifestXML)
	zw.Close()
	return buf.Bytes()
}

// makeODTFile writes a minimal ODT to a temp file and returns its path.
func makeODTFile(t *testing.T, body, autoStyles string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "template.odt")
	if err := os.WriteFile(path, makeODT(body, autoStyles), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// contentXMLFrom extracts content.xml from an ODT byte slice.
func contentXMLFrom(data []byte) string {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	for _, f := range r.File {
		if f.Name == "content.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			return string(b)
		}
	}
	return ""
}

// render is a convenience wrapper: create Template, render, return content.xml.
func render(t *testing.T, body string, ctx map[string]any) string {
	t.Helper()
	path := makeODTFile(t, body, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := tpl.Render(ctx); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.Save(&buf); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return contentXMLFrom(buf.Bytes())
}

// ── Tests: simple variable substitution ─────────────────────────────────────

func TestSimpleVariable(t *testing.T) {
	xml := render(t,
		`<text:p>Hello {{ .name }}!</text:p>`,
		map[string]any{"name": "World"},
	)
	if !strings.Contains(xml, "Hello World!") {
		t.Errorf("expected 'Hello World!' in output, got:\n%s", xml)
	}
}

func TestVariableXMLEscape(t *testing.T) {
	// Users can call xml_escape to safely insert untrusted strings.
	xml := render(t,
		`<text:p>{{ xml_escape .name }}</text:p>`,
		map[string]any{"name": "<b>danger</b>"},
	)
	if strings.Contains(xml, "<b>") {
		t.Errorf("expected HTML to be escaped, got:\n%s", xml)
	}
	if !strings.Contains(xml, "&lt;b&gt;") {
		t.Errorf("expected &lt;b&gt; in output, got:\n%s", xml)
	}
}

// ── Tests: table row loop ────────────────────────────────────────────────────

func TestLoopTableRow(t *testing.T) {
	body := `<table:table>
  <table:table-row><table:table-cell><text:p>{%tr range .items %}</text:p></table:table-cell></table:table-row>
  <table:table-row>
    <table:table-cell><text:p>{{ .name }}</text:p></table:table-cell>
    <table:table-cell><text:p>{{ .value }}</text:p></table:table-cell>
  </table:table-row>
  <table:table-row><table:table-cell><text:p>{%tr end %}</text:p></table:table-cell></table:table-row>
</table:table>`

	items := []map[string]any{
		{"name": "Alpha", "value": "1"},
		{"name": "Beta", "value": "2"},
	}
	xml := render(t, body, map[string]any{"items": items})
	for _, want := range []string{"Alpha", "Beta", "1", "2"} {
		if !strings.Contains(xml, want) {
			t.Errorf("expected %q in output", want)
		}
	}
}

// ── Tests: Listing ───────────────────────────────────────────────────────────

func TestListingNewline(t *testing.T) {
	xml := render(t,
		`<text:p>{{ .body }}</text:p>`,
		map[string]any{"body": godtpl.NewListing("Line1\nLine2")},
	)
	if !strings.Contains(xml, "<text:line-break/>") {
		t.Errorf("expected <text:line-break/> in output, got:\n%s", xml)
	}
}

func TestListingTab(t *testing.T) {
	xml := render(t,
		`<text:p>{{ .body }}</text:p>`,
		map[string]any{"body": godtpl.NewListing("col1\tcol2")},
	)
	if !strings.Contains(xml, "<text:tab/>") {
		t.Errorf("expected <text:tab/> in output, got:\n%s", xml)
	}
}

// ── Tests: RichText ──────────────────────────────────────────────────────────

func TestRichTextBold(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, _ := godtpl.New(path)

	rt := godtpl.NewRichText(tpl)
	rt.Add("Bold text", godtpl.TextProps{Bold: true})

	tpl.Render(map[string]any{"name": rt})
	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, `fo:font-weight="bold"`) {
		t.Errorf("expected bold style in output, got:\n%s", xml)
	}
	if !strings.Contains(xml, "Bold text") {
		t.Errorf("expected 'Bold text' in output")
	}
}

func TestRichTextColor(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, _ := godtpl.New(path)

	rt := godtpl.NewRichText(tpl)
	rt.Add("Coloured", godtpl.TextProps{Color: "#FF0000"})

	tpl.Render(map[string]any{"name": rt})
	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, `fo:color="#FF0000"`) {
		t.Errorf("expected fo:color in output, got:\n%s", xml)
	}
}

func TestRichTextNamedStyle(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, _ := godtpl.New(path)

	rt := godtpl.NewRichText(tpl)
	rt.AddStyled("Styled", "Emphasis")

	tpl.Render(map[string]any{"name": rt})
	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, `text:style-name="Emphasis"`) {
		t.Errorf("expected Emphasis style in output, got:\n%s", xml)
	}
}

// ── Tests: conditional ────────────────────────────────────────────────────────

func TestConditionalTrue(t *testing.T) {
	body := `<text:p>{%p if .show %}</text:p><text:p>Visible</text:p><text:p>{%p end %}</text:p>`
	xml := render(t, body, map[string]any{"show": true})
	if !strings.Contains(xml, "Visible") {
		t.Errorf("expected 'Visible' in output, got:\n%s", xml)
	}
}

func TestConditionalFalse(t *testing.T) {
	body := `<text:p>{%p if .show %}</text:p><text:p>Visible</text:p><text:p>{%p end %}</text:p>`
	xml := render(t, body, map[string]any{"show": false})
	if strings.Contains(xml, "Visible") {
		t.Errorf("expected 'Visible' to be absent, got:\n%s", xml)
	}
}

// ── Tests: SaveTo (file path) ────────────────────────────────────────────────

func TestSaveToFile(t *testing.T) {
	src := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, _ := godtpl.New(src)
	tpl.Render(map[string]any{"name": "FileTest"})

	out := filepath.Join(t.TempDir(), "output.odt")
	if err := tpl.SaveTo(out); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	data, _ := os.ReadFile(out)
	xml := contentXMLFrom(data)
	if !strings.Contains(xml, "FileTest") {
		t.Errorf("expected 'FileTest' in output, got:\n%s", xml)
	}
}

// ── Tests: multi-render ──────────────────────────────────────────────────────

func TestMultiRender(t *testing.T) {
	src := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, _ := godtpl.New(src)

	var buf1, buf2 bytes.Buffer

	tpl.Render(map[string]any{"name": "First"})
	tpl.Save(&buf1)

	tpl.Render(map[string]any{"name": "Second"})
	tpl.Save(&buf2)

	xml1 := contentXMLFrom(buf1.Bytes())
	xml2 := contentXMLFrom(buf2.Bytes())

	if !strings.Contains(xml1, "First") {
		t.Errorf("first render: expected 'First', got:\n%s", xml1)
	}
	if !strings.Contains(xml2, "Second") {
		t.Errorf("second render: expected 'Second', got:\n%s", xml2)
	}
	if strings.Contains(xml2, "First") {
		t.Errorf("second render: unexpected 'First' in output")
	}
}

// ── Tests: Subdoc ─────────────────────────────────────────────────────────────

func TestSubdocBasic(t *testing.T) {
	masterBody := `<text:p text:style-name="P1">{{p .mysdoc }}</text:p>`
	masterPath := makeODTFile(t, masterBody, "")

	subBody := `<text:p text:style-name="P1">Hello from subdoc</text:p>` +
		`<text:p text:style-name="P1">Second paragraph</text:p>`
	subPath := makeODTFile(t, subBody, "")

	tpl, _ := godtpl.New(masterPath)
	sd, err := tpl.NewSubdoc(subPath)
	if err != nil {
		t.Fatalf("NewSubdoc: %v", err)
	}

	tpl.Render(map[string]any{"mysdoc": sd})
	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, "Hello from subdoc") {
		t.Errorf("expected subdoc content in output, got:\n%s", xml)
	}
	if !strings.Contains(xml, "Second paragraph") {
		t.Errorf("expected 'Second paragraph' in output")
	}
}

func TestSubdocAutoStylesMerged(t *testing.T) {
	masterBody := `<text:p text:style-name="P1">{{p .mysdoc }}</text:p>`
	masterPath := makeODTFile(t, masterBody, "")

	subAutoStyles := `<style:style style:name="P1" style:family="paragraph">` +
		`<style:text-properties fo:font-weight="bold"/></style:style>`
	subBody := `<text:p text:style-name="P1">Bold paragraph</text:p>`
	subPath := makeODTFile(t, subBody, subAutoStyles)

	tpl, _ := godtpl.New(masterPath)
	sd, _ := tpl.NewSubdoc(subPath)
	tpl.Render(map[string]any{"mysdoc": sd})

	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, `fo:font-weight="bold"`) {
		t.Errorf("expected bold style in output, got:\n%s", xml)
	}
	if !strings.Contains(xml, "odttpl_sd1_P1") {
		t.Errorf("expected prefixed style name, got:\n%s", xml)
	}
}

func TestSubdocStyleNoCollision(t *testing.T) {
	masterBody := `<text:p>{{p .sd1 }}</text:p><text:p>{{p .sd2 }}</text:p>`
	masterPath := makeODTFile(t, masterBody, "")

	commonStyle := `<style:style style:name="P1" style:family="paragraph">` +
		`<style:text-properties fo:font-weight="bold"/></style:style>`
	sub1Path := makeODTFile(t, `<text:p text:style-name="P1">From sub1</text:p>`, commonStyle)
	sub2Path := makeODTFile(t, `<text:p text:style-name="P1">From sub2</text:p>`, commonStyle)

	tpl, _ := godtpl.New(masterPath)
	sd1, _ := tpl.NewSubdoc(sub1Path)
	sd2, _ := tpl.NewSubdoc(sub2Path)
	tpl.Render(map[string]any{"sd1": sd1, "sd2": sd2})

	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())

	if !strings.Contains(xml, "odttpl_sd1_P1") {
		t.Errorf("expected odttpl_sd1_P1 in output")
	}
	if !strings.Contains(xml, "odttpl_sd2_P1") {
		t.Errorf("expected odttpl_sd2_P1 in output")
	}
}

func TestSubdocMultiRender(t *testing.T) {
	masterBody := `<text:p>{{p .mysdoc }}</text:p>`
	masterPath := makeODTFile(t, masterBody, "")

	subAutoStyles := `<style:style style:name="P1" style:family="paragraph">` +
		`<style:text-properties fo:font-weight="bold"/></style:style>`
	subBody := `<text:p text:style-name="P1">Content</text:p>`
	subPath := makeODTFile(t, subBody, subAutoStyles)

	tpl, _ := godtpl.New(masterPath)
	sd, _ := tpl.NewSubdoc(subPath)

	for i := 0; i < 3; i++ {
		tpl.Render(map[string]any{"mysdoc": sd})
		var buf bytes.Buffer
		tpl.Save(&buf)
		xml := contentXMLFrom(buf.Bytes())

		if !strings.Contains(xml, "Content") {
			t.Errorf("render %d: expected 'Content' in output", i+1)
		}
		if !strings.Contains(xml, "odttpl_sd1_P1") {
			t.Errorf("render %d: expected odttpl_sd1_P1 in output", i+1)
		}
	}
}

func TestNewSubdocReturnsSubdoc(t *testing.T) {
	masterPath := makeODTFile(t, "<text:p/>", "")
	tpl, _ := godtpl.New(masterPath)
	sd, err := tpl.NewSubdoc("")
	if err != nil {
		t.Fatalf("NewSubdoc: %v", err)
	}
	if sd == nil {
		t.Error("expected non-nil Subdoc")
	}
}

// ── Tests: NewFromReader ──────────────────────────────────────────────────────

func TestNewFromReader(t *testing.T) {
	data := makeODT(`<text:p>{{ .name }}</text:p>`, "")
	tpl, err := godtpl.NewFromReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewFromReader: %v", err)
	}
	tpl.Render(map[string]any{"name": "Reader"})
	var buf bytes.Buffer
	tpl.Save(&buf)
	xml := contentXMLFrom(buf.Bytes())
	if !strings.Contains(xml, "Reader") {
		t.Errorf("expected 'Reader' in output, got:\n%s", xml)
	}
}

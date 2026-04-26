package godtpl_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/scbmark/godtpl"
)

type rawXML string

func (r rawXML) String() string {
	return string(r)
}

func wwNum1ListOpenTags(xml string) []string {
	return regexp.MustCompile(`<text:list\b[^>]*text:style-name="WWNum1"[^>]*>`).FindAllString(xml, -1)
}

func TestRenderWithOptionsAutoEscape(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .name }}</text:p>`, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = tpl.RenderWithOptions(
		map[string]any{"name": "<b>danger</b>"},
		godtpl.RenderOptions{AutoEscape: true},
	)
	if err != nil {
		t.Fatalf("RenderWithOptions: %v", err)
	}

	var buf bytes.Buffer
	if err := tpl.Save(&buf); err != nil {
		t.Fatalf("Save: %v", err)
	}
	xml := contentXMLFrom(buf.Bytes())
	if strings.Contains(xml, "<b>") {
		t.Fatalf("expected HTML to be escaped, got:\n%s", xml)
	}
	if !strings.Contains(xml, "&lt;b&gt;") {
		t.Fatalf("expected escaped HTML in output, got:\n%s", xml)
	}
}

func TestGetUndeclaredVariables(t *testing.T) {
	path := makeODTFile(t, `<text:p>Hello {{ .name }}</text:p><text:p>{{ .company.title }}</text:p>`, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	vars, err := tpl.GetUndeclaredVariables()
	if err != nil {
		t.Fatalf("GetUndeclaredVariables: %v", err)
	}
	got := strings.Join(vars, ",")
	if got != "company,name" {
		t.Fatalf("expected company,name, got %q", got)
	}
}

func TestRichTextParagraphBreakInsideSpan(t *testing.T) {
	path := makeODTFile(t, `<text:p><text:span text:style-name="Emphasis">{{ .x }}</text:span></text:p>`, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	rt := godtpl.NewRichText(tpl)
	rt.Add("AAA\aBBB", godtpl.TextProps{Size: 14})
	if err := tpl.Render(map[string]any{"x": rt}); err != nil {
		t.Fatalf("Render: %v", err)
	}

	var buf bytes.Buffer
	if err := tpl.Save(&buf); err != nil {
		t.Fatalf("Save: %v", err)
	}
	xml := contentXMLFrom(buf.Bytes())
	if strings.Count(xml, "<text:p ")+strings.Count(xml, "<text:p>") < 2 {
		t.Fatalf("expected paragraph split in output, got:\n%s", xml)
	}
	if !strings.Contains(xml, "AAA") || !strings.Contains(xml, "BBB") {
		t.Fatalf("expected both text fragments in output, got:\n%s", xml)
	}
	if strings.Count(xml, "odttpl_T1") < 2 {
		t.Fatalf("expected auto style to survive both sides of paragraph split, got:\n%s", xml)
	}
}

func TestListItemShorthandLoop(t *testing.T) {
	body := `<text:list text:style-name="WWNum1">
  <text:list-item><text:p>{%li range .items %}</text:p></text:list-item>
  <text:list-item><text:p>{{ . }}</text:p></text:list-item>
  <text:list-item><text:p>{%li end %}</text:p></text:list-item>
</text:list>`

	xml := render(t, body, map[string]any{"items": []string{"one", "two", "three"}})
	for _, want := range []string{"one", "two", "three"} {
		if !strings.Contains(xml, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, xml)
		}
	}
}

func TestBlockShorthandStripsPlaceholderParagraph(t *testing.T) {
	body := `<text:p text:style-name="P1">{{block .content }}</text:p>`
	xml := render(t, body, map[string]any{
		"content": rawXML(`<text:p>from block</text:p><text:list text:style-name="WWNum1"><text:list-item><text:p>item</text:p></text:list-item></text:list>`),
	})

	if !strings.Contains(xml, "<text:p>from block</text:p>") {
		t.Fatalf("expected inserted paragraph in output, got:\n%s", xml)
	}
	if strings.Contains(xml, "{{block") {
		t.Fatalf("expected block shorthand to be resolved, got:\n%s", xml)
	}
}

func TestLoopListsContinueNumberingAfterFirstList(t *testing.T) {
	body := `<text:p>{%p range .images %}</text:p>
<text:list text:style-name="WWNum1">
  <text:list-item><text:p>{{ .img1.content }}</text:p></text:list-item>
</text:list>
<text:p>between</text:p>
<text:list text:style-name="WWNum1">
  <text:list-item><text:p>{{ .img2.content }}</text:p></text:list-item>
</text:list>
<text:p>page break placeholder</text:p>
<text:p>{%p end %}</text:p>`

	xml := render(t, body, map[string]any{
		"images": []map[string]any{
			{"img1": map[string]any{"content": "one"}, "img2": map[string]any{"content": "two"}},
			{"img1": map[string]any{"content": "three"}, "img2": map[string]any{"content": "four"}},
		},
	})
	tags := wwNum1ListOpenTags(xml)
	if len(tags) != 4 {
		t.Fatalf("expected 4 list tags, got %d in:\n%s", len(tags), xml)
	}
	if strings.Contains(tags[0], `text:continue-numbering="true"`) {
		t.Fatalf("expected first list not to continue numbering, got %q", tags[0])
	}
	for i, tag := range tags[1:] {
		if !strings.Contains(tag, `text:continue-numbering="true"`) {
			t.Fatalf("expected list %d to continue numbering, got %q", i+2, tag)
		}
	}
}

func TestLoopListContinuationDoesNotAffectListsOutsideLoop(t *testing.T) {
	body := `<text:list text:style-name="WWNum1">
  <text:list-item><text:p>outside before</text:p></text:list-item>
</text:list>
<text:p>outside before separator</text:p>
<text:p>{%p range .items %}</text:p>
<text:list text:style-name="WWNum1">
  <text:list-item><text:p>{{ . }}</text:p></text:list-item>
</text:list>
<text:p>inside separator</text:p>
<text:p>{%p end %}</text:p>
<text:p>outside after separator</text:p>
<text:list text:style-name="WWNum1">
  <text:list-item><text:p>outside after</text:p></text:list-item>
</text:list>`

	xml := render(t, body, map[string]any{"items": []string{"one", "two"}})
	tags := wwNum1ListOpenTags(xml)
	if len(tags) != 4 {
		t.Fatalf("expected 4 list tags, got %d in:\n%s", len(tags), xml)
	}
	if strings.Contains(tags[0], `text:continue-numbering="true"`) {
		t.Fatalf("expected outside-before list not to continue numbering, got %q", tags[0])
	}
	if strings.Contains(tags[1], `text:continue-numbering="true"`) {
		t.Fatalf("expected first loop list not to continue numbering, got %q", tags[1])
	}
	if !strings.Contains(tags[2], `text:continue-numbering="true"`) {
		t.Fatalf("expected second loop list to continue numbering, got %q", tags[2])
	}
	if strings.Contains(tags[3], `text:continue-numbering="true"`) {
		t.Fatalf("expected outside-after list not to continue numbering, got %q", tags[3])
	}
}

func TestLoopListContinuationPreservesRestartIntent(t *testing.T) {
	body := `<text:p>{%p range .items %}</text:p>
<text:list text:style-name="WWNum1">
  <text:list-item text:start-value="4"><text:p>{{ . }}</text:p></text:list-item>
</text:list>
<text:p>between</text:p>
<text:p>{%p end %}</text:p>`

	xml := render(t, body, map[string]any{"items": []string{"one", "two"}})
	tags := wwNum1ListOpenTags(xml)
	if len(tags) != 2 {
		t.Fatalf("expected 2 list tags, got %d in:\n%s", len(tags), xml)
	}
	for _, tag := range tags {
		if strings.Contains(tag, `text:continue-numbering="true"`) {
			t.Fatalf("expected restart-intent lists not to continue numbering, got %q", tag)
		}
	}
	if !strings.Contains(xml, `text:start-value="4"`) {
		t.Fatalf("expected start-value to survive in output, got:\n%s", xml)
	}
}

func TestRenderFailsOnMalformedXMLWithHelpfulMessage(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .broken }}</text:p>`, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = tpl.Render(map[string]any{"broken": rawXML(`</text:p>`)})
	if err == nil {
		t.Fatal("expected Render to fail on malformed XML")
	}
	msg := err.Error()
	if !strings.Contains(msg, "well-formed XML") {
		t.Fatalf("expected well-formed XML error, got %q", msg)
	}
	if !strings.Contains(msg, "{%li %}") {
		t.Fatalf("expected shorthand guidance in error, got %q", msg)
	}
}

func TestInlineImageComputesMissingHeightFromWidth(t *testing.T) {
	path := makeODTFile(t, `<text:p>{{ .logo }}</text:p>`, "")
	tpl, err := godtpl.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	img, err := godtpl.NewInlineImageFromReader(tpl, bytes.NewReader([]byte{
		0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n',
		0, 0, 0, 13, 'I', 'H', 'D', 'R',
		0, 0, 0, 200,
		0, 0, 0, 100,
		8, 2, 0, 0, 0,
		0, 0, 0, 0,
	}), "png")
	if err != nil {
		t.Fatalf("NewInlineImageFromReader: %v", err)
	}
	img.Width = "4cm"

	if err := tpl.Render(map[string]any{"logo": img}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.Save(&buf); err != nil {
		t.Fatalf("Save: %v", err)
	}
	xml := contentXMLFrom(buf.Bytes())
	if !strings.Contains(xml, `svg:width="4cm"`) || !strings.Contains(xml, `svg:height="2cm"`) {
		t.Fatalf("expected proportional image sizing in output, got:\n%s", xml)
	}
}

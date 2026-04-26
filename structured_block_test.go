package godtpl_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/scbmark/godtpl"
)

func renderBlock(t *testing.T, tpl *godtpl.Template, block *godtpl.StructuredBlock) string {
	t.Helper()
	if err := tpl.Render(map[string]any{"content": block}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.Save(&buf); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return contentXMLFrom(buf.Bytes())
}

func TestStructuredBlockSimpleParagraphOnly(t *testing.T) {
	tpl, err := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	block := godtpl.NewStructuredBlock(tpl)
	if err := block.AddParagraph("Just one paragraph", godtpl.ParagraphOptions{}); err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}

	xml := renderBlock(t, tpl, block)
	if !strings.Contains(xml, "<text:p>Just one paragraph</text:p>") {
		t.Fatalf("expected block paragraph in output, got:\n%s", xml)
	}
}

func TestStructuredBlockParagraphThenListThenParagraph(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	_ = block.AddParagraph("before", godtpl.ParagraphOptions{})
	_ = block.AddListItem("item-1", godtpl.ListItemOptions{})
	_ = block.AddListItem("item-2", godtpl.ListItemOptions{})
	_ = block.AddParagraph("after", godtpl.ParagraphOptions{})

	xml := renderBlock(t, tpl, block)
	beforeIdx := strings.Index(xml, "before")
	listIdx := strings.Index(xml, "<text:list ")
	afterIdx := strings.Index(xml, "after")
	if beforeIdx < 0 || listIdx < 0 || afterIdx < 0 || !(beforeIdx < listIdx && listIdx < afterIdx) {
		t.Fatalf("expected paragraph/list/paragraph ordering, got:\n%s", xml)
	}
}

func TestStructuredBlockNestedNumberedList(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	_ = block.AddListItem("L1-a", godtpl.ListItemOptions{Level: 1})
	_ = block.AddListItem("L2-a", godtpl.ListItemOptions{Level: 2})
	_ = block.AddListItem("L3-a", godtpl.ListItemOptions{Level: 3})

	xml := renderBlock(t, tpl, block)
	if strings.Count(xml, "<text:list ") < 3 {
		t.Fatalf("expected nested lists in output, got:\n%s", xml)
	}
}

func TestStructuredBlockContinuationParagraphs(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	_ = block.AddListItem("main text", godtpl.ListItemOptions{})
	_ = block.AddParagraph("continuation one", godtpl.ParagraphOptions{InListItem: true})
	_ = block.AddParagraph("continuation two", godtpl.ParagraphOptions{InListItem: true})

	xml := renderBlock(t, tpl, block)
	if !strings.Contains(xml, "main text") || !strings.Contains(xml, "continuation one") || !strings.Contains(xml, "continuation two") {
		t.Fatalf("expected continuation paragraphs inside list item, got:\n%s", xml)
	}
}

func TestStructuredBlockLevelSkipReturnsError(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p/>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	if err := block.AddListItem("top", godtpl.ListItemOptions{Level: 1}); err != nil {
		t.Fatalf("AddListItem: %v", err)
	}
	if err := block.AddListItem("jump", godtpl.ListItemOptions{Level: 3}); err == nil {
		t.Fatal("expected level skip to return an error")
	}
}

func TestStructuredBlockParagraphWithoutOpenListItemReturnsError(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p/>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	if err := block.AddParagraph("orphan", godtpl.ParagraphOptions{InListItem: true}); err == nil {
		t.Fatal("expected in-list-item paragraph without an open item to return an error")
	}
}

func TestStructuredBlockParagraphIndentRegistersStyle(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	if err := block.AddParagraph("indented", godtpl.ParagraphOptions{MarginLeft: "2cm", TextIndent: "-0.5cm"}); err != nil {
		t.Fatalf("AddParagraph: %v", err)
	}

	xml := renderBlock(t, tpl, block)
	if !strings.Contains(xml, `fo:margin-left="2cm"`) || !strings.Contains(xml, `fo:text-indent="-0.5cm"`) {
		t.Fatalf("expected generated paragraph style in output, got:\n%s", xml)
	}
}

func TestStructuredBlockBulletListStyle(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	bullets, err := godtpl.NewBulletListStyle(tpl, []godtpl.BulletLevelSpec{
		{BulletChar: "•"},
		{BulletChar: "◦", SpaceBefore: "1cm", MinLabelWidth: "0.4cm"},
	}, "")
	if err != nil {
		t.Fatalf("NewBulletListStyle: %v", err)
	}
	block := godtpl.NewStructuredBlock(tpl, bullets)
	_ = block.AddListItem("first", godtpl.ListItemOptions{Level: 1})
	_ = block.AddListItem("second", godtpl.ListItemOptions{Level: 2})

	xml := renderBlock(t, tpl, block)
	if !strings.Contains(xml, `text:bullet-char="•"`) || !strings.Contains(xml, `text:bullet-char="◦"`) {
		t.Fatalf("expected bullet list style definitions in output, got:\n%s", xml)
	}
}

func TestStructuredBlockSplitResumesNestedContinuation(t *testing.T) {
	tpl, _ := godtpl.New(makeODTFile(t, `<text:p>before</text:p><text:p>{{block .content }}</text:p><text:p>after</text:p>`, ""))
	block := godtpl.NewStructuredBlock(tpl)
	_ = block.AddListItem("L1-a", godtpl.ListItemOptions{Level: 1})
	_ = block.AddListItem("L2-a", godtpl.ListItemOptions{Level: 2})
	_ = block.AddParagraph("split note", godtpl.ParagraphOptions{})
	_ = block.AddListItem("L2-b", godtpl.ListItemOptions{Level: 2})
	_ = block.AddListItem("L1-b", godtpl.ListItemOptions{Level: 1})

	xml := renderBlock(t, tpl, block)
	if !strings.Contains(xml, `text:continue-numbering="true"`) {
		t.Fatalf("expected resumed list segments to continue numbering, got:\n%s", xml)
	}
}

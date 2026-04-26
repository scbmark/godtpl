package godtpl

import (
	"fmt"
	"html"
	"strings"
)

// StructuredBlockError reports invalid StructuredBlock builder usage.
type StructuredBlockError struct {
	Message string
}

func (e *StructuredBlockError) Error() string {
	return e.Message
}

// LabelFollowedBy controls numbered-list label alignment behavior.
type LabelFollowedBy string

const (
	LabelFollowedByListTab LabelFollowedBy = "listtab"
	LabelFollowedBySpace   LabelFollowedBy = "space"
	LabelFollowedByNothing LabelFollowedBy = "nothing"
	LabelFollowedByNewline LabelFollowedBy = "newline"
)

// BulletLevelSpec defines one bullet list level.
type BulletLevelSpec struct {
	BulletChar    string
	SpaceBefore   string
	MinLabelWidth string
}

// LevelSpec defines one numbered list level.
type LevelSpec struct {
	Format          string
	Suffix          string
	Prefix          string
	DisplayLevels   int
	FirstLineIndent string
	IndentAt        string
	LabelFollowedBy LabelFollowedBy
	TabStopAt       string
	StartValue      int
}

// ParagraphOptions configures AddParagraph.
type ParagraphOptions struct {
	ParaStyle  string
	InListItem bool
	MarginLeft string
	TextIndent string
}

// ListItemOptions configures AddListItem.
type ListItemOptions struct {
	Level             int
	ListStyle         any
	ParaStyle         string
	ContinueNumbering *bool
}

// NumberedListStyle is a programmatic ODF list-style definition.
type NumberedListStyle struct {
	tpl    *Template
	Name   string
	Levels []LevelSpec
}

// BulletListStyle is a programmatic ODF bullet list-style definition.
type BulletListStyle struct {
	tpl    *Template
	Name   string
	Levels []BulletLevelSpec
}

func defaultLevelSpec() LevelSpec {
	return LevelSpec{
		Format:          "1",
		Suffix:          ".",
		DisplayLevels:   1,
		FirstLineIndent: "-0.5cm",
		IndentAt:        "0.5cm",
		LabelFollowedBy: LabelFollowedByListTab,
		StartValue:      1,
	}
}

func defaultBulletLevelSpec() BulletLevelSpec {
	return BulletLevelSpec{
		BulletChar:    "•",
		SpaceBefore:   "0.5cm",
		MinLabelWidth: "0.5cm",
	}
}

// NewNumberedListStyle creates and registers a numbered list style.
func NewNumberedListStyle(tpl *Template, levels []LevelSpec, name string) (*NumberedListStyle, error) {
	if len(levels) == 0 {
		return nil, &StructuredBlockError{Message: "NumberedListStyle requires at least one level"}
	}
	normalized := make([]LevelSpec, len(levels))
	for i, level := range levels {
		spec := defaultLevelSpec()
		if level.Format != "" {
			spec.Format = level.Format
		}
		if level.Prefix != "" {
			spec.Prefix = level.Prefix
		}
		if level.Suffix != "" {
			spec.Suffix = level.Suffix
		}
		if level.DisplayLevels != 0 {
			spec.DisplayLevels = level.DisplayLevels
		}
		if level.FirstLineIndent != "" {
			spec.FirstLineIndent = level.FirstLineIndent
		}
		if level.IndentAt != "" {
			spec.IndentAt = level.IndentAt
		}
		if level.LabelFollowedBy != "" {
			spec.LabelFollowedBy = level.LabelFollowedBy
		}
		if level.TabStopAt != "" {
			spec.TabStopAt = level.TabStopAt
		}
		if level.StartValue != 0 {
			spec.StartValue = level.StartValue
		}
		normalized[i] = spec
	}
	if name == "" {
		name = tpl.nextListStyleName()
	}
	style := &NumberedListStyle{tpl: tpl, Name: name, Levels: normalized}
	tpl.registerListStyle(style.Name, style.XML())
	return style, nil
}

// NewBulletListStyle creates and registers a bullet list style.
func NewBulletListStyle(tpl *Template, levels []BulletLevelSpec, name string) (*BulletListStyle, error) {
	if len(levels) == 0 {
		return nil, &StructuredBlockError{Message: "BulletListStyle requires at least one level"}
	}
	normalized := make([]BulletLevelSpec, len(levels))
	for i, level := range levels {
		spec := defaultBulletLevelSpec()
		if level.BulletChar != "" {
			spec.BulletChar = level.BulletChar
		}
		if level.SpaceBefore != "" {
			spec.SpaceBefore = level.SpaceBefore
		}
		if level.MinLabelWidth != "" {
			spec.MinLabelWidth = level.MinLabelWidth
		}
		normalized[i] = spec
	}
	if name == "" {
		name = tpl.nextListStyleName()
	}
	style := &BulletListStyle{tpl: tpl, Name: name, Levels: normalized}
	tpl.registerListStyle(style.Name, style.XML())
	return style, nil
}

func (s *NumberedListStyle) XML() string {
	var b strings.Builder
	fmt.Fprintf(&b, `<text:list-style style:name="%s">`, s.Name)
	for i, spec := range s.Levels {
		numFormat := spec.Format
		if numFormat == "一" {
			numFormat = "一, 二, 三, ..."
		}
		if spec.LabelFollowedBy == "" {
			spec.LabelFollowedBy = LabelFollowedByListTab
		}
		fmt.Fprintf(&b, `<text:list-level-style-number text:level="%d"`, i+1)
		fmt.Fprintf(&b, ` style:num-format="%s"`, html.EscapeString(numFormat))
		if spec.Prefix != "" {
			fmt.Fprintf(&b, ` style:num-prefix="%s"`, html.EscapeString(spec.Prefix))
		}
		if spec.Suffix != "" {
			fmt.Fprintf(&b, ` style:num-suffix="%s"`, html.EscapeString(spec.Suffix))
		}
		if spec.DisplayLevels > 1 {
			fmt.Fprintf(&b, ` text:display-levels="%d"`, spec.DisplayLevels)
		}
		if spec.StartValue > 1 {
			fmt.Fprintf(&b, ` text:start-value="%d"`, spec.StartValue)
		}
		b.WriteString(`><style:list-level-properties text:list-level-position-and-space-mode="label-alignment">`)
		fmt.Fprintf(&b, `<style:list-level-label-alignment text:label-followed-by="%s" fo:margin-left="%s" fo:text-indent="%s"`,
			html.EscapeString(string(spec.LabelFollowedBy)),
			html.EscapeString(spec.IndentAt),
			html.EscapeString(spec.FirstLineIndent),
		)
		if spec.LabelFollowedBy == LabelFollowedByListTab {
			tabStop := spec.TabStopAt
			if tabStop == "" {
				tabStop = spec.IndentAt
			}
			fmt.Fprintf(&b, ` text:list-tab-stop-position="%s"`, html.EscapeString(tabStop))
		}
		b.WriteString(`/></style:list-level-properties></text:list-level-style-number>`)
	}
	b.WriteString(`</text:list-style>`)
	return b.String()
}

func (s *BulletListStyle) XML() string {
	var b strings.Builder
	fmt.Fprintf(&b, `<text:list-style style:name="%s">`, s.Name)
	for i, spec := range s.Levels {
		fmt.Fprintf(&b, `<text:list-level-style-bullet text:level="%d" text:bullet-char="%s">`, i+1, html.EscapeString(spec.BulletChar))
		b.WriteString(`<style:list-level-properties text:list-level-position-and-space-mode="label-alignment">`)
		fmt.Fprintf(&b, `<style:list-level-label-alignment text:label-followed-by="listtab" fo:margin-left="%s" fo:text-indent="-%s"/>`,
			html.EscapeString(spec.SpaceBefore),
			html.EscapeString(spec.MinLabelWidth),
		)
		b.WriteString(`</style:list-level-properties></text:list-level-style-bullet>`)
	}
	b.WriteString(`</text:list-style>`)
	return b.String()
}

type paragraphNode struct {
	text       any
	paraStyle  string
	inListItem bool
	marginLeft string
	textIndent string
}

type listItemNode struct {
	text         any
	level        int
	listStyle    string
	paraStyle    string
	continuation []*paragraphNode
	nested       []*listGroup
}

type listGroup struct {
	styleName         string
	continueNumbering bool
	items             []*listItemNode
}

type suspendedListContext struct {
	styles []string
}

// StructuredBlock builds mixed paragraph and nested list XML.
type StructuredBlock struct {
	tpl                  *Template
	defaultListStyle     any
	defaultStyleObj      *NumberedListStyle
	nodes                []any
	listStack            []*listGroup
	currentItem          *listItemNode
	suspendedListContext *suspendedListContext
	referencedStyles     []any
}

// NewStructuredBlock creates a new StructuredBlock builder.
func NewStructuredBlock(tpl *Template, defaultListStyle ...any) *StructuredBlock {
	var style any
	if len(defaultListStyle) > 0 {
		style = defaultListStyle[0]
	}
	sb := &StructuredBlock{
		tpl:              tpl,
		defaultListStyle: style,
	}
	switch style.(type) {
	case *NumberedListStyle, *BulletListStyle:
		sb.trackStyle(style)
	}
	return sb
}

// AddParagraph appends a paragraph.
func (b *StructuredBlock) AddParagraph(text any, opts ParagraphOptions) error {
	node := &paragraphNode{
		text:       text,
		paraStyle:  opts.ParaStyle,
		inListItem: opts.InListItem,
		marginLeft: opts.MarginLeft,
		textIndent: opts.TextIndent,
	}
	if opts.InListItem {
		if b.currentItem == nil {
			return &StructuredBlockError{Message: "add_paragraph(in_list_item=true) called without an open list-item"}
		}
		b.currentItem.continuation = append(b.currentItem.continuation, node)
		return nil
	}
	b.suspendListContext()
	b.resetLiveListContext()
	b.nodes = append(b.nodes, node)
	return nil
}

// AddListItem appends a list item at the given level.
func (b *StructuredBlock) AddListItem(text any, opts ListItemOptions) error {
	level := opts.Level
	if level == 0 {
		level = 1
	}
	if level < 1 {
		return &StructuredBlockError{Message: fmt.Sprintf("level must be >= 1, got %d", level)}
	}

	switch style := opts.ListStyle.(type) {
	case *NumberedListStyle, *BulletListStyle:
		b.trackStyle(style)
	}
	styleName, err := b.resolveStyle(opts.ListStyle)
	if err != nil {
		return err
	}
	if styleName == "" {
		styleName = b.defaultStyleName()
	}

	if len(b.listStack) == 0 {
		resumed := b.resumeSuspendedContext(level, styleName, opts.ContinueNumbering)
		if !resumed && opts.ContinueNumbering != nil && *opts.ContinueNumbering {
			return &StructuredBlockError{Message: "continue_numbering=true called without a compatible suspended list context"}
		}
		if !resumed {
			b.suspendedListContext = nil
		}
	}

	if level > len(b.listStack)+1 {
		return &StructuredBlockError{Message: fmt.Sprintf("level skip from %d to %d; intermediate levels must be added first", len(b.listStack), level)}
	}

	item := &listItemNode{
		text:      text,
		level:     level,
		listStyle: styleName,
		paraStyle: opts.ParaStyle,
	}

	var currentGroup *listGroup
	if level == len(b.listStack)+1 {
		continueNumbering := false
		if opts.ContinueNumbering != nil {
			continueNumbering = *opts.ContinueNumbering
		}
		currentGroup = b.openGroup(level, styleName, continueNumbering, false)
	} else {
		b.listStack = b.listStack[:level]
		currentGroup = b.listStack[level-1]
		startNewSegment := currentGroup.styleName != styleName || (opts.ContinueNumbering != nil && len(currentGroup.items) > 0)
		if startNewSegment {
			continueNumbering := true
			if opts.ContinueNumbering != nil {
				continueNumbering = *opts.ContinueNumbering
			}
			currentGroup = b.openGroup(level, styleName, continueNumbering, true)
		}
	}

	currentGroup.items = append(currentGroup.items, item)
	b.currentItem = item
	return nil
}

// CloseList explicitly closes the current resumable list context.
func (b *StructuredBlock) CloseList() {
	b.suspendListContext()
	b.resetLiveListContext()
	b.suspendedListContext = nil
}

func (b *StructuredBlock) resetLiveListContext() {
	b.listStack = nil
	b.currentItem = nil
}

func (b *StructuredBlock) suspendListContext() {
	if len(b.listStack) == 0 {
		return
	}
	styles := make([]string, len(b.listStack))
	for i, group := range b.listStack {
		styles[i] = group.styleName
	}
	b.suspendedListContext = &suspendedListContext{styles: styles}
}

func (b *StructuredBlock) openGroup(level int, styleName string, continueNumbering bool, replaceCurrent bool) *listGroup {
	group := &listGroup{
		styleName:         styleName,
		continueNumbering: continueNumbering,
	}
	if level == 1 {
		b.nodes = append(b.nodes, group)
	} else {
		parent := b.listStack[level-2].items[len(b.listStack[level-2].items)-1]
		parent.nested = append(parent.nested, group)
	}
	if replaceCurrent {
		b.listStack[level-1] = group
	} else {
		b.listStack = append(b.listStack, group)
	}
	return group
}

func (b *StructuredBlock) resumeSuspendedContext(targetLevel int, targetStyleName string, continueNumbering *bool) bool {
	context := b.suspendedListContext
	if context == nil || !isResumeCompatible(context, targetLevel, targetStyleName) {
		return false
	}
	resumeContinue := continueNumbering == nil || *continueNumbering
	topStyle := targetStyleName
	if targetLevel > 1 {
		topStyle = context.styles[0]
	}
	currentGroup := &listGroup{
		styleName:         topStyle,
		continueNumbering: targetLevel == 1 && resumeContinue || targetLevel > 1,
	}
	b.nodes = append(b.nodes, currentGroup)
	b.listStack = []*listGroup{currentGroup}
	b.currentItem = nil

	for level := 1; level < targetLevel; level++ {
		wrapper := &listItemNode{level: level}
		currentGroup.items = append(currentGroup.items, wrapper)
		b.currentItem = wrapper

		nextStyle := targetStyleName
		if level+1 != targetLevel {
			nextStyle = context.styles[level]
		}
		nested := &listGroup{
			styleName: nextStyle,
			continueNumbering: func() bool {
				if level+1 == targetLevel {
					return resumeContinue
				}
				return true
			}(),
		}
		wrapper.nested = append(wrapper.nested, nested)
		currentGroup = nested
		b.listStack = append(b.listStack, currentGroup)
	}
	return true
}

func isResumeCompatible(context *suspendedListContext, targetLevel int, targetStyleName string) bool {
	depth := len(context.styles)
	if targetLevel < 1 || targetLevel > depth+1 {
		return false
	}
	if targetLevel <= depth {
		return context.styles[targetLevel-1] == targetStyleName
	}
	return true
}

func (b *StructuredBlock) resolveStyle(style any) (string, error) {
	switch v := style.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case *NumberedListStyle:
		return v.Name, nil
	case *BulletListStyle:
		return v.Name, nil
	default:
		return "", &StructuredBlockError{Message: fmt.Sprintf("unsupported list_style type: %T", style)}
	}
}

func (b *StructuredBlock) trackStyle(style any) {
	for _, existing := range b.referencedStyles {
		if existing == style {
			return
		}
	}
	b.referencedStyles = append(b.referencedStyles, style)
}

func (b *StructuredBlock) defaultStyleName() string {
	if resolved, err := b.resolveStyle(b.defaultListStyle); err == nil && resolved != "" {
		return resolved
	}
	if b.defaultStyleObj == nil {
		levels := make([]LevelSpec, 5)
		for i := range levels {
			spec := defaultLevelSpec()
			spec.DisplayLevels = i + 1
			levels[i] = spec
		}
		style, _ := NewNumberedListStyle(b.tpl, levels, "")
		b.defaultStyleObj = style
		b.trackStyle(style)
	}
	return b.defaultStyleObj.Name
}

func (b *StructuredBlock) renderInline(text any) string {
	switch v := text.(type) {
	case nil:
		return ""
	case *RichText:
		return v.build()
	case RichText:
		return v.build()
	case string:
		return html.EscapeString(v)
	default:
		return html.EscapeString(fmt.Sprint(v))
	}
}

func (b *StructuredBlock) renderParagraph(node *paragraphNode) string {
	styleName := node.paraStyle
	if styleName == "" && (node.marginLeft != "" || node.textIndent != "") {
		styleName = b.tpl.registerParaStyle(ParagraphStyleProps{
			MarginLeft: node.marginLeft,
			TextIndent: node.textIndent,
		})
	}
	styleAttr := ""
	if styleName != "" {
		styleAttr = fmt.Sprintf(` text:style-name="%s"`, styleName)
	}
	return fmt.Sprintf(`<text:p%s>%s</text:p>`, styleAttr, b.renderInline(node.text))
}

func (b *StructuredBlock) renderItem(item *listItemNode) string {
	var out strings.Builder
	out.WriteString(`<text:list-item>`)
	if item.text != nil {
		out.WriteString(b.renderParagraph(&paragraphNode{text: item.text, paraStyle: item.paraStyle}))
	}
	for _, cont := range item.continuation {
		out.WriteString(b.renderParagraph(cont))
	}
	for _, nested := range item.nested {
		out.WriteString(b.renderGroup(nested))
	}
	out.WriteString(`</text:list-item>`)
	return out.String()
}

func (b *StructuredBlock) renderGroup(group *listGroup) string {
	continueValue := "false"
	if group.continueNumbering {
		continueValue = "true"
	}
	var out strings.Builder
	fmt.Fprintf(&out, `<text:list text:style-name="%s" text:continue-numbering="%s">`, group.styleName, continueValue)
	for _, item := range group.items {
		out.WriteString(b.renderItem(item))
	}
	out.WriteString(`</text:list>`)
	return out.String()
}

func (b *StructuredBlock) build() string {
	b.resetLiveListContext()
	for _, style := range b.referencedStyles {
		switch v := style.(type) {
		case *NumberedListStyle:
			b.tpl.registerListStyle(v.Name, v.XML())
		case *BulletListStyle:
			b.tpl.registerListStyle(v.Name, v.XML())
		}
	}
	var out strings.Builder
	for _, node := range b.nodes {
		switch v := node.(type) {
		case *paragraphNode:
			out.WriteString(b.renderParagraph(v))
		case *listGroup:
			out.WriteString(b.renderGroup(v))
		}
	}
	return out.String()
}

// String implements fmt.Stringer.
func (b *StructuredBlock) String() string {
	return b.build()
}

// SB is a convenience alias for StructuredBlock.
type SB = StructuredBlock

// NLS is a convenience alias for NumberedListStyle.
type NLS = NumberedListStyle

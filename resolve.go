package godtpl

import (
	"fmt"
	"regexp"
	"strings"
)

const listRestartMarker = "__ODTTPL_LIST_RESTART__"

var (
	reParagraph         = regexp.MustCompile(`(?s)<text:p[^>]*>.*?</text:p>`)
	reParagraphOpen     = regexp.MustCompile(`<text:p([^>]*)>`)
	reSpanToken         = regexp.MustCompile(`<text:span(?:\s[^>]*)?>|<text:span\s*/>|</text:span>|<[^>]+>`)
	reListToken         = regexp.MustCompile(`(<text:list\b(?:\s[^>]*)?>|</text:list>)`)
	reListOpen          = regexp.MustCompile(`^<text:list\b(?:\s[^>]*)?>$`)
	reListOpenPrefix    = regexp.MustCompile(`<text:list\b(?:\s[^>]*)?>`)
	reListStyleAttr     = regexp.MustCompile(`\btext:style-name="([^"]*)"`)
	reListContinueAttr  = regexp.MustCompile(`\btext:continue-numbering=`)
	reLoopMarker        = regexp.MustCompile(`<!--ODTTPL_LOOP_(START|END):([0-9]+)-->`)
	reFirstListItemOpen = regexp.MustCompile(`<text:list-item\b[^>]*>`)
	reTemplateAction    = regexp.MustCompile(`{{-?.*?-?}}`)
	reContinueFalseAttr = regexp.MustCompile(`\btext:continue-numbering="(?:false|0)"`)
)

func resolveListing(xml string) string {
	return reParagraph.ReplaceAllStringFunc(xml, func(para string) string {
		openMatch := reParagraphOpen.FindStringSubmatchIndex(para)
		if len(openMatch) < 4 {
			return para
		}
		paraAttrs := para[openMatch[2]:openMatch[3]]
		openEnd := openMatch[1]
		inner := para[openEnd : len(para)-len("</text:p>")]

		var out strings.Builder
		out.WriteString(para[:openEnd])
		spanStack := make([]string, 0, 8)
		pos := 0
		for _, loc := range reSpanToken.FindAllStringIndex(inner, -1) {
			if loc[0] > pos {
				out.WriteString(splitListingText(inner[pos:loc[0]], paraAttrs, spanStack))
			}
			tag := inner[loc[0]:loc[1]]
			switch {
			case strings.HasPrefix(tag, "<text:span") && strings.HasSuffix(tag, "/>"):
			case tag == "</text:span>":
				if len(spanStack) > 0 {
					spanStack = spanStack[:len(spanStack)-1]
				}
			case strings.HasPrefix(tag, "<text:span"):
				spanStack = append(spanStack, tag)
			}
			out.WriteString(tag)
			pos = loc[1]
		}
		if pos < len(inner) {
			out.WriteString(splitListingText(inner[pos:], paraAttrs, spanStack))
		}
		out.WriteString("</text:p>")
		return out.String()
	})
}

func splitListingText(text, paraAttrs string, openSpans []string) string {
	text = strings.ReplaceAll(text, "\t", "<text:tab/>")
	if strings.ContainsAny(text, "\a\f") {
		closeSpans := strings.Repeat("</text:span>", len(openSpans))
		reopenSpans := strings.Join(openSpans, "")
		text = strings.ReplaceAll(text, "\a", closeSpans+"</text:p><text:p"+paraAttrs+">"+reopenSpans)
		text = strings.ReplaceAll(text, "\f", closeSpans+"</text:p><text:p><text:soft-page-break/></text:p><text:p"+paraAttrs+">"+reopenSpans)
	}
	text = strings.ReplaceAll(text, "\n", "<text:line-break/>")
	return text
}

func markLoopIterations(xml string) string {
	var out strings.Builder
	stack := make([]string, 0, 8)
	pos := 0
	loopCounter := 0

	for _, loc := range reTemplateAction.FindAllStringIndex(xml, -1) {
		out.WriteString(xml[pos:loc[0]])
		tag := xml[loc[0]:loc[1]]
		action := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(tag, "{{"), "}}"))
		action = strings.TrimSpace(strings.TrimPrefix(action, "-"))
		action = strings.TrimSpace(strings.TrimSuffix(action, "-"))
		fields := strings.Fields(action)
		keyword := ""
		if len(fields) > 0 {
			keyword = fields[0]
		}

		switch keyword {
		case "range":
			loopCounter++
			loopID := fmt.Sprintf("%d", loopCounter)
			stack = append(stack, "range:"+loopID)
			out.WriteString(tag)
			out.WriteString("<!--ODTTPL_LOOP_START:" + loopID + "-->")
		case "if", "with", "block", "define":
			stack = append(stack, keyword)
			out.WriteString(tag)
		case "end":
			if len(stack) > 0 {
				last := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if strings.HasPrefix(last, "range:") {
					out.WriteString("<!--ODTTPL_LOOP_END:" + strings.TrimPrefix(last, "range:") + "-->")
				}
			}
			out.WriteString(tag)
		default:
			out.WriteString(tag)
		}
		pos = loc[1]
	}
	out.WriteString(xml[pos:])
	return out.String()
}

func continueNumberingInLoopLists(xml string) string {
	if !strings.Contains(xml, "ODTTPL_LOOP_") {
		return xml
	}

	activeLoops := make([]string, 0, 8)
	seenStylesByLoop := make(map[string]map[string]bool)
	var out strings.Builder
	pos := 0

	for _, loc := range reLoopMarker.FindAllStringSubmatchIndex(xml, -1) {
		out.WriteString(continueNumberingInActiveLoop(
			xml[pos:loc[0]],
			activeLoops,
			seenStylesByLoop,
		))
		kind := xml[loc[2]:loc[3]]
		loopID := xml[loc[4]:loc[5]]
		switch kind {
		case "START":
			activeLoops = append(activeLoops, loopID)
			if _, ok := seenStylesByLoop[loopID]; !ok {
				seenStylesByLoop[loopID] = make(map[string]bool)
			}
		case "END":
			if len(activeLoops) > 0 && activeLoops[len(activeLoops)-1] == loopID {
				activeLoops = activeLoops[:len(activeLoops)-1]
			} else {
				for i := len(activeLoops) - 1; i >= 0; i-- {
					if activeLoops[i] == loopID {
						activeLoops = append(activeLoops[:i], activeLoops[i+1:]...)
						break
					}
				}
			}
		}
		pos = loc[1]
	}
	out.WriteString(continueNumberingInActiveLoop(xml[pos:], activeLoops, seenStylesByLoop))
	return out.String()
}

func continueNumberingInActiveLoop(xml string, activeLoops []string, seenStylesByLoop map[string]map[string]bool) string {
	if len(activeLoops) == 0 || !strings.Contains(xml, "<text:list") {
		return xml
	}
	loopID := activeLoops[len(activeLoops)-1]
	seenStyles, ok := seenStylesByLoop[loopID]
	if !ok {
		seenStyles = make(map[string]bool)
		seenStylesByLoop[loopID] = seenStyles
	}
	return continueNumberingInListFragment(xml, seenStyles)
}

func continueNumberingInListFragment(xml string, seenStyles map[string]bool) string {
	parts := reListToken.Split(xml, -1)
	tokens := reListToken.FindAllString(xml, -1)

	var out strings.Builder
	out.WriteString(parts[0])
	var listParts []string
	depth := 0

	for i, tok := range tokens {
		switch {
		case reListOpen.MatchString(tok):
			if depth == 0 {
				listParts = []string{tok}
			} else {
				listParts = append(listParts, tok)
			}
			depth++
		case tok == "</text:list>" && depth > 0:
			depth--
			listParts = append(listParts, tok)
			if depth == 0 {
				out.WriteString(continueNumberingInListBlock(strings.Join(listParts, ""), seenStyles))
				listParts = nil
			}
		case depth > 0:
			listParts = append(listParts, tok)
		default:
			out.WriteString(tok)
		}

		if depth > 0 {
			listParts = append(listParts, parts[i+1])
		} else {
			out.WriteString(parts[i+1])
		}
	}

	if len(listParts) > 0 {
		out.WriteString(strings.Join(listParts, ""))
	}
	return out.String()
}

func continueNumberingInListBlock(listXML string, seenStyles map[string]bool) string {
	open := reListOpenPrefix.FindString(listXML)
	if open == "" {
		return listXML
	}
	style := ""
	if sm := reListStyleAttr.FindStringSubmatch(open); len(sm) >= 2 {
		style = sm[1]
	}
	styleWasSeen := seenStyles[style]
	seenStyles[style] = true

	if !styleWasSeen || reListContinueAttr.MatchString(open) || listHasRestartIntent(open, listXML) {
		return listXML
	}
	continued := strings.Replace(open, "<text:list", `<text:list text:continue-numbering="true"`, 1)
	return continued + listXML[len(open):]
}

func listHasRestartIntent(openTag, listXML string) bool {
	if strings.Contains(openTag, `text:start-value=`) || reContinueFalseAttr.MatchString(openTag) {
		return true
	}
	firstItem := reFirstListItemOpen.FindString(listXML)
	return firstItem != "" && strings.Contains(firstItem, `text:start-value=`)
}

func mergeConsecutiveLists(xml string) string {
	parts := reListToken.Split(xml, -1)
	tokens := reListToken.FindAllString(xml, -1)

	var out strings.Builder
	depth := 0
	styleStack := make([]string, 0, 8)
	mergeableStack := make([]bool, 0, 8)
	pendingCloseStyle := ""
	pendingCloseMergeable := false

	flushPending := func() {
		if pendingCloseStyle != "" || pendingCloseMergeable {
			out.WriteString("</text:list>")
			pendingCloseStyle = ""
			pendingCloseMergeable = false
		}
	}

	out.WriteString(parts[0])
	for i, tok := range tokens {
		switch {
		case reListOpen.MatchString(tok):
			style := ""
			if sm := reListStyleAttr.FindStringSubmatch(tok); len(sm) >= 2 {
				style = sm[1]
			}
			mergeable := !reListContinueAttr.MatchString(tok)
			if pendingCloseStyle != "" && depth == 0 && style == pendingCloseStyle && pendingCloseMergeable && mergeable {
				pendingCloseStyle = ""
				pendingCloseMergeable = false
			} else {
				flushPending()
				out.WriteString(tok)
			}
			styleStack = append(styleStack, style)
			mergeableStack = append(mergeableStack, mergeable)
			depth++
		case tok == "</text:list>":
			depth--
			closedStyle := ""
			closedMergeable := false
			if len(styleStack) > 0 {
				closedStyle = styleStack[len(styleStack)-1]
				styleStack = styleStack[:len(styleStack)-1]
			}
			if len(mergeableStack) > 0 {
				closedMergeable = mergeableStack[len(mergeableStack)-1]
				mergeableStack = mergeableStack[:len(mergeableStack)-1]
			}
			if depth == 0 {
				if pendingCloseStyle != "" || pendingCloseMergeable {
					out.WriteString("</text:list>")
				}
				pendingCloseStyle = closedStyle
				pendingCloseMergeable = closedMergeable
			} else {
				flushPending()
				out.WriteString(tok)
			}
		default:
			out.WriteString(tok)
		}

		next := parts[i+1]
		if (pendingCloseStyle != "" || pendingCloseMergeable) && strings.TrimSpace(next) != "" {
			flushPending()
		}
		out.WriteString(next)
	}

	flushPending()
	return out.String()
}

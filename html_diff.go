package testastic

import (
	"html"
	"sort"
	"strconv"
	"strings"
)

type htmlRenderOptions struct {
	preserveOriginal   bool
	preserveWhitespace bool
	rawTextRoot        bool
}

func formatHTMLDiffInline(diagnostic htmlDiagnostic, opts diffFormatOptions) string {
	renderOpts := htmlRenderOptions{
		preserveWhitespace: diagnostic.preserveWhitespace,
		rawTextRoot:        diagnostic.rawTextRoot,
	}
	expHTML := renderHTML(diagnostic.expected, renderOpts)
	actHTML := renderHTML(diagnostic.actual, renderOpts)

	if diagnostic.preserveWhitespace && expHTML == actHTML {
		expHTML = renderStructuredHTML(diagnostic.expected, diagnostic.rawTextRoot)
		actHTML = renderStructuredHTML(diagnostic.actual, diagnostic.rawTextRoot)
	}

	expLines := strings.Split(expHTML, "\n")
	actLines := strings.Split(actHTML, "\n")

	return formatDiffLines(expLines, actLines, opts)
}

func diagnosticHTMLNodes(
	expected, actual *htmlNode, expPath, actPath string, cfg *config, trace htmlTrace,
) (*htmlNode, *htmlNode) {
	if expected == nil && actual == nil {
		return nil, nil
	}

	if expected == nil {
		return nil, filterHTMLForDiff(actual, actPath, cfg)
	}

	if actual == nil {
		return filterHTMLForDiff(expected, expPath, cfg), nil
	}

	if expected.Type == htmlElement &&
		(cfg.isElementIgnored(expected.Tag) || cfg.isElementPathIgnored(expPath)) {
		return nil, nil
	}

	if expected.Type == htmlComment && cfg.IgnoreComments {
		return nil, nil
	}

	if isIgnoreTextNode(expected) {
		filtered := filterHTMLForDiff(actual, actPath, cfg)

		return filtered, filtered
	}

	if expected.Type != actual.Type {
		return filterHTMLForDiff(expected, expPath, cfg), filterHTMLForDiff(actual, actPath, cfg)
	}

	switch expected.Type {
	case htmlElement:
		if !strings.EqualFold(expected.Tag, actual.Tag) {
			return filterHTMLForDiff(expected, expPath, cfg), filterHTMLForDiff(actual, actPath, cfg)
		}

		return diagnosticHTMLElements(expected, actual, expPath, cfg, trace)

	case htmlText:
		return diagnosticHTMLTextNodes(expected, actual, cfg, trace)

	case htmlComment:
		return diagnosticHTMLCommentNodes(expected, actual, trace)

	case htmlDoctype:
		expCopy := *expected
		actCopy := *actual

		return &expCopy, &actCopy

	default:
		expCopy := *expected
		actCopy := *actual

		return &expCopy, &actCopy
	}
}

func diagnosticHTMLElements(
	expected, actual *htmlNode, path string, cfg *config, trace htmlTrace,
) (*htmlNode, *htmlNode) {
	expAttrs, actAttrs := diagnosticHTMLAttrs(expected.Attributes, actual.Attributes, path, cfg, trace)
	expChildren, actChildren := diagnosticHTMLChildren(expected.Children, actual.Children, path, cfg, trace)

	expNode := *expected
	expNode.Attributes = expAttrs
	expNode.Children = expChildren

	actNode := *actual
	actNode.Attributes = actAttrs
	actNode.Children = actChildren

	return &expNode, &actNode
}

func diagnosticHTMLAttrs(
	expected, actual map[string]any, path string, cfg *config, trace htmlTrace,
) (map[string]any, map[string]any) {
	expAttrs := make(map[string]any, len(expected))
	actAttrs := make(map[string]any, len(actual))

	for name, expVal := range expected {
		if cfg.isAttributeIgnored(path, name) {
			continue
		}

		if m, ok := expVal.(Matcher); ok && isIgnore(m) {
			continue
		}

		actVal, exists := actual[name]
		if m, ok := expVal.(Matcher); ok && exists {
			matched, checked := trace.attrMatched[name]
			if !checked {
				matched = matchStringMatcher(m, getString(actVal))
			}

			if matched {
				expAttrs[name] = actVal

				continue
			}
		}

		expAttrs[name] = expVal
	}

	for name, actVal := range actual {
		if cfg.isAttributeIgnored(path, name) {
			continue
		}

		if expVal, ok := expected[name]; ok {
			if m, isMatcher := expVal.(Matcher); isMatcher && isIgnore(m) {
				continue
			}
		}

		actAttrs[name] = actVal
	}

	return expAttrs, actAttrs
}

func diagnosticHTMLChildren(
	expected, actual []*htmlNode, path string, cfg *config, trace htmlTrace,
) ([]*htmlNode, []*htmlNode) {
	expFiltered := filterSignificantChildren(expected, cfg)
	actFiltered := filterSignificantChildren(actual, cfg)

	if cfg.shouldIgnoreChildOrder(path) {
		return diagnosticUnorderedHTMLChildren(expFiltered, actFiltered, path, cfg, trace.alignment)
	}

	maxLen := max(len(expFiltered), len(actFiltered))
	expResult := make([]*htmlNode, 0, len(expFiltered))
	actResult := make([]*htmlNode, 0, len(actFiltered))

	for i := range maxLen {
		var expChild, actChild *htmlNode

		expPath, actPath := path, path

		if i < len(expFiltered) {
			expChild = expFiltered[i]
			expPath = buildChildPath(path, expChild, i)
		}

		if i < len(actFiltered) {
			actChild = actFiltered[i]
			actPath = buildChildPath(path, actChild, i)
		}

		diagExp, diagAct := diagnosticHTMLNodes(expChild, actChild, expPath, actPath, cfg, trace.children[i])
		if diagExp != nil {
			expResult = append(expResult, diagExp)
		}

		if diagAct != nil {
			actResult = append(actResult, diagAct)
		}
	}

	return expResult, actResult
}

func diagnosticUnorderedHTMLChildren(
	expected, actual []*htmlNode, path string, cfg *config, alignment *unorderedMatchResult,
) ([]*htmlNode, []*htmlNode) {
	if alignment == nil {
		matches := findUnorderedMatches(expected, actual, func(expIdx int, act *htmlNode) bool {
			childPath := buildChildPath(path, expected[expIdx], expIdx)

			return len(comparehtmlNodes(expected[expIdx], act, childPath, cfg, nil)) == 0
		})
		alignment = &matches
	}

	expResult := make([]*htmlNode, 0, len(expected))
	actResult := make([]*htmlNode, 0, len(actual))
	unmatchedIdx := 0

	for actualIdx, expectedIdx := range alignment.expectedByActual {
		if expectedIdx >= 0 {
			childPath := buildChildPath(path, actual[actualIdx], actualIdx)
			if filtered := filterHTMLForDiff(actual[actualIdx], childPath, cfg); filtered != nil {
				expResult = append(expResult, filtered)
				actResult = append(actResult, filtered)
			}

			continue
		}

		var expChild *htmlNode
		if unmatchedIdx < len(alignment.unmatchedExpected) {
			expChild = expected[alignment.unmatchedExpected[unmatchedIdx]]
			unmatchedIdx++
		}

		diagExp, diagAct := diagnosticUnorderedHTMLPair(expChild, actual[actualIdx], path, actualIdx, cfg)
		if diagExp != nil {
			expResult = append(expResult, diagExp)
		}

		if diagAct != nil {
			actResult = append(actResult, diagAct)
		}
	}

	for ; unmatchedIdx < len(alignment.unmatchedExpected); unmatchedIdx++ {
		expIdx := alignment.unmatchedExpected[unmatchedIdx]
		childPath := buildChildPath(path, expected[expIdx], expIdx)

		if filtered := filterHTMLForDiff(expected[expIdx], childPath, cfg); filtered != nil {
			expResult = append(expResult, filtered)
		}
	}

	return expResult, actResult
}

func diagnosticUnorderedHTMLPair(
	expected, actual *htmlNode, parentPath string, index int, cfg *config,
) (*htmlNode, *htmlNode) {
	actPath := buildChildPath(parentPath, actual, index)
	if expected == nil {
		return nil, filterHTMLForDiff(actual, actPath, cfg)
	}

	expPath := buildChildPath(parentPath, expected, index)

	var trace htmlTrace

	_ = comparehtmlNodes(expected, actual, expPath, cfg, &trace)

	return diagnosticHTMLNodes(expected, actual, expPath, actPath, cfg, trace)
}

func diagnosticHTMLTextNodes(
	expected, actual *htmlNode, cfg *config, trace htmlTrace,
) (*htmlNode, *htmlNode) {
	actCopy := *actual
	if !cfg.PreserveWhitespace {
		actCopy.Text = normalizeWhitespace(getTextContent(actual))
	}

	if m, ok := expected.Text.(Matcher); ok {
		matched := trace.textMatched
		if !trace.textMatcherChecked {
			matched = matchStringMatcher(m, htmlActualText(actual, cfg))
		}

		if matched {
			expCopy := actCopy

			return &expCopy, &actCopy
		}

		expCopy := *expected

		return &expCopy, &actCopy
	}

	expCopy := *expected
	if !cfg.PreserveWhitespace {
		expCopy.Text = normalizeWhitespace(getTextContent(expected))
	}

	return &expCopy, &actCopy
}

func diagnosticHTMLCommentNodes(expected, actual *htmlNode, trace htmlTrace) (*htmlNode, *htmlNode) {
	actCopy := *actual

	if m, ok := expected.Text.(Matcher); ok {
		if isIgnore(m) {
			expCopy := actCopy

			return &expCopy, &actCopy
		}

		matched := trace.textMatched
		if !trace.textMatcherChecked {
			matched = matchStringMatcher(m, htmlActualComment(actual, m))
		}

		if matched {
			expCopy := actCopy

			return &expCopy, &actCopy
		}
	}

	expCopy := *expected

	return &expCopy, &actCopy
}

func filterHTMLForDiff(node *htmlNode, path string, cfg *config) *htmlNode {
	if node == nil {
		return nil
	}

	if node.Type == htmlComment && cfg.IgnoreComments {
		return nil
	}

	if node.Type == htmlElement {
		return filterHTMLElementForDiff(node, path, cfg)
	}

	clone := *node
	if node.Type == htmlText && !cfg.PreserveWhitespace {
		if _, isMatcher := node.Text.(Matcher); !isMatcher {
			clone.Text = normalizeWhitespace(getTextContent(node))
		}
	}

	return &clone
}

func filterHTMLElementForDiff(node *htmlNode, path string, cfg *config) *htmlNode {
	if cfg.isElementIgnored(node.Tag) || cfg.isElementPathIgnored(path) || cfg.isElementPathIgnored(node.Path) {
		return nil
	}

	clone := *node
	clone.Attributes = filterHTMLAttrsForDiff(node.Attributes, path, cfg)

	filteredChildren := filterSignificantChildren(node.Children, cfg)
	clone.Children = make([]*htmlNode, 0, len(filteredChildren))

	for i, child := range filteredChildren {
		childPath := buildChildPath(path, child, i)
		if filtered := filterHTMLForDiff(child, childPath, cfg); filtered != nil {
			clone.Children = append(clone.Children, filtered)
		}
	}

	return &clone
}

func filterHTMLAttrsForDiff(attrs map[string]any, path string, cfg *config) map[string]any {
	if len(attrs) == 0 {
		return nil
	}

	result := make(map[string]any, len(attrs))

	for name, val := range attrs {
		if cfg.isAttributeIgnored(path, name) {
			continue
		}

		if m, ok := val.(Matcher); ok && isIgnore(m) {
			continue
		}

		result[name] = val
	}

	return result
}

// renderHTMLValue keeps matcher expressions unescaped so updated golden files
// round-trip through the pre-HTML matcher parser. When raw is true (for raw-text
// elements such as script and style), literal text is written unescaped as well.
func renderHTMLValue(val any, raw, preserveOriginal bool) string {
	if emb, ok := val.(*embeddedMatcher); ok {
		return renderEmbeddedHTMLValue(emb, raw)
	}

	if m, ok := val.(Matcher); ok {
		if preserveOriginal {
			return templateOriginal(m)
		}

		return m.String()
	}

	return escapeHTMLText(getString(val), raw)
}

func renderHTMLComment(val any, preserveOriginal bool) string {
	if preserveOriginal {
		if m, ok := val.(Matcher); ok {
			return templateOriginal(m)
		}
	}

	return getString(val)
}

func renderEmbeddedHTMLValue(emb *embeddedMatcher, raw bool) string {
	var sb strings.Builder

	for _, seg := range emb.segments {
		if seg.matcher == nil {
			sb.WriteString(escapeHTMLText(seg.literal, raw))
		} else {
			sb.WriteString(seg.original)
		}
	}

	return sb.String()
}

func escapeHTMLText(text string, raw bool) string {
	if raw {
		return text
	}

	return html.EscapeString(text)
}

func writeHTMLAttribute(sb *strings.Builder, name string, val any, preserveOriginal bool) {
	rendered := renderHTMLValue(val, false, preserveOriginal)

	sb.WriteString(" ")
	sb.WriteString(name)
	sb.WriteString("=")

	if !strings.ContainsRune(rendered, '"') {
		sb.WriteString(`"`)
		sb.WriteString(rendered)
		sb.WriteString(`"`)

		return
	}

	sb.WriteString("'")
	sb.WriteString(renderSingleQuotedHTMLAttrValue(val, rendered))
	sb.WriteString("'")
}

func renderSingleQuotedHTMLAttrValue(val any, rendered string) string {
	if emb, ok := val.(*embeddedMatcher); ok {
		var sb strings.Builder

		for _, seg := range emb.segments {
			if seg.matcher == nil {
				sb.WriteString(html.EscapeString(seg.literal))
			} else {
				sb.WriteString(encodeSingleQuotedHTMLMatcher(seg.original))
			}
		}

		return sb.String()
	}

	return encodeSingleQuotedHTMLMatcher(rendered)
}

func renderHTML(node *htmlNode, opts htmlRenderOptions) string {
	if opts.preserveWhitespace {
		return renderWhitespacePreservingHTML(node, opts.rawTextRoot, opts.preserveOriginal)
	}

	return renderPrettyHTMLWithMode(node, 0, opts.rawTextRoot, opts.preserveOriginal)
}

func renderWhitespacePreservingHTML(node *htmlNode, rawTextRoot, preserveOriginal bool) string {
	if node == nil {
		return ""
	}

	var sb strings.Builder

	writeWhitespacePreservingHTML(&sb, node, rawTextRoot, preserveOriginal)

	return sb.String()
}

func writeWhitespacePreservingHTML(sb *strings.Builder, node *htmlNode, rawText, preserveOriginal bool) {
	if node == nil {
		return
	}

	switch node.Type {
	case htmlElement:
		if node.Tag == htmlDocumentTag {
			for _, child := range node.Children {
				writeWhitespacePreservingHTML(sb, child, rawText, preserveOriginal)
			}

			return
		}

		writeHTMLStartTag(sb, node, preserveOriginal)

		if isVoidElement(node.Tag) {
			return
		}

		childRaw := isRawTextElement(node.Tag)

		for i, child := range node.Children {
			if i == 0 && needsLeadingNewline(node.Tag) && child.Type == htmlText {
				rendered := renderHTMLValue(child.Text, childRaw, preserveOriginal)
				if strings.HasPrefix(rendered, "\n") {
					sb.WriteByte('\n')
				}

				sb.WriteString(rendered)

				continue
			}

			writeWhitespacePreservingHTML(sb, child, childRaw, preserveOriginal)
		}

		sb.WriteString("</")
		sb.WriteString(node.Tag)
		sb.WriteString(">")

	case htmlText:
		sb.WriteString(renderHTMLValue(node.Text, rawText, preserveOriginal))

	case htmlComment:
		sb.WriteString("<!--")
		sb.WriteString(renderHTMLComment(node.Text, preserveOriginal))
		sb.WriteString("-->")

	case htmlDoctype:
		sb.WriteString("<!DOCTYPE ")
		sb.WriteString(node.Tag)
		sb.WriteString(">")
	}
}

func renderStructuredHTML(node *htmlNode, rawTextRoot bool) string {
	if node == nil {
		return ""
	}

	var sb strings.Builder

	writeStructuredHTML(&sb, node, 0, rawTextRoot)

	return sb.String()
}

func writeStructuredHTML(sb *strings.Builder, node *htmlNode, indent int, rawText bool) {
	if node == nil {
		return
	}

	indentStr := strings.Repeat("  ", indent)

	switch node.Type {
	case htmlElement:
		if node.Tag == htmlDocumentTag {
			for i, child := range node.Children {
				if i > 0 {
					sb.WriteByte('\n')
				}

				writeStructuredHTML(sb, child, indent, rawText)
			}

			return
		}

		sb.WriteString(indentStr)
		writeHTMLStartTag(sb, node, false)

		if isVoidElement(node.Tag) {
			return
		}

		childRaw := isRawTextElement(node.Tag)
		if len(node.Children) > 0 {
			for _, child := range node.Children {
				sb.WriteByte('\n')
				writeStructuredHTML(sb, child, indent+1, childRaw)
			}

			sb.WriteByte('\n')
			sb.WriteString(indentStr)
		}

		sb.WriteString("</")
		sb.WriteString(node.Tag)
		sb.WriteString(">")

	case htmlText:
		sb.WriteString(indentStr)
		sb.WriteString(strconv.Quote(renderHTMLValue(node.Text, rawText, false)))

	case htmlComment:
		sb.WriteString(indentStr)
		sb.WriteString("<!--")
		sb.WriteString(renderHTMLComment(node.Text, false))
		sb.WriteString("-->")

	case htmlDoctype:
		sb.WriteString("<!DOCTYPE ")
		sb.WriteString(node.Tag)
		sb.WriteString(">")
	}
}

func writeHTMLStartTag(sb *strings.Builder, node *htmlNode, preserveOriginal bool) {
	sb.WriteString("<")
	sb.WriteString(node.Tag)

	if len(node.Attributes) > 0 {
		attrs := make([]string, 0, len(node.Attributes))

		for name := range node.Attributes {
			attrs = append(attrs, name)
		}

		sort.Strings(attrs)

		for _, name := range attrs {
			writeHTMLAttribute(sb, name, node.Attributes[name], preserveOriginal)
		}
	}

	sb.WriteString(">")
}

func renderPrettyHTMLWithMode(node *htmlNode, indent int, rawText, preserveOriginal bool) string {
	if node == nil {
		return ""
	}

	var sb strings.Builder

	indentStr := strings.Repeat("  ", indent)

	switch node.Type {
	case htmlElement:
		renderPrettyHTMLElement(&sb, node, indent, indentStr, rawText, preserveOriginal)

	case htmlText:
		text := getTextContent(node)
		if strings.TrimSpace(text) != "" {
			sb.WriteString(indentStr)
			sb.WriteString(strings.TrimSpace(renderHTMLValue(node.Text, rawText, preserveOriginal)))
		}

	case htmlComment:
		sb.WriteString(indentStr)
		sb.WriteString("<!--")
		sb.WriteString(renderHTMLComment(node.Text, preserveOriginal))
		sb.WriteString("-->")

	case htmlDoctype:
		sb.WriteString("<!DOCTYPE ")
		sb.WriteString(node.Tag)
		sb.WriteString(">")
	}

	return sb.String()
}

func renderPrettyHTMLElement(
	sb *strings.Builder, node *htmlNode, indent int, indentStr string, rawText, preserveOriginal bool,
) {
	children := filterHTMLRenderChildren(node.Children)

	if node.Tag == htmlDocumentTag {
		for i, child := range children {
			if i > 0 {
				sb.WriteString("\n")
			}

			sb.WriteString(renderPrettyHTMLWithMode(child, indent, rawText, preserveOriginal))
		}

		return
	}

	sb.WriteString(indentStr)
	writeHTMLStartTag(sb, node, preserveOriginal)

	if isVoidElement(node.Tag) {
		return
	}

	childRaw := isRawTextElement(node.Tag)

	if len(children) == 1 && children[0].Type == htmlText {
		sb.WriteString(renderHTMLValue(children[0].Text, childRaw, preserveOriginal))
		sb.WriteString("</")
		sb.WriteString(node.Tag)
		sb.WriteString(">")

		return
	}

	if len(children) > 0 {
		for _, child := range children {
			sb.WriteString("\n")
			sb.WriteString(renderPrettyHTMLWithMode(child, indent+1, childRaw, preserveOriginal))
		}

		sb.WriteString("\n")
		sb.WriteString(indentStr)
	}

	sb.WriteString("</")
	sb.WriteString(node.Tag)
	sb.WriteString(">")
}

func filterHTMLRenderChildren(children []*htmlNode) []*htmlNode {
	result := make([]*htmlNode, 0, len(children))

	for _, child := range children {
		if child.Type == htmlText && strings.TrimSpace(getTextContent(child)) == "" {
			continue
		}

		result = append(result, child)
	}

	return result
}

// isVoidElement returns true if the tag is a void element (self-closing).
func isVoidElement(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input",
		"link", "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func isRawTextElement(tag string) bool {
	switch strings.ToLower(tag) {
	case "script", "style":
		return true
	default:
		return false
	}
}

func isRawTextFragmentContext(tag string) bool {
	switch strings.ToLower(tag) {
	case "style", "xmp", "iframe", "noembed", "noframes", "script", "noscript", "plaintext":
		return true
	default:
		return false
	}
}

func needsLeadingNewline(tag string) bool {
	switch strings.ToLower(tag) {
	case "pre", "listing", "textarea":
		return true
	default:
		return false
	}
}

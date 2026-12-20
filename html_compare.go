package testastic

import (
	"fmt"
	"strings"
)

const maxTextDisplayLen = 30

const nilDisplay = "(nil)"

type htmlDifference struct {
	Path     string
	Expected any
	Actual   any
	Type     diffType
}

type htmlTrace struct {
	textMatcherChecked bool
	textMatched        bool
	attrMatched        map[string]bool
	children           map[int]htmlTrace
	alignment          *unorderedMatchResult
}

func (t *htmlTrace) hasData() bool {
	return t.textMatcherChecked || len(t.attrMatched) > 0 || len(t.children) > 0 || t.alignment != nil
}

func (t *htmlTrace) setAttrMatched(name string, matched bool) {
	if t.attrMatched == nil {
		t.attrMatched = make(map[string]bool)
	}

	t.attrMatched[name] = matched
}

type htmlComparison struct {
	differences []htmlDifference
	expected    *htmlNode
	actual      *htmlNode
	config      *config
	trace       htmlTrace
}

type htmlDiagnostic struct {
	expected           *htmlNode
	actual             *htmlNode
	preserveWhitespace bool
	rawTextRoot        bool
}

func compareHTMLTree(expected, actual *htmlNode, cfg *config) htmlComparison {
	expected, actual = alignHTMLDocumentRoots(expected, actual)
	c := htmlComparison{expected: expected, actual: actual, config: cfg}
	c.differences = compareHTMLWithTrace(expected, actual, cfg, &c.trace)

	return c
}

func alignHTMLDocumentRoots(expected, actual *htmlNode) (*htmlNode, *htmlNode) {
	if expected == nil || actual == nil {
		return expected, actual
	}

	if isHTMLDocumentNode(expected) == isHTMLDocumentNode(actual) {
		return expected, actual
	}

	return wrapHTMLDocument(expected), wrapHTMLDocument(actual)
}

func isHTMLDocumentNode(node *htmlNode) bool {
	return node != nil && node.Type == htmlElement && node.Tag == htmlDocumentTag
}

func wrapHTMLDocument(node *htmlNode) *htmlNode {
	if node == nil || isHTMLDocumentNode(node) {
		return node
	}

	return &htmlNode{
		Type:     htmlElement,
		Tag:      htmlDocumentTag,
		Path:     "",
		Children: []*htmlNode{node},
	}
}

func compareHTMLWithTrace(expected, actual *htmlNode, cfg *config, trace *htmlTrace) []htmlDifference {
	if expected == nil && actual == nil {
		return nil
	}

	if expected == nil {
		return []htmlDifference{{
			Path:     actual.Path,
			Expected: nil,
			Actual:   describeNode(actual),
			Type:     diffAdded,
		}}
	}

	if actual == nil {
		return []htmlDifference{{
			Path:     expected.Path,
			Expected: describeNode(expected),
			Actual:   nil,
			Type:     diffRemoved,
		}}
	}

	return comparehtmlNodes(expected, actual, expected.Path, cfg, trace)
}

func (c htmlComparison) diagnostic() htmlDiagnostic {
	expPath, actPath := "", ""
	if c.expected != nil {
		expPath = c.expected.Path
	}

	if c.actual != nil {
		actPath = c.actual.Path
	}

	exp, act := diagnosticHTMLNodes(c.expected, c.actual, expPath, actPath, c.config, c.trace)

	return htmlDiagnostic{
		expected:           exp,
		actual:             act,
		preserveWhitespace: c.config.PreserveWhitespace,
		rawTextRoot:        isRawTextFragmentContext(c.config.HTMLFragmentContext),
	}
}

// comparehtmlNodes recursively compares two HTML nodes.
//
//nolint:funlen // Node-type dispatch is clearer in one switch.
func comparehtmlNodes(
	expected, actual *htmlNode, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	if cfg.isElementPathIgnored(path) {
		return nil
	}

	if cfg.isElementIgnored(expected.Tag) {
		return nil
	}

	if diffs, handled := compareHTMLTextMatcher(expected, actual, path, cfg, trace); handled {
		return diffs
	}

	if expected.Type != actual.Type {
		return htmlTypeMismatch(path, expected, actual)
	}

	var diffs []htmlDifference

	switch expected.Type {
	case htmlElement:
		if !strings.EqualFold(expected.Tag, actual.Tag) {
			diffs = append(diffs, htmlDifference{
				Path:     path,
				Expected: fmt.Sprintf("<%s>", expected.Tag),
				Actual:   fmt.Sprintf("<%s>", actual.Tag),
				Type:     diffChanged,
			})

			return diffs // Different tags, no point comparing further
		}

		diffs = append(diffs, compareHTMLAttributes(expected.Attributes, actual.Attributes, path, cfg, trace)...)
		diffs = append(diffs, compareHTMLChildren(expected.Children, actual.Children, path, cfg, trace)...)

	case htmlText:
		expText := getTextContent(expected)
		actText := getTextContent(actual)

		if !cfg.PreserveWhitespace {
			expText = normalizeWhitespace(expText)
			actText = normalizeWhitespace(actText)
		}

		if expText != actText {
			diffs = append(diffs, htmlDifference{
				Path:     path,
				Expected: expText,
				Actual:   actText,
				Type:     diffChanged,
			})
		}

	case htmlComment:
		diffs = append(diffs, compareHTMLCommentNode(expected, actual, path, cfg, trace)...)

	case htmlDoctype:
		if !strings.EqualFold(expected.Tag, actual.Tag) {
			diffs = append(diffs, htmlDifference{
				Path:     path,
				Expected: expected.Tag,
				Actual:   actual.Tag,
				Type:     diffChanged,
			})
		}
	}

	return diffs
}

//nolint:funlen // Attribute comparison needs explicit handling for all cases.
func compareHTMLAttributes(
	expected, actual map[string]any, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	var diffs []htmlDifference

	for name, expVal := range expected {
		if cfg.isAttributeIgnored(path, name) {
			continue
		}

		if m, ok := expVal.(Matcher); ok && isIgnore(m) {
			continue
		}

		attrPath := path + " @" + name
		actVal, exists := actual[name]

		if !exists {
			diffs = append(diffs, htmlDifference{
				Path:     attrPath,
				Expected: formatAttrValue(expVal),
				Actual:   nil,
				Type:     diffRemoved,
			})

			continue
		}

		if m, ok := expVal.(Matcher); ok {
			actStr := getString(actVal)
			matched := matchStringMatcher(m, actStr)

			if trace != nil {
				trace.setAttrMatched(name, matched)
			}

			if !matched {
				diffs = append(diffs, htmlDifference{
					Path:     attrPath,
					Expected: m.String(),
					Actual:   actStr,
					Type:     diffMatcherFailed,
				})
			}

			continue
		}

		expStr := getString(expVal)
		actStr := getString(actVal)

		if expStr != actStr {
			diffs = append(diffs, htmlDifference{
				Path:     attrPath,
				Expected: expStr,
				Actual:   actStr,
				Type:     diffChanged,
			})
		}
	}

	for name, actVal := range actual {
		if cfg.isAttributeIgnored(path, name) {
			continue
		}

		if _, exists := expected[name]; !exists {
			diffs = append(diffs, htmlDifference{
				Path:     path + " @" + name,
				Expected: nil,
				Actual:   formatAttrValue(actVal),
				Type:     diffAdded,
			})
		}
	}

	return diffs
}

func compareHTMLChildren(
	expected, actual []*htmlNode, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	expFiltered := filterSignificantChildren(expected, cfg)
	actFiltered := filterSignificantChildren(actual, cfg)

	if cfg.shouldIgnoreChildOrder(path) {
		return compareChildrenUnordered(expFiltered, actFiltered, path, cfg, trace)
	}

	return compareChildrenOrdered(expFiltered, actFiltered, path, cfg, trace)
}

func compareChildrenOrdered(
	expected, actual []*htmlNode, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	var diffs []htmlDifference

	maxLen := max(len(expected), len(actual))

	for i := range maxLen {
		switch {
		case i >= len(expected):
			childPath := buildChildPath(path, actual[i], i)
			diffs = append(diffs, htmlDifference{
				Path:     childPath,
				Expected: nil,
				Actual:   describeNode(actual[i]),
				Type:     diffAdded,
			})
		case i >= len(actual):
			childPath := buildChildPath(path, expected[i], i)
			diffs = append(diffs, htmlDifference{
				Path:     childPath,
				Expected: describeNode(expected[i]),
				Actual:   nil,
				Type:     diffRemoved,
			})
		default:
			childPath := buildChildPath(path, expected[i], i)
			diffs = append(diffs, compareHTMLChild(expected[i], actual[i], childPath, cfg, trace, i)...)
		}
	}

	return diffs
}

func compareHTMLChild(
	expected, actual *htmlNode, path string, cfg *config, trace *htmlTrace, index int,
) []htmlDifference {
	if trace == nil {
		return comparehtmlNodes(expected, actual, path, cfg, nil)
	}

	var child htmlTrace

	diffs := comparehtmlNodes(expected, actual, path, cfg, &child)
	if child.hasData() {
		if trace.children == nil {
			trace.children = make(map[int]htmlTrace)
		}

		trace.children[index] = child
	}

	return diffs
}

func compareChildrenUnordered(
	expected, actual []*htmlNode, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	if len(expected) != len(actual) {
		return []htmlDifference{{
			Path:     path,
			Expected: fmt.Sprintf("%d children", len(expected)),
			Actual:   fmt.Sprintf("%d children", len(actual)),
			Type:     diffChanged,
		}}
	}

	matches := findUnorderedMatches(expected, actual, func(expIdx int, act *htmlNode) bool {
		childPath := buildChildPath(path, expected[expIdx], expIdx)

		return len(comparehtmlNodes(expected[expIdx], act, childPath, cfg, nil)) == 0
	})

	if trace != nil {
		trace.alignment = &matches
	}

	if len(matches.unmatchedExpected) == 0 {
		return nil
	}

	var diffs []htmlDifference

	for i, idx := range matches.unmatchedExpected {
		childPath := buildChildPath(path, expected[idx], idx)

		var actualDesc any
		if i < len(matches.unusedActual) {
			actualDesc = describeNode(actual[matches.unusedActual[i]])
		}

		diffs = append(diffs, htmlDifference{
			Path:     childPath,
			Expected: describeNode(expected[idx]),
			Actual:   actualDesc,
			Type:     diffChanged,
		})
	}

	return diffs
}

func filterSignificantChildren(nodes []*htmlNode, cfg *config) []*htmlNode {
	result := make([]*htmlNode, 0, len(nodes))

	for _, node := range nodes {
		if isSignificantHTMLNode(node, cfg) {
			result = append(result, node)
		}
	}

	return result
}

func isSignificantHTMLNode(node *htmlNode, cfg *config) bool {
	if node == nil {
		return false
	}

	if node.Type == htmlElement && cfg.isElementIgnored(node.Tag) {
		return false
	}

	if cfg.isElementPathIgnored(node.Path) {
		return false
	}

	if node.Type == htmlComment && cfg.IgnoreComments {
		return false
	}

	// Skip whitespace-only text nodes unless preserving whitespace
	if node.Type == htmlText && !cfg.PreserveWhitespace {
		text := getTextContent(node)
		if strings.TrimSpace(text) == "" {
			return false
		}
	}

	return true
}

func isIgnoreTextNode(node *htmlNode) bool {
	if node == nil || node.Type != htmlText {
		return false
	}

	m, ok := node.Text.(Matcher)

	return ok && isIgnore(m)
}

func buildChildPath(parentPath string, node *htmlNode, _ int) string {
	if node == nil {
		return parentPath
	}

	if node.Path != "" {
		return node.Path
	}

	if node.Type == htmlText {
		return parentPath + " (text)"
	}

	if node.Type == htmlComment {
		return parentPath + " (comment)"
	}

	if parentPath == "" {
		return node.Tag
	}

	return fmt.Sprintf("%s > %s", parentPath, node.Tag)
}

func describeNode(node *htmlNode) string {
	if node == nil {
		return nilDisplay
	}

	switch node.Type {
	case htmlElement:
		return fmt.Sprintf("<%s>", node.Tag)
	case htmlText:
		text := getTextContent(node)

		runes := []rune(text)
		if len(runes) > maxTextDisplayLen {
			return fmt.Sprintf("%q...", string(runes[:maxTextDisplayLen]))
		}

		return fmt.Sprintf("%q", text)
	case htmlComment:
		return "<!-- comment -->"
	case htmlDoctype:
		return "<!DOCTYPE>"
	default:
		return "(unknown)"
	}
}

func describeNodeType(t htmlNodeType) string {
	switch t {
	case htmlElement:
		return "element"
	case htmlText:
		return "text"
	case htmlComment:
		return "comment"
	case htmlDoctype:
		return "doctype"
	default:
		return "unknown"
	}
}

func getTextContent(node *htmlNode) string {
	if node == nil {
		return ""
	}

	if s, ok := node.Text.(string); ok {
		return s
	}

	if m, ok := node.Text.(Matcher); ok {
		return m.String()
	}

	return ""
}

func getString(v any) string {
	if v == nil {
		return ""
	}

	if s, ok := v.(string); ok {
		return s
	}

	if m, ok := v.(Matcher); ok {
		return m.String()
	}

	return fmt.Sprintf("%v", v)
}

// compareHTMLTextMatcher handles an expected text node whose content is a matcher.
// It returns handled=false when the expected node is not a matcher so the caller
// falls through to literal comparison. A text matcher only applies to an actual
// text node, otherwise it is a type mismatch.
func compareHTMLTextMatcher(
	expected, actual *htmlNode, path string, cfg *config, trace *htmlTrace,
) ([]htmlDifference, bool) {
	if expected.Type != htmlText {
		return nil, false
	}

	m, ok := expected.Text.(Matcher)
	if !ok {
		return nil, false
	}

	if isIgnore(m) {
		recordTextMatch(trace, true)

		return nil, true
	}

	if actual.Type != htmlText {
		return htmlTypeMismatch(path, expected, actual), true
	}

	actualText := htmlActualText(actual, cfg)
	matched := matchStringMatcher(m, actualText)
	recordTextMatch(trace, matched)

	if !matched {
		return matcherFailedDiff(path, m.String(), actualText), true
	}

	return nil, true
}

// compareHTMLCommentNode compares two comment nodes, resolving any matcher embedded
// in the expected comment.
func compareHTMLCommentNode(
	expected, actual *htmlNode, path string, cfg *config, trace *htmlTrace,
) []htmlDifference {
	if cfg.IgnoreComments {
		return nil
	}

	if m, ok := expected.Text.(Matcher); ok {
		return compareHTMLCommentMatcher(m, actual, path, trace)
	}

	expComment := getString(expected.Text)
	actComment := getString(actual.Text)

	if expComment != actComment {
		return []htmlDifference{{
			Path:     path,
			Expected: expComment,
			Actual:   actComment,
			Type:     diffChanged,
		}}
	}

	return nil
}

func compareHTMLCommentMatcher(m Matcher, actual *htmlNode, path string, trace *htmlTrace) []htmlDifference {
	if isIgnore(m) {
		recordTextMatch(trace, true)

		return nil
	}

	actComment := htmlActualComment(actual, m)
	matched := matchStringMatcher(m, actComment)
	recordTextMatch(trace, matched)

	if !matched {
		return matcherFailedDiff(path, m.String(), actComment)
	}

	return nil
}

func recordTextMatch(trace *htmlTrace, matched bool) {
	if trace == nil {
		return
	}

	trace.textMatcherChecked = true
	trace.textMatched = matched
}

// matcherFailedDiff builds a single matcher-failed difference at path.
func matcherFailedDiff(path, expected, actual string) []htmlDifference {
	return []htmlDifference{{
		Path:     path,
		Expected: expected,
		Actual:   actual,
		Type:     diffMatcherFailed,
	}}
}

// htmlTypeMismatch reports a node-type mismatch between expected and actual.
func htmlTypeMismatch(path string, expected, actual *htmlNode) []htmlDifference {
	return []htmlDifference{{
		Path:     path,
		Expected: describeNodeType(expected.Type),
		Actual:   describeNodeType(actual.Type),
		Type:     diffTypeMismatch,
	}}
}

// htmlActualText returns the text content of a node, applying the same
// whitespace normalization the literal text path uses unless preserved.
func htmlActualText(node *htmlNode, cfg *config) string {
	text := getTextContent(node)
	if !cfg.PreserveWhitespace {
		return normalizeWhitespace(text)
	}

	return text
}

func htmlActualComment(node *htmlNode, m Matcher) string {
	comment := getString(node.Text)
	if _, isEmbedded := unwrapMatcher(m).(*embeddedMatcher); isEmbedded {
		return comment
	}

	return strings.TrimSpace(comment)
}

func formatAttrValue(v any) string {
	if v == nil {
		return nilDisplay
	}

	if m, ok := v.(Matcher); ok {
		return m.String()
	}

	return fmt.Sprintf("%q", getString(v))
}

// normalizeWhitespace collapses runs of whitespace into a single space and trims edges.
func normalizeWhitespace(s string) string {
	fields := strings.Fields(s)

	return strings.Join(fields, " ")
}

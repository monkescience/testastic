package testastic

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// errUnsupportedHTMLType is returned when an unsupported type is passed to AssertHTML.
var errUnsupportedHTMLType = errors.New(
	"unsupported type for HTML comparison, expected string, []byte, defined string/[]byte, io.Reader, or fmt.Stringer",
)

// AssertHTML compares actual HTML against an expected HTML file.
// The actual value can be []byte, string, defined string or []byte types, io.Reader,
// or any type implementing fmt.Stringer.
//
// By default, AssertHTML parses both expected and actual inputs with
// full-document HTML5 parsing ([golang.org/x/net/html.Parse]). Full-document
// parsing wraps partial snippets in <html><head></head><body>...</body></html>
// when creating or updating expected files, and strips bare context-dependent
// tags such as <tr>, <td>, <th>, <tbody>, and <col> unless enclosed in their
// valid parent element (for example, <table><tbody>...</tbody></table>).
//
// To compare partial HTML snippets or components without synthetic document
// wrappers and preserve context-dependent tags, pass [HTMLFragment] with the
// parent element tag name (for example, HTMLFragment("body") or
// HTMLFragment("tbody")).
//
// Example:
//
//	testastic.AssertHTML(t, "testdata/user.expected.html", resp.Body)
//	testastic.AssertHTML(t, "testdata/user.expected.html", htmlBytes)
//	testastic.AssertHTML(t, "testdata/row.expected.html", rowHTML, testastic.HTMLFragment("tbody"))
func AssertHTML(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()

	cfg := newConfig(opts)
	if !validateDocumentConfig(tb, "AssertHTML", assertHTML, cfg) {
		return
	}

	actualBytes, err := toHTMLBytes(actual)
	if err != nil {
		tb.Fatalf("testastic: failed to convert actual to bytes: %v", err)

		return
	}

	createHTML := func(path string, actual []byte) error {
		return createExpectedHTMLFile(path, actual, cfg)
	}
	if handleMissingExpectedFile(tb, expectedFile, actualBytes, cfg.Update, createHTML) {
		return
	}

	expected, err := parseExpectedHTMLFile(
		expectedFile, cfg.matcherOptions(), cfg.PreserveWhitespace, cfg.HTMLFragmentContext,
	)
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	actualNode, err := parseActualHTMLBytes(actualBytes, cfg.HTMLFragmentContext)
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	comparison := compareHTMLTree(expected.Root, actualNode, cfg)

	handleHTMLDiffs(tb, expectedFile, comparison)
}

// handleHTMLDiffs handles update mode and error reporting for HTML.
func handleHTMLDiffs(tb testing.TB, path string, comparison htmlComparison) {
	tb.Helper()

	if len(comparison.differences) == 0 {
		return
	}

	if comparison.config.Update {
		updateErr := updateExpectedHTMLFile(path, comparison.expected, comparison.actual, comparison.config)
		if updateErr != nil {
			tb.Fatalf("testastic: failed to update expected HTML file: %v", updateErr)
		}

		tb.Logf("testastic: updated expected HTML file %s", path)

		return
	}

	msg := formatAssertionMessage("AssertHTML", path, comparison.config.Message)
	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n%s",
		msg,
		formatHTMLDiffInline(comparison.diagnostic(), comparison.config.diffOptions()),
	)
}

func toHTMLBytes(v any) ([]byte, error) {
	if data, handled, err := bytesFromTextInput(v); handled {
		return data, err
	}

	return nil, fmt.Errorf("unsupported HTML value of type %T: %w", v, errUnsupportedHTMLType)
}

func createExpectedHTMLFile(path string, actual []byte, cfg *config) error {
	// Parse and re-render for consistent formatting
	node, err := parseActualHTMLBytes(actual, cfg.HTMLFragmentContext)
	if err != nil {
		// If parsing fails, just write the raw content
		return writeHTMLFile(path, actual)
	}

	formatted := renderHTML(node, htmlRenderOptions{
		preserveWhitespace: cfg.PreserveWhitespace,
		rawTextRoot:        isRawTextFragmentContext(cfg.HTMLFragmentContext),
	})

	return writeHTMLFile(path, []byte(formatted))
}

func updateExpectedHTMLFile(path string, expectedRoot, actualNode *htmlNode, cfg *config) error {
	pathRoot := ""
	if expectedRoot != nil {
		pathRoot = expectedRoot.Path
	} else if actualNode != nil {
		pathRoot = actualNode.Path
	}

	merged := restoreHTMLMatchers(expectedRoot, actualNode, pathRoot, cfg)
	formatted := renderHTML(merged, htmlRenderOptions{
		preserveOriginal:   true,
		preserveWhitespace: cfg.PreserveWhitespace,
		rawTextRoot:        isRawTextFragmentContext(cfg.HTMLFragmentContext),
	})

	return writeHTMLFile(path, []byte(formatted))
}

func restoreHTMLMatchers(expected, actual *htmlNode, path string, cfg *config) *htmlNode {
	if actual == nil {
		return nil
	}

	if isIgnoreTextNode(expected) {
		cloned := *expected

		return &cloned
	}

	if expected == nil || expected.Type != actual.Type {
		return actual
	}

	switch actual.Type {
	case htmlText:
		if m, ok := expected.Text.(Matcher); ok {
			if matchStringMatcher(m, htmlActualText(actual, cfg)) {
				cloned := *actual
				cloned.Text = m

				return &cloned
			}
		}

		return actual

	case htmlComment:
		if m, ok := expected.Text.(Matcher); ok {
			if isIgnore(m) || matchStringMatcher(m, htmlActualComment(actual, m)) {
				cloned := *actual
				cloned.Text = m

				return &cloned
			}
		}

		return actual

	case htmlElement:
		if !strings.EqualFold(expected.Tag, actual.Tag) {
			return actual
		}

		return restoreHTMLElementMatchers(expected, actual, path, cfg)

	case htmlDoctype:
		return actual

	default:
		return actual
	}
}

func restoreHTMLElementMatchers(expected, actual *htmlNode, path string, cfg *config) *htmlNode {
	cloned := *actual
	cloned.Attributes = restoreHTMLAttrMatchers(expected.Attributes, actual.Attributes)
	cloned.Children = restoreHTMLChildMatchers(expected.Children, actual.Children, path, cfg)

	return &cloned
}

func restoreHTMLAttrMatchers(expected, actual map[string]any) map[string]any {
	if len(actual) == 0 {
		return actual
	}

	result := make(map[string]any, len(actual))
	for name, actVal := range actual {
		if expVal, ok := expected[name]; ok {
			if m, isMatcher := expVal.(Matcher); isMatcher {
				if isIgnore(m) || matchStringMatcher(m, getString(actVal)) {
					result[name] = m

					continue
				}
			}
		}

		result[name] = actVal
	}

	return result
}

func restoreHTMLChildMatchers(expected, actual []*htmlNode, path string, cfg *config) []*htmlNode {
	actRender := actual
	if !cfg.PreserveWhitespace {
		actRender = filterHTMLRenderChildren(actual)
	}

	if len(actRender) == 0 {
		return actual
	}

	expSig := filterSignificantChildren(expected, cfg)
	if len(expSig) == 0 {
		return actRender
	}

	actSig := make([]*htmlNode, 0, len(actRender))
	actSigPos := make([]int, 0, len(actRender))

	for i, child := range actRender {
		if isSignificantHTMLNode(child, cfg) {
			actSig = append(actSig, child)
			actSigPos = append(actSigPos, i)
		}
	}

	if len(actSig) == 0 {
		return actRender
	}

	result := slices.Clone(actRender)

	if cfg.shouldIgnoreChildOrder(path) {
		restored := restoreUnorderedHTMLChildMatchers(expSig, actSig, path, cfg)
		for i, pos := range actSigPos {
			result[pos] = restored[i]
		}

		return result
	}

	for i, actChild := range actSig {
		if i >= len(expSig) {
			break
		}

		childPath := buildChildPath(path, expSig[i], i)
		result[actSigPos[i]] = restoreHTMLMatchers(expSig[i], actChild, childPath, cfg)
	}

	return result
}

func restoreUnorderedHTMLChildMatchers(expected, actual []*htmlNode, path string, cfg *config) []*htmlNode {
	matches := findUnorderedMatches(expected, actual, func(expIdx int, act *htmlNode) bool {
		childPath := buildChildPath(path, expected[expIdx], expIdx)

		return len(comparehtmlNodes(expected[expIdx], act, childPath, cfg, nil)) == 0
	})

	result := slices.Clone(actual)

	for actualIdx, expectedIdx := range matches.expectedByActual {
		if expectedIdx < 0 {
			continue
		}

		childPath := buildChildPath(path, expected[expectedIdx], expectedIdx)
		result[actualIdx] = restoreHTMLMatchers(expected[expectedIdx], actual[actualIdx], childPath, cfg)
	}

	for i, expectedIdx := range matches.unmatchedExpected {
		if i >= len(matches.unusedActual) {
			break
		}

		actualIdx := matches.unusedActual[i]
		childPath := buildChildPath(path, expected[expectedIdx], expectedIdx)
		result[actualIdx] = restoreHTMLMatchers(expected[expectedIdx], actual[actualIdx], childPath, cfg)
	}

	return result
}

func writeHTMLFile(path string, data []byte) error {
	return writeFileAtomic(path, data)
}

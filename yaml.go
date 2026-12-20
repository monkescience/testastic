package testastic

import (
	"fmt"
	"strings"
	"testing"
	"unicode"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"
)

// AssertYAML compares actual YAML against an expected YAML file.
// The actual value can be []byte, string, io.Reader, or any struct (auto-marshaled).
// YAML streams are compared document by document, including empty documents.
// Document order is significant. Option paths are resolved from each document root.
//
// Example:
//
//	testastic.AssertYAML(t, "testdata/config.expected.yaml", configBytes)
//	testastic.AssertYAML(t, "testdata/config.expected.yaml", myConfig)
//	testastic.AssertYAML(t, "testdata/config.expected.yaml", resp.Body)
func AssertYAML(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()

	cfg := newConfig(opts)
	if !validateDocumentConfig(tb, "AssertYAML", assertYAML, cfg) {
		return
	}

	actualBytes, err := toYAMLBytes(actual)
	if err != nil {
		tb.Fatalf("testastic: failed to convert actual to bytes: %v", err)

		return
	}

	if handleMissingExpectedFile(tb, expectedFile, actualBytes, cfg.Update, createExpectedYAMLFile) {
		return
	}

	expected, err := parseExpectedYAMLFile(expectedFile, cfg.matcherOptions())
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	actualDocuments, err := parseActualYAML(actualBytes)
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	comparison := compareYAMLDocuments(expected.Documents, actualDocuments, cfg)

	if handleYAMLDiffs(tb, expectedFile, actualBytes, expected, comparison, cfg) {
		return
	}
}

// handleYAMLDiffs handles update mode and error reporting for YAML.
// Returns true if the assertion should stop.
func handleYAMLDiffs(
	tb testing.TB, path string, actualBytes []byte, expected *expectedYAML,
	comparison yamlComparison, cfg *config,
) bool {
	tb.Helper()

	if len(comparison.differences) == 0 {
		return false
	}

	if cfg.Update {
		updateErr := updateExpectedYAMLFile(path, actualBytes, expected, cfg)
		if updateErr != nil {
			tb.Fatalf("testastic: failed to update expected YAML file: %v", updateErr)
		}

		tb.Logf("testastic: updated expected YAML file %s", path)

		return true
	}

	expDocs, actDocs := comparison.diagnostic()
	msg := formatAssertionMessage("AssertYAML", path, cfg.Message)
	tb.Errorf("testastic: assertion failed\n\n  %s\n%s",
		msg, formatYAMLDiffInline(expDocs, actDocs, cfg.diffOptions()))

	return false
}

// toYAMLBytes converts various input types to []byte of YAML.
func toYAMLBytes(v any) ([]byte, error) {
	if data, handled, err := bytesFromCommonInput(v); handled {
		return data, err
	}

	data, err := yaml.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal to YAML: %w", err)
	}

	return data, nil
}

func parseActualYAML(data []byte) (yamlDocuments, error) {
	documents, err := parseYAMLDocuments(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse actual YAML: %w", err)
	}

	return documents, nil
}

// normalizeYAMLData converts YAML-specific types to JSON-compatible types.
// YAML uses map[string]any for objects (same as JSON) but may have different
// numeric types.
func normalizeYAMLData(data any) any {
	switch v := data.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for key, val := range v {
			result[key] = normalizeYAMLData(val)
		}

		return result

	case []any:
		result := make([]any, len(v))
		for i, val := range v {
			result[i] = normalizeYAMLData(val)
		}

		return result

	case []byte:
		// A !!binary scalar decodes to []byte, but a Go []byte field marshals
		// to a YAML sequence of integers. Normalize both to the same []any so
		// equivalent bytes compare equal regardless of source.
		result := make([]any, len(v))
		for i, b := range v {
			result[i] = uint64(b)
		}

		return result

	case float32:
		return float64(v)

	default:
		return v
	}
}

func createExpectedYAMLFile(path string, actual []byte) error {
	documents, err := parseYAMLDocuments(actual)
	if err != nil {
		return fmt.Errorf("failed to parse actual YAML for create: %w", err)
	}

	formatted, err := renderYAMLDocuments(documents)
	if err != nil {
		return fmt.Errorf("failed to format YAML: %w", err)
	}

	return writeYAMLFile(path, []byte(formatted))
}

func updateExpectedYAMLFile(path string, actual []byte, expected *expectedYAML, cfg *config) error {
	actualDocuments, err := parseYAMLDocuments(actual)
	if err != nil {
		return fmt.Errorf("failed to parse actual YAML for update: %w", err)
	}

	mergedDocuments := make(yamlDocuments, len(actualDocuments))
	stream := newYAMLStreamContext(len(expected.Documents), len(actualDocuments), cfg)

	for index, document := range actualDocuments {
		var expectedDocument any
		if index < len(expected.Documents) {
			expectedDocument = expected.Documents[index]
		}

		documentContext := stream.document(index)
		mergedDocuments[index] = restoreTreeMatchers(
			expectedDocument,
			document,
			documentContext.path,
			documentContext.config,
		)
	}

	formatted, err := renderYAMLDocuments(mergedDocuments)
	if err != nil {
		return fmt.Errorf("failed to format YAML: %w", err)
	}

	content := formatted

	if !cfg.DisableMatchers {
		openDelim, closeDelim := cfg.matcherOptions().delimiters()
		content = restoreYAMLTemplateExpressions(formatted, openDelim, closeDelim)
	}

	return writeYAMLFile(path, []byte(content))
}

// restoreYAMLTemplateExpressions strips YAML-added quotes from whole-value
// template expressions (such as '{{anyString}}' or "{{regex \"^\\d{2,4}$\"}}")
// so updated YAML golden files read naturally: name: {{anyString}}.
func restoreYAMLTemplateExpressions(content, openDelim, closeDelim string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = unquoteYAMLTemplateLine(line, openDelim, closeDelim)
	}

	return strings.Join(lines, "\n")
}

func unquoteYAMLTemplateLine(line, openDelim, closeDelim string) string {
	prefix, scalar, ok := splitYAMLQuotedScalar(line)
	if !ok {
		return line
	}

	unquoted, ok := unquoteYAMLScalar(scalar)
	if !ok || !canUnquoteYAMLTemplateExpression(unquoted, openDelim, closeDelim) {
		return line
	}

	return prefix + unquoted
}

const minQuotedScalarLen = 2

func splitYAMLQuotedScalar(line string) (string, string, bool) {
	trimmedRight := strings.TrimRight(line, " \t")
	if len(trimmedRight) < minQuotedScalarLen {
		return "", "", false
	}

	last := trimmedRight[len(trimmedRight)-1]
	if last != '\'' && last != '"' {
		return "", "", false
	}

	trimmedLeft := strings.TrimLeft(trimmedRight, " \t")
	if len(trimmedLeft) >= minQuotedScalarLen && trimmedLeft[0] == last {
		prefixLen := len(trimmedRight) - len(trimmedLeft)

		return trimmedRight[:prefixLen], trimmedLeft, true
	}

	for _, marker := range []string{": ", "- "} {
		_, rest, found := strings.Cut(trimmedRight, marker)
		if !found {
			continue
		}

		trimmedRest := strings.TrimLeft(rest, " \t")
		if len(trimmedRest) >= minQuotedScalarLen && trimmedRest[0] == last {
			prefixLen := len(trimmedRight) - len(trimmedRest)

			return trimmedRight[:prefixLen], trimmedRest, true
		}
	}

	return "", "", false
}

func unquoteYAMLScalar(scalar string) (string, bool) {
	if len(scalar) < minQuotedScalarLen {
		return "", false
	}

	tokens := lexer.Tokenize(scalar)
	if len(tokens) != 1 {
		return "", false
	}

	switch tokens[0].Type { //nolint:exhaustive // Only quoted scalar tokens can be unquoted.
	case token.SingleQuoteType, token.DoubleQuoteType:
		return tokens[0].Value, true
	default:
		return "", false
	}
}

func canUnquoteYAMLTemplateExpression(value, openDelim, closeDelim string) bool {
	if !isWholeYAMLTemplateExpression(value, openDelim, closeDelim) {
		return false
	}

	if strings.HasPrefix(value, `"`) || strings.HasSuffix(value, `"`) {
		return false
	}

	for _, r := range value {
		if r != ' ' && (!unicode.IsPrint(r) || unicode.IsSpace(r)) {
			return false
		}
	}

	if strings.ContainsAny(value, "'#") {
		return false
	}

	if strings.Contains(value, ": ") || strings.HasSuffix(value, ":") {
		return false
	}

	if strings.Contains(value, "---") || strings.Contains(value, "...") {
		return false
	}

	if strings.Contains(value, `\"`) {
		return false
	}

	if strings.ContainsRune(value, '`') && strings.ContainsRune(value, '"') {
		return false
	}

	return true
}

func isWholeYAMLTemplateExpression(value, openDelim, closeDelim string) bool {
	if !strings.HasPrefix(value, openDelim) || !strings.HasSuffix(value, closeDelim) {
		return false
	}

	rules := matcherSourceRules{
		unclosedBacktickConsumes: true,
		openDelim:                openDelim,
		closeDelim:               closeDelim,
	}

	return matcherDirectiveEnd(value, len(openDelim), closeDelim, rules) == len(value)
}

func writeYAMLFile(path string, data []byte) error {
	return writeFileAtomic(path, data)
}

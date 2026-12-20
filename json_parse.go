package testastic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// errJSONTrailingContent is returned when JSON contains more than one top-level value.
var errJSONTrailingContent = errors.New("trailing content after top-level JSON value")

type expectedJSON struct {
	Data any    // Parsed JSON with Matcher objects in place of template expressions
	Raw  string // Original file content for update operations
}

const jsonMatcherPlaceholderPrefix = "__TESTASTIC_MATCHER_"

type jsonMatcherPreparer struct{}

func (jsonMatcherPreparer) prepare(source string, opts matcherCompileOptions) (preparedMatcherSource, error) {
	openDelim, closeDelim := opts.delimiters()

	sites := matcherSourceSites(source, matcherSourceRules{
		includeWholeQuotes:       true,
		unclosedBacktickConsumes: true,
		openDelim:                openDelim,
		closeDelim:               closeDelim,
	}, strconv.Quote)
	if len(sites) == 0 {
		return preparedMatcherSource{source: source}, nil
	}

	embedded := classifyJSONMatcherSites(source, sites)
	for index := range sites {
		wholeQuoted := isWholeQuotedJSONSite(source, sites[index])
		if embedded[index] {
			sites[index].replacement = rawMatcherPlaceholder
		}

		if wholeQuoted || embedded[index] {
			sites[index].original = decodeJSONStringLiteral(sites[index].original)
			sites[index].expression = strings.Trim(decodeJSONStringLiteral(sites[index].expression), " \t")
		}
	}

	literalSource := substituteJSONLiteralSites(source, sites, embedded)

	var literalData any

	err := decodeJSON([]byte(literalSource), &literalData)
	if err != nil {
		return preparedMatcherSource{}, err
	}

	literalValues := stringValues(literalData)

	return preparedMatcherSource{
		source:      source,
		sites:       sites,
		placeholder: jsonMatcherPlaceholderPrefix,
		collides: func(candidate string) bool {
			return containsAnyStringValue(literalValues, candidate)
		},
		embedded: true,
	}, nil
}

func isWholeQuotedJSONSite(source string, site matcherSourceSite) bool {
	return len(site.original) < site.end-site.start &&
		source[site.start] == '"' &&
		source[site.end-1] == '"'
}

func decodeJSONStringLiteral(raw string) string {
	var decoded string

	err := json.Unmarshal([]byte(`"`+raw+`"`), &decoded)
	if err != nil {
		return raw
	}

	return decoded
}

func classifyJSONMatcherSites(source string, sites []matcherSourceSite) []bool {
	embedded := make([]bool, len(sites))
	inString := false
	escaped := false
	cursor := 0

	for idx, site := range sites {
		for cursor < site.start {
			ch := source[cursor]

			switch {
			case escaped:
				escaped = false
			case inString && ch == '\\':
				escaped = true
			case ch == '"':
				inString = !inString
			}

			cursor++
		}

		if inString && !isInsideJSONObjectKey(source, site.end) {
			embedded[idx] = true
		}

		cursor = site.end
	}

	return embedded
}

// isInsideJSONObjectKey reports whether the JSON string literal continuing at
// offset ends at an object key (followed by ':').
func isInsideJSONObjectKey(source string, offset int) bool {
	escaped := false

	for i := offset; i < len(source); i++ {
		switch {
		case escaped:
			escaped = false
		case source[i] == '\\':
			escaped = true
		case source[i] == '"':
			rest := strings.TrimLeft(source[i+1:], " \t\n\r")

			return strings.HasPrefix(rest, ":")
		}
	}

	return false
}

func substituteJSONLiteralSites(source string, sites []matcherSourceSite, embedded []bool) string {
	var result strings.Builder

	lastEnd := 0

	for index, site := range sites {
		result.WriteString(source[lastEnd:site.start])

		if !embedded[index] {
			result.WriteString("null")
		}

		lastEnd = site.end
	}

	result.WriteString(source[lastEnd:])

	return result.String()
}

func containsAnyStringValue(values map[string]struct{}, candidate string) bool {
	if _, exists := values[candidate]; exists {
		return true
	}

	for value := range values {
		if strings.Contains(value, candidate) {
			return true
		}
	}

	return false
}

// parseExpectedJSONFile reads and parses an expected file, replacing template expressions with matchers.
func parseExpectedJSONFile(path string, opts matcherCompileOptions) (*expectedJSON, error) {
	content, err := os.ReadFile(path) //nolint:gosec // Path is controlled by test code.
	if err != nil {
		return nil, fmt.Errorf("failed to read expected file: %w", err)
	}

	return parseExpectedJSONString(string(content), opts)
}

func parseExpectedJSONString(content string, opts matcherCompileOptions) (*expectedJSON, error) {
	program, err := compileMatcherProgram(content, jsonMatcherPreparer{}, opts)
	if err != nil {
		compileErr, ok := errors.AsType[*matcherCompileError](err)
		if ok {
			return nil, fmt.Errorf("failed to parse matcher %q: %w", compileErr.expression, compileErr.cause)
		}

		return nil, fmt.Errorf("failed to parse expected file as JSON: %w", err)
	}

	expected := &expectedJSON{Raw: program.original}

	var data any

	err = decodeJSON([]byte(program.sourceForParser()), &data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse expected file as JSON: %w", err)
	}

	replaced, err := program.resolve(data)
	if err != nil {
		return nil, err
	}

	expected.Data = replaced

	return expected, nil
}

func decodeJSON(data []byte, target *any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	err := decoder.Decode(target)
	if err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}

	var extra any

	extraErr := decoder.Decode(&extra)
	if errors.Is(extraErr, io.EOF) {
		return nil
	}

	if extraErr != nil {
		return fmt.Errorf("decode JSON: %w", extraErr)
	}

	return errJSONTrailingContent
}

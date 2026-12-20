package testastic

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Matcher parsing and registration errors.
var (
	// errInvalidRegexSyntax is returned when a regex matcher has invalid syntax.
	// Example: {{regex `[invalid`}} - unclosed character class.
	errInvalidRegexSyntax = errors.New("invalid regex syntax")

	// errInvalidOneOfSyntax is returned when a oneOf matcher has invalid arguments.
	// Arguments must be quoted strings: {{oneOf "a" "b"}}, not {{oneOf a b}}.
	errInvalidOneOfSyntax = errors.New("invalid oneOf syntax")

	// errUnknownMatcher is returned when a matcher expression is not recognized.
	// This can occur if a custom matcher was not registered with [WithMatcher].
	errUnknownMatcher = errors.New("unknown matcher")

	// errInvalidMatcherName is returned when a matcher name fails the identifier grammar.
	errInvalidMatcherName = errors.New("matcher name must match ^[A-Za-z_][A-Za-z0-9_-]*$")

	// errNilMatcherFactory is returned when a matcher registration passes a nil factory.
	errNilMatcherFactory = errors.New("matcher factory must not be nil")

	// errBuiltinMatcherName is returned when a registration tries to override a built-in matcher.
	errBuiltinMatcherName = errors.New("cannot override built-in matcher")

	// errNilMatcher is returned when a custom MatcherFactory returns (nil, nil).
	errNilMatcher = errors.New("matcher factory returned nil matcher")
)

var matcherNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// Matcher defines the interface for custom value matching.
//
// The runtime type of actual passed to Match depends on the document format:
//   - [AssertJSON]: string, bool, nil, [encoding/json.Number], map[string]any, or []any
//   - [AssertYAML]: string, bool, nil, int64/uint64/float64, map[string]any, or []any
//   - [AssertHTML] and [AssertFile]: string
//
// String is displayed in failure diffs and diagnostics. When a matcher still
// matches during golden-file updates (or is {{ignore}}), the original template
// expression from the expected file is preserved rather than calling String.
// Failing matchers are replaced with the actual value.
type Matcher interface {
	// Match returns true if the actual value matches the expected pattern.
	Match(actual any) bool
	// String returns a description of what this matcher expects.
	String() string
}

type anyStringMatcher struct{}

const anyStringMatcherValue = "{{anyString}}"

func (m anyStringMatcher) Match(actual any) bool {
	_, ok := actual.(string)

	return ok
}

func (m anyStringMatcher) String() string {
	return anyStringMatcherValue
}

// anyIntMatcher matches any integer value (including float64 with no decimal part).
type anyIntMatcher struct{}

func (m anyIntMatcher) Match(actual any) bool {
	num, ok := numberToDecimal(actual)

	return ok && num.isInt()
}

func (m anyIntMatcher) String() string {
	return "{{anyInt}}"
}

// anyFloatMatcher matches any numeric value.
type anyFloatMatcher struct{}

func (m anyFloatMatcher) Match(actual any) bool {
	_, ok := numberToDecimal(actual)

	return ok
}

func (m anyFloatMatcher) String() string {
	return "{{anyFloat}}"
}

type anyBoolMatcher struct{}

func (m anyBoolMatcher) Match(actual any) bool {
	_, ok := actual.(bool)

	return ok
}

func (m anyBoolMatcher) String() string {
	return "{{anyBool}}"
}

// anyValueMatcher matches any value including null.
type anyValueMatcher struct{}

func (m anyValueMatcher) Match(actual any) bool {
	return true
}

func (m anyValueMatcher) String() string {
	return "{{anyValue}}"
}

// ignoreMatcher indicates a field should be skipped during comparison.
type ignoreMatcher struct{}

func (m ignoreMatcher) Match(actual any) bool {
	return true
}

func (m ignoreMatcher) String() string {
	return "{{ignore}}"
}

func isIgnore(m Matcher) bool {
	_, ok := unwrapMatcher(m).(ignoreMatcher)

	return ok
}

type regexMatcher struct {
	pattern string
	re      *regexp.Regexp
}

func (m *regexMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	return m.re.MatchString(s)
}

func (m *regexMatcher) String() string {
	// A backtick in the pattern cannot be represented inside backtick
	// delimiters, so fall back to the double-quoted form, which parseMatcher
	// also accepts. This keeps String() round-trippable for -update.
	if strings.ContainsRune(m.pattern, '`') {
		return fmt.Sprintf("{{regex %s}}", strconv.Quote(m.pattern))
	}

	return fmt.Sprintf("{{regex `%s`}}", m.pattern)
}

// oneOfMatcher matches values against one of its quoted candidates: exact
// string values, JSON/YAML numbers matching numeric candidates (for example,
// "1" matches 1 and 1.0), and JSON/YAML booleans matching exact "true" or
// "false".
type oneOfMatcher struct {
	values []any
}

func (m *oneOfMatcher) Match(actual any) bool {
	if actNum, ok := numberToDecimal(actual); ok {
		return slices.ContainsFunc(m.values, func(candidate any) bool {
			// Numbers decoded from JSON arrive as json.Number, so compare
			// numerically (consistent with anyInt/anyFloat) rather than by
			// dynamic type, which would never match a string candidate.
			candNum, ok := oneOfValueToDecimal(candidate)

			return ok && candNum.equal(actNum)
		})
	}

	if actBool, ok := actual.(bool); ok {
		return slices.ContainsFunc(m.values, func(candidate any) bool {
			candBool, ok := oneOfValueToBool(candidate)

			return ok && candBool == actBool
		})
	}

	return slices.ContainsFunc(m.values, func(candidate any) bool {
		// reflect.DeepEqual handles structured values and never panics, unlike
		// == on uncomparable types such as maps and slices.
		return reflect.DeepEqual(candidate, actual)
	})
}

// oneOfValueToDecimal converts a oneOf candidate to a canonical decimal for
// numeric comparison. Candidates parsed from template syntax are always
// strings, so a numeric-looking string is parsed as a JSON number.
func oneOfValueToDecimal(candidate any) (canonicalDecimal, bool) {
	if s, ok := candidate.(string); ok {
		return parseJSONNumberDecimal(s)
	}

	return numberToDecimal(candidate)
}

// oneOfValueToBool converts a oneOf candidate to a boolean for matching JSON
// and YAML boolean values. Only exact "true" and "false" strings (or bool
// values) convert, while numeric or mixed-case strings do not.
func oneOfValueToBool(candidate any) (bool, bool) {
	switch v := candidate.(type) {
	case string:
		switch v {
		case strconv.FormatBool(true):
			return true, true
		case strconv.FormatBool(false):
			return false, true
		}
	case bool:
		return v, true
	}

	return false, false
}

func (m *oneOfMatcher) String() string {
	quoted := make([]string, len(m.values))
	for i, v := range m.values {
		quoted[i] = strconv.Quote(fmt.Sprintf("%v", v))
	}

	return fmt.Sprintf("{{oneOf %s}}", strings.Join(quoted, " "))
}

// anyUUIDMatcher matches case-insensitive 8-4-4-4-12 hexadecimal UUID strings
// (any version/variant, including nil UUIDs and v7/v8).
type anyUUIDMatcher struct {
	re *regexp.Regexp
}

func (m *anyUUIDMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	return m.re.MatchString(strings.ToLower(s))
}

func (m *anyUUIDMatcher) String() string {
	return "{{anyUUID}}"
}

// anyDateTimeMatcher matches ISO 8601 datetime strings.
type anyDateTimeMatcher struct {
	re *regexp.Regexp
}

const (
	dateTimeTimeSubmatch     = 1
	dateTimeFractionSubmatch = 2
	dateTimeZoneSubmatch     = 3
)

func (m *anyDateTimeMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	matches := m.re.FindStringSubmatch(s)
	if matches == nil || !validDateTimeOffset(matches[dateTimeZoneSubmatch]) {
		return false
	}

	parseable, ok := normalizeDateTimeForParsing(
		s,
		matches[dateTimeTimeSubmatch],
		matches[dateTimeFractionSubmatch],
	)
	if !ok {
		return false
	}

	for _, layout := range dateTimeLayouts {
		_, err := time.Parse(layout, parseable)
		if err == nil {
			return true
		}
	}

	return false
}

func normalizeDateTimeForParsing(value, timeValue, fraction string) (string, bool) {
	if timeValue == "" {
		return value, true
	}

	if value[11:13] == "24" {
		if value[14:19] != "00:00" || strings.Trim(fraction, ".0") != "" {
			return "", false
		}

		return value[:11] + "00" + value[13:], true
	}

	if value[17:19] == "60" {
		return value[:17] + "59" + value[19:], true
	}

	return value, true
}

func (m *anyDateTimeMatcher) String() string {
	return "{{anyDateTime}}"
}

func validDateTimeOffset(offset string) bool {
	if offset == "" || offset == "Z" {
		return true
	}

	hour, minute, _ := strings.Cut(offset[1:], ":")

	return hour <= "23" && minute <= "59"
}

type anyURLMatcher struct{}

func (m anyURLMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	return isValidHTTPURL(s)
}

func (m anyURLMatcher) String() string {
	return "{{anyURL}}"
}

func isValidHTTPURL(raw string) bool {
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	if parsed.Hostname() == "" || strings.HasSuffix(parsed.Host, ":") {
		return false
	}

	return isValidOptionalURLPort(parsed.Port())
}

func isValidOptionalURLPort(port string) bool {
	if port == "" {
		return true
	}

	portNum, err := strconv.Atoi(port)
	if err != nil {
		return false
	}

	return portNum >= 1 && portNum <= math.MaxUint16
}

// Template function constructors for creating built-in matchers.
// These are used by the template parser.

func anyString() Matcher {
	return anyStringMatcher{}
}

func anyInt() Matcher {
	return anyIntMatcher{}
}

func anyFloat() Matcher {
	return anyFloatMatcher{}
}

func anyBool() Matcher {
	return anyBoolMatcher{}
}

func anyValue() Matcher {
	return anyValueMatcher{}
}

func ignore() Matcher {
	return ignoreMatcher{}
}

func regex(pattern string) (Matcher, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern %q: %w", pattern, err)
	}

	return &regexMatcher{pattern: pattern, re: re}, nil
}

func oneOf(values ...any) Matcher {
	return &oneOfMatcher{values: values}
}

var (
	// uuidRegex matches lowercase hex UUID: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
	uuidRegex = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// dateTimeRegex matches ISO 8601 dates with optional time: YYYY-MM-DD[T]HH:MM:SS[.fractional][Z|+HH:MM].
	dateTimeRegex   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?)?$`)
	dateTimeLayouts = [...]string{
		time.DateOnly,
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
	}
)

func anyUUID() Matcher {
	return &anyUUIDMatcher{re: uuidRegex}
}

func anyDateTime() Matcher {
	return &anyDateTimeMatcher{re: dateTimeRegex}
}

func anyURL() Matcher {
	return anyURLMatcher{}
}

// MatcherFactory creates a [Matcher] from arguments extracted from a template expression.
// The args parameter contains everything after the matcher name in the template,
// with leading and trailing horizontal whitespace (ASCII spaces and tabs) trimmed.
//
// For {{myMatcher}}, args is an empty string.
// For {{myMatcher foo bar}} or {{myMatcher   foo bar}}, args is "foo bar".
//
// Return an error if the arguments are invalid. The error will be wrapped
// and reported during template parsing.
type MatcherFactory func(args string) (Matcher, error)

func isBuiltinMatcherName(name string) bool {
	switch name {
	case "anyString", "anyInt", "anyFloat", "anyBool", "anyValue",
		"ignore", "anyUUID", "anyDateTime", "anyURL", "regex", "oneOf":
		return true
	default:
		return false
	}
}

func validateMatcherRegistration(name string, factory MatcherFactory) error {
	if !matcherNamePattern.MatchString(name) {
		return fmt.Errorf("invalid matcher name %q: %w", name, errInvalidMatcherName)
	}

	if factory == nil {
		return fmt.Errorf("matcher %q: %w", name, errNilMatcherFactory)
	}

	if isBuiltinMatcherName(name) {
		return fmt.Errorf("matcher %q: %w", name, errBuiltinMatcherName)
	}

	return nil
}

func splitMatcherExpression(expr string) (string, string) {
	index := strings.IndexAny(expr, " \t")
	if index < 0 {
		return expr, ""
	}

	return expr[:index], strings.TrimLeft(expr[index+1:], " \t")
}

// parseMatcher creates a Matcher from a template expression.
// The expression is the content between the opening and closing delimiters.
// Built-in matchers are always resolved first, followed by scoped matchers
// registered with [WithMatcher].
func parseMatcher(expr string, scoped map[string]MatcherFactory) (Matcher, error) {
	name, args := splitMatcherExpression(expr)

	if m, handled, err := parseBuiltinMatcher(expr, name, args); handled {
		return m, err
	}

	factory, ok := scoped[name]
	if !ok {
		return nil, fmt.Errorf("unknown matcher expression %q: %w", expr, errUnknownMatcher)
	}

	m, err := factory(args)
	if err != nil {
		return nil, err
	}

	if isNilReceiver(m) {
		return nil, fmt.Errorf("matcher %q: %w", name, errNilMatcher)
	}

	return m, nil
}

func parseBuiltinMatcher(expr, name, args string) (Matcher, bool, error) {
	switch name {
	case "regex":
		m, err := parseRegexMatcher(expr, args)

		return m, true, err
	case "oneOf":
		m, err := parseOneOfMatcher(expr, args)

		return m, true, err
	}

	switch expr {
	case "anyString":
		return anyString(), true, nil
	case "anyInt":
		return anyInt(), true, nil
	case "anyFloat":
		return anyFloat(), true, nil
	case "anyBool":
		return anyBool(), true, nil
	case "anyValue":
		return anyValue(), true, nil
	case "ignore":
		return ignore(), true, nil
	case "anyUUID":
		return anyUUID(), true, nil
	case "anyDateTime":
		return anyDateTime(), true, nil
	case "anyURL":
		return anyURL(), true, nil
	}

	return nil, false, nil
}

func parseRegexMatcher(expr, arg string) (Matcher, error) {
	pattern, ok := extractBacktickArgValue(arg)
	if ok {
		return regex(pattern)
	}

	pattern, ok = extractQuotedArgValue(arg)
	if ok {
		return regex(pattern)
	}

	return nil, fmt.Errorf("invalid regex matcher %q: %w", expr, errInvalidRegexSyntax)
}

func parseOneOfMatcher(expr, arg string) (Matcher, error) {
	values, ok := extractQuotedArgs(arg)
	if ok {
		return oneOf(values...), nil
	}

	return nil, fmt.Errorf("invalid oneOf matcher %q: %w", expr, errInvalidOneOfSyntax)
}

func extractBacktickArgValue(s string) (string, bool) {
	s = strings.Trim(s, " \t")
	if len(s) >= 2 && s[0] == '`' {
		end := strings.IndexByte(s[1:], '`')
		if end >= 0 && strings.Trim(s[end+2:], " \t") == "" {
			return s[1 : end+1], true
		}
	}

	return "", false
}

func extractQuotedArgValue(s string) (string, bool) {
	s = normalizeQuotedMatcherSyntax(s)
	if len(s) >= 2 && s[0] == '"' {
		end := quotedMatcherEnd(s)
		if end >= 0 && strings.Trim(s[end+1:], " \t") == "" {
			unquoted, err := strconv.Unquote(s[:end+1])
			if err == nil {
				return unquoted, true
			}

			return s[1:end], true
		}
	}

	return "", false
}

// extractQuotedArgs extracts multiple quoted strings, rejecting any trailing
// unquoted or malformed tokens. Handles both regular quotes and JSON-escaped
// quotes (\" or \\").
func extractQuotedArgs(s string) ([]any, bool) {
	var result []any

	s = normalizeQuotedMatcherSyntax(s)

	for len(s) > 0 {
		if s[0] != '"' {
			return nil, false
		}

		end := quotedMatcherEnd(s)
		if end < 0 {
			return nil, false
		}

		unquoted, err := strconv.Unquote(s[:end+1])
		if err == nil {
			result = append(result, unquoted)
		} else {
			result = append(result, s[1:end])
		}

		s = strings.Trim(s[end+1:], " \t")
	}

	if len(result) == 0 {
		return nil, false
	}

	return result, true
}

func normalizeQuotedMatcherSyntax(s string) string {
	s = strings.Trim(s, " \t")
	if !strings.HasPrefix(s, `\"`) {
		return s
	}

	unquoted, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		return s
	}

	return unquoted
}

func quotedMatcherEnd(s string) int {
	escaped := false

	for index := 1; index < len(s); index++ {
		switch {
		case escaped:
			escaped = false
		case s[index] == '\\':
			escaped = true
		case s[index] == '"':
			return index
		}
	}

	return -1
}

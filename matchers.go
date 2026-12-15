package testastic

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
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
	// This can occur if a custom matcher was not registered with [WithMatcher] or [RegisterMatcher].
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
	num, ok := numberToRat(actual)

	return ok && num.IsInt()
}

func (m anyIntMatcher) String() string {
	return "{{anyInt}}"
}

// anyFloatMatcher matches any numeric value.
type anyFloatMatcher struct{}

func (m anyFloatMatcher) Match(actual any) bool {
	_, ok := numberToRat(actual)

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
	_, ok := m.(ignoreMatcher)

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

type oneOfMatcher struct {
	values []any
}

func (m *oneOfMatcher) Match(actual any) bool {
	actNum, actIsNum := numberToRat(actual)

	for _, candidate := range m.values {
		if actIsNum {
			// Numbers decoded from JSON arrive as json.Number, so compare
			// numerically (consistent with anyInt/anyFloat) rather than by
			// dynamic type, which would never match a string candidate.
			if candNum, ok := oneOfValueToRat(candidate); ok && candNum.Cmp(actNum) == 0 {
				return true
			}

			continue
		}

		// reflect.DeepEqual handles structured values and never panics, unlike
		// == on uncomparable types such as maps and slices.
		if reflect.DeepEqual(candidate, actual) {
			return true
		}
	}

	return false
}

// oneOfValueToRat converts a oneOf candidate to a rational for numeric
// comparison. Candidates parsed from template syntax are always strings, so a
// numeric-looking string is parsed as a JSON number.
func oneOfValueToRat(candidate any) (*big.Rat, bool) {
	if s, ok := candidate.(string); ok {
		return parseJSONNumberRat(s)
	}

	return numberToRat(candidate)
}

func (m *oneOfMatcher) String() string {
	quoted := make([]string, len(m.values))
	for i, v := range m.values {
		quoted[i] = strconv.Quote(fmt.Sprintf("%v", v))
	}

	return fmt.Sprintf("{{oneOf %s}}", strings.Join(quoted, " "))
}

// anyUUIDMatcher matches UUID strings (RFC 4122).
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

type anyURLMatcher struct {
	re *regexp.Regexp
}

func (m *anyURLMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	return m.re.MatchString(s)
}

func (m *anyURLMatcher) String() string {
	return "{{anyURL}}"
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
	// urlRegex matches HTTP/HTTPS URLs: scheme://host with optional path.
	urlRegex = regexp.MustCompile(`^https?://[^\s/$.?#].[^\s]*$`)
)

func anyUUID() Matcher {
	return &anyUUIDMatcher{re: uuidRegex}
}

func anyDateTime() Matcher {
	return &anyDateTimeMatcher{re: dateTimeRegex}
}

func anyURL() Matcher {
	return &anyURLMatcher{re: urlRegex}
}

// MatcherFactory creates a [Matcher] from arguments extracted from a template expression.
// The args parameter contains everything after the matcher name in the template.
//
// For {{myMatcher}}, args is an empty string.
// For {{myMatcher foo bar}}, args is "foo bar".
//
// Return an error if the arguments are invalid. The error will be wrapped
// and reported during template parsing.
type MatcherFactory func(args string) (Matcher, error)

var (
	customMatchersMu sync.RWMutex
	customMatchers   = make(map[string]MatcherFactory)
)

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

// RegisterMatcher registers a custom matcher factory with the given name in
// the global registry. Once registered, the matcher can be used in expected
// files as {{name}} or {{name args}}.
//
// Prefer [WithMatcher] for per-assertion scoped matchers in parallel tests.
// Registration with RegisterMatcher should typically happen in TestMain or an
// init function to ensure matchers are available before tests run.
//
// RegisterMatcher panics if name does not match ^[A-Za-z_][A-Za-z0-9_-]*$, if
// factory is nil, or if name matches a built-in matcher. Registering the same
// valid name more than once overwrites the previous registration.
//
// Example without arguments:
//
//	testastic.RegisterMatcher("orderID", func(args string) (testastic.Matcher, error) {
//	    return &orderIDMatcher{}, nil
//	})
//	// Use in expected file: "id": "{{orderID}}"
//
// Example with arguments:
//
//	testastic.RegisterMatcher("minLength", func(args string) (testastic.Matcher, error) {
//	    n, err := strconv.Atoi(strings.TrimSpace(args))
//	    if err != nil {
//	        return nil, fmt.Errorf("minLength requires integer argument: %w", err)
//	    }
//	    return &minLengthMatcher{min: n}, nil
//	})
//	// Use in expected file: "name": "{{minLength 3}}"
//
// Custom matchers must implement the [Matcher] interface.
func RegisterMatcher(name string, factory MatcherFactory) {
	err := validateMatcherRegistration(name, factory)
	if err != nil {
		panic("testastic: " + err.Error())
	}

	customMatchersMu.Lock()
	defer customMatchersMu.Unlock()

	customMatchers[name] = factory
}

func getCustomMatcherFactory(name string) (MatcherFactory, bool) {
	customMatchersMu.RLock()
	defer customMatchersMu.RUnlock()

	factory, ok := customMatchers[name]

	return factory, ok
}

func lookupCustomMatcherFactory(name string, scoped map[string]MatcherFactory) (MatcherFactory, bool) {
	if factory, ok := scoped[name]; ok {
		return factory, true
	}

	return getCustomMatcherFactory(name)
}

// parseMatcher creates a Matcher from a template expression.
// The expression is the content between {{ and }}, without the braces.
// Built-in matchers are always resolved first, followed by scoped matchers
// from [WithMatcher] and finally global matchers from [RegisterMatcher].
func parseMatcher(expr string, scoped map[string]MatcherFactory) (Matcher, error) {
	if m, handled, err := parseBuiltinMatcher(expr); handled {
		return m, err
	}

	name, args, _ := strings.Cut(expr, " ")

	factory, ok := lookupCustomMatcherFactory(name, scoped)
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

func parseBuiltinMatcher(expr string) (Matcher, bool, error) {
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
	case "regex":
		return nil, true, fmt.Errorf("invalid regex matcher %q: %w", expr, errInvalidRegexSyntax)
	case "oneOf":
		return nil, true, fmt.Errorf("invalid oneOf matcher %q: %w", expr, errInvalidOneOfSyntax)
	}

	if strings.HasPrefix(expr, "regex ") {
		m, err := parseRegexMatcher(expr)

		return m, true, err
	}

	if strings.HasPrefix(expr, "oneOf ") {
		m, err := parseOneOfMatcher(expr)

		return m, true, err
	}

	return nil, false, nil
}

func parseRegexMatcher(expr string) (Matcher, error) {
	arg := expr[len("regex "):]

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

func parseOneOfMatcher(expr string) (Matcher, error) {
	values := extractQuotedArgs(expr[len("oneOf "):])
	if len(values) > 0 {
		return oneOf(values...), nil
	}

	return nil, fmt.Errorf("invalid oneOf matcher %q: %w", expr, errInvalidOneOfSyntax)
}

func extractBacktickArgValue(s string) (string, bool) {
	s = trimSpace(s)
	if len(s) >= 2 && s[0] == '`' {
		end := indexOf(s[1:], '`')
		if end >= 0 {
			return s[1 : end+1], true
		}
	}

	return "", false
}

func extractQuotedArgValue(s string) (string, bool) {
	s = normalizeQuotedMatcherSyntax(s)
	if len(s) >= 2 && s[0] == '"' {
		end := quotedMatcherEnd(s)
		if end >= 0 {
			unquoted, err := strconv.Unquote(s[:end+1])
			if err == nil {
				return unquoted, true
			}

			return s[1:end], true
		}
	}

	return "", false
}

// extractQuotedArgs extracts multiple quoted strings.
// Handles both regular quotes and JSON-escaped quotes (\" or \\").
func extractQuotedArgs(s string) []any {
	var result []any

	s = normalizeQuotedMatcherSyntax(s)

	for len(s) > 0 && s[0] == '"' {
		end := quotedMatcherEnd(s)
		if end < 0 {
			break
		}

		unquoted, err := strconv.Unquote(s[:end+1])
		if err == nil {
			result = append(result, unquoted)
		} else {
			result = append(result, s[1:end])
		}

		s = trimSpace(s[end+1:])
	}

	return result
}

func normalizeQuotedMatcherSyntax(s string) string {
	s = trimSpace(s)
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

func trimSpace(s string) string {
	start := 0

	for start < len(s) && (s[start] == ' ' || s[start] == '\t') {
		start++
	}

	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}

	return s[start:end]
}

func indexOf(s string, c byte) int {
	for i := range len(s) {
		if s[i] == c {
			return i
		}
	}

	return -1
}

package testastic

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// assertType identifies which assertion function is being called.
type assertType string

// optionMeta records which option was applied and which assertion types support it.
type optionMeta struct {
	name        string
	supportedBy []assertType
}

// DocumentOption configures the behavior of document assertions ([AssertJSON],
// [AssertYAML], [AssertHTML], [AssertFile], and their Require counterparts).
// Use the provided option constructors (such as [IgnoreFields],
// [IgnoreArrayOrder], [WithMatcher], [WithDiffContext], [FullDiff],
// [WithMessage], and [WithMessagef]) to create options.
type DocumentOption interface {
	applyDocument(cfg *config)
}

// AssertOption configures the behavior of general and collection assertions
// (such as [Equal], [NoError], [Len], and their Require counterparts).
// Use [WithMessage] or [WithMessagef] to attach failure context.
type AssertOption interface {
	applyAssert(cfg *assertConfig)
}

// MessageOption attaches a custom failure message to document assertions
// ([DocumentOption]), eventual assertions ([EventuallyOption]), and general or
// collection assertions ([AssertOption]).
type MessageOption interface {
	DocumentOption
	EventuallyOption
	AssertOption
}

type documentOptionFunc func(*config)

func (f documentOptionFunc) applyDocument(cfg *config) {
	f(cfg)
}

type messageOption struct {
	message string
}

func (o messageOption) applyDocument(cfg *config) {
	cfg.Message = o.message
}

func (o messageOption) applyEventually(cfg *eventuallyConfig) {
	cfg.Message = o.message
}

func (o messageOption) applyAssert(cfg *assertConfig) {
	cfg.message = o.message
}

type assertConfig struct {
	message string
}

// config holds all configuration for assertion comparison.
// Shared fields apply to all assertion types. HTML-specific fields
// are only used by AssertHTML and are ignored by other assertion types.
type config struct {
	IgnoreArrayOrder      bool
	IgnoreArrayOrderPaths []string
	IgnoredFields         []string
	Update                bool
	Message               string

	IgnoreComments        bool
	PreserveWhitespace    bool
	HTMLFragmentContext   string
	HTMLFragmentErrors    []error
	IgnoredElements       []string
	IgnoredElementPaths   []string
	IgnoredAttributes     []string
	IgnoredAttributePaths []string

	Matchers        map[string]MatcherFactory
	MatcherErrors   []error
	DisableMatchers bool
	OpenDelim       string
	CloseDelim      string
	DelimErrors     []error

	DiffContextMode   diffContextMode
	DiffContextLines  int
	DiffContextErrors []error

	PathErrors []error

	// applied tracks which options were set for validation.
	applied []optionMeta
}

var (
	errInvalidDelimiters     = errors.New("delimiters must not be empty")
	errNegativeDiffContext   = errors.New("diff context lines must not be negative")
	errInvalidArrayPath      = errors.New(`array order path must start with "$", "$.", or "$[<index>]"`)
	errInvalidAttributePath  = errors.New(`attribute path must use non-empty "path@attribute" format`)
	errInvalidHTMLContextTag = errors.New("context tag must be a non-empty valid HTML tag name")
)

const (
	assertJSON assertType = "json"
	assertYAML assertType = "yaml"
	assertHTML assertType = "html"
	assertFile assertType = "file"
)

// WithMessage attaches a custom message to an assertion failure.
// The message is stored verbatim without printf formatting, preserving literal
// percent signs. It works with document, eventual, general, and collection
// assertions and their Require counterparts. When supplied multiple times on
// the same assertion (including when mixed with [WithMessagef]), the last
// option wins.
func WithMessage(msg string) MessageOption {
	return messageOption{message: msg}
}

// WithMessagef formats a custom message for an assertion failure using
// [fmt.Sprintf]. Formatting happens eagerly on every call, even when the
// assertion passes, so go vet can validate format verbs and arguments. It
// works with document, eventual, general, and collection assertions and their
// Require counterparts. When supplied multiple times on the same assertion
// (including when mixed with [WithMessage]), the last option wins.
func WithMessagef(format string, args ...any) MessageOption {
	return messageOption{message: fmt.Sprintf(format, args...)}
}

// WithMatcher registers a custom matcher scoped to a single document assertion
// call. Repeated calls with different names accumulate, and repeated calls with
// the same name use last-wins semantics.
//
// Passing an invalid name (must match ^[A-Za-z_][A-Za-z0-9_-]*$), a nil
// factory, or a built-in matcher name fails the assertion fatally.
func WithMatcher(name string, factory MatcherFactory) DocumentOption {
	return documentOptionFunc(func(c *config) {
		err := validateMatcherRegistration(name, factory)
		if err != nil {
			c.MatcherErrors = append(c.MatcherErrors, err)

			return
		}

		if c.Matchers == nil {
			c.Matchers = make(map[string]MatcherFactory)
		}

		c.Matchers[name] = factory
	})
}

// DisableMatchers treats expected file content literally, disabling template
// matcher parsing. Use this when asserting files that contain literal {{...}}
// syntax such as Go templates, Helm charts, or GitHub Actions workflows.
//
// When combined with [WithDelimiters], DisableMatchers takes precedence so
// matchers are not parsed, though invalid empty delimiters are still rejected
// fatally during option validation.
func DisableMatchers() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.DisableMatchers = true
	})
}

// WithDelimiters overrides the template matcher delimiters (default "{{" and
// "}}") for a single document assertion. Both left and right must be non-empty,
// or the assertion fails fatally during option validation. Use this when an
// expected file contains literal {{...}} text alongside dynamic matchers (for
// example, WithDelimiters("[[", "]]")).
//
// When combined with [DisableMatchers], [DisableMatchers] takes precedence so
// matchers are not parsed, though invalid empty delimiters are still rejected
// fatally during option validation.
func WithDelimiters(left, right string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		if left == "" || right == "" {
			c.DelimErrors = append(
				c.DelimErrors,
				fmt.Errorf("invalid delimiters (%q, %q): %w", left, right, errInvalidDelimiters),
			)

			return
		}

		c.OpenDelim = left
		c.CloseDelim = right
	})
}

// WithDiffContext sets the number of unchanged context lines shown before and
// after each changed block in document failure diffs, using unified diff hunk
// headers (@@ -start,count +start,count @@) when unchanged regions are
// collapsed.
//
// By default, documents up to 50 lines render in full, and larger documents
// render unified hunks with 3 lines of context. Passing a negative value fails
// the assertion fatally, even if another diff context option follows. Use
// [FullDiff] to always render every unchanged line. When combined with
// [FullDiff] or repeated, the last option wins.
func WithDiffContext(lines int) DocumentOption {
	return documentOptionFunc(func(c *config) {
		if lines < 0 {
			c.DiffContextErrors = append(
				c.DiffContextErrors,
				fmt.Errorf("invalid diff context (%d): %w", lines, errNegativeDiffContext),
			)

			return
		}

		c.DiffContextMode = diffContextFixed
		c.DiffContextLines = lines
	})
}

// FullDiff forces document failure diffs to render every unchanged line of the
// document without collapsing regions into context-windowed hunks.
//
// When combined with [WithDiffContext], the last option wins (any negative
// [WithDiffContext] still fails validation fatally).
func FullDiff() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.DiffContextMode = diffContextFull
		c.DiffContextLines = 0
	})
}

// IgnoreFields excludes the specified fields from JSON or YAML comparison.
// Fields can be specified by name (matches at any depth) or by full path.
//
// By name (matches all occurrences):
//
//	IgnoreFields("id", "timestamp")  // ignores all "id" and "timestamp" fields
//
// By path (matches specific locations):
//
//	IgnoreFields("$.user.id", "$.metadata.createdAt")
//
// Path format uses JSONPath-like syntax:
//   - $ represents the root
//   - .field accesses object properties
//   - [0] accesses array elements
func IgnoreFields(fields ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoredFields = append(c.IgnoredFields, fields...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreFields",
			supportedBy: []assertType{assertJSON, assertYAML},
		})
	})
}

// IgnoreArrayOrder makes array comparison order-insensitive globally.
// When enabled, arrays are compared as sets: [1, 2, 3] equals [3, 1, 2].
//
// Use [IgnoreArrayOrderAt] to apply order-insensitive comparison
// only at specific paths.
func IgnoreArrayOrder() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoreArrayOrder = true
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreArrayOrder",
			supportedBy: []assertType{assertJSON, assertYAML},
		})
	})
}

// IgnoreArrayOrderAt makes array comparison order-insensitive at the specified paths.
// Unlike [IgnoreArrayOrder], this only affects arrays at the given paths.
//
// Path format uses JSONPath-like syntax rooted at $:
//
//	IgnoreArrayOrderAt("$")                            // root-level array
//	IgnoreArrayOrderAt("$.items")                      // root-level items array
//	IgnoreArrayOrderAt("$.items", "$.users[0].roles")  // multiple paths
//
// The option also applies to nested arrays within each specified path.
// Passing an empty string or a path that is not $-rooted (such as a bare field
// name like "items") fails the assertion fatally.
func IgnoreArrayOrderAt(paths ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		for _, path := range paths {
			if !isValidArrayOrderPath(path) {
				c.PathErrors = append(
					c.PathErrors,
					fmt.Errorf("IgnoreArrayOrderAt(%q): %w", path, errInvalidArrayPath),
				)

				continue
			}

			c.IgnoreArrayOrderPaths = append(c.IgnoreArrayOrderPaths, path)
		}

		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreArrayOrderAt",
			supportedBy: []assertType{assertJSON, assertYAML},
		})
	})
}

// Update forces updating the expected file with the actual value.
// This is equivalent to setting TESTASTIC_UPDATE=true (or passing -update when
// your test package registers that flag).
//
// Across AssertJSON, AssertYAML, AssertHTML, and AssertFile, update mode
// preserves existing template expressions for passing matchers and {{ignore}},
// and replaces failing matchers (including root-level matchers) with the actual
// value so the next normal test run passes.
//
// Use this option when you need to programmatically update expected files:
//
//	if shouldUpdateGoldenFiles {
//	    testastic.AssertJSON(t, expected, actual, testastic.Update())
//	}
func Update() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.Update = true
	})
}

// IgnoreHTMLComments excludes HTML comment nodes (<!-- ... -->) from comparison.
func IgnoreHTMLComments() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoreComments = true
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreHTMLComments",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// PreserveWhitespace disables whitespace normalization in HTML comparison.
func PreserveWhitespace() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.PreserveWhitespace = true
		c.applied = append(c.applied, optionMeta{
			name:        "PreserveWhitespace",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// HTMLFragment parses both expected and actual HTML as a fragment using
// [golang.org/x/net/html.ParseFragment] with contextTag as the parent element
// (for example, "body", "div", "tbody", "tr", or "select").
//
// By default, [AssertHTML] uses full-document HTML5 parsing, which wraps
// partial snippets in <html><head></head><body>...</body></html> on missing-file
// creation or update and strips bare context-dependent tags such as <tr> and
// <td>. Use HTMLFragment when testing HTML components or partial snippets so
// fragment tags are preserved without synthetic document wrappers, and HTML
// path options (such as [IgnoreElementAt], [IgnoreAttributeAt], and
// [IgnoreChildOrderAt]) resolve from the fragment root (for example,
// "tr > td").
//
// contextTag is matched case-insensitively and normalized to lowercase.
// Passing an empty string or an invalid HTML tag name fails the assertion
// fatally. When repeated, the last valid HTMLFragment option wins, while any
// invalid HTMLFragment option still fails validation fatally.
func HTMLFragment(contextTag string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.applied = append(c.applied, optionMeta{
			name:        "HTMLFragment",
			supportedBy: []assertType{assertHTML},
		})

		if !isValidHTMLContextTag(contextTag) {
			c.HTMLFragmentErrors = append(
				c.HTMLFragmentErrors,
				fmt.Errorf("HTMLFragment(%q): %w", contextTag, errInvalidHTMLContextTag),
			)

			return
		}

		c.HTMLFragmentContext = strings.ToLower(contextTag)
	})
}

// IgnoreChildOrder makes child element comparison order-insensitive globally in HTML.
// Child elements are compared as sets rather than sequences.
func IgnoreChildOrder() DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoreArrayOrder = true
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreChildOrder",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// IgnoreChildOrderAt makes child element comparison order-insensitive at the
// specified HTML paths and their descendants.
//
// Paths use " > " separators, where the first sibling of a tag has no index
// suffix and subsequent siblings use zero-based indices ([1], [2], and so on).
// A fully unindexed path (no [n] suffix on any segment, for example
// "html > body > div > ul") matches across all sibling elements of each tag.
// A path containing any [n] suffix (for example "html > body > div[1] > ul")
// matches exact paths only.
func IgnoreChildOrderAt(paths ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoreArrayOrderPaths = append(c.IgnoreArrayOrderPaths, paths...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreChildOrderAt",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// IgnoreElements excludes elements matching the specified tag names from HTML comparison.
// Tag matching is case-insensitive.
func IgnoreElements(tags ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoredElements = append(c.IgnoredElements, tags...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreElements",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// IgnoreElementAt excludes HTML elements at the specified paths from comparison.
//
// Paths use " > " separators and match exact paths only. The first sibling of a
// tag has no index suffix, and subsequent siblings use zero-based indices ([1],
// [2], and so on). For example, "html > body > div > span" matches only the
// first span under the first div, while "html > body > div[1]" matches only
// the second div. Unlike [IgnoreChildOrderAt] and [IgnoreAttributeAt],
// unindexed paths do not match later siblings.
func IgnoreElementAt(paths ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoredElementPaths = append(c.IgnoredElementPaths, paths...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreElementAt",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// IgnoreAttributes excludes the specified attribute names from HTML comparison globally.
func IgnoreAttributes(attrs ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoredAttributes = append(c.IgnoredAttributes, attrs...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreAttributes",
			supportedBy: []assertType{assertHTML},
		})
	})
}

// IgnoreAttributeAt excludes specific attributes at given HTML paths.
// Each entry uses "path@attribute" format, for example
// "html > body > div@class" or "html > body > div[1]@id".
//
// Paths use " > " separators, where the first sibling of a tag has no index
// suffix and subsequent siblings use zero-based indices ([1], [2], and so on).
// A fully unindexed path (no [n] suffix on any segment, for example
// "html > body > div@class") matches across all sibling elements of each tag.
// A path containing any [n] suffix (for example "html > body > div[1]@id")
// matches exact paths only. Passing a malformed entry (missing "@", empty path
// before "@", or empty attribute name after "@") fails the assertion fatally.
func IgnoreAttributeAt(pathAttrs ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		for _, entry := range pathAttrs {
			if !isValidAttributePath(entry) {
				c.PathErrors = append(
					c.PathErrors,
					fmt.Errorf("IgnoreAttributeAt(%q): %w", entry, errInvalidAttributePath),
				)

				continue
			}

			c.IgnoredAttributePaths = append(c.IgnoredAttributePaths, entry)
		}

		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreAttributeAt",
			supportedBy: []assertType{assertHTML},
		})
	})
}

func newAssertConfig(opts []AssertOption) *assertConfig {
	cfg := &assertConfig{}

	for _, opt := range opts {
		if opt != nil {
			opt.applyAssert(cfg)
		}
	}

	return cfg
}

func validateDocumentConfig(tb testing.TB, assertName string, target assertType, cfg *config) bool {
	tb.Helper()

	if len(cfg.MatcherErrors) > 0 {
		tb.Fatalf("testastic: invalid matcher option for %s: %v", assertName, errors.Join(cfg.MatcherErrors...))

		return false
	}

	if len(cfg.DelimErrors) > 0 {
		tb.Fatalf("testastic: invalid delimiter option for %s: %v", assertName, errors.Join(cfg.DelimErrors...))

		return false
	}

	if len(cfg.DiffContextErrors) > 0 {
		tb.Fatalf("testastic: invalid diff context option for %s: %v", assertName, errors.Join(cfg.DiffContextErrors...))

		return false
	}

	if unsupported := cfg.validateOptions(target); len(unsupported) > 0 {
		tb.Fatalf("testastic: unsupported options for %s: %s", assertName, strings.Join(unsupported, ", "))

		return false
	}

	if len(cfg.PathErrors) > 0 {
		tb.Fatalf("testastic: invalid path option for %s: %v", assertName, errors.Join(cfg.PathErrors...))

		return false
	}

	if len(cfg.HTMLFragmentErrors) > 0 {
		tb.Fatalf(
			"testastic: invalid HTML fragment option for %s: %v",
			assertName,
			errors.Join(cfg.HTMLFragmentErrors...),
		)

		return false
	}

	return true
}

func newConfig(opts []DocumentOption) *config {
	cfg := &config{Update: shouldUpdate()}

	for _, opt := range opts {
		if opt != nil {
			opt.applyDocument(cfg)
		}
	}

	return cfg
}

// ShouldIgnoreArrayOrder checks if array order should be ignored at the given path.
// Returns true if global IgnoreArrayOrder is set, or if the path is at or under
// any path specified via [IgnoreArrayOrderAt].
func (c *config) ShouldIgnoreArrayOrder(path string) bool {
	if c.IgnoreArrayOrder {
		return true
	}

	for _, p := range c.IgnoreArrayOrderPaths {
		if p == path || strings.HasPrefix(path, p+".") || strings.HasPrefix(path, p+"[") {
			return true
		}
	}

	return false
}

// isExactPathIgnored reports whether path matches an explicit IgnoreFields entry.
func (c *config) isExactPathIgnored(path string) bool {
	return slices.Contains(c.IgnoredFields, path)
}

// isObjectFieldIgnored checks if an object field with the given path and exact
// key should be ignored, handling keys that contain dots (e.g. Kubernetes labels).
func (c *config) isObjectFieldIgnored(path, key string) bool {
	if len(c.IgnoredFields) == 0 {
		return false
	}

	for _, f := range c.IgnoredFields {
		if f == path || (key != "" && f == key) {
			return true
		}
	}

	return false
}

func (c *config) matcherOptions() matcherCompileOptions {
	openDelim, closeDelim := resolveDelimiters(c.OpenDelim, c.CloseDelim)

	return matcherCompileOptions{
		scoped:     c.Matchers,
		openDelim:  openDelim,
		closeDelim: closeDelim,
		disabled:   c.DisableMatchers,
	}
}

func (c *config) diffOptions() diffFormatOptions {
	return diffFormatOptions{
		mode:         c.DiffContextMode,
		contextLines: c.DiffContextLines,
	}
}

// validateOptions returns the names of options that are not supported by the given assertion type.
func (c *config) validateOptions(target assertType) []string {
	var unsupported []string

	for _, opt := range c.applied {
		if !slices.Contains(opt.supportedBy, target) {
			unsupported = append(unsupported, opt.name)
		}
	}

	return unsupported
}

func (c *config) isElementIgnored(tag string) bool {
	for _, t := range c.IgnoredElements {
		if strings.EqualFold(t, tag) {
			return true
		}
	}

	return false
}

func (c *config) isAttributeIgnored(path, attr string) bool {
	for _, a := range c.IgnoredAttributes {
		if strings.EqualFold(a, attr) {
			return true
		}
	}

	if slices.Contains(c.IgnoredAttributePaths, path+"@"+attr) {
		return true
	}

	unindexed := stripHTMLPathIndices(path)
	if unindexed != path && slices.Contains(c.IgnoredAttributePaths, unindexed+"@"+attr) {
		return true
	}

	return false
}

func (c *config) isElementPathIgnored(path string) bool {
	return slices.Contains(c.IgnoredElementPaths, path)
}

func (c *config) shouldIgnoreChildOrder(path string) bool {
	if c.IgnoreArrayOrder {
		return true
	}

	unindexed := stripHTMLPathIndices(path)

	for _, p := range c.IgnoreArrayOrderPaths {
		if p == path || strings.HasPrefix(path, p+" > ") {
			return true
		}

		if unindexed != path && (p == unindexed || strings.HasPrefix(unindexed, p+" > ")) {
			return true
		}
	}

	return false
}

// stripHTMLPathIndices removes sibling index suffixes (such as "[1]") from an
// HTML path so unindexed patterns match repeated sibling subtrees while
// indexed patterns remain exact.
func stripHTMLPathIndices(path string) string {
	if !strings.ContainsRune(path, '[') {
		return path
	}

	parts := strings.Split(path, " > ")
	for i, part := range parts {
		if before, _, found := strings.Cut(part, "["); found {
			parts[i] = before
		}
	}

	return strings.Join(parts, " > ")
}

func isValidArrayOrderPath(path string) bool {
	rest, ok := strings.CutPrefix(path, "$")
	if !ok {
		return false
	}

	for strings.HasPrefix(rest, "[") {
		index, after, found := strings.Cut(rest[1:], "]")
		if !found || !isDigits(index) {
			return false
		}

		rest = after
	}

	if rest == "" {
		return true
	}

	return strings.HasPrefix(rest, ".") && len(rest) > 1
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

func isValidAttributePath(entry string) bool {
	elemPath, attrName, found := strings.Cut(entry, "@")
	if !found {
		return false
	}

	return strings.TrimSpace(elemPath) != "" && strings.TrimSpace(attrName) != ""
}

func isValidHTMLContextTag(tag string) bool {
	if tag == "" {
		return false
	}

	for i := range len(tag) {
		b := tag[i]
		isLetter := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')

		if i == 0 {
			if !isLetter {
				return false
			}

			continue
		}

		isDigit := b >= '0' && b <= '9'
		if !isLetter && !isDigit && b != '-' {
			return false
		}
	}

	return true
}

// shouldUpdate checks if expected files should be updated.
// Checks for TESTASTIC_UPDATE environment variable or a registered -update flag.
func shouldUpdate() bool {
	if env := os.Getenv("TESTASTIC_UPDATE"); env != "" {
		return strings.ToLower(env) == "true" || env == "1"
	}

	if f := flag.Lookup("update"); f != nil {
		return f.Value.String() == "true"
	}

	return false
}

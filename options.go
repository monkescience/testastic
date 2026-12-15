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
// [IgnoreArrayOrder], [WithMatcher], [WithMessage], and [WithMessagef]) to
// create options.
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
	IgnoredElements       []string
	IgnoredAttributes     []string
	IgnoredAttributePaths []string

	Matchers      map[string]MatcherFactory
	MatcherErrors []error

	// applied tracks which options were set for validation.
	applied []optionMeta
}

const (
	assertJSON assertType = "json"
	assertYAML assertType = "yaml"
	assertHTML assertType = "html"
	assertFile assertType = "file"
)

// WithMessage attaches a custom message to an assertion failure.
// The message is stored verbatim without printf formatting, preserving literal
// percent signs. It works with document, eventual, general, and collection
// assertions and their Require counterparts.
func WithMessage(msg string) MessageOption {
	return messageOption{message: msg}
}

// WithMessagef formats a custom message for an assertion failure using
// [fmt.Sprintf]. Formatting happens eagerly on every call, even when the
// assertion passes, so go vet can validate format verbs and arguments. It
// works with document, eventual, general, and collection assertions and their
// Require counterparts.
func WithMessagef(format string, args ...any) MessageOption {
	return messageOption{message: fmt.Sprintf(format, args...)}
}

// WithMatcher registers a custom matcher scoped to a single document assertion
// call without mutating the global registry. Repeated calls with different
// names accumulate, and repeated calls with the same name use last-wins
// semantics. Scoped matchers take precedence over global matchers registered
// with [RegisterMatcher].
//
// Passing an invalid name (must match ^[A-Za-z_][A-Za-z0-9_-]*$, same rules as
// [RegisterMatcher]), a nil factory, or a built-in matcher name fails the
// assertion fatally.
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

// IgnoreFields excludes the specified fields from comparison.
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
			supportedBy: []assertType{assertJSON, assertYAML, assertHTML},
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
// Path format uses JSONPath-like syntax:
//
//	IgnoreArrayOrderAt("$.items")                      // root-level items array
//	IgnoreArrayOrderAt("$.items", "$.users[0].roles")  // multiple paths
//
// The option also applies to nested arrays within each specified path.
func IgnoreArrayOrderAt(paths ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoreArrayOrderPaths = append(c.IgnoreArrayOrderPaths, paths...)
		c.applied = append(c.applied, optionMeta{
			name:        "IgnoreArrayOrderAt",
			supportedBy: []assertType{assertJSON, assertYAML},
		})
	})
}

// Update forces updating the expected file with the actual value.
// This is equivalent to running tests with the -update flag or
// setting TESTASTIC_UPDATE=true.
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

// IgnoreChildOrderAt makes child element comparison order-insensitive at the specified HTML paths.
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
// Each entry uses "path@attribute" format, e.g., "html > body > div@class".
func IgnoreAttributeAt(pathAttrs ...string) DocumentOption {
	return documentOptionFunc(func(c *config) {
		c.IgnoredAttributePaths = append(c.IgnoredAttributePaths, pathAttrs...)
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

	if unsupported := cfg.validateOptions(target); len(unsupported) > 0 {
		tb.Fatalf("testastic: unsupported options for %s: %s", assertName, strings.Join(unsupported, ", "))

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

// IsFieldIgnored checks if a field at the given path should be ignored.
// Fields can be matched by exact path (e.g., "$.user.id") or by field name only (e.g., "id").
// When matching by field name, all fields with that name at any depth are ignored.
func (c *config) IsFieldIgnored(path string) bool {
	if len(c.IgnoredFields) == 0 {
		return false
	}

	parts := strings.Split(path, ".")

	lastPart := ""
	if len(parts) > 0 {
		lastPart = parts[len(parts)-1]
	}

	for _, f := range c.IgnoredFields {
		if f == path || f == lastPart {
			return true
		}
	}

	return false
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

	pathAttr := path + "@" + attr

	return slices.Contains(c.IgnoredAttributePaths, pathAttr)
}

func (c *config) isHTMLFieldIgnored(path, tag string) bool {
	for _, field := range c.IgnoredFields {
		if field == path {
			return true
		}

		if tag != "" && strings.EqualFold(field, tag) {
			return true
		}
	}

	return false
}

func (c *config) shouldIgnoreChildOrder(path string) bool {
	return c.ShouldIgnoreArrayOrder(path)
}

// shouldUpdate checks if expected files should be updated.
// Checks for -update flag or TESTASTIC_UPDATE environment variable.
func shouldUpdate() bool {
	if env := os.Getenv("TESTASTIC_UPDATE"); env != "" {
		return strings.ToLower(env) == "true" || env == "1"
	}

	for _, arg := range os.Args[1:] {
		if arg == "-update" || arg == "--update" {
			return true
		}
	}

	if f := flag.Lookup("update"); f != nil {
		return f.Value.String() == "true"
	}

	return false
}

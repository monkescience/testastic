package testastic

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

type definedText struct {
	str     string
	data    []byte
	isBytes bool
}

const nilTypeName = "nil"

// fail reports an assertion failure with expected and actual values.
func fail(tb testing.TB, name, expected, actual string, opts []AssertOption) {
	tb.Helper()
	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n    expected: %s\n    actual:   %s%s",
		name, red(expected), green(actual), formatFailureMessage(opts),
	)
}

// Equal asserts that expected and actual are equal using the == operator.
// Reports a non-fatal error on failure, allowing the test to continue.
func Equal[T comparable](tb testing.TB, expected, actual T, opts ...AssertOption) {
	tb.Helper()

	if expected != actual {
		fail(tb, "Equal", formatVal(expected), formatVal(actual), opts)
	}
}

// NotEqual asserts that expected and actual are not equal using the == operator.
// Reports a non-fatal error on failure, allowing the test to continue.
func NotEqual[T comparable](tb testing.TB, unexpected, actual T, opts ...AssertOption) {
	tb.Helper()

	if unexpected == actual {
		tb.Errorf(
			"testastic: assertion failed\n\n  NotEqual\n    unexpected: %s\n    actual:     %s%s",
			red(formatVal(unexpected)), green(formatVal(actual)), formatFailureMessage(opts),
		)
	}
}

// DeepEqual asserts that expected and actual are deeply equal using reflect.DeepEqual.
func DeepEqual[T any](tb testing.TB, expected, actual T, opts ...AssertOption) {
	tb.Helper()

	if !reflect.DeepEqual(expected, actual) {
		expectedStr, actualStr := formatDeepEqualValues(expected, actual)
		fail(tb, "DeepEqual", expectedStr, actualStr, opts)
	}
}

// Nil asserts that value is nil. Handles interface nil correctly by
// checking the underlying pointer for pointer, map, slice, channel, and func types.
func Nil(tb testing.TB, value any, opts ...AssertOption) {
	tb.Helper()

	if !isNil(value) {
		fail(tb, "Nil", "nil", formatVal(value), opts)
	}
}

// NotNil asserts that value is not nil. Handles interface nil correctly by
// checking the underlying pointer for pointer, map, slice, channel, and func types.
func NotNil(tb testing.TB, value any, opts ...AssertOption) {
	tb.Helper()

	if isNil(value) {
		fail(tb, "NotNil", "not nil", "nil", opts)
	}
}

// True asserts that value is true.
// Reports a non-fatal error on failure, allowing the test to continue.
func True(tb testing.TB, value bool, opts ...AssertOption) {
	tb.Helper()

	if !value {
		fail(tb, "True", "true", "false", opts)
	}
}

// False asserts that value is false.
// Reports a non-fatal error on failure, allowing the test to continue.
func False(tb testing.TB, value bool, opts ...AssertOption) {
	tb.Helper()

	if value {
		fail(tb, "False", "false", "true", opts)
	}
}

// NoError asserts that err is nil.
// Reports a non-fatal error on failure, displaying the error message.
func NoError(tb testing.TB, err error, opts ...AssertOption) {
	tb.Helper()

	if err != nil {
		fail(tb, "NoError", "no error", formatError(err), opts)
	}
}

// Error asserts that err is not nil.
// Reports a non-fatal error on failure, allowing the test to continue.
func Error(tb testing.TB, err error, opts ...AssertOption) {
	tb.Helper()

	if err == nil {
		fail(tb, "Error", "an error", "nil", opts)
	}
}

// ErrorIs asserts that err matches target using errors.Is.
func ErrorIs(tb testing.TB, err, target error, opts ...AssertOption) {
	tb.Helper()

	if errors.Is(err, target) {
		return
	}

	fail(tb, "ErrorIs", formatError(target), formatError(err), opts)
}

// ErrorContains asserts that err is non-nil and its message contains the given substring.
func ErrorContains(tb testing.TB, err error, substring string, opts ...AssertOption) {
	tb.Helper()

	wantMsg := "error containing " + fmt.Sprintf("%q", substring)

	if isNilReceiver(err) {
		fail(tb, "ErrorContains", wantMsg, formatError(err), opts)

		return
	}

	msg := err.Error()
	if !strings.Contains(msg, substring) {
		fail(tb, "ErrorContains", wantMsg, msg, opts)
	}
}

// ErrorAs asserts that err matches the target type using errors.As.
// The target must be a non-nil pointer to either an interface type or a concrete type
// that implements error. Invalid targets fail fatally.
//
//	var pathErr *os.PathError
//	testastic.ErrorAs(t, err, &pathErr)
func ErrorAs(tb testing.TB, err error, target any, opts ...AssertOption) {
	tb.Helper()

	if reason := validateErrorAsTarget(target); reason != "" {
		tb.Fatalf(
			"testastic: assertion failed\n\n  ErrorAs\n    error: %s%s",
			reason, formatFailureMessage(opts),
		)

		return
	}

	if errors.As(err, target) {
		return
	}

	fail(tb, "ErrorAs", fmt.Sprintf("error assignable to %T", target), formatError(err), opts)
}

func validateErrorAsTarget(target any) string {
	if target == nil {
		return "target must not be nil"
	}

	val := reflect.ValueOf(target)
	if val.Kind() != reflect.Pointer {
		return fmt.Sprintf("target must be a non-nil pointer, got %T", target)
	}

	if val.IsNil() {
		return fmt.Sprintf("target must be a non-nil pointer, got nil %T", target)
	}

	elem := val.Type().Elem()
	if elem.Kind() != reflect.Interface && !elem.Implements(reflect.TypeFor[error]()) {
		return fmt.Sprintf("target must point to an interface or a type implementing error, got %T", target)
	}

	return ""
}

// failCmp reports a comparison assertion failure.
func failCmp(tb testing.TB, name, expectOp, actualOp, a, b string, opts []AssertOption) {
	tb.Helper()
	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n    expected: %s %s %s\n    actual:   %s %s %s%s",
		name, red(a), expectOp, red(b), green(a), actualOp, green(b), formatFailureMessage(opts),
	)
}

// hasNaN reports whether any operand is NaN. For non-float ordered types the
// self-comparison is always false, so this is a no-op for them.
func hasNaN[T cmp.Ordered](values ...T) bool {
	for _, v := range values {
		//nolint:gocritic // self-comparison is the canonical NaN test for ordered types.
		if v != v {
			return true
		}
	}

	return false
}

// failNaN reports an ordered-comparison assertion that cannot hold because an
// operand is NaN, which satisfies no ordering relation.
func failNaN[T cmp.Ordered](tb testing.TB, name string, values []T, opts []AssertOption) {
	tb.Helper()

	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = formatVal(v)
	}

	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n    error: NaN operand has no ordering (%s)%s",
		name, strings.Join(parts, ", "), formatFailureMessage(opts),
	)
}

// Greater asserts that a > b using [cmp.Ordered] comparison.
func Greater[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()

	if hasNaN(a, b) {
		failNaN(tb, "Greater", []T{a, b}, opts)

		return
	}

	if a <= b {
		failCmp(tb, "Greater", ">", "<=", formatVal(a), formatVal(b), opts)
	}
}

// GreaterOrEqual asserts that a >= b using [cmp.Ordered] comparison.
func GreaterOrEqual[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()

	if hasNaN(a, b) {
		failNaN(tb, "GreaterOrEqual", []T{a, b}, opts)

		return
	}

	if a < b {
		failCmp(tb, "GreaterOrEqual", ">=", "<", formatVal(a), formatVal(b), opts)
	}
}

// Less asserts that a < b using [cmp.Ordered] comparison.
func Less[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()

	if hasNaN(a, b) {
		failNaN(tb, "Less", []T{a, b}, opts)

		return
	}

	if a >= b {
		failCmp(tb, "Less", "<", ">=", formatVal(a), formatVal(b), opts)
	}
}

// LessOrEqual asserts that a <= b using [cmp.Ordered] comparison.
func LessOrEqual[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()

	if hasNaN(a, b) {
		failNaN(tb, "LessOrEqual", []T{a, b}, opts)

		return
	}

	if a > b {
		failCmp(tb, "LessOrEqual", "<=", ">", formatVal(a), formatVal(b), opts)
	}
}

// Between asserts that minVal <= value <= maxVal.
func Between[T cmp.Ordered](tb testing.TB, value, minVal, maxVal T, opts ...AssertOption) {
	tb.Helper()

	if hasNaN(value, minVal, maxVal) {
		failNaN(tb, "Between", []T{value, minVal, maxVal}, opts)

		return
	}

	if value < minVal || value > maxVal {
		expected := formatVal(minVal) + " <= value <= " + formatVal(maxVal)
		fail(tb, "Between", expected, formatVal(value), opts)
	}
}

func (d definedText) string() string {
	if d.isBytes {
		return string(d.data)
	}

	return d.str
}

func (d definedText) bytes() []byte {
	if d.isBytes {
		return d.data
	}

	return []byte(d.str)
}

// definedTextInput extracts the underlying value of a defined string or []byte type.
func definedTextInput(value any) (definedText, bool) {
	if value == nil {
		return definedText{}, false
	}

	rv := reflect.ValueOf(value)

	//nolint:exhaustive // Only defined string and []byte types are supported.
	switch rv.Kind() {
	case reflect.String:
		return definedText{str: rv.String()}, true
	case reflect.Slice:
		if rv.Type().Elem() == reflect.TypeFor[byte]() {
			return definedText{data: rv.Bytes(), isBytes: true}, true
		}
	}

	return definedText{}, false
}

// stringInputValue converts supported string assertion inputs to a string.
func stringInputValue(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case []byte:
		return string(v), true
	case fmt.Stringer:
		// A typed-nil pointer Stringer is a non-nil interface whose String() would
		// dereference a nil receiver, so treat it as an unsupported input
		// rather than calling String() and panicking.
		if isNilReceiver(v) {
			return "", false
		}

		return v.String(), true
	default:
		text, ok := definedTextInput(value)
		if !ok {
			return "", false
		}

		return text.string(), true
	}
}

// failStrType reports an unsupported input type for string assertions. This is
// caller misuse (wrong argument type), so it is fatal like other setup errors.
func failStrType(tb testing.TB, name string, value any, opts []AssertOption) {
	tb.Helper()
	tb.Fatalf(
		"testastic: assertion failed\n\n  %s\n"+
			"    error: unsupported type %T (want string, []byte, defined string/[]byte, or fmt.Stringer)%s",
		name, value, formatFailureMessage(opts),
	)
}

// failStr reports a string assertion failure.
func failStr(tb testing.TB, name, label, s, search, status string, opts []AssertOption) {
	tb.Helper()
	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n    string: %s\n    %s: %s (%s)%s",
		name, green(formatVal(s)), label, red(formatVal(search)), status, formatFailureMessage(opts),
	)
}

// Contains asserts that a string, byte slice, defined string or []byte type,
// or Stringer contains the given substring.
// Reports a non-fatal error on failure, displaying the string and missing substring.
func Contains(tb testing.TB, value any, substring string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "Contains", value, opts)

		return
	}

	if !strings.Contains(s, substring) {
		failStr(tb, "Contains", "substring", s, substring, "not found", opts)
	}
}

// NotContains asserts that a string, byte slice, defined string or []byte type,
// or Stringer does not contain the given substring.
func NotContains(tb testing.TB, value any, substring string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "NotContains", value, opts)

		return
	}

	if strings.Contains(s, substring) {
		failStr(tb, "NotContains", "substring", s, substring, "found", opts)
	}
}

// HasPrefix asserts that a string, byte slice, defined string or []byte type,
// or Stringer starts with the given prefix.
func HasPrefix(tb testing.TB, value any, prefix string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "HasPrefix", value, opts)

		return
	}

	if !strings.HasPrefix(s, prefix) {
		failStr(tb, "HasPrefix", "prefix", s, prefix, "not found", opts)
	}
}

// NotHasPrefix asserts that a string, byte slice, defined string or []byte type,
// or Stringer does not start with the given prefix.
func NotHasPrefix(tb testing.TB, value any, prefix string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "NotHasPrefix", value, opts)

		return
	}

	if strings.HasPrefix(s, prefix) {
		failStr(tb, "NotHasPrefix", "prefix", s, prefix, "found", opts)
	}
}

// HasSuffix asserts that a string, byte slice, defined string or []byte type,
// or Stringer ends with the given suffix.
func HasSuffix(tb testing.TB, value any, suffix string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "HasSuffix", value, opts)

		return
	}

	if !strings.HasSuffix(s, suffix) {
		failStr(tb, "HasSuffix", "suffix", s, suffix, "not found", opts)
	}
}

// NotHasSuffix asserts that a string, byte slice, defined string or []byte type,
// or Stringer does not end with the given suffix.
func NotHasSuffix(tb testing.TB, value any, suffix string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "NotHasSuffix", value, opts)

		return
	}

	if strings.HasSuffix(s, suffix) {
		failStr(tb, "NotHasSuffix", "suffix", s, suffix, "found", opts)
	}
}

// Matches asserts that a string, byte slice, defined string or []byte type,
// or Stringer matches the given regular expression pattern.
func Matches(tb testing.TB, value any, pattern string, opts ...AssertOption) {
	tb.Helper()

	s, ok := stringInputValue(value)
	if !ok {
		failStrType(tb, "Matches", value, opts)

		return
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		tb.Fatalf(
			"testastic: assertion failed\n\n  Matches\n    error: invalid pattern %q: %v%s",
			pattern, err, formatFailureMessage(opts),
		)

		return
	}

	if !re.MatchString(s) {
		failStr(tb, "Matches", "pattern", s, pattern, "no match", opts)
	}
}

// Panics asserts that the function panics when called.
//
//	testastic.Panics(t, func() {
//	    panic("something went wrong")
//	})
func Panics(tb testing.TB, fn func(), opts ...AssertOption) {
	tb.Helper()

	if fn == nil {
		tb.Fatalf(
			"testastic: assertion failed\n\n  Panics\n    error: fn must not be nil%s",
			formatFailureMessage(opts),
		)

		return
	}

	if panicked, _ := didPanic(fn); !panicked {
		fail(tb, "Panics", "function to panic", "no panic", opts)
	}
}

// NotPanics asserts that the function does not panic when called.
//
//	testastic.NotPanics(t, func() {
//	    doSomethingSafe()
//	})
func NotPanics(tb testing.TB, fn func(), opts ...AssertOption) {
	tb.Helper()

	if fn == nil {
		tb.Fatalf(
			"testastic: assertion failed\n\n  NotPanics\n    error: fn must not be nil%s",
			formatFailureMessage(opts),
		)

		return
	}

	if panicked, recovered := didPanic(fn); panicked {
		fail(tb, "NotPanics", "no panic", fmt.Sprintf("panicked with: %v", recovered), opts)
	}
}

// didPanic reports whether fn panicked and returns the recovered value.
func didPanic(fn func()) (bool, any) {
	panicked := true

	var recovered any

	func() {
		defer func() {
			recovered = recover()
		}()

		fn()

		panicked = false
	}()

	return panicked, recovered
}

// isNil checks if a value is nil, handling interface nil correctly.
func isNil(value any) bool {
	if value == nil {
		return true
	}

	v := reflect.ValueOf(value)
	//nolint:exhaustive // Only nil-able types need checking.
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return v.IsNil()
	default:
		return false
	}
}

// isNilReceiver reports whether value is an untyped nil or a nil pointer, func,
// interface, or unsafe pointer. Nil slices, maps, and channels are excluded so
// zero-value slice or map types implementing io.Reader, fmt.Stringer, or Matcher
// remain usable.
func isNilReceiver(value any) bool {
	if value == nil {
		return true
	}

	v := reflect.ValueOf(value)
	//nolint:exhaustive // Only nil-receiver kinds need checking.
	switch v.Kind() {
	case reflect.Func, reflect.Interface, reflect.Pointer, reflect.UnsafePointer:
		return v.IsNil()
	default:
		return false
	}
}

func formatError(err error) string {
	if err == nil {
		return nilTypeName
	}

	if isNilReceiver(err) {
		return fmt.Sprintf("(%T)(nil)", err)
	}

	return err.Error()
}

// formatVal formats a value for display in error messages.
func formatVal(v any) string {
	if v == nil {
		return "nil"
	}

	switch val := v.(type) {
	case string:
		return fmt.Sprintf("%q", val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// formatDeepEqualValues formats expected and actual for DeepEqual failure output,
// falling back to Go syntax and concrete type names when both sides render identically.
func formatDeepEqualValues(expected, actual any) (string, string) {
	exp := formatVal(expected)
	act := formatVal(actual)

	if exp != act {
		return exp, act
	}

	exp = fmt.Sprintf("%#v", expected)
	act = fmt.Sprintf("%#v", actual)

	if exp != act {
		return exp, act
	}

	return fmt.Sprintf("%T(%s)", expected, exp), fmt.Sprintf("%T(%s)", actual, act)
}

func formatFailureMessage(opts []AssertOption) string {
	if len(opts) == 0 {
		return ""
	}

	cfg := newAssertConfig(opts)
	if cfg.message == "" {
		return ""
	}

	return "\n    message:  " + cfg.message
}

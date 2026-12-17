package testastic

import (
	"cmp"
	"testing"
	"time"
)

type fatalTB struct {
	testing.TB
}

func (f fatalTB) Errorf(format string, args ...any) {
	f.Helper()
	f.Fatalf(format, args...)
}

// RequireJSON is the fatal counterpart to [AssertJSON].
// It stops the test immediately if the JSON comparison fails.
func RequireJSON(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()
	AssertJSON(fatalTB{tb}, expectedFile, actual, opts...)
}

// RequireYAML is the fatal counterpart to [AssertYAML].
// It stops the test immediately if the YAML comparison fails.
func RequireYAML(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()
	AssertYAML(fatalTB{tb}, expectedFile, actual, opts...)
}

// RequireHTML is the fatal counterpart to [AssertHTML].
// It stops the test immediately if the HTML comparison fails.
func RequireHTML(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()
	AssertHTML(fatalTB{tb}, expectedFile, actual, opts...)
}

// RequireFile is the fatal counterpart to [AssertFile].
// It stops the test immediately if the file comparison fails.
func RequireFile(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()
	AssertFile(fatalTB{tb}, expectedFile, actual, opts...)
}

// RequireEqual is the fatal counterpart to [Equal].
// It stops the test immediately if expected != actual.
func RequireEqual[T comparable](tb testing.TB, expected, actual T, opts ...AssertOption) {
	tb.Helper()
	Equal(fatalTB{tb}, expected, actual, opts...)
}

// RequireNotEqual is the fatal counterpart to [NotEqual].
// It stops the test immediately if unexpected == actual.
func RequireNotEqual[T comparable](tb testing.TB, unexpected, actual T, opts ...AssertOption) {
	tb.Helper()
	NotEqual(fatalTB{tb}, unexpected, actual, opts...)
}

// RequireDeepEqual is the fatal counterpart to [DeepEqual].
// It stops the test immediately if expected and actual are not deeply equal.
func RequireDeepEqual[T any](tb testing.TB, expected, actual T, opts ...AssertOption) {
	tb.Helper()
	DeepEqual(fatalTB{tb}, expected, actual, opts...)
}

// RequireNil is the fatal counterpart to [Nil].
// It stops the test immediately if value is not nil.
func RequireNil(tb testing.TB, value any, opts ...AssertOption) {
	tb.Helper()
	Nil(fatalTB{tb}, value, opts...)
}

// RequireNotNil is the fatal counterpart to [NotNil].
// It stops the test immediately if value is nil.
func RequireNotNil(tb testing.TB, value any, opts ...AssertOption) {
	tb.Helper()
	NotNil(fatalTB{tb}, value, opts...)
}

// RequireTrue is the fatal counterpart to [True].
// It stops the test immediately if value is false.
func RequireTrue(tb testing.TB, value bool, opts ...AssertOption) {
	tb.Helper()
	True(fatalTB{tb}, value, opts...)
}

// RequireFalse is the fatal counterpart to [False].
// It stops the test immediately if value is true.
func RequireFalse(tb testing.TB, value bool, opts ...AssertOption) {
	tb.Helper()
	False(fatalTB{tb}, value, opts...)
}

// RequireNoError is the fatal counterpart to [NoError].
// It stops the test immediately if err is non-nil.
func RequireNoError(tb testing.TB, err error, opts ...AssertOption) {
	tb.Helper()
	NoError(fatalTB{tb}, err, opts...)
}

// RequireError is the fatal counterpart to [Error].
// It stops the test immediately if err is nil.
func RequireError(tb testing.TB, err error, opts ...AssertOption) {
	tb.Helper()
	Error(fatalTB{tb}, err, opts...)
}

// RequireErrorIs is the fatal counterpart to [ErrorIs].
// It stops the test immediately if err does not match target.
func RequireErrorIs(tb testing.TB, err, target error, opts ...AssertOption) {
	tb.Helper()
	ErrorIs(fatalTB{tb}, err, target, opts...)
}

// RequireErrorContains is the fatal counterpart to [ErrorContains].
// It stops the test immediately if err is nil or does not contain substring.
func RequireErrorContains(tb testing.TB, err error, substring string, opts ...AssertOption) {
	tb.Helper()
	ErrorContains(fatalTB{tb}, err, substring, opts...)
}

// RequireErrorAs is the fatal counterpart to [ErrorAs].
// It stops the test immediately if err is not assignable to target.
func RequireErrorAs(tb testing.TB, err error, target any, opts ...AssertOption) {
	tb.Helper()
	ErrorAs(fatalTB{tb}, err, target, opts...)
}

// RequireGreater is the fatal counterpart to [Greater].
// It stops the test immediately if a is not greater than b.
func RequireGreater[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()
	Greater(fatalTB{tb}, a, b, opts...)
}

// RequireGreaterOrEqual is the fatal counterpart to [GreaterOrEqual].
// It stops the test immediately if a is less than b.
func RequireGreaterOrEqual[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()
	GreaterOrEqual(fatalTB{tb}, a, b, opts...)
}

// RequireLess is the fatal counterpart to [Less].
// It stops the test immediately if a is not less than b.
func RequireLess[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()
	Less(fatalTB{tb}, a, b, opts...)
}

// RequireLessOrEqual is the fatal counterpart to [LessOrEqual].
// It stops the test immediately if a is greater than b.
func RequireLessOrEqual[T cmp.Ordered](tb testing.TB, a, b T, opts ...AssertOption) {
	tb.Helper()
	LessOrEqual(fatalTB{tb}, a, b, opts...)
}

// RequireBetween is the fatal counterpart to [Between].
// It stops the test immediately if value is outside [minVal, maxVal].
func RequireBetween[T cmp.Ordered](tb testing.TB, value, minVal, maxVal T, opts ...AssertOption) {
	tb.Helper()
	Between(fatalTB{tb}, value, minVal, maxVal, opts...)
}

// RequireContains is the fatal counterpart to [Contains].
// It stops the test immediately if value does not contain substring.
func RequireContains(tb testing.TB, value any, substring string, opts ...AssertOption) {
	tb.Helper()
	Contains(fatalTB{tb}, value, substring, opts...)
}

// RequireNotContains is the fatal counterpart to [NotContains].
// It stops the test immediately if value contains substring.
func RequireNotContains(tb testing.TB, value any, substring string, opts ...AssertOption) {
	tb.Helper()
	NotContains(fatalTB{tb}, value, substring, opts...)
}

// RequireHasPrefix is the fatal counterpart to [HasPrefix].
// It stops the test immediately if value does not start with prefix.
func RequireHasPrefix(tb testing.TB, value any, prefix string, opts ...AssertOption) {
	tb.Helper()
	HasPrefix(fatalTB{tb}, value, prefix, opts...)
}

// RequireNotHasPrefix is the fatal counterpart to [NotHasPrefix].
// It stops the test immediately if value starts with prefix.
func RequireNotHasPrefix(tb testing.TB, value any, prefix string, opts ...AssertOption) {
	tb.Helper()
	NotHasPrefix(fatalTB{tb}, value, prefix, opts...)
}

// RequireHasSuffix is the fatal counterpart to [HasSuffix].
// It stops the test immediately if value does not end with suffix.
func RequireHasSuffix(tb testing.TB, value any, suffix string, opts ...AssertOption) {
	tb.Helper()
	HasSuffix(fatalTB{tb}, value, suffix, opts...)
}

// RequireNotHasSuffix is the fatal counterpart to [NotHasSuffix].
// It stops the test immediately if value ends with suffix.
func RequireNotHasSuffix(tb testing.TB, value any, suffix string, opts ...AssertOption) {
	tb.Helper()
	NotHasSuffix(fatalTB{tb}, value, suffix, opts...)
}

// RequireMatches is the fatal counterpart to [Matches].
// It stops the test immediately if value does not match pattern.
func RequireMatches(tb testing.TB, value any, pattern string, opts ...AssertOption) {
	tb.Helper()
	Matches(fatalTB{tb}, value, pattern, opts...)
}

// RequirePanics is the fatal counterpart to [Panics].
// It stops the test immediately if fn does not panic.
func RequirePanics(tb testing.TB, fn func(), opts ...AssertOption) {
	tb.Helper()
	Panics(fatalTB{tb}, fn, opts...)
}

// RequireNotPanics is the fatal counterpart to [NotPanics].
// It stops the test immediately if fn panics.
func RequireNotPanics(tb testing.TB, fn func(), opts ...AssertOption) {
	tb.Helper()
	NotPanics(fatalTB{tb}, fn, opts...)
}

// RequireLen is the fatal counterpart to [Len].
// It stops the test immediately if collection does not have length expected.
func RequireLen(tb testing.TB, collection any, expected int, opts ...AssertOption) {
	tb.Helper()
	Len(fatalTB{tb}, collection, expected, opts...)
}

// RequireEmpty is the fatal counterpart to [Empty].
// It stops the test immediately if collection is not empty.
func RequireEmpty(tb testing.TB, collection any, opts ...AssertOption) {
	tb.Helper()
	Empty(fatalTB{tb}, collection, opts...)
}

// RequireNotEmpty is the fatal counterpart to [NotEmpty].
// It stops the test immediately if collection is empty.
func RequireNotEmpty(tb testing.TB, collection any, opts ...AssertOption) {
	tb.Helper()
	NotEmpty(fatalTB{tb}, collection, opts...)
}

// RequireSliceContains is the fatal counterpart to [SliceContains].
// It stops the test immediately if slice does not contain element.
func RequireSliceContains[T comparable](tb testing.TB, slice []T, element T, opts ...AssertOption) {
	tb.Helper()
	SliceContains(fatalTB{tb}, slice, element, opts...)
}

// RequireSliceNotContains is the fatal counterpart to [SliceNotContains].
// It stops the test immediately if slice contains element.
func RequireSliceNotContains[T comparable](tb testing.TB, slice []T, element T, opts ...AssertOption) {
	tb.Helper()
	SliceNotContains(fatalTB{tb}, slice, element, opts...)
}

// RequireSliceEqual is the fatal counterpart to [SliceEqual].
// It stops the test immediately if expected and actual differ.
func RequireSliceEqual[T comparable](tb testing.TB, expected, actual []T, opts ...AssertOption) {
	tb.Helper()
	SliceEqual(fatalTB{tb}, expected, actual, opts...)
}

// RequireMapHasKey is the fatal counterpart to [MapHasKey].
// It stops the test immediately if m does not contain key.
func RequireMapHasKey[K comparable, V any](tb testing.TB, m map[K]V, key K, opts ...AssertOption) {
	tb.Helper()
	MapHasKey(fatalTB{tb}, m, key, opts...)
}

// RequireMapNotHasKey is the fatal counterpart to [MapNotHasKey].
// It stops the test immediately if m contains key.
func RequireMapNotHasKey[K comparable, V any](tb testing.TB, m map[K]V, key K, opts ...AssertOption) {
	tb.Helper()
	MapNotHasKey(fatalTB{tb}, m, key, opts...)
}

// RequireMapHasValue is the fatal counterpart to [MapHasValue].
// It stops the test immediately if m does not contain value.
func RequireMapHasValue[K comparable, V comparable](tb testing.TB, m map[K]V, value V, opts ...AssertOption) {
	tb.Helper()
	MapHasValue(fatalTB{tb}, m, value, opts...)
}

// RequireMapNotHasValue is the fatal counterpart to [MapNotHasValue].
// It stops the test immediately if m contains value.
func RequireMapNotHasValue[K comparable, V comparable](tb testing.TB, m map[K]V, value V, opts ...AssertOption) {
	tb.Helper()
	MapNotHasValue(fatalTB{tb}, m, value, opts...)
}

// RequireMapEqual is the fatal counterpart to [MapEqual].
// It stops the test immediately if expected and actual differ.
func RequireMapEqual[K comparable, V comparable](tb testing.TB, expected, actual map[K]V, opts ...AssertOption) {
	tb.Helper()
	MapEqual(fatalTB{tb}, expected, actual, opts...)
}

// RequireEventually is the fatal counterpart to [Eventually].
// It stops the test immediately if condition is not satisfied before timeout.
func RequireEventually(tb testing.TB, condition func() bool, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	Eventually(fatalTB{tb}, condition, timeout, opts...)
}

// RequireEventuallyFalse is the fatal counterpart to [EventuallyFalse].
// It stops the test immediately if condition does not become false before timeout.
func RequireEventuallyFalse(tb testing.TB, condition func() bool, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	EventuallyFalse(fatalTB{tb}, condition, timeout, opts...)
}

// RequireEventuallyEqual is the fatal counterpart to [EventuallyEqual].
// It stops the test immediately if getValue does not return expected before timeout.
func RequireEventuallyEqual[T comparable](
	tb testing.TB, expected T, getValue func() T, timeout time.Duration, opts ...EventuallyOption,
) {
	tb.Helper()
	EventuallyEqual(fatalTB{tb}, expected, getValue, timeout, opts...)
}

// RequireEventuallyNil is the fatal counterpart to [EventuallyNil].
// It stops the test immediately if getValue does not return nil before timeout.
func RequireEventuallyNil[T any](tb testing.TB, getValue func() T, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	EventuallyNil(fatalTB{tb}, getValue, timeout, opts...)
}

// RequireEventuallyNotNil is the fatal counterpart to [EventuallyNotNil].
// It stops the test immediately if getValue does not return a non-nil value before timeout.
func RequireEventuallyNotNil[T any](tb testing.TB, getValue func() T, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	EventuallyNotNil(fatalTB{tb}, getValue, timeout, opts...)
}

// RequireEventuallyNoError is the fatal counterpart to [EventuallyNoError].
// It stops the test immediately if getErr does not return nil before timeout.
func RequireEventuallyNoError(tb testing.TB, getErr func() error, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	EventuallyNoError(fatalTB{tb}, getErr, timeout, opts...)
}

// RequireEventuallyError is the fatal counterpart to [EventuallyError].
// It stops the test immediately if getErr does not return a non-nil error before timeout.
func RequireEventuallyError(tb testing.TB, getErr func() error, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()
	EventuallyError(fatalTB{tb}, getErr, timeout, opts...)
}

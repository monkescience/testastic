package testastic

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Display truncation thresholds.
const (
	maxSliceDisplayLen = 10
	maxMapDisplayLen   = 10
)

// Len asserts that the collection has the expected length.
// Works with slices, maps, strings, arrays, and channels. Untyped nil is
// treated as length 0. Non-collection types (including nil and non-nil
// pointers) fail the assertion fatally.
func Len(tb testing.TB, collection any, expected int, opts ...AssertOption) {
	tb.Helper()

	actual := getLen(collection)
	if actual == -1 {
		tb.Fatalf(
			"testastic: assertion failed\n\n  Len\n    error: cannot get length of %T%s",
			collection, formatFailureMessage(opts),
		)

		return
	}

	if actual != expected {
		tb.Errorf(
			"testastic: assertion failed\n\n  Len\n    expected: %s\n    actual:   %s%s",
			red(strconv.Itoa(expected)), green(strconv.Itoa(actual)), formatFailureMessage(opts),
		)
	}
}

// Empty asserts that the collection is empty.
// Works with slices, maps, strings, arrays, and channels. Untyped nil is
// treated as length 0 (empty). Non-collection types (including nil and non-nil
// pointers) fail the assertion fatally.
func Empty(tb testing.TB, collection any, opts ...AssertOption) {
	tb.Helper()

	length := getLen(collection)
	if length == -1 {
		tb.Fatalf(
			"testastic: assertion failed\n\n  Empty\n    error: cannot get length of %T%s",
			collection, formatFailureMessage(opts),
		)

		return
	}

	if length != 0 {
		tb.Errorf(
			"testastic: assertion failed\n\n  Empty\n    expected: %s\n    actual:   %s%s",
			red("empty (length 0)"), green(fmt.Sprintf("length %d", length)), formatFailureMessage(opts),
		)
	}
}

// NotEmpty asserts that the collection is not empty.
// Works with slices, maps, strings, arrays, and channels. Untyped nil is
// treated as length 0 (empty), causing NotEmpty to fail. Non-collection types
// (including nil and non-nil pointers) fail the assertion fatally.
func NotEmpty(tb testing.TB, collection any, opts ...AssertOption) {
	tb.Helper()

	length := getLen(collection)
	if length == -1 {
		tb.Fatalf(
			"testastic: assertion failed\n\n  NotEmpty\n    error: cannot get length of %T%s",
			collection, formatFailureMessage(opts),
		)

		return
	}

	if length == 0 {
		tb.Errorf(
			"testastic: assertion failed\n\n  NotEmpty\n    expected: %s\n    actual:   %s%s",
			red("non-empty"), green("empty (length 0)"), formatFailureMessage(opts),
		)
	}
}

// SliceContains asserts that a slice contains element using == comparison.
// Reports a non-fatal error on failure, allowing the test to continue.
func SliceContains[T comparable](tb testing.TB, slice []T, element T, opts ...AssertOption) {
	tb.Helper()

	if slices.Contains(slice, element) {
		return
	}

	tb.Errorf(
		"testastic: assertion failed\n\n  SliceContains\n    slice:   %s\n    element: %s (not found)%s",
		green(formatSlice(slice)), red(formatVal(element)), formatFailureMessage(opts),
	)
}

// SliceNotContains asserts that a slice does not contain element using == comparison.
func SliceNotContains[T comparable](tb testing.TB, slice []T, element T, opts ...AssertOption) {
	tb.Helper()

	if slices.Contains(slice, element) {
		tb.Errorf(
			"testastic: assertion failed\n\n  SliceNotContains\n    slice:   %s\n    element: %s (found)%s",
			green(formatSlice(slice)), red(formatVal(element)), formatFailureMessage(opts),
		)
	}
}

// SliceEqual asserts that two slices are equal (same length and elements in same order).
// A nil slice and an empty slice are treated as equal (unlike [DeepEqual]).
func SliceEqual[T comparable](tb testing.TB, expected, actual []T, opts ...AssertOption) {
	tb.Helper()

	if len(expected) != len(actual) {
		tb.Errorf(
			"testastic: assertion failed\n\n  SliceEqual\n    expected: %s (len %d)\n    actual:   %s (len %d)%s",
			red(formatSlice(expected)), len(expected),
			green(formatSlice(actual)), len(actual),
			formatFailureMessage(opts),
		)

		return
	}

	for i := range expected {
		if expected[i] != actual[i] {
			tb.Errorf(
				"testastic: assertion failed\n\n  SliceEqual\n    diff at [%d]: %s != %s%s",
				i, red(formatVal(expected[i])), green(formatVal(actual[i])), formatFailureMessage(opts),
			)

			return
		}
	}
}

// MapHasKey asserts that a map contains the given key using map index lookup.
func MapHasKey[K comparable, V any](tb testing.TB, m map[K]V, key K, opts ...AssertOption) {
	tb.Helper()

	if _, ok := m[key]; !ok {
		tb.Errorf(
			"testastic: assertion failed\n\n  MapHasKey\n    map: %s\n    key: %s (not found)%s",
			green(formatMap(m)), red(formatVal(key)), formatFailureMessage(opts),
		)
	}
}

// MapNotHasKey asserts that a map does not contain the given key using map index lookup.
func MapNotHasKey[K comparable, V any](tb testing.TB, m map[K]V, key K, opts ...AssertOption) {
	tb.Helper()

	if _, ok := m[key]; ok {
		tb.Errorf(
			"testastic: assertion failed\n\n  MapNotHasKey\n    map: %s\n    key: %s (found)%s",
			green(formatMap(m)), red(formatVal(key)), formatFailureMessage(opts),
		)
	}
}

// MapHasValue asserts that a map contains the given value using == comparison.
// Performs a linear scan of all map values.
func MapHasValue[K comparable, V comparable](tb testing.TB, m map[K]V, value V, opts ...AssertOption) {
	tb.Helper()

	for _, v := range m {
		if v == value {
			return
		}
	}

	tb.Errorf(
		"testastic: assertion failed\n\n  MapHasValue\n    map:   %s\n    value: %s (not found)%s",
		green(formatMap(m)), red(formatVal(value)), formatFailureMessage(opts),
	)
}

// MapNotHasValue asserts that a map does not contain the given value using == comparison.
// Performs a linear scan of all map values.
func MapNotHasValue[K comparable, V comparable](tb testing.TB, m map[K]V, value V, opts ...AssertOption) {
	tb.Helper()

	for _, v := range m {
		if v == value {
			tb.Errorf(
				"testastic: assertion failed\n\n  MapNotHasValue\n    map:   %s\n    value: %s (found)%s",
				green(formatMap(m)), red(formatVal(value)), formatFailureMessage(opts),
			)

			return
		}
	}
}

// MapEqual asserts that two maps have the same keys and values using == comparison.
// A nil map and an empty map are treated as equal (unlike [DeepEqual]).
// Reports missing and unexpected keys, or the first differing value, in deterministic sorted order.
func MapEqual[K comparable, V comparable](tb testing.TB, expected, actual map[K]V, opts ...AssertOption) {
	tb.Helper()

	if len(expected) != len(actual) {
		tb.Errorf(
			"testastic: assertion failed\n\n  MapEqual\n    expected: %s (len %d)\n    actual:   %s (len %d)%s",
			red(formatMap(expected)), len(expected),
			green(formatMap(actual)), len(actual),
			formatFailureMessage(opts),
		)

		return
	}

	if maps.Equal(expected, actual) {
		return
	}

	keys := slices.SortedFunc(maps.Keys(expected), compareMapKeys)

	var missing []K

	for _, k := range keys {
		if _, ok := actual[k]; !ok {
			missing = append(missing, k)
		}
	}

	if len(missing) > 0 {
		unexpected := unexpectedMapKeys(expected, actual)
		failMapKeys(tb, missing, unexpected, opts)

		return
	}

	for _, k := range keys {
		ev := expected[k]
		av := actual[k]

		if ev != av {
			tb.Errorf(
				"testastic: assertion failed\n\n  MapEqual\n    diff at key %s: %s != %s%s",
				formatVal(k), red(formatVal(ev)), green(formatVal(av)), formatFailureMessage(opts),
			)

			return
		}
	}
}

func unexpectedMapKeys[K comparable, V any](expected, actual map[K]V) []K {
	var unexpected []K

	for k := range actual {
		if _, ok := expected[k]; !ok {
			unexpected = append(unexpected, k)
		}
	}

	slices.SortFunc(unexpected, compareMapKeys)

	return unexpected
}

func failMapKeys[K comparable](tb testing.TB, missing, unexpected []K, opts []AssertOption) {
	tb.Helper()

	missingLabel := "missing key:   "
	unexpectedLabel := "unexpected key:"

	if len(missing) > 1 || len(unexpected) > 1 {
		missingLabel = "missing keys:   "
		unexpectedLabel = "unexpected keys:"
	}

	tb.Errorf(
		"testastic: assertion failed\n\n  MapEqual\n    %s %s\n    %s %s%s",
		missingLabel, red(formatMapKeyList(missing)),
		unexpectedLabel, green(formatMapKeyList(unexpected)),
		formatFailureMessage(opts),
	)
}

func formatMapKeyList[K comparable](keys []K) string {
	formatted := make([]string, len(keys))
	for i, k := range keys {
		formatted[i] = formatVal(k)
	}

	return strings.Join(formatted, ", ")
}

// compareMapKeys orders map keys deterministically, breaking formatVal ties
// by concrete type and Go-syntax representation.
func compareMapKeys[K comparable](a, b K) int {
	if c := cmp.Compare(formatVal(a), formatVal(b)); c != 0 {
		return c
	}

	if c := cmp.Compare(fmt.Sprintf("%T", a), fmt.Sprintf("%T", b)); c != 0 {
		return c
	}

	return cmp.Compare(fmt.Sprintf("%#v", a), fmt.Sprintf("%#v", b))
}

// getLen returns the length of a collection, or -1 if not a collection type.
func getLen(collection any) int {
	if collection == nil {
		return 0
	}

	v := reflect.ValueOf(collection)
	//nolint:exhaustive // Only collection types have length.
	switch v.Kind() {
	case reflect.Slice, reflect.Map, reflect.String, reflect.Array, reflect.Chan:
		return v.Len()
	default:
		return -1
	}
}

// formatSlice formats a slice for display, truncating if too long.
func formatSlice[T any](s []T) string {
	if len(s) <= maxSliceDisplayLen {
		return fmt.Sprintf("%v", s)
	}

	head := make([]string, maxSliceDisplayLen)
	for i := range head {
		head[i] = fmt.Sprintf("%v", s[i])
	}

	return fmt.Sprintf("[%s ... (%d total)]", strings.Join(head, " "), len(s))
}

// formatMap formats a map for display, truncating if too many entries.
func formatMap[K comparable, V any](m map[K]V) string {
	if len(m) <= maxMapDisplayLen {
		return fmt.Sprintf("%v", m)
	}

	return fmt.Sprintf("map[...] (%d entries)", len(m))
}

package testastic

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strconv"
)

// jsonNumberPattern matches the JSON number grammar (RFC 8259). It is stricter
// than big.Rat.SetString, which also accepts Go-only literals like "0x1p4" or
// "1_000" that no JSON or YAML decoder can produce.
var jsonNumberPattern = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

//nolint:funlen // Complex type dispatch is clearer in one function.
func compareWithTrace(expected, actual any, path string, cfg *config, trace *comparisonTrace) []difference {
	if cfg.isExactPathIgnored(path) {
		return nil
	}

	if m, ok := expected.(Matcher); ok {
		if isIgnore(m) {
			return nil
		}

		matched := m.Match(actual)

		if trace != nil {
			trace.matcherChecked = true
			trace.matched = matched
		}

		if !matched {
			return []difference{{
				Path:     path,
				Expected: m.String(),
				Actual:   actual,
				Type:     diffMatcherFailed,
			}}
		}

		return nil
	}

	if expected == nil && actual == nil {
		return nil
	}

	if expected == nil {
		return []difference{{
			Path:     path,
			Expected: nil,
			Actual:   actual,
			Type:     diffAdded,
		}}
	}

	if actual == nil {
		return []difference{{
			Path:     path,
			Expected: expected,
			Actual:   nil,
			Type:     diffRemoved,
		}}
	}

	switch exp := expected.(type) {
	case map[string]any:
		return compareObjects(exp, actual, path, cfg, trace)

	case []any:
		return compareArrays(exp, actual, path, cfg, trace)

	case string:
		if act, ok := actual.(string); ok {
			if exp != act {
				return []difference{{
					Path:     path,
					Expected: exp,
					Actual:   act,
					Type:     diffChanged,
				}}
			}

			return nil
		}

		return []difference{{
			Path:     path,
			Expected: exp,
			Actual:   actual,
			Type:     diffTypeMismatch,
		}}

	case json.Number, float64, float32,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return compareNumbers(exp, actual, path)

	case bool:
		if act, ok := actual.(bool); ok {
			if exp != act {
				return []difference{{
					Path:     path,
					Expected: exp,
					Actual:   act,
					Type:     diffChanged,
				}}
			}

			return nil
		}

		return []difference{{
			Path:     path,
			Expected: exp,
			Actual:   actual,
			Type:     diffTypeMismatch,
		}}

	default:
		if !reflect.DeepEqual(expected, actual) {
			return []difference{{
				Path:     path,
				Expected: expected,
				Actual:   actual,
				Type:     diffChanged,
			}}
		}

		return nil
	}
}

func compareObjects(
	expected map[string]any, actual any, path string, cfg *config, trace *comparisonTrace,
) []difference {
	actMap, ok := actual.(map[string]any)
	if !ok {
		return []difference{{
			Path:     path,
			Expected: expected,
			Actual:   actual,
			Type:     diffTypeMismatch,
		}}
	}

	var diffs []difference

	for key, expVal := range expected {
		childPath := path + "." + key
		if cfg.isObjectFieldIgnored(childPath, key) {
			continue
		}

		if m, ok := expVal.(Matcher); ok && isIgnore(m) {
			continue
		}

		actVal, exists := actMap[key]
		if !exists {
			diffs = append(diffs, difference{
				Path:     childPath,
				Expected: expVal,
				Actual:   nil,
				Type:     diffRemoved,
			})
		} else {
			diffs = append(diffs, compareChild(expVal, actVal, childPath, cfg, trace, key)...)
		}
	}

	for key, actVal := range actMap {
		childPath := path + "." + key
		if cfg.isObjectFieldIgnored(childPath, key) {
			continue
		}

		if _, exists := expected[key]; !exists {
			diffs = append(diffs, difference{
				Path:     childPath,
				Expected: nil,
				Actual:   actVal,
				Type:     diffAdded,
			})
		}
	}

	return diffs
}

func compareArrays(expected []any, actual any, path string, cfg *config, trace *comparisonTrace) []difference {
	actArr, ok := actual.([]any)
	if !ok {
		return []difference{{
			Path:     path,
			Expected: expected,
			Actual:   actual,
			Type:     diffTypeMismatch,
		}}
	}

	if cfg.ShouldIgnoreArrayOrder(path) {
		return compareArraysUnordered(expected, actArr, path, cfg, trace)
	}

	return compareArraysOrdered(expected, actArr, path, cfg, trace)
}

func compareArraysOrdered(expected, actual []any, path string, cfg *config, trace *comparisonTrace) []difference {
	var diffs []difference

	for i := range max(len(expected), len(actual)) {
		childPath := fmt.Sprintf("%s[%d]", path, i)

		switch {
		case i >= len(expected):
			diffs = append(diffs, difference{
				Path:     childPath,
				Expected: nil,
				Actual:   actual[i],
				Type:     diffAdded,
			})
		case i >= len(actual):
			diffs = append(diffs, difference{
				Path:     childPath,
				Expected: expected[i],
				Actual:   nil,
				Type:     diffRemoved,
			})
		default:
			diffs = append(diffs, compareChild(expected[i], actual[i], childPath, cfg, trace, childPath)...)
		}
	}

	return diffs
}

type unorderedMatchResult struct {
	expectedByActual  []int
	unmatchedExpected []int
	unusedActual      []int
}

// findUnorderedMatches finds a maximum matching between expected and actual slices.
func findUnorderedMatches[T any](expected, actual []T, matches func(expIdx int, act T) bool) unorderedMatchResult {
	result := unorderedMatchResult{
		expectedByActual: newUnmatchedIndices(len(actual)),
	}
	expectedMatch := newUnmatchedIndices(len(expected))
	distance := make([]int, len(expected))
	nextActual := make([]int, len(expected))
	queue := make([]int, 0, len(expected))
	stack := make([]int, 0, len(expected))
	isMatch := func(expIdx, actIdx int) bool {
		return matches(expIdx, actual[actIdx])
	}

	for {
		shortestPath := findUnorderedMatchDistances(
			expectedMatch, result.expectedByActual, distance, &queue, isMatch,
		)
		if shortestPath < 0 {
			break
		}

		clear(nextActual)

		for expIdx, actIdx := range expectedMatch {
			if actIdx < 0 {
				assignUnorderedMatch(
					expIdx,
					shortestPath,
					expectedMatch,
					result.expectedByActual,
					distance,
					nextActual,
					&stack,
					isMatch,
				)
			}
		}
	}

	for i, actIdx := range expectedMatch {
		if actIdx < 0 {
			result.unmatchedExpected = append(result.unmatchedExpected, i)
		}
	}

	for i, expIdx := range result.expectedByActual {
		if expIdx < 0 {
			result.unusedActual = append(result.unusedActual, i)
		}
	}

	return result
}

func newUnmatchedIndices(size int) []int {
	indices := make([]int, size)
	for i := range indices {
		indices[i] = -1
	}

	return indices
}

func findUnorderedMatchDistances(
	expectedMatch, expectedByActual, distance []int,
	queue *[]int,
	matches func(expIdx, actIdx int) bool,
) int {
	*queue = (*queue)[:0]

	for expIdx, actIdx := range expectedMatch {
		distance[expIdx] = -1
		if actIdx < 0 {
			distance[expIdx] = 0
			*queue = append(*queue, expIdx)
		}
	}

	shortestPath := -1

	//nolint:intrange // The queue grows during traversal.
	for head := 0; head < len(*queue); head++ {
		expIdx := (*queue)[head]
		nextDistance := distance[expIdx] + 1

		for actIdx := range expectedByActual {
			if !matches(expIdx, actIdx) {
				continue
			}

			matchedExpIdx := expectedByActual[actIdx]
			if matchedExpIdx < 0 {
				if shortestPath < 0 {
					shortestPath = nextDistance
				}

				continue
			}

			if shortestPath >= 0 && nextDistance >= shortestPath {
				continue
			}

			if distance[matchedExpIdx] < 0 {
				distance[matchedExpIdx] = nextDistance
				*queue = append(*queue, matchedExpIdx)
			}
		}
	}

	return shortestPath
}

func assignUnorderedMatch(
	root, shortestPath int,
	expectedMatch, expectedByActual, distance, nextActual []int,
	stack *[]int,
	matches func(expIdx, actIdx int) bool,
) {
	*stack = append((*stack)[:0], root)

	for len(*stack) > 0 {
		expIdx := (*stack)[len(*stack)-1]
		advanced := false

		for nextActual[expIdx] < len(expectedByActual) {
			actIdx := nextActual[expIdx]
			nextActual[expIdx]++

			if !matches(expIdx, actIdx) {
				continue
			}

			matchedExpIdx := expectedByActual[actIdx]
			if matchedExpIdx < 0 {
				if distance[expIdx]+1 != shortestPath {
					continue
				}

				for _, pathExpIdx := range slices.Backward(*stack) {
					previousActIdx := expectedMatch[pathExpIdx]
					expectedMatch[pathExpIdx] = actIdx
					expectedByActual[actIdx] = pathExpIdx
					actIdx = previousActIdx
				}

				return
			}

			if distance[matchedExpIdx] != distance[expIdx]+1 {
				continue
			}

			*stack = append(*stack, matchedExpIdx)
			advanced = true

			break
		}

		if !advanced {
			distance[expIdx] = -1
			*stack = (*stack)[:len(*stack)-1]
		}
	}
}

func compareArraysUnordered(expected, actual []any, path string, cfg *config, trace *comparisonTrace) []difference {
	if len(expected) != len(actual) {
		return []difference{{
			Path:     path,
			Expected: fmt.Sprintf("array of length %d", len(expected)),
			Actual:   fmt.Sprintf("array of length %d", len(actual)),
			Type:     diffChanged,
		}}
	}

	matches := matchUnorderedValues(expected, actual, path, cfg)

	if trace != nil {
		trace.alignment = &matches
	}

	if len(matches.unmatchedExpected) == 0 {
		return nil
	}

	var diffs []difference

	for i, idx := range matches.unmatchedExpected {
		childPath := fmt.Sprintf("%s[%d]", path, idx)

		var actualVal any
		if i < len(matches.unusedActual) {
			actualVal = actual[matches.unusedActual[i]]
		}

		diffs = append(diffs, difference{
			Path:     childPath,
			Expected: expected[idx],
			Actual:   actualVal,
			Type:     diffChanged,
		})
	}

	return diffs
}

func matchUnorderedValues(expected, actual []any, path string, cfg *config) unorderedMatchResult {
	expectedCandidates := prepareUnorderedCandidates(expected)
	actualCandidates := prepareUnorderedCandidates(actual)
	paths := make([]string, len(expected))

	var simpleObjects []map[string]any

	for index := range paths {
		paths[index] = fmt.Sprintf("%s[%d]", path, index)

		if object, ok := expected[index].(map[string]any); ok && isStringBoolObject(object) {
			if simpleObjects == nil {
				simpleObjects = make([]map[string]any, len(expected))
			}

			simpleObjects[index] = object
		}
	}

	matches := func(expIdx int, act unorderedCandidate) bool {
		return expectedCandidates[expIdx].matches(act, paths[expIdx], cfg)
	}

	if simpleObjects != nil {
		matches = func(expIdx int, act unorderedCandidate) bool {
			if simpleObjects[expIdx] != nil {
				if actualObject, ok := act.value.(map[string]any); ok {
					return matchesStringBoolObject(simpleObjects[expIdx], actualObject, paths[expIdx], cfg)
				}
			}

			return expectedCandidates[expIdx].matches(act, paths[expIdx], cfg)
		}
	}

	return findUnorderedMatches(expectedCandidates, actualCandidates, matches)
}

type unorderedCandidate struct {
	value  any
	number *big.Rat
}

func prepareUnorderedCandidates(values []any) []unorderedCandidate {
	candidates := make([]unorderedCandidate, len(values))

	for index, value := range values {
		number, _ := numberToRat(value)
		candidates[index] = unorderedCandidate{value: value, number: number}
	}

	return candidates
}

func (c unorderedCandidate) matches(actual unorderedCandidate, path string, cfg *config) bool {
	if cfg.isExactPathIgnored(path) {
		return true
	}

	if c.number != nil && actual.number != nil {
		return c.number.Num().Cmp(actual.number.Num()) == 0 && c.number.Denom().Cmp(actual.number.Denom()) == 0
	}

	switch expected := c.value.(type) {
	case string:
		value, ok := actual.value.(string)

		return ok && expected == value
	case bool:
		value, ok := actual.value.(bool)

		return ok && expected == value
	default:
		return len(compare(c.value, actual.value, path, cfg)) == 0
	}
}

func isStringBoolObject(value map[string]any) bool {
	for _, child := range value {
		switch child.(type) {
		case string, bool:
		default:
			return false
		}
	}

	return true
}

func matchesStringBoolObject(expected, actual map[string]any, path string, cfg *config) bool {
	if cfg.isExactPathIgnored(path) {
		return true
	}

	for key, value := range expected {
		childPath := path + "." + key
		if cfg.isObjectFieldIgnored(childPath, key) {
			continue
		}

		actualValue, ok := actual[key]
		if !ok || !(unorderedCandidate{value: value}).matches(unorderedCandidate{value: actualValue}, childPath, cfg) {
			return false
		}
	}

	for key := range actual {
		if _, ok := expected[key]; !ok && !cfg.isObjectFieldIgnored(path+"."+key, key) {
			return false
		}
	}

	return true
}

func compareNumbers(expected, actual any, path string) []difference {
	expNum, expOK := numberToRat(expected)

	actNum, actOK := numberToRat(actual)
	if !expOK || !actOK {
		// big.Rat cannot represent infinities, but identical infinities are
		// still equal. NaN intentionally remains unequal to everything.
		if exp, ok := floatInfSign(expected); ok {
			if act, ok := floatInfSign(actual); ok && exp == act {
				return nil
			}
		}

		return []difference{{
			Path:     path,
			Expected: expected,
			Actual:   actual,
			Type:     diffTypeMismatch,
		}}
	}

	if expNum.Cmp(actNum) != 0 {
		return []difference{{
			Path:     path,
			Expected: expected,
			Actual:   actual,
			Type:     diffChanged,
		}}
	}

	return nil
}

// floatInfSign reports the sign of an infinite float value (+1 or -1) and
// whether v is in fact an infinity.
func floatInfSign(v any) (int, bool) {
	var f float64

	switch n := v.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	default:
		return 0, false
	}

	switch {
	case math.IsInf(f, 1):
		return 1, true
	case math.IsInf(f, -1):
		return -1, true
	default:
		return 0, false
	}
}

func numberToRat(value any) (*big.Rat, bool) {
	switch v := value.(type) {
	case json.Number:
		return parseJSONNumberRat(v.String())
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false
		}

		return parseNumberRat(strconv.FormatFloat(v, 'g', -1, 64))
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}

		return parseNumberRat(strconv.FormatFloat(f, 'g', -1, 32))
	case int:
		return intRat(int64(v)), true
	case int8:
		return intRat(int64(v)), true
	case int16:
		return intRat(int64(v)), true
	case int32:
		return intRat(int64(v)), true
	case int64:
		return intRat(v), true
	case uint:
		return uintRat(uint64(v)), true
	case uint8:
		return uintRat(uint64(v)), true
	case uint16:
		return uintRat(uint64(v)), true
	case uint32:
		return uintRat(uint64(v)), true
	case uint64:
		return uintRat(v), true
	default:
		return nil, false
	}
}

func parseNumberRat(s string) (*big.Rat, bool) {
	rat := new(big.Rat)

	return rat.SetString(s)
}

// parseJSONNumberRat parses s as a JSON number, rejecting Go-only literal forms
// that big.Rat.SetString would otherwise accept.
func parseJSONNumberRat(s string) (*big.Rat, bool) {
	if !jsonNumberPattern.MatchString(s) {
		return nil, false
	}

	return new(big.Rat).SetString(s)
}

func intRat(v int64) *big.Rat {
	return new(big.Rat).SetInt64(v)
}

func uintRat(v uint64) *big.Rat {
	integer := new(big.Int).SetUint64(v)

	return new(big.Rat).SetInt(integer)
}

func parseActualJSON(data []byte) (any, error) {
	var result any

	err := decodeJSON(data, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to parse actual JSON: %w", err)
	}

	return result, nil
}

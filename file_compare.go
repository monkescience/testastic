package testastic

import (
	"fmt"
	"strconv"
)

func compareFileLines(expected, actual []string) []difference {
	var diffs []difference

	maxLines := max(len(expected), len(actual))

	for i := range maxLines {
		var expLine, actLine string

		var hasExp, hasAct bool

		if i < len(expected) {
			expLine = expected[i]
			hasExp = true
		}

		if i < len(actual) {
			actLine = actual[i]
			hasAct = true
		}

		if !hasExp {
			diffs = append(diffs, difference{
				Path:     lineNumberPath(i + 1),
				Expected: nil,
				Actual:   actLine,
				Type:     diffAdded,
			})

			continue
		}

		if !hasAct {
			diffs = append(diffs, difference{
				Path:     lineNumberPath(i + 1),
				Expected: expLine,
				Actual:   nil,
				Type:     diffRemoved,
			})

			continue
		}

		if expLine != actLine {
			diffs = append(diffs, difference{
				Path:     lineNumberPath(i + 1),
				Expected: expLine,
				Actual:   actLine,
				Type:     diffChanged,
			})
		}
	}

	return diffs
}

func lineNumberPath(lineNum int) string {
	return "line " + strconv.Itoa(lineNum)
}

// compareFileLinesWithMatchers compares expected and actual lines, supporting
// matchers. It returns an error if an expected line contains an invalid or
// unknown matcher, which is caller misuse rather than a comparison result.
func compareFileLinesWithMatchers(expected, actual []string) ([]difference, error) {
	comparison, err := compareFileLinesWithMatcherReport(expected, actual, matcherCompileOptions{})
	if err != nil {
		return nil, err
	}

	return comparison.differences, nil
}

type fileComparison struct {
	differences     []difference
	displayExpected []string
	parsedLines     []*lineMatcher
	matchedLines    []bool
}

func parseFileLines(expected []string, opts matcherCompileOptions) ([]*lineMatcher, error) {
	parsedLines := make([]*lineMatcher, len(expected))

	for i, line := range expected {
		parsed, err := parseLine(line, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", lineNumberPath(i+1), err)
		}

		parsedLines[i] = parsed
	}

	return parsedLines, nil
}

func compareFileLinesWithMatcherReport(
	expected, actual []string,
	opts matcherCompileOptions,
) (fileComparison, error) {
	parsedLines, err := parseFileLines(expected, opts)
	if err != nil {
		return fileComparison{}, err
	}

	var diffs []difference

	displayExpected := make([]string, len(expected))
	matchedLines := make([]bool, len(expected))
	copy(displayExpected, expected)

	for i := range max(len(expected), len(actual)) {
		diffs = compareFileLineAt(diffs, parsedLines, actual, displayExpected, matchedLines, i)
	}

	return fileComparison{
		differences:     diffs,
		displayExpected: displayExpected,
		parsedLines:     parsedLines,
		matchedLines:    matchedLines,
	}, nil
}

func compareFileLineAt(
	diffs []difference,
	parsedLines []*lineMatcher,
	actual, displayExpected []string,
	matchedLines []bool,
	index int,
) []difference {
	switch {
	case index >= len(parsedLines):
		return append(diffs, difference{
			Path:     lineNumberPath(index + 1),
			Expected: nil,
			Actual:   actual[index],
			Type:     diffAdded,
		})
	case index >= len(actual):
		return append(diffs, difference{
			Path:     lineNumberPath(index + 1),
			Expected: parsedLines[index].original,
			Actual:   nil,
			Type:     diffRemoved,
		})
	default:
		line := parsedLines[index]
		if line.pattern == nil {
			return appendLineDiff(diffs, line, actual[index], index+1)
		}

		verdict := line.embedded.match(actual[index])
		matchedLines[index] = verdict.matched
		displayExpected[index] = line.embedded.display(actual[index], verdict)

		if !verdict.matched {
			return append(diffs, difference{
				Path:     lineNumberPath(index + 1),
				Expected: line.original,
				Actual:   actual[index],
				Type:     diffMatcherFailed,
			})
		}

		return diffs
	}
}

func appendLineDiff(diffs []difference, expLine *lineMatcher, actLine string, lineNum int) []difference {
	if expLine.original != actLine {
		diffs = append(diffs, difference{
			Path:     lineNumberPath(lineNum),
			Expected: expLine.original,
			Actual:   actLine,
			Type:     diffChanged,
		})
	}

	return diffs
}

// lineMatches reports whether actLine satisfies a matcher line: the line regex
// matches and every captured group is accepted by its corresponding matcher.
// Running Match (not just the approximating regex) is what makes custom and
// strict matchers actually validate the captured value.
func lineMatches(line *lineMatcher, actLine string) bool {
	if line.embedded == nil {
		return false
	}

	return line.embedded.match(actLine).matched
}

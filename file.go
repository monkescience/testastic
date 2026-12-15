package testastic

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// errUnsupportedFileType is returned when an unsupported type is passed to AssertFile.
var errUnsupportedFileType = errors.New("unsupported type, expected string, []byte, io.Reader, or fmt.Stringer")

// AssertFile compares actual content against an expected file with template matcher support.
// Supports {{anyString}}, {{regex `pattern`}}, and other matchers inline within text.
//
// Supported actual types: string, []byte, io.Reader, or fmt.Stringer.
func AssertFile(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()

	actualStr, err := fileToString(actual)
	if err != nil {
		tb.Fatalf("testastic: failed to convert actual to string: %v", err)

		return
	}

	cfg := newConfig(opts)

	if unsupported := cfg.validateOptions(assertFile); len(unsupported) > 0 {
		tb.Fatalf("testastic: unsupported options for AssertFile: %s", strings.Join(unsupported, ", "))

		return
	}

	if handleMissingExpectedFile(tb, expectedFile, []byte(actualStr), cfg.Update, createExpectedTextFile) {
		return
	}

	expectedContent, err := os.ReadFile(expectedFile) //nolint:gosec // Path is controlled by test code.
	if err != nil {
		tb.Fatalf("testastic: failed to read expected file: %v", err)

		return
	}

	expectedLines := splitLines(string(expectedContent))
	actualLines := splitLines(actualStr)

	comparison, err := compareFileLinesWithMatcherReport(expectedLines, actualLines)
	if err != nil {
		tb.Fatalf("testastic: invalid expected file %s: %v", expectedFile, err)

		return
	}

	if len(comparison.differences) == 0 {
		return
	}

	if cfg.Update {
		updated := buildUpdatedFileContent(actualLines, comparison, actualStr)

		updateErr := writeFileAtomic(expectedFile, []byte(updated))
		if updateErr != nil {
			tb.Fatalf("testastic: failed to update expected file: %v", updateErr)

			return
		}

		tb.Logf("testastic: updated expected file %s", expectedFile)

		return
	}

	msg := formatAssertionMessage("AssertFile", expectedFile, cfg.Message)
	tb.Errorf("testastic: assertion failed\n\n  %s\n%s",
		msg, formatFileDiffInline(comparison.displayExpected, actualLines))
}

func fileToString(v any) (string, error) {
	if data, handled, err := bytesFromTextInput(v); handled {
		return string(data), err
	}

	return "", fmt.Errorf("unsupported file value of type %T: %w", v, errUnsupportedFileType)
}

func createExpectedTextFile(path string, actual []byte) error {
	return writeFileAtomic(path, actual)
}

func buildUpdatedFileContent(actualLines []string, comparison fileComparison, actualStr string) string {
	if len(actualLines) == 0 {
		return actualStr
	}

	updated := slices.Clone(actualLines)
	m, n := len(comparison.parsedLines), len(actualLines)
	rows, cols := m+1, n+1

	if m > maxDiffMatrixLines || n > maxDiffMatrixLines || rows > maxDiffMatrixCells/cols {
		applyInPlaceFileMatchers(updated, comparison)
	} else if m > 0 {
		dp := buildFileUpdateDP(comparison.parsedLines, actualLines)
		applyFileUpdateMatches(updated, actualLines, comparison.parsedLines, dp)
	}

	lineSep := "\n"
	if strings.Contains(actualStr, "\r\n") {
		lineSep = "\r\n"
	}

	result := strings.Join(updated, lineSep)
	if strings.HasSuffix(actualStr, "\n") {
		result += lineSep
	}

	return result
}

// buildFileUpdateDP computes suffix weighted-LCS scores over parsedLines and
// actualLines. Exact literal matches carry weight len(parsedLines)+1 so literal
// anchors strictly outrank any combination of matcher matches, while matcher
// matches (weight 1) break ties between duplicate literals and align shifted
// multi-matcher blocks in one pass.
func buildFileUpdateDP(parsedLines []*lineMatcher, actualLines []string) [][]int {
	m, n := len(parsedLines), len(actualLines)
	literalWeight := m + 1

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}

	for i := m - 1; i >= 0; i-- {
		line := parsedLines[i]
		for j := n - 1; j >= 0; j-- {
			best := max(dp[i+1][j], dp[i][j+1])
			if w := fileLineMatchWeight(line, actualLines[j], literalWeight); w > 0 {
				best = max(best, dp[i+1][j+1]+w)
			}

			dp[i][j] = best
		}
	}

	return dp
}

func applyFileUpdateMatches(updated, actualLines []string, parsedLines []*lineMatcher, dp [][]int) {
	m, n := len(parsedLines), len(actualLines)
	literalWeight := m + 1

	i, j := 0, 0
	for i < m && j < n {
		w := fileLineMatchWeight(parsedLines[i], actualLines[j], literalWeight)
		if w > 0 && dp[i][j] == dp[i+1][j+1]+w {
			if parsedLines[i].embedded != nil {
				updated[j] = parsedLines[i].original
			}

			i++
			j++

			continue
		}

		if dp[i+1][j] >= dp[i][j+1] {
			i++
		} else {
			j++
		}
	}
}

func applyInPlaceFileMatchers(updated []string, comparison fileComparison) {
	for i, line := range comparison.parsedLines {
		if i < len(updated) && line.embedded != nil && comparison.matchedLines[i] {
			updated[i] = line.original
		}
	}
}

func fileLineMatchWeight(line *lineMatcher, actual string, literalWeight int) int {
	if line.embedded == nil {
		if line.original == actual {
			return literalWeight
		}

		return 0
	}

	if lineMatches(line, actual) {
		return 1
	}

	return 0
}

// splitLines splits content into lines, handling different line endings.
func splitLines(content string) []string {
	if content == "" {
		return nil
	}

	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")

	// Tolerate a single trailing newline (editors commonly add one) so a golden
	// file and an in-process actual that differ only by it still compare equal.
	content = strings.TrimSuffix(content, "\n")

	return strings.Split(content, "\n")
}

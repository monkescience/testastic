package testastic

import (
	"fmt"
	"slices"
	"strings"
)

type diffType string

const (
	// diffChanged indicates a value was modified.
	diffChanged diffType = "changed"
	// diffAdded indicates a value was added (exists in actual but not expected).
	diffAdded diffType = "added"
	// diffRemoved indicates a value was removed (exists in expected but not actual).
	diffRemoved diffType = "removed"
	// diffTypeMismatch indicates the types don't match.
	diffTypeMismatch diffType = "type mismatch"
	// diffMatcherFailed indicates a matcher didn't match the actual value.
	diffMatcherFailed diffType = "matcher failed"
)

func (d diffType) String() string {
	return string(d)
}

// difference represents a single difference between expected and actual JSON.
type difference struct {
	Path     string // JSON path, e.g., "$.users[0].name"
	Expected any    // Expected value (or matcher description)
	Actual   any
	Type     diffType
}

type diffContextMode int

const (
	diffContextAuto diffContextMode = iota
	diffContextFixed
	diffContextFull
)

const (
	defaultDiffContextLines    = 3
	defaultDiffWindowThreshold = 50
)

type diffFormatOptions struct {
	mode         diffContextMode
	contextLines int
}

type diffOp string

const (
	maxDiffMatrixCells        = 1 << 20
	maxDiffMatrixLines        = 1 << 12
	diffEqual          diffOp = "equal"
	diffDelete         diffOp = "delete"
	diffInsert         diffOp = "insert"
)

type diffLine struct {
	op   diffOp
	text string
}

type diffHunk struct {
	start int
	end   int
}

func formatDiffLines(expected, actual []string, opts diffFormatOptions) string {
	ops := computeDiffOps(expected, actual)
	lines := renderDiffOps(ops, len(expected), len(actual), opts)

	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(line)
		sb.WriteString("\n")
	}

	return sb.String()
}

// computeDiffOps computes line diff operations using a bounded LCS algorithm
// with a linear fallback when the DP matrix would exceed memory limits.
func computeDiffOps(expected, actual []string) []diffLine {
	if len(expected) > maxDiffMatrixLines || len(actual) > maxDiffMatrixLines {
		return computeFallbackDiffOps(expected, actual)
	}

	m, n := len(expected), len(actual)

	rows, columns := m+1, n+1
	if rows > maxDiffMatrixCells/columns {
		return computeFallbackDiffOps(expected, actual)
	}

	dp := make([][]int, rows)
	for i := range dp {
		dp[i] = make([]int, columns)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if expected[i-1] == actual[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				dp[i][j] = max(dp[i-1][j], dp[i][j-1])
			}
		}
	}

	i, j := m, n
	reversed := make([]diffLine, 0, m+n)

	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && expected[i-1] == actual[j-1]:
			reversed = append(reversed, diffLine{op: diffEqual, text: expected[i-1]})
			i--
			j--
		case j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]):
			reversed = append(reversed, diffLine{op: diffInsert, text: actual[j-1]})
			j--
		case i > 0:
			reversed = append(reversed, diffLine{op: diffDelete, text: expected[i-1]})
			i--
		}
	}

	slices.Reverse(reversed)

	return reversed
}

func computeFallbackDiffOps(expected, actual []string) []diffLine {
	commonPrefix := 0
	for commonPrefix < min(len(expected), len(actual)) && expected[commonPrefix] == actual[commonPrefix] {
		commonPrefix++
	}

	commonSuffix := 0
	maxCommonSuffix := min(len(expected), len(actual)) - commonPrefix

	for commonSuffix < maxCommonSuffix &&
		expected[len(expected)-1-commonSuffix] == actual[len(actual)-1-commonSuffix] {
		commonSuffix++
	}

	result := make([]diffLine, 0, len(expected)+len(actual)-commonPrefix-commonSuffix)
	for _, line := range expected[:commonPrefix] {
		result = append(result, diffLine{op: diffEqual, text: line})
	}

	for _, line := range expected[commonPrefix : len(expected)-commonSuffix] {
		result = append(result, diffLine{op: diffDelete, text: line})
	}

	for _, line := range actual[commonPrefix : len(actual)-commonSuffix] {
		result = append(result, diffLine{op: diffInsert, text: line})
	}

	for _, line := range expected[len(expected)-commonSuffix:] {
		result = append(result, diffLine{op: diffEqual, text: line})
	}

	return result
}

func renderDiffOps(ops []diffLine, expectedCount, actualCount int, opts diffFormatOptions) []string {
	contextLines, windowed := shouldWindowDiff(expectedCount, actualCount, opts)
	if !windowed {
		return renderFullDiff(ops)
	}

	return renderWindowedDiff(ops, contextLines)
}

func shouldWindowDiff(expectedCount, actualCount int, opts diffFormatOptions) (int, bool) {
	switch opts.mode {
	case diffContextFull:
		return 0, false
	case diffContextFixed:
		return opts.contextLines, true
	case diffContextAuto:
		if max(expectedCount, actualCount) > defaultDiffWindowThreshold {
			return defaultDiffContextLines, true
		}

		return 0, false
	default:
		return 0, false
	}
}

func renderFullDiff(ops []diffLine) []string {
	result := make([]string, len(ops))
	for i, op := range ops {
		result[i] = renderDiffLine(op)
	}

	return result
}

func renderWindowedDiff(ops []diffLine, contextLines int) []string {
	contextLines = min(contextLines, len(ops))
	hunks := buildDiffHunks(ops, contextLines)

	if len(hunks) == 0 || (len(hunks) == 1 && hunks[0].start == 0 && hunks[0].end == len(ops)) {
		return renderFullDiff(ops)
	}

	totalLines := len(hunks)
	for _, h := range hunks {
		totalLines += h.end - h.start
	}

	result := make([]string, 0, totalLines)
	expBefore, actBefore := 0, 0
	opIdx := 0

	for _, h := range hunks {
		for opIdx < h.start {
			expBefore, actBefore = advanceDiffCounts(ops[opIdx].op, expBefore, actBefore)
			opIdx++
		}

		expCount, actCount := countHunkLines(ops[h.start:h.end])
		result = append(result, formatHunkHeader(expBefore, expCount, actBefore, actCount))

		for opIdx < h.end {
			result = append(result, renderDiffLine(ops[opIdx]))
			expBefore, actBefore = advanceDiffCounts(ops[opIdx].op, expBefore, actBefore)
			opIdx++
		}
	}

	return result
}

func buildDiffHunks(ops []diffLine, contextLines int) []diffHunk {
	var hunks []diffHunk

	for i, line := range ops {
		if line.op == diffEqual {
			continue
		}

		start := max(0, i-contextLines)
		end := min(len(ops), i+1+contextLines)

		if len(hunks) > 0 && start <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = end

			continue
		}

		hunks = append(hunks, diffHunk{start: start, end: end})
	}

	return hunks
}

func advanceDiffCounts(op diffOp, expCount, actCount int) (int, int) {
	switch op {
	case diffEqual:
		return expCount + 1, actCount + 1
	case diffDelete:
		return expCount + 1, actCount
	case diffInsert:
		return expCount, actCount + 1
	default:
		return expCount, actCount
	}
}

func countHunkLines(ops []diffLine) (int, int) {
	expCount, actCount := 0, 0
	for _, op := range ops {
		expCount, actCount = advanceDiffCounts(op.op, expCount, actCount)
	}

	return expCount, actCount
}

func formatHunkHeader(expBefore, expCount, actBefore, actCount int) string {
	expStart := expBefore
	if expCount > 0 {
		expStart++
	}

	actStart := actBefore
	if actCount > 0 {
		actStart++
	}

	return fmt.Sprintf("@@ -%d,%d +%d,%d @@", expStart, expCount, actStart, actCount)
}

func renderDiffLine(line diffLine) string {
	switch line.op {
	case diffEqual:
		return "  " + line.text
	case diffDelete:
		return red("- " + line.text)
	case diffInsert:
		return green("+ " + line.text)
	default:
		return "  " + line.text
	}
}

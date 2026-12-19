//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func numberedLines(count int) []string {
	lines := make([]string, count)
	for i := range count {
		lines[i] = "line-" + strconv.Itoa(i+1)
	}

	return lines
}

func TestComputeDiffFallsBackWhenMatrixExceedsLimit(t *testing.T) {
	t.Parallel()

	// given: line sets whose LCS matrix would exceed the cell limit.
	const lineCount = 1024

	expected := make([]string, lineCount)
	actual := make([]string, lineCount)
	expected[0] = "prefix"
	actual[0] = "prefix"
	expected[lineCount-1] = "suffix"
	actual[lineCount-1] = "suffix"
	actual[1] = "inserted"

	for i := 1; i < lineCount-1; i++ {
		expected[i] = "line-" + strconv.Itoa(i)
	}

	copy(actual[2:lineCount-1], expected[1:lineCount-2])

	want := make([]string, 0, 2*lineCount-2)

	want = append(want, "  prefix")
	for _, line := range expected[1 : lineCount-1] {
		want = append(want, red("- "+line))
	}

	for _, line := range actual[1 : lineCount-1] {
		want = append(want, green("+ "+line))
	}

	want = append(want, "  suffix")

	// when: computing the diff.
	got := renderFullDiff(computeDiffOps(expected, actual))

	// then: the fallback preserves the common ends and replaces the middle.
	if len(got) != len(want) {
		t.Fatalf("unexpected diff length: got %d, want %d", len(got), len(want))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected diff line %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestComputeDiffFallsBackWhenDimensionExceedsLimit(t *testing.T) {
	t.Parallel()

	// given: a skewed line set whose larger dimension exceeds the line limit.
	const lineCount = 4097

	expected := make([]string, lineCount)
	expected[0] = "prefix"
	expected[lineCount-1] = "suffix"

	for i := 1; i < lineCount-1; i++ {
		expected[i] = "line-" + strconv.Itoa(i)
	}

	actual := []string{"prefix", expected[lineCount/2], "suffix"}
	want := make([]string, 0, lineCount+1)

	want = append(want, "  prefix")
	for _, line := range expected[1 : lineCount-1] {
		want = append(want, red("- "+line))
	}

	want = append(want, green("+ "+actual[1]), "  suffix")

	// when: computing the diff.
	got := renderFullDiff(computeDiffOps(expected, actual))

	// then: the fallback avoids the skewed matrix and preserves every changed line.
	if len(got) != len(want) {
		t.Fatalf("unexpected diff length: got %d, want %d", len(got), len(want))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected diff line %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRenderDiffOps(t *testing.T) {
	t.Parallel()

	t.Run("renders full diff at threshold in auto mode", func(t *testing.T) {
		t.Parallel()

		// given: documents with line count equal to the auto-windowing threshold
		expected := numberedLines(defaultDiffWindowThreshold)
		actual := slices.Clone(expected)
		actual[24] = "changed-25"

		// when: formatting in default auto mode
		got := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextAuto})

		// then: every line is rendered with no unified hunk header
		if strings.Contains(got, "@@ ") {
			t.Fatalf("expected full diff without hunk headers at threshold, got:\n%s", got)
		}

		if !strings.Contains(got, "  line-1\n") || !strings.Contains(got, "  line-50\n") {
			t.Fatalf("expected first and last unchanged lines in full diff, got:\n%s", got)
		}
	})

	t.Run("auto windows above threshold with default context lines", func(t *testing.T) {
		t.Parallel()

		// given: documents with one line more than the auto-windowing threshold and one localized change
		expected := numberedLines(defaultDiffWindowThreshold + 1)
		actual := slices.Clone(expected)
		actual[25] = "changed-26"

		// when: formatting in default auto mode
		got := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextAuto})

		// then: output contains a single unified hunk with 3 context lines before and after
		want := strings.Join([]string{
			"@@ -23,7 +23,7 @@",
			"  line-23",
			"  line-24",
			"  line-25",
			red("- line-26"),
			green("+ changed-26"),
			"  line-27",
			"  line-28",
			"  line-29",
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected auto-windowed diff:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("merges overlapping and touching hunks and separates distant hunks", func(t *testing.T) {
		t.Parallel()

		// given: a 30-line document with two changes whose context=2 windows touch and a third distant change
		expected := numberedLines(30)
		actual := slices.Clone(expected)
		actual[4] = "changed-5"   // index 4 -> context [2..7)
		actual[9] = "changed-10"  // index 9 -> context [7..12), touches [2..7) at 7
		actual[24] = "changed-25" // index 24 -> distant hunk

		// when: rendering with fixed context of 2 lines
		got := formatDiffLines(expected, actual, diffFormatOptions{
			mode:         diffContextFixed,
			contextLines: 2,
		})

		// then: the first two changes merge into one hunk and the third forms a second hunk
		want := strings.Join([]string{
			"@@ -3,10 +3,10 @@",
			"  line-3",
			"  line-4",
			red("- line-5"),
			green("+ changed-5"),
			"  line-6",
			"  line-7",
			"  line-8",
			"  line-9",
			red("- line-10"),
			green("+ changed-10"),
			"  line-11",
			"  line-12",
			"@@ -23,5 +23,5 @@",
			"  line-23",
			"  line-24",
			red("- line-25"),
			green("+ changed-25"),
			"  line-26",
			"  line-27",
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected merged/separated hunks:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("tracks shifted line numbers across insertions and deletions", func(t *testing.T) {
		t.Parallel()

		// given: a document with two inserted lines near the top and one deleted line later
		expected := numberedLines(15)
		actual := make([]string, 0, 16)
		actual = append(actual, expected[:4]...)
		actual = append(actual, "extra-a", "extra-b")
		actual = append(actual, expected[4:10]...)
		actual = append(actual, expected[11:]...)

		// when: rendering with fixed context of 1 line
		got := formatDiffLines(expected, actual, diffFormatOptions{
			mode:         diffContextFixed,
			contextLines: 1,
		})

		// then: both hunk headers reflect exact 1-based expected and actual line offsets and counts
		want := strings.Join([]string{
			"@@ -4,2 +4,4 @@",
			"  line-4",
			green("+ extra-a"),
			green("+ extra-b"),
			"  line-5",
			"@@ -10,3 +12,2 @@",
			"  line-10",
			red("- line-11"),
			"  line-12",
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected shifted hunk headers:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("handles zero context pure insertions and deletions", func(t *testing.T) {
		t.Parallel()

		// given: pure insertion at start, pure insertion in middle, and pure deletion
		expected := numberedLines(8)
		actual := []string{
			"inserted-top", "line-1", "line-2", "line-3",
			"inserted-mid", "line-4", "line-5", "line-7", "line-8",
		}

		// when: rendering with zero context lines
		got := formatDiffLines(expected, actual, diffFormatOptions{
			mode:         diffContextFixed,
			contextLines: 0,
		})

		// then: zero-count unified headers use the line before the edit per POSIX/git unified diff rules
		want := strings.Join([]string{
			"@@ -0,0 +1,1 @@",
			green("+ inserted-top"),
			"@@ -3,0 +5,1 @@",
			green("+ inserted-mid"),
			"@@ -6,1 +7,0 @@",
			red("- line-6"),
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected zero-context diff:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("renders full diff without hunk header when no unchanged lines are collapsed", func(t *testing.T) {
		t.Parallel()

		// given: a small document and a large context value including math.MaxInt
		expected := numberedLines(6)
		actual := slices.Clone(expected)
		actual[2] = "changed-3"

		// when: rendering with context larger than the document (including math.MaxInt)
		gotLarge := formatDiffLines(expected, actual, diffFormatOptions{
			mode:         diffContextFixed,
			contextLines: math.MaxInt,
		})
		gotFull := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextFull})

		// then: output matches full diff cleanly without overflow or redundant hunk headers
		if gotLarge != gotFull {
			t.Fatalf("expected full diff when nothing is collapsed:\ngot:\n%s\nwant:\n%s", gotLarge, gotFull)
		}

		if strings.Contains(gotLarge, "@@ ") {
			t.Fatalf("did not expect hunk header when no lines are collapsed, got:\n%s", gotLarge)
		}
	})

	t.Run("renders full diff when ops contain no changes", func(t *testing.T) {
		t.Parallel()

		// given: identical large documents exceeding the threshold
		lines := numberedLines(defaultDiffWindowThreshold + 10)

		// when: rendering diff ops in auto mode
		got := formatDiffLines(lines, lines, diffFormatOptions{mode: diffContextAuto})

		// then: output is non-empty and renders every unchanged line
		if !strings.Contains(got, "  line-1\n") || !strings.Contains(got, "  line-60\n") {
			t.Fatalf("expected full output for all-equal ops, got:\n%s", got)
		}
	})

	t.Run("windows fallback diff exceeding LCS matrix cell limit", func(t *testing.T) {
		t.Parallel()

		// given: 1024-line inputs exceeding the LCS matrix cell limit with one localized middle change
		const lineCount = 1024

		expected := numberedLines(lineCount)
		actual := slices.Clone(expected)
		actual[512] = "changed-513"

		// when: formatting in default auto mode
		got := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextAuto})

		// then: fallback diff is windowed around the changed line with 3 context lines
		want := strings.Join([]string{
			"@@ -510,7 +510,7 @@",
			"  line-510",
			"  line-511",
			"  line-512",
			red("- line-513"),
			green("+ changed-513"),
			"  line-514",
			"  line-515",
			"  line-516",
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected windowed fallback diff:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("windows fallback diff exceeding dimension limit", func(t *testing.T) {
		t.Parallel()

		// given: 4097-line inputs exceeding maxDiffMatrixLines with a localized change near the middle
		const lineCount = 4097

		expected := numberedLines(lineCount)
		actual := slices.Clone(expected)
		actual[2000] = "changed-2001"

		// when: formatting with fixed context of 2 lines
		got := formatDiffLines(expected, actual, diffFormatOptions{
			mode:         diffContextFixed,
			contextLines: 2,
		})

		// then: fallback diff collapses the 1998 leading and 2094 trailing unchanged lines
		want := strings.Join([]string{
			"@@ -1999,5 +1999,5 @@",
			"  line-1999",
			"  line-2000",
			red("- line-2001"),
			green("+ changed-2001"),
			"  line-2002",
			"  line-2003",
		}, "\n") + "\n"

		if got != want {
			t.Fatalf("unexpected windowed dimension-fallback diff:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("full diff mode overrides auto windowing on large documents", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line document with one localized change
		expected := numberedLines(60)
		actual := slices.Clone(expected)
		actual[30] = "changed-31"

		// when: formatting with diffContextFull
		got := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextFull})

		// then: every line is included and no hunk header appears
		if strings.Contains(got, "@@ ") {
			t.Fatalf("did not expect hunk header in full diff mode, got:\n%s", got)
		}

		if !strings.Contains(got, "  line-1\n") || !strings.Contains(got, "  line-60\n") {
			t.Fatalf("expected all lines in full diff mode, got:\n%s", got)
		}
	})
}

func TestRenderDiffOpsPreservesColorsOnChangedLines(t *testing.T) {
	// given: forced ANSI color output and a large document with one localized change
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("CI", "")
	t.Setenv("TERM", "xterm-256color")

	expected := numberedLines(60)
	actual := slices.Clone(expected)
	actual[29] = "changed-30"

	// when: formatting the diff in auto-windowed mode
	got := formatDiffLines(expected, actual, diffFormatOptions{mode: diffContextAuto})

	// then: hunk header and context lines remain uncolored while delete/insert lines preserve red/green ANSI codes
	want := strings.Join([]string{
		"@@ -27,7 +27,7 @@",
		"  line-27",
		"  line-28",
		"  line-29",
		colorRed + "- line-30" + colorReset,
		colorGreen + "+ changed-30" + colorReset,
		"  line-31",
		"  line-32",
		"  line-33",
	}, "\n") + "\n"

	if got != want {
		t.Fatalf("unexpected colored windowed diff:\ngot:\n%q\nwant:\n%q", got, want)
	}
}

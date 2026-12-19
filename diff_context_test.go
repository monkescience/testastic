package testastic_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monkescience/testastic"
)

func makeNumberedText(count int, overrides map[int]string) string {
	lines := make([]string, count)
	for i := range count {
		lineNum := i + 1
		if override, ok := overrides[lineNum]; ok {
			lines[i] = override
		} else {
			lines[i] = fmt.Sprintf("line-%03d", lineNum)
		}
	}

	return strings.Join(lines, "\n") + "\n"
}

func makeNumberedJSON(count int, overrides map[int]string) string {
	var sb strings.Builder

	sb.WriteString("{\n")

	for i := range count {
		idx := i + 1
		val := fmt.Sprintf("value-%03d", idx)

		if override, ok := overrides[idx]; ok {
			val = override
		}

		comma := ","
		if i == count-1 {
			comma = ""
		}

		fmt.Fprintf(&sb, "  \"k%03d\": %q%s\n", idx, val, comma)
	}

	sb.WriteString("}\n")

	return sb.String()
}

func makeNumberedYAML(count int, overrides map[int]string) string {
	var sb strings.Builder

	for i := range count {
		idx := i + 1
		val := fmt.Sprintf("value-%03d", idx)

		if override, ok := overrides[idx]; ok {
			val = override
		}

		fmt.Fprintf(&sb, "k%03d: %s\n", idx, val)
	}

	return sb.String()
}

func makeNumberedHTML(count int, overrides map[int]string) string {
	var sb strings.Builder

	sb.WriteString("<ul>\n")

	for i := range count {
		idx := i + 1
		val := fmt.Sprintf("item-%03d", idx)

		if override, ok := overrides[idx]; ok {
			val = override
		}

		fmt.Fprintf(&sb, "  <li>%s</li>\n", val)
	}

	sb.WriteString("</ul>\n")

	return sb.String()
}

func writeTempGolden(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("failed to write golden file: %v", err)
	}

	return path
}

func TestAssertFileDiffContext(t *testing.T) {
	t.Parallel()

	t.Run("small document renders full diff without hunk headers", func(t *testing.T) {
		t.Parallel()

		// given: a 10-line expected text file and an actual value differing on line 5
		path := writeTempGolden(t, "small.expected.txt", makeNumberedText(10, nil))
		actual := makeNumberedText(10, map[int]string{5: "changed-005"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertFile(mt, path, actual)

		// then: every line is shown in full without unified hunk headers
		if !mt.failed {
			t.Error("expected AssertFile to fail")
		}

		if strings.Contains(mt.message, "@@ ") {
			t.Errorf("did not expect hunk header in full diff:\n%s", mt.message)
		}

		for _, want := range []string{"  line-001\n", "- line-005", "+ changed-005", "  line-010\n"} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected diff to contain %q, got:\n%s", want, mt.message)
			}
		}
	})

	t.Run("large document auto windows localized difference with default context", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line expected text file and an actual value differing on line 30
		path := writeTempGolden(t, "large.expected.txt", makeNumberedText(60, nil))
		actual := makeNumberedText(60, map[int]string{30: "changed-030"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertFile(mt, path, actual)

		// then: output collapses distant unchanged lines into one unified hunk with 3 context lines
		if !mt.failed {
			t.Error("expected AssertFile to fail")
		}

		for _, want := range []string{
			"@@ -27,7 +27,7 @@\n",
			"  line-027\n",
			"  line-029\n",
			"- line-030",
			"+ changed-030",
			"  line-031\n",
			"  line-033\n",
		} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected diff to contain %q, got:\n%s", want, mt.message)
			}
		}

		for _, unwanted := range []string{"  line-001\n", "  line-026\n", "  line-034\n", "  line-060\n"} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect diff to contain %q, got:\n%s", unwanted, mt.message)
			}
		}
	})

	t.Run("large document renders multiple separated hunks", func(t *testing.T) {
		t.Parallel()

		// given: a 70-line file with distant changes at lines 10 and 60
		path := writeTempGolden(t, "multi.expected.txt", makeNumberedText(70, nil))
		actual := makeNumberedText(70, map[int]string{10: "changed-010", 60: "changed-060"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertFile(mt, path, actual)

		// then: two separate unified hunks are shown and the middle region is collapsed
		if !mt.failed {
			t.Error("expected AssertFile to fail")
		}

		if !strings.Contains(mt.message, "@@ -7,7 +7,7 @@\n") {
			t.Errorf("expected first hunk header, got:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, "@@ -57,7 +57,7 @@\n") {
			t.Errorf("expected second hunk header, got:\n%s", mt.message)
		}

		if got := strings.Count(mt.message, "@@ "); got != 2 {
			t.Errorf("got %d hunks, want 2:\n%s", got, mt.message)
		}

		if strings.Contains(mt.message, "  line-035\n") {
			t.Errorf("expected middle line to be omitted, got:\n%s", mt.message)
		}
	})

	t.Run("large document merges overlapping and touching context windows", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line file with changes at lines 20 and 26 whose 3-line context windows touch
		path := writeTempGolden(t, "overlap.expected.txt", makeNumberedText(60, nil))
		actual := makeNumberedText(60, map[int]string{20: "changed-020", 26: "changed-026"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertFile(mt, path, actual)

		// then: both changes appear in a single merged hunk
		if !mt.failed {
			t.Error("expected AssertFile to fail")
		}

		if got := strings.Count(mt.message, "@@ "); got != 1 {
			t.Errorf("got %d hunks, want 1:\n%s", got, mt.message)
		}

		if !strings.Contains(mt.message, "@@ -17,13 +17,13 @@\n") {
			t.Errorf("expected merged hunk header, got:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, "  line-023\n") {
			t.Errorf("expected intermediate line in merged hunk, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, "  line-016\n") || strings.Contains(mt.message, "  line-030\n") {
			t.Errorf("expected lines outside merged window to be omitted, got:\n%s", mt.message)
		}
	})

	t.Run("WithDiffContext overrides context lines on small and large documents", func(t *testing.T) {
		t.Parallel()

		// given: a 12-line small document and a 60-line large document with single-line edits
		smallPath := writeTempGolden(t, "small-ctx.expected.txt", makeNumberedText(12, nil))
		smallActual := makeNumberedText(12, map[int]string{6: "changed-006"})
		largePath := writeTempGolden(t, "large-ctx.expected.txt", makeNumberedText(60, nil))
		largeActual := makeNumberedText(60, map[int]string{30: "changed-030"})

		mtSmall := &mockT{}
		mtLarge := &mockT{}

		// when: passing WithDiffContext(1) on the small file and WithDiffContext(0) on the large file
		testastic.AssertFile(mtSmall, smallPath, smallActual, testastic.WithDiffContext(1))
		testastic.AssertFile(mtLarge, largePath, largeActual, testastic.WithDiffContext(0))

		// then: both diffs honor the explicit context window sizes
		if !mtSmall.failed {
			t.Error("expected small AssertFile to fail")
		}

		for _, want := range []string{"@@ -5,3 +5,3 @@\n", "  line-005\n", "  line-007\n"} {
			if !strings.Contains(mtSmall.message, want) {
				t.Errorf("expected small diff to contain %q, got:\n%s", want, mtSmall.message)
			}
		}

		for _, unwanted := range []string{"  line-001\n", "  line-012\n"} {
			if strings.Contains(mtSmall.message, unwanted) {
				t.Errorf("did not expect small diff to contain %q, got:\n%s", unwanted, mtSmall.message)
			}
		}

		if !mtLarge.failed {
			t.Error("expected large AssertFile to fail")
		}

		if !strings.Contains(mtLarge.message, "@@ -30,1 +30,1 @@\n") {
			t.Errorf("expected zero-context hunk header, got:\n%s", mtLarge.message)
		}

		for _, unwanted := range []string{"  line-029\n", "  line-031\n"} {
			if strings.Contains(mtLarge.message, unwanted) {
				t.Errorf("did not expect zero-context diff to contain %q, got:\n%s", unwanted, mtLarge.message)
			}
		}
	})

	t.Run("FullDiff disables auto windowing on large documents", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line file with a single localized change
		path := writeTempGolden(t, "full.expected.txt", makeNumberedText(60, nil))
		actual := makeNumberedText(60, map[int]string{30: "changed-030"})
		mt := &mockT{}

		// when: asserting with FullDiff()
		testastic.AssertFile(mt, path, actual, testastic.FullDiff())

		// then: every unchanged line is printed with no hunk header
		if !mt.failed {
			t.Error("expected AssertFile to fail")
		}

		if strings.Contains(mt.message, "@@ ") {
			t.Errorf("did not expect hunk header in full diff:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, "  line-001\n") || !strings.Contains(mt.message, "  line-060\n") {
			t.Errorf("expected full diff boundaries, got:\n%s", mt.message)
		}
	})

	t.Run("last diff context option wins between WithDiffContext and FullDiff", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line file with one localized change
		path := writeTempGolden(t, "override.expected.txt", makeNumberedText(60, nil))
		actual := makeNumberedText(60, map[int]string{30: "changed-030"})
		mtWindowed := &mockT{}
		mtFull := &mockT{}

		// when: passing FullDiff followed by WithDiffContext(1), and the reverse order
		testastic.AssertFile(mtWindowed, path, actual, testastic.FullDiff(), testastic.WithDiffContext(1))
		testastic.AssertFile(mtFull, path, actual, testastic.WithDiffContext(1), testastic.FullDiff())

		// then: the final option controls diff rendering
		if !strings.Contains(mtWindowed.message, "@@ -29,3 +29,3 @@\n") {
			t.Errorf("expected windowed hunk header, got:\n%s", mtWindowed.message)
		}

		if strings.Contains(mtWindowed.message, "  line-001\n") {
			t.Errorf("did not expect line-001 in windowed diff:\n%s", mtWindowed.message)
		}

		if strings.Contains(mtFull.message, "@@ ") {
			t.Errorf("did not expect hunk header in full diff:\n%s", mtFull.message)
		}

		if !strings.Contains(mtFull.message, "  line-001\n") {
			t.Errorf("expected line-001 in full diff:\n%s", mtFull.message)
		}
	})

	t.Run("negative WithDiffContext fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: a golden file and a negative diff context value
		path := writeTempGolden(t, "neg.expected.txt", makeNumberedText(5, nil))
		mtSolo := &mockT{}
		mtFollowed := &mockT{}

		// when: asserting with WithDiffContext(-1) alone and followed by FullDiff()
		testastic.AssertFile(mtSolo, path, makeNumberedText(5, nil), testastic.WithDiffContext(-1))
		testastic.AssertFile(mtFollowed, path, makeNumberedText(5, nil),
			testastic.WithDiffContext(-1),
			testastic.FullDiff(),
		)

		// then: validation fails fatally in both cases with a clear error message
		for _, mt := range []*mockT{mtSolo, mtFollowed} {
			if !mt.fatal {
				t.Error("expected negative WithDiffContext to fail fatally")
			}

			if !strings.Contains(mt.message, "invalid diff context option for AssertFile") {
				t.Errorf("expected invalid diff context error, got:\n%s", mt.message)
			}

			if !strings.Contains(mt.message, "must not be negative") {
				t.Errorf("expected negative value diagnostic, got:\n%s", mt.message)
			}
		}
	})

	t.Run("golden file update writes full large file unchanged", func(t *testing.T) {
		t.Parallel()

		// given: a 60-line expected file and an updated actual value
		path := writeTempGolden(t, "update.expected.txt", makeNumberedText(60, nil))
		actual := makeNumberedText(60, map[int]string{30: "changed-030"})

		// when: running AssertFile in update mode
		testastic.AssertFile(t, path, actual, testastic.Update())

		// then: the golden file contains the complete updated document without hunk markers
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read updated golden file: %v", err)
		}

		if string(got) != actual {
			t.Errorf("got content %q, want %q", string(got), actual)
		}
	})
}

func TestAssertJSONDiffContext(t *testing.T) {
	t.Parallel()

	t.Run("small JSON renders full diff without hunk headers", func(t *testing.T) {
		t.Parallel()

		// given: a small 6-field JSON object differing on one field
		path := writeTempGolden(t, "small.expected.json", makeNumberedJSON(6, nil))
		actual := makeNumberedJSON(6, map[int]string{3: "updated-003"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertJSON(mt, path, actual)

		// then: full JSON is rendered without unified hunk headers
		if !mt.failed {
			t.Error("expected AssertJSON to fail")
		}

		if strings.Contains(mt.message, "@@ ") {
			t.Errorf("did not expect hunk header in small JSON diff:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, `"k001": "value-001"`) || !strings.Contains(mt.message, `"k006": "value-006"`) {
			t.Errorf("expected full JSON fields in diff, got:\n%s", mt.message)
		}
	})

	t.Run("large JSON auto windows localized difference", func(t *testing.T) {
		t.Parallel()

		// given: a 60-field JSON object (62 pretty-printed lines) differing on field k030
		path := writeTempGolden(t, "large.expected.json", makeNumberedJSON(60, nil))
		actual := makeNumberedJSON(60, map[int]string{30: "updated-030"})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertJSON(mt, path, actual)

		// then: output shows a single unified hunk around k030 and collapses distant fields
		if !mt.failed {
			t.Error("expected AssertJSON to fail")
		}

		if got := strings.Count(mt.message, "@@ "); got != 1 {
			t.Errorf("got %d hunks, want 1:\n%s", got, mt.message)
		}

		for _, want := range []string{
			"@@ -28,7 +28,7 @@\n",
			`"k027": "value-027"`,
			`"k030": "updated-030"`,
			`"k033": "value-033"`,
		} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected JSON diff to contain %q, got:\n%s", want, mt.message)
			}
		}

		for _, unwanted := range []string{`"k001": "value-001"`, `"k060": "value-060"`} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect JSON diff to contain %q, got:\n%s", unwanted, mt.message)
			}
		}
	})

	t.Run("large JSON renders separated hunks and merges overlapping windows", func(t *testing.T) {
		t.Parallel()

		// given: a 60-field JSON object with two nearby changes (k015, k020) and one distant change (k050)
		path := writeTempGolden(t, "multi.expected.json", makeNumberedJSON(60, nil))
		actual := makeNumberedJSON(60, map[int]string{
			15: "updated-015",
			20: "updated-020",
			50: "updated-050",
		})
		mt := &mockT{}

		// when: asserting with default options
		testastic.AssertJSON(mt, path, actual)

		// then: nearby changes merge into one hunk while the distant change forms a second hunk
		if !mt.failed {
			t.Error("expected AssertJSON to fail")
		}

		if got := strings.Count(mt.message, "@@ "); got != 2 {
			t.Errorf("got %d hunks, want 2:\n%s", got, mt.message)
		}

		if !strings.Contains(mt.message, `"k017": "value-017"`) ||
			!strings.Contains(mt.message, `"k050": "updated-050"`) {
			t.Errorf("expected merged and distant hunks, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, `"k035": "value-035"`) {
			t.Errorf("did not expect collapsed middle field, got:\n%s", mt.message)
		}
	})

	t.Run("WithDiffContext and FullDiff override JSON diff output", func(t *testing.T) {
		t.Parallel()

		// given: a 60-field JSON object differing on k030
		path := writeTempGolden(t, "opts.expected.json", makeNumberedJSON(60, nil))
		actual := makeNumberedJSON(60, map[int]string{30: "updated-030"})
		mtCustom := &mockT{}
		mtFull := &mockT{}

		// when: asserting with WithDiffContext(1) and with FullDiff()
		testastic.AssertJSON(mtCustom, path, actual, testastic.WithDiffContext(1))
		testastic.AssertJSON(mtFull, path, actual, testastic.FullDiff())

		// then: WithDiffContext narrows the window to 1 line and FullDiff prints the entire object
		if !strings.Contains(mtCustom.message, "@@ -30,3 +30,3 @@\n") ||
			!strings.Contains(mtCustom.message, `"k029": "value-029"`) {
			t.Errorf("expected 1-line context window, got:\n%s", mtCustom.message)
		}

		if strings.Contains(mtCustom.message, `"k028": "value-028"`) {
			t.Errorf("did not expect k028 outside 1-line context window:\n%s", mtCustom.message)
		}

		if strings.Contains(mtFull.message, "@@ ") {
			t.Errorf("did not expect hunk header in full JSON diff:\n%s", mtFull.message)
		}

		if !strings.Contains(mtFull.message, `"k001": "value-001"`) ||
			!strings.Contains(mtFull.message, `"k060": "value-060"`) {
			t.Errorf("expected full JSON diff boundaries, got:\n%s", mtFull.message)
		}
	})

	t.Run("golden file update writes full JSON unchanged", func(t *testing.T) {
		t.Parallel()

		// given: a 60-field expected JSON file and an updated actual object
		path := writeTempGolden(t, "update.expected.json", makeNumberedJSON(60, nil))
		actual := makeNumberedJSON(60, map[int]string{30: "updated-030"})

		// when: running AssertJSON with Update()
		testastic.AssertJSON(t, path, actual, testastic.Update())

		// then: the updated file contains the full JSON document with no truncation
		testastic.AssertJSON(t, path, actual)

		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read updated golden JSON: %v", err)
		}

		content := string(got)
		if strings.Contains(content, "@@ ") {
			t.Errorf("did not expect hunk header in updated JSON:\n%s", content)
		}

		if !strings.Contains(content, `"k001": "value-001"`) || !strings.Contains(content, `"k060": "value-060"`) {
			t.Errorf("expected full updated JSON content, got:\n%s", content)
		}
	})
}

func TestAssertYAMLAndHTMLDiffContext(t *testing.T) {
	t.Parallel()

	t.Run("YAML small renders full diff and large auto windows with option overrides", func(t *testing.T) {
		t.Parallel()

		// given: a small 5-line YAML file and a 60-line YAML file differing on one key
		smallPath := writeTempGolden(t, "small.expected.yaml", makeNumberedYAML(5, nil))
		smallActual := makeNumberedYAML(5, map[int]string{3: "updated-003"})
		largePath := writeTempGolden(t, "large.expected.yaml", makeNumberedYAML(60, nil))
		largeActual := makeNumberedYAML(60, map[int]string{30: "updated-030"})
		mtSmall := &mockT{}
		mtAuto := &mockT{}
		mtZero := &mockT{}
		mtFull := &mockT{}

		// when: asserting small in auto mode and large with auto, WithDiffContext(0), and FullDiff()
		testastic.AssertYAML(mtSmall, smallPath, smallActual)
		testastic.AssertYAML(mtAuto, largePath, largeActual)
		testastic.AssertYAML(mtZero, largePath, largeActual, testastic.WithDiffContext(0))
		testastic.AssertYAML(mtFull, largePath, largeActual, testastic.FullDiff())

		// then: small shows full diff, auto windows with 3 context lines, zero shows only edits, and FullDiff shows all
		if strings.Contains(mtSmall.message, "@@ ") {
			t.Errorf("did not expect hunk header in small YAML diff:\n%s", mtSmall.message)
		}

		if !strings.Contains(mtSmall.message, "k001: value-001") ||
			!strings.Contains(mtSmall.message, "k005: value-005") {
			t.Errorf("expected full small YAML diff, got:\n%s", mtSmall.message)
		}

		if !strings.Contains(mtAuto.message, "@@ -27,7 +27,7 @@\n") ||
			strings.Contains(mtAuto.message, "k001: value-001") {
			t.Errorf("expected auto-windowed YAML diff, got:\n%s", mtAuto.message)
		}

		if !strings.Contains(mtZero.message, "@@ -30,1 +30,1 @@\n") ||
			strings.Contains(mtZero.message, "k029: value-029") {
			t.Errorf("expected zero-context YAML diff, got:\n%s", mtZero.message)
		}

		if strings.Contains(mtFull.message, "@@ ") ||
			!strings.Contains(mtFull.message, "k001: value-001") ||
			!strings.Contains(mtFull.message, "k060: value-060") {
			t.Errorf("expected full YAML diff, got:\n%s", mtFull.message)
		}
	})

	t.Run("HTML small renders full diff and large auto windows with option overrides", func(t *testing.T) {
		t.Parallel()

		// given: a small 5-item HTML list and a 60-item HTML list differing on one item
		smallPath := writeTempGolden(t, "small.expected.html", makeNumberedHTML(5, nil))
		smallActual := makeNumberedHTML(5, map[int]string{3: "updated-003"})
		largePath := writeTempGolden(t, "large.expected.html", makeNumberedHTML(60, nil))
		largeActual := makeNumberedHTML(60, map[int]string{30: "updated-030"})
		mtSmall := &mockT{}
		mtAuto := &mockT{}
		mtOne := &mockT{}
		mtFull := &mockT{}

		// when: asserting small in auto mode and large with auto, WithDiffContext(1), and FullDiff()
		testastic.AssertHTML(mtSmall, smallPath, smallActual)
		testastic.AssertHTML(mtAuto, largePath, largeActual)
		testastic.AssertHTML(mtOne, largePath, largeActual, testastic.WithDiffContext(1))
		testastic.AssertHTML(mtFull, largePath, largeActual, testastic.FullDiff())

		// then: small shows full DOM, auto windows around item-030, WithDiffContext(1) narrows it, and FullDiff shows all
		if strings.Contains(mtSmall.message, "@@ ") ||
			!strings.Contains(mtSmall.message, "<li>item-001</li>") ||
			!strings.Contains(mtSmall.message, "<li>item-005</li>") {
			t.Errorf("expected full small HTML diff, got:\n%s", mtSmall.message)
		}

		if got := strings.Count(mtAuto.message, "@@ "); got != 1 {
			t.Errorf("got %d hunks in auto HTML diff, want 1:\n%s", got, mtAuto.message)
		}

		if !strings.Contains(mtAuto.message, "<li>updated-030</li>") ||
			strings.Contains(mtAuto.message, "<li>item-001</li>") ||
			strings.Contains(mtAuto.message, "<li>item-060</li>") {
			t.Errorf("expected auto-windowed HTML diff, got:\n%s", mtAuto.message)
		}

		if got := strings.Count(mtOne.message, "@@ "); got != 1 {
			t.Errorf("got %d hunks in 1-line context HTML diff, want 1:\n%s", got, mtOne.message)
		}

		if !strings.Contains(mtOne.message, "<li>item-029</li>") ||
			strings.Contains(mtOne.message, "<li>item-028</li>") {
			t.Errorf("expected 1-line context HTML diff, got:\n%s", mtOne.message)
		}

		if strings.Contains(mtFull.message, "@@ ") ||
			!strings.Contains(mtFull.message, "<li>item-001</li>") ||
			!strings.Contains(mtFull.message, "<li>item-060</li>") {
			t.Errorf("expected full HTML diff, got:\n%s", mtFull.message)
		}
	})

	t.Run("Require counterparts forward diff context options and reject negative values", func(t *testing.T) {
		t.Parallel()

		// given: large expected files for JSON, YAML, HTML, and plain text
		jsonPath := writeTempGolden(t, "req.expected.json", makeNumberedJSON(60, nil))
		yamlPath := writeTempGolden(t, "req.expected.yaml", makeNumberedYAML(60, nil))
		htmlPath := writeTempGolden(t, "req.expected.html", makeNumberedHTML(60, nil))
		filePath := writeTempGolden(t, "req.expected.txt", makeNumberedText(60, nil))

		cases := []struct {
			name string
			run  func(tb testing.TB, opt testastic.DocumentOption)
		}{
			{
				name: "RequireJSON",
				run: func(tb testing.TB, opt testastic.DocumentOption) {
					tb.Helper()
					testastic.RequireJSON(tb, jsonPath, makeNumberedJSON(60, map[int]string{30: "changed"}), opt)
				},
			},
			{
				name: "RequireYAML",
				run: func(tb testing.TB, opt testastic.DocumentOption) {
					tb.Helper()
					testastic.RequireYAML(tb, yamlPath, makeNumberedYAML(60, map[int]string{30: "changed"}), opt)
				},
			},
			{
				name: "RequireHTML",
				run: func(tb testing.TB, opt testastic.DocumentOption) {
					tb.Helper()
					testastic.RequireHTML(tb, htmlPath, makeNumberedHTML(60, map[int]string{30: "changed"}), opt)
				},
			},
			{
				name: "RequireFile",
				run: func(tb testing.TB, opt testastic.DocumentOption) {
					tb.Helper()
					testastic.RequireFile(tb, filePath, makeNumberedText(60, map[int]string{30: "changed"}), opt)
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: mock test reporters for valid and invalid diff context options
				mtValid := &mockT{}
				mtInvalid := &mockT{}

				// when: invoking the Require assertion with WithDiffContext(0) and WithDiffContext(-2)
				tc.run(mtValid, testastic.WithDiffContext(0))
				tc.run(mtInvalid, testastic.WithDiffContext(-2))

				// then: valid options window the fatal diff and negative values fail validation fatally
				if !mtValid.fatal {
					t.Errorf("%s: expected fatal failure for valid diff context", tc.name)
				}

				if !strings.Contains(mtValid.message, "@@ ") {
					t.Errorf("%s: expected hunk header in diff, got:\n%s", tc.name, mtValid.message)
				}

				if !mtInvalid.fatal {
					t.Errorf("%s: expected fatal failure for negative diff context", tc.name)
				}

				if !strings.Contains(mtInvalid.message, "invalid diff context option") {
					t.Errorf("%s: expected invalid diff context error, got:\n%s", tc.name, mtInvalid.message)
				}
			})
		}
	})
}

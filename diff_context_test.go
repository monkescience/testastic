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
	testastic.RequireNoError(t, os.WriteFile(path, []byte(content), 0o600))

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
		testastic.True(t, mt.failed)
		testastic.NotContains(t, mt.message, "@@ ")
		testastic.Contains(t, mt.message, "  line-001\n")
		testastic.Contains(t, mt.message, "- line-005")
		testastic.Contains(t, mt.message, "+ changed-005")
		testastic.Contains(t, mt.message, "  line-010\n")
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
		testastic.True(t, mt.failed)
		testastic.Contains(t, mt.message, "@@ -27,7 +27,7 @@\n")
		testastic.Contains(t, mt.message, "  line-027\n")
		testastic.Contains(t, mt.message, "  line-029\n")
		testastic.Contains(t, mt.message, "- line-030")
		testastic.Contains(t, mt.message, "+ changed-030")
		testastic.Contains(t, mt.message, "  line-031\n")
		testastic.Contains(t, mt.message, "  line-033\n")
		testastic.NotContains(t, mt.message, "  line-001\n")
		testastic.NotContains(t, mt.message, "  line-026\n")
		testastic.NotContains(t, mt.message, "  line-034\n")
		testastic.NotContains(t, mt.message, "  line-060\n")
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
		testastic.True(t, mt.failed)
		testastic.Contains(t, mt.message, "@@ -7,7 +7,7 @@\n")
		testastic.Contains(t, mt.message, "@@ -57,7 +57,7 @@\n")
		testastic.Equal(t, 2, strings.Count(mt.message, "@@ "))
		testastic.NotContains(t, mt.message, "  line-035\n")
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
		testastic.True(t, mt.failed)
		testastic.Equal(t, 1, strings.Count(mt.message, "@@ "))
		testastic.Contains(t, mt.message, "@@ -17,13 +17,13 @@\n")
		testastic.Contains(t, mt.message, "  line-023\n")
		testastic.NotContains(t, mt.message, "  line-016\n")
		testastic.NotContains(t, mt.message, "  line-030\n")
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
		testastic.True(t, mtSmall.failed)
		testastic.Contains(t, mtSmall.message, "@@ -5,3 +5,3 @@\n")
		testastic.Contains(t, mtSmall.message, "  line-005\n")
		testastic.Contains(t, mtSmall.message, "  line-007\n")
		testastic.NotContains(t, mtSmall.message, "  line-001\n")
		testastic.NotContains(t, mtSmall.message, "  line-012\n")

		testastic.True(t, mtLarge.failed)
		testastic.Contains(t, mtLarge.message, "@@ -30,1 +30,1 @@\n")
		testastic.NotContains(t, mtLarge.message, "  line-029\n")
		testastic.NotContains(t, mtLarge.message, "  line-031\n")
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
		testastic.True(t, mt.failed)
		testastic.NotContains(t, mt.message, "@@ ")
		testastic.Contains(t, mt.message, "  line-001\n")
		testastic.Contains(t, mt.message, "  line-060\n")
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
		testastic.Contains(t, mtWindowed.message, "@@ -29,3 +29,3 @@\n")
		testastic.NotContains(t, mtWindowed.message, "  line-001\n")
		testastic.NotContains(t, mtFull.message, "@@ ")
		testastic.Contains(t, mtFull.message, "  line-001\n")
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
		testastic.True(t, mtSolo.fatal)
		testastic.Contains(t, mtSolo.message, "invalid diff context option for AssertFile")
		testastic.Contains(t, mtSolo.message, "must not be negative")

		testastic.True(t, mtFollowed.fatal)
		testastic.Contains(t, mtFollowed.message, "invalid diff context option for AssertFile")
		testastic.Contains(t, mtFollowed.message, "must not be negative")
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
		testastic.RequireNoError(t, err)
		testastic.Equal(t, actual, string(got))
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
		testastic.True(t, mt.failed)
		testastic.NotContains(t, mt.message, "@@ ")
		testastic.Contains(t, mt.message, `"k001": "value-001"`)
		testastic.Contains(t, mt.message, `"k006": "value-006"`)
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
		testastic.True(t, mt.failed)
		testastic.Equal(t, 1, strings.Count(mt.message, "@@ "))
		testastic.Contains(t, mt.message, "@@ -28,7 +28,7 @@\n")
		testastic.Contains(t, mt.message, `"k027": "value-027"`)
		testastic.Contains(t, mt.message, `"k030": "updated-030"`)
		testastic.Contains(t, mt.message, `"k033": "value-033"`)
		testastic.NotContains(t, mt.message, `"k001": "value-001"`)
		testastic.NotContains(t, mt.message, `"k060": "value-060"`)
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
		testastic.True(t, mt.failed)
		testastic.Equal(t, 2, strings.Count(mt.message, "@@ "))
		testastic.Contains(t, mt.message, `"k017": "value-017"`)
		testastic.Contains(t, mt.message, `"k050": "updated-050"`)
		testastic.NotContains(t, mt.message, `"k035": "value-035"`)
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
		testastic.Contains(t, mtCustom.message, "@@ -30,3 +30,3 @@\n")
		testastic.Contains(t, mtCustom.message, `"k029": "value-029"`)
		testastic.NotContains(t, mtCustom.message, `"k028": "value-028"`)

		testastic.NotContains(t, mtFull.message, "@@ ")
		testastic.Contains(t, mtFull.message, `"k001": "value-001"`)
		testastic.Contains(t, mtFull.message, `"k060": "value-060"`)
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
		testastic.RequireNoError(t, err)
		testastic.NotContains(t, string(got), "@@ ")
		testastic.Contains(t, string(got), `"k001": "value-001"`)
		testastic.Contains(t, string(got), `"k060": "value-060"`)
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
		testastic.NotContains(t, mtSmall.message, "@@ ")
		testastic.Contains(t, mtSmall.message, "k001: value-001")
		testastic.Contains(t, mtSmall.message, "k005: value-005")

		testastic.Contains(t, mtAuto.message, "@@ -27,7 +27,7 @@\n")
		testastic.NotContains(t, mtAuto.message, "k001: value-001")

		testastic.Contains(t, mtZero.message, "@@ -30,1 +30,1 @@\n")
		testastic.NotContains(t, mtZero.message, "k029: value-029")

		testastic.NotContains(t, mtFull.message, "@@ ")
		testastic.Contains(t, mtFull.message, "k001: value-001")
		testastic.Contains(t, mtFull.message, "k060: value-060")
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
		testastic.NotContains(t, mtSmall.message, "@@ ")
		testastic.Contains(t, mtSmall.message, "<li>item-001</li>")
		testastic.Contains(t, mtSmall.message, "<li>item-005</li>")

		testastic.Equal(t, 1, strings.Count(mtAuto.message, "@@ "))
		testastic.Contains(t, mtAuto.message, "<li>updated-030</li>")
		testastic.NotContains(t, mtAuto.message, "<li>item-001</li>")
		testastic.NotContains(t, mtAuto.message, "<li>item-060</li>")

		testastic.Equal(t, 1, strings.Count(mtOne.message, "@@ "))
		testastic.Contains(t, mtOne.message, "<li>item-029</li>")
		testastic.NotContains(t, mtOne.message, "<li>item-028</li>")

		testastic.NotContains(t, mtFull.message, "@@ ")
		testastic.Contains(t, mtFull.message, "<li>item-001</li>")
		testastic.Contains(t, mtFull.message, "<li>item-060</li>")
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
				testastic.True(t, mtValid.fatal)
				testastic.Contains(t, mtValid.message, "@@ ")
				testastic.True(t, mtInvalid.fatal)
				testastic.Contains(t, mtInvalid.message, "invalid diff context option")
			})
		}
	})
}

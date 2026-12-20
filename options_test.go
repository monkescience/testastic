package testastic_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/monkescience/testastic"
)

type textStringer struct {
	content string
}

func (s *textStringer) String() string {
	return s.content
}

type sliceReader []byte

func (sliceReader) Read([]byte) (int, error) {
	return 0, io.EOF
}

func TestWithMessageAndWithMessagef_DocumentAssertions(t *testing.T) {
	t.Parallel()

	t.Run("formats messages across JSON, YAML, HTML, and File assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected files for each document format
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "expected.json")
		yamlPath := filepath.Join(dir, "expected.yaml")
		htmlPath := filepath.Join(dir, "expected.html")
		filePath := filepath.Join(dir, "expected.txt")

		writeTestFile(t, jsonPath, `{"v": 1}`)
		writeTestFile(t, yamlPath, "v: 1\n")
		writeTestFile(t, htmlPath, "<p>a</p>")
		writeTestFile(t, filePath, "a\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}
		mtHTML := &mockT{}
		mtFile := &mockT{}

		// when: asserting mismatches with WithMessagef and literal percent WithMessage
		testastic.AssertJSON(mtJSON, jsonPath, `{"v": 2}`, testastic.WithMessagef("json case %d", 1))
		testastic.AssertYAML(mtYAML, yamlPath, "v: 2\n", testastic.WithMessage("yaml 100% literal"))
		testastic.AssertHTML(mtHTML, htmlPath, "<p>b</p>",
			testastic.WithMessage("overwritten"),
			testastic.WithMessagef("html case %d", 2),
		)
		testastic.RequireFile(mtFile, filePath, "b\n", testastic.WithMessage("file context"))

		// then: each header contains its formatted message and RequireFile fails fatally
		if !strings.Contains(mtJSON.message, "AssertJSON ("+jsonPath+"): json case 1") {
			t.Errorf("unexpected JSON message:\n%s", mtJSON.message)
		}

		if !strings.Contains(mtYAML.message, "AssertYAML ("+yamlPath+"): yaml 100% literal") {
			t.Errorf("unexpected YAML message:\n%s", mtYAML.message)
		}

		if !strings.Contains(mtHTML.message, "AssertHTML ("+htmlPath+"): html case 2") {
			t.Errorf("unexpected HTML message:\n%s", mtHTML.message)
		}

		if strings.Contains(mtHTML.message, "overwritten") {
			t.Errorf("expected overwritten HTML message to be omitted:\n%s", mtHTML.message)
		}

		if !mtFile.fatal {
			t.Error("expected RequireFile to fail fatally")
		}

		if !strings.Contains(mtFile.message, "AssertFile ("+filePath+"): file context") {
			t.Errorf("unexpected File message:\n%s", mtFile.message)
		}
	})

	t.Run("empty message omits suffix in document assertion header", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and an empty WithMessage option
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"v": 1}`)

		mt := &mockT{}

		// when: asserting a mismatch with WithMessage("") overriding a prior message
		testastic.AssertJSON(mt, path, `{"v": 2}`,
			testastic.WithMessage("earlier"),
			testastic.WithMessage(""),
		)

		// then: the header has no trailing colon or message text
		if !mt.failed {
			t.Error("expected AssertJSON to fail")
		}

		if !strings.Contains(mt.message, "AssertJSON ("+path+")\n") {
			t.Errorf("expected header without message suffix, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, "earlier") {
			t.Errorf("did not expect overwritten message, got:\n%s", mt.message)
		}
	})

	t.Run("go vet flags invalid WithMessagef format arguments", func(t *testing.T) {
		t.Parallel()

		// given: a fixture package under testdata calling WithMessagef with mismatched verb and arg
		cmd := exec.CommandContext(t.Context(), "go", "vet", "./testdata/vetmessagef")

		// when: running go vet on the fixture package
		output, err := cmd.CombinedOutput()

		// then: go vet fails and reports the printf format mismatch
		if err == nil {
			t.Error("expected go vet to fail on invalid WithMessagef format")
		}

		out := string(output)
		if !strings.Contains(out, "WithMessagef") || !strings.Contains(out, "format %d") {
			t.Errorf("expected WithMessagef printf diagnostic, got:\n%s", out)
		}
	})
}

func TestVariadicIgnoreAtOptions(t *testing.T) {
	t.Parallel()

	t.Run("IgnoreArrayOrderAt accepts multiple paths", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with two arrays whose elements are reordered in actual
		path := filepath.Join(t.TempDir(), "expected.json")
		expected := `{"items": [1, 2, 3], "tags": ["a", "b", "c"], "ordered": [10, 20]}`
		writeTestFile(t, path, expected)

		actual := `{"items": [3, 1, 2], "tags": ["c", "a", "b"], "ordered": [10, 20]}`

		// when: asserting with multiple paths in one IgnoreArrayOrderAt call
		// then: both specified arrays ignore order while unspecified arrays remain ordered
		testastic.AssertJSON(t, path, actual, testastic.IgnoreArrayOrderAt("$.items", "$.tags"))

		mt := &mockT{}
		testastic.AssertJSON(mt, path,
			`{"items": [3, 1, 2], "tags": ["c", "a", "b"], "ordered": [20, 10]}`,
			testastic.IgnoreArrayOrderAt("$.items", "$.tags"),
		)

		if !mt.failed {
			t.Error("expected unspecified ordered array to fail when reordered")
		}
	})

	t.Run("IgnoreChildOrderAt accepts multiple paths", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two lists whose children are reordered in actual
		path := filepath.Join(t.TempDir(), "expected.html")
		expected := `<div><ul><li>a</li><li>b</li></ul><ol><li>1</li><li>2</li></ol></div>`
		writeTestFile(t, path, expected)

		actual := `<div><ul><li>b</li><li>a</li></ul><ol><li>2</li><li>1</li></ol></div>`

		// when: asserting with multiple paths in one IgnoreChildOrderAt call
		// then: both lists ignore child order
		testastic.AssertHTML(t, path, actual,
			testastic.IgnoreChildOrderAt("html > body > div > ul", "html > body > div > ol"),
		)
	})

	t.Run("IgnoreAttributeAt accepts multiple path attributes", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two differing attributes on distinct elements
		path := filepath.Join(t.TempDir(), "expected.html")
		expected := `<div><a id="a1" href="/home">Home</a><span class="old">Text</span></div>`
		writeTestFile(t, path, expected)

		actual := `<div><a id="a2" href="/home">Home</a><span class="new">Text</span></div>`

		// when: asserting with multiple entries in one IgnoreAttributeAt call
		// then: both specified path attributes are ignored
		testastic.AssertHTML(t, path, actual,
			testastic.IgnoreAttributeAt("html > body > div > a@id", "html > body > div > span@class"),
		)
	})
}

func TestDocumentInputHandling(t *testing.T) {
	t.Parallel()

	t.Run("AssertFile accepts fmt.Stringer", func(t *testing.T) {
		t.Parallel()

		// given: an expected text file and a fmt.Stringer actual value
		path := filepath.Join(t.TempDir(), "expected.txt")
		writeTestFile(t, path, "hello from stringer\n")

		actual := &textStringer{content: "hello from stringer\n"}

		// when: asserting with AssertFile
		// then: the assertion passes using String()
		testastic.AssertFile(t, path, actual)
	})

	t.Run("typed-nil io.Reader fails fatally without panicking across all document assertions", func(t *testing.T) {
		t.Parallel()

		// given: a typed-nil *bytes.Buffer implementing io.Reader
		var nilBuf *bytes.Buffer

		cases := []struct {
			name   string
			assert func(mt *mockT)
		}{
			{
				name:   "AssertJSON",
				assert: func(mt *mockT) { testastic.AssertJSON(mt, "unused.json", nilBuf) },
			},
			{
				name:   "AssertYAML",
				assert: func(mt *mockT) { testastic.AssertYAML(mt, "unused.yaml", nilBuf) },
			},
			{
				name:   "AssertHTML",
				assert: func(mt *mockT) { testastic.AssertHTML(mt, "unused.html", nilBuf) },
			},
			{
				name:   "AssertFile",
				assert: func(mt *mockT) { testastic.AssertFile(mt, "unused.txt", nilBuf) },
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a mockT capturing fatal errors
				mt := &mockT{}

				// when: invoking the document assertion with a typed-nil io.Reader
				// then: it does not panic and fails fatally with a nil io.Reader error
				assertNoPanic(t, func() {
					tc.assert(mt)
				})

				if !mt.fatal {
					t.Errorf("%s: expected fatal failure for typed-nil io.Reader", tc.name)
				}

				if !strings.Contains(mt.message, "nil io.Reader") {
					t.Errorf("%s: expected nil io.Reader error, got:\n%s", tc.name, mt.message)
				}
			})
		}
	})

	t.Run("typed-nil fmt.Stringer fails fatally without panicking in AssertHTML and AssertFile", func(t *testing.T) {
		t.Parallel()

		// given: a typed-nil *textStringer implementing fmt.Stringer
		var nilStringer *textStringer

		mtHTML := &mockT{}
		mtFile := &mockT{}

		// when: passing the typed-nil Stringer to AssertHTML and AssertFile
		// then: neither panics and both fail fatally with a nil fmt.Stringer error
		assertNoPanic(t, func() {
			testastic.AssertHTML(mtHTML, "unused.html", nilStringer)
			testastic.AssertFile(mtFile, "unused.txt", nilStringer)
		})

		if !mtHTML.fatal {
			t.Error("expected AssertHTML to fail fatally on typed-nil Stringer")
		}

		if !strings.Contains(mtHTML.message, "nil fmt.Stringer") {
			t.Errorf("expected nil fmt.Stringer error in AssertHTML, got:\n%s", mtHTML.message)
		}

		if !mtFile.fatal {
			t.Error("expected AssertFile to fail fatally on typed-nil Stringer")
		}

		if !strings.Contains(mtFile.message, "nil fmt.Stringer") {
			t.Errorf("expected nil fmt.Stringer error in AssertFile, got:\n%s", mtFile.message)
		}
	})

	t.Run("nil-slice fmt.Stringer and io.Reader remain valid inputs", func(t *testing.T) {
		t.Parallel()

		// given: expected empty text/HTML files and nil-slice Stringer and Reader values
		dir := t.TempDir()
		filePath := filepath.Join(dir, "empty.txt")
		htmlPath := filepath.Join(dir, "empty.html")

		writeTestFile(t, filePath, "")
		writeTestFile(t, htmlPath, "")

		var (
			nilMAC    net.HardwareAddr
			nilReader sliceReader
		)

		// when: asserting with nil-slice Stringer and Reader values
		// then: neither is rejected as a nil pointer receiver
		testastic.AssertFile(t, filePath, nilMAC)
		testastic.AssertHTML(t, htmlPath, nilMAC)
		testastic.AssertFile(t, filePath, nilReader)
	})
}

func TestNilOptionsIgnoredAcrossAllFamilies(t *testing.T) {
	t.Parallel()

	t.Run("DocumentOption, EventuallyOption, and AssertOption ignore nil", func(t *testing.T) {
		t.Parallel()

		// given: expected document files and nil options for document, eventual, and general assertions
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "doc.json")
		yamlPath := filepath.Join(dir, "doc.yaml")
		htmlPath := filepath.Join(dir, "doc.html")
		filePath := filepath.Join(dir, "doc.txt")

		writeTestFile(t, jsonPath, `{"a": 1}`)
		writeTestFile(t, yamlPath, "a: 1\n")
		writeTestFile(t, htmlPath, "<p>ok</p>")
		writeTestFile(t, filePath, "ok\n")

		var (
			nilDocOpt        testastic.DocumentOption
			nilEventuallyOpt testastic.EventuallyOption
			nilAssertOpt     testastic.AssertOption
		)

		// when: invoking assertions with nil options
		// then: none panic and all pass
		assertNoPanic(t, func() {
			testastic.AssertJSON(t, jsonPath, `{"a": 1}`, nilDocOpt)
			testastic.AssertYAML(t, yamlPath, "a: 1\n", nilDocOpt)
			testastic.AssertHTML(t, htmlPath, "<p>ok</p>", nilDocOpt)
			testastic.AssertFile(t, filePath, "ok\n", nilDocOpt)
			testastic.Eventually(t, func() bool { return true }, 50*time.Millisecond, nilEventuallyOpt)
			testastic.Equal(t, 1, 1, nilAssertOpt)
		})
	})

	t.Run("BuildOption, ProcessOption, and RunOption ignore nil", func(t *testing.T) {
		t.Parallel()

		// given: nil options for BuildBinary, Binary.Start, and Binary.RunWithOptions
		var (
			nilBuildOpt   testastic.BuildOption
			nilProcessOpt testastic.ProcessOption
			nilRunOpt     testastic.RunOption
		)

		// when: invoking BuildBinary, RunWithOptions, and Start with nil options
		binary := testastic.BuildBinary(t, "./testdata/testcli", nilBuildOpt)
		res := binary.RunWithOptions(t, []string{"stdout", "ok"}, nilRunOpt)

		proc := binary.Start(t,
			testastic.ReadyCheckFunc(func(context.Context) bool { return true }),
			nilProcessOpt,
			testastic.WithArgs("sleep", "2s"),
			testastic.WithShutdownTimeout(100*time.Millisecond),
		)
		proc.Stop()

		// then: all succeed without panicking
		if res.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", res.ExitCode)
		}

		if got := strings.TrimSpace(res.Stdout); got != "ok" {
			t.Errorf("got stdout %q, want %q", got, "ok")
		}
	})
}

func TestDisableMatchersAndWithDelimiters(t *testing.T) {
	t.Parallel()

	t.Run("DisableMatchers matches literal braces across all document formats", func(t *testing.T) {
		t.Parallel()

		// given: expected files containing literal GitHub Actions and Go template braces
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "workflow.json")
		yamlPath := filepath.Join(dir, "workflow.yaml")
		htmlPath := filepath.Join(dir, "template.html")
		filePath := filepath.Join(dir, "template.txt")

		jsonContent := `{"ref": "${{ github.ref }}", "name": "{{ .Values.name }}"}`
		yamlContent := "run: echo ${{ github.sha }}\nname: '{{ .Values.name }}'\n"
		htmlContent := `<p>{{ user.name }}</p>`
		fileContent := "sha=${{ github.sha }}\n"

		writeTestFile(t, jsonPath, jsonContent)
		writeTestFile(t, yamlPath, yamlContent)
		writeTestFile(t, htmlPath, htmlContent)
		writeTestFile(t, filePath, fileContent)

		// when: asserting each format with DisableMatchers
		// then: literal {{...}} text compares verbatim without matcher errors
		testastic.AssertJSON(t, jsonPath, jsonContent, testastic.DisableMatchers())
		testastic.AssertYAML(t, yamlPath, yamlContent, testastic.DisableMatchers())
		testastic.AssertHTML(t, htmlPath, htmlContent, testastic.DisableMatchers())
		testastic.AssertFile(t, filePath, fileContent, testastic.DisableMatchers())
	})

	t.Run("WithDelimiters mixes literal braces with dynamic matchers and preserves them on update", func(t *testing.T) {
		t.Parallel()

		// given: expected files with literal {{...}} text and [[...]] matchers
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "expected.json")
		yamlPath := filepath.Join(dir, "expected.yaml")
		htmlPath := filepath.Join(dir, "expected.html")
		filePath := filepath.Join(dir, "expected.txt")

		writeTestFile(t, jsonPath, `{"ref": "${{ github.ref }}", "id": "[[anyUUID]]", "status": "old"}`)
		writeTestFile(t, yamlPath, "ref: '${{ github.ref }}'\nid: [[anyUUID]]\nstatus: old\n")
		writeTestFile(t, htmlPath, `<div><span>{{ user.name }}</span><p>[[anyInt]]</p><em>old</em></div>`)
		writeTestFile(t, filePath, "ref=${{ github.ref }}\nid=[[anyUUID]]\nstatus=old\n")

		delimOpt := testastic.WithDelimiters("[[", "]]")
		uuid := "550e8400-e29b-41d4-a716-446655440000"

		// when: asserting matching content and then updating with changed literal fields
		testastic.AssertJSON(t, jsonPath,
			`{"ref": "${{ github.ref }}", "id": "`+uuid+`", "status": "old"}`, delimOpt)
		testastic.AssertYAML(t, yamlPath,
			"ref: '${{ github.ref }}'\nid: "+uuid+"\nstatus: old\n", delimOpt)
		testastic.AssertHTML(t, htmlPath,
			`<div><span>{{ user.name }}</span><p>42</p><em>old</em></div>`, delimOpt)
		testastic.AssertFile(t, filePath,
			"ref=${{ github.ref }}\nid="+uuid+"\nstatus=old\n", delimOpt)

		testastic.AssertJSON(t, jsonPath,
			`{"ref": "${{ github.ref }}", "id": "`+uuid+`", "status": "new"}`, delimOpt, testastic.Update())
		testastic.AssertYAML(t, yamlPath,
			"ref: '${{ github.ref }}'\nid: "+uuid+"\nstatus: new\n", delimOpt, testastic.Update())
		testastic.AssertHTML(t, htmlPath,
			`<div><span>{{ user.name }}</span><p>42</p><em>new</em></div>`, delimOpt, testastic.Update())
		testastic.AssertFile(t, filePath,
			"ref=${{ github.ref }}\nid="+uuid+"\nstatus=new\n", delimOpt, testastic.Update())

		// then: updated files keep both literal {{...}} text and custom-delimited matchers
		for _, tc := range []struct {
			path    string
			matcher string
			literal string
		}{
			{path: jsonPath, matcher: "[[anyUUID]]", literal: "${{ github.ref }}"},
			{path: yamlPath, matcher: "[[anyUUID]]", literal: "${{ github.ref }}"},
			{path: htmlPath, matcher: "[[anyInt]]", literal: "{{ user.name }}"},
			{path: filePath, matcher: "[[anyUUID]]", literal: "${{ github.ref }}"},
		} {
			content, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatalf("failed to read %s: %v", tc.path, err)
			}

			got := string(content)
			if !strings.Contains(got, tc.matcher) {
				t.Errorf("%s: expected matcher %q, got:\n%s", tc.path, tc.matcher, got)
			}

			if !strings.Contains(got, tc.literal) {
				t.Errorf("%s: expected literal %q, got:\n%s", tc.path, tc.literal, got)
			}

			if !strings.Contains(got, "new") {
				t.Errorf("%s: expected updated value 'new', got:\n%s", tc.path, got)
			}
		}

		// when: re-asserting the updated files with WithDelimiters
		// then: all four updated golden files pass with fresh dynamic values
		otherUUID := "6ba7b810-9dad-11d1-80b4-00c04fd430c8"
		testastic.AssertJSON(t, jsonPath,
			`{"ref": "${{ github.ref }}", "id": "`+otherUUID+`", "status": "new"}`, delimOpt)
		testastic.AssertYAML(t, yamlPath,
			"ref: '${{ github.ref }}'\nid: "+otherUUID+"\nstatus: new\n", delimOpt)
		testastic.AssertHTML(t, htmlPath,
			`<div><span>{{ user.name }}</span><p>99</p><em>new</em></div>`, delimOpt)
		testastic.AssertFile(t, filePath,
			"ref=${{ github.ref }}\nid="+otherUUID+"\nstatus=new\n", delimOpt)
	})

	t.Run("DisableMatchers preserves literal braces in YAML during Update", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file containing literal template syntax and an outdated field
		path := filepath.Join(t.TempDir(), "helm.yaml")
		writeTestFile(t, path, "name: '{{ .Values.name }}'\nversion: old\n")

		actual := "name: '{{ .Values.name }}'\nversion: new\n"

		// when: updating with DisableMatchers and re-asserting
		testastic.AssertYAML(t, path, actual, testastic.DisableMatchers(), testastic.Update())
		testastic.AssertYAML(t, path, actual, testastic.DisableMatchers())

		// then: the literal braces remain quoted as valid YAML and preserved verbatim
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read updated YAML: %v", err)
		}

		got := string(content)
		if !strings.Contains(got, "{{ .Values.name }}") || !strings.Contains(got, "version: new") {
			t.Errorf("unexpected updated YAML:\n%s", got)
		}
	})

	t.Run("WithDelimiters rejects empty delimiters fatally", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and empty open or close delimiters
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"a": 1}`)

		mtOpen := &mockT{}
		mtClose := &mockT{}

		// when: asserting with empty open or close delimiter
		testastic.AssertJSON(mtOpen, path, `{"a": 1}`, testastic.WithDelimiters("", "]]"))
		testastic.AssertJSON(mtClose, path, `{"a": 1}`, testastic.WithDelimiters("[[", ""))

		// then: both fail fatally with an invalid delimiter error
		for _, mt := range []*mockT{mtOpen, mtClose} {
			if !mt.fatal {
				t.Error("expected empty delimiter to fail fatally")
			}

			if !strings.Contains(mt.message, "delimiters must not be empty") {
				t.Errorf("expected empty delimiter error, got:\n%s", mt.message)
			}
		}
	})

	t.Run("DisableMatchers takes precedence over valid WithDelimiters", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file containing custom-delimited matcher syntax
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"value": "[[anyString]]"}`)

		optionOrders := [][]testastic.DocumentOption{
			{testastic.DisableMatchers(), testastic.WithDelimiters("[[", "]]")},
			{testastic.WithDelimiters("[[", "]]"), testastic.DisableMatchers()},
		}

		for _, opts := range optionOrders {
			// when: asserting both literal and non-literal actual values under each option order
			testastic.AssertJSON(t, path, `{"value": "[[anyString]]"}`, opts...)

			mt := &mockT{}
			testastic.AssertJSON(mt, path, `{"value": "hello"}`, opts...)

			// then: literal text matches and matcher syntax is not evaluated
			if !mt.failed || mt.fatal {
				t.Errorf("expected literal mismatch to fail non-fatally, got failed=%v fatal=%v", mt.failed, mt.fatal)
			}
		}
	})

	t.Run("DisableMatchers combined with empty WithDelimiters fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and both DisableMatchers and empty WithDelimiters
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"value": "literal"}`)

		optionOrders := [][]testastic.DocumentOption{
			{testastic.DisableMatchers(), testastic.WithDelimiters("", "")},
			{testastic.WithDelimiters("", ""), testastic.DisableMatchers()},
		}

		for _, opts := range optionOrders {
			// when: asserting with DisableMatchers and empty delimiters in either order
			mt := &mockT{}
			testastic.AssertJSON(mt, path, `{"value": "literal"}`, opts...)

			// then: option validation rejects empty delimiters fatally
			if !mt.fatal {
				t.Error("expected empty delimiters with DisableMatchers to fail fatally")
			}

			if !strings.Contains(mt.message, "delimiters must not be empty") {
				t.Errorf("expected empty delimiter error, got:\n%s", mt.message)
			}
		}
	})
}

func TestHTMLPathOptionsAndIgnoreFieldsRestrictions(t *testing.T) {
	t.Parallel()

	t.Run("IgnoreFields is rejected on AssertHTML", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file
		path := filepath.Join(t.TempDir(), "expected.html")
		writeTestFile(t, path, `<p>ok</p>`)

		mt := &mockT{}

		// when: calling AssertHTML with IgnoreFields
		testastic.AssertHTML(mt, path, `<p>ok</p>`, testastic.IgnoreFields("p"))

		// then: it fails fatally as an unsupported option
		if !mt.fatal {
			t.Error("expected IgnoreFields on AssertHTML to fail fatally")
		}

		if !strings.Contains(mt.message, "unsupported options for AssertHTML: IgnoreFields") {
			t.Errorf("expected unsupported IgnoreFields message, got:\n%s", mt.message)
		}
	})

	t.Run("IgnoreElementAt is rejected on non-HTML assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON, YAML, and text files
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "a.json")
		yamlPath := filepath.Join(dir, "a.yaml")
		filePath := filepath.Join(dir, "a.txt")

		writeTestFile(t, jsonPath, `{"a":1}`)
		writeTestFile(t, yamlPath, "a: 1\n")
		writeTestFile(t, filePath, "a\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}
		mtFile := &mockT{}

		// when: calling non-HTML assertions with IgnoreElementAt
		testastic.AssertJSON(mtJSON, jsonPath, `{"a":1}`, testastic.IgnoreElementAt("html > body > div"))
		testastic.AssertYAML(mtYAML, yamlPath, "a: 1\n", testastic.IgnoreElementAt("html > body > div"))
		testastic.AssertFile(mtFile, filePath, "a\n", testastic.IgnoreElementAt("html > body > div"))

		// then: all fail fatally as unsupported options
		for _, mt := range []*mockT{mtJSON, mtYAML, mtFile} {
			if !mt.fatal {
				t.Error("expected IgnoreElementAt on non-HTML assertion to fail fatally")
			}

			if !strings.Contains(mt.message, "IgnoreElementAt") {
				t.Errorf("expected IgnoreElementAt in unsupported error, got:\n%s", mt.message)
			}
		}
	})

	t.Run("IgnoreElementAt and IgnoreAttributeAt support indexed HTML sibling paths", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling spans
		path := filepath.Join(t.TempDir(), "siblings.html")
		writeTestFile(t, path, `<div><span id="a">first</span><span id="b">second</span></div>`)

		// when: ignoring only the second span's element or attribute by index [1]
		// then: differences at index [1] are ignored
		testastic.AssertHTML(t, path,
			`<div><span id="a">first</span><span id="changed">changed</span></div>`,
			testastic.IgnoreElementAt("html > body > div > span[1]"),
		)
		testastic.AssertHTML(t, path,
			`<div><span id="a">first</span><span id="changed">second</span></div>`,
			testastic.IgnoreAttributeAt("html > body > div > span[1]@id"),
		)

		// when: index 0 differs while only index [1] is ignored
		mt := &mockT{}
		testastic.AssertHTML(mt, path,
			`<div><span id="changed">first</span><span id="b">second</span></div>`,
			testastic.IgnoreAttributeAt("html > body > div > span[1]@id"),
		)

		// then: index 0 still fails strictly
		if !mt.failed {
			t.Error("expected index 0 difference to fail strictly")
		}
	})

	t.Run("IgnoreChildOrderAt cascades to descendant HTML elements", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a nested list under an ignored-order parent container
		path := filepath.Join(t.TempDir(), "nested.html")
		writeTestFile(t, path, `<section><div><ul><li>one</li><li>two</li></ul></div></section>`)

		actual := `<section><div><ul><li>two</li><li>one</li></ul></div></section>`

		// when: setting IgnoreChildOrderAt on an ancestor container
		// then: child order is also ignored inside descendant elements
		testastic.AssertHTML(t, path, actual, testastic.IgnoreChildOrderAt("html > body > section > div"))
	})

	t.Run("IgnoreFields filters JSON and YAML failure diffs and matches dotted keys", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML files with dotted keys and a failing field
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "k8s.json")
		yamlPath := filepath.Join(dir, "k8s.yaml")

		writeTestFile(t, jsonPath, `{"labels":{"app.kubernetes.io/version":"1.0"},"status":"old"}`)
		writeTestFile(t, yamlPath, "labels:\n  app.kubernetes.io/version: \"1.0\"\nstatus: old\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}

		// when: asserting with IgnoreFields on the dotted key while another field fails
		testastic.AssertJSON(mtJSON, jsonPath,
			`{"labels":{"app.kubernetes.io/version":"2.0"},"status":"new"}`,
			testastic.IgnoreFields("app.kubernetes.io/version"),
		)
		testastic.AssertYAML(mtYAML, yamlPath,
			"labels:\n  app.kubernetes.io/version: \"2.0\"\nstatus: new\n",
			testastic.IgnoreFields("app.kubernetes.io/version"),
		)

		// then: both fail on status and exclude the ignored dotted field from the diff
		if !mtJSON.failed {
			t.Error("expected AssertJSON to fail on status")
		}

		if strings.Contains(mtJSON.message, "app.kubernetes.io/version") {
			t.Errorf("did not expect ignored dotted key in JSON diff:\n%s", mtJSON.message)
		}

		if !strings.Contains(mtJSON.message, "new") {
			t.Errorf("expected status mismatch in JSON diff:\n%s", mtJSON.message)
		}

		if !mtYAML.failed {
			t.Error("expected AssertYAML to fail on status")
		}

		if strings.Contains(mtYAML.message, "app.kubernetes.io/version") {
			t.Errorf("did not expect ignored dotted key in YAML diff:\n%s", mtYAML.message)
		}

		if !strings.Contains(mtYAML.message, "new") {
			t.Errorf("expected status mismatch in YAML diff:\n%s", mtYAML.message)
		}

		// when: status matches and only the dotted key differs
		// then: both assertions pass
		testastic.AssertJSON(t, jsonPath,
			`{"labels":{"app.kubernetes.io/version":"2.0"},"status":"old"}`,
			testastic.IgnoreFields("app.kubernetes.io/version"),
		)
		testastic.AssertYAML(t, yamlPath,
			"labels:\n  app.kubernetes.io/version: \"2.0\"\nstatus: old\n",
			testastic.IgnoreFields("app.kubernetes.io/version"),
		)
	})

	t.Run("IgnoreFields does not falsely ignore dotted keys sharing a trailing segment", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML with both "version" and "app.version" keys
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "dotted.json")
		yamlPath := filepath.Join(dir, "dotted.yaml")

		writeTestFile(t, jsonPath, `{"labels":{"app.version":"1.0","version":"a"}}`)
		writeTestFile(t, yamlPath, "labels:\n  app.version: \"1.0\"\n  version: a\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}

		// when: ignoring "version" while "app.version" mismatches
		testastic.AssertJSON(mtJSON, jsonPath,
			`{"labels":{"app.version":"2.0","version":"b"}}`,
			testastic.IgnoreFields("version"),
		)
		testastic.AssertYAML(mtYAML, yamlPath,
			"labels:\n  app.version: \"2.0\"\n  version: b\n",
			testastic.IgnoreFields("version"),
		)

		// then: both fail on the "app.version" mismatch rather than ignoring it
		if !mtJSON.failed {
			t.Error("expected AssertJSON to fail on app.version")
		}

		if !strings.Contains(mtJSON.message, "app.version") {
			t.Errorf("expected app.version in JSON diff:\n%s", mtJSON.message)
		}

		if !mtYAML.failed {
			t.Error("expected AssertYAML to fail on app.version")
		}

		if !strings.Contains(mtYAML.message, "app.version") {
			t.Errorf("expected app.version in YAML diff:\n%s", mtYAML.message)
		}
	})
}

func TestIgnoreAttributeAtValidation(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name  string
		entry string
	}{
		{name: "empty entry", entry: ""},
		{name: "missing at separator", entry: "html > body > div"},
		{name: "empty element path", entry: "@class"},
		{name: "empty attribute name", entry: "html > body > div@"},
		{name: "whitespace-only element path", entry: "   @class"},
		{name: "whitespace-only attribute name", entry: "html > body > div@   "},
	}

	for _, tc := range invalidCases {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()

			// given: an expected HTML file and a malformed IgnoreAttributeAt entry
			path := filepath.Join(t.TempDir(), "expected.html")
			writeTestFile(t, path, `<div class="a">ok</div>`)

			mt := &mockT{}

			// when: asserting HTML with the malformed IgnoreAttributeAt entry
			testastic.AssertHTML(mt, path, `<div class="a">ok</div>`, testastic.IgnoreAttributeAt(tc.entry))

			// then: the assertion fails fatally and names the assertion and invalid entry
			if !mt.fatal {
				t.Errorf("expected IgnoreAttributeAt(%q) to fail fatally", tc.entry)
			}

			wantEntry := fmt.Sprintf("IgnoreAttributeAt(%q)", tc.entry)
			if !strings.Contains(mt.message, "AssertHTML") || !strings.Contains(mt.message, wantEntry) {
				t.Errorf("expected fatal message naming AssertHTML and %s, got:\n%s", wantEntry, mt.message)
			}
		})
	}

	t.Run("rejects malformed entry mixed with valid entries", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and IgnoreAttributeAt with one valid and one invalid entry
		path := filepath.Join(t.TempDir(), "expected.html")
		writeTestFile(t, path, `<div class="a">ok</div>`)

		mt := &mockT{}

		// when: asserting HTML with mixed valid and invalid IgnoreAttributeAt entries
		testastic.AssertHTML(mt, path, `<div class="b">ok</div>`,
			testastic.IgnoreAttributeAt("html > body > div@class", "html > body > div"),
		)

		// then: validation fails fatally and identifies the invalid entry
		if !mt.fatal {
			t.Error("expected mixed valid and invalid IgnoreAttributeAt entries to fail fatally")
		}

		if !strings.Contains(mt.message, `IgnoreAttributeAt("html > body > div")`) {
			t.Errorf("expected invalid entry in message, got:\n%s", mt.message)
		}
	})

	t.Run("reports unsupported option before path validation on non-HTML assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON, YAML, and text files
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "a.json")
		yamlPath := filepath.Join(dir, "a.yaml")
		filePath := filepath.Join(dir, "a.txt")

		writeTestFile(t, jsonPath, `{"a":1}`)
		writeTestFile(t, yamlPath, "a: 1\n")
		writeTestFile(t, filePath, "a\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}
		mtFile := &mockT{}

		// when: passing a malformed IgnoreAttributeAt option to non-HTML assertions
		testastic.AssertJSON(mtJSON, jsonPath, `{"a":1}`, testastic.IgnoreAttributeAt("missing-at"))
		testastic.AssertYAML(mtYAML, yamlPath, "a: 1\n", testastic.IgnoreAttributeAt("missing-at"))
		testastic.AssertFile(mtFile, filePath, "a\n", testastic.IgnoreAttributeAt("missing-at"))

		// then: all fail fatally reporting unsupported option rather than invalid path
		for _, mt := range []*mockT{mtJSON, mtYAML, mtFile} {
			if !mt.fatal {
				t.Error("expected IgnoreAttributeAt on non-HTML assertion to fail fatally")
			}

			if !strings.Contains(mt.message, "unsupported options") || !strings.Contains(mt.message, "IgnoreAttributeAt") {
				t.Errorf("expected unsupported options error, got:\n%s", mt.message)
			}
		}
	})
}

func TestIgnoreArrayOrderAtValidation(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name string
		path string
	}{
		{name: "empty path", path: ""},
		{name: "bare field name", path: "items"},
		{name: "dollar without separator", path: "$items"},
		{name: "trailing dot after root", path: "$."},
		{name: "unclosed bracket", path: "$["},
		{name: "empty array index", path: "$[]"},
		{name: "wildcard array index", path: "$[*]"},
		{name: "trailing dot after index", path: "$[0]."},
		{name: "missing dot after index", path: "$[0]roles"},
	}

	for _, tc := range invalidCases {
		t.Run("rejects "+tc.name+" on JSON and YAML", func(t *testing.T) {
			t.Parallel()

			// given: expected JSON and YAML files and a malformed IgnoreArrayOrderAt path
			dir := t.TempDir()
			jsonPath := filepath.Join(dir, "expected.json")
			yamlPath := filepath.Join(dir, "expected.yaml")

			writeTestFile(t, jsonPath, `{"items":[1,2]}`)
			writeTestFile(t, yamlPath, "items:\n  - 1\n  - 2\n")

			mtJSON := &mockT{}
			mtYAML := &mockT{}

			// when: asserting JSON and YAML with the malformed IgnoreArrayOrderAt path
			testastic.AssertJSON(mtJSON, jsonPath, `{"items":[2,1]}`, testastic.IgnoreArrayOrderAt(tc.path))
			testastic.AssertYAML(mtYAML, yamlPath, "items:\n  - 2\n  - 1\n", testastic.IgnoreArrayOrderAt(tc.path))

			// then: both fail fatally and name the assertion and invalid path
			wantPath := fmt.Sprintf("IgnoreArrayOrderAt(%q)", tc.path)
			if !mtJSON.fatal || !strings.Contains(mtJSON.message, "AssertJSON") || !strings.Contains(mtJSON.message, wantPath) {
				t.Errorf("JSON: expected fatal message naming AssertJSON and %s, got fatal=%v:\n%s",
					wantPath, mtJSON.fatal, mtJSON.message)
			}

			if !mtYAML.fatal || !strings.Contains(mtYAML.message, "AssertYAML") || !strings.Contains(mtYAML.message, wantPath) {
				t.Errorf("YAML: expected fatal message naming AssertYAML and %s, got fatal=%v:\n%s",
					wantPath, mtYAML.fatal, mtYAML.message)
			}
		})
	}

	t.Run("rejects malformed path mixed with valid paths", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and IgnoreArrayOrderAt with one valid and one bare path
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"items":[1,2],"tags":["a","b"]}`)

		mt := &mockT{}

		// when: asserting JSON with mixed valid and invalid IgnoreArrayOrderAt paths
		testastic.AssertJSON(mt, path, `{"items":[2,1],"tags":["b","a"]}`,
			testastic.IgnoreArrayOrderAt("$.items", "tags"),
		)

		// then: validation fails fatally and identifies the invalid path
		if !mt.fatal {
			t.Error("expected mixed valid and invalid IgnoreArrayOrderAt paths to fail fatally")
		}

		if !strings.Contains(mt.message, `IgnoreArrayOrderAt("tags")`) {
			t.Errorf("expected invalid path in message, got:\n%s", mt.message)
		}
	})

	t.Run("accepts valid dollar-rooted paths on JSON and YAML", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML documents with root, nested, and indexed arrays
		dir := t.TempDir()
		rootJSON := filepath.Join(dir, "root.json")
		nestedJSON := filepath.Join(dir, "nested.json")
		indexedJSON := filepath.Join(dir, "indexed.json")
		matrixJSON := filepath.Join(dir, "matrix.json")
		rootYAML := filepath.Join(dir, "root.yaml")
		indexedYAML := filepath.Join(dir, "indexed.yaml")
		matrixYAML := filepath.Join(dir, "matrix.yaml")

		writeTestFile(t, rootJSON, `[1,2,3]`)
		writeTestFile(t, nestedJSON, `{"items":[1,2],"users":[{"roles":["admin","user"]}]}`)
		writeTestFile(t, indexedJSON, `[{"roles":["a","b"]},{"roles":["c","d"]}]`)
		writeTestFile(t, matrixJSON, `[[1,2],[3,4]]`)
		writeTestFile(t, rootYAML, "- 1\n- 2\n- 3\n")
		writeTestFile(t, indexedYAML, "- roles:\n    - a\n    - b\n")
		writeTestFile(t, matrixYAML, "- [1, 2]\n- [3, 4]\n")

		// when: asserting with valid $-rooted IgnoreArrayOrderAt paths
		// then: all assertions pass
		testastic.AssertJSON(t, rootJSON, `[3,1,2]`, testastic.IgnoreArrayOrderAt("$"))
		testastic.AssertJSON(t, nestedJSON, `{"items":[2,1],"users":[{"roles":["user","admin"]}]}`,
			testastic.IgnoreArrayOrderAt("$.items", "$.users[0].roles"),
		)
		testastic.AssertJSON(t, indexedJSON, `[{"roles":["b","a"]},{"roles":["c","d"]}]`,
			testastic.IgnoreArrayOrderAt("$[0].roles"),
		)
		testastic.AssertJSON(t, matrixJSON, `[[2,1],[3,4]]`, testastic.IgnoreArrayOrderAt("$[0]"))
		testastic.AssertYAML(t, rootYAML, "- 3\n- 1\n- 2\n", testastic.IgnoreArrayOrderAt("$"))
		testastic.AssertYAML(t, indexedYAML, "- roles:\n    - b\n    - a\n",
			testastic.IgnoreArrayOrderAt("$[0].roles"),
		)
		testastic.AssertYAML(t, matrixYAML, "- [2, 1]\n- [3, 4]\n", testastic.IgnoreArrayOrderAt("$[0]"))
	})

	t.Run("reports unsupported option before path validation on HTML and File assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML and text files
		dir := t.TempDir()
		htmlPath := filepath.Join(dir, "a.html")
		filePath := filepath.Join(dir, "a.txt")

		writeTestFile(t, htmlPath, `<p>ok</p>`)
		writeTestFile(t, filePath, "ok\n")

		mtHTML := &mockT{}
		mtFile := &mockT{}

		// when: passing a malformed IgnoreArrayOrderAt option to HTML and File assertions
		testastic.AssertHTML(mtHTML, htmlPath, `<p>ok</p>`, testastic.IgnoreArrayOrderAt("items"))
		testastic.AssertFile(mtFile, filePath, "ok\n", testastic.IgnoreArrayOrderAt("items"))

		// then: both fail fatally reporting unsupported option rather than invalid path
		for _, mt := range []*mockT{mtHTML, mtFile} {
			if !mt.fatal {
				t.Error("expected IgnoreArrayOrderAt on non-JSON/YAML assertion to fail fatally")
			}

			if !strings.Contains(mt.message, "unsupported options") || !strings.Contains(mt.message, "IgnoreArrayOrderAt") {
				t.Errorf("expected unsupported options error, got:\n%s", mt.message)
			}
		}
	})
}

func TestHTMLSiblingIndexMatching(t *testing.T) {
	t.Parallel()

	t.Run("IgnoreAttributeAt matches all siblings when unindexed and one sibling when indexed", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling divs having class attributes
		path := filepath.Join(t.TempDir(), "divs.html")
		writeTestFile(t, path, `<div class="a">first</div><div class="b">second</div>`)

		// when: ignoring div@class without an index while both sibling classes change
		// then: the unindexed path matches both div and div[1]
		testastic.AssertHTML(t, path, `<div class="x">first</div><div class="y">second</div>`,
			testastic.IgnoreAttributeAt("html > body > div@class"),
		)

		// when: ignoring only div[1]@class while only the second sibling changes
		// then: the indexed path ignores the second sibling
		testastic.AssertHTML(t, path, `<div class="a">first</div><div class="y">second</div>`,
			testastic.IgnoreAttributeAt("html > body > div[1]@class"),
		)

		// when: ignoring only div[1]@class while the first sibling changes
		mt := &mockT{}
		testastic.AssertHTML(mt, path, `<div class="x">first</div><div class="b">second</div>`,
			testastic.IgnoreAttributeAt("html > body > div[1]@class"),
		)

		// then: the first sibling difference still fails
		if !mt.failed {
			t.Error("expected first sibling class change to fail when only div[1]@class is ignored")
		}
	})

	t.Run("IgnoreChildOrderAt matches all siblings when unindexed and one sibling when indexed", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling ul lists
		path := filepath.Join(t.TempDir(), "lists.html")
		writeTestFile(t, path, `<ul><li>a</li><li>b</li></ul><ul><li>1</li><li>2</li></ul>`)

		// when: ignoring child order with unindexed ul while both lists are reordered
		// then: the unindexed path matches both ul and ul[1]
		testastic.AssertHTML(t, path, `<ul><li>b</li><li>a</li></ul><ul><li>2</li><li>1</li></ul>`,
			testastic.IgnoreChildOrderAt("html > body > ul"),
		)

		// when: ignoring child order on ul[1] while only the second list is reordered
		// then: the indexed path ignores order in the second list
		testastic.AssertHTML(t, path, `<ul><li>a</li><li>b</li></ul><ul><li>2</li><li>1</li></ul>`,
			testastic.IgnoreChildOrderAt("html > body > ul[1]"),
		)

		// when: ignoring child order on ul[1] while the first list is reordered
		mt := &mockT{}
		testastic.AssertHTML(mt, path, `<ul><li>b</li><li>a</li></ul><ul><li>1</li><li>2</li></ul>`,
			testastic.IgnoreChildOrderAt("html > body > ul[1]"),
		)

		// then: the first list reordering still fails
		if !mt.failed {
			t.Error("expected first sibling ul reordering to fail when only ul[1] is ignored")
		}
	})

	t.Run("IgnoreElementAt matches exact sibling path only", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling divs
		path := filepath.Join(t.TempDir(), "elements.html")
		writeTestFile(t, path, `<div>first</div><div>second</div>`)

		// when: ignoring unindexed html > body > div while the first sibling changes
		// then: the first sibling is ignored
		testastic.AssertHTML(t, path, `<div>changed</div><div>second</div>`,
			testastic.IgnoreElementAt("html > body > div"),
		)

		// when: ignoring unindexed html > body > div while the second sibling changes
		mtSecond := &mockT{}
		testastic.AssertHTML(mtSecond, path, `<div>first</div><div>changed</div>`,
			testastic.IgnoreElementAt("html > body > div"),
		)

		// then: the second sibling is not ignored by the unindexed path
		if !mtSecond.failed {
			t.Error("expected second sibling change to fail when only unindexed div is ignored")
		}

		// when: ignoring indexed html > body > div[1] while the second sibling changes
		// then: the second sibling is ignored
		testastic.AssertHTML(t, path, `<div>first</div><div>changed</div>`,
			testastic.IgnoreElementAt("html > body > div[1]"),
		)

		// when: ignoring indexed html > body > div[1] while the first sibling changes
		mtFirst := &mockT{}
		testastic.AssertHTML(mtFirst, path, `<div>changed</div><div>second</div>`,
			testastic.IgnoreElementAt("html > body > div[1]"),
		)

		// then: the first sibling is not ignored by the indexed path
		if !mtFirst.failed {
			t.Error("expected first sibling change to fail when only div[1] is ignored")
		}
	})
}

func TestHTMLFragmentValidation(t *testing.T) {
	t.Parallel()

	invalidCases := []struct {
		name string
		tag  string
	}{
		{name: "empty tag", tag: ""},
		{name: "whitespace-only tag", tag: "   "},
		{name: "leading and trailing spaces", tag: " tbody "},
		{name: "opening angle brackets", tag: "<tbody>"},
		{name: "closing angle brackets", tag: "</tbody>"},
		{name: "HTML path syntax", tag: "tbody > tr"},
		{name: "CSS class selector", tag: "div.card"},
		{name: "CSS id selector", tag: "div#main"},
		{name: "leading digit", tag: "1div"},
		{name: "leading hyphen", tag: "-div"},
		{name: "embedded newline", tag: "div\n"},
		{name: "namespaced tag", tag: "svg:g"},
		{name: "non-ASCII character", tag: "divé"},
	}

	for _, tc := range invalidCases {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()

			// given: an expected HTML file and an invalid HTMLFragment context tag
			path := filepath.Join(t.TempDir(), "expected.html")
			writeTestFile(t, path, `<tr><td>Alice</td></tr>`)

			mtAssert := &mockT{}
			mtRequire := &mockT{}

			// when: calling AssertHTML and RequireHTML with the invalid HTMLFragment tag
			testastic.AssertHTML(mtAssert, path, `<tr><td>Alice</td></tr>`, testastic.HTMLFragment(tc.tag))
			testastic.RequireHTML(mtRequire, path, `<tr><td>Alice</td></tr>`, testastic.HTMLFragment(tc.tag))

			// then: both fail fatally and name AssertHTML and the invalid HTMLFragment option
			wantTag := fmt.Sprintf("HTMLFragment(%q)", tc.tag)

			for _, mt := range []*mockT{mtAssert, mtRequire} {
				if !mt.fatal {
					t.Errorf("expected HTMLFragment(%q) to fail fatally", tc.tag)
				}

				if !strings.Contains(mt.message, "AssertHTML") || !strings.Contains(mt.message, wantTag) {
					t.Errorf("expected fatal message naming AssertHTML and %s, got:\n%s", wantTag, mt.message)
				}
			}
		})
	}

	t.Run("rejects invalid tag even when followed by a valid HTMLFragment", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and an invalid HTMLFragment followed by a valid one
		path := filepath.Join(t.TempDir(), "expected.html")
		writeTestFile(t, path, `<tr><td>Alice</td></tr>`)

		mt := &mockT{}

		// when: asserting HTML with both invalid and valid HTMLFragment options
		testastic.AssertHTML(mt, path, `<tr><td>Alice</td></tr>`,
			testastic.HTMLFragment(""),
			testastic.HTMLFragment("tbody"),
		)

		// then: validation fails fatally and reports the invalid option
		if !mt.fatal {
			t.Error("expected invalid HTMLFragment followed by valid one to fail fatally")
		}

		if !strings.Contains(mt.message, `HTMLFragment("")`) {
			t.Errorf("expected invalid HTMLFragment in message, got:\n%s", mt.message)
		}
	})

	t.Run("repeated valid HTMLFragment uses last-wins semantics", func(t *testing.T) {
		t.Parallel()

		// given: an expected table-row fragment file
		path := filepath.Join(t.TempDir(), "row.html")
		writeTestFile(t, path, `<tr><td>Alice</td></tr>`)

		mtLastTbody := &mockT{}
		mtLastBody := &mockT{}

		// when: overriding HTMLFragment("body") with HTMLFragment("tbody") and vice versa
		testastic.AssertHTML(mtLastTbody, path, `Alice`,
			testastic.HTMLFragment("body"),
			testastic.HTMLFragment("tbody"),
		)
		testastic.AssertHTML(mtLastBody, path, `Alice`,
			testastic.HTMLFragment("tbody"),
			testastic.HTMLFragment("body"),
		)

		// then: last option wins so tbody preserves tr/td and fails while body strips them
		if !mtLastTbody.failed || mtLastTbody.fatal {
			t.Errorf("expected HTMLFragment(tbody) last-wins to fail comparison, got failed=%v fatal=%v",
				mtLastTbody.failed, mtLastTbody.fatal)
		}

		if mtLastBody.failed {
			t.Errorf("expected HTMLFragment(body) last-wins to strip tr/td, got:\n%s", mtLastBody.message)
		}
	})

	t.Run("reports unsupported option before context validation on non-HTML assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON, YAML, and plain-text files
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "a.json")
		yamlPath := filepath.Join(dir, "a.yaml")
		filePath := filepath.Join(dir, "a.txt")

		writeTestFile(t, jsonPath, `{"a":1}`)
		writeTestFile(t, yamlPath, "a: 1\n")
		writeTestFile(t, filePath, "a\n")

		mtJSON := &mockT{}
		mtYAML := &mockT{}
		mtFile := &mockT{}

		// when: passing HTMLFragment to non-HTML assertions
		testastic.AssertJSON(mtJSON, jsonPath, `{"a":1}`, testastic.HTMLFragment(""))
		testastic.AssertYAML(mtYAML, yamlPath, "a: 1\n", testastic.HTMLFragment("<div>"))
		testastic.AssertFile(mtFile, filePath, "a\n", testastic.HTMLFragment("tbody"))

		// then: all fail fatally reporting unsupported options rather than invalid fragment tag
		for _, mt := range []*mockT{mtJSON, mtYAML, mtFile} {
			if !mt.fatal {
				t.Error("expected HTMLFragment on non-HTML assertion to fail fatally")
			}

			if !strings.Contains(mt.message, "unsupported options") || !strings.Contains(mt.message, "HTMLFragment") {
				t.Errorf("expected unsupported options error naming HTMLFragment, got:\n%s", mt.message)
			}
		}
	})
}

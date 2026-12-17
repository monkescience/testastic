package testastic_test

import (
	"bytes"
	"context"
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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"v": 1}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("v: 1\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte("<p>a</p>"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("a\n"), 0o600))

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
		testastic.Contains(t, mtJSON.message, "AssertJSON ("+jsonPath+"): json case 1")
		testastic.Contains(t, mtYAML.message, "AssertYAML ("+yamlPath+"): yaml 100% literal")
		testastic.Contains(t, mtHTML.message, "AssertHTML ("+htmlPath+"): html case 2")
		testastic.NotContains(t, mtHTML.message, "overwritten")
		testastic.True(t, mtFile.fatal)
		testastic.Contains(t, mtFile.message, "AssertFile ("+filePath+"): file context")
	})

	t.Run("empty message omits suffix in document assertion header", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and an empty WithMessage option
		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"v": 1}`), 0o600))

		mt := &mockT{}

		// when: asserting a mismatch with WithMessage("") overriding a prior message
		testastic.AssertJSON(mt, path, `{"v": 2}`,
			testastic.WithMessage("earlier"),
			testastic.WithMessage(""),
		)

		// then: the header has no trailing colon or message text
		testastic.True(t, mt.failed)
		testastic.Contains(t, mt.message, "AssertJSON ("+path+")\n")
		testastic.NotContains(t, mt.message, "earlier")
	})

	t.Run("go vet flags invalid WithMessagef format arguments", func(t *testing.T) {
		t.Parallel()

		// given: a fixture package under testdata calling WithMessagef with mismatched verb and arg
		cmd := exec.CommandContext(t.Context(), "go", "vet", "./testdata/vetmessagef")

		// when: running go vet on the fixture package
		output, err := cmd.CombinedOutput()

		// then: go vet fails and reports the printf format mismatch
		testastic.Error(t, err)
		testastic.Contains(t, string(output), "WithMessagef")
		testastic.Contains(t, string(output), "format %d")
	})
}

func TestVariadicIgnoreAtOptions(t *testing.T) {
	t.Parallel()

	t.Run("IgnoreArrayOrderAt accepts multiple paths", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with two arrays whose elements are reordered in actual
		path := filepath.Join(t.TempDir(), "expected.json")
		expected := `{"items": [1, 2, 3], "tags": ["a", "b", "c"], "ordered": [10, 20]}`
		testastic.RequireNoError(t, os.WriteFile(path, []byte(expected), 0o600))

		actual := `{"items": [3, 1, 2], "tags": ["c", "a", "b"], "ordered": [10, 20]}`

		// when: asserting with multiple paths in one IgnoreArrayOrderAt call
		// then: both specified arrays ignore order while unspecified arrays remain ordered
		testastic.AssertJSON(t, path, actual, testastic.IgnoreArrayOrderAt("$.items", "$.tags"))

		mt := &mockT{}
		testastic.AssertJSON(mt, path,
			`{"items": [3, 1, 2], "tags": ["c", "a", "b"], "ordered": [20, 10]}`,
			testastic.IgnoreArrayOrderAt("$.items", "$.tags"),
		)
		testastic.True(t, mt.failed)
	})

	t.Run("IgnoreChildOrderAt accepts multiple paths", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two lists whose children are reordered in actual
		path := filepath.Join(t.TempDir(), "expected.html")
		expected := `<div><ul><li>a</li><li>b</li></ul><ol><li>1</li><li>2</li></ol></div>`
		testastic.RequireNoError(t, os.WriteFile(path, []byte(expected), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte(expected), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte("hello from stringer\n"), 0o600))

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
				testastic.NotPanics(t, func() {
					tc.assert(mt)
				})
				testastic.True(t, mt.fatal)
				testastic.Contains(t, mt.message, "nil io.Reader")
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
		testastic.NotPanics(t, func() {
			testastic.AssertHTML(mtHTML, "unused.html", nilStringer)
			testastic.AssertFile(mtFile, "unused.txt", nilStringer)
		})
		testastic.True(t, mtHTML.fatal)
		testastic.Contains(t, mtHTML.message, "nil fmt.Stringer")
		testastic.True(t, mtFile.fatal)
		testastic.Contains(t, mtFile.message, "nil fmt.Stringer")
	})

	t.Run("nil-slice fmt.Stringer and io.Reader remain valid inputs", func(t *testing.T) {
		t.Parallel()

		// given: expected empty text/HTML files and nil-slice Stringer and Reader values
		dir := t.TempDir()
		filePath := filepath.Join(dir, "empty.txt")
		htmlPath := filepath.Join(dir, "empty.html")

		testastic.NoError(t, os.WriteFile(filePath, []byte(""), 0o600))
		testastic.NoError(t, os.WriteFile(htmlPath, []byte(""), 0o600))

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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"a": 1}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("a: 1\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte("<p>ok</p>"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("ok\n"), 0o600))

		var (
			nilDocOpt        testastic.DocumentOption
			nilEventuallyOpt testastic.EventuallyOption
			nilAssertOpt     testastic.AssertOption
		)

		// when: invoking assertions with nil options
		// then: none panic and all pass
		testastic.NotPanics(t, func() {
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
		testastic.Equal(t, 0, res.ExitCode)
		testastic.Equal(t, "ok", strings.TrimSpace(res.Stdout))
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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(jsonContent), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte(yamlContent), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte(htmlContent), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte(fileContent), 0o600))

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

		testastic.RequireNoError(t, os.WriteFile(jsonPath,
			[]byte(`{"ref": "${{ github.ref }}", "id": "[[anyUUID]]", "status": "old"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath,
			[]byte("ref: '${{ github.ref }}'\nid: [[anyUUID]]\nstatus: old\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath,
			[]byte(`<div><span>{{ user.name }}</span><p>[[anyInt]]</p><em>old</em></div>`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath,
			[]byte("ref=${{ github.ref }}\nid=[[anyUUID]]\nstatus=old\n"), 0o600))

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
			testastic.RequireNoError(t, err)
			testastic.Contains(t, string(content), tc.matcher)
			testastic.Contains(t, string(content), tc.literal)
			testastic.Contains(t, string(content), "new")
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
		testastic.RequireNoError(t, os.WriteFile(path,
			[]byte("name: '{{ .Values.name }}'\nversion: old\n"), 0o600))

		actual := "name: '{{ .Values.name }}'\nversion: new\n"

		// when: updating with DisableMatchers and re-asserting
		testastic.AssertYAML(t, path, actual, testastic.DisableMatchers(), testastic.Update())
		testastic.AssertYAML(t, path, actual, testastic.DisableMatchers())

		// then: the literal braces remain quoted as valid YAML and preserved verbatim
		content, err := os.ReadFile(path)
		testastic.RequireNoError(t, err)
		testastic.Contains(t, string(content), "{{ .Values.name }}")
		testastic.Contains(t, string(content), "version: new")
	})

	t.Run("WithDelimiters rejects empty delimiters fatally", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and empty open or close delimiters
		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"a": 1}`), 0o600))

		mtOpen := &mockT{}
		mtClose := &mockT{}

		// when: asserting with empty open or close delimiter
		testastic.AssertJSON(mtOpen, path, `{"a": 1}`, testastic.WithDelimiters("", "]]"))
		testastic.AssertJSON(mtClose, path, `{"a": 1}`, testastic.WithDelimiters("[[", ""))

		// then: both fail fatally with an invalid delimiter error
		testastic.True(t, mtOpen.fatal)
		testastic.Contains(t, mtOpen.message, "delimiters must not be empty")
		testastic.True(t, mtClose.fatal)
		testastic.Contains(t, mtClose.message, "delimiters must not be empty")
	})
}

func TestHTMLPathOptionsAndIgnoreFieldsRestrictions(t *testing.T) {
	t.Parallel()

	t.Run("IgnoreFields is rejected on AssertHTML", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file
		path := filepath.Join(t.TempDir(), "expected.html")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`<p>ok</p>`), 0o600))

		mt := &mockT{}

		// when: calling AssertHTML with IgnoreFields
		testastic.AssertHTML(mt, path, `<p>ok</p>`, testastic.IgnoreFields("p"))

		// then: it fails fatally as an unsupported option
		testastic.True(t, mt.fatal)
		testastic.Contains(t, mt.message, "unsupported options for AssertHTML: IgnoreFields")
	})

	t.Run("IgnoreElementAt is rejected on non-HTML assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON, YAML, and text files
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "a.json")
		yamlPath := filepath.Join(dir, "a.yaml")
		filePath := filepath.Join(dir, "a.txt")

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"a":1}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("a: 1\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("a\n"), 0o600))

		mtJSON := &mockT{}
		mtYAML := &mockT{}
		mtFile := &mockT{}

		// when: calling non-HTML assertions with IgnoreElementAt
		testastic.AssertJSON(mtJSON, jsonPath, `{"a":1}`, testastic.IgnoreElementAt("html > body > div"))
		testastic.AssertYAML(mtYAML, yamlPath, "a: 1\n", testastic.IgnoreElementAt("html > body > div"))
		testastic.AssertFile(mtFile, filePath, "a\n", testastic.IgnoreElementAt("html > body > div"))

		// then: all fail fatally as unsupported options
		for _, mt := range []*mockT{mtJSON, mtYAML, mtFile} {
			testastic.True(t, mt.fatal)
			testastic.Contains(t, mt.message, "IgnoreElementAt")
		}
	})

	t.Run("IgnoreElementAt and IgnoreAttributeAt support indexed HTML sibling paths", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling spans
		path := filepath.Join(t.TempDir(), "siblings.html")
		testastic.RequireNoError(t, os.WriteFile(path,
			[]byte(`<div><span id="a">first</span><span id="b">second</span></div>`), 0o600))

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
		testastic.True(t, mt.failed)
	})

	t.Run("IgnoreChildOrderAt cascades to descendant HTML elements", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a nested list under an ignored-order parent container
		path := filepath.Join(t.TempDir(), "nested.html")
		testastic.RequireNoError(t, os.WriteFile(path,
			[]byte(`<section><div><ul><li>one</li><li>two</li></ul></div></section>`), 0o600))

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

		testastic.RequireNoError(t, os.WriteFile(jsonPath,
			[]byte(`{"labels":{"app.kubernetes.io/version":"1.0"},"status":"old"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath,
			[]byte("labels:\n  app.kubernetes.io/version: \"1.0\"\nstatus: old\n"), 0o600))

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
		testastic.True(t, mtJSON.failed)
		testastic.NotContains(t, mtJSON.message, "app.kubernetes.io/version")
		testastic.Contains(t, mtJSON.message, "new")

		testastic.True(t, mtYAML.failed)
		testastic.NotContains(t, mtYAML.message, "app.kubernetes.io/version")
		testastic.Contains(t, mtYAML.message, "new")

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

		testastic.RequireNoError(t, os.WriteFile(jsonPath,
			[]byte(`{"labels":{"app.version":"1.0","version":"a"}}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath,
			[]byte("labels:\n  app.version: \"1.0\"\n  version: a\n"), 0o600))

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
		testastic.True(t, mtJSON.failed)
		testastic.Contains(t, mtJSON.message, "app.version")
		testastic.True(t, mtYAML.failed)
		testastic.Contains(t, mtYAML.message, "app.version")
	})
}

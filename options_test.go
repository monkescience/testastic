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

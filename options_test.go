package testastic_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/monkescience/testastic"
)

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

		testastic.NoError(t, os.WriteFile(jsonPath, []byte(`{"v": 1}`), 0o600))
		testastic.NoError(t, os.WriteFile(yamlPath, []byte("v: 1\n"), 0o600))
		testastic.NoError(t, os.WriteFile(htmlPath, []byte("<p>a</p>"), 0o600))
		testastic.NoError(t, os.WriteFile(filePath, []byte("a\n"), 0o600))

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
		testastic.AssertFile(mtFile, filePath, "b\n", testastic.WithMessage("file context"))

		// then: each header contains its formatted message
		testastic.Contains(t, mtJSON.message, "AssertJSON ("+jsonPath+"): json case 1")
		testastic.Contains(t, mtYAML.message, "AssertYAML ("+yamlPath+"): yaml 100% literal")
		testastic.Contains(t, mtHTML.message, "AssertHTML ("+htmlPath+"): html case 2")
		testastic.NotContains(t, mtHTML.message, "overwritten")
		testastic.Contains(t, mtFile.message, "AssertFile ("+filePath+"): file context")
	})

	t.Run("empty message omits suffix in document assertion header", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and an empty WithMessage option
		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.NoError(t, os.WriteFile(path, []byte(`{"v": 1}`), 0o600))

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

		testastic.NoError(t, os.WriteFile(jsonPath, []byte(`{"a": 1}`), 0o600))
		testastic.NoError(t, os.WriteFile(yamlPath, []byte("a: 1\n"), 0o600))
		testastic.NoError(t, os.WriteFile(htmlPath, []byte("<p>ok</p>"), 0o600))
		testastic.NoError(t, os.WriteFile(filePath, []byte("ok\n"), 0o600))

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
}

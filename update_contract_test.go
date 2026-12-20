package testastic_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/monkescience/testastic"
)

type updateContractPrefixMatcher struct {
	prefix string
}

func (m updateContractPrefixMatcher) Match(actual any) bool {
	s, ok := actual.(string)

	return ok && strings.HasPrefix(s, m.prefix)
}

func (m updateContractPrefixMatcher) String() string {
	return "prefix(" + m.prefix + ")"
}

func writeContractExpectedFile(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("failed to write expected file: %v", err)
	}

	return path
}

func TestUpdateContract_WholeValueFailingMatcher(t *testing.T) {
	t.Parallel()

	customOpt := testastic.WithMatcher("orderCode", func(string) (testastic.Matcher, error) {
		return updateContractPrefixMatcher{prefix: "ORD-"}, nil
	})

	t.Run("AssertJSON replaces failing whole-value matcher while preserving passing and ignore", func(t *testing.T) {
		t.Parallel()

		// given: a JSON golden file with failing, passing, custom, and ignore matchers
		expectedFile := writeContractExpectedFile(t, "whole.json",
			`{"failing":"{{anyUUID}}","badCustom":"{{orderCode}}",`+
				`"passing":"{{anyUUID}}","custom":"{{orderCode}}","ignored":"{{ignore}}"}`,
		)
		actual := `{"failing":12345,"badCustom":"NOPE-1",` +
			`"passing":"550e8400-e29b-41d4-a716-446655440000","custom":"ORD-100","ignored":{"nested":true}}`
		mt := &mockT{}

		// when: updating the expected JSON file
		testastic.AssertJSON(mt, expectedFile, actual, customOpt, testastic.Update())

		// then: failing matchers are replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			`"failing": 12345`,
			`"badCustom": "NOPE-1"`,
			`"passing": "{{anyUUID}}"`,
			`"custom": "{{orderCode}}"`,
			`"ignored": "{{ignore}}"`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated JSON to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, actual, customOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertYAML replaces failing whole-value matcher while preserving passing and ignore", func(t *testing.T) {
		t.Parallel()

		// given: a YAML golden file with failing, passing, custom, and ignore matchers
		expectedFile := writeContractExpectedFile(t, "whole.yaml",
			"failing: {{anyUUID}}\nbadCustom: {{orderCode}}\npassing: {{anyUUID}}\ncustom: {{orderCode}}\nignored: {{ignore}}\n",
		)
		actual := "failing: 12345\nbadCustom: NOPE-1\n" +
			"passing: 550e8400-e29b-41d4-a716-446655440000\ncustom: ORD-100\nignored:\n  nested: true\n"
		mt := &mockT{}

		// when: updating the expected YAML file
		testastic.AssertYAML(mt, expectedFile, actual, customOpt, testastic.Update())

		// then: failing matchers are replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			"failing: 12345",
			"badCustom: NOPE-1",
			"passing: {{anyUUID}}",
			"custom: {{orderCode}}",
			"ignored: {{ignore}}",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated YAML to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertYAML(verify, expectedFile, actual, customOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertHTML replaces failing whole-value matchers while preserving passing and ignore", func(t *testing.T) {
		t.Parallel()

		// given: an HTML golden file with failing, passing, custom, and ignore matchers in text, attributes, and comments
		expectedFile := writeContractExpectedFile(t, "whole.html",
			`<div data-bad="{{anyUUID}}" data-bad-custom="{{orderCode}}" data-ok="{{orderCode}}" data-skip="{{ignore}}">`+
				`<!-- {{anyUUID}} -->`+
				`<p>{{anyUUID}}</p>`+
				`<span>{{anyUUID}}</span>`+
				`<em>{{ignore}}</em>`+
				`</div>`,
		)
		actual := `<div data-bad="12345" data-bad-custom="NOPE-1" data-ok="ORD-100" data-skip="whatever">` +
			`<!-- 12345 -->` +
			`<p>12345</p>` +
			`<span>550e8400-e29b-41d4-a716-446655440000</span>` +
			`<em><b>ignored</b></em>` +
			`</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, customOpt, testastic.Update())

		// then: failing matchers are replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			`data-bad="12345"`,
			`data-bad-custom="NOPE-1"`,
			`data-ok="{{orderCode}}"`,
			`data-skip="{{ignore}}"`,
			`<!-- 12345 -->`,
			`<p>12345</p>`,
			`<span>{{anyUUID}}</span>`,
			`<em>{{ignore}}</em>`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, customOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertFile replaces failing whole-line matcher while preserving passing and ignore", func(t *testing.T) {
		t.Parallel()

		// given: a text golden file with failing, passing, custom, and ignore lines
		expectedFile := writeContractExpectedFile(t, "whole.txt",
			"{{anyUUID}}\n{{orderCode}}\n{{anyUUID}}\n{{orderCode}}\n{{ignore}}\n",
		)
		actual := "12345\nNOPE-1\n550e8400-e29b-41d4-a716-446655440000\nORD-100\nanything-goes\n"
		mt := &mockT{}

		// when: updating the expected text file
		testastic.AssertFile(mt, expectedFile, actual, customOpt, testastic.Update())

		// then: failing lines are replaced, passing and ignore lines remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		want := "12345\nNOPE-1\n{{anyUUID}}\n{{orderCode}}\n{{ignore}}\n"
		if string(content) != want {
			t.Errorf("got content %q, want %q", string(content), want)
		}

		verify := &mockT{}
		testastic.AssertFile(verify, expectedFile, actual, customOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})
}

func TestUpdateContract_RootFailingMatcher(t *testing.T) {
	t.Parallel()

	t.Run("AssertJSON replaces failing root matcher", func(t *testing.T) {
		t.Parallel()

		// given: a JSON golden file whose root value is a matcher that rejects the actual value
		expectedFile := writeContractExpectedFile(t, "root.json", `"{{anyUUID}}"`)
		actual := `12345`
		mt := &mockT{}

		// when: updating the expected JSON file
		testastic.AssertJSON(mt, expectedFile, actual, testastic.Update())

		// then: the root matcher is replaced with the actual value and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		if string(content) != "12345\n" {
			t.Errorf("got content %q, want %q", string(content), "12345\n")
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertYAML replaces failing root matcher", func(t *testing.T) {
		t.Parallel()

		// given: a YAML golden file whose root document is a matcher that rejects the actual value
		expectedFile := writeContractExpectedFile(t, "root.yaml", "{{anyUUID}}\n")
		actual := "12345\n"
		mt := &mockT{}

		// when: updating the expected YAML file
		testastic.AssertYAML(mt, expectedFile, actual, testastic.Update())

		// then: the root matcher is replaced with the actual value and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		if string(content) != "12345\n" {
			t.Errorf("got content %q, want %q", string(content), "12345\n")
		}

		verify := &mockT{}
		testastic.AssertYAML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertYAML replaces failing root matcher in multi-document stream", func(t *testing.T) {
		t.Parallel()

		// given: a YAML stream with a failing root matcher in the first document and passing/ignore matchers in the second
		expectedFile := writeContractExpectedFile(t, "stream-root.yaml",
			"{{anyUUID}}\n---\nid: {{anyUUID}}\nskip: {{ignore}}\n",
		)
		actual := "12345\n---\nid: 550e8400-e29b-41d4-a716-446655440000\nskip: updated\n"
		mt := &mockT{}

		// when: updating the expected YAML stream
		testastic.AssertYAML(mt, expectedFile, actual, testastic.Update())

		// then: the failing root matcher is replaced while the second document preserves passing and ignore matchers
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		want := "12345\n---\nid: {{anyUUID}}\nskip: {{ignore}}\n"

		if got != want {
			t.Errorf("got content %q, want %q", got, want)
		}

		verify := &mockT{}
		testastic.AssertYAML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertFile replaces failing root matcher", func(t *testing.T) {
		t.Parallel()

		// given: a single-line text golden file containing only a failing matcher
		expectedFile := writeContractExpectedFile(t, "root.txt", "{{anyUUID}}\n")
		actual := "12345\n"
		mt := &mockT{}

		// when: updating the expected text file
		testastic.AssertFile(mt, expectedFile, actual, testastic.Update())

		// then: the root matcher is replaced with the actual value and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		if string(content) != "12345\n" {
			t.Errorf("got content %q, want %q", string(content), "12345\n")
		}

		verify := &mockT{}
		testastic.AssertFile(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})
}

func TestUpdateContract_UnorderedFailingMatcher(t *testing.T) {
	t.Parallel()

	t.Run("AssertJSON replaces failing matcher in unordered array", func(t *testing.T) {
		t.Parallel()

		// given: an unordered JSON array containing a failing matcher, a passing matcher, and a literal
		expectedFile := writeContractExpectedFile(t, "unordered.json",
			`{"items":["{{anyUUID}}","{{anyInt}}","keep"]}`,
		)
		actual := `{"items":["keep","not-a-uuid",42]}`
		mt := &mockT{}

		// when: updating with IgnoreArrayOrderAt enabled
		testastic.AssertJSON(mt, expectedFile, actual, testastic.IgnoreArrayOrderAt("$.items"), testastic.Update())

		// then: the failing matcher is replaced, the passing matcher is preserved, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		if !strings.Contains(got, `"not-a-uuid"`) || !strings.Contains(got, `"{{anyInt}}"`) {
			t.Errorf("expected replaced value and preserved matcher, got:\n%s", got)
		}

		if strings.Contains(got, "{{anyUUID}}") {
			t.Errorf("expected failing matcher to be removed, got:\n%s", got)
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, actual, testastic.IgnoreArrayOrderAt("$.items"))

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertYAML replaces failing matcher in unordered array", func(t *testing.T) {
		t.Parallel()

		// given: an unordered YAML sequence containing a failing matcher, a passing matcher, and a literal
		expectedFile := writeContractExpectedFile(t, "unordered.yaml",
			"items:\n  - {{anyUUID}}\n  - {{anyInt}}\n  - keep\n",
		)
		actual := "items:\n  - keep\n  - not-a-uuid\n  - 42\n"
		mt := &mockT{}

		// when: updating with IgnoreArrayOrderAt enabled
		testastic.AssertYAML(mt, expectedFile, actual, testastic.IgnoreArrayOrderAt("$.items"), testastic.Update())

		// then: the failing matcher is replaced, the passing matcher is preserved, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		if !strings.Contains(got, "not-a-uuid") || !strings.Contains(got, "{{anyInt}}") {
			t.Errorf("expected replaced value and preserved matcher, got:\n%s", got)
		}

		if strings.Contains(got, "{{anyUUID}}") {
			t.Errorf("expected failing matcher to be removed, got:\n%s", got)
		}

		verify := &mockT{}
		testastic.AssertYAML(verify, expectedFile, actual, testastic.IgnoreArrayOrderAt("$.items"))

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertHTML replaces failing matcher in unordered children", func(t *testing.T) {
		t.Parallel()

		// given: unordered HTML children containing a failing matcher, a passing matcher, and a literal
		expectedFile := writeContractExpectedFile(t, "unordered.html",
			`<ul><li>{{anyUUID}}</li><li>{{anyInt}}</li><li>keep</li></ul>`,
		)
		actual := `<ul><li>keep</li><li>not-a-uuid</li><li>42</li></ul>`
		mt := &mockT{}

		// when: updating with IgnoreChildOrder enabled
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreChildOrder(), testastic.Update())

		// then: the failing matcher is replaced, the passing matcher is preserved, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		if !strings.Contains(got, `<li>not-a-uuid</li>`) || !strings.Contains(got, `<li>{{anyInt}}</li>`) {
			t.Errorf("expected replaced value and preserved matcher, got:\n%s", got)
		}

		if strings.Contains(got, "{{anyUUID}}") {
			t.Errorf("expected failing matcher to be removed, got:\n%s", got)
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, testastic.IgnoreChildOrder())

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})
}

func TestUpdateContract_EmbeddedFailingMatcherAndCustomDelimiters(t *testing.T) {
	t.Parallel()

	delimOpt := testastic.WithDelimiters("[[", "]]")

	t.Run("AssertJSON replaces failing embedded matcher and keeps custom delimiters", func(t *testing.T) {
		t.Parallel()

		// given: a JSON golden file with custom delimiters, a failing embedded matcher, and a passing embedded matcher
		expectedFile := writeContractExpectedFile(t, "embedded.json",
			`{"bad":"id-[[anyUUID]]","ok":"id-[[anyInt]]","skip":"[[ignore]]"}`,
		)
		actual := `{"bad":"id-12345","ok":"id-99","skip":"changed"}`
		mt := &mockT{}

		// when: updating with custom delimiters enabled
		testastic.AssertJSON(mt, expectedFile, actual, delimOpt, testastic.Update())

		// then: the failing embedded matcher is replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			`"bad": "id-12345"`,
			`"ok": "id-[[anyInt]]"`,
			`"skip": "[[ignore]]"`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated JSON to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, actual, delimOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertYAML replaces failing embedded matcher and keeps custom delimiters", func(t *testing.T) {
		t.Parallel()

		// given: a YAML golden file with custom delimiters, a failing embedded matcher, and a passing embedded matcher
		expectedFile := writeContractExpectedFile(t, "embedded.yaml",
			"bad: id-[[anyUUID]]\nok: id-[[anyInt]]\nskip: [[ignore]]\n",
		)
		actual := "bad: id-12345\nok: id-99\nskip: changed\n"
		mt := &mockT{}

		// when: updating with custom delimiters enabled
		testastic.AssertYAML(mt, expectedFile, actual, delimOpt, testastic.Update())

		// then: the failing embedded matcher is replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			"bad: id-12345",
			"ok: id-[[anyInt]]",
			"skip: [[ignore]]",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated YAML to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertYAML(verify, expectedFile, actual, delimOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertHTML replaces failing embedded matcher and keeps custom delimiters", func(t *testing.T) {
		t.Parallel()

		// given: an HTML golden file with custom delimiters and failing and passing embedded matchers
		expectedFile := writeContractExpectedFile(t, "embedded.html",
			`<div data-bad="id-[[anyUUID]]" data-ok="id-[[anyInt]]"><p>id-[[anyUUID]]</p><span>[[ignore]]</span></div>`,
		)
		actual := `<div data-bad="id-12345" data-ok="id-99"><p>id-12345</p><span>changed</span></div>`
		mt := &mockT{}

		// when: updating with custom delimiters enabled
		testastic.AssertHTML(mt, expectedFile, actual, delimOpt, testastic.Update())

		// then: failing embedded matchers are replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		got := string(content)
		for _, want := range []string{
			`data-bad="id-12345"`,
			`data-ok="id-[[anyInt]]"`,
			`<p>id-12345</p>`,
			`<span>[[ignore]]</span>`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", want, got)
			}
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, delimOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})

	t.Run("AssertFile replaces failing embedded matcher and keeps custom delimiters", func(t *testing.T) {
		t.Parallel()

		// given: a text golden file with custom delimiters and failing and passing embedded matchers
		expectedFile := writeContractExpectedFile(t, "embedded.txt",
			"bad: id-[[anyUUID]]\nok: id-[[anyInt]]\nskip: [[ignore]]\n",
		)
		actual := "bad: id-12345\nok: id-99\nskip: changed\n"
		mt := &mockT{}

		// when: updating with custom delimiters enabled
		testastic.AssertFile(mt, expectedFile, actual, delimOpt, testastic.Update())

		// then: the failing embedded matcher is replaced, passing and ignore matchers remain, and follow-up passes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated expected file: %v", err)
		}

		want := "bad: id-12345\nok: id-[[anyInt]]\nskip: [[ignore]]\n"
		if string(content) != want {
			t.Errorf("got content %q, want %q", string(content), want)
		}

		verify := &mockT{}
		testastic.AssertFile(verify, expectedFile, actual, delimOpt)

		if verify.failed {
			t.Errorf("follow-up failed: %s", verify.message)
		}
	})
}

func TestUpdateContract_GoldenFilePermissions(t *testing.T) {
	t.Parallel()

	t.Run("AssertJSON with Update preserves existing 0644 mode", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("POSIX file permissions are not enforced on Windows")
		}

		// given: an existing JSON golden file with mode 0644
		expectedFile := filepath.Join(t.TempDir(), "golden.json")

		err := os.WriteFile(expectedFile, []byte(`{"name":"Old"}`), 0o644)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		err = os.Chmod(expectedFile, 0o644)
		if err != nil {
			t.Fatalf("failed to chmod expected file: %v", err)
		}

		mt := &mockT{}

		// when: updating the golden file via AssertJSON with Update
		testastic.AssertJSON(mt, expectedFile, `{"name":"New"}`, testastic.Update())

		// then: the update succeeds, content is refreshed, and mode 0644 is preserved
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		info, statErr := os.Lstat(expectedFile)
		if statErr != nil {
			t.Fatalf("failed to stat updated golden file: %v", statErr)
		}

		if got := info.Mode().Perm(); got != 0o644 {
			t.Errorf("got golden file mode %#o, want %#o", got, 0o644)
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, `{"name":"New"}`)

		if verify.failed {
			t.Errorf("follow-up assertion failed: %s", verify.message)
		}
	})

	t.Run("AssertJSON with Update creates missing golden file with mode 0644", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("POSIX file permissions are not enforced on Windows")
		}

		// given: a path for a golden file that does not yet exist
		expectedFile := filepath.Join(t.TempDir(), "new-golden.json")
		mt := &mockT{}

		// when: creating the golden file via AssertJSON with Update
		testastic.AssertJSON(mt, expectedFile, `{"name":"Alice"}`, testastic.Update())

		// then: the golden file is created with mode 0644 and passes follow-up assertion
		if mt.failed {
			t.Fatalf("create failed: %s", mt.message)
		}

		info, statErr := os.Lstat(expectedFile)
		if statErr != nil {
			t.Fatalf("failed to stat created golden file: %v", statErr)
		}

		if got := info.Mode().Perm(); got != 0o644 {
			t.Errorf("got golden file mode %#o, want %#o", got, 0o644)
		}

		verify := &mockT{}
		testastic.AssertJSON(verify, expectedFile, `{"name":"Alice"}`)

		if verify.failed {
			t.Errorf("follow-up assertion failed: %s", verify.message)
		}
	})
}

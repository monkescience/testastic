package testastic_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/monkescience/testastic"
	"golang.org/x/net/html"
)

type htmlStringer string

func (s htmlStringer) String() string {
	return string(s)
}

type architectureHTMLExactMatcher struct {
	want  string
	calls *atomic.Int32
}

func (m architectureHTMLExactMatcher) Match(actual any) bool {
	m.calls.Add(1)

	value, ok := actual.(string)

	return ok && value == m.want
}

func (m architectureHTMLExactMatcher) String() string {
	return "{{architectureHTMLExact " + m.want + "}}"
}

func TestAssertHTML(t *testing.T) {
	t.Parallel()

	t.Run("exact match", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with exact content
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/exact_match.html",
			`<div class="card"><span>Hello</span></div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure, got: %s", mt.message)
		}
	})

	t.Run("exact match full document", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a full HTML document
		mt := &mockT{}
		actual := `<!DOCTYPE html><html><head><title>Test</title></head>` +
			`<body><p>Hello</p></body></html>`

		// when: asserting with matching full document
		testastic.AssertHTML(mt, "testdata/html/full_document.html", actual)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure, got: %s", mt.message)
		}
	})

	t.Run("with anyString matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with anyString matcher in text content
		mt := &mockT{}

		// when: asserting with any string in the span
		testastic.AssertHTML(mt, "testdata/html/with_anystring.html",
			`<div class="card"><span>Hello World</span></div>`)

		// then: the test passes (matcher accepts any string)
		if mt.failed {
			t.Errorf("expected no failure with anyString matcher, got: %s", mt.message)
		}
	})

	t.Run("with regex matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with regex matcher
		mt := &mockT{}

		// when: asserting with a value matching the regex
		testastic.AssertHTML(mt, "testdata/html/with_regex.html",
			`<div><span>user-123</span></div>`)

		// then: the test passes (regex matches)
		if mt.failed {
			t.Errorf("expected no failure with regex matcher, got: %s", mt.message)
		}
	})

	t.Run("with regex matcher fails", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with regex matcher
		mt := &mockT{}

		// when: asserting with a value not matching the regex
		testastic.AssertHTML(mt, "testdata/html/with_regex_fails.html",
			`<div><span>invalid-format</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure with non-matching regex")
		}
	})

	t.Run("with ignore matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with ignore matcher
		mt := &mockT{}
		actual := `<div><span class="timestamp">2024-01-01 12:00:00</span>` +
			`<span>Content</span></div>`

		// when: asserting with any value in the ignored span
		testastic.AssertHTML(mt, "testdata/html/with_ignore.html", actual)

		// then: the test passes (ignored content is not compared)
		if mt.failed {
			t.Errorf("expected no failure with ignore matcher, got: %s", mt.message)
		}
	})

	t.Run("matcher in attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with matcher in an attribute
		mt := &mockT{}

		// when: asserting with any string in the attribute
		testastic.AssertHTML(mt, "testdata/html/matcher_in_attribute.html",
			`<div data-id="abc-123"><span>Content</span></div>`)

		// then: the test passes (matcher accepts any string)
		if mt.failed {
			t.Errorf("expected no failure with matcher in attribute, got: %s", mt.message)
		}
	})

	t.Run("missing element", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with two span elements
		mt := &mockT{}

		// when: asserting with HTML missing the second span
		testastic.AssertHTML(mt, "testdata/html/missing_element.html",
			`<div><span>First</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for missing element")
		}
	})

	t.Run("extra element", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with one span element
		mt := &mockT{}

		// when: asserting with HTML containing an extra span
		testastic.AssertHTML(mt, "testdata/html/extra_element.html",
			`<div><span>First</span><span>Second</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for extra element")
		}
	})

	t.Run("wrong tag", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a span element
		mt := &mockT{}

		// when: asserting with HTML using a different tag
		testastic.AssertHTML(mt, "testdata/html/wrong_tag.html",
			`<div><p>Content</p></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for wrong tag")
		}
	})

	t.Run("wrong attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a specific class attribute
		mt := &mockT{}

		// when: asserting with HTML using a different class value
		testastic.AssertHTML(mt, "testdata/html/wrong_attribute.html",
			`<div class="box"><span>Content</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for wrong attribute value")
		}
	})

	t.Run("missing attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with class and id attributes
		mt := &mockT{}

		// when: asserting with HTML missing the id attribute
		testastic.AssertHTML(mt, "testdata/html/missing_attribute.html",
			`<div class="card"><span>Content</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for missing attribute")
		}
	})

	t.Run("extra attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with only class attribute
		mt := &mockT{}

		// when: asserting with HTML containing an extra id attribute
		testastic.AssertHTML(mt, "testdata/html/extra_attribute.html",
			`<div class="card" id="extra"><span>Content</span></div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure for extra attribute")
		}
	})

	t.Run("whitespace normalization", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with normalized whitespace
		mt := &mockT{}

		// when: asserting with HTML containing extra whitespace
		testastic.AssertHTML(mt, "testdata/html/whitespace.html",
			`<div><span>Hello   World</span></div>`)

		// then: the test passes (whitespace is normalized by default)
		if mt.failed {
			t.Errorf("expected whitespace to be normalized, got: %s", mt.message)
		}
	})

	t.Run("preserve whitespace", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with specific whitespace
		mt := &mockT{}
		actual := `<div><span>Hello   World</span></div>`

		// when: asserting with PreserveWhitespace option
		testastic.AssertHTML(mt, "testdata/html/whitespace_preserve.html", actual,
			testastic.PreserveWhitespace())

		// then: the test fails (whitespace differences are detected)
		if !mt.failed {
			t.Error("expected failure with PreserveWhitespace option")
		}
	})

	t.Run("preserve whitespace-only text nodes", func(t *testing.T) {
		t.Parallel()

		// given: expected inline elements separated by a whitespace-only text node
		expectedFile := writeHTMLExpected(t, `<div><span>a</span> <span>b</span></div>`)
		mt := &mockT{}

		// when: actual HTML omits the separating whitespace
		testastic.AssertHTML(mt, expectedFile, `<div><span>a</span><span>b</span></div>`,
			testastic.PreserveWhitespace())

		// then: preserving whitespace reports the missing text node
		if !mt.failed {
			t.Error("expected a missing inline space to fail when whitespace is preserved")
		}
	})

	t.Run("ignore comments", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a comment
		mt := &mockT{}
		actual := `<div><!-- different comment --><span>Content</span></div>`

		// when: asserting with IgnoreHTMLComments option
		testastic.AssertHTML(mt, "testdata/html/with_comment.html", actual,
			testastic.IgnoreHTMLComments())

		// then: the test passes (comments are ignored)
		if mt.failed {
			t.Errorf("expected comments to be ignored, got: %s", mt.message)
		}
	})

	t.Run("failure diff omits ignored comments", func(t *testing.T) {
		t.Parallel()

		// given: differing comments alongside a real paragraph difference
		expectedFile := writeHTMLExpected(t,
			`<div><!-- ignored-expected-comment --><p>old</p></div>`,
		)
		mt := &mockT{}

		// when: comparing with comments ignored
		testastic.AssertHTML(mt, expectedFile,
			`<div><!-- ignored-actual-comment --><p>new</p></div>`,
			testastic.IgnoreHTMLComments(),
		)

		// then: the diff contains only the real paragraph difference
		if !mt.failed {
			t.Fatal("expected the paragraph difference to fail")
		}

		if strings.Contains(mt.message, "ignored-expected-comment") ||
			strings.Contains(mt.message, "ignored-actual-comment") {
			t.Errorf("expected ignored comments to be absent from the diff, got: %s", mt.message)
		}

		if !strings.Contains(mt.message, "<p>old</p>") || !strings.Contains(mt.message, "<p>new</p>") {
			t.Errorf("expected the paragraph difference to remain in the diff, got: %s", mt.message)
		}
	})

	t.Run("failure diff omits removed formatted comment", func(t *testing.T) {
		t.Parallel()

		// given: indented expected HTML with a comment absent from actual HTML
		expectedFile := writeHTMLExpected(t,
			"<div>\n  <!-- ignored-expected-comment -->\n  <p>old</p>\n</div>",
		)

		// when: another semantic difference makes the assertion fail
		mt := &mockT{}
		testastic.AssertHTML(mt, expectedFile, "<div>\n  <p>new</p>\n</div>",
			testastic.IgnoreHTMLComments(),
		)

		// then: neither the comment nor its split indentation appears in the diff
		if !mt.failed {
			t.Fatal("expected the paragraph difference to fail")
		}

		if strings.Contains(mt.message, "ignored-expected-comment") || strings.Contains(mt.message, "\n- \n") {
			t.Errorf("expected the removed comment to be absent from the diff, got: %s", mt.message)
		}

		if !strings.Contains(mt.message, "<p>old</p>") || !strings.Contains(mt.message, "<p>new</p>") {
			t.Errorf("expected the paragraph difference to remain in the diff, got: %s", mt.message)
		}
	})

	t.Run("ignore elements", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a script element
		mt := &mockT{}
		actual := `<div><script>console.log('different')</script><span>Content</span></div>`

		// when: asserting with IgnoreElements option for script
		testastic.AssertHTML(mt, "testdata/html/with_script.html", actual,
			testastic.IgnoreElements("script"))

		// then: the test passes (script element is ignored)
		if mt.failed {
			t.Errorf("expected script element to be ignored, got: %s", mt.message)
		}
	})

	t.Run("ignore attributes", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with class and data-testid attributes
		mt := &mockT{}
		actual := `<div class="box" data-testid="different"><span>Content</span></div>`

		// when: asserting with IgnoreAttributes option
		testastic.AssertHTML(mt, "testdata/html/ignore_attributes.html", actual,
			testastic.IgnoreAttributes("class", "data-testid"))

		// then: the test passes (specified attributes are ignored)
		if mt.failed {
			t.Errorf("expected attributes to be ignored, got: %s", mt.message)
		}
	})

	t.Run("ignore child order", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with ordered children
		expectedFile := filepath.Join(t.TempDir(), "ignore-child-order.html")

		err := os.WriteFile(expectedFile, []byte("<ul><li>first</li><li>second</li></ul>"), 0o644)
		if err != nil {
			t.Fatalf("write expected file: %v", err)
		}

		mt := &mockT{}
		actual := `<ul><li>second</li><li>first</li></ul>`

		// when: asserting with IgnoreChildOrder
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreChildOrder())

		// then: the children are compared without order sensitivity
		if mt.failed {
			t.Errorf("expected child order to be ignored, got: %s", mt.message)
		}
	})

	t.Run("ignore child order at", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with one ordered and one unordered list
		expectedFile := filepath.Join(t.TempDir(), "ignore-child-order-at.html")

		err := os.WriteFile(expectedFile, []byte(
			"<div><ol><li>one</li><li>two</li></ol><ul><li>a</li><li>b</li></ul></div>",
		), 0o644)
		if err != nil {
			t.Fatalf("write expected file: %v", err)
		}

		mt := &mockT{}
		actual := `<div><ol><li>one</li><li>two</li></ol><ul><li>b</li><li>a</li></ul></div>`

		// when: asserting with IgnoreChildOrderAt for the ul path
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreChildOrderAt("html > body > div > ul"))

		// then: only the targeted subtree ignores child order
		if mt.failed {
			t.Errorf("expected child order to be ignored at the targeted path, got: %s", mt.message)
		}
	})

	t.Run("ignore attribute at", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with an attribute that changes at one path
		expectedFile := filepath.Join(t.TempDir(), "ignore-attribute-at.html")

		err := os.WriteFile(expectedFile, []byte(`<div data-id="expected"><span>Content</span></div>`), 0o644)
		if err != nil {
			t.Fatalf("write expected file: %v", err)
		}

		mt := &mockT{}
		actual := `<div data-id="actual"><span>Content</span></div>`

		// when: asserting with IgnoreAttributeAt for the data-id attribute
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreAttributeAt("html > body > div@data-id"))

		// then: the targeted attribute is ignored
		if mt.failed {
			t.Errorf("expected attribute to be ignored at the targeted path, got: %s", mt.message)
		}
	})

	t.Run("ignore element by path", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a subtree that should be ignored
		expectedFile := filepath.Join(t.TempDir(), "ignore-element-path.html")

		err := os.WriteFile(expectedFile, []byte(`<div><span>expected</span><p>stable</p></div>`), 0o600)
		if err != nil {
			t.Fatalf("write expected file: %v", err)
		}

		mt := &mockT{}
		actual := `<div><span>actual</span><p>stable</p></div>`

		// when: asserting with IgnoreElementAt for the span path
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreElementAt("html > body > div > span"))

		// then: the targeted subtree is excluded from comparison
		if mt.failed {
			t.Errorf("expected ignored HTML element path to be skipped, got: %s", mt.message)
		}
	})

	t.Run("create expected file", func(t *testing.T) {
		t.Parallel()

		// given: a non-existent expected file path
		dir := t.TempDir()
		expectedFile := filepath.Join(dir, "new-expected.html")

		mt := &mockT{}
		actual := `<div class="card"><span>Content</span></div>`

		// when: asserting with HTMLUpdate option
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the test passes and the file is created
		if mt.failed {
			t.Errorf("expected no failure when creating file, got: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("expected file was not created: %v", err)
		}

		if !strings.Contains(string(content), "card") {
			t.Errorf("expected file content incorrect: %s", content)
		}
	})

	t.Run("create expected file in nested directory", func(t *testing.T) {
		t.Parallel()

		// given: a non-existent expected file path in nested directories
		dir := t.TempDir()
		expectedFile := filepath.Join(dir, "nested", "path", "new-expected.html")

		mt := &mockT{}
		actual := `<div class="card"><span>Content</span></div>`

		// when: asserting with update option
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the test passes and the nested file is created
		if mt.failed {
			t.Errorf("expected no failure when creating nested file, got: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("expected nested file was not created: %v", err)
		}

		if !strings.Contains(string(content), "card") {
			t.Errorf("expected file content incorrect: %s", content)
		}
	})

	t.Run("byte slice input", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and actual as []byte
		mt := &mockT{}

		// when: asserting with []byte input
		testastic.AssertHTML(mt, "testdata/html/bytes.html",
			[]byte(`<div><span>Hello</span></div>`))

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with []byte input, got: %s", mt.message)
		}
	})

	t.Run("reader input", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and actual as io.Reader
		mt := &mockT{}

		// when: asserting with io.Reader input
		testastic.AssertHTML(mt, "testdata/html/bytes_reader.html",
			strings.NewReader(`<article><span>Hello Reader</span></article>`))

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with io.Reader input, got: %s", mt.message)
		}
	})

	t.Run("stringer input", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and actual as fmt.Stringer
		mt := &mockT{}
		actual := htmlStringer(`<div><span>Hello</span></div>`)

		// when: asserting with fmt.Stringer input
		testastic.AssertHTML(mt, "testdata/html/bytes.html", actual)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with fmt.Stringer input, got: %s", mt.message)
		}
	})

	t.Run("nested elements", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with nested elements
		mt := &mockT{}

		// when: asserting with matching nested structure
		testastic.AssertHTML(mt, "testdata/html/nested.html",
			`<div><ul><li>Item 1</li><li>Item 2</li></ul></div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with nested elements, got: %s", mt.message)
		}
	})

	t.Run("void elements", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with void elements
		mt := &mockT{}

		// when: asserting with matching void elements
		testastic.AssertHTML(mt, "testdata/html/void_elements.html",
			`<div><img src="test.jpg"><br><input type="text"></div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with void elements, got: %s", mt.message)
		}
	})

	t.Run("embedded matcher in attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded matcher in attribute
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_matcher_attr.html",
			`<div style="border-left: 6px solid #ff0000;">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded matcher, got: %s", mt.message)
		}
	})

	t.Run("embedded regex in attribute", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded regex in attribute
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_regex_attr.html",
			`<div style="border-left: 6px solid #ff0000;">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded regex, got: %s", mt.message)
		}
	})

	t.Run("embedded matcher mismatch", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded regex that won't match
		mt := &mockT{}

		// when: asserting with non-matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_regex_attr_mismatch.html",
			`<div style="border-left: 6px solid red;">Content</div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure with non-matching embedded regex")
		}
	})

	t.Run("multiple embedded matchers", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with multiple embedded matchers
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/multiple_embedded.html",
			`<div data-info="user-john-id-12345">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with multiple embedded matchers, got: %s", mt.message)
		}
	})

	t.Run("embedded matcher in text content", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded matcher in text content
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_text.html",
			`<div>Hello World, your ID is 12345</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded matcher in text, got: %s", mt.message)
		}
	})

	t.Run("embedded anyInt", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded anyInt matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_anyint.html",
			`<div data-count="Total: 42 items">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded anyInt, got: %s", mt.message)
		}
	})

	t.Run("embedded anyFloat", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded anyFloat matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_anyfloat.html",
			`<div data-price="Price: $19.99">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded anyFloat, got: %s", mt.message)
		}
	})

	t.Run("embedded anyBool", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded anyBool matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_anybool.html",
			`<div data-state="enabled=true">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded anyBool, got: %s", mt.message)
		}
	})

	t.Run("embedded anyValue", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded anyValue matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_anyvalue.html",
			`<div data-info="key=anything-here-123">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded anyValue, got: %s", mt.message)
		}
	})

	t.Run("embedded ignore", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded ignore matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_ignore.html",
			`<div data-timestamp="created=2024-01-15T10:30:00Z">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded ignore, got: %s", mt.message)
		}
	})

	t.Run("embedded oneOf", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded oneOf matcher
		mt := &mockT{}

		// when: asserting with matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_oneof.html",
			`<div class="btn btn-secondary">Content</div>`)

		// then: the test passes
		if mt.failed {
			t.Errorf("expected no failure with embedded oneOf, got: %s", mt.message)
		}
	})

	t.Run("embedded oneOf mismatch", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with embedded oneOf matcher
		mt := &mockT{}

		// when: asserting with non-matching HTML
		testastic.AssertHTML(mt, "testdata/html/embedded_oneof_limited.html",
			`<div class="btn btn-danger">Content</div>`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected failure with non-matching oneOf value")
		}
	})

	t.Run("with message", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and mismatched actual HTML
		mt := &mockT{}

		// when: asserting with a custom message
		testastic.AssertHTML(mt, "testdata/html/wrong_tag.html", `<div><p>Content</p></div>`,
			testastic.WithMessage("custom html message"))

		// then: the failure includes the custom message
		if !mt.failed {
			t.Error("expected failure for wrong HTML tag")
		}

		if !strings.Contains(mt.message, "custom html message") {
			t.Errorf("expected custom message in failure, got: %s", mt.message)
		}
	})
}

func TestAssertHTML_StandaloneTypedMatchers(t *testing.T) {
	t.Parallel()

	// given: standalone typed matchers in text and attribute values
	expectedFile := filepath.Join(t.TempDir(), "standalone-typed-matchers.html")
	expected := `<div data-count="{{anyInt}}" data-price="{{anyFloat}}" data-enabled="{{anyBool}}">` +
		`<span>{{anyInt}}</span><strong>{{anyFloat}}</strong><em>{{anyBool}}</em></div>`

	err := os.WriteFile(expectedFile, []byte(expected), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}
	actual := `<div data-count="42" data-price="19.99" data-enabled="true">` +
		`<span>-7</span><strong>3.14</strong><em>false</em></div>`

	// when: asserting with matching HTML string values
	testastic.AssertHTML(mt, expectedFile, actual)

	// then: typed matchers treat HTML text and attributes as textual values
	if mt.failed {
		t.Errorf("expected standalone typed HTML matchers to pass, got: %s", mt.message)
	}
}

func TestAssertHTML_UpdateEscapesGeneratedHTML(t *testing.T) {
	t.Parallel()

	t.Run("create expected file roundtrips escaped content", func(t *testing.T) {
		t.Parallel()

		// given: HTML containing text and attribute values that require escaping
		expectedFile := filepath.Join(t.TempDir(), "created.html")
		actual := `<div title="a &quot; b">Tom &amp; Jerry &lt;friends&gt;</div>`

		mt := &mockT{}

		// when: creating the expected file in update mode
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		if mt.failed {
			t.Fatalf("expected create to pass, got: %s", mt.message)
		}

		verify := &mockT{}

		// then: the generated expected file remains valid and matches the same actual HTML
		testastic.AssertHTML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("expected generated HTML to roundtrip, got: %s", verify.message)
		}
	})

	t.Run("update expected file roundtrips escaped content", func(t *testing.T) {
		t.Parallel()

		// given: an existing expected file that will be updated
		expectedFile := filepath.Join(t.TempDir(), "updated.html")

		err := os.WriteFile(expectedFile, []byte(`<div title="old">old</div>`), 0o644)
		if err != nil {
			t.Fatalf("write expected file: %v", err)
		}

		actual := `<div title="a &quot; b">Tom &amp; Jerry &lt;friends&gt;</div>`
		mt := &mockT{}

		// when: updating the expected file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		if mt.failed {
			t.Fatalf("expected update to pass, got: %s", mt.message)
		}

		verify := &mockT{}

		// then: the updated expected file remains valid and matches the same actual HTML
		testastic.AssertHTML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("expected updated HTML to roundtrip, got: %s", verify.message)
		}
	})
}

func TestAssertHTML_UpdateDoesNotRenderIndentationNodes(t *testing.T) {
	t.Parallel()

	// given: indented actual HTML and a missing expected file
	expectedFile := filepath.Join(t.TempDir(), "created.html")
	actual := "<div>\n  <span>Content</span>\n</div>"

	// when: creating the expected file in update mode
	mt := &mockT{}
	testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

	if mt.failed {
		t.Fatalf("expected create to pass, got: %s", mt.message)
	}

	content, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("read expected file: %v", err)
	}

	// then: source indentation does not create blank lines in canonical output
	want := "<html>\n  <head></head>\n  <body>\n    <div>\n      <span>Content</span>\n" +
		"    </div>\n  </body>\n</html>"
	if string(content) != want {
		t.Errorf("generated HTML mismatch:\n%s", content)
	}
}

func TestAssertHTML_UnsupportedOptions(t *testing.T) {
	t.Parallel()

	t.Run("json options rejected", func(t *testing.T) {
		t.Parallel()

		// given: JSON/YAML-only options passed to AssertHTML
		mt := &mockT{}

		// when: asserting with unsupported options
		testastic.AssertHTML(mt, "testdata/html/exact_match_unsupported_options.html",
			`<section class="card"><span>Hello Unsupported</span></section>`, testastic.IgnoreArrayOrder())

		// then: the test fatals with a message listing the unsupported option
		if !mt.fatal {
			t.Error("expected fatal error for unsupported options")
		}

		expectedMsg := "testastic: unsupported options for AssertHTML: IgnoreArrayOrder"
		if mt.message != expectedMsg {
			t.Errorf("expected message %q, got: %q", expectedMsg, mt.message)
		}
	})

	t.Run("supported options accepted", func(t *testing.T) {
		t.Parallel()

		// given: supported options for AssertHTML
		mt := &mockT{}

		// when: asserting with IgnoreHTMLComments
		testastic.AssertHTML(mt, "testdata/html/exact_match_supported_options.html",
			`<div class="panel"><span>Hello Options</span></div>`, testastic.IgnoreHTMLComments())

		// then: the test passes without unsupported option error
		if mt.failed {
			t.Errorf("expected no failure, got: %s", mt.message)
		}
	})
}

func writeHTMLExpected(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "expected.html")

	err := os.WriteFile(path, []byte(content), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	return path
}

func TestAssertHTML_UnorderedChildrenHonorPathScopedIgnore(t *testing.T) {
	t.Parallel()

	// given: an expected document whose only child differs in a path-scoped attribute
	expectedFile := writeHTMLExpected(t, `<ul><li class="x">same</li></ul>`)

	mt := &mockT{}
	actual := `<ul><li class="y">same</li></ul>`

	// when: comparing with child order ignored and the class attribute ignored at its path
	testastic.AssertHTML(mt, expectedFile, actual,
		testastic.IgnoreChildOrder(),
		testastic.IgnoreAttributeAt("html > body > ul > li@class"),
	)

	// then: the path-scoped ignore applies even though child order is ignored
	if mt.failed {
		t.Errorf("expected path-scoped attribute ignore to apply under IgnoreChildOrder, got: %s", mt.message)
	}
}

func TestAssertHTML_TextMatcherRejectsNonTextNode(t *testing.T) {
	t.Parallel()

	// given: a text-position matcher and an actual element node in that position
	expectedFile := writeHTMLExpected(t, `<span>{{anyString}}</span>`)

	mt := &mockT{}

	// when: comparing against an element where text was expected
	testastic.AssertHTML(mt, expectedFile, `<span><b>x</b></span>`)

	// then: the structural mismatch is reported, not silently matched
	if !mt.failed {
		t.Error("expected a text-vs-element mismatch to fail")
	}
}

func TestAssertHTML_TemplateTextNormalizesWhitespace(t *testing.T) {
	t.Parallel()

	// given: a template with single spaces between literals and a matcher
	expectedFile := writeHTMLExpected(t, `<p>Total: {{anyInt}} items</p>`)

	mt := &mockT{}

	// when: the actual text has whitespace runs (as reformatted HTML produces)
	testastic.AssertHTML(mt, expectedFile, "<p>Total:    5\n   items</p>")

	// then: it matches, consistent with the literal-text whitespace policy
	if mt.failed {
		t.Errorf("expected template text to match after whitespace normalization, got: %s", mt.message)
	}
}

func TestAssertHTML_UnknownEmbeddedMatcherIsFatalAndActionable(t *testing.T) {
	t.Parallel()

	expectedFile := writeHTMLExpected(t, "<div>\n  <span id=\"id-{{definitelyNotARegisteredMatcher}}\"></span>\n</div>")

	mt := &mockT{}

	testastic.AssertHTML(mt, expectedFile, `<div><span id="id-value"></span></div>`)

	if !mt.fatal {
		t.Error("expected an unknown embedded matcher to be fatal")
	}

	for _, part := range []string{
		expectedFile,
		"line 2",
		"column 16",
		`expression "definitelyNotARegisteredMatcher"`,
		"WithMatcher",
	} {
		if !strings.Contains(mt.message, part) {
			t.Errorf("expected message %q to contain %q", mt.message, part)
		}
	}
}

func TestAssertHTML_InvalidEmbeddedMatcherIsFatalAndActionable(t *testing.T) {
	t.Parallel()

	expectedFile := writeHTMLExpected(t, "<div>\n  {{regex `[`}}\n</div>")

	mt := &mockT{}

	testastic.AssertHTML(mt, expectedFile, `<div>anything</div>`)

	if !mt.fatal {
		t.Error("expected an invalid embedded matcher to be fatal")
	}

	for _, part := range []string{expectedFile, "line 2", "column 3", `expression "regex ` + "`" + `[` + "`" + `"`} {
		if !strings.Contains(mt.message, part) {
			t.Errorf("expected message %q to contain %q", mt.message, part)
		}
	}
}

func TestAssertHTML_EmbeddedCustomMatcherUsesSemanticResultOnce(t *testing.T) {
	t.Parallel()

	// given: an expected HTML file using a scoped custom matcher in an attribute
	calls := &atomic.Int32{}
	matcherOpt := testastic.WithMatcher("architectureHTMLExact", func(arguments string) (testastic.Matcher, error) {
		return architectureHTMLExactMatcher{want: arguments, calls: calls}, nil
	})

	expectedFile := writeHTMLExpected(t, `<div id="id-{{architectureHTMLExact ORD-123}}"></div>`)

	// when: asserting against a non-matching and matching attribute value
	rejected := &mockT{}
	testastic.AssertHTML(rejected, expectedFile, `<div id="id-garbage"></div>`, matcherOpt)

	// then: rejection is non-fatal and invokes Match once
	if !rejected.failed || rejected.fatal {
		t.Errorf("expected a nonfatal semantic mismatch, got: %s", rejected.message)
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("Matcher.Match calls = %d, want 1", got)
	}

	calls.Store(0)

	// when: asserting against a matching attribute value
	accepted := &mockT{}
	testastic.AssertHTML(accepted, expectedFile, `<div id="id-ORD-123"></div>`, matcherOpt)

	// then: acceptance succeeds and invokes Match once
	if accepted.failed {
		t.Errorf("expected the semantic matcher to accept, got: %s", accepted.message)
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("Matcher.Match calls = %d, want 1", got)
	}
}

func TestAssertHTML_EmbeddedMatcherApprovedCorrections(t *testing.T) {
	t.Parallel()

	t.Run("empty capture follows matcher semantics", func(t *testing.T) {
		t.Parallel()

		expectedFile := writeHTMLExpected(t, `<p>pre{{anyString}}post</p>`)

		mt := &mockT{}

		testastic.AssertHTML(mt, expectedFile, `<p>prepost</p>`)

		if mt.failed {
			t.Errorf("expected empty anyString capture to match, got: %s", mt.message)
		}
	})

	t.Run("anchors apply to the captured value", func(t *testing.T) {
		t.Parallel()

		expectedFile := writeHTMLExpected(t, "<p>pre{{regex `^abc$`}}post</p>")

		mt := &mockT{}

		testastic.AssertHTML(mt, expectedFile, `<p>preabcpost</p>`)

		if mt.failed {
			t.Errorf("expected capture-relative anchors to match, got: %s", mt.message)
		}
	})

	t.Run("whitespace directive is fatal", func(t *testing.T) {
		t.Parallel()

		expectedFile := writeHTMLExpected(t, `<p>{{ }}</p>`)

		mt := &mockT{}

		testastic.AssertHTML(mt, expectedFile, `<p>{{ }}</p>`)

		if !mt.fatal {
			t.Errorf("expected whitespace-only directive to be fatal, got: %s", mt.message)
		}
	})

	t.Run("unclosed backtick directive is fatal", func(t *testing.T) {
		t.Parallel()

		expectedFile := writeHTMLExpected(t, "<p>{{regex `unterminated}}</p>")

		mt := &mockT{}

		testastic.AssertHTML(mt, expectedFile, `<p>anything</p>`)

		if !mt.fatal {
			t.Errorf("expected unclosed backtick directive to be fatal, got: %s", mt.message)
		}
	})
}

func TestAssertHTML_MatcherInsideCommentIsResolved(t *testing.T) {
	t.Parallel()

	// given: a matcher embedded in an HTML comment
	expectedFile := writeHTMLExpected(t, `<div><!-- build {{anyInt}} --></div>`)

	mt := &mockT{}

	// when: the actual comment carries a concrete value
	testastic.AssertHTML(mt, expectedFile, `<div><!-- build 42 --></div>`)

	// then: the matcher resolves and matches (no leaked internal placeholder)
	if mt.failed {
		t.Errorf("expected matcher inside comment to resolve and match, got: %s", mt.message)
	}

	if strings.Contains(mt.message, "TESTASTIC_HTML_MATCHER") {
		t.Errorf("internal placeholder leaked into output: %s", mt.message)
	}
}

func TestAssertHTML_LiteralMatcherPlaceholderDoesNotResolve(t *testing.T) {
	t.Parallel()

	// given: literal text matching the generated placeholder namespace
	expectedFile := writeHTMLExpected(t,
		`<div><p>__TESTASTIC_HTML_MATCHER_0__</p><span>{{anyString}}</span></div>`,
	)

	// when: the literal differs while the real matcher succeeds
	mt := &mockT{}
	testastic.AssertHTML(mt, expectedFile, `<div><p>anything</p><span>ok</span></div>`)

	// then: the literal placeholder-like value is not resolved as a matcher
	if !mt.failed {
		t.Error("expected a literal placeholder-like value to remain literal")
	}
}

func TestAssertHTML_EntityEncodedLiteralMatcherPlaceholderDoesNotResolve(t *testing.T) {
	t.Parallel()

	// given: a literal placeholder-like value whose index is entity encoded
	expectedFile := writeHTMLExpected(t,
		`<div><p>__TESTASTIC_HTML_MATCHER_&#48;__</p><span>{{anyString}}</span></div>`,
	)

	// when: the decoded literal differs while the real matcher succeeds
	mt := &mockT{}
	testastic.AssertHTML(mt, expectedFile, `<div><p>anything</p><span>ok</span></div>`)

	// then: the decoded literal is not reinterpreted as the real matcher
	if !mt.failed {
		t.Error("expected an entity-encoded placeholder-like value to remain literal")
	}
}

func TestAssertHTML_DescribeNodeTruncatesByRune(t *testing.T) {
	t.Parallel()

	// given: an expected text node longer than the display limit, in multibyte runes
	longText := strings.Repeat("😀", 35)
	expectedFile := writeHTMLExpected(t, "<p>"+longText+"</p>")

	mt := &mockT{}

	// when: the actual drops that text node so the truncated text is rendered
	testastic.AssertHTML(mt, expectedFile, `<p></p>`)

	// then: the message truncates on a rune boundary, not mid-rune (no \x escapes)
	if !mt.failed {
		t.Fatal("expected a difference for the removed text node")
	}

	if strings.Contains(mt.message, `\x`) {
		t.Errorf("expected rune-aware truncation, got escaped bytes in: %s", mt.message)
	}
}

func TestAssertHTML_UpdatePreservesMatchers(t *testing.T) {
	t.Parallel()

	t.Run("preserves text, attribute, embedded, and comment matchers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with matchers across attributes, comments, and text
		expectedFile := writeHTMLExpected(t,
			`<div id="user-{{anyUUID}}" status="{{oneOf "pending" "active"}}">`+
				`<!-- built {{anyDateTime}} -->`+
				`<p>Tom &amp; {{anyString}}</p>`+
				`<span>old</span>`+
				`</div>`,
		)
		actual := `<div id="user-550e8400-e29b-41d4-a716-446655440000" status="active">` +
			`<!-- built 2026-12-13T01:00:00Z -->` +
			`<p>Tom &amp; Jerry</p>` +
			`<span>new</span>` +
			`</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: all matching matchers are preserved and round-trip against new values
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated HTML: %v", err)
		}

		updated := string(content)
		for _, want := range []string{
			`id="user-{{anyUUID}}"`,
			`status='{{oneOf "pending" "active"}}'`,
			`<!-- built {{anyDateTime}} -->`,
			`<p>Tom &amp; {{anyString}}</p>`,
			`<span>new</span>`,
		} {
			if !strings.Contains(updated, want) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", want, updated)
			}
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile,
			`<div id="user-123e4567-e89b-12d3-a456-426614174000" status="pending">`+
				`<!-- built 2026-12-14T02:00:00Z -->`+
				`<p>Tom &amp; Spike</p>`+
				`<span>new</span>`+
				`</div>`,
		)

		if verify.failed {
			t.Errorf("updated HTML should match new dynamic values: %s", verify.message)
		}
	})

	t.Run("preserves matchers on unordered children", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a matcher inside a reordered list item
		expectedFile := writeHTMLExpected(t,
			`<ul><li>id: {{anyUUID}}</li><li>old</li></ul>`,
		)
		actual := `<ul><li>new</li><li>id: 550e8400-e29b-41d4-a716-446655440000</li></ul>`
		mt := &mockT{}

		// when: updating with IgnoreChildOrder enabled
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreChildOrder(), testastic.Update())

		// then: the matched unordered item keeps its matcher while the changed item updates
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated HTML: %v", err)
		}

		updated := string(content)
		if !strings.Contains(updated, `<li>id: {{anyUUID}}</li>`) || !strings.Contains(updated, `<li>new</li>`) {
			t.Errorf("unexpected updated HTML:\n%s", updated)
		}
	})

	t.Run("replaces stale matcher that no longer matches actual", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with an integer matcher and non-numeric actual text
		expectedFile := writeHTMLExpected(t, `<div><p>{{anyInt}}</p></div>`)
		actual := `<div><p>not-a-number</p></div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the stale matcher is replaced so the updated file passes immediately
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("updated HTML should pass immediately: %s", verify.message)
		}
	})

	t.Run("preserves matchers when ignored comments or elements differ in presence", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with an ignored comment and script before a matcher node
		orderedFile := writeHTMLExpected(t,
			`<div><!-- old --><p>{{anyUUID}}</p><span>old</span></div>`,
		)
		orderedActual := `<div><p>550e8400-e29b-41d4-a716-446655440000</p><span>new</span></div>`

		unorderedFile := writeHTMLExpected(t,
			`<main><div><script>old()</script><p>{{anyUUID}}</p></div><span>old</span></main>`,
		)
		unorderedActual := `<main><div><p>550e8400-e29b-41d4-a716-446655440000</p></div><span>new</span></main>`

		mtOrdered := &mockT{}
		mtUnordered := &mockT{}

		// when: updating both files with IgnoreHTMLComments and IgnoreElements
		testastic.AssertHTML(mtOrdered, orderedFile, orderedActual,
			testastic.IgnoreHTMLComments(),
			testastic.Update(),
		)
		testastic.AssertHTML(mtUnordered, unorderedFile, unorderedActual,
			testastic.IgnoreChildOrder(),
			testastic.IgnoreElements("script"),
			testastic.Update(),
		)

		// then: the matcher is preserved in both ordered and unordered updates
		if mtOrdered.failed {
			t.Fatalf("ordered update failed: %s", mtOrdered.message)
		}

		if mtUnordered.failed {
			t.Fatalf("unordered update failed: %s", mtUnordered.message)
		}

		orderedContent, err := os.ReadFile(orderedFile)
		if err != nil {
			t.Fatalf("failed to read ordered updated HTML: %v", err)
		}

		if !strings.Contains(string(orderedContent), `<p>{{anyUUID}}</p>`) ||
			!strings.Contains(string(orderedContent), `<span>new</span>`) {
			t.Errorf("unexpected ordered updated HTML:\n%s", orderedContent)
		}

		unorderedContent, err := os.ReadFile(unorderedFile)
		if err != nil {
			t.Fatalf("failed to read unordered updated HTML: %v", err)
		}

		if !strings.Contains(string(unorderedContent), `<p>{{anyUUID}}</p>`) ||
			!strings.Contains(string(unorderedContent), `<span>new</span>`) {
			t.Errorf("unexpected unordered updated HTML:\n%s", unorderedContent)
		}
	})

	t.Run("preserves matchers under repeated ancestors with IgnoreChildOrderAt and IgnoreAttributeAt", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a second sibling section containing reordered list items and an ignored attribute
		expectedFile := writeHTMLExpected(t,
			`<div>`+
				`<section><ul><li>a</li></ul></section>`+
				`<section><ul><li class="exp">id: {{anyUUID}}</li><li>old</li></ul></section>`+
				`</div>`,
		)
		actual := `<div>` +
			`<section><ul><li>a</li></ul></section>` +
			`<section><ul><li>new</li><li class="act">id: 550e8400-e29b-41d4-a716-446655440000</li></ul></section>` +
			`</div>`
		mt := &mockT{}

		// when: updating with unindexed path-scoped child-order and attribute ignores
		testastic.AssertHTML(mt, expectedFile, actual,
			testastic.IgnoreChildOrderAt("html > body > div > section > ul"),
			testastic.IgnoreAttributeAt("html > body > div > section > ul > li@class"),
			testastic.Update(),
		)

		// then: the matcher inside the repeated ancestor subtree is preserved
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated HTML: %v", err)
		}

		if !strings.Contains(string(content), `id: {{anyUUID}}`) ||
			!strings.Contains(string(content), `<li>new</li>`) {
			t.Errorf("unexpected updated HTML:\n%s", content)
		}
	})

	t.Run("keeps raw text unescaped in script and style elements on update", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with embedded matchers inside script and style blocks
		expectedFile := writeHTMLExpected(t,
			`<div>`+
				`<script>const id = "{{anyUUID}}"; if (a < b && c > d) {}</script>`+
				`<style>div > p { content: "{{anyString}} & ok"; }</style>`+
				`<span>old</span>`+
				`</div>`,
		)
		actual := `<div>` +
			`<script>const id = "550e8400-e29b-41d4-a716-446655440000"; if (a < b && c > d) {}</script>` +
			`<style>div > p { content: "hi & ok"; }</style>` +
			`<span>new</span>` +
			`</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: raw text is not entity-escaped and the updated file passes immediately
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated HTML: %v", err)
		}

		updated := string(content)
		for _, unwanted := range []string{"&#34;", "&lt;", "&amp;"} {
			if strings.Contains(updated, unwanted) {
				t.Errorf("did not expect %q in raw text HTML:\n%s", unwanted, updated)
			}
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("updated raw-text HTML should pass immediately: %s", verify.message)
		}
	})

	t.Run("preserves text ignore matcher when actual contains an element", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with {{ignore}} in text position where actual has a nested element
		expectedFile := writeHTMLExpected(t, `<div><span>{{ignore}}</span><p>old</p></div>`)
		actual := `<div><span><b>dynamic</b></span><p>new</p></div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: {{ignore}} is preserved rather than replaced by <b>dynamic</b>
		if mt.failed {
			t.Fatalf("update should succeed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated HTML: %v", err)
		}

		if !strings.Contains(string(content), `<span>{{ignore}}</span>`) ||
			!strings.Contains(string(content), `<p>new</p>`) {
			t.Errorf("unexpected updated HTML:\n%s", content)
		}
	})
}

func TestAssertHTML_DiagnosticDiffOmitsMatchedMatchersAndIgnoredNodes(t *testing.T) {
	t.Parallel()

	t.Run("substitutes matched matchers and omits ignored elements and attributes", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with matchers, ignored elements, ignored attributes, and one real diff
		expectedFile := writeHTMLExpected(t,
			`<div id="{{anyUUID}}" data-trace="expected-trace" data-skip="{{ignore}}">`+
				`<script>old()</script>`+
				`<p>Count: {{anyInt}}</p>`+
				`<span>old</span>`+
				`</div>`,
		)
		actual := `<div id="550e8400-e29b-41d4-a716-446655440000" data-trace="actual-trace" data-skip="anything">` +
			`<script>new()</script>` +
			`<p>Count: 42</p>` +
			`<span>new</span>` +
			`</div>`
		mt := &mockT{}

		// when: asserting HTML with IgnoreElements and IgnoreAttributes
		testastic.AssertHTML(mt, expectedFile, actual,
			testastic.IgnoreElements("script"),
			testastic.IgnoreAttributes("data-trace"),
		)

		// then: matched matchers and ignored nodes are absent from diff noise while the real diff remains
		if !mt.failed {
			t.Fatal("expected mismatch on <span>")
		}

		for _, unwanted := range []string{"{{anyUUID}}", "{{anyInt}}", "{{ignore}}", "data-trace", "data-skip", "<script>"} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect %q in diff:\n%s", unwanted, mt.message)
			}
		}

		for _, want := range []string{"<span>old</span>", "<span>new</span>"} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected %q in diff:\n%s", want, mt.message)
			}
		}
	})

	t.Run("aligns unordered children in failure diff", func(t *testing.T) {
		t.Parallel()

		// given: two lists with reordered matching items and one changed item
		expectedFile := writeHTMLExpected(t, `<ul><li>first</li><li>second</li><li>third</li></ul>`)
		actual := `<ul><li>third</li><li>changed</li><li>first</li></ul>`
		mt := &mockT{}

		// when: asserting HTML with IgnoreChildOrder
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreChildOrder())

		// then: matched reordered items appear as context rather than delete/insert noise
		if !mt.failed {
			t.Fatal("expected mismatch on second item")
		}

		for _, unwanted := range []string{
			"-       <li>first</li>",
			"+       <li>first</li>",
			"-       <li>third</li>",
			"+       <li>third</li>",
		} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect %q in diff:\n%s", unwanted, mt.message)
			}
		}

		for _, want := range []string{"<li>second</li>", "<li>changed</li>"} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected %q in diff:\n%s", want, mt.message)
			}
		}
	})

	t.Run("shows diff for non-ignored sibling when IgnoreElementAt targets first sibling", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with two sibling spans and actual missing the second span
		expectedFile := writeHTMLExpected(t, `<div><span>first</span><span>second</span></div>`)
		actual := `<div><span>first</span></div>`
		mt := &mockT{}

		// when: asserting HTML with IgnoreElementAt targeting only the first span path
		testastic.AssertHTML(mt, expectedFile, actual, testastic.IgnoreElementAt("html > body > div > span"))

		// then: the assertion fails and displays the removed second span in the diff
		if !mt.failed {
			t.Fatal("expected mismatch on second <span>")
		}

		if !strings.Contains(mt.message, "-       <span>second</span>") {
			t.Errorf("expected removed second span in diff:\n%s", mt.message)
		}
	})

	t.Run("omits matched text ignore placeholder when actual contains an element", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with {{ignore}} matching an actual element alongside a real mismatch
		expectedFile := writeHTMLExpected(t, `<div><span>{{ignore}}</span><p>old</p></div>`)
		actual := `<div><span><b>dynamic</b></span><p>new</p></div>`
		mt := &mockT{}

		// when: asserting HTML
		testastic.AssertHTML(mt, expectedFile, actual)

		// then: {{ignore}} does not leak into the diff while the real mismatch is reported
		if !mt.failed {
			t.Fatal("expected mismatch on <p>")
		}

		if strings.Contains(mt.message, "{{ignore}}") {
			t.Errorf("did not expect {{ignore}} in diff:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, "<p>old</p>") || !strings.Contains(mt.message, "<p>new</p>") {
			t.Errorf("expected <p> mismatch in diff:\n%s", mt.message)
		}
	})

	t.Run("applies path-scoped ignores inside failing unordered siblings", func(t *testing.T) {
		t.Parallel()

		// given: an unordered list whose second item fails only on <span> while nested div order and data-id differ
		expectedFile := writeHTMLExpected(t,
			`<ul>`+
				`<li>a</li>`+
				`<li><div class="box"><p>x</p><p>y</p></div><span data-id="exp">old</span></li>`+
				`</ul>`,
		)
		actual := `<ul>` +
			`<li>a</li>` +
			`<li><div class="box"><p>y</p><p>x</p></div><span data-id="act">new</span></li>` +
			`</ul>`
		mt := &mockT{}

		// when: asserting HTML with IgnoreChildOrder and nested path-scoped ignores
		testastic.AssertHTML(mt, expectedFile, actual,
			testastic.IgnoreChildOrder(),
			testastic.IgnoreChildOrderAt("html > body > ul > li > div"),
			testastic.IgnoreAttributeAt("html > body > ul > li > span@data-id"),
		)

		// then: ignored attributes and reordered nested children stay out of the diff
		if !mt.failed {
			t.Fatal("expected mismatch on <span>")
		}

		for _, unwanted := range []string{"data-id", "-           <p>x</p>", "+           <p>y</p>"} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect %q in diff:\n%s", unwanted, mt.message)
			}
		}

		if !strings.Contains(mt.message, "<span>old</span>") || !strings.Contains(mt.message, "<span>new</span>") {
			t.Errorf("expected <span> mismatch in diff:\n%s", mt.message)
		}
	})

	t.Run("filters path-ignored attributes on actual during tag and node-type mismatches", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML whose tag or node type mismatches an actual span with an ignored attribute
		tagMismatchFile := writeHTMLExpected(t, `<div><p>hello</p></div>`)
		typeMismatchFile := writeHTMLExpected(t, `<div>hello</div>`)
		actual := `<div><span data-id="secret">world</span></div>`

		mtTag := &mockT{}
		mtType := &mockT{}

		// when: asserting HTML with IgnoreAttributeAt targeting actual's span path
		testastic.AssertHTML(mtTag, tagMismatchFile, actual,
			testastic.IgnoreAttributeAt("html > body > div > span@data-id"),
		)
		testastic.AssertHTML(mtType, typeMismatchFile, actual,
			testastic.IgnoreAttributeAt("html > body > div > span@data-id"),
		)

		// then: both fail and omit data-id from actual in the diagnostic diff
		if !mtTag.failed {
			t.Fatal("expected tag mismatch")
		}

		if strings.Contains(mtTag.message, "data-id") {
			t.Errorf("did not expect data-id in tag mismatch diff:\n%s", mtTag.message)
		}

		if !strings.Contains(mtTag.message, "<span>world</span>") {
			t.Errorf("expected <span>world</span> in tag mismatch diff:\n%s", mtTag.message)
		}

		if !mtType.failed {
			t.Fatal("expected node-type mismatch")
		}

		if strings.Contains(mtType.message, "data-id") {
			t.Errorf("did not expect data-id in node-type mismatch diff:\n%s", mtType.message)
		}

		if !strings.Contains(mtType.message, "<span>world</span>") {
			t.Errorf("expected <span>world</span> in node-type mismatch diff:\n%s", mtType.message)
		}
	})

	t.Run("handles literal, matched, ignored, and failing comments in diagnostic diffs", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with literal, matched, ignored, and failing comment matchers
		expectedFile := writeHTMLExpected(t,
			`<div>`+
				`<!-- literal old -->`+
				`<!-- build {{anyInt}} -->`+
				`<!-- {{ignore}} -->`+
				`<!-- code {{anyInt}} -->`+
				`</div>`,
		)
		actual := `<div>` +
			`<!-- literal new -->` +
			`<!-- build 42 -->` +
			`<!-- anything -->` +
			`<!-- code nope -->` +
			`</div>`
		mt := &mockT{}

		// when: asserting HTML without ignoring comments
		testastic.AssertHTML(mt, expectedFile, actual)

		// then: matched and ignored comment matchers stay out of diff noise while failing comments appear
		if !mt.failed {
			t.Fatal("expected comment mismatch")
		}

		for _, want := range []string{
			"<!-- literal old -->",
			"<!-- literal new -->",
			"<!-- code {{anyInt}} -->",
			"<!-- code nope -->",
		} {
			if !strings.Contains(mt.message, want) {
				t.Errorf("expected %q in diff:\n%s", want, mt.message)
			}
		}

		for _, unwanted := range []string{"<!-- build {{anyInt}} -->", "{{ignore}}"} {
			if strings.Contains(mt.message, unwanted) {
				t.Errorf("did not expect %q in diff:\n%s", unwanted, mt.message)
			}
		}
	})
}

func TestAssertHTML_TopLevelCommentsWithoutDoctype(t *testing.T) {
	t.Parallel()

	t.Run("leading top-level comment mismatch fails by default and passes when ignored", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a leading top-level comment and no doctype
		expectedFile := writeHTMLExpected(t, `<!-- expected header --><div>hi</div>`)
		actual := `<!-- actual header --><div>hi</div>`

		mtAssert := &mockT{}
		mtRequire := &mockT{}
		mtIgnored := &mockT{}

		// when: asserting with AssertHTML, RequireHTML, and with IgnoreHTMLComments enabled
		testastic.AssertHTML(mtAssert, expectedFile, actual)
		testastic.RequireHTML(mtRequire, expectedFile, actual)
		testastic.AssertHTML(mtIgnored, expectedFile, actual, testastic.IgnoreHTMLComments())

		// then: default assertions fail with comment diff and IgnoreHTMLComments passes
		if !mtAssert.failed || mtAssert.fatal {
			t.Errorf("expected non-fatal AssertHTML failure, got failed=%v fatal=%v", mtAssert.failed, mtAssert.fatal)
		}

		if !strings.Contains(mtAssert.message, "<!-- expected header -->") ||
			!strings.Contains(mtAssert.message, "<!-- actual header -->") {
			t.Errorf("expected leading comment diff in message, got:\n%s", mtAssert.message)
		}

		if !mtRequire.failed || !mtRequire.fatal {
			t.Errorf("expected fatal RequireHTML failure, got failed=%v fatal=%v", mtRequire.failed, mtRequire.fatal)
		}

		if mtIgnored.failed {
			t.Errorf("expected IgnoreHTMLComments to pass, got:\n%s", mtIgnored.message)
		}
	})

	t.Run("trailing top-level comment mismatch fails by default and passes when ignored", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a trailing top-level comment after </html> and no doctype
		expectedFile := writeHTMLExpected(t, `<html><body><div>hi</div></body></html><!-- expected footer -->`)
		actual := `<html><body><div>hi</div></body></html><!-- actual footer -->`

		mtAssert := &mockT{}
		mtRequire := &mockT{}
		mtIgnored := &mockT{}

		// when: asserting with AssertHTML, RequireHTML, and with IgnoreHTMLComments enabled
		testastic.AssertHTML(mtAssert, expectedFile, actual)
		testastic.RequireHTML(mtRequire, expectedFile, actual)
		testastic.AssertHTML(mtIgnored, expectedFile, actual, testastic.IgnoreHTMLComments())

		// then: default assertions fail with comment diff and IgnoreHTMLComments passes
		if !mtAssert.failed || mtAssert.fatal {
			t.Errorf("expected non-fatal AssertHTML failure, got failed=%v fatal=%v", mtAssert.failed, mtAssert.fatal)
		}

		if !strings.Contains(mtAssert.message, "<!-- expected footer -->") ||
			!strings.Contains(mtAssert.message, "<!-- actual footer -->") {
			t.Errorf("expected trailing comment diff in message, got:\n%s", mtAssert.message)
		}

		if !mtRequire.failed || !mtRequire.fatal {
			t.Errorf("expected fatal RequireHTML failure, got failed=%v fatal=%v", mtRequire.failed, mtRequire.fatal)
		}

		if mtIgnored.failed {
			t.Errorf("expected IgnoreHTMLComments to pass, got:\n%s", mtIgnored.message)
		}
	})

	t.Run("one-sided top-level comment fails by default and passes with IgnoreHTMLComments", func(t *testing.T) {
		t.Parallel()

		// given: pairs where only expected or only actual has a top-level comment without doctype
		expectedWithComment := writeHTMLExpected(t, `<!-- banner --><div>hi</div>`)
		expectedWithoutComment := writeHTMLExpected(t, `<div>hi</div>`)

		mtMissingComment := &mockT{}
		mtExtraComment := &mockT{}
		mtMissingIgnored := &mockT{}
		mtExtraIgnored := &mockT{}

		// when: comparing with default options and with IgnoreHTMLComments
		testastic.AssertHTML(mtMissingComment, expectedWithComment, `<div>hi</div>`)
		testastic.AssertHTML(mtExtraComment, expectedWithoutComment, `<!-- banner --><div>hi</div>`)
		testastic.AssertHTML(mtMissingIgnored, expectedWithComment, `<div>hi</div>`, testastic.IgnoreHTMLComments())
		testastic.AssertHTML(
			mtExtraIgnored,
			expectedWithoutComment,
			`<!-- banner --><div>hi</div>`,
			testastic.IgnoreHTMLComments(),
		)

		// then: default comparisons fail while IgnoreHTMLComments passes in both directions
		if !mtMissingComment.failed {
			t.Error("expected missing top-level comment to fail by default")
		}

		if !mtExtraComment.failed {
			t.Error("expected extra top-level comment to fail by default")
		}

		if mtMissingIgnored.failed {
			t.Errorf("expected IgnoreHTMLComments to ignore missing top-level comment, got:\n%s", mtMissingIgnored.message)
		}

		if mtExtraIgnored.failed {
			t.Errorf("expected IgnoreHTMLComments to ignore extra top-level comment, got:\n%s", mtExtraIgnored.message)
		}
	})

	t.Run("top-level comment with doctype passes when ignored", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a doctype and leading comment
		expectedFile := writeHTMLExpected(t, `<!DOCTYPE html><!-- expected --><html><body><div>hi</div></body></html>`)
		actual := `<!DOCTYPE html><html><body><div>hi</div></body></html>`

		mtDefault := &mockT{}
		mtIgnored := &mockT{}

		// when: comparing with and without IgnoreHTMLComments
		testastic.AssertHTML(mtDefault, expectedFile, actual)
		testastic.AssertHTML(mtIgnored, expectedFile, actual, testastic.IgnoreHTMLComments())

		// then: default fails on the comment difference and IgnoreHTMLComments passes
		if !mtDefault.failed {
			t.Error("expected doctype document comment difference to fail by default")
		}

		if mtIgnored.failed {
			t.Errorf("expected IgnoreHTMLComments to pass on doctype document, got:\n%s", mtIgnored.message)
		}
	})

	t.Run("top-level comment matcher passes on match and fails on mismatch", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with standalone and embedded matchers in top-level comments
		standaloneFile := writeHTMLExpected(t, `<!-- {{anyInt}} --><div>hi</div>`)
		embeddedFile := writeHTMLExpected(
			t,
			`<!-- build {{anyInt}} --><html><body><div>hi</div></body></html><!-- {{anyInt}} -->`,
		)

		mtStandalonePass := &mockT{}
		mtStandaloneFail := &mockT{}
		mtEmbeddedPass := &mockT{}
		mtEmbeddedFail := &mockT{}

		// when: asserting matching and mismatching comment values
		testastic.AssertHTML(mtStandalonePass, standaloneFile, `<!-- 42 --><div>hi</div>`)
		testastic.AssertHTML(mtStandaloneFail, standaloneFile, `<!-- not-an-int --><div>hi</div>`)
		testastic.AssertHTML(
			mtEmbeddedPass,
			embeddedFile,
			`<!-- build 7 --><html><body><div>hi</div></body></html><!-- 99 -->`,
		)
		testastic.AssertHTML(
			mtEmbeddedFail,
			embeddedFile,
			`<!-- build 7 --><html><body><div>hi</div></body></html><!-- nope -->`,
		)

		// then: matching values pass and mismatching values fail
		if mtStandalonePass.failed {
			t.Errorf("expected standalone comment matcher to pass, got:\n%s", mtStandalonePass.message)
		}

		if !mtStandaloneFail.failed {
			t.Error("expected standalone comment matcher mismatch to fail")
		}

		if mtEmbeddedPass.failed {
			t.Errorf("expected embedded and trailing comment matchers to pass, got:\n%s", mtEmbeddedPass.message)
		}

		if !mtEmbeddedFail.failed {
			t.Error("expected trailing comment matcher mismatch to fail")
		}
	})

	t.Run("golden creation and update round-trip top-level comments without doctype", func(t *testing.T) {
		t.Parallel()

		// given: a missing golden path and an existing golden file with a top-level comment matcher
		createdFile := filepath.Join(t.TempDir(), "created-comments.html")
		createdActual := `<!-- leading --><html><body><div>created</div></body></html><!-- trailing -->`

		updatedFile := writeHTMLExpected(
			t,
			`<!-- build {{anyInt}} --><html><body><div>old</div></body></html><!-- old trailing -->`,
		)
		updatedActual := `<!-- build 42 --><html><body><div>new</div></body></html><!-- new trailing -->`

		mtCreate := &mockT{}
		mtUpdate := &mockT{}

		// when: creating and updating both golden files in update mode
		testastic.AssertHTML(mtCreate, createdFile, createdActual, testastic.Update())
		testastic.AssertHTML(mtUpdate, updatedFile, updatedActual, testastic.Update())

		// then: both files preserve top-level comments on disk and round-trip cleanly
		if mtCreate.failed {
			t.Fatalf("expected golden creation to pass, got:\n%s", mtCreate.message)
		}

		if mtUpdate.failed {
			t.Fatalf("expected golden update to pass, got:\n%s", mtUpdate.message)
		}

		createdBytes, err := os.ReadFile(createdFile)
		if err != nil {
			t.Fatalf("read created golden file: %v", err)
		}

		if !strings.Contains(string(createdBytes), "<!-- leading -->") ||
			!strings.Contains(string(createdBytes), "<!-- trailing -->") {
			t.Errorf("expected created golden file to preserve top-level comments, got:\n%s", createdBytes)
		}

		updatedBytes, err := os.ReadFile(updatedFile)
		if err != nil {
			t.Fatalf("read updated golden file: %v", err)
		}

		if !strings.Contains(string(updatedBytes), "<!-- build {{anyInt}} -->") ||
			!strings.Contains(string(updatedBytes), "<!-- new trailing -->") ||
			!strings.Contains(string(updatedBytes), "<div>new</div>") {
			t.Errorf("expected updated golden file to preserve matcher and trailing comment, got:\n%s", updatedBytes)
		}

		verifyCreated := &mockT{}
		testastic.AssertHTML(verifyCreated, createdFile, createdActual)

		if verifyCreated.failed {
			t.Errorf("expected created golden file to round-trip, got:\n%s", verifyCreated.message)
		}

		verifyUpdated := &mockT{}
		testastic.AssertHTML(
			verifyUpdated,
			updatedFile,
			`<!-- build 99 --><html><body><div>new</div></body></html><!-- new trailing -->`,
		)

		if verifyUpdated.failed {
			t.Errorf("expected updated golden file to round-trip with new matcher value, got:\n%s", verifyUpdated.message)
		}
	})

	t.Run("path-scoped options still match inside documents with top-level comments", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with leading and trailing top-level comments and path-targeted differences
		expectedFile := writeHTMLExpected(
			t,
			`<!-- header -->`+
				`<html><body>`+
				`<div data-id="expected">`+
				`<span>expected</span>`+
				`<ul><li>one</li><li>two</li></ul>`+
				`</div>`+
				`</body></html>`+
				`<!-- footer -->`,
		)
		actual := `<!-- header -->` +
			`<html><body>` +
			`<div data-id="actual">` +
			`<span>actual</span>` +
			`<ul><li>two</li><li>one</li></ul>` +
			`</div>` +
			`</body></html>` +
			`<!-- footer -->`

		mt := &mockT{}

		// when: asserting with IgnoreElementAt, IgnoreAttributeAt, and IgnoreChildOrderAt
		testastic.AssertHTML(
			mt,
			expectedFile,
			actual,
			testastic.IgnoreElementAt("html > body > div > span"),
			testastic.IgnoreAttributeAt("html > body > div@data-id"),
			testastic.IgnoreChildOrderAt("html > body > div > ul"),
		)

		// then: all three path-scoped options match through the document wrapper
		if mt.failed {
			t.Errorf("expected path-scoped options to match with top-level comments, got:\n%s", mt.message)
		}
	})
}

func TestAssertHTML_NamespacedAttributes(t *testing.T) {
	t.Parallel()

	t.Run("changing href or xlink:href fails AssertHTML and RequireHTML with qualified diff", func(t *testing.T) {
		t.Parallel()

		// given: expected inline SVG with both href and xlink:href on the same <use> element
		expectedFile := writeHTMLExpected(t, `<svg><use href="#a" xlink:href="#b"></use></svg>`)
		sameActual := `<svg><use href="#a" xlink:href="#b"></use></svg>`
		changedHref := `<svg><use href="#x" xlink:href="#b"></use></svg>`
		changedXLinkHref := `<svg><use href="#a" xlink:href="#y"></use></svg>`

		mtPass := &mockT{}
		mtHrefAssert := &mockT{}
		mtHrefRequire := &mockT{}
		mtXLinkAssert := &mockT{}
		mtXLinkRequire := &mockT{}

		// when: asserting matching HTML and HTML with either href or xlink:href changed
		testastic.AssertHTML(mtPass, expectedFile, sameActual)
		testastic.AssertHTML(mtHrefAssert, expectedFile, changedHref)
		testastic.RequireHTML(mtHrefRequire, expectedFile, changedHref)
		testastic.AssertHTML(mtXLinkAssert, expectedFile, changedXLinkHref)
		testastic.RequireHTML(mtXLinkRequire, expectedFile, changedXLinkHref)

		// then: exact match passes and either attribute change fails with qualified attribute names in the diff
		if mtPass.failed {
			t.Errorf("expected identical SVG to pass, got:\n%s", mtPass.message)
		}

		if !mtHrefAssert.failed || mtHrefAssert.fatal {
			t.Errorf("expected non-fatal AssertHTML failure on href change, got failed=%v fatal=%v",
				mtHrefAssert.failed, mtHrefAssert.fatal)
		}

		if !strings.Contains(mtHrefAssert.message, `<use href="#a" xlink:href="#b"></use>`) ||
			!strings.Contains(mtHrefAssert.message, `<use href="#x" xlink:href="#b"></use>`) {
			t.Errorf("expected both href and xlink:href in href diff, got:\n%s", mtHrefAssert.message)
		}

		if !mtHrefRequire.failed || !mtHrefRequire.fatal {
			t.Errorf("expected fatal RequireHTML failure on href change, got failed=%v fatal=%v",
				mtHrefRequire.failed, mtHrefRequire.fatal)
		}

		if !mtXLinkAssert.failed || mtXLinkAssert.fatal {
			t.Errorf("expected non-fatal AssertHTML failure on xlink:href change, got failed=%v fatal=%v",
				mtXLinkAssert.failed, mtXLinkAssert.fatal)
		}

		if !strings.Contains(mtXLinkAssert.message, `<use href="#a" xlink:href="#b"></use>`) ||
			!strings.Contains(mtXLinkAssert.message, `<use href="#a" xlink:href="#y"></use>`) {
			t.Errorf("expected both href and xlink:href in xlink:href diff, got:\n%s", mtXLinkAssert.message)
		}

		if !mtXLinkRequire.failed || !mtXLinkRequire.fatal {
			t.Errorf("expected fatal RequireHTML failure on xlink:href change, got failed=%v fatal=%v",
				mtXLinkRequire.failed, mtXLinkRequire.fatal)
		}
	})

	t.Run("IgnoreAttributes distinguishes namespaced and unnamespaced attributes", func(t *testing.T) {
		t.Parallel()

		// given: expected inline SVG with both href and xlink:href on <use>
		expectedFile := writeHTMLExpected(t, `<svg><use href="#a" xlink:href="#b"></use></svg>`)
		changedHref := `<svg><use href="#changed" xlink:href="#b"></use></svg>`
		changedXLinkHref := `<svg><use href="#a" xlink:href="#changed"></use></svg>`

		mtIgnoreXLinkPass := &mockT{}
		mtIgnoreXLinkCatchHref := &mockT{}
		mtIgnoreHrefPass := &mockT{}
		mtIgnoreHrefCatchXLink := &mockT{}

		// when: ignoring xlink:href or href globally with IgnoreAttributes
		testastic.AssertHTML(mtIgnoreXLinkPass, expectedFile, changedXLinkHref, testastic.IgnoreAttributes("xlink:href"))
		testastic.AssertHTML(mtIgnoreXLinkCatchHref, expectedFile, changedHref, testastic.IgnoreAttributes("xlink:href"))
		testastic.AssertHTML(mtIgnoreHrefPass, expectedFile, changedHref, testastic.IgnoreAttributes("href"))
		testastic.AssertHTML(mtIgnoreHrefCatchXLink, expectedFile, changedXLinkHref, testastic.IgnoreAttributes("href"))

		// then: ignoring one attribute passes when only it changes and still catches changes to the other
		if mtIgnoreXLinkPass.failed {
			t.Errorf("expected IgnoreAttributes(xlink:href) to pass, got:\n%s", mtIgnoreXLinkPass.message)
		}

		if !mtIgnoreXLinkCatchHref.failed {
			t.Error("expected IgnoreAttributes(xlink:href) to still catch href change")
		}

		if strings.Contains(mtIgnoreXLinkCatchHref.message, "xlink:href") ||
			!strings.Contains(mtIgnoreXLinkCatchHref.message, `href="#changed"`) {
			t.Errorf("expected diff to omit ignored xlink:href and show href, got:\n%s", mtIgnoreXLinkCatchHref.message)
		}

		if mtIgnoreHrefPass.failed {
			t.Errorf("expected IgnoreAttributes(href) to pass, got:\n%s", mtIgnoreHrefPass.message)
		}

		if !mtIgnoreHrefCatchXLink.failed {
			t.Error("expected IgnoreAttributes(href) to still catch xlink:href change")
		}

		if strings.Contains(mtIgnoreHrefCatchXLink.message, ` href=`) ||
			!strings.Contains(mtIgnoreHrefCatchXLink.message, `xlink:href="#changed"`) {
			t.Errorf("expected diff to omit ignored href and show xlink:href, got:\n%s", mtIgnoreHrefCatchXLink.message)
		}
	})

	t.Run("IgnoreAttributeAt distinguishes namespaced and unnamespaced attributes", func(t *testing.T) {
		t.Parallel()

		// given: expected inline SVG with both href and xlink:href on <use>
		expectedFile := writeHTMLExpected(t, `<svg><use href="#a" xlink:href="#b"></use></svg>`)
		changedHref := `<svg><use href="#changed" xlink:href="#b"></use></svg>`
		changedXLinkHref := `<svg><use href="#a" xlink:href="#changed"></use></svg>`

		mtIgnoreHrefPass := &mockT{}
		mtIgnoreHrefCatchXLink := &mockT{}
		mtIgnoreXLinkPass := &mockT{}
		mtIgnoreXLinkCatchHref := &mockT{}

		// when: targeting href or xlink:href specifically with IgnoreAttributeAt
		testastic.AssertHTML(
			mtIgnoreHrefPass,
			expectedFile,
			changedHref,
			testastic.IgnoreAttributeAt("html > body > svg > use@href"),
		)
		testastic.AssertHTML(
			mtIgnoreHrefCatchXLink,
			expectedFile,
			changedXLinkHref,
			testastic.IgnoreAttributeAt("html > body > svg > use@href"),
		)
		testastic.AssertHTML(
			mtIgnoreXLinkPass,
			expectedFile,
			changedXLinkHref,
			testastic.IgnoreAttributeAt("html > body > svg > use@xlink:href"),
		)
		testastic.AssertHTML(
			mtIgnoreXLinkCatchHref,
			expectedFile,
			changedHref,
			testastic.IgnoreAttributeAt("html > body > svg > use@xlink:href"),
		)

		// then: each path-scoped ignore applies only to the targeted attribute name
		if mtIgnoreHrefPass.failed {
			t.Errorf("expected IgnoreAttributeAt(...@href) to pass, got:\n%s", mtIgnoreHrefPass.message)
		}

		if !mtIgnoreHrefCatchXLink.failed {
			t.Error("expected IgnoreAttributeAt(...@href) to still catch xlink:href change")
		}

		if strings.Contains(mtIgnoreHrefCatchXLink.message, ` href=`) ||
			!strings.Contains(mtIgnoreHrefCatchXLink.message, `xlink:href="#changed"`) {
			t.Errorf("expected diff to omit ignored href and show xlink:href, got:\n%s", mtIgnoreHrefCatchXLink.message)
		}

		if mtIgnoreXLinkPass.failed {
			t.Errorf("expected IgnoreAttributeAt(...@xlink:href) to pass, got:\n%s", mtIgnoreXLinkPass.message)
		}

		if !mtIgnoreXLinkCatchHref.failed {
			t.Error("expected IgnoreAttributeAt(...@xlink:href) to still catch href change")
		}

		if strings.Contains(mtIgnoreXLinkCatchHref.message, "xlink:href") ||
			!strings.Contains(mtIgnoreXLinkCatchHref.message, `href="#changed"`) {
			t.Errorf("expected diff to omit ignored xlink:href and show href, got:\n%s", mtIgnoreXLinkCatchHref.message)
		}
	})

	t.Run("Update emits qualified attribute names and round-trips cleanly", func(t *testing.T) {
		t.Parallel()

		// given: a missing golden path and an existing golden file with a matcher on xlink:href
		createdFile := filepath.Join(t.TempDir(), "created-svg.html")
		createdActual := `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><use href="#a" xlink:href="#b"></use></svg>`

		updatedFile := writeHTMLExpected(t, `<svg><use href="#old" xlink:href="#{{anyString}}"></use></svg>`)
		updatedActual := `<svg><use href="#new" xlink:href="#icon"></use></svg>`

		mtCreate := &mockT{}
		mtUpdate := &mockT{}

		// when: creating and updating both golden files in update mode
		testastic.AssertHTML(mtCreate, createdFile, createdActual, testastic.Update())
		testastic.AssertHTML(mtUpdate, updatedFile, updatedActual, testastic.Update())

		// then: both files emit qualified attribute names and re-assert cleanly on subsequent runs
		if mtCreate.failed {
			t.Fatalf("expected golden creation to pass, got:\n%s", mtCreate.message)
		}

		if mtUpdate.failed {
			t.Fatalf("expected golden update to pass, got:\n%s", mtUpdate.message)
		}

		createdBytes, err := os.ReadFile(createdFile)
		if err != nil {
			t.Fatalf("read created golden file: %v", err)
		}

		if !strings.Contains(string(createdBytes), `xmlns:xlink="http://www.w3.org/1999/xlink"`) ||
			!strings.Contains(string(createdBytes), `<use href="#a" xlink:href="#b"></use>`) {
			t.Errorf("expected created golden file to emit qualified attributes, got:\n%s", createdBytes)
		}

		updatedBytes, err := os.ReadFile(updatedFile)
		if err != nil {
			t.Fatalf("read updated golden file: %v", err)
		}

		if !strings.Contains(string(updatedBytes), `<use href="#new" xlink:href="#{{anyString}}"></use>`) {
			t.Errorf("expected updated golden file to preserve xlink:href matcher and update href, got:\n%s", updatedBytes)
		}

		verifyCreated := &mockT{}
		testastic.AssertHTML(verifyCreated, createdFile, createdActual)

		if verifyCreated.failed {
			t.Errorf("expected created golden file to round-trip, got:\n%s", verifyCreated.message)
		}

		verifyCreatedHrefDiff := &mockT{}
		testastic.AssertHTML(
			verifyCreatedHrefDiff,
			createdFile,
			`<svg xmlns:xlink="http://www.w3.org/1999/xlink"><use href="#other" xlink:href="#b"></use></svg>`,
		)

		if !verifyCreatedHrefDiff.failed {
			t.Error("expected created golden file to catch href change after round-trip")
		}

		verifyUpdated := &mockT{}
		testastic.AssertHTML(verifyUpdated, updatedFile, `<svg><use href="#new" xlink:href="#other"></use></svg>`)

		if verifyUpdated.failed {
			t.Errorf("expected updated golden file to round-trip with new xlink:href value, got:\n%s", verifyUpdated.message)
		}
	})

	t.Run("preserves xml:lang alongside lang and xmlns:xlink in foreign content", func(t *testing.T) {
		t.Parallel()

		// given: expected inline SVG carrying xmlns:xlink, lang, and xml:lang in foreign content
		expectedFile := writeHTMLExpected(
			t,
			`<svg xmlns:xlink="http://www.w3.org/1999/xlink"><text lang="en" xml:lang="fr">hello</text></svg>`,
		)
		sameActual := `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><text lang="en" xml:lang="fr">hello</text></svg>`
		changedLang := `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><text lang="de" xml:lang="fr">hello</text></svg>`
		changedXMLLang := `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><text lang="en" xml:lang="es">hello</text></svg>`
		changedXMLNS := `<svg xmlns:xlink="http://example.com/xlink"><text lang="en" xml:lang="fr">hello</text></svg>`

		mtPass := &mockT{}
		mtLangFail := &mockT{}
		mtXMLLangFail := &mockT{}
		mtXMLNSFail := &mockT{}
		mtIgnoreXMLLangPass := &mockT{}
		mtIgnoreXMLLangCatchLang := &mockT{}
		mtIgnoreLangAtPass := &mockT{}
		mtIgnoreLangAtCatchXMLLang := &mockT{}

		// when: asserting matching, differing, and selectively ignored foreign-content attributes
		testastic.AssertHTML(mtPass, expectedFile, sameActual)
		testastic.AssertHTML(mtLangFail, expectedFile, changedLang)
		testastic.AssertHTML(mtXMLLangFail, expectedFile, changedXMLLang)
		testastic.AssertHTML(mtXMLNSFail, expectedFile, changedXMLNS)
		testastic.AssertHTML(mtIgnoreXMLLangPass, expectedFile, changedXMLLang, testastic.IgnoreAttributes("xml:lang"))
		testastic.AssertHTML(mtIgnoreXMLLangCatchLang, expectedFile, changedLang, testastic.IgnoreAttributes("xml:lang"))
		testastic.AssertHTML(
			mtIgnoreLangAtPass,
			expectedFile,
			changedLang,
			testastic.IgnoreAttributeAt("html > body > svg > text@lang"),
		)
		testastic.AssertHTML(
			mtIgnoreLangAtCatchXMLLang,
			expectedFile,
			changedXMLLang,
			testastic.IgnoreAttributeAt("html > body > svg > text@lang"),
		)

		// then: each qualified attribute is compared and ignored independently
		if mtPass.failed {
			t.Errorf("expected identical foreign-content SVG to pass, got:\n%s", mtPass.message)
		}

		if !mtLangFail.failed || !strings.Contains(mtLangFail.message, `<text lang="de" xml:lang="fr">hello</text>`) {
			t.Errorf("expected lang change to fail with both lang and xml:lang rendered, got:\n%s", mtLangFail.message)
		}

		if !mtXMLLangFail.failed || !strings.Contains(mtXMLLangFail.message, `<text lang="en" xml:lang="es">hello</text>`) {
			t.Errorf("expected xml:lang change to fail with both lang and xml:lang rendered, got:\n%s", mtXMLLangFail.message)
		}

		if !mtXMLNSFail.failed || !strings.Contains(mtXMLNSFail.message, `xmlns:xlink="http://example.com/xlink"`) {
			t.Errorf("expected xmlns:xlink change to fail with qualified name rendered, got:\n%s", mtXMLNSFail.message)
		}

		if mtIgnoreXMLLangPass.failed {
			t.Errorf("expected IgnoreAttributes(xml:lang) to pass, got:\n%s", mtIgnoreXMLLangPass.message)
		}

		if !mtIgnoreXMLLangCatchLang.failed {
			t.Error("expected IgnoreAttributes(xml:lang) to still catch lang change")
		}

		if mtIgnoreLangAtPass.failed {
			t.Errorf("expected IgnoreAttributeAt(...@lang) to pass, got:\n%s", mtIgnoreLangAtPass.message)
		}

		if !mtIgnoreLangAtCatchXMLLang.failed {
			t.Error("expected IgnoreAttributeAt(...@lang) to still catch xml:lang change")
		}
	})
}

func parseRawHTMLDivAttrs(t *testing.T, markup string) []html.Attribute {
	t.Helper()

	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatalf("parse raw HTML: %v", err)
	}

	var find func(*html.Node) []html.Attribute

	find = func(node *html.Node) []html.Attribute {
		if node.Type == html.ElementNode && node.Data == "div" {
			return node.Attr
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if attrs := find(child); attrs != nil {
				return attrs
			}
		}

		return nil
	}

	attrs := find(doc)
	if attrs == nil {
		t.Fatalf("tag <div> not found in:\n%s", markup)
	}

	return attrs
}

func TestAssertHTML_UpdateAttributeMatcherQuoting(t *testing.T) {
	t.Parallel()

	t.Run("whole attribute oneOf matcher uses single quotes and round-trips", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a single-quoted attribute containing a double-quoted oneOf matcher
		expectedFile := writeHTMLExpected(t, `<div data-status='{{oneOf "pending" "active"}}'>old</div>`)
		actual := `<div data-status="active">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the updated file wraps the attribute in single quotes, parses as valid HTML, and round-trips
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read updated file: %v", err)
		}

		updated := string(content)
		if !strings.Contains(updated, `<div data-status='{{oneOf "pending" "active"}}'>new</div>`) {
			t.Errorf("expected single-quoted oneOf attribute in updated HTML, got:\n%s", updated)
		}

		attrs := parseRawHTMLDivAttrs(t, updated)
		if len(attrs) != 1 || attrs[0].Key != "data-status" || attrs[0].Val != `{{oneOf "pending" "active"}}` {
			t.Errorf("expected single valid data-status attribute from raw HTML parse, got %+v", attrs)
		}

		verifySame := &mockT{}
		testastic.AssertHTML(verifySame, expectedFile, actual)

		if verifySame.failed {
			t.Errorf("follow-up with same actual failed: %s", verifySame.message)
		}

		verifyOther := &mockT{}
		testastic.AssertHTML(verifyOther, expectedFile, `<div data-status="pending">new</div>`)

		if verifyOther.failed {
			t.Errorf("follow-up with alternative oneOf value failed: %s", verifyOther.message)
		}

		verifyMismatch := &mockT{}
		testastic.AssertHTML(verifyMismatch, expectedFile, `<div data-status="archived">new</div>`)

		if !verifyMismatch.failed {
			t.Error("expected follow-up with non-matching oneOf value to fail")
		}
	})

	t.Run("whole attribute double-quoted regex matcher uses single quotes and round-trips", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with a double-quoted regex matcher inside a single-quoted attribute
		expectedFile := writeHTMLExpected(t, `<div data-pattern='{{regex "^foo$"}}'>old</div>`)
		actual := `<div data-pattern="foo">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the updated file wraps the attribute in single quotes, parses cleanly, and round-trips
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read updated file: %v", err)
		}

		updated := string(content)
		if !strings.Contains(updated, `<div data-pattern='{{regex "^foo$"}}'>new</div>`) {
			t.Errorf("expected single-quoted regex attribute in updated HTML, got:\n%s", updated)
		}

		attrs := parseRawHTMLDivAttrs(t, updated)
		if len(attrs) != 1 || attrs[0].Key != "data-pattern" || attrs[0].Val != `{{regex "^foo$"}}` {
			t.Errorf("expected single valid data-pattern attribute from raw HTML parse, got %+v", attrs)
		}

		verifyPass := &mockT{}
		testastic.AssertHTML(verifyPass, expectedFile, actual)

		if verifyPass.failed {
			t.Errorf("follow-up assertion failed: %s", verifyPass.message)
		}

		verifyFail := &mockT{}
		testastic.AssertHTML(verifyFail, expectedFile, `<div data-pattern="bar">new</div>`)

		if !verifyFail.failed {
			t.Error("expected follow-up with non-matching regex value to fail")
		}
	})

	t.Run("embedded attribute oneOf matcher uses single quotes and round-trips", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with an embedded double-quoted oneOf matcher in an attribute
		expectedFile := writeHTMLExpected(t, `<div data-info='prefix-{{oneOf "a" "b"}}-suffix'>old</div>`)
		actual := `<div data-info="prefix-a-suffix">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: the updated file wraps the embedded matcher attribute in single quotes and round-trips
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read updated file: %v", err)
		}

		updated := string(content)
		if !strings.Contains(updated, `<div data-info='prefix-{{oneOf "a" "b"}}-suffix'>new</div>`) {
			t.Errorf("expected single-quoted embedded oneOf attribute in updated HTML, got:\n%s", updated)
		}

		attrs := parseRawHTMLDivAttrs(t, updated)
		if len(attrs) != 1 || attrs[0].Key != "data-info" || attrs[0].Val != `prefix-{{oneOf "a" "b"}}-suffix` {
			t.Errorf("expected single valid data-info attribute from raw HTML parse, got %+v", attrs)
		}

		verifySame := &mockT{}
		testastic.AssertHTML(verifySame, expectedFile, actual)

		if verifySame.failed {
			t.Errorf("follow-up with same actual failed: %s", verifySame.message)
		}

		verifyOther := &mockT{}
		testastic.AssertHTML(verifyOther, expectedFile, `<div data-info="prefix-b-suffix">new</div>`)

		if verifyOther.failed {
			t.Errorf("follow-up with alternative embedded oneOf value failed: %s", verifyOther.message)
		}

		verifyMismatch := &mockT{}
		testastic.AssertHTML(verifyMismatch, expectedFile, `<div data-info="prefix-c-suffix">new</div>`)

		if !verifyMismatch.failed {
			t.Error("expected follow-up with non-matching embedded oneOf value to fail")
		}
	})

	t.Run("plain attributes and matchers without double quotes keep double quotes", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML mixing plain attributes, a quote-free matcher, and a double-quoted matcher
		expectedFile := writeHTMLExpected(
			t,
			`<div class="card" data-id="{{anyUUID}}" data-status='{{oneOf "pending" "active"}}' title="a &quot; b">`+
				`old</div>`,
		)
		actual := `<div class="card" data-id="550e8400-e29b-41d4-a716-446655440000" ` +
			`data-status="active" title="a &quot; b">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: non-matcher and quote-free matcher attributes keep double-quoted escaping while oneOf uses single quotes
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read updated file: %v", err)
		}

		updated := string(content)
		for _, want := range []string{
			`class="card"`,
			`data-id="{{anyUUID}}"`,
			`data-status='{{oneOf "pending" "active"}}'`,
			`title="a &#34; b"`,
		} {
			if !strings.Contains(updated, want) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", want, updated)
			}
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual)

		if verify.failed {
			t.Errorf("follow-up assertion failed: %s", verify.message)
		}
	})

	t.Run("whole attribute matcher with both double and single quotes produces valid HTML and round-trips",
		func(t *testing.T) {
			t.Parallel()

			// given: expected HTML with matchers containing both double and single quotes in attributes
			expectedFile := writeHTMLExpected(
				t,
				`<div data-label='{{oneOf "it's" "ok"}}' data-re="{{regex `+"`a\"b'c`"+`}}">old</div>`,
			)
			actual := `<div data-label="it's" data-re="a&quot;b'c">new</div>`
			mt := &mockT{}

			// when: updating the expected HTML file
			testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

			// then: updated HTML encodes literal apostrophes in single-quoted attributes and round-trips cleanly
			if mt.failed {
				t.Fatalf("update failed: %s", mt.message)
			}

			content, err := os.ReadFile(expectedFile)
			if err != nil {
				t.Fatalf("read updated file: %v", err)
			}

			updated := string(content)
			wantTag := `<div data-label='{{oneOf "it&#39;s" "ok"}}' data-re='{{regex ` + "`a\"b&#39;c`" + `}}'>new</div>`

			if !strings.Contains(updated, wantTag) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", wantTag, updated)
			}

			attrs := parseRawHTMLDivAttrs(t, updated)
			if len(attrs) != 2 ||
				attrs[0].Key != "data-label" || attrs[0].Val != `{{oneOf "it's" "ok"}}` ||
				attrs[1].Key != "data-re" || attrs[1].Val != "{{regex `a\"b'c`}}" {
				t.Errorf("expected two valid attributes from raw HTML parse, got %+v", attrs)
			}

			verifySame := &mockT{}
			testastic.AssertHTML(verifySame, expectedFile, actual)

			if verifySame.failed {
				t.Errorf("follow-up with same actual failed: %s", verifySame.message)
			}

			verifyOther := &mockT{}
			testastic.AssertHTML(verifyOther, expectedFile, `<div data-label="ok" data-re="a&quot;b'c">new</div>`)

			if verifyOther.failed {
				t.Errorf("follow-up with alternative oneOf value failed: %s", verifyOther.message)
			}

			verifyMismatch := &mockT{}
			testastic.AssertHTML(verifyMismatch, expectedFile, `<div data-label="other" data-re="a&quot;b'c">new</div>`)

			if !verifyMismatch.failed {
				t.Error("expected follow-up with non-matching value to fail")
			}

			// when: updating a second time against the already-updated golden file
			mtSecond := &mockT{}
			testastic.AssertHTML(mtSecond, expectedFile, `<div data-label="it's" data-re="a&quot;b'c">newer</div>`,
				testastic.Update())

			// then: repeated updates remain idempotent and keep valid quoting
			if mtSecond.failed {
				t.Fatalf("second update failed: %s", mtSecond.message)
			}

			secondContent, err := os.ReadFile(expectedFile)
			if err != nil {
				t.Fatalf("read second updated file: %v", err)
			}

			wantSecondTag := `<div data-label='{{oneOf "it&#39;s" "ok"}}' ` +
				`data-re='{{regex ` + "`a\"b&#39;c`" + `}}'>newer</div>`

			if !strings.Contains(string(secondContent), wantSecondTag) {
				t.Errorf("expected second update to contain %q, got:\n%s", wantSecondTag, secondContent)
			}
		})

	t.Run("embedded attribute matcher with both double and single quotes produces valid HTML and round-trips",
		func(t *testing.T) {
			t.Parallel()

			// given: expected HTML with embedded attribute matchers combining apostrophes and double quotes
			expectedFile := writeHTMLExpected(
				t,
				`<div data-msg='don&#39;t {{oneOf "can&#39;t" "won&#39;t"}}' `+
					`data-pair='{{oneOf "a" "b"}}-{{regex `+"`it&#39;s`"+`}}'>old</div>`,
			)
			actual := `<div data-msg="don't can't" data-pair="a-it's">new</div>`
			mt := &mockT{}

			// when: updating the expected HTML file
			testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

			// then: updated HTML keeps valid single-quoted attributes without double-escaping literals and round-trips
			if mt.failed {
				t.Fatalf("update failed: %s", mt.message)
			}

			content, err := os.ReadFile(expectedFile)
			if err != nil {
				t.Fatalf("read updated file: %v", err)
			}

			updated := string(content)
			wantTag := `<div data-msg='don&#39;t {{oneOf "can&#39;t" "won&#39;t"}}' ` +
				`data-pair='{{oneOf "a" "b"}}-{{regex ` + "`it&#39;s`" + `}}'>new</div>`

			if !strings.Contains(updated, wantTag) {
				t.Errorf("expected updated HTML to contain %q, got:\n%s", wantTag, updated)
			}

			attrs := parseRawHTMLDivAttrs(t, updated)
			if len(attrs) != 2 ||
				attrs[0].Key != "data-msg" || attrs[0].Val != `don't {{oneOf "can't" "won't"}}` ||
				attrs[1].Key != "data-pair" || attrs[1].Val != `{{oneOf "a" "b"}}-{{regex `+"`it's`"+`}}` {
				t.Errorf("expected two valid embedded attributes from raw HTML parse, got %+v", attrs)
			}

			verifySame := &mockT{}
			testastic.AssertHTML(verifySame, expectedFile, actual)

			if verifySame.failed {
				t.Errorf("follow-up with same actual failed: %s", verifySame.message)
			}

			verifyOther := &mockT{}
			testastic.AssertHTML(verifyOther, expectedFile, `<div data-msg="don't won't" data-pair="b-it's">new</div>`)

			if verifyOther.failed {
				t.Errorf("follow-up with alternative values failed: %s", verifyOther.message)
			}

			verifyMismatch := &mockT{}
			testastic.AssertHTML(verifyMismatch, expectedFile, `<div data-msg="don't will" data-pair="a-it's">new</div>`)

			if !verifyMismatch.failed {
				t.Error("expected follow-up with non-matching embedded value to fail")
			}
		})

	t.Run("encoded apostrophe decoding applies only inside single-quoted attributes", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with &#39; in single-quoted, double-quoted, boolean/unquoted-neighbor, and text sites
		expectedFile := writeHTMLExpected(
			t,
			`<div hidden tabindex=0 data-double="x='{{oneOf "&#39;" "ok"}}'" `+
				`data-status = '{{oneOf "it&#39;s" "ok"}}'><p>{{oneOf "&#39;" "plain"}}</p></div>`,
		)
		mtMatch := &mockT{}
		mtTextApostrophe := &mockT{}
		mtDoubleAttrApostrophe := &mockT{}

		// when: asserting with decoded apostrophe in the single-quoted attribute and literal &#39; elsewhere
		testastic.AssertHTML(
			mtMatch,
			expectedFile,
			`<div hidden="" tabindex="0" data-double="x='&amp;#39;'" data-status="it's"><p>&amp;#39;</p></div>`,
		)
		testastic.AssertHTML(
			mtTextApostrophe,
			expectedFile,
			`<div hidden="" tabindex="0" data-double="x='&amp;#39;'" data-status="it's"><p>'</p></div>`,
		)
		testastic.AssertHTML(
			mtDoubleAttrApostrophe,
			expectedFile,
			`<div hidden="" tabindex="0" data-double="x='''" data-status="it's"><p>&amp;#39;</p></div>`,
		)

		// then: only the single-quoted attribute matcher decodes &#39; to a literal apostrophe
		if mtMatch.failed {
			t.Errorf("expected single-quoted attribute matcher to decode &#39; and other sites to stay literal: %s",
				mtMatch.message)
		}

		if !mtTextApostrophe.failed {
			t.Error("expected text-node matcher &#39; not to be decoded as a literal apostrophe")
		}

		if !mtDoubleAttrApostrophe.failed {
			t.Error("expected double-quoted attribute matcher &#39; not to be decoded as a literal apostrophe")
		}
	})

	t.Run("SVG and MathML foreign-content tags round-trip single-quoted attribute matchers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with single-quoted matchers inside SVG title, after self-closing SVG title, and in MathML
		expectedFile := writeHTMLExpected(
			t,
			`<svg><title><span data-label='{{oneOf "it's" "ok"}}'>old</span></title></svg>`+
				`<svg><title/><rect data-label='{{oneOf "it&#39;s" "ok"}}'/></svg>`+
				`<math><annotation-xml encoding="text/html">`+
				`<span data-math='{{oneOf "can&#39;t" "ok"}}'>old</span>`+
				`</annotation-xml></math>`+
				`<div data-msg='{{oneOf "don&#39;t" "do"}}'>old</div>`,
		)
		actual := `<svg><title><span data-label="it's">new</span></title></svg>` +
			`<svg><title></title><rect data-label="it's"></rect></svg>` +
			`<math><annotation-xml encoding="text/html"><span data-math="can't">new</span></annotation-xml></math>` +
			`<div data-msg="don't">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file and re-asserting against the updated golden file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: update succeeds and follow-up assertions decode single-quoted matchers across foreign-content boundaries
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		verifySame := &mockT{}
		testastic.AssertHTML(verifySame, expectedFile, actual)

		if verifySame.failed {
			t.Errorf("follow-up with same actual failed: %s", verifySame.message)
		}

		verifyOther := &mockT{}
		testastic.AssertHTML(
			verifyOther,
			expectedFile,
			`<svg><title><span data-label="ok">new</span></title></svg>`+
				`<svg><title></title><rect data-label="ok"></rect></svg>`+
				`<math><annotation-xml encoding="text/html"><span data-math="ok">new</span></annotation-xml></math>`+
				`<div data-msg="do">new</div>`,
		)

		if verifyOther.failed {
			t.Errorf("follow-up with alternative values failed: %s", verifyOther.message)
		}

		verifyMismatch := &mockT{}
		testastic.AssertHTML(
			verifyMismatch,
			expectedFile,
			`<svg><title><span data-label="nope">new</span></title></svg>`+
				`<svg><title></title><rect data-label="it's"></rect></svg>`+
				`<math><annotation-xml encoding="text/html"><span data-math="can't">new</span></annotation-xml></math>`+
				`<div data-msg="don't">new</div>`,
		)

		if !verifyMismatch.failed {
			t.Error("expected follow-up with non-matching foreign-content attribute value to fail")
		}
	})

	t.Run("double-quoted attribute matcher containing literal &#39; round-trips across Update", func(t *testing.T) {
		t.Parallel()

		// given: double-quoted whole and embedded matchers containing literal &#39; and &amp;#39; alongside quotes
		expectedFile := writeHTMLExpected(
			t,
			`<div data-entity="{{oneOf "&#39;" "ok"}}" `+
				`data-mixed="don't {{oneOf "can't" "&#39;" "&amp;#39;"}} &amp;#39;">old</div>`,
		)
		actual := `<div data-entity="&amp;#39;" data-mixed="don't &amp;#39; &amp;#39;">new</div>`
		mt := &mockT{}

		// when: updating the expected HTML file
		testastic.AssertHTML(mt, expectedFile, actual, testastic.Update())

		// then: literal &#39; runs in matcher segments are escaped invertibly without altering literal segments
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read updated file: %v", err)
		}

		updated := string(content)
		wantTag := `<div data-entity='{{oneOf "&amp;#39;" "ok"}}' ` +
			`data-mixed='don&#39;t {{oneOf "can&#39;t" "&amp;#39;" "&amp;amp;#39;"}} &amp;#39;'>new</div>`

		if !strings.Contains(updated, wantTag) {
			t.Errorf("expected updated HTML to contain %q, got:\n%s", wantTag, updated)
		}

		attrs := parseRawHTMLDivAttrs(t, updated)
		if len(attrs) != 2 ||
			attrs[0].Key != "data-entity" || attrs[0].Val != `{{oneOf "&#39;" "ok"}}` ||
			attrs[1].Key != "data-mixed" || attrs[1].Val != `don't {{oneOf "can't" "&#39;" "&amp;#39;"}} &#39;` {
			t.Errorf("expected invertible raw HTML attribute values, got %+v", attrs)
		}

		verifySame := &mockT{}
		testastic.AssertHTML(verifySame, expectedFile, actual)

		if verifySame.failed {
			t.Errorf("follow-up with literal &#39; actual failed: %s", verifySame.message)
		}

		verifyApostropheCandidate := &mockT{}
		testastic.AssertHTML(
			verifyApostropheCandidate,
			expectedFile,
			`<div data-entity="ok" data-mixed="don't can't &amp;#39;">new</div>`,
		)

		if verifyApostropheCandidate.failed {
			t.Errorf("follow-up with apostrophe candidate failed: %s", verifyApostropheCandidate.message)
		}

		verifyDoubleAmpCandidate := &mockT{}
		testastic.AssertHTML(
			verifyDoubleAmpCandidate,
			expectedFile,
			`<div data-entity="ok" data-mixed="don't &amp;amp;#39; &amp;#39;">new</div>`,
		)

		if verifyDoubleAmpCandidate.failed {
			t.Errorf("follow-up with &amp;#39; candidate failed: %s", verifyDoubleAmpCandidate.message)
		}

		verifyApostropheRejected := &mockT{}
		testastic.AssertHTML(
			verifyApostropheRejected,
			expectedFile,
			`<div data-entity="'" data-mixed="don't &amp;#39; &amp;#39;">new</div>`,
		)

		if !verifyApostropheRejected.failed {
			t.Error("expected data-entity literal &#39; matcher not to match a literal apostrophe")
		}

		// when: updating a second time against the updated golden file
		mtSecond := &mockT{}
		testastic.AssertHTML(
			mtSecond,
			expectedFile,
			`<div data-entity="&amp;#39;" data-mixed="don't &amp;#39; &amp;#39;">newer</div>`,
			testastic.Update(),
		)

		// then: repeated update remains idempotent
		if mtSecond.failed {
			t.Fatalf("second update failed: %s", mtSecond.message)
		}

		secondContent, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("read second updated file: %v", err)
		}

		wantSecondTag := `<div data-entity='{{oneOf "&amp;#39;" "ok"}}' ` +
			`data-mixed='don&#39;t {{oneOf "can&#39;t" "&amp;#39;" "&amp;amp;#39;"}} &amp;#39;'>newer</div>`

		if !strings.Contains(string(secondContent), wantSecondTag) {
			t.Errorf("expected second update to contain %q, got:\n%s", wantSecondTag, secondContent)
		}
	})
}

func TestAssertHTML_PreserveWhitespaceDiff(t *testing.T) {
	t.Parallel()

	t.Run("inter-element whitespace mismatch shows visible diff markers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML without a space between adjacent inline elements
		expectedFile := writeHTMLExpected(t, `<div><span>a</span><span>b</span></div>`)
		mt := &mockT{}

		// when: asserting actual HTML that inserts a space with PreserveWhitespace
		testastic.AssertHTML(mt, expectedFile, `<div><span>a</span> <span>b</span></div>`,
			testastic.PreserveWhitespace())

		// then: the failure diff contains visible minus and plus lines for the whitespace difference
		if !mt.failed {
			t.Fatal("expected failure for inter-element whitespace mismatch")
		}

		wantDeleted := `- <html><head></head><body><div><span>a</span><span>b</span></div></body></html>`
		wantAdded := `+ <html><head></head><body><div><span>a</span> <span>b</span></div></body></html>`

		if !strings.Contains(mt.message, wantDeleted) || !strings.Contains(mt.message, wantAdded) {
			t.Errorf("expected visible diff lines %q and %q, got:\n%s", wantDeleted, wantAdded, mt.message)
		}
	})

	t.Run("RequireHTML inter-element whitespace mismatch shows visible diff markers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with a space between adjacent inline elements
		expectedFile := writeHTMLExpected(t, `<div><span>a</span> <span>b</span></div>`)
		mt := &mockT{}

		// when: requiring actual HTML that omits the space with PreserveWhitespace
		testastic.RequireHTML(mt, expectedFile, `<div><span>a</span><span>b</span></div>`,
			testastic.PreserveWhitespace())

		// then: RequireHTML fails fatally with visible minus and plus diff markers
		if !mt.failed || !mt.fatal {
			t.Fatalf("expected fatal failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}

		wantDeleted := `- <html><head></head><body><div><span>a</span> <span>b</span></div></body></html>`
		wantAdded := `+ <html><head></head><body><div><span>a</span><span>b</span></div></body></html>`

		if !strings.Contains(mt.message, wantDeleted) || !strings.Contains(mt.message, wantAdded) {
			t.Errorf("expected visible diff lines %q and %q, got:\n%s", wantDeleted, wantAdded, mt.message)
		}
	})

	t.Run("inline leading and trailing whitespace mismatch shows visible diff markers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with untrimmed text inside single and multi-child elements
		expectedFile := writeHTMLExpected(t, `<div><span> Hello </span><b>a</b>  mid  <b>b</b></div>`)
		mt := &mockT{}

		// when: asserting actual HTML with trimmed spaces using PreserveWhitespace
		testastic.AssertHTML(mt, expectedFile, `<div><span>Hello</span><b>a</b> mid <b>b</b></div>`,
			testastic.PreserveWhitespace())

		// then: the failure diff shows the exact leading and trailing whitespace difference
		if !mt.failed {
			t.Fatal("expected failure for leading and trailing whitespace mismatch")
		}

		wantDeleted := `- <html><head></head><body><div><span> Hello </span><b>a</b>  mid  <b>b</b></div></body></html>`
		wantAdded := `+ <html><head></head><body><div><span>Hello</span><b>a</b> mid <b>b</b></div></body></html>`

		if !strings.Contains(mt.message, wantDeleted) || !strings.Contains(mt.message, wantAdded) {
			t.Errorf("expected visible diff lines %q and %q, got:\n%s", wantDeleted, wantAdded, mt.message)
		}
	})

	t.Run("preformatted leading and trailing whitespace mismatch shows visible diff markers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML containing a pre block with indented lines and trailing spaces
		expectedFile := writeHTMLExpected(t, "<pre>  alpha\n  beta  </pre>")
		mt := &mockT{}

		// when: asserting actual HTML with different indentation inside the pre block
		testastic.AssertHTML(mt, expectedFile, "<pre>  alpha\nbeta</pre>",
			testastic.PreserveWhitespace())

		// then: the failure diff shows the differing preformatted line with minus and plus markers
		if !mt.failed {
			t.Fatal("expected failure for preformatted whitespace mismatch")
		}

		if !strings.Contains(mt.message, "-   beta  </pre></body></html>") ||
			!strings.Contains(mt.message, "+ beta</pre></body></html>") {
			t.Errorf("expected visible preformatted diff markers, got:\n%s", mt.message)
		}
	})

	t.Run("ignored comment or element splitting text nodes shows visible diff markers", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML whose ignored comment or element splits adjacent text nodes
		commentSplitFile := writeHTMLExpected(t, `<div>a<!-- c -->b</div>`)
		spaceSplitFile := writeHTMLExpected(t, `<div> <!-- c --> </div>`)
		elementSplitFile := writeHTMLExpected(t, `<div>a<script>x</script>b</div>`)

		// when: asserting against single-text-node actual HTML with PreserveWhitespace and ignore options
		mtComment := &mockT{}
		testastic.AssertHTML(mtComment, commentSplitFile, `<div>ab</div>`,
			testastic.PreserveWhitespace(), testastic.IgnoreHTMLComments())

		mtSpace := &mockT{}
		testastic.AssertHTML(mtSpace, spaceSplitFile, `<div><!-- c -->  </div>`,
			testastic.PreserveWhitespace(), testastic.IgnoreHTMLComments())

		mtElement := &mockT{}
		testastic.AssertHTML(mtElement, elementSplitFile, `<div>ab</div>`,
			testastic.PreserveWhitespace(), testastic.IgnoreElements("script"))

		// then: every failure diff surfaces the text-node boundary with visible minus and plus markers
		if !mtComment.failed ||
			!strings.Contains(mtComment.message, `-       "a"`) ||
			!strings.Contains(mtComment.message, `-       "b"`) ||
			!strings.Contains(mtComment.message, `+       "ab"`) {
			t.Errorf("expected structured diff for comment-split text nodes, got:\n%s", mtComment.message)
		}

		if !mtSpace.failed ||
			!strings.Contains(mtSpace.message, `-       " "`) ||
			!strings.Contains(mtSpace.message, `+       "  "`) {
			t.Errorf("expected structured diff for comment-split whitespace nodes, got:\n%s", mtSpace.message)
		}

		if !mtElement.failed ||
			!strings.Contains(mtElement.message, `-       "a"`) ||
			!strings.Contains(mtElement.message, `-       "b"`) ||
			!strings.Contains(mtElement.message, `+       "ab"`) {
			t.Errorf("expected structured diff for element-split text nodes, got:\n%s", mtElement.message)
		}
	})

	t.Run("default diff without PreserveWhitespace keeps pretty-printed formatting", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML without PreserveWhitespace enabled
		expectedFile := writeHTMLExpected(t, `<div><span>old</span></div>`)
		mt := &mockT{}

		// when: asserting differing HTML using default options
		testastic.AssertHTML(mt, expectedFile, `<div><span>new</span></div>`)

		// then: the failure diff retains indented pretty-printed lines
		if !mt.failed {
			t.Fatal("expected failure for text mismatch")
		}

		if !strings.Contains(mt.message, "-       <span>old</span>") ||
			!strings.Contains(mt.message, "+       <span>new</span>") {
			t.Errorf("expected pretty-printed indented diff, got:\n%s", mt.message)
		}
	})
}

func TestAssertHTML_PreserveWhitespaceUpdate(t *testing.T) {
	t.Parallel()

	t.Run("Update preserves inter-element and inline whitespace for immediate re-assertion", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file whose whitespace differs from actual HTML
		expectedFile := writeHTMLExpected(t, `<div><span>a</span><span>b</span><b>padded</b></div>`)
		actual := `<div><span>a</span> <span>b</span><b>  padded  </b></div>`
		mt := &mockT{}

		// when: updating the golden file with PreserveWhitespace enabled
		testastic.AssertHTML(mt, expectedFile, actual, testastic.PreserveWhitespace(), testastic.Update())

		// then: the updated file contains exact whitespace without synthetic indentation and passes re-assertion
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated file: %v", err)
		}

		want := `<html><head></head><body><div><span>a</span> <span>b</span><b>  padded  </b></div></body></html>`
		if string(content) != want {
			t.Errorf("expected updated HTML %q, got %q", want, string(content))
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, testastic.PreserveWhitespace())

		if verify.failed {
			t.Errorf("follow-up AssertHTML with PreserveWhitespace failed:\n%s", verify.message)
		}
	})

	t.Run("Update preserves leading newline inside preformatted elements", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and actual HTML with a double leading newline inside pre
		expectedFile := writeHTMLExpected(t, "<pre>old</pre>")
		actual := "<pre>\n\n  indented\n</pre>"
		mt := &mockT{}

		// when: updating the golden file with PreserveWhitespace enabled
		testastic.AssertHTML(mt, expectedFile, actual, testastic.PreserveWhitespace(), testastic.Update())

		// then: immediate re-assertion passes and a single leading newline still fails
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, testastic.PreserveWhitespace())

		if verify.failed {
			t.Errorf("follow-up AssertHTML with PreserveWhitespace failed:\n%s", verify.message)
		}

		mismatch := &mockT{}
		testastic.AssertHTML(mismatch, expectedFile, "<pre>\n  indented\n</pre>", testastic.PreserveWhitespace())

		if !mismatch.failed {
			t.Error("expected pre with one fewer leading newline to fail")
		}
	})

	t.Run("missing-file creation preserves whitespace for immediate re-assertion", func(t *testing.T) {
		t.Parallel()

		// given: a non-existent expected HTML file path and whitespace-sensitive actual HTML
		expectedFile := filepath.Join(t.TempDir(), "created.html")
		actual := `<!DOCTYPE html><html><head></head><body>` +
			`<div><script>  const ok = 1 < 2;  </script><span>a</span><br> <span>b</span></div>` +
			`</body></html><!-- after -->`
		mt := &mockT{}

		// when: creating the missing golden file with Update and PreserveWhitespace
		testastic.AssertHTML(mt, expectedFile, actual, testastic.PreserveWhitespace(), testastic.Update())

		// then: the created file matches the exact whitespace structure and passes immediate re-assertion
		if mt.failed {
			t.Fatalf("create failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read created file: %v", err)
		}

		if string(content) != actual {
			t.Errorf("expected created HTML %q, got %q", actual, string(content))
		}

		verify := &mockT{}
		testastic.AssertHTML(verify, expectedFile, actual, testastic.PreserveWhitespace())

		if verify.failed {
			t.Errorf("follow-up AssertHTML after creation failed:\n%s", verify.message)
		}
	})

	t.Run("matchers survive Update under PreserveWhitespace and re-assert cleanly", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with attribute, embedded text, whole text, and ignore matchers alongside significant spaces
		expectedFile := writeHTMLExpected(
			t,
			`<div><span data-id="{{anyUUID}}">  prefix {{anyString}}  </span> `+
				`<b>{{anyString}}</b> <i>{{ignore}}</i><span>old</span></div>`,
		)
		actual := `<div><span data-id="550e8400-e29b-41d4-a716-446655440000">  prefix hello  </span> ` +
			`<b>value</b> <i>anything</i><span>new</span></div>`
		mt := &mockT{}

		// when: updating the golden file with PreserveWhitespace enabled
		testastic.AssertHTML(mt, expectedFile, actual, testastic.PreserveWhitespace(), testastic.Update())

		// then: matchers and significant whitespace are preserved and follow-up assertions behave accurately
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated file: %v", err)
		}

		want := `<html><head></head><body><div><span data-id="{{anyUUID}}">  prefix {{anyString}}  </span> ` +
			`<b>{{anyString}}</b> <i>{{ignore}}</i><span>new</span></div></body></html>`
		if string(content) != want {
			t.Errorf("expected updated HTML %q, got %q", want, string(content))
		}

		verifySame := &mockT{}
		testastic.AssertHTML(verifySame, expectedFile, actual, testastic.PreserveWhitespace())

		if verifySame.failed {
			t.Errorf("follow-up with same actual failed:\n%s", verifySame.message)
		}

		verifyDifferent := &mockT{}
		testastic.AssertHTML(
			verifyDifferent,
			expectedFile,
			`<div><span data-id="660e8400-e29b-41d4-a716-446655440000">  prefix world  </span> `+
				`<b>other</b> <i>ignored</i><span>new</span></div>`,
			testastic.PreserveWhitespace(),
		)

		if verifyDifferent.failed {
			t.Errorf("follow-up with alternative matcher values failed:\n%s", verifyDifferent.message)
		}

		verifyWhitespaceMismatch := &mockT{}
		testastic.AssertHTML(
			verifyWhitespaceMismatch,
			expectedFile,
			`<div><span data-id="660e8400-e29b-41d4-a716-446655440000">prefix world</span>`+
				`<b>other</b> <i>ignored</i><span>new</span></div>`,
			testastic.PreserveWhitespace(),
		)

		if !verifyWhitespaceMismatch.failed {
			t.Error("expected whitespace mismatch against updated matcher golden file to fail")
		}
	})

	t.Run("whitespace-padded text matchers keep surrounding whitespace across Compare and Update", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML with whitespace-padded whole matchers, a pre block matcher, and a comment matcher
		expectedFile := writeHTMLExpected(
			t,
			"<div><span>  {{anyString}}  </span><b>  {{anyUUID}}  </b><i>  {{ignore}}  </i>"+
				"<pre>\n\n{{anyInt}}</pre><!-- {{anyUUID}} --><p>old</p></div>",
		)
		matchingActual := "<div><span>  hello  </span><b>  550e8400-e29b-41d4-a716-446655440000  </b>" +
			"<i>  anything  </i><pre>\n\n42</pre><!-- 550e8400-e29b-41d4-a716-446655440000 --><p>old</p></div>"
		updatedActual := "<div><span>  hello  </span><b>  550e8400-e29b-41d4-a716-446655440000  </b>" +
			"<i>  anything  </i><pre>\n\n42</pre><!-- 550e8400-e29b-41d4-a716-446655440000 --><p>new</p></div>"

		// when: asserting matching HTML, failing on missing whitespace, and updating the golden file
		mtPass := &mockT{}
		testastic.AssertHTML(mtPass, expectedFile, matchingActual, testastic.PreserveWhitespace())

		mtFail := &mockT{}
		testastic.AssertHTML(
			mtFail,
			expectedFile,
			"<div><span>hello</span><b>550e8400-e29b-41d4-a716-446655440000</b>"+
				"<i>anything</i><pre>\n42</pre><!-- 550e8400-e29b-41d4-a716-446655440000 --><p>old</p></div>",
			testastic.PreserveWhitespace(),
		)

		mtUpdate := &mockT{}
		testastic.AssertHTML(mtUpdate, expectedFile, updatedActual, testastic.PreserveWhitespace(), testastic.Update())

		// then: exact surrounding whitespace is enforced on assert and preserved across Update
		if mtPass.failed {
			t.Errorf("expected whitespace-padded matchers to pass, got:\n%s", mtPass.message)
		}

		if !mtFail.failed || !strings.Contains(mtFail.message, "- ") || !strings.Contains(mtFail.message, "+ ") {
			t.Errorf("expected missing whitespace around matchers to fail with diff markers, got:\n%s", mtFail.message)
		}

		if mtUpdate.failed {
			t.Fatalf("update failed: %s", mtUpdate.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated file: %v", err)
		}

		want := "<html><head></head><body><div><span>  {{anyString}}  </span><b>  {{anyUUID}}  </b>" +
			"<i>  {{ignore}}  </i><pre>\n\n{{anyInt}}</pre><!--{{anyUUID}}--><p>new</p></div></body></html>"
		if string(content) != want {
			t.Errorf("expected updated HTML %q, got %q", want, string(content))
		}

		verifyAlt := &mockT{}
		testastic.AssertHTML(
			verifyAlt,
			expectedFile,
			"<div><span>  world  </span><b>  660e8400-e29b-41d4-a716-446655440000  </b>"+
				"<i>  other  </i><pre>\n\n99</pre><!-- 660e8400-e29b-41d4-a716-446655440000 --><p>new</p></div>",
			testastic.PreserveWhitespace(),
		)

		if verifyAlt.failed {
			t.Errorf("follow-up with alternative whitespace-padded values failed:\n%s", verifyAlt.message)
		}

		verifyTrimmedFail := &mockT{}
		testastic.AssertHTML(
			verifyTrimmedFail,
			expectedFile,
			"<div><span>world</span><b>  660e8400-e29b-41d4-a716-446655440000  </b>"+
				"<i>  other  </i><pre>\n\n99</pre><!-- 660e8400-e29b-41d4-a716-446655440000 --><p>new</p></div>",
			testastic.PreserveWhitespace(),
		)

		if !verifyTrimmedFail.failed {
			t.Error("expected trimmed actual text to fail against updated whitespace-padded matcher")
		}

		verifyPreFail := &mockT{}
		testastic.AssertHTML(
			verifyPreFail,
			expectedFile,
			"<div><span>  world  </span><b>  660e8400-e29b-41d4-a716-446655440000  </b>"+
				"<i>  other  </i><pre>\n99</pre><!-- 660e8400-e29b-41d4-a716-446655440000 --><p>new</p></div>",
			testastic.PreserveWhitespace(),
		)

		if !verifyPreFail.failed {
			t.Error("expected pre missing leading newline to fail against updated pre matcher")
		}
	})

	t.Run("default Update without PreserveWhitespace keeps pretty-printed formatting", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file updated without PreserveWhitespace
		expectedFile := writeHTMLExpected(t, `<div><span>old</span></div>`)
		mt := &mockT{}

		// when: updating with default options
		testastic.AssertHTML(mt, expectedFile, `<div><span>a</span> <span>b</span></div>`, testastic.Update())

		// then: the updated golden file keeps indented multi-line pretty formatting
		if mt.failed {
			t.Fatalf("update failed: %s", mt.message)
		}

		content, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Fatalf("failed to read updated file: %v", err)
		}

		want := "<html>\n  <head></head>\n  <body>\n    <div>\n" +
			"      <span>a</span>\n      <span>b</span>\n    </div>\n  </body>\n</html>"
		if string(content) != want {
			t.Errorf("expected pretty-printed HTML %q, got %q", want, string(content))
		}
	})
}

func TestAssertHTML_PreserveWhitespaceEnvUpdate(t *testing.T) {
	t.Run("TESTASTIC_UPDATE=true updates and creates whitespace-preserved golden files", func(t *testing.T) {
		// given: TESTASTIC_UPDATE=true in the environment with an existing and a missing golden file
		t.Setenv("TESTASTIC_UPDATE", "true")

		existingFile := writeHTMLExpected(t, `<div><span>a</span><span>b</span></div>`)
		missingFile := filepath.Join(t.TempDir(), "missing.html")
		actual := `<div><span>a</span> <span>b</span></div>`

		// when: running AssertHTML with PreserveWhitespace against both files
		mtUpdate := &mockT{}
		testastic.AssertHTML(mtUpdate, existingFile, actual, testastic.PreserveWhitespace())

		mtCreate := &mockT{}
		testastic.AssertHTML(mtCreate, missingFile, actual, testastic.PreserveWhitespace())

		// then: both files are written in whitespace-preserving form and pass immediate re-assertion
		if mtUpdate.failed {
			t.Fatalf("env update failed: %s", mtUpdate.message)
		}

		if mtCreate.failed {
			t.Fatalf("env create failed: %s", mtCreate.message)
		}

		t.Setenv("TESTASTIC_UPDATE", "")

		verifyUpdate := &mockT{}
		testastic.AssertHTML(verifyUpdate, existingFile, actual, testastic.PreserveWhitespace())

		if verifyUpdate.failed {
			t.Errorf("follow-up after env update failed:\n%s", verifyUpdate.message)
		}

		verifyCreate := &mockT{}
		testastic.AssertHTML(verifyCreate, missingFile, actual, testastic.PreserveWhitespace())

		if verifyCreate.failed {
			t.Errorf("follow-up after env create failed:\n%s", verifyCreate.message)
		}
	})
}

func TestAssertHTML_HTMLFragment(t *testing.T) {
	t.Parallel()

	t.Run("tbody context preserves tr and td tags and rejects plain text", func(t *testing.T) {
		t.Parallel()

		// given: an expected table-row fragment file
		expectedFile := writeHTMLExpected(t, `<tr><td>Alice</td></tr>`)
		mtPass := &mockT{}
		mtFail := &mockT{}
		mtDefault := &mockT{}

		// when: comparing against matching row and plain text with HTMLFragment("tbody") and default AssertHTML
		testastic.AssertHTML(mtPass, expectedFile, `<tr><td>Alice</td></tr>`, testastic.HTMLFragment("tbody"))
		testastic.AssertHTML(mtFail, expectedFile, `Alice`, testastic.HTMLFragment("tbody"))
		testastic.AssertHTML(mtDefault, expectedFile, `Alice`)

		// then: tbody fragment passes on matching row, fails on plain text without document wrappers,
		// and default stays full-document
		if mtPass.failed {
			t.Errorf("expected matching table row fragment to pass, got:\n%s", mtPass.message)
		}

		if !mtFail.failed || mtFail.fatal {
			t.Fatalf("expected plain text to fail comparison under tbody fragment, got failed=%v fatal=%v",
				mtFail.failed, mtFail.fatal)
		}

		if !strings.Contains(mtFail.message, "<tr>") || !strings.Contains(mtFail.message, "<td>Alice</td>") {
			t.Errorf("expected diff to retain tr and td tags, got:\n%s", mtFail.message)
		}

		if strings.Contains(mtFail.message, "<html>") || strings.Contains(mtFail.message, "<body>") {
			t.Errorf("expected fragment diff without synthetic document wrappers, got:\n%s", mtFail.message)
		}

		if mtDefault.failed {
			t.Errorf("expected default full-document AssertHTML behavior to remain unchanged, got:\n%s",
				mtDefault.message)
		}
	})

	t.Run("supports common and custom context tags", func(t *testing.T) {
		t.Parallel()

		// given: expected fragment files for several parent element contexts
		cases := []struct {
			name       string
			contextTag string
			expected   string
			matching   string
			mismatch   string
		}{
			{
				name:       "uppercase TBODY context",
				contextTag: "TBODY",
				expected:   `<tr><td>Alice</td></tr><tr><td>Bob</td></tr>`,
				matching:   "<tr>\n  <td>Alice</td>\n</tr>\n<tr>\n  <td>Bob</td>\n</tr>",
				mismatch:   `<tr><td>Alice</td></tr>`,
			},
			{
				name:       "tr context for bare td cells",
				contextTag: "tr",
				expected:   `<td>Alice</td><td>30</td>`,
				matching:   `<td>Alice</td><td>30</td>`,
				mismatch:   `Alice30`,
			},
			{
				name:       "select context for option elements",
				contextTag: "select",
				expected:   `<option value="1">One</option><option value="2">Two</option>`,
				matching:   `<option value="1">One</option><option value="2">Two</option>`,
				mismatch:   `OneTwo`,
			},
			{
				name:       "ul context for list items",
				contextTag: "ul",
				expected:   `<li>First</li><li>Second</li>`,
				matching:   `<li>First</li><li>Second</li>`,
				mismatch:   `<li>First</li><li>Other</li>`,
			},
			{
				name:       "body context for mixed text and elements",
				contextTag: "body",
				expected:   `Hello <strong>World</strong>!`,
				matching:   `Hello <strong>World</strong>!`,
				mismatch:   `Hello <em>World</em>!`,
			},
			{
				name:       "custom element context",
				contextTag: "my-card",
				expected:   `<div class="title">Card</div>`,
				matching:   `<div class="title">Card</div>`,
				mismatch:   `<div class="title">Other</div>`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: an expected fragment file for this context
				path := writeHTMLExpected(t, tc.expected)
				mtPass := &mockT{}
				mtFail := &mockT{}

				// when: asserting matching and mismatching actual HTML with HTMLFragment
				testastic.AssertHTML(mtPass, path, tc.matching, testastic.HTMLFragment(tc.contextTag))
				testastic.AssertHTML(mtFail, path, tc.mismatch, testastic.HTMLFragment(tc.contextTag))

				// then: matching passes and mismatch fails without synthetic html/body wrappers
				if mtPass.failed {
					t.Errorf("expected match to pass, got:\n%s", mtPass.message)
				}

				if !mtFail.failed {
					t.Error("expected mismatch to fail")
				}

				if strings.Contains(mtFail.message, "<html>") || strings.Contains(mtFail.message, "<body>") {
					t.Errorf("expected no synthetic document wrapper in diff:\n%s", mtFail.message)
				}
			})
		}
	})

	t.Run("empty and whitespace-only fragments respect PreserveWhitespace", func(t *testing.T) {
		t.Parallel()

		// given: an empty expected fragment file
		path := writeHTMLExpected(t, "")
		mtNormalized := &mockT{}
		mtPreserved := &mockT{}

		// when: comparing whitespace-only actual input with and without PreserveWhitespace
		testastic.AssertHTML(mtNormalized, path, "   \n\t  ", testastic.HTMLFragment("body"))
		testastic.AssertHTML(mtPreserved, path, "   \n\t  ",
			testastic.HTMLFragment("body"),
			testastic.PreserveWhitespace(),
		)

		// then: normalized comparison passes while PreserveWhitespace fails
		if mtNormalized.failed {
			t.Errorf("expected whitespace-only fragment to match empty fragment by default, got:\n%s",
				mtNormalized.message)
		}

		if !mtPreserved.failed {
			t.Error("expected whitespace-only fragment to fail against empty fragment with PreserveWhitespace")
		}
	})

	t.Run("RequireHTML works with HTMLFragment", func(t *testing.T) {
		t.Parallel()

		// given: an expected table-row fragment file
		path := writeHTMLExpected(t, `<tr><td>Alice</td></tr>`)
		mtPass := &mockT{}
		mtFail := &mockT{}

		// when: calling RequireHTML with matching row and mismatched text
		testastic.RequireHTML(mtPass, path, `<tr><td>Alice</td></tr>`, testastic.HTMLFragment("tbody"))
		testastic.RequireHTML(mtFail, path, `Alice`, testastic.HTMLFragment("tbody"))

		// then: matching passes and mismatch fails fatally
		if mtPass.failed {
			t.Errorf("expected RequireHTML with HTMLFragment to pass, got:\n%s", mtPass.message)
		}

		if !mtFail.fatal {
			t.Errorf("expected RequireHTML mismatch with HTMLFragment to fail fatally, got failed=%v", mtFail.failed)
		}
	})

	t.Run("matchers, custom matchers, custom delimiters, and DisableMatchers work inside fragments", func(t *testing.T) {
		t.Parallel()

		// given: expected fragments exercising built-in, embedded, attribute, single-quoted, comment, and literal matchers
		rowPath := writeHTMLExpected(
			t,
			`<tr data-id="{{anyUUID}}" data-status='{{oneOf "active" "pending"}}' `+
				`data-literal="__TESTASTIC_HTML_MATCHER_0__">`+
				`<!-- row {{anyInt}} --><td>User: {{anyString}}</td><td>{{ignore}}</td></tr>`,
		)
		actualRow := `<tr data-id="550e8400-e29b-41d4-a716-446655440000" data-status="active" ` +
			`data-literal="__TESTASTIC_HTML_MATCHER_0__">` +
			`<!-- row 7 --><td>User: Alice</td><td>anything</td></tr>`

		customPath := writeHTMLExpected(t, `<tr><td>{{customTag}}</td></tr>`)
		delimPath := writeHTMLExpected(t, `<div>{{.Literal}} [[anyInt]]</div>`)
		disabledPath := writeHTMLExpected(t, `<div>{{anyString}}</div>`)

		var calls atomic.Int32

		customOpt := testastic.WithMatcher("customTag", func(_ string) (testastic.Matcher, error) {
			return architectureHTMLExactMatcher{want: "ok", calls: &calls}, nil
		})

		// when: asserting each fragment scenario
		mtRow := &mockT{}
		testastic.AssertHTML(mtRow, rowPath, actualRow, testastic.HTMLFragment("tbody"))

		mtCustom := &mockT{}
		testastic.AssertHTML(mtCustom, customPath, `<tr><td>ok</td></tr>`,
			testastic.HTMLFragment("tbody"), customOpt)

		mtDelim := &mockT{}
		testastic.AssertHTML(mtDelim, delimPath, `<div>{{.Literal}} 42</div>`,
			testastic.HTMLFragment("body"), testastic.WithDelimiters("[[", "]]"))

		mtDisabledPass := &mockT{}
		testastic.AssertHTML(mtDisabledPass, disabledPath, `<div>{{anyString}}</div>`,
			testastic.HTMLFragment("body"), testastic.DisableMatchers())

		mtDisabledFail := &mockT{}
		testastic.AssertHTML(mtDisabledFail, disabledPath, `<div>hello</div>`,
			testastic.HTMLFragment("body"), testastic.DisableMatchers())

		// then: all matching fragment assertions pass and literal mismatch fails
		if mtRow.failed {
			t.Errorf("expected fragment matchers to pass, got:\n%s", mtRow.message)
		}

		if mtCustom.failed || calls.Load() != 1 {
			t.Errorf("expected custom matcher in fragment to pass with 1 call, got failed=%v calls=%d:\n%s",
				mtCustom.failed, calls.Load(), mtCustom.message)
		}

		if mtDelim.failed {
			t.Errorf("expected custom delimiters in fragment to pass, got:\n%s", mtDelim.message)
		}

		if mtDisabledPass.failed {
			t.Errorf("expected DisableMatchers literal fragment to pass, got:\n%s", mtDisabledPass.message)
		}

		if !mtDisabledFail.failed {
			t.Error("expected DisableMatchers to reject non-literal value in fragment")
		}
	})

	t.Run("HTML path and ignore options resolve from fragment root", func(t *testing.T) {
		t.Parallel()

		// given: expected fragments with sibling rows, attributes, comments, and ignored elements
		rowsPath := writeHTMLExpected(
			t,
			`<!-- note --><tr data-id="1" data-tmp="a"><td>A</td><td>B</td></tr>`+
				`<tr data-id="2" data-tmp="b"><td>C</td><td>D</td></tr><script>old()</script>`,
		)

		// when: asserting with fragment-root paths and HTML ignore options
		mtAll := &mockT{}
		testastic.AssertHTML(
			mtAll,
			rowsPath,
			`<tr data-id="10" data-tmp="x"><td>B</td><td>A</td></tr>`+
				`<tr data-id="20" data-tmp="y"><td>D</td><td>C</td></tr><script>new()</script>`,
			testastic.HTMLFragment("tbody"),
			testastic.IgnoreHTMLComments(),
			testastic.IgnoreElements("script"),
			testastic.IgnoreAttributes("data-tmp"),
			testastic.IgnoreAttributeAt("tr@data-id"),
			testastic.IgnoreChildOrderAt("tr"),
		)

		mtIndexedAttrPass := &mockT{}
		testastic.AssertHTML(
			mtIndexedAttrPass,
			rowsPath,
			`<!-- note --><tr data-id="1" data-tmp="a"><td>A</td><td>B</td></tr>`+
				`<tr data-id="99" data-tmp="b"><td>C</td><td>D</td></tr><script>old()</script>`,
			testastic.HTMLFragment("tbody"),
			testastic.IgnoreAttributeAt("tr[1]@data-id"),
		)

		mtIndexedAttrFail := &mockT{}
		testastic.AssertHTML(
			mtIndexedAttrFail,
			rowsPath,
			`<!-- note --><tr data-id="99" data-tmp="a"><td>A</td><td>B</td></tr>`+
				`<tr data-id="2" data-tmp="b"><td>C</td><td>D</td></tr><script>old()</script>`,
			testastic.HTMLFragment("tbody"),
			testastic.IgnoreAttributeAt("tr[1]@data-id"),
		)

		mtIndexedElemPass := &mockT{}
		testastic.AssertHTML(
			mtIndexedElemPass,
			rowsPath,
			`<!-- note --><tr data-id="1" data-tmp="a"><td>A</td><td>B</td></tr>`+
				`<tr data-id="changed" data-tmp="changed"><td>X</td><td>Y</td></tr><script>old()</script>`,
			testastic.HTMLFragment("tbody"),
			testastic.IgnoreElementAt("tr[1]"),
		)

		mtIndexedElemFail := &mockT{}
		testastic.AssertHTML(
			mtIndexedElemFail,
			rowsPath,
			`<!-- note --><tr data-id="1" data-tmp="a"><td>A</td><td>B</td></tr>`+
				`<tr data-id="changed" data-tmp="b"><td>C</td><td>D</td></tr><script>old()</script>`,
			testastic.HTMLFragment("tbody"),
			testastic.IgnoreElementAt("tr"),
		)

		listPath := writeHTMLExpected(t, `<li>first</li><li>second</li>`)
		mtTopOrder := &mockT{}
		testastic.AssertHTML(mtTopOrder, listPath, `<li>second</li><li>first</li>`,
			testastic.HTMLFragment("ul"),
			testastic.IgnoreChildOrder(),
		)

		// then: unindexed and indexed fragment paths and global child order behave consistently
		if mtAll.failed {
			t.Errorf("expected combined fragment options to pass, got:\n%s", mtAll.message)
		}

		if mtIndexedAttrPass.failed {
			t.Errorf("expected IgnoreAttributeAt(tr[1]@data-id) to pass, got:\n%s", mtIndexedAttrPass.message)
		}

		if !mtIndexedAttrFail.failed {
			t.Error("expected IgnoreAttributeAt(tr[1]@data-id) not to ignore first tr")
		}

		if mtIndexedElemPass.failed {
			t.Errorf("expected IgnoreElementAt(tr[1]) to pass, got:\n%s", mtIndexedElemPass.message)
		}

		if !mtIndexedElemFail.failed {
			t.Error("expected IgnoreElementAt(tr) not to ignore second tr")
		}

		if mtTopOrder.failed {
			t.Errorf("expected IgnoreChildOrder on top-level fragment siblings to pass, got:\n%s", mtTopOrder.message)
		}
	})

	t.Run("missing-file creation and Update write fragments without html/head/body wrappers", func(t *testing.T) {
		t.Parallel()

		// given: a missing snippet path and an existing fragment file with passing and failing matchers
		dir := t.TempDir()
		createdDivPath := filepath.Join(dir, "created_div.html")
		createdRowPath := filepath.Join(dir, "created_row.html")
		updatedPath := filepath.Join(dir, "updated_row.html")
		writeTestFile(
			t,
			updatedPath,
			`<tr data-id="{{anyUUID}}" data-status='{{oneOf "active" "draft"}}'>`+
				`<td>{{anyInt}}</td><td>Alice</td><td>{{ignore}}</td></tr>`,
		)

		actualRow := `<tr data-id="550e8400-e29b-41d4-a716-446655440000" data-status="active">` +
			`<td>not-an-int</td><td>Bob</td><td>secret</td></tr>`

		// when: creating missing files and updating the existing fragment with Update()
		mtCreateDiv := &mockT{}
		testastic.AssertHTML(mtCreateDiv, createdDivPath, `<div class="card"><span>Hello</span></div>`,
			testastic.HTMLFragment("body"), testastic.Update())

		mtCreateRow := &mockT{}
		testastic.AssertHTML(mtCreateRow, createdRowPath, `<tr><td>Alice</td></tr>`,
			testastic.HTMLFragment("tbody"), testastic.Update())

		mtUpdate := &mockT{}
		testastic.AssertHTML(mtUpdate, updatedPath, actualRow,
			testastic.HTMLFragment("tbody"), testastic.Update())

		// then: files contain clean fragments without html/head/body, preserve passing matchers, and re-assert cleanly
		if mtCreateDiv.failed || mtCreateRow.failed || mtUpdate.failed {
			t.Fatalf("unexpected create/update failure: div=%q row=%q update=%q",
				mtCreateDiv.message, mtCreateRow.message, mtUpdate.message)
		}

		divBytes, err := os.ReadFile(createdDivPath)
		if err != nil {
			t.Fatalf("read created div file: %v", err)
		}

		wantDiv := "<div class=\"card\">\n  <span>Hello</span>\n</div>"
		if string(divBytes) != wantDiv {
			t.Errorf("expected created div fragment %q, got %q", wantDiv, string(divBytes))
		}

		rowBytes, err := os.ReadFile(createdRowPath)
		if err != nil {
			t.Fatalf("read created row file: %v", err)
		}

		wantRow := "<tr>\n  <td>Alice</td>\n</tr>"
		if string(rowBytes) != wantRow {
			t.Errorf("expected created row fragment %q, got %q", wantRow, string(rowBytes))
		}

		updatedBytes, err := os.ReadFile(updatedPath)
		if err != nil {
			t.Fatalf("read updated row file: %v", err)
		}

		wantUpdated := "<tr data-id=\"{{anyUUID}}\" data-status='{{oneOf \"active\" \"draft\"}}'>\n" +
			"  <td>not-an-int</td>\n" +
			"  <td>Bob</td>\n" +
			"  <td>{{ignore}}</td>\n" +
			"</tr>"
		if string(updatedBytes) != wantUpdated {
			t.Errorf("expected updated row fragment:\n%s\ngot:\n%s", wantUpdated, string(updatedBytes))
		}

		verifyUpdated := &mockT{}
		testastic.AssertHTML(verifyUpdated, updatedPath, actualRow, testastic.HTMLFragment("tbody"))

		if verifyUpdated.failed {
			t.Errorf("follow-up assertion on updated fragment failed:\n%s", verifyUpdated.message)
		}

		verifyAlt := &mockT{}
		testastic.AssertHTML(
			verifyAlt,
			updatedPath,
			`<tr data-id="660e8400-e29b-41d4-a716-446655440000" data-status="draft">`+
				`<td>not-an-int</td><td>Bob</td><td>different</td></tr>`,
			testastic.HTMLFragment("tbody"),
		)

		if verifyAlt.failed {
			t.Errorf("follow-up with alternative matcher values failed:\n%s", verifyAlt.message)
		}
	})

	t.Run("PreserveWhitespace works with HTMLFragment for create, update, and diff", func(t *testing.T) {
		t.Parallel()

		// given: a missing path and an existing fragment file with whitespace-sensitive markup
		dir := t.TempDir()
		createdPath := filepath.Join(dir, "created.html")
		updatedPath := filepath.Join(dir, "updated.html")
		writeTestFile(t, updatedPath, `<tr><td>a</td><td>b</td></tr>`)

		actual := `<tr><td>a</td> <td>  b  </td></tr>`

		// when: creating and updating with HTMLFragment and PreserveWhitespace
		mtCreate := &mockT{}
		testastic.AssertHTML(mtCreate, createdPath, actual,
			testastic.HTMLFragment("tbody"), testastic.PreserveWhitespace(), testastic.Update())

		mtUpdate := &mockT{}
		testastic.AssertHTML(mtUpdate, updatedPath, actual,
			testastic.HTMLFragment("tbody"), testastic.PreserveWhitespace(), testastic.Update())

		// then: both files preserve exact fragment whitespace without document wrappers and re-assert cleanly
		if mtCreate.failed || mtUpdate.failed {
			t.Fatalf("unexpected failure: create=%q update=%q", mtCreate.message, mtUpdate.message)
		}

		for _, p := range []string{createdPath, updatedPath} {
			got, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("read %s: %v", p, err)
			}

			if string(got) != actual {
				t.Errorf("%s: expected %q, got %q", p, actual, string(got))
			}

			verify := &mockT{}
			testastic.AssertHTML(verify, p, actual,
				testastic.HTMLFragment("tbody"), testastic.PreserveWhitespace())

			if verify.failed {
				t.Errorf("follow-up failed for %s:\n%s", p, verify.message)
			}
		}

		mtDiff := &mockT{}
		testastic.AssertHTML(mtDiff, updatedPath, `<tr><td>a</td><td>  b  </td></tr>`,
			testastic.HTMLFragment("tbody"), testastic.PreserveWhitespace())

		if !mtDiff.failed || strings.Contains(mtDiff.message, "<html>") {
			t.Errorf("expected fragment whitespace diff without html wrapper, got failed=%v:\n%s",
				mtDiff.failed, mtDiff.message)
		}
	})

	t.Run("raw-text fragment contexts preserve special characters without entity escaping", func(t *testing.T) {
		t.Parallel()

		// given: a missing golden file for a script fragment containing < and &
		dir := t.TempDir()
		scriptPath := filepath.Join(dir, "snippet.html")
		actual := `if (a < b && c > d) { console.log("ok"); }`

		// when: creating the fragment with HTMLFragment("script") and re-asserting
		mtCreate := &mockT{}
		testastic.AssertHTML(mtCreate, scriptPath, actual,
			testastic.HTMLFragment("script"), testastic.Update())

		verify := &mockT{}
		testastic.AssertHTML(verify, scriptPath, actual, testastic.HTMLFragment("script"))

		// then: the file stores unescaped script text and re-asserts cleanly
		if mtCreate.failed {
			t.Fatalf("create failed: %s", mtCreate.message)
		}

		content, err := os.ReadFile(scriptPath)
		if err != nil {
			t.Fatalf("read script fragment: %v", err)
		}

		if string(content) != actual {
			t.Errorf("expected raw script fragment %q, got %q", actual, string(content))
		}

		if verify.failed {
			t.Errorf("re-assertion of script fragment failed:\n%s", verify.message)
		}
	})
}

func TestAssertHTML_HTMLFragmentEnvUpdate(t *testing.T) {
	t.Run("TESTASTIC_UPDATE=true updates and creates fragments without document wrappers", func(t *testing.T) {
		// given: TESTASTIC_UPDATE=true with an existing and a missing fragment file
		t.Setenv("TESTASTIC_UPDATE", "true")

		existingFile := writeHTMLExpected(t, `<option value="1">Old</option>`)
		missingFile := filepath.Join(t.TempDir(), "missing.html")
		actual := `<option value="1">One</option>`

		// when: running AssertHTML with HTMLFragment("select")
		mtUpdate := &mockT{}
		testastic.AssertHTML(mtUpdate, existingFile, actual, testastic.HTMLFragment("select"))

		mtCreate := &mockT{}
		testastic.AssertHTML(mtCreate, missingFile, actual, testastic.HTMLFragment("select"))

		// then: both files contain bare option fragments and pass immediate re-assertion
		if mtUpdate.failed || mtCreate.failed {
			t.Fatalf("unexpected env update failure: update=%q create=%q", mtUpdate.message, mtCreate.message)
		}

		t.Setenv("TESTASTIC_UPDATE", "")

		for _, p := range []string{existingFile, missingFile} {
			got, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("read %s: %v", p, err)
			}

			if string(got) != actual {
				t.Errorf("%s: expected %q, got %q", p, actual, string(got))
			}

			verify := &mockT{}
			testastic.AssertHTML(verify, p, actual, testastic.HTMLFragment("select"))

			if verify.failed {
				t.Errorf("re-assertion failed for %s:\n%s", p, verify.message)
			}
		}
	})
}

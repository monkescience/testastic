package testastic_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monkescience/testastic"
)

func TestAssertJSON(t *testing.T) {
	t.Parallel()

	t.Run("exact match", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with exact values
		// when: asserting with matching JSON
		// then: the test passes without failure
		testastic.AssertJSON(t, "testdata/json/exact_match.json", `{"name": "Alice", "age": 30, "active": true}`)
	})

	t.Run("rejects actual JSON with trailing content", func(t *testing.T) {
		t.Parallel()

		// given: a valid expected JSON file
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"name":"Alice"}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: asserting actual JSON with trailing garbage
		testastic.AssertJSON(mt, expectedFile, `{"name":"Alice"} trailing`)

		// then: parsing fails instead of accepting the first JSON value
		if !mt.failed {
			t.Error("expected trailing actual JSON content to fail")
		}

		if !strings.Contains(mt.message, "failed to parse actual JSON") {
			t.Errorf("expected actual JSON parse error, got: %s", mt.message)
		}
	})

	t.Run("rejects expected JSON with trailing content", func(t *testing.T) {
		t.Parallel()

		// given: an expected file with trailing garbage after valid JSON
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"name":"Alice"} trailing`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: asserting matching actual JSON
		testastic.AssertJSON(mt, expectedFile, `{"name":"Alice"}`)

		// then: parsing fails instead of accepting the first JSON value
		if !mt.failed {
			t.Error("expected trailing expected JSON content to fail")
		}

		if !strings.Contains(mt.message, "failed to parse expected file as JSON") {
			t.Errorf("expected expected-file JSON parse error, got: %s", mt.message)
		}
	})

	t.Run("mismatch", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and non-matching actual JSON
		mt := &mockT{}
		actual := `{"name": "Bob", "age": 25}`

		// when: asserting with mismatched JSON
		testastic.AssertJSON(mt, "testdata/json/mismatch.json", actual)

		// then: the test fails and diff mentions the differing fields
		if !mt.failed {
			t.Error("expected test to fail")
		}

		if !strings.Contains(mt.message, `"name"`) {
			t.Errorf("expected diff to mention name field, got: %s", mt.message)
		}

		if !strings.Contains(mt.message, `"age"`) {
			t.Errorf("expected diff to mention age field, got: %s", mt.message)
		}
	})

	t.Run("with anyString matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with anyString matcher
		// when: asserting with any string value for id
		actual := `{"id": "abc-123-xyz", "name": "Alice"}`

		// then: the test passes (matcher accepts any string)
		testastic.AssertJSON(t, "testdata/json/with_anystring.json", actual)
	})

	t.Run("literal matcher prefix", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON containing a literal value in the matcher namespace
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"value":"__TESTASTIC_MATCHER_literal"}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: comparing the identical literal value
		testastic.AssertJSON(mt, expectedFile, `{"value":"__TESTASTIC_MATCHER_literal"}`)

		// then: the literal is not interpreted as an internal placeholder
		if mt.failed {
			t.Errorf("expected literal matcher prefix to compare normally, got: %s", mt.message)
		}
	})

	t.Run("literal matcher placeholder does not resolve", func(t *testing.T) {
		t.Parallel()

		// given: a literal matching the first generated placeholder and a real matcher
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile,
			[]byte(`{"literal":"__TESTASTIC_MATCHER_0__","dynamic":"{{anyString}}"}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: the literal differs while the real matcher succeeds
		testastic.AssertJSON(mt, expectedFile, `{"literal":"different","dynamic":"value"}`)

		// then: the literal remains a literal and causes a mismatch
		if !mt.failed {
			t.Error("expected generated-placeholder-like literal to remain literal")
		}
	})

	t.Run("whitespace-only matcher directive is fatal", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with a whitespace-only matcher directive
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"value":"{{ }}"}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: asserting against the expected file
		testastic.AssertJSON(mt, expectedFile, `{"value":"anything"}`)

		// then: the invalid directive fails fatally
		if !mt.fatal {
			t.Errorf("expected whitespace-only directive to be fatal, got: %s", mt.message)
		}
	})

	t.Run("with anyInt matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with anyInt matcher
		// when: asserting with any integer value for count
		actual := `{"count": 42, "name": "test"}`

		// then: the test passes (matcher accepts any integer)
		testastic.AssertJSON(t, "testdata/json/with_anyint.json", actual)
	})

	t.Run("with ignore matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with ignore matchers
		// when: asserting with any values for ignored fields
		actual := `{"id": 12345, "timestamp": "2024-01-15T10:30:00Z", "name": "Alice"}`

		// then: the test passes (ignored fields are not compared)
		testastic.AssertJSON(t, "testdata/json/with_ignore.json", actual)
	})

	t.Run("with regex matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with regex matcher
		// when: asserting with a value matching the regex pattern
		actual := `{"email": "alice@example.com"}`

		// then: the test passes (value matches regex)
		testastic.AssertJSON(t, "testdata/json/with_regex.json", actual)
	})

	t.Run("with regex matcher containing braces", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with regex containing braces
		// when: asserting with a value matching the regex pattern
		actual := `{"date": "2024-01-15"}`

		// then: the test passes (value matches regex with quantifiers)
		testastic.AssertJSON(t, "testdata/json/with_regex_braces.json", actual)
	})

	t.Run("with oneOf matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with oneOf matcher
		// when: asserting with a value from the allowed set
		actual := `{"status": "active"}`

		// then: the test passes (value is one of the allowed values)
		testastic.AssertJSON(t, "testdata/json/with_oneof.json", actual)
	})

	t.Run("nested objects", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with nested objects and matchers
		// when: asserting with matching nested structure
		actual := `{"user": {"id": "usr-123", "profile": {"name": "Alice", "age": 30}}}`

		// then: the test passes (nested structure matches)
		testastic.AssertJSON(t, "testdata/json/nested.json", actual)
	})

	t.Run("arrays", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with arrays
		// when: asserting with matching array content and order
		actual := `{"items": [{"id": 1, "name": "first"}, {"id": 2, "name": "second"}]}`

		// then: the test passes (array matches exactly)
		testastic.AssertJSON(t, "testdata/json/arrays.json", actual)
	})

	t.Run("ignore array order", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with an array
		// when: asserting with same elements in different order using IgnoreArrayOrder
		actual := `{"tags": ["c", "a", "b"]}`

		// then: the test passes (order is ignored)
		testastic.AssertJSON(t, "testdata/json/array_order.json", actual, testastic.IgnoreArrayOrder())
	})

	t.Run("ignore array order at", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with ordered and unordered arrays
		// when: asserting with different order only in the unordered array
		actual := `{"ordered": [1, 2, 3], "unordered": ["c", "a", "b"]}`

		// then: the test passes (order ignored only at specified path)
		testastic.AssertJSON(t, "testdata/json/array_order_at.json", actual, testastic.IgnoreArrayOrderAt("$.unordered"))
	})

	t.Run("ignore array order backtracks broad matchers", func(t *testing.T) {
		t.Parallel()

		// given: a broad matcher before a more specific expected object
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"items":["{{anyValue}}",{"id":1}]}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}
		actual := `{"items":[{"id":1},"anything"]}`

		// when: comparing the array without considering order
		testastic.AssertJSON(mt, expectedFile, actual, testastic.IgnoreArrayOrderAt("$.items"))

		// then: the broad matcher does not consume the only value needed by the specific object
		if mt.failed {
			t.Errorf("expected no failure with backtracking unordered match, got: %s", mt.message)
		}
	})

	t.Run("ignore fields", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with fields to ignore
		// when: asserting with different values for ignored fields
		actual := `{"id": "different", "name": "Alice", "timestamp": "2024-12-15"}`

		// then: the test passes (specified fields are ignored)
		testastic.AssertJSON(t, "testdata/json/ignore_fields.json", actual, testastic.IgnoreFields("id", "timestamp"))
	})

	t.Run("from struct", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and a Go struct with matching data
		type User struct {
			Name string `json:"name"`
			Age  int    `json:"age"`
		}

		actual := User{Name: "StructUser", Age: 35}

		// when: asserting with the struct as actual value
		// then: the test passes (struct is serialized and matches)
		testastic.AssertJSON(t, "testdata/json/struct.json", actual)
	})

	t.Run("from reader", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and an io.Reader with matching content
		actual := bytes.NewReader([]byte(`{"name": "Reader User"}`))

		// when: asserting with the io.Reader as actual value
		// then: the test passes (reader content matches)
		testastic.AssertJSON(t, "testdata/json/reader.json", actual)
	})

	t.Run("from bytes", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and matching JSON bytes
		actual := []byte(`{"name": "Alice", "age": 30, "active": true}`)

		// when: asserting with []byte as actual input
		// then: the test passes without failure
		testastic.AssertJSON(t, "testdata/json/exact_match.json", actual)
	})

	t.Run("extra field", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file without an extra field
		mt := &mockT{}
		actual := `{"name": "Alice", "extra": "field"}`

		// when: asserting with JSON containing an extra field
		testastic.AssertJSON(mt, "testdata/json/extra_field.json", actual)

		// then: the test fails and diff mentions the extra field
		if !mt.failed {
			t.Error("expected test to fail due to extra field")
		}

		if !strings.Contains(mt.message, `"extra"`) {
			t.Errorf("expected diff to mention extra field, got: %s", mt.message)
		}
	})

	t.Run("large integer mismatch", func(t *testing.T) {
		t.Parallel()

		// given: adjacent integers above float64's exact integer range
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`{"id":9007199254740992}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: asserting with a different integer that rounds to the same float64
		testastic.AssertJSON(mt, expectedFile, `{"id":9007199254740993}`)

		// then: the assertion detects the numeric mismatch
		if !mt.failed {
			t.Error("expected large integer mismatch to fail")
		}
	})

	t.Run("missing field", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with a field that actual lacks
		mt := &mockT{}

		// when: asserting with JSON missing the age field
		testastic.AssertJSON(mt, "testdata/json/missing_field.json", `{"name": "Alice"}`)

		// then: the test fails and diff mentions the missing field
		if !mt.failed {
			t.Error("expected test to fail due to missing field")
		}

		if !strings.Contains(mt.message, `"age"`) {
			t.Errorf("expected diff to mention age field, got: %s", mt.message)
		}
	})

	t.Run("with message", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and mismatched actual JSON
		mt := &mockT{}
		actual := `{"name": "Bob", "age": 25}`

		// when: asserting with a custom message
		testastic.AssertJSON(mt, "testdata/json/mismatch.json", actual, testastic.WithMessage("custom json message"))

		// then: the failure includes the custom message
		if !mt.failed {
			t.Error("expected test to fail")
		}

		if !strings.Contains(mt.message, "custom json message") {
			t.Errorf("expected custom message in failure, got: %s", mt.message)
		}
	})
}

func TestAssertJSON_UnsupportedOptions(t *testing.T) {
	t.Parallel()

	t.Run("html options rejected", func(t *testing.T) {
		t.Parallel()

		// given: HTML-only options passed to AssertJSON
		mt := &mockT{}
		actual := `{"name": "Alice Unsupported", "age": 32, "active": false}`

		// when: asserting with unsupported options
		testastic.AssertJSON(mt, "testdata/json/exact_match_unsupported_options.json", actual,
			testastic.IgnoreHTMLComments(), testastic.PreserveWhitespace())

		// then: the test fatals with a message listing both unsupported options
		if !mt.fatal {
			t.Error("expected fatal error for unsupported options")
		}

		expectedMsg := "testastic: unsupported options for AssertJSON: IgnoreHTMLComments, PreserveWhitespace"
		if mt.message != expectedMsg {
			t.Errorf("expected message %q, got: %q", expectedMsg, mt.message)
		}
	})

	t.Run("supported options accepted", func(t *testing.T) {
		t.Parallel()

		// given: supported options for AssertJSON
		actual := `{"name": "Alice Supported", "age": 31, "active": true}`

		// when: asserting with IgnoreFields
		// then: the test passes without unsupported option error
		testastic.AssertJSON(t, "testdata/json/exact_match_supported_options.json", actual,
			testastic.IgnoreFields("nonexistent"))
	})
}

func TestAssertJSON_UnorderedArrayHonorsPathScopedIgnore(t *testing.T) {
	t.Parallel()

	// given: an unordered array whose element differs only in a path-ignored field
	expectedFile := filepath.Join(t.TempDir(), "unordered.json")

	err := os.WriteFile(expectedFile, []byte(`{"items":[{"name":"a","secret":"x"}]}`), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}
	actual := `{"items":[{"name":"a","secret":"y"}]}`

	// when: comparing with array order ignored and the field ignored at its path
	testastic.AssertJSON(mt, expectedFile, actual,
		testastic.IgnoreArrayOrderAt("$.items"),
		testastic.IgnoreFields("$.items[0].secret"),
	)

	// then: the path-scoped ignore applies just as it does for ordered arrays
	if mt.failed {
		t.Errorf("expected path-scoped ignore to apply in unordered array, got: %s", mt.message)
	}
}

func TestAssertJSON_MatchedMatcherNotShownAsDiff(t *testing.T) {
	t.Parallel()

	// given: an expected file where one field is a matcher the actual satisfies
	expectedFile := filepath.Join(t.TempDir(), "matcher.json")

	err := os.WriteFile(expectedFile, []byte(`{"id":"{{anyInt}}","name":"x"}`), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}

	// when: only the non-matcher field actually differs
	testastic.AssertJSON(mt, expectedFile, `{"id":5,"name":"y"}`)

	// then: the failure is reported but the matched matcher is not rendered as a change
	if !mt.failed {
		t.Fatal("expected a difference for the name field")
	}

	if strings.Contains(mt.message, "{{anyInt}}") {
		t.Errorf("matched matcher should not appear in the diff, got: %s", mt.message)
	}
}

func TestAssertJSON_MatchedUnorderedArrayNotShownAsDiff(t *testing.T) {
	t.Parallel()

	// given: an unordered array that needs cross-index matcher correspondence
	expectedFile := filepath.Join(t.TempDir(), "matcher.json")

	err := os.WriteFile(expectedFile,
		[]byte(`{"items":["a","{{anyString}}"],"status":"expected"}`), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}

	// when: only a field outside the successfully matched array differs
	testastic.AssertJSON(mt, expectedFile, `{"items":["z","a"],"status":"actual"}`,
		testastic.IgnoreArrayOrderAt("$.items"))

	// then: the failure does not render the unordered array as changed
	if !mt.failed {
		t.Fatal("expected a difference for the status field")
	}

	falseArrayChange := false

	for line := range strings.SplitSeq(mt.message, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-") && strings.TrimSpace(strings.TrimPrefix(line, "-")) == `"a",` {
			falseArrayChange = true
		}

		if strings.HasPrefix(line, "+") && strings.TrimSpace(strings.TrimPrefix(line, "+")) == `"z",` {
			falseArrayChange = true
		}
	}

	if falseArrayChange {
		t.Errorf("matched unordered array should not appear changed in the diff, got: %s", mt.message)
	}
}

func TestAssertJSON_PartialUnorderedArrayDiffUsesMatchedElements(t *testing.T) {
	t.Parallel()

	// given: an unordered array with two matches and one changed element
	expectedFile := filepath.Join(t.TempDir(), "matcher.json")

	err := os.WriteFile(expectedFile,
		[]byte(`{"items":["a","{{anyString}}","b"]}`), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}

	// when: matched elements move while the remaining element changes
	testastic.AssertJSON(mt, expectedFile, `{"items":["z","a","c"]}`,
		testastic.IgnoreArrayOrderAt("$.items"))

	// then: only the unmatched element pair appears changed
	if !mt.failed {
		t.Fatal("expected an unordered array difference")
	}

	falseArrayChange := false

	for line := range strings.SplitSeq(mt.message, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-") && strings.TrimSpace(strings.TrimPrefix(line, "-")) == `"a",` {
			falseArrayChange = true
		}

		if strings.HasPrefix(line, "+") && strings.TrimSpace(strings.TrimPrefix(line, "+")) == `"z",` {
			falseArrayChange = true
		}
	}

	if falseArrayChange {
		t.Errorf("matched unordered elements should not appear changed, got: %s", mt.message)
	}

	if !strings.Contains(mt.message, `"b"`) || !strings.Contains(mt.message, `"c"`) {
		t.Errorf("expected the unmatched element pair in the diff, got: %s", mt.message)
	}
}

func TestAssertJSON_UpdateReplacesFailingRootMatcher(t *testing.T) {
	t.Parallel()

	// given: an expected file whose entire body is a string matcher
	expectedFile := filepath.Join(t.TempDir(), "root.json")

	err := os.WriteFile(expectedFile, []byte(`"{{anyString}}"`), 0o644)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	mt := &mockT{}

	// when: updating with an actual value the root matcher rejects
	testastic.AssertJSON(mt, expectedFile, "42", testastic.Update())

	// then: the failing root matcher is replaced with the actual value and passes immediately
	if mt.failed {
		t.Fatalf("update should succeed: %s", mt.message)
	}

	content, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("failed to read updated expected file: %v", err)
	}

	if string(content) != "42\n" {
		t.Errorf("got content %q, want %q", string(content), "42\n")
	}

	verify := &mockT{}
	testastic.AssertJSON(verify, expectedFile, "42")

	if verify.failed {
		t.Errorf("updated JSON should pass immediately: %s", verify.message)
	}
}

func TestAssertJSONUnorderedNumericRepresentations(t *testing.T) {
	t.Parallel()

	for _, scenario := range []struct {
		name     string
		actual   string
		wantFail bool
	}{
		{"equivalent spellings", `[1e0,9007199254740993,-0,1.0,-2]`, false},
		{"different duplicate counts", `[1,9007199254740993,0,-2,-2]`, true},
		{"different large integer", `[1,9007199254740992,0,1,-2]`, true},
		{"string is not a number", `[1,9007199254740993,0,"1",-2]`, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()

			// given: an expected JSON array of numbers with varying numeric representations
			path := filepath.Join(t.TempDir(), "expected.json")

			err := os.WriteFile(path, []byte(`[0,1,1,-2,9007199254740993]`), 0o600)
			if err != nil {
				t.Fatalf("failed to write expected file: %v", err)
			}

			mt := &mockT{}

			// when: comparing with IgnoreArrayOrder
			testastic.AssertJSON(mt, path, scenario.actual, testastic.IgnoreArrayOrder())

			// then: the failure outcome matches the scenario expectation
			if mt.failed != scenario.wantFail {
				t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, scenario.wantFail, mt.message)
			}
		})
	}
}

func TestAssertJSON_OverlappingQuotedMatchersFailWithoutPanic(t *testing.T) {
	t.Parallel()

	const malformed = `{"a": "{{anyString}}"{{anyString}}"}`

	t.Run("AssertJSON reports fatal parse error", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with adjacent overlapping quoted matcher directives
		expectedFile := filepath.Join(t.TempDir(), "malformed.json")
		writeTestFile(t, expectedFile, malformed)

		mt := &mockT{}

		// when: asserting JSON against the malformed expected file
		assertNoPanic(t, func() {
			testastic.AssertJSON(mt, expectedFile, `{"a": "value"}`)
		})

		// then: AssertJSON fails fatally with a JSON parse error and does not panic
		if !mt.fatal {
			t.Fatalf("expected fatal parse error, got failed=%v fatal=%v message=%q", mt.failed, mt.fatal, mt.message)
		}

		if !strings.Contains(mt.message, "failed to parse expected file as JSON") {
			t.Errorf("expected JSON parse error message, got: %s", mt.message)
		}
	})

	t.Run("RequireJSON reports fatal parse error", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with adjacent overlapping quoted matcher directives
		expectedFile := filepath.Join(t.TempDir(), "malformed.json")
		writeTestFile(t, expectedFile, malformed)

		mt := &mockT{}

		// when: requiring JSON against the malformed expected file
		assertNoPanic(t, func() {
			testastic.RequireJSON(mt, expectedFile, `{"a": "value"}`)
		})

		// then: RequireJSON fails fatally with a JSON parse error and does not panic
		if !mt.fatal {
			t.Fatalf("expected fatal parse error, got failed=%v fatal=%v message=%q", mt.failed, mt.fatal, mt.message)
		}

		if !strings.Contains(mt.message, "failed to parse expected file as JSON") {
			t.Errorf("expected JSON parse error message, got: %s", mt.message)
		}
	})

	t.Run("valid matchers and quote-containing delimiters continue to parse", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON files using whole-quoted, embedded, and quote-containing custom delimiters
		dir := t.TempDir()
		standardFile := filepath.Join(dir, "standard.json")
		writeTestFile(t, standardFile, `{"whole":"{{anyInt}}","embedded":"{{anyString}}{{anyInt}}"}`)

		quotedDelimFile := filepath.Join(dir, "quoted_delim.json")
		writeTestFile(t, quotedDelimFile, `{"count":":"anyInt!!"}`)

		// when: asserting matching JSON values against both expected files
		// then: both assertions pass without error
		testastic.AssertJSON(t, standardFile, `{"whole":42,"embedded":"abc123"}`)
		testastic.AssertJSON(t, quotedDelimFile, `{"count":42}`, testastic.WithDelimiters(`:"`, `!!`))
	})
}

func TestAssertJSON_MatcherInObjectKey(t *testing.T) {
	t.Parallel()

	keyCases := []struct {
		name            string
		expected        string
		actual          string
		wantMatcherExpr string
	}{
		{
			name:            "whole-key matcher",
			expected:        `{"{{anyString}}": "val"}`,
			actual:          `{"key": "val"}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
		{
			name:            "prefix embedded matcher in key",
			expected:        `{"prefix-{{anyString}}": "val"}`,
			actual:          `{"prefix-abc": "val"}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
		{
			name:            "suffix embedded matcher in key",
			expected:        `{"{{anyString}}-suffix": "val"}`,
			actual:          `{"abc-suffix": "val"}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
		{
			name:            "multiple embedded matchers in key",
			expected:        `{"a-{{anyInt}}-{{anyString}}": "val"}`,
			actual:          `{"a-42-ok": "val"}`,
			wantMatcherExpr: `"{{anyInt}}"`,
		},
		{
			name:            "embedded matcher in key with escaped quote and whitespace before colon",
			expected:        "{\"pre\\\"-{{anyString}}\" \n\t : \"val\"}",
			actual:          `{"pre\"-abc": "val"}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
		{
			name:            "embedded matcher in key followed by escaped quote",
			expected:        `{"{{anyString}}-\"post" : "val"}`,
			actual:          `{"abc-\"post": "val"}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
		{
			name:            "embedded matcher with escaped quotes inside key",
			expected:        `{"prefix-{{oneOf \"a\" \"b\"}}": "val"}`,
			actual:          `{"prefix-a": "val"}`,
			wantMatcherExpr: `"{{oneOf \"a\" \"b\"}}"`,
		},
		{
			name:            "embedded matcher in nested object key",
			expected:        `{"outer": {"prefix-{{anyString}}": "val"}}`,
			actual:          `{"outer": {"prefix-abc": "val"}}`,
			wantMatcherExpr: `"{{anyString}}"`,
		},
	}

	for _, tc := range keyCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: an expected JSON file with a matcher in an object key
			expectedFile := filepath.Join(t.TempDir(), "expected.json")
			writeTestFile(t, expectedFile, tc.expected)

			mt := &mockT{}

			// when: asserting JSON against the expected file
			testastic.AssertJSON(mt, expectedFile, tc.actual)

			// then: it fails fatally with the map-key error naming the offending matcher and no placeholder leak
			if !mt.fatal {
				t.Fatalf("expected fatal error, got failed=%v fatal=%v message=%q", mt.failed, mt.fatal, mt.message)
			}

			if !strings.Contains(mt.message, "matchers are not supported in map keys") {
				t.Errorf("expected map-key matcher error, got: %s", mt.message)
			}

			if !strings.Contains(mt.message, tc.wantMatcherExpr) {
				t.Errorf("expected error to name matcher %s, got: %s", tc.wantMatcherExpr, mt.message)
			}

			if strings.Contains(mt.message, "decode JSON") {
				t.Errorf("expected map-key error instead of JSON decode error, got: %s", mt.message)
			}

			if strings.Contains(mt.message, "__TESTASTIC_") {
				t.Errorf("internal placeholder leaked in error: %s", mt.message)
			}
		})
	}

	t.Run("embedded matcher in string value containing colon matches normally", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON files with embedded matchers inside string values containing colons
		dir := t.TempDir()
		colonAfterFile := filepath.Join(dir, "colon_after.json")
		colonBeforeFile := filepath.Join(dir, "colon_before.json")

		writeTestFile(t, colonAfterFile, `{"msg": "prefix-{{anyString}}: ok"}`)
		writeTestFile(t, colonBeforeFile, `{"msg": "key: {{anyString}}"}`)

		mtMismatch := &mockT{}

		// when: asserting matching and non-matching JSON values
		testastic.AssertJSON(t, colonAfterFile, `{"msg": "prefix-hello: ok"}`)
		testastic.AssertJSON(t, colonBeforeFile, `{"msg": "key: world"}`)
		testastic.AssertJSON(mtMismatch, colonAfterFile, `{"msg": "prefix-hello: bad"}`)

		// then: matching values pass and non-matching values fail non-fatally as a normal diff
		if !mtMismatch.failed || mtMismatch.fatal {
			t.Errorf("expected non-fatal mismatch, got failed=%v fatal=%v message=%q",
				mtMismatch.failed, mtMismatch.fatal, mtMismatch.message)
		}
	})

	t.Run("malformed JSON with colon after value still reports JSON parse error", func(t *testing.T) {
		t.Parallel()

		// given: malformed JSON with an embedded matcher followed by a colon outside an object key
		expectedFile := filepath.Join(t.TempDir(), "malformed.json")
		writeTestFile(t, expectedFile, `["prefix-{{anyString}}": "val"]`)

		mt := &mockT{}

		// when: asserting JSON against the malformed expected file
		testastic.AssertJSON(mt, expectedFile, `["prefix-abc"]`)

		// then: it fails fatally with a JSON parse error rather than a map-key matcher error
		if !mt.fatal {
			t.Fatalf("expected fatal parse error, got failed=%v fatal=%v message=%q", mt.failed, mt.fatal, mt.message)
		}

		if !strings.Contains(mt.message, "failed to parse expected file as JSON") {
			t.Errorf("expected JSON parse error, got: %s", mt.message)
		}

		if strings.Contains(mt.message, "matchers are not supported in map keys") {
			t.Errorf("unexpected map-key error for malformed JSON: %s", mt.message)
		}
	})
}

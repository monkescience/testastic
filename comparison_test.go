package testastic_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/monkescience/testastic"
)

type comparisonStateMatcher struct {
	accepted   bool
	calls      *atomic.Int32
	expression string
}

func (m comparisonStateMatcher) Match(any) bool {
	return (m.calls.Add(1) == 1) == m.accepted
}

func (m comparisonStateMatcher) String() string {
	return m.expression
}

type comparisonValueMatcher struct {
	calls      *atomic.Int32
	expression string
	want       string
}

func (m comparisonValueMatcher) Match(actual any) bool {
	m.calls.Add(1)

	value, ok := actual.(string)

	return ok && value == m.want
}

func (m comparisonValueMatcher) String() string {
	return m.expression
}

type comparisonNilMatcher struct {
	calls      *atomic.Int32
	expression string
}

func (m comparisonNilMatcher) Match(actual any) bool {
	m.calls.Add(1)

	return actual == nil
}

func (m comparisonNilMatcher) String() string {
	return m.expression
}

func TestAssertJSON_DiagnosticReusesDirectMatcherVerdict(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		matcher    string
		accepted   bool
		wantInDiff bool
	}{
		{name: "accepted", matcher: "comparisonJSONAccept", accepted: true},
		{name: "rejected", matcher: "comparisonJSONReject", wantInDiff: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a matcher whose result changes after its first evaluation
			calls := &atomic.Int32{}
			expression := "{{" + test.matcher + "}}"
			matcherOpt := testastic.WithMatcher(test.matcher, func(string) (testastic.Matcher, error) {
				return comparisonStateMatcher{
					accepted:   test.accepted,
					calls:      calls,
					expression: expression,
				}, nil
			})

			expectedFile := writeComparisonExpected(t, "expected.json",
				`{"value":"`+expression+`","status":"expected"}`)
			mt := &mockT{}

			// when: another field forces failure diagnostics
			testastic.AssertJSON(mt, expectedFile, `{"value":"actual","status":"changed"}`, matcherOpt)

			// then: diagnostics retain the first verdict without evaluating the matcher again
			if !mt.failed || mt.fatal {
				t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
			}

			if got := calls.Load(); got != 1 {
				t.Errorf("Matcher.Match calls = %d, want 1", got)
			}

			if got := strings.Contains(mt.message, expression); got != test.wantInDiff {
				t.Errorf("diagnostic contains matcher expression = %t, want %t: %s",
					got, test.wantInDiff, mt.message)
			}
		})
	}
}

func TestAssertYAML_DiagnosticReusesDirectMatcherVerdict(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		matcher    string
		accepted   bool
		wantInDiff bool
	}{
		{name: "accepted", matcher: "comparisonYAMLAccept", accepted: true},
		{name: "rejected", matcher: "comparisonYAMLReject", wantInDiff: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a matcher whose result changes after its first evaluation
			calls := &atomic.Int32{}
			expression := "{{" + test.matcher + "}}"
			matcherOpt := testastic.WithMatcher(test.matcher, func(string) (testastic.Matcher, error) {
				return comparisonStateMatcher{
					accepted:   test.accepted,
					calls:      calls,
					expression: expression,
				}, nil
			})

			expectedFile := writeComparisonExpected(t, "expected.yaml",
				"value: "+expression+"\nstatus: expected\n")
			mt := &mockT{}

			// when: another field forces failure diagnostics
			testastic.AssertYAML(mt, expectedFile, "value: actual\nstatus: changed\n", matcherOpt)

			// then: diagnostics retain the first verdict without evaluating the matcher again
			if !mt.failed || mt.fatal {
				t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
			}

			if got := calls.Load(); got != 1 {
				t.Errorf("Matcher.Match calls = %d, want 1", got)
			}

			if got := strings.Contains(mt.message, expression); got != test.wantInDiff {
				t.Errorf("diagnostic contains matcher expression = %t, want %t: %s",
					got, test.wantInDiff, mt.message)
			}
		})
	}
}

func TestAssertJSON_DiagnosticReusesUnorderedAlignment(t *testing.T) {
	t.Parallel()

	// given: a passing unordered comparison establishes the matcher evaluation count

	calls := &atomic.Int32{}

	const (
		matcher    = "comparisonJSONValue"
		expression = "{{comparisonJSONValue}}"
	)

	matcherOpt := testastic.WithMatcher(matcher, func(string) (testastic.Matcher, error) {
		return comparisonValueMatcher{calls: calls, expression: expression, want: "z"}, nil
	})

	expectedFile := writeComparisonExpected(t, "expected.json",
		`{"items":["a","`+expression+`"],"status":"expected"}`)
	passing := &mockT{}
	testastic.AssertJSON(passing, expectedFile, `{"items":["z","a"],"status":"expected"}`,
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"))

	if passing.failed {
		t.Fatalf("expected the reference comparison to pass, got: %s", passing.message)
	}

	wantCalls := calls.Load()
	calls.Store(0)

	mt := &mockT{}

	// when: another field changes and forces diagnostics for the same array
	testastic.AssertJSON(mt, expectedFile, `{"items":["z","a"],"status":"changed"}`,
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"))

	// then: the diagnostic reuses the reference alignment and adds no matcher evaluations
	if !mt.failed || mt.fatal {
		t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
	}

	if got := calls.Load(); got != wantCalls {
		t.Errorf("Matcher.Match calls = %d, want reference count %d", got, wantCalls)
	}

	if strings.Contains(mt.message, expression) ||
		strings.Contains(mt.message, `-     "a"`) ||
		strings.Contains(mt.message, `+     "z"`) {
		t.Errorf("diagnostic changed the matched unordered array: %s", mt.message)
	}
}

func TestAssertYAML_StreamDiagnosticReusesExpectedIndexAlignment(t *testing.T) {
	t.Parallel()

	// given: an unordered array in the second document uses document-relative options

	calls := &atomic.Int32{}

	const (
		matcher    = "comparisonYAMLStreamValue"
		expression = "{{comparisonYAMLStreamValue}}"
	)

	matcherOpt := testastic.WithMatcher(matcher, func(string) (testastic.Matcher, error) {
		return comparisonValueMatcher{calls: calls, expression: expression, want: "z"}, nil
	})

	expectedFile := writeComparisonExpected(t, "expected.yaml",
		"name: first\n---\nitems: [a, "+expression+"]\nstatus: expected\n")
	passing := &mockT{}
	testastic.AssertYAML(passing, expectedFile,
		"name: first\n---\nitems: [z, a]\nstatus: expected\n",
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"))

	if passing.failed {
		t.Fatalf("expected the reference comparison to pass, got: %s", passing.message)
	}

	wantCalls := calls.Load()
	calls.Store(0)

	mt := &mockT{}

	// when: another field changes and forces diagnostics for the same array
	testastic.AssertYAML(mt, expectedFile,
		"name: first\n---\nitems: [z, a]\nstatus: changed\n",
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"))

	// then: the diagnostic reuses the reference alignment and adds no matcher evaluations
	if !mt.failed || mt.fatal {
		t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
	}

	if got := calls.Load(); got != wantCalls {
		t.Errorf("Matcher.Match calls = %d, want reference count %d", got, wantCalls)
	}

	if strings.Contains(mt.message, expression) ||
		strings.Contains(mt.message, "- - a") || strings.Contains(mt.message, "+ - z") {
		t.Errorf("diagnostic changed the matched unordered stream value: %s", mt.message)
	}
}

func TestAssertJSON_UpdateUnequalUnorderedArrayPreservesMatchedElement(t *testing.T) {
	t.Parallel()

	// given: an expected matcher in an unordered JSON array
	const (
		matcher    = "comparisonJSONUpdateValue"
		expression = "{{comparisonJSONUpdateValue}}"
	)

	matcherOpt := testastic.WithMatcher(matcher, func(string) (testastic.Matcher, error) {
		return comparisonValueMatcher{calls: &atomic.Int32{}, expression: expression, want: "kept"}, nil
	})

	expectedFile := writeComparisonExpected(t, "expected.json", `{"items":["`+expression+`"]}`)
	mt := &mockT{}

	// when: update mode receives a reordered actual array with an extra element
	testastic.AssertJSON(mt, expectedFile, `{"items":["added","kept"]}`,
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"), testastic.Update())

	// then: the matcher is preserved on the matching element while the added element stays literal
	if mt.failed {
		t.Fatalf("expected update to succeed, got: %s", mt.message)
	}

	content, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("read updated expected file: %v", err)
	}

	want := "{\n  \"items\": [\n    \"added\",\n    \"" + expression + "\"\n  ]\n}\n"
	if string(content) != want {
		t.Errorf("updated JSON = %q, want %q", string(content), want)
	}
}

func TestAssertYAML_UpdateUnequalUnorderedArrayPreservesMatcher(t *testing.T) {
	t.Parallel()

	// given: an unordered YAML array contains a matcher to preserve
	const (
		matcher    = "comparisonYAMLUpdateValue"
		expression = "{{comparisonYAMLUpdateValue}}"
	)

	matcherOpt := testastic.WithMatcher(matcher, func(string) (testastic.Matcher, error) {
		return comparisonValueMatcher{calls: &atomic.Int32{}, expression: expression, want: "kept"}, nil
	})

	expectedFile := writeComparisonExpected(t, "expected.yaml", "items: ["+expression+"]\n")
	mt := &mockT{}

	// when: update mode receives an additional actual array element
	testastic.AssertYAML(mt, expectedFile, "items: [kept, added]\n",
		matcherOpt, testastic.IgnoreArrayOrderAt("$.items"), testastic.Update())

	// then: the update preserves the matcher without changing the existing update policy
	if mt.failed {
		t.Fatalf("expected update to succeed, got: %s", mt.message)
	}

	content, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("read updated expected file: %v", err)
	}

	if !strings.Contains(string(content), expression) || !strings.Contains(string(content), "added") {
		t.Errorf("updated YAML did not preserve the matched matcher: %s", content)
	}
}

func writeComparisonExpected(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("write expected file: %v", err)
	}

	return path
}

func isChangedDiffLine(line string) bool {
	plain := strings.TrimPrefix(strings.TrimPrefix(line, "\033[31m"), "\033[32m")

	return strings.HasPrefix(plain, "- ") || strings.HasPrefix(plain, "+ ")
}

func TestStructuredDiagnosticUnequalArrays(t *testing.T) {
	t.Parallel()

	formats := []struct {
		name   string
		assert func(testing.TB, string, any, ...testastic.DocumentOption)
	}{
		{name: "JSON", assert: testastic.AssertJSON},
		{name: "YAML", assert: testastic.AssertYAML},
	}
	cases := []struct {
		name       string
		expected   string
		actual     string
		unordered  bool
		wantMarker bool
	}{
		{name: "extra actual", expected: `["{{anyInt}}"]`, actual: `[1,"added"]`, unordered: true},
		{name: "missing literal", expected: `["{{anyInt}}","tail"]`, actual: `[1]`, unordered: true},
		{name: "missing matcher", expected: `[1,"{{anyInt}}"]`, actual: `[1]`, unordered: true, wantMarker: true},
		{name: "ordered missing matcher", expected: `[1,"{{anyInt}}"]`, actual: `[1]`, wantMarker: true},
		{name: "ordered extra actual", expected: `["{{anyInt}}"]`, actual: `[1,"added"]`},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			t.Parallel()

			for _, test := range cases {
				t.Run(test.name, func(t *testing.T) {
					t.Parallel()

					// given: expected and actual arrays have different lengths
					expectedFile := writeComparisonExpected(t, "expected", test.expected)
					mt := &mockT{}

					var opts []testastic.DocumentOption
					if test.unordered {
						opts = append(opts, testastic.IgnoreArrayOrder())
					}

					// when: the assertion reports the length mismatch
					format.assert(mt, expectedFile, test.actual, opts...)

					// then: only matchers without a matching actual value remain in the diagnostic
					if !mt.failed || mt.fatal {
						t.Fatalf("expected a nonfatal length mismatch, got: %s", mt.message)
					}

					if got := strings.Contains(mt.message, "{{anyInt}}"); got != test.wantMarker {
						t.Errorf("diagnostic contains matcher = %t, want %t: %s", got, test.wantMarker, mt.message)
					}
				})
			}
		})
	}
}

func TestUnorderedObjectAssertions(t *testing.T) {
	t.Parallel()

	formats := []struct {
		name   string
		assert func(testing.TB, string, any, ...testastic.DocumentOption)
	}{
		{"JSON", testastic.AssertJSON},
		{"YAML", testastic.AssertYAML},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			t.Parallel()

			for _, scenario := range []struct {
				name     string
				actual   string
				ignored  string
				wantFail bool
			}{
				{"reordered", `[{"id":"b","active":false},{"id":"a","active":true}]`, "", false},
				{"duplicates", `[{"id":"b","active":false},{"id":"b","active":false}]`, "", true},
				{"ignored object", `[{"id":"b","active":false},{"id":"changed"}]`, "$[0]", false},
				{"missing field", `[{"id":"b"},{"id":"a","active":true}]`, "", true},
				{"ignored missing field", `[{"id":"b"},{"id":"a"}]`, "active", false},
				{"extra field", `[{"id":"b","active":false,"extra":true},{"id":"a","active":true}]`, "", true},
				{"ignored extra field", `[{"id":"b","active":false,"extra":true},{"id":"a","active":true}]`, "extra", false},
				{"boolean type mismatch", `[{"id":"b","active":"false"},{"id":"a","active":true}]`, "", true},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					t.Parallel()

					// given: an expected array of objects and unordered comparison options
					path := filepath.Join(t.TempDir(), "expected")
					expected := `[{"id":"a","active":true},{"id":"b","active":false}]`

					err := os.WriteFile(path, []byte(expected), 0o600)
					if err != nil {
						t.Fatalf("failed to write expected file: %v", err)
					}

					opts := []testastic.DocumentOption{testastic.IgnoreArrayOrder()}
					if scenario.ignored != "" {
						opts = append(opts, testastic.IgnoreFields(scenario.ignored))
					}

					mt := &mockT{}

					// when: asserting against the scenario's actual array
					format.assert(mt, path, scenario.actual, opts...)

					// then: the failure outcome matches the scenario expectation
					if mt.failed != scenario.wantFail {
						t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, scenario.wantFail, mt.message)
					}
				})
			}
		})
	}
}

func TestUnorderedMixedObjectAssertions(t *testing.T) {
	t.Parallel()

	formats := []struct {
		name   string
		assert func(testing.TB, string, any, ...testastic.DocumentOption)
	}{
		{"JSON", testastic.AssertJSON},
		{"YAML", testastic.AssertYAML},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			t.Parallel()

			// given: an expected array mixing objects, matchers, nested maps, strings, and numbers
			path := filepath.Join(t.TempDir(), "expected")
			expected := `[{"id":"a"},{"id":"{{anyString}}"},{"nested":{"id":"x"}},"tail",1]`
			actual := `[1.0,"tail",{"id":"b"},{"nested":{"id":"x"}},{"id":"a"}]`

			err := os.WriteFile(path, []byte(expected), 0o600)
			if err != nil {
				t.Fatalf("failed to write expected file: %v", err)
			}

			// when: asserting with IgnoreArrayOrder
			// then: the assertion passes despite reordering and numeric representation differences
			format.assert(t, path, actual, testastic.IgnoreArrayOrder())
		})
	}
}

func TestStructuredDiagnosticMissingMatcher(t *testing.T) {
	t.Parallel()

	formats := []struct {
		name   string
		assert func(testing.TB, string, any, ...testastic.DocumentOption)
	}{
		{name: "JSON", assert: testastic.AssertJSON},
		{name: "YAML", assert: testastic.AssertYAML},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			t.Parallel()

			t.Run("missing object key with anyValue shows matcher", func(t *testing.T) {
				t.Parallel()

				// given: an expected object with a required anyValue key missing from actual
				expectedFile := writeComparisonExpected(t, "expected", `{"keep":"ok","x":"{{anyValue}}"}`)
				mt := &mockT{}

				// when: asserting against an object that omits the key
				format.assert(mt, expectedFile, `{"keep":"ok"}`)

				// then: the failure diff displays the matcher expression instead of null
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal missing-key mismatch, got: %s", mt.message)
				}

				if !strings.Contains(mt.message, "{{anyValue}}") {
					t.Errorf("expected diff to contain {{anyValue}}, got:\n%s", mt.message)
				}

				if strings.Contains(mt.message, "null") {
					t.Errorf("expected diff not to contain null, got:\n%s", mt.message)
				}
			})

			t.Run("missing object key with custom nil-accepting matcher shows matcher", func(t *testing.T) {
				t.Parallel()

				// given: a custom matcher that accepts nil on an expected key missing from actual
				calls := &atomic.Int32{}

				const description = "<custom-nil-matcher>"

				matcherOpt := testastic.WithMatcher("allowNil", func(string) (testastic.Matcher, error) {
					return comparisonNilMatcher{calls: calls, expression: description}, nil
				})
				expectedFile := writeComparisonExpected(t, "expected", `{"keep":"ok","x":"{{allowNil}}"}`)
				mt := &mockT{}

				// when: asserting against an object that omits the key
				format.assert(mt, expectedFile, `{"keep":"ok"}`, matcherOpt)

				// then: the failure diff displays the matcher's String output without invoking Match(nil)
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal missing-key mismatch, got: %s", mt.message)
				}

				if got := calls.Load(); got != 0 {
					t.Errorf("Matcher.Match calls = %d, want 0", got)
				}

				if !strings.Contains(mt.message, description) {
					t.Errorf("expected diff to contain %q, got:\n%s", description, mt.message)
				}

				if strings.Contains(mt.message, "null") {
					t.Errorf("expected diff not to contain null, got:\n%s", mt.message)
				}
			})

			t.Run("shorter ordered array with trailing anyValue shows matcher", func(t *testing.T) {
				t.Parallel()

				// given: an expected ordered array with a trailing anyValue element absent in actual
				expectedFile := writeComparisonExpected(t, "expected", `[1,"{{anyValue}}"]`)
				mt := &mockT{}

				// when: asserting against a shorter actual array
				format.assert(mt, expectedFile, `[1]`)

				// then: the failure diff displays the matcher expression instead of null
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal array length mismatch, got: %s", mt.message)
				}

				if !strings.Contains(mt.message, "{{anyValue}}") {
					t.Errorf("expected diff to contain {{anyValue}}, got:\n%s", mt.message)
				}

				if strings.Contains(mt.message, "null") {
					t.Errorf("expected diff not to contain null, got:\n%s", mt.message)
				}
			})

			t.Run("unordered array with missing anyValue element shows matcher", func(t *testing.T) {
				t.Parallel()

				// given: an expected unordered array with a missing anyValue element
				expectedFile := writeComparisonExpected(t, "expected", `[1,"{{anyValue}}"]`)
				mt := &mockT{}

				// when: asserting against a shorter actual array with IgnoreArrayOrder
				format.assert(mt, expectedFile, `[1]`, testastic.IgnoreArrayOrder())

				// then: the failure diff displays the matcher expression instead of null
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal unordered array length mismatch, got: %s", mt.message)
				}

				if !strings.Contains(mt.message, "{{anyValue}}") {
					t.Errorf("expected diff to contain {{anyValue}}, got:\n%s", mt.message)
				}

				if strings.Contains(mt.message, "null") {
					t.Errorf("expected diff not to contain null, got:\n%s", mt.message)
				}
			})

			t.Run("present null matching anyValue is suppressed from diff", func(t *testing.T) {
				t.Parallel()

				// given: an expected object with anyValue matched by an explicit null and another failing key
				expectedFile := writeComparisonExpected(t, "expected", `{"x":"{{anyValue}}","status":"expected"}`)
				mt := &mockT{}

				// when: asserting against actual with explicit null for x and a changed status
				format.assert(mt, expectedFile, `{"x":null,"status":"actual"}`)

				// then: the matched anyValue key is rendered as unchanged null without diff noise
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal status mismatch, got: %s", mt.message)
				}

				if strings.Contains(mt.message, "{{anyValue}}") {
					t.Errorf("expected matched anyValue to be suppressed from diff, got:\n%s", mt.message)
				}

				for line := range strings.SplitSeq(mt.message, "\n") {
					if isChangedDiffLine(line) && strings.Contains(line, "null") {
						t.Errorf("expected matched null key not to appear as a changed diff line, got:\n%s", mt.message)
					}
				}
			})

			t.Run("present null array element matching anyValue is suppressed from diff", func(t *testing.T) {
				t.Parallel()

				// given: an expected array with anyValue matched by an explicit null and a second failing element
				expectedFile := writeComparisonExpected(t, "expected", `["{{anyValue}}","expected"]`)
				mt := &mockT{}

				// when: asserting against actual with explicit null at index 0 and a changed element at index 1
				format.assert(mt, expectedFile, `[null,"actual"]`)

				// then: the matched null element stays unchanged context without showing anyValue
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal element mismatch, got: %s", mt.message)
				}

				if strings.Contains(mt.message, "{{anyValue}}") {
					t.Errorf("expected matched anyValue to be suppressed from diff, got:\n%s", mt.message)
				}

				for line := range strings.SplitSeq(mt.message, "\n") {
					if isChangedDiffLine(line) && strings.Contains(line, "null") {
						t.Errorf("expected matched null element not to appear as a changed diff line, got:\n%s", mt.message)
					}
				}
			})

			t.Run("missing object key with ignore matcher remains ignored", func(t *testing.T) {
				t.Parallel()

				// given: an expected object with an ignored key missing from actual and another failing key
				expectedFile := writeComparisonExpected(t, "expected", `{"ignored":"{{ignore}}","status":"expected"}`)
				mt := &mockT{}

				// when: asserting against actual without the ignored key and with a changed status
				format.assert(mt, expectedFile, `{"status":"actual"}`)

				// then: the missing ignored key is omitted from the failure diff
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal status mismatch, got: %s", mt.message)
				}

				if strings.Contains(mt.message, "{{ignore}}") || strings.Contains(mt.message, "ignored") {
					t.Errorf("expected missing ignored key to stay omitted from diff, got:\n%s", mt.message)
				}
			})
		})
	}

	t.Run("YAML missing stream document with root anyValue shows matcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML stream whose second document is a root anyValue matcher
		expectedFile := writeComparisonExpected(t, "expected.yaml", "name: first\n---\n{{anyValue}}\n")
		mt := &mockT{}

		// when: asserting against a YAML stream missing the second document
		testastic.AssertYAML(mt, expectedFile, "name: first\n")

		// then: the failure diff displays the matcher expression instead of null
		if !mt.failed || mt.fatal {
			t.Fatalf("expected a nonfatal missing-document mismatch, got: %s", mt.message)
		}

		if !strings.Contains(mt.message, "{{anyValue}}") {
			t.Errorf("expected diff to contain {{anyValue}}, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, "null") {
			t.Errorf("expected diff not to contain null, got:\n%s", mt.message)
		}
	})
}

func assertDiffTokens(t *testing.T, message string, wantChanged, forbidChanged, forbidAll []string) {
	t.Helper()

	var changedLines []string

	for line := range strings.SplitSeq(message, "\n") {
		if isChangedDiffLine(line) {
			changedLines = append(changedLines, line)
		}
	}

	changedText := strings.Join(changedLines, "\n")

	for _, token := range wantChanged {
		if !strings.Contains(changedText, token) {
			t.Errorf("expected changed diff lines to contain %q, got:\n%s", token, message)
		}
	}

	for _, token := range forbidChanged {
		if strings.Contains(changedText, token) {
			t.Errorf("expected changed diff lines not to contain %q, got:\n%s", token, message)
		}
	}

	for _, token := range forbidAll {
		if strings.Contains(message, token) {
			t.Errorf("expected diff not to contain %q, got:\n%s", token, message)
		}
	}
}

func TestStructuredDiagnosticIgnoreArrayPaths(t *testing.T) {
	t.Parallel()

	formats := []struct {
		name            string
		ext             string
		assert          func(testing.TB, string, any, ...testastic.DocumentOption)
		items           func(string, string) string
		itemsOne        func(string) string
		itemsThree      func(string, string, string) string
		matrix          func(string, string) string
		unordered       func(string, string, string) string
		unorderedMatrix func(string, string, string) string
		passCase        func(string, string) string
	}{
		{
			name:   "JSON",
			ext:    ".json",
			assert: testastic.AssertJSON,
			items: func(first, second string) string {
				return `{"items":["` + first + `","` + second + `"]}`
			},
			itemsOne: func(first string) string {
				return `{"items":["` + first + `"]}`
			},
			itemsThree: func(first, second, third string) string {
				return `{"items":["` + first + `","` + second + `","` + third + `"]}`
			},
			matrix: func(first, second string) string {
				return `{"matrix":[["keep00","` + first + `"],["` + second + `","keep11"]]}`
			},
			unordered: func(first, second, status string) string {
				return `{"items":["` + first + `","` + second + `"],"status":"` + status + `"}`
			},
			unorderedMatrix: func(first, second, keep01 string) string {
				return `{"matrix":[["` + first + `","` + second + `"],["keep00","` + keep01 + `"]]}`
			},
			passCase: func(item, cell string) string {
				return `{"items":["` + item + `","same1"],"matrix":[["keep","` + cell + `"]]}`
			},
		},
		{
			name:   "YAML",
			ext:    ".yaml",
			assert: testastic.AssertYAML,
			items: func(first, second string) string {
				return "items:\n  - " + first + "\n  - " + second + "\n"
			},
			itemsOne: func(first string) string {
				return "items:\n  - " + first + "\n"
			},
			itemsThree: func(first, second, third string) string {
				return "items:\n  - " + first + "\n  - " + second + "\n  - " + third + "\n"
			},
			matrix: func(first, second string) string {
				return "matrix:\n  - [keep00, " + first + "]\n  - [" + second + ", keep11]\n"
			},
			unordered: func(first, second, status string) string {
				return "items:\n  - " + first + "\n  - " + second + "\nstatus: " + status + "\n"
			},
			unorderedMatrix: func(first, second, keep01 string) string {
				return "matrix:\n  - [" + first + ", " + second + "]\n  - [keep00, " + keep01 + "]\n"
			},
			passCase: func(item, cell string) string {
				return "items:\n  - " + item + "\n  - same1\nmatrix:\n  - [keep, " + cell + "]\n"
			},
		},
	}

	for _, format := range formats {
		t.Run(format.name, func(t *testing.T) {
			t.Parallel()

			t.Run("omits ignored array element from diff while reporting later index", func(t *testing.T) {
				t.Parallel()

				// given: expected and actual arrays differing at ignored index 0 and failing index 1
				expectedFile := writeComparisonExpected(t, "expected"+format.ext, format.items("exp0", "exp1"))
				mt := &mockT{}

				// when: asserting with IgnoreFields targeting index 0
				format.assert(mt, expectedFile, format.items("act0", "act1"), testastic.IgnoreFields("$.items[0]"))

				// then: index 0 has no diff changes while index 1 is reported
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"exp1", "act1"},
					[]string{"exp0", "act0"},
					[]string{"exp0"},
				)
			})

			t.Run("omits ignored nested array element from diff", func(t *testing.T) {
				t.Parallel()

				// given: expected and actual nested arrays differing at ignored [0][1] and failing [1][0]
				expectedFile := writeComparisonExpected(t, "expected"+format.ext, format.matrix("exp01", "exp10"))
				mt := &mockT{}

				// when: asserting with IgnoreFields targeting the nested element
				format.assert(mt, expectedFile, format.matrix("act01", "act10"),
					testastic.IgnoreFields("$.matrix[0][1]"))

				// then: the ignored nested element is silent while the other mismatch is reported
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"exp10", "act10"},
					[]string{"exp01", "act01"},
					[]string{"exp01"},
				)
			})

			t.Run("silences present ignored index when expected array is longer than actual", func(t *testing.T) {
				t.Parallel()

				// given: a longer expected array whose ignored index 0 differs and index 2 is absent in actual
				expectedFile := writeComparisonExpected(t, "expected"+format.ext,
					format.itemsThree("exp0", "same1", "exp2"))
				mt := &mockT{}

				// when: asserting against the shorter actual array with IgnoreFields on index 0
				format.assert(mt, expectedFile, format.items("act0", "same1"),
					testastic.IgnoreFields("$.items[0]"))

				// then: index 0 has no diff noise and the missing trailing element is reported
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"exp2"},
					[]string{"exp0", "act0"},
					[]string{"exp0"},
				)
			})

			t.Run("preserves missing expected element when ignored index is absent in actual", func(t *testing.T) {
				t.Parallel()

				// given: a longer expected array whose absent index 1 is listed in IgnoreFields
				expectedFile := writeComparisonExpected(t, "expected"+format.ext, format.items("same0", "exp1"))
				mt := &mockT{}

				// when: asserting against the shorter actual array
				format.assert(mt, expectedFile, format.itemsOne("same0"), testastic.IgnoreFields("$.items[1]"))

				// then: the assertion still fails and reports the missing expected element instead of null
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal length mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"exp1"},
					nil,
					[]string{"null"},
				)
			})

			t.Run("omits ignored element in unordered array when another field fails", func(t *testing.T) {
				t.Parallel()

				// given: an unordered array with an ignored index 0 and a separate failing field
				expectedFile := writeComparisonExpected(t, "expected"+format.ext,
					format.unordered("exp0", "keep", "expected-status"))
				mt := &mockT{}

				// when: asserting with IgnoreArrayOrder and IgnoreFields on index 0
				format.assert(mt, expectedFile, format.unordered("keep", "act0", "actual-status"),
					testastic.IgnoreArrayOrder(),
					testastic.IgnoreFields("$.items[0]"),
				)

				// then: the unordered array has no diff noise while the failing status is reported
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal status mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"expected-status", "actual-status"},
					[]string{"exp0", "act0", "keep"},
					[]string{"exp0"},
				)
			})

			t.Run("omits ignored nested element inside unmatched unordered array element", func(t *testing.T) {
				t.Parallel()

				// given: an unordered outer array whose unmatched element contains an ignored inner index
				expectedFile := writeComparisonExpected(t, "expected"+format.ext,
					format.matrix("keep01", "exp10"))
				mt := &mockT{}

				// when: asserting with IgnoreArrayOrderAt on the outer array and IgnoreFields on the inner index
				format.assert(mt, expectedFile,
					format.unorderedMatrix("act10", "act11", "keep01"),
					testastic.IgnoreArrayOrderAt("$.matrix"),
					testastic.IgnoreFields("$.matrix[1][0]"),
				)

				// then: the ignored inner index has no diff noise while the non-ignored difference is reported
				if !mt.failed || mt.fatal {
					t.Fatalf("expected a nonfatal mismatch, got: %s", mt.message)
				}

				assertDiffTokens(t, mt.message,
					[]string{"keep11", "act11"},
					[]string{"exp10", "act10"},
					[]string{"exp10"},
				)
			})

			t.Run("keeps pass verdict unchanged when only ignored array paths differ", func(t *testing.T) {
				t.Parallel()

				// given: expected and actual documents differing only at ignored array element paths
				expectedFile := writeComparisonExpected(t, "expected"+format.ext, format.passCase("exp0", "exp01"))
				mt := &mockT{}

				// when: asserting with IgnoreFields on those exact array paths
				format.assert(mt, expectedFile, format.passCase("act0", "act01"),
					testastic.IgnoreFields("$.items[0]", "$.matrix[0][1]"),
				)

				// then: the assertion passes without error
				if mt.failed {
					t.Errorf("expected assertion to pass, got: %s", mt.message)
				}
			})
		})
	}

	t.Run("YAML multi-document stream applies document-root-relative array path per document", func(t *testing.T) {
		t.Parallel()

		// given: a two-document YAML stream where index 0 differs in both docs and doc 2 fails at index 1
		expectedFile := writeComparisonExpected(t, "expected.yaml",
			"items:\n  - exp0-doc0\n  - same-doc0\n---\nitems:\n  - exp0-doc1\n  - exp1-doc1\n")
		mt := &mockT{}

		// when: asserting with a document-root-relative array path in IgnoreFields
		testastic.AssertYAML(mt, expectedFile,
			"items:\n  - act0-doc0\n  - same-doc0\n---\nitems:\n  - act0-doc1\n  - act1-doc1\n",
			testastic.IgnoreFields("$.items[0]"),
		)

		// then: index 0 is silenced in both documents while doc 2 index 1 is reported
		if !mt.failed || mt.fatal {
			t.Fatalf("expected a nonfatal mismatch in document 2, got: %s", mt.message)
		}

		assertDiffTokens(t, mt.message,
			[]string{"exp1-doc1", "act1-doc1"},
			[]string{"exp0-doc0", "act0-doc0", "exp0-doc1", "act0-doc1"},
			[]string{"exp0-doc0", "exp0-doc1"},
		)
	})

	t.Run("YAML multi-document stream silences present ignored root document while reporting missing document",
		func(t *testing.T) {
			t.Parallel()

			// given: a two-document YAML stream where doc 0 differs and doc 1 is missing in actual
			expectedFile := writeComparisonExpected(t, "expected.yaml",
				"name: exp-first\n---\nname: missing-second\n")
			mt := &mockT{}

			// when: asserting with IgnoreFields targeting the document root
			testastic.AssertYAML(mt, expectedFile, "name: act-first\n", testastic.IgnoreFields("$"))

			// then: doc 0 produces no diff changes while the missing second document is reported
			if !mt.failed || mt.fatal {
				t.Fatalf("expected a nonfatal missing-document mismatch, got: %s", mt.message)
			}

			assertDiffTokens(t, mt.message,
				[]string{"missing-second"},
				[]string{"exp-first", "act-first"},
				[]string{"exp-first"},
			)
		})
}

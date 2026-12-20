package testastic_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/monkescience/testastic"
)

type localStringMatcher struct {
	name   string
	prefix string
}

func (m localStringMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok {
		return false
	}

	return strings.HasPrefix(s, m.prefix)
}

func (m localStringMatcher) String() string {
	return "{{" + m.name + "}}"
}

type trackingReader struct {
	data string
	read atomic.Bool
}

func (r *trackingReader) Read(p []byte) (int, error) {
	r.read.Store(true)

	return strings.NewReader(r.data).Read(p)
}

type emptySliceMatcher []string

func (m emptySliceMatcher) Match(actual any) bool {
	s, ok := actual.(string)

	return ok && len(m) == 0 && s == ""
}

func (emptySliceMatcher) String() string {
	return "{{emptyAllow}}"
}

type countingMatcher struct {
	calls *atomic.Int32
}

func (m countingMatcher) Match(any) bool {
	m.calls.Add(1)

	return false
}

func (countingMatcher) String() string {
	return "{{track}}"
}

func TestWithMatcher(t *testing.T) {
	t.Parallel()

	t.Run("custom matcher works through public API", func(t *testing.T) {
		t.Parallel()

		// given: a custom matcher provided via WithMatcher
		opt := testastic.WithMatcher("customTest", func(args string) (testastic.Matcher, error) {
			return localStringMatcher{name: "customTest", prefix: ""}, nil
		})

		// when: asserting JSON with the custom matcher
		// then: the custom matcher is used and matches the string value
		testastic.AssertJSON(t, "testdata/json/custom_matcher.json", `{"value": "test"}`, opt)
	})

	t.Run("works across JSON, YAML, HTML, and File assertions", func(t *testing.T) {
		t.Parallel()

		// given: expected files for each document format using a scoped matcher
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "expected.json")
		yamlPath := filepath.Join(dir, "expected.yaml")
		htmlPath := filepath.Join(dir, "expected.html")
		filePath := filepath.Join(dir, "expected.txt")

		writeTestFile(t, jsonPath, `{"id": "{{scopedOrder}}"}`)
		writeTestFile(t, yamlPath, "id: {{scopedOrder}}\n")
		writeTestFile(t, htmlPath, "<p>{{scopedOrder}}</p>")
		writeTestFile(t, filePath, "order={{scopedOrder}}\n")

		opt := testastic.WithMatcher("scopedOrder", func(string) (testastic.Matcher, error) {
			return localStringMatcher{name: "scopedOrder", prefix: "ORD-"}, nil
		})

		// when: asserting matching values with WithMatcher on all four formats
		// then: every assertion passes and does not leak to subsequent calls
		testastic.AssertJSON(t, jsonPath, `{"id": "ORD-123"}`, opt)
		testastic.AssertYAML(t, yamlPath, "id: ORD-123\n", opt)
		testastic.AssertHTML(t, htmlPath, "<p>ORD-123</p>", opt)
		testastic.AssertFile(t, filePath, "order=ORD-123\n", opt)

		leaked := &mockT{}
		testastic.AssertJSON(leaked, jsonPath, `{"id": "ORD-123"}`)

		if !leaked.fatal {
			t.Error("expected unregistered matcher to fail fatally")
		}

		if !strings.Contains(leaked.message, "unknown matcher") {
			t.Errorf("expected unknown matcher error, got:\n%s", leaked.message)
		}
	})

	t.Run("preserves scoped matchers during update mode", func(t *testing.T) {
		t.Parallel()

		// given: expected files with a scoped matcher and a changed literal field
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "update.json")
		yamlPath := filepath.Join(dir, "update.yaml")
		htmlPath := filepath.Join(dir, "update.html")
		filePath := filepath.Join(dir, "update.txt")

		writeTestFile(t, jsonPath, `{"id": "{{scopedUpd}}", "status": "old"}`)
		writeTestFile(t, yamlPath, "id: {{scopedUpd}}\nstatus: old\n")
		writeTestFile(t, htmlPath, "<div><span>{{scopedUpd}}</span><p>old</p></div>")
		writeTestFile(t, filePath, "id={{scopedUpd}}\nstatus=old\n")

		opt := testastic.WithMatcher("scopedUpd", func(string) (testastic.Matcher, error) {
			return localStringMatcher{name: "scopedUpd", prefix: "ID-"}, nil
		})

		// when: updating each format with WithMatcher and Update
		testastic.AssertJSON(t, jsonPath, `{"id": "ID-9", "status": "new"}`, opt, testastic.Update())
		testastic.AssertYAML(t, yamlPath, "id: ID-9\nstatus: new\n", opt, testastic.Update())
		testastic.AssertHTML(t, htmlPath, "<div><span>ID-9</span><p>new</p></div>", opt, testastic.Update())
		testastic.AssertFile(t, filePath, "id=ID-9\nstatus=new\n", opt, testastic.Update())

		// then: each updated file retains the scoped matcher placeholder and new literal value
		for _, path := range []string{jsonPath, yamlPath, htmlPath, filePath} {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read %s: %v", path, err)
			}

			got := string(content)
			if !strings.Contains(got, "{{scopedUpd}}") || !strings.Contains(got, "new") {
				t.Errorf("%s: expected preserved matcher and updated value, got:\n%s", path, got)
			}
		}
	})

	t.Run("accumulates distinct names and applies last-wins for duplicate names", func(t *testing.T) {
		t.Parallel()

		// given: an expected file using two scoped matchers
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"a": "{{mA}}", "b": "{{mB}}"}`)

		// when: supplying two distinct matchers and overriding the second name
		passT := &mockT{}
		testastic.AssertJSON(passT, path, `{"a": "A-1", "b": "B2-1"}`,
			testastic.WithMatcher("mA", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mA", prefix: "A-"}, nil
			}),
			testastic.WithMatcher("mB", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mB", prefix: "B1-"}, nil
			}),
			testastic.WithMatcher("mB", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mB", prefix: "B2-"}, nil
			}),
		)

		failT := &mockT{}
		testastic.AssertJSON(failT, path, `{"a": "A-1", "b": "B1-1"}`,
			testastic.WithMatcher("mA", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mA", prefix: "A-"}, nil
			}),
			testastic.WithMatcher("mB", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mB", prefix: "B1-"}, nil
			}),
			testastic.WithMatcher("mB", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "mB", prefix: "B2-"}, nil
			}),
		)

		// then: both names work and the later mB factory wins
		if passT.failed {
			t.Errorf("expected passT to succeed, got:\n%s", passT.message)
		}

		if !failT.failed {
			t.Error("expected failT to fail when overridden mB rejects B1-1")
		}
	})

	t.Run("isolates parallel subtests using the same matcher name", func(t *testing.T) {
		t.Parallel()

		for i := range 8 {
			prefix := fmt.Sprintf("P%d-", i)

			t.Run(fmt.Sprintf("worker-%d", i), func(t *testing.T) {
				t.Parallel()

				// given: a parallel subtest with its own matcher implementation under a shared name
				path := filepath.Join(t.TempDir(), "expected.json")
				writeTestFile(t, path, `{"id": "{{parallelToken}}"}`)

				// when: asserting with the subtest-local matcher
				// then: only this subtest's prefix matches
				testastic.AssertJSON(t, path, fmt.Sprintf(`{"id": "%s42"}`, prefix),
					testastic.WithMatcher("parallelToken", func(string) (testastic.Matcher, error) {
						return localStringMatcher{name: "parallelToken", prefix: prefix}, nil
					}),
				)
			})
		}
	})

	t.Run("fails when factory returns nil matcher with nil error", func(t *testing.T) {
		t.Parallel()

		// given: a scoped matcher factory returning (nil, nil)
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"v": "{{nilReturning}}"}`)

		mt := &mockT{}

		// when: asserting JSON with the nil-returning factory
		testastic.AssertJSON(mt, path, `{"v": "anything"}`,
			testastic.WithMatcher("nilReturning", func(string) (testastic.Matcher, error) {
				return nil, nil //nolint:nilnil // explicitly testing (nil, nil) handling
			}),
		)

		// then: the assertion fails fatally with a nil matcher parse error
		if !mt.fatal {
			t.Error("expected nil matcher factory result to fail fatally")
		}

		if !strings.Contains(mt.message, "nil matcher") {
			t.Errorf("expected nil matcher error, got:\n%s", mt.message)
		}
	})

	invalidOpts := []struct {
		name string
		opt  testastic.DocumentOption
	}{
		{
			name: "empty name",
			opt: testastic.WithMatcher("", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "x"}, nil
			}),
		},
		{
			name: "whitespace in name",
			opt: testastic.WithMatcher("bad name", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "x"}, nil
			}),
		},
		{
			name: "closing braces in name",
			opt: testastic.WithMatcher("bad}}name", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "x"}, nil
			}),
		},
		{
			name: "nil factory",
			opt:  testastic.WithMatcher("validNilFactory", nil),
		},
		{
			name: "built-in regex",
			opt: testastic.WithMatcher("regex", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "regex"}, nil
			}),
		},
		{
			name: "built-in oneOf",
			opt: testastic.WithMatcher("oneOf", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "oneOf"}, nil
			}),
		},
	}

	for _, tc := range invalidOpts {
		t.Run("rejects "+tc.name+" without draining reader", func(t *testing.T) {
			t.Parallel()

			// given: an io.Reader input and an invalid WithMatcher option
			reader := &trackingReader{data: `{"a": 1}`}
			mt := &mockT{}

			// when: invoking AssertJSON with the invalid option
			testastic.AssertJSON(mt, "nonexistent.json", reader, tc.opt)

			// then: the assertion fails fatally before reading from the reader
			if !mt.fatal {
				t.Errorf("%s: expected fatal error", tc.name)
			}

			if reader.read.Load() {
				t.Errorf("%s: expected reader not to be drained", tc.name)
			}
		})
	}

	t.Run("bare regex and oneOf return syntax errors", func(t *testing.T) {
		t.Parallel()

		// given: expected files containing bare {{regex}} and {{oneOf}}
		dir := t.TempDir()
		regexFile := filepath.Join(dir, "regex.json")
		oneOfFile := filepath.Join(dir, "oneof.json")

		writeTestFile(t, regexFile, `{"v": "{{regex}}"}`)
		writeTestFile(t, oneOfFile, `{"v": "{{oneOf}}"}`)

		mtRegex := &mockT{}
		mtOneOf := &mockT{}

		// when: asserting against those expected files
		testastic.AssertJSON(mtRegex, regexFile, `{"v": "abc"}`)
		testastic.AssertJSON(mtOneOf, oneOfFile, `{"v": "abc"}`)

		// then: both fail with syntax errors instead of unknown matcher
		if !mtRegex.fatal {
			t.Error("expected bare regex to fail fatally")
		}

		if !strings.Contains(mtRegex.message, "invalid regex syntax") {
			t.Errorf("expected invalid regex syntax error, got:\n%s", mtRegex.message)
		}

		if !mtOneOf.fatal {
			t.Error("expected bare oneOf to fail fatally")
		}

		if !strings.Contains(mtOneOf.message, "invalid oneOf syntax") {
			t.Errorf("expected invalid oneOf syntax error, got:\n%s", mtOneOf.message)
		}
	})

	t.Run("HTML unknown matcher error mentions WithMatcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with an unregistered custom matcher
		path := filepath.Join(t.TempDir(), "expected.html")
		writeTestFile(t, path, "<p>{{neverRegistered}}</p>")

		mt := &mockT{}

		// when: asserting HTML
		testastic.AssertHTML(mt, path, "<p>hello</p>")

		// then: the fatal error mentions WithMatcher
		if !mt.fatal {
			t.Error("expected unknown HTML matcher to fail fatally")
		}

		if !strings.Contains(mt.message, "WithMatcher") {
			t.Errorf("expected WithMatcher hint in error, got:\n%s", mt.message)
		}
	})

	t.Run("accepts nil-slice custom matcher returned by factory", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and a slice-backed Matcher returning a zero-value nil slice
		path := filepath.Join(t.TempDir(), "expected.json")
		writeTestFile(t, path, `{"v": "{{emptyAllow}}"}`)

		// when: asserting with a factory that returns a typed-nil slice Matcher
		// then: parseMatcher invokes Match without rejecting it as a nil receiver
		testastic.AssertJSON(t, path, `{"v": ""}`,
			testastic.WithMatcher("emptyAllow", func(string) (testastic.Matcher, error) {
				var allow emptySliceMatcher

				return allow, nil
			}),
		)
	})

	t.Run("does not invoke custom matcher on ignored attribute in failing unordered HTML sibling", func(t *testing.T) {
		t.Parallel()

		// given: an unordered HTML list where the second item fails on <span> and its ignored attr has a custom matcher
		path := filepath.Join(t.TempDir(), "expected.html")
		writeTestFile(t, path, `<ul><li>a</li><li><span data-id="{{track}}">old</span></li></ul>`)

		var calls atomic.Int32

		mt := &mockT{}

		// when: asserting HTML with IgnoreChildOrder and IgnoreAttributeAt
		testastic.AssertHTML(mt, path,
			`<ul><li>a</li><li><span data-id="bad">new</span></li></ul>`,
			testastic.IgnoreChildOrder(),
			testastic.IgnoreAttributeAt("html > body > ul > li > span@data-id"),
			testastic.WithMatcher("track", func(string) (testastic.Matcher, error) {
				return countingMatcher{calls: &calls}, nil
			}),
		)

		// then: the assertion fails on <span> without evaluating the ignored attribute's custom matcher
		if !mt.failed {
			t.Fatal("expected AssertHTML to fail on <span>")
		}

		if got := calls.Load(); got != 0 {
			t.Errorf("got %d matcher calls, want 0", got)
		}
	})
}

type proseDescriptionMatcher struct {
	prefix string
}

func (m proseDescriptionMatcher) Match(actual any) bool {
	s, ok := actual.(string)

	return ok && strings.HasPrefix(s, m.prefix)
}

func (m proseDescriptionMatcher) String() string {
	return "a string starting with " + m.prefix
}

func TestMatcherEdgeCasesAndEmbeddedSupport(t *testing.T) {
	t.Parallel()

	t.Run("custom matcher prose String is shown in diff while Update preserves template expression", func(t *testing.T) {
		t.Parallel()

		// given: expected files using a custom matcher whose String() is human prose
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "prose.json")
		yamlPath := filepath.Join(dir, "prose.yaml")
		htmlPath := filepath.Join(dir, "prose.html")
		filePath := filepath.Join(dir, "prose.txt")

		writeTestFile(t, jsonPath, `{"id": "{{proseID}}", "status": "old"}`)
		writeTestFile(t, yamlPath, "id: {{proseID}}\nstatus: old\n")
		writeTestFile(t, htmlPath, `<div><span>{{proseID}}</span><p>old</p></div>`)
		writeTestFile(t, filePath, "id={{proseID}}\nstatus=old\n")

		opt := testastic.WithMatcher("proseID", func(string) (testastic.Matcher, error) {
			return proseDescriptionMatcher{prefix: "ORD-"}, nil
		})

		// when: asserting a non-matching value in JSON
		mtFail := &mockT{}
		testastic.AssertJSON(mtFail, jsonPath, `{"id": "BAD-1", "status": "old"}`, opt)

		// then: the failure diff displays the matcher's prose description
		if !mtFail.failed {
			t.Error("expected AssertJSON to fail on BAD-1")
		}

		if !strings.Contains(mtFail.message, "a string starting with ORD-") {
			t.Errorf("expected prose description in diff, got:\n%s", mtFail.message)
		}

		// when: updating each format with a valid matcher value and changed literal field
		testastic.AssertJSON(t, jsonPath, `{"id": "ORD-9", "status": "new"}`, opt, testastic.Update())
		testastic.AssertYAML(t, yamlPath, "id: ORD-9\nstatus: new\n", opt, testastic.Update())
		testastic.AssertHTML(t, htmlPath, `<div><span>ORD-9</span><p>new</p></div>`, opt, testastic.Update())
		testastic.AssertFile(t, filePath, "id=ORD-9\nstatus=new\n", opt, testastic.Update())

		// then: updated files preserve {{proseID}} rather than writing the prose description
		for _, path := range []string{jsonPath, yamlPath, htmlPath, filePath} {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read %s: %v", path, err)
			}

			got := string(content)
			if !strings.Contains(got, "{{proseID}}") {
				t.Errorf("%s: expected {{proseID}} to be preserved, got:\n%s", path, got)
			}

			if strings.Contains(got, "a string starting with ORD-") {
				t.Errorf("%s: did not expect prose description in updated file:\n%s", path, got)
			}
		}
	})

	t.Run("embedded matchers work inside JSON and YAML string values", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML files with matchers embedded inside strings
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "embedded.json")
		yamlPath := filepath.Join(dir, "embedded.yaml")

		writeTestFile(t, jsonPath,
			`{"url": "https://example.com/users/{{anyUUID}}", "tag": "v{{anyInt}}-{{anyString}}"}`)
		writeTestFile(t, yamlPath,
			"url: \"https://example.com/users/{{anyUUID}}\"\ntag: \"v{{anyInt}}-{{anyString}}\"\n")

		uuid := "550e8400-e29b-41d4-a716-446655440000"

		// when: asserting matching and non-matching values
		testastic.AssertJSON(t, jsonPath,
			`{"url": "https://example.com/users/`+uuid+`", "tag": "v2-beta"}`)
		testastic.AssertYAML(t, yamlPath,
			"url: \"https://example.com/users/"+uuid+"\"\ntag: \"v2-beta\"\n")

		mtJSON := &mockT{}
		testastic.AssertJSON(mtJSON, jsonPath,
			`{"url": "https://example.com/users/not-a-uuid", "tag": "v2-beta"}`)

		mtYAML := &mockT{}
		testastic.AssertYAML(mtYAML, yamlPath,
			"url: \"https://example.com/users/not-a-uuid\"\ntag: \"v2-beta\"\n")

		// then: failures show the original matcher expression without leaking internal placeholders
		if !mtJSON.failed {
			t.Error("expected AssertJSON to fail on invalid embedded UUID")
		}

		if strings.Contains(mtJSON.message, "__TESTASTIC_") {
			t.Errorf("internal placeholder leaked in JSON diff:\n%s", mtJSON.message)
		}

		if !strings.Contains(mtJSON.message, "{{anyUUID}}") {
			t.Errorf("expected {{anyUUID}} in JSON diff:\n%s", mtJSON.message)
		}

		if !mtYAML.failed {
			t.Error("expected AssertYAML to fail on invalid embedded UUID")
		}

		if strings.Contains(mtYAML.message, "__TESTASTIC_") {
			t.Errorf("internal placeholder leaked in YAML diff:\n%s", mtYAML.message)
		}

		if !strings.Contains(mtYAML.message, "{{anyUUID}}") {
			t.Errorf("expected {{anyUUID}} in YAML diff:\n%s", mtYAML.message)
		}
	})

	t.Run("rejects trailing invalid tokens in regex and oneOf matchers", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name    string
			content string
			wantErr string
		}{
			{
				name:    "regex backtick trailing junk",
				content: `{"v": "{{regex ` + "`foo`" + ` junk}}"}`,
				wantErr: "invalid regex syntax",
			},
			{
				name:    "regex quoted trailing junk",
				content: `{"v": "{{regex \"foo\" junk}}"}`,
				wantErr: "invalid regex syntax",
			},
			{
				name:    "oneOf trailing unquoted token",
				content: `{"v": "{{oneOf \"active\" pending}}"}`,
				wantErr: "invalid oneOf syntax",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: an expected JSON file with trailing tokens after a valid matcher argument
				path := filepath.Join(t.TempDir(), "bad.json")
				writeTestFile(t, path, tc.content)

				mt := &mockT{}

				// when: asserting against the malformed expected file
				testastic.AssertJSON(mt, path, `{"v": "foo"}`)

				// then: it fails fatally with a matcher syntax error
				if !mt.fatal {
					t.Errorf("%s: expected fatal syntax error", tc.name)
				}

				if !strings.Contains(mt.message, tc.wantErr) {
					t.Errorf("%s: expected %q in error, got:\n%s", tc.name, tc.wantErr, mt.message)
				}
			})
		}
	})

	t.Run("embedded anyFloat accepts scientific notation and rejects trailing dot", func(t *testing.T) {
		t.Parallel()

		// given: a text file embedding anyFloat
		path := filepath.Join(t.TempDir(), "float.txt")
		writeTestFile(t, path, "val={{anyFloat}}\n")

		mtBad := &mockT{}

		// when: matching scientific notation vs a trailing dot
		testastic.AssertFile(t, path, "val=1.5e-3\n")
		testastic.AssertFile(mtBad, path, "val=123.\n")

		// then: scientific notation passes and trailing dot fails
		if !mtBad.failed {
			t.Error("expected trailing dot float to fail")
		}
	})

	t.Run("YAML update preserves brace-quantifier regex and fails on invalid actual YAML", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file with a double-quoted regex containing a brace quantifier
		dir := t.TempDir()
		yamlPath := filepath.Join(dir, "regex.yaml")
		writeTestFile(t, yamlPath, "code: {{regex \"^\\d{2,4}$\"}}\nstatus: old\n")

		// when: updating with a changed status field
		testastic.AssertYAML(t, yamlPath, "code: \"123\"\nstatus: new\n", testastic.Update())

		// then: the updated YAML unquotes the brace-quantifier regex cleanly and passes re-assertion
		content, err := os.ReadFile(yamlPath)
		if err != nil {
			t.Fatalf("failed to read updated YAML: %v", err)
		}

		if !strings.Contains(string(content), `code: {{regex "^\d{2,4}$"}}`) {
			t.Errorf("expected unquoted brace-quantifier regex, got:\n%s", content)
		}

		testastic.AssertYAML(t, yamlPath, "code: \"4567\"\nstatus: new\n")

		// when: creating a missing expected YAML file from invalid YAML
		missingPath := filepath.Join(dir, "invalid.yaml")
		mtInvalid := &mockT{}
		testastic.AssertYAML(mtInvalid, missingPath, "a: [1, 2\n", testastic.Update())

		// then: it fails fatally without writing a corrupt file
		if !mtInvalid.fatal {
			t.Error("expected invalid actual YAML to fail fatally")
		}

		_, statErr := os.Stat(missingPath)
		if !os.IsNotExist(statErr) {
			t.Errorf("expected corrupt file not to be created, stat err=%v", statErr)
		}
	})

	t.Run("JSON and double-quoted YAML updates round-trip escaped matchers without double escaping", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML files containing JSON-escaped oneOf, regex, and embedded matchers
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "escaped.json")
		yamlPath := filepath.Join(dir, "escaped.yaml")

		expectedJSON := `{
  "status": "{{oneOf \"active\" \"pending\"}}",
  "code": "{{regex \"^\\\\d{3}$\"}}",
  "email": "{{regex ` + "`^[a-z]+@example\\.com$`" + `}}",
  "msg": "state={{oneOf \"active\" \"pending\"}}",
  "label": "old"
}`
		expectedYAML := "msg: \"state={{oneOf \\\"active\\\" \\\"pending\\\"}}\"\nlabel: old\n"

		writeTestFile(t, jsonPath, expectedJSON)
		writeTestFile(t, yamlPath, expectedYAML)

		actualJSON := `{"status":"active","code":"123","email":"a@example.com","msg":"state=pending","label":"new"}`
		actualYAML := "msg: \"state=pending\"\nlabel: new\n"

		// when: updating both files and then re-asserting against different matching values
		testastic.AssertJSON(t, jsonPath, actualJSON, testastic.Update())
		testastic.AssertYAML(t, yamlPath, actualYAML, testastic.Update())

		// then: re-assertion passes cleanly without syntax errors or double escaping
		testastic.AssertJSON(t, jsonPath,
			`{"status":"pending","code":"456","email":"bob@example.com","msg":"state=active","label":"new"}`)
		testastic.AssertYAML(t, yamlPath, "msg: \"state=active\"\nlabel: new\n")
	})

	t.Run("JSON object key with embedded matcher fails instead of leaking placeholder", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file with an embedded matcher inside an object key
		path := filepath.Join(t.TempDir(), "key.json")
		writeTestFile(t, path, `{"user-{{anyInt}}": "alice"}`)

		mt := &mockT{}

		// when: asserting JSON against the file
		testastic.AssertJSON(mt, path, `{"user-1": "alice"}`)

		// then: it fails fatally with a clear map-key error and no leaked placeholder
		if !mt.fatal {
			t.Error("expected embedded matcher in JSON key to fail fatally")
		}

		if !strings.Contains(mt.message, "matchers are not supported in map keys") {
			t.Errorf("expected map key matcher error, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, "__TESTASTIC_") {
			t.Errorf("internal placeholder leaked in error:\n%s", mt.message)
		}
	})

	t.Run("YAML lexer handles block-scalar regexes, apostrophe keys, and multiline quotes", func(t *testing.T) {
		t.Parallel()

		// given: YAML with a block scalar regex after literal quotes, an apostrophe key, and a multiline double-quoted value
		dir := t.TempDir()
		blockPath := filepath.Join(dir, "block.yaml")
		quotedPath := filepath.Join(dir, "quoted.yaml")

		blockExpected := "script: |\n  echo \"{{regex `^\\bfoo\\b$`}}\"\nlabel: old\n"
		quotedExpected := "user's: \"state={{oneOf \\\"active\\\" \\\"pending\\\"}}\"\n" +
			"msg: \"hello\n  {{oneOf \\\"active\\\" \\\"pending\\\"}}\"\nlabel: old\n"

		writeTestFile(t, blockPath, blockExpected)
		writeTestFile(t, quotedPath, quotedExpected)

		// when: asserting and updating both YAML files
		testastic.AssertYAML(t, blockPath, "script: |\n  echo \"foo\"\nlabel: old\n")
		testastic.AssertYAML(t, blockPath, "script: |\n  echo \"foo\"\nlabel: new\n", testastic.Update())

		testastic.AssertYAML(t, quotedPath,
			"user's: \"state=active\"\nmsg: \"hello pending\"\nlabel: new\n", testastic.Update())

		// then: block scalar regex escapes stay intact and updated double-quoted YAML matchers re-assert cleanly
		testastic.AssertYAML(t, blockPath, "script: |\n  echo \"foo\"\nlabel: new\n")
		testastic.AssertYAML(t, quotedPath, "user's: \"state=pending\"\nmsg: \"hello active\"\nlabel: new\n")
	})

	t.Run("YAML mapping key with matcher fails fatally instead of leaking placeholder", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file with a matcher inside a mapping key
		path := filepath.Join(t.TempDir(), "key.yaml")
		writeTestFile(t, path, "user-{{anyInt}}: alice\n")

		mt := &mockT{}

		// when: asserting YAML against the file
		testastic.AssertYAML(mt, path, "user-1: alice\n")

		// then: it fails fatally with a clear error and no leaked placeholder
		if !mt.fatal {
			t.Error("expected matcher in YAML map key to fail fatally")
		}

		if !strings.Contains(mt.message, "matchers are not supported in map keys") {
			t.Errorf("expected map key matcher error, got:\n%s", mt.message)
		}

		if strings.Contains(mt.message, "__TESTASTIC_") {
			t.Errorf("internal placeholder leaked in error:\n%s", mt.message)
		}
	})
}

func mustMarshalJSONString(t *testing.T, value string) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("failed to marshal JSON string %q: %v", value, err)
	}

	return string(encoded)
}

func TestAnyURLMatcherValidation(t *testing.T) {
	t.Parallel()

	validURLs := []string{
		"http://a",
		"https://example.com",
		"http://127.0.0.1/health",
		"http://localhost:8080/api?x=1#top",
		"https://[::1]:8443/status",
		"http://[::1]",
		"HTTP://EXAMPLE.COM",
		"http://example.com:65535",
	}

	invalidURLs := []string{
		"",
		"http://:8080",
		"http://@@",
		"http://[invalid",
		"http://a%zz",
		"http://example.com:99999",
		"http://example.com:99999999999999999999",
		"http://example.com:0",
		"http://example.com:",
		"http://[::1]:",
		"http://",
		"ftp://example.com",
		"http://exa mple.com",
		"http://example.com/a\tb",
		"http://example.com/a\x7fb",
		"http:example.com",
	}

	t.Run("JSON whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON templates using whole-value and embedded anyURL matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.json")
		embeddedPath := filepath.Join(dir, "embedded.json")

		writeTestFile(t, wholePath, `{"url": "{{anyURL}}"}`)
		writeTestFile(t, embeddedPath, `{"msg": "visit {{anyURL}} now"}`)

		// when: asserting valid URLs against both templates
		// then: every valid URL matches
		for _, candidate := range validURLs {
			testastic.AssertJSON(t, wholePath, `{"url": `+mustMarshalJSONString(t, candidate)+`}`)
			testastic.AssertJSON(t, embeddedPath, `{"msg": `+mustMarshalJSONString(t, "visit "+candidate+" now")+`}`)
		}

		// when: asserting invalid URLs and non-string JSON values
		// then: every invalid input fails the assertion without a fatal parse error
		for _, candidate := range invalidURLs {
			mtWhole := &mockT{}
			testastic.AssertJSON(mtWhole, wholePath, `{"url": `+mustMarshalJSONString(t, candidate)+`}`)

			if !mtWhole.failed || mtWhole.fatal {
				t.Errorf("JSON whole %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtWhole.failed, mtWhole.fatal)
			}

			mtEmbedded := &mockT{}
			testastic.AssertJSON(mtEmbedded, embeddedPath, `{"msg": `+mustMarshalJSONString(t, "visit "+candidate+" now")+`}`)

			if !mtEmbedded.failed || mtEmbedded.fatal {
				t.Errorf("JSON embedded %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtEmbedded.failed, mtEmbedded.fatal)
			}
		}

		for _, rawActual := range []string{`{"url": 123}`, `{"url": null}`} {
			mtNonString := &mockT{}
			testastic.AssertJSON(mtNonString, wholePath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("JSON whole %s: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}

		for _, rawActual := range []string{`{"msg": 123}`, `{"msg": null}`} {
			mtNonString := &mockT{}
			testastic.AssertJSON(mtNonString, embeddedPath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("JSON embedded %s: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}
	})

	t.Run("YAML whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected YAML templates using whole-value and embedded anyURL matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.yaml")
		embeddedPath := filepath.Join(dir, "embedded.yaml")

		writeTestFile(t, wholePath, "url: {{anyURL}}\n")
		writeTestFile(t, embeddedPath, "msg: \"visit {{anyURL}} now\"\n")

		// when: asserting valid URLs against both templates
		// then: every valid URL matches
		for _, candidate := range validURLs {
			testastic.AssertYAML(t, wholePath, "url: "+mustMarshalJSONString(t, candidate)+"\n")
			testastic.AssertYAML(t, embeddedPath, "msg: "+mustMarshalJSONString(t, "visit "+candidate+" now")+"\n")
		}

		// when: asserting invalid URLs and non-string YAML values
		// then: every invalid input fails the assertion without a fatal parse error
		for _, candidate := range invalidURLs {
			mtWhole := &mockT{}
			testastic.AssertYAML(mtWhole, wholePath, "url: "+mustMarshalJSONString(t, candidate)+"\n")

			if !mtWhole.failed || mtWhole.fatal {
				t.Errorf("YAML whole %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtWhole.failed, mtWhole.fatal)
			}

			mtEmbedded := &mockT{}
			testastic.AssertYAML(mtEmbedded, embeddedPath, "msg: "+mustMarshalJSONString(t, "visit "+candidate+" now")+"\n")

			if !mtEmbedded.failed || mtEmbedded.fatal {
				t.Errorf("YAML embedded %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtEmbedded.failed, mtEmbedded.fatal)
			}
		}

		for _, rawActual := range []string{"url: 123\n", "url: null\n"} {
			mtNonString := &mockT{}
			testastic.AssertYAML(mtNonString, wholePath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("YAML whole %q: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}

		for _, rawActual := range []string{"msg: 123\n", "msg: null\n"} {
			mtNonString := &mockT{}
			testastic.AssertYAML(mtNonString, embeddedPath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("YAML embedded %q: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}
	})

	t.Run("HTML whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected HTML templates using whole-value and embedded anyURL matchers in attributes and text
		dir := t.TempDir()
		wholeAttrPath := filepath.Join(dir, "whole_attr.html")
		wholeTextPath := filepath.Join(dir, "whole_text.html")
		embeddedAttrPath := filepath.Join(dir, "embedded_attr.html")
		embeddedTextPath := filepath.Join(dir, "embedded_text.html")

		writeTestFile(t, wholeAttrPath, `<a href="{{anyURL}}">link</a>`)
		writeTestFile(t, wholeTextPath, `<p>{{anyURL}}</p>`)
		writeTestFile(t, embeddedAttrPath, `<a href="redirect?next={{anyURL}}">link</a>`)
		writeTestFile(t, embeddedTextPath, `<p>visit {{anyURL}} now</p>`)

		// when: asserting valid URLs against all templates
		// then: every valid URL matches
		for _, candidate := range validURLs {
			testastic.AssertHTML(t, wholeAttrPath, fmt.Sprintf(`<a href="%s">link</a>`, candidate))
			testastic.AssertHTML(t, wholeTextPath, fmt.Sprintf(`<p>%s</p>`, candidate))
			testastic.AssertHTML(t, embeddedAttrPath, fmt.Sprintf(`<a href="redirect?next=%s">link</a>`, candidate))
			testastic.AssertHTML(t, embeddedTextPath, fmt.Sprintf(`<p>visit %s now</p>`, candidate))
		}

		// when: asserting invalid URLs against all templates
		// then: every invalid URL fails the assertion without a fatal parse error
		for _, candidate := range invalidURLs {
			for _, tc := range []struct {
				path   string
				actual string
			}{
				{path: wholeAttrPath, actual: fmt.Sprintf(`<a href="%s">link</a>`, candidate)},
				{path: wholeTextPath, actual: fmt.Sprintf(`<p>%s</p>`, candidate)},
				{path: embeddedAttrPath, actual: fmt.Sprintf(`<a href="redirect?next=%s">link</a>`, candidate)},
				{path: embeddedTextPath, actual: fmt.Sprintf(`<p>visit %s now</p>`, candidate)},
			} {
				mt := &mockT{}
				testastic.AssertHTML(mt, tc.path, tc.actual)

				if !mt.failed || mt.fatal {
					t.Errorf("HTML %q (%s): got failed=%v fatal=%v, want failed=true fatal=false",
						candidate, tc.path, mt.failed, mt.fatal)
				}
			}
		}
	})

	t.Run("plain text whole-line and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected plain text templates using whole-line and embedded anyURL matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.txt")
		embeddedPath := filepath.Join(dir, "embedded.txt")

		writeTestFile(t, wholePath, "{{anyURL}}\n")
		writeTestFile(t, embeddedPath, "visit {{anyURL}} now\n")

		// when: asserting valid URLs against both templates
		// then: every valid URL matches
		for _, candidate := range validURLs {
			testastic.AssertFile(t, wholePath, candidate+"\n")
			testastic.AssertFile(t, embeddedPath, "visit "+candidate+" now\n")
		}

		// when: asserting invalid URLs against both templates
		// then: every invalid URL fails the assertion without a fatal parse error
		for _, candidate := range invalidURLs {
			mtWhole := &mockT{}
			testastic.AssertFile(mtWhole, wholePath, candidate+"\n")

			if !mtWhole.failed || mtWhole.fatal {
				t.Errorf("file whole %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtWhole.failed, mtWhole.fatal)
			}

			mtEmbedded := &mockT{}
			testastic.AssertFile(mtEmbedded, embeddedPath, "visit "+candidate+" now\n")

			if !mtEmbedded.failed || mtEmbedded.fatal {
				t.Errorf("file embedded %q: got failed=%v fatal=%v, want failed=true fatal=false",
					candidate, mtEmbedded.failed, mtEmbedded.fatal)
			}
		}
	})
}

func TestAnyUUIDMatcherValidation(t *testing.T) {
	t.Parallel()

	validUUIDs := []struct {
		name  string
		value string
	}{
		{name: "lowercase v4", value: "550e8400-e29b-41d4-a716-446655440000"},
		{name: "uppercase v4", value: "550E8400-E29B-41D4-A716-446655440000"},
		{name: "mixed-case v4", value: "550e8400-E29b-41D4-a716-446655440000"},
		{name: "nil UUID", value: "00000000-0000-0000-0000-000000000000"},
		{name: "v7 UUID", value: "018f6b1c-7e2a-7c3b-8a4f-123456789abc"},
		{name: "v8 UUID", value: "ffffffff-ffff-8fff-ffff-ffffffffffff"},
	}

	invalidUUIDs := []struct {
		name  string
		value string
	}{
		{name: "non-hex character", value: "550e8400-e29b-41d4-a716-44665544000g"},
		{name: "too short", value: "550e8400-e29b-41d4-a716-44665544000"},
		{name: "too long", value: "550e8400-e29b-41d4-a716-4466554400000"},
		{name: "wrong hyphen grouping", value: "550e8400e-29b-41d4-a716-446655440000"},
		{name: "missing hyphens", value: "550e8400e29b41d4a716446655440000"},
		{name: "empty string", value: ""},
	}

	t.Run("JSON whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON templates using whole-value and embedded anyUUID matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.json")
		embeddedPath := filepath.Join(dir, "embedded.json")

		writeTestFile(t, wholePath, `{"id": "{{anyUUID}}"}`)
		writeTestFile(t, embeddedPath, `{"path": "/items/{{anyUUID}}/details"}`)

		// when: asserting valid UUID variants against both templates
		// then: every case-insensitive 8-4-4-4-12 hex UUID matches
		for _, tc := range validUUIDs {
			testastic.AssertJSON(t, wholePath, `{"id": `+mustMarshalJSONString(t, tc.value)+`}`)
			testastic.AssertJSON(t, embeddedPath,
				`{"path": `+mustMarshalJSONString(t, "/items/"+tc.value+"/details")+`}`)
		}

		// when: asserting invalid UUID strings and non-string JSON values
		// then: every invalid input fails the assertion without a fatal parse error
		for _, tc := range invalidUUIDs {
			mtWhole := &mockT{}
			testastic.AssertJSON(mtWhole, wholePath, `{"id": `+mustMarshalJSONString(t, tc.value)+`}`)

			if !mtWhole.failed || mtWhole.fatal {
				t.Errorf("JSON whole %s (%q): got failed=%v fatal=%v, want failed=true fatal=false",
					tc.name, tc.value, mtWhole.failed, mtWhole.fatal)
			}

			mtEmbedded := &mockT{}
			testastic.AssertJSON(mtEmbedded, embeddedPath,
				`{"path": `+mustMarshalJSONString(t, "/items/"+tc.value+"/details")+`}`)

			if !mtEmbedded.failed || mtEmbedded.fatal {
				t.Errorf("JSON embedded %s (%q): got failed=%v fatal=%v, want failed=true fatal=false",
					tc.name, tc.value, mtEmbedded.failed, mtEmbedded.fatal)
			}
		}

		for _, rawActual := range []string{`{"id": 123}`, `{"id": true}`, `{"id": null}`} {
			mtNonString := &mockT{}
			testastic.AssertJSON(mtNonString, wholePath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("JSON whole %s: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}
	})

	t.Run("YAML whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected YAML templates using whole-value and embedded anyUUID matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.yaml")
		embeddedPath := filepath.Join(dir, "embedded.yaml")

		writeTestFile(t, wholePath, "id: {{anyUUID}}\n")
		writeTestFile(t, embeddedPath, "path: \"/items/{{anyUUID}}/details\"\n")

		// when: asserting valid UUID variants against both templates
		// then: every case-insensitive 8-4-4-4-12 hex UUID matches
		for _, tc := range validUUIDs {
			testastic.AssertYAML(t, wholePath, "id: "+mustMarshalJSONString(t, tc.value)+"\n")
			testastic.AssertYAML(t, embeddedPath,
				"path: "+mustMarshalJSONString(t, "/items/"+tc.value+"/details")+"\n")
		}

		// when: asserting invalid UUID strings and non-string YAML values
		// then: every invalid input fails the assertion without a fatal parse error
		for _, tc := range invalidUUIDs {
			mtWhole := &mockT{}
			testastic.AssertYAML(mtWhole, wholePath, "id: "+mustMarshalJSONString(t, tc.value)+"\n")

			if !mtWhole.failed || mtWhole.fatal {
				t.Errorf("YAML whole %s (%q): got failed=%v fatal=%v, want failed=true fatal=false",
					tc.name, tc.value, mtWhole.failed, mtWhole.fatal)
			}

			mtEmbedded := &mockT{}
			testastic.AssertYAML(mtEmbedded, embeddedPath,
				"path: "+mustMarshalJSONString(t, "/items/"+tc.value+"/details")+"\n")

			if !mtEmbedded.failed || mtEmbedded.fatal {
				t.Errorf("YAML embedded %s (%q): got failed=%v fatal=%v, want failed=true fatal=false",
					tc.name, tc.value, mtEmbedded.failed, mtEmbedded.fatal)
			}
		}

		for _, rawActual := range []string{"id: 123\n", "id: true\n", "id: null\n"} {
			mtNonString := &mockT{}
			testastic.AssertYAML(mtNonString, wholePath, rawActual)

			if !mtNonString.failed || mtNonString.fatal {
				t.Errorf("YAML whole %q: got failed=%v fatal=%v, want failed=true fatal=false",
					rawActual, mtNonString.failed, mtNonString.fatal)
			}
		}
	})
}

func TestOneOfMatcherTypeSemantics(t *testing.T) {
	t.Parallel()

	t.Run("numeric candidates match strings and equivalent numbers in JSON and YAML", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML templates with numeric string oneOf candidates
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "numeric.json")
		yamlPath := filepath.Join(dir, "numeric.yaml")

		writeTestFile(t, jsonPath, `{"val": "{{oneOf \"1\" \"2\"}}"}`)
		writeTestFile(t, yamlPath, "val: {{oneOf \"1\" \"2\"}}\n")

		// when: asserting matching string and numeric values
		// then: exact strings and numerically equal integers and floats match in both formats
		for _, actual := range []string{`{"val": "1"}`, `{"val": "2"}`, `{"val": 1}`, `{"val": 1.0}`, `{"val": 2}`} {
			testastic.AssertJSON(t, jsonPath, actual)
		}

		for _, actual := range []string{"val: \"1\"\n", "val: \"2\"\n", "val: 1\n", "val: 1.0\n", "val: 2\n"} {
			testastic.AssertYAML(t, yamlPath, actual)
		}

		// when: asserting non-matching strings, numbers, booleans, and null
		// then: every non-matching value fails the assertion without a fatal error
		for _, actual := range []string{`{"val": "1.0"}`, `{"val": "3"}`, `{"val": 3}`, `{"val": true}`, `{"val": null}`} {
			mt := &mockT{}
			testastic.AssertJSON(mt, jsonPath, actual)

			if !mt.failed || mt.fatal {
				t.Errorf("JSON %s: got failed=%v fatal=%v, want failed=true fatal=false",
					actual, mt.failed, mt.fatal)
			}
		}

		for _, actual := range []string{"val: \"1.0\"\n", "val: \"3\"\n", "val: 3\n", "val: true\n", "val: null\n"} {
			mt := &mockT{}
			testastic.AssertYAML(mt, yamlPath, actual)

			if !mt.failed || mt.fatal {
				t.Errorf("YAML %q: got failed=%v fatal=%v, want failed=true fatal=false",
					actual, mt.failed, mt.fatal)
			}
		}
	})

	t.Run("boolean candidates match strings and booleans in JSON and YAML", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML templates with boolean oneOf candidates
		dir := t.TempDir()
		bothJSON := filepath.Join(dir, "both.json")
		bothYAML := filepath.Join(dir, "both.yaml")
		trueOnlyJSON := filepath.Join(dir, "true_only.json")
		trueOnlyYAML := filepath.Join(dir, "true_only.yaml")
		mixedJSON := filepath.Join(dir, "mixed.json")
		mixedYAML := filepath.Join(dir, "mixed.yaml")

		writeTestFile(t, bothJSON, `{"flag": "{{oneOf \"true\" \"false\"}}"}`)
		writeTestFile(t, bothYAML, "flag: {{oneOf \"true\" \"false\"}}\n")
		writeTestFile(t, trueOnlyJSON, `{"flag": "{{oneOf \"true\"}}"}`)
		writeTestFile(t, trueOnlyYAML, "flag: {{oneOf \"true\"}}\n")
		writeTestFile(t, mixedJSON, `{"mode": "{{oneOf \"false\" \"auto\"}}"}`)
		writeTestFile(t, mixedYAML, "mode: {{oneOf \"false\" \"auto\"}}\n")

		// when: asserting matching string and boolean values
		// then: exact strings and matching booleans pass in both JSON and YAML
		for _, actual := range []string{`{"flag": "true"}`, `{"flag": "false"}`, `{"flag": true}`, `{"flag": false}`} {
			testastic.AssertJSON(t, bothJSON, actual)
		}

		for _, actual := range []string{"flag: \"true\"\n", "flag: \"false\"\n", "flag: true\n", "flag: false\n"} {
			testastic.AssertYAML(t, bothYAML, actual)
		}

		for _, actual := range []string{`{"flag": "true"}`, `{"flag": true}`} {
			testastic.AssertJSON(t, trueOnlyJSON, actual)
		}

		for _, actual := range []string{"flag: \"true\"\n", "flag: true\n"} {
			testastic.AssertYAML(t, trueOnlyYAML, actual)
		}

		for _, actual := range []string{`{"mode": false}`, `{"mode": "false"}`, `{"mode": "auto"}`} {
			testastic.AssertJSON(t, mixedJSON, actual)
		}

		for _, actual := range []string{"mode: false\n", "mode: \"false\"\n", "mode: auto\n"} {
			testastic.AssertYAML(t, mixedYAML, actual)
		}

		// when: asserting mismatched booleans, uppercase strings, numbers, and null
		// then: every non-matching value fails without a fatal error
		for _, actual := range []string{
			`{"flag": false}`,
			`{"flag": "false"}`,
			`{"flag": "TRUE"}`,
			`{"flag": 1}`,
			`{"flag": null}`,
		} {
			mt := &mockT{}
			testastic.AssertJSON(mt, trueOnlyJSON, actual)

			if !mt.failed || mt.fatal {
				t.Errorf("JSON trueOnly %s: got failed=%v fatal=%v, want failed=true fatal=false",
					actual, mt.failed, mt.fatal)
			}
		}

		for _, actual := range []string{
			"flag: false\n",
			"flag: \"false\"\n",
			"flag: \"TRUE\"\n",
			"flag: 1\n",
			"flag: null\n",
		} {
			mt := &mockT{}
			testastic.AssertYAML(mt, trueOnlyYAML, actual)

			if !mt.failed || mt.fatal {
				t.Errorf("YAML trueOnly %q: got failed=%v fatal=%v, want failed=true fatal=false",
					actual, mt.failed, mt.fatal)
			}
		}
	})

	t.Run("non-exact boolean-like candidates do not match JSON or YAML booleans", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML templates with uppercase, shorthand, and numeric candidates
		dir := t.TempDir()
		truthyJSON := filepath.Join(dir, "truthy.json")
		truthyYAML := filepath.Join(dir, "truthy.yaml")
		falsyJSON := filepath.Join(dir, "falsy.json")
		falsyYAML := filepath.Join(dir, "falsy.yaml")

		writeTestFile(t, truthyJSON, `{"flag": "{{oneOf \"TRUE\" \"True\" \"1\" \"t\"}}"}`)
		writeTestFile(t, truthyYAML, "flag: {{oneOf \"TRUE\" \"True\" \"1\" \"t\"}}\n")
		writeTestFile(t, falsyJSON, `{"flag": "{{oneOf \"FALSE\" \"False\" \"0\" \"f\"}}"}`)
		writeTestFile(t, falsyYAML, "flag: {{oneOf \"FALSE\" \"False\" \"0\" \"f\"}}\n")

		// when: asserting JSON and YAML boolean true and false
		// then: non-exact candidates do not match booleans
		for _, tc := range []struct {
			name   string
			assert func(mt *mockT)
		}{
			{
				name: "JSON true",
				assert: func(mt *mockT) {
					testastic.AssertJSON(mt, truthyJSON, `{"flag": true}`)
				},
			},
			{
				name: "YAML true",
				assert: func(mt *mockT) {
					testastic.AssertYAML(mt, truthyYAML, "flag: true\n")
				},
			},
			{
				name: "JSON false",
				assert: func(mt *mockT) {
					testastic.AssertJSON(mt, falsyJSON, `{"flag": false}`)
				},
			},
			{
				name: "YAML false",
				assert: func(mt *mockT) {
					testastic.AssertYAML(mt, falsyYAML, "flag: false\n")
				},
			},
		} {
			mt := &mockT{}
			tc.assert(mt)

			if !mt.failed || mt.fatal {
				t.Errorf("%s: got failed=%v fatal=%v, want failed=true fatal=false",
					tc.name, mt.failed, mt.fatal)
			}
		}
	})
}

func TestMatcherExpressionHorizontalWhitespace(t *testing.T) {
	t.Parallel()

	t.Run("custom matcher trims leading and trailing horizontal whitespace", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name     string
			expr     string
			wantArgs string
		}{
			{name: "tab separator", expr: "{{custom\tfoo}}", wantArgs: "foo"},
			{name: "multiple spaces", expr: "{{custom   foo}}", wantArgs: "foo"},
			{name: "mixed spaces and tabs", expr: "{{custom \t foo}}", wantArgs: "foo"},
			{name: "trailing tab stripped", expr: "{{custom\tfoo\t}}", wantArgs: "foo"},
			{name: "no whitespace", expr: "{{custom}}", wantArgs: ""},
			{name: "internal tab preserved", expr: "{{custom\tfoo\tbar}}", wantArgs: "foo\tbar"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected files across formats using horizontal whitespace in a custom matcher expression
				dir := t.TempDir()
				filePath := filepath.Join(dir, "expected.txt")
				yamlPath := filepath.Join(dir, "expected.yaml")
				htmlPath := filepath.Join(dir, "expected.html")
				jsonPath := filepath.Join(dir, "expected.json")

				writeTestFile(t, filePath, tc.expr+"\n")
				writeTestFile(t, yamlPath, "val: "+tc.expr+"\n")
				writeTestFile(t, htmlPath, "<p>"+tc.expr+"</p>")
				writeTestFile(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.expr)+`}`)

				var gotArgs []string

				opt := testastic.WithMatcher("custom", func(args string) (testastic.Matcher, error) {
					gotArgs = append(gotArgs, args)

					return localStringMatcher{name: "custom", prefix: args}, nil
				})

				// when: asserting matching values across file, YAML, HTML, and JSON
				testastic.AssertFile(t, filePath, tc.wantArgs+"-ok\n", opt)
				testastic.AssertYAML(t, yamlPath, "val: "+mustMarshalJSONString(t, tc.wantArgs+"-ok")+"\n", opt)
				testastic.AssertHTML(t, htmlPath, "<p>"+tc.wantArgs+"-ok</p>", opt, testastic.PreserveWhitespace())
				testastic.AssertJSON(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.wantArgs+"-ok")+`}`, opt)

				// then: every format invokes the factory with the trimmed argument string
				if len(gotArgs) != 4 {
					t.Fatalf("got %d factory invocations, want 4", len(gotArgs))
				}

				for i, got := range gotArgs {
					if got != tc.wantArgs {
						t.Errorf("format %d: factory args = %q, want %q", i, got, tc.wantArgs)
					}
				}
			})
		}
	})

	t.Run("regex matcher accepts tab and multiple space separators", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name     string
			expr     string
			match    string
			mismatch string
		}{
			{
				name:     "tab with backtick pattern",
				expr:     "{{regex\t`^\\d+$`}}",
				match:    "12345",
				mismatch: "abc",
			},
			{
				name:     "multiple spaces with double-quoted pattern",
				expr:     `{{regex   "^[a-z]+$"}}`,
				match:    "hello",
				mismatch: "123",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected files using flexible horizontal whitespace in a regex matcher
				dir := t.TempDir()
				filePath := filepath.Join(dir, "expected.txt")
				yamlPath := filepath.Join(dir, "expected.yaml")
				htmlPath := filepath.Join(dir, "expected.html")
				jsonPath := filepath.Join(dir, "expected.json")

				writeTestFile(t, filePath, tc.expr+"\n")
				writeTestFile(t, yamlPath, "val: "+tc.expr+"\n")
				writeTestFile(t, htmlPath, "<p>"+tc.expr+"</p>")
				writeTestFile(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.expr)+`}`)

				// when: asserting matching values across all formats
				// then: every assertion passes
				testastic.AssertFile(t, filePath, tc.match+"\n")
				testastic.AssertYAML(t, yamlPath, "val: "+mustMarshalJSONString(t, tc.match)+"\n")
				testastic.AssertHTML(t, htmlPath, "<p>"+tc.match+"</p>")
				testastic.AssertJSON(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.match)+`}`)

				// when: asserting non-matching values
				// then: every format fails nonfatally
				for _, run := range []struct {
					format string
					assert func(mt *mockT)
				}{
					{format: "file", assert: func(mt *mockT) { testastic.AssertFile(mt, filePath, tc.mismatch+"\n") }},
					{format: "yaml", assert: func(mt *mockT) {
						testastic.AssertYAML(mt, yamlPath, "val: "+mustMarshalJSONString(t, tc.mismatch)+"\n")
					}},
					{format: "html", assert: func(mt *mockT) { testastic.AssertHTML(mt, htmlPath, "<p>"+tc.mismatch+"</p>") }},
					{format: "json", assert: func(mt *mockT) {
						testastic.AssertJSON(mt, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.mismatch)+`}`)
					}},
				} {
					mt := &mockT{}
					run.assert(mt)

					if !mt.failed || mt.fatal {
						t.Errorf("%s mismatch: got failed=%v fatal=%v, want failed=true fatal=false",
							run.format, mt.failed, mt.fatal)
					}
				}
			})
		}
	})

	t.Run("oneOf matcher accepts tab and multiple space separators", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			expr string
		}{
			{name: "tab separator", expr: "{{oneOf\t\"a\" \"b\"}}"},
			{name: "multiple spaces", expr: `{{oneOf  "a" "b"}}`},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected files using flexible horizontal whitespace in a oneOf matcher
				dir := t.TempDir()
				filePath := filepath.Join(dir, "expected.txt")
				yamlPath := filepath.Join(dir, "expected.yaml")
				htmlPath := filepath.Join(dir, "expected.html")
				jsonPath := filepath.Join(dir, "expected.json")

				writeTestFile(t, filePath, tc.expr+"\n")
				writeTestFile(t, yamlPath, "val: "+tc.expr+"\n")
				writeTestFile(t, htmlPath, "<p>"+tc.expr+"</p>")
				writeTestFile(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.expr)+`}`)

				// when: asserting matching values across all formats
				// then: every assertion passes
				testastic.AssertFile(t, filePath, "a\n")
				testastic.AssertFile(t, filePath, "b\n")
				testastic.AssertYAML(t, yamlPath, "val: a\n")
				testastic.AssertYAML(t, yamlPath, "val: b\n")
				testastic.AssertHTML(t, htmlPath, "<p>a</p>")
				testastic.AssertHTML(t, htmlPath, "<p>b</p>")
				testastic.AssertJSON(t, jsonPath, `{"val": "a"}`)
				testastic.AssertJSON(t, jsonPath, `{"val": "b"}`)

				// when: asserting a non-matching value
				// then: every format fails nonfatally
				for _, run := range []struct {
					format string
					assert func(mt *mockT)
				}{
					{format: "file", assert: func(mt *mockT) { testastic.AssertFile(mt, filePath, "c\n") }},
					{format: "yaml", assert: func(mt *mockT) { testastic.AssertYAML(mt, yamlPath, "val: c\n") }},
					{format: "html", assert: func(mt *mockT) { testastic.AssertHTML(mt, htmlPath, "<p>c</p>") }},
					{format: "json", assert: func(mt *mockT) { testastic.AssertJSON(mt, jsonPath, `{"val": "c"}`) }},
				} {
					mt := &mockT{}
					run.assert(mt)

					if !mt.failed || mt.fatal {
						t.Errorf("%s mismatch: got failed=%v fatal=%v, want failed=true fatal=false",
							run.format, mt.failed, mt.fatal)
					}
				}
			})
		}
	})

	t.Run("bare regex and oneOf with trailing tabs return syntax errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name    string
			expr    string
			wantErr string
		}{
			{name: "regex with tab", expr: "{{regex\t}}", wantErr: "invalid regex syntax"},
			{name: "regex with mixed whitespace", expr: "{{regex \t }}", wantErr: "invalid regex syntax"},
			{name: "oneOf with tab", expr: "{{oneOf\t}}", wantErr: "invalid oneOf syntax"},
			{name: "oneOf with mixed whitespace", expr: "{{oneOf \t }}", wantErr: "invalid oneOf syntax"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected files containing bare regex or oneOf matchers with trailing horizontal whitespace
				dir := t.TempDir()
				filePath := filepath.Join(dir, "expected.txt")
				yamlPath := filepath.Join(dir, "expected.yaml")
				htmlPath := filepath.Join(dir, "expected.html")
				jsonPath := filepath.Join(dir, "expected.json")

				writeTestFile(t, filePath, tc.expr+"\n")
				writeTestFile(t, yamlPath, "val: "+tc.expr+"\n")
				writeTestFile(t, htmlPath, "<p>"+tc.expr+"</p>")
				writeTestFile(t, jsonPath, `{"val": `+mustMarshalJSONString(t, tc.expr)+`}`)

				// when: asserting against each expected file
				// then: every format fails fatally with the syntax error rather than unknown matcher
				for _, run := range []struct {
					format string
					assert func(mt *mockT)
				}{
					{format: "file", assert: func(mt *mockT) { testastic.AssertFile(mt, filePath, "abc\n") }},
					{format: "yaml", assert: func(mt *mockT) { testastic.AssertYAML(mt, yamlPath, "val: abc\n") }},
					{format: "html", assert: func(mt *mockT) { testastic.AssertHTML(mt, htmlPath, "<p>abc</p>") }},
					{format: "json", assert: func(mt *mockT) { testastic.AssertJSON(mt, jsonPath, `{"val": "abc"}`) }},
				} {
					mt := &mockT{}
					run.assert(mt)

					if !mt.fatal {
						t.Errorf("%s: expected fatal syntax error", run.format)
					}

					if !strings.Contains(mt.message, tc.wantErr) {
						t.Errorf("%s: expected %q in error, got:\n%s", run.format, tc.wantErr, mt.message)
					}

					if strings.Contains(mt.message, "unknown matcher") {
						t.Errorf("%s: did not expect unknown matcher error, got:\n%s", run.format, mt.message)
					}
				}
			})
		}
	})
}

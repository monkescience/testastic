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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"id": "{{scopedOrder}}"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("id: {{scopedOrder}}\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte("<p>{{scopedOrder}}</p>"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("order={{scopedOrder}}\n"), 0o600))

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
		testastic.True(t, leaked.fatal)
		testastic.Contains(t, leaked.message, "unknown matcher")
	})

	t.Run("preserves scoped matchers during update mode", func(t *testing.T) {
		t.Parallel()

		// given: expected files with a scoped matcher and a changed literal field
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "update.json")
		yamlPath := filepath.Join(dir, "update.yaml")
		htmlPath := filepath.Join(dir, "update.html")
		filePath := filepath.Join(dir, "update.txt")

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"id": "{{scopedUpd}}", "status": "old"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("id: {{scopedUpd}}\nstatus: old\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte("<div><span>{{scopedUpd}}</span><p>old</p></div>"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("id={{scopedUpd}}\nstatus=old\n"), 0o600))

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
			testastic.RequireNoError(t, err)
			testastic.Contains(t, content, "{{scopedUpd}}")
			testastic.Contains(t, content, "new")
		}
	})

	t.Run("accumulates distinct names and applies last-wins for duplicate names", func(t *testing.T) {
		t.Parallel()

		// given: an expected file using two scoped matchers
		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"a": "{{mA}}", "b": "{{mB}}"}`), 0o600))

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
		testastic.False(t, passT.failed)
		testastic.True(t, failT.failed)
	})

	t.Run("isolates parallel subtests using the same matcher name", func(t *testing.T) {
		t.Parallel()

		for i := range 8 {
			prefix := fmt.Sprintf("P%d-", i)

			t.Run(fmt.Sprintf("worker-%d", i), func(t *testing.T) {
				t.Parallel()

				// given: a parallel subtest with its own matcher implementation under a shared name
				path := filepath.Join(t.TempDir(), "expected.json")
				testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"id": "{{parallelToken}}"}`), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"v": "{{nilReturning}}"}`), 0o600))

		mt := &mockT{}

		// when: asserting JSON with the nil-returning factory
		testastic.AssertJSON(mt, path, `{"v": "anything"}`,
			testastic.WithMatcher("nilReturning", func(string) (testastic.Matcher, error) {
				return nil, nil //nolint:nilnil // explicitly testing (nil, nil) handling
			}),
		)

		// then: the assertion fails fatally with a nil matcher parse error
		testastic.True(t, mt.fatal)
		testastic.Contains(t, mt.message, "nil matcher")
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
			testastic.True(t, mt.fatal)
			testastic.False(t, reader.read.Load())
		})
	}

	t.Run("bare regex and oneOf return syntax errors", func(t *testing.T) {
		t.Parallel()

		// given: expected files containing bare {{regex}} and {{oneOf}}
		dir := t.TempDir()
		regexFile := filepath.Join(dir, "regex.json")
		oneOfFile := filepath.Join(dir, "oneof.json")

		testastic.RequireNoError(t, os.WriteFile(regexFile, []byte(`{"v": "{{regex}}"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(oneOfFile, []byte(`{"v": "{{oneOf}}"}`), 0o600))

		mtRegex := &mockT{}
		mtOneOf := &mockT{}

		// when: asserting against those expected files
		testastic.AssertJSON(mtRegex, regexFile, `{"v": "abc"}`)
		testastic.AssertJSON(mtOneOf, oneOfFile, `{"v": "abc"}`)

		// then: both fail with syntax errors instead of unknown matcher
		testastic.True(t, mtRegex.fatal)
		testastic.Contains(t, mtRegex.message, "invalid regex syntax")

		testastic.True(t, mtOneOf.fatal)
		testastic.Contains(t, mtOneOf.message, "invalid oneOf syntax")
	})

	t.Run("HTML unknown matcher error mentions WithMatcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with an unregistered custom matcher
		path := filepath.Join(t.TempDir(), "expected.html")
		testastic.RequireNoError(t, os.WriteFile(path, []byte("<p>{{neverRegistered}}</p>"), 0o600))

		mt := &mockT{}

		// when: asserting HTML
		testastic.AssertHTML(mt, path, "<p>hello</p>")

		// then: the fatal error mentions WithMatcher
		testastic.True(t, mt.fatal)
		testastic.Contains(t, mt.message, "WithMatcher")
	})

	t.Run("accepts nil-slice custom matcher returned by factory", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file and a slice-backed Matcher returning a zero-value nil slice
		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"v": "{{emptyAllow}}"}`), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte(
			`<ul><li>a</li><li><span data-id="{{track}}">old</span></li></ul>`,
		), 0o600))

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
		testastic.RequireTrue(t, mt.failed)
		testastic.Equal(t, int32(0), calls.Load())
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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(`{"id": "{{proseID}}", "status": "old"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte("id: {{proseID}}\nstatus: old\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(htmlPath, []byte(`<div><span>{{proseID}}</span><p>old</p></div>`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(filePath, []byte("id={{proseID}}\nstatus=old\n"), 0o600))

		opt := testastic.WithMatcher("proseID", func(string) (testastic.Matcher, error) {
			return proseDescriptionMatcher{prefix: "ORD-"}, nil
		})

		// when: asserting a non-matching value in JSON
		mtFail := &mockT{}
		testastic.AssertJSON(mtFail, jsonPath, `{"id": "BAD-1", "status": "old"}`, opt)

		// then: the failure diff displays the matcher's prose description
		testastic.True(t, mtFail.failed)
		testastic.Contains(t, mtFail.message, "a string starting with ORD-")

		// when: updating each format with a valid matcher value and changed literal field
		testastic.AssertJSON(t, jsonPath, `{"id": "ORD-9", "status": "new"}`, opt, testastic.Update())
		testastic.AssertYAML(t, yamlPath, "id: ORD-9\nstatus: new\n", opt, testastic.Update())
		testastic.AssertHTML(t, htmlPath, `<div><span>ORD-9</span><p>new</p></div>`, opt, testastic.Update())
		testastic.AssertFile(t, filePath, "id=ORD-9\nstatus=new\n", opt, testastic.Update())

		// then: updated files preserve {{proseID}} rather than writing the prose description
		for _, path := range []string{jsonPath, yamlPath, htmlPath, filePath} {
			content, err := os.ReadFile(path)
			testastic.RequireNoError(t, err)
			testastic.Contains(t, string(content), "{{proseID}}")
			testastic.NotContains(t, string(content), "a string starting with ORD-")
		}
	})

	t.Run("embedded matchers work inside JSON and YAML string values", func(t *testing.T) {
		t.Parallel()

		// given: expected JSON and YAML files with matchers embedded inside strings
		dir := t.TempDir()
		jsonPath := filepath.Join(dir, "embedded.json")
		yamlPath := filepath.Join(dir, "embedded.yaml")

		testastic.RequireNoError(t, os.WriteFile(jsonPath,
			[]byte(`{"url": "https://example.com/users/{{anyUUID}}", "tag": "v{{anyInt}}-{{anyString}}"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath,
			[]byte("url: \"https://example.com/users/{{anyUUID}}\"\ntag: \"v{{anyInt}}-{{anyString}}\"\n"), 0o600))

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
		testastic.True(t, mtJSON.failed)
		testastic.NotContains(t, mtJSON.message, "__TESTASTIC_")
		testastic.Contains(t, mtJSON.message, "{{anyUUID}}")

		testastic.True(t, mtYAML.failed)
		testastic.NotContains(t, mtYAML.message, "__TESTASTIC_")
		testastic.Contains(t, mtYAML.message, "{{anyUUID}}")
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
				testastic.RequireNoError(t, os.WriteFile(path, []byte(tc.content), 0o600))

				mt := &mockT{}

				// when: asserting against the malformed expected file
				testastic.AssertJSON(mt, path, `{"v": "foo"}`)

				// then: it fails fatally with a matcher syntax error
				testastic.True(t, mt.fatal)
				testastic.Contains(t, mt.message, tc.wantErr)
			})
		}
	})

	t.Run("embedded anyFloat accepts scientific notation and rejects trailing dot", func(t *testing.T) {
		t.Parallel()

		// given: a text file embedding anyFloat
		path := filepath.Join(t.TempDir(), "float.txt")
		testastic.RequireNoError(t, os.WriteFile(path, []byte("val={{anyFloat}}\n"), 0o600))

		mtBad := &mockT{}

		// when: matching scientific notation vs a trailing dot
		testastic.AssertFile(t, path, "val=1.5e-3\n")
		testastic.AssertFile(mtBad, path, "val=123.\n")

		// then: scientific notation passes and trailing dot fails
		testastic.True(t, mtBad.failed)
	})

	t.Run("YAML update preserves brace-quantifier regex and fails on invalid actual YAML", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file with a double-quoted regex containing a brace quantifier
		dir := t.TempDir()
		yamlPath := filepath.Join(dir, "regex.yaml")
		testastic.RequireNoError(t, os.WriteFile(yamlPath,
			[]byte("code: {{regex \"^\\d{2,4}$\"}}\nstatus: old\n"), 0o600))

		// when: updating with a changed status field
		testastic.AssertYAML(t, yamlPath, "code: \"123\"\nstatus: new\n", testastic.Update())

		// then: the updated YAML unquotes the brace-quantifier regex cleanly and passes re-assertion
		content, err := os.ReadFile(yamlPath)
		testastic.RequireNoError(t, err)
		testastic.Contains(t, string(content), `code: {{regex "^\d{2,4}$"}}`)
		testastic.AssertYAML(t, yamlPath, "code: \"4567\"\nstatus: new\n")

		// when: creating a missing expected YAML file from invalid YAML
		missingPath := filepath.Join(dir, "invalid.yaml")
		mtInvalid := &mockT{}
		testastic.AssertYAML(mtInvalid, missingPath, "a: [1, 2\n", testastic.Update())

		// then: it fails fatally without writing a corrupt file
		testastic.True(t, mtInvalid.fatal)

		_, statErr := os.Stat(missingPath)
		testastic.True(t, os.IsNotExist(statErr))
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

		testastic.RequireNoError(t, os.WriteFile(jsonPath, []byte(expectedJSON), 0o600))
		testastic.RequireNoError(t, os.WriteFile(yamlPath, []byte(expectedYAML), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"user-{{anyInt}}": "alice"}`), 0o600))

		mt := &mockT{}

		// when: asserting JSON against the file
		testastic.AssertJSON(mt, path, `{"user-1": "alice"}`)

		// then: it fails fatally as invalid JSON rather than comparing against a placeholder key
		testastic.True(t, mt.fatal)
		testastic.NotContains(t, mt.message, "__TESTASTIC_")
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

		testastic.RequireNoError(t, os.WriteFile(blockPath, []byte(blockExpected), 0o600))
		testastic.RequireNoError(t, os.WriteFile(quotedPath, []byte(quotedExpected), 0o600))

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
		testastic.RequireNoError(t, os.WriteFile(path, []byte("user-{{anyInt}}: alice\n"), 0o600))

		mt := &mockT{}

		// when: asserting YAML against the file
		testastic.AssertYAML(mt, path, "user-1: alice\n")

		// then: it fails fatally with a clear error and no leaked placeholder
		testastic.True(t, mt.fatal)
		testastic.Contains(t, mt.message, "matchers are not supported in map keys")
		testastic.NotContains(t, mt.message, "__TESTASTIC_")
	})
}

func mustMarshalJSONString(t *testing.T, value string) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	testastic.RequireNoError(t, err)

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

		testastic.RequireNoError(t, os.WriteFile(wholePath, []byte(`{"url": "{{anyURL}}"}`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(embeddedPath, []byte(`{"msg": "visit {{anyURL}} now"}`), 0o600))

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
			testastic.True(t, mtWhole.failed)
			testastic.False(t, mtWhole.fatal)

			mtEmbedded := &mockT{}
			testastic.AssertJSON(mtEmbedded, embeddedPath, `{"msg": `+mustMarshalJSONString(t, "visit "+candidate+" now")+`}`)
			testastic.True(t, mtEmbedded.failed)
			testastic.False(t, mtEmbedded.fatal)
		}

		for _, rawActual := range []string{`{"url": 123}`, `{"url": null}`} {
			mtNonString := &mockT{}
			testastic.AssertJSON(mtNonString, wholePath, rawActual)
			testastic.True(t, mtNonString.failed)
			testastic.False(t, mtNonString.fatal)
		}

		for _, rawActual := range []string{`{"msg": 123}`, `{"msg": null}`} {
			mtNonString := &mockT{}
			testastic.AssertJSON(mtNonString, embeddedPath, rawActual)
			testastic.True(t, mtNonString.failed)
			testastic.False(t, mtNonString.fatal)
		}
	})

	t.Run("YAML whole-value and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected YAML templates using whole-value and embedded anyURL matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.yaml")
		embeddedPath := filepath.Join(dir, "embedded.yaml")

		testastic.RequireNoError(t, os.WriteFile(wholePath, []byte("url: {{anyURL}}\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(embeddedPath, []byte("msg: \"visit {{anyURL}} now\"\n"), 0o600))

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
			testastic.True(t, mtWhole.failed)
			testastic.False(t, mtWhole.fatal)

			mtEmbedded := &mockT{}
			testastic.AssertYAML(mtEmbedded, embeddedPath, "msg: "+mustMarshalJSONString(t, "visit "+candidate+" now")+"\n")
			testastic.True(t, mtEmbedded.failed)
			testastic.False(t, mtEmbedded.fatal)
		}

		for _, rawActual := range []string{"url: 123\n", "url: null\n"} {
			mtNonString := &mockT{}
			testastic.AssertYAML(mtNonString, wholePath, rawActual)
			testastic.True(t, mtNonString.failed)
			testastic.False(t, mtNonString.fatal)
		}

		for _, rawActual := range []string{"msg: 123\n", "msg: null\n"} {
			mtNonString := &mockT{}
			testastic.AssertYAML(mtNonString, embeddedPath, rawActual)
			testastic.True(t, mtNonString.failed)
			testastic.False(t, mtNonString.fatal)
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

		testastic.RequireNoError(t, os.WriteFile(wholeAttrPath, []byte(`<a href="{{anyURL}}">link</a>`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(wholeTextPath, []byte(`<p>{{anyURL}}</p>`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(embeddedAttrPath,
			[]byte(`<a href="redirect?next={{anyURL}}">link</a>`), 0o600))
		testastic.RequireNoError(t, os.WriteFile(embeddedTextPath, []byte(`<p>visit {{anyURL}} now</p>`), 0o600))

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
				testastic.True(t, mt.failed)
				testastic.False(t, mt.fatal)
			}
		}
	})

	t.Run("plain text whole-line and embedded", func(t *testing.T) {
		t.Parallel()

		// given: expected plain text templates using whole-line and embedded anyURL matchers
		dir := t.TempDir()
		wholePath := filepath.Join(dir, "whole.txt")
		embeddedPath := filepath.Join(dir, "embedded.txt")

		testastic.RequireNoError(t, os.WriteFile(wholePath, []byte("{{anyURL}}\n"), 0o600))
		testastic.RequireNoError(t, os.WriteFile(embeddedPath, []byte("visit {{anyURL}} now\n"), 0o600))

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
			testastic.True(t, mtWhole.failed)
			testastic.False(t, mtWhole.fatal)

			mtEmbedded := &mockT{}
			testastic.AssertFile(mtEmbedded, embeddedPath, "visit "+candidate+" now\n")
			testastic.True(t, mtEmbedded.failed)
			testastic.False(t, mtEmbedded.fatal)
		}
	})
}

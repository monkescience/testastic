package testastic_test

import (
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

func TestRegisterMatcher(t *testing.T) {
	t.Parallel()

	t.Run("custom matcher works through public API", func(t *testing.T) {
		t.Parallel()

		// given: a custom matcher registered in the global registry
		testastic.RegisterMatcher("customTest", func(args string) (testastic.Matcher, error) {
			return localStringMatcher{name: "customTest", prefix: ""}, nil
		})

		// when: asserting JSON with the custom matcher
		// then: the custom matcher is used and matches the string value
		testastic.AssertJSON(t, "testdata/json/custom_matcher.json", `{"value": "test"}`)
	})

	t.Run("duplicate registration overwrites previous factory", func(t *testing.T) {
		t.Parallel()
		// given: a valid matcher name registered twice with different factories
		expectedFile := filepath.Join(t.TempDir(), "expected.json")
		err := os.WriteFile(expectedFile, []byte(`{"value": "{{dupGlobalMatcher}}"}`), 0o600)
		testastic.RequireNoError(t, err)

		testastic.RegisterMatcher("dupGlobalMatcher", func(string) (testastic.Matcher, error) {
			return localStringMatcher{name: "dupGlobalMatcher", prefix: "old-"}, nil
		})
		testastic.RegisterMatcher("dupGlobalMatcher", func(string) (testastic.Matcher, error) {
			return localStringMatcher{name: "dupGlobalMatcher", prefix: "new-"}, nil
		})

		passT := &mockT{}
		failT := &mockT{}

		// when: asserting against values matching the second and first factories
		testastic.AssertJSON(passT, expectedFile, `{"value": "new-123"}`)
		testastic.AssertJSON(failT, expectedFile, `{"value": "old-123"}`)

		// then: the latest registration wins
		testastic.False(t, passT.failed)
		testastic.True(t, failT.failed)
	})

	invalidCases := []struct {
		name        string
		matcherName string
		factory     testastic.MatcherFactory
	}{
		{
			name:        "empty name",
			matcherName: "",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "x"}, nil },
		},
		{
			name:        "name with space",
			matcherName: "min len",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "x"}, nil },
		},
		{
			name:        "name with closing braces",
			matcherName: "bad}}name",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "x"}, nil },
		},
		{
			name:        "name starting with digit",
			matcherName: "1matcher",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "x"}, nil },
		},
		{
			name:        "nil factory",
			matcherName: "validNameNilFactory",
			factory:     nil,
		},
		{
			name:        "built-in anyString",
			matcherName: "anyString",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "anyString"}, nil },
		},
		{
			name:        "built-in regex",
			matcherName: "regex",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "regex"}, nil },
		},
		{
			name:        "built-in oneOf",
			matcherName: "oneOf",
			factory:     func(string) (testastic.Matcher, error) { return localStringMatcher{name: "oneOf"}, nil },
		},
	}

	for _, tc := range invalidCases {
		t.Run("panics on "+tc.name, func(t *testing.T) {
			t.Parallel()

			// given: an invalid matcher registration input

			// when: calling RegisterMatcher
			// then: it panics
			testastic.Panics(t, func() {
				testastic.RegisterMatcher(tc.matcherName, tc.factory)
			})
		})
	}
}

func TestWithMatcher(t *testing.T) {
	t.Parallel()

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
		// then: every assertion passes and does not leak into the global registry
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

	t.Run("overrides global matcher for one call only", func(t *testing.T) {
		t.Parallel()

		// given: a global matcher and an expected file referencing it
		testastic.RegisterMatcher("scopedOverridesGlobal", func(string) (testastic.Matcher, error) {
			return localStringMatcher{name: "scopedOverridesGlobal", prefix: "GLOBAL-"}, nil
		})

		path := filepath.Join(t.TempDir(), "expected.json")
		testastic.RequireNoError(t, os.WriteFile(path, []byte(`{"v": "{{scopedOverridesGlobal}}"}`), 0o600))

		// when: overriding the matcher with WithMatcher on one call and calling again without it
		testastic.AssertJSON(t, path, `{"v": "LOCAL-1"}`,
			testastic.WithMatcher("scopedOverridesGlobal", func(string) (testastic.Matcher, error) {
				return localStringMatcher{name: "scopedOverridesGlobal", prefix: "LOCAL-"}, nil
			}),
		)

		testastic.AssertJSON(t, path, `{"v": "GLOBAL-1"}`)

		mt := &mockT{}
		testastic.AssertJSON(mt, path, `{"v": "LOCAL-1"}`)

		// then: the override applied only to the scoped call
		testastic.True(t, mt.failed)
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

	t.Run("HTML unknown matcher error mentions WithMatcher and RegisterMatcher", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file with an unregistered custom matcher
		path := filepath.Join(t.TempDir(), "expected.html")
		testastic.RequireNoError(t, os.WriteFile(path, []byte("<p>{{neverRegistered}}</p>"), 0o600))

		mt := &mockT{}

		// when: asserting HTML
		testastic.AssertHTML(mt, path, "<p>hello</p>")

		// then: the fatal error mentions both WithMatcher and RegisterMatcher
		testastic.True(t, mt.fatal)
		testastic.Contains(t, mt.message, "WithMatcher")
		testastic.Contains(t, mt.message, "RegisterMatcher")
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

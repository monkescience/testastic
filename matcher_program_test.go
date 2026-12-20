//nolint:testpackage // The private matcher program is its intended test surface.
package testastic

import (
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
)

type matcherProgramExactMatcher struct {
	want  string
	calls *atomic.Int32
}

func (m matcherProgramExactMatcher) Match(actual any) bool {
	m.calls.Add(1)

	value, ok := actual.(string)

	return ok && value == m.want
}

func (m matcherProgramExactMatcher) String() string {
	return "{{matcherProgramExact " + m.want + "}}"
}

func TestMatcherProgramAdaptersShareCompilation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		source      string
		preparer    matcherSourcePreparer
		placeholder string
	}{
		{
			name:        "JSON",
			source:      `{"literal":"__TESTASTIC_MATCHER_0__","value":"{{anyString}}"}`,
			preparer:    jsonMatcherPreparer{},
			placeholder: "__TESTASTIC_MATCHER_1__",
		},
		{
			name:        "YAML",
			source:      "literal: __TESTASTIC_YAML_MATCHER_0__\nvalue: {{anyString}}\n",
			preparer:    yamlMatcherPreparer{},
			placeholder: "__TESTASTIC_YAML_MATCHER_1__",
		},
		{
			name:        "HTML",
			source:      `<div data-value="&#95;_TESTASTIC_HTML_MATCHER_0__">{{anyString}}</div>`,
			preparer:    htmlMatcherPreparer{},
			placeholder: "__TESTASTIC_HTML_MATCHER_1__",
		},
		{
			name:        "text",
			source:      "__TESTASTIC_TEXT_MATCHER_0__ {{anyString}}",
			preparer:    fileMatcherPreparer{},
			placeholder: "__TESTASTIC_TEXT_MATCHER_1__",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a format-specific source containing both a colliding literal and a matcher

			// when: compiling the matcher program and resolving its placeholder
			program, err := compileMatcherProgram(test.source, test.preparer, matcherCompileOptions{})
			if err != nil {
				t.Fatalf("compile matcher program: %v", err)
			}

			// then: the original source is preserved, the placeholder avoids collision, and resolution accepts values
			if program.original != test.source {
				t.Fatalf("original source = %q, want %q", program.original, test.source)
			}

			if len(program.sites) != 1 {
				t.Fatalf("compiled sites = %d, want 1", len(program.sites))
			}

			if program.sites[0].placeholder != test.placeholder {
				t.Fatalf("placeholder = %q, want %q", program.sites[0].placeholder, test.placeholder)
			}

			if !strings.Contains(program.sourceForParser(), test.placeholder) {
				t.Fatalf("parser source %q does not contain %q", program.sourceForParser(), test.placeholder)
			}

			resolved, err := program.resolve(test.placeholder)
			if err != nil {
				t.Fatalf("resolve matcher: %v", err)
			}

			matcher, ok := resolved.(Matcher)
			if !ok || !matcher.Match("value") {
				t.Fatalf("resolved matcher = %T, want accepting Matcher", resolved)
			}
		})
	}
}

func TestMatcherProgramEmbeddedVerdict(t *testing.T) {
	t.Parallel()

	// given: an embedded matcher program combining a regex matcher and a strict custom matcher
	calls := &atomic.Int32{}
	opts := matcherCompileOptions{
		scoped: map[string]MatcherFactory{
			"matcherProgramExactCapture": func(arguments string) (Matcher, error) {
				return matcherProgramExactMatcher{want: arguments, calls: calls}, nil
			},
		},
	}

	source := "prefix __TESTASTIC_TEXT_MATCHER_0__ {{regex `(foo)`}}{{matcherProgramExactCapture 123}}"

	program, err := compileMatcherProgram(source, fileMatcherPreparer{}, opts)
	if err != nil {
		t.Fatalf("compile matcher program: %v", err)
	}

	resolved, err := program.resolve(program.sourceForParser())
	if err != nil {
		t.Fatalf("resolve matcher program: %v", err)
	}

	embedded, ok := resolved.(*embeddedMatcher)
	if !ok {
		t.Fatalf("resolved matcher = %T, want *embeddedMatcher", resolved)
	}

	actual := "prefix __TESTASTIC_TEXT_MATCHER_0__ foo123"

	// when: matching a valid string and rendering its verdict
	verdict := embedded.match(actual)

	// then: both captures match, the custom matcher runs once, and display reuses the verdict
	if !verdict.matched {
		t.Fatalf("matching verdict = %+v", verdict.captures)
	}

	if len(verdict.captures) != 2 {
		t.Fatalf("captures = %d, want 2", len(verdict.captures))
	}

	if verdict.captures[0].actual != "foo" || verdict.captures[1].actual != "123" {
		t.Fatalf("captures = %+v, want foo followed by 123", verdict.captures)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("Matcher.Match calls = %d, want 1", got)
	}

	if display := embedded.display(actual, verdict); display != actual {
		t.Fatalf("matching display = %q, want %q", display, actual)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("display called Matcher.Match, calls = %d", got)
	}

	// when: matching a string that fails the custom matcher
	rejected := embedded.match("prefix __TESTASTIC_TEXT_MATCHER_0__ foo999")

	// then: the verdict rejects it and display returns the original template source
	if rejected.matched {
		t.Fatal("strict custom matcher accepted a rejected capture")
	}

	if display := embedded.display("ignored", rejected); display != source {
		t.Fatalf("rejected display = %q, want %q", display, source)
	}

	if got := calls.Load(); got != 2 {
		t.Fatalf("Matcher.Match calls = %d, want 2", got)
	}
}

func TestMatcherProgramDeterministicCaptures(t *testing.T) {
	t.Parallel()

	// given: an embedded matcher with adjacent anyString and anyInt expressions
	program, err := compileMatcherProgram("{{anyString}}{{anyInt}}", fileMatcherPreparer{}, matcherCompileOptions{})
	if err != nil {
		t.Fatalf("compile matcher program: %v", err)
	}

	resolved, err := program.resolve(program.sourceForParser())
	if err != nil {
		t.Fatalf("resolve matcher program: %v", err)
	}

	embedded, ok := resolved.(*embeddedMatcher)
	if !ok {
		t.Fatalf("resolved matcher = %T, want *embeddedMatcher", resolved)
	}

	// when: matching an alphanumeric string
	verdict := embedded.match("ABC123")

	// then: captures split deterministically between the two matchers
	if !verdict.matched {
		t.Fatalf("adjacent matcher verdict = %+v", verdict.captures)
	}

	if verdict.captures[0].actual != "ABC12" || verdict.captures[1].actual != "3" {
		t.Fatalf("captures = %+v, want ABC12 followed by 3", verdict.captures)
	}
}

func TestMatcherProgramEmptyCustomCapture(t *testing.T) {
	t.Parallel()

	// given: an embedded custom matcher that accepts an empty string
	calls := &atomic.Int32{}
	opts := matcherCompileOptions{
		scoped: map[string]MatcherFactory{
			"matcherProgramEmptyCapture": func(arguments string) (Matcher, error) {
				return matcherProgramExactMatcher{want: arguments, calls: calls}, nil
			},
		},
	}

	program, err := compileMatcherProgram("pre{{matcherProgramEmptyCapture}}post", fileMatcherPreparer{}, opts)
	if err != nil {
		t.Fatalf("compile matcher program: %v", err)
	}

	resolved, err := program.resolve(program.sourceForParser())
	if err != nil {
		t.Fatalf("resolve matcher program: %v", err)
	}

	embedded, ok := resolved.(*embeddedMatcher)
	if !ok {
		t.Fatalf("resolved matcher = %T, want *embeddedMatcher", resolved)
	}

	// when: matching input with nothing between the surrounding literals
	verdict := embedded.match("prepost")

	// then: the empty capture matches and invokes the custom matcher once
	if !verdict.matched || len(verdict.captures) != 1 || verdict.captures[0].actual != "" {
		t.Fatalf("empty capture verdict = %+v", verdict.captures)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("Matcher.Match calls = %d, want 1", got)
	}
}

func TestMatcherProgramBuiltInEmbeddedMatchers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		expression string
		actual     string
	}{
		{name: "any string", expression: "anyString", actual: ""},
		{name: "any integer", expression: "anyInt", actual: "-12"},
		{name: "any float", expression: "anyFloat", actual: "12.5"},
		{name: "any boolean", expression: "anyBool", actual: "false"},
		{name: "any value", expression: "anyValue", actual: "anything"},
		{name: "ignore", expression: "ignore", actual: "anything"},
		{
			name:       "uppercase UUID",
			expression: "anyUUID",
			actual:     "550E8400-E29B-41D4-A716-446655440000",
		},
		{
			name:       "date time",
			expression: "anyDateTime",
			actual:     "2026-08-26T12:34:56Z",
		},
		{name: "URL", expression: "anyURL", actual: "https://example.com/path"},
		{name: "capture relative regex alternation", expression: "regex `^foo$|^bar$`", actual: "bar"},
		{name: "one of", expression: `oneOf "foo" "bar"`, actual: "bar"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a text template embedding a built-in matcher expression
			source := "pre{{" + test.expression + "}}post"

			// when: compiling and resolving the matcher program
			program, err := compileMatcherProgram(source, fileMatcherPreparer{}, matcherCompileOptions{})
			if err != nil {
				t.Fatalf("compile matcher program: %v", err)
			}

			resolved, err := program.resolve(program.sourceForParser())
			if err != nil {
				t.Fatalf("resolve matcher program: %v", err)
			}

			// then: the resolved embedded matcher accepts the matching value
			matcher, ok := resolved.(Matcher)
			if !ok {
				t.Fatalf("resolved matcher = %T, want Matcher", resolved)
			}

			if !matcher.Match("pre" + test.actual + "post") {
				t.Fatalf("%s rejected %q", test.expression, test.actual)
			}
		})
	}
}

func TestMatcherProgramCompileErrors(t *testing.T) {
	t.Parallel()

	whitespaceTests := []struct {
		name     string
		source   string
		preparer matcherSourcePreparer
	}{
		{name: "JSON", source: `{"value":"{{ }}"}`, preparer: jsonMatcherPreparer{}},
		{name: "YAML", source: "value: {{ }}\n", preparer: yamlMatcherPreparer{}},
		{name: "HTML", source: "<p>{{ }}</p>", preparer: htmlMatcherPreparer{}},
		{name: "text", source: "{{ }}", preparer: fileMatcherPreparer{}},
	}

	for _, test := range whitespaceTests {
		t.Run(test.name+" whitespace", func(t *testing.T) {
			t.Parallel()

			// given: a template with a whitespace-only matcher expression

			// when: compiling the matcher program
			_, err := compileMatcherProgram(test.source, test.preparer, matcherCompileOptions{})

			// then: compilation fails with errEmptyMatcherExpression
			if !errors.Is(err, errEmptyMatcherExpression) {
				t.Fatalf("compile error = %v, want empty matcher expression", err)
			}
		})
	}

	expressionTests := []struct {
		name   string
		source string
		target error
	}{
		{name: "invalid oneOf", source: `{{oneOf unquoted}}`, target: errInvalidOneOfSyntax},
		{name: "unknown", source: `{{matcherProgramUnknown}}`, target: errUnknownMatcher},
	}

	for _, test := range expressionTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a text template with an invalid or unknown matcher expression

			// when: compiling the matcher program
			_, err := compileMatcherProgram(test.source, fileMatcherPreparer{}, matcherCompileOptions{})

			// then: compilation fails with the expected sentinel error
			if !errors.Is(err, test.target) {
				t.Fatalf("compile error = %v, want %v", err, test.target)
			}
		})
	}
}

func TestMatcherProgramPreservesLegacyFactoryErrors(t *testing.T) {
	t.Parallel()

	factoryErr := errors.New("matcher program factory failure")
	opts := matcherCompileOptions{
		scoped: map[string]MatcherFactory{
			"matcherProgramFactoryFailure": func(string) (Matcher, error) {
				return nil, factoryErr
			},
		},
	}

	tests := []struct {
		name string
		run  func() error
		want string
	}{
		{
			name: "JSON",
			run: func() error {
				_, err := parseExpectedJSONString(`{"value":"{{matcherProgramFactoryFailure}}"}`, opts)

				return err
			},
			want: `failed to parse matcher "matcherProgramFactoryFailure": matcher program factory failure`,
		},
		{
			name: "YAML",
			run: func() error {
				_, err := parseExpectedYAMLString("value: {{matcherProgramFactoryFailure}}\n", opts)

				return err
			},
			want: `failed to parse matcher "matcherProgramFactoryFailure": matcher program factory failure`,
		},
		{
			name: "text",
			run: func() error {
				_, err := parseLine("value: {{matcherProgramFactoryFailure}}", opts)

				return err
			},
			want: `line "value: {{matcherProgramFactoryFailure}}": matcher program factory failure`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a registered custom matcher factory that returns an error

			// when: parsing the template in the target format
			err := test.run()

			// then: the formatted error preserves the legacy error text
			if err == nil || err.Error() != test.want {
				t.Fatalf("error = %q, want %q", err, test.want)
			}
		})
	}
}

func TestMatcherStringRoundTripsEscapedQuotes(t *testing.T) {
	t.Parallel()

	// given: regex and oneOf matchers containing backticks, quotes, and backslashes
	regexMatcher, err := regex("a`\"b")
	if err != nil {
		t.Fatalf("create regex matcher: %v", err)
	}

	tests := []Matcher{
		regexMatcher,
		oneOf(`a"b`, `c\d`),
	}

	// when: encoding each matcher String() as JSON and parsing it back
	// then: the round-tripped matcher reproduces the exact template expression
	for _, matcher := range tests {
		encoded, err := json.Marshal(map[string]string{"value": matcher.String()})
		if err != nil {
			t.Fatalf("encode matcher source: %v", err)
		}

		expected, err := parseExpectedJSONString(string(encoded), matcherCompileOptions{})
		if err != nil {
			t.Fatalf("parse matcher source %s: %v", encoded, err)
		}

		values, ok := expected.Data.(map[string]any)
		if !ok {
			t.Fatalf("resolved data = %T, want map[string]any", expected.Data)
		}

		resolved, ok := values["value"].(Matcher)
		if !ok {
			t.Fatalf("resolved value = %T, want Matcher", values["value"])
		}

		if resolved.String() != matcher.String() {
			t.Fatalf("round trip = %q, want %q", resolved.String(), matcher.String())
		}
	}
}

func TestMatcherProgramMalformedQuotedArguments(t *testing.T) {
	t.Parallel()

	t.Run("JSON remains fatal", func(t *testing.T) {
		t.Parallel()

		// given: JSON with an unterminated quoted regex argument

		// when: parsing the expected JSON string
		_, err := parseExpectedJSONString(`{"value":"{{regex \"unterminated}}"}`, matcherCompileOptions{})

		// then: parsing fails with errInvalidRegexSyntax
		if !errors.Is(err, errInvalidRegexSyntax) {
			t.Fatalf("parse error = %v, want invalid regex syntax", err)
		}

		want := `failed to parse matcher "regex `
		if !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("parse error = %q, want prefix %q", err, want)
		}
	})

	t.Run("text remains literal", func(t *testing.T) {
		t.Parallel()

		// given: a plain text line with an unterminated double-quoted regex argument
		line := `value: {{regex "unterminated}}`

		// when: parsing the line
		parsed, err := parseLine(line, matcherCompileOptions{})
		// then: it succeeds and keeps the line as an unchanged literal
		if err != nil {
			t.Fatalf("parse line: %v", err)
		}

		if parsed.pattern != nil || parsed.original != line {
			t.Fatalf("parsed line = %+v, want unchanged literal", parsed)
		}
	})

	t.Run("JSON unclosed backtick remains literal", func(t *testing.T) {
		t.Parallel()

		// given: JSON containing a string with an unclosed backtick in a regex expression
		value := "{{regex `unterminated}}"

		source, err := json.Marshal(map[string]string{"value": value})
		if err != nil {
			t.Fatalf("encode source: %v", err)
		}

		// when: parsing the expected JSON string
		expected, err := parseExpectedJSONString(string(source), matcherCompileOptions{})
		// then: the value remains a literal string
		if err != nil {
			t.Fatalf("parse expected JSON: %v", err)
		}

		values, ok := expected.Data.(map[string]any)
		if !ok || values["value"] != value {
			t.Fatalf("resolved data = %#v, want literal %q", expected.Data, value)
		}
	})
}

func TestMatcherSourceSitesNonOverlappingSpans(t *testing.T) {
	t.Parallel()

	type wantSite struct {
		start      int
		end        int
		expression string
	}

	tests := []struct {
		name       string
		source     string
		openDelim  string
		closeDelim string
		want       []wantSite
	}{
		{
			name:   "adjacent overlapping whole-quoted directives",
			source: `{"a": "{{anyString}}"{{anyString}}"}`,
			want: []wantSite{
				{start: 6, end: 21, expression: "anyString"},
				{start: 21, end: 34, expression: "anyString"},
			},
		},
		{
			name:   "repeated adjacent directives sharing quotes",
			source: `{"a": "{{anyString}}"{{anyString}}"{{anyString}}"}`,
			want: []wantSite{
				{start: 6, end: 21, expression: "anyString"},
				{start: 21, end: 34, expression: "anyString"},
				{start: 34, end: 49, expression: "anyString"},
			},
		},
		{
			name:   "back-to-back whole-quoted directives",
			source: `{"a": "{{anyString}}""{{anyInt}}"}`,
			want: []wantSite{
				{start: 6, end: 21, expression: "anyString"},
				{start: 21, end: 33, expression: "anyInt"},
			},
		},
		{
			name:   "back-to-back whole-quoted followed by shared-quote directive",
			source: `{"a": "{{anyString}}""{{anyString}}"{{anyString}}"}`,
			want: []wantSite{
				{start: 6, end: 21, expression: "anyString"},
				{start: 21, end: 36, expression: "anyString"},
				{start: 36, end: 49, expression: "anyString"},
			},
		},
		{
			name:       "custom quote delimiters with absorbed closing quote before next open delimiter",
			source:     `{"a": ""{{anyString}}""{{anyString}}""}`,
			openDelim:  `"{{`,
			closeDelim: `}}"`,
			want: []wantSite{
				{start: 6, end: 23, expression: "anyString"},
			},
		},
		{
			name:       "custom quote delimiters adjacent after absorbed closing quote",
			source:     `{"a": ""{{anyString}}"""{{anyString}}""}`,
			openDelim:  `"{{`,
			closeDelim: `}}"`,
			want: []wantSite{
				{start: 6, end: 23, expression: "anyString"},
				{start: 23, end: 38, expression: "anyString"},
			},
		},
		{
			name:       "single quote custom delimiters adjacent",
			source:     `"""anyString""anyString"""`,
			openDelim:  `"`,
			closeDelim: `"`,
			want: []wantSite{
				{start: 0, end: 2, expression: ""},
				{start: 2, end: 13, expression: "anyString"},
				{start: 13, end: 24, expression: "anyString"},
				{start: 24, end: 26, expression: ""},
			},
		},
		{
			name:       "quote-containing open delimiter preceded by unclosed delimiter preserves whole-quoted JSON",
			source:     `{"a":":"anyInt!!"}`,
			openDelim:  `:"`,
			closeDelim: `!!`,
			want: []wantSite{
				{start: 5, end: 17, expression: "anyInt"},
			},
		},
		{
			name:   "valid whole-quoted and embedded matchers",
			source: `{"a":"{{anyString}}","b":"pre{{anyInt}}{{anyBool}}post"}`,
			want: []wantSite{
				{start: 5, end: 20, expression: "anyString"},
				{start: 29, end: 39, expression: "anyInt"},
				{start: 39, end: 50, expression: "anyBool"},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// given: a source string and whole-quote JSON scanning rules
			rules := matcherSourceRules{
				includeWholeQuotes:       true,
				unclosedBacktickConsumes: true,
				openDelim:                test.openDelim,
				closeDelim:               test.closeDelim,
			}

			// when: scanning the source for matcher sites
			sites := matcherSourceSites(test.source, rules, rawMatcherPlaceholder)

			// then: emitted spans are strictly monotonic, non-overlapping, and match expected bounds
			if len(sites) != len(test.want) {
				t.Fatalf("site count = %d (%+v), want %d (%+v)", len(sites), sites, len(test.want), test.want)
			}

			for i, site := range sites {
				if site.start < 0 || site.start >= site.end || site.end > len(test.source) {
					t.Fatalf("site[%d] has invalid bounds [%d:%d] for len %d", i, site.start, site.end, len(test.source))
				}

				if i > 0 && sites[i-1].end > site.start {
					t.Fatalf("site[%d] [%d:%d] overlaps site[%d] [%d:%d]",
						i, site.start, site.end, i-1, sites[i-1].start, sites[i-1].end)
				}

				want := test.want[i]
				if site.start != want.start || site.end != want.end || site.expression != want.expression {
					t.Fatalf("site[%d] = {start:%d end:%d expr:%q}, want {start:%d end:%d expr:%q}",
						i, site.start, site.end, site.expression, want.start, want.end, want.expression)
				}
			}
		})
	}
}

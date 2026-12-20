package testastic

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestMatchers(t *testing.T) {
	t.Parallel()

	t.Run("anyString", func(t *testing.T) {
		t.Parallel()

		// given: an anyString matcher
		m := anyString()

		// when: matching against a string
		// then: it matches
		if !m.Match("hello") {
			t.Error("expected to match string")
		}

		// when: matching against an int
		// then: it does not match
		if m.Match(123) {
			t.Error("expected not to match int")
		}
	})

	t.Run("anyInt", func(t *testing.T) {
		t.Parallel()

		// given: an anyInt matcher
		m := anyInt()

		// when: matching against an integer float64
		// then: it matches
		if !m.Match(float64(42)) {
			t.Error("expected to match integer float64")
		}

		// when: matching against a non-integer float
		// then: it does not match
		if m.Match(42.5) {
			t.Error("expected not to match non-integer float")
		}

		// when: matching against a string
		// then: it does not match
		if m.Match("42") {
			t.Error("expected not to match string")
		}
	})

	t.Run("anyFloat", func(t *testing.T) {
		t.Parallel()

		// given: an anyFloat matcher
		m := anyFloat()

		// when: matching against a float
		// then: it matches
		if !m.Match(float64(42.5)) {
			t.Error("expected to match float")
		}

		// when: matching against an integer (as float64)
		// then: it also matches
		if !m.Match(float64(42)) {
			t.Error("expected to match integer")
		}
	})

	t.Run("anyBool", func(t *testing.T) {
		t.Parallel()

		// given: an anyBool matcher
		m := anyBool()

		// when: matching against a bool
		// then: it matches
		if !m.Match(true) {
			t.Error("expected to match bool")
		}

		// when: matching against a string "true"
		// then: it does not match
		if m.Match("true") {
			t.Error("expected not to match string")
		}
	})

	t.Run("anyValue", func(t *testing.T) {
		t.Parallel()

		// given: an anyValue matcher
		m := anyValue()

		// when: matching against any type
		// then: it always matches
		if !m.Match("hello") {
			t.Error("expected to match string")
		}

		if !m.Match(123) {
			t.Error("expected to match int")
		}

		if !m.Match(nil) {
			t.Error("expected to match nil")
		}
	})

	t.Run("ignore", func(t *testing.T) {
		t.Parallel()

		// given: an ignore matcher
		m := ignore()

		// when: matching against arbitrary values
		// then: it always matches and reports the ignore token
		if !m.Match("anything") {
			t.Error("expected ignore matcher to match strings")
		}

		if !m.Match(123) {
			t.Error("expected ignore matcher to match integers")
		}

		if m.String() != "{{ignore}}" {
			t.Errorf("String() = %v, want {{ignore}}", m.String())
		}
	})

	t.Run("regex", func(t *testing.T) {
		t.Parallel()

		// given: a regex matcher for date format
		m, err := regex(`^\d{4}-\d{2}-\d{2}$`)
		if err != nil {
			t.Fatal(err)
		}

		// when: matching against a valid date string
		// then: it matches
		if !m.Match("2024-01-15") {
			t.Error("expected to match date format")
		}

		// when: matching against an invalid format
		// then: it does not match
		if m.Match("invalid") {
			t.Error("expected not to match invalid format")
		}
	})

	t.Run("oneOf", func(t *testing.T) {
		t.Parallel()

		// given: a oneOf matcher with allowed values
		m := oneOf("a", "b", "c")

		// when: matching against an allowed value
		// then: it matches
		if !m.Match("a") {
			t.Error("expected to match 'a'")
		}

		// when: matching against a non-allowed value
		// then: it does not match
		if m.Match("d") {
			t.Error("expected not to match 'd'")
		}
	})

	t.Run("anyUUID", func(t *testing.T) {
		t.Parallel()

		// given: an anyUUID matcher
		m := anyUUID()

		// when: matching against valid UUIDs
		// then: they match
		if !m.Match("550e8400-e29b-41d4-a716-446655440000") {
			t.Error("should match valid UUID")
		}

		if !m.Match("6ba7b810-9dad-11d1-80b4-00c04fd430c8") {
			t.Error("should match valid UUID")
		}

		// when: matching against invalid UUID
		// then: it does not match
		if m.Match("not-a-uuid") {
			t.Error("should not match invalid UUID")
		}

		// when: matching against non-string
		// then: it does not match
		if m.Match(123) {
			t.Error("should not match non-string")
		}

		// then: String() returns expected format
		if m.String() != "{{anyUUID}}" {
			t.Errorf("String() = %v, want {{anyUUID}}", m.String())
		}
	})

	t.Run("anyDateTime", func(t *testing.T) {
		t.Parallel()

		// given: an anyDateTime matcher
		m := anyDateTime()

		// when: matching against valid date/time formats
		// then: they match
		if !m.Match("2024-01-15") {
			t.Error("should match date")
		}

		if !m.Match("2024-01-15T10:30:00Z") {
			t.Error("should match ISO 8601 datetime")
		}

		if !m.Match("2024-01-15 10:30:00") {
			t.Error("should match datetime with space")
		}

		// when: matching against invalid date
		// then: it does not match
		if m.Match("not-a-date") {
			t.Error("should not match invalid date")
		}

		// when: matching against non-string
		// then: it does not match
		if m.Match(123) {
			t.Error("should not match non-string")
		}

		// then: String() returns expected format
		if m.String() != "{{anyDateTime}}" {
			t.Errorf("String() = %v, want {{anyDateTime}}", m.String())
		}
	})

	t.Run("anyURL", func(t *testing.T) {
		t.Parallel()

		// given: an anyURL matcher
		m := anyURL()

		// when: matching against valid URLs
		// then: they match
		if !m.Match("https://example.com") {
			t.Error("should match HTTPS URL")
		}

		if !m.Match("http://example.com/path") {
			t.Error("should match HTTP URL with path")
		}

		// when: matching against invalid URL
		// then: it does not match
		if m.Match("not-a-url") {
			t.Error("should not match invalid URL")
		}

		// when: matching against non-string
		// then: it does not match
		if m.Match(123) {
			t.Error("should not match non-string")
		}

		// then: String() returns expected format
		if m.String() != "{{anyURL}}" {
			t.Errorf("String() = %v, want {{anyURL}}", m.String())
		}
	})
}

func TestAnyDateTime_ValidatesCalendarAndClockValues(t *testing.T) {
	t.Parallel()

	// given: an anyDateTime matcher with valid and invalid timestamps
	matcher := anyDateTime()
	valid := []string{
		"2024-02-29",
		"2024-01-15T24:00:00Z",
		"2016-12-31T23:59:60Z",
		"2024-01-15T10:30:00.12345678901234567890Z",
		"2024-01-15T10:30:00.12345678901234567890",
		"2024-01-15 10:30:00+01:30",
	}
	invalid := []string{
		"2026-99-99T29:90:90Z",
		"2023-02-29",
		"2024-04-31T23:59:59Z",
		"2024-01-15T24:00:01Z",
		"2024-01-15T10:60:00Z",
		"2024-01-15T10:30:61Z",
		"2024-01-15T10:30:00+24:00",
		"2024-01-15T10:30:00+01:60",
	}

	// when: matching valid values
	// then: every valid timestamp matches
	for _, value := range valid {
		if !matcher.Match(value) {
			t.Errorf("anyDateTime rejected valid value %q", value)
		}
	}

	// when: matching invalid values
	// then: every invalid timestamp is rejected
	for _, value := range invalid {
		if matcher.Match(value) {
			t.Errorf("anyDateTime accepted invalid value %q", value)
		}
	}
}

func TestOneOfMatcher_StringRoundTrips(t *testing.T) {
	t.Parallel()

	// given: a oneOf matcher with string values
	m := oneOf("pending", "active")

	// when: rendering it back to template syntax
	got := m.String()

	// then: each value is individually quoted so it re-parses as valid syntax
	want := `{{oneOf "pending" "active"}}`
	if got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestOneOfMatcher_MatchesNumericJSONValues(t *testing.T) {
	t.Parallel()

	// given: JSON numbers decode as json.Number
	actual := json.Number("200")

	// when: matching string and numeric candidates against a numeric actual
	// then: matching candidates succeed and non-members fail
	if !oneOf("200", "404").Match(actual) {
		t.Error("expected oneOf string candidates to match json.Number(200)")
	}

	if !oneOf(200, 404).Match(actual) {
		t.Error("expected oneOf numeric candidates to match json.Number(200)")
	}

	if oneOf("200", "404").Match(json.Number("500")) {
		t.Error("expected json.Number(500) not to match")
	}
}

func TestOneOfMatcher_MatchesBooleanValues(t *testing.T) {
	t.Parallel()

	// given: boolean actual values
	// when: matching string and bool candidates against boolean actuals
	// then: exact "true"/"false" strings and matching bools succeed, while non-exact strings fail
	if !oneOf("true", "false").Match(true) {
		t.Error("expected oneOf string candidates to match true")
	}

	if !oneOf("true", "false").Match(false) {
		t.Error("expected oneOf string candidates to match false")
	}

	if !oneOf(true).Match(true) {
		t.Error("expected oneOf bool candidate to match true")
	}

	if oneOf(true).Match(false) {
		t.Error("expected oneOf(true) not to match false")
	}

	if oneOf("TRUE", "1").Match(true) {
		t.Error("expected non-exact candidates not to match true")
	}
}

func TestOneOfMatcher_DoesNotPanicOnUncomparableValue(t *testing.T) {
	t.Parallel()

	// given: a map actual (uncomparable with ==)
	actual := map[string]any{"a": 1}

	// when: matching an equal map candidate
	// then: it matches via deep equality without panicking
	if !oneOf(map[string]any{"a": 1}).Match(actual) {
		t.Error("expected deep-equal map to match")
	}

	// when: matching a string candidate against a map actual
	// then: it returns false without panicking
	if oneOf("a").Match(actual) {
		t.Error("expected string candidate not to match map actual")
	}
}

func TestRegexMatcher_StringRoundTripsWithBacktick(t *testing.T) {
	t.Parallel()

	// given: a regex whose pattern contains a backtick
	m, err := regex("a`b")
	if err != nil {
		t.Fatal(err)
	}

	// when: rendering it back to template syntax
	got := m.String()

	// then: it falls back to the double-quoted form so the backtick is representable
	want := "{{regex \"a`b\"}}"
	if got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestParseMatcher_BareRegexAndOneOfReturnSyntaxErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		expr   string
		target error
	}{
		{name: "bare regex", expr: "regex", target: errInvalidRegexSyntax},
		{name: "regex with trailing space", expr: "regex ", target: errInvalidRegexSyntax},
		{name: "regex with trailing tab", expr: "regex\t", target: errInvalidRegexSyntax},
		{name: "regex with trailing mixed whitespace", expr: "regex \t ", target: errInvalidRegexSyntax},
		{name: "bare oneOf", expr: "oneOf", target: errInvalidOneOfSyntax},
		{name: "oneOf with trailing space", expr: "oneOf ", target: errInvalidOneOfSyntax},
		{name: "oneOf with trailing tab", expr: "oneOf\t", target: errInvalidOneOfSyntax},
		{name: "oneOf with trailing mixed whitespace", expr: "oneOf \t ", target: errInvalidOneOfSyntax},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a bare built-in matcher expression without valid arguments

			// when: parsing the expression
			_, err := parseMatcher(tc.expr, nil)

			// then: the corresponding syntax error sentinel is returned
			if !errors.Is(err, tc.target) {
				t.Errorf("parseMatcher(%q) error = %v, want %v", tc.expr, err, tc.target)
			}
		})
	}
}

package testastic_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/monkescience/testastic"
)

func writeNumericExpected(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("failed to write expected file: %v", err)
	}

	return path
}

func TestAssertJSON_BoundedNumericComparison(t *testing.T) {
	t.Parallel()

	t.Run("ordered numeric comparisons with extreme exponents and precision boundaries", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name     string
			expected string
			actual   string
			wantFail bool
		}{
			{
				name:     "extreme positive exponent matches itself",
				expected: `{"n": 1e1000000000}`,
				actual:   `{"n": 1e1000000000}`,
			},
			{
				name:     "extreme positive exponent mismatches neighbor",
				expected: `{"n": 1e1000000000}`,
				actual:   `{"n": 1e1000000001}`,
				wantFail: true,
			},
			{
				name:     "equivalent extreme exponent notation matches",
				expected: `{"n": 10e999999999}`,
				actual:   `{"n": 1e1000000000}`,
			},
			{
				name:     "extreme negative exponent mismatches zero",
				expected: `{"n": 1e-1000000000}`,
				actual:   `{"n": 0}`,
				wantFail: true,
			},
			{
				name:     "extreme negative exponent matches equivalent notation",
				expected: `{"n": 0.1e-999999999}`,
				actual:   `{"n": 1e-1000000000}`,
			},
			{
				name:     "exponent beyond int64 matches equivalent spelling",
				expected: `{"n": 1e99999999999999999999}`,
				actual:   `{"n": 10e99999999999999999998}`,
			},
			{
				name:     "decimal notations for one compare equal",
				expected: `[1, 1.0, 1e0, 0.1e1]`,
				actual:   `[1.0, 1e0, 0.1e1, 1]`,
			},
			{
				name:     "signed zero equals zero",
				expected: `{"a": -0, "b": 0.0}`,
				actual:   `{"a": 0, "b": -0.0}`,
			},
			{
				name:     "exact large integer above float64 precision matches itself",
				expected: `{"id": 9007199254740993}`,
				actual:   `{"id": 9007199254740993}`,
			},
			{
				name:     "exact large integer above float64 precision mismatches neighbor",
				expected: `{"id": 9007199254740993}`,
				actual:   `{"id": 9007199254740992}`,
				wantFail: true,
			},
			{
				name:     "int64 and uint64 boundary values match exactly",
				expected: `{"min64": -9223372036854775808, "max64": 9223372036854775807, "maxu64": 18446744073709551615}`,
				actual:   `{"min64": -9223372036854775808, "max64": 9223372036854775807, "maxu64": 18446744073709551615}`,
			},
			{
				name:     "uint64 max mismatches neighbor",
				expected: `{"maxu64": 18446744073709551615}`,
				actual:   `{"maxu64": 18446744073709551614}`,
				wantFail: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected and actual JSON payloads with decimal numbers
				expectedFile := writeNumericExpected(t, "expected.json", tc.expected)
				mt := &mockT{}

				// when: asserting JSON equality
				testastic.AssertJSON(mt, expectedFile, tc.actual)

				// then: the assertion outcome matches the scenario expectation without fatal parse errors
				if mt.fatal {
					t.Errorf("unexpected fatal error: %s", mt.message)
				}

				if mt.failed != tc.wantFail {
					t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, tc.wantFail, mt.message)
				}
			})
		}
	})

	t.Run("numeric matchers handle extreme exponents and integrality", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name     string
			expected string
			actual   string
			wantFail bool
		}{
			{
				name:     "anyInt matches integral extreme exponent and scientific integer",
				expected: `{"a": "{{anyInt}}", "b": "{{anyInt}}", "c": "{{anyInt}}", "d": "{{anyInt}}"}`,
				actual:   `{"a": 42, "b": 42.0, "c": 1e1000000000, "d": 1.5e1}`,
			},
			{
				name:     "anyInt rejects extreme negative exponent",
				expected: `{"n": "{{anyInt}}"}`,
				actual:   `{"n": 1e-1000000000}`,
				wantFail: true,
			},
			{
				name:     "anyInt rejects non-integral scientific decimal",
				expected: `{"n": "{{anyInt}}"}`,
				actual:   `{"n": 1e-1}`,
				wantFail: true,
			},
			{
				name:     "anyInt rejects fractional decimal",
				expected: `{"n": "{{anyInt}}"}`,
				actual:   `{"n": 1.5}`,
				wantFail: true,
			},
			{
				name:     "anyFloat matches positive and negative extreme exponents",
				expected: `{"a": "{{anyFloat}}", "b": "{{anyFloat}}", "c": "{{anyFloat}}"}`,
				actual:   `{"a": 1e1000000000, "b": 1e-1000000000, "c": 1.5e1}`,
			},
			{
				name:     "anyFloat rejects non-numeric string",
				expected: `{"n": "{{anyFloat}}"}`,
				actual:   `{"n": "1e1000000000"}`,
				wantFail: true,
			},
			{
				name:     "oneOf matches extreme exponent candidate in equivalent notation",
				expected: `{"n": "{{oneOf \"1e1000000000\" \"2\"}}"}`,
				actual:   `{"n": 10e999999999}`,
			},
			{
				name:     "oneOf matches second numeric candidate without expanding extreme first candidate",
				expected: `{"n": "{{oneOf \"1e1000000000\" \"2\"}}"}`,
				actual:   `{"n": 2.0}`,
			},
			{
				name:     "oneOf rejects non-matching extreme exponent",
				expected: `{"n": "{{oneOf \"1e1000000000\" \"2\"}}"}`,
				actual:   `{"n": 1e1000000001}`,
				wantFail: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: an expected JSON file with numeric matchers
				expectedFile := writeNumericExpected(t, "expected.json", tc.expected)
				mt := &mockT{}

				// when: asserting against the actual JSON payload
				testastic.AssertJSON(mt, expectedFile, tc.actual)

				// then: the matcher succeeds or fails as expected without fatal parse errors
				if mt.fatal {
					t.Errorf("unexpected fatal error: %s", mt.message)
				}

				if mt.failed != tc.wantFail {
					t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, tc.wantFail, mt.message)
				}
			})
		}
	})

	t.Run("unordered arrays match extreme exponents and numeric oneOf", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name     string
			expected string
			actual   string
			wantFail bool
		}{
			{
				name:     "reordered extreme exponents and oneOf match",
				expected: `[1e1000000000, 1e-1000000000, "{{oneOf \"1e1000000000\" \"2\"}}", 9007199254740993, -0]`,
				actual:   `[0, 2.0, 9007199254740993, 0.1e-999999999, 10e999999999]`,
			},
			{
				name:     "unordered array detects extreme exponent mismatch",
				expected: `[1e1000000000, 2]`,
				actual:   `[2, 1e1000000001]`,
				wantFail: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: an expected JSON array with extreme exponents and IgnoreArrayOrder
				expectedFile := writeNumericExpected(t, "expected.json", tc.expected)
				mt := &mockT{}

				// when: asserting unordered equality against the actual array
				testastic.AssertJSON(mt, expectedFile, tc.actual, testastic.IgnoreArrayOrder())

				// then: the unordered comparison matches the expected outcome without fatal parse errors
				if mt.fatal {
					t.Errorf("unexpected fatal error: %s", mt.message)
				}

				if mt.failed != tc.wantFail {
					t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, tc.wantFail, mt.message)
				}
			})
		}
	})
}

func TestAssertYAML_BoundedNumericComparison(t *testing.T) {
	t.Parallel()

	t.Run("ordered comparisons preserve decimal notations, boundaries, infinities, and NaN", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name     string
			expected string
			actual   string
			wantFail bool
		}{
			{
				name:     "equivalent YAML decimal notations match",
				expected: "a: 1\nb: 1.0\nc: 0.1e1\nd: -0\n",
				actual:   "a: 1.0\nb: 1.0e0\nc: 1\nd: 0\n",
			},
			{
				name:     "large integer above float64 precision matches itself",
				expected: "id: 9007199254740993\n",
				actual:   "id: 9007199254740993\n",
			},
			{
				name:     "large integer above float64 precision mismatches neighbor",
				expected: "id: 9007199254740993\n",
				actual:   "id: 9007199254740992\n",
				wantFail: true,
			},
			{
				name:     "int64 and uint64 boundaries match exactly",
				expected: "min64: -9223372036854775808\nmax64: 9223372036854775807\nmaxu64: 18446744073709551615\n",
				actual:   "min64: -9223372036854775808\nmax64: 9223372036854775807\nmaxu64: 18446744073709551615\n",
			},
			{
				name:     "uint64 boundary mismatches neighbor",
				expected: "maxu64: 18446744073709551615\n",
				actual:   "maxu64: 18446744073709551614\n",
				wantFail: true,
			},
			{
				name:     "positive infinity matches positive infinity",
				expected: "v: .inf\n",
				actual:   "v: .inf\n",
			},
			{
				name:     "negative infinity matches negative infinity",
				expected: "v: -.inf\n",
				actual:   "v: -.inf\n",
			},
			{
				name:     "positive infinity mismatches negative infinity",
				expected: "v: .inf\n",
				actual:   "v: -.inf\n",
				wantFail: true,
			},
			{
				name:     "NaN does not equal NaN",
				expected: "v: .nan\n",
				actual:   "v: .nan\n",
				wantFail: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: expected and actual YAML documents with numeric values
				expectedFile := writeNumericExpected(t, "expected.yaml", tc.expected)
				mt := &mockT{}

				// when: asserting YAML equality
				testastic.AssertYAML(mt, expectedFile, tc.actual)

				// then: the assertion outcome matches the scenario expectation without fatal parse errors
				if mt.fatal {
					t.Errorf("unexpected fatal error: %s", mt.message)
				}

				if mt.failed != tc.wantFail {
					t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, tc.wantFail, mt.message)
				}
			})
		}
	})

	t.Run("numeric matchers and unordered arrays handle YAML numbers and extreme oneOf candidates", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name      string
			expected  string
			actual    string
			unordered bool
			wantFail  bool
		}{
			{
				name:     "anyInt matches integral YAML decimals including scientific notation",
				expected: "a: {{anyInt}}\nb: {{anyInt}}\nc: {{anyInt}}\nd: {{anyInt}}\n",
				actual:   "a: 42\nb: 42.0\nc: 1.5e1\nd: -0\n",
			},
			{
				name:     "anyInt rejects fractional YAML float",
				expected: "n: {{anyInt}}\n",
				actual:   "n: 1.5\n",
				wantFail: true,
			},
			{
				name:     "anyFloat matches finite YAML numbers",
				expected: "a: {{anyFloat}}\nb: {{anyFloat}}\nc: {{anyFloat}}\n",
				actual:   "a: 42\nb: 1.5e1\nc: 1.5e-100\n",
			},
			{
				name:     "anyFloat rejects NaN",
				expected: "n: {{anyFloat}}\n",
				actual:   "n: .nan\n",
				wantFail: true,
			},
			{
				name:     "anyFloat rejects positive infinity",
				expected: "n: {{anyFloat}}\n",
				actual:   "n: .inf\n",
				wantFail: true,
			},
			{
				name:     "anyFloat rejects negative infinity",
				expected: "n: {{anyFloat}}\n",
				actual:   "n: -.inf\n",
				wantFail: true,
			},
			{
				name:     "oneOf with extreme exponent candidate matches numeric YAML actual without hanging",
				expected: "n: {{oneOf \"1e1000000000\" \"2\"}}\n",
				actual:   "n: 2.0\n",
			},
			{
				name:      "unordered YAML array matches equivalent numbers and extreme oneOf candidate",
				expected:  "- 1\n- 9007199254740993\n- -0\n- {{oneOf \"1e1000000000\" \"2\"}}\n",
				actual:    "- 2.0\n- 0\n- 0.1e1\n- 9007199254740993\n",
				unordered: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: an expected YAML file with numeric matchers or unordered items
				expectedFile := writeNumericExpected(t, "expected.yaml", tc.expected)
				mt := &mockT{}

				var opts []testastic.DocumentOption
				if tc.unordered {
					opts = append(opts, testastic.IgnoreArrayOrder())
				}

				// when: asserting against the actual YAML document
				testastic.AssertYAML(mt, expectedFile, tc.actual, opts...)

				// then: the assertion outcome matches the scenario expectation without fatal parse errors
				if mt.fatal {
					t.Errorf("unexpected fatal error: %s", mt.message)
				}

				if mt.failed != tc.wantFail {
					t.Errorf("got failed=%v, want %v (message: %s)", mt.failed, tc.wantFail, mt.message)
				}
			})
		}
	})
}

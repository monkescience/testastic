package testastic_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monkescience/testastic"
)

type (
	definedString string
	definedBytes  []byte
	definedUint8  uint8
)

type definedStringStringer string

func (s definedStringStringer) String() string {
	return "<p>from-stringer</p>"
}

type definedBytesStringer []byte

func (b definedBytesStringer) String() string {
	return "<p>from-bytes-stringer</p>"
}

type definedPtrStringStringer string

func (s *definedPtrStringStringer) String() string {
	return "ptr:" + string(*s)
}

func TestStringAssertions_DefinedStringAndByteInputs(t *testing.T) {
	t.Parallel()

	inputs := []struct {
		name  string
		value any
	}{
		{name: "defined string", value: definedString("hello world")},
		{name: "defined bytes", value: definedBytes("hello world")},
		{name: "json.RawMessage", value: json.RawMessage("hello world")},
	}

	assertions := []struct {
		name string
		pass func(mt *mockT, val any)
		fail func(mt *mockT, val any)
	}{
		{
			name: "Contains",
			pass: func(mt *mockT, val any) { testastic.Contains(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.Contains(mt, val, "missing") },
		},
		{
			name: "RequireContains",
			pass: func(mt *mockT, val any) { testastic.RequireContains(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.RequireContains(mt, val, "missing") },
		},
		{
			name: "NotContains",
			pass: func(mt *mockT, val any) { testastic.NotContains(mt, val, "missing") },
			fail: func(mt *mockT, val any) { testastic.NotContains(mt, val, "world") },
		},
		{
			name: "RequireNotContains",
			pass: func(mt *mockT, val any) { testastic.RequireNotContains(mt, val, "missing") },
			fail: func(mt *mockT, val any) { testastic.RequireNotContains(mt, val, "world") },
		},
		{
			name: "HasPrefix",
			pass: func(mt *mockT, val any) { testastic.HasPrefix(mt, val, "hello") },
			fail: func(mt *mockT, val any) { testastic.HasPrefix(mt, val, "world") },
		},
		{
			name: "RequireHasPrefix",
			pass: func(mt *mockT, val any) { testastic.RequireHasPrefix(mt, val, "hello") },
			fail: func(mt *mockT, val any) { testastic.RequireHasPrefix(mt, val, "world") },
		},
		{
			name: "NotHasPrefix",
			pass: func(mt *mockT, val any) { testastic.NotHasPrefix(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.NotHasPrefix(mt, val, "hello") },
		},
		{
			name: "RequireNotHasPrefix",
			pass: func(mt *mockT, val any) { testastic.RequireNotHasPrefix(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.RequireNotHasPrefix(mt, val, "hello") },
		},
		{
			name: "HasSuffix",
			pass: func(mt *mockT, val any) { testastic.HasSuffix(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.HasSuffix(mt, val, "hello") },
		},
		{
			name: "RequireHasSuffix",
			pass: func(mt *mockT, val any) { testastic.RequireHasSuffix(mt, val, "world") },
			fail: func(mt *mockT, val any) { testastic.RequireHasSuffix(mt, val, "hello") },
		},
		{
			name: "NotHasSuffix",
			pass: func(mt *mockT, val any) { testastic.NotHasSuffix(mt, val, "hello") },
			fail: func(mt *mockT, val any) { testastic.NotHasSuffix(mt, val, "world") },
		},
		{
			name: "RequireNotHasSuffix",
			pass: func(mt *mockT, val any) { testastic.RequireNotHasSuffix(mt, val, "hello") },
			fail: func(mt *mockT, val any) { testastic.RequireNotHasSuffix(mt, val, "world") },
		},
		{
			name: "Matches",
			pass: func(mt *mockT, val any) { testastic.Matches(mt, val, `^hello\s+world$`) },
			fail: func(mt *mockT, val any) { testastic.Matches(mt, val, `^\d+$`) },
		},
		{
			name: "RequireMatches",
			pass: func(mt *mockT, val any) { testastic.RequireMatches(mt, val, `^hello\s+world$`) },
			fail: func(mt *mockT, val any) { testastic.RequireMatches(mt, val, `^\d+$`) },
		},
	}

	for _, assertion := range assertions {
		isRequire := strings.HasPrefix(assertion.name, "Require")

		for _, input := range inputs {
			t.Run(assertion.name+"/"+input.name, func(t *testing.T) {
				t.Parallel()

				// given: mocks for passing and failing assertions on the defined input
				passT := &mockT{}
				failT := &mockT{}

				// when: running the passing and failing cases
				assertion.pass(passT, input.value)
				assertion.fail(failT, input.value)

				// then: the passing call succeeds and the failing call reports a value mismatch
				if passT.failed {
					t.Errorf("unexpected failure: %s", passT.message)
				}

				if !failT.failed {
					t.Error("expected assertion to fail")
				}

				if failT.fatal != isRequire {
					t.Errorf("got fatal=%v, want %v", failT.fatal, isRequire)
				}

				if strings.Contains(failT.message, "unsupported type") {
					t.Errorf("unexpected unsupported type error:\n%s", failT.message)
				}
			})
		}
	}

	t.Run("nil defined byte slice behaves like empty byte slice", func(t *testing.T) {
		t.Parallel()

		// given: a nil defined byte slice
		var empty definedBytes

		mt := &mockT{}

		// when: asserting against it with string assertions
		testastic.Contains(t, empty, "")
		testastic.NotContains(t, empty, "x")
		testastic.Contains(mt, empty, "x")

		// then: matching checks pass and non-matching checks fail non-fatally
		if !mt.failed {
			t.Error("expected Contains to fail")
		}

		if mt.fatal {
			t.Error("expected Contains failure to be non-fatal")
		}

		if strings.Contains(mt.message, "unsupported type") {
			t.Errorf("unexpected unsupported type error:\n%s", mt.message)
		}
	})
}

func TestDocumentAssertions_DefinedStringAndByteInputs(t *testing.T) {
	t.Parallel()

	t.Run("AssertFile and RequireFile accept defined string and byte-slice inputs", func(t *testing.T) {
		t.Parallel()

		// given: an expected text file and defined string and byte-slice inputs
		expectedFile := filepath.Join(t.TempDir(), "expected.txt")

		err := os.WriteFile(expectedFile, []byte("hello world\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		cases := []struct {
			name     string
			matching any
			mismatch any
		}{
			{
				name:     "defined string",
				matching: definedString("hello world\n"),
				mismatch: definedString("goodbye world\n"),
			},
			{
				name:     "defined bytes",
				matching: definedBytes("hello world\n"),
				mismatch: definedBytes("goodbye world\n"),
			},
			{
				name:     "json.RawMessage",
				matching: json.RawMessage("hello world\n"),
				mismatch: json.RawMessage("goodbye world\n"),
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: mocks for AssertFile and RequireFile mismatches
				mtAssert := &mockT{}
				mtRequire := &mockT{}

				// when: asserting matching and mismatching defined values
				testastic.AssertFile(t, expectedFile, tc.matching)
				testastic.RequireFile(t, expectedFile, tc.matching)
				testastic.AssertFile(mtAssert, expectedFile, tc.mismatch)
				testastic.RequireFile(mtRequire, expectedFile, tc.mismatch)

				// then: matching values pass and mismatches fail as content diffs
				if !mtAssert.failed {
					t.Error("expected AssertFile to fail")
				}

				if mtAssert.fatal {
					t.Error("expected AssertFile failure to be non-fatal")
				}

				if strings.Contains(mtAssert.message, "unsupported") {
					t.Errorf("unexpected unsupported error in AssertFile:\n%s", mtAssert.message)
				}

				if !mtRequire.failed {
					t.Error("expected RequireFile to fail")
				}

				if !mtRequire.fatal {
					t.Error("expected RequireFile failure to be fatal")
				}

				if strings.Contains(mtRequire.message, "unsupported") {
					t.Errorf("unexpected unsupported error in RequireFile:\n%s", mtRequire.message)
				}
			})
		}
	})

	t.Run("AssertHTML and RequireHTML accept defined string and byte-slice inputs", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file and defined string and byte-slice inputs
		expectedFile := filepath.Join(t.TempDir(), "expected.html")

		err := os.WriteFile(expectedFile, []byte("<div><span>Hello</span></div>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected HTML: %v", err)
		}

		cases := []struct {
			name     string
			matching any
			mismatch any
		}{
			{
				name:     "defined string",
				matching: definedString("<div><span>Hello</span></div>"),
				mismatch: definedString("<div><span>Other</span></div>"),
			},
			{
				name:     "defined bytes",
				matching: definedBytes("<div><span>Hello</span></div>"),
				mismatch: definedBytes("<div><span>Other</span></div>"),
			},
			{
				name:     "json.RawMessage",
				matching: json.RawMessage("<div><span>Hello</span></div>"),
				mismatch: json.RawMessage("<div><span>Other</span></div>"),
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: mocks for AssertHTML and RequireHTML mismatches
				mtAssert := &mockT{}
				mtRequire := &mockT{}

				// when: asserting matching and mismatching defined values
				testastic.AssertHTML(t, expectedFile, tc.matching)
				testastic.RequireHTML(t, expectedFile, tc.matching)
				testastic.AssertHTML(mtAssert, expectedFile, tc.mismatch)
				testastic.RequireHTML(mtRequire, expectedFile, tc.mismatch)

				// then: matching values pass and mismatches fail as HTML diffs
				if !mtAssert.failed {
					t.Error("expected AssertHTML to fail")
				}

				if mtAssert.fatal {
					t.Error("expected AssertHTML failure to be non-fatal")
				}

				if strings.Contains(mtAssert.message, "unsupported") {
					t.Errorf("unexpected unsupported error in AssertHTML:\n%s", mtAssert.message)
				}

				if !mtRequire.failed {
					t.Error("expected RequireHTML to fail")
				}

				if !mtRequire.fatal {
					t.Error("expected RequireHTML failure to be fatal")
				}

				if strings.Contains(mtRequire.message, "unsupported") {
					t.Errorf("unexpected unsupported error in RequireHTML:\n%s", mtRequire.message)
				}
			})
		}
	})

	t.Run("nil defined byte slice matches empty file and HTML", func(t *testing.T) {
		t.Parallel()

		// given: empty expected text and HTML files and a nil defined byte slice
		dir := t.TempDir()
		filePath := filepath.Join(dir, "empty.txt")
		htmlPath := filepath.Join(dir, "empty.html")

		err := os.WriteFile(filePath, []byte(""), 0o600)
		if err != nil {
			t.Fatalf("failed to write empty text file: %v", err)
		}

		err = os.WriteFile(htmlPath, []byte(""), 0o600)
		if err != nil {
			t.Fatalf("failed to write empty HTML file: %v", err)
		}

		var empty definedBytes

		// when: asserting with the nil defined byte slice
		// then: both AssertFile and AssertHTML pass
		testastic.AssertFile(t, filePath, empty)
		testastic.AssertHTML(t, htmlPath, empty)
	})
}

func TestDefinedTextInputs_StringerPrecedence(t *testing.T) {
	t.Parallel()

	t.Run("defined string implementing fmt.Stringer invokes String()", func(t *testing.T) {
		t.Parallel()

		// given: a defined string type whose String() differs from its underlying text
		val := definedStringStringer("<p>raw-underlying</p>")
		dir := t.TempDir()
		filePath := filepath.Join(dir, "expected.txt")
		htmlPath := filepath.Join(dir, "expected.html")

		err := os.WriteFile(filePath, []byte("<p>from-stringer</p>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected text file: %v", err)
		}

		err = os.WriteFile(htmlPath, []byte("<p>from-stringer</p>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected HTML file: %v", err)
		}

		// when: passing it to string assertions, AssertFile, and AssertHTML
		// then: String() output takes precedence over the underlying string value
		testastic.Contains(t, val, "from-stringer")
		testastic.NotContains(t, val, "raw-underlying")
		testastic.HasPrefix(t, val, "<p>from-")
		testastic.HasSuffix(t, val, "-stringer</p>")
		testastic.Matches(t, val, `^<p>from-stringer</p>$`)
		testastic.AssertFile(t, filePath, val)
		testastic.AssertHTML(t, htmlPath, val)
	})

	t.Run("defined byte slice implementing fmt.Stringer invokes String()", func(t *testing.T) {
		t.Parallel()

		// given: a defined byte-slice type whose String() differs from its raw bytes
		val := definedBytesStringer("<p>raw-bytes</p>")
		dir := t.TempDir()
		filePath := filepath.Join(dir, "expected.txt")
		htmlPath := filepath.Join(dir, "expected.html")

		err := os.WriteFile(filePath, []byte("<p>from-bytes-stringer</p>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected text file: %v", err)
		}

		err = os.WriteFile(htmlPath, []byte("<p>from-bytes-stringer</p>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected HTML file: %v", err)
		}

		// when: passing it to string assertions, AssertFile, and AssertHTML
		// then: String() output takes precedence over the underlying byte slice
		testastic.Contains(t, val, "from-bytes-stringer")
		testastic.NotContains(t, val, "raw-bytes")
		testastic.AssertFile(t, filePath, val)
		testastic.AssertHTML(t, htmlPath, val)
	})

	t.Run("pointer-receiver Stringer on defined string honors value vs pointer vs typed-nil", func(t *testing.T) {
		t.Parallel()

		// given: a value, non-nil pointer, and typed-nil pointer of a defined string with *T String()
		val := definedPtrStringStringer("raw")
		ptr := &val

		var nilPtr *definedPtrStringStringer

		mtStr := &mockT{}
		mtFile := &mockT{}
		mtHTML := &mockT{}

		// when: passing each form to Contains, AssertFile, and AssertHTML
		testastic.Contains(t, val, "raw")
		testastic.NotContains(t, val, "ptr:")
		testastic.Contains(t, ptr, "ptr:raw")
		assertNoPanic(t, func() {
			testastic.Contains(mtStr, nilPtr, "raw")
			testastic.AssertFile(mtFile, "unused.txt", nilPtr)
			testastic.AssertHTML(mtHTML, "unused.html", nilPtr)
		})

		// then: value uses underlying string, pointer uses String(), and typed-nil fails fatally
		if !mtStr.fatal {
			t.Error("expected Contains on typed-nil Stringer to fail fatally")
		}

		if !mtFile.fatal {
			t.Error("expected AssertFile on typed-nil Stringer to fail fatally")
		}

		if !strings.Contains(mtFile.message, "nil fmt.Stringer") {
			t.Errorf("expected nil fmt.Stringer error in AssertFile, got:\n%s", mtFile.message)
		}

		if !mtHTML.fatal {
			t.Error("expected AssertHTML on typed-nil Stringer to fail fatally")
		}

		if !strings.Contains(mtHTML.message, "nil fmt.Stringer") {
			t.Errorf("expected nil fmt.Stringer error in AssertHTML, got:\n%s", mtHTML.message)
		}
	})
}

func TestDefinedTextInputs_TypedNilAndUnsupportedTypesFailFatally(t *testing.T) {
	t.Parallel()

	t.Run("typed-nil io.Reader fails fatally without panicking in AssertFile and AssertHTML", func(t *testing.T) {
		t.Parallel()

		// given: a typed-nil *bytes.Buffer implementing io.Reader
		var nilReader *bytes.Buffer

		mtFile := &mockT{}
		mtHTML := &mockT{}

		// when: passing it to AssertFile and AssertHTML
		// then: neither panics and both fail fatally with a nil io.Reader error
		assertNoPanic(t, func() {
			testastic.AssertFile(mtFile, "unused.txt", nilReader)
			testastic.AssertHTML(mtHTML, "unused.html", nilReader)
		})

		if !mtFile.fatal {
			t.Error("expected AssertFile on typed-nil io.Reader to fail fatally")
		}

		if !strings.Contains(mtFile.message, "nil io.Reader") {
			t.Errorf("expected nil io.Reader error in AssertFile, got:\n%s", mtFile.message)
		}

		if !mtHTML.fatal {
			t.Error("expected AssertHTML on typed-nil io.Reader to fail fatally")
		}

		if !strings.Contains(mtHTML.message, "nil io.Reader") {
			t.Errorf("expected nil io.Reader error in AssertHTML, got:\n%s", mtHTML.message)
		}
	})

	t.Run("unsupported types and untyped nil fail fatally", func(t *testing.T) {
		t.Parallel()

		// given: truly unsupported types including non-byte slices, defined-uint8 slices, arrays, and nil
		unsupported := []struct {
			name  string
			value any
		}{
			{name: "int", value: 42},
			{name: "struct", value: struct{}{}},
			{name: "int slice", value: []int{1, 2, 3}},
			{name: "defined uint8 slice", value: []definedUint8{'a', 'b'}},
			{name: "byte array", value: [2]byte{'a', 'b'}},
			{name: "untyped nil", value: nil},
		}

		for _, tc := range unsupported {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: mocks for string assertions, AssertFile, and AssertHTML
				checks := []struct {
					name string
					run  func(mt *mockT)
				}{
					{name: "Contains", run: func(mt *mockT) { testastic.Contains(mt, tc.value, "a") }},
					{name: "NotContains", run: func(mt *mockT) { testastic.NotContains(mt, tc.value, "a") }},
					{name: "HasPrefix", run: func(mt *mockT) { testastic.HasPrefix(mt, tc.value, "a") }},
					{name: "NotHasPrefix", run: func(mt *mockT) { testastic.NotHasPrefix(mt, tc.value, "a") }},
					{name: "HasSuffix", run: func(mt *mockT) { testastic.HasSuffix(mt, tc.value, "a") }},
					{name: "NotHasSuffix", run: func(mt *mockT) { testastic.NotHasSuffix(mt, tc.value, "a") }},
					{name: "Matches", run: func(mt *mockT) { testastic.Matches(mt, tc.value, "a") }},
					{name: "AssertFile", run: func(mt *mockT) { testastic.AssertFile(mt, "unused.txt", tc.value) }},
					{name: "AssertHTML", run: func(mt *mockT) { testastic.AssertHTML(mt, "unused.html", tc.value) }},
				}

				// when: invoking each assertion with the unsupported value
				// then: every assertion fails fatally and reports an unsupported type including defined string/[]byte
				for _, check := range checks {
					mt := &mockT{}

					assertNoPanic(t, func() {
						check.run(mt)
					})

					if !mt.fatal {
						t.Errorf("%s should fail fatally", check.name)
					}

					if !strings.Contains(mt.message, "unsupported") {
						t.Errorf("%s: expected unsupported error, got:\n%s", check.name, mt.message)
					}

					if !strings.Contains(mt.message, "defined string/[]byte") {
						t.Errorf("%s: expected defined string/[]byte hint, got:\n%s", check.name, mt.message)
					}
				}
			})
		}
	})
}

func TestJSONAndYAML_KeepAutoMarshalingDefinedStrings(t *testing.T) {
	t.Parallel()

	t.Run("AssertJSON auto-marshals defined string as JSON string value", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file containing a JSON string literal and a defined string value
		expectedFile := filepath.Join(t.TempDir(), "expected.json")

		err := os.WriteFile(expectedFile, []byte(`"{\"role\":\"admin\"}"`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected JSON: %v", err)
		}

		// when: passing a defined string whose text looks like a JSON object
		// then: AssertJSON marshals it as a JSON string value rather than parsing it as raw JSON
		testastic.AssertJSON(t, expectedFile, definedString(`{"role":"admin"}`))
	})

	t.Run("AssertYAML auto-marshals defined string as YAML string scalar", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file containing a quoted string scalar and a defined string value
		expectedFile := filepath.Join(t.TempDir(), "expected.yaml")

		err := os.WriteFile(expectedFile, []byte("\"role: admin\"\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected YAML: %v", err)
		}

		// when: passing a defined string whose text looks like a YAML mapping
		// then: AssertYAML marshals it as a YAML string scalar rather than parsing it as raw YAML
		testastic.AssertYAML(t, expectedFile, definedString("role: admin"))
	})
}

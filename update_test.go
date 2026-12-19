//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateExpectedFile(t *testing.T) {
	t.Parallel()

	t.Run("creates file with pretty-printed JSON", func(t *testing.T) {
		t.Parallel()

		// given: valid JSON data
		dir := t.TempDir()
		path := filepath.Join(dir, "output.json")
		data := []byte(`{"name":"Alice","age":30}`)

		// when: creating expected file
		err := createExpectedFile(path, data)
		// then: file is created with formatted JSON
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("failed to read file: %v", readErr)
		}

		got := string(content)

		if !strings.Contains(got, "  ") {
			t.Error("expected indented JSON")
		}

		if !strings.HasSuffix(got, "\n") {
			t.Error("expected trailing newline")
		}

		if !strings.Contains(got, `"name"`) {
			t.Error("expected name field in output")
		}
	})

	t.Run("creates nested directories", func(t *testing.T) {
		t.Parallel()

		// given: path with non-existent parent directories
		dir := t.TempDir()
		path := filepath.Join(dir, "sub", "dir", "output.json")
		data := []byte(`{"key":"value"}`)

		// when: creating expected file
		err := createExpectedFile(path, data)
		// then: file is created successfully
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_, statErr := os.Stat(path)
		if os.IsNotExist(statErr) {
			t.Error("expected file to exist")
		}
	})

	t.Run("preserves large integers", func(t *testing.T) {
		t.Parallel()

		// given: JSON data containing an integer that cannot round-trip through float64
		path := filepath.Join(t.TempDir(), "output.json")
		data := []byte(`{"id":9007199254740993}`)

		// when: creating expected file
		err := createExpectedFile(path, data)
		// then: the integer is written exactly as supplied
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("failed to read file: %v", readErr)
		}

		if !strings.Contains(string(content), `9007199254740993`) {
			t.Errorf("expected large integer to be preserved, got:\n%s", content)
		}
	})

	t.Run("returns error for invalid JSON", func(t *testing.T) {
		t.Parallel()

		// given: invalid JSON data
		dir := t.TempDir()
		path := filepath.Join(dir, "output.json")
		data := []byte(`{invalid json}`)

		// when: creating expected file
		err := createExpectedFile(path, data)

		// then: returns error
		if err == nil {
			t.Error("expected error for invalid JSON")
		}
	})
}

func TestUpdateExpectedFile(t *testing.T) {
	t.Parallel()

	t.Run("preserves large integers", func(t *testing.T) {
		t.Parallel()

		// given: actual JSON data containing an integer that cannot round-trip through float64
		path := filepath.Join(t.TempDir(), "output.json")
		data := []byte(`{"id":9007199254740993}`)
		expected := &expectedJSON{}

		// when: updating expected file
		err := updateExpectedFile(path, data, expected, &config{})
		// then: the integer is written exactly as supplied
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("failed to read file: %v", readErr)
		}

		if !strings.Contains(string(content), `9007199254740993`) {
			t.Errorf("expected large integer to be preserved, got:\n%s", content)
		}
	})

	t.Run("updateExpectedYAMLFile returns error on invalid actual YAML", func(t *testing.T) {
		t.Parallel()

		// given: an existing expected YAML file and malformed actual YAML
		path := filepath.Join(t.TempDir(), "expected.yaml")
		original := "name: Alice\n"

		writeErr := os.WriteFile(path, []byte(original), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write expected YAML: %v", writeErr)
		}

		expected, parseErr := parseExpectedYAMLString(original, matcherCompileOptions{})
		if parseErr != nil {
			t.Fatalf("failed to parse expected YAML: %v", parseErr)
		}

		// when: calling updateExpectedYAMLFile with invalid YAML
		err := updateExpectedYAMLFile(path, []byte("name: [unclosed\n"), expected, &config{})

		// then: an error is returned and the existing file is unchanged
		if err == nil {
			t.Error("expected error for invalid actual YAML")
		}

		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("failed to read expected YAML: %v", readErr)
		}

		if string(content) != original {
			t.Errorf("got content %q, want %q", string(content), original)
		}
	})
}

func TestRestoreTreeMatchers(t *testing.T) {
	t.Parallel()

	t.Run("no matchers", func(t *testing.T) {
		t.Parallel()

		// given: expected and actual data with no matchers
		expected := map[string]any{"name": "Bob"}
		actual := map[string]any{"name": "Alice"}

		// when: restoring matchers and marshaling JSON
		merged := restoreTreeMatchers(expected, actual, "$", &config{})
		raw, err := marshalJSONPretty(merged)
		result := string(raw)

		// then: produces pretty JSON with trailing newline and actual value
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !strings.HasSuffix(result, "\n") {
			t.Error("expected trailing newline")
		}

		if !strings.Contains(result, `"Alice"`) {
			t.Error("expected actual name field in output")
		}
	})

	t.Run("preserves matcher at exact path", func(t *testing.T) {
		t.Parallel()

		// given: expected data with a matcher at $.user.id and literal at $.company.id
		expected := map[string]any{
			"user":    map[string]any{"id": templateMatcher{Matcher: anyString(), original: "{{anyString}}"}, "name": "Old"},
			"company": map[string]any{"id": "comp-old", "name": "Acme"},
		}
		actual := map[string]any{
			"user":    map[string]any{"id": "user-1", "name": "Alice"},
			"company": map[string]any{"id": "comp-1", "name": "Acme"},
		}

		// when: restoring matchers and marshaling JSON
		merged := restoreTreeMatchers(expected, actual, "$", &config{})
		raw, err := marshalJSONPretty(merged)
		result := string(raw)

		// then: only user.id keeps the matcher while company.id gets the actual value
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !strings.Contains(result, `"{{anyString}}"`) {
			t.Error("expected matcher for user.id in output")
		}

		if !strings.Contains(result, `"comp-1"`) {
			t.Errorf("expected company.id to be updated, got:\n%s", result)
		}
	})

	t.Run("does not escape HTML characters in JSON output", func(t *testing.T) {
		t.Parallel()

		// given: actual JSON containing angle brackets and ampersands
		actual := map[string]any{"url": "https://example.com?a=1&b=2", "tag": "<b>hi</b>"}

		// when: marshaling pretty JSON
		raw, err := marshalJSONPretty(actual)
		result := string(raw)

		// then: characters are preserved verbatim without unicode escaping
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !strings.Contains(result, "https://example.com?a=1&b=2") || !strings.Contains(result, "<b>hi</b>") {
			t.Errorf("expected unescaped HTML characters, got:\n%s", result)
		}
	})
}

func TestShouldUpdate(t *testing.T) {
	t.Run("TESTASTIC_UPDATE=true", func(t *testing.T) {
		// given: env var set to true
		t.Setenv("TESTASTIC_UPDATE", "true")

		// when: checking whether update mode is enabled
		// then: update mode is enabled
		if !shouldUpdate() {
			t.Error("expected shouldUpdate to return true")
		}
	})

	t.Run("TESTASTIC_UPDATE=1", func(t *testing.T) {
		// given: env var set to 1
		t.Setenv("TESTASTIC_UPDATE", "1")

		// when: checking whether update mode is enabled
		// then: update mode is enabled
		if !shouldUpdate() {
			t.Error("expected shouldUpdate to return true")
		}
	})

	t.Run("TESTASTIC_UPDATE=TRUE", func(t *testing.T) {
		// given: env var set to TRUE (uppercase)
		t.Setenv("TESTASTIC_UPDATE", "TRUE")

		// when: checking whether update mode is enabled
		// then: update mode is enabled case-insensitively
		if !shouldUpdate() {
			t.Error("expected shouldUpdate to return true")
		}
	})

	t.Run("TESTASTIC_UPDATE=false", func(t *testing.T) {
		// given: env var set to false
		t.Setenv("TESTASTIC_UPDATE", "false")

		// when: checking whether update mode is enabled
		// then: update mode remains disabled
		if shouldUpdate() {
			t.Error("expected shouldUpdate to return false")
		}
	})

	t.Run("TESTASTIC_UPDATE unset", func(t *testing.T) {
		// given: env var is not set
		t.Setenv("TESTASTIC_UPDATE", "")
		os.Unsetenv("TESTASTIC_UPDATE") //nolint:errcheck // best-effort cleanup in test

		// when: checking whether update mode is enabled
		// then: update mode stays disabled without env or flags
		// Note: this test runs in go test context which does not have -update flag
		result := shouldUpdate()

		if result {
			t.Error("expected shouldUpdate to return false when env unset and no flag")
		}
	})
}

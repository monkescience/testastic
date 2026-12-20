//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestWriteFileAtomic(t *testing.T) {
	t.Parallel()

	t.Run("creates new file with mode 0644", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("POSIX file permissions are not enforced on Windows")
		}

		// given: a destination path that does not yet exist
		path := filepath.Join(t.TempDir(), "golden.json")
		data := []byte("{\"name\":\"Alice\"}\n")

		// when: writing the file atomically
		err := writeFileAtomic(path, data)
		// then: the file is created with mode 0644 and expected content
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		info, statErr := os.Lstat(path)
		if statErr != nil {
			t.Fatalf("failed to stat created file: %v", statErr)
		}

		if got := info.Mode().Perm(); got != 0o644 {
			t.Errorf("got file mode %#o, want %#o", got, 0o644)
		}

		content, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("failed to read created file: %v", readErr)
		}

		if string(content) != string(data) {
			t.Errorf("got content %q, want %q", string(content), string(data))
		}
	})

	preserveModes := []struct {
		name string
		mode os.FileMode
	}{
		{name: "preserves existing 0644 mode", mode: 0o644},
		{name: "preserves existing 0640 mode", mode: 0o640},
		{name: "preserves existing 0600 mode", mode: 0o600},
	}

	for _, tc := range preserveModes {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if runtime.GOOS == "windows" {
				t.Skip("POSIX file permissions are not enforced on Windows")
			}

			// given: an existing regular file with the configured permission mode
			path := filepath.Join(t.TempDir(), "golden.json")

			err := os.WriteFile(path, []byte("old\n"), 0o600)
			if err != nil {
				t.Fatalf("failed to seed existing file: %v", err)
			}

			err = os.Chmod(path, tc.mode)
			if err != nil {
				t.Fatalf("failed to chmod existing file to %#o: %v", tc.mode, err)
			}

			updated := []byte("new\n")

			// when: replacing the file atomically
			err = writeFileAtomic(path, updated)
			// then: the updated file keeps its original permission mode and new content
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			info, statErr := os.Lstat(path)
			if statErr != nil {
				t.Fatalf("failed to stat updated file: %v", statErr)
			}

			if got := info.Mode().Perm(); got != tc.mode {
				t.Errorf("got file mode %#o, want %#o", got, tc.mode)
			}

			content, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("failed to read updated file: %v", readErr)
			}

			if string(content) != string(updated) {
				t.Errorf("got content %q, want %q", string(content), string(updated))
			}
		})
	}

	t.Run("replaces symlink without following target and uses default mode", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("POSIX symlinks and file permissions are not enforced on Windows")
		}

		// given: a destination symlink pointing to a target file with mode 0600
		dir := t.TempDir()
		target := filepath.Join(dir, "target.json")
		link := filepath.Join(dir, "golden.json")

		err := os.WriteFile(target, []byte("original-target\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to create symlink target: %v", err)
		}

		err = os.Chmod(target, 0o600)
		if err != nil {
			t.Fatalf("failed to chmod symlink target: %v", err)
		}

		err = os.Symlink(target, link)
		if err != nil {
			t.Fatalf("failed to create symlink: %v", err)
		}

		// when: writing to the symlink path atomically
		err = writeFileAtomic(link, []byte("replaced\n"))
		// then: the symlink is replaced with a regular 0644 file and the target is untouched
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		linkInfo, statErr := os.Lstat(link)
		if statErr != nil {
			t.Fatalf("failed to stat replaced path: %v", statErr)
		}

		if !linkInfo.Mode().IsRegular() {
			t.Fatalf("expected regular file at destination, got mode %v", linkInfo.Mode())
		}

		if got := linkInfo.Mode().Perm(); got != 0o644 {
			t.Errorf("got replaced file mode %#o, want %#o", got, 0o644)
		}

		targetContent, readErr := os.ReadFile(target)
		if readErr != nil {
			t.Fatalf("failed to read symlink target: %v", readErr)
		}

		if string(targetContent) != "original-target\n" {
			t.Errorf("symlink target was modified: got %q, want %q", string(targetContent), "original-target\n")
		}
	})

	t.Run("cleans up temp file and preserves destination when rename fails", func(t *testing.T) {
		t.Parallel()

		// given: a destination path that is an existing non-empty directory
		dir := t.TempDir()
		destDir := filepath.Join(dir, "existing-dir")

		err := os.Mkdir(destDir, 0o750)
		if err != nil {
			t.Fatalf("failed to create blocking directory: %v", err)
		}

		marker := filepath.Join(destDir, "keep.txt")

		err = os.WriteFile(marker, []byte("keep\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to write marker file: %v", err)
		}

		// when: attempting an atomic write to the directory path
		err = writeFileAtomic(destDir, []byte("new\n"))

		// then: an error is returned, no temp files remain, and the directory contents are untouched
		if err == nil {
			t.Fatal("expected error when renaming over a directory")
		}

		entries, readDirErr := os.ReadDir(dir)
		if readDirErr != nil {
			t.Fatalf("failed to list parent directory: %v", readDirErr)
		}

		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".testastic-") {
				t.Errorf("leftover temp file found: %s", entry.Name())
			}
		}

		content, readErr := os.ReadFile(marker)
		if readErr != nil {
			t.Fatalf("failed to read marker file: %v", readErr)
		}

		if string(content) != "keep\n" {
			t.Errorf("got marker content %q, want %q", string(content), "keep\n")
		}
	})
}

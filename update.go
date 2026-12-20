package testastic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// File permission constants for test data files.
const (
	dirPerm  = 0o750
	filePerm = 0o644
)

// updateExpectedFile updates the expected file with the actual value.
// It preserves matching and ignore template expressions from the original file,
// replaces failing matchers with the actual value, and honors array-order
// options when configured.
func updateExpectedFile(path string, actual []byte, expected *expectedJSON, cfg *config) error {
	var actualData any

	err := decodeJSON(actual, &actualData)
	if err != nil {
		return fmt.Errorf("failed to parse actual JSON for update: %w", err)
	}

	if cfg == nil {
		cfg = &config{}
	}

	var expectedData any
	if expected != nil {
		expectedData = expected.Data
	}

	merged := restoreTreeMatchers(expectedData, actualData, "$", cfg)

	updatedJSON, err := marshalJSONPretty(merged)
	if err != nil {
		return fmt.Errorf("failed to generate updated JSON: %w", err)
	}

	return writeFileAtomic(path, updatedJSON)
}

func createExpectedFile(path string, actual []byte) error {
	var data any

	err := decodeJSON(actual, &data)
	if err != nil {
		return fmt.Errorf("failed to parse actual JSON: %w", err)
	}

	prettyJSON, err := marshalJSONPretty(data)
	if err != nil {
		return fmt.Errorf("failed to format JSON: %w", err)
	}

	return writeFileAtomic(path, prettyJSON)
}

func marshalJSONPretty(v any) ([]byte, error) {
	var buf bytes.Buffer

	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	err := encoder.Encode(v)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return buf.Bytes(), nil
}

// restoreTreeMatchers walks actual data and restores matching or ignore
// template expressions from the expected tree for both JSON and YAML
// golden-file updates, replacing failing matchers with the actual value.
func restoreTreeMatchers(expected, actual any, path string, cfg *config) any {
	if matcher, ok := expected.(Matcher); ok {
		if isIgnore(matcher) || matcher.Match(actual) {
			return templateOriginal(matcher)
		}

		return actual
	}

	switch actualValue := actual.(type) {
	case map[string]any:
		expectedMap, _ := expected.(map[string]any)
		result := make(map[string]any, len(actualValue))

		for key, value := range actualValue {
			childPath := path + "." + key
			result[key] = restoreTreeMatchers(expectedMap[key], value, childPath, cfg)
		}

		return result

	case []any:
		expectedArray, _ := expected.([]any)
		if cfg.ShouldIgnoreArrayOrder(path) {
			return restoreUnorderedTreeMatchers(expectedArray, actualValue, path, cfg)
		}

		result := make([]any, len(actualValue))

		for index, value := range actualValue {
			var expectedValue any
			if index < len(expectedArray) {
				expectedValue = expectedArray[index]
			}

			childPath := fmt.Sprintf("%s[%d]", path, index)
			result[index] = restoreTreeMatchers(expectedValue, value, childPath, cfg)
		}

		return result

	default:
		return actualValue
	}
}

func restoreUnorderedTreeMatchers(expected, actual []any, path string, cfg *config) []any {
	matches := findUnorderedMatches(expected, actual, func(expectedIndex int, actualValue any) bool {
		childPath := fmt.Sprintf("%s[%d]", path, expectedIndex)

		return len(compare(expected[expectedIndex], actualValue, childPath, cfg)) == 0
	})

	result := make([]any, len(actual))
	copy(result, actual)

	for actualIndex, expectedIndex := range matches.expectedByActual {
		if expectedIndex < 0 {
			continue
		}

		childPath := fmt.Sprintf("%s[%d]", path, expectedIndex)
		result[actualIndex] = restoreTreeMatchers(expected[expectedIndex], actual[actualIndex], childPath, cfg)
	}

	for index, expectedIndex := range matches.unmatchedExpected {
		if index >= len(matches.unusedActual) {
			break
		}

		actualIndex := matches.unusedActual[index]
		childPath := fmt.Sprintf("%s[%d]", path, expectedIndex)
		result[actualIndex] = restoreTreeMatchers(expected[expectedIndex], actual[actualIndex], childPath, cfg)
	}

	return result
}

func targetFilePerm(path string) (os.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return filePerm, nil
		}

		return 0, fmt.Errorf("failed to stat target file: %w", err)
	}

	if info.Mode().IsRegular() {
		return info.Mode().Perm(), nil
	}

	return filePerm, nil
}

// writeFileAtomic writes data to path by writing a temp file in the same
// directory and renaming it into place, so a reader never observes a partial
// write and a failed write cannot truncate an existing file.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)

	err := os.MkdirAll(dir, dirPerm)
	if err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	perm, err := targetFilePerm(path)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".testastic-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}

	tmpName := tmp.Name()

	_, err = tmp.Write(data)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)

		return fmt.Errorf("failed to write temp file: %w", err)
	}

	err = tmp.Close()
	if err != nil {
		_ = os.Remove(tmpName)

		return fmt.Errorf("failed to close temp file: %w", err)
	}

	err = os.Chmod(tmpName, perm)
	if err != nil {
		_ = os.Remove(tmpName)

		return fmt.Errorf("failed to set file mode: %w", err)
	}

	err = os.Rename(tmpName, path)
	if err != nil {
		_ = os.Remove(tmpName)

		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

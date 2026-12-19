package testastic

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
)

var (
	errNilReader   = errors.New("nil io.Reader")
	errNilStringer = errors.New("nil fmt.Stringer")
)

// AssertJSON compares actual JSON against an expected JSON file.
// The actual value can be []byte, string, io.Reader, or any struct (auto-marshaled).
//
// Example:
//
//	testastic.AssertJSON(t, "testdata/user.expected.json", resp.Body)
//	testastic.AssertJSON(t, "testdata/user.expected.json", myUser)
//	testastic.AssertJSON(t, "testdata/user.expected.json", jsonBytes)
func AssertJSON(tb testing.TB, expectedFile string, actual any, opts ...DocumentOption) {
	tb.Helper()

	cfg := newConfig(opts)
	if !validateDocumentConfig(tb, "AssertJSON", assertJSON, cfg) {
		return
	}

	actualBytes, err := toBytes(actual)
	if err != nil {
		tb.Fatalf("testastic: failed to convert actual to bytes: %v", err)

		return
	}

	if handleMissingExpectedFile(tb, expectedFile, actualBytes, cfg.Update, createExpectedFile) {
		return
	}

	expected, err := parseExpectedJSONFile(expectedFile, cfg.matcherOptions())
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	actualData, err := parseActualJSON(actualBytes)
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return
	}

	comparison := compareTree(expected.Data, actualData, "$", cfg)

	if handleJSONDiffs(tb, expectedFile, actualBytes, expected, comparison, cfg) {
		return
	}
}

// handleMissingExpectedFile checks if file exists and creates it in update mode.
// Returns true if the assertion should stop (file was created or fatal error).
func handleMissingExpectedFile(
	tb testing.TB, path string, actualBytes []byte, update bool, createFn func(string, []byte) error,
) bool {
	tb.Helper()

	_, statErr := os.Stat(path)
	if !os.IsNotExist(statErr) {
		return false
	}

	if update {
		createErr := createFn(path, actualBytes)
		if createErr != nil {
			tb.Fatalf("testastic: failed to create expected file: %v", createErr)
		}

		tb.Logf("testastic: created expected file %s", path)

		return true
	}

	tb.Fatalf("testastic: expected file does not exist: %s (run with TESTASTIC_UPDATE=true to create)", path)

	return true
}

// handleJSONDiffs handles update mode and error reporting for JSON.
// Returns true if the assertion should stop.
func handleJSONDiffs(
	tb testing.TB, path string, actualBytes []byte, expected *expectedJSON,
	comparison treeComparison, cfg *config,
) bool {
	tb.Helper()

	if len(comparison.differences) == 0 {
		return false
	}

	if cfg.Update {
		updateErr := updateExpectedFile(path, actualBytes, expected, cfg)
		if updateErr != nil {
			tb.Fatalf("testastic: failed to update expected file: %v", updateErr)
		}

		tb.Logf("testastic: updated expected file %s", path)

		return true
	}

	msg := formatAssertionMessage("AssertJSON", path, cfg.Message)
	tb.Errorf(
		"testastic: assertion failed\n\n  %s\n%s",
		msg,
		formatJSONDiffInline(comparison.diagnostic(), cfg.diffOptions()),
	)

	return false
}

func formatAssertionMessage(assertType, file, customMsg string) string {
	if customMsg != "" {
		return assertType + " (" + file + "): " + customMsg
	}

	return assertType + " (" + file + ")"
}

// bytesFromCommonInput handles common input types ([]byte, string, io.Reader).
// Returns (bytes, handled, error). If handled is false, caller should handle the type.
func bytesFromCommonInput(v any) ([]byte, bool, error) {
	switch val := v.(type) {
	case []byte:
		return val, true, nil

	case string:
		return []byte(val), true, nil

	case io.Reader:
		if isNilReceiver(val) {
			return nil, true, fmt.Errorf("cannot read %T: %w", v, errNilReader)
		}

		data, err := io.ReadAll(val)
		if err != nil {
			return nil, true, fmt.Errorf("failed to read from io.Reader: %w", err)
		}

		return data, true, nil

	default:
		return nil, false, nil
	}
}

// bytesFromTextInput handles text input types ([]byte, string, io.Reader,
// fmt.Stringer, and defined string or []byte types).
func bytesFromTextInput(v any) ([]byte, bool, error) {
	if data, handled, err := bytesFromCommonInput(v); handled {
		return data, true, err
	}

	if stringer, ok := v.(fmt.Stringer); ok {
		if isNilReceiver(stringer) {
			return nil, true, fmt.Errorf("cannot stringify %T: %w", v, errNilStringer)
		}

		return []byte(stringer.String()), true, nil
	}

	if text, ok := definedTextInput(v); ok {
		return text.bytes(), true, nil
	}

	return nil, false, nil
}

// toBytes converts various input types to []byte of JSON.
func toBytes(v any) ([]byte, error) {
	if data, handled, err := bytesFromCommonInput(v); handled {
		return data, err
	}

	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal to JSON: %w", err)
	}

	return data, nil
}

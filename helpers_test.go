package testastic_test

import (
	"fmt"
	"os"
	"testing"
)

// mockT implements testing.TB for capturing test failures without stopping the test runner.
type mockT struct {
	testing.TB
	failed  bool // true if Errorf or Fatalf was called.
	fatal   bool // true only if Fatalf was called (configuration/setup error).
	message string
}

func (m *mockT) Helper() {}

func (m *mockT) Fatalf(format string, args ...any) {
	m.failed = true
	m.fatal = true
	m.message = fmt.Sprintf(format, args...)
}

func (m *mockT) Errorf(format string, args ...any) {
	m.failed = true
	m.message = fmt.Sprintf(format, args...)
}

func (m *mockT) Logf(format string, args ...any) {}

func assertNoPanic(t *testing.T, fn func()) {
	t.Helper()

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("expected function not to panic, recovered: %v", r)
		}
	}()

	fn()
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertProcessCoverage(t *testing.T) {
	t.Parallel()

	t.Run("empty dir produces no output", func(t *testing.T) {
		t.Parallel()

		// given: an empty coverage directory
		coverDir := t.TempDir()
		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: no output file is created and no error is returned
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		_, err = os.Stat(outputPath)
		if !os.IsNotExist(err) {
			t.Errorf("expected output file not to exist, stat err=%v", err)
		}
	})

	t.Run("creates output directory", func(t *testing.T) {
		t.Parallel()

		// given: an empty coverage directory and nested output path
		coverDir := t.TempDir()
		outputPath := filepath.Join(t.TempDir(), "nested", "dir", "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: no output directory is created because there is no coverage data
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		_, err = os.Stat(filepath.Dir(outputPath))
		if !os.IsNotExist(err) {
			t.Errorf("expected output dir not to exist, stat err=%v", err)
		}
	})
}

func TestCollectSubprocessCoverage(t *testing.T) {
	t.Run("returns nonzero when conversion fails after passing tests", func(t *testing.T) {
		// given: subprocess coverage collection with an invalid output path
		blockedDir := filepath.Join(t.TempDir(), "not-a-dir")

		writeErr := os.WriteFile(blockedDir, []byte("blocked"), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write blocking file: %v", writeErr)
		}

		outputPath := filepath.Join(blockedDir, "coverage.out")

		// when: tests pass but coverage conversion fails
		code := collectSubprocessCoverage(func() int {
			err := os.WriteFile(filepath.Join(getSharedCoverDir(), "covdata-entry"), []byte("coverage"), 0o600)
			if err != nil {
				t.Errorf("failed to write coverage entry: %v", err)
			}

			return 0
		}, outputPath)

		// then: coverage conversion failure fails the run
		if code != 1 {
			t.Errorf("got exit code %d, want 1", code)
		}
	})

	t.Run("rejects empty outputPath without running tests", func(t *testing.T) {
		// given: a run callback that should not execute when outputPath is empty
		ran := false

		// when: collecting coverage with an empty output path
		code := collectSubprocessCoverage(func() int {
			ran = true

			return 0
		}, "   ")

		// then: it returns exit code 1 without invoking run
		if code != 1 {
			t.Errorf("got exit code %d, want 1", code)
		}

		if ran {
			t.Error("expected run callback not to execute")
		}
	})

	t.Run("resets sharedCoverDir and removes temp dir on panic", func(t *testing.T) {
		// given: a run callback that records the shared coverage dir and panics
		var createdDir string

		// when: collectSubprocessCoverage runs and panics
		didPanic := false

		func() {
			defer func() {
				if recover() != nil {
					didPanic = true
				}
			}()

			collectSubprocessCoverage(func() int {
				createdDir = getSharedCoverDir()

				panic("boom")
			}, filepath.Join(t.TempDir(), "coverage.out"))
		}()

		// then: sharedCoverDir is cleared and the temporary directory is removed
		if !didPanic {
			t.Error("expected collectSubprocessCoverage to panic")
		}

		if got := getSharedCoverDir(); got != "" {
			t.Errorf("got sharedCoverDir %q, want empty", got)
		}

		if createdDir == "" {
			t.Fatal("expected non-empty createdDir")
		}

		_, statErr := os.Stat(createdDir)
		if !os.IsNotExist(statErr) {
			t.Errorf("expected temp dir %q to be removed, stat err=%v", createdDir, statErr)
		}
	})
}

func TestSetupCoverDir_sharedDir(t *testing.T) {
	t.Run("creates a per-run subdir under the shared dir", func(t *testing.T) {
		// given: a shared coverage directory is already configured
		dir := t.TempDir()

		old := getSharedCoverDir()

		setSharedCoverDir(dir)

		defer func() { setSharedCoverDir(old) }()

		// when: resolving the cover directory without an explicit override
		result := setupCoverDir(t, "")

		// then: the result is a fresh subdir inside the shared directory
		if result == dir {
			t.Errorf("expected fresh subdir, got shared dir %q", result)
		}

		prefix := dir + string(filepath.Separator)
		if !strings.HasPrefix(result, prefix) {
			t.Errorf("expected %q to have prefix %q", result, prefix)
		}

		info, err := os.Stat(result)
		if err != nil {
			t.Fatalf("os.Stat(%q) failed: %v", result, err)
		}

		if !info.IsDir() {
			t.Errorf("expected %q to be a directory", result)
		}
	})

	t.Run("each call returns a unique subdir to avoid covmeta races", func(t *testing.T) {
		// given: a shared coverage directory is already configured
		dir := t.TempDir()

		old := getSharedCoverDir()

		setSharedCoverDir(dir)

		defer func() { setSharedCoverDir(old) }()

		// when: setupCoverDir is invoked twice by concurrent runs
		first := setupCoverDir(t, "")
		second := setupCoverDir(t, "")

		// then: the two calls hand out distinct directories (no covmeta.<hash> race)
		if first == second {
			t.Errorf("expected distinct directories, both were %q", first)
		}
	})

	t.Run("explicit coverDir takes precedence over shared dir", func(t *testing.T) {
		// given: both a shared directory and an explicit directory are configured
		explicit := t.TempDir()

		old := getSharedCoverDir()

		setSharedCoverDir(t.TempDir())

		defer func() { setSharedCoverDir(old) }()

		// when: resolving the cover directory with an explicit override
		result := setupCoverDir(t, explicit)

		// then: the explicit directory wins
		if result != explicit {
			t.Errorf("got %q, want %q", result, explicit)
		}
	})

	t.Run("falls back to temp dir when shared dir is empty", func(t *testing.T) {
		// given: no shared or explicit coverage directory is configured
		old := getSharedCoverDir()

		setSharedCoverDir("")

		defer func() { setSharedCoverDir(old) }()

		// when: resolving the cover directory
		result := setupCoverDir(t, "")

		// then: a temp coverage directory is created
		if !strings.Contains(result, "coverage") {
			t.Errorf("expected %q to contain %q", result, "coverage")
		}

		if result == "" {
			t.Error("expected non-empty coverage dir")
		}
	})
}

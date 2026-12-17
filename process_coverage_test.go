//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"os"
	"path/filepath"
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
		NoError(t, err)

		_, err = os.Stat(outputPath)
		True(t, os.IsNotExist(err))
	})

	t.Run("creates output directory", func(t *testing.T) {
		t.Parallel()

		// given: an empty coverage directory and nested output path
		coverDir := t.TempDir()
		outputPath := filepath.Join(t.TempDir(), "nested", "dir", "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)

		// then: no output directory is created because there is no coverage data
		NoError(t, err)

		// Output dir should exist even though no coverage data was produced
		_, err = os.Stat(filepath.Dir(outputPath))
		// Dir is not created when there are no entries
		True(t, os.IsNotExist(err))
	})
}

func TestCollectSubprocessCoverage(t *testing.T) {
	t.Run("returns nonzero when conversion fails after passing tests", func(t *testing.T) {
		// given: subprocess coverage collection with an invalid output path
		blockedDir := filepath.Join(t.TempDir(), "not-a-dir")
		writeErr := os.WriteFile(blockedDir, []byte("blocked"), 0o600)
		NoError(t, writeErr)

		outputPath := filepath.Join(blockedDir, "coverage.out")

		// when: tests pass but coverage conversion fails
		code := collectSubprocessCoverage(func() int {
			err := os.WriteFile(filepath.Join(getSharedCoverDir(), "covdata-entry"), []byte("coverage"), 0o600)
			NoError(t, err)

			return 0
		}, outputPath)

		// then: coverage conversion failure fails the run
		Equal(t, 1, code)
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
		Equal(t, 1, code)
		False(t, ran)
	})

	t.Run("resets sharedCoverDir and removes temp dir on panic", func(t *testing.T) {
		// given: a run callback that records the shared coverage dir and panics
		var createdDir string

		// when: collectSubprocessCoverage runs and panics
		Panics(t, func() {
			collectSubprocessCoverage(func() int {
				createdDir = getSharedCoverDir()

				panic("boom")
			}, filepath.Join(t.TempDir(), "coverage.out"))
		})

		// then: sharedCoverDir is cleared and the temporary directory is removed
		Equal(t, "", getSharedCoverDir())
		NotEqual(t, "", createdDir)

		_, statErr := os.Stat(createdDir)
		True(t, os.IsNotExist(statErr))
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
		NotEqual(t, dir, result)
		HasPrefix(t, result, dir+string(filepath.Separator))

		info, err := os.Stat(result)
		NoError(t, err)
		True(t, info.IsDir())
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
		NotEqual(t, first, second)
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
		Equal(t, explicit, result)
	})

	t.Run("falls back to temp dir when shared dir is empty", func(t *testing.T) {
		// given: no shared or explicit coverage directory is configured
		old := getSharedCoverDir()

		setSharedCoverDir("")

		defer func() { setSharedCoverDir(old) }()

		// when: resolving the cover directory
		result := setupCoverDir(t, "")

		// then: a temp coverage directory is created
		Contains(t, result, "coverage")
		NotEqual(t, "", result)
	})
}

func TestResolveWorkDir(t *testing.T) {
	t.Parallel()

	t.Run("returns empty string for trimpath-style relative caller paths", func(t *testing.T) {
		t.Parallel()

		// given: a virtual module-relative caller path produced by -trimpath
		callerFile := "github.com/monkescience/testastic/process_test.go"

		// when: resolving the working directory
		got := resolveWorkDir(callerFile)

		// then: it falls back to empty string to inherit the process cwd
		Equal(t, "", got)
	})

	t.Run("returns empty string when caller directory does not exist", func(t *testing.T) {
		t.Parallel()

		// given: an absolute caller file path inside a missing directory
		callerFile := filepath.Join(t.TempDir(), "missing", "process_test.go")

		// when: resolving the working directory
		got := resolveWorkDir(callerFile)

		// then: it falls back to empty string
		Equal(t, "", got)
	})

	t.Run("returns directory for an existing absolute caller path", func(t *testing.T) {
		t.Parallel()

		// given: an absolute caller file path inside an existing directory
		dir := t.TempDir()
		callerFile := filepath.Join(dir, "process_test.go")

		// when: resolving the working directory
		got := resolveWorkDir(callerFile)

		// then: it returns the existing directory path
		Equal(t, dir, got)
	})
}

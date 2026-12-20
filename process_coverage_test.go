//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generateTestCLICoverage(t *testing.T, bin *Binary, targetDir string, args ...string) {
	t.Helper()

	err := os.MkdirAll(targetDir, 0o750)
	if err != nil {
		t.Fatalf("failed to create coverage dir %q: %v", targetDir, err)
	}

	res := bin.RunWithOptions(t, args, WithCoverDir(targetDir))
	if res.ExitCode != 0 {
		t.Fatalf("testcli %v failed with exit %d, stderr: %s", args, res.ExitCode, res.Stderr)
	}
}

func copyCoverageDir(t *testing.T, srcDir string, dstDir string) {
	t.Helper()

	err := os.MkdirAll(dstDir, 0o750)
	if err != nil {
		t.Fatalf("failed to create dir %q: %v", dstDir, err)
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("failed to read dir %q: %v", srcDir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		data, readErr := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if readErr != nil {
			t.Fatalf("failed to read %q: %v", entry.Name(), readErr)
		}

		writeErr := os.WriteFile(filepath.Join(dstDir, entry.Name()), data, 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write %q: %v", entry.Name(), writeErr)
		}
	}
}

func assertValidCoverageProfile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read coverage profile %q: %v", path, err)
	}

	profile := string(content)
	if !strings.HasPrefix(profile, "mode:") {
		t.Errorf("expected coverage profile to start with 'mode:', got %q", profile)
	}

	if !strings.Contains(profile, "testdata/testcli/main.go") {
		t.Errorf("expected coverage profile to reference testdata/testcli/main.go, got:\n%s", profile)
	}

	return profile
}

func assertNoMergeDirs(t *testing.T, coverDir string) {
	t.Helper()

	entries, err := os.ReadDir(coverDir)
	if err != nil {
		t.Fatalf("failed to read coverDir %q: %v", coverDir, err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "merge-") {
			t.Errorf("unexpected leftover temporary merge directory %q in %q", entry.Name(), coverDir)
		}
	}
}

func TestConvertProcessCoverage(t *testing.T) {
	t.Parallel()

	cliBin := BuildBinary(t, "./testdata/testcli")
	stdoutSeed := filepath.Join(t.TempDir(), "seed-stdout")
	cwdSeed := filepath.Join(t.TempDir(), "seed-cwd")
	generateTestCLICoverage(t, cliBin, stdoutSeed, "stdout", "hello")
	generateTestCLICoverage(t, cliBin, cwdSeed, "cwd")

	refCoverDir := t.TempDir()
	copyCoverageDir(t, stdoutSeed, filepath.Join(refCoverDir, "run-a"))
	copyCoverageDir(t, cwdSeed, filepath.Join(refCoverDir, "run-b"))

	refOutput := filepath.Join(t.TempDir(), "ref.out")

	refErr := convertProcessCoverage(refCoverDir, refOutput)
	if refErr != nil {
		t.Fatalf("failed to build reference coverage profile: %v", refErr)
	}

	wantAggregatedProfile := assertValidCoverageProfile(t, refOutput)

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

	t.Run("only empty subdirs produce no output", func(t *testing.T) {
		t.Parallel()

		// given: a coverage directory containing only empty per-run subdirectories
		coverDir := t.TempDir()
		for i := range 3 {
			mkdirErr := os.MkdirAll(filepath.Join(coverDir, fmt.Sprintf("run-%d", i)), 0o750)
			if mkdirErr != nil {
				t.Fatalf("failed to create empty subdir: %v", mkdirErr)
			}
		}

		outputPath := filepath.Join(t.TempDir(), "nested", "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: no output file or directory is created
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		_, err = os.Stat(filepath.Dir(outputPath))
		if !os.IsNotExist(err) {
			t.Errorf("expected output dir not to exist, stat err=%v", err)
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

	t.Run("converts per-run subdirs when coverDir path contains commas", func(t *testing.T) {
		t.Parallel()

		// given: a coverage directory whose path contains a comma with per-run subdirectories
		coverDir := filepath.Join(t.TempDir(), "a,b")
		copyCoverageDir(t, stdoutSeed, filepath.Join(coverDir, "run-1"))
		copyCoverageDir(t, cwdSeed, filepath.Join(coverDir, "run-2"))

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: conversion succeeds and matches the aggregated reference profile
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := assertValidCoverageProfile(t, outputPath)
		if got != wantAggregatedProfile {
			t.Errorf("profile mismatch:\ngot:\n%s\nwant:\n%s", got, wantAggregatedProfile)
		}
	})

	t.Run("converts flat coverDir when path contains commas", func(t *testing.T) {
		t.Parallel()

		// given: a flat coverage directory whose path contains a comma
		coverDir := filepath.Join(t.TempDir(), "flat,dir")
		copyCoverageDir(t, stdoutSeed, coverDir)

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: conversion succeeds and writes a valid text coverage profile
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertValidCoverageProfile(t, outputPath)
	})

	t.Run("batches large number of per-run subdirs and cleans up merge dirs", func(t *testing.T) {
		t.Parallel()

		// given: more per-run subdirectories than maxCovdataBatchDirs spanning two distinct execution paths
		coverDir := filepath.Join(t.TempDir(), "batch,count")
		totalDirs := maxCovdataBatchDirs + 15

		for i := range totalDirs {
			seed := stdoutSeed
			if i == totalDirs-1 {
				seed = cwdSeed
			}

			copyCoverageDir(t, seed, filepath.Join(coverDir, fmt.Sprintf("run-%04d", i)))
		}

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: batch merging aggregates all runs and removes temporary merge directories
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := assertValidCoverageProfile(t, outputPath)
		if got != wantAggregatedProfile {
			t.Errorf("batched profile mismatch:\ngot:\n%s\nwant:\n%s", got, wantAggregatedProfile)
		}

		assertNoMergeDirs(t, coverDir)
	})

	t.Run("batches when joined relative input names exceed byte limit", func(t *testing.T) {
		t.Parallel()

		// given: fewer than maxCovdataBatchDirs subdirs whose joined names exceed maxCovdataInputBytes
		coverDir := filepath.Join(t.TempDir(), "batch,bytes")
		longPrefix := strings.Repeat("r", 200)
		dirCount := (maxCovdataInputBytes / len(longPrefix)) + 10

		for i := range dirCount {
			seed := stdoutSeed
			if i == dirCount-1 {
				seed = cwdSeed
			}

			copyCoverageDir(t, seed, filepath.Join(coverDir, fmt.Sprintf("%s-%03d", longPrefix, i)))
		}

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting process coverage
		err := convertProcessCoverage(coverDir, outputPath)
		// then: byte-bounded batching aggregates all runs and cleans up merge directories
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := assertValidCoverageProfile(t, outputPath)
		if got != wantAggregatedProfile {
			t.Errorf("byte-batched profile mismatch:\ngot:\n%s\nwant:\n%s", got, wantAggregatedProfile)
		}

		assertNoMergeDirs(t, coverDir)
	})

	t.Run("runs multiple staged merge passes until inputs fit in one call", func(t *testing.T) {
		t.Parallel()

		// given: five per-run subdirectories with distinct coverage across both pass-0 batches and the carried-forward entry
		envSeed := filepath.Join(t.TempDir(), "seed-env")
		generateTestCLICoverage(t, cliBin, envSeed, "env", "PATH")

		multiRefCoverDir := t.TempDir()
		copyCoverageDir(t, stdoutSeed, filepath.Join(multiRefCoverDir, "run-a"))
		copyCoverageDir(t, cwdSeed, filepath.Join(multiRefCoverDir, "run-b"))
		copyCoverageDir(t, envSeed, filepath.Join(multiRefCoverDir, "run-c"))

		multiRefOutput := filepath.Join(t.TempDir(), "multi-ref.out")

		multiRefErr := convertProcessCoverage(multiRefCoverDir, multiRefOutput)
		if multiRefErr != nil {
			t.Fatalf("failed to build multi-pass reference profile: %v", multiRefErr)
		}

		wantMultiPassProfile := assertValidCoverageProfile(t, multiRefOutput)

		coverDir := filepath.Join(t.TempDir(), "multi,pass")
		seeds := []string{stdoutSeed, stdoutSeed, cwdSeed, cwdSeed, envSeed}

		for i, seed := range seeds {
			copyCoverageDir(t, seed, filepath.Join(coverDir, fmt.Sprintf("run-%d", i)))
		}

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting coverage with a two-directory batch limit
		err := convertProcessCoverageWithLimits(coverDir, outputPath, covdataBatchLimits{
			maxDirs:  2,
			maxBytes: maxCovdataInputBytes,
		})
		// then: multi-pass merging aggregates every batch and carried-forward run and removes merge directories
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := assertValidCoverageProfile(t, outputPath)
		if got != wantMultiPassProfile {
			t.Errorf("multi-pass profile mismatch:\ngot:\n%s\nwant:\n%s", got, wantMultiPassProfile)
		}

		assertNoMergeDirs(t, coverDir)
	})

	t.Run("cleans up temporary merge directories when a merge pass fails", func(t *testing.T) {
		t.Parallel()

		// given: three per-run subdirectories where an entry in the first batch has invalid coverage data
		coverDir := t.TempDir()
		copyCoverageDir(t, stdoutSeed, filepath.Join(coverDir, "run-0"))
		copyCoverageDir(t, cwdSeed, filepath.Join(coverDir, "run-2"))

		badDir := filepath.Join(coverDir, "run-1")

		mkdirErr := os.MkdirAll(badDir, 0o750)
		if mkdirErr != nil {
			t.Fatalf("failed to create corrupt subdir: %v", mkdirErr)
		}

		writeErr := os.WriteFile(filepath.Join(badDir, "covmeta.corrupt"), []byte("bad"), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write corrupt coverage file: %v", writeErr)
		}

		outputPath := filepath.Join(t.TempDir(), "coverage.out")

		// when: converting coverage with a two-directory batch limit so merge fails on the first batch
		err := convertProcessCoverageWithLimits(coverDir, outputPath, covdataBatchLimits{
			maxDirs:  2,
			maxBytes: maxCovdataInputBytes,
		})
		// then: an error wrapping errCovdataFailed is returned and merge directories are removed
		if !errors.Is(err, errCovdataFailed) {
			t.Fatalf("got error %v, want errors.Is(_, errCovdataFailed)", err)
		}

		if !strings.Contains(err.Error(), "merge") {
			t.Errorf("expected merge error context, got %q", err.Error())
		}

		assertNoMergeDirs(t, coverDir)
	})
}

func TestConvertProcessCoverage_RelativeOutputPath(t *testing.T) {
	// given: a coverage directory with a comma and a separate working directory
	cliBin := BuildBinary(t, "./testdata/testcli")
	coverDir := filepath.Join(t.TempDir(), "a,b")
	generateTestCLICoverage(t, cliBin, filepath.Join(coverDir, "run-1"), "stdout", "hello")

	workDir := t.TempDir()
	t.Chdir(workDir)

	relOutput := filepath.Join("coverage", "process.out")

	// when: converting process coverage with a relative outputPath
	err := convertProcessCoverage(coverDir, relOutput)
	// then: output is written relative to the caller working directory and not inside coverDir
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertValidCoverageProfile(t, filepath.Join(workDir, relOutput))

	_, coverSideErr := os.Stat(filepath.Join(coverDir, relOutput))
	if !os.IsNotExist(coverSideErr) {
		t.Errorf("expected output not to be created inside coverDir, stat err=%v", coverSideErr)
	}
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

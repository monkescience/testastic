package testastic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// sharedCoverDir is the package-level shared coverage directory, set by
// [CollectSubprocessCoverage]. When set, all subprocesses started without
// [WithCoverDir] write their coverage data here instead of a per-test
// temp directory. Guarded by sharedCoverDirMu instead of relying solely on
// the TestMain single-threaded convention.
var (
	sharedCoverDirMu sync.RWMutex
	sharedCoverDir   string
)

func setSharedCoverDir(dir string) {
	sharedCoverDirMu.Lock()
	sharedCoverDir = dir
	sharedCoverDirMu.Unlock()
}

func getSharedCoverDir() string {
	sharedCoverDirMu.RLock()
	defer sharedCoverDirMu.RUnlock()

	return sharedCoverDir
}

// errCovdataFailed is returned when `go tool covdata textfmt` fails.
var errCovdataFailed = errors.New("go tool covdata textfmt failed")

// CollectSubprocessCoverage runs all tests via m.Run and collects coverage data
// from subprocesses started with [Binary.Run], [Binary.RunWithOptions], or
// [Binary.Start] into a single text profile at outputPath.
//
// The text profile uses Go's standard coverage format, compatible with
// `go tool cover`, codecov, coveralls, and other coverage tools.
//
// Call this from TestMain:
//
//	func TestMain(m *testing.M) {
//	    bin := testastic.BuildBinaryMain(m, "./cmd/api")
//	    code := testastic.CollectSubprocessCoverage(m, "coverage/process.out")
//	    bin.Cleanup()
//	    os.Exit(code)
//	}
//
// Package-level cleanup that must run before process exit should happen after
// CollectSubprocessCoverage returns and before calling [os.Exit].
//
// Without CollectSubprocessCoverage, coverage data is written to per-test temp
// directories and cleaned up automatically. Processes that use [WithCoverDir]
// are not affected. Their coverage data goes to the specified directory.
func CollectSubprocessCoverage(m *testing.M, outputPath string) int {
	if m == nil {
		fmt.Fprintf(os.Stderr, "testastic: CollectSubprocessCoverage requires a non-nil *testing.M\n")

		return 1
	}

	return collectSubprocessCoverage(m.Run, outputPath)
}

func collectSubprocessCoverage(run func() int, outputPath string) int {
	if strings.TrimSpace(outputPath) == "" {
		fmt.Fprintf(os.Stderr, "testastic: CollectSubprocessCoverage requires a non-empty outputPath\n")

		return 1
	}

	dir, err := os.MkdirTemp("", "testastic-coverage-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "testastic: failed to create shared coverage directory: %v\n", err)

		return 1
	}

	defer func() {
		setSharedCoverDir("")

		_ = os.RemoveAll(dir)
	}()

	setSharedCoverDir(dir)

	code := run()

	err = convertProcessCoverage(dir, outputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "testastic: %v\n", err)

		if code == 0 {
			code = 1
		}
	}

	return code
}

// convertProcessCoverage converts binary coverage data under coverDir to a
// text profile at outputPath using `go tool covdata textfmt`. coverDir may
// hold coverage files directly or one subdir per subprocess run, both
// layouts are aggregated.
func convertProcessCoverage(coverDir string, outputPath string) error {
	inputDirs, err := collectCoverInputDirs(coverDir)
	if err != nil {
		return err
	}

	if len(inputDirs) == 0 {
		return nil
	}

	const dirPerm = 0o750

	err = os.MkdirAll(filepath.Dir(outputPath), dirPerm)
	if err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	const covdataTimeout = 30 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), covdataTimeout)
	defer cancel()

	//nolint:gosec // paths from test config
	cmd := exec.CommandContext(ctx,
		"go", "tool", "covdata", "textfmt",
		"-i="+strings.Join(inputDirs, ","), "-o="+outputPath,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("convert coverage data, output %q: %w", output, errCovdataFailed)
	}

	return nil
}

// collectCoverInputDirs returns the input directories for `go tool covdata`.
// Per-run subdirs each count as one input, a flat coverDir with files counts
// as a single input.
func collectCoverInputDirs(coverDir string) ([]string, error) {
	entries, err := os.ReadDir(coverDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read coverage directory: %w", err)
	}

	var (
		subdirs   []string
		hasFiles  bool
		hasSubdir bool
	)

	for _, entry := range entries {
		if entry.IsDir() {
			hasSubdir = true

			subdirs = append(subdirs, filepath.Join(coverDir, entry.Name()))

			continue
		}

		hasFiles = true
	}

	if hasSubdir && !hasFiles {
		nonEmpty := subdirs[:0]

		for _, dir := range subdirs {
			subEntries, readErr := os.ReadDir(dir)
			if readErr != nil {
				return nil, fmt.Errorf("failed to read coverage subdir: %w", readErr)
			}

			if len(subEntries) > 0 {
				nonEmpty = append(nonEmpty, dir)
			}
		}

		return nonEmpty, nil
	}

	if hasFiles {
		return []string{coverDir}, nil
	}

	return nil, nil
}

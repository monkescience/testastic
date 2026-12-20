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

type covdataBatchLimits struct {
	maxDirs  int
	maxBytes int
}

const (
	covdataDirPerm       = 0o750
	covdataTimeout       = 30 * time.Second
	maxCovdataBatchDirs  = 128
	maxCovdataInputBytes = 8 * 1024
)

// sharedCoverDir is the package-level shared coverage directory, set by
// [CollectSubprocessCoverage]. When set, all subprocesses started without
// [WithCoverDir] write their coverage data here instead of a per-test
// temp directory. Guarded by sharedCoverDirMu instead of relying solely on
// the TestMain single-threaded convention.
var (
	sharedCoverDirMu sync.RWMutex
	sharedCoverDir   string

	// errCovdataFailed is returned when `go tool covdata` fails.
	errCovdataFailed = errors.New("go tool covdata failed")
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
	return convertProcessCoverageWithLimits(coverDir, outputPath, covdataBatchLimits{
		maxDirs:  maxCovdataBatchDirs,
		maxBytes: maxCovdataInputBytes,
	})
}

func convertProcessCoverageWithLimits(coverDir string, outputPath string, limits covdataBatchLimits) error {
	inputDirs, err := collectCoverInputDirs(coverDir)
	if err != nil {
		return err
	}

	if len(inputDirs) == 0 {
		return nil
	}

	absOutputPath, err := filepath.Abs(outputPath)
	if err != nil {
		return fmt.Errorf("failed to resolve output path: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(absOutputPath), covdataDirPerm)
	if err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	if !fitsInSingleBatch(inputDirs, limits) {
		var cleanup func()

		inputDirs, cleanup, err = mergeCoverInputDirs(coverDir, inputDirs, limits)
		if err != nil {
			return err
		}

		defer cleanup()
	}

	return runCovdata(coverDir, "textfmt", "-i="+strings.Join(inputDirs, ","), "-o="+absOutputPath)
}

func mergeCoverInputDirs(
	coverDir string,
	inputDirs []string,
	limits covdataBatchLimits,
) ([]string, func(), error) {
	mergeRootAbs, err := os.MkdirTemp(coverDir, "merge-*")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create merge temp directory: %w", err)
	}

	cleanup := func() {
		_ = os.RemoveAll(mergeRootAbs)
	}

	mergeRootRel := filepath.Base(mergeRootAbs)
	current := inputDirs

	for pass := 0; !fitsInSingleBatch(current, limits); pass++ {
		next, progressed, mergeErr := runCoverMergePass(coverDir, mergeRootRel, pass, current, limits)
		if mergeErr != nil {
			cleanup()

			return nil, nil, mergeErr
		}

		if !progressed {
			break
		}

		current = next
	}

	return current, cleanup, nil
}

func runCoverMergePass(
	coverDir string,
	mergeRootRel string,
	pass int,
	inputDirs []string,
	limits covdataBatchLimits,
) ([]string, bool, error) {
	batches := partitionCoverBatches(inputDirs, limits)
	next := make([]string, 0, len(batches))
	mergedAny := false

	for i, batch := range batches {
		if len(batch) == 1 {
			next = append(next, batch[0])

			continue
		}

		batchRel := filepath.Join(mergeRootRel, fmt.Sprintf("p%d-b%d", pass, i))

		err := os.Mkdir(filepath.Join(coverDir, batchRel), covdataDirPerm)
		if err != nil {
			return nil, false, fmt.Errorf("failed to create merge batch directory: %w", err)
		}

		err = runCovdata(coverDir, "merge", "-i="+strings.Join(batch, ","), "-o="+batchRel)
		if err != nil {
			return nil, false, err
		}

		mergedAny = true

		next = append(next, batchRel)
	}

	return next, mergedAny, nil
}

func fitsInSingleBatch(dirs []string, limits covdataBatchLimits) bool {
	if len(dirs) <= 1 {
		return true
	}

	if len(dirs) > limits.maxDirs {
		return false
	}

	return joinedInputBytes(dirs) <= limits.maxBytes
}

func joinedInputBytes(dirs []string) int {
	if len(dirs) == 0 {
		return 0
	}

	total := len(dirs) - 1
	for _, dir := range dirs {
		total += len(dir)
	}

	return total
}

func partitionCoverBatches(dirs []string, limits covdataBatchLimits) [][]string {
	var (
		batches    [][]string
		batch      []string
		batchBytes int
	)

	for _, dir := range dirs {
		if len(batch) == 0 {
			batch = []string{dir}
			batchBytes = len(dir)

			continue
		}

		nextBytes := batchBytes + 1 + len(dir)
		if len(batch) >= limits.maxDirs || nextBytes > limits.maxBytes {
			batches = append(batches, batch)
			batch = []string{dir}
			batchBytes = len(dir)

			continue
		}

		batch = append(batch, dir)
		batchBytes = nextBytes
	}

	if len(batch) > 0 {
		batches = append(batches, batch)
	}

	return batches
}

func runCovdata(coverDir string, subcmd string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), covdataTimeout)
	defer cancel()

	baseArgs := []string{"tool", "covdata", subcmd}
	cmdArgs := make([]string, 0, len(baseArgs)+len(args))
	cmdArgs = append(cmdArgs, baseArgs...)
	cmdArgs = append(cmdArgs, args...)

	//nolint:gosec // args are constructed from internal coverage paths
	cmd := exec.CommandContext(ctx, "go", cmdArgs...)
	cmd.Dir = coverDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("convert coverage data (%s), output %q: %w", subcmd, output, errCovdataFailed)
	}

	return nil
}

// collectCoverInputDirs returns relative input directories under coverDir for
// `go tool covdata` invoked with cmd.Dir set to coverDir. Per-run subdirs each
// count as one relative entry, and a flat coverDir with files returns ".".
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

			subdirs = append(subdirs, entry.Name())

			continue
		}

		hasFiles = true
	}

	if hasSubdir && !hasFiles {
		nonEmpty := subdirs[:0]

		for _, name := range subdirs {
			subEntries, readErr := os.ReadDir(filepath.Join(coverDir, name))
			if readErr != nil {
				return nil, fmt.Errorf("failed to read coverage subdir: %w", readErr)
			}

			if len(subEntries) > 0 {
				nonEmpty = append(nonEmpty, name)
			}
		}

		return nonEmpty, nil
	}

	if hasFiles {
		return []string{"."}, nil
	}

	return nil, nil
}

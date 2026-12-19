package binaryharness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/monkescience/testastic"
)

var harnessBinary *testastic.Binary

func TestMain(m *testing.M) {
	if importPath, ok := os.LookupEnv("TESTASTIC_HARNESS_BUILD_IMPORT_PATH"); ok {
		var buildOpts []testastic.BuildOption

		if rawArgs := os.Getenv("TESTASTIC_HARNESS_BUILD_ARGS"); rawArgs != "" {
			buildOpts = append(buildOpts, testastic.WithBuildArgs(strings.Split(rawArgs, "\n")...))
		}

		testastic.BuildBinaryMain(m, importPath, buildOpts...)
		os.Exit(0)
	}

	harnessBinary = testastic.BuildBinaryMain(m, "../testcli")

	outputPath := os.Getenv("TESTASTIC_PROCESS_COVERAGE_OUT")
	if outputPath == "" {
		outputPath = filepath.Join(os.TempDir(), "testastic-binary-coverage.out")
	}

	code := testastic.CollectSubprocessCoverage(m, outputPath)
	harnessBinary.Cleanup()
	os.Exit(code)
}

func TestHarnessCollectsBinaryCoverage(t *testing.T) {
	// given: a binary built in TestMain and a shared coverage collector

	// when: exercising the CLI fixture during the test run
	result := harnessBinary.Run(t, "stdout", "coverage")

	// then: the command succeeds
	if result.ExitCode != 0 {
		t.Errorf("got exit code %d, want 0", result.ExitCode)
	}

	if result.Stdout != "coverage" {
		t.Errorf("got stdout %q, want %q", result.Stdout, "coverage")
	}
}

func TestHarnessWithCoverDirBypassesSharedCollector(t *testing.T) {
	// given: a custom coverage directory for an individual run
	customDir := os.Getenv("TESTASTIC_CUSTOM_COVER_DIR")
	if customDir == "" {
		customDir = filepath.Join(t.TempDir(), "custom-cov")
	}

	// when: running the CLI fixture with an explicit WithCoverDir override
	result := harnessBinary.RunWithOptions(t, []string{"stdout", "isolated"},
		testastic.WithCoverDir(customDir),
	)

	// then: the run succeeds and reports the explicit coverage directory
	if result.ExitCode != 0 {
		t.Errorf("got exit code %d, want 0", result.ExitCode)
	}

	if result.Stdout != "isolated" {
		t.Errorf("got stdout %q, want %q", result.Stdout, "isolated")
	}

	if result.Stderr != "" {
		t.Errorf("expected empty stderr, got %q", result.Stderr)
	}

	if result.CoverDir != customDir {
		t.Errorf("got CoverDir %q, want %q", result.CoverDir, customDir)
	}
}

func TestHarnessWithCoverDirRoutesOnlyOverrideRun(t *testing.T) {
	// given: a custom coverage directory for one run alongside a default shared run
	customDir := os.Getenv("TESTASTIC_CUSTOM_COVER_DIR")
	if customDir == "" {
		customDir = filepath.Join(t.TempDir(), "custom-cov")
	}

	// when: executing one run with WithCoverDir and one run with default coverage
	overrideResult := harnessBinary.RunWithOptions(t, []string{"cwd"},
		testastic.WithCoverDir(customDir),
	)
	sharedResult := harnessBinary.Run(t, "stdout", "shared")

	// then: the override run reports the custom directory while the default run uses a separate directory
	if overrideResult.ExitCode != 0 {
		t.Errorf("got overrideResult exit code %d, want 0", overrideResult.ExitCode)
	}

	if overrideResult.Stderr != "" {
		t.Errorf("expected empty overrideResult stderr, got %q", overrideResult.Stderr)
	}

	if overrideResult.CoverDir != customDir {
		t.Errorf("got overrideResult.CoverDir %q, want %q", overrideResult.CoverDir, customDir)
	}

	if sharedResult.ExitCode != 0 {
		t.Errorf("got sharedResult exit code %d, want 0", sharedResult.ExitCode)
	}

	if sharedResult.Stdout != "shared" {
		t.Errorf("got sharedResult stdout %q, want %q", sharedResult.Stdout, "shared")
	}

	if sharedResult.CoverDir == "" {
		t.Error("expected non-empty sharedResult.CoverDir")
	}

	if sharedResult.CoverDir == customDir {
		t.Errorf("expected sharedResult.CoverDir %q to differ from customDir", sharedResult.CoverDir)
	}
}

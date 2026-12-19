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
	testastic.Equal(t, 0, result.ExitCode)
	testastic.Equal(t, "coverage", result.Stdout)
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
	testastic.Equal(t, 0, result.ExitCode)
	testastic.Equal(t, "isolated", result.Stdout)
	testastic.Equal(t, "", result.Stderr)
	testastic.Equal(t, customDir, result.CoverDir)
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
	testastic.Equal(t, 0, overrideResult.ExitCode)
	testastic.Equal(t, "", overrideResult.Stderr)
	testastic.Equal(t, customDir, overrideResult.CoverDir)
	testastic.Equal(t, 0, sharedResult.ExitCode)
	testastic.Equal(t, "shared", sharedResult.Stdout)
	testastic.NotEqual(t, "", sharedResult.CoverDir)
	testastic.NotEqual(t, customDir, sharedResult.CoverDir)
}

package testastic_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/monkescience/testastic"
	"github.com/monkescience/testastic/testdata/buildhelper"
)

func TestBuildBinary(t *testing.T) {
	t.Run("builds a reusable binary during a regular test", func(t *testing.T) {
		// given: a CLI fixture import path
		binary := testastic.BuildBinary(t, "./testdata/testcli")

		// when: running the built binary
		result := binary.Run(t, "stdout", "built in test")

		// then: the reusable binary executes successfully
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "built in test", result.Stdout)
	})

	t.Run("honors t.Chdir when WithWorkDir is omitted", func(t *testing.T) {
		// given: the test changes its working directory to testdata
		expectedDir, err := filepath.Abs("testdata")
		testastic.RequireNoError(t, err)

		expectedInfo, err := os.Stat(expectedDir)
		testastic.RequireNoError(t, err)

		t.Chdir("testdata")

		// when: building and running a CLI fixture using a relative import path
		binary := testastic.BuildBinary(t, "./testcli")
		result := binary.Run(t, "cwd")

		// then: build resolves from the active working directory and run inherits it
		testastic.Equal(t, 0, result.ExitCode)

		actualInfo, err := os.Stat(result.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(expectedInfo, actualInfo))
	})

	t.Run("resolves relative import paths via wrapper helper in another package", func(t *testing.T) {
		// given: a helper package wrapping BuildBinary in a subdirectory
		repoRoot, err := os.Getwd()
		testastic.RequireNoError(t, err)

		repoRootInfo, err := os.Stat(repoRoot)
		testastic.RequireNoError(t, err)

		// when: building and running a CLI fixture through the helper package
		binary := buildhelper.Build(t, "./testdata/testcli")
		result := binary.Run(t, "cwd")

		// then: the build and default run use the test package working directory
		testastic.Equal(t, 0, result.ExitCode)

		actualInfo, err := os.Stat(result.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(repoRootInfo, actualInfo))
	})

	t.Run("overrides build and run work dir with explicit WithWorkDir", func(t *testing.T) {
		// given: a custom build directory containing the fixture and a separate run directory
		buildDir := filepath.Join(".", "testdata")
		buildDirInfo, err := os.Stat(buildDir)
		testastic.RequireNoError(t, err)

		runDir := t.TempDir()
		runDirInfo, err := os.Stat(runDir)
		testastic.RequireNoError(t, err)

		// when: building with WithWorkDir and running both without and with per-run WithWorkDir
		binary := buildhelper.Build(t, "./testcli", testastic.WithWorkDir(buildDir))
		buildResult := binary.Run(t, "cwd")
		runResult := binary.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(runDir))

		// then: the build work dir is used by default and explicit per-run WithWorkDir overrides it
		testastic.Equal(t, 0, buildResult.ExitCode)
		testastic.Equal(t, 0, runResult.ExitCode)

		buildActualInfo, err := os.Stat(buildResult.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(buildDirInfo, buildActualInfo))

		runActualInfo, err := os.Stat(runResult.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(runDirInfo, runActualInfo))
	})
}

func TestBuildBinary_validation(t *testing.T) {
	t.Parallel()

	t.Run("rejects leading-dash import path without invoking go build", func(t *testing.T) {
		t.Parallel()

		// given: a non-exiting test double and a flag-like import path
		mt := newBuildValidationMockT(t)

		// when: calling BuildBinary with an import path starting with '-'
		binary := testastic.BuildBinary(mt, "-o")

		// then: BuildBinary fails fatally, returns nil, and does not create a temp dir or invoke go build
		testastic.True(t, mt.fatal)
		testastic.Nil(t, binary)
		testastic.Equal(t, 0, mt.tempDirCalls)
		testastic.Contains(t, mt.message, "importPath must not start with '-'")
	})

	t.Run("rejects conflicting build args without invoking go build", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name string
			args func(outPath string) []string
		}{
			{
				name: "separate -o flag",
				args: func(outPath string) []string { return []string{"-o", outPath} },
			},
			{
				name: "inline -o flag",
				args: func(outPath string) []string { return []string{"-o=" + outPath} },
			},
			{
				name: "double-dash -o flag",
				args: func(outPath string) []string { return []string{"--o", outPath} },
			},
			{
				name: "double-dash inline -o flag",
				args: func(outPath string) []string { return []string{"--o=" + outPath} },
			},
			{
				name: "single-dash -cover=false",
				args: func(string) []string { return []string{"-cover=false"} },
			},
			{
				name: "double-dash --cover=false",
				args: func(string) []string { return []string{"--cover=false"} },
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a non-exiting test double, isolated output path, and disallowed build args
				mt := newBuildValidationMockT(t)
				outPath := filepath.Join(t.TempDir(), "hijacked-binary")

				// when: calling BuildBinary with conflicting WithBuildArgs
				binary := testastic.BuildBinary(mt, "./testdata/testcli", testastic.WithBuildArgs(tc.args(outPath)...))

				// then: BuildBinary fails fatally, returns nil, and never invokes go build
				testastic.True(t, mt.fatal)
				testastic.Nil(t, binary)
				testastic.Equal(t, 0, mt.tempDirCalls)
				testastic.Contains(t, mt.message, "must not override managed -o or -cover flags")

				_, statErr := os.Stat(outPath)
				testastic.True(t, os.IsNotExist(statErr))
			})
		}
	})

	t.Run("allows legitimate build flags", func(t *testing.T) {
		t.Parallel()

		// given: valid go build flags including covermode, coverpkg, and ldflags value starting with '-'

		// when: building the test CLI binary with legitimate build args
		binary := testastic.BuildBinary(t, "./testdata/testcli",
			testastic.WithBuildArgs("-tags", "integration"),
			testastic.WithBuildArgs("-ldflags", "-X main.ignored=ok"),
			testastic.WithBuildArgs("-coverpkg=./...", "-covermode=atomic", "-trimpath"),
		)

		// then: the binary builds and runs successfully
		result := binary.Run(t, "stdout", "valid-flags")
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "valid-flags", result.Stdout)
	})
}

func TestBuildBinaryMain_validation(t *testing.T) {
	t.Parallel()

	harnessBin := filepath.Join(t.TempDir(), "binaryharness.test")
	if runtime.GOOS == "windows" {
		harnessBin += ".exe"
	}

	compileCmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", harnessBin, "./testdata/binaryharness")

	compileOutput, err := compileCmd.CombinedOutput()
	testastic.RequireNoError(t, err, testastic.WithMessagef("compile binaryharness failed: %s", compileOutput))

	tests := []struct {
		name        string
		importPath  string
		buildArgs   []string
		wantMessage string
	}{
		{
			name:        "leading-dash import path",
			importPath:  "-o",
			wantMessage: "importPath must not start with '-'",
		},
		{
			name:        "separate -o build arg",
			importPath:  "../testcli",
			buildArgs:   []string{"-o", "/tmp/hijacked-binary"},
			wantMessage: "must not override managed -o or -cover flags",
		},
		{
			name:        "inline -o build arg",
			importPath:  "../testcli",
			buildArgs:   []string{"-o=/tmp/hijacked-binary"},
			wantMessage: "must not override managed -o or -cover flags",
		},
		{
			name:        "single-dash -cover=false",
			importPath:  "../testcli",
			buildArgs:   []string{"-cover=false"},
			wantMessage: "must not override managed -o or -cover flags",
		},
		{
			name:        "double-dash --cover=false",
			importPath:  "../testcli",
			buildArgs:   []string{"--cover=false"},
			wantMessage: "must not override managed -o or -cover flags",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: an isolated temp directory and PATH-less environment invoking BuildBinaryMain
			isolatedTmp := t.TempDir()

			var stdout, stderr bytes.Buffer

			cmd := exec.CommandContext(t.Context(), harnessBin, "-test.run=^$")
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			cmd.Env = append(os.Environ(),
				"PATH=",
				"TMPDIR="+isolatedTmp,
				"TMP="+isolatedTmp,
				"TEMP="+isolatedTmp,
				"TESTASTIC_HARNESS_BUILD_IMPORT_PATH="+tc.importPath,
				"TESTASTIC_HARNESS_BUILD_ARGS="+strings.Join(tc.buildArgs, "\n"),
			)

			// when: running the compiled test harness whose TestMain calls BuildBinaryMain
			runErr := cmd.Run()

			// then: it exits with status code 1, writes the validation error to stderr, and creates no temp build dir
			var exitErr *exec.ExitError
			testastic.RequireErrorAs(t, runErr, &exitErr)
			testastic.Equal(t, 1, exitErr.ExitCode())
			testastic.Equal(t, "", stdout.String())
			testastic.Contains(t, stderr.String(), "testastic:")
			testastic.Contains(t, stderr.String(), tc.wantMessage)

			entries, readErr := os.ReadDir(isolatedTmp)
			testastic.RequireNoError(t, readErr)
			testastic.Equal(t, 0, len(entries))
		})
	}
}

type buildValidationMockT struct {
	testing.TB
	t            *testing.T
	fatal        bool
	message      string
	tempDirCalls int
}

func newBuildValidationMockT(t *testing.T) *buildValidationMockT {
	t.Helper()

	return &buildValidationMockT{t: t}
}

func (m *buildValidationMockT) Helper() {}

func (m *buildValidationMockT) Context() context.Context { return m.t.Context() }

func (m *buildValidationMockT) Fatalf(format string, args ...any) {
	m.fatal = true
	m.message = fmt.Sprintf(format, args...)
}

func (m *buildValidationMockT) TempDir() string {
	m.tempDirCalls++

	return m.t.TempDir()
}

func TestBinaryRun(t *testing.T) {
	t.Run("captures stdout on success", func(t *testing.T) {
		// given: a coverage-instrumented CLI fixture built in TestMain

		// when: running the command successfully
		result := testCLI.Run(t, "stdout", "binary success output")

		// then: stdout is captured and the exit code is zero
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "binary success output", result.Stdout)
		testastic.Equal(t, "", result.Stderr)
	})

	t.Run("captures non-zero exit without failing the test", func(t *testing.T) {
		// given: a CLI command that exits with a non-zero code

		// when: running the command
		result := testCLI.Run(t, "fail", "7", "binary failure output")

		// then: stderr and the exit code are available to the caller
		testastic.Equal(t, 7, result.ExitCode)
		testastic.Equal(t, "", result.Stdout)
		testastic.Equal(t, "binary failure output", result.Stderr)
	})

	t.Run("truncates large stdout and stderr", func(t *testing.T) {
		// given: a CLI command that writes more than the per-stream capture limit
		const (
			captureBytes     = 1 << 20
			truncationMarker = "\n...[output truncated after 1048576 bytes]"
		)

		// when: running the command successfully
		result := testCLI.Run(t, "large-output", "both", "2097152")

		// then: each captured stream is bounded and reports truncation
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, captureBytes+len(truncationMarker), len(result.Stdout))
		testastic.Equal(t, captureBytes+len(truncationMarker), len(result.Stderr))
		testastic.HasSuffix(t, result.Stdout, truncationMarker)
		testastic.HasSuffix(t, result.Stderr, truncationMarker)
	})

	t.Run("passes stdin to the process", func(t *testing.T) {
		// given: a CLI command that reads from stdin
		input := strings.NewReader("stdin payload")

		// when: running with stdin configured
		result := testCLI.RunWithOptions(t, []string{"stdin"}, testastic.WithStdin(input))

		// then: the process output reflects the provided stdin
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "stdin payload", result.Stdout)
		testastic.Equal(t, "", result.Stderr)
	})

	t.Run("sets per-run environment variables", func(t *testing.T) {
		// given: a CLI command that reads an environment variable

		// when: running with a per-invocation environment override
		result := testCLI.RunWithOptions(t, []string{"env", "BINARY_TEST_VALUE"},
			testastic.WithEnv("BINARY_TEST_VALUE=env success value"),
		)

		// then: the process sees the configured environment variable
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "env success value", result.Stdout)
	})

	t.Run("appends multiple WithEnv options", func(t *testing.T) {
		// given: two separate WithEnv options setting distinct variables
		envOpts := []testastic.RunOption{
			testastic.WithEnv("BINARY_FIRST=kept"),
			testastic.WithEnv("BINARY_SECOND=also-set"),
		}

		// when: running the CLI and reading both variables
		first := testCLI.RunWithOptions(t, []string{"env", "BINARY_FIRST"}, envOpts...)
		second := testCLI.RunWithOptions(t, []string{"env", "BINARY_SECOND"}, envOpts...)

		// then: both WithEnv options are preserved in order
		testastic.Equal(t, 0, first.ExitCode)
		testastic.Equal(t, "kept", first.Stdout)
		testastic.Equal(t, 0, second.ExitCode)
		testastic.Equal(t, "also-set", second.Stdout)
	})

	t.Run("uses the active process working directory by default", func(t *testing.T) {
		// given: a CLI command that prints its working directory
		repoRoot, err := os.Getwd()
		testastic.NoError(t, err)

		// when: running without an explicit work dir override
		result := testCLI.Run(t, "cwd")

		// then: the command runs in the active process working directory
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, repoRoot, result.Stdout)
	})

	t.Run("honors t.Chdir when WithWorkDir is omitted", func(t *testing.T) {
		// given: a temporary directory set as the active process working directory via t.Chdir
		tempDir := t.TempDir()
		tempDirInfo, err := os.Stat(tempDir)
		testastic.RequireNoError(t, err)

		t.Chdir(tempDir)

		// when: running the binary without WithWorkDir
		result := testCLI.Run(t, "cwd")

		// then: the subprocess runs inside the temp directory
		testastic.Equal(t, 0, result.ExitCode)

		actualDirInfo, err := os.Stat(result.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(tempDirInfo, actualDirInfo))
	})

	t.Run("NewBinary honors t.Chdir when wrapped from another package", func(t *testing.T) {
		// given: a pre-built binary wrapped by a helper package and a temp directory set via t.Chdir
		binary := buildhelper.NewBinary(testCLI.Path())
		tempDir := t.TempDir()
		tempDirInfo, err := os.Stat(tempDir)
		testastic.RequireNoError(t, err)

		t.Chdir(tempDir)

		// when: running the wrapped binary without WithWorkDir
		result := binary.Run(t, "cwd")

		// then: the subprocess runs inside the active temp directory
		testastic.Equal(t, 0, result.ExitCode)

		actualDirInfo, err := os.Stat(result.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(tempDirInfo, actualDirInfo))
	})

	t.Run("empty WithWorkDir falls back to the binary build work dir", func(t *testing.T) {
		// given: a binary built with a custom working directory
		workDir := filepath.Join(".", "testdata")
		expectedDir, err := filepath.Abs(workDir)
		testastic.RequireNoError(t, err)

		expectedInfo, err := os.Stat(expectedDir)
		testastic.RequireNoError(t, err)

		binary := testastic.BuildBinary(t, "./testcli", testastic.WithWorkDir(workDir))

		// when: running with WithWorkDir("")
		result := binary.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(""))

		// then: it falls back to the binary build work dir rather than clearing it
		testastic.Equal(t, 0, result.ExitCode)

		actualInfo, err := os.Stat(result.Stdout)
		testastic.RequireNoError(t, err)
		testastic.True(t, os.SameFile(expectedInfo, actualInfo))
	})

	t.Run("overrides the work dir per run", func(t *testing.T) {
		// given: a CLI command and a custom working directory
		customDir := t.TempDir()
		customDirInfo, err := os.Stat(customDir)
		testastic.NoError(t, err)

		// when: running with an explicit work dir override
		result := testCLI.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(customDir))

		// then: the command runs from the requested directory
		testastic.Equal(t, 0, result.ExitCode)
		actualDirInfo, err := os.Stat(result.Stdout)
		testastic.NoError(t, err)
		testastic.True(t, os.SameFile(customDirInfo, actualDirInfo))
	})

	t.Run("times out on hung commands", func(t *testing.T) {
		// given: a CLI command that sleeps longer than the configured timeout
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: running with a short timeout
		runExpectingFatal(func() {
			testCLI.RunWithOptions(mt, []string{"sleep", "2s"}, testastic.WithRunTimeout(50*time.Millisecond))
		})

		// then: the test fails with a timeout message
		fatal, msg := mt.result()
		testastic.True(t, fatal)
		testastic.Contains(t, msg, "timed out")
	})

	t.Run("bounds inherited output after a timeout", func(t *testing.T) {
		// given: a command whose descendant keeps captured output open
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: running with a timeout shorter than the descendant lifetime
		started := time.Now()

		runExpectingFatal(func() {
			testCLI.RunWithOptions(mt, []string{"spawn-inherited-output", "2s"},
				testastic.WithRunTimeout(300*time.Millisecond),
			)
		})

		elapsed := time.Since(started)

		// then: the timeout is reported before the descendant exits
		fatal, msg := mt.result()
		testastic.True(t, fatal)
		testastic.Contains(t, msg, "timed out")
		testastic.Contains(t, msg, "child started")
		testastic.True(t, elapsed < 1200*time.Millisecond)
	})

	t.Run("rejects GOCOVERDIR in run env", func(t *testing.T) {
		// given: an env override that tries to replace the coverage directory
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: running with a forbidden env key
		runExpectingFatal(func() {
			testCLI.RunWithOptions(mt, []string{"stdout", "ignored"}, testastic.WithEnv("GOCOVERDIR=/tmp/cover"))
		})

		// then: the test fails with a validation error
		fatal, msg := mt.result()
		testastic.True(t, fatal)
		testastic.Contains(t, msg, "WithEnv must not include GOCOVERDIR")
	})
}

func TestBinaryRun_coverDir(t *testing.T) {
	t.Parallel()

	t.Run("populates CoverDir on default Run with valid coverage data", func(t *testing.T) {
		t.Parallel()

		// given: a coverage-instrumented CLI fixture built in TestMain

		// when: running the binary without WithCoverDir
		result := testCLI.Run(t, "stdout", "default cover")

		// then: CoverDir is populated and contains valid coverage data
		testastic.Equal(t, 0, result.ExitCode)
		testastic.NotEqual(t, "", result.CoverDir)
		assertValidCoverDir(t, result.CoverDir)
	})

	t.Run("populates CoverDir on non-zero exit", func(t *testing.T) {
		t.Parallel()

		// given: an explicit coverage directory and a failing CLI invocation
		coverDir := filepath.Join(t.TempDir(), "failing-run-cov")

		// when: running a command that exits non-zero with WithCoverDir
		result := testCLI.RunWithOptions(t, []string{"fail", "3", "boom"}, testastic.WithCoverDir(coverDir))

		// then: CoverDir matches and contains coverage data despite the non-zero exit
		testastic.Equal(t, 3, result.ExitCode)
		testastic.Equal(t, "boom", result.Stderr)
		testastic.Equal(t, coverDir, result.CoverDir)
		assertValidCoverDir(t, coverDir)
	})

	t.Run("creates missing nested WithCoverDir directories cleanly", func(t *testing.T) {
		t.Parallel()

		// given: a non-existent nested coverage directory path
		coverDir := filepath.Join(t.TempDir(), "nested", "custom-cov")

		// when: running the binary with WithCoverDir pointing to the missing path
		result := testCLI.RunWithOptions(t, []string{"stdout", "custom cover"}, testastic.WithCoverDir(coverDir))

		// then: the directory is created, stderr stays clean, and coverage data is written there
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, "custom cover", result.Stdout)
		testastic.Equal(t, "", result.Stderr)
		testastic.Equal(t, coverDir, result.CoverDir)
		assertValidCoverDir(t, coverDir)
	})

	t.Run("reuses existing WithCoverDir without clearing pre-existing files", func(t *testing.T) {
		t.Parallel()

		// given: an existing directory containing a pre-existing marker file
		coverDir := t.TempDir()
		markerPath := filepath.Join(coverDir, "keep.txt")
		testastic.RequireNoError(t, os.WriteFile(markerPath, []byte("keep"), 0o600))

		// when: running the binary with WithCoverDir pointing to that directory
		result := testCLI.RunWithOptions(t, []string{"stdout", "reused"}, testastic.WithCoverDir(coverDir))

		// then: the marker file remains intact and coverage data is written alongside it
		testastic.Equal(t, 0, result.ExitCode)
		testastic.Equal(t, coverDir, result.CoverDir)

		markerContent, err := os.ReadFile(markerPath)
		testastic.NoError(t, err)
		testastic.Equal(t, "keep", string(markerContent))
		assertValidCoverDir(t, coverDir)
	})

	t.Run("fails fatally when WithCoverDir path is blocked by a regular file", func(t *testing.T) {
		t.Parallel()

		// given: a coverage directory path whose parent is an existing regular file
		blocker := filepath.Join(t.TempDir(), "blocker")
		testastic.RequireNoError(t, os.WriteFile(blocker, []byte("file"), 0o600))

		blockedCoverDir := filepath.Join(blocker, "child")

		mt := newProcessMockT()
		defer mt.cleanup()

		// when: running the binary with the blocked WithCoverDir path
		runExpectingFatal(func() {
			testCLI.RunWithOptions(mt, []string{"stdout", "ignored"}, testastic.WithCoverDir(blockedCoverDir))
		})

		// then: startup fails fatally with a coverage directory error
		fatal, msg := mt.result()
		testastic.True(t, fatal)
		testastic.Contains(t, msg, "failed to create coverage directory")
	})

	t.Run("shares CoverDirOption across Binary.Start and Binary.RunWithOptions", func(t *testing.T) {
		t.Parallel()

		// given: a CoverDirOption value shared between RunWithOptions and Start
		coverDir := filepath.Join(t.TempDir(), "shared-opt-cov")
		coverOpts := []testastic.CoverDirOption{testastic.WithCoverDir(coverDir)}
		opt := coverOpts[0]

		port := nextPort()
		serviceBin := testastic.BuildBinary(t, "./testdata/testservice")

		// when: passing the CoverDirOption to both RunWithOptions and Start
		runResult := testCLI.RunWithOptions(t, []string{"stdout", "ok"}, opt)

		proc := serviceBin.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			opt,
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup
		proc.Stop()

		// then: both use the configured coverage directory and write coverage data
		testastic.Equal(t, 0, runResult.ExitCode)
		testastic.Equal(t, coverDir, runResult.CoverDir)
		testastic.Equal(t, coverDir, proc.CoverDir())
		assertValidCoverDir(t, coverDir)
	})
}

func TestCollectBinaryCoverage(t *testing.T) {
	t.Parallel()

	t.Run("exported helper collects CLI coverage through TestMain", func(t *testing.T) {
		t.Parallel()

		// given: a harness package that uses BuildBinaryMain and CollectSubprocessCoverage
		outputPath := filepath.Join(t.TempDir(), "binary.out")
		cmd := exec.CommandContext(t.Context(),
			"go", "test", "-count=1", "-run", "^TestHarnessCollectsBinaryCoverage$", "./testdata/binaryharness",
		)

		cmd.Env = append(os.Environ(), "TESTASTIC_PROCESS_COVERAGE_OUT="+outputPath)

		// when: running the harness package test suite
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go test harness failed: %s", output)
		}

		// then: the exported helper produces a valid text coverage profile
		content, readErr := os.ReadFile(outputPath)
		testastic.NoError(t, readErr)
		testastic.True(t, len(content) > 0)
		testastic.HasPrefix(t, string(content), "mode:")
	})

	t.Run("WithCoverDir routes coverage away from active CollectSubprocessCoverage", func(t *testing.T) {
		t.Parallel()

		// given: a harness run with CollectSubprocessCoverage active and only an overridden WithCoverDir run
		tempDir := t.TempDir()
		outputPath := filepath.Join(tempDir, "shared.out")
		customDir := filepath.Join(tempDir, "custom", "cov")

		cmd := exec.CommandContext(t.Context(),
			"go", "test", "-count=1", "-run", "^TestHarnessWithCoverDirBypassesSharedCollector$", "./testdata/binaryharness",
		)

		cmd.Env = append(os.Environ(),
			"TESTASTIC_PROCESS_COVERAGE_OUT="+outputPath,
			"TESTASTIC_CUSTOM_COVER_DIR="+customDir,
		)

		// when: executing the harness test
		output, err := cmd.CombinedOutput()
		testastic.RequireNoError(t, err, testastic.WithMessagef("go test harness failed: %s", output))

		// then: coverage data is written to customDir and not to the shared output profile
		_, statErr := os.Stat(outputPath)
		testastic.True(t, os.IsNotExist(statErr))
		assertValidCoverDir(t, customDir)
	})

	t.Run("WithCoverDir isolates only that run while sibling runs use CollectSubprocessCoverage", func(t *testing.T) {
		t.Parallel()

		// given: a harness test running one WithCoverDir invocation and one default invocation
		tempDir := t.TempDir()
		outputPath := filepath.Join(tempDir, "shared.out")
		customDir := filepath.Join(tempDir, "custom", "cov")
		customProfilePath := filepath.Join(tempDir, "custom.out")

		cmd := exec.CommandContext(t.Context(),
			"go", "test", "-count=1", "-run", "^TestHarnessWithCoverDirRoutesOnlyOverrideRun$", "./testdata/binaryharness",
		)

		cmd.Env = append(os.Environ(),
			"TESTASTIC_PROCESS_COVERAGE_OUT="+outputPath,
			"TESTASTIC_CUSTOM_COVER_DIR="+customDir,
		)

		// when: executing the harness test and converting the custom coverage dir
		output, err := cmd.CombinedOutput()
		testastic.RequireNoError(t, err, testastic.WithMessagef("go test harness failed: %s", output))

		covCmd := exec.CommandContext(t.Context(),
			"go", "tool", "covdata", "textfmt", "-i="+customDir, "-o="+customProfilePath,
		)

		covOutput, covErr := covCmd.CombinedOutput()
		testastic.RequireNoError(t, covErr, testastic.WithMessagef("covdata textfmt failed: %s", covOutput))

		// then: both profiles are valid and record distinct per-run coverage
		sharedProfile, err := os.ReadFile(outputPath)
		testastic.NoError(t, err)
		testastic.HasPrefix(t, string(sharedProfile), "mode:")

		customProfile, err := os.ReadFile(customProfilePath)
		testastic.NoError(t, err)
		testastic.HasPrefix(t, string(customProfile), "mode:")
		testastic.NotEqual(t, string(sharedProfile), string(customProfile))
	})
}

func assertValidCoverDir(t *testing.T, coverDir string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "tool", "covdata", "percent", "-i="+coverDir)

	output, err := cmd.CombinedOutput()
	testastic.RequireNoError(t, err, testastic.WithMessagef("covdata percent failed: %s", output))
	testastic.True(t, len(output) > 0)
}

func TestRunWithOptions_usesTestContext(t *testing.T) {
	t.Run("inherits cancellation from the test context", func(t *testing.T) {
		// given: a command launched with a cancelled context-backed test double
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		mt := newRunMockT(ctx)
		defer mt.cleanup()

		// when: running the binary after the context is already cancelled
		runExpectingFatal(func() {
			testCLI.Run(mt, "sleep", "10ms")
		})

		// then: the run fails as an infrastructure error instead of returning an exit code
		fatal, msg := mt.result()
		testastic.True(t, fatal)
		testastic.Contains(t, msg, "context canceled")
	})
}

type runMockT struct {
	*processMockT
	contextFunc func() context.Context
}

func newRunMockT(ctx context.Context) *runMockT {
	return &runMockT{
		processMockT: newProcessMockT(),
		contextFunc:  func() context.Context { return ctx },
	}
}

func (m *runMockT) Context() context.Context {
	return m.contextFunc()
}

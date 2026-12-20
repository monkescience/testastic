package testastic_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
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
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "built in test" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "built in test")
		}
	})

	t.Run("honors t.Chdir when WithWorkDir is omitted", func(t *testing.T) {
		// given: the test changes its working directory to testdata
		expectedDir, err := filepath.Abs("testdata")
		if err != nil {
			t.Fatalf("failed to resolve testdata path: %v", err)
		}

		expectedInfo, err := os.Stat(expectedDir)
		if err != nil {
			t.Fatalf("failed to stat expected dir: %v", err)
		}

		t.Chdir("testdata")

		// when: building and running a CLI fixture using a relative import path
		binary := testastic.BuildBinary(t, "./testcli")
		result := binary.Run(t, "cwd")

		// then: build resolves from the active working directory and run inherits it
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(expectedInfo, actualInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, expectedDir)
		}
	})

	t.Run("resolves relative import paths via wrapper helper in another package", func(t *testing.T) {
		// given: a helper package wrapping BuildBinary in a subdirectory
		repoRoot, err := os.Getwd()
		if err != nil {
			t.Fatalf("failed to get working directory: %v", err)
		}

		repoRootInfo, err := os.Stat(repoRoot)
		if err != nil {
			t.Fatalf("failed to stat repo root: %v", err)
		}

		// when: building and running a CLI fixture through the helper package
		binary := buildhelper.Build(t, "./testdata/testcli")
		result := binary.Run(t, "cwd")

		// then: the build and default run use the test package working directory
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(repoRootInfo, actualInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, repoRoot)
		}
	})

	t.Run("overrides build and run work dir with explicit WithWorkDir", func(t *testing.T) {
		// given: a custom build directory containing the fixture and a separate run directory
		buildDir := filepath.Join(".", "testdata")

		buildDirInfo, err := os.Stat(buildDir)
		if err != nil {
			t.Fatalf("failed to stat build dir: %v", err)
		}

		runDir := t.TempDir()

		runDirInfo, err := os.Stat(runDir)
		if err != nil {
			t.Fatalf("failed to stat run dir: %v", err)
		}

		// when: building with WithWorkDir and running both without and with per-run WithWorkDir
		binary := buildhelper.Build(t, "./testcli", testastic.WithWorkDir(buildDir))
		buildResult := binary.Run(t, "cwd")
		runResult := binary.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(runDir))

		// then: the build work dir is used by default and explicit per-run WithWorkDir overrides it
		if buildResult.ExitCode != 0 {
			t.Errorf("got buildResult exit code %d, want 0", buildResult.ExitCode)
		}

		if runResult.ExitCode != 0 {
			t.Errorf("got runResult exit code %d, want 0", runResult.ExitCode)
		}

		buildActualInfo, err := os.Stat(buildResult.Stdout)
		if err != nil {
			t.Fatalf("failed to stat buildResult dir %q: %v", buildResult.Stdout, err)
		}

		if !os.SameFile(buildDirInfo, buildActualInfo) {
			t.Errorf("got buildResult cwd %q, want same file as %q", buildResult.Stdout, buildDir)
		}

		runActualInfo, err := os.Stat(runResult.Stdout)
		if err != nil {
			t.Fatalf("failed to stat runResult dir %q: %v", runResult.Stdout, err)
		}

		if !os.SameFile(runDirInfo, runActualInfo) {
			t.Errorf("got runResult cwd %q, want same file as %q", runResult.Stdout, runDir)
		}
	})
}

func TestBuildBinary_validation(t *testing.T) {
	t.Parallel()

	t.Run("rejects empty import path without invoking go build", func(t *testing.T) {
		t.Parallel()

		// given: a non-exiting test double and an empty import path
		mt := newBuildValidationMockT(t)

		// when: calling BuildBinary with an empty import path
		binary := testastic.BuildBinary(mt, "")

		// then: BuildBinary fails fatally once, returns nil, and does not create a temp dir or invoke go build
		if !mt.fatal {
			t.Error("expected BuildBinary to fail fatally")
		}

		if mt.fatalCalls != 1 {
			t.Errorf("got %d Fatalf calls, want 1", mt.fatalCalls)
		}

		if binary != nil {
			t.Errorf("expected nil binary, got %v", binary)
		}

		if mt.tempDirCalls != 0 {
			t.Errorf("got %d TempDir calls, want 0", mt.tempDirCalls)
		}

		if !strings.Contains(mt.message, "requires importPath") {
			t.Errorf("unexpected error message: %s", mt.message)
		}
	})

	t.Run("rejects leading-dash import path without invoking go build", func(t *testing.T) {
		t.Parallel()

		// given: a non-exiting test double and a flag-like import path
		mt := newBuildValidationMockT(t)

		// when: calling BuildBinary with an import path starting with '-'
		binary := testastic.BuildBinary(mt, "-o")

		// then: BuildBinary fails fatally, returns nil, and does not create a temp dir or invoke go build
		if !mt.fatal {
			t.Error("expected BuildBinary to fail fatally")
		}

		if binary != nil {
			t.Errorf("expected nil binary, got %v", binary)
		}

		if mt.tempDirCalls != 0 {
			t.Errorf("got %d TempDir calls, want 0", mt.tempDirCalls)
		}

		if !strings.Contains(mt.message, "importPath must not start with '-'") {
			t.Errorf("unexpected error message: %s", mt.message)
		}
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
				if !mt.fatal {
					t.Error("expected BuildBinary to fail fatally")
				}

				if binary != nil {
					t.Errorf("expected nil binary, got %v", binary)
				}

				if mt.tempDirCalls != 0 {
					t.Errorf("got %d TempDir calls, want 0", mt.tempDirCalls)
				}

				if !strings.Contains(mt.message, "must not override managed -o or -cover flags") {
					t.Errorf("unexpected error message: %s", mt.message)
				}

				_, statErr := os.Stat(outPath)
				if !os.IsNotExist(statErr) {
					t.Errorf("expected hijacked output path not to exist, stat err=%v", statErr)
				}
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
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "valid-flags" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "valid-flags")
		}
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
	if err != nil {
		t.Fatalf("compile binaryharness failed: %v\n%s", err, compileOutput)
	}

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
			if !errors.As(runErr, &exitErr) {
				t.Fatalf("expected *exec.ExitError, got %v", runErr)
			}

			if exitErr.ExitCode() != 1 {
				t.Errorf("got exit code %d, want 1", exitErr.ExitCode())
			}

			if stdout.String() != "" {
				t.Errorf("expected empty stdout, got %q", stdout.String())
			}

			if !strings.Contains(stderr.String(), "testastic:") {
				t.Errorf("expected testastic prefix in stderr, got %q", stderr.String())
			}

			if !strings.Contains(stderr.String(), tc.wantMessage) {
				t.Errorf("expected %q in stderr, got %q", tc.wantMessage, stderr.String())
			}

			entries, readErr := os.ReadDir(isolatedTmp)
			if readErr != nil {
				t.Fatalf("failed to read isolated tmp dir: %v", readErr)
			}

			if len(entries) != 0 {
				t.Errorf("expected 0 temp dir entries, got %d", len(entries))
			}
		})
	}
}

type buildValidationMockT struct {
	testing.TB
	t            *testing.T
	fatal        bool
	fatalCalls   int
	message      string
	tempDirCalls int
	cleanupCalls int
}

func newBuildValidationMockT(t *testing.T) *buildValidationMockT {
	t.Helper()

	return &buildValidationMockT{t: t}
}

func (m *buildValidationMockT) Helper() {}

func (m *buildValidationMockT) Context() context.Context { return m.t.Context() }

func (m *buildValidationMockT) Fatalf(format string, args ...any) {
	m.fatal = true
	m.fatalCalls++
	m.message = fmt.Sprintf(format, args...)
}

func (m *buildValidationMockT) TempDir() string {
	m.tempDirCalls++

	return m.t.TempDir()
}

func (m *buildValidationMockT) Cleanup(func()) {
	m.cleanupCalls++
}

func TestBinaryRunWithOptions_validation(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "file")

	blockedCoverDir := filepath.Join(blocker, "child")

	tests := []struct {
		name        string
		binary      *testastic.Binary
		opts        []testastic.RunOption
		wantMessage string
	}{
		{
			name:        "empty binary path",
			binary:      testastic.NewBinary(""),
			wantMessage: "binary path is empty",
		},
		{
			name:   "GOCOVERDIR in WithEnv with negative timeout",
			binary: testCLI,
			opts: []testastic.RunOption{
				testastic.WithEnv("GOCOVERDIR=/tmp/cover"),
				testastic.WithRunTimeout(-time.Second),
			},
			wantMessage: "must not include GOCOVERDIR",
		},
		{
			name:   "malformed GOCOVERDIR without equals passes env guard",
			binary: testCLI,
			opts: []testastic.RunOption{
				testastic.WithEnv("GOCOVERDIR"),
				testastic.WithRunTimeout(-time.Second),
			},
			wantMessage: "WithRunTimeout must not be negative",
		},
		{
			name:   "malformed entry with empty key passes env guard",
			binary: testCLI,
			opts: []testastic.RunOption{
				testastic.WithEnv("=value"),
				testastic.WithRunTimeout(-time.Second),
			},
			wantMessage: "WithRunTimeout must not be negative",
		},
		{
			name:        "negative run timeout",
			binary:      testCLI,
			opts:        []testastic.RunOption{testastic.WithRunTimeout(-time.Second)},
			wantMessage: "WithRunTimeout must not be negative",
		},
		{
			name:        "blocked cover dir",
			binary:      testCLI,
			opts:        []testastic.RunOption{testastic.WithCoverDir(blockedCoverDir)},
			wantMessage: "failed to create coverage directory",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a non-exiting testing.TB double and an invalid Binary.RunWithOptions configuration
			mt := newBuildValidationMockT(t)

			var result *testastic.RunResult

			// when: calling Binary.RunWithOptions with the invalid configuration
			assertNoPanic(t, func() {
				result = tc.binary.RunWithOptions(mt, []string{"stdout", "should-not-run"}, tc.opts...)
			})

			// then: RunWithOptions records one fatal failure, returns nil, and does not run the binary
			if !mt.fatal {
				t.Error("expected Binary.RunWithOptions to fail fatally")
			}

			if mt.fatalCalls != 1 {
				t.Errorf("got %d Fatalf calls, want 1", mt.fatalCalls)
			}

			if result != nil {
				t.Errorf("expected nil RunResult, got %v", result)
			}

			if mt.tempDirCalls != 0 {
				t.Errorf("got %d TempDir calls, want 0", mt.tempDirCalls)
			}

			if !strings.Contains(mt.message, tc.wantMessage) {
				t.Errorf("unexpected error message: %s", mt.message)
			}
		})
	}
}

func TestBinaryRunWithOptions_blockedStdin(t *testing.T) {
	t.Parallel()

	// given: a caller-owned pipe with no input and a fallback close for a stalled run
	mt := newProcessMockT()
	defer mt.cleanup()

	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	defer func() { _ = writer.Close() }()

	fallback := time.AfterFunc(2*time.Second, func() { _ = writer.Close() })
	defer fallback.Stop()

	// when: the stdin-copying command reaches its deadline
	runExpectingFatal(func() {
		testCLI.RunWithOptions(mt, []string{"stdin"},
			testastic.WithStdin(reader), testastic.WithRunTimeout(50*time.Millisecond))
	})

	// then: the configured timeout is reported before the producer closes the pipe
	if !fallback.Stop() {
		t.Error("run waited for the stdin fallback close")
	}

	fatal, msg := mt.result()
	if !fatal || !strings.Contains(msg, "timed out after 50ms") {
		t.Errorf("expected a fatal 50ms timeout, got %q", msg)
	}
}

func TestBinaryRunWithOptions_stdinReadError(t *testing.T) {
	t.Parallel()

	// given: a reader that fails before delivering input
	mt := newProcessMockT()
	defer mt.cleanup()

	input := iotest.ErrReader(io.ErrUnexpectedEOF)

	// when: the command copies stdin and exits successfully at EOF
	runExpectingFatal(func() {
		testCLI.RunWithOptions(mt, []string{"stdin"}, testastic.WithStdin(input))
	})

	// then: the input failure is still fatal
	fatal, msg := mt.result()
	if !fatal || !strings.Contains(msg, io.ErrUnexpectedEOF.Error()) {
		t.Errorf("expected a fatal stdin read error, got %q", msg)
	}
}

func TestBinaryRun(t *testing.T) {
	t.Run("captures stdout on success", func(t *testing.T) {
		// given: a coverage-instrumented CLI fixture built in TestMain

		// when: running the command successfully
		result := testCLI.Run(t, "stdout", "binary success output")

		// then: stdout is captured and the exit code is zero
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "binary success output" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "binary success output")
		}

		if result.Stderr != "" {
			t.Errorf("expected empty stderr, got %q", result.Stderr)
		}
	})

	t.Run("captures non-zero exit without failing the test", func(t *testing.T) {
		// given: a CLI command that exits with a non-zero code

		// when: running the command
		result := testCLI.Run(t, "fail", "7", "binary failure output")

		// then: stderr and the exit code are available to the caller
		if result.ExitCode != 7 {
			t.Errorf("got exit code %d, want 7", result.ExitCode)
		}

		if result.Stdout != "" {
			t.Errorf("expected empty stdout, got %q", result.Stdout)
		}

		if result.Stderr != "binary failure output" {
			t.Errorf("got stderr %q, want %q", result.Stderr, "binary failure output")
		}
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
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		wantLen := captureBytes + len(truncationMarker)
		if len(result.Stdout) != wantLen {
			t.Errorf("got stdout len %d, want %d", len(result.Stdout), wantLen)
		}

		if len(result.Stderr) != wantLen {
			t.Errorf("got stderr len %d, want %d", len(result.Stderr), wantLen)
		}

		if !strings.HasSuffix(result.Stdout, truncationMarker) {
			t.Errorf("expected stdout to end with truncation marker %q", truncationMarker)
		}

		if !strings.HasSuffix(result.Stderr, truncationMarker) {
			t.Errorf("expected stderr to end with truncation marker %q", truncationMarker)
		}
	})

	t.Run("passes stdin to the process", func(t *testing.T) {
		// given: a CLI command that reads from stdin
		input := strings.NewReader("stdin payload")

		// when: running with stdin configured
		result := testCLI.RunWithOptions(t, []string{"stdin"}, testastic.WithStdin(input))

		// then: the process output reflects the provided stdin
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "stdin payload" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "stdin payload")
		}

		if result.Stderr != "" {
			t.Errorf("expected empty stderr, got %q", result.Stderr)
		}
	})

	t.Run("sets per-run environment variables", func(t *testing.T) {
		// given: a CLI command that reads an environment variable

		// when: running with a per-invocation environment override
		result := testCLI.RunWithOptions(t, []string{"env", "BINARY_TEST_VALUE"},
			testastic.WithEnv("BINARY_TEST_VALUE=env success value"),
		)

		// then: the process sees the configured environment variable
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "env success value" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "env success value")
		}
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
		if first.ExitCode != 0 {
			t.Errorf("got first exit code %d, want 0", first.ExitCode)
		}

		if first.Stdout != "kept" {
			t.Errorf("got first stdout %q, want %q", first.Stdout, "kept")
		}

		if second.ExitCode != 0 {
			t.Errorf("got second exit code %d, want 0", second.ExitCode)
		}

		if second.Stdout != "also-set" {
			t.Errorf("got second stdout %q, want %q", second.Stdout, "also-set")
		}
	})

	t.Run("uses the active process working directory by default", func(t *testing.T) {
		// given: a CLI command that prints its working directory
		repoRoot, err := os.Getwd()
		if err != nil {
			t.Fatalf("failed to get working directory: %v", err)
		}

		// when: running without an explicit work dir override
		result := testCLI.Run(t, "cwd")

		// then: the command runs in the active process working directory
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != repoRoot {
			t.Errorf("got cwd %q, want %q", result.Stdout, repoRoot)
		}
	})

	t.Run("honors t.Chdir when WithWorkDir is omitted", func(t *testing.T) {
		// given: a temporary directory set as the active process working directory via t.Chdir
		tempDir := t.TempDir()

		tempDirInfo, err := os.Stat(tempDir)
		if err != nil {
			t.Fatalf("failed to stat temp dir: %v", err)
		}

		t.Chdir(tempDir)

		// when: running the binary without WithWorkDir
		result := testCLI.Run(t, "cwd")

		// then: the subprocess runs inside the temp directory
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualDirInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(tempDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, tempDir)
		}
	})

	t.Run("NewBinary honors t.Chdir when wrapped from another package", func(t *testing.T) {
		// given: a pre-built binary wrapped by a helper package and a temp directory set via t.Chdir
		binary := buildhelper.NewBinary(testCLI.Path())
		tempDir := t.TempDir()

		tempDirInfo, err := os.Stat(tempDir)
		if err != nil {
			t.Fatalf("failed to stat temp dir: %v", err)
		}

		t.Chdir(tempDir)

		// when: running the wrapped binary without WithWorkDir
		result := binary.Run(t, "cwd")

		// then: the subprocess runs inside the active temp directory
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualDirInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(tempDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, tempDir)
		}
	})

	t.Run("empty WithWorkDir falls back to the binary build work dir", func(t *testing.T) {
		// given: a binary built with a custom working directory
		workDir := filepath.Join(".", "testdata")

		expectedDir, err := filepath.Abs(workDir)
		if err != nil {
			t.Fatalf("failed to resolve workDir: %v", err)
		}

		expectedInfo, err := os.Stat(expectedDir)
		if err != nil {
			t.Fatalf("failed to stat expected dir: %v", err)
		}

		binary := testastic.BuildBinary(t, "./testcli", testastic.WithWorkDir(workDir))

		// when: running with WithWorkDir("")
		result := binary.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(""))

		// then: it falls back to the binary build work dir rather than clearing it
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(expectedInfo, actualInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, expectedDir)
		}
	})

	t.Run("overrides the work dir per run", func(t *testing.T) {
		// given: a CLI command and a custom working directory
		customDir := t.TempDir()

		customDirInfo, err := os.Stat(customDir)
		if err != nil {
			t.Fatalf("failed to stat custom dir: %v", err)
		}

		// when: running with an explicit work dir override
		result := testCLI.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(customDir))

		// then: the command runs from the requested directory
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualDirInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(customDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, customDir)
		}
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
		if !fatal {
			t.Error("expected RunWithOptions timeout to fail fatally")
		}

		if !strings.Contains(msg, "timed out") {
			t.Errorf("expected timeout message, got: %s", msg)
		}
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
		if !fatal {
			t.Error("expected RunWithOptions timeout to fail fatally")
		}

		if !strings.Contains(msg, "timed out") {
			t.Errorf("expected timeout message, got: %s", msg)
		}

		if !strings.Contains(msg, "child started") {
			t.Errorf("expected captured child output in message, got: %s", msg)
		}

		if elapsed >= 1200*time.Millisecond {
			t.Errorf("expected timeout before descendant exited, took %v", elapsed)
		}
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
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.CoverDir == "" {
			t.Fatal("expected non-empty CoverDir")
		}

		assertValidCoverDir(t, result.CoverDir)
	})

	t.Run("populates CoverDir on non-zero exit", func(t *testing.T) {
		t.Parallel()

		// given: an explicit coverage directory and a failing CLI invocation
		coverDir := filepath.Join(t.TempDir(), "failing-run-cov")

		// when: running a command that exits non-zero with WithCoverDir
		result := testCLI.RunWithOptions(t, []string{"fail", "3", "boom"}, testastic.WithCoverDir(coverDir))

		// then: CoverDir matches and contains coverage data despite the non-zero exit
		if result.ExitCode != 3 {
			t.Errorf("got exit code %d, want 3", result.ExitCode)
		}

		if result.Stderr != "boom" {
			t.Errorf("got stderr %q, want %q", result.Stderr, "boom")
		}

		if result.CoverDir != coverDir {
			t.Errorf("got CoverDir %q, want %q", result.CoverDir, coverDir)
		}

		assertValidCoverDir(t, coverDir)
	})

	t.Run("creates missing nested WithCoverDir directories cleanly", func(t *testing.T) {
		t.Parallel()

		// given: a non-existent nested coverage directory path
		coverDir := filepath.Join(t.TempDir(), "nested", "custom-cov")

		// when: running the binary with WithCoverDir pointing to the missing path
		result := testCLI.RunWithOptions(t, []string{"stdout", "custom cover"}, testastic.WithCoverDir(coverDir))

		// then: the directory is created, stderr stays clean, and coverage data is written there
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.Stdout != "custom cover" {
			t.Errorf("got stdout %q, want %q", result.Stdout, "custom cover")
		}

		if result.Stderr != "" {
			t.Errorf("expected empty stderr, got %q", result.Stderr)
		}

		if result.CoverDir != coverDir {
			t.Errorf("got CoverDir %q, want %q", result.CoverDir, coverDir)
		}

		assertValidCoverDir(t, coverDir)
	})

	t.Run("reuses existing WithCoverDir without clearing pre-existing files", func(t *testing.T) {
		t.Parallel()

		// given: an existing directory containing a pre-existing marker file
		coverDir := t.TempDir()
		markerPath := filepath.Join(coverDir, "keep.txt")

		err := os.WriteFile(markerPath, []byte("keep"), 0o600)
		if err != nil {
			t.Fatalf("failed to write marker file: %v", err)
		}

		// when: running the binary with WithCoverDir pointing to that directory
		result := testCLI.RunWithOptions(t, []string{"stdout", "reused"}, testastic.WithCoverDir(coverDir))

		// then: the marker file remains intact and coverage data is written alongside it
		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if result.CoverDir != coverDir {
			t.Errorf("got CoverDir %q, want %q", result.CoverDir, coverDir)
		}

		markerContent, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatalf("failed to read marker file: %v", err)
		}

		if string(markerContent) != "keep" {
			t.Errorf("got marker %q, want %q", string(markerContent), "keep")
		}

		assertValidCoverDir(t, coverDir)
	})

	t.Run("fails fatally when WithCoverDir path is blocked by a regular file", func(t *testing.T) {
		t.Parallel()

		// given: a coverage directory path whose parent is an existing regular file
		blocker := filepath.Join(t.TempDir(), "blocker")

		err := os.WriteFile(blocker, []byte("file"), 0o600)
		if err != nil {
			t.Fatalf("failed to write blocker file: %v", err)
		}

		blockedCoverDir := filepath.Join(blocker, "child")

		mt := newProcessMockT()
		defer mt.cleanup()

		// when: running the binary with the blocked WithCoverDir path
		runExpectingFatal(func() {
			testCLI.RunWithOptions(mt, []string{"stdout", "ignored"}, testastic.WithCoverDir(blockedCoverDir))
		})

		// then: startup fails fatally with a coverage directory error
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected blocked WithCoverDir to fail fatally")
		}

		if !strings.Contains(msg, "failed to create coverage directory") {
			t.Errorf("unexpected error message: %s", msg)
		}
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
		if runResult.ExitCode != 0 {
			t.Errorf("got runResult exit code %d, want 0", runResult.ExitCode)
		}

		if runResult.CoverDir != coverDir {
			t.Errorf("got runResult.CoverDir %q, want %q", runResult.CoverDir, coverDir)
		}

		if proc.CoverDir() != coverDir {
			t.Errorf("got proc.CoverDir() %q, want %q", proc.CoverDir(), coverDir)
		}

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
		if readErr != nil {
			t.Fatalf("failed to read coverage output: %v", readErr)
		}

		if len(content) == 0 {
			t.Error("expected non-empty coverage profile")
		}

		if !strings.HasPrefix(string(content), "mode:") {
			t.Errorf("expected coverage profile to start with 'mode:', got %q", string(content))
		}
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
		if err != nil {
			t.Fatalf("go test harness failed: %v\n%s", err, output)
		}

		// then: coverage data is written to customDir and not to the shared output profile
		_, statErr := os.Stat(outputPath)
		if !os.IsNotExist(statErr) {
			t.Errorf("expected shared output profile not to exist, stat err=%v", statErr)
		}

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
		if err != nil {
			t.Fatalf("go test harness failed: %v\n%s", err, output)
		}

		covCmd := exec.CommandContext(t.Context(),
			"go", "tool", "covdata", "textfmt", "-i="+customDir, "-o="+customProfilePath,
		)

		covOutput, covErr := covCmd.CombinedOutput()
		if covErr != nil {
			t.Fatalf("covdata textfmt failed: %v\n%s", covErr, covOutput)
		}

		// then: both profiles are valid and record distinct per-run coverage
		sharedProfile, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatalf("failed to read shared profile: %v", err)
		}

		if !strings.HasPrefix(string(sharedProfile), "mode:") {
			t.Errorf("expected shared profile to start with 'mode:', got %q", string(sharedProfile))
		}

		customProfile, err := os.ReadFile(customProfilePath)
		if err != nil {
			t.Fatalf("failed to read custom profile: %v", err)
		}

		if !strings.HasPrefix(string(customProfile), "mode:") {
			t.Errorf("expected custom profile to start with 'mode:', got %q", string(customProfile))
		}

		if string(sharedProfile) == string(customProfile) {
			t.Error("expected shared and custom coverage profiles to differ")
		}
	})
}

func assertValidCoverDir(t *testing.T, coverDir string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "tool", "covdata", "percent", "-i="+coverDir)

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("covdata percent failed: %v\n%s", err, output)
	}

	if len(output) == 0 {
		t.Error("expected non-empty covdata percent output")
	}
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
		if !fatal {
			t.Error("expected cancelled test context to fail fatally")
		}

		if !strings.Contains(msg, "context canceled") {
			t.Errorf("expected context canceled error, got: %s", msg)
		}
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

func TestNewBinary(t *testing.T) {
	t.Parallel()

	t.Run("preserves bare command name for PATH lookup", func(t *testing.T) {
		t.Parallel()

		// given: a bare executable name available on PATH and an alternate work dir
		otherDir := t.TempDir()

		// when: wrapping the bare name with NewBinary and running it in another working directory
		bin := testastic.NewBinary("go")
		result := bin.RunWithOptions(t, []string{"version"}, testastic.WithWorkDir(otherDir))

		// then: Path remains the bare name and the command runs via PATH
		if bin.Path() != "go" {
			t.Errorf("got Path %q, want %q", bin.Path(), "go")
		}

		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		if !strings.Contains(result.Stdout, "go version") {
			t.Errorf("expected go version output, got %q", result.Stdout)
		}
	})

	t.Run("leaves absolute path unchanged", func(t *testing.T) {
		t.Parallel()

		// given: already-absolute binary paths including an uncleaned path
		sep := string(filepath.Separator)
		cleanAbs := testCLI.Path()
		uncleanAbs := filepath.Join(t.TempDir(), "dir") + sep + ".." + sep + "tool"

		// when: wrapping the absolute paths with NewBinary
		cleanBin := testastic.NewBinary(cleanAbs)
		uncleanBin := testastic.NewBinary(uncleanAbs)

		// then: Path remains unchanged for both
		if cleanBin.Path() != cleanAbs {
			t.Errorf("got Path %q, want %q", cleanBin.Path(), cleanAbs)
		}

		if uncleanBin.Path() != uncleanAbs {
			t.Errorf("got Path %q, want %q", uncleanBin.Path(), uncleanAbs)
		}
	})

	t.Run("leaves empty path unchanged and fails fatally on Run and Start", func(t *testing.T) {
		t.Parallel()

		// given: a Binary created with an empty path and non-exiting test doubles
		bin := testastic.NewBinary("")
		runMT := newBuildValidationMockT(t)
		startMT := newBuildValidationMockT(t)

		// when: running and starting the empty-path binary
		runResult := bin.Run(runMT, "stdout", "ignored")
		proc := bin.Start(startMT, testastic.ReadyCheckFunc(func(context.Context) bool { return true }))

		// then: Path is empty and both Run and Start fail fatally
		if bin.Path() != "" {
			t.Errorf("got Path %q, want empty string", bin.Path())
		}

		if !runMT.fatal {
			t.Error("expected Run on empty binary path to fail fatally")
		}

		if runResult != nil {
			t.Errorf("expected nil RunResult, got %v", runResult)
		}

		if !strings.Contains(runMT.message, "binary path is empty") {
			t.Errorf("unexpected Run error message: %s", runMT.message)
		}

		if !startMT.fatal {
			t.Error("expected Start on empty binary path to fail fatally")
		}

		if proc != nil {
			t.Errorf("expected nil Process, got %v", proc)
		}

		if !strings.Contains(startMT.message, "binary path is empty") {
			t.Errorf("unexpected Start error message: %s", startMT.message)
		}
	})
}

func TestNewBinary_relativePath(t *testing.T) {
	t.Run("resolves relative path for RunWithOptions with WithWorkDir", func(t *testing.T) {
		// given: a fixture CLI binary built into a temp directory entered via t.Chdir and another work dir
		binDir := t.TempDir()
		otherDir := t.TempDir()
		name := testBinaryName("testcli")
		builtPath := filepath.Join(binDir, name)
		buildTestFixtureBinary(t, "./testdata/testcli", builtPath)

		builtInfo, err := os.Stat(builtPath)
		if err != nil {
			t.Fatalf("failed to stat built binary: %v", err)
		}

		otherDirInfo, err := os.Stat(otherDir)
		if err != nil {
			t.Fatalf("failed to stat other dir: %v", err)
		}

		t.Chdir(binDir)

		// when: wrapping the relative path and executing RunWithOptions in another directory
		bin := testastic.NewBinary("./" + name)
		result := bin.RunWithOptions(t, []string{"cwd"}, testastic.WithWorkDir(otherDir))

		// then: Path resolves to the built binary and RunWithOptions runs in the target work dir
		if !filepath.IsAbs(bin.Path()) {
			t.Errorf("expected absolute Path, got %q", bin.Path())
		}

		resolvedInfo, err := os.Stat(bin.Path())
		if err != nil {
			t.Fatalf("failed to stat resolved binary %q: %v", bin.Path(), err)
		}

		if !os.SameFile(builtInfo, resolvedInfo) {
			t.Errorf("got resolved Path %q, want same file as %q", bin.Path(), builtPath)
		}

		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualDirInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(otherDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, otherDir)
		}
	})

	t.Run("resolves relative path for Start with WithWorkDir", func(t *testing.T) {
		// given: a fixture service binary built into a temp directory entered via t.Chdir and another work dir
		binDir := t.TempDir()
		otherDir := t.TempDir()
		name := testBinaryName("testservice")
		builtPath := filepath.Join(binDir, name)
		buildTestFixtureBinary(t, "./testdata/testservice", builtPath)

		otherDirInfo, err := os.Stat(otherDir)
		if err != nil {
			t.Fatalf("failed to stat other dir: %v", err)
		}

		port := nextPort()

		t.Chdir(binDir)

		// when: wrapping the relative path and starting the service in another working directory
		bin := testastic.NewBinary("./" + name)
		proc := bin.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithWorkDir(otherDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/cwd")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /cwd response: %v", err)
		}

		// then: Path is absolute and the started service runs inside the target work dir
		if !filepath.IsAbs(bin.Path()) {
			t.Errorf("expected absolute Path, got %q", bin.Path())
		}

		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		actualDirInfo, err := os.Stat(string(body))
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", string(body), err)
		}

		if !os.SameFile(otherDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", string(body), otherDir)
		}
	})

	t.Run("resolves nested relative path before a subsequent t.Chdir", func(t *testing.T) {
		// given: a fixture CLI binary inside a subdirectory of a temp dir entered via t.Chdir
		binDir := t.TempDir()
		otherDir := t.TempDir()
		name := testBinaryName("testcli")
		builtPath := filepath.Join(binDir, "bin", name)
		buildTestFixtureBinary(t, "./testdata/testcli", builtPath)

		otherDirInfo, err := os.Stat(otherDir)
		if err != nil {
			t.Fatalf("failed to stat other dir: %v", err)
		}

		t.Chdir(binDir)

		// when: wrapping the nested relative path, changing directory with t.Chdir, and running the binary
		bin := testastic.NewBinary(filepath.Join("bin", name))

		t.Chdir(otherDir)

		result := bin.Run(t, "cwd")

		// then: Path is absolute and Run succeeds in the new working directory
		if !filepath.IsAbs(bin.Path()) {
			t.Errorf("expected absolute Path, got %q", bin.Path())
		}

		if result.ExitCode != 0 {
			t.Errorf("got exit code %d, want 0", result.ExitCode)
		}

		actualDirInfo, err := os.Stat(result.Stdout)
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", result.Stdout, err)
		}

		if !os.SameFile(otherDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", result.Stdout, otherDir)
		}
	})
}

func TestBinaryRunWithOptions_goCoverDirEnvGuard(t *testing.T) {
	t.Parallel()

	rejectedCases := []struct {
		name  string
		entry string
	}{
		{name: "uppercase GOCOVERDIR", entry: "GOCOVERDIR=/tmp/cov"},
		{name: "lowercase gocoverdir", entry: "gocoverdir=/tmp/cov"},
		{name: "mixed-case GoCoverDir", entry: "GoCoverDir=/tmp/cov"},
	}

	for _, tc := range rejectedCases {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a WithEnv entry whose key matches GOCOVERDIR
			mt := newProcessMockT()
			defer mt.cleanup()

			// when: running the binary with the forbidden env entry
			runExpectingFatal(func() {
				testCLI.RunWithOptions(mt, []string{"stdout", "ignored"}, testastic.WithEnv(tc.entry))
			})

			// then: RunWithOptions fails fatally with the GOCOVERDIR validation message
			fatal, msg := mt.result()
			if !fatal {
				t.Errorf("expected %q in WithEnv to fail fatally", tc.entry)
			}

			const wantMsg = "testastic: WithEnv must not include GOCOVERDIR, use WithCoverDir instead"
			if msg != wantMsg {
				t.Errorf("got error message %q, want %q", msg, wantMsg)
			}
		})
	}

	allowedCases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "GOCOVERDIR prefix in key", key: "GOCOVERDIR_EXTRA", value: "ok"},
		{name: "GOCOVERDIR suffix in key", key: "MY_GOCOVERDIR", value: "ok"},
	}

	for _, tc := range allowedCases {
		t.Run("allows "+tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a WithEnv entry whose key only shares a prefix or suffix with GOCOVERDIR
			entry := tc.key + "=" + tc.value

			// when: running the binary and inspecting the variable in the subprocess
			result := testCLI.RunWithOptions(t, []string{"env", tc.key}, testastic.WithEnv(entry))

			// then: the subprocess runs cleanly and observes the configured value
			if result.ExitCode != 0 {
				t.Errorf("got exit code %d, want 0", result.ExitCode)
			}

			if result.Stdout != tc.value {
				t.Errorf("got stdout %q, want %q", result.Stdout, tc.value)
			}
		})
	}
}

func testBinaryName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}

	return base
}

func buildTestFixtureBinary(t *testing.T, importPath, outputPath string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(outputPath), 0o700)
	if err != nil {
		t.Fatalf("failed to create output dir: %v", err)
	}

	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", outputPath, importPath)

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build %s failed: %v\n%s", importPath, err, output)
	}
}

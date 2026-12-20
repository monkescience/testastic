package testastic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	defaultRunTimeout = 30 * time.Second
	maxRunWaitDelay   = 5 * time.Second
)

var (
	errBuildBinaryRequiresImportPath = errors.New("BuildBinary requires importPath")
	errBuildBinaryFlagImportPath     = errors.New("importPath must not start with '-'")
	errBuildBinaryConflictingArg     = errors.New("build arg must not override managed -o or -cover flags")
)

// Binary is a coverage-instrumented Go binary that can be reused across tests.
//
// Binaries built with [BuildBinaryMain] create a temporary directory that
// outlives individual tests. Call [Binary.Cleanup] after [testing.M.Run] to
// remove it. Binaries built with [BuildBinary] use [testing.TB.TempDir] and
// are cleaned up automatically.
type Binary struct {
	path    string
	workDir string
	tempDir string // non-empty only for BuildBinaryMain, removed by Cleanup
}

// RunResult contains the captured stdout, stderr, exit code, and coverage
// directory from a CLI run.
type RunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	CoverDir string
}

// RunOption configures optional behavior for a single [Binary.RunWithOptions]
// invocation. Use [WithEnv], [WithStdin], [WithRunTimeout], [WithCoverDir],
// or [WithWorkDir] to create options.
type RunOption interface {
	applyRun(cfg *runConfig)
}

type runConfig struct {
	env      []string
	stdin    io.Reader
	timeout  time.Duration
	coverDir string
	workDir  string
}

// BuildBinary builds a coverage-instrumented Go binary during a regular test
// and returns a reusable handle.
func BuildBinary(tb testing.TB, importPath string, opts ...BuildOption) *Binary {
	tb.Helper()

	cfg := newBuildConfig(opts)
	cfg.importPath = importPath

	err := validateBuildConfigError(cfg)
	if err != nil {
		tb.Fatalf("testastic: %v", err)

		return nil
	}

	outputPath := filepath.Join(tb.TempDir(), binaryOutputName("binary"))

	output, err := runGoBuild(testingContext(tb), outputPath, cfg)
	if err != nil {
		tb.Fatalf("testastic: %s", formatGoBuildError(err, output))

		return nil
	}

	return &Binary{path: outputPath, workDir: cfg.workDir}
}

// BuildBinaryMain builds a coverage-instrumented Go binary in TestMain and
// returns a reusable handle. It accepts m as a compile-time guard so it is
// called from TestMain where a [*testing.M] is in scope. Build failures print
// to stderr and exit the test process, because TestMain does not have a
// [testing.TB].
func BuildBinaryMain(m *testing.M, importPath string, opts ...BuildOption) *Binary {
	cfg := newBuildConfig(opts)
	cfg.importPath = importPath

	err := validateBuildConfigError(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "testastic: %v\n", err)
		os.Exit(1)
	}

	buildDir, err := os.MkdirTemp("", "testastic-binary-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "testastic: create binary temp dir: %v\n", err)
		os.Exit(1)
	}

	outputPath := filepath.Join(buildDir, binaryOutputName("binary"))

	output, err := runGoBuild(context.Background(), outputPath, cfg)
	if err != nil {
		_ = os.RemoveAll(buildDir)

		fmt.Fprintf(os.Stderr, "testastic: %s\n", formatGoBuildError(err, output))
		os.Exit(1)
	}

	return &Binary{path: outputPath, workDir: cfg.workDir, tempDir: buildDir}
}

// NewBinary returns a reusable handle for a pre-built binary path.
//
// Relative paths containing a path separator are resolved to an absolute path
// against the current working directory so subsequent working directory changes
// (such as [WithWorkDir] or [testing.T.Chdir]) still locate the binary. Bare
// command names without path separators remain unchanged for PATH lookup.
func NewBinary(binaryPath string) *Binary {
	return &Binary{path: resolveBinaryPath(binaryPath, filepath.Abs)}
}

// Path returns the filesystem path to the binary.
func (b *Binary) Path() string {
	if b == nil {
		return ""
	}

	return b.path
}

// Cleanup removes the temporary build directory created by [BuildBinaryMain].
// It is a no-op for nil receivers, binaries built with [BuildBinary], or
// binaries wrapped with [NewBinary].
//
// Call Cleanup after [testing.M.Run] returns:
//
//	func TestMain(m *testing.M) {
//	    bin := testastic.BuildBinaryMain(m, "./cmd/api")
//	    code := m.Run()
//	    bin.Cleanup()
//	    os.Exit(code)
//	}
func (b *Binary) Cleanup() {
	if b == nil || b.tempDir == "" {
		return
	}

	_ = os.RemoveAll(b.tempDir)
}

// Start launches the binary as a long-running process and waits for readiness.
// It derives its context from tb and captures up to 1 MiB each of stdout and
// stderr for failure diagnostics. Output beyond that limit is replaced with a
// truncation marker.
func (b *Binary) Start(
	tb testing.TB, readyCheck ReadyChecker, opts ...ProcessOption,
) *Process {
	tb.Helper()

	if b == nil || b.path == "" {
		tb.Fatalf("testastic: binary path is empty")

		return nil
	}

	cfg := newProcessConfig(opts)
	cfg.binaryPath = b.path
	cfg.readyCheck = readyCheck

	if cfg.workDir == "" {
		cfg.workDir = b.workDir
	}

	return startProcess(testingContext(tb), tb, cfg)
}

// Run executes the binary with the provided args and default run options.
func (b *Binary) Run(tb testing.TB, args ...string) *RunResult {
	tb.Helper()

	return b.RunWithOptions(tb, args)
}

// RunWithOptions executes the binary with the provided args and options,
// capturing up to 1 MiB each of stdout and stderr, plus the exit code.
// Output beyond that limit is replaced with a truncation marker.
func (b *Binary) RunWithOptions(tb testing.TB, args []string, opts ...RunOption) *RunResult {
	tb.Helper()

	if b == nil || b.path == "" {
		tb.Fatalf("testastic: binary path is empty")

		return nil
	}

	cfg := newRunConfig(b, opts)
	if !validateRunConfig(tb, cfg) {
		return nil
	}

	baseCtx := testingContext(tb)

	ctx, cancel := context.WithTimeout(baseCtx, cfg.timeout)
	defer cancel()

	stdout := &capturedOutput{}
	stderr := &capturedOutput{}

	coverDir := setupCoverDir(tb, cfg.coverDir)
	if coverDir == "" {
		return nil
	}

	cmd := newRunCommand(ctx, b.path, args, cfg, stdout, stderr, coverDir)

	var err error

	if _, ok := cfg.stdin.(*os.File); ok || cfg.stdin == nil {
		cmd.Stdin = cfg.stdin
		err = cmd.Run()
	} else {
		err = runWithStdin(cmd, cfg.stdin)
	}

	result := &RunResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		CoverDir: coverDir,
	}

	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if err == nil {
		return result
	}

	return resolveRunOutcome(ctx, tb, err, result, cfg.timeout)
}

func runWithStdin(cmd *exec.Cmd, stdin io.Reader) error {
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open stdin: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return fmt.Errorf("start command: %w", err)
	}

	done := make(chan struct{})
	defer close(done)

	readErr := make(chan error, 1)

	go func() {
		readErr <- copyStdin(pipe, stdin, done)

		_ = pipe.Close()
	}()

	err = cmd.Wait()
	if err != nil {
		return fmt.Errorf("wait for command: %w", err)
	}

	select {
	case err := <-readErr:
		return err
	default:
		return nil
	}
}

func copyStdin(pipe io.Writer, stdin io.Reader, done <-chan struct{}) error {
	const bufferSize = 32 * 1024

	buf := make([]byte, bufferSize)

	for {
		select {
		case <-done:
			return nil
		default:
		}

		n, err := stdin.Read(buf)
		if n > 0 {
			_, writeErr := pipe.Write(buf[:n])
			if writeErr != nil {
				return nil //nolint:nilerr // A child may exit successfully without consuming all input.
			}
		}

		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read stdin: %w", err)
		}
	}
}

// resolveRunOutcome classifies a failed run. A timeout and an infrastructure
// cancellation are fatal, but a genuine non-zero exit (a real exit code, not a
// kill) returns the result even if the parent context was cancelled in the same
// window. A killed process has an exit code below zero and is treated as
// cancellation.
func resolveRunOutcome(
	ctx context.Context, tb testing.TB, err error, result *RunResult, timeout time.Duration,
) *RunResult {
	tb.Helper()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		tb.Fatalf(
			"testastic: binary run timed out after %v\nstdout:\n%s\nstderr:\n%s",
			timeout, result.Stdout, result.Stderr,
		)

		return nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && result.ExitCode >= 0 {
		return result
	}

	ctxErr := ctx.Err()
	if ctxErr != nil {
		tb.Fatalf("testastic: binary run failed: %v", ctxErr)

		return nil
	}

	tb.Fatalf("testastic: failed to run binary: %v", err)

	return nil
}

type stdinOption struct{ reader io.Reader }

func (o stdinOption) applyRun(c *runConfig) { c.stdin = o.reader }

type runTimeoutOption struct{ duration time.Duration }

func (o runTimeoutOption) applyRun(c *runConfig) { c.timeout = o.duration }

// WithStdin sets stdin for a single CLI run. The caller retains ownership of r.
// A blocked Read can outlive the run. For streaming input, arrange to unblock
// any pending read before reusing the reader.
func WithStdin(r io.Reader) RunOption {
	return stdinOption{reader: r}
}

// WithRunTimeout sets the maximum duration for a single CLI run.
// Default: 30 seconds.
func WithRunTimeout(d time.Duration) RunOption {
	return runTimeoutOption{duration: d}
}

func resolveBinaryPath(binaryPath string, abs func(string) (string, error)) string {
	if binaryPath == "" || filepath.IsAbs(binaryPath) || !hasPathSeparator(binaryPath) {
		return binaryPath
	}

	absPath, err := abs(binaryPath)
	if err != nil {
		return binaryPath
	}

	return absPath
}

func hasPathSeparator(path string) bool {
	return strings.ContainsRune(path, filepath.Separator) || strings.ContainsRune(path, '/')
}

func newRunConfig(binary *Binary, opts []RunOption) *runConfig {
	cfg := &runConfig{timeout: defaultRunTimeout}

	for _, opt := range opts {
		if opt != nil {
			opt.applyRun(cfg)
		}
	}

	if cfg.workDir == "" {
		cfg.workDir = binary.workDir
	}

	if cfg.timeout == 0 {
		cfg.timeout = defaultRunTimeout
	}

	return cfg
}

func newRunCommand(
	ctx context.Context, binaryPath string, args []string, cfg *runConfig,
	stdout, stderr io.Writer, coverDir string,
) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binaryPath, args...) //nolint:gosec // args are from test config
	cmd.WaitDelay = min(cfg.timeout, maxRunWaitDelay)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	cmd.Env = append(append(os.Environ(), cfg.env...), "GOCOVERDIR="+coverDir)
	cmd.Dir = cfg.workDir

	return cmd
}

func validateBuildConfigError(cfg *buildConfig) error {
	if cfg.importPath == "" {
		return errBuildBinaryRequiresImportPath
	}

	if strings.HasPrefix(cfg.importPath, "-") {
		return fmt.Errorf("invalid importPath %q: %w", cfg.importPath, errBuildBinaryFlagImportPath)
	}

	return validateBuildArgs(cfg.buildArgs)
}

func validateBuildArgs(args []string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}

		name, value, hasValue, isFlag := parseBuildFlagToken(arg)
		if !isFlag {
			continue
		}

		if isDisallowedBuildFlag(name, value, hasValue) {
			return fmt.Errorf("invalid build arg %q: %w", arg, errBuildBinaryConflictingArg)
		}

		if !hasValue && isValueTakingBuildFlag(name) {
			i++
		}
	}

	return nil
}

func parseBuildFlagToken(arg string) (string, string, bool, bool) {
	trimmed, ok := strings.CutPrefix(arg, "-")
	if !ok {
		return "", "", false, false
	}

	trimmed, _ = strings.CutPrefix(trimmed, "-")
	if trimmed == "" || strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "=") {
		return "", "", false, false
	}

	name, value, hasValue := strings.Cut(trimmed, "=")

	return name, value, hasValue, true
}

func isDisallowedBuildFlag(name, value string, hasValue bool) bool {
	switch name {
	case "o":
		return true
	case "cover":
		if !hasValue {
			return false
		}

		enabled, err := strconv.ParseBool(value)

		return err != nil || !enabled
	default:
		return false
	}
}

func isValueTakingBuildFlag(name string) bool {
	switch name {
	case "C", "asmflags", "buildmode", "compiler", "covermode", "coverpkg",
		"debug-actiongraph", "debug-runtime-trace", "debug-trace",
		"gccgoflags", "gcflags", "installsuffix", "ldflags",
		"mod", "modfile", "overlay", "p", "pgo", "pkgdir", "tags", "toolexec":
		return true
	default:
		return false
	}
}

func validateRunConfig(tb testing.TB, cfg *runConfig) bool {
	tb.Helper()

	if slices.ContainsFunc(cfg.env, isGoCoverDirEnv) {
		tb.Fatalf("testastic: WithEnv must not include GOCOVERDIR, use WithCoverDir instead")

		return false
	}

	if cfg.timeout < 0 {
		tb.Fatalf("testastic: WithRunTimeout must not be negative")

		return false
	}

	return true
}

// testingContext extracts the test context from tb, falling back to
// [context.Background] when a custom [testing.TB] double returns nil.
func testingContext(tb testing.TB) context.Context {
	tb.Helper()

	ctx := tb.Context()
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

func binaryOutputName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}

	return base
}

func formatGoBuildError(err error, output []byte) string {
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return fmt.Sprintf("go build failed: %v", err)
	}

	return fmt.Sprintf("go build failed: %v\n%s", err, trimmed)
}

func runGoBuild(ctx context.Context, outputPath string, cfg *buildConfig) ([]byte, error) {
	args := make([]string, 0, 4+len(cfg.buildArgs)+1)
	args = append(args, "build", "-cover", "-o", outputPath)
	args = append(args, cfg.buildArgs...)
	args = append(args, cfg.importPath)

	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // args are from test config
	cmd.Dir = cfg.workDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("go build: %w", err)
	}

	return output, nil
}

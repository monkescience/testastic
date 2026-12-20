package testastic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Default configuration values for [Binary.Start].
const (
	defaultReadyTimeout    = 10 * time.Second
	defaultReadyInterval   = 100 * time.Millisecond
	defaultShutdownTimeout = 5 * time.Second
	maxTCPPort             = 65535
)

var (
	_ ReadyChecker = ReadyCheckFunc(nil)
	_ ReadyChecker = (*httpReadyChecker)(nil)

	errInvalidHTTPCheckPort = errors.New("HTTPCheck port must be between 1 and 65535")
)

// ReadyChecker determines whether a process is ready to accept work.
// Implementations are polled repeatedly by [Binary.Start] until they return
// true or the readiness timeout expires.
type ReadyChecker interface {
	Check(ctx context.Context) bool
}

// ReadyCheckFunc is an adapter to allow use of ordinary functions as [ReadyChecker].
// This follows the same pattern as [http.HandlerFunc] for [http.Handler].
type ReadyCheckFunc func(ctx context.Context) bool

// Check calls f(ctx).
func (f ReadyCheckFunc) Check(ctx context.Context) bool {
	return f(ctx)
}

type httpReadyChecker struct {
	url           string
	client        *http.Client
	validationErr error
}

// Check performs a single HTTP GET probe against the configured endpoint using
// ctx for cancellation and timeouts, returning true only on direct 2xx
// responses without following redirects.
func (c *httpReadyChecker) Check(ctx context.Context) bool {
	if c == nil || c.validationErr != nil || c.client == nil {
		return false
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return false
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return false
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	return resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices
}

// HTTPCheck returns a [ReadyChecker] that polls an HTTP endpoint until it
// returns a direct 2xx status code without following redirects. The endpoint is
// constructed as http://localhost:<port><path> (e.g., HTTPCheck(8080, "/health")),
// prepending "/" when a non-empty path lacks a leading slash. Each probe uses
// the readiness context directly for cancellation and timeouts. Passing a port
// outside 1..65535 fails [Binary.Start] immediately during validation, while
// direct Check calls return false.
func HTTPCheck(port int, path string) ReadyChecker {
	if port <= 0 || port > maxTCPPort {
		return &httpReadyChecker{
			validationErr: fmt.Errorf("%w, got %d", errInvalidHTTPCheckPort, port),
		}
	}

	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return &httpReadyChecker{
		url: fmt.Sprintf("http://localhost:%d%s", port, path),
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// BuildOption configures optional behavior for [BuildBinary] and
// [BuildBinaryMain]. Use [WithBuildArgs] or [WithWorkDir] to create options.
type BuildOption interface {
	applyBuild(cfg *buildConfig)
}

// ProcessOption configures optional behavior for [Binary.Start]. Use
// [WithArgs], [WithEnv], [WithPort], [WithReadyTimeout], [WithReadyInterval],
// [WithShutdownTimeout], [WithCoverDir], or [WithWorkDir] to create options.
type ProcessOption interface {
	applyProcess(cfg *processConfig)
}

// EnvOption configures environment variables for [Binary.Start] and
// [Binary.RunWithOptions].
type EnvOption interface {
	ProcessOption
	RunOption
}

// CoverDirOption configures the coverage data directory for [Binary.Start]
// and [Binary.RunWithOptions].
type CoverDirOption interface {
	ProcessOption
	RunOption
	isCoverDirOption()
}

// WorkDirOption configures the working directory for [BuildBinary],
// [BuildBinaryMain], [Binary.Start], and [Binary.RunWithOptions].
type WorkDirOption interface {
	BuildOption
	ProcessOption
	RunOption
}

// buildConfig holds configuration for `go build`.
type buildConfig struct {
	importPath string
	buildArgs  []string
	workDir    string
}

// processConfig holds configuration for process startup.
type processConfig struct {
	binaryPath      string
	args            []string
	env             []string
	port            int
	portSet         bool
	readyCheck      ReadyChecker
	readyTimeout    time.Duration
	readyInterval   time.Duration
	shutdownTimeout time.Duration
	coverDir        string
	workDir         string
}

type argsOption struct{ args []string }

func (o argsOption) applyProcess(c *processConfig) {
	c.args = append(c.args, o.args...)
}

type envOption struct{ env []string }

func (o envOption) applyProcess(c *processConfig) {
	c.env = append(c.env, o.env...)
}

func (o envOption) applyRun(c *runConfig) {
	c.env = append(c.env, o.env...)
}

type portOption struct{ port int }

func (o portOption) applyProcess(c *processConfig) {
	c.port = o.port
	c.portSet = true
}

type readyTimeoutOption struct{ duration time.Duration }

func (o readyTimeoutOption) applyProcess(c *processConfig) {
	c.readyTimeout = o.duration
}

type readyIntervalOption struct{ duration time.Duration }

func (o readyIntervalOption) applyProcess(c *processConfig) {
	c.readyInterval = o.duration
}

type shutdownTimeoutOption struct{ duration time.Duration }

func (o shutdownTimeoutOption) applyProcess(c *processConfig) {
	c.shutdownTimeout = o.duration
}

type coverDirOption struct{ dir string }

func (o coverDirOption) applyProcess(c *processConfig) {
	c.coverDir = o.dir
}

func (o coverDirOption) applyRun(c *runConfig) {
	c.coverDir = o.dir
}

func (coverDirOption) isCoverDirOption() {}

type buildArgsOption struct{ args []string }

func (o buildArgsOption) applyBuild(c *buildConfig) {
	c.buildArgs = append(c.buildArgs, o.args...)
}

type workDirOption struct{ dir string }

func (o workDirOption) applyBuild(c *buildConfig) {
	c.workDir = o.dir
}

func (o workDirOption) applyProcess(c *processConfig) {
	c.workDir = o.dir
}

func (o workDirOption) applyRun(c *runConfig) {
	c.workDir = o.dir
}

// WithArgs appends command-line arguments passed to the binary.
// Repeated calls append arguments in order.
func WithArgs(args ...string) ProcessOption {
	return argsOption{args: args}
}

// WithEnv appends additional environment variables in "KEY=VALUE" format for
// [Binary.Start] and [Binary.RunWithOptions]. Repeated calls append values in
// order after the current process environment. GOCOVERDIR is set automatically
// and must not be included here.
func WithEnv(env ...string) EnvOption {
	return envOption{env: env}
}

// WithPort sets the TCP port the process listens on.
// When set, [Process.URL] returns http://localhost:<port>.
// When not set, [Process.URL] returns an empty string.
func WithPort(port int) ProcessOption {
	return portOption{port: port}
}

// WithReadyTimeout sets how long to wait for the process to become ready.
// Default: 10 seconds.
func WithReadyTimeout(d time.Duration) ProcessOption {
	return readyTimeoutOption{duration: d}
}

// WithReadyInterval sets the polling interval between readiness checks.
// Default: 100 milliseconds.
func WithReadyInterval(d time.Duration) ProcessOption {
	return readyIntervalOption{duration: d}
}

// WithShutdownTimeout sets how long to wait after requesting shutdown before
// forcing termination and closing inherited output pipes. On Windows, the
// process is terminated immediately because Go cannot deliver a graceful
// interrupt.
// Default: 5 seconds.
func WithShutdownTimeout(d time.Duration) ProcessOption {
	return shutdownTimeoutOption{duration: d}
}

// WithCoverDir overrides the directory where coverage data files are written
// for [Binary.Start] and [Binary.RunWithOptions]. Missing directories are
// created automatically before launching the subprocess.
// Default: a subdirectory created under t.TempDir(), or a per-run subdirectory
// under the shared coverage directory when [CollectSubprocessCoverage] is active.
func WithCoverDir(dir string) CoverDirOption {
	return coverDirOption{dir: dir}
}

// WithBuildArgs appends additional arguments passed to `go build`
// (e.g., "-ldflags", "-tags"). Repeated calls append arguments in order.
// The flags -cover and -o are managed automatically and must not be overridden
// here.
func WithBuildArgs(args ...string) BuildOption {
	return buildArgsOption{args: args}
}

// WithWorkDir sets the working directory for [BuildBinary],
// [BuildBinaryMain], [Binary.Start], and [Binary.RunWithOptions].
// Default: the active process working directory.
func WithWorkDir(dir string) WorkDirOption {
	return workDirOption{dir: dir}
}

// Process represents a running process with coverage instrumentation.
// It is created by [Binary.Start] and should not be constructed directly.
type Process struct {
	tb           testing.TB
	cmd          *exec.Cmd
	cancel       context.CancelFunc
	baseURL      string
	coverDir     string
	stdout       *capturedOutput
	stderr       *capturedOutput
	exited       chan struct{}
	mu           sync.Mutex
	stopped      bool
	outputLogged bool
}

func newProcessConfig(opts []ProcessOption) *processConfig {
	cfg := &processConfig{}

	for _, opt := range opts {
		if opt != nil {
			opt.applyProcess(cfg)
		}
	}

	return cfg
}

func newBuildConfig(opts []BuildOption) *buildConfig {
	cfg := &buildConfig{}

	for _, opt := range opts {
		if opt != nil {
			opt.applyBuild(cfg)
		}
	}

	return cfg
}

func startProcess(ctx context.Context, tb testing.TB, cfg *processConfig) *Process {
	tb.Helper()

	if !validateProcessConfig(tb, cfg) {
		return nil
	}

	applyProcessDefaults(cfg)

	coverDir := setupCoverDir(tb, cfg.coverDir)
	if coverDir == "" {
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	proc := &Process{
		tb:       tb,
		cancel:   cancel,
		baseURL:  formatBaseURL(cfg.port),
		coverDir: coverDir,
		stdout:   &capturedOutput{},
		stderr:   &capturedOutput{},
		exited:   make(chan struct{}),
	}

	//nolint:gosec // args are from test config, not user input
	proc.cmd = exec.CommandContext(ctx, cfg.binaryPath, cfg.args...)
	proc.cmd.Cancel = func() error {
		return interruptProcess(proc.cmd.Process)
	}
	proc.cmd.WaitDelay = cfg.shutdownTimeout
	proc.cmd.Stdout = proc.stdout
	proc.cmd.Stderr = proc.stderr

	proc.cmd.Env = append(append(os.Environ(), cfg.env...), "GOCOVERDIR="+coverDir)

	if cfg.workDir != "" {
		proc.cmd.Dir = cfg.workDir
	}

	err := proc.cmd.Start()
	if err != nil {
		cancel()
		tb.Fatalf("testastic: failed to start process: %v", err)

		return nil
	}

	go func() {
		_ = proc.cmd.Wait()
		close(proc.exited)
	}()

	tb.Cleanup(proc.Stop)
	waitForReady(ctx, tb, proc, cfg)

	return proc
}

// URL returns the base URL of the running process (e.g., "http://localhost:8080").
// Returns an empty string when [WithPort] is not set or the receiver is nil.
func (p *Process) URL() string {
	if p == nil {
		return ""
	}

	return p.baseURL
}

// CoverDir returns the path to the directory containing raw coverage data files,
// or an empty string when the receiver is nil.
// Use `go tool covdata` to process the files:
//
//	go tool covdata textfmt -i=<coverdir> -o=coverage.out
func (p *Process) CoverDir() string {
	if p == nil {
		return ""
	}

	return p.coverDir
}

// Stop cancels the process context to shut the process down. On Unix it sends
// SIGTERM and the process has until ShutdownTimeout to exit gracefully, writing
// coverage data to CoverDir. On Windows, the process is terminated immediately
// because Go cannot deliver a graceful interrupt, so coverage data may not be
// flushed.
//
// Stop is idempotent and a no-op for nil receivers, so calling it multiple
// times is safe. It is called automatically by the t.Cleanup handler
// registered by [Binary.Start].
func (p *Process) Stop() {
	if p == nil {
		return
	}

	p.mu.Lock()

	if p.stopped {
		p.mu.Unlock()

		return
	}

	p.stopped = true
	p.mu.Unlock()

	p.cancel()
	<-p.exited

	p.logOutput()
}

func (p *Process) logOutput() {
	if !p.tb.Failed() {
		return
	}

	p.mu.Lock()
	alreadyLogged := p.outputLogged
	p.outputLogged = true
	p.mu.Unlock()

	if alreadyLogged {
		return
	}

	if p.stdout.Len() > 0 {
		p.tb.Logf("testastic: process stdout:\n%s", p.stdout.String())
	}

	if p.stderr.Len() > 0 {
		p.tb.Logf("testastic: process stderr:\n%s", p.stderr.String())
	}
}

func (p *Process) markOutputLogged() {
	p.mu.Lock()
	p.outputLogged = true
	p.mu.Unlock()
}

func validateProcessConfig(tb testing.TB, cfg *processConfig) bool {
	tb.Helper()

	if cfg.readyCheck == nil {
		tb.Fatalf("testastic: Binary.Start requires readyCheck")

		return false
	}

	if hc, ok := cfg.readyCheck.(*httpReadyChecker); ok && hc != nil && hc.validationErr != nil {
		tb.Fatalf("testastic: %v", hc.validationErr)

		return false
	}

	if slices.ContainsFunc(cfg.env, isGoCoverDirEnv) {
		tb.Fatalf("testastic: WithEnv must not include GOCOVERDIR; use WithCoverDir instead")

		return false
	}

	if cfg.portSet && (cfg.port <= 0 || cfg.port > maxTCPPort) {
		tb.Fatalf("testastic: WithPort must be between 1 and %d, got %d", maxTCPPort, cfg.port)

		return false
	}

	if cfg.readyTimeout < 0 {
		tb.Fatalf("testastic: WithReadyTimeout must not be negative")

		return false
	}

	if cfg.readyInterval < 0 {
		tb.Fatalf("testastic: WithReadyInterval must not be negative")

		return false
	}

	if cfg.shutdownTimeout < 0 {
		tb.Fatalf("testastic: WithShutdownTimeout must not be negative")

		return false
	}

	return true
}

func isGoCoverDirEnv(entry string) bool {
	key, _, ok := strings.Cut(entry, "=")

	return ok && strings.EqualFold(key, "GOCOVERDIR")
}

func applyProcessDefaults(cfg *processConfig) {
	if cfg.readyTimeout == 0 {
		cfg.readyTimeout = defaultReadyTimeout
	}

	if cfg.readyInterval == 0 {
		cfg.readyInterval = defaultReadyInterval
	}

	if cfg.shutdownTimeout == 0 {
		cfg.shutdownTimeout = defaultShutdownTimeout
	}
}

func formatBaseURL(port int) string {
	if port > 0 {
		return fmt.Sprintf("http://localhost:%d", port)
	}

	return ""
}

func setupCoverDir(tb testing.TB, coverDir string) string {
	tb.Helper()

	const dirPerm = 0o750

	if coverDir != "" {
		err := os.MkdirAll(coverDir, dirPerm)
		if err != nil {
			tb.Fatalf("testastic: failed to create coverage directory: %v", err)

			return ""
		}

		return coverDir
	}

	if shared := getSharedCoverDir(); shared != "" {
		// Per-run subdir avoids covmeta.<hash> race between parallel subprocesses.
		sub, err := os.MkdirTemp(shared, "run-*") //nolint:usetesting // must live under sharedCoverDir
		if err != nil {
			tb.Fatalf("testastic: failed to create per-run coverage directory: %v", err)

			return ""
		}

		return sub
	}

	coverDir = filepath.Join(tb.TempDir(), "coverage")

	err := os.MkdirAll(coverDir, dirPerm)
	if err != nil {
		tb.Fatalf("testastic: failed to create coverage directory: %v", err)

		return ""
	}

	return coverDir
}

type readyCheckResult struct {
	ready      bool
	panicValue any
	panicked   bool
	returned   bool
}

func runReadyCheck(ctx context.Context, checker ReadyChecker, done <-chan struct{}) <-chan readyCheckResult {
	results := make(chan readyCheckResult)

	go func() {
		result := readyCheckResult{}

		defer func() {
			select {
			case results <- result:
			case <-done:
				if result.panicked {
					panic(result.panicValue)
				}
			}
		}()

		func() {
			defer func() {
				result.panicValue = recover()
			}()

			result.ready = checker.Check(ctx)
			result.returned = true
		}()

		result.panicked = !result.returned
	}()

	return results
}

func waitForReady(ctx context.Context, tb testing.TB, proc *Process, cfg *processConfig) {
	tb.Helper()

	readyCtx, cancel := context.WithTimeout(ctx, cfg.readyTimeout)
	defer cancel()

	done := make(chan struct{})
	defer close(done)

	ticker := time.NewTicker(cfg.readyInterval)
	defer ticker.Stop()

	for {
		if processExitedBeforeReady(tb, proc) {
			return
		}

		select {
		case res := <-runReadyCheck(readyCtx, cfg.readyCheck, done):
			if res.panicked {
				panic(res.panicValue)
			}

			if !res.returned {
				runtime.Goexit()
			}

			if res.ready {
				return
			}
		case <-proc.exited:
			reportProcessExitedBeforeReady(tb, proc)

			return
		case <-readyCtx.Done():
			reportProcessNotReady(tb, proc, cfg.readyTimeout)

			return
		}

		select {
		case <-ticker.C:
		case <-readyCtx.Done():
			reportProcessNotReady(tb, proc, cfg.readyTimeout)

			return
		case <-proc.exited:
			reportProcessExitedBeforeReady(tb, proc)

			return
		}
	}
}

func processExitedBeforeReady(tb testing.TB, proc *Process) bool {
	tb.Helper()

	select {
	case <-proc.exited:
		reportProcessExitedBeforeReady(tb, proc)

		return true
	default:
		return false
	}
}

func reportProcessExitedBeforeReady(tb testing.TB, proc *Process) {
	tb.Helper()
	proc.markOutputLogged()
	tb.Fatalf(
		"testastic: process exited before becoming ready\nstdout:\n%s\nstderr:\n%s",
		proc.stdout.String(), proc.stderr.String(),
	)
}

func reportProcessNotReady(tb testing.TB, proc *Process, timeout time.Duration) {
	tb.Helper()
	proc.markOutputLogged()
	tb.Fatalf(
		"testastic: process not ready after %v\nstdout:\n%s\nstderr:\n%s",
		timeout, proc.stdout.String(), proc.stderr.String(),
	)
}

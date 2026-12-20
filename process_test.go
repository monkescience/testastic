package testastic_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkescience/testastic"
	"github.com/monkescience/testastic/testdata/buildhelper"
)

// processMockT implements testing.TB for process tests.
// Unlike mockT, it calls runtime.Goexit in Fatalf to mirror testing.T.Fatalf
// behavior in process lifecycle tests.
type processMockT struct {
	testing.TB
	mu       sync.Mutex
	failed   bool
	fatal    bool
	message  string
	logs     []string
	cleanups []func()
	tempDirs []string
}

func newProcessMockT() *processMockT {
	return &processMockT{}
}

func (m *processMockT) Helper() {}

func (m *processMockT) Context() context.Context { return context.Background() }

func (m *processMockT) Fatalf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.failed = true
	m.fatal = true
	m.message = fmt.Sprintf(format, args...)

	runtime.Goexit()
}

func (m *processMockT) Errorf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.failed = true
	m.message = fmt.Sprintf(format, args...)
}

func (m *processMockT) Logf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logs = append(m.logs, fmt.Sprintf(format, args...))
}

func (m *processMockT) Log(...any) {}

func (m *processMockT) Name() string { return "processMockT" }

func (m *processMockT) Failed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.failed
}

func (m *processMockT) Cleanup(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.cleanups = append(m.cleanups, f)
}

func (m *processMockT) TempDir() string {
	dir, err := os.MkdirTemp("", "testastic-process-test-*")
	if err != nil {
		panic(fmt.Sprintf("TempDir: %v", err))
	}

	m.mu.Lock()
	m.tempDirs = append(m.tempDirs, dir)
	m.mu.Unlock()

	return dir
}

func (m *processMockT) cleanup() {
	m.mu.Lock()
	cleanups := m.cleanups
	dirs := m.tempDirs
	m.mu.Unlock()

	for _, cleanup := range slices.Backward(cleanups) {
		cleanup()
	}

	for _, d := range dirs {
		os.RemoveAll(d) //nolint:errcheck // best effort cleanup
	}
}

func (m *processMockT) result() (bool, string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.fatal, m.message
}

func (m *processMockT) loggedOutput() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return strings.Join(m.logs, "\n")
}

// runExpectingFatal runs fn in a separate goroutine so that runtime.Goexit
// from processMockT.Fatalf terminates only that goroutine.
func runExpectingFatal(fn func()) {
	done := make(chan struct{})

	go func() {
		defer close(done)

		fn()
	}()

	<-done
}

// testProcessPort tracks the next available port for test processes.
var testProcessPort = struct {
	mu   sync.Mutex
	next int
}{next: 18900}

func nextPort() int {
	testProcessPort.mu.Lock()
	defer testProcessPort.mu.Unlock()

	p := testProcessPort.next
	testProcessPort.next++

	return p
}

func doGet(t *testing.T, url string) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("failed to create GET request for %s: %v", url, err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s failed: %v", url, err)
	}

	return resp
}

func TestBinaryStart(t *testing.T) {
	t.Run("serves requests after startup", func(t *testing.T) {
		// given: a service binary built for this test
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		// when: starting the service and making a request
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/data")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		// then: the response matches the expected JSON
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		var got map[string]any

		err := json.NewDecoder(resp.Body).Decode(&got)
		if err != nil {
			t.Fatalf("failed to decode /data JSON: %v", err)
		}

		want := map[string]any{
			"message": "hello",
			"version": "1.0.0",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got /data payload %#v, want %#v", got, want)
		}
	})

	t.Run("bounds stdout and stderr captured after readiness", func(t *testing.T) {
		// given: a running service configured to emit more than the per-stream capture limit
		const (
			captureBytes     = 1 << 20
			truncationMarker = "\n...[output truncated after 1048576 bytes]"
		)

		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		mt := newProcessMockT()
		defer mt.cleanup()

		proc := binary.Start(mt,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port), "OUTPUT_BYTES=2097152"),
		)

		// when: the ready service emits large output and failed-test cleanup logs it
		resp := doGet(t, proc.URL()+"/emit")
		resp.Body.Close() //nolint:errcheck // test cleanup
		mt.Errorf("force process output logging")
		proc.Stop()

		// then: both captured streams are bounded and report truncation
		output := mt.loggedOutput()
		if got := strings.Count(output, truncationMarker); got != 2 {
			t.Errorf("got %d truncation markers, want 2", got)
		}

		maxLen := 2*(captureBytes+len(truncationMarker)) + 256
		if len(output) >= maxLen {
			t.Errorf("logged output length %d exceeded bound %d", len(output), maxLen)
		}
	})

	t.Run("collects coverage data", func(t *testing.T) {
		// given: a running service with coverage instrumentation
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: making a request and stopping the process to flush coverage
		resp := doGet(t, proc.URL()+"/data")
		resp.Body.Close() //nolint:errcheck // test cleanup
		proc.Stop()

		// then: coverage data is written and contains actual counter data
		cmd := exec.CommandContext(t.Context(), "go", "tool", "covdata", "percent", "-i="+proc.CoverDir())

		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("covdata percent failed: %v\n%s", err, output)
		}

		if len(output) == 0 {
			t.Error("expected non-empty covdata percent output")
		}
	})

	t.Run("pre-built binary", func(t *testing.T) {
		// given: a manually built coverage-instrumented binary
		outputName := "testservice"

		if runtime.GOOS == "windows" {
			outputName = "testservice.exe"
		}

		binaryPath := filepath.Join(t.TempDir(), outputName)
		cmd := exec.CommandContext(t.Context(), "go", "build", "-cover", "-o", binaryPath, "./testdata/testservice")

		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("manual build failed: %s", output)
		}

		port := nextPort()

		// when: starting from a pre-built binary
		proc := testastic.NewBinary(binaryPath).Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup

		// then: the process responds successfully
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("custom ready check func", func(t *testing.T) {
		// given: a config with a custom ReadyCheckFunc
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		// when: starting with a ReadyCheckFunc
		proc := binary.Start(t,
			testastic.ReadyCheckFunc(func(ctx context.Context) bool {
				client := &http.Client{Timeout: 500 * time.Millisecond}

				req, err := http.NewRequestWithContext(
					ctx, http.MethodGet, fmt.Sprintf("http://localhost:%d/health", port), nil,
				)
				if err != nil {
					return false
				}

				resp, err := client.Do(req)
				if err != nil {
					return false
				}

				_ = resp.Body.Close()

				return resp.StatusCode == http.StatusOK
			}),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup

		// then: the process is reachable
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("port-less process with ready func", func(t *testing.T) {
		// given: a config without a port, using a custom ReadyCheckFunc
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		// when: starting without Port
		proc := binary.Start(t,
			testastic.ReadyCheckFunc(func(ctx context.Context) bool {
				req, err := http.NewRequestWithContext(
					ctx, http.MethodGet, fmt.Sprintf("http://localhost:%d/health", port), nil,
				)
				if err != nil {
					return false
				}

				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					return false
				}

				_ = resp.Body.Close()

				return resp.StatusCode == http.StatusOK
			}),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// then: URL returns empty and the process is running
		if proc.URL() != "" {
			t.Errorf("got URL %q, want empty", proc.URL())
		}
	})

	t.Run("stop is idempotent", func(t *testing.T) {
		// given: a running process
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: calling Stop twice
		proc.Stop()
		proc.Stop()

		// then: no panic occurs (test passes)
	})

	t.Run("detects early exit", func(t *testing.T) {
		// given: a process that exits immediately on startup
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		mt := newProcessMockT()
		defer mt.cleanup()

		port := nextPort()

		// when: starting the process
		runExpectingFatal(func() {
			binary.Start(mt,
				testastic.HTTPCheck(port, "/health"),
				testastic.WithPort(port),
				testastic.WithEnv(fmt.Sprintf("PORT=%d", port), "EXIT_EARLY=true"),
				testastic.WithReadyTimeout(5*time.Second),
			)
		})

		// then: the test fails with an early exit message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected early exit to fail fatally")
		}

		if !strings.Contains(msg, "process exited before becoming ready") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("reports build failure", func(t *testing.T) {
		// given: a config pointing to a nonexistent package
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: building the binary
		runExpectingFatal(func() {
			testastic.BuildBinary(mt, "./nonexistent/package")
		})

		// then: the test fails with a build error
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected build failure to fail fatally")
		}

		if !strings.Contains(msg, "go build failed") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("custom cover dir", func(t *testing.T) {
		// given: a config with an explicit CoverDir
		port := nextPort()
		coverDir := filepath.Join(t.TempDir(), "my-coverage")

		err := os.MkdirAll(coverDir, 0o750)
		if err != nil {
			t.Fatalf("failed to create coverDir: %v", err)
		}

		binary := testastic.BuildBinary(t, "./testdata/testservice")

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithCoverDir(coverDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: making a request and stopping to flush coverage
		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup
		proc.Stop()

		// then: the returned CoverDir matches and contains coverage data
		if proc.CoverDir() != coverDir {
			t.Errorf("got CoverDir %q, want %q", proc.CoverDir(), coverDir)
		}

		entries, err := os.ReadDir(coverDir)
		if err != nil {
			t.Fatalf("failed to read coverDir: %v", err)
		}

		if len(entries) == 0 {
			t.Error("expected coverage data entries in coverDir")
		}
	})

	t.Run("only exposes the fixture test environment variable", func(t *testing.T) {
		// given: a process with a fixed fixture value and an inherited secret
		t.Setenv("TESTASTIC_PARENT_SECRET", "parent-only-secret")

		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port), "TESTASTIC_TEST_VALUE=hello-from-test"),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: trying to select the inherited secret through the fixture endpoint
		resp := doGet(t, proc.URL()+"/env?key=TESTASTIC_PARENT_SECRET")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /env response: %v", err)
		}

		// then: only the fixed fixture value is exposed
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		if string(body) != "hello-from-test" {
			t.Errorf("got body %q, want %q", string(body), "hello-from-test")
		}
	})

	t.Run("args are passed to the process", func(t *testing.T) {
		// given: a config with process arguments and env vars split across repeated options
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithArgs("--mode=test"),
			testastic.WithArgs("--feature=alpha"),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithEnv("TESTASTIC_TEST_VALUE=appended-env"),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: querying the process for its arguments and env
		resp := doGet(t, proc.URL()+"/args")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /args response: %v", err)
		}

		// then: the process receives all appended arguments and environment variables
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		var gotArgs []string

		err = json.Unmarshal(body, &gotArgs)
		if err != nil {
			t.Fatalf("failed to decode /args JSON: %v", err)
		}

		wantArgs := []string{"--mode=test", "--feature=alpha"}
		if !slices.Equal(gotArgs, wantArgs) {
			t.Errorf("got args %v, want %v", gotArgs, wantArgs)
		}

		envResp := doGet(t, proc.URL()+"/env")
		defer envResp.Body.Close() //nolint:errcheck // test cleanup

		envBody, err := io.ReadAll(envResp.Body)
		if err != nil {
			t.Fatalf("failed to read /env response: %v", err)
		}

		if !strings.Contains(string(envBody), "appended-env") {
			t.Errorf("expected /env response to contain %q, got %q", "appended-env", string(envBody))
		}
	})

	t.Run("build args are passed to go build", func(t *testing.T) {
		// given: a config with build-time ldflags split across repeated WithBuildArgs options
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice",
			testastic.WithBuildArgs("-ldflags"),
			testastic.WithBuildArgs("-X main.buildStamp=custom-build-stamp"),
		)

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: querying the process for its build stamp
		resp := doGet(t, proc.URL()+"/build-info")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /build-info response: %v", err)
		}

		// then: the build-time value is embedded in the binary
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		if string(body) != "custom-build-stamp" {
			t.Errorf("got build stamp %q, want %q", string(body), "custom-build-stamp")
		}
	})

	t.Run("work dir is used for build and process", func(t *testing.T) {
		// given: a config with a custom working directory inside the repo
		port := nextPort()
		workDir := filepath.Join(".", "testdata")
		binary := testastic.BuildBinary(t, "./testservice",
			testastic.WithWorkDir(workDir),
		)

		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		// when: querying the process for its working directory
		resp := doGet(t, proc.URL()+"/cwd")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /cwd response: %v", err)
		}

		// then: the process runs in the configured working directory
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		wantSuffix := string(filepath.Separator) + "testdata"
		if !strings.HasSuffix(string(body), wantSuffix) {
			t.Errorf("expected cwd %q to end with %q", string(body), wantSuffix)
		}
	})

	t.Run("honors t.Chdir when WithWorkDir is omitted", func(t *testing.T) {
		// given: a service binary built without WithWorkDir and a temp directory set via t.Chdir
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")
		tempDir := t.TempDir()

		tempDirInfo, err := os.Stat(tempDir)
		if err != nil {
			t.Fatalf("failed to stat temp dir: %v", err)
		}

		t.Chdir(tempDir)

		// when: starting the process without WithWorkDir and querying its working directory
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/cwd")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /cwd response: %v", err)
		}

		// then: the process runs in the active temp directory
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		actualDirInfo, err := os.Stat(string(body))
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", string(body), err)
		}

		if !os.SameFile(tempDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", string(body), tempDir)
		}
	})

	t.Run("NewBinary honors t.Chdir when wrapped from another package", func(t *testing.T) {
		// given: a pre-built service binary wrapped from a helper package and a temp dir set via t.Chdir
		port := nextPort()
		built := testastic.BuildBinary(t, "./testdata/testservice")
		binary := buildhelper.NewBinary(built.Path())
		tempDir := t.TempDir()

		tempDirInfo, err := os.Stat(tempDir)
		if err != nil {
			t.Fatalf("failed to stat temp dir: %v", err)
		}

		t.Chdir(tempDir)

		// when: starting the wrapped binary without WithWorkDir
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/cwd")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /cwd response: %v", err)
		}

		// then: the process runs in the active temp directory
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		actualDirInfo, err := os.Stat(string(body))
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", string(body), err)
		}

		if !os.SameFile(tempDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", string(body), tempDir)
		}
	})

	t.Run("explicit WithWorkDir overrides t.Chdir", func(t *testing.T) {
		// given: a service binary with distinct t.Chdir and explicit WithWorkDir directories
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")
		chdirDir := t.TempDir()
		customDir := t.TempDir()

		customDirInfo, err := os.Stat(customDir)
		if err != nil {
			t.Fatalf("failed to stat custom dir: %v", err)
		}

		t.Chdir(chdirDir)

		// when: starting the process with an explicit WithWorkDir override
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithWorkDir(customDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/cwd")
		defer resp.Body.Close() //nolint:errcheck // test cleanup

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read /cwd response: %v", err)
		}

		// then: the process runs in the explicit WithWorkDir directory
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want %d", resp.StatusCode, http.StatusOK)
		}

		actualDirInfo, err := os.Stat(string(body))
		if err != nil {
			t.Fatalf("failed to stat actual dir %q: %v", string(body), err)
		}

		if !os.SameFile(customDirInfo, actualDirInfo) {
			t.Errorf("got cwd %q, want same file as %q", string(body), customDir)
		}
	})

	t.Run("pre-cancelled context", func(t *testing.T) {
		// given: a test double whose Context is already cancelled
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		port := nextPort()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		mt := newRunMockT(ctx)
		defer mt.cleanup()

		// when: starting the process with the cancelled test context
		runExpectingFatal(func() {
			binary.Start(mt,
				testastic.HTTPCheck(port, "/health"),
				testastic.WithPort(port),
				testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
				testastic.WithReadyTimeout(2*time.Second),
			)
		})

		// then: the test fails (process never becomes ready)
		fatal, _ := mt.result()
		if !fatal {
			t.Error("expected pre-cancelled context to fail fatally")
		}
	})

	t.Run("context timeout during readiness", func(t *testing.T) {
		// given: a test double whose Context expires before the process can become ready
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		port := nextPort()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		mt := newRunMockT(ctx)
		defer mt.cleanup()

		// when: starting a slow process with a short test context timeout
		runExpectingFatal(func() {
			binary.Start(mt,
				testastic.HTTPCheck(port, "/health"),
				testastic.WithPort(port),
				testastic.WithEnv(fmt.Sprintf("PORT=%d", port), "SLOW_START=10s"),
				testastic.WithReadyTimeout(10*time.Second),
			)
		})

		// then: the test fails because the context expired during polling
		fatal, _ := mt.result()
		if !fatal {
			t.Error("expected context timeout during readiness to fail fatally")
		}
	})

	t.Run("cleanup stops process after readiness timeout", func(t *testing.T) {
		// given: a process that starts but never satisfies readiness
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		mt := newProcessMockT()
		defer mt.cleanup()

		port := nextPort()

		// when: startup fails during readiness polling
		runExpectingFatal(func() {
			binary.Start(mt,
				testastic.ReadyCheckFunc(func(context.Context) bool { return false }),
				testastic.WithPort(port),
				testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
				testastic.WithReadyTimeout(500*time.Millisecond),
				testastic.WithReadyInterval(10*time.Millisecond),
			)
		})

		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected readiness timeout to fail fatally")
		}

		if !strings.Contains(msg, "process not ready") {
			t.Errorf("unexpected error message: %s", msg)
		}

		mt.cleanup()

		// then: the registered cleanup stopped the process without relying on parent context cancellation
		deadline := time.Now().Add(2 * time.Second)
		stopped := !processResponds(t, port)

		if !stopped {
			ticker := time.NewTicker(25 * time.Millisecond)
			defer ticker.Stop()

			for time.Now().Before(deadline) {
				<-ticker.C

				if !processResponds(t, port) {
					stopped = true

					break
				}
			}
		}

		if !stopped {
			t.Errorf("process on port %d still responding after cleanup", port)
		}
	})
}

func TestBinaryStartReadyTimeoutBoundsChecker(t *testing.T) {
	// given: a readiness checker that blocks after inspecting its context
	mt := newProcessMockT()
	defer mt.cleanup()

	blocked := make(chan struct{})
	defer close(blocked)

	hasDeadline := make(chan bool, 1)

	// when: starting a process with a short readiness timeout
	runExpectingFatal(func() {
		testCLI.Start(mt,
			testastic.ReadyCheckFunc(func(ctx context.Context) bool {
				_, ok := ctx.Deadline()
				hasDeadline <- ok

				<-blocked

				return false
			}),
			testastic.WithArgs("sleep", "2s"),
			testastic.WithReadyTimeout(100*time.Millisecond),
			testastic.WithShutdownTimeout(100*time.Millisecond),
		)
	})

	// then: startup times out and the checker received a deadline
	fatal, msg := mt.result()
	if !fatal {
		t.Error("expected readiness timeout to fail fatally")
	}

	if !<-hasDeadline {
		t.Error("expected readiness checker context to have a deadline")
	}

	if !strings.Contains(msg, "process not ready after 100ms") {
		t.Errorf("unexpected error message: %s", msg)
	}
}

func processResponds(t *testing.T, port int) bool {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://localhost:%d/health", port), nil)
	if err != nil {
		return false
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}

	resp.Body.Close() //nolint:errcheck // test cleanup

	return resp.StatusCode == http.StatusOK
}

func TestCollectSubprocessCoverage(t *testing.T) {
	t.Run("exported helper collects subprocess coverage through TestMain", func(t *testing.T) {
		// given: a harness package that uses CollectSubprocessCoverage in TestMain
		outputPath := filepath.Join(t.TempDir(), "process.out")
		cleanupPath := filepath.Join(t.TempDir(), "cleanup.txt")
		cmd := exec.CommandContext(t.Context(),
			"go", "test", "-count=1", "-run", "^TestHarnessCollectsProcessCoverage$", "./testdata/coverageharness",
		)

		cmd.Env = append(
			os.Environ(),
			"TESTASTIC_PROCESS_COVERAGE_OUT="+outputPath,
			"TESTASTIC_PROCESS_CLEANUP_MARK="+cleanupPath,
		)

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

		cleanupContent, cleanupErr := os.ReadFile(cleanupPath)
		if cleanupErr != nil {
			t.Fatalf("failed to read cleanup marker: %v", cleanupErr)
		}

		if string(cleanupContent) != "cleaned\n" {
			t.Errorf("got cleanup marker %q, want %q", string(cleanupContent), "cleaned\n")
		}
	})

	t.Run("produces text profile from subprocess coverage", func(t *testing.T) {
		// given: a coverage output path
		outputPath := filepath.Join(t.TempDir(), "process.out")
		port := nextPort()
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		// Use a mock testing.M-like flow: set shared dir, run process, convert.
		// We can't use CollectSubprocessCoverage directly (needs *testing.M),
		// so we test the same flow manually.
		sharedDir := filepath.Join(t.TempDir(), "shared-coverage")

		err := os.MkdirAll(sharedDir, 0o750)
		if err != nil {
			t.Fatalf("failed to create shared coverage dir: %v", err)
		}

		// when: starting a process with WithCoverDir pointing to the shared dir
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithCoverDir(sharedDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/data")
		resp.Body.Close() //nolint:errcheck // test cleanup
		proc.Stop()

		// then: converting coverage produces a valid text profile
		cmd := exec.CommandContext(t.Context(), "go", "tool", "covdata", "textfmt",
			"-i="+sharedDir, "-o="+outputPath)

		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("covdata textfmt failed: %s", output)
		}

		content, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatalf("failed to read coverage profile: %v", err)
		}

		if len(content) == 0 {
			t.Error("expected non-empty coverage profile")
		}

		if !strings.HasPrefix(string(content), "mode:") {
			t.Errorf("expected coverage profile to start with 'mode:', got %q", string(content))
		}
	})
}

func TestBinaryStart_validation(t *testing.T) {
	readyCheck := testastic.ReadyCheckFunc(func(context.Context) bool { return true })

	t.Run("requires import path for BuildBinary", func(t *testing.T) {
		// given: a missing import path
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: building a binary without an import path
		runExpectingFatal(func() {
			testastic.BuildBinary(mt, "")
		})

		// then: the test fails with a missing import path message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected empty importPath to fail fatally")
		}

		if !strings.Contains(msg, "requires importPath") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("requires binary path for NewBinary", func(t *testing.T) {
		// given: a NewBinary with an empty path
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting a binary with an empty path
		runExpectingFatal(func() {
			testastic.NewBinary("").Start(mt, readyCheck)
		})

		// then: the test fails with an empty binary path message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected empty binary path to fail fatally")
		}

		if !strings.Contains(msg, "binary path is empty") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("requires ready check", func(t *testing.T) {
		// given: a nil ready check
		mt := newProcessMockT()
		defer mt.cleanup()

		var nilReadyCheck testastic.ReadyChecker

		// when: starting a process without a ready check
		runExpectingFatal(func() {
			testCLI.Start(mt, nilReadyCheck)
		})

		// then: the test fails with a missing ready check message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected nil readyCheck to fail fatally")
		}

		if !strings.Contains(msg, "requires readyCheck") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("rejects negative ready timeout", func(t *testing.T) {
		// given: a config with a negative ReadyTimeout
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting the process
		runExpectingFatal(func() {
			testCLI.Start(mt,
				readyCheck,
				testastic.WithReadyTimeout(-1*time.Second),
			)
		})

		// then: the test fails with a negative timeout message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected negative WithReadyTimeout to fail fatally")
		}

		if !strings.Contains(msg, "WithReadyTimeout must not be negative") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("rejects negative ready interval", func(t *testing.T) {
		// given: a config with a negative ReadyInterval
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting the process
		runExpectingFatal(func() {
			testCLI.Start(mt,
				readyCheck,
				testastic.WithReadyInterval(-100*time.Millisecond),
			)
		})

		// then: the test fails with a negative interval message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected negative WithReadyInterval to fail fatally")
		}

		if !strings.Contains(msg, "WithReadyInterval must not be negative") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("rejects negative shutdown timeout", func(t *testing.T) {
		// given: a config with a negative ShutdownTimeout
		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting the process
		runExpectingFatal(func() {
			testCLI.Start(mt,
				readyCheck,
				testastic.WithShutdownTimeout(-1*time.Second),
			)
		})

		// then: the test fails with a negative timeout message
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected negative WithShutdownTimeout to fail fatally")
		}

		if !strings.Contains(msg, "WithShutdownTimeout must not be negative") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})

	t.Run("rejects invalid port values", func(t *testing.T) {
		for _, port := range []int{-1, 0, 65536} {
			// given: an out-of-range port passed to WithPort
			mt := newProcessMockT()

			// when: starting the process with the invalid port
			runExpectingFatal(func() {
				testCLI.Start(mt, readyCheck, testastic.WithPort(port))
			})

			// then: Start fails fatally with a port range message
			fatal, msg := mt.result()
			mt.cleanup()

			if !fatal {
				t.Errorf("port %d: expected WithPort to fail fatally", port)
			}

			if !strings.Contains(msg, "WithPort must be between 1 and 65535") {
				t.Errorf("port %d: unexpected error message: %s", port, msg)
			}
		}
	})
}

func TestBinaryStart_validationNonExitingTB(t *testing.T) {
	t.Parallel()

	readyCheck := testastic.ReadyCheckFunc(func(context.Context) bool { return true })
	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "file")

	blockedCoverDir := filepath.Join(blocker, "child")

	tests := []struct {
		name        string
		binary      *testastic.Binary
		readyCheck  testastic.ReadyChecker
		opts        []testastic.ProcessOption
		wantMessage string
	}{
		{
			name:        "empty binary path",
			binary:      testastic.NewBinary(""),
			readyCheck:  readyCheck,
			wantMessage: "binary path is empty",
		},
		{
			name:        "nil ready check with additional invalid options",
			binary:      testCLI,
			readyCheck:  nil,
			opts:        []testastic.ProcessOption{testastic.WithPort(0), testastic.WithReadyTimeout(-time.Second)},
			wantMessage: "requires readyCheck",
		},
		{
			name:        "invalid HTTPCheck port 0",
			binary:      testCLI,
			readyCheck:  testastic.HTTPCheck(0, "/health"),
			wantMessage: "HTTPCheck port must be between 1 and 65535",
		},
		{
			name:        "invalid HTTPCheck port 70000",
			binary:      testCLI,
			readyCheck:  testastic.HTTPCheck(70000, "/health"),
			wantMessage: "HTTPCheck port must be between 1 and 65535",
		},
		{
			name:        "GOCOVERDIR in WithEnv",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithEnv("GOCOVERDIR=/tmp/cover")},
			wantMessage: "must not include GOCOVERDIR",
		},
		{
			name:       "malformed GOCOVERDIR without equals passes env guard",
			binary:     testCLI,
			readyCheck: readyCheck,
			opts: []testastic.ProcessOption{
				testastic.WithEnv("GOCOVERDIR"),
				testastic.WithReadyTimeout(-time.Second),
			},
			wantMessage: "WithReadyTimeout must not be negative",
		},
		{
			name:       "malformed entry with empty key passes env guard",
			binary:     testCLI,
			readyCheck: readyCheck,
			opts: []testastic.ProcessOption{
				testastic.WithEnv("=value"),
				testastic.WithReadyTimeout(-time.Second),
			},
			wantMessage: "WithReadyTimeout must not be negative",
		},
		{
			name:        "invalid port",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithPort(0)},
			wantMessage: "WithPort must be between 1 and 65535",
		},
		{
			name:        "negative ready timeout",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithReadyTimeout(-time.Second)},
			wantMessage: "WithReadyTimeout must not be negative",
		},
		{
			name:        "negative ready interval",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithReadyInterval(-time.Second)},
			wantMessage: "WithReadyInterval must not be negative",
		},
		{
			name:        "negative shutdown timeout",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithShutdownTimeout(-time.Second)},
			wantMessage: "WithShutdownTimeout must not be negative",
		},
		{
			name:        "blocked cover dir",
			binary:      testCLI,
			readyCheck:  readyCheck,
			opts:        []testastic.ProcessOption{testastic.WithCoverDir(blockedCoverDir)},
			wantMessage: "failed to create coverage directory",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a non-exiting testing.TB double and an invalid Binary.Start configuration
			mt := newBuildValidationMockT(t)

			var proc *testastic.Process

			// when: calling Binary.Start with the invalid configuration
			assertNoPanic(t, func() {
				proc = tc.binary.Start(mt, tc.readyCheck, tc.opts...)
			})

			// then: Start records one fatal failure, returns nil, and does not create a temp dir or register cleanup
			if !mt.fatal {
				t.Error("expected Binary.Start to fail fatally")
			}

			if mt.fatalCalls != 1 {
				t.Errorf("got %d Fatalf calls, want 1", mt.fatalCalls)
			}

			if proc != nil {
				t.Errorf("expected nil Process, got %v", proc)
			}

			if mt.tempDirCalls != 0 {
				t.Errorf("got %d TempDir calls, want 0", mt.tempDirCalls)
			}

			if mt.cleanupCalls != 0 {
				t.Errorf("got %d Cleanup calls, want 0", mt.cleanupCalls)
			}

			if !strings.Contains(mt.message, tc.wantMessage) {
				t.Errorf("unexpected error message: %s", mt.message)
			}
		})
	}
}

func TestBuildBinary_ErrorWithoutStderr(t *testing.T) {
	t.Parallel()

	// given: a nonexistent working directory so exec fails before go produces output
	mt := newProcessMockT()
	defer mt.cleanup()

	missingDir := filepath.Join(t.TempDir(), "does-not-exist")

	// when: building a binary with that invalid working directory
	runExpectingFatal(func() {
		testastic.BuildBinary(mt, "./testdata/testcli", testastic.WithWorkDir(missingDir))
	})

	// then: the fatal error includes the underlying OS error instead of an empty message
	fatal, msg := mt.result()
	if !fatal {
		t.Error("expected BuildBinary with missing work dir to fail fatally")
	}

	if !strings.Contains(msg, "go build failed:") {
		t.Errorf("expected 'go build failed:' in message, got: %s", msg)
	}

	if !strings.Contains(msg, "does-not-exist") {
		t.Errorf("expected missing dir name in message, got: %s", msg)
	}
}

func TestBinary_NilReceiver(t *testing.T) {
	t.Parallel()

	t.Run("Path and Cleanup are safe no-ops", func(t *testing.T) {
		t.Parallel()

		// given: a nil *testastic.Binary pointer
		var nilBin *testastic.Binary

		// when: calling Path and Cleanup on the nil receiver
		// then: neither panics and Path returns empty string
		assertNoPanic(t, func() {
			if got := nilBin.Path(); got != "" {
				t.Errorf("got nilBin.Path()=%q, want empty", got)
			}

			nilBin.Cleanup()
		})
	})

	t.Run("Start fails fatally and returns nil on non-exiting testing.TB", func(t *testing.T) {
		t.Parallel()

		// given: a nil *testastic.Binary pointer and a non-exiting testing.TB double
		var nilBin *testastic.Binary

		mt := &mockT{}
		readyCheck := testastic.ReadyCheckFunc(func(context.Context) bool { return true })

		var proc *testastic.Process

		// when: calling Start on the nil receiver
		assertNoPanic(t, func() {
			proc = nilBin.Start(mt, readyCheck)
		})

		// then: Start records a fatal failure, returns nil, and does not panic
		if !mt.fatal {
			t.Error("expected nil Binary.Start to fail fatally")
		}

		if proc != nil {
			t.Errorf("expected nil Process, got %v", proc)
		}

		if !strings.Contains(mt.message, "binary path is empty") {
			t.Errorf("unexpected error message: %s", mt.message)
		}
	})

	t.Run("RunWithOptions fails fatally and returns nil on non-exiting testing.TB", func(t *testing.T) {
		t.Parallel()

		// given: a nil *testastic.Binary pointer and a non-exiting testing.TB double
		var nilBin *testastic.Binary

		mt := &mockT{}

		var result *testastic.RunResult

		// when: calling RunWithOptions on the nil receiver
		assertNoPanic(t, func() {
			result = nilBin.RunWithOptions(mt, nil)
		})

		// then: RunWithOptions records a fatal failure, returns nil, and does not panic
		if !mt.fatal {
			t.Error("expected nil Binary.RunWithOptions to fail fatally")
		}

		if result != nil {
			t.Errorf("expected nil RunResult, got %v", result)
		}

		if !strings.Contains(mt.message, "binary path is empty") {
			t.Errorf("unexpected error message: %s", mt.message)
		}
	})

	t.Run("Run fails fatally and returns nil on non-exiting testing.TB", func(t *testing.T) {
		t.Parallel()

		// given: a nil *testastic.Binary pointer and a non-exiting testing.TB double
		var nilBin *testastic.Binary

		mt := &mockT{}

		var result *testastic.RunResult

		// when: calling Run on the nil receiver
		assertNoPanic(t, func() {
			result = nilBin.Run(mt, "stdout", "ignored")
		})

		// then: Run records a fatal failure, returns nil, and does not panic
		if !mt.fatal {
			t.Error("expected nil Binary.Run to fail fatally")
		}

		if result != nil {
			t.Errorf("expected nil RunResult, got %v", result)
		}

		if !strings.Contains(mt.message, "binary path is empty") {
			t.Errorf("unexpected error message: %s", mt.message)
		}
	})
}

func TestProcess_NilReceiver(t *testing.T) {
	t.Parallel()

	// given: a nil *testastic.Process pointer
	var (
		nilProc  *testastic.Process
		gotURL   string
		gotCover string
	)

	// when: calling URL, CoverDir, and Stop on the nil receiver
	assertNoPanic(t, func() {
		gotURL = nilProc.URL()
		gotCover = nilProc.CoverDir()
		nilProc.Stop()
	})

	// then: none panic and URL and CoverDir return empty strings
	if gotURL != "" {
		t.Errorf("got nilProc.URL()=%q, want empty", gotURL)
	}

	if gotCover != "" {
		t.Errorf("got nilProc.CoverDir()=%q, want empty", gotCover)
	}
}

func TestCollectSubprocessCoverage_NilM(t *testing.T) {
	t.Parallel()

	const helperEnv = "TESTASTIC_TEST_COLLECT_NIL_M"

	if os.Getenv(helperEnv) == "1" {
		code := testastic.CollectSubprocessCoverage(nil, filepath.Join(t.TempDir(), "coverage.out"))
		if code != 1 {
			t.Errorf("got exit code %d, want 1", code)
		}

		return
	}

	// given: an output path and a subprocess invocation to capture stderr
	outputPath := filepath.Join(t.TempDir(), "coverage.out")

	var code int

	// when: calling CollectSubprocessCoverage with a nil *testing.M
	assertNoPanic(t, func() {
		code = testastic.CollectSubprocessCoverage(nil, outputPath)
	})

	var stderr bytes.Buffer

	cmd := exec.CommandContext(
		t.Context(),
		os.Args[0],
		"-test.run=^TestCollectSubprocessCoverage_NilM$",
	)
	cmd.Stderr = &stderr

	cmd.Env = append(
		os.Environ(),
		helperEnv+"=1",
		testCLIPathEnv+"="+testCLI.Path(),
	)

	err := cmd.Run()

	// then: it returns 1 without panicking, creates no output file, and writes an error to stderr
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}

	_, statErr := os.Stat(outputPath)
	if !os.IsNotExist(statErr) {
		t.Errorf("expected output file not to exist, stat err=%v", statErr)
	}

	if err != nil {
		t.Fatalf("subprocess failed: %v\nstderr: %s", err, stderr.String())
	}

	if !strings.Contains(stderr.String(), "CollectSubprocessCoverage requires a non-nil *testing.M") {
		t.Errorf("unexpected stderr: %q", stderr.String())
	}
}

func TestHTTPCheck_NormalizationAndInvalidPorts(t *testing.T) {
	// given: a running test service on a free port
	port := nextPort()
	binary := testastic.BuildBinary(t, "./testdata/testservice")

	// when: starting the service using HTTPCheck without a leading slash on path
	proc := binary.Start(t,
		testastic.HTTPCheck(port, "health"),
		testastic.WithPort(port),
		testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
		testastic.WithReadyTimeout(10*time.Second),
	)
	defer proc.Stop()

	// then: readiness succeeds and out-of-range HTTPCheck returns false
	if testastic.HTTPCheck(0, "/health").Check(t.Context()) {
		t.Error("expected HTTPCheck on port 0 to return false")
	}

	if testastic.HTTPCheck(70000, "/health").Check(t.Context()) {
		t.Error("expected HTTPCheck on port 70000 to return false")
	}
}

func httptestPort(t *testing.T, srv *httptest.Server) int {
	t.Helper()

	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("unexpected listener address type %T", srv.Listener.Addr())
	}

	return addr.Port
}

func TestHTTPCheck(t *testing.T) {
	t.Parallel()

	t.Run("fails Binary.Start immediately for invalid ports", func(t *testing.T) {
		t.Parallel()

		for _, port := range []int{-1, 0, 65536, 70000} {
			t.Run(fmt.Sprintf("port_%d", port), func(t *testing.T) {
				t.Parallel()

				// given: a binary with an out-of-range HTTPCheck port and a long readiness timeout
				mt := newProcessMockT()
				defer mt.cleanup()

				missingBin := testastic.NewBinary(filepath.Join(t.TempDir(), "does-not-exist"))
				started := time.Now()

				// when: starting the binary with the invalid HTTPCheck port
				runExpectingFatal(func() {
					missingBin.Start(mt,
						testastic.HTTPCheck(port, "/health"),
						testastic.WithReadyTimeout(5*time.Second),
					)
				})

				elapsed := time.Since(started)

				// then: Start fails immediately and fatally during validation without launching or waiting
				fatal, msg := mt.result()
				if !fatal {
					t.Errorf("port %d: expected HTTPCheck to fail Binary.Start fatally", port)
				}

				wantMsg := fmt.Sprintf("HTTPCheck port must be between 1 and 65535, got %d", port)
				if !strings.Contains(msg, wantMsg) {
					t.Errorf("port %d: got message %q, want substring %q", port, msg, wantMsg)
				}

				if elapsed >= 2*time.Second {
					t.Errorf("port %d: expected immediate failure, took %v", port, elapsed)
				}
			})
		}
	})

	t.Run("returns false directly for invalid ports without panicking", func(t *testing.T) {
		t.Parallel()

		// given: HTTPCheck values constructed with out-of-range ports
		ports := []int{-1, 0, 65536, 70000}

		// when: calling Check directly on each invalid checker
		// then: each returns false without panicking
		for _, port := range ports {
			checker := testastic.HTTPCheck(port, "/health")

			var ready bool

			assertNoPanic(t, func() {
				ready = checker.Check(t.Context())
			})

			if ready {
				t.Errorf("port %d: expected direct Check to return false", port)
			}
		}
	})

	t.Run("rejects redirects without following them", func(t *testing.T) {
		t.Parallel()

		// given: an HTTP server where /health redirects with 302 to /login returning 200
		var (
			healthHits atomic.Int32
			loginHits  atomic.Int32
		)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health":
				healthHits.Add(1)
				http.Redirect(w, r, "/login", http.StatusFound)
			case "/login":
				loginHits.Add(1)
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, "login page")
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		port := httptestPort(t, srv)

		// when: probing /health with HTTPCheck
		ready := testastic.HTTPCheck(port, "/health").Check(t.Context())

		// then: readiness fails and the redirect target is never requested
		if ready {
			t.Error("expected HTTPCheck to reject 302 redirect to 200 endpoint")
		}

		if got := healthHits.Load(); got != 1 {
			t.Errorf("got %d /health hits, want 1", got)
		}

		if got := loginHits.Load(); got != 0 {
			t.Errorf("got %d /login hits, want 0 (redirects must not be followed)", got)
		}
	})

	t.Run("accepts direct 2xx responses and normalizes path", func(t *testing.T) {
		t.Parallel()

		// given: an HTTP server returning direct 200 and 204 responses
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health":
				w.WriteHeader(http.StatusOK)
			case "/ready":
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		port := httptestPort(t, srv)

		// when: probing direct 200, unnormalized path, and 204 endpoints
		okWithSlash := testastic.HTTPCheck(port, "/health").Check(t.Context())
		okWithoutSlash := testastic.HTTPCheck(port, "health").Check(t.Context())
		okNoContent := testastic.HTTPCheck(port, "/ready").Check(t.Context())

		// then: all direct 2xx probes succeed
		if !okWithSlash {
			t.Error("expected direct 200 /health check to succeed")
		}

		if !okWithoutSlash {
			t.Error("expected direct 200 health check without leading slash to succeed")
		}

		if !okNoContent {
			t.Error("expected direct 204 /ready check to succeed")
		}
	})

	t.Run("honors readiness context deadline for slow probes", func(t *testing.T) {
		t.Parallel()

		// given: an HTTP server that delays longer than the old 1s timeout before returning 200
		const probeDelay = 1150 * time.Millisecond

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			timer := time.NewTimer(probeDelay)
			defer timer.Stop()

			select {
			case <-timer.C:
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}))
		defer srv.Close()

		port := httptestPort(t, srv)

		// when: probing with a context whose deadline exceeds the server delay
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		ready := testastic.HTTPCheck(port, "/health").Check(ctx)

		// then: the probe succeeds instead of failing at 1s
		if !ready {
			t.Error("expected slow probe within readiness context deadline to succeed")
		}
	})

	t.Run("aborts in-flight probe when readiness context is cancelled", func(t *testing.T) {
		t.Parallel()

		// given: an HTTP server that signals entry and blocks until the request context is cancelled
		entered := make(chan struct{})
		release := make(chan struct{})

		var once sync.Once

		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			once.Do(func() { close(entered) })

			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		defer srv.Close()
		defer close(release)

		port := httptestPort(t, srv)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		done := make(chan bool, 1)

		// when: starting the probe and cancelling the readiness context once the request is in flight
		go func() {
			done <- testastic.HTTPCheck(port, "/health").Check(ctx)
		}()

		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("timed out waiting for HTTPCheck probe to reach server")
		}

		cancel()

		// then: the in-flight probe returns false promptly upon context cancellation
		select {
		case ready := <-done:
			if ready {
				t.Error("expected probe with cancelled context to return false")
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for HTTPCheck probe to abort after context cancellation")
		}
	})
}

func TestWaitForReady_ExitDuringBlockedCheck(t *testing.T) {
	t.Parallel()

	// given: a process that exits after 50ms while the readiness check blocks on context
	mt := newProcessMockT()
	defer mt.cleanup()

	var entered atomic.Bool

	blockingCheck := testastic.ReadyCheckFunc(func(ctx context.Context) bool {
		entered.Store(true)
		<-ctx.Done()

		return false
	})

	started := time.Now()

	// when: starting the short-lived CLI process with a long ready timeout
	runExpectingFatal(func() {
		testCLI.Start(mt,
			blockingCheck,
			testastic.WithArgs("sleep", "50ms"),
			testastic.WithReadyTimeout(5*time.Second),
		)
	})

	elapsed := time.Since(started)

	// then: blockingCheck was active and Start failed promptly on process exit
	fatal, msg := mt.result()

	if !entered.Load() {
		t.Error("expected blockingCheck to have started")
	}

	if !fatal {
		t.Error("expected Start to fail fatally on process exit")
	}

	if !strings.Contains(msg, "process exited before becoming ready") {
		t.Errorf("unexpected error message: %s", msg)
	}

	if elapsed >= 2*time.Second {
		t.Errorf("expected Start to fail promptly on exit, took %v", elapsed)
	}
}

func TestWaitForReady_PropagatesCheckPanic(t *testing.T) {
	t.Parallel()

	// given: a running process and a ready check that panics
	mt := newProcessMockT()
	defer mt.cleanup()

	panickingCheck := testastic.ReadyCheckFunc(func(context.Context) bool {
		panic("ready check boom")
	})

	// when: starting the process
	// then: the panic is propagated to the calling goroutine rather than crashing unrecovered
	didPanic := false

	func() {
		defer func() {
			if recover() != nil {
				didPanic = true
			}
		}()

		testCLI.Start(mt,
			panickingCheck,
			testastic.WithArgs("sleep", "2s"),
			testastic.WithShutdownTimeout(100*time.Millisecond),
		)
	}()

	if !didPanic {
		t.Error("expected Start to propagate ready check panic")
	}
}

func runLateReadyCheckPanicHelper(
	args []string, readyTimeout time.Duration, coverDir, panicValue string,
) {
	mt := newProcessMockT()

	started := make(chan struct{})
	allowPanic := make(chan struct{})

	var once sync.Once

	runExpectingFatal(func() {
		testCLI.Start(mt,
			testastic.ReadyCheckFunc(func(ctx context.Context) bool {
				once.Do(func() { close(started) })
				<-ctx.Done()
				<-allowPanic
				panic(panicValue)
			}),
			testastic.WithArgs(args...),
			testastic.WithCoverDir(coverDir),
			testastic.WithReadyTimeout(readyTimeout),
			testastic.WithShutdownTimeout(100*time.Millisecond),
		)
	})

	<-started
	mt.cleanup()
	close(allowPanic)
	time.Sleep(500 * time.Millisecond)
}

func TestWaitForReady_PreservesLateCheckPanic(t *testing.T) {
	t.Parallel()

	const (
		helperEnv   = "TESTASTIC_READY_CHECK_LATE_PANIC"
		coverDirEnv = "TESTASTIC_READY_CHECK_COVER_DIR"
	)

	cases := []struct {
		name         string
		subtestRegex string
		panicValue   string
		args         []string
		readyTimeout time.Duration
	}{
		{
			name:         "after readiness timeout",
			subtestRegex: "after_readiness_timeout",
			panicValue:   "late timeout ready check panic",
			args:         []string{"sleep", "5s"},
			readyTimeout: 20 * time.Millisecond,
		},
		{
			name:         "after process exit",
			subtestRegex: "after_process_exit",
			panicValue:   "late exit ready check panic",
			args:         []string{"sleep", "150ms"},
			readyTimeout: 5 * time.Second,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if os.Getenv(helperEnv) == tc.subtestRegex {
				runLateReadyCheckPanicHelper(tc.args, tc.readyTimeout, os.Getenv(coverDirEnv), tc.panicValue)

				return
			}

			// given: a subprocess test whose ReadyChecker panics after waitForReady stops waiting
			cmd := exec.CommandContext(
				t.Context(),
				os.Args[0],
				"-test.run=^TestWaitForReady_PreservesLateCheckPanic$/^"+tc.subtestRegex+"$",
			)
			cmd.Env = append(
				os.Environ(),
				helperEnv+"="+tc.subtestRegex,
				coverDirEnv+"="+t.TempDir(),
				testCLIPathEnv+"="+testCLI.Path(),
			)

			// when: running the subprocess test
			output, err := cmd.CombinedOutput()

			// then: the subprocess fails with the late panic rather than silently discarding it
			if err == nil {
				t.Fatalf("late ready check panic was discarded, subprocess output:\n%s", output)
			}

			if !strings.Contains(string(output), tc.panicValue) {
				t.Errorf("subprocess output did not contain panic %q:\n%s", tc.panicValue, output)
			}
		})
	}
}

func TestBinaryStart_OutputLogging(t *testing.T) {
	t.Parallel()

	t.Run("early exit logs stdout and stderr once after cleanup", func(t *testing.T) {
		t.Parallel()

		// given: a process that writes unique stdout and stderr markers and exits before readiness
		const (
			stdoutMarker = "unique-early-exit-stdout-marker"
			stderrMarker = "unique-early-exit-stderr-marker"
		)

		mt := newProcessMockT()
		defer mt.cleanup()

		neverReady := testastic.ReadyCheckFunc(func(context.Context) bool { return false })

		// when: startup fails on early exit and cleanup runs proc.Stop
		runExpectingFatal(func() {
			testCLI.Start(mt,
				neverReady,
				testastic.WithArgs("emit", stdoutMarker, stderrMarker),
				testastic.WithReadyTimeout(5*time.Second),
			)
		})

		mt.cleanup()

		// then: startup fails with the early-exit error and each marker is emitted exactly once
		fatal, msg := mt.result()
		if !fatal {
			t.Fatal("expected early exit to fail fatally")
		}

		if !strings.Contains(msg, "process exited before becoming ready") {
			t.Errorf("unexpected error message: %s", msg)
		}

		combined := msg + "\n" + mt.loggedOutput()
		if got := strings.Count(combined, stdoutMarker); got != 1 {
			t.Errorf("got %d stdout marker occurrences, want 1\ncombined output:\n%s", got, combined)
		}

		if got := strings.Count(combined, stderrMarker); got != 1 {
			t.Errorf("got %d stderr marker occurrences, want 1\ncombined output:\n%s", got, combined)
		}

		if got := mt.loggedOutput(); got != "" {
			t.Errorf("expected no cleanup logs after early-exit failure, got:\n%s", got)
		}
	})

	t.Run("readiness timeout logs stdout and stderr once after cleanup", func(t *testing.T) {
		t.Parallel()

		// given: a process that writes unique stdout and stderr markers and never becomes ready
		const (
			stdoutMarker = "unique-timeout-stdout-marker"
			stderrMarker = "unique-timeout-stderr-marker"
		)

		mt := newProcessMockT()
		defer mt.cleanup()

		neverReady := testastic.ReadyCheckFunc(func(context.Context) bool { return false })

		// when: startup times out and cleanup runs proc.Stop
		runExpectingFatal(func() {
			testCLI.Start(mt,
				neverReady,
				testastic.WithArgs("emit", stdoutMarker, stderrMarker, "", "5s"),
				testastic.WithReadyTimeout(2*time.Second),
				testastic.WithReadyInterval(10*time.Millisecond),
				testastic.WithShutdownTimeout(200*time.Millisecond),
			)
		})

		mt.cleanup()

		// then: startup fails with the timeout error and each marker is emitted exactly once
		fatal, msg := mt.result()
		if !fatal {
			t.Fatal("expected readiness timeout to fail fatally")
		}

		if !strings.Contains(msg, "process not ready after") {
			t.Errorf("unexpected error message: %s", msg)
		}

		combined := msg + "\n" + mt.loggedOutput()
		if got := strings.Count(combined, stdoutMarker); got != 1 {
			t.Errorf("got %d stdout marker occurrences, want 1\ncombined output:\n%s", got, combined)
		}

		if got := strings.Count(combined, stderrMarker); got != 1 {
			t.Errorf("got %d stderr marker occurrences, want 1\ncombined output:\n%s", got, combined)
		}

		if got := mt.loggedOutput(); got != "" {
			t.Errorf("expected no cleanup logs after readiness timeout, got:\n%s", got)
		}
	})

	t.Run("post-startup failure still logs stdout and stderr once during stop", func(t *testing.T) {
		t.Parallel()

		// given: a process that emits unique stdout and stderr markers and becomes ready
		const (
			stdoutMarker = "unique-post-startup-stdout-marker"
			stderrMarker = "unique-post-startup-stderr-marker"
		)

		signalFile := filepath.Join(t.TempDir(), "emitted")

		mt := newProcessMockT()
		defer mt.cleanup()

		waitEmitted := testastic.ReadyCheckFunc(func(context.Context) bool {
			_, err := os.Stat(signalFile)

			return err == nil
		})

		proc := testCLI.Start(mt,
			waitEmitted,
			testastic.WithArgs("emit", stdoutMarker, stderrMarker, signalFile, "5s"),
			testastic.WithReadyTimeout(5*time.Second),
			testastic.WithReadyInterval(10*time.Millisecond),
			testastic.WithShutdownTimeout(200*time.Millisecond),
		)

		// when: the test fails after startup and proc.Stop runs (including via cleanup)
		mt.Errorf("assertion failed in test body")
		proc.Stop()
		mt.cleanup()

		// then: captured stdout and stderr markers are each logged once
		logged := mt.loggedOutput()
		if got := strings.Count(logged, stdoutMarker); got != 1 {
			t.Errorf("got %d stdout marker occurrences, want 1\nlogged output:\n%s", got, logged)
		}

		if got := strings.Count(logged, stderrMarker); got != 1 {
			t.Errorf("got %d stderr marker occurrences, want 1\nlogged output:\n%s", got, logged)
		}
	})
}

func TestBinaryStart_coverDir(t *testing.T) {
	t.Parallel()

	t.Run("creates missing nested WithCoverDir directories cleanly", func(t *testing.T) {
		t.Parallel()

		// given: a service binary and a non-existent nested WithCoverDir path
		port := nextPort()
		coverDir := filepath.Join(t.TempDir(), "nested", "service-cov")
		binary := testastic.BuildBinary(t, "./testdata/testservice")

		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting the service, handling a request, and stopping it
		proc := binary.Start(mt,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithCoverDir(coverDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup
		mt.Errorf("capture process logs")
		proc.Stop()

		// then: the directory is created with valid coverage data and no GOCOVERDIR stderr errors
		if proc.CoverDir() != coverDir {
			t.Errorf("got CoverDir %q, want %q", proc.CoverDir(), coverDir)
		}

		if strings.Contains(mt.loggedOutput(), "GOCOVERDIR") {
			t.Errorf("did not expect GOCOVERDIR in process logs:\n%s", mt.loggedOutput())
		}

		assertValidCoverDir(t, coverDir)
	})

	t.Run("reuses existing WithCoverDir without clearing pre-existing files", func(t *testing.T) {
		t.Parallel()

		// given: an existing directory containing a pre-existing marker file
		port := nextPort()
		coverDir := t.TempDir()
		markerPath := filepath.Join(coverDir, "keep.txt")

		err := os.WriteFile(markerPath, []byte("keep"), 0o600)
		if err != nil {
			t.Fatalf("failed to write marker file: %v", err)
		}

		binary := testastic.BuildBinary(t, "./testdata/testservice")

		// when: starting the service with WithCoverDir pointing to that directory and stopping it
		proc := binary.Start(t,
			testastic.HTTPCheck(port, "/health"),
			testastic.WithPort(port),
			testastic.WithEnv(fmt.Sprintf("PORT=%d", port)),
			testastic.WithCoverDir(coverDir),
			testastic.WithReadyTimeout(10*time.Second),
		)

		resp := doGet(t, proc.URL()+"/health")
		resp.Body.Close() //nolint:errcheck // test cleanup
		proc.Stop()

		// then: the marker file remains intact and coverage data is written alongside it
		if proc.CoverDir() != coverDir {
			t.Errorf("got CoverDir %q, want %q", proc.CoverDir(), coverDir)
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
		readyCheck := testastic.ReadyCheckFunc(func(context.Context) bool { return true })

		mt := newProcessMockT()
		defer mt.cleanup()

		// when: starting the process with the blocked WithCoverDir path
		runExpectingFatal(func() {
			testCLI.Start(mt,
				readyCheck,
				testastic.WithArgs("sleep", "2s"),
				testastic.WithCoverDir(blockedCoverDir),
			)
		})

		// then: startup fails fatally with a coverage directory error before launching the process
		fatal, msg := mt.result()
		if !fatal {
			t.Error("expected blocked WithCoverDir to fail fatally")
		}

		if !strings.Contains(msg, "failed to create coverage directory") {
			t.Errorf("unexpected error message: %s", msg)
		}
	})
}

func TestBinaryStart_goCoverDirEnvGuard(t *testing.T) {
	t.Parallel()

	readyCheck := testastic.ReadyCheckFunc(func(context.Context) bool { return true })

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

			// when: starting the binary with the forbidden env entry
			runExpectingFatal(func() {
				testCLI.Start(mt, readyCheck, testastic.WithEnv(tc.entry))
			})

			// then: Start fails fatally with the GOCOVERDIR validation message
			fatal, msg := mt.result()
			if !fatal {
				t.Errorf("expected %q in WithEnv to fail fatally", tc.entry)
			}

			const wantMsg = "testastic: WithEnv must not include GOCOVERDIR; use WithCoverDir instead"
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
			outFile := filepath.Join(t.TempDir(), "env.txt")
			waitWritten := testastic.ReadyCheckFunc(func(context.Context) bool {
				_, err := os.Stat(outFile)

				return err == nil
			})

			// when: starting the binary with that entry and reading the value observed by the subprocess
			proc := testCLI.Start(t,
				waitWritten,
				testastic.WithArgs("env", tc.key, outFile, "5s"),
				testastic.WithEnv(tc.key+"="+tc.value),
				testastic.WithReadyTimeout(5*time.Second),
				testastic.WithReadyInterval(10*time.Millisecond),
				testastic.WithShutdownTimeout(200*time.Millisecond),
			)
			proc.Stop()

			got, err := os.ReadFile(outFile)
			if err != nil {
				t.Fatalf("failed to read env output file: %v", err)
			}

			// then: the subprocess starts cleanly and observes the configured value
			if string(got) != tc.value {
				t.Errorf("got %s=%q, want %q", tc.key, string(got), tc.value)
			}
		})
	}
}

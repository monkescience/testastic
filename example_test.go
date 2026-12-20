package testastic_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkescience/testastic"
)

// exampleTB provides a testing.TB with TempDir and Cleanup support for
// process and binary examples that run outside a *testing.T.
type exampleTB struct {
	testing.TB
	mu       sync.Mutex
	failed   bool
	cleanups []func()
	tempDirs []string
}

func newExampleTB() *exampleTB {
	return &exampleTB{}
}

func (e *exampleTB) Helper() {}

func (e *exampleTB) Context() context.Context {
	return context.Background()
}

func (e *exampleTB) Errorf(format string, args ...any) {
	e.mu.Lock()
	e.failed = true
	e.mu.Unlock()

	panic(fmt.Sprintf(format, args...))
}

func (e *exampleTB) Fatalf(format string, args ...any) {
	e.mu.Lock()
	e.failed = true
	e.mu.Unlock()

	panic(fmt.Sprintf(format, args...))
}

func (e *exampleTB) Failed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.failed
}

func (e *exampleTB) Logf(string, ...any) {}

func (e *exampleTB) Cleanup(fn func()) {
	e.mu.Lock()
	e.cleanups = append(e.cleanups, fn)
	e.mu.Unlock()
}

func (e *exampleTB) TempDir() string {
	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	e.mu.Lock()
	e.tempDirs = append(e.tempDirs, dir)
	e.mu.Unlock()

	return dir
}

func (e *exampleTB) cleanup() {
	e.mu.Lock()
	cleanups := e.cleanups
	tempDirs := e.tempDirs
	e.cleanups = nil
	e.tempDirs = nil
	e.mu.Unlock()

	for _, fn := range slices.Backward(cleanups) {
		fn()
	}

	for _, dir := range tempDirs {
		_ = os.RemoveAll(dir)
	}
}

// orderIDMatcher matches order IDs with format "ORD-XXXXXX".
type orderIDMatcher struct{}

func (m *orderIDMatcher) Match(actual any) bool {
	s, ok := actual.(string)
	if !ok || len(s) != 10 {
		return false
	}

	return s[:4] == "ORD-"
}

func (m *orderIDMatcher) String() string {
	return "an order ID (ORD-XXXXXX)"
}

// currencyMatcher matches non-negative numeric amounts across JSON and YAML.
type currencyMatcher struct {
	currency string
}

func (m *currencyMatcher) Match(actual any) bool {
	switch v := actual.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(v.String(), 64)

		return err == nil && f >= 0
	case float64:
		return v >= 0
	case int64:
		return v >= 0
	case uint64:
		return true
	case int:
		return v >= 0
	}

	return false
}

func (m *currencyMatcher) String() string {
	return fmt.Sprintf("a non-negative %s amount", m.currency)
}

var (
	_ testastic.Matcher = (*orderIDMatcher)(nil)
	_ testastic.Matcher = (*currencyMatcher)(nil)
)

func ExampleAssertJSON() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "user.expected.json")
	expected := `{
  "id": "{{anyUUID}}",
  "name": "Alice",
  "email": "{{regex ` + "`^[a-z]+@example\\.com$`" + `}}",
  "createdAt": "{{anyDateTime}}",
  "role": "{{oneOf \"admin\" \"user\"}}"
}`

	err = os.WriteFile(expectedFile, []byte(expected), 0o600)
	if err != nil {
		panic(err)
	}

	actual := struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		CreatedAt string `json:"createdAt"`
		Role      string `json:"role"`
	}{
		ID:        "550e8400-e29b-41d4-a716-446655440000",
		Name:      "Alice",
		Email:     "alice@example.com",
		CreatedAt: "2025-01-15T10:30:00Z",
		Role:      "admin",
	}

	testastic.AssertJSON(t, expectedFile, actual)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleAssertJSON_withOptions() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "response.expected.json")
	expected := `{
  "id": "ignored-id",
  "tags": ["go", "testing"],
  "scores": [1, 2, 3],
  "timestamp": "ignored-ts"
}`

	err = os.WriteFile(expectedFile, []byte(expected), 0o600)
	if err != nil {
		panic(err)
	}

	actual := `{
  "id": "runtime-id",
  "tags": ["testing", "go"],
  "scores": [3, 1, 2],
  "timestamp": "2025-01-15T10:30:00Z"
}`

	testastic.AssertJSON(t, expectedFile, actual,
		testastic.IgnoreFields("id", "timestamp"),
		testastic.IgnoreArrayOrder(),
		testastic.WithMessage("unordered response payload"),
	)

	orderedScores := `{
  "id": "runtime-id",
  "tags": ["testing", "go"],
  "scores": [1, 2, 3],
  "timestamp": "2025-01-15T10:30:00Z"
}`

	testastic.AssertJSON(t, expectedFile, orderedScores,
		testastic.IgnoreFields("id", "timestamp"),
		testastic.IgnoreArrayOrderAt("$.tags"),
		testastic.WithMessagef("response for user %d", 42),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleUpdate() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "item.expected.json")

	err = os.WriteFile(expectedFile, []byte(`{"id":"{{anyUUID}}","status":"draft"}`), 0o600)
	if err != nil {
		panic(err)
	}

	actual := `{"id":"550e8400-e29b-41d4-a716-446655440000","status":"published"}`

	testastic.AssertJSON(t, expectedFile, actual, testastic.Update())
	testastic.AssertJSON(t, expectedFile, actual)

	updated, err := os.ReadFile(expectedFile)
	if err != nil {
		panic(err)
	}

	fmt.Println("passed:", !t.Failed())
	fmt.Print(string(updated))
	// Output:
	// passed: true
	// {
	//   "id": "{{anyUUID}}",
	//   "status": "published"
	// }
}

func ExampleWithDelimiters() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "template.expected.txt")

	err = os.WriteFile(expectedFile, []byte("Hello {{.Name}}, version [[anyInt]]\n"), 0o600)
	if err != nil {
		panic(err)
	}

	testastic.AssertFile(t, expectedFile, "Hello {{.Name}}, version 2\n",
		testastic.WithDelimiters("[[", "]]"),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleDisableMatchers() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "workflow.expected.txt")

	err = os.WriteFile(expectedFile, []byte("name: {{.Workflow}}\n"), 0o600)
	if err != nil {
		panic(err)
	}

	testastic.AssertFile(t, expectedFile, "name: {{.Workflow}}\n",
		testastic.DisableMatchers(),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleAssertYAML() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "config.expected.yaml")
	expected := "host: localhost\nport: \"{{anyInt}}\"\n"

	err = os.WriteFile(expectedFile, []byte(expected), 0o600)
	if err != nil {
		panic(err)
	}

	actual := struct {
		Host string `yaml:"host"`
		Port int    `yaml:"port"`
	}{Host: "localhost", Port: 8080}

	testastic.AssertYAML(t, expectedFile, actual)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleAssertHTML() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "page.expected.html")

	err = os.WriteFile(expectedFile, []byte(`<main><h1>Hello</h1><p>Welcome</p></main>`), 0o600)
	if err != nil {
		panic(err)
	}

	actual := `<main data-request-id="req-1"><!-- rendered --><h1>Hello</h1><p>Welcome</p></main>`

	testastic.AssertHTML(t, expectedFile, actual,
		testastic.IgnoreAttributes("data-request-id"),
		testastic.IgnoreHTMLComments(),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleHTMLFragment() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "row.expected.html")

	err = os.WriteFile(expectedFile, []byte(`<tr><td>{{anyString}}</td><td>Active</td></tr>`), 0o600)
	if err != nil {
		panic(err)
	}

	actual := `<tr><td>Alice</td><td>Active</td></tr>`

	testastic.AssertHTML(t, expectedFile, actual, testastic.HTMLFragment("tbody"))

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleAssertFile() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "report.expected.txt")
	expected := "order: {{regex `ORD-[0-9]{6}`}}\nstatus: ready\n"

	err = os.WriteFile(expectedFile, []byte(expected), 0o600)
	if err != nil {
		panic(err)
	}

	testastic.AssertFile(t, expectedFile, "order: ORD-123456\nstatus: ready\n")

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleWithMatcher() {
	t := new(testing.T)

	dir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	expectedFile := filepath.Join(dir, "order.expected.json")
	expected := `{"orderId": "{{orderID}}", "total": "{{currency USD}}"}`

	err = os.WriteFile(expectedFile, []byte(expected), 0o600)
	if err != nil {
		panic(err)
	}

	var (
		orderIDFactory testastic.MatcherFactory = func(_ string) (testastic.Matcher, error) {
			return &orderIDMatcher{}, nil
		}
		currencyFactory testastic.MatcherFactory = func(args string) (testastic.Matcher, error) {
			return &currencyMatcher{currency: args}, nil
		}
	)

	actual := `{"orderId": "ORD-123456", "total": 49.95}`

	testastic.AssertJSON(t, expectedFile, actual,
		testastic.WithMatcher("orderID", orderIDFactory),
		testastic.WithMatcher("currency", currencyFactory),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleMatcher() {
	var m testastic.Matcher = &orderIDMatcher{}

	fmt.Println(m.Match("ORD-123456"))
	fmt.Println(m.Match("BAD-1"))
	fmt.Println(m.String())
	// Output:
	// true
	// false
	// an order ID (ORD-XXXXXX)
}

func ExampleEqual() {
	t := new(testing.T)

	value := 42

	testastic.Equal(t, 30, 10+20)
	testastic.NotEqual(t, "Bob", "Alice")
	testastic.Nil(t, (*int)(nil))
	testastic.NotNil(t, &value)
	testastic.True(t, value > 0)
	testastic.False(t, value < 0, testastic.WithMessage("value must be non-negative"))

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleDeepEqual() {
	t := new(testing.T)

	type user struct {
		Name  string
		Roles []string
	}

	expected := user{Name: "Alice", Roles: []string{"admin", "editor"}}
	actual := user{Name: "Alice", Roles: []string{"admin", "editor"}}

	testastic.DeepEqual(t, expected, actual)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleRequireNoError() {
	t := new(testing.T)

	sentinel := errors.New("not found")
	wrapped := fmt.Errorf("load user: %w", sentinel)
	pathErr := &os.PathError{Op: "open", Path: "missing.json", Err: os.ErrNotExist}

	var target *os.PathError

	testastic.RequireNoError(t, nil)
	testastic.NoError(t, nil)
	testastic.Error(t, wrapped)
	testastic.ErrorIs(t, wrapped, sentinel)
	testastic.ErrorContains(t, wrapped, "not found")
	testastic.ErrorAs(t, pathErr, &target)

	fmt.Println("passed:", !t.Failed(), "path:", target.Path)
	// Output: passed: true path: missing.json
}

func ExampleBetween() {
	t := new(testing.T)

	testastic.Greater(t, 10, 5)
	testastic.GreaterOrEqual(t, 10, 10)
	testastic.Less(t, 3, 5)
	testastic.LessOrEqual(t, 5, 5)
	testastic.Between(t, 7, 1, 10)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleContains() {
	t := new(testing.T)

	testastic.Contains(t, "hello world", "world")
	testastic.NotContains(t, "hello world", "bye")
	testastic.HasPrefix(t, "hello world", "hello")
	testastic.HasSuffix(t, "hello world", "world")
	testastic.Matches(t, "order-42", `^order-\d+$`)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleSliceEqual() {
	t := new(testing.T)

	items := []string{"a", "b", "c"}
	scores := map[string]int{"alice": 10}

	testastic.Len(t, items, 3)
	testastic.NotEmpty(t, items)
	testastic.Empty(t, []string{})
	testastic.SliceContains(t, items, "b")
	testastic.SliceEqual(t, []string{"a", "b", "c"}, items)
	testastic.MapHasKey(t, scores, "alice")
	testastic.MapEqual(t, map[string]int{"alice": 10}, scores)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleEventually() {
	t := new(testing.T)

	var attempts atomic.Int32

	testastic.Eventually(t, func() bool {
		return attempts.Add(1) >= 2
	}, time.Second,
		testastic.WithInterval(5*time.Millisecond),
		testastic.WithMessage("waiting for readiness"),
	)

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleEventuallyEqual() {
	t := new(testing.T)

	var attempts atomic.Int32

	testastic.EventuallyEqual(t, "ready", func() string {
		if attempts.Add(1) < 2 {
			return "starting"
		}

		return "ready"
	}, time.Second, testastic.WithInterval(5*time.Millisecond))

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleEventuallyNoError() {
	t := new(testing.T)

	var attempts atomic.Int32

	testastic.EventuallyNoError(t, func() error {
		if attempts.Add(1) < 2 {
			return errors.New("still starting")
		}

		return nil
	}, time.Second, testastic.WithInterval(5*time.Millisecond))

	fmt.Println("passed:", !t.Failed())
	// Output: passed: true
}

func ExampleBuildBinary() {
	t := newExampleTB()
	defer t.cleanup()

	bin := testastic.BuildBinary(t, "./testdata/testcli")
	res := bin.Run(t, "stdout", "built")

	fmt.Println(res.ExitCode, res.Stdout)
	// Output: 0 built
}

func ExampleBuildBinaryMain() {
	t := new(testing.T)

	coverDir, err := os.MkdirTemp("", "testastic-example-*")
	if err != nil {
		panic(err)
	}

	defer func() { _ = os.RemoveAll(coverDir) }()

	// In TestMain(m *testing.M), pass m directly to BuildBinaryMain.
	var m *testing.M

	bin := testastic.BuildBinaryMain(m, "./testdata/testcli")
	defer bin.Cleanup()

	res := bin.RunWithOptions(t, []string{"stdout", "main"}, testastic.WithCoverDir(coverDir))

	fmt.Println(res.ExitCode, res.Stdout)
	// Output: 0 main
}

func ExampleNewBinary() {
	t := newExampleTB()
	defer t.cleanup()

	built := testastic.BuildBinary(t, "./testdata/testcli")
	bin := testastic.NewBinary(built.Path())
	res := bin.Run(t, "stdout", "prebuilt")

	fmt.Println(res.ExitCode, res.Stdout)
	// Output: 0 prebuilt
}

func ExampleBinary_Run() {
	t := newExampleTB()
	defer t.cleanup()

	bin := testastic.BuildBinary(t, "./testdata/testcli")
	res := bin.Run(t, "stdout", "hello cli")

	fmt.Println(res.ExitCode, res.Stdout)
	// Output: 0 hello cli
}

func ExampleBinary_RunWithOptions() {
	t := newExampleTB()
	defer t.cleanup()

	bin := testastic.BuildBinary(t, "./testdata/testcli")

	res := bin.RunWithOptions(t, []string{"stdin"},
		testastic.WithStdin(strings.NewReader("piped input")),
		testastic.WithEnv("APP_ENV=test"),
		testastic.WithRunTimeout(5*time.Second),
	)

	fmt.Println(res.ExitCode, res.Stdout)
	// Output: 0 piped input
}

func ExampleBinary_Start() {
	t := newExampleTB()
	defer t.cleanup()

	bin := testastic.BuildBinary(t, "./testdata/testservice")

	var lc net.ListenConfig

	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		panic("expected *net.TCPAddr")
	}

	port := addr.Port
	_ = ln.Close()

	proc := bin.Start(t,
		testastic.HTTPCheck(port, "/health"),
		testastic.WithPort(port),
		testastic.WithEnv("PORT="+strconv.Itoa(port)),
		testastic.WithReadyInterval(20*time.Millisecond),
		testastic.WithReadyTimeout(10*time.Second),
	)
	defer proc.Stop()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, proc.URL()+"/data", nil)
	if err != nil {
		panic(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	fmt.Println(resp.StatusCode)
	// Output: 200
}

func ExampleHTTPCheck() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)

			return
		}

		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		panic("expected *net.TCPAddr")
	}

	checker := testastic.HTTPCheck(addr.Port, "/health")

	fmt.Println(checker.Check(context.Background()))
	// Output: true
}

func ExampleCollectSubprocessCoverage() {
	testMain := func(m *testing.M) int {
		bin := testastic.BuildBinaryMain(m, "./testdata/testcli")
		code := testastic.CollectSubprocessCoverage(m, "coverage/process.out")

		bin.Cleanup()

		return code
	}

	fmt.Printf("%T\n", testMain)
	// Output: func(*testing.M) int
}

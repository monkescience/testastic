# testastic

A Go testing toolkit with structured document comparison (JSON, YAML, HTML, plain text), expressive assertions, and coverage-instrumented process testing.

## Install

```bash
go get github.com/monkescience/testastic
```

## Document Assertions

Compare API responses or rendered documents against expected files with template matchers.

### JSON

```go
testastic.AssertJSON(t, "testdata/user.expected.json", resp.Body)
```

### YAML

```go
testastic.AssertYAML(t, "testdata/config.expected.yaml", configBytes)
```

Expected files may contain YAML document streams:

```yaml
kind: ConfigMap
metadata:
  name: settings
---
kind: Deployment
metadata:
  name: api
```

Streams are compared document by document, including empty documents, and
document order remains significant. Paths passed to `IgnoreFields` or
`IgnoreArrayOrderAt` are relative to each document root, so `$.metadata.name`
applies independently in every document.

### HTML

```go
testastic.AssertHTML(t, "testdata/page.expected.html", renderedHTML)
```

By default, `AssertHTML` parses both expected and actual inputs using
full-document HTML5 parsing (`golang.org/x/net/html.Parse`). Partial snippets
are wrapped in `<html><head></head><body>...</body></html>` when creating or
updating golden files, and bare context-dependent tags such as `<tr>`, `<td>`,
`<th>`, `<tbody>`, and `<col>` are stripped unless enclosed in their valid
parent element (for example, `<table><tbody>...</tbody></table>`).

For partial HTML snippets or components (such as `templ` or `htmx` partials),
opt into fragment parsing with `HTMLFragment(contextTag)`:

```go
testastic.AssertHTML(t, "testdata/row.expected.html", rowHTML,
    testastic.HTMLFragment("tbody"),
)
```

### Plain Text Files

```go
testastic.AssertFile(t, "testdata/output.expected.txt", actualString)
```

Input types by assertion:

- `AssertJSON` and `AssertYAML` accept `string`, `[]byte`, `io.Reader`, or any struct (auto-marshaled).
- `AssertHTML` and `AssertFile` accept `string`, `[]byte`, defined `string` or `[]byte` types, `io.Reader`, or `fmt.Stringer`.

## Matchers

Expected files support template matchers for dynamic values:

```json
{
  "id": "{{anyUUID}}",
  "count": "{{anyInt}}",
  "email": "{{regex `^[a-z]+@example\\.com$`}}",
  "status": "{{oneOf \"pending\" \"active\"}}",
  "timestamp": "{{ignore}}"
}
```

**Built-in matchers:**

| Matcher | Description |
|---|---|
| `{{anyString}}` | Matches any string |
| `{{anyInt}}` | Matches any integer |
| `{{anyFloat}}` | Matches any number |
| `{{anyBool}}` | Matches any boolean |
| `{{anyValue}}` | Matches any value including null |
| `{{anyUUID}}` | Matches case-insensitive 8-4-4-4-12 hexadecimal UUID strings (any version/variant, including nil UUIDs and v7/v8) |
| `{{anyDateTime}}` | Matches ISO 8601 datetime strings |
| `{{anyURL}}` | Matches HTTP and HTTPS URL strings |
| `{{ignore}}` | Skips the field during comparison |
| `{{regex \`pattern\`}}` | Matches against a regular expression |
| `{{oneOf "a" "b"}}` | Matches one of the quoted candidates (strings, JSON/YAML numbers, or exact `"true"`/`"false"` booleans) |

Matchers work both as whole values and embedded inside strings across JSON, YAML, HTML, and plain text files.

In JSON and YAML, `{{oneOf ...}}` candidates are always quoted strings. They match exact string values, JSON/YAML numbers when a candidate is a numeric string (for example, `{{oneOf "1" "2"}}` matches `"1"`, `1`, and `1.0`), and JSON/YAML booleans when a candidate is exact `"true"` or `"false"` (for example, `{{oneOf "true" "false"}}` matches `"true"`, `true`, `"false"`, and `false`).

### Literal `{{...}}` and Custom Delimiters

For expected files that contain literal `{{...}}` syntax (such as Go templates, Helm charts, or GitHub Actions workflows), disable matcher parsing or override the delimiters:

```go
// Treat the expected file completely literally
testastic.AssertYAML(t, "testdata/workflow.expected.yaml", actual,
    testastic.DisableMatchers(),
)

// Keep literal {{...}} while using [[...]] for dynamic matchers
testastic.AssertYAML(t, "testdata/workflow.expected.yaml", actual,
    testastic.WithDelimiters("[[", "]]"),
)
```

If both `DisableMatchers()` and `WithDelimiters(left, right)` are supplied on the same assertion, `DisableMatchers()` takes precedence (matchers are not parsed), though invalid empty delimiters are still rejected fatally during option validation.

### Custom Matchers

Register custom matchers per assertion with `WithMatcher` (or store a reusable `testastic.DocumentOption` variable in your test package):

```go
var withOrderID = testastic.WithMatcher("orderID", func(args string) (testastic.Matcher, error) {
    return &orderIDMatcher{}, nil
})

testastic.AssertJSON(t, expected, actual, withOrderID)
```

Then use in expected files: `"id": "{{orderID}}"`.

The runtime type passed to `Matcher.Match(actual any)` depends on the format:

- `AssertJSON`: `string`, `bool`, `nil`, `json.Number`, `map[string]any`, or `[]any`
- `AssertYAML`: `string`, `bool`, `nil`, `int64`/`uint64`/`float64`, `map[string]any`, or `[]any`
- `AssertHTML` and `AssertFile`: `string`

`Matcher.String()` is used for failure diffs and diagnostics. During `Update()`, passing matchers and `{{ignore}}` preserve the original template expression from the expected file, while failing matchers are replaced with the actual value.

## Options

### General Options

```go
// Ignore specific JSON/YAML fields by name or path
AssertJSON(t, expected, actual, IgnoreFields("id", "timestamp"))
AssertJSON(t, expected, actual, IgnoreFields("$.user.id"))

// Ignore array order globally or at specific paths
AssertJSON(t, expected, actual, IgnoreArrayOrder())
AssertJSON(t, expected, actual, IgnoreArrayOrderAt("$.items", "$.tags"))

// Override matcher delimiters or disable matchers
AssertYAML(t, expected, actual, WithDelimiters("[[", "]]"))
AssertYAML(t, expected, actual, DisableMatchers())

// Control diff context on failure (auto-windows above 50 lines with 3 lines of context)
AssertJSON(t, expected, actual, WithDiffContext(5))
AssertJSON(t, expected, actual, FullDiff())

// Add context to failure messages
AssertJSON(t, expected, actual, WithMessage("user creation response"))
AssertJSON(t, expected, actual, WithMessagef("user %d response", userID))

// Force update expected file programmatically
AssertJSON(t, expected, actual, Update())
```

`IgnoreArrayOrderAt` requires `$`-rooted paths (such as `"$"`, `"$.items"`, or
`"$.users[0].roles"`), and fails fatally on empty strings or bare field names.

When `WithMessage` or `WithMessagef` is supplied multiple times on the same
assertion, the last option wins.

### HTML-Specific Options

```go
AssertHTML(t, expected, actual, HTMLFragment("tbody"))
AssertHTML(t, expected, actual, IgnoreHTMLComments())
AssertHTML(t, expected, actual, PreserveWhitespace())
AssertHTML(t, expected, actual, IgnoreChildOrder())
AssertHTML(t, expected, actual, IgnoreChildOrderAt("html > body > ul"))
AssertHTML(t, expected, actual, IgnoreElements("script", "style"))
AssertHTML(t, expected, actual, IgnoreElementAt("html > body > div[1]"))
AssertHTML(t, expected, actual, IgnoreAttributes("class", "style"))
AssertHTML(t, expected, actual, IgnoreAttributeAt("html > body > div@id"))
```

HTML path options use `" > "` separators. The first sibling of a tag has no
index suffix, and later siblings use zero-based `[1]`, `[2]`, and so on (for
example, `div` for the first `<div>` and `div[1]` for the second):

- `HTMLFragment(contextTag)` parses expected and actual inputs with
  `html.ParseFragment` using `contextTag` as the parent element (for example,
  `"body"`, `"div"`, `"tbody"`, `"tr"`, or `"select"`). Fragment tags are
  preserved without synthetic `<html><head></head><body>...</body></html>`
  wrappers during comparison, diffs, file creation, and golden-file updates.
  HTML path options resolve from the fragment root (for example, `tr > td` or
  `tr[1]@data-id`), and empty or invalid context tags fail the assertion
  fatally.
- `IgnoreAttributeAt` (`"path@attribute"`) and `IgnoreChildOrderAt` match fully
  unindexed paths (no `[n]` suffix on any segment) across all sibling elements
  of each tag, while paths containing any `[n]` suffix (such as
  `html > body > div[1]@id` or `html > body > div[1] > ul`) match exact paths
  only.
- `IgnoreElementAt` always matches exact paths only, so `html > body > div`
  matches only the first `<div>` and `html > body > div[1]` matches only the
  second.
- Malformed `IgnoreAttributeAt` entries (missing `@`, empty path before `@`, or
  empty attribute name after `@`) fail the assertion fatally.

## Updating Expected Files

When responses change, update expected files automatically:

```bash
TESTASTIC_UPDATE=true go test
```

`go test -update` is also honored if your test package registers the flag (`var _ = flag.Bool("update", false, "update golden files")`).

All four document assertions (`AssertJSON`, `AssertYAML`, `AssertHTML`, and `AssertFile`) follow the same update contract:

- **Passing matchers** (whole-value or embedded, including custom matchers and custom delimiters) keep their original template expressions.
- **`{{ignore}}`** fields, nodes, and lines are always preserved.
- **Failing matchers** (including root-level matchers) are replaced with the actual value so the next normal `go test` passes immediately.

Testastic also follows standard terminal environment conventions when rendering
diffs. `NO_COLOR` disables ANSI colors, `FORCE_COLOR` enables them, `CI`
disables them by default, and `TERM=dumb` disables them. `NO_COLOR` takes
precedence over the other settings.

## General Assertions

Every assertion has a fatal `Require*` counterpart (`RequireEqual`, `RequireNoError`, `RequireNotNil`, `RequireJSON`, `RequireEventually`, etc.) that stops the test immediately on failure, useful for preconditions like guarding against nil pointers before dereferencing.

General and collection assertions also accept `WithMessage` and `WithMessagef` options:

```go
testastic.Equal(t, want, got, testastic.WithMessagef("user %d status", userID))
testastic.RequireNoError(t, err, testastic.WithMessage("fetch user"))
```

### Equality

```go
testastic.Equal(t, expected, actual)
testastic.NotEqual(t, unexpected, actual)
testastic.DeepEqual(t, expected, actual)
```

### Nil / Boolean

```go
testastic.Nil(t, value)
testastic.NotNil(t, value)
testastic.True(t, value)
testastic.False(t, value)
```

### Errors

```go
testastic.NoError(t, err)
testastic.Error(t, err)
testastic.ErrorIs(t, err, target)
testastic.ErrorAs(t, err, &pathErr)
testastic.ErrorContains(t, err, "substring")
```

### Panics

```go
testastic.Panics(t, func() { panic("boom") })
testastic.NotPanics(t, func() { safeFunc() })
```

### Comparison

```go
testastic.Greater(t, a, b)
testastic.GreaterOrEqual(t, a, b)
testastic.Less(t, a, b)
testastic.LessOrEqual(t, a, b)
testastic.Between(t, value, min, max)
```

### Strings

```go
testastic.Contains(t, s, substring)
testastic.NotContains(t, s, substring)
testastic.HasPrefix(t, s, prefix)
testastic.NotHasPrefix(t, s, prefix)
testastic.HasSuffix(t, s, suffix)
testastic.NotHasSuffix(t, s, suffix)
testastic.Matches(t, s, `^\d+$`)
```

`Contains`, `NotContains`, `HasPrefix`, `NotHasPrefix`, `HasSuffix`, `NotHasSuffix`, and `Matches` accept `string`, `[]byte`, defined `string` or `[]byte` types, or `fmt.Stringer` inputs.

### Collections

```go
testastic.Len(t, collection, expected)
testastic.Empty(t, collection)
testastic.NotEmpty(t, collection)
testastic.SliceContains(t, slice, element)
testastic.SliceNotContains(t, slice, element)
testastic.SliceEqual(t, expected, actual)
testastic.MapHasKey(t, m, key)
testastic.MapNotHasKey(t, m, key)
testastic.MapHasValue(t, m, value)
testastic.MapNotHasValue(t, m, value)
testastic.MapEqual(t, expected, actual)
```

`Len`, `Empty`, and `NotEmpty` support slices, maps, strings, arrays, and channels. They treat untyped `nil` as length `0` and fail fatally for non-collection types (including pointers).

## Eventual Assertions

For asynchronous operations, retry until a condition is met or timeout is reached. The condition is checked immediately, then at regular intervals (default 100ms).

```go
testastic.Eventually(t, func() bool {
    return server.IsReady()
}, 5*time.Second)

testastic.EventuallyEqual(t, "ready", func() string {
    return service.Status()
}, 3*time.Second)

testastic.EventuallyNoError(t, func() error {
    _, err := client.Ping()
    return err
}, 5*time.Second)
```

**All Eventually variants:**

```go
testastic.Eventually(t, conditionFn, timeout)
testastic.EventuallyFalse(t, conditionFn, timeout)
testastic.EventuallyEqual(t, expected, getValueFn, timeout)
testastic.EventuallyNil(t, getValueFn, timeout)
testastic.EventuallyNotNil(t, getValueFn, timeout)
testastic.EventuallyNoError(t, getErrFn, timeout)
testastic.EventuallyError(t, getErrFn, timeout)
```

**Options:**

```go
testastic.Eventually(t, condition, 5*time.Second,
    testastic.WithInterval(50*time.Millisecond),
    testastic.WithMessage("waiting for server"),
)
```

## Process Testing

Start and test Go binaries as subprocesses with automatic coverage instrumentation.

### Starting a Process

Build the binary once, then reuse it across tests:

```go
var apiBinary *testastic.Binary

func TestMain(m *testing.M) {
    apiBinary = testastic.BuildBinaryMain(m, "./cmd/api",
        testastic.WithBuildArgs("-tags", "integration"),
    )

    code := testastic.CollectSubprocessCoverage(m, "coverage/process.out")
    apiBinary.Cleanup()
    os.Exit(code)
}

func TestAPI(t *testing.T) {
    proc := apiBinary.Start(t,
        testastic.HTTPCheck(8080, "/health"),
        testastic.WithPort(8080),
        testastic.WithEnv("DATABASE_URL=postgres://localhost/test"),
    )

    resp, err := http.Get(proc.URL() + "/api/users")
    testastic.RequireNoError(t, err)
    defer resp.Body.Close()

    testastic.AssertJSON(t, "testdata/users.expected.json", resp.Body)
}
```

For pre-built binaries, open them and start them explicitly:

```go
proc := testastic.NewBinary(binaryPath).Start(t,
    testastic.HTTPCheck(8080, "/health"),
    testastic.WithPort(8080),
)
```

### Process Options

| Option | Description |
|---|---|
| `WithPort(port)` | TCP port, enables `proc.URL()` |
| `WithEnv(vars...)` | Environment variables (`"KEY=VALUE"`) for `Start` and `RunWithOptions` |
| `WithArgs(args...)` | Command-line arguments |
| `WithReadyTimeout(d)` | Readiness timeout (default: 10s) |
| `WithReadyInterval(d)` | Readiness poll interval (default: 100ms) |
| `WithShutdownTimeout(d)` | Graceful shutdown timeout (default: 5s) |
| `WithCoverDir(dir)` | Override coverage data directory for `Start` and `RunWithOptions` |
| `WithWorkDir(dir)` | Working directory for `BuildBinary`, `BuildBinaryMain`, `Start`, and `RunWithOptions` |

Build options:

| Option | Description |
|---|---|
| `WithBuildArgs(args...)` | Additional `go build` flags |
| `WithWorkDir(dir)` | Working directory for `go build` |

Run options (`Binary.RunWithOptions`):

| Option | Description |
|---|---|
| `WithEnv(vars...)` | Additional environment variables (`"KEY=VALUE"`) |
| `WithStdin(r)` | Standard input reader |
| `WithRunTimeout(d)` | Run timeout (default: 30s) |
| `WithCoverDir(dir)` | Override coverage data directory |
| `WithWorkDir(dir)` | Working directory for the CLI run |

### Custom Ready Checks

Use `ReadyCheckFunc` for custom readiness logic:

```go
workerBinary := testastic.BuildBinary(t, "./cmd/worker")

proc := workerBinary.Start(t,
    testastic.ReadyCheckFunc(func(ctx context.Context) bool {
        var dialer net.Dialer
        conn, err := dialer.DialContext(ctx, "tcp", "localhost:6379")
        if err != nil {
            return false
        }
        conn.Close()
        return true
    }),
)
```

### Collecting Coverage

By default, subprocess coverage data is written to a temp directory and cleaned up. To collect it into a standard Go coverage profile, add a `TestMain`:

```go
func TestMain(m *testing.M) {
    exitCode := testastic.CollectSubprocessCoverage(m, "coverage/process.out")
    cleanup()
    os.Exit(exitCode)
}
```

Run any package-level cleanup after `CollectSubprocessCoverage` returns and before `os.Exit(code)`. Avoid relying on `defer` for that cleanup, because `os.Exit` exits immediately without running deferred functions.

This produces a text profile compatible with `go tool cover`, codecov, and coveralls:

```bash
go tool cover -html=coverage/process.out
```

## Output

Colored diff output (red for expected, green for actual):

```
testastic: assertion failed

  Equal
    expected: "Alice"
    actual:   "Bob"
```

JSON/YAML mismatches show git-style inline diff:

```diff
testastic: assertion failed

  AssertJSON (testdata/user.expected.json)
  {
-   "name": "Alice",
+   "name": "Bob",
    "age": 30
  }
```

Documents up to 50 lines render in full. Larger documents automatically collapse unchanged regions into unified diff hunks (`@@ -start,count +start,count @@`) with 3 lines of surrounding context. Pass `WithDiffContext(n)` to customize the context window or `FullDiff()` to always print the entire document.

// Package testastic provides expressive testing utilities for Go.
//
// Testastic offers structured comparison for JSON, YAML, HTML, and plain text
// documents with support for template-based matchers, alongside general-purpose
// assertions for values, errors, strings, and collections.
//
// # JSON, YAML, HTML, and File Assertions
//
// Compare API responses or rendered documents against expected files with flexible matching:
//
//	testastic.AssertJSON(t, "testdata/user.expected.json", resp.Body)
//	testastic.AssertYAML(t, "testdata/config.expected.yaml", configBytes)
//	testastic.AssertHTML(t, "testdata/page.expected.html", renderedHTML)
//	testastic.AssertFile(t, "testdata/output.expected.txt", actualString)
//
// Input types by assertion:
//   - AssertJSON and AssertYAML: string, []byte, io.Reader, or any struct (auto-marshaled)
//   - AssertHTML and AssertFile: string, []byte, defined string or []byte types, io.Reader, or fmt.Stringer
//
// AssertYAML compares YAML streams document by document, including empty
// documents. Document order is significant, and option paths are resolved
// from each document root.
//
// Expected files support template matchers for dynamic values:
//
//	{
//	  "id": "{{anyUUID}}",
//	  "count": "{{anyInt}}",
//	  "email": "{{regex `^[a-z]+@example\\.com$`}}",
//	  "status": "{{oneOf \"pending\" \"active\"}}",
//	  "timestamp": "{{ignore}}"
//	}
//
// Available built-in matchers:
//   - {{anyString}} - matches any string
//   - {{anyInt}} - matches any integer
//   - {{anyFloat}} - matches any number
//   - {{anyBool}} - matches any boolean
//   - {{anyValue}} - matches any value including null
//   - {{anyUUID}} - matches case-insensitive 8-4-4-4-12 hexadecimal UUID
//     strings (any version/variant, including nil UUIDs and v7/v8)
//   - {{anyDateTime}} - matches ISO 8601 datetime strings
//   - {{anyURL}} - matches HTTP and HTTPS URL strings
//   - {{ignore}} - skips the field during comparison
//   - {{regex `pattern`}} - matches against a regular expression
//   - {{oneOf "a" "b"}} - matches one of the quoted candidates: exact string
//     values, JSON/YAML numbers matching numeric candidates (for example, "1"
//     matches 1 and 1.0), and JSON/YAML booleans matching exact "true" or
//     "false"
//
// Matchers work both as whole values and embedded inside string values across
// JSON, YAML, HTML, and plain text files. For expected files containing literal
// {{...}} syntax (such as Go templates, Helm charts, or GitHub Actions
// workflows), use [DisableMatchers] to match literally or [WithDelimiters] to
// choose alternate delimiters such as "[[" and "]]". If both are supplied,
// [DisableMatchers] takes precedence (matchers are not parsed), though empty
// delimiters are still rejected fatally during option validation.
//
// # Comparison Options
//
// Configure comparison behavior with options:
//
//	testastic.AssertJSON(t, expected, actual,
//	    testastic.IgnoreArrayOrder(),               // ignore order globally
//	    testastic.IgnoreArrayOrderAt("$.items"),    // ignore order at path
//	    testastic.IgnoreFields("id", "timestamp"),  // exclude JSON/YAML fields
//	    testastic.WithDelimiters("[[", "]]"),       // override matcher delimiters
//	    testastic.DisableMatchers(),                // treat expected file literally
//	    testastic.WithDiffContext(5),               // set diff context lines per hunk
//	    testastic.FullDiff(),                       // always show every unchanged line
//	    testastic.WithMessage("user creation"),     // custom failure message
//	    testastic.WithMessagef("user %d", userID),  // formatted failure message
//	)
//
// # HTML-Specific Options
//
// By default, [AssertHTML] uses full-document HTML5 parsing
// ([golang.org/x/net/html.Parse]). Partial snippets are wrapped in
// <html><head></head><body>...</body></html> on missing-file creation and
// updates, and bare context-dependent tags such as <tr>, <td>, <th>, <tbody>,
// and <col> are stripped unless enclosed in their valid parent element (for
// example, <table><tbody>...</tbody></table>). Pass [HTMLFragment] with a
// parent context tag (such as "body", "tbody", "tr", or "select") to parse
// partial snippets without synthetic document wrappers and preserve
// context-dependent tags.
//
// Additional options are available for HTML comparison:
//
//	testastic.AssertHTML(t, expected, actual,
//	    testastic.HTMLFragment("tbody"),                    // parse as fragment inside <tbody>
//	    testastic.IgnoreHTMLComments(),                     // exclude comments
//	    testastic.PreserveWhitespace(),                     // disable whitespace normalization
//	    testastic.IgnoreChildOrder(),                       // order-insensitive globally
//	    testastic.IgnoreChildOrderAt("html > body > ul"),   // order-insensitive at path
//	    testastic.IgnoreElements("script", "style"),        // exclude elements by tag
//	    testastic.IgnoreElementAt("html > body > div[1]"),  // exclude element at path
//	    testastic.IgnoreAttributes("class", "style"),       // exclude attributes globally
//	    testastic.IgnoreAttributeAt("html > body > div@id"), // exclude attribute at path
//	)
//
// In fragment mode ([HTMLFragment]), HTML path options resolve from the
// fragment root rather than html > body (for example, "tr > td" or
// "tr[1]@data-id"). [IgnoreAttributeAt] and [IgnoreChildOrderAt] match fully
// unindexed paths (no [n] suffix on any segment) across all sibling elements
// of each tag, while paths containing any [n] suffix (such as div[1]) match
// exact paths only. [IgnoreElementAt] always matches exact paths only, where
// the first sibling has no index suffix and later siblings use zero-based [1],
// [2], and so on.
//
// # Updating Expected Files
//
// When expected output changes, refresh the golden files with the environment
// variable:
//
//	TESTASTIC_UPDATE=true go test
//
// or per assertion with the Update option:
//
//	testastic.AssertJSON(t, expected, actual, testastic.Update())
//
// Golden-file updates follow one contract across [AssertJSON], [AssertYAML],
// [AssertHTML], and [AssertFile]:
//   - Passing matchers (whole-value or embedded, including custom matchers and
//     custom delimiters) keep their original template expressions.
//   - {{ignore}} fields, nodes, and lines are always preserved.
//   - Failing matchers (including root-level matchers) are replaced with the
//     actual value so the updated file passes on the next test run.
//
// Diff rendering follows terminal environment conventions. NO_COLOR disables
// ANSI colors, FORCE_COLOR enables them, CI disables them by default, and
// TERM=dumb disables them. NO_COLOR takes precedence.
//
// Small document failure diffs (up to 50 lines) render every line in full.
// Larger documents automatically collapse unchanged regions into unified diff
// hunks (@@ -start,count +start,count @@) with 3 lines of context around each
// changed block. Use [WithDiffContext] to override the context line count or
// [FullDiff] to render every unchanged line regardless of document size.
//
// The -update flag is honored too, but only when your package registers it,
// since the test binary rejects flags it does not define:
//
//	var _ = flag.Bool("update", false, "update golden files")
//
// # Basic Assertions
//
// General-purpose assertions for common test scenarios. All general and
// collection assertions accept optional [AssertOption] values via [WithMessage]
// and [WithMessagef] (last-wins when supplied multiple times):
//
//	testastic.Equal(t, expected, actual)
//	testastic.Equal(t, expected, actual, testastic.WithMessagef("user %d name", id))
//	testastic.NotEqual(t, unexpected, actual)
//	testastic.DeepEqual(t, expected, actual)
//
//	testastic.Nil(t, value)
//	testastic.NotNil(t, value)
//	testastic.True(t, condition)
//	testastic.False(t, condition)
//
// # Fatal Assertions
//
// Every assertion has a fatal Require* counterpart (such as [RequireNoError],
// [RequireEqual], [RequireNotNil], [RequireJSON], and [RequireEventually]) that
// stops the test immediately via t.Fatalf on failure:
//
//	resp, err := http.Get(url)
//	testastic.RequireNoError(t, err)
//	defer resp.Body.Close()
//
//	testastic.AssertJSON(t, "testdata/user.expected.json", resp.Body)
//
// # Error Assertions
//
//	testastic.NoError(t, err)
//	testastic.Error(t, err)
//	testastic.ErrorIs(t, err, target)
//	testastic.ErrorAs(t, err, &pathErr)
//	testastic.ErrorContains(t, err, "substring")
//
// # Panic Assertions
//
//	testastic.Panics(t, func() { panic("boom") })
//	testastic.NotPanics(t, func() { safeFunc() })
//
// # Comparison Assertions
//
//	testastic.Greater(t, a, b)
//	testastic.GreaterOrEqual(t, a, b)
//	testastic.Less(t, a, b)
//	testastic.LessOrEqual(t, a, b)
//	testastic.Between(t, value, min, max)
//
// # String Assertions
//
//	testastic.Contains(t, s, "substring")
//	testastic.NotContains(t, s, "substring")
//	testastic.HasPrefix(t, s, "prefix")
//	testastic.NotHasPrefix(t, s, "prefix")
//	testastic.HasSuffix(t, s, "suffix")
//	testastic.NotHasSuffix(t, s, "suffix")
//	testastic.Matches(t, s, `^\d+$`)
//
// Contains, NotContains, HasPrefix, NotHasPrefix, HasSuffix, NotHasSuffix,
// and Matches accept string, []byte, defined string or []byte types, or fmt.Stringer inputs.
//
// # Collection Assertions
//
//	testastic.Len(t, slice, 3)
//	testastic.Empty(t, slice)
//	testastic.NotEmpty(t, slice)
//	testastic.SliceContains(t, slice, element)
//	testastic.SliceNotContains(t, slice, element)
//	testastic.SliceEqual(t, expected, actual)
//	testastic.MapHasKey(t, m, "key")
//	testastic.MapNotHasKey(t, m, "key")
//	testastic.MapHasValue(t, m, "value")
//	testastic.MapNotHasValue(t, m, "value")
//	testastic.MapEqual(t, expected, actual)
//
// Len, Empty, and NotEmpty support slices, maps, strings, arrays, and channels.
// They treat untyped nil as length 0 and fail fatally for non-collection types
// (including pointers).
//
// # Eventual Assertions
//
// For asynchronous operations, retry until a condition is met or timeout is reached.
// The condition is checked immediately, then at regular intervals (default 100ms).
//
//	testastic.Eventually(t, func() bool {
//	    return server.IsReady()
//	}, 5*time.Second)
//
//	testastic.EventuallyFalse(t, func() bool {
//	    return server.IsProcessing()
//	}, 5*time.Second)
//
//	testastic.EventuallyEqual(t, "ready", func() string {
//	    return service.Status()
//	}, 3*time.Second, testastic.WithInterval(50*time.Millisecond))
//
//	testastic.EventuallyNil(t, func() *Item {
//	    return cache.Get("key")
//	}, 2*time.Second)
//
//	testastic.EventuallyNotNil(t, func() *Item {
//	    return cache.Get("key")
//	}, 2*time.Second)
//
//	testastic.EventuallyNoError(t, func() error {
//	    _, err := client.Ping()
//	    return err
//	}, 5*time.Second)
//
//	testastic.EventuallyError(t, func() error {
//	    return service.HealthCheck()
//	}, 3*time.Second)
//
// Configure polling with [WithInterval], [WithMessage], and [WithMessagef]:
//
//	testastic.Eventually(t, condition, 5*time.Second,
//	    testastic.WithInterval(50*time.Millisecond),
//	    testastic.WithMessage("waiting for server startup"),
//	)
//
// # Custom Matchers
//
// Register custom matchers per assertion with [WithMatcher] (or store a
// reusable [DocumentOption] variable in your test package):
//
//	testastic.AssertJSON(t, expected, actual,
//	    testastic.WithMatcher("customID", func(args string) (testastic.Matcher, error) {
//	        return myCustomMatcher{}, nil
//	    }),
//	)
//
// Then use in expected files: "id": "{{customID}}". See [Matcher] for the
// runtime value types passed to Match in each document format (for example,
// JSON numbers arrive as [encoding/json.Number]).
//
// # Process and CLI Testing
//
// Build coverage-instrumented Go binaries once and exercise them as short-lived
// CLI commands or long-running services:
//
//	var apiBinary *testastic.Binary
//
//	func TestMain(m *testing.M) {
//	    apiBinary = testastic.BuildBinaryMain(m, "./cmd/api")
//	    code := testastic.CollectSubprocessCoverage(m, "coverage/process.out")
//	    apiBinary.Cleanup()
//	    os.Exit(code)
//	}
//
//	func TestAPI(t *testing.T) {
//	    proc := apiBinary.Start(t,
//	        testastic.HTTPCheck(8080, "/health"),
//	        testastic.WithPort(8080),
//	        testastic.WithEnv("APP_ENV=test"),
//	    )
//
//	    resp, err := http.Get(proc.URL() + "/api/users")
//	    testastic.RequireNoError(t, err)
//	    defer resp.Body.Close()
//
//	    testastic.AssertJSON(t, "testdata/users.expected.json", resp.Body)
//	}
//
// For CLI binaries, use [Binary.Run] or [Binary.RunWithOptions] (with
// [WithEnv], [WithStdin], [WithRunTimeout], [WithCoverDir], and [WithWorkDir])
// to capture stdout, stderr, exit code, and coverage directory in a
// [RunResult]. Use [BuildBinary] for per-test builds or [NewBinary] for
// pre-built executables.
package testastic

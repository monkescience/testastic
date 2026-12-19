package testastic_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/monkescience/testastic"
)

func TestRequireDocumentAssertions(t *testing.T) {
	t.Parallel()

	t.Run("RequireJSON pass and fail", func(t *testing.T) {
		t.Parallel()

		// given: an expected JSON file
		dir := t.TempDir()
		path := filepath.Join(dir, "expected.json")

		err := os.WriteFile(path, []byte(`{"name": "Alice"}`), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected JSON: %v", err)
		}

		mt := &mockT{}

		// when: asserting matching and mismatching JSON with RequireJSON
		testastic.RequireJSON(t, path, `{"name": "Alice"}`)
		testastic.RequireJSON(mt, path, `{"name": "Bob"}`)

		// then: the matching call passes and the mismatch fails fatally
		assertFatalFailure(t, mt, "RequireJSON")
	})

	t.Run("RequireYAML pass and fail", func(t *testing.T) {
		t.Parallel()

		// given: an expected YAML file
		dir := t.TempDir()
		path := filepath.Join(dir, "expected.yaml")

		err := os.WriteFile(path, []byte("name: Alice\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected YAML: %v", err)
		}

		mt := &mockT{}

		// when: asserting matching and mismatching YAML with RequireYAML
		testastic.RequireYAML(t, path, "name: Alice\n")
		testastic.RequireYAML(mt, path, "name: Bob\n")

		// then: the matching call passes and the mismatch fails fatally
		assertFatalFailure(t, mt, "RequireYAML")
	})

	t.Run("RequireHTML pass and fail", func(t *testing.T) {
		t.Parallel()

		// given: an expected HTML file
		dir := t.TempDir()
		path := filepath.Join(dir, "expected.html")

		err := os.WriteFile(path, []byte("<p>Hello</p>"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected HTML: %v", err)
		}

		mt := &mockT{}

		// when: asserting matching and mismatching HTML with RequireHTML
		testastic.RequireHTML(t, path, "<p>Hello</p>")
		testastic.RequireHTML(mt, path, "<p>World</p>")

		// then: the matching call passes and the mismatch fails fatally
		assertFatalFailure(t, mt, "RequireHTML")
	})

	t.Run("RequireFile pass and fail", func(t *testing.T) {
		t.Parallel()

		// given: an expected plain text file
		dir := t.TempDir()
		path := filepath.Join(dir, "expected.txt")

		err := os.WriteFile(path, []byte("hello world\n"), 0o600)
		if err != nil {
			t.Fatalf("failed to write expected file: %v", err)
		}

		mt := &mockT{}

		// when: asserting matching and mismatching text with RequireFile
		testastic.RequireFile(t, path, "hello world\n")
		testastic.RequireFile(mt, path, "goodbye world\n")

		// then: the matching call passes and the mismatch fails fatally
		assertFatalFailure(t, mt, "RequireFile")
	})
}

func TestRequireBasicAssertions(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("sentinel")

	var targetErr *testError

	cases := []struct {
		name string
		pass func(mt *mockT)
		fail func(mt *mockT)
	}{
		{
			name: "RequireEqual",
			pass: func(mt *mockT) { testastic.RequireEqual(mt, 1, 1) },
			fail: func(mt *mockT) { testastic.RequireEqual(mt, 1, 2, testastic.WithMessagef("custom %d", 1)) },
		},
		{
			name: "RequireNotEqual",
			pass: func(mt *mockT) { testastic.RequireNotEqual(mt, 1, 2) },
			fail: func(mt *mockT) { testastic.RequireNotEqual(mt, 1, 1, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireDeepEqual",
			pass: func(mt *mockT) { testastic.RequireDeepEqual(mt, []int{1}, []int{1}) },
			fail: func(mt *mockT) { testastic.RequireDeepEqual(mt, []int{1}, []int{2}, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNil",
			pass: func(mt *mockT) { testastic.RequireNil(mt, nil) },
			fail: func(mt *mockT) { testastic.RequireNil(mt, 1, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotNil",
			pass: func(mt *mockT) { testastic.RequireNotNil(mt, 1) },
			fail: func(mt *mockT) { testastic.RequireNotNil(mt, nil, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireTrue",
			pass: func(mt *mockT) { testastic.RequireTrue(mt, true) },
			fail: func(mt *mockT) { testastic.RequireTrue(mt, false, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireFalse",
			pass: func(mt *mockT) { testastic.RequireFalse(mt, false) },
			fail: func(mt *mockT) { testastic.RequireFalse(mt, true, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNoError",
			pass: func(mt *mockT) { testastic.RequireNoError(mt, nil) },
			fail: func(mt *mockT) { testastic.RequireNoError(mt, sentinel, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireError",
			pass: func(mt *mockT) { testastic.RequireError(mt, sentinel) },
			fail: func(mt *mockT) { testastic.RequireError(mt, nil, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireErrorIs",
			pass: func(mt *mockT) { testastic.RequireErrorIs(mt, sentinel, sentinel) },
			fail: func(mt *mockT) { testastic.RequireErrorIs(mt, nil, sentinel, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireErrorContains",
			pass: func(mt *mockT) { testastic.RequireErrorContains(mt, sentinel, "sent") },
			fail: func(mt *mockT) {
				testastic.RequireErrorContains(mt, sentinel, "missing", testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireErrorAs",
			pass: func(mt *mockT) { testastic.RequireErrorAs(mt, &testError{msg: "x"}, &targetErr) },
			fail: func(mt *mockT) { testastic.RequireErrorAs(mt, sentinel, &targetErr, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireGreater",
			pass: func(mt *mockT) { testastic.RequireGreater(mt, 2, 1) },
			fail: func(mt *mockT) { testastic.RequireGreater(mt, 1, 2, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireGreaterOrEqual",
			pass: func(mt *mockT) { testastic.RequireGreaterOrEqual(mt, 2, 2) },
			fail: func(mt *mockT) { testastic.RequireGreaterOrEqual(mt, 1, 2, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireLess",
			pass: func(mt *mockT) { testastic.RequireLess(mt, 1, 2) },
			fail: func(mt *mockT) { testastic.RequireLess(mt, 2, 1, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireLessOrEqual",
			pass: func(mt *mockT) { testastic.RequireLessOrEqual(mt, 2, 2) },
			fail: func(mt *mockT) { testastic.RequireLessOrEqual(mt, 3, 2, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireBetween",
			pass: func(mt *mockT) { testastic.RequireBetween(mt, 5, 1, 10) },
			fail: func(mt *mockT) { testastic.RequireBetween(mt, 20, 1, 10, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireContains",
			pass: func(mt *mockT) { testastic.RequireContains(mt, "hello world", "world") },
			fail: func(mt *mockT) { testastic.RequireContains(mt, "hello", "world", testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotContains",
			pass: func(mt *mockT) { testastic.RequireNotContains(mt, "hello", "world") },
			fail: func(mt *mockT) {
				testastic.RequireNotContains(mt, "hello world", "world", testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireHasPrefix",
			pass: func(mt *mockT) { testastic.RequireHasPrefix(mt, "hello", "hel") },
			fail: func(mt *mockT) { testastic.RequireHasPrefix(mt, "hello", "wor", testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotHasPrefix",
			pass: func(mt *mockT) { testastic.RequireNotHasPrefix(mt, "hello", "wor") },
			fail: func(mt *mockT) { testastic.RequireNotHasPrefix(mt, "hello", "hel", testastic.WithMessage("custom")) },
		},
		{
			name: "RequireHasSuffix",
			pass: func(mt *mockT) { testastic.RequireHasSuffix(mt, "hello", "llo") },
			fail: func(mt *mockT) { testastic.RequireHasSuffix(mt, "hello", "wor", testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotHasSuffix",
			pass: func(mt *mockT) { testastic.RequireNotHasSuffix(mt, "hello", "wor") },
			fail: func(mt *mockT) { testastic.RequireNotHasSuffix(mt, "hello", "llo", testastic.WithMessage("custom")) },
		},
		{
			name: "RequireMatches",
			pass: func(mt *mockT) { testastic.RequireMatches(mt, "123", `^\d+$`) },
			fail: func(mt *mockT) { testastic.RequireMatches(mt, "abc", `^\d+$`, testastic.WithMessage("custom")) },
		},
		{
			name: "RequirePanics",
			pass: func(mt *mockT) { testastic.RequirePanics(mt, func() { panic("boom") }) },
			fail: func(mt *mockT) { testastic.RequirePanics(mt, func() {}, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotPanics",
			pass: func(mt *mockT) { testastic.RequireNotPanics(mt, func() {}) },
			fail: func(mt *mockT) {
				testastic.RequireNotPanics(mt, func() { panic("boom") }, testastic.WithMessage("custom"))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: separate mocks for passing and failing cases
			passT := &mockT{}
			failT := &mockT{}

			// when: invoking the fatal assertion on passing and failing inputs
			tc.pass(passT)
			tc.fail(failT)

			// then: the passing call succeeds and the failing call fails fatally with the message
			if passT.failed {
				t.Errorf("%s: expected pass, but failed with:\n%s", tc.name, passT.message)
			}

			assertFatalFailure(t, failT, tc.name)

			if !strings.Contains(failT.message, "message:  custom") {
				t.Errorf("%s: expected custom message in failure output, got:\n%s", tc.name, failT.message)
			}
		})
	}
}

func TestRequireCollectionAssertions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		pass func(mt *mockT)
		fail func(mt *mockT)
	}{
		{
			name: "RequireLen",
			pass: func(mt *mockT) { testastic.RequireLen(mt, []int{1, 2}, 2) },
			fail: func(mt *mockT) { testastic.RequireLen(mt, []int{1}, 2, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireEmpty",
			pass: func(mt *mockT) { testastic.RequireEmpty(mt, []int{}) },
			fail: func(mt *mockT) { testastic.RequireEmpty(mt, []int{1}, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireNotEmpty",
			pass: func(mt *mockT) { testastic.RequireNotEmpty(mt, []int{1}) },
			fail: func(mt *mockT) { testastic.RequireNotEmpty(mt, []int{}, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireSliceContains",
			pass: func(mt *mockT) { testastic.RequireSliceContains(mt, []int{1, 2}, 2) },
			fail: func(mt *mockT) { testastic.RequireSliceContains(mt, []int{1, 2}, 3, testastic.WithMessage("custom")) },
		},
		{
			name: "RequireSliceNotContains",
			pass: func(mt *mockT) { testastic.RequireSliceNotContains(mt, []int{1, 2}, 3) },
			fail: func(mt *mockT) {
				testastic.RequireSliceNotContains(mt, []int{1, 2}, 2, testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireSliceEqual",
			pass: func(mt *mockT) { testastic.RequireSliceEqual(mt, []int{1, 2}, []int{1, 2}) },
			fail: func(mt *mockT) {
				testastic.RequireSliceEqual(mt, []int{1, 2}, []int{1, 3}, testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireMapHasKey",
			pass: func(mt *mockT) { testastic.RequireMapHasKey(mt, map[string]int{"a": 1}, "a") },
			fail: func(mt *mockT) {
				testastic.RequireMapHasKey(mt, map[string]int{"a": 1}, "b", testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireMapNotHasKey",
			pass: func(mt *mockT) { testastic.RequireMapNotHasKey(mt, map[string]int{"a": 1}, "b") },
			fail: func(mt *mockT) {
				testastic.RequireMapNotHasKey(mt, map[string]int{"a": 1}, "a", testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireMapHasValue",
			pass: func(mt *mockT) { testastic.RequireMapHasValue(mt, map[string]int{"a": 1}, 1) },
			fail: func(mt *mockT) {
				testastic.RequireMapHasValue(mt, map[string]int{"a": 1}, 2, testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireMapNotHasValue",
			pass: func(mt *mockT) { testastic.RequireMapNotHasValue(mt, map[string]int{"a": 1}, 2) },
			fail: func(mt *mockT) {
				testastic.RequireMapNotHasValue(mt, map[string]int{"a": 1}, 1, testastic.WithMessage("custom"))
			},
		},
		{
			name: "RequireMapEqual",
			pass: func(mt *mockT) { testastic.RequireMapEqual(mt, map[string]int{"a": 1}, map[string]int{"a": 1}) },
			fail: func(mt *mockT) {
				testastic.RequireMapEqual(mt, map[string]int{"a": 1}, map[string]int{"a": 2}, testastic.WithMessage("custom"))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: separate mocks for passing and failing collection cases
			passT := &mockT{}
			failT := &mockT{}

			// when: invoking the fatal collection assertion on passing and failing inputs
			tc.pass(passT)
			tc.fail(failT)

			// then: the passing call succeeds and the failing call fails fatally with the message
			if passT.failed {
				t.Errorf("%s: expected pass, but failed with:\n%s", tc.name, passT.message)
			}

			assertFatalFailure(t, failT, tc.name)

			if !strings.Contains(failT.message, "message:  custom") {
				t.Errorf("%s: expected custom message in failure output, got:\n%s", tc.name, failT.message)
			}
		})
	}
}

func TestRequireEventuallyAssertions(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("boom")
	shortTimeout := 25 * time.Millisecond
	shortInterval := testastic.WithInterval(5 * time.Millisecond)

	cases := []struct {
		name string
		pass func(mt *mockT)
		fail func(mt *mockT)
	}{
		{
			name: "RequireEventually",
			pass: func(mt *mockT) { testastic.RequireEventually(mt, func() bool { return true }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventually(mt, func() bool { return false }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyFalse",
			pass: func(mt *mockT) { testastic.RequireEventuallyFalse(mt, func() bool { return false }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventuallyFalse(mt, func() bool { return true }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyEqual",
			pass: func(mt *mockT) {
				testastic.RequireEventuallyEqual(mt, "ready", func() string { return "ready" }, shortTimeout)
			},
			fail: func(mt *mockT) {
				testastic.RequireEventuallyEqual(mt, "ready", func() string { return "pending" }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyNil",
			pass: func(mt *mockT) { testastic.RequireEventuallyNil(mt, func() any { return nil }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventuallyNil(mt, func() any { return "x" }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyNotNil",
			pass: func(mt *mockT) { testastic.RequireEventuallyNotNil(mt, func() any { return "x" }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventuallyNotNil(mt, func() any { return nil }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyNoError",
			pass: func(mt *mockT) { testastic.RequireEventuallyNoError(mt, func() error { return nil }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventuallyNoError(mt, func() error { return sentinel }, shortTimeout, shortInterval)
			},
		},
		{
			name: "RequireEventuallyError",
			pass: func(mt *mockT) { testastic.RequireEventuallyError(mt, func() error { return sentinel }, shortTimeout) },
			fail: func(mt *mockT) {
				testastic.RequireEventuallyError(mt, func() error { return nil }, shortTimeout, shortInterval)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: separate mocks for passing and failing eventual cases
			passT := &mockT{}
			failT := &mockT{}

			// when: invoking the fatal eventual assertion on passing and failing inputs
			tc.pass(passT)
			tc.fail(failT)

			// then: the passing call succeeds and the failing call fails fatally
			if passT.failed {
				t.Errorf("%s: expected pass, but failed with:\n%s", tc.name, passT.message)
			}

			assertFatalFailure(t, failT, tc.name)
		})
	}
}

type goexitT struct {
	testing.TB
	fatalCalled bool
	helperPCs   map[uintptr]struct{}
	callers     []uintptr
}

func (g *goexitT) Helper() {
	if g.helperPCs == nil {
		g.helperPCs = make(map[uintptr]struct{})
	}

	var pcs [1]uintptr

	n := runtime.Callers(2, pcs[:])
	if n != 1 {
		return
	}

	fn := runtime.FuncForPC(pcs[0])
	if fn == nil {
		return
	}

	g.helperPCs[fn.Entry()] = struct{}{}
}

func (g *goexitT) Fatalf(_ string, _ ...any) {
	g.fatalCalled = true

	var pcs [16]uintptr

	n := runtime.Callers(2, pcs[:])
	g.callers = append(g.callers[:0], pcs[:n]...)

	runtime.Goexit()
}

func TestRequireHaltsExecutionAndMarksHelpers(t *testing.T) {
	t.Parallel()

	// given: a testing.TB double that terminates via runtime.Goexit on Fatalf
	gt := &goexitT{}
	reachedAfterRequire := false
	done := make(chan struct{})

	// when: calling RequireNoError with a non-nil error inside a goroutine
	go func() {
		defer close(done)

		testastic.RequireNoError(gt, errors.New("boom"))

		reachedAfterRequire = true
	}()

	<-done

	// then: execution stops immediately and every testastic frame called tb.Helper
	if !gt.fatalCalled {
		t.Fatal("expected RequireNoError to call Fatalf")
	}

	if reachedAfterRequire {
		t.Fatal("expected RequireNoError to halt execution before subsequent statements")
	}

	for _, pc := range gt.callers {
		fn := runtime.FuncForPC(pc)
		if fn == nil {
			continue
		}

		name := fn.Name()
		if !strings.HasPrefix(name, "github.com/monkescience/testastic.") ||
			strings.HasPrefix(name, "github.com/monkescience/testastic_test.") {
			continue
		}

		if _, ok := gt.helperPCs[fn.Entry()]; !ok {
			t.Errorf("expected helper frame %s to call tb.Helper()", name)
		}
	}
}

func assertFatalFailure(t *testing.T, mt *mockT, name string) {
	t.Helper()

	if !mt.failed {
		t.Errorf("%s: expected failure, but assertion passed", name)
	}

	if !mt.fatal {
		t.Errorf("%s: expected fatal failure (Fatalf), but got non-fatal Errorf", name)
	}
}

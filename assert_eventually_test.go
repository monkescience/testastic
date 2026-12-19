package testastic_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkescience/testastic"
)

func TestEventually(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a condition that is immediately true
		// when: calling Eventually
		// then: it succeeds without waiting
		start := time.Now()

		testastic.Eventually(t, func() bool {
			return true
		}, 1*time.Second)

		elapsed := time.Since(start)

		if elapsed > 50*time.Millisecond {
			t.Errorf("expected immediate success, took %v", elapsed)
		}
	})

	t.Run("success after retries", func(t *testing.T) {
		t.Parallel()

		// given: a condition that becomes true after a few attempts
		var counter atomic.Int32

		condition := func() bool {
			return counter.Add(1) >= 3
		}

		// when: calling Eventually with short interval
		testastic.Eventually(t, condition, 1*time.Second, testastic.WithInterval(10*time.Millisecond))

		// then: it succeeds after retries
		if counter.Load() < 3 {
			t.Errorf("expected at least 3 calls, got %d", counter.Load())
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a condition that never becomes true
		mt := &mockT{}

		// when: calling Eventually with short timeout
		testastic.Eventually(mt, func() bool {
			return false
		}, 100*time.Millisecond, testastic.WithInterval(20*time.Millisecond))

		// then: it fails with timeout error
		if !mt.failed {
			t.Error("expected Eventually to fail on timeout")
		}

		if !strings.Contains(mt.message, "timed out") {
			t.Errorf("expected timeout message, got: %s", mt.message)
		}
	})

	t.Run("with message", func(t *testing.T) {
		t.Parallel()

		// given: a condition that fails with a custom message
		mt := &mockT{}

		// when: calling Eventually with WithMessage
		testastic.Eventually(mt, func() bool {
			return false
		}, 50*time.Millisecond, testastic.WithMessage("waiting for server"))

		// then: the failure message includes the custom message
		if !mt.failed {
			t.Error("expected Eventually to fail")
		}

		if !strings.Contains(mt.message, "waiting for server") {
			t.Errorf("expected custom message, got: %s", mt.message)
		}
	})

	t.Run("with interval", func(t *testing.T) {
		t.Parallel()

		// given: a condition that counts calls
		var counter atomic.Int32

		condition := func() bool {
			counter.Add(1)

			return false
		}

		mt := &mockT{}

		// when: calling Eventually with 50ms interval for 150ms
		testastic.Eventually(mt, condition, 150*time.Millisecond, testastic.WithInterval(50*time.Millisecond))

		// then: it should be called approximately 3-4 times (initial + 2-3 retries)
		calls := counter.Load()

		if calls < 2 || calls > 5 {
			t.Errorf("expected 2-5 calls with 50ms interval over 150ms, got %d", calls)
		}
	})

	t.Run("zero interval does not panic", func(t *testing.T) {
		t.Parallel()

		// given: a zero polling interval
		mt := &mockT{}

		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("expected Eventually not to panic, recovered: %v", recovered)
			}
		}()

		// when: calling Eventually with a zero interval
		testastic.Eventually(mt, func() bool {
			return false
		}, time.Millisecond, testastic.WithInterval(0))

		// then: it fails normally on timeout
		if !mt.failed {
			t.Error("expected Eventually to fail on timeout")
		}
	})

	t.Run("timeout wins over interval", func(t *testing.T) {
		// given: a timeout much shorter than the polling interval
		mt := &mockT{}
		start := time.Now()

		// when: calling Eventually with a condition that never passes
		testastic.Eventually(mt, func() bool {
			return false
		}, 30*time.Millisecond, testastic.WithInterval(500*time.Millisecond))

		// then: it times out near the deadline instead of waiting for the interval
		elapsed := time.Since(start)

		if !mt.failed {
			t.Error("expected Eventually to fail on timeout")
		}

		if elapsed > 300*time.Millisecond {
			t.Errorf("expected timeout before polling interval, took %v", elapsed)
		}
	})

	t.Run("with formatted message and nil option", func(t *testing.T) {
		t.Parallel()

		// given: a condition that never succeeds with nil and formatted message options
		mt := &mockT{}

		// when: calling Eventually with nil, WithMessage, and WithMessagef
		testastic.Eventually(mt, func() bool {
			return false
		}, 30*time.Millisecond,
			nil,
			testastic.WithInterval(10*time.Millisecond),
			testastic.WithMessage("first"),
			testastic.WithMessagef("attempt %d%% failed", 100),
		)

		// then: the failure includes the last formatted message
		if !mt.failed {
			t.Fatal("expected Eventually to fail")
		}

		if !strings.Contains(mt.message, "\n    message:  attempt 100% failed") {
			t.Errorf("expected formatted message, got: %s", mt.message)
		}

		if strings.Contains(mt.message, "first") {
			t.Errorf("expected earlier message to be overwritten, got: %s", mt.message)
		}
	})

	t.Run("invalid timeout includes message", func(t *testing.T) {
		t.Parallel()

		// given: a non-positive timeout and a custom message
		mt := &mockT{}

		// when: calling Eventually with zero timeout and WithMessage
		testastic.Eventually(mt, func() bool {
			return true
		}, 0, testastic.WithMessage("invalid timeout context"))

		// then: the invalid timeout fails fatally and includes the message
		if !mt.failed || !mt.fatal {
			t.Fatal("expected Eventually to fail fatally")
		}

		if !strings.Contains(mt.message, "timeout must be greater than zero") {
			t.Errorf("expected invalid timeout error, got: %s", mt.message)
		}

		if !strings.Contains(mt.message, "\n    message:  invalid timeout context") {
			t.Errorf("expected message on invalid timeout, got: %s", mt.message)
		}
	})

	t.Run("negative interval fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: a negative polling interval
		mt := &mockT{}

		// when: calling Eventually with a negative interval
		testastic.Eventually(mt, func() bool { return true }, time.Second,
			testastic.WithInterval(-10*time.Millisecond),
			testastic.WithMessage("bad interval"),
		)

		// then: it fails fatally with an interval error and custom message
		if !mt.fatal {
			t.Error("expected negative interval to fail fatally")
		}

		if !strings.Contains(mt.message, "interval must not be negative") {
			t.Errorf("expected negative interval message, got:\n%s", mt.message)
		}

		if !strings.Contains(mt.message, "bad interval") {
			t.Errorf("expected custom message in output, got:\n%s", mt.message)
		}
	})

	t.Run("nil callback fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: nil callbacks for all Eventually variants
		mtCond := &mockT{}
		mtFalse := &mockT{}
		mtEqual := &mockT{}
		mtNil := &mockT{}
		mtNotNil := &mockT{}
		mtNoErr := &mockT{}
		mtErr := &mockT{}

		// when: calling each Eventually variant with a nil callback
		testastic.Eventually(mtCond, nil, time.Second)
		testastic.EventuallyFalse(mtFalse, nil, time.Second)
		testastic.EventuallyEqual(mtEqual, 1, nil, time.Second)
		testastic.EventuallyNil[*int](mtNil, nil, time.Second)
		testastic.EventuallyNotNil[*int](mtNotNil, nil, time.Second)
		testastic.EventuallyNoError(mtNoErr, nil, time.Second)
		testastic.EventuallyError(mtErr, nil, time.Second)

		// then: each fails fatally with a nil callback message
		for _, mt := range []*mockT{mtCond, mtFalse, mtEqual, mtNil, mtNotNil, mtNoErr, mtErr} {
			if !mt.fatal {
				t.Error("expected nil callback to fail fatally")
			}

			if !strings.Contains(mt.message, "callback must not be nil") {
				t.Errorf("expected nil callback message, got:\n%s", mt.message)
			}
		}
	})

	t.Run("typed EventuallyNil and EventuallyNotNil accept typed getters and report last value", func(t *testing.T) {
		t.Parallel()

		// given: typed pointer getters returning nil and non-nil pointers
		val := 42

		var nilPtr *int

		mtNilFail := &mockT{}

		// when: asserting with typed getters directly
		testastic.EventuallyNil(t, func() *int { return nilPtr }, 50*time.Millisecond)
		testastic.EventuallyNotNil(t, func() *int { return &val }, 50*time.Millisecond)
		testastic.RequireEventuallyNil(t, func() *int { return nilPtr }, 50*time.Millisecond)
		testastic.RequireEventuallyNotNil(t, func() *int { return &val }, 50*time.Millisecond)
		testastic.EventuallyNil(mtNilFail, func() *int { return &val }, 30*time.Millisecond,
			testastic.WithInterval(10*time.Millisecond))

		// then: matching assertions pass and timeout reports expected nil with the last non-nil value
		if !mtNilFail.failed {
			t.Error("expected EventuallyNil to fail")
		}

		if !strings.Contains(mtNilFail.message, "expected:") {
			t.Errorf("expected 'expected:' in message, got:\n%s", mtNilFail.message)
		}

		if !strings.Contains(mtNilFail.message, fmt.Sprintf("%v", &val)) {
			t.Errorf("expected pointer %v in message, got:\n%s", &val, mtNilFail.message)
		}

		if strings.Contains(mtNilFail.message, "no check completed") {
			t.Errorf("did not expect 'no check completed' in message, got:\n%s", mtNilFail.message)
		}
	})

	t.Run("blocking first check reports incomplete check instead of zero value", func(t *testing.T) {
		t.Parallel()

		// given: callbacks that block longer than the assertion timeout
		release := make(chan struct{})
		defer close(release)

		mtEqual := &mockT{}
		mtNoErr := &mockT{}
		mtNil := &mockT{}
		mtNotNil := &mockT{}

		// when: EventuallyEqual, EventuallyNoError, EventuallyNil, and EventuallyNotNil time out before first completion
		testastic.EventuallyEqual(mtEqual, 0, func() int {
			<-release

			return 1
		}, 20*time.Millisecond)
		testastic.EventuallyNoError(mtNoErr, func() error {
			<-release

			return errors.New("late")
		}, 20*time.Millisecond)
		testastic.EventuallyNil(mtNil, func() *int {
			<-release

			return nil
		}, 20*time.Millisecond)
		testastic.EventuallyNotNil(mtNotNil, func() *int {
			<-release

			return nil
		}, 20*time.Millisecond)

		// then: each reports that no check completed rather than printing misleading zero values
		if !strings.Contains(mtEqual.message, "no check completed before timeout") {
			t.Errorf("expected incomplete check message for EventuallyEqual, got:\n%s", mtEqual.message)
		}

		if !strings.Contains(mtNoErr.message, "no check completed before timeout") {
			t.Errorf("expected incomplete check message for EventuallyNoError, got:\n%s", mtNoErr.message)
		}

		if strings.Contains(mtNoErr.message, "last error: nil") {
			t.Errorf("did not expect 'last error: nil' in EventuallyNoError message, got:\n%s", mtNoErr.message)
		}

		if !strings.Contains(mtNil.message, "no check completed before timeout") {
			t.Errorf("expected incomplete check message for EventuallyNil, got:\n%s", mtNil.message)
		}

		if !strings.Contains(mtNotNil.message, "no check completed before timeout") {
			t.Errorf("expected incomplete check message for EventuallyNotNil, got:\n%s", mtNotNil.message)
		}
	})
}

func TestEventuallyFalse(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a condition that becomes false
		var processing atomic.Bool

		processing.Store(true)

		go func() {
			time.Sleep(50 * time.Millisecond)
			processing.Store(false)
		}()

		// when: calling EventuallyFalse
		// then: it succeeds when the condition becomes false
		testastic.EventuallyFalse(t, processing.Load, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a condition that stays true
		mt := &mockT{}

		// when: calling EventuallyFalse
		testastic.EventuallyFalse(mt, func() bool {
			return true
		}, 50*time.Millisecond)

		// then: it fails on timeout
		if !mt.failed {
			t.Error("expected EventuallyFalse to fail")
		}
	})
}

func TestEventuallyEqual(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a value that immediately matches
		// when: calling EventuallyEqual
		// then: it succeeds immediately
		testastic.EventuallyEqual(t, "ready", func() string {
			return "ready"
		}, 1*time.Second)
	})

	t.Run("success after change", func(t *testing.T) {
		t.Parallel()

		// given: a value that changes to match expected
		var status atomic.Value

		status.Store("starting")

		go func() {
			time.Sleep(50 * time.Millisecond)
			status.Store("ready")
		}()

		// when: calling EventuallyEqual
		// then: it succeeds when the value matches
		testastic.EventuallyEqual(t, "ready", func() string {
			v, ok := status.Load().(string)
			if !ok {
				return ""
			}

			return v
		}, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a value that never matches
		mt := &mockT{}

		// when: calling EventuallyEqual
		testastic.EventuallyEqual(mt, "expected", func() string {
			return "actual"
		}, 50*time.Millisecond)

		// then: it fails with expected and actual values
		if !mt.failed {
			t.Error("expected EventuallyEqual to fail")
		}

		if !strings.Contains(mt.message, "expected") {
			t.Errorf("expected message to contain 'expected', got: %s", mt.message)
		}

		if !strings.Contains(mt.message, "actual") {
			t.Errorf("expected message to contain 'actual', got: %s", mt.message)
		}
	})

	t.Run("integer", func(t *testing.T) {
		t.Parallel()

		// given: an integer counter
		var counter atomic.Int32

		go func() {
			for range 5 {
				time.Sleep(20 * time.Millisecond)
				counter.Add(1)
			}
		}()

		// when: calling EventuallyEqual with integer type
		// then: it succeeds when the value matches
		testastic.EventuallyEqual(t, int32(5), counter.Load, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})
}

func TestEventuallyNil(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a value that is immediately nil
		// when: calling EventuallyNil
		// then: it succeeds immediately
		testastic.EventuallyNil(t, func() any {
			return nil
		}, 1*time.Second)
	})

	t.Run("success after clear", func(t *testing.T) {
		t.Parallel()

		// given: a value that becomes nil (using pointer to track nil state)
		var cleared atomic.Bool

		go func() {
			time.Sleep(50 * time.Millisecond)
			cleared.Store(true)
		}()

		// when: calling EventuallyNil
		// then: it succeeds when the value becomes nil
		testastic.EventuallyNil(t, func() any {
			if cleared.Load() {
				return nil
			}

			return "something"
		}, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a value that is never nil
		mt := &mockT{}

		// when: calling EventuallyNil
		testastic.EventuallyNil(mt, func() any {
			return "not nil"
		}, 50*time.Millisecond)

		// then: it fails on timeout
		if !mt.failed {
			t.Error("expected EventuallyNil to fail")
		}
	})
}

func TestEventuallyNotNil(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a value that is immediately not nil
		// when: calling EventuallyNotNil
		// then: it succeeds immediately
		testastic.EventuallyNotNil(t, func() any {
			return "value"
		}, 1*time.Second)
	})

	t.Run("success after set", func(t *testing.T) {
		t.Parallel()

		// given: a value that becomes non-nil
		var value atomic.Value

		go func() {
			time.Sleep(50 * time.Millisecond)
			value.Store("something")
		}()

		// when: calling EventuallyNotNil
		// then: it succeeds when the value becomes non-nil
		testastic.EventuallyNotNil(t, value.Load, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a value that is always nil
		mt := &mockT{}

		// when: calling EventuallyNotNil
		testastic.EventuallyNotNil(mt, func() any {
			return nil
		}, 50*time.Millisecond)

		// then: it fails on timeout
		if !mt.failed {
			t.Error("expected EventuallyNotNil to fail")
		}
	})
}

func TestEventuallyNoError(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a function that returns no error
		// when: calling EventuallyNoError
		// then: it succeeds immediately
		testastic.EventuallyNoError(t, func() error {
			return nil
		}, 1*time.Second)
	})

	t.Run("success after recovery", func(t *testing.T) {
		t.Parallel()

		// given: a function that eventually succeeds
		var counter atomic.Int32

		getErr := func() error {
			if counter.Add(1) < 3 {
				return errors.New("not ready")
			}

			return nil
		}

		// when: calling EventuallyNoError
		// then: it succeeds after retries
		testastic.EventuallyNoError(t, getErr, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a function that always returns an error
		mt := &mockT{}

		// when: calling EventuallyNoError
		testastic.EventuallyNoError(mt, func() error {
			return errors.New("persistent error")
		}, 50*time.Millisecond)

		// then: it fails and shows the last error
		if !mt.failed {
			t.Error("expected EventuallyNoError to fail")
		}

		if !strings.Contains(mt.message, "persistent error") {
			t.Errorf("expected message to contain last error, got: %s", mt.message)
		}
	})

	t.Run("typed-nil error fails on timeout without panicking", func(t *testing.T) {
		t.Parallel()

		const typedNilRepr = "(*testastic_test.testError)(nil)"

		// given: a check returning a typed-nil concrete error whose Error method dereferences its receiver
		var typedNilErr *testError

		mt := &mockT{}
		reqMT := &mockT{}

		// when: calling EventuallyNoError and RequireEventuallyNoError until timeout
		assertNoPanic(t, func() {
			testastic.EventuallyNoError(mt, func() error {
				return typedNilErr
			}, 30*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
		})
		assertNoPanic(t, func() {
			testastic.RequireEventuallyNoError(reqMT, func() error {
				return typedNilErr
			}, 30*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
		})

		// then: both time out cleanly without panicking and report the typed-nil last error
		if !mt.failed || mt.fatal {
			t.Errorf("expected non-fatal EventuallyNoError failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}

		assertMessageLineEquals(t, mt.message, "last error:", typedNilRepr)

		assertFatalFailure(t, reqMT, "RequireEventuallyNoError")
		assertMessageLineEquals(t, reqMT.message, "last error:", typedNilRepr)
	})

	t.Run("RequireEventuallyNoError passes on untyped nil", func(t *testing.T) {
		t.Parallel()

		// given: a check returning an untyped nil error
		// when: calling RequireEventuallyNoError
		// then: it passes immediately
		testastic.RequireEventuallyNoError(t, func() error {
			return nil
		}, 1*time.Second)
	})
}

func TestEventuallyError(t *testing.T) {
	t.Parallel()

	t.Run("immediate success", func(t *testing.T) {
		t.Parallel()

		// given: a function that returns an error
		// when: calling EventuallyError
		// then: it succeeds immediately
		testastic.EventuallyError(t, func() error {
			return errors.New("expected error")
		}, 1*time.Second)
	})

	t.Run("success after failure", func(t *testing.T) {
		t.Parallel()

		// given: a function that eventually fails
		var counter atomic.Int32

		getErr := func() error {
			if counter.Add(1) < 3 {
				return nil
			}

			return errors.New("service unhealthy")
		}

		// when: calling EventuallyError
		// then: it succeeds when an error is returned
		testastic.EventuallyError(t, getErr, 1*time.Second, testastic.WithInterval(10*time.Millisecond))
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		// given: a function that never returns an error
		mt := &mockT{}

		// when: calling EventuallyError
		testastic.EventuallyError(mt, func() error {
			return nil
		}, 50*time.Millisecond)

		// then: it fails on timeout
		if !mt.failed {
			t.Error("expected EventuallyError to fail")
		}
	})
}

func TestEventually_BoundsBlockingConditionByTimeout(t *testing.T) {
	t.Parallel()

	const (
		timeout     = 20 * time.Millisecond
		maximumWait = 500 * time.Millisecond
	)

	release := make(chan struct{})
	firstCheckStarted := make(chan struct{})
	firstCheckDone := make(chan struct{})

	var calls atomic.Int32

	mt := &mockT{}
	done := make(chan struct{})

	go func() {
		testastic.Eventually(mt, func() bool {
			call := calls.Add(1)
			if call == 1 {
				close(firstCheckStarted)
				defer close(firstCheckDone)
			}

			<-release

			return false
		}, timeout, testastic.WithInterval(time.Millisecond))
		close(done)
	}()

	<-firstCheckStarted

	timer := time.NewTimer(maximumWait)
	defer timer.Stop()

	returnedBeforeLimit := false

	select {
	case <-done:
		returnedBeforeLimit = true
	case <-timer.C:
	}

	close(release)
	<-firstCheckDone

	if !returnedBeforeLimit {
		<-done
		t.Error("Eventually did not return when its timeout elapsed")
	}

	if !mt.failed {
		t.Error("expected Eventually to fail on timeout")
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("expected one condition check, got %d", got)
	}
}

func TestEventually_RejectsNonPositiveTimeout(t *testing.T) {
	previousMaxProcs := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previousMaxProcs)

	timeouts := []time.Duration{0, -time.Second}

	for _, timeout := range timeouts {
		t.Run(timeout.String(), func(t *testing.T) {
			mt := &mockT{}

			var calls atomic.Int32

			testastic.Eventually(mt, func() bool {
				calls.Add(1)

				return true
			}, timeout)

			runtime.Gosched()

			if got := calls.Load(); got != 0 {
				t.Errorf("condition calls = %d, want 0", got)
			}

			if !mt.failed {
				t.Error("expected nonpositive timeout to fail")
			}

			if !strings.Contains(mt.message, "timeout must be greater than zero") {
				t.Errorf("unexpected failure message: %s", mt.message)
			}
		})
	}
}

func TestEventually_PropagatesConditionPanic(t *testing.T) {
	t.Parallel()

	const panicValue = "condition panic"

	var recovered any

	func() {
		defer func() {
			recovered = recover()
		}()

		testastic.Eventually(&mockT{}, func() bool {
			panic(panicValue)
		}, time.Second)
	}()

	if recovered != panicValue {
		t.Errorf("recovered panic = %v, want %q", recovered, panicValue)
	}
}

func TestEventually_PropagatesNilConditionPanic(t *testing.T) {
	t.Parallel()

	const maximumWait = 500 * time.Millisecond

	var eventuallyReturned atomic.Bool

	var continuedAfterRecover atomic.Bool

	done := make(chan struct{})

	go func() {
		defer close(done)

		func() {
			defer func() {
				_ = recover()
			}()

			testastic.Eventually(&mockT{}, func() bool {
				panic(nil)
			}, time.Second)
			eventuallyReturned.Store(true)
		}()

		continuedAfterRecover.Store(true)
	}()

	timer := time.NewTimer(maximumWait)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		t.Fatal("Eventually did not propagate nil condition panic")
	}

	if eventuallyReturned.Load() {
		t.Error("Eventually returned after a nil condition panic")
	}

	if !continuedAfterRecover.Load() {
		t.Error("nil condition panic was treated as Goexit")
	}
}

func TestEventually_PreservesLateConditionPanic(t *testing.T) {
	const (
		helperEnv     = "TESTASTIC_EVENTUALLY_LATE_PANIC"
		panicValue    = "late condition panic"
		callbackDelay = 50 * time.Millisecond
	)

	if os.Getenv(helperEnv) == "1" {
		started := make(chan struct{})

		testastic.Eventually(&mockT{}, func() bool {
			close(started)
			time.Sleep(callbackDelay)
			panic(panicValue)
		}, 10*time.Millisecond)

		<-started
		time.Sleep(2 * callbackDelay)

		return
	}

	cmd := exec.CommandContext(
		t.Context(), os.Args[0], "-test.run=^TestEventually_PreservesLateConditionPanic$",
	)

	cmd.Env = append(os.Environ(), helperEnv+"=1")

	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("late condition panic was discarded, subprocess output:\n%s", output)
	}

	if !strings.Contains(string(output), panicValue) {
		t.Errorf("subprocess output did not contain panic %q:\n%s", panicValue, output)
	}
}

func TestEventually_PropagatesConditionGoexit(t *testing.T) {
	t.Parallel()

	const (
		timeout     = 20 * time.Millisecond
		maximumWait = 500 * time.Millisecond
	)

	mt := &mockT{}

	var returned atomic.Bool

	done := make(chan struct{})

	go func() {
		defer close(done)

		testastic.Eventually(mt, func() bool {
			runtime.Goexit()

			return false
		}, timeout)
		returned.Store(true)
	}()

	timer := time.NewTimer(maximumWait)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		t.Fatal("Eventually did not propagate condition Goexit")
	}

	if returned.Load() {
		t.Error("Eventually returned after its condition called Goexit")
	}

	if mt.failed {
		t.Errorf("Eventually reported a timeout after condition Goexit: %s", mt.message)
	}
}

func TestEventually_DoesNotStartCheckAtTimeout(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	mt := &mockT{}

	testastic.Eventually(mt, func() bool {
		calls.Add(1)

		return false
	}, 20*time.Millisecond, testastic.WithInterval(time.Hour))

	if !mt.failed {
		t.Error("expected Eventually to fail on timeout")
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("expected one condition check, got %d", got)
	}
}

func TestEventually_TimeoutDiagnostics(t *testing.T) {
	t.Parallel()

	t.Run("blocked callback reports no check completed before timeout", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name      string
			wantFatal bool
			run       func(mt *mockT, release <-chan struct{})
		}{
			{
				name: "Eventually",
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.Eventually(mt, func() bool {
						<-release

						return false
					}, 20*time.Millisecond)
				},
			},
			{
				name: "EventuallyFalse",
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.EventuallyFalse(mt, func() bool {
						<-release

						return true
					}, 20*time.Millisecond)
				},
			},
			{
				name: "EventuallyError",
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.EventuallyError(mt, func() error {
						<-release

						return nil
					}, 20*time.Millisecond)
				},
			},
			{
				name:      "RequireEventually",
				wantFatal: true,
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.RequireEventually(mt, func() bool {
						<-release

						return false
					}, 20*time.Millisecond)
				},
			},
			{
				name:      "RequireEventuallyFalse",
				wantFatal: true,
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.RequireEventuallyFalse(mt, func() bool {
						<-release

						return true
					}, 20*time.Millisecond)
				},
			},
			{
				name:      "RequireEventuallyError",
				wantFatal: true,
				run: func(mt *mockT, release <-chan struct{}) {
					testastic.RequireEventuallyError(mt, func() error {
						<-release

						return nil
					}, 20*time.Millisecond)
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a callback that stays blocked past the assertion timeout
				release := make(chan struct{})
				defer close(release)

				mt := &mockT{}

				// when: the eventual assertion times out before any check completes
				tc.run(mt, release)

				// then: the failure reports that no check completed before timeout
				if !mt.failed {
					t.Error("expected eventual assertion to fail")
				}

				if mt.fatal != tc.wantFatal {
					t.Errorf("got fatal=%v, want %v", mt.fatal, tc.wantFatal)
				}

				if !strings.Contains(mt.message, "\n    no check completed before timeout\n    timed out after") {
					t.Errorf("expected incomplete check diagnostic, got:\n%s", mt.message)
				}
			})
		}
	})

	t.Run("completed failing checks omit no check completed diagnostic", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name      string
			wantFatal bool
			run       func(mt *mockT)
		}{
			{
				name: "Eventually",
				run: func(mt *mockT) {
					testastic.Eventually(mt, func() bool {
						return false
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
			{
				name: "EventuallyFalse",
				run: func(mt *mockT) {
					testastic.EventuallyFalse(mt, func() bool {
						return true
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
			{
				name: "EventuallyError",
				run: func(mt *mockT) {
					testastic.EventuallyError(mt, func() error {
						return nil
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
			{
				name:      "RequireEventually",
				wantFatal: true,
				run: func(mt *mockT) {
					testastic.RequireEventually(mt, func() bool {
						return false
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
			{
				name:      "RequireEventuallyFalse",
				wantFatal: true,
				run: func(mt *mockT) {
					testastic.RequireEventuallyFalse(mt, func() bool {
						return true
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
			{
				name:      "RequireEventuallyError",
				wantFatal: true,
				run: func(mt *mockT) {
					testastic.RequireEventuallyError(mt, func() error {
						return nil
					}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a fast callback that returns a non-matching value
				mt := &mockT{}

				// when: the eventual assertion times out after completing checks
				tc.run(mt)

				// then: the failure keeps the concise timeout output without the incomplete-check diagnostic
				if !mt.failed {
					t.Error("expected eventual assertion to fail")
				}

				if mt.fatal != tc.wantFatal {
					t.Errorf("got fatal=%v, want %v", mt.fatal, tc.wantFatal)
				}

				if !strings.Contains(mt.message, "timed out after") {
					t.Errorf("expected timeout diagnostic, got:\n%s", mt.message)
				}

				if strings.Contains(mt.message, "no check completed before timeout") {
					t.Errorf("did not expect incomplete check diagnostic, got:\n%s", mt.message)
				}
			})
		}
	})
}

func TestEventuallyNoError_ColorsLastErrorGreen(t *testing.T) {
	const (
		ansiRed   = "\033[31m"
		ansiGreen = "\033[32m"
		ansiReset = "\033[0m"
	)

	cases := []struct {
		name      string
		wantFatal bool
		run       func(mt *mockT)
	}{
		{
			name: "EventuallyNoError",
			run: func(mt *mockT) {
				testastic.EventuallyNoError(mt, func() error {
					return errors.New("persistent error")
				}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
			},
		},
		{
			name:      "RequireEventuallyNoError",
			wantFatal: true,
			run: func(mt *mockT) {
				testastic.RequireEventuallyNoError(mt, func() error {
					return errors.New("persistent error")
				}, 50*time.Millisecond, testastic.WithInterval(5*time.Millisecond))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// given: ANSI colors are forced on via FORCE_COLOR with NO_COLOR unset
			t.Setenv("NO_COLOR", "")
			t.Setenv("FORCE_COLOR", "1")

			mt := &mockT{}

			// when: the eventual no-error assertion times out with a non-nil error
			tc.run(mt)

			// then: the actual last error is wrapped in green ANSI escape codes rather than red
			if !mt.failed {
				t.Error("expected eventual no-error assertion to fail")
			}

			if mt.fatal != tc.wantFatal {
				t.Errorf("got fatal=%v, want %v", mt.fatal, tc.wantFatal)
			}

			wantGreen := "\n    last error: " + ansiGreen + "persistent error" + ansiReset
			if !strings.Contains(mt.message, wantGreen) {
				t.Errorf("expected green last error %q, got:\n%s", wantGreen, mt.message)
			}

			if strings.Contains(mt.message, ansiRed+"persistent error"+ansiReset) {
				t.Errorf("did not expect red last error, got:\n%s", mt.message)
			}
		})
	}
}

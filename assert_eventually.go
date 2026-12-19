package testastic

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// EventuallyOption configures optional behavior for [Eventually],
// [EventuallyFalse], [EventuallyEqual], [EventuallyNil], [EventuallyNotNil],
// [EventuallyNoError], [EventuallyError], and their Require counterparts.
// Use [WithInterval], [WithMessage], or [WithMessagef] to create options.
type EventuallyOption interface {
	applyEventually(cfg *eventuallyConfig)
}

type eventuallyConfig struct {
	Interval time.Duration
	Message  string
}

type intervalOption struct {
	interval time.Duration
}

func (o intervalOption) applyEventually(cfg *eventuallyConfig) {
	cfg.Interval = o.interval
}

type eventuallyCheckResult[T any] struct {
	value      T
	panicValue any
	panicked   bool
	returned   bool
}

type eventuallyCheckState struct {
	state atomic.Uint32
}

func (s *eventuallyCheckState) claim() bool {
	return s.state.CompareAndSwap(eventuallyCheckPending, eventuallyCheckRunning)
}

func (s *eventuallyCheckState) cancel() {
	s.state.CompareAndSwap(eventuallyCheckPending, eventuallyCheckCanceled)
}

const (
	defaultEventuallyInterval      = 100 * time.Millisecond
	eventuallyNoCheckCompletedLine = "\n    no check completed before timeout"
)

const (
	eventuallyCheckPending uint32 = iota
	eventuallyCheckRunning
	eventuallyCheckCanceled
)

// WithInterval sets the polling interval between condition checks.
// Default is 100ms.
func WithInterval(d time.Duration) EventuallyOption {
	return intervalOption{interval: d}
}

func newEventuallyConfig(opts ...EventuallyOption) *eventuallyConfig {
	cfg := &eventuallyConfig{}

	for _, opt := range opts {
		if opt != nil {
			opt.applyEventually(cfg)
		}
	}

	return cfg
}

func validateEventuallyConfig(tb testing.TB, name string, timeout time.Duration, cfg *eventuallyConfig) bool {
	tb.Helper()

	if timeout <= 0 {
		reportEventuallyInvalidTimeout(tb, name, timeout, cfg.Message)

		return false
	}

	if cfg.Interval < 0 {
		reportEventuallyInvalidInterval(tb, name, cfg.Interval, cfg.Message)

		return false
	}

	if cfg.Interval == 0 {
		cfg.Interval = defaultEventuallyInterval
	}

	return true
}

// eventuallyWithValue is a generic retry helper that captures the last value for error formatting.
func eventuallyWithValue[T any](
	tb testing.TB, name string, getValue func() T, condition func(T) bool,
	formatFailure func(lastValue T, hasValue bool) string, timeout time.Duration, cfg *eventuallyConfig,
) {
	tb.Helper()

	if getValue == nil {
		reportEventuallyNilCallback(tb, name, cfg.Message)

		return
	}

	if !validateEventuallyConfig(tb, name, timeout, cfg) {
		return
	}

	pollEventuallyWithValue(tb, name, getValue, condition, formatFailure, timeout, cfg)
}

func pollEventuallyWithValue[T any](
	tb testing.TB, name string, getValue func() T, condition func(T) bool,
	formatFailure func(lastValue T, hasValue bool) string, timeout time.Duration, cfg *eventuallyConfig,
) {
	tb.Helper()

	done := make(chan struct{})
	defer close(done)

	var (
		lastValue T
		hasValue  bool
		ticks     <-chan time.Time
	)

	results := make(chan eventuallyCheckResult[T])
	checking := true
	deadline := time.Now().Add(timeout)

	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	ticker.Stop()

	currentCheck := launchEventuallyCheck(getValue, results, done, deadline)

	for {
		select {
		case result := <-results:
			checking = false

			if eventuallyResultMatches(result, &lastValue, &hasValue, condition) {
				return
			}

			if ticks == nil {
				ticks = activateEventuallyTicker(ticker, cfg.Interval)
			}

		case <-ticks:
			if !checking && time.Now().Before(deadline) {
				checking = true
				currentCheck = launchEventuallyCheck(getValue, results, done, deadline)
			}

		case <-timer.C:
			currentCheck.cancel()

			if availableEventuallyResultMatches(results, &lastValue, &hasValue, condition) {
				return
			}

			reportEventuallyTimeout(tb, name, lastValue, hasValue, formatFailure, timeout, cfg.Message)

			return
		}
	}
}

func activateEventuallyTicker(ticker *time.Ticker, interval time.Duration) <-chan time.Time {
	ticker.Reset(interval)

	return ticker.C
}

func launchEventuallyCheck[T any](
	getValue func() T, results chan<- eventuallyCheckResult[T], done <-chan struct{}, deadline time.Time,
) *eventuallyCheckState {
	check := &eventuallyCheckState{}

	go runEventuallyCheck(getValue, results, done, check, deadline)

	return check
}

func runEventuallyCheck[T any](
	getValue func() T,
	results chan<- eventuallyCheckResult[T],
	done <-chan struct{},
	check *eventuallyCheckState,
	deadline time.Time,
) {
	if !check.claim() {
		return
	}

	if !time.Now().Before(deadline) {
		return
	}

	result := eventuallyCheckResult[T]{}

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

		result.value = getValue()
		result.returned = true
	}()

	result.panicked = !result.returned
}

func eventuallyResultMatches[T any](
	result eventuallyCheckResult[T], lastValue *T, hasValue *bool, condition func(T) bool,
) bool {
	if result.panicked {
		panic(result.panicValue)
	}

	if !result.returned {
		runtime.Goexit()
	}

	*lastValue = result.value
	*hasValue = true

	return condition(result.value)
}

func availableEventuallyResultMatches[T any](
	results <-chan eventuallyCheckResult[T], lastValue *T, hasValue *bool, condition func(T) bool,
) bool {
	select {
	case result := <-results:
		return eventuallyResultMatches(result, lastValue, hasValue, condition)
	default:
		return false
	}
}

func formatEventuallyMessage(message string) string {
	if message == "" {
		return ""
	}

	return "\n    message:  " + message
}

func reportEventuallyNilCallback(tb testing.TB, name, message string) {
	tb.Helper()
	tb.Fatalf(
		"testastic: assertion failed\n\n  %s\n    error: callback must not be nil%s",
		name, formatEventuallyMessage(message),
	)
}

func reportEventuallyInvalidTimeout(tb testing.TB, name string, timeout time.Duration, message string) {
	tb.Helper()
	tb.Fatalf(
		"testastic: assertion failed\n\n  %s\n    timeout must be greater than zero, got %v%s",
		name, timeout, formatEventuallyMessage(message),
	)
}

func reportEventuallyInvalidInterval(tb testing.TB, name string, interval time.Duration, message string) {
	tb.Helper()
	tb.Fatalf(
		"testastic: assertion failed\n\n  %s\n    interval must not be negative, got %v%s",
		name, interval, formatEventuallyMessage(message),
	)
}

func reportEventuallyTimeout[T any](
	tb testing.TB,
	name string,
	lastValue T,
	hasValue bool,
	formatFailure func(lastValue T, hasValue bool) string,
	timeout time.Duration,
	message string,
) {
	tb.Helper()
	tb.Errorf(
		"testastic: assertion failed\n\n  %s%s\n    timed out after %v%s",
		name, formatFailure(lastValue, hasValue), timeout, formatEventuallyMessage(message),
	)
}

// Eventually retries a condition function until it returns true or timeout is reached.
// Timeout must be greater than zero. The first condition check is scheduled
// immediately, then checks run at regular intervals (default 100ms).
// A check already in progress at the deadline may continue after this function returns.
//
// Example:
//
//	testastic.Eventually(t, func() bool {
//	    return server.IsReady()
//	}, 5*time.Second)
//
//	testastic.Eventually(t, func() bool {
//	    return len(queue) > 0
//	}, 2*time.Second, testastic.WithInterval(50*time.Millisecond))
func Eventually(tb testing.TB, condition func() bool, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"Eventually",
		condition,
		func(v bool) bool { return v },
		func(_ bool, hasValue bool) string {
			if !hasValue {
				return eventuallyNoCheckCompletedLine
			}

			return ""
		},
		timeout,
		cfg,
	)
}

// EventuallyFalse retries until condition returns false.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyFalse(t, func() bool {
//	    return server.IsProcessing()
//	}, 5*time.Second)
func EventuallyFalse(tb testing.TB, condition func() bool, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyFalse",
		condition,
		func(v bool) bool { return !v },
		func(_ bool, hasValue bool) string {
			if !hasValue {
				return eventuallyNoCheckCompletedLine
			}

			return ""
		},
		timeout,
		cfg,
	)
}

// EventuallyEqual retries until expected equals the result of getValue.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyEqual(t, "ready", func() string {
//	    return service.Status()
//	}, 3*time.Second)
func EventuallyEqual[T comparable](
	tb testing.TB, expected T, getValue func() T, timeout time.Duration, opts ...EventuallyOption,
) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyEqual",
		getValue,
		func(v T) bool { return v == expected },
		func(lastValue T, hasValue bool) string {
			if !hasValue {
				return "\n    expected: " + red(formatVal(expected)) + "\n    actual:   no check completed before timeout"
			}

			return "\n    expected: " + red(formatVal(expected)) + "\n    actual:   " + green(formatVal(lastValue))
		},
		timeout,
		cfg,
	)
}

// EventuallyNil retries until getValue returns nil.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyNil(t, func() *Item {
//	    return cache.Get("key")
//	}, 2*time.Second)
func EventuallyNil[T any](tb testing.TB, getValue func() T, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyNil",
		getValue,
		func(v T) bool { return isNil(v) },
		func(lastValue T, hasValue bool) string {
			if !hasValue {
				return "\n    expected: " + red("nil") + "\n    actual:   no check completed before timeout"
			}

			return "\n    expected: " + red("nil") + "\n    actual:   " + green(formatVal(lastValue))
		},
		timeout,
		cfg,
	)
}

// EventuallyNotNil retries until getValue returns a non-nil value.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyNotNil(t, func() *Item {
//	    return cache.Get("key")
//	}, 2*time.Second)
func EventuallyNotNil[T any](tb testing.TB, getValue func() T, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyNotNil",
		getValue,
		func(v T) bool { return !isNil(v) },
		func(_ T, hasValue bool) string {
			if !hasValue {
				return "\n    expected: " + red("not nil") + "\n    actual:   no check completed before timeout"
			}

			return "\n    expected: " + red("not nil") + "\n    actual:   " + green("nil")
		},
		timeout,
		cfg,
	)
}

// EventuallyNoError retries until getErr returns nil.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyNoError(t, func() error {
//	    _, err := client.Ping()
//	    return err
//	}, 5*time.Second)
func EventuallyNoError(tb testing.TB, getErr func() error, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyNoError",
		getErr,
		func(err error) bool { return err == nil },
		func(lastErr error, hasValue bool) string {
			if !hasValue {
				return eventuallyNoCheckCompletedLine
			}

			errStr := "nil"
			if lastErr != nil {
				errStr = lastErr.Error()
			}

			return "\n    last error: " + green(errStr)
		},
		timeout,
		cfg,
	)
}

// EventuallyError retries until getErr returns a non-nil error.
// Timeout behavior matches [Eventually].
//
// Example:
//
//	testastic.EventuallyError(t, func() error {
//	    return service.HealthCheck()
//	}, 3*time.Second)
func EventuallyError(tb testing.TB, getErr func() error, timeout time.Duration, opts ...EventuallyOption) {
	tb.Helper()

	cfg := newEventuallyConfig(opts...)

	eventuallyWithValue(
		tb,
		"EventuallyError",
		getErr,
		func(err error) bool { return err != nil },
		func(_ error, hasValue bool) string {
			if !hasValue {
				return eventuallyNoCheckCompletedLine
			}

			return ""
		},
		timeout,
		cfg,
	)
}

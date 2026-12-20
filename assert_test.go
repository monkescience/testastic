package testastic_test

import (
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/monkescience/testastic"
)

// testError is a custom error type for testing ErrorAs.
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

type timeoutError interface {
	Timeout() bool
}

type testTimeoutError struct {
	msg     string
	timeout bool
}

func (e *testTimeoutError) Error() string {
	return e.msg
}

func (e *testTimeoutError) Timeout() bool {
	return e.timeout
}

type testStringer struct {
	value string
}

func (s testStringer) String() string {
	return s.value
}

type sameSyntaxA struct{}

func (sameSyntaxA) String() string   { return "same" }
func (sameSyntaxA) GoString() string { return "same" }

type sameSyntaxB struct{}

func (sameSyntaxB) String() string   { return "same" }
func (sameSyntaxB) GoString() string { return "same" }

func assertMessageLineContains(t *testing.T, msg, prefix, want string) {
	t.Helper()

	for line := range strings.SplitSeq(msg, "\n") {
		if strings.Contains(line, prefix) {
			if !strings.Contains(line, want) {
				t.Errorf("expected line %q to contain %q in message:\n%s", line, want, msg)
			}

			return
		}
	}

	t.Errorf("expected line containing %q in message:\n%s", prefix, msg)
}

func stripTestANSI(s string) string {
	s = strings.ReplaceAll(s, "\033[31m", "")
	s = strings.ReplaceAll(s, "\033[32m", "")

	return strings.ReplaceAll(s, "\033[0m", "")
}

func assertMessageLineEquals(t *testing.T, msg, prefix, want string) {
	t.Helper()

	for line := range strings.SplitSeq(msg, "\n") {
		_, after, found := strings.Cut(line, prefix)
		if !found {
			continue
		}

		got := strings.TrimSpace(stripTestANSI(after))
		if got != want {
			t.Errorf("expected line %q value %q, got %q in message:\n%s", prefix, want, got, msg)
		}

		return
	}

	t.Errorf("expected line containing %q in message:\n%s", prefix, msg)
}

func TestEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: two equal values of various types
		// when: asserting equality
		// then: the test passes
		testastic.Equal(t, 42, 42)
		testastic.Equal(t, "hello", "hello")
		testastic.Equal(t, true, true)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: two unequal integers
		mt := &mockT{}

		// when: asserting equality
		testastic.Equal(mt, 42, 43)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Equal to fail")
		}
	})
}

func TestNotEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: two unequal values
		// when: asserting inequality
		// then: the test passes
		testastic.NotEqual(t, 42, 43)
		testastic.NotEqual(t, "hello", "world")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: two equal integers
		mt := &mockT{}

		// when: asserting inequality
		testastic.NotEqual(mt, 42, 42)

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotEqual to fail")
		}
	})
}

func TestDeepEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: two deeply equal slices and maps
		// when: asserting deep equality
		// then: the test passes
		testastic.DeepEqual(t, []int{1, 2, 3}, []int{1, 2, 3})
		testastic.DeepEqual(t, map[string]int{"a": 1}, map[string]int{"a": 1})
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: two slices with different content
		mt := &mockT{}

		// when: asserting deep equality
		testastic.DeepEqual(mt, []int{1, 2, 3}, []int{1, 2, 4})

		// then: the test fails with concise formatVal output unchanged
		if !mt.failed {
			t.Fatal("expected DeepEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "[1 2 3]")
		assertMessageLineContains(t, mt.message, "actual:", "[1 2 4]")

		if strings.Contains(mt.message, "[]int{1, 2, 3}") {
			t.Errorf("did not expect Go-syntax formatting in message:\n%s", mt.message)
		}
	})

	t.Run("fail disambiguates nil slice vs empty slice", func(t *testing.T) {
		t.Parallel()

		// given: a nil slice and an empty non-nil slice
		mt := &mockT{}

		// when: asserting deep equality
		testastic.DeepEqual(mt, []int(nil), []int{})

		// then: expected and actual render distinct Go-syntax representations
		if !mt.failed {
			t.Fatal("expected DeepEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "[]int(nil)")
		assertMessageLineContains(t, mt.message, "actual:", "[]int{}")
	})

	t.Run("fail disambiguates distinct numeric types with identical syntax", func(t *testing.T) {
		t.Parallel()

		// given: an int and an int64 holding the same numeric value
		mt := &mockT{}

		// when: asserting deep equality on interface values
		testastic.DeepEqual(mt, any(int(1)), any(int64(1)))

		// then: expected and actual include concrete type names
		if !mt.failed {
			t.Fatal("expected DeepEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "int(1)")
		assertMessageLineContains(t, mt.message, "actual:", "int64(1)")
	})

	t.Run("fail disambiguates nil map vs empty map", func(t *testing.T) {
		t.Parallel()

		// given: a nil map and an empty non-nil map
		mt := &mockT{}

		// when: asserting deep equality
		testastic.DeepEqual(mt, map[string]int(nil), map[string]int{})

		// then: expected and actual render distinct Go-syntax representations
		if !mt.failed {
			t.Fatal("expected DeepEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "map[string]int(nil)")
		assertMessageLineContains(t, mt.message, "actual:", "map[string]int{}")
	})

	t.Run("fail disambiguates custom GoStringer types with identical syntax", func(t *testing.T) {
		t.Parallel()

		// given: two distinct types whose String and GoString outputs are identical
		mt := &mockT{}

		// when: asserting deep equality on interface values
		testastic.DeepEqual(mt, any(sameSyntaxA{}), any(sameSyntaxB{}))

		// then: expected and actual include concrete type names
		if !mt.failed {
			t.Fatal("expected DeepEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "sameSyntaxA(same)")
		assertMessageLineContains(t, mt.message, "actual:", "sameSyntaxB(same)")
	})

	t.Run("RequireDeepEqual fail disambiguates nil slice vs empty slice", func(t *testing.T) {
		t.Parallel()

		// given: a nil slice and an empty non-nil slice
		mt := &mockT{}

		// when: asserting fatal deep equality
		testastic.RequireDeepEqual(mt, []int(nil), []int{})

		// then: the assertion fails fatally with distinct representations
		if !mt.fatal {
			t.Fatal("expected RequireDeepEqual to fail fatally")
		}

		assertMessageLineContains(t, mt.message, "expected:", "[]int(nil)")
		assertMessageLineContains(t, mt.message, "actual:", "[]int{}")
	})
}

func TestNil(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: nil values of various types
		var ptr *int

		var slice []int

		// when: asserting nil
		// then: the test passes
		testastic.Nil(t, nil)
		testastic.Nil(t, ptr)
		testastic.Nil(t, slice)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a non-nil value
		mt := &mockT{}

		// when: asserting nil
		testastic.Nil(mt, 42)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Nil to fail")
		}
	})
}

func TestNotNil(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: non-nil values
		// when: asserting not nil
		// then: the test passes
		testastic.NotNil(t, 42)
		testastic.NotNil(t, "hello")
		testastic.NotNil(t, []int{1, 2, 3})
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a nil value
		mt := &mockT{}

		// when: asserting not nil
		testastic.NotNil(mt, nil)

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotNil to fail")
		}
	})
}

func TestTrue(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: true boolean values
		// when: asserting true
		// then: the test passes
		testastic.True(t, true)
		testastic.True(t, 1 < 2)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a false value
		mt := &mockT{}

		// when: asserting true
		testastic.True(mt, false)

		// then: the test fails
		if !mt.failed {
			t.Error("expected True to fail")
		}
	})
}

func TestFalse(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: false boolean values
		// when: asserting false
		// then: the test passes
		testastic.False(t, false)
		testastic.False(t, 1 == 2)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a true value
		mt := &mockT{}

		// when: asserting false
		testastic.False(mt, true)

		// then: the test fails
		if !mt.failed {
			t.Error("expected False to fail")
		}
	})
}

func TestNoError(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a nil error
		// when: asserting no error
		// then: the test passes
		testastic.NoError(t, nil)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a non-nil error
		mt := &mockT{}

		// when: asserting no error
		testastic.NoError(mt, errors.New("some error"))

		// then: the test fails
		if !mt.failed {
			t.Error("expected NoError to fail")
		}
	})
}

func TestError(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a non-nil error
		// when: asserting error
		// then: the test passes
		testastic.Error(t, errors.New("some error"))
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a nil error
		mt := &mockT{}

		// when: asserting error
		testastic.Error(mt, nil)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Error to fail")
		}
	})
}

func TestErrorIs(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: an error and its target
		baseErr := errors.New("base error")
		wrappedErr := errors.New("wrapped: base error")
		_ = wrappedErr

		// when: asserting error is the target
		// then: the test passes
		testastic.ErrorIs(t, baseErr, baseErr)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: two different errors
		mt := &mockT{}

		// when: asserting one error is another
		testastic.ErrorIs(mt, errors.New("one"), errors.New("two"))

		// then: the test fails
		if !mt.failed {
			t.Error("expected ErrorIs to fail")
		}
	})
}

func TestErrorContains(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: an error containing a substring
		// when: asserting error contains the substring
		// then: the test passes
		testastic.ErrorContains(t, errors.New("file not found"), "not found")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: an error not containing the substring
		mt := &mockT{}

		// when: asserting error contains the substring
		testastic.ErrorContains(mt, errors.New("file not found"), "permission denied")

		// then: the test fails
		if !mt.failed {
			t.Error("expected ErrorContains to fail")
		}
	})
}

func TestGreater(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: values where first is greater than second
		// when: asserting greater
		// then: the test passes
		testastic.Greater(t, 10, 5)
		testastic.Greater(t, "b", "a")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: values where first is less than second
		mt := &mockT{}

		// when: asserting greater
		testastic.Greater(mt, 5, 10)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Greater to fail")
		}
	})
}

func TestGreaterOrEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: values where first is greater than or equal to second
		// when: asserting greater or equal
		// then: the test passes
		testastic.GreaterOrEqual(t, 10, 5)
		testastic.GreaterOrEqual(t, 10, 10)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: values where first is less than second
		mt := &mockT{}

		// when: asserting greater or equal
		testastic.GreaterOrEqual(mt, 5, 10)

		// then: the test fails
		if !mt.failed {
			t.Error("expected GreaterOrEqual to fail")
		}
	})
}

func TestLess(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: values where first is less than second
		// when: asserting less
		// then: the test passes
		testastic.Less(t, 5, 10)
		testastic.Less(t, "a", "b")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: values where first is greater than second
		mt := &mockT{}

		// when: asserting less
		testastic.Less(mt, 10, 5)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Less to fail")
		}
	})
}

func TestLessOrEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: values where first is less than or equal to second
		// when: asserting less or equal
		// then: the test passes
		testastic.LessOrEqual(t, 5, 10)
		testastic.LessOrEqual(t, 10, 10)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: values where first is greater than second
		mt := &mockT{}

		// when: asserting less or equal
		testastic.LessOrEqual(mt, 10, 5)

		// then: the test fails
		if !mt.failed {
			t.Error("expected LessOrEqual to fail")
		}
	})
}

func TestBetween(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a value within the range (inclusive)
		// when: asserting between
		// then: the test passes
		testastic.Between(t, 5, 1, 10)
		testastic.Between(t, 1, 1, 10)
		testastic.Between(t, 10, 1, 10)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a value outside the range
		mt := &mockT{}

		// when: asserting between
		testastic.Between(mt, 15, 1, 10)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Between to fail")
		}
	})
}

func TestContains(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values containing a substring
		// when: asserting contains
		// then: the test passes
		testastic.Contains(t, "hello world", "world")
		testastic.Contains(t, []byte("hello world"), "world")
		testastic.Contains(t, testStringer{value: "hello world"}, "world")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string not containing a substring
		mt := &mockT{}

		// when: asserting contains
		testastic.Contains(mt, "hello world", "foo")

		// then: the test fails
		if !mt.failed {
			t.Error("expected Contains to fail")
		}
	})

	t.Run("unsupported type", func(t *testing.T) {
		t.Parallel()

		// given: a non-string-like value
		mt := &mockT{}

		// when: asserting contains
		testastic.Contains(mt, 123, "23")

		// then: the test fails with a type error
		if !mt.failed {
			t.Error("expected Contains to fail for unsupported type")
		}

		if !strings.Contains(mt.message, "unsupported type int") {
			t.Error("expected Contains to report unsupported type")
		}
	})
}

func TestNotContains(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values not containing a substring
		// when: asserting not contains
		// then: the test passes
		testastic.NotContains(t, "hello world", "foo")
		testastic.NotContains(t, []byte("hello world"), "foo")
		testastic.NotContains(t, testStringer{value: "hello world"}, "foo")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string containing a substring
		mt := &mockT{}

		// when: asserting not contains
		testastic.NotContains(mt, "hello world", "world")

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotContains to fail")
		}
	})
}

func TestHasPrefix(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values with a specific prefix
		// when: asserting has prefix
		// then: the test passes
		testastic.HasPrefix(t, "hello world", "hello")
		testastic.HasPrefix(t, []byte("hello world"), "hello")
		testastic.HasPrefix(t, testStringer{value: "hello world"}, "hello")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string without the specified prefix
		mt := &mockT{}

		// when: asserting has prefix
		testastic.HasPrefix(mt, "hello world", "world")

		// then: the test fails
		if !mt.failed {
			t.Error("expected HasPrefix to fail")
		}
	})
}

func TestNotHasPrefix(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values without a specific prefix
		// when: asserting not has prefix
		// then: the test passes
		testastic.NotHasPrefix(t, "hello world", "world")
		testastic.NotHasPrefix(t, []byte("hello world"), "world")
		testastic.NotHasPrefix(t, testStringer{value: "hello world"}, "world")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string with the specified prefix
		mt := &mockT{}

		// when: asserting not has prefix
		testastic.NotHasPrefix(mt, "hello world", "hello")

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotHasPrefix to fail")
		}
	})
}

func TestHasSuffix(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values with a specific suffix
		// when: asserting has suffix
		// then: the test passes
		testastic.HasSuffix(t, "hello world", "world")
		testastic.HasSuffix(t, []byte("hello world"), "world")
		testastic.HasSuffix(t, testStringer{value: "hello world"}, "world")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string without the specified suffix
		mt := &mockT{}

		// when: asserting has suffix
		testastic.HasSuffix(mt, "hello world", "hello")

		// then: the test fails
		if !mt.failed {
			t.Error("expected HasSuffix to fail")
		}
	})
}

func TestNotHasSuffix(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values without a specific suffix
		// when: asserting not has suffix
		// then: the test passes
		testastic.NotHasSuffix(t, "hello world", "hello")
		testastic.NotHasSuffix(t, []byte("hello world"), "hello")
		testastic.NotHasSuffix(t, testStringer{value: "hello world"}, "hello")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string with the specified suffix
		mt := &mockT{}

		// when: asserting not has suffix
		testastic.NotHasSuffix(mt, "hello world", "world")

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotHasSuffix to fail")
		}
	})
}

func TestMatches(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: supported string-like values matching a regex pattern
		// when: asserting matches
		// then: the test passes
		testastic.Matches(t, "hello123", `^hello\d+$`)
		testastic.Matches(t, []byte("hello123"), `^hello\d+$`)
		testastic.Matches(t, testStringer{value: "hello123"}, `^hello\d+$`)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a string not matching a regex pattern
		mt := &mockT{}

		// when: asserting matches
		testastic.Matches(mt, "hello", `^\d+$`)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Matches to fail")
		}
	})
}

func TestLen(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: collections with known lengths
		// when: asserting length
		// then: the test passes
		testastic.Len(t, []int{1, 2, 3}, 3)
		testastic.Len(t, "hello", 5)
		testastic.Len(t, map[string]int{"a": 1, "b": 2}, 2)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a collection with a different length than expected
		mt := &mockT{}

		// when: asserting length
		testastic.Len(mt, []int{1, 2, 3}, 5)

		// then: the test fails
		if !mt.failed {
			t.Error("expected Len to fail")
		}
	})

	t.Run("untyped nil has length 0", func(t *testing.T) {
		t.Parallel()

		// given: an untyped nil value
		mt := &mockT{}

		// when: asserting Len with expected length 0 and length 1
		testastic.Len(t, nil, 0)
		testastic.Len(mt, nil, 1)

		// then: expected length 0 passes and expected length 1 fails non-fatally
		if !mt.failed || mt.fatal {
			t.Errorf("expected Len(nil, 1) to fail non-fatally, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}
	})

	t.Run("pointer fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: typed-nil and non-nil pointers
		var (
			nilIntPtr   *int
			nilSlicePtr *[]int
		)

		n := 1
		s := []int{1}
		cases := []any{nilIntPtr, nilSlicePtr, &n, &s}

		for _, tc := range cases {
			// when: asserting Len on a pointer value
			mt := &mockT{}
			testastic.Len(mt, tc, 0)

			// then: it fails fatally as a non-collection type
			if !mt.fatal {
				t.Errorf("expected Len(%T) to fail fatally", tc)
			}

			if !strings.Contains(mt.message, "cannot get length of") {
				t.Errorf("expected length type error for %T, got:\n%s", tc, mt.message)
			}
		}
	})
}

func TestEmpty(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: empty collections
		// when: asserting empty
		// then: the test passes
		testastic.Empty(t, []int{})
		testastic.Empty(t, "")
		testastic.Empty(t, map[string]int{})
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a non-empty collection
		mt := &mockT{}

		// when: asserting empty
		testastic.Empty(mt, []int{1})

		// then: the test fails
		if !mt.failed {
			t.Error("expected Empty to fail")
		}
	})

	t.Run("untyped nil is empty", func(t *testing.T) {
		t.Parallel()

		// given: an untyped nil value
		// when: asserting Empty on untyped nil
		// then: the assertion passes
		testastic.Empty(t, nil)
	})

	t.Run("pointer fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: typed-nil and non-nil pointers
		var (
			nilIntPtr   *int
			nilSlicePtr *[]int
		)

		n := 1
		cases := []any{nilIntPtr, nilSlicePtr, &n}

		for _, tc := range cases {
			// when: asserting Empty on a pointer value
			mt := &mockT{}
			testastic.Empty(mt, tc)

			// then: it fails fatally as a non-collection type
			if !mt.fatal {
				t.Errorf("expected Empty(%T) to fail fatally", tc)
			}

			if !strings.Contains(mt.message, "cannot get length of") {
				t.Errorf("expected length type error for %T, got:\n%s", tc, mt.message)
			}
		}
	})
}

func TestNotEmpty(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: non-empty collections
		// when: asserting not empty
		// then: the test passes
		testastic.NotEmpty(t, []int{1})
		testastic.NotEmpty(t, "hello")
		testastic.NotEmpty(t, map[string]int{"a": 1})
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: an empty collection
		mt := &mockT{}

		// when: asserting not empty
		testastic.NotEmpty(mt, []int{})

		// then: the test fails
		if !mt.failed {
			t.Error("expected NotEmpty to fail")
		}
	})

	t.Run("untyped nil fails", func(t *testing.T) {
		t.Parallel()

		// given: an untyped nil value
		mt := &mockT{}

		// when: asserting NotEmpty on untyped nil
		testastic.NotEmpty(mt, nil)

		// then: the assertion fails non-fatally
		if !mt.failed || mt.fatal {
			t.Errorf("expected NotEmpty(nil) to fail non-fatally, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}
	})

	t.Run("pointer fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: typed-nil and non-nil pointers
		var (
			nilIntPtr   *int
			nilSlicePtr *[]int
		)

		n := 1
		cases := []any{nilIntPtr, nilSlicePtr, &n}

		for _, tc := range cases {
			// when: asserting NotEmpty on a pointer value
			mt := &mockT{}
			testastic.NotEmpty(mt, tc)

			// then: it fails fatally as a non-collection type
			if !mt.fatal {
				t.Errorf("expected NotEmpty(%T) to fail fatally", tc)
			}

			if !strings.Contains(mt.message, "cannot get length of") {
				t.Errorf("expected length type error for %T, got:\n%s", tc, mt.message)
			}
		}
	})
}

func TestSliceContains(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a slice containing a specific element
		// when: asserting slice contains
		// then: the test passes
		testastic.SliceContains(t, []int{1, 2, 3}, 2)
		testastic.SliceContains(t, []string{"a", "b", "c"}, "b")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a slice not containing a specific element
		mt := &mockT{}

		// when: asserting slice contains
		testastic.SliceContains(mt, []int{1, 2, 3}, 5)

		// then: the test fails
		if !mt.failed {
			t.Error("expected SliceContains to fail")
		}
	})
}

func TestSliceNotContains(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a slice not containing a specific element
		// when: asserting slice not contains
		// then: the test passes
		testastic.SliceNotContains(t, []int{1, 2, 3}, 5)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a slice containing a specific element
		mt := &mockT{}

		// when: asserting slice not contains
		testastic.SliceNotContains(mt, []int{1, 2, 3}, 2)

		// then: the test fails
		if !mt.failed {
			t.Error("expected SliceNotContains to fail")
		}
	})
}

func TestSliceEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: two equal slices
		// when: asserting slice equal
		// then: the test passes
		testastic.SliceEqual(t, []int{1, 2, 3}, []int{1, 2, 3})
		testastic.SliceEqual(t, []string{"a", "b"}, []string{"a", "b"})
	})

	t.Run("fail length", func(t *testing.T) {
		t.Parallel()

		// given: two slices of different lengths
		mt := &mockT{}

		// when: asserting slice equal
		testastic.SliceEqual(mt, []int{1, 2, 3}, []int{1, 2})

		// then: the test fails
		if !mt.failed {
			t.Error("expected SliceEqual to fail due to length")
		}
	})

	t.Run("fail content", func(t *testing.T) {
		t.Parallel()

		// given: two slices with different content
		mt := &mockT{}

		// when: asserting slice equal
		testastic.SliceEqual(mt, []int{1, 2, 3}, []int{1, 2, 4})

		// then: the test fails
		if !mt.failed {
			t.Error("expected SliceEqual to fail due to content")
		}
	})
}

func TestMapHasKey(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a map containing a specific key
		// when: asserting map has key
		// then: the test passes
		testastic.MapHasKey(t, map[string]int{"a": 1, "b": 2}, "a")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a map not containing a specific key
		mt := &mockT{}

		// when: asserting map has key
		testastic.MapHasKey(mt, map[string]int{"a": 1}, "b")

		// then: the test fails
		if !mt.failed {
			t.Error("expected MapHasKey to fail")
		}
	})
}

func TestMapNotHasKey(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a map not containing a specific key
		// when: asserting map not has key
		// then: the test passes
		testastic.MapNotHasKey(t, map[string]int{"a": 1}, "b")
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a map containing a specific key
		mt := &mockT{}

		// when: asserting map not has key
		testastic.MapNotHasKey(mt, map[string]int{"a": 1}, "a")

		// then: the test fails
		if !mt.failed {
			t.Error("expected MapNotHasKey to fail")
		}
	})
}

func TestMapEqual(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: two equal maps
		// when: asserting map equal
		// then: the test passes
		testastic.MapEqual(t, map[string]int{"a": 1, "b": 2}, map[string]int{"a": 1, "b": 2})
	})

	t.Run("fail length", func(t *testing.T) {
		t.Parallel()

		// given: two maps of different sizes
		mt := &mockT{}

		// when: asserting map equal
		testastic.MapEqual(mt, map[string]int{"a": 1}, map[string]int{"a": 1, "b": 2})

		// then: the test fails reporting both maps and their lengths
		if !mt.failed {
			t.Fatal("expected MapEqual to fail")
		}

		assertMessageLineContains(t, mt.message, "expected:", "(len 1)")
		assertMessageLineContains(t, mt.message, "actual:", "(len 2)")
	})

	t.Run("fail value", func(t *testing.T) {
		t.Parallel()

		// given: two maps with identical keys and different values
		mt := &mockT{}

		// when: asserting map equal
		testastic.MapEqual(mt, map[string]int{"a": 1}, map[string]int{"a": 2})

		// then: the test fails reporting the differing key and values
		if !mt.failed {
			t.Fatal("expected MapEqual to fail")
		}

		if !strings.Contains(mt.message, `diff at key "a":`) {
			t.Errorf("expected diff at key \"a\" in message:\n%s", mt.message)
		}
	})

	t.Run("fail missing and unexpected single key deterministically", func(t *testing.T) {
		t.Parallel()

		// given: equal-length maps with a renamed key
		expected := map[string]int{"a": 1}
		actual := map[string]int{"b": 1}

		// when: asserting map equality repeatedly
		// then: both the missing key and unexpected key are reported deterministically
		for range 20 {
			mt := &mockT{}
			testastic.MapEqual(mt, expected, actual)

			if !mt.failed {
				t.Fatal("expected MapEqual to fail")
			}

			assertMessageLineContains(t, mt.message, "missing key:", `"a"`)
			assertMessageLineContains(t, mt.message, "unexpected key:", `"b"`)
		}
	})

	t.Run("fail multiple missing and unexpected keys in sorted order", func(t *testing.T) {
		t.Parallel()

		// given: equal-length maps differing by multiple keys and also a shared key value
		expected := map[string]int{"a": 1, "d": 4, "b": 2}
		actual := map[string]int{"a": 99, "e": 5, "c": 3}

		// when: asserting map equality repeatedly
		// then: missing and unexpected keys are both reported in deterministic sorted order
		for range 20 {
			mt := &mockT{}
			testastic.MapEqual(mt, expected, actual)

			if !mt.failed {
				t.Fatal("expected MapEqual to fail")
			}

			assertMessageLineContains(t, mt.message, "missing keys:", `"b", "d"`)
			assertMessageLineContains(t, mt.message, "unexpected keys:", `"c", "e"`)
		}
	})

	t.Run("RequireMapEqual fail reports missing and unexpected keys fatally", func(t *testing.T) {
		t.Parallel()

		// given: equal-length maps with differing keys
		mt := &mockT{}

		// when: asserting fatal map equality
		testastic.RequireMapEqual(mt, map[string]int{"a": 1}, map[string]int{"b": 1})

		// then: the assertion fails fatally reporting both missing and unexpected keys
		if !mt.fatal {
			t.Fatal("expected RequireMapEqual to fail fatally")
		}

		assertMessageLineContains(t, mt.message, "missing key:", `"a"`)
		assertMessageLineContains(t, mt.message, "unexpected key:", `"b"`)
	})

	t.Run("fail reports differing key deterministically", func(t *testing.T) {
		t.Parallel()

		// given: two maps with multiple differing keys
		expected := map[string]int{"c": 3, "a": 1, "b": 2}
		actual := map[string]int{"c": 30, "a": 10, "b": 20}

		// when: asserting map equality repeatedly
		// then: the first differing key in sorted order is always reported
		for range 20 {
			mt := &mockT{}
			testastic.MapEqual(mt, expected, actual)

			if !mt.failed {
				t.Fatal("expected MapEqual to fail")
			}

			if !strings.Contains(mt.message, `diff at key "a":`) {
				t.Errorf("expected diff at key \"a\" in message:\n%s", mt.message)
			}
		}
	})

	t.Run("fail reports differing key deterministically on formatVal collisions", func(t *testing.T) {
		t.Parallel()

		// given: maps with distinct keys that format identically under %v
		type pair struct {
			a, b string
		}

		expectedAny := map[any]int{int(1): 10, int64(1): 20}
		actualAny := map[any]int{int(1): 11, int64(1): 21}

		expectedStruct := map[pair]int{{a: "x y", b: "z"}: 1, {a: "x", b: "y z"}: 2}
		actualStruct := map[pair]int{{a: "x y", b: "z"}: 10, {a: "x", b: "y z"}: 20}

		// when: asserting map equality repeatedly
		// then: type and %#v tie-breaking keep the reported key deterministic
		for range 20 {
			mtAny := &mockT{}
			testastic.MapEqual(mtAny, expectedAny, actualAny)

			if !mtAny.failed {
				t.Fatal("expected MapEqual to fail for map[any]int")
			}

			if !strings.Contains(mtAny.message, "10") || !strings.Contains(mtAny.message, "11") {
				t.Errorf("expected 10 and 11 in message:\n%s", mtAny.message)
			}

			mtStruct := &mockT{}
			testastic.MapEqual(mtStruct, expectedStruct, actualStruct)

			if !mtStruct.failed {
				t.Fatal("expected MapEqual to fail for map[pair]int")
			}

			if !strings.Contains(mtStruct.message, "10") {
				t.Errorf("expected 10 in message:\n%s", mtStruct.message)
			}
		}
	})
}

func TestErrorAs(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a wrapped error matching target type
		var target *testError

		err := &testError{msg: "something failed"}

		// when: asserting error as target type
		// then: the test passes
		testastic.ErrorAs(t, err, &target)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: an error that does not match target type
		mt := &mockT{}

		var target *testError

		// when: asserting a plain error as a custom type
		testastic.ErrorAs(mt, errors.New("plain error"), &target)

		// then: the test fails
		if !mt.failed {
			t.Error("expected ErrorAs to fail")
		}
	})

	t.Run("pass with wrapped concrete error populates target", func(t *testing.T) {
		t.Parallel()

		// given: a wrapped custom error and separate non-nil pointers to its type
		var target, reqTarget *testError

		err := fmt.Errorf("wrap: %w", &testError{msg: "something failed"})

		// when: asserting ErrorAs and RequireErrorAs
		testastic.ErrorAs(t, err, &target)
		testastic.RequireErrorAs(t, err, &reqTarget)

		// then: both targets are populated with the matched error
		if target == nil {
			t.Fatal("expected ErrorAs target to be non-nil")
		}

		if target.msg != "something failed" {
			t.Errorf("got target.msg=%q, want %q", target.msg, "something failed")
		}

		if reqTarget == nil {
			t.Fatal("expected RequireErrorAs target to be non-nil")
		}

		if reqTarget.msg != "something failed" {
			t.Errorf("got reqTarget.msg=%q, want %q", reqTarget.msg, "something failed")
		}
	})

	t.Run("pass with arbitrary interface target", func(t *testing.T) {
		t.Parallel()

		// given: a wrapped error implementing a non-error interface and separate interface pointers
		var target, reqTarget timeoutError

		err := fmt.Errorf("request failed: %w", &testTimeoutError{msg: "deadline", timeout: true})

		// when: asserting ErrorAs and RequireErrorAs with the interface pointers
		testastic.ErrorAs(t, err, &target)
		testastic.RequireErrorAs(t, err, &reqTarget)

		// then: both targets are populated with the matching interface implementation
		if target == nil {
			t.Fatal("expected ErrorAs interface target to be non-nil")
		}

		if !target.Timeout() {
			t.Error("expected target.Timeout() to be true")
		}

		if reqTarget == nil {
			t.Fatal("expected RequireErrorAs interface target to be non-nil")
		}

		if !reqTarget.Timeout() {
			t.Error("expected reqTarget.Timeout() to be true")
		}
	})

	t.Run("fail with unsatisfied interface target is an assertion failure", func(t *testing.T) {
		t.Parallel()

		// given: a plain error that does not implement timeoutError and mocks for ErrorAs and RequireErrorAs
		mt := &mockT{}
		reqMT := &mockT{}

		var target timeoutError

		plainErr := errors.New("plain error")

		// when: asserting ErrorAs and RequireErrorAs against the unsatisfied interface
		testastic.ErrorAs(mt, plainErr, &target)
		testastic.RequireErrorAs(reqMT, plainErr, &target)

		// then: ErrorAs fails non-fatally and RequireErrorAs fails fatally with assertion output
		if !mt.failed {
			t.Error("expected ErrorAs to fail")
		}

		if mt.fatal {
			t.Error("expected ErrorAs failure to be non-fatal")
		}

		if !strings.Contains(mt.message, "error assignable to") {
			t.Errorf("expected 'error assignable to' in message:\n%s", mt.message)
		}

		if !reqMT.failed {
			t.Error("expected RequireErrorAs to fail")
		}

		if !reqMT.fatal {
			t.Error("expected RequireErrorAs failure to be fatal")
		}

		if !strings.Contains(reqMT.message, "error assignable to") {
			t.Errorf("expected 'error assignable to' in message:\n%s", reqMT.message)
		}
	})

	t.Run("invalid target fails fatally without panicking", func(t *testing.T) {
		t.Parallel()

		var nilTypedPtr *testError

		var nilIfacePtr *timeoutError

		cases := []struct {
			name       string
			target     any
			wantSubstr string
		}{
			{
				name:       "untyped nil",
				target:     nil,
				wantSubstr: "target must not be nil",
			},
			{
				name:       "non-pointer struct value",
				target:     os.PathError{},
				wantSubstr: "target must be a non-nil pointer",
			},
			{
				name:       "non-pointer primitive",
				target:     42,
				wantSubstr: "target must be a non-nil pointer",
			},
			{
				name:       "sentinel error passed directly",
				target:     os.ErrNotExist,
				wantSubstr: "target must point to an interface or a type implementing error",
			},
			{
				name:       "nil typed pointer",
				target:     nilTypedPtr,
				wantSubstr: "target must be a non-nil pointer, got nil",
			},
			{
				name:       "nil interface pointer",
				target:     nilIfacePtr,
				wantSubstr: "target must be a non-nil pointer, got nil",
			},
			{
				name:       "pointer to non-error concrete type",
				target:     new(int),
				wantSubstr: "target must point to an interface or a type implementing error",
			},
			{
				name:       "non-nil pointer error passed without address operator",
				target:     &testError{msg: "missing &"},
				wantSubstr: "target must point to an interface or a type implementing error",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: non-exiting testing.TB doubles and an invalid ErrorAs target
				mt := &mockT{}
				reqMT := &mockT{}
				nilErrMT := &mockT{}
				err := &testError{msg: "boom"}

				// when: calling ErrorAs and RequireErrorAs with the invalid target
				testastic.ErrorAs(mt, err, tc.target)
				testastic.RequireErrorAs(reqMT, err, tc.target)
				testastic.ErrorAs(nilErrMT, nil, tc.target)

				// then: every call fails fatally with a clear misuse message instead of panicking
				for _, got := range []*mockT{mt, reqMT, nilErrMT} {
					if !got.failed {
						t.Error("expected ErrorAs misuse to fail")
					}

					if !got.fatal {
						t.Error("expected ErrorAs misuse to be fatal")
					}

					if !strings.Contains(got.message, "ErrorAs") {
						t.Errorf("expected 'ErrorAs' in message:\n%s", got.message)
					}

					if !strings.Contains(got.message, tc.wantSubstr) {
						t.Errorf("expected %q in message:\n%s", tc.wantSubstr, got.message)
					}
				}
			})
		}
	})

	t.Run("invalid target includes custom message", func(t *testing.T) {
		t.Parallel()

		// given: non-exiting testing.TB doubles and custom message options
		mt := &mockT{}
		reqMT := &mockT{}
		err := &testError{msg: "boom"}

		// when: calling ErrorAs and RequireErrorAs with invalid targets and message options
		testastic.ErrorAs(mt, err, nil, testastic.WithMessage("lookup path error"))
		testastic.RequireErrorAs(reqMT, err, new(int), testastic.WithMessagef("step %d", 2))

		// then: both fatal misuse messages include the custom message text
		if !mt.fatal {
			t.Error("expected ErrorAs invalid target to fail fatally")
		}

		if !strings.Contains(mt.message, "\n    message:  lookup path error") {
			t.Errorf("expected custom message in ErrorAs output:\n%s", mt.message)
		}

		if !reqMT.fatal {
			t.Error("expected RequireErrorAs invalid target to fail fatally")
		}

		if !strings.Contains(reqMT.message, "\n    message:  step 2") {
			t.Errorf("expected custom message in RequireErrorAs output:\n%s", reqMT.message)
		}
	})
}

func TestErrorIsWithNilTarget(t *testing.T) {
	t.Parallel()

	t.Run("nil error matches nil target", func(t *testing.T) {
		t.Parallel()

		// given: nil error and nil target
		// when: asserting ErrorIs
		// then: the test passes (errors.Is(nil, nil) == true)
		testastic.ErrorIs(t, nil, nil)
	})

	t.Run("non-nil error does not match nil target", func(t *testing.T) {
		t.Parallel()

		// given: non-nil error and nil target
		mt := &mockT{}

		// when: asserting ErrorIs
		testastic.ErrorIs(mt, errors.New("some error"), nil)

		// then: the test fails without panicking
		if !mt.failed {
			t.Error("expected ErrorIs to fail")
		}
	})
}

func TestPanics(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a function that panics
		// when: asserting panics
		// then: the test passes
		testastic.Panics(t, func() {
			panic("boom")
		})
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a function that does not panic
		mt := &mockT{}

		// when: asserting panics
		testastic.Panics(mt, func() {})

		// then: the test fails
		if !mt.failed {
			t.Error("expected Panics to fail")
		}
	})

	t.Run("nil function fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: a nil function passed to Panics
		mt := &mockT{}

		// when: asserting Panics with nil
		testastic.Panics(mt, nil)

		// then: it fails fatally instead of passing on nil dereference
		if !mt.fatal {
			t.Error("expected Panics with nil fn to fail fatally")
		}

		if !strings.Contains(mt.message, "fn must not be nil") {
			t.Errorf("expected 'fn must not be nil' in message:\n%s", mt.message)
		}
	})
}

func TestNotPanics(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a function that does not panic
		// when: asserting not panics
		// then: the test passes
		testastic.NotPanics(t, func() {})
	})

	t.Run("fail includes recovered panic value", func(t *testing.T) {
		t.Parallel()

		// given: a function that panics with a diagnostic value
		mt := &mockT{}

		// when: asserting not panics
		testastic.NotPanics(mt, func() {
			panic("boom")
		})

		// then: the test fails and includes the recovered value
		if !mt.failed {
			t.Error("expected NotPanics to fail")
		}

		if !strings.Contains(mt.message, "boom") {
			t.Errorf("expected recovered panic value in message:\n%s", mt.message)
		}
	})

	t.Run("nil function fails fatally", func(t *testing.T) {
		t.Parallel()

		// given: a nil function passed to NotPanics
		mt := &mockT{}

		// when: asserting NotPanics with nil
		testastic.NotPanics(mt, nil)

		// then: it fails fatally with caller misuse error
		if !mt.fatal {
			t.Error("expected NotPanics with nil fn to fail fatally")
		}

		if !strings.Contains(mt.message, "fn must not be nil") {
			t.Errorf("expected 'fn must not be nil' in message:\n%s", mt.message)
		}
	})
}

func TestMapHasValue(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a map containing the value
		// when: asserting map has value
		// then: the test passes
		testastic.MapHasValue(t, map[string]int{"a": 1, "b": 2}, 2)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a map not containing the value
		mt := &mockT{}

		// when: asserting map has value
		testastic.MapHasValue(mt, map[string]int{"a": 1, "b": 2}, 5)

		// then: the test fails
		if !mt.failed {
			t.Error("expected MapHasValue to fail")
		}
	})
}

func TestMapNotHasValue(t *testing.T) {
	t.Parallel()

	t.Run("pass", func(t *testing.T) {
		t.Parallel()

		// given: a map not containing the value
		// when: asserting map not has value
		// then: the test passes
		testastic.MapNotHasValue(t, map[string]int{"a": 1, "b": 2}, 5)
	})

	t.Run("fail", func(t *testing.T) {
		t.Parallel()

		// given: a map containing the value
		mt := &mockT{}

		// when: asserting map not has value
		testastic.MapNotHasValue(mt, map[string]int{"a": 1, "b": 2}, 2)

		// then: the test fails
		if !mt.failed {
			t.Error("expected MapNotHasValue to fail")
		}
	})
}

func TestErrorMessageFormat(t *testing.T) {
	t.Parallel()

	t.Run("contains testastic prefix and assertion name", func(t *testing.T) {
		t.Parallel()

		// given: two unequal values
		mt := &mockT{}

		// when: asserting equality
		testastic.Equal(mt, "expected", "actual")

		// then: the test fails with proper error message format
		if !mt.failed {
			t.Error("expected Equal to fail")
		}

		if !strings.Contains(mt.message, "testastic:") {
			t.Error("expected error message to contain 'testastic:'")
		}

		if !strings.Contains(mt.message, "Equal") {
			t.Error("expected error message to contain assertion name")
		}
	})
}

type nilDerefStringer struct{ n int }

func (s *nilDerefStringer) String() string { return strconv.Itoa(s.n) }

func TestOrderedComparisons_FailOnNaN(t *testing.T) {
	t.Parallel()

	nan := math.NaN()

	t.Run("Between", func(t *testing.T) {
		t.Parallel()

		// given: a NaN value, when: asserting it lies between bounds
		mt := &mockT{}
		testastic.Between(mt, nan, 0.0, 10.0)

		// then: the assertion fails (NaN satisfies no ordering)
		if !mt.failed {
			t.Error("expected Between(NaN, 0, 10) to fail")
		}
	})

	t.Run("LessOrEqual", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}
		testastic.LessOrEqual(mt, nan, 5.0)

		if !mt.failed {
			t.Error("expected LessOrEqual(NaN, 5) to fail")
		}
	})

	t.Run("Greater", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}
		testastic.Greater(mt, nan, 5.0)

		if !mt.failed {
			t.Error("expected Greater(NaN, 5) to fail")
		}
	})

	t.Run("non-float ordered types unaffected", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}
		testastic.Greater(mt, 5, 3)

		if mt.failed {
			t.Errorf("expected Greater(5, 3) to pass, got: %s", mt.message)
		}
	})
}

func TestNil_HandlesUnsafePointer(t *testing.T) {
	t.Parallel()

	var p unsafe.Pointer

	// given: a nil unsafe.Pointer, when/then: Nil passes
	mt := &mockT{}

	testastic.Nil(mt, p)

	if mt.failed {
		t.Errorf("expected Nil(nil unsafe.Pointer) to pass, got: %s", mt.message)
	}

	// and: NotNil fails
	mt = &mockT{}

	testastic.NotNil(mt, p)

	if !mt.failed {
		t.Error("expected NotNil(nil unsafe.Pointer) to fail")
	}
}

func TestContains_TypedNilStringerDoesNotPanic(t *testing.T) {
	t.Parallel()

	// given: a typed-nil pointer whose String() dereferences the receiver
	var s *nilDerefStringer

	// when: asserting Contains on it, then: it reports a failure instead of panicking
	mt := &mockT{}

	testastic.Contains(mt, s, "1")

	if !mt.failed {
		t.Error("expected Contains on a typed-nil Stringer to report a failure")
	}
}

func TestContains_NilSliceStringerSucceeds(t *testing.T) {
	t.Parallel()

	// given: a zero-value slice type implementing fmt.Stringer
	var mac net.HardwareAddr

	// when: asserting Contains and NotContains on it
	// then: it is accepted as a valid Stringer without failing as an unsupported type
	testastic.Contains(t, mac, "")
	testastic.NotContains(t, mac, ":")
}

func TestMisuseErrorsAreFatal(t *testing.T) {
	t.Parallel()

	t.Run("Len on non-collection", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}

		testastic.Len(mt, 42, 3)

		if !mt.fatal {
			t.Error("expected Len misuse to be fatal")
		}
	})

	t.Run("Contains on unsupported type", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}

		testastic.Contains(mt, struct{}{}, "x")

		if !mt.fatal {
			t.Error("expected Contains misuse to be fatal")
		}
	})

	t.Run("Matches with invalid pattern", func(t *testing.T) {
		t.Parallel()

		mt := &mockT{}

		testastic.Matches(mt, "value", "[invalid")

		if !mt.fatal {
			t.Error("expected Matches invalid pattern to be fatal")
		}
	})
}

func TestSliceContains_FailureShowsModerateSliceInFull(t *testing.T) {
	t.Parallel()

	// given: a moderate-length slice missing the element
	mt := &mockT{}
	testastic.SliceContains(mt, []int{10, 20, 30, 40, 50, 60, 70, 80}, 99)

	// then: the failure message shows every element, not just the first few
	if !mt.failed {
		t.Fatal("expected SliceContains to fail")
	}

	if !strings.Contains(mt.message, "80") {
		t.Errorf("expected failure message to show all elements, got: %s", mt.message)
	}
}

func TestGeneralAssertionMessages(t *testing.T) {
	t.Parallel()

	t.Run("WithMessage preserves literal percent signs", func(t *testing.T) {
		t.Parallel()

		// given: unequal values and a plain message containing a percent sign
		mt := &mockT{}

		// when: asserting equality with WithMessage
		testastic.Equal(mt, 1, 2, testastic.WithMessage("progress 100% done"))

		// then: the message is rendered verbatim without printf errors
		if !strings.Contains(mt.message, "\n    message:  progress 100% done") {
			t.Errorf("expected verbatim message, got:\n%s", mt.message)
		}
	})

	t.Run("WithMessagef formats string and arguments", func(t *testing.T) {
		t.Parallel()

		// given: unequal strings and a formatted message with arguments
		mt := &mockT{}

		// when: asserting equality with WithMessagef
		testastic.Equal(mt, "Alice", "Bob", testastic.WithMessagef("user %d name", 42))

		// then: the formatted message appears in failure output
		if !strings.Contains(mt.message, "\n    message:  user 42 name") {
			t.Errorf("expected formatted message, got:\n%s", mt.message)
		}
	})

	t.Run("empty message omits message line", func(t *testing.T) {
		t.Parallel()

		// given: unequal values and empty WithMessage / WithMessagef options
		mtPlain := &mockT{}
		mtFormatted := &mockT{}

		// when: asserting equality with empty messages
		testastic.Equal(mtPlain, 1, 2, testastic.WithMessage(""))
		testastic.Equal(mtFormatted, 1, 2, testastic.WithMessagef("%s", ""))

		// then: no message line is included
		if strings.Contains(mtPlain.message, "message:") {
			t.Errorf("expected empty WithMessage to be omitted, got:\n%s", mtPlain.message)
		}

		if strings.Contains(mtFormatted.message, "message:") {
			t.Errorf("expected empty WithMessagef to be omitted, got:\n%s", mtFormatted.message)
		}
	})

	t.Run("nil AssertOption is ignored", func(t *testing.T) {
		t.Parallel()

		// given: unequal values and a nil option alongside a valid option
		mtNilOnly := &mockT{}
		mtWithMsg := &mockT{}

		// when: asserting equality with nil AssertOption values
		testastic.Equal(mtNilOnly, 1, 2, nil)
		testastic.Equal(mtWithMsg, 1, 2, nil, testastic.WithMessage("kept"), nil)

		// then: nil options do not panic and non-nil options still apply
		if strings.Contains(mtNilOnly.message, "message:") {
			t.Errorf("expected nil option to omit message line, got:\n%s", mtNilOnly.message)
		}

		if !strings.Contains(mtWithMsg.message, "\n    message:  kept") {
			t.Errorf("expected non-nil message to apply, got:\n%s", mtWithMsg.message)
		}
	})

	t.Run("repeated messages use last-wins semantics", func(t *testing.T) {
		t.Parallel()

		// given: unequal values with repeated WithMessage and WithMessagef combinations
		cases := []struct {
			name string
			opts []testastic.AssertOption
			want string
			drop string
		}{
			{
				name: "WithMessage then WithMessagef",
				opts: []testastic.AssertOption{
					testastic.WithMessage("first"),
					testastic.WithMessagef("second %d", 2),
				},
				want: "second 2",
				drop: "first",
			},
			{
				name: "WithMessagef then WithMessage",
				opts: []testastic.AssertOption{
					testastic.WithMessagef("first %d", 1),
					testastic.WithMessage("second"),
				},
				want: "second",
				drop: "first 1",
			},
			{
				name: "WithMessage then WithMessage",
				opts: []testastic.AssertOption{
					testastic.WithMessage("first"),
					testastic.WithMessage("second"),
				},
				want: "second",
				drop: "first",
			},
			{
				name: "WithMessagef then WithMessagef",
				opts: []testastic.AssertOption{
					testastic.WithMessagef("first %d", 1),
					testastic.WithMessagef("second %d", 2),
				},
				want: "second 2",
				drop: "first 1",
			},
		}

		for _, tc := range cases {
			// when: passing a sequence of message options to a failing assertion
			mt := &mockT{}
			testastic.Equal(mt, 1, 2, tc.opts...)

			// then: only the last message appears in the failure output
			if !strings.Contains(mt.message, "\n    message:  "+tc.want) {
				t.Errorf("%s: expected last message %q to win, got:\n%s", tc.name, tc.want, mt.message)
			}

			if strings.Contains(mt.message, tc.drop) {
				t.Errorf("%s: expected earlier message %q to be overwritten, got:\n%s", tc.name, tc.drop, mt.message)
			}
		}
	})

	t.Run("message appears on NaN and type error failures", func(t *testing.T) {
		t.Parallel()

		// given: invalid inputs for ordered, string, regex, and length assertions
		mtNaN := &mockT{}
		mtType := &mockT{}
		mtRegex := &mockT{}
		mtLen := &mockT{}

		// when: running each assertion with a custom message
		testastic.Greater(mtNaN, math.NaN(), 1.0, testastic.WithMessage("nan check"))
		testastic.Contains(mtType, 123, "x", testastic.WithMessage("string type check"))
		testastic.Matches(mtRegex, "abc", "[invalid", testastic.WithMessage("regex check"))
		testastic.Len(mtLen, 123, 1, testastic.WithMessage("len type check"))

		// then: each failure output includes its custom message
		if !strings.Contains(mtNaN.message, "\n    message:  nan check") {
			t.Errorf("expected message on NaN failure, got:\n%s", mtNaN.message)
		}

		if !strings.Contains(mtType.message, "\n    message:  string type check") {
			t.Errorf("expected message on string type error, got:\n%s", mtType.message)
		}

		if !strings.Contains(mtRegex.message, "\n    message:  regex check") {
			t.Errorf("expected message on invalid regex, got:\n%s", mtRegex.message)
		}

		if !strings.Contains(mtLen.message, "\n    message:  len type check") {
			t.Errorf("expected message on Len type error, got:\n%s", mtLen.message)
		}
	})

	t.Run("message appears on slice and map length and key mismatches", func(t *testing.T) {
		t.Parallel()

		// given: mismatched slices and maps
		mtSliceLen := &mockT{}
		mtMapLen := &mockT{}
		mtMapMissing := &mockT{}

		// when: running collection equality assertions with custom messages
		testastic.SliceEqual(mtSliceLen, []int{1}, []int{1, 2}, testastic.WithMessage("slice len"))
		testastic.MapEqual(mtMapLen, map[string]int{"a": 1}, map[string]int{"a": 1, "b": 2}, testastic.WithMessage("map len"))
		testastic.MapEqual(mtMapMissing, map[string]int{"a": 1}, map[string]int{"b": 1}, testastic.WithMessage("map missing"))

		// then: each failure output includes its custom message
		if !strings.Contains(mtSliceLen.message, "\n    message:  slice len") {
			t.Errorf("expected message on SliceEqual len mismatch, got:\n%s", mtSliceLen.message)
		}

		if !strings.Contains(mtMapLen.message, "\n    message:  map len") {
			t.Errorf("expected message on MapEqual len mismatch, got:\n%s", mtMapLen.message)
		}

		if !strings.Contains(mtMapMissing.message, "\n    message:  map missing") {
			t.Errorf("expected message on MapEqual missing key, got:\n%s", mtMapMissing.message)
		}
	})
}

func TestErrorAssertions_TypedNilError(t *testing.T) {
	t.Parallel()

	const typedNilRepr = "(*testastic_test.testError)(nil)"

	var typedNilErr *testError

	t.Run("NoError and RequireNoError fail safely on typed-nil error", func(t *testing.T) {
		t.Parallel()

		// given: a typed-nil concrete pointer error whose Error method dereferences its receiver
		mt := &mockT{}
		reqMT := &mockT{}

		// when: asserting NoError and RequireNoError on the typed-nil error
		assertNoPanic(t, func() {
			testastic.NoError(mt, typedNilErr)
		})
		assertNoPanic(t, func() {
			testastic.RequireNoError(reqMT, typedNilErr)
		})

		// then: both fail without panicking and report the typed-nil representation
		if !mt.failed || mt.fatal {
			t.Errorf("expected non-fatal NoError failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}

		assertMessageLineEquals(t, mt.message, "expected:", "no error")
		assertMessageLineEquals(t, mt.message, "actual:", typedNilRepr)

		assertFatalFailure(t, reqMT, "RequireNoError")
		assertMessageLineEquals(t, reqMT.message, "expected:", "no error")
		assertMessageLineEquals(t, reqMT.message, "actual:", typedNilRepr)
	})

	t.Run("NoError preserves untyped nil pass and non-nil error message", func(t *testing.T) {
		t.Parallel()

		// given: an untyped nil error and a non-nil concrete pointer error
		passMT := &mockT{}
		reqPassMT := &mockT{}
		failMT := &mockT{}
		concreteErr := &testError{msg: "disk full"}

		// when: asserting NoError and RequireNoError
		testastic.NoError(passMT, nil)
		testastic.RequireNoError(reqPassMT, nil)
		testastic.NoError(failMT, concreteErr)

		// then: untyped nil passes and the non-nil concrete error formats via Error()
		if passMT.failed {
			t.Errorf("expected NoError(nil) to pass, got:\n%s", passMT.message)
		}

		if reqPassMT.failed {
			t.Errorf("expected RequireNoError(nil) to pass, got:\n%s", reqPassMT.message)
		}

		if !failMT.failed {
			t.Fatal("expected NoError on non-nil error to fail")
		}

		assertMessageLineEquals(t, failMT.message, "actual:", "disk full")
	})

	t.Run("ErrorIs and RequireErrorIs format typed-nil err and target safely", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name         string
			err          error
			target       error
			wantExpected string
			wantActual   string
		}{
			{
				name:         "typed-nil err with non-nil target",
				err:          typedNilErr,
				target:       &testError{msg: "expected target"},
				wantExpected: "expected target",
				wantActual:   typedNilRepr,
			},
			{
				name:         "non-nil err with typed-nil target",
				err:          errors.New("actual failure"),
				target:       typedNilErr,
				wantExpected: typedNilRepr,
				wantActual:   "actual failure",
			},
			{
				name:         "typed-nil err with untyped nil target",
				err:          typedNilErr,
				target:       nil,
				wantExpected: "nil",
				wantActual:   typedNilRepr,
			},
			{
				name:         "untyped nil err with typed-nil target",
				err:          nil,
				target:       typedNilErr,
				wantExpected: typedNilRepr,
				wantActual:   "nil",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: non-exiting testing doubles and mismatched errors with a typed-nil side
				mt := &mockT{}
				reqMT := &mockT{}

				// when: asserting ErrorIs and RequireErrorIs
				assertNoPanic(t, func() {
					testastic.ErrorIs(mt, tc.err, tc.target)
				})
				assertNoPanic(t, func() {
					testastic.RequireErrorIs(reqMT, tc.err, tc.target)
				})

				// then: both fail without panicking and format expected and actual safely
				if !mt.failed || mt.fatal {
					t.Errorf("expected non-fatal ErrorIs failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
				}

				assertMessageLineEquals(t, mt.message, "expected:", tc.wantExpected)
				assertMessageLineEquals(t, mt.message, "actual:", tc.wantActual)

				assertFatalFailure(t, reqMT, "RequireErrorIs")
				assertMessageLineEquals(t, reqMT.message, "expected:", tc.wantExpected)
				assertMessageLineEquals(t, reqMT.message, "actual:", tc.wantActual)
			})
		}
	})

	t.Run("ErrorContains and RequireErrorContains fail safely on typed-nil error", func(t *testing.T) {
		t.Parallel()

		substrings := []string{"boom", "", "nil", "testError"}

		for _, substr := range substrings {
			t.Run("substring="+strconv.Quote(substr), func(t *testing.T) {
				t.Parallel()

				// given: a typed-nil concrete error and a substring that may match its type name
				mt := &mockT{}
				reqMT := &mockT{}

				// when: asserting ErrorContains and RequireErrorContains
				assertNoPanic(t, func() {
					testastic.ErrorContains(mt, typedNilErr, substr)
				})
				assertNoPanic(t, func() {
					testastic.RequireErrorContains(reqMT, typedNilErr, substr)
				})

				// then: both fail without panicking and report the typed-nil representation
				if !mt.failed || mt.fatal {
					t.Errorf("expected non-fatal ErrorContains failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
				}

				assertMessageLineEquals(t, mt.message, "actual:", typedNilRepr)

				assertFatalFailure(t, reqMT, "RequireErrorContains")
				assertMessageLineEquals(t, reqMT.message, "actual:", typedNilRepr)
			})
		}
	})

	t.Run("ErrorContains preserves untyped nil and non-nil error behavior", func(t *testing.T) {
		t.Parallel()

		// given: an untyped nil error and a non-nil concrete error
		nilMT := &mockT{}
		mismatchMT := &mockT{}
		concreteErr := &testError{msg: "connection reset"}

		// when: asserting ErrorContains on untyped nil and non-nil errors
		testastic.ErrorContains(nilMT, nil, "reset")
		testastic.ErrorContains(t, concreteErr, "reset")
		testastic.ErrorContains(mismatchMT, concreteErr, "timeout")

		// then: untyped nil reports nil and non-nil errors format via Error()
		if !nilMT.failed {
			t.Fatal("expected ErrorContains(nil, ...) to fail")
		}

		assertMessageLineEquals(t, nilMT.message, "actual:", "nil")

		if !mismatchMT.failed {
			t.Fatal("expected ErrorContains mismatch to fail")
		}

		assertMessageLineEquals(t, mismatchMT.message, "actual:", "connection reset")
	})

	t.Run("ErrorAs and RequireErrorAs fail safely on typed-nil error", func(t *testing.T) {
		t.Parallel()

		// given: a typed-nil concrete error and an unrelated error target type
		mt := &mockT{}
		reqMT := &mockT{}

		var target *testTimeoutError

		// when: asserting ErrorAs and RequireErrorAs
		assertNoPanic(t, func() {
			testastic.ErrorAs(mt, typedNilErr, &target)
		})
		assertNoPanic(t, func() {
			testastic.RequireErrorAs(reqMT, typedNilErr, &target)
		})

		// then: both fail without panicking and report the typed-nil representation
		if !mt.failed || mt.fatal {
			t.Errorf("expected non-fatal ErrorAs failure, got failed=%v fatal=%v", mt.failed, mt.fatal)
		}

		assertMessageLineEquals(t, mt.message, "actual:", typedNilRepr)

		assertFatalFailure(t, reqMT, "RequireErrorAs")
		assertMessageLineEquals(t, reqMT.message, "actual:", typedNilRepr)
	})
}

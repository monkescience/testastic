package testastic

import (
	"encoding/json"
	"math"
	"testing"
)

func TestCanonicalDecimal_ExponentOverflowAndBoundaries(t *testing.T) {
	t.Parallel()

	t.Run("matches equivalent decimals beyond int64 exponent range", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name        string
			left        string
			right       string
			wantBigExp  bool
			wantInteger bool
		}{
			{
				name:        "huge positive exponent",
				left:        "1e99999999999999999999",
				right:       "10e99999999999999999998",
				wantBigExp:  true,
				wantInteger: true,
			},
			{
				name:        "uppercase E with explicit plus beyond int64",
				left:        "1E+99999999999999999999",
				right:       "1e99999999999999999999",
				wantBigExp:  true,
				wantInteger: true,
			},
			{
				name:        "huge negative exponent",
				left:        "1e-99999999999999999999",
				right:       "0.1e-99999999999999999998",
				wantBigExp:  true,
				wantInteger: false,
			},
			{
				name:        "positive int64 overflow via trailing zero",
				left:        "10e9223372036854775807",
				right:       "1e9223372036854775808",
				wantBigExp:  true,
				wantInteger: true,
			},
			{
				name:        "positive big exponent demotes to MaxInt64",
				left:        "0.1e9223372036854775808",
				right:       "1e9223372036854775807",
				wantBigExp:  false,
				wantInteger: true,
			},
			{
				name:        "negative int64 underflow via fraction digit",
				left:        "0.1e-9223372036854775808",
				right:       "1e-9223372036854775809",
				wantBigExp:  true,
				wantInteger: false,
			},
			{
				name:        "negative big exponent demotes to MinInt64",
				left:        "10e-9223372036854775809",
				right:       "1e-9223372036854775808",
				wantBigExp:  false,
				wantInteger: false,
			},
			{
				name:        "signed zero with huge exponent canonicalizes to zero",
				left:        "-0.00e-99999999999999999999",
				right:       "0e+99999999999999999999",
				wantBigExp:  false,
				wantInteger: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: two RFC 8259 decimal spellings representing the same value
				// when: both values are parsed into canonical decimals
				left, leftOK := parseJSONNumberDecimal(tc.left)
				right, rightOK := parseJSONNumberDecimal(tc.right)

				// then: both parse, compare equal, match bigExp expectation, and preserve integrality
				if !leftOK || !rightOK {
					t.Fatalf("expected both %q and %q to parse", tc.left, tc.right)
				}

				if !left.equal(right) || !right.equal(left) {
					t.Fatalf("expected %q and %q to compare equal", tc.left, tc.right)
				}

				if (left.bigExp != nil) != tc.wantBigExp || (right.bigExp != nil) != tc.wantBigExp {
					t.Fatalf("bigExp presence = (%v, %v), want %v", left.bigExp != nil, right.bigExp != nil, tc.wantBigExp)
				}

				if left.isInt() != tc.wantInteger || right.isInt() != tc.wantInteger {
					t.Fatalf("isInt = (%v, %v), want %v", left.isInt(), right.isInt(), tc.wantInteger)
				}
			})
		}
	})

	t.Run("distinguishes unequal values across int64 and big exponent representations", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name  string
			left  string
			right string
		}{
			{name: "huge positive off by one", left: "1e99999999999999999999", right: "1e99999999999999999998"},
			{name: "int64 max vs big exponent", left: "1e9223372036854775807", right: "1e9223372036854775808"},
			{name: "huge negative vs zero", left: "1e-99999999999999999999", right: "0"},
			{name: "opposite sign huge exponent", left: "-1e99999999999999999999", right: "1e99999999999999999999"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: two distinct RFC 8259 decimal numbers with extreme exponents
				// when: both values are parsed and compared
				left, leftOK := parseJSONNumberDecimal(tc.left)
				right, rightOK := parseJSONNumberDecimal(tc.right)

				// then: both parse and compare unequal in both directions
				if !leftOK || !rightOK {
					t.Fatalf("expected both %q and %q to parse", tc.left, tc.right)
				}

				if left.equal(right) || right.equal(left) {
					t.Fatalf("expected %q and %q to compare unequal", tc.left, tc.right)
				}
			})
		}
	})
}

func TestCanonicalDecimal_RejectsNonRFC8259Numbers(t *testing.T) {
	t.Parallel()

	invalid := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "hex float", raw: "0x1p4"},
		{name: "underscore separator", raw: "1_000"},
		{name: "leading zero", raw: "01"},
		{name: "leading plus", raw: "+1"},
		{name: "leading dot", raw: ".5"},
		{name: "trailing dot", raw: "1."},
		{name: "missing exponent digits", raw: "1e"},
		{name: "NaN", raw: "NaN"},
		{name: "Inf", raw: "Inf"},
		{name: "negative Inf", raw: "-Inf"},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a string that violates the RFC 8259 JSON number grammar
			// when: parsing it as a JSON number
			_, ok := parseJSONNumberDecimal(tc.raw)

			// then: parsing rejects it
			if ok {
				t.Fatalf("expected %q to be rejected", tc.raw)
			}
		})
	}
}

func TestCanonicalDecimal_GoNumericConversions(t *testing.T) {
	t.Parallel()

	t.Run("converts all signed, unsigned, and finite float types", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name    string
			value   any
			want    string
			wantInt bool
		}{
			{name: "int", value: int(-42), want: "-42", wantInt: true},
			{name: "int8", value: int8(math.MinInt8), want: "-128", wantInt: true},
			{name: "int16", value: int16(math.MaxInt16), want: "32767", wantInt: true},
			{name: "int32", value: int32(math.MinInt32), want: "-2147483648", wantInt: true},
			{name: "int64 min", value: int64(math.MinInt64), want: "-9223372036854775808", wantInt: true},
			{name: "int64 max", value: int64(math.MaxInt64), want: "9223372036854775807", wantInt: true},
			{name: "uint", value: uint(42), want: "42", wantInt: true},
			{name: "uint8", value: uint8(math.MaxUint8), want: "255", wantInt: true},
			{name: "uint16", value: uint16(math.MaxUint16), want: "65535", wantInt: true},
			{name: "uint32", value: uint32(math.MaxUint32), want: "4294967295", wantInt: true},
			{name: "uint64 max", value: uint64(math.MaxUint64), want: "18446744073709551615", wantInt: true},
			{name: "float32 fraction", value: float32(1.5), want: "15e-1", wantInt: false},
			{name: "float64 negative zero", value: math.Copysign(0, -1), want: "0", wantInt: true},
			{name: "float64 exact integer", value: float64(42), want: "42.0", wantInt: true},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a Go numeric value and its equivalent JSON decimal string
				want, wantOK := parseJSONNumberDecimal(tc.want)
				if !wantOK {
					t.Fatalf("failed to parse expected %q", tc.want)
				}

				// when: converting the Go value to a canonical decimal
				got, ok := numberToDecimal(tc.value)

				// then: it converts cleanly, matches the expected decimal, and preserves integrality
				if !ok {
					t.Fatalf("expected %T(%v) to convert", tc.value, tc.value)
				}

				if !got.equal(want) {
					t.Fatalf("numberToDecimal(%T(%v)) != %q", tc.value, tc.value, tc.want)
				}

				if got.isInt() != tc.wantInt {
					t.Fatalf("isInt(%T(%v)) = %v, want %v", tc.value, tc.value, got.isInt(), tc.wantInt)
				}
			})
		}
	})

	t.Run("rejects non-finite floats and non-numeric values", func(t *testing.T) {
		t.Parallel()

		rejected := []any{
			math.NaN(),
			math.Inf(1),
			math.Inf(-1),
			float32(math.NaN()),
			float32(math.Inf(1)),
			float32(math.Inf(-1)),
			"42",
			true,
			nil,
		}

		for _, value := range rejected {
			// given: a non-finite float or non-numeric value
			// when: converting it to a canonical decimal
			_, ok := numberToDecimal(value)

			// then: conversion reports false
			if ok {
				t.Fatalf("expected %T(%v) not to convert to canonical decimal", value, value)
			}
		}
	})
}

func TestCanonicalDecimal_BoundedAllocations(t *testing.T) {
	// given: extreme scientific-notation JSON numbers within and beyond int64 exponent range
	expInRangeA := json.Number("1e1000000000")
	expInRangeB := json.Number("10e999999999")
	expOverflowA := json.Number("1e99999999999999999999")
	expOverflowB := json.Number("10e99999999999999999998")

	// when: comparing extreme int64-range exponents repeatedly
	inRangeAllocs := testing.AllocsPerRun(100, func() {
		left, leftOK := numberToDecimal(expInRangeA)
		right, rightOK := numberToDecimal(expInRangeB)

		if !leftOK || !rightOK || !left.equal(right) {
			t.Fatal("expected extreme int64-range exponents to compare equal")
		}
	})

	// then: comparison performs zero heap allocations
	if inRangeAllocs > 0 {
		t.Fatalf("int64-range extreme exponent comparison allocated %.0f times, want 0", inRangeAllocs)
	}

	// when: comparing extreme overflow exponents repeatedly
	overflowAllocs := testing.AllocsPerRun(100, func() {
		left, leftOK := numberToDecimal(expOverflowA)
		right, rightOK := numberToDecimal(expOverflowB)

		if !leftOK || !rightOK || !left.equal(right) {
			t.Fatal("expected overflow exponents to compare equal")
		}
	})

	// then: comparison stays within a tiny constant allocation count
	if overflowAllocs > 12 {
		t.Fatalf("overflow exponent comparison allocated %.0f times, want at most 12", overflowAllocs)
	}
}

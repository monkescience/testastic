package testastic

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// canonicalDecimal represents a finite decimal number in normalized form:
// (-1)^negative * int(digits) * 10^E, where digits has no leading or trailing
// zeros unless the value is zero (negative: false, digits: "0", exp: 0,
// bigExp: nil). E is stored in exp when it fits in int64, and in bigExp only
// when it overflows or underflows int64.
type canonicalDecimal struct {
	negative bool
	digits   string
	exp      int64
	bigExp   *big.Int
}

const (
	decimalBase    = 10
	float32BitSize = 32
	float64BitSize = 64
	int64BitSize   = 64
)

// jsonNumberPattern matches the JSON number grammar (RFC 8259) and rejects
// Go-only literal forms such as "0x1p4" or "1_000".
var jsonNumberPattern = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

func (d canonicalDecimal) equal(other canonicalDecimal) bool {
	if d.negative != other.negative || d.digits != other.digits {
		return false
	}

	if d.bigExp == nil && other.bigExp == nil {
		return d.exp == other.exp
	}

	if d.bigExp == nil || other.bigExp == nil {
		return false
	}

	return d.bigExp.Cmp(other.bigExp) == 0
}

func (d canonicalDecimal) isInt() bool {
	if d.digits == "0" {
		return true
	}

	if d.bigExp != nil {
		return d.bigExp.Sign() >= 0
	}

	return d.exp >= 0
}

func numberToDecimal(value any) (canonicalDecimal, bool) {
	switch v := value.(type) {
	case json.Number:
		return parseJSONNumberDecimal(v.String())
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return canonicalDecimal{}, false
		}

		return parseDecimal(strconv.FormatFloat(v, 'g', -1, float64BitSize))
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return canonicalDecimal{}, false
		}

		return parseDecimal(strconv.FormatFloat(f, 'g', -1, float32BitSize))
	case int:
		return parseDecimal(strconv.FormatInt(int64(v), decimalBase))
	case int8:
		return parseDecimal(strconv.FormatInt(int64(v), decimalBase))
	case int16:
		return parseDecimal(strconv.FormatInt(int64(v), decimalBase))
	case int32:
		return parseDecimal(strconv.FormatInt(int64(v), decimalBase))
	case int64:
		return parseDecimal(strconv.FormatInt(v, decimalBase))
	case uint:
		return parseDecimal(strconv.FormatUint(uint64(v), decimalBase))
	case uint8:
		return parseDecimal(strconv.FormatUint(uint64(v), decimalBase))
	case uint16:
		return parseDecimal(strconv.FormatUint(uint64(v), decimalBase))
	case uint32:
		return parseDecimal(strconv.FormatUint(uint64(v), decimalBase))
	case uint64:
		return parseDecimal(strconv.FormatUint(v, decimalBase))
	default:
		return canonicalDecimal{}, false
	}
}

func parseJSONNumberDecimal(s string) (canonicalDecimal, bool) {
	if !jsonNumberPattern.MatchString(s) {
		return canonicalDecimal{}, false
	}

	return parseDecimal(s)
}

func parseDecimal(s string) (canonicalDecimal, bool) {
	if s == "" {
		return canonicalDecimal{}, false
	}

	negative := false
	if s[0] == '-' {
		negative = true
		s = s[1:]
	}

	mantissa := s
	expStr := ""

	if idx := strings.IndexAny(s, "eE"); idx >= 0 {
		mantissa = s[:idx]
		expStr = s[idx+1:]
	}

	if mantissa == "" {
		return canonicalDecimal{}, false
	}

	digits, expDelta := canonicalizeMantissa(mantissa)
	if digits == "" {
		return canonicalDecimal{digits: "0"}, true
	}

	exp, bigExp, ok := combineExponent(expStr, expDelta)
	if !ok {
		return canonicalDecimal{}, false
	}

	return canonicalDecimal{
		negative: negative,
		digits:   digits,
		exp:      exp,
		bigExp:   bigExp,
	}, true
}

func canonicalizeMantissa(mantissa string) (string, int64) {
	intPart, fracPart, _ := strings.Cut(mantissa, ".")
	intTrimmed := strings.TrimLeft(intPart, "0")
	fracTrimmed := strings.TrimRight(fracPart, "0")

	switch {
	case intTrimmed == "" && fracTrimmed == "":
		return "", 0
	case intTrimmed == "":
		return strings.TrimLeft(fracTrimmed, "0"), -int64(len(fracTrimmed))
	case fracTrimmed == "":
		digits := strings.TrimRight(intTrimmed, "0")

		return digits, int64(len(intTrimmed) - len(digits))
	default:
		return intTrimmed + fracTrimmed, -int64(len(fracTrimmed))
	}
}

func combineExponent(expStr string, delta int64) (int64, *big.Int, bool) {
	if expStr == "" {
		return delta, nil, true
	}

	parsed, err := strconv.ParseInt(expStr, decimalBase, int64BitSize)
	if err == nil {
		if (delta > 0 && parsed > math.MaxInt64-delta) ||
			(delta < 0 && parsed < math.MinInt64-delta) {
			bigExp := big.NewInt(parsed)
			bigExp.Add(bigExp, big.NewInt(delta))

			return 0, bigExp, true
		}

		return parsed + delta, nil, true
	}

	if !errors.Is(err, strconv.ErrRange) {
		return 0, nil, false
	}

	bigExp, ok := new(big.Int).SetString(expStr, decimalBase)
	if !ok {
		return 0, nil, false
	}

	if delta != 0 {
		bigExp.Add(bigExp, big.NewInt(delta))
	}

	if bigExp.IsInt64() {
		return bigExp.Int64(), nil, true
	}

	return 0, bigExp, true
}

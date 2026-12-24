// Package money converts between typed amounts and the integer minor units
// (cents, halalas, fils) that every amount is stored and added up in.
package money

import (
	"errors"
	"math"
	"math/big"
	"strings"
)

// exponents lists currencies that do not have two decimal places. Stored
// amounts depend on it, so entries must never change.
var exponents = map[string]int{
	"JPY": 0, "KRW": 0, "VND": 0, "CLP": 0, "COP": 0, "ISK": 0,
	"BHD": 3, "KWD": 3, "OMR": 3, "TND": 3, "IQD": 3, "JOD": 3,
}

// Exponent is the number of decimal places a currency uses.
func Exponent(currency string) int {
	if e, ok := exponents[strings.ToUpper(currency)]; ok {
		return e
	}
	return 2
}

// Pow10 is 10^exponent for a currency.
func Pow10(currency string) int64 {
	p := int64(1)
	for range Exponent(currency) {
		p *= 10
	}
	return p
}

const epsilon = 2.220446049250313e-16

// Round rounds halves up, matching how amounts have always been stored.
func Round(v float64) int64 { return int64(math.Floor(v + epsilon + 0.5)) }

// FromFloat converts a decimal amount to minor units.
func FromFloat(amount float64, currency string) int64 {
	return int64(math.Floor((amount+epsilon)*float64(Pow10(currency)) + 0.5))
}

// ErrAmount reports text that is not a usable amount.
var ErrAmount = errors.New("not a valid amount")

var maxMinor = big.NewInt(1e15)

// Parse reads an amount as people type it, in Latin or Arabic digits and with
// or without thousands separators, and returns minor units.
func Parse(s, currency string) (int64, error) {
	r, err := Decimal(s)
	if err != nil {
		return 0, err
	}
	r.Mul(r, new(big.Rat).SetInt64(Pow10(currency)))
	// Round half away from zero.
	half := big.NewRat(1, 2)
	neg := r.Sign() < 0
	r.Abs(r).Add(r, half)
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if n.Cmp(maxMinor) > 0 {
		return 0, ErrAmount
	}
	if neg {
		n.Neg(n)
	}
	return n.Int64(), nil
}

// Decimal parses a typed number exactly.
func Decimal(s string) (*big.Rat, error) {
	var b strings.Builder
	digits, dots := 0, 0
	for i, r := range strings.TrimSpace(s) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			digits++
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + r - '٠')
			digits++
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + r - '۰')
			digits++
		case r == '.' || r == '٫':
			b.WriteByte('.')
			dots++
		case r == ',' || r == '٬' || r == ' ' || r == '\u00a0' || r == '\u200e' || r == '\u200f' || r == '\u061c':
		case (r == '-' || r == '−') && i == 0:
			b.WriteByte('-')
		default:
			return nil, ErrAmount
		}
	}
	if digits == 0 || digits > 18 || dots > 1 {
		return nil, ErrAmount
	}
	v, ok := new(big.Rat).SetString(b.String())
	if !ok {
		return nil, ErrAmount
	}
	return v, nil
}

// ParseFloat reads a typed quantity or percentage.
func ParseFloat(s string) (float64, error) {
	r, err := Decimal(s)
	if err != nil {
		return 0, err
	}
	f, _ := r.Float64()
	return f, nil
}

// Plain renders minor units as an ungrouped decimal such as "1234.50", for
// form fields, CSV files and machine-readable payloads.
func Plain(minor int64, currency string) string {
	e := Exponent(currency)
	neg := minor < 0
	if neg {
		minor = -minor
	}
	p := Pow10(currency)
	s := big.NewInt(minor / p).String()
	if e > 0 {
		f := big.NewInt(p + minor%p).String()
		s += "." + f[1:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

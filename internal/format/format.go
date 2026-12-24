// Package format writes numbers, money and dates the way Arabic and English
// readers expect them, following the Unicode CLDR conventions.
package format

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/money"
)

// Lang is the language of a piece of text.
type Lang uint8

const (
	EN Lang = iota
	AR
)

// Locale is a language plus a choice of digits.
type Locale struct {
	Lang    Lang
	Eastern bool // ٠١٢٣ rather than 0123; applies to Arabic only
}

const (
	nbsp = "\u00a0"
	lrm  = "\u200e"
	rlm  = "\u200f"
	alm  = "\u061c"
	lri  = "\u2066" // isolates a left-to-right run
	rli  = "\u2067" // isolates a right-to-left run
	pdi  = "\u2069"
)

func (l Locale) eastern() bool { return l.Lang == AR && l.Eastern }

// Digits converts ASCII digits to the locale's digits.
func (l Locale) Digits(s string) string {
	if !l.eastern() {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return '٠' + r - '0'
		}
		return r
	}, s)
}

// Int writes a whole number without grouping.
func (l Locale) Int(n int) string { return l.Digits(strconv.Itoa(n)) }

func (l Locale) group(digits string) string {
	sep := ","
	if l.eastern() {
		sep = "٬"
	}
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	return l.Digits(b.String())
}

func (l Locale) point() string {
	if l.eastern() {
		return "٫"
	}
	return "."
}

// Amount writes minor units without a currency: 1,234.50.
func (l Locale) Amount(minor int64, currency string) string {
	s, neg := strings.CutPrefix(money.Plain(minor, currency), "-")
	whole, frac, _ := strings.Cut(s, ".")
	out := l.group(whole)
	if frac != "" {
		out += l.point() + l.Digits(frac)
	}
	if neg {
		out = l.minus() + out
	}
	return out
}

func (l Locale) minus() string {
	switch {
	case l.eastern():
		return alm + "-" // keeps the sign before the number, read right to left
	case l.Lang == AR:
		return lrm + "-"
	}
	return "-"
}

var symbolsEN = map[string]string{
	"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹", "TRY": "₺",
	"CAD": "CA$", "AUD": "A$",
}

var symbolsAR = map[string]string{
	"SAR": "ر.س.", "AED": "د.إ.", "EGP": "ج.م.", "KWD": "د.ك.", "QAR": "ر.ق.",
	"OMR": "ر.ع.", "BHD": "د.ب.", "JOD": "د.أ.", "SYP": "ل.س.", "LBP": "ل.ل.",
	"IQD": "د.ع.", "YER": "ر.ي.", "MAD": "د.م.", "TND": "د.ت.", "DZD": "د.ج.",
	"LYD": "د.ل.", "SDG": "ج.س.",
	"USD": "US$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹", "TRY": "₺",
	"CAD": "CA$", "AUD": "A$",
}

// Symbol is the short sign for a currency, or its code when it has none.
func (l Locale) Symbol(currency string) string {
	m := symbolsEN
	if l.Lang == AR {
		m = symbolsAR
	}
	if s, ok := m[currency]; ok {
		return s
	}
	return currency
}

// Money writes minor units with their currency: $1,234.50, SAR 1,234.50 or
// 1,234.50 ر.س.
func (l Locale) Money(minor int64, currency string) string {
	sym := l.Symbol(currency)
	if l.Lang == AR {
		return l.Amount(minor, currency) + nbsp + sym
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	if last := sym[len(sym)-1]; last >= 'A' && last <= 'Z' {
		sym += nbsp
	}
	return sign + sym + l.Amount(minor, currency)
}

// Quantity writes a count, with decimals only when it has them.
func (l Locale) Quantity(q float64) string {
	s := strconv.FormatFloat(math.Abs(math.Round(q*1000)/1000), 'f', -1, 64)
	whole, frac, _ := strings.Cut(s, ".")
	out := l.group(whole)
	if frac != "" {
		out += l.point() + l.Digits(frac)
	}
	if q < 0 {
		out = l.minus() + out
	}
	return out
}

// Percent writes a rate such as 15% or ١٥٪.
func (l Locale) Percent(rate float64) string {
	switch {
	case l.eastern():
		return l.Quantity(rate) + "٪" + alm
	case l.Lang == AR:
		return lrm + l.Quantity(rate) + "%" + lrm
	}
	return l.Quantity(rate) + "%"
}

var (
	monthsEN = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	monthsAR = [...]string{"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"}
	hijriEN  = [...]string{"Muharram", "Safar", "Rabi I", "Rabi II", "Jumada I", "Jumada II", "Rajab", "Shaban", "Ramadan", "Shawwal", "Dhul Qadah", "Dhul Hijjah"}
	hijriAR  = [...]string{"محرم", "صفر", "ربيع الأول", "ربيع الآخر", "جمادى الأولى", "جمادى الآخرة", "رجب", "شعبان", "رمضان", "شوال", "ذو القعدة", "ذو الحجة"}
)

// Month names a month, in full in Arabic and abbreviated in English.
func (l Locale) Month(m time.Month) string {
	if l.Lang == AR {
		return monthsAR[m-1]
	}
	return monthsEN[m-1]
}

// Date writes the calendar date of a stored timestamp: 17 Sep 2026 or
// 17 سبتمبر 2026.
func (l Locale) Date(t time.Time) string {
	y, m, d := t.UTC().Date()
	return l.join(l.Int(d), l.Month(m), l.Int(y))
}

// Right-to-left marks stop a leading number from attaching to neighbouring
// Latin text.
func (l Locale) join(d, m, y string) string {
	if l.Lang == AR {
		return rlm + d + nbsp + m + nbsp + y
	}
	return d + nbsp + m + nbsp + y
}

// Hijri converts a date to the Umm al-Qura calendar. ok is false outside the
// years the calendar has been published for.
func Hijri(t time.Time) (year, month, day int, ok bool) {
	secs := t.UTC().Unix()
	left := int(floorDiv(secs, 86400)) - uqEpoch
	if left < 0 {
		return 0, 0, 0, false
	}
	for i, bits := range uqMonths {
		for m := range 12 {
			n := 29 + int(bits>>m&1)
			if left < n {
				return uqFirstYear + i, m + 1, left + 1, true
			}
			left -= n
		}
	}
	return 0, 0, 0, false
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// HijriDate writes a date in the Hijri calendar, or "" when out of range.
func (l Locale) HijriDate(t time.Time) string {
	y, m, d, ok := Hijri(t)
	if !ok {
		return ""
	}
	if l.Lang == AR {
		return l.join(l.Int(d), hijriAR[m-1], l.Int(y)) + nbsp + "هـ"
	}
	return l.join(l.Int(d), hijriEN[m-1], l.Int(y)) + nbsp + "AH"
}

// Isolate wraps text so that it reads in its own language's direction and
// never mixes with what surrounds it.
func (l Lang) Isolate(s string) string {
	switch {
	case s == "":
		return ""
	case l == AR:
		return rli + s + pdi
	}
	return lri + s + pdi
}

// LTR isolates text that always reads left to right, such as phone numbers,
// IBANs and email addresses, wherever it is placed.
func LTR(s string) string {
	if s == "" {
		return ""
	}
	return lri + s + pdi
}

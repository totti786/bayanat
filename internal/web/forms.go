package web

import (
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
)

// form reads fields and gathers what is wrong with them.
type form struct {
	c   *req
	Err map[string]string // field to message, in the interface's language
}

func (c *req) form() *form { return &form{c, map[string]string{}} }

func (f *form) bad(field, message string, args ...any) {
	if f.Err[field] == "" {
		f.Err[field] = f.c.t(message, args...)
	}
}

func (f *form) ok() bool { return len(f.Err) == 0 }

const (
	shortText = 200
	longText  = 4000
)

func clean(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\r\n", "\n"), "")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s))
}

// line reads one line of text.
func (f *form) line(field string) string {
	v := strings.Join(strings.Fields(clean(f.c.r.FormValue(field))), " ")
	if len([]rune(v)) > shortText {
		f.bad(field, "Keep this under %s characters", f.c.Loc.Int(shortText))
	}
	return v
}

// text reads several lines.
func (f *form) text(field string) string {
	v := clean(f.c.r.FormValue(field))
	if len([]rune(v)) > longText {
		f.bad(field, "Keep this under %s characters", f.c.Loc.Int(longText))
	}
	return v
}

func (f *form) required(field, message string) string {
	v := f.line(field)
	if v == "" {
		f.bad(field, message)
	}
	return v
}

func (f *form) email(field string, needed bool) string {
	v := f.line(field)
	if v == "" && !needed {
		return ""
	}
	if a, err := mail.ParseAddress(v); err != nil || a.Address != v || !strings.Contains(v[strings.LastIndexByte(v, '@')+1:], ".") {
		f.bad(field, "Enter an email address, such as name@company.com")
	}
	return v
}

func (f *form) password(field string) string {
	v := f.c.r.FormValue(field)
	if len([]rune(v)) < minPassword {
		f.bad(field, "Use at least 8 characters")
	}
	return v
}

func (f *form) choice(field string, options []string, fallback string) string {
	if v := f.c.r.FormValue(field); slices.Contains(options, v) {
		return v
	}
	return fallback
}

func (f *form) on(field string) bool {
	v := f.c.r.FormValue(field)
	return v == "on" || v == "1" || v == "yes"
}

func (f *form) date(field string, needed bool) *time.Time {
	v := f.c.r.FormValue(field)
	if v == "" {
		if needed {
			f.bad(field, "Choose a date")
		}
		return nil
	}
	t, ok := invoice.ParseDay(v)
	if !ok {
		f.bad(field, "Choose a date")
		return nil
	}
	return &t
}

func (f *form) whole(field string, low, high, fallback int) int {
	v := f.c.r.FormValue(field)
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	n, err := money.ParseFloat(v)
	if err != nil || n != float64(int(n)) || int(n) < low || int(n) > high {
		f.bad(field, "Enter a whole number from %s to %s", f.c.Loc.Int(low), f.c.Loc.Int(high))
		return fallback
	}
	return int(n)
}

// percent reads an optional rate from 0 to 100.
func (f *form) percent(field string) *float64 { return f.percentOf(field, f.c.r.FormValue(field)) }

func (f *form) percentOf(field, v string) *float64 {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	n, err := money.ParseFloat(strings.Trim(strings.TrimSpace(v), "%٪"))
	if err != nil || n < 0 || n > 100 {
		f.bad(field, "Enter a percentage from 0 to 100")
		return nil
	}
	return &n
}

func (f *form) amount(field, currency string) int64 {
	n, err := money.Parse(f.c.r.FormValue(field), currency)
	if err != nil || n <= 0 {
		f.bad(field, "Enter an amount above zero")
		return 0
	}
	return n
}

func (f *form) currency(field, fallback string) string {
	v := strings.ToUpper(f.line(field))
	if v == "" {
		return fallback
	}
	if len(v) != 3 || strings.Trim(v, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		f.bad(field, "Use a three-letter currency code")
		return fallback
	}
	return v
}

// currencies are offered first; any other code already in use is added.
var currencies = strings.Fields("SAR AED KWD QAR BHD OMR EGP JOD IQD LBP SYP YER MAD TND DZD LYD SDG TRY USD EUR GBP CHF CAD AUD INR PKR CNY JPY SGD MYR ZAR NGN KES")

func currencyList(used ...string) []string {
	out := slices.Clone(currencies)
	for _, u := range used {
		if u != "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

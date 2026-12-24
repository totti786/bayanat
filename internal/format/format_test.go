package format

import (
	"strings"
	"testing"
	"time"
)

// visible drops the marks that steer bidirectional layout.
func visible(s string) string {
	return strings.NewReplacer(lrm, "", rlm, "", alm, "", nbsp, " ", lri, "", pdi, "").Replace(s)
}

var (
	en  = Locale{Lang: EN}
	ar  = Locale{Lang: AR}
	are = Locale{Lang: AR, Eastern: true}
)

func TestMoney(t *testing.T) {
	for _, c := range []struct {
		l    Locale
		v    int64
		cur  string
		want string
	}{
		{en, 123450, "USD", "$1,234.50"}, {en, -123450, "USD", "-$1,234.50"},
		{en, 123450, "SAR", "SAR 1,234.50"}, {en, 1234567, "KWD", "KWD 1,234.567"},
		{en, 1234567, "JPY", "¥1,234,567"}, {en, 100, "CAD", "CA$1.00"},
		{ar, 123450, "SAR", "1,234.50 ر.س."}, {ar, -5, "SAR", "-0.05 ر.س."},
		{are, 123456789, "SAR", "١٬٢٣٤٬٥٦٧٫٨٩ ر.س."}, {are, 1000, "KWD", "١٫٠٠٠ د.ك."},
	} {
		if got := visible(c.l.Money(c.v, c.cur)); got != c.want {
			t.Errorf("Money(%d %s) = %q, want %q", c.v, c.cur, got, c.want)
		}
	}
}

func TestNumbers(t *testing.T) {
	for _, c := range [][2]string{
		{en.Quantity(1), "1"}, {en.Quantity(7.33), "7.33"}, {en.Quantity(1200), "1,200"}, {en.Quantity(0.1 + 0.2), "0.3"},
		{are.Quantity(1200.5), "١٬٢٠٠٫٥"}, {en.Percent(15), "15%"}, {ar.Percent(5), "5%"}, {are.Percent(7.5), "٧٫٥٪"},
	} {
		if got := visible(c[0]); got != c[1] {
			t.Errorf("got %q, want %q", got, c[1])
		}
	}
}

func TestDates(t *testing.T) {
	d := time.Date(2026, 9, 17, 23, 59, 0, 0, time.UTC)
	for _, c := range [][2]string{
		{en.Date(d), "17 Sep 2026"}, {ar.Date(d), "17 سبتمبر 2026"}, {are.Date(d), "١٧ سبتمبر ٢٠٢٦"},
		{are.HijriDate(d), "٦ ربيع الآخر ١٤٤٨ هـ"}, {en.HijriDate(d), "6 Rabi II 1448 AH"},
	} {
		if got := visible(c[0]); got != c[1] {
			t.Errorf("got %q, want %q", got, c[1])
		}
	}
}

func TestHijri(t *testing.T) {
	// Published starts of Ramadan and Muharram in Saudi Arabia.
	for g, want := range map[string][3]int{
		"2024-03-11": {1445, 9, 1}, "2025-03-01": {1446, 9, 1}, "2026-02-18": {1447, 9, 1},
		"2023-07-19": {1445, 1, 1}, "2024-07-07": {1446, 1, 1}, "2025-06-26": {1447, 1, 1},
	} {
		d, _ := time.Parse(time.DateOnly, g)
		y, m, day, ok := Hijri(d)
		if !ok || [3]int{y, m, day} != want {
			t.Errorf("%s = %d-%d-%d %v, want %v", g, y, m, day, ok, want)
		}
	}
	if _, _, _, ok := Hijri(time.Date(1950, 1, 1, 0, 0, 0, 0, time.UTC)); ok {
		t.Error("1950 should be out of range")
	}
}

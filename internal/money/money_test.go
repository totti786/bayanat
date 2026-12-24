package money

import (
	"encoding/json"
	"os"
	"testing"
)

// The fixture holds conversions made by the original JavaScript code, whose
// results are already stored in people's databases.
func TestFromFloatMatchesStoredAmounts(t *testing.T) {
	raw, err := os.ReadFile("testdata/minor.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		C string
		V float64
		M int64
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := FromFloat(c.V, c.C); got != c.M {
			t.Errorf("FromFloat(%v, %s) = %d, want %d", c.V, c.C, got, c.M)
		}
	}
}

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in, cur string
		want    int64
	}{
		{"1234.5", "USD", 123450}, {"1,234.505", "USD", 123451}, {"١٬٢٣٤٫٥٠", "SAR", 123450},
		{"12.3456", "KWD", 12346}, {"99.5", "JPY", 100}, {"-3.25", "USD", -325}, {"0.005", "USD", 1},
		{" 7 ", "USD", 700}, {"۱۲", "USD", 1200},
	} {
		if got, err := Parse(c.in, c.cur); err != nil || got != c.want {
			t.Errorf("Parse(%q, %s) = %d, %v; want %d", c.in, c.cur, got, err, c.want)
		}
	}
	for _, bad := range []string{"", ".", "abc", "1.2.3", "1e9", "99999999999999999", "5-3", "NaN"} {
		if v, err := Parse(bad, "USD"); err == nil {
			t.Errorf("Parse(%q) = %d, want an error", bad, v)
		}
	}
}

func TestPlain(t *testing.T) {
	for _, c := range []struct {
		m    int64
		cur  string
		want string
	}{{123450, "USD", "1234.50"}, {-5, "USD", "-0.05"}, {12345, "KWD", "12.345"}, {700, "JPY", "700"}} {
		if got := Plain(c.m, c.cur); got != c.want {
			t.Errorf("Plain(%d, %s) = %q, want %q", c.m, c.cur, got, c.want)
		}
	}
}

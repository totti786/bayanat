package typeset

import (
	"bufio"
	"compress/gzip"
	"os"
	"strconv"
	"strings"
	"testing"

	ucd "golang.org/x/text/unicode/bidi"
)

// TestBidiConformance runs the Unicode BidiCharacterTest suite, checking both
// resolved levels and visual order.
func TestBidiConformance(t *testing.T) {
	f, err := os.Open("testdata/BidiCharacterTest.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(z)
	n, bad := 0, 0
	for line := 1; sc.Scan(); line++ {
		s := strings.TrimSpace(sc.Text())
		if s == "" || s[0] == '#' {
			continue
		}
		p := strings.Split(s, ";")
		var text []rune
		for _, h := range strings.Fields(p[0]) {
			v, _ := strconv.ParseUint(h, 16, 32)
			text = append(text, rune(v))
		}
		dir := map[string]Dir{"0": LTR, "1": RTL, "2": Auto}[p[1]]
		lv, base := levels(text, dir)
		resetTrailing(text, lv, base)
		ok := strconv.Itoa(int(base)) == p[2]
		var kept []uint8
		var idx []int
		for i, want := range strings.Fields(p[3]) {
			if want == "x" {
				continue
			}
			ok = ok && strconv.Itoa(int(lv[i])) == want
			kept, idx = append(kept, lv[i]), append(idx, i)
		}
		var got []string
		for _, v := range visualOrder(kept) {
			got = append(got, strconv.Itoa(idx[v]))
		}
		ok = ok && strings.Join(got, " ") == strings.Join(strings.Fields(p[4]), " ")
		n++
		if !ok {
			if bad++; bad <= 5 {
				t.Errorf("line %d: %s\n got levels %v base %d order %v", line, s, lv, base, got)
			}
		}
	}
	if n < 90000 {
		t.Fatalf("only %d cases ran", n)
	}
	t.Logf("%d cases, %d failures", n, bad)
}

// resetTrailing applies rule L1, treating the text as one line.
func resetTrailing(text []rune, lv []uint8, base uint8) {
	reset := true
	for i := len(text) - 1; i >= 0; i-- {
		switch c := classOf(text[i]); {
		case c == ucd.S || c == ucd.B:
			lv[i], reset = base, true
		case c == ucd.WS || isIsolateInitiator(c) || c == ucd.PDI || removedByX9(c):
			if reset {
				lv[i] = base
			}
		default:
			reset = false
		}
	}
}

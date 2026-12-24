package typeset

import (
	"slices"
	"sort"

	ucd "golang.org/x/text/unicode/bidi"
)

// Dir is a paragraph's base direction.
type Dir uint8

const (
	LTR  Dir = iota
	RTL      // right-to-left base direction
	Auto     // first strong character decides (UAX #9 rules P2 and P3)
)

const maxDepth = 125

func classOf(r rune) ucd.Class {
	p, _ := ucd.LookupRune(r)
	return p.Class()
}

func isIsolateInitiator(c ucd.Class) bool { return c == ucd.LRI || c == ucd.RLI || c == ucd.FSI }

// removedByX9 reports classes that rule X9 takes out of the algorithm.
func removedByX9(c ucd.Class) bool {
	switch c {
	case ucd.LRE, ucd.RLE, ucd.LRO, ucd.RLO, ucd.PDF, ucd.BN:
		return true
	}
	return false
}

// matchPDIs pairs isolate initiators with their PDI (BD9). Unmatched
// initiators map to len(classes).
func matchPDIs(classes []ucd.Class) map[int]int {
	match := map[int]int{}
	var stack []int
	for i, c := range classes {
		if isIsolateInitiator(c) {
			stack = append(stack, i)
			match[i] = len(classes)
		} else if c == ucd.PDI && len(stack) > 0 {
			match[stack[len(stack)-1]] = i
			stack = stack[:len(stack)-1]
		}
	}
	return match
}

// firstStrong applies P2/P3 to classes[from:to].
func firstStrong(classes []ucd.Class, match map[int]int, from, to int, def uint8) uint8 {
	for i := from; i < to; i++ {
		switch c := classes[i]; {
		case c == ucd.L:
			return 0
		case c == ucd.R || c == ucd.AL:
			return 1
		case isIsolateInitiator(c):
			i = match[i]
		}
	}
	return def
}

// levels resolves the embedding level of every rune of one paragraph (UAX #9
// rules P2 to I2). Trailing whitespace (L1) is the line breaker's concern.
// It also returns the paragraph level.
func levels(text []rune, dir Dir) (lv []uint8, base uint8) {
	n := len(text)
	orig := make([]ucd.Class, n)
	simple := true
	for i, r := range text {
		orig[i] = classOf(r)
		switch orig[i] {
		case ucd.L, ucd.EN, ucd.ES, ucd.ET, ucd.CS, ucd.WS, ucd.ON, ucd.NSM:
		default:
			simple = false
		}
	}
	lv = make([]uint8, n)
	if simple && dir != RTL {
		return lv, 0
	}
	match := matchPDIs(orig)
	switch dir {
	case RTL:
		base = 1
	case Auto:
		base = firstStrong(orig, match, 0, n, 0)
	}

	cls := slices.Clone(orig)
	explicitLevels(orig, cls, lv, match, base)
	explicit := slices.Clone(lv) // neighbours are compared before I1/I2
	for _, seq := range isolatingRuns(orig, explicit, match) {
		resolveSequence(text, orig, cls, explicit, lv, match, seq, base)
	}
	// Characters removed by X9 take the level of what precedes them.
	for i := range lv {
		if removedByX9(orig[i]) {
			if i == 0 {
				lv[i] = base
			} else {
				lv[i] = lv[i-1]
			}
		}
	}
	return lv, base
}

// explicitLevels applies rules X1 to X8.
func explicitLevels(orig, cls []ucd.Class, lv []uint8, match map[int]int, base uint8) {
	type entry struct {
		level    uint8
		override ucd.Class // L, R, or ON for neutral
		isolate  bool
	}
	stack := []entry{{base, ucd.ON, false}}
	overflowIso, overflowEmb, validIso := 0, 0, 0
	nextLevel := func(rtl bool) int {
		l := int(stack[len(stack)-1].level)
		if rtl {
			return (l + 1) | 1
		}
		return (l + 2) &^ 1
	}
	for i, c := range orig {
		top := stack[len(stack)-1]
		switch {
		case c == ucd.RLE || c == ucd.LRE || c == ucd.RLO || c == ucd.LRO:
			lv[i] = top.level
			if l := nextLevel(c == ucd.RLE || c == ucd.RLO); l <= maxDepth && overflowIso == 0 && overflowEmb == 0 {
				o := ucd.ON
				if c == ucd.RLO {
					o = ucd.R
				} else if c == ucd.LRO {
					o = ucd.L
				}
				stack = append(stack, entry{uint8(l), o, false})
			} else if overflowIso == 0 {
				overflowEmb++
			}
		case isIsolateInitiator(c):
			lv[i] = top.level
			if top.override != ucd.ON {
				cls[i] = top.override
			}
			rtl := c == ucd.RLI
			if c == ucd.FSI {
				rtl = firstStrong(orig, match, i+1, match[i], 0) == 1
			}
			if l := nextLevel(rtl); l <= maxDepth && overflowIso == 0 && overflowEmb == 0 {
				validIso++
				stack = append(stack, entry{uint8(l), ucd.ON, true})
			} else {
				overflowIso++
			}
		case c == ucd.PDI:
			if overflowIso > 0 {
				overflowIso--
			} else if validIso > 0 {
				overflowEmb = 0
				for !stack[len(stack)-1].isolate {
					stack = stack[:len(stack)-1]
				}
				stack = stack[:len(stack)-1]
				validIso--
			}
			top = stack[len(stack)-1]
			lv[i] = top.level
			if top.override != ucd.ON {
				cls[i] = top.override
			}
		case c == ucd.PDF:
			lv[i] = top.level
			if overflowIso > 0 {
			} else if overflowEmb > 0 {
				overflowEmb--
			} else if !top.isolate && len(stack) >= 2 {
				stack = stack[:len(stack)-1]
			}
		case c == ucd.B:
			lv[i] = base
		default:
			lv[i] = top.level
			if top.override != ucd.ON && c != ucd.BN {
				cls[i] = top.override
			}
		}
	}
}

// isolatingRuns computes the isolating run sequences (X10, BD13) as lists of
// character indexes, with X9 characters already dropped.
func isolatingRuns(orig []ucd.Class, lv []uint8, match map[int]int) [][]int {
	var runs [][]int
	runOf := make([]int, len(orig))
	last := -1
	for i := range orig {
		if removedByX9(orig[i]) {
			continue
		}
		if last < 0 || lv[last] != lv[i] {
			runs = append(runs, nil)
		}
		runs[len(runs)-1] = append(runs[len(runs)-1], i)
		runOf[i] = len(runs) - 1
		last = i
	}
	matched := map[int]bool{} // PDIs that close an isolate
	for _, p := range match {
		matched[p] = true
	}
	var seqs [][]int
	for _, run := range runs {
		if orig[run[0]] == ucd.PDI && matched[run[0]] {
			continue // continues an earlier sequence
		}
		seq := slices.Clone(run)
		for {
			end := seq[len(seq)-1]
			if !isIsolateInitiator(orig[end]) || match[end] >= len(orig) {
				break
			}
			seq = append(seq, runs[runOf[match[end]]]...)
		}
		seqs = append(seqs, seq)
	}
	return seqs
}

func strongDir(c ucd.Class) (ucd.Class, bool) {
	switch c {
	case ucd.L:
		return ucd.L, true
	case ucd.R, ucd.AL, ucd.EN, ucd.AN:
		return ucd.R, true
	}
	return ucd.ON, false
}

func levelDir(l uint8) ucd.Class {
	if l&1 == 1 {
		return ucd.R
	}
	return ucd.L
}

// resolveSequence applies W1 to W7, N0 to N2 and I1/I2 to one isolating run
// sequence.
func resolveSequence(text []rune, orig, cls []ucd.Class, explicit, lv []uint8, match map[int]int, seq []int, base uint8) {
	level := explicit[seq[0]]
	// X10: directions just outside the sequence.
	prev, next := base, base
	for i := seq[0] - 1; i >= 0; i-- {
		if !removedByX9(orig[i]) {
			prev = explicit[i]
			break
		}
	}
	end := seq[len(seq)-1]
	if !(isIsolateInitiator(orig[end]) && match[end] >= len(orig)) {
		for i := end + 1; i < len(orig); i++ {
			if !removedByX9(orig[i]) {
				next = explicit[i]
				break
			}
		}
	}
	sos, eos := levelDir(max(level, prev)), levelDir(max(level, next))

	t := make([]ucd.Class, len(seq))
	for k, i := range seq {
		t[k] = cls[i]
	}
	// W1
	p := sos
	for k, c := range t {
		if c == ucd.NSM {
			t[k] = p
			if isIsolateInitiator(p) || p == ucd.PDI {
				t[k] = ucd.ON
			}
		}
		p = t[k]
	}
	// W2, W3
	strong := sos
	for k, c := range t {
		switch c {
		case ucd.L, ucd.R:
			strong = c
		case ucd.AL:
			strong, t[k] = c, ucd.R
		case ucd.EN:
			if strong == ucd.AL {
				t[k] = ucd.AN
			}
		}
	}
	// W4
	for k := 1; k+1 < len(t); k++ {
		if a, b := t[k-1], t[k+1]; a == b {
			if (t[k] == ucd.ES || t[k] == ucd.CS) && a == ucd.EN || t[k] == ucd.CS && a == ucd.AN {
				t[k] = a
			}
		}
	}
	// W5
	for k := 0; k < len(t); k++ {
		if t[k] != ucd.ET {
			continue
		}
		j := k
		for j < len(t) && t[j] == ucd.ET {
			j++
		}
		if (k > 0 && t[k-1] == ucd.EN) || (j < len(t) && t[j] == ucd.EN) {
			for ; k < j; k++ {
				t[k] = ucd.EN
			}
		}
		k = j - 1
	}
	// W6, W7
	strong = sos
	for k, c := range t {
		switch c {
		case ucd.ES, ucd.ET, ucd.CS:
			t[k] = ucd.ON
		case ucd.L, ucd.R:
			strong = c
		case ucd.EN:
			if strong == ucd.L {
				t[k] = ucd.L
			}
		}
	}
	resolveBrackets(text, orig, t, seq, level, sos)
	// N1, N2
	for k := 0; k < len(t); k++ {
		if _, ok := strongDir(t[k]); ok {
			continue
		}
		j := k
		for j < len(t) {
			if _, ok := strongDir(t[j]); ok {
				break
			}
			j++
		}
		before, after := sos, eos
		if k > 0 {
			before, _ = strongDir(t[k-1])
		}
		if j < len(t) {
			after, _ = strongDir(t[j])
		}
		d := levelDir(level)
		if before == after {
			d = before
		}
		for ; k < j; k++ {
			t[k] = d
		}
		k = j - 1
	}
	// I1, I2
	for k, i := range seq {
		switch {
		case level&1 == 0 && t[k] == ucd.R:
			lv[i] = level + 1
		case level&1 == 0 && (t[k] == ucd.AN || t[k] == ucd.EN):
			lv[i] = level + 2
		case level&1 == 1 && (t[k] == ucd.L || t[k] == ucd.EN || t[k] == ucd.AN):
			lv[i] = level + 1
		}
	}
}

// canonicalBracket folds the two canonically equivalent bracket pairs (BD16).
func canonicalBracket(r rune) rune {
	switch r {
	case 0x2329:
		return 0x3008
	case 0x232A:
		return 0x3009
	}
	return r
}

// resolveBrackets applies rule N0.
func resolveBrackets(text []rune, orig, t []ucd.Class, seq []int, level uint8, sos ucd.Class) {
	type open struct {
		closing rune
		k       int
	}
	var stack []open
	var pairs [][2]int
scan:
	for k, i := range seq {
		if t[k] != ucd.ON {
			continue
		}
		r := canonicalBracket(text[i])
		if c, ok := bracketPairs[r]; ok {
			if len(stack) == 63 {
				break scan
			}
			stack = append(stack, open{canonicalBracket(c), k})
			continue
		}
		for s := len(stack) - 1; s >= 0; s-- {
			if stack[s].closing == r {
				pairs = append(pairs, [2]int{stack[s].k, k})
				stack = stack[:s]
				break
			}
		}
	}
	sort.Slice(pairs, func(a, b int) bool { return pairs[a][0] < pairs[b][0] })
	embed := levelDir(level)
	for _, p := range pairs {
		foundEmbed, foundOther := false, false
		for k := p[0] + 1; k < p[1]; k++ {
			if d, ok := strongDir(t[k]); ok {
				if d == embed {
					foundEmbed = true
					break
				}
				foundOther = true
			}
		}
		var d ucd.Class
		switch {
		case foundEmbed:
			d = embed
		case foundOther:
			ctx := sos
			for k := p[0] - 1; k >= 0; k-- {
				if s, ok := strongDir(t[k]); ok {
					ctx = s
					break
				}
			}
			d = embed
			if ctx != embed {
				d = ctx
			}
		default:
			continue
		}
		for _, k := range p {
			t[k] = d
			for j := k + 1; j < len(t) && orig[seq[j]] == ucd.NSM; j++ {
				t[j] = d
			}
		}
	}
}

// visualOrder reorders segments left to right (rule L2) given their levels.
func visualOrder(lv []uint8) []int {
	order := make([]int, len(lv))
	hi, lowOdd := uint8(0), uint8(255)
	for i, l := range lv {
		order[i] = i
		hi = max(hi, l)
		if l&1 == 1 {
			lowOdd = min(lowOdd, l)
		}
	}
	for l := hi; l >= lowOdd && l > 0; l-- {
		for i := 0; i < len(order); {
			if lv[order[i]] < l {
				i++
				continue
			}
			j := i
			for j < len(order) && lv[order[j]] >= l {
				j++
			}
			slices.Reverse(order[i:j])
			i = j
		}
	}
	return order
}

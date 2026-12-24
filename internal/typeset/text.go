package typeset

import (
	"strings"
	"unicode"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
	ucd "golang.org/x/text/unicode/bidi"
)

// Color is an opaque sRGB colour. Documents use no transparency: tints are
// mixed up front, which keeps PDFs simple and safe to print.
type Color struct{ R, G, B uint8 }

// RGB builds a Color.
func RGB(r, g, b uint8) Color { return Color{r, g, b} }

// Style describes how a span of text is set.
type Style struct {
	Family  *Family
	Size    float64 // points
	Weight  int
	Leading float64 // line height in ems; 0 means 1.35
	Color   Color
	Track   float64 // letter spacing in ems. Never applied to Arabic, whose letters join.
	Upper   bool    // uppercase, where the script has case
	Tabular bool    // fixed-width figures
}

// Span is a run of text in one style.
type Span struct {
	Text  string
	Style Style
}

// Glyph is one positioned glyph. X and Y are offsets from the run origin with
// y growing down.
type Glyph struct {
	ID   uint16
	X, Y float64
	Adv  float64
	Text string // source characters, on the first glyph of each cluster
}

// Run is a sequence of glyphs sharing a font, size and colour, left to right.
type Run struct {
	Font   *Font
	Size   float64
	Color  Color
	X      float64 // from the line's left edge
	Width  float64
	RTL    bool
	Text   string // logical source text
	Glyphs []Glyph
}

// Line is one visual line.
type Line struct {
	Runs     []Run
	Width    float64
	Height   float64
	Baseline float64 // from the top of the line
}

// Block is a laid out text block.
type Block struct {
	Lines  []Line
	Width  float64 // widest line
	Height float64
	RTL    bool // base direction of the first paragraph
}

type shapeKey struct {
	font    *Font
	text    string
	rtl     bool
	tabular bool
	arabic  bool
	pre     rune
	post    rune
}

type shaped struct {
	glyphs []shapedGlyph
	adv    float64
}

// shapedGlyph is in font units.
type shapedGlyph struct {
	id         uint16
	adv        float64
	xoff, yoff float64
	cluster    int // rune offset within the shaped text
	runes      int
	first      bool
}

// Engine lays out text. It caches shaping results and is not safe for
// concurrent use; each document render owns one.
type Engine struct {
	hb    shaping.HarfbuzzShaper
	faces map[*Font]*font.Face
	cache map[shapeKey]*shaped
}

// NewEngine returns an empty engine.
func NewEngine() *Engine {
	return &Engine{faces: map[*Font]*font.Face{}, cache: map[shapeKey]*shaped{}}
}

func (e *Engine) face(f *Font) *font.Face {
	if fc, ok := e.faces[f]; ok {
		return fc
	}
	fc := font.NewFace(f.ft)
	e.faces[f] = fc
	return fc
}

func (e *Engine) has(f *Font, r rune) bool {
	_, ok := e.face(f).NominalGlyph(r)
	return ok
}

// IsArabic reports whether r belongs to an Arabic block (letters, marks,
// Arabic-Indic digits and punctuation).
func IsArabic(r rune) bool {
	return r >= 0x0600 && r <= 0x06FF || r >= 0x0750 && r <= 0x077F ||
		r >= 0x08A0 && r <= 0x08FF || r >= 0xFB50 && r <= 0xFDFF || r >= 0xFE70 && r <= 0xFEFE
}

// HasArabic reports whether s contains any Arabic character.
func HasArabic(s string) bool { return strings.ContainsFunc(s, IsArabic) }

// invisible characters steer the algorithms but must never draw.
func invisible(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2060 && r <= 0x2069, r == 0x061C, r == 0xFEFF, r == 0x00AD:
		return true
	}
	return unicode.IsControl(r)
}

var (
	tnum       = []shaping.FontFeature{{Tag: ot.MustNewTag("tnum"), Value: 1}, {Tag: ot.MustNewTag("lnum"), Value: 1}}
	langArabic = language.NewLanguage("ar")
	langEn     = language.NewLanguage("en")
)

func (e *Engine) shape(f *Font, text []rune, from, to int, rtl, tabular bool) *shaped {
	k := shapeKey{font: f, text: string(text[from:to]), rtl: rtl, tabular: tabular}
	arabic := false
	for _, r := range text[from:to] {
		if IsArabic(r) {
			arabic = true
			break
		}
	}
	k.arabic = arabic
	if arabic { // joining context can cross a span boundary
		if from > 0 {
			k.pre = text[from-1]
		}
		if to < len(text) {
			k.post = text[to]
		}
	}
	if s, ok := e.cache[k]; ok {
		return s
	}
	in := shaping.Input{
		Text: text, RunStart: from, RunEnd: to, Direction: di.DirectionLTR,
		Face: e.face(f), Size: fixed.I(int(f.UPEM)), Script: language.Latin, Language: langEn,
	}
	if rtl {
		in.Direction = di.DirectionRTL
	}
	if arabic {
		in.Script, in.Language = language.Arabic, langArabic
	} else {
		for _, r := range text[from:to] {
			if s := language.LookupScript(r); s != language.Common && s != language.Inherited {
				in.Script = s
				break
			}
		}
	}
	if tabular {
		in.FontFeatures = tnum
	}
	out := e.hb.Shape(in)
	s := &shaped{glyphs: make([]shapedGlyph, 0, len(out.Glyphs))}
	fl := func(v fixed.Int26_6) float64 { return float64(v) / 64 }
	prev := -1
	for _, g := range out.Glyphs {
		c := g.TextIndex() - from
		sg := shapedGlyph{id: uint16(g.GlyphID), adv: fl(g.Advance), xoff: fl(g.XOffset), yoff: fl(g.YOffset), cluster: c, runes: g.RunesCount(), first: c != prev}
		prev = c
		if hidden := text[from+c : from+c+sg.runes]; len(hidden) > 0 && allInvisible(hidden) {
			sg.adv, sg.id = 0, 0xFFFF // dropped when positioned
		}
		s.adv += sg.adv
		s.glyphs = append(s.glyphs, sg)
	}
	if len(e.cache) > 1<<15 {
		clear(e.cache)
	}
	e.cache[k] = s
	return s
}

func allInvisible(rs []rune) bool {
	for _, r := range rs {
		if !invisible(r) {
			return false
		}
	}
	return true
}

// item is a maximal range with one level, span and font.
type item struct {
	from, to int
	level    uint8
	span     int
	font     *Font
	size     float64
	arabic   bool // set in the Arabic face: no tracking
}

// fallbacks are tried in order when neither face of the family has a glyph.
func fallbacks(weight int) []*Font {
	return []*Font{nearest("plex", weight), nearest("sans-ar", weight), nearest("naskh-ar", weight)}
}

// itemize picks a font for every character and splits the text into runs.
func (e *Engine) itemize(text []rune, spanOf []int, spans []Span, lv []uint8) []item {
	type choice struct {
		f      *Font
		arabic bool
	}
	pick := make([]choice, len(text))
	kind := make([]int8, len(text)) // 1 Latin-ish, 2 Arabic, 0 neutral
	for i, r := range text {
		switch {
		case IsArabic(r):
			kind[i] = 2
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			kind[i] = 1
		}
	}
	for i, r := range text {
		k := kind[i]
		if k == 0 {
			_, isOpen := bracketPairs[r]
			if !isOpen && !isClosingBracket(r) {
				// Punctuation follows its neighbours within the same level.
				for j := i - 1; j >= 0 && lv[j] == lv[i] && k == 0; j-- {
					k = kind[j]
				}
				for j := i + 1; j < len(text) && lv[j] == lv[i] && k == 0; j++ {
					k = kind[j]
				}
			}
			if k == 0 {
				k = 1 + int8(lv[i]&1)
			}
		}
		st := spans[spanOf[i]].Style
		lat, ar := st.Family.LatinFont(st.Weight), st.Family.ArabicFont(st.Weight)
		c := choice{lat, false}
		other := choice{ar, true}
		if k == 2 {
			c, other = other, c
		}
		if !invisible(r) && !e.has(c.f, r) {
			if unicode.Is(unicode.Mn, r) && i > 0 {
				c = pick[i-1]
			} else if e.has(other.f, r) {
				c = other
			} else {
				for _, f := range fallbacks(st.Weight) {
					if e.has(f, r) {
						c = choice{f, IsArabic(r)}
						break
					}
				}
			}
		} else if invisible(r) && i > 0 && lv[i-1] == lv[i] {
			c = pick[i-1]
		}
		pick[i] = c
	}
	var out []item
	for i := range text {
		if n := len(out); n > 0 {
			l := &out[n-1]
			if l.level == lv[i] && l.span == spanOf[i] && l.font == pick[i].f && l.arabic == pick[i].arabic {
				l.to = i + 1
				continue
			}
		}
		st := spans[spanOf[i]].Style
		size := st.Size
		if pick[i].arabic {
			size *= st.Family.ArScale
		}
		out = append(out, item{i, i + 1, lv[i], spanOf[i], pick[i].f, size, pick[i].arabic})
	}
	return out
}

func isClosingBracket(r rune) bool {
	p, _ := ucd.LookupRune(r)
	return p.IsBracket() && !p.IsOpeningBracket()
}

// Width measures a single unwrapped line.
func (e *Engine) Width(s string, st Style) float64 {
	return e.Layout([]Span{{s, st}}, Auto, 0).Width
}

// Text lays out a string in one style. See Layout.
func (e *Engine) Text(s string, st Style, dir Dir, width float64) *Block {
	return e.Layout([]Span{{s, st}}, dir, width)
}

// Layout sets spans as paragraphs (split at newlines) wrapped to width points.
// A width of 0 or less disables wrapping.
func (e *Engine) Layout(spans []Span, dir Dir, width float64) *Block {
	b := &Block{}
	var text []rune
	var spanOf []int
	first := true
	flush := func(st Style) {
		e.paragraph(b, text, spanOf, spans, dir, width, st, first)
		text, spanOf, first = text[:0], spanOf[:0], false
	}
	for si, sp := range spans {
		s := sp.Text
		if sp.Style.Upper {
			s = strings.ToUpper(s)
		}
		for _, r := range s {
			switch r {
			case '\r':
			case '\n', '\u2029':
				flush(sp.Style)
			case '\t':
				text, spanOf = append(text, ' '), append(spanOf, si)
			default:
				text, spanOf = append(text, r), append(spanOf, si)
			}
		}
	}
	if len(spans) > 0 {
		flush(spans[len(spans)-1].Style)
	}
	return b
}

func leading(st Style, arabic bool) float64 {
	l := st.Leading
	if l == 0 {
		l = 1.35
	}
	if arabic && l > 1.15 {
		l = max(l, st.Family.ArLeading)
	}
	return l
}

func (e *Engine) paragraph(b *Block, text []rune, spanOf []int, spans []Span, dir Dir, width float64, st Style, first bool) {
	if len(text) == 0 {
		h := st.Size * leading(st, false)
		b.Lines = append(b.Lines, Line{Height: h, Baseline: h * 0.7})
		b.Height += h
		if first {
			b.RTL = dir == RTL
		}
		return
	}
	lv, base := levels(text, dir)
	if first {
		b.RTL = base == 1
	}
	items := e.itemize(text, spanOf, spans, lv)

	// Advance of every cluster, attributed to its first rune.
	adv := make([]float64, len(text))
	start := make([]bool, len(text)+1) // cluster starts: legal emergency breaks
	start[len(text)] = true
	for _, it := range items {
		s := e.shape(it.font, text, it.from, it.to, it.level&1 == 1, spans[it.span].Style.Tabular)
		k := it.size / it.font.UPEM
		for _, g := range s.glyphs {
			adv[it.from+g.cluster] += g.adv * k
			if g.first {
				start[it.from+g.cluster] = true
				if !it.arabic && g.id != 0xFFFF {
					adv[it.from+g.cluster] += spans[it.span].Style.Track * it.size
				}
			}
		}
	}

	breaks := lineBreaks(text)
	for from := 0; from < len(text); {
		to := e.fit(text, adv, breaks, start, from, width)
		end := to
		for end > from && isSpace(text[end-1]) {
			end--
		}
		ln := e.line(text, items, spans, from, end)
		b.Lines = append(b.Lines, ln)
		b.Width = max(b.Width, ln.Width)
		b.Height += ln.Height
		for to < len(text) && isSpace(text[to]) && width > 0 {
			to++
		}
		from = to
	}
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\u3000' || r >= 0x2000 && r <= 0x200A && r != 0x2007
}

// lineBreaks returns the set of positions where a line may end (UAX #14).
func lineBreaks(text []rune) []bool {
	ok := make([]bool, len(text)+1)
	var sg segmenter.Segmenter
	sg.Init(text)
	for it := sg.LineIterator(); it.Next(); {
		l := it.Line()
		ok[l.Offset+len(l.Text)] = true
	}
	ok[len(text)] = true
	return ok
}

// fit returns the end of the longest line starting at from.
func (e *Engine) fit(text []rune, adv []float64, breaks, start []bool, from int, width float64) int {
	if width <= 0 {
		return len(text)
	}
	const slack = 0.01
	w, inkW := 0.0, 0.0
	best, cut := -1, -1
	for i := from; i < len(text); i++ {
		w += adv[i]
		if !isSpace(text[i]) {
			inkW = w
		}
		if inkW > width+slack {
			switch {
			case best > from:
				return best
			case cut > from:
				return cut // a word wider than the column
			}
		} else {
			if start[i+1] {
				cut = i + 1
			}
			if breaks[i+1] {
				best = i + 1
			}
		}
	}
	return len(text)
}

// line shapes text[from:to] and arranges it visually.
func (e *Engine) line(text []rune, items []item, spans []Span, from, to int) Line {
	var ln Line
	var part []item
	for _, it := range items {
		it.from, it.to = max(it.from, from), min(it.to, to)
		if it.from < it.to {
			part = append(part, it)
		}
	}
	lv := make([]uint8, len(part))
	for i, it := range part {
		lv[i] = it.level
	}
	var size, cap_ float64
	x := 0.0
	for _, vi := range visualOrder(lv) {
		it := part[vi]
		st := spans[it.span].Style
		s := e.shape(it.font, text, it.from, it.to, it.level&1 == 1, st.Tabular)
		k := it.size / it.font.UPEM
		run := Run{Font: it.font, Size: it.size, Color: st.Color, X: x, RTL: it.level&1 == 1, Text: string(text[it.from:it.to])}
		pen, lastTrack := 0.0, 0.0
		for gi, g := range s.glyphs {
			if g.id == 0xFFFF {
				continue
			}
			a := g.adv * k
			lastCluster := gi+1 == len(s.glyphs) || s.glyphs[gi+1].first
			if !it.arabic && lastCluster && st.Track != 0 {
				a += st.Track * it.size
				lastTrack = st.Track * it.size
			}
			gl := Glyph{ID: g.id, X: pen + g.xoff*k, Y: -g.yoff * k, Adv: a}
			if g.first {
				gl.Text = string(text[it.from+g.cluster : it.from+g.cluster+g.runes])
			}
			run.Glyphs = append(run.Glyphs, gl)
			pen += a
		}
		run.Width = pen
		x += pen
		if vi == len(part)-1 || x > 0 {
			ln.Width = x - lastTrack
		}
		ln.Runs = append(ln.Runs, run)
		arabic := it.arabic && HasArabic(run.Text)
		ln.Height = max(ln.Height, st.Size*leading(st, arabic))
		if st.Size > size {
			size, cap_ = st.Size, st.Family.LatinFont(st.Weight).Cap
		}
	}
	// Centre capitals in the line box so Latin and Arabic share a baseline.
	ln.Baseline = (ln.Height + cap_*size) / 2
	return ln
}

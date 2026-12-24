// Package typeset turns mixed Arabic/Latin text into positioned glyphs.
//
// It implements the parts of a browser's text stack that invoices need:
// the Unicode bidirectional algorithm, script itemisation with font fallback,
// OpenType shaping (HarfBuzz, via go-text) and line breaking (UAX #14).
package typeset

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

//go:embed fonts/*.ttf
var fontFS embed.FS

// Font is one embedded static face.
type Font struct {
	Key    string // e.g. "sans-ar-600"
	Data   []byte
	UPEM   float64
	Ascent float64 // em fractions, for the PDF font descriptor
	Desc   float64
	Cap    float64 // cap height, em fraction
	ft     *font.Font

	mu       sync.Mutex
	outlines map[uint16][]ot.Segment
}

// PSName is the PostScript name of the embedded face.
func (f *Font) PSName() string {
	var b strings.Builder
	b.WriteString("Bayanat")
	for _, p := range strings.Split(f.Key, "-") {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

var (
	registry = map[string]*lazyFont{}
	weights  = map[string][]int{} // stem -> available weights, ascending
)

type lazyFont struct {
	once sync.Once
	f    *Font
}

func init() {
	entries, err := fs.ReadDir(fontFS, "fonts")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		key := strings.TrimSuffix(e.Name(), ".ttf")
		registry[key] = &lazyFont{}
		i := strings.LastIndexByte(key, '-')
		w, err := strconv.Atoi(key[i+1:])
		if err != nil {
			panic("typeset: bad font file name " + key)
		}
		weights[key[:i]] = append(weights[key[:i]], w)
	}
	for _, ws := range weights {
		sort.Ints(ws)
	}
}

// Load returns an embedded face, parsing it on first use.
func Load(key string) *Font {
	l, ok := registry[key]
	if !ok {
		panic("typeset: unknown font " + key)
	}
	l.once.Do(func() {
		data, err := fontFS.ReadFile("fonts/" + key + ".ttf")
		if err != nil {
			panic(err)
		}
		face, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			panic(fmt.Errorf("typeset: parse %s: %w", key, err))
		}
		f := &Font{Key: key, Data: data, ft: face.Font, UPEM: float64(face.Upem()), outlines: map[uint16][]ot.Segment{}}
		if ext, ok := face.FontHExtents(); ok {
			f.Ascent, f.Desc = float64(ext.Ascender)/f.UPEM, float64(ext.Descender)/f.UPEM
		}
		f.Cap = 0.7
		if g, ok := face.NominalGlyph('H'); ok {
			if e, ok := face.GlyphExtents(g); ok && e.YBearing > 0 {
				f.Cap = float64(e.YBearing) / f.UPEM
			}
		}
		l.f = f
	})
	return l.f
}

// Outline returns a glyph's contours in font units (y up).
func (f *Font) Outline(gid uint16) []ot.Segment {
	f.mu.Lock()
	defer f.mu.Unlock()
	if o, ok := f.outlines[gid]; ok {
		return o
	}
	var segs []ot.Segment
	if o, ok := font.NewFace(f.ft).GlyphDataOutline(font.GID(gid)); ok {
		segs = o.Segments
	}
	f.outlines[gid] = segs
	return segs
}

// Family pairs a Latin and an Arabic design that are drawn to sit together.
type Family struct {
	Latin, Arabic string  // font key stems
	ArScale       float64 // optical size correction applied to Arabic glyphs
	ArLeading     float64 // minimum line height (em) when a line carries Arabic
}

func nearest(stem string, weight int) *Font {
	ws := weights[stem]
	if len(ws) == 0 {
		panic("typeset: unknown family " + stem)
	}
	best := ws[0]
	for _, w := range ws {
		d, b := math.Abs(float64(w-weight)), math.Abs(float64(best-weight))
		if d < b || (d == b && w > best) {
			best = w
		}
	}
	return Load(stem + "-" + strconv.Itoa(best))
}

// LatinFont and ArabicFont resolve the closest available weight.
func (f *Family) LatinFont(weight int) *Font  { return nearest(f.Latin, weight) }
func (f *Family) ArabicFont(weight int) *Font { return nearest(f.Arabic, weight) }

// The type pairings used by the document styles.
var (
	Sans       = &Family{"sans", "sans-ar", 1.04, 1.5}
	Plex       = &Family{"plex", "sans-ar", 1.04, 1.5}
	Mono       = &Family{"mono", "sans-ar", 1.06, 1.5}
	Cairo      = &Family{"plex", "cairo-ar", 1.12, 1.5}
	Serif      = &Family{"serif", "naskh-ar", 1.22, 1.6}
	Garamond   = &Family{"garamond", "ruqaa-ar", 1.0, 1.5}
	Fraunces   = &Family{"fraunces", "markazi-ar", 1.28, 1.35}
	Readex     = &Family{"readex", "readex-ar", 1.06, 1.5}
	Alexandria = &Family{"alexandria", "alexandria-ar", 1.02, 1.5}
)

// Families lists every pairing, for tests.
var Families = map[string]*Family{
	"sans": Sans, "plex": Plex, "mono": Mono, "cairo": Cairo, "serif": Serif,
	"garamond": Garamond, "fraunces": Fraunces, "readex": Readex, "alexandria": Alexandria,
}

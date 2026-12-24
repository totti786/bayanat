// Package draw defines the display list every document renders to. The PDF and
// SVG writers both consume it, so what is previewed is what is printed.
package draw

import (
	"image"
	"math"

	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/totti786/bayanat/internal/typeset"
)

// Color is an opaque sRGB colour.
type Color = typeset.Color

// PathOp is a path construction operator.
type PathOp uint8

const (
	Move PathOp = iota
	Line
	Curve
	Close
)

// Seg is one path segment; Curve uses all three points.
type Seg struct {
	Op PathOp
	P  [3]Point
}

// Point is in points, y down from the top-left corner.
type Point struct{ X, Y float64 }

// Path is a shape to fill and/or stroke.
type Path struct {
	Segs    []Seg
	Fill    *Color
	Stroke  *Color
	Width   float64
	Dash    []float64
	Round   bool // round caps and joins
	EvenOdd bool
}

// Text is a shaped run placed on its baseline.
type Text struct {
	X, Y float64
	Run  typeset.Run
}

// Image is a raster placed in a box.
type Image struct {
	X, Y, W, H float64
	Img        *image.NRGBA
	PNG        []byte // the same image, encoded, for SVG output
}

// Link is an invisible hyperlink area.
type Link struct {
	X, Y, W, H float64
	URL        string
}

// Page is an ordered list of drawing operations.
type Page struct {
	W, H float64
	Ops  []any // Path, Text, Image or Link
}

// Document is a finished set of pages.
type Document struct {
	Title, Author, Subject string
	Lang                   string // BCP 47
	RTL                    bool
	Pages                  []*Page
}

// Rect returns a rectangle path, with rounded corners when r > 0.
func Rect(x, y, w, h, r float64) []Seg {
	r = math.Min(r, math.Min(w, h)/2)
	if r <= 0 {
		return Poly(Point{x, y}, Point{x + w, y}, Point{x + w, y + h}, Point{x, y + h})
	}
	const k = 0.5522847498
	c := r * (1 - k)
	return []Seg{
		mv(x+r, y), ln(x+w-r, y), cv(x+w-c, y, x+w, y+c, x+w, y+r),
		ln(x+w, y+h-r), cv(x+w, y+h-c, x+w-c, y+h, x+w-r, y+h),
		ln(x+r, y+h), cv(x+c, y+h, x, y+h-c, x, y+h-r),
		ln(x, y+r), cv(x, y+c, x+c, y, x+r, y), {Op: Close},
	}
}

// Circle returns a circle path.
func Circle(cx, cy, r float64) []Seg { return Rect(cx-r, cy-r, 2*r, 2*r, r) }

// Poly returns a closed polygon.
func Poly(pts ...Point) []Seg {
	out := make([]Seg, 0, len(pts)+1)
	for i, p := range pts {
		if i == 0 {
			out = append(out, mv(p.X, p.Y))
		} else {
			out = append(out, ln(p.X, p.Y))
		}
	}
	return append(out, Seg{Op: Close})
}

// Polyline returns an open path.
func Polyline(pts ...Point) []Seg {
	s := Poly(pts...)
	return s[:len(s)-1]
}

func mv(x, y float64) Seg { return Seg{Op: Move, P: [3]Point{{x, y}}} }
func ln(x, y float64) Seg { return Seg{Op: Line, P: [3]Point{{x, y}}} }
func cv(a, b, c, d, e, f float64) Seg {
	return Seg{Op: Curve, P: [3]Point{{a, b}, {c, d}, {e, f}}}
}

// Mix blends a toward b by t (0 keeps a).
func Mix(a, b Color, t float64) Color {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return typeset.RGB(m(a.R, b.R), m(a.G, b.G), m(a.B, b.B))
}

// Luminance is the WCAG relative luminance.
func Luminance(c Color) float64 {
	f := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// Contrast is the WCAG contrast ratio between two colours.
func Contrast(a, b Color) float64 {
	x, y := Luminance(a), Luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// White and Black are the paper and key colours.
var (
	White = typeset.RGB(255, 255, 255)
	Black = typeset.RGB(0, 0, 0)
)

// Outline converts a run to filled contours, placing each point with f. The
// result is a picture of the text, not text.
func Outline(r typeset.Run, f func(x, y float64) Point) []Seg {
	var out []Seg
	k := r.Size / r.Font.UPEM
	for _, g := range r.Glyphs {
		pt := func(p ot.SegmentPoint) Point {
			return f(r.X+g.X+float64(p.X)*k, g.Y-float64(p.Y)*k)
		}
		var cur Point
		segs := r.Font.Outline(g.ID)
		for i, s := range segs {
			switch s.Op {
			case ot.SegmentOpMoveTo:
				if i > 0 {
					out = append(out, Seg{Op: Close})
				}
				cur = pt(s.Args[0])
				out = append(out, mv(cur.X, cur.Y))
			case ot.SegmentOpLineTo:
				cur = pt(s.Args[0])
				out = append(out, ln(cur.X, cur.Y))
			case ot.SegmentOpQuadTo:
				q, e := pt(s.Args[0]), pt(s.Args[1])
				out = append(out, cv(cur.X+(q.X-cur.X)*2/3, cur.Y+(q.Y-cur.Y)*2/3, e.X+(q.X-e.X)*2/3, e.Y+(q.Y-e.Y)*2/3, e.X, e.Y))
				cur = e
			case ot.SegmentOpCubeTo:
				a, b, e := pt(s.Args[0]), pt(s.Args[1]), pt(s.Args[2])
				out = append(out, cv(a.X, a.Y, b.X, b.Y, e.X, e.Y))
				cur = e
			}
		}
		if len(segs) > 0 {
			out = append(out, Seg{Op: Close})
		}
	}
	return out
}

// Scale resizes everything on the page, and the page with it.
func (p *Page) Scale(k float64) {
	if k == 1 {
		return
	}
	p.W, p.H = p.W*k, p.H*k
	for i, op := range p.Ops {
		switch o := op.(type) {
		case Path:
			segs := make([]Seg, len(o.Segs))
			for j, s := range o.Segs {
				for n := range s.P {
					s.P[n].X *= k
					s.P[n].Y *= k
				}
				segs[j] = s
			}
			o.Segs, o.Width = segs, o.Width*k
			o.Dash = append([]float64(nil), o.Dash...)
			for j := range o.Dash {
				o.Dash[j] *= k
			}
			p.Ops[i] = o
		case Text:
			o.X, o.Y = o.X*k, o.Y*k
			o.Run.Size *= k
			o.Run.X *= k
			o.Run.Width *= k
			gs := make([]typeset.Glyph, len(o.Run.Glyphs))
			for j, g := range o.Run.Glyphs {
				g.X, g.Y, g.Adv = g.X*k, g.Y*k, g.Adv*k
				gs[j] = g
			}
			o.Run.Glyphs = gs
			p.Ops[i] = o
		case Image:
			o.X, o.Y, o.W, o.H = o.X*k, o.Y*k, o.W*k, o.H*k
			p.Ops[i] = o
		case Link:
			o.X, o.Y, o.W, o.H = o.X*k, o.Y*k, o.W*k, o.H*k
			p.Ops[i] = o
		}
	}
}

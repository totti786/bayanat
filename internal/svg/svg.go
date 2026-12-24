// Package svg renders display lists as self-contained SVG for the screen.
// Text becomes outlines, so previews need no web fonts and match the PDF.
package svg

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"strconv"

	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/typeset"
)

type glyphKey struct {
	f *typeset.Font
	g uint16
}

// Page writes one page. prefix keeps element IDs unique when several pages
// share an HTML document; label is the accessible name.
func Page(p *draw.Page, prefix, label string) []byte {
	var defs, body bytes.Buffer
	ids := map[glyphKey]string{}
	glyphID := func(f *typeset.Font, g uint16) string {
		k := glyphKey{f, g}
		if id, ok := ids[k]; ok {
			return id
		}
		d := outline(f, g)
		if d == "" {
			ids[k] = ""
			return ""
		}
		id := prefix + strconv.FormatInt(int64(len(ids)), 36)
		ids[k] = id
		fmt.Fprintf(&defs, `<path id="%s" d="%s"/>`, id, d)
		return id
	}
	for _, op := range p.Ops {
		switch o := op.(type) {
		case draw.Path:
			writePath(&body, o)
		case draw.Text:
			s := o.Run.Size / o.Run.Font.UPEM
			fmt.Fprintf(&body, `<g fill="%s" transform="translate(%s %s) scale(%s -%s)">`, hex(o.Run.Color), num(o.X), num(o.Y), prec(s, 6), prec(s, 6))
			for _, g := range o.Run.Glyphs {
				id := glyphID(o.Run.Font, g.ID)
				if id == "" {
					continue
				}
				fmt.Fprintf(&body, `<use href="#%s"`, id)
				if x := math.Round(g.X / s); x != 0 {
					fmt.Fprintf(&body, ` x="%d"`, int(x))
				}
				if y := math.Round(-g.Y / s); y != 0 {
					fmt.Fprintf(&body, ` y="%d"`, int(y))
				}
				body.WriteString("/>")
			}
			body.WriteString("</g>")
		case draw.Image:
			fmt.Fprintf(&body, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none" href="data:image/png;base64,%s"/>`,
				num(o.X), num(o.Y), num(o.W), num(o.H), base64.StdEncoding.EncodeToString(o.PNG))
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" role="img" aria-label="%s"><defs>`, num(p.W), num(p.H), html.EscapeString(label))
	b.Write(defs.Bytes())
	fmt.Fprintf(&b, `</defs><rect width="%s" height="%s" fill="#fff"/>`, num(p.W), num(p.H))
	b.Write(body.Bytes())
	b.WriteString("</svg>")
	return b.Bytes()
}

func writePath(b *bytes.Buffer, p draw.Path) {
	b.WriteString(`<path d="`)
	for _, s := range p.Segs {
		switch s.Op {
		case draw.Move:
			fmt.Fprintf(b, "M%s %s", num(s.P[0].X), num(s.P[0].Y))
		case draw.Line:
			fmt.Fprintf(b, "L%s %s", num(s.P[0].X), num(s.P[0].Y))
		case draw.Curve:
			fmt.Fprintf(b, "C%s %s %s %s %s %s", num(s.P[0].X), num(s.P[0].Y), num(s.P[1].X), num(s.P[1].Y), num(s.P[2].X), num(s.P[2].Y))
		case draw.Close:
			b.WriteByte('Z')
		}
	}
	b.WriteByte('"')
	if p.Fill != nil {
		fmt.Fprintf(b, ` fill="%s"`, hex(*p.Fill))
		if p.EvenOdd {
			b.WriteString(` fill-rule="evenodd"`)
		}
	} else {
		b.WriteString(` fill="none"`)
	}
	if p.Stroke != nil {
		fmt.Fprintf(b, ` stroke="%s" stroke-width="%s"`, hex(*p.Stroke), num(p.Width))
		if len(p.Dash) > 0 {
			b.WriteString(` stroke-dasharray="`)
			for i, d := range p.Dash {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(num(d))
			}
			b.WriteByte('"')
		}
		if p.Round {
			b.WriteString(` stroke-linecap="round" stroke-linejoin="round"`)
		}
	}
	b.WriteString("/>")
}

func outline(f *typeset.Font, g uint16) string {
	var b bytes.Buffer
	open := false
	pt := func(p ot.SegmentPoint) string {
		return strconv.Itoa(int(math.Round(float64(p.X)))) + " " + strconv.Itoa(int(math.Round(float64(p.Y))))
	}
	for _, s := range f.Outline(g) {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if open {
				b.WriteByte('Z')
			}
			open = true
			b.WriteString("M" + pt(s.Args[0]))
		case ot.SegmentOpLineTo:
			b.WriteString("L" + pt(s.Args[0]))
		case ot.SegmentOpQuadTo:
			b.WriteString("Q" + pt(s.Args[0]) + " " + pt(s.Args[1]))
		case ot.SegmentOpCubeTo:
			b.WriteString("C" + pt(s.Args[0]) + " " + pt(s.Args[1]) + " " + pt(s.Args[2]))
		}
	}
	if open {
		b.WriteByte('Z')
	}
	return b.String()
}

func hex(c draw.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func num(v float64) string { return prec(v, 2) }

func prec(v float64, p int) string {
	k := math.Pow10(p)
	return strconv.FormatFloat(math.Round(v*k)/k, 'f', -1, 64)
}

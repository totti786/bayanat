// Package pdf writes display lists as PDF 1.7 files that also follow PDF/A-2u:
// every font is embedded and subset, colour is calibrated to sRGB, all text
// maps back to Unicode, and nothing depends on the outside world.
package pdf

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"image"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/typeset"
)

// Signature describes a CMS signature to embed while writing.
type Signature struct {
	Name, Reason, Contact string
	// Sign receives the exact bytes covered by the signature and returns a
	// DER-encoded detached CMS SignedData.
	Sign func(content []byte) ([]byte, error)
}

// Options control the file-level details.
type Options struct {
	Created   time.Time
	Signature *Signature
}

const producer = "Bayanat"

// sigSpace is the room reserved for the hex-encoded signature.
const sigSpace = 2 * 12288

type writer struct {
	buf     bytes.Buffer
	offsets []int // by object number; index 0 unused
}

func (w *writer) alloc() int {
	w.offsets = append(w.offsets, 0)
	return len(w.offsets) - 1
}

func (w *writer) obj(n int, body string) {
	w.offsets[n] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n%s\nendobj\n", n, body)
}

// A compressor is a megabyte of tables, and a document needs a dozen.
var compressors = sync.Pool{New: func() any { return zlib.NewWriter(nil) }}

func (w *writer) stream(n int, dict string, data []byte, compress bool) {
	if compress {
		var z bytes.Buffer
		zw := compressors.Get().(*zlib.Writer)
		zw.Reset(&z)
		zw.Write(data)
		zw.Close()
		compressors.Put(zw)
		data = z.Bytes()
		dict += "/Filter/FlateDecode"
	}
	w.offsets[n] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n<<%s/Length %d>>\nstream\n", n, dict, len(data))
	w.buf.Write(data)
	w.buf.WriteString("\nendstream\nendobj\n")
}

// charKey is a glyph together with the text it stands for. The same glyph can
// mean different things: some Arabic designs share one dotless skeleton
// between several letters, so characters are numbered by both.
type charKey struct {
	gid  uint16
	text string
}

// fontUse collects what a document needs from one face.
type fontUse struct {
	font   *typeset.Font
	name   string
	obj    int
	widths []uint16 // by glyph, font units
	cids   map[charKey]uint16
	chars  []charKey // by CID; 0 is .notdef
}

func (u *fontUse) cid(gid uint16, text string) uint16 {
	k := charKey{gid, text}
	if c, ok := u.cids[k]; ok {
		return c
	}
	c := uint16(len(u.chars))
	u.cids[k] = c
	u.chars = append(u.chars, k)
	return c
}

// Write renders the document.
func Write(doc *draw.Document, opt Options) ([]byte, error) {
	if len(doc.Pages) == 0 {
		return nil, errors.New("pdf: no pages")
	}
	if opt.Created.IsZero() {
		opt.Created = time.Now()
	}
	created := opt.Created.UTC()
	w := &writer{offsets: []int{0}}
	w.buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	catalog, pagesObj, info, meta, icc := w.alloc(), w.alloc(), w.alloc(), w.alloc(), w.alloc()

	fonts := map[*typeset.Font]*fontUse{}
	var fontOrder []*fontUse
	images := map[*image.NRGBA]int{}
	useFont := func(f *typeset.Font) (*fontUse, error) {
		if u, ok := fonts[f]; ok {
			return u, nil
		}
		ws, err := advances(f.Data)
		if err != nil {
			return nil, err
		}
		u := &fontUse{font: f, name: "F" + strconv.Itoa(len(fonts)+1), obj: w.alloc(), widths: ws, cids: map[charKey]uint16{}, chars: []charKey{{}}}
		fonts[f] = u
		fontOrder = append(fontOrder, u)
		return u, nil
	}

	pageObjs := make([]int, len(doc.Pages))
	for i := range pageObjs {
		pageObjs[i] = w.alloc()
	}
	sigField := 0
	if opt.Signature != nil {
		sigField = w.alloc()
	}
	for pi, p := range doc.Pages {
		var c bytes.Buffer
		usedFonts, usedImages, annots := map[string]int{}, map[string]int{}, []int{}
		// Flip to a top-left origin once; text matrices flip back.
		fmt.Fprintf(&c, "1 0 0 -1 0 %s cm\n", num(p.H))
		for _, op := range p.Ops {
			switch o := op.(type) {
			case draw.Path:
				writePath(&c, o)
			case draw.Text:
				if len(o.Run.Glyphs) == 0 {
					continue
				}
				u, err := useFont(o.Run.Font)
				if err != nil {
					return nil, err
				}
				usedFonts[u.name] = u.obj
				writeText(&c, o, u)
			case draw.Image:
				n, ok := images[o.Img]
				if !ok {
					n = w.image(o.Img)
					images[o.Img] = n
				}
				name := "I" + strconv.Itoa(n)
				usedImages[name] = n
				fmt.Fprintf(&c, "q %s 0 0 -%s %s %s cm /%s Do Q\n", num(o.W), num(o.H), num(o.X), num(o.Y+o.H), name)
			case draw.Link:
				n := w.alloc()
				w.obj(n, fmt.Sprintf("<</Type/Annot/Subtype/Link/F 4/Border[0 0 0]/Rect[%s %s %s %s]/A<</S/URI/URI%s>>>>",
					num(o.X), num(p.H-o.Y-o.H), num(o.X+o.W), num(p.H-o.Y), asciiString(o.URL)))
				annots = append(annots, n)
			}
		}
		if pi == 0 && sigField != 0 {
			annots = append(annots, sigField)
		}
		content := w.alloc()
		w.stream(content, "", c.Bytes(), true)
		var res strings.Builder
		res.WriteString("<<")
		writeResources(&res, "Font", usedFonts)
		writeResources(&res, "XObject", usedImages)
		res.WriteString(">>")
		var an strings.Builder
		if len(annots) > 0 {
			an.WriteString("/Annots[")
			for _, a := range annots {
				fmt.Fprintf(&an, "%d 0 R ", a)
			}
			an.WriteString("]")
		}
		w.obj(pageObjs[pi], fmt.Sprintf("<</Type/Page/Parent %d 0 R/MediaBox[0 0 %s %s]/Resources%s/Contents %d 0 R%s>>",
			pagesObj, num(p.W), num(p.H), res.String(), content, an.String()))
	}
	for _, u := range fontOrder {
		if err := w.font(u); err != nil {
			return nil, err
		}
	}

	var kids strings.Builder
	for _, p := range pageObjs {
		fmt.Fprintf(&kids, "%d 0 R ", p)
	}
	w.obj(pagesObj, fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", len(pageObjs), kids.String()))

	stamp := created.Format("20060102150405")
	w.obj(info, fmt.Sprintf("<</Title%s/Author%s/Subject%s/Creator%s/Producer%s/CreationDate(D:%sZ)/ModDate(D:%sZ)>>",
		textString(doc.Title), textString(doc.Author), textString(doc.Subject), textString(producer), textString(producer), stamp, stamp))
	w.stream(meta, "/Type/Metadata/Subtype/XML", xmp(doc, created), false)
	w.stream(icc, "/N 3", srgbProfile(), true)

	direction := ""
	if doc.RTL {
		direction = "/Direction/R2L"
	}
	form := ""
	if sigField != 0 {
		form = fmt.Sprintf("/AcroForm<</SigFlags 3/Fields[%d 0 R]>>", sigField)
	}
	w.obj(catalog, fmt.Sprintf("<</Type/Catalog/Pages %d 0 R/Lang%s/Metadata %d 0 R/ViewerPreferences<</DisplayDocTitle true%s>>"+
		"/OutputIntents[<</Type/OutputIntent/S/GTS_PDFA1/OutputConditionIdentifier(sRGB)/Info(sRGB IEC61966-2.1)/DestOutputProfile %d 0 R>>]%s>>",
		pagesObj, asciiString(doc.Lang), meta, direction, icc, form))

	var rangeAt, contentsAt int
	if sigField != 0 {
		sig := w.alloc()
		w.obj(sigField, fmt.Sprintf("<</Type/Annot/Subtype/Widget/FT/Sig/T(Signature1)/F 132/Rect[0 0 0 0]/P %d 0 R/V %d 0 R>>", pageObjs[0], sig))
		s := opt.Signature
		w.offsets[sig] = w.buf.Len()
		fmt.Fprintf(&w.buf, "%d 0 obj\n<</Type/Sig/Filter/Adobe.PPKLite/SubFilter/ETSI.CAdES.detached/M(D:%sZ)/Name%s/Reason%s/ContactInfo%s/ByteRange ",
			sig, stamp, textString(s.Name), textString(s.Reason), textString(s.Contact))
		rangeAt = w.buf.Len()
		w.buf.WriteString(byteRange(0, 0, 0))
		w.buf.WriteString("/Contents ")
		contentsAt = w.buf.Len()
		w.buf.WriteString("<" + strings.Repeat("0", sigSpace) + ">>>\nendobj\n")
	}

	sum := sha256.Sum256(w.buf.Bytes())
	id := strings.ToUpper(hex.EncodeToString(sum[:16]))
	xref := w.buf.Len()
	fmt.Fprintf(&w.buf, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets))
	for _, off := range w.offsets[1:] {
		fmt.Fprintf(&w.buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&w.buf, "trailer\n<</Size %d/Root %d 0 R/Info %d 0 R/ID[<%s><%s>]>>\nstartxref\n%d\n%%%%EOF\n",
		len(w.offsets), catalog, info, id, id, xref)

	out := w.buf.Bytes()
	if sigField != 0 {
		after := contentsAt + sigSpace + 2
		copy(out[rangeAt:], byteRange(contentsAt, after, len(out)-after))
		covered := make([]byte, 0, len(out)-sigSpace)
		covered = append(append(covered, out[:contentsAt]...), out[after:]...)
		der, err := opt.Signature.Sign(covered)
		if err != nil {
			return nil, err
		}
		if 2*len(der) > sigSpace {
			return nil, fmt.Errorf("pdf: signature of %d bytes does not fit", len(der))
		}
		hex.Encode(out[contentsAt+1:], der)
	}
	return out, nil
}

func byteRange(firstLen, secondAt, secondLen int) string {
	return fmt.Sprintf("[0 %010d %010d %010d]", firstLen, secondAt, secondLen)
}

func writeResources(b *strings.Builder, kind string, m map[string]int) {
	if len(m) == 0 {
		return
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(b, "/%s<<", kind)
	for _, n := range names {
		fmt.Fprintf(b, "/%s %d 0 R", n, m[n])
	}
	b.WriteString(">>")
}

func rgb(c draw.Color, op string) string {
	f := func(v uint8) string { return strconv.FormatFloat(math.Round(float64(v)/255*1000)/1000, 'f', -1, 64) }
	return f(c.R) + " " + f(c.G) + " " + f(c.B) + " " + op + "\n"
}

func writePath(c *bytes.Buffer, p draw.Path) {
	if p.Fill == nil && p.Stroke == nil {
		return
	}
	c.WriteString("q ")
	if p.Fill != nil {
		c.WriteString(rgb(*p.Fill, "rg"))
	}
	if p.Stroke != nil {
		c.WriteString(rgb(*p.Stroke, "RG"))
		fmt.Fprintf(c, "%s w ", num(p.Width))
		if p.Round {
			c.WriteString("1 J 1 j ")
		}
		if len(p.Dash) > 0 {
			c.WriteByte('[')
			for _, d := range p.Dash {
				c.WriteString(num(d) + " ")
			}
			c.WriteString("] 0 d ")
		}
	}
	for _, s := range p.Segs {
		switch s.Op {
		case draw.Move:
			fmt.Fprintf(c, "%s %s m ", num(s.P[0].X), num(s.P[0].Y))
		case draw.Line:
			fmt.Fprintf(c, "%s %s l ", num(s.P[0].X), num(s.P[0].Y))
		case draw.Curve:
			fmt.Fprintf(c, "%s %s %s %s %s %s c ", num(s.P[0].X), num(s.P[0].Y), num(s.P[1].X), num(s.P[1].Y), num(s.P[2].X), num(s.P[2].Y))
		case draw.Close:
			c.WriteString("h ")
		}
	}
	star := ""
	if p.EvenOdd {
		star = "*"
	}
	switch {
	case p.Fill != nil && p.Stroke != nil:
		c.WriteString("B" + star)
	case p.Fill != nil:
		c.WriteString("f" + star)
	default:
		c.WriteString("S")
	}
	c.WriteString(" Q\n")
}

// writeText shows one run. Glyph positions come from the shaper; differences
// from the font's own advances go into TJ adjustments.
func writeText(c *bytes.Buffer, t draw.Text, u *fontUse) {
	r := t.Run
	// Calligraphic faces step letters off the baseline. Text extractors read
	// that as separate lines, so such runs are painted as outlines over an
	// invisible, level text layer.
	stepped := false
	for _, g := range r.Glyphs {
		stepped = stepped || g.Adv > 0 && math.Abs(g.Y) > 0.01*r.Size
	}
	var painted []typeset.Glyph
	c.WriteString("BT ")
	if stepped {
		c.WriteString("3 Tr ")
	}
	c.WriteString(rgb(r.Color, "rg"))
	fmt.Fprintf(c, "/%s %s Tf 1 0 0 -1 %s %s Tm ", u.name, num(r.Size), prec(t.X, 3), prec(t.Y, 3))
	pen, rise := 0.0, 0.0
	open := false
	flush := func() {
		if open {
			c.WriteString(">] TJ ")
			open = false
		}
	}
	for i := 0; i < len(r.Glyphs); {
		j := i + 1
		for j < len(r.Glyphs) && r.Glyphs[j].Text == "" {
			j++
		}
		cluster := r.Glyphs[i:j]
		i = j
		text, carrier := cluster[0].Text, 0
		for k, g := range cluster { // the base, not a mark, carries the text
			if g.Adv > cluster[carrier].Adv {
				carrier = k
			}
		}
		if r.RTL {
			text = reverseClusters(text)
		}
		for k, g := range cluster {
			if stepped || k != carrier {
				painted = append(painted, g)
			}
			if k != carrier {
				continue // detached dots and marks carry no text of their own
			}
			if y := -g.Y; !stepped && math.Abs(y-rise) > 0.004 {
				flush()
				fmt.Fprintf(c, "%s Ts ", prec(y, 3))
				rise = y
			}
			if !open {
				c.WriteString("[<")
				open = true
			}
			if d := (pen - g.X) / r.Size * 1000; math.Abs(d) >= 1 {
				d = math.Round(d)
				fmt.Fprintf(c, ">%s<", strconv.FormatFloat(d, 'f', -1, 64))
				pen -= d * r.Size / 1000
			}
			fmt.Fprintf(c, "%04X", u.cid(g.ID, text))
			if int(g.ID) < len(u.widths) {
				pen += float64(u.widths[g.ID]) / u.font.UPEM * r.Size
			}
		}
	}
	flush()
	if rise != 0 {
		c.WriteString("0 Ts ")
	}
	if stepped {
		c.WriteString("0 Tr ")
	}
	c.WriteString("ET\n")
	if len(painted) > 0 {
		k := r.Size / u.font.UPEM
		c.WriteString("q " + rgb(r.Color, "rg"))
		for _, g := range painted {
			writeOutline(c, u.font.Outline(g.ID), t.X+g.X, t.Y+g.Y, k)
		}
		c.WriteString("Q\n")
	}
}

// writeOutline fills a glyph's contours, turning quadratics into cubics.
func writeOutline(c *bytes.Buffer, segs []ot.Segment, x, y, k float64) {
	if len(segs) == 0 {
		return
	}
	pt := func(p ot.SegmentPoint) (float64, float64) { return x + float64(p.X)*k, y - float64(p.Y)*k }
	var cx, cy float64
	for i, s := range segs {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if i > 0 {
				c.WriteString("h ")
			}
			cx, cy = pt(s.Args[0])
			fmt.Fprintf(c, "%s %s m ", prec(cx, 3), prec(cy, 3))
		case ot.SegmentOpLineTo:
			cx, cy = pt(s.Args[0])
			fmt.Fprintf(c, "%s %s l ", prec(cx, 3), prec(cy, 3))
		case ot.SegmentOpQuadTo:
			qx, qy := pt(s.Args[0])
			ex, ey := pt(s.Args[1])
			fmt.Fprintf(c, "%s %s %s %s %s %s c ", prec(cx+(qx-cx)*2/3, 3), prec(cy+(qy-cy)*2/3, 3),
				prec(ex+(qx-ex)*2/3, 3), prec(ey+(qy-ey)*2/3, 3), prec(ex, 3), prec(ey, 3))
			cx, cy = ex, ey
		case ot.SegmentOpCubeTo:
			ax, ay := pt(s.Args[0])
			bx, by := pt(s.Args[1])
			cx, cy = pt(s.Args[2])
			fmt.Fprintf(c, "%s %s %s %s %s %s c ", prec(ax, 3), prec(ay, 3), prec(bx, 3), prec(by, 3), prec(cx, 3), prec(cy, 3))
		}
	}
	c.WriteString("h f\n")
}

// reverseClusters puts a ligature's characters in visual order, which is how
// every PDF text extractor reads right-to-left glyphs before flipping them.
// Combining marks stay behind their base.
func reverseClusters(s string) string {
	rs := []rune(s)
	if len(rs) < 2 {
		return s
	}
	out := make([]rune, 0, len(rs))
	for end := len(rs); end > 0; {
		start := end - 1
		for start > 0 && unicode.Is(unicode.Mn, rs[start]) {
			start--
		}
		out = append(out, rs[start:end]...)
		end = start
	}
	return string(out)
}

func advances(data []byte) ([]uint16, error) {
	t, err := sfntTables(data)
	if err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(t["maxp"][4:]))
	nh := int(binary.BigEndian.Uint16(t["hhea"][34:]))
	out := make([]uint16, n)
	for i := range out {
		out[i] = binary.BigEndian.Uint16(t["hmtx"][4*min(i, nh-1):])
	}
	return out, nil
}

func (w *writer) font(u *fontUse) error {
	used := make(map[uint16]bool, len(u.chars))
	toGID := make([]byte, 0, 2*len(u.chars))
	var widths strings.Builder
	widths.WriteString("0[")
	for _, c := range u.chars {
		used[c.gid] = true
		toGID = binary.BigEndian.AppendUint16(toGID, c.gid)
		fmt.Fprintf(&widths, "%s ", num(float64(u.widths[c.gid])/u.font.UPEM*1000))
	}
	widths.WriteString("]")
	sub, err := subsetTrueType(u.font.Data, used)
	if err != nil {
		return err
	}
	// The six-letter tag marks a subset and must differ between subsets.
	h := sha256.Sum256(fmt.Append(nil, u.font.Key, u.chars))
	tag := make([]byte, 6)
	for i := range tag {
		tag[i] = 'A' + h[i]%26
	}
	base := string(tag) + "+" + u.font.PSName()
	t, _ := sfntTables(u.font.Data)
	bb := t["head"][36:]
	scale := 1000 / u.font.UPEM
	box := func(i int) string {
		return num(float64(int16(binary.BigEndian.Uint16(bb[2*i:]))) * scale)
	}

	file, desc, cid, uni, gids := w.alloc(), w.alloc(), w.alloc(), w.alloc(), w.alloc()
	w.stream(file, fmt.Sprintf("/Length1 %d", len(sub)), sub, true)
	w.obj(desc, fmt.Sprintf("<</Type/FontDescriptor/FontName/%s/Flags 4/FontBBox[%s %s %s %s]/ItalicAngle 0/Ascent %s/Descent %s/CapHeight %s/StemV 80/FontFile2 %d 0 R>>",
		base, box(0), box(1), box(2), box(3), num(u.font.Ascent*1000), num(u.font.Desc*1000), num(u.font.Cap*1000), file))
	w.obj(cid, fmt.Sprintf("<</Type/Font/Subtype/CIDFontType2/BaseFont/%s/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>/CIDToGIDMap %d 0 R/FontDescriptor %d 0 R/DW 0/W[%s]>>",
		base, gids, desc, widths.String()))
	w.stream(gids, "", toGID, true)
	w.stream(uni, "", toUnicode(u.chars), true)
	w.obj(u.obj, fmt.Sprintf("<</Type/Font/Subtype/Type0/BaseFont/%s/Encoding/Identity-H/DescendantFonts[%d 0 R]/ToUnicode %d 0 R>>", base, cid, uni))
	return nil
}

func toUnicode(chars []charKey) []byte {
	var b bytes.Buffer
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo<</Registry(Adobe)/Ordering(UCS)/Supplement 0>>def\n/CMapName/Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<0000><FFFF>\nendcodespacerange\n")
	var lines []string
	for cid, c := range chars {
		if cid > 0 {
			lines = append(lines, fmt.Sprintf("<%04X><%s>\n", cid, utf16Hex(c.text)))
		}
	}
	for len(lines) > 0 {
		n := min(100, len(lines))
		fmt.Fprintf(&b, "%d beginbfchar\n%sendbfchar\n", n, strings.Join(lines[:n], ""))
		lines = lines[n:]
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return b.Bytes()
}

func (w *writer) image(img *image.NRGBA) int {
	b := img.Bounds()
	rgb := make([]byte, 0, 3*b.Dx()*b.Dy())
	alpha := make([]byte, 0, b.Dx()*b.Dy())
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			rgb = append(rgb, c.R, c.G, c.B)
			alpha = append(alpha, c.A)
			opaque = opaque && c.A == 255
		}
	}
	n := w.alloc()
	dict := fmt.Sprintf("/Type/XObject/Subtype/Image/Width %d/Height %d/BitsPerComponent 8", b.Dx(), b.Dy())
	mask := ""
	if !opaque {
		m := w.alloc()
		w.stream(m, dict+"/ColorSpace/DeviceGray", alpha, true)
		mask = fmt.Sprintf("/SMask %d 0 R", m)
	}
	w.stream(n, dict+"/ColorSpace/DeviceRGB"+mask, rgb, true)
	return n
}

func utf16Hex(s string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

// textString encodes a PDF text string as UTF-16BE.
func textString(s string) string { return "<FEFF" + utf16Hex(s) + ">" }

func asciiString(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, c := range []byte(s) {
		if c == '(' || c == ')' || c == '\\' {
			b.WriteByte('\\')
		}
		if c < 32 || c > 126 {
			fmt.Fprintf(&b, "\\%03o", c)
			continue
		}
		b.WriteByte(c)
	}
	b.WriteByte(')')
	return b.String()
}

func num(v float64) string { return prec(v, 2) }

func prec(v float64, p int) string {
	k := math.Pow10(p)
	r := math.Round(v*k) / k
	if r == 0 {
		return "0" // never "-0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func xmp(doc *draw.Document, at time.Time) []byte {
	ts := at.Format("2006-01-02T15:04:05Z")
	e := html.EscapeString
	return []byte("<?xpacket begin=\"\uFEFF\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n" +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/">` +
		`<pdfaid:part>2</pdfaid:part><pdfaid:conformance>U</pdfaid:conformance>` +
		`<dc:format>application/pdf</dc:format>` +
		`<dc:title><rdf:Alt><rdf:li xml:lang="x-default">` + e(doc.Title) + `</rdf:li></rdf:Alt></dc:title>` +
		`<dc:creator><rdf:Seq><rdf:li>` + e(doc.Author) + `</rdf:li></rdf:Seq></dc:creator>` +
		`<dc:description><rdf:Alt><rdf:li xml:lang="x-default">` + e(doc.Subject) + `</rdf:li></rdf:Alt></dc:description>` +
		`<xmp:CreatorTool>` + producer + `</xmp:CreatorTool><pdf:Producer>` + producer + `</pdf:Producer>` +
		`<xmp:CreateDate>` + ts + `</xmp:CreateDate><xmp:ModifyDate>` + ts + `</xmp:ModifyDate>` +
		"</rdf:Description></rdf:RDF></x:xmpmeta>\n<?xpacket end=\"w\"?>")
}

// srgbProfile builds a minimal ICC v2 display profile for sRGB.
func srgbProfile() []byte {
	be := binary.BigEndian
	s15 := func(v float64) []byte { return be.AppendUint32(nil, uint32(int32(math.Round(v*65536)))) }
	xyz := func(x, y, z float64) []byte {
		b := append([]byte("XYZ \x00\x00\x00\x00"), s15(x)...)
		return append(append(b, s15(y)...), s15(z)...)
	}
	const name = "sRGB"
	desc := append([]byte("desc\x00\x00\x00\x00"), be.AppendUint32(nil, uint32(len(name)+1))...)
	desc = append(append(desc, name+"\x00"...), make([]byte, 4+4+2+1+67)...)
	curve := be.AppendUint32([]byte("curv\x00\x00\x00\x00"), 1024)
	for i := 0; i < 1024; i++ {
		s := float64(i) / 1023
		l := s / 12.92
		if s > 0.04045 {
			l = math.Pow((s+0.055)/1.055, 2.4)
		}
		curve = be.AppendUint16(curve, uint16(math.Round(l*65535)))
	}
	type tag struct {
		sig  string
		data []byte
	}
	tags := []tag{
		{"desc", desc}, {"cprt", []byte("text\x00\x00\x00\x00Public domain\x00")},
		{"wtpt", xyz(0.9505, 1, 1.0891)},
		{"rXYZ", xyz(0.43607, 0.22249, 0.01392)}, {"gXYZ", xyz(0.38515, 0.71687, 0.09708)}, {"bXYZ", xyz(0.14307, 0.06061, 0.7141)},
		{"rTRC", curve}, {"gTRC", nil}, {"bTRC", nil},
	}
	head := make([]byte, 128)
	copy(head[8:], []byte{2, 0x10, 0, 0})
	copy(head[12:], "mntrRGB XYZ ")
	be.PutUint16(head[24:], 2026)
	be.PutUint16(head[26:], 1)
	be.PutUint16(head[28:], 1)
	copy(head[36:], "acsp")
	copy(head[68:], append(append(s15(0.9642), s15(1)...), s15(0.8249)...))
	table := be.AppendUint32(nil, uint32(len(tags)))
	var body []byte
	start := 128 + 4 + 12*len(tags)
	var off, size int
	for _, t := range tags {
		if t.data != nil { // the three curves share one entry
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
			off, size = start+len(body), len(t.data)
			body = append(body, t.data...)
		}
		table = append(table, t.sig...)
		table = be.AppendUint32(table, uint32(off))
		table = be.AppendUint32(table, uint32(size))
	}
	out := append(append(head, table...), body...)
	be.PutUint32(out, uint32(len(out)))
	return out
}

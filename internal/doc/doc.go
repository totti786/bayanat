// Package doc designs the documents. A style arranges the same content into a
// display list; package pdf prints that list and package svg shows it, so the
// preview and the file are always the same drawing.
package doc

import (
	"bytes"
	"image"
	_ "image/jpeg" // logo formats
	"image/png"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"rsc.io/qr"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/typeset"
	"github.com/totti786/bayanat/internal/vat"
)

const (
	pageW = 595.28 // A4
	pageH = 841.89
)

// Languages a document can be written in. In the bilingual modes the first
// language leads and sets the reading direction.
const (
	English       = "en"
	Arabic        = "ar"
	EnglishArabic = "en-ar"
	ArabicEnglish = "ar-en"
)

// Langs lists every language mode.
var Langs = []string{English, Arabic, EnglishArabic, ArabicEnglish}

// ValidLang returns l, or English if l is not a known mode.
func ValidLang(l string) string {
	for _, v := range Langs {
		if v == l {
			return l
		}
	}
	return English
}

// Resolve maps a stored style and language to current ones. The original app
// had a "bilingual" template where there are now bilingual languages.
func Resolve(style, lang string) (string, string) {
	if style == "bilingual" {
		switch lang {
		case English:
			lang = EnglishArabic
		case Arabic:
			lang = ArabicEnglish
		}
	}
	return Find(style).ID, ValidLang(lang)
}

// Input is everything a document needs.
type Input struct {
	Org     *invoice.Org
	Invoice *invoice.Invoice
	Now     time.Time
	Preview bool // leave out the draft watermark
}

// D is one document being laid out.
type D struct {
	e      *typeset.Engine
	org    *invoice.Org
	inv    *invoice.Invoice
	tot    invoice.Totals
	status string

	ar, bi, rtl bool
	loc, alt    format.Locale // leading and second language
	logo        *picture
	preview     bool
	air         float64 // scales the space between sections
	pw, ph      float64 // page size being laid out

	theme
}

// theme is a style's palette and type.
type theme struct {
	body, display *typeset.Family
	size          float64
	ink, soft     draw.Color // text and secondary text
	line          draw.Color // hairlines
	accent        draw.Color // as chosen
	accentText    draw.Color // accent, darkened until it reads on paper
	onAccent      draw.Color
	tint          draw.Color // a wash of the accent
}

type picture struct {
	img *image.NRGBA
	png []byte
}

// Render lays the document out in the invoice's style.
func Render(in Input) *draw.Document {
	style, lang := Resolve(in.Invoice.Template, in.Invoice.Lang)
	st := Find(style)
	if in.Now.IsZero() {
		in.Now = time.Now()
	}
	d := &D{e: typeset.NewEngine(), org: in.Org, inv: in.Invoice, preview: in.Preview}
	switch lang {
	case Arabic:
		d.ar = true
	case EnglishArabic:
		d.bi = true
	case ArabicEnglish:
		d.ar, d.bi = true, true
	}
	d.rtl = d.ar
	d.loc = format.Locale{Lang: format.EN}
	d.alt = format.Locale{Lang: format.AR, Eastern: in.Org.EasternDigits}
	if d.ar {
		d.loc, d.alt = d.alt, d.loc
	}
	d.tot = invoice.Compute(d.inv, in.Org.LateFeePercent, in.Now)
	if d.inv.Kind == invoice.KindCreditNote && d.tot.Total < 0 {
		// Credit is stored as negative lines, but reads as an amount given back.
		flip := *d.inv
		flip.Items = append([]invoice.Item(nil), d.inv.Items...)
		for i := range flip.Items {
			flip.Items[i].UnitPrice = -flip.Items[i].UnitPrice
		}
		d.inv = &flip
		d.tot = invoice.Compute(d.inv, 0, in.Now)
	}
	d.status = invoice.EffectiveStatus(in.Invoice, d.tot, in.Now)
	d.logo = decodeLogo(in.Org.Logo)
	d.theme = st.theme
	d.setAccent(in.Org.Accent, st.theme.accent)

	doc := &draw.Document{RTL: d.rtl, Lang: "en", Author: in.Org.Name}
	// Close up, then shrink a little, rather than spill a few lines onto a
	// second page.
	for _, fit := range []struct{ air, zoom float64 }{{1, 1}, {.8, 1}, {.6, 1}, {.45, 1}, {.45, .95}, {.4, .9}, {.4, .87}} {
		d.air, d.pw, d.ph = fit.air, pageW/fit.zoom, pageH/fit.zoom
		pages := d.compose(st.build(d))
		if fit.zoom != 1 && len(pages) > 1 {
			continue
		}
		if doc.Pages == nil || len(pages) < len(doc.Pages) {
			for _, p := range pages {
				p.Scale(fit.zoom)
			}
			doc.Pages = pages
		}
		if len(doc.Pages) != 2 {
			break // done, or too long to help
		}
	}
	if d.ar {
		doc.Lang = "ar"
	}
	doc.Title = d.title().A
	if in.Invoice.Number != "" {
		doc.Title += " " + in.Invoice.Number
	}
	doc.Subject = in.Invoice.Client.Name
	if in.Invoice.Status == invoice.Draft && !in.Preview && !st.Receipt {
		d.watermark(doc)
	}
	return doc
}

// ParseColor reads #rrggbb.
func ParseColor(s string) (draw.Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return draw.Color{}, false
	}
	return typeset.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
}

func hex(s string) draw.Color {
	c, ok := ParseColor(s)
	if !ok {
		panic("doc: bad colour " + s)
	}
	return c
}

func (d *D) setAccent(custom string, fallback draw.Color) {
	c, ok := ParseColor(custom)
	if !ok {
		c = fallback
	}
	d.accent = c
	d.accentText = c
	for draw.Contrast(d.accentText, draw.White) < 4.6 {
		d.accentText = draw.Mix(d.accentText, draw.Black, 0.08)
	}
	d.onAccent = draw.White
	if draw.Contrast(c, draw.White) < 3 {
		d.onAccent = draw.Mix(c, draw.Black, 0.82)
	}
	d.tint = draw.Mix(c, draw.White, 0.92)
}

// on is text colour for a background: strong, and a quieter version.
func on(bg draw.Color) (strong, quiet draw.Color) {
	strong = draw.White
	if draw.Contrast(bg, draw.White) < 3 {
		strong = draw.Mix(bg, draw.Black, 0.82)
	}
	return strong, draw.Mix(strong, bg, 0.3)
}

const maxLogo = 1000 // pixels on the longest side

func decodeLogo(b []byte) *picture {
	if len(b) == 0 {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > 50_000_000 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if m := max(w, h); m > maxLogo {
		w, h = max(1, w*maxLogo/m), max(1, h*maxLogo/m)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil
	}
	return &picture{img, buf.Bytes()}
}

// NormalizeLogo checks an uploaded picture and returns it as a PNG of sensible
// size.
func NormalizeLogo(b []byte) ([]byte, bool) {
	p := decodeLogo(b)
	if p == nil {
		return nil, false
	}
	return p.png, true
}

// ---- content ----

func (d *D) title() text {
	taxed := d.org.VATID != "" && d.inv.Taxed()
	switch {
	case d.inv.Kind == invoice.KindQuote:
		return d.t("quote")
	case d.inv.Kind == invoice.KindCreditNote && taxed:
		return d.t("taxCreditNote")
	case d.inv.Kind == invoice.KindCreditNote:
		return d.t("creditNote")
	case taxed:
		return d.t("taxInvoice")
	}
	return d.t("invoice")
}

func (d *D) numberLabel() text {
	switch d.inv.Kind {
	case invoice.KindQuote:
		return d.t("no.quote")
	case invoice.KindCreditNote:
		return d.t("no.creditNote")
	}
	return d.t("no.invoice")
}

func (d *D) number() string {
	if d.inv.Number == "" {
		return d.t("status.draft").A
	}
	return format.LTR(d.inv.Number)
}

func (d *D) toLabel() text {
	switch d.inv.Kind {
	case invoice.KindQuote:
		return d.t("quoteTo")
	case invoice.KindCreditNote:
		return d.t("credit")
	}
	return d.t("billTo")
}

// party is a company or person on the document.
type party struct {
	name, address          text
	email, phone, web, tax string
}

func (d *D) sellerParty() party {
	o := d.org
	return party{d.pair(o.Name, o.NameAr), d.pair(o.Address, o.AddressAr), o.Email, o.Phone, o.Website, o.VATID}
}

func (d *D) clientParty() party {
	c := &d.inv.Client
	return party{d.pair(c.Name, c.NameAr), d.pair(c.Address, c.AddressAr), c.Email, c.Phone, "", c.TaxID}
}

// contacts are the ways to reach a party, each kept left to right.
func (p party) contacts() []string {
	var out []string
	for _, s := range []string{p.email, p.phone, p.web} {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, format.LTR(s))
		}
	}
	return out
}

// field is a labelled fact.
type field struct {
	key   string
	label text
	value string
	subs  []string
}

func (d *D) dateField(key string, t *time.Time) field {
	if t == nil {
		return field{}
	}
	f := field{key: key, label: d.t(key), value: d.loc.Date(*t)}
	if d.bi {
		f.subs = append(f.subs, d.alt.Lang.Isolate(d.alt.Date(*t)))
	}
	if d.org.HijriDates {
		l := d.loc
		if d.bi && !d.ar {
			l = d.alt
		}
		if h := l.HijriDate(*t); h != "" {
			f.subs = append(f.subs, l.Lang.Isolate(h))
		}
	}
	return f
}

// facts are the number and dates, in reading order.
func (d *D) facts() []field {
	fs := []field{{key: "number", label: d.numberLabel(), value: d.number()}}
	fs = append(fs, d.dateField("issued", &d.inv.IssueDate))
	switch {
	case d.inv.Kind == invoice.KindQuote && d.inv.ExpiryDate != nil:
		fs = append(fs, d.dateField("expiry", d.inv.ExpiryDate))
	case d.inv.Kind == invoice.KindInvoice && d.inv.DueDate != nil:
		fs = append(fs, d.dateField("due", d.inv.DueDate))
	}
	return fs
}

func (d *D) amount(v int64) string { return d.loc.Amount(v, d.inv.Currency) }
func (d *D) money(v int64) string  { return d.loc.Money(v, d.inv.Currency) }

// sum is a line under the table.
type sum struct {
	kind  string // line, total, balance
	label text
	value int64
}

func (d *D) sums() []sum {
	var out []sum
	t := d.tot
	if t.Tax != 0 || t.Discount != 0 {
		k := "subtotal"
		if d.inv.TaxInclusive && t.Tax != 0 {
			k = "subtotalExcl"
		}
		out = append(out, sum{"line", d.t(k), t.Subtotal})
	}
	for _, g := range t.TaxGroups() {
		n := d.taxName()
		n.A += " " + d.loc.Percent(g.Rate)
		if n.B != "" {
			n.B += " " + d.alt.Percent(g.Rate)
		}
		out = append(out, sum{"line", n, g.Tax})
	}
	if t.Discount != 0 {
		n := d.t("discount")
		if d.inv.DiscountType == "percentage" {
			n.A += " " + d.loc.Percent(float64(d.inv.DiscountValue))
			if n.B != "" {
				n.B += " " + d.alt.Percent(float64(d.inv.DiscountValue))
			}
		}
		out = append(out, sum{"line", n, -t.Discount})
	}
	k := "total"
	if d.inv.Kind == invoice.KindCreditNote {
		k = "totalCredit"
	}
	out = append(out, sum{"total", d.t(k), t.Total})
	if !d.collects() {
		return out
	}
	if t.Paid != 0 {
		out = append(out, sum{"line", d.t("paid"), -t.Paid})
	}
	if t.LateFee != 0 {
		n := d.t("lateFee")
		n.A += " " + d.loc.Percent(t.LateFeePercent)
		if n.B != "" {
			n.B += " " + d.alt.Percent(t.LateFeePercent)
		}
		out = append(out, sum{"line", n, t.LateFee})
	}
	if t.Paid != 0 || t.LateFee != 0 {
		out = append(out, sum{"balance", d.t("balance"), max(t.Balance, 0)})
	}
	return out
}

// collects reports whether the document asks for money.
func (d *D) collects() bool {
	return d.inv.Kind == invoice.KindInvoice && d.inv.Status != invoice.Cancelled
}

// headline is the figure that matters most: what is owed now, or the total.
func (d *D) headline() (text, int64) {
	switch {
	case d.inv.Kind == invoice.KindCreditNote:
		return d.t("totalCredit"), d.tot.Total
	case d.collects() && d.status != invoice.Paid:
		return d.t("amountDue"), max(d.tot.Balance, 0)
	}
	return d.t("total"), d.tot.Total
}

// qrText is the tax authority's QR payload, or "" when the document needs none.
func (d *D) qrText() string {
	if d.org.VATID == "" || !d.inv.Taxed() || d.inv.Kind == invoice.KindQuote {
		return ""
	}
	return vat.Payload(d.org.Name, d.org.VATID, d.inv.Currency, d.tot.Total, d.tot.Tax, d.inv.IssueDate)
}

func (d *D) qr(size float64, c draw.Color) node {
	payload := d.qrText()
	if payload == "" {
		return nil
	}
	code, err := qr.Encode(payload, qr.M)
	if err != nil {
		return nil
	}
	return &drawing{w: size, h: size, fn: func(p *painter, x, y, w float64) {
		l := p.left(x, size)
		m := size / float64(code.Size)
		var segs []draw.Seg
		for r := range code.Size {
			for c := 0; c < code.Size; c++ {
				if !code.Black(c, r) {
					continue
				}
				from := c
				for c+1 < code.Size && code.Black(c+1, r) {
					c++
				}
				segs = append(segs, draw.Rect(l+float64(from)*m, y+float64(r)*m, float64(c-from+1)*m, m*1.02, 0)...)
			}
		}
		p.add(draw.Path{Segs: segs, Fill: &c})
	}}
}

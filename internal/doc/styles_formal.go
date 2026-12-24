package doc

import (
	"math"
	"strings"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
)

// ---- tax form ----

// formRow is a boxed line: label, value and, in bilingual documents, the
// label again in the other language at the far end.
func (d *D) formRow(t text, values ...node) []node {
	lab := look{size: 7.4, color: &d.soft}
	row := []node{d.label(t.A, lab), vstack(0, values...)}
	if d.bi {
		row = append(row, d.label(t.B, lab.with(end)))
	}
	return row
}

func (d *D) formTable(rows [][]node, labelW float64) *table {
	t := &table{padX: 6, padY: 3.6, rows: rows}
	t.widths = func(w float64) []float64 {
		if d.bi {
			return []float64{labelW, w - 2*labelW, labelW}
		}
		return []float64{labelW, w - labelW}
	}
	t.paintRow = func(p *painter, x, y, w, h float64, i int, last bool, _ []float64) {
		if !last {
			p.hline(x, y+h, w, .5, d.line)
		}
	}
	return t
}

func taxForm(d *D) sheet {
	const m = 34.0
	cw := d.pw - 2*m
	strong, _ := on(d.accent)
	bold := look{weight: 600}
	soft := look{size: 7.6, color: &d.soft, leading: 1.4}
	edge := d.accentText

	// Company, in one language on each side of the logo when bilingual.
	sp := d.sellerParty()
	side := func(name, addr string, a align) node {
		return vstack(1.5, d.words(name, look{size: 12, weight: 700, al: a}), d.words(addr, soft.with(a)))
	}
	contact := d.label(d.contactLine(sp), soft)
	var head node
	if d.bi && sp.name.B != "" {
		logo := d.logoNode(90, 46)
		if isNil(logo) {
			logo = d.mark(40, 4, d.accent, d.onAccent)
		}
		head = vstack(3, hstack(16, flex(1, side(sp.name.A, sp.address.A, start)), auto(logo), flex(1, side(sp.name.B, sp.address.B, end))),
			place(center, contact))
	} else {
		logo := d.logoNode(130, 46)
		if isNil(logo) {
			logo = d.mark(40, 4, d.accent, d.onAccent)
		}
		head = hstack(16, flex(1, vstack(1.5, side(sp.name.A, sp.address.A, start), contact)), auto(logo))
	}
	bar := panel(7, 10, 0, d.accent, hstack(10, flex(1, nil), auto(d.inline(d.title(), look{size: 13, weight: 700, color: &strong})), flex(1, place(end, d.solidChip(7.6, 2))).middle()))

	val := look{size: 8.4, weight: 600}
	var facts [][]node
	for _, f := range d.facts() {
		v := []node{d.label(f.value, val)}
		if len(f.subs) > 0 {
			v = append(v, d.label(strings.Join(f.subs, "   "), look{size: 7.2, color: &d.soft}))
		}
		facts = append(facts, d.formRow(f.label, v...))
	}
	cur := text{A: d.inv.Currency}
	if s := d.loc.Symbol(d.inv.Currency); s != d.inv.Currency {
		cur.A += " (" + s + ")"
	}
	facts = append(facts, d.formRow(d.t("currency"), d.label(cur.A, val)))
	var factBox node = outlined(0, 0, 0, .8, edge, d.formTable(facts, 88))
	if q := d.qr(76, d.ink); !isNil(q) {
		factBox = hstack(12, flex(1, factBox), auto(outlined(6, 6, 0, .8, edge, q)))
	}

	box := func(title text, pt party) node {
		rows := [][]node{d.formRow(d.t("name"), d.words(pt.name.A, bold), d.words(pt.name.B, bold))}
		if !pt.address.empty() {
			rows = append(rows, d.formRow(d.t("address"), d.words(pt.address.A, look{}), d.words(pt.address.B, look{})))
		}
		if pt.tax != "" {
			rows = append(rows, d.formRow(d.t("vatNo"), d.label(format.LTR(pt.tax), bold)))
		}
		if pt.phone != "" {
			rows = append(rows, d.formRow(d.t("phone"), d.label(format.LTR(pt.phone), look{})))
		}
		if pt.email != "" {
			rows = append(rows, d.formRow(d.t("email"), d.label(format.LTR(pt.email), look{})))
		}
		lw := 62.0
		if d.bi {
			lw = 50
		}
		return outlined(0, 0, 0, .8, edge, vstack(0, panel(4, 6, 0, d.tint, d.inline(title, look{size: 8, weight: 700, color: &d.accentText})), d.formTable(rows, lw)))
	}
	parties := hstack(10, flex(1, box(d.t("seller"), sp)), flex(1, box(d.toBuyer(), d.clientParty())))
	equalize(parties, cw)

	items := d.items(itemLook{head: look{size: 7.4, weight: 600, color: &strong}, title: look{size: 8, weight: 600}, desc: look{size: 7.4, color: &d.soft, leading: 1.4},
		num: look{size: 8}, total: look{size: 8, weight: 600}, padX: 5, padY: 5, headPad: 4.5, headFill: &d.accent, index: true, full: true, grid: &d.line})
	items.tailGap = 10
	sums := d.formSums(edge, strong)
	words := d.inWords(look{size: 7.4, color: &d.soft}, look{size: 8.4, weight: 600, leading: 1.5})
	if !isNil(words) {
		words = outlined(7, 8, 0, .8, edge, words)
	}
	lab := look{size: 7.6, weight: 600, color: &d.accentText}
	items.tail = hstack(12, flex(1, vstack(10, words, d.payInfo(lab, look{size: 8}))), fixed(262, sums))

	keys := []string{"signature", "stamp"}
	if d.inv.Kind == invoice.KindInvoice {
		keys = []string{"signature", "stamp", "received"}
	}
	return sheet{start: m, end: m, top: 32, nextTop: 32, bottom: 40, running: d.carry(look{size: 7.6, color: &d.soft}, d.line),
		body: []node{head, space(12), bar, space(10), factBox, space(10), parties, space(12), items,
			space(14), d.received(lab, look{size: 7.6, color: &d.soft}, look{size: 8}, d.line), space(12), d.notes(lab, look{size: 8})},
		foot: d.signatures(look{size: 7.6, color: &d.soft}, d.ink, keys...), footGap: 16,
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-27, page, pages, "", look{size: 7.4, color: &d.soft})
		}}
}

func (d *D) toBuyer() text {
	if d.inv.Kind == invoice.KindInvoice {
		return d.t("buyer")
	}
	return d.toLabel()
}

// formSums boxes the totals, one cell per language.
func (d *D) formSums(edge, strong draw.Color) node {
	t := &table{padX: 7, padY: 4.5}
	rows := d.sums()
	var figs []*textNode
	wide := 0.0
	for _, s := range rows {
		l, v, txt := look{size: 8, color: &d.soft}, look{size: 8.4, weight: 600}, d.amount(s.value)
		if s.kind != "line" {
			l = look{size: 8.6, weight: 700}
			v = look{size: 10.5, weight: 700}
			txt = d.money(s.value)
		}
		if s.kind == "total" {
			l, v = l.in(strong), v.in(strong)
		}
		n := d.label(txt, v.with(end))
		figs = append(figs, n)
		wide = max(wide, n.natural())
		row := []node{d.label(s.label.A, l)}
		if d.bi {
			row = append(row, d.label(s.label.B, l.with(end)))
		}
		t.rows = append(t.rows, append(row, n))
	}
	t.widths = func(w float64) []float64 {
		v := wide + 14
		if d.bi {
			return []float64{(w - v) / 2, (w - v) / 2, v}
		}
		return []float64{w - v, v}
	}
	t.paintRow = func(p *painter, x, y, w, h float64, i int, last bool, cols []float64) {
		if rows[i].kind == "total" {
			p.rect(x, y, w, h, 0, d.accent)
		} else if i > 0 {
			p.hline(x, y, w, .5, d.line)
		}
	}
	return outlined(0, 0, 0, .8, edge, t)
}

// ---- letterhead ----

func letterhead(d *D) sheet {
	const m = 62.0
	cw := d.pw - 2*m
	sp := d.sellerParty()
	soft := look{size: 8.6, color: &d.soft, leading: 1.45}
	lab := look{size: 8.4, color: &d.soft}
	head := vstack(3, place(center, d.logoNode(170, 46)), space(3),
		d.words(sp.name.A, look{size: 21, weight: 600, color: &d.accentText, al: center, leading: 1.2}),
		d.words(sp.name.B, look{size: 15, weight: 400, color: &d.accentText, al: center, leading: 1.25}),
		d.words(oneLine(sp.address.A), soft.with(center)), d.words(oneLine(sp.address.B), soft.with(center)),
		d.label(d.contactLine(sp), soft.with(center)), place(center, d.taxLine(sp, soft)))
	rules := vstack(1.6, rule(1.6, d.accent), rule(.5, d.accent))

	title := vstack(5, d.stacked(d.title(), look{size: 16, weight: 600, al: center}, look{size: 14, color: &d.soft}), place(center, d.chip(8, 0)))
	info := hstack(40, flex(1, vstack(4, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 11.5, weight: 600}, name2: look{size: 10.5}, text: soft, gap: 1}))),
		flex(1, d.factRows(d.facts(), 5, lab, look{size: 9, weight: 600})))

	items := d.items(itemLook{head: look{size: 8.4, weight: 600}, title: look{size: 9.2, weight: 600}, desc: look{size: 8.6, color: &d.soft, leading: 1.45},
		num: look{size: 9}, total: look{size: 9}, padX: 7, padY: 6.5, headPad: 5, flush: true, headTop: 1, headBottom: .5, headLine: d.ink, facing: true})
	items.tailGap = 2
	double := func(n node) node {
		return vstack(5, rule(.6, d.ink), n, vstack(1.4, rule(.6, d.ink), rule(.6, d.ink)))
	}
	items.tail = vstack(12, rule(.5, d.ink), hstack(30, flex(1, vstack(12, hstack(14, auto(d.qr(66, d.ink)), flex(1, d.payInfo(look{size: 8.6, weight: 600}, look{size: 8.4}))), d.inWords(lab, look{size: 9, leading: 1.5}))),
		fixed(216, d.sumRows(sumLook{line: look{size: 9}, total: look{size: 10, weight: 600}, totalV: look{size: 13, weight: 700}, balance: look{size: 10, weight: 600}, balV: look{size: 12, weight: 700}, gap: 5, totalBox: double}))))
	return sheet{start: m, end: m, top: 44, nextTop: 44, bottom: 58, running: d.carry(look{size: 8.4, color: &d.soft}, d.line),
		body: []node{head, space(12), rules, space(24), title, space(20), info, space(24), items,
			space(20), d.received(look{size: 9, weight: 600}, lab, look{size: 8.8}, d.line),
			space(18), d.notes(look{size: 8.8, weight: 600}, look{size: 8.8})},
		foot: d.signatures(lab, d.ink, "signature", "stamp"), footGap: 20,
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-40, page, pages, d.t("thanks").A, look{size: 8.2, color: &d.soft})
		}}
}

func oneLine(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' })
	sep := ", "
	if hasArabic(s) {
		sep = "، "
	}
	for i := range parts {
		parts[i] = strings.TrimRight(strings.TrimSpace(parts[i]), ",،")
	}
	return strings.Join(parts, sep)
}

// ---- heritage ----

// tilework fills a band with the star-and-cross pattern: eight-pointed stars
// touching tip to tip, leaving crosses of the ground colour between them.
func (d *D) tilework(p *painter, y, h, r float64, star, inner draw.Color) {
	step := 2 * r
	notch := r * math.Cos(math.Pi/4) / math.Cos(math.Pi/8)
	shape := func(cx, cy, k float64) []draw.Seg {
		pts := make([]draw.Point, 16)
		for i := range pts {
			rad := r * k
			if i%2 == 1 {
				rad = notch * k
			}
			s, c := math.Sincos(float64(i) * math.Pi / 8)
			pts[i] = draw.Point{X: cx + rad*c, Y: min(max(cy+rad*s, y), y+h)}
		}
		return draw.Poly(pts...)
	}
	n := int(math.Ceil(p.page.W/step)) + 1
	off := (p.page.W - float64(n)*step) / 2
	var a, b []draw.Seg
	for j := range int(math.Ceil(h/step)) + 1 {
		cy := y + r + float64(j)*step
		if cy-r >= y+h {
			break
		}
		for i := range n + 1 {
			cx := off + (float64(i)+.5)*step
			a = append(a, shape(cx, cy, .96)...)
			b = append(b, shape(cx, cy, .52)...)
		}
	}
	p.add(draw.Path{Segs: a, Fill: &star})
	p.add(draw.Path{Segs: b, Fill: &inner})
}

// ornament is a single star between two lines.
func (d *D) ornament(c, ln draw.Color) node {
	return &drawing{h: 9, fn: func(p *painter, x, y, w float64) {
		mid := p.left(x, w) + w/2
		cy := y + 4.5
		p.add(draw.Path{Segs: draw.Rect(mid-3, cy-3, 6, 6, 0), Fill: &c})
		p.add(draw.Path{Segs: draw.Poly(draw.Point{X: mid, Y: cy - 4.24}, draw.Point{X: mid + 4.24, Y: cy}, draw.Point{X: mid, Y: cy + 4.24}, draw.Point{X: mid - 4.24, Y: cy}), Fill: &c})
		p.hline(x, cy, w/2-11, .7, ln)
		p.hline(x+w/2+11, cy, w/2-11, .7, ln)
	}}
}

func heritage(d *D) sheet {
	const m = 52.0
	cw := d.pw - 2*m
	g := hex(gold)
	gt := hex("#8a6a1f")
	soft := look{size: 8.6, color: &d.soft, leading: 1.45}
	lab := look{size: 8.6, color: &gt}
	head := hstack(24,
		flex(1, hstack(12, auto(d.logoNode(100, 46)), flex(1, d.partyNode(d.sellerParty(), partyLook{name: look{size: 14, weight: 700, color: &d.accentText, leading: 1.25}, name2: look{size: 12, color: &d.accentText}, text: soft, gap: 2})))),
		auto(vstack(4, d.stacked(d.title(), look{fam: d.display, size: 33, weight: 500, color: &d.accentText, leading: 1.1, al: end}, look{fam: d.display, size: 22, weight: 500, color: &gt, leading: 1.1}),
			place(end, d.chip(8, 0)))))
	client := vstack(3, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 12, weight: 700}, name2: look{size: 11}, text: soft, gap: 1}))
	info := hstack(32, flex(1, client), flex(1, d.factRows(d.facts(), 5, lab, look{size: 9, weight: 600})))

	items := d.items(itemLook{head: look{size: 8.8, weight: 700, color: &d.accentText}, title: look{size: 9.2, weight: 600}, desc: look{size: 8.6, color: &d.soft, leading: 1.45},
		num: look{size: 9, color: &d.soft}, total: look{size: 9, weight: 600}, padX: 8, padY: 7, headPad: 5.5, flush: true, headTop: 1, headBottom: 1, headLine: g, rowLine: &d.line, rowW: .5, lastLine: true, facing: true})
	strong, _ := on(d.accent)
	items.tailGap = 14
	items.tail = hstack(28, flex(1, vstack(12, d.qrCaption(74, soft), d.inWords(lab, look{size: 9, leading: 1.5}))),
		fixed(232, d.sumRows(sumLook{line: look{size: 9, color: &d.soft}, lineV: look{size: 9}, padX: 12,
			total: look{size: 11, weight: 700, color: &strong}, totalV: look{size: 15, weight: 700, color: &strong},
			balance: look{size: 10, weight: 700, color: &d.accentText}, balV: look{size: 12, weight: 700, color: &d.accentText}, gap: 5,
			totalBox: func(n node) node {
				return panel(2.5, 2.5, 0, g, panel(7, 9.5, 0, d.accent, n))
			}})))
	star, inner := draw.Mix(d.accent, draw.White, .13), draw.Mix(g, d.accent, .12)
	ground := d.accent
	return sheet{start: m, end: m, top: 70, nextTop: 44, bottom: 60, running: d.carry(look{size: 8.4, color: &d.soft}, g),
		body: []node{head, space(16), d.ornament(g, g), space(16), info, space(22), items,
			space(20), d.received(lab, look{size: 8.4, color: &d.soft}, look{size: 8.8}, g),
			space(18), pairUp(28, d.payInfo(lab, look{size: 8.8}), d.notes(lab, look{size: 8.8}))},
		under: func(p *painter, page int) {
			h := 40.0
			if page > 1 {
				h = 20
			}
			p.rect(0, 0, d.pw, h, 0, ground)
			d.tilework(p, 0, h, 10, star, inner)
			p.rect(0, h, d.pw, 2, 0, g)
			p.rect(0, d.ph-20, d.pw, 20, 0, ground)
			d.tilework(p, d.ph-20, 20, 10, star, inner)
			p.rect(0, d.ph-22, d.pw, 2, 0, g)
		},
		over: func(p *painter, page, pages int) {
			l := look{size: 8.4, color: &d.soft}
			d.inline(d.t("thanks"), l.with(center)).paint(p, m, d.ph-43, cw)
			if pages > 1 {
				d.pageLabel(page, pages, l.with(end)).paint(p, m, d.ph-43, cw)
			}
		}}
}

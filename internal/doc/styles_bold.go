package doc

import (
	"math"
	"strings"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
)

// ---- sidebar ----

func sidebar(d *D) sheet {
	const sw, sp, m = 184.0, 18.0, 32.0
	strong, quiet := on(d.accent)
	seller := d.sellerParty()
	soft := look{size: 8, color: &quiet, leading: 1.5, weight: 300}
	lab := look{size: 7.6, color: &quiet, weight: 300}
	val := look{size: 9.4, color: &strong, weight: 600}

	mark := node(d.plate(sw-2*sp-14, 44, 6))
	if d.logo == nil {
		mark = d.mark(42, 21, strong, d.accent)
	}
	top := []node{mark, space(2), d.partyNode(seller, partyLook{name: look{size: 13, weight: 700, color: &strong, leading: 1.3}, name2: look{size: 11, color: &strong}, text: soft, gap: 4}), space(8), rule(.6, draw.Mix(d.accent, strong, .35)), space(2)}
	for _, f := range d.facts() {
		top = append(top, d.factColumn(f, lab, val))
	}
	side := vstack(10, top...)
	var low node = d.payInfo(lab, look{size: 7.5, color: &strong, weight: 400, leading: 1.5})
	inBody := false
	if !isNil(low) && side.height(sw-2*sp)+low.height(sw-2*sp)+110 > d.ph {
		inBody = true
	}

	bl := look{size: 7.8, color: &d.soft, weight: 300}
	hl, amt := d.headline()
	bodyW := d.pw - sw - 2*m
	head := vstack(14,
		hstack(12, flex(1, d.stacked(d.title(), look{size: 25, weight: 700, color: &d.accentText, leading: 1.2}, look{size: 16, weight: 300, color: &d.soft})), auto(d.chip(8, 9)).middle()),
		hstack(18, flex(1.25, vstack(3, d.inline(d.toLabel(), bl), d.partyNode(d.clientParty(), partyLook{name: look{size: 11, weight: 600}, name2: look{size: 10}, text: look{size: 8.2, color: &d.soft, weight: 300, leading: 1.5}, gap: 1}))),
			flex(1, vstack(2, d.inline(hl, bl.with(end)), d.shrink(d.money(amt), look{size: 16, weight: 600, color: &d.accentText, al: end})))),
	)
	items := d.items(itemLook{head: look{size: 7.6, weight: 600, color: &d.accentText}, title: look{size: 8.4, weight: 600}, desc: look{size: 7.8, weight: 300, color: &d.soft, leading: 1.45},
		num: look{size: 8.2, color: &d.soft}, total: look{size: 8.2, weight: 600}, padX: 5, padY: 7.5, headPad: 5, flush: true, headBottom: 1.2, headLine: d.accent, rowLine: &d.line, rowW: .5, lastLine: true})
	items.tailGap = 14
	items.tail = hstack(16, flex(1, vstack(10, d.qrCaption(70, bl))), fixed(212, d.sumRows(sumLook{line: look{size: 8.2, color: &d.soft}, lineV: look{size: 8.2}, gap: 6, padX: 10,
		total: look{size: 9, weight: 600, color: &strong}, totalV: look{size: 13, weight: 700, color: &strong}, balance: look{size: 8.6, weight: 600, color: &d.accentText}, balV: look{size: 11, weight: 700, color: &d.accentText},
		totalBox:   func(n node) node { return panel(7, 10, 6, d.accent, n) },
		balanceBox: func(n node) node { return panel(5, 10, 6, d.tint, n) }})))
	body := []node{head, space(24), items, space(14), d.inWords(bl, look{size: 8.4}), space(16),
		d.received(look{size: 8.2, weight: 600, color: &d.accentText}, bl, look{size: 8}, d.line), space(16), d.notes(look{size: 8.2, weight: 600, color: &d.accentText}, look{size: 8.4, weight: 300})}
	if inBody {
		body = append(body, space(14), d.payInfo(look{size: 8.2, weight: 600, color: &d.accentText}, look{size: 8.4}))
	}
	return sheet{start: sw + m, end: m, top: 46, nextTop: 40, bottom: 52, body: body, running: d.carry(look{size: 7.8, color: &d.soft}, d.line),
		under: func(p *painter, page int) {
			p.rect(0, 0, sw, d.ph, 0, d.accent)
			if page == 1 {
				side.paint(p, sp, 44, sw-2*sp)
				if !inBody && !isNil(low) {
					low.paint(p, sp, d.ph-44-low.height(sw-2*sp), sw-2*sp)
				}
			}
		},
		over: func(p *painter, page, pages int) {
			d.foot(p, sw+m, bodyW, d.ph-36, page, pages, d.t("thanks").A, look{size: 7.6, weight: 300, color: &d.soft})
		}}
}

// ---- headline ----

func headline(d *D) sheet {
	const m = 44.0
	cw := d.pw - 2*m
	lab := look{size: 8, color: &d.soft}
	txt := look{size: 8.4, color: &d.soft, leading: 1.5}
	facts := d.facts()
	top := hstack(20,
		flex(1, hstack(10, auto(d.logoNode(130, 34)).middle(), flex(1, d.stackedWords(d.sellerParty().name, look{size: 12, weight: 600}, look{size: 10, color: &d.soft})).middle())),
		auto(vstack(1, d.inline(d.title(), look{size: 12, weight: 600, al: end}), d.label(d.number(), look{size: 9, color: &d.soft, al: end}))))
	hl, amt := d.headline()
	when := ""
	if f := facts[len(facts)-1]; f.key == "due" || f.key == "expiry" {
		when = f.label.A + " " + f.value
	}
	hero := vstack(0,
		hstack(12, flex(1, d.inline(hl, look{size: 11, weight: 600})), auto(d.label(when, look{size: 11, color: &d.soft, al: end})), auto(d.chip(8.4, 10)).middle()),
		d.fit(d.money(amt), look{weight: 800, color: &d.accentText, leading: 1.28}, cw, 84))
	var cols []col
	cols = append(cols, flex(1.3, vstack(3, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 9.6, weight: 600}, name2: look{size: 9}, text: txt, gap: 1}))),
		flex(1.3, vstack(3, d.inline(d.t("from"), lab), d.partyNode(d.sellerParty(), partyLook{name: look{size: 9.6, weight: 600}, name2: look{size: 9}, text: txt, gap: 1}))))
	var dates []node
	for _, f := range facts[1:] {
		dates = append(dates, d.factColumn(f, lab, look{size: 9.6, weight: 600}))
	}
	cols = append(cols, flex(1, vstack(8, dates...)))
	items := d.items(itemLook{head: lab, title: look{size: 9, weight: 600}, desc: look{size: 8, color: &d.soft, leading: 1.45}, num: look{size: 8.6, color: &d.soft}, total: look{size: 8.8, weight: 600},
		padX: 7, padY: 8, headPad: 6, flush: true, headBottom: 2, headLine: d.accent, rowLine: &d.line, rowW: .6, facing: true})
	items.tailGap = 0
	items.tail = vstack(12, rule(2, d.accent), hstack(28, flex(1, vstack(10, d.qrCaption(76, lab), d.inWords(lab, txt.in(d.ink)))),
		fixed(236, d.sumRows(sumLook{line: look{color: &d.soft}, lineV: look{}, total: look{size: 11, weight: 800}, totalV: look{size: 13, weight: 800}, balance: look{size: 10, weight: 600, color: &d.accentText}, balV: look{size: 12, weight: 800, color: &d.accentText}, gap: 7}))))
	strong, quiet := on(d.accent)
	pay := d.payInfo(look{size: 8, color: &quiet}, look{size: 9, weight: 400, color: &strong})
	if !isNil(pay) {
		pay = panel(16, 18, 12, d.accent, abreast(24, pay))
	}
	return sheet{start: m, end: m, top: 40, nextTop: 38, bottom: 52, running: d.carry(look{size: 8, color: &d.soft}, d.line),
		body: []node{top, space(34), hero, space(14), rule(.6, d.line), space(14), hstack(22, cols...), space(26), items,
			space(20), d.received(lab, lab, look{size: 8.4}, d.line), space(18), pay, space(16), d.notes(lab, look{size: 8.6})},
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-36, page, pages, d.t("thanks").A, look{size: 7.8, color: &d.soft})
		}}
}

// ---- atelier ----

func atelier(d *D) sheet {
	const m = 66.0
	cw := d.pw - 2*m
	c := look{al: center}
	soft := look{size: 8.6, color: &d.soft, leading: 1.45, al: center}
	lab := look{size: 8.6, color: &d.accentText}
	sp := d.sellerParty()
	head := vstack(2, place(center, d.logoNode(150, 44)), space(2),
		d.words(sp.name.A, c.sized(12).heavy(600)), d.words(sp.name.B, c.sized(11.5)), space(12),
		d.stacked(d.title(), look{size: 38, color: &d.accentText, leading: 1.12, al: center}, look{size: 26, color: &d.soft, leading: 1.1}),
		space(2), d.label(d.number(), c.sized(10).in(d.soft)), space(3), place(center, d.chip(8, 8)))
	var cols []col
	cp := d.clientParty()
	cols = append(cols, flex(1.4, vstack(2, d.inline(d.toLabel(), lab), d.stackedWords(cp.name, look{size: 11, weight: 600}, look{size: 10.5}), d.words(cp.address.A, soft.with(start)), d.words(cp.address.B, soft.with(start)),
		d.label(strings.Join(cp.contacts(), "\n"), soft.with(start)), d.taxLine(cp, soft.with(start)))))
	for i, f := range d.facts()[1:] {
		a := center
		if i == len(d.facts())-2 {
			a = end
		}
		cols = append(cols, flex(1, d.factColumn(f, lab.with(a), look{size: 10, al: a})))
	}
	thin := draw.Mix(d.accent, draw.White, .6)
	items := d.items(itemLook{head: lab, title: look{size: 9.6, weight: 600}, desc: look{size: 8.8, color: &d.soft, leading: 1.4}, num: look{size: 9, color: &d.soft}, total: look{size: 9.4},
		padX: 8, padY: 9, headPad: 6, flush: true, headBottom: .7, headLine: thin, rowLine: &d.line, rowW: .5, rowDash: []float64{.1, 3}, lastLine: false, facing: true})
	items.tailGap = 6
	t := d.sums()
	var lines []node
	for _, s := range t {
		switch s.kind {
		case "line":
			lines = append(lines, d.spans(center, s.label.A+"  ", look{size: 9, color: &d.soft}, d.amount(s.value), look{size: 9}, d.second("\u2002", s.label.B), look{size: 9, color: &d.soft}))
		case "total":
			lines = append(lines, space(4), d.inline(s.label, lab.with(center)), d.shrink(d.money(s.value), look{size: 25, color: &d.accentText, leading: 1.25, al: center}), space(2))
		default:
			lines = append(lines, d.inline(s.label, lab.with(center)), d.label(d.money(s.value), look{size: 15, weight: 600, al: center}))
		}
	}
	items.tail = vstack(14, rule(.7, thin), vstack(2, lines...), d.inWordsCentered(soft.in(d.ink)))
	qr := d.qr(66, d.ink)
	low := hstack(24, flex(1, d.payInfo(lab, look{size: 8.8})), flex(1, d.notes(lab, look{size: 8.8})), auto(qr))
	return sheet{start: m, end: m, top: 58, nextTop: 50, bottom: 66, running: d.carry(look{size: 8.4, color: &d.soft}, thin),
		body: []node{head, space(26), rule(.7, thin), space(12), hstack(16, cols...), space(26), items,
			space(22), d.received(lab, look{size: 8.4, color: &d.soft}, look{size: 8.8}, thin), space(18)},
		foot: low, footGap: 18,
		under: func(p *painter, page int) {
			// A fine frame with stepped corners.
			const o, s = 20.0, 9.0
			pts := []draw.Point{{X: o + s, Y: o}, {X: d.pw - o - s, Y: o}, {X: d.pw - o - s, Y: o + s}, {X: d.pw - o, Y: o + s}, {X: d.pw - o, Y: d.ph - o - s}, {X: d.pw - o - s, Y: d.ph - o - s}, {X: d.pw - o - s, Y: d.ph - o},
				{X: o + s, Y: d.ph - o}, {X: o + s, Y: d.ph - o - s}, {X: o, Y: d.ph - o - s}, {X: o, Y: o + s}, {X: o + s, Y: o + s}}
			a := d.accent
			p.add(draw.Path{Segs: draw.Poly(pts...), Stroke: &a, Width: .8})
			p.frame(o+3.5+s, o+3.5+s, d.pw-2*(o+3.5+s), d.ph-2*(o+3.5+s), 0, .3, thin)
		},
		over: func(p *painter, page, pages int) {
			l := look{size: 8.2, color: &d.soft, al: center}
			s := strings.Join(sp.contacts(), "   ")
			if sp.address.A != "" {
				s = oneLine(sp.address.A) + "   " + s
			}
			if pages > 1 {
				d.pageLabel(page, pages, l.with(end)).paint(p, m, d.ph-52, cw)
			}
			if b := d.label(s, l); b != nil && b.natural() < cw-50 {
				b.paint(p, m, d.ph-52, cw)
			} else if b := d.label(strings.Join(sp.contacts(), "   "), l); b != nil {
				b.paint(p, m, d.ph-52, cw)
			}
		}}
}

// second isolates text in the other language, after a separator.
func (d *D) second(sep, s string) string {
	if s == "" {
		return ""
	}
	return sep + d.alt.Lang.Isolate(s)
}

func (d *D) inWordsCentered(l look) node {
	if !d.org.AmountInWords {
		return nil
	}
	v := d.tot.Total
	b := ""
	if d.bi {
		b = d.alt.InWords(v, d.inv.Currency)
	}
	return vstack(1, d.words(d.loc.InWords(v, d.inv.Currency), l.with(center)), d.words(b, l.with(center)))
}

// ---- payment slip ----

func stub(d *D) sheet {
	const m = 44.0
	cw := d.pw - 2*m
	lab := look{size: 8, color: &d.soft}
	small := look{size: 8.3, color: &d.soft, leading: 1.45}
	strong, _ := on(d.accent)
	hl, amt := d.headline()

	// Account summary, as utilities print it.
	var rows [][]node
	for _, f := range d.facts() {
		rows = append(rows, []node{d.inline(f.label, lab), vstack(0, append([]node{d.label(f.value, look{weight: 600, al: end})}, d.subs(f, lab.with(end))...)...)})
	}
	summary := &table{padX: 9, padY: 4.5, rows: rows, widths: func(w float64) []float64 { return []float64{w * .5, w * .5} }}
	summary.paintRow = func(p *painter, x, y, w, h float64, i int, last bool, _ []float64) {
		p.hline(x, y+h, w, .5, d.line)
	}
	box := outlined(0, 0, 0, .9, d.accent, vstack(0, panel(5.5, 9, 0, d.accent, d.stacked(d.title(), look{size: 11.5, weight: 700, color: &strong}, look{size: 10, color: &strong})), summary,
		panel(7, 9, 0, d.tint, d.sumRow(hl, d.money(amt), look{size: 8.6, weight: 600, color: &d.accentText}, look{size: 13, weight: 700, color: &d.accentText}))))
	head := hstack(28,
		flex(1, vstack(22, hstack(12, auto(d.mark(38, 0, d.accent, d.onAccent)), flex(1, d.partyNode(d.sellerParty(), partyLook{name: look{size: 13, weight: 700}, name2: look{size: 11, color: &d.soft}, text: small, gap: 1}))),
			vstack(3, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 11, weight: 600}, name2: look{size: 10, color: &d.soft}, text: small, gap: 1})), place(start, d.chip(8, 0)))),
		fixed(238, box))
	items := d.items(itemLook{head: look{size: 8, weight: 600, color: &d.accentText}, title: look{weight: 600}, desc: look{size: 8, color: &d.soft, leading: 1.45}, num: look{color: &d.soft}, total: look{weight: 600},
		padX: 8, padY: 6.5, headPad: 5, headTop: .9, headBottom: .9, headLine: d.accent, rowLine: &d.line, rowW: .5, lastLine: true, facing: true})
	items.tailGap = 10
	items.tail = hstack(28, flex(1, vstack(8, d.qrCaption(70, lab), d.inWords(lab, look{size: 8.4}))),
		fixed(236, d.sumRows(sumLook{line: look{color: &d.soft}, lineV: look{}, total: look{size: 10, weight: 700}, totalV: look{size: 13, weight: 700}, balance: look{size: 10, weight: 700, color: &d.accentText}, balV: look{size: 13, weight: 700, color: &d.accentText}, gap: 6, padX: 8,
			totalBox: func(n node) node { return vstack(5, rule(.9, d.accent), inset(0, 8, n)) }})))
	s := sheet{start: m, end: m, top: 42, nextTop: 38, bottom: 46, running: d.carry(look{size: 8, color: &d.soft}, d.line),
		body: []node{head, space(24), items, space(16), d.received(lab, lab, look{size: 8.4}, d.line), space(14)},
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-32, page, pages, "", look{size: 7.8, color: &d.soft})
		}}
	if !d.collects() || d.tot.Balance <= 0 {
		s.body = append(s.body, d.notes(lab, look{size: 8.6}))
		return s
	}
	s.body = append(s.body, d.notes(lab, look{size: 8.6}))

	cell := func(t text, v string, w look) node {
		return vstack(3, d.inline(t, look{size: 7.6, color: &d.soft}), outlined(6, 8, 0, .8, d.ink, d.shrink(v, w)))
	}
	blank := func(key string) node {
		return vstack(13, d.inline(d.t(key), look{size: 7.6, color: &d.soft}), rule(.6, d.ink))
	}
	facts := d.facts()
	due := facts[len(facts)-1]
	s.footGap = 14
	s.foot = vstack(12, d.cutLine(), hstack(24,
		flex(1.15, vstack(7, d.stackedWords(d.sellerParty().name, look{size: 11, weight: 700}, look{size: 9.6, color: &d.soft}), d.payInfo(lab, look{size: 8.3}))),
		flex(1.4, vstack(9, hstack(10, flex(1, cell(facts[0].label, facts[0].value, look{size: 9.4, weight: 600})), flex(1, cell(due.label, due.value, look{size: 9.4, weight: 600}))),
			cell(hl, d.money(amt), look{size: 14, weight: 700}), hstack(14, flex(1, blank("method")), flex(1, blank("reference")), flex(1, blank("date")))))))
	return s
}

func (d *D) subs(f field, l look) []node {
	var out []node
	for _, s := range f.subs {
		out = append(out, d.label(s, l))
	}
	return out
}

// cutLine is a dashed line with scissors and an instruction.
func (d *D) cutLine() node {
	t := d.inline(d.t("detach"), look{size: 7.6, color: &d.soft, al: center})
	return &drawing{h: 12, fn: func(p *painter, x, y, w float64) {
		cy := y + 6
		tw := t.natural() + 20
		p.hline(0, cy, x+w/2-tw/2, .8, d.soft, 4, 3)
		p.hline(x+w/2+tw/2, cy, d.pw-(x+w/2+tw/2), .8, d.soft, 4, 3)
		t.paint(p, x, cy-t.height(w)/2, w)
		// Scissors, cutting along the line.
		sx := x + 6
		ink := d.ink
		pt := func(a, b float64) draw.Point { return draw.Point{X: p.left(sx+a, 0), Y: cy + b} }
		p.rect(sx-7, cy-6, 21, 12, 0, draw.White)
		for _, k := range []float64{1, -1} {
			c := pt(-3, 3.1*k)
			p.add(draw.Path{Segs: draw.Circle(c.X, c.Y, 2.1), Stroke: &ink, Width: .9})
			p.add(draw.Path{Segs: draw.Polyline(pt(-1.2, 2*k), pt(11, -3.4*k)), Stroke: &ink, Width: 1.1, Round: true})
		}
	}}
}

// ---- ledger ----

func ledger(d *D) sheet {
	const m = 30.0
	cw := d.pw - 2*m
	lab := look{size: 7.2, color: &d.soft}
	small := look{size: 7.4, color: &d.soft, leading: 1.35}
	head := hstack(18,
		flex(1.1, hstack(9, auto(d.mark(30, 3, d.accent, d.onAccent)), flex(1, d.partyNode(d.sellerParty(), partyLook{name: look{size: 10.5, weight: 700}, name2: look{size: 9, color: &d.soft}, text: small})))),
		flex(1, vstack(1, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 9, weight: 700}, name2: look{size: 8.4, color: &d.soft}, text: small}))),
		flex(1, vstack(4, d.stacked(d.title(), look{size: 14, weight: 700, color: &d.accentText, al: end, leading: 1.2}, look{size: 10, color: &d.soft}), d.factRows(d.facts(), 1.5, lab, look{size: 7.8, weight: 600}), place(end, d.chip(7.2, 2)))))
	stripe := draw.Mix(d.accent, draw.White, .91)
	strong, _ := on(d.accent)
	items := d.items(itemLook{head: look{size: 7.2, weight: 600, color: &strong}, title: look{size: 7.8, weight: 500}, desc: look{size: 7.2, color: &d.soft, leading: 1.35}, num: look{size: 7.8}, total: look{size: 7.8, weight: 600},
		padX: 6, padY: 3.1, headPad: 3.6, headFill: &d.accent, zebra: &stripe, index: true, full: true})
	items.tailGap = 0

	// Totals run across the page like the last line of an account book.
	var cells []col
	for _, s := range d.sums() {
		if s.kind == "line" {
			cells = append(cells, auto(inset(6, 7, vstack(1, d.inline(s.label, lab), d.label(d.amount(s.value), look{size: 9, weight: 600})))))
			continue
		}
		cells = append(cells, auto(inset(6, 7, vstack(1, d.inline(s.label, lab.in(d.accentText).heavy(600)), d.label(d.money(s.value), look{size: 11.5, weight: 700, color: &d.accentText})))))
	}
	strip := wrapEnd(cells, cw)
	items.tail = vstack(0, rule(1.4, d.accent), strip, vstack(1.4, rule(.6, d.accent), rule(.6, d.accent)))
	sec := look{size: 7.6, weight: 600, color: &d.accentText}
	low := hstack(18, flex(1, d.payInfo(sec, look{size: 7.8})), flex(1, vstack(8, d.notes(sec, look{size: 7.8}), d.inWords(sec, look{size: 7.8}))), auto(d.qr(64, d.ink)))
	return sheet{start: m, end: m, top: 30, nextTop: 26, bottom: 36, running: d.carry(look{size: 7.4, color: &d.soft}, d.line),
		body: []node{head, space(14), items, space(14), d.received(sec, lab, look{size: 7.8}, d.line), space(12), low},
		over: func(p *painter, page, pages int) {
			p.rect(0, 0, d.pw, 5, 0, d.accent)
			d.foot(p, m, cw, d.ph-24, page, pages, d.contactLine(d.sellerParty()), look{size: 7.2, color: &d.soft})
		}}
}

// wrapEnd lays cells out at the end edge, over several lines if needed.
func wrapEnd(cells []col, w float64) node {
	var lines []node
	for len(cells) > 0 {
		n, used := 0, 0.0
		for n < len(cells) {
			cw := naturalWidth(cells[n].n) + 6
			if n > 0 && used+cw > w {
				break
			}
			used += cw
			n++
		}
		lines = append(lines, place(end, hstack(6, cells[:n]...)))
		cells = cells[n:]
	}
	return vstack(0, lines...)
}

// ---- receipt ----

func receipt(d *D) sheet {
	const w, m = 226.77, 13.0 // 80 mm
	d.accent, d.accentText, d.onAccent = d.ink, d.ink, draw.White
	c := look{al: center, leading: 1.4}
	dash := func() node { return rule(.7, d.ink, 2.2, 1.8) }
	sp := d.sellerParty()
	kids := []node{
		place(center, d.logoNode(120, 44)), d.words(sp.name.A, c.sized(11).heavy(700)), d.words(sp.name.B, c.sized(10).heavy(700)),
		d.words(sp.address.A, c), d.words(sp.address.B, c)}
	for _, s := range sp.contacts() {
		kids = append(kids, d.label(s, c))
	}
	if sp.tax != "" {
		t := d.t("vatNo")
		kids = append(kids, d.label(t.A+" "+format.LTR(sp.tax), c), d.label(t.B, c))
	}
	head := vstack(1, kids...)
	facts := vstack(2)
	for _, f := range d.facts() {
		facts.kids = append(facts.kids, d.leader(f.label.A, f.value, look{}, look{weight: 500}))
		if f.label.B != "" && len(f.subs) == 0 {
			facts.kids = append(facts.kids, d.label(f.label.B, look{}))
		}
		for i, s := range f.subs {
			l := ""
			if i == 0 {
				l = f.label.B
			}
			facts.kids = append(facts.kids, hstack(6, flex(1, d.label(l, look{})), auto(d.label(s, look{al: end}))))
		}
	}
	cp := d.clientParty()
	facts.kids = append(facts.kids, space(3), d.inline(d.toLabel(), look{}), d.words(cp.name.A, look{size: 8.4, weight: 700}), d.words(cp.name.B, look{size: 8.4, weight: 500}))
	if cp.tax != "" {
		facts.kids = append(facts.kids, d.label(d.t("vatNo").A+" "+format.LTR(cp.tax), look{}))
	}
	facts = vstack(2, facts.kids...)

	var items []node
	incl := d.inv.TaxInclusive && d.inv.Taxed()
	for i, l := range d.tot.Lines {
		it := d.inv.Items[i]
		title, desc := d.pair(it.Title, it.TitleAr), d.pair(it.Description, it.DescriptionAr)
		if title.empty() {
			title, desc = desc, text{}
		}
		v := l.Net
		if incl {
			v = l.Total
		}
		items = append(items, vstack(1.5, d.words(title.A, look{weight: 500}), d.words(title.B, look{}), d.words(desc.A, look{size: 7}), d.words(desc.B, look{size: 7}),
			d.leader(d.loc.Quantity(l.Quantity)+" × "+d.amount(l.UnitPrice), d.amount(v), look{}, look{weight: 500})))
	}
	totals := vstack(3)
	for _, s := range d.sums() {
		switch s.kind {
		case "line":
			totals.kids = append(totals.kids, d.leader(s.label.A, d.amount(s.value), look{}, look{}))
			if s.label.B != "" {
				totals.kids = append(totals.kids, d.label(s.label.B, look{size: 7}))
			}
		default:
			totals.kids = append(totals.kids, space(1), d.sumRow(s.label, d.money(s.value), look{size: 11, weight: 700, color: &d.ink}, look{size: 13, weight: 700}), space(1))
		}
	}
	var paid []node
	if d.collects() {
		for _, p := range d.inv.Payments {
			paid = append(paid, d.leader(d.method(p.Method).A+" "+d.loc.Date(p.Date), d.amount(p.Amount), look{}, look{}))
		}
	}
	status, _ := d.statusText()
	var badge node
	if !status.empty() {
		badge = place(center, outlined(4, 12, 0, 1.2, d.ink, d.inline(status, look{size: 10, weight: 700})))
	}
	n := d.pair(d.inv.Notes, d.inv.NotesAr)
	body := []node{head, dash(), d.stacked(d.title(), c.sized(12).heavy(700), look{size: 11, weight: 700, color: &d.ink}), facts, dash(), vstack(7, items...), dash(), totals,
		d.inWordsCentered(look{size: 7, leading: 1.4}), badge}
	if len(paid) > 0 {
		body = append(body, dash(), vstack(2, append([]node{d.inline(d.t("payments"), look{weight: 700})}, paid...)...))
	}
	if d.collects() && d.tot.Balance > 0 && d.org.BankDetails != "" {
		body = append(body, dash(), vstack(2, d.inline(d.t("bank"), look{weight: 700}), d.words(d.org.BankDetails, look{leading: 1.4})))
	}
	if !n.empty() {
		body = append(body, dash(), vstack(2, d.words(n.A, c), d.words(n.B, c)))
	}
	if q := d.qr(108, d.ink); !isNil(q) {
		body = append(body, dash(), vstack(4, space(2), place(center, q), space(2)))
	}
	th := d.t("thanks")
	if d.inv.Kind == invoice.KindInvoice {
		body = append(body, vstack(1, d.label(th.A, c), d.label(th.B, c)))
	}
	return sheet{w: w, h: 10000, start: m, end: m, top: 18, bottom: 22, grow: true, body: []node{vstack(8, body...)}}
}

// leader joins a label and a figure with dots.
func (d *D) leader(a, b string, la, lb look) node {
	l, v := d.label(a, la), d.label(b, lb.with(end))
	return &drawing{h: max(l.height(1e4), v.height(1e4)), fn: func(p *painter, x, y, w float64) {
		vw := v.natural()
		block := l.lay(max(w-vw-10, 20))
		p.block(block, x, y, w-vw-10, start)
		v.paint(p, x+w-vw, y, vw)
		lw := block.Lines[0].Width
		from, to := x+lw+4, x+w-vw-4
		if to-from > 6 && len(block.Lines) == 1 {
			by := y + block.Lines[0].Baseline - .4
			n := math.Floor((to - from) / 3.2)
			p.hline(to-n*3.2, by, n*3.2, .8, d.ink, .8, 2.4)
		}
	}}
}

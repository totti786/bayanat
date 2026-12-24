package doc

import (
	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/typeset"
)

// Style is a complete document design.
type Style struct {
	ID      string
	Name    [2]string // English, Arabic
	About   [2]string
	Receipt bool // prints on an 80 mm roll instead of A4
	theme   theme
	build   func(d *D) sheet
}

// Accent is the colour a style uses until a company picks its own.
func (s *Style) Accent() draw.Color { return s.theme.accent }

func palette(body, display *typeset.Family, size float64, accent, ink, soft, line string) theme {
	return theme{body: body, display: display, size: size, accent: hex(accent), ink: hex(ink), soft: hex(soft), line: hex(line)}
}

// Styles lists every design in the order it is offered.
var Styles = []*Style{
	{ID: "classic", Name: [2]string{"Classic", "كلاسيكي"},
		About: [2]string{"Clear and familiar, with a bold total bar.", "واضح ومألوف، مع شريط بارز للإجمالي."},
		theme: palette(typeset.Sans, typeset.Sans, 8.6, "#1d3836", "#16211f", "#5d6a67", "#d5dad8"), build: classic},
	{ID: "modern", Name: [2]string{"Modern", "عصري"},
		About: [2]string{"A deep colour band and a summary card.", "ترويسة ملوّنة وبطاقة ملخّص."},
		theme: palette(typeset.Sans, typeset.Alexandria, 8.6, "#0d1f1e", "#16211f", "#5d6a67", "#d5dad8"), build: modern},
	{ID: "minimal", Name: [2]string{"Minimal", "بسيط"},
		About: [2]string{"Light type, hairlines and plenty of space.", "خطوط رفيعة ومساحات رحبة."},
		theme: palette(typeset.Readex, typeset.Readex, 8.4, "#1d3836", "#1c2423", "#737d7b", "#dfe3e1"), build: minimal},
	{ID: "swiss", Name: [2]string{"Swiss", "سويسري"},
		About: [2]string{"Oversized type on a strict grid.", "عناوين ضخمة على شبكة منضبطة."},
		theme: palette(typeset.Cairo, typeset.Cairo, 8.4, "#d7262b", "#111111", "#5a5a5a", "#c9c9c9"), build: swiss},
	{ID: "tax", Name: [2]string{"Tax form", "نموذج ضريبي"},
		About: [2]string{"The boxed layout tax authorities expect, with taxable and tax columns.", "التخطيط المعتمد لدى الجهات الضريبية، مع أعمدة المبلغ الخاضع والضريبة."},
		theme: palette(typeset.Sans, typeset.Sans, 8, "#1f3a5f", "#141b24", "#55606e", "#aeb8c4"), build: taxForm},
	{ID: "letterhead", Name: [2]string{"Letterhead", "ورق رسمي"},
		About: [2]string{"Formal and centred, with room to sign and stamp.", "رسمي ومتوسّط، مع مكان للتوقيع والختم."},
		theme: palette(typeset.Serif, typeset.Serif, 9, "#27324a", "#1b1f27", "#5b6270", "#c6cad2"), build: letterhead},
	{ID: "sidebar", Name: [2]string{"Sidebar", "عمود جانبي"},
		About: [2]string{"Your details in a full-height colour column.", "بياناتك في عمود ملوّن بطول الصفحة."},
		theme: palette(typeset.Readex, typeset.Readex, 8.2, "#2d4a3e", "#1a2220", "#66716d", "#dbe0dd"), build: sidebar},
	{ID: "heritage", Name: [2]string{"Heritage", "تراثي"},
		About: [2]string{"Star-and-cross tilework with calligraphic headings.", "زخرفة النجمة والصليب وعناوين بخط الرقعة."},
		theme: palette(typeset.Serif, typeset.Garamond, 9, "#0f5c4c", "#1c211e", "#5f655f", "#d9d3c2"), build: heritage},
	{ID: "headline", Name: [2]string{"Headline", "عنوان عريض"},
		About: [2]string{"The amount due, as large as the page allows.", "المبلغ المستحق بأكبر حجم تتسع له الصفحة."},
		theme: palette(typeset.Alexandria, typeset.Alexandria, 8.2, "#2b3ff0", "#10131f", "#626779", "#d9dbe4"), build: headline},
	{ID: "atelier", Name: [2]string{"Atelier", "أتيليه"},
		About: [2]string{"Framed and centred, for studios and boutiques.", "مؤطّر ومتوسّط، للاستوديوهات والمتاجر الراقية."},
		theme: palette(typeset.Fraunces, typeset.Fraunces, 8.8, "#6a2c45", "#2a1c22", "#75656b", "#dfd3d7"), build: atelier},
	{ID: "stub", Name: [2]string{"Payment slip", "قسيمة دفع"},
		About: [2]string{"A tear-off slip your customer returns with the payment.", "قسيمة يفصلها العميل ويعيدها مع الدفعة."},
		theme: palette(typeset.Plex, typeset.Plex, 8.6, "#0b6480", "#142026", "#56656d", "#c5d0d5"), build: stub},
	{ID: "ledger", Name: [2]string{"Ledger", "دفتر حسابات"},
		About: [2]string{"Dense striped rows for long lists.", "صفوف مخطّطة ومتراصّة للقوائم الطويلة."},
		theme: palette(typeset.Sans, typeset.Sans, 7.6, "#2f6b4a", "#17201b", "#58645d", "#b9c6be"), build: ledger},
	{ID: "receipt", Name: [2]string{"Till receipt", "إيصال كاشير"}, Receipt: true,
		About: [2]string{"For 80 mm thermal printers, as long as it needs to be.", "للطابعات الحرارية 80 مم، بالطول الذي يلزم."},
		theme: palette(typeset.Mono, typeset.Mono, 7.6, "#000000", "#000000", "#333333", "#000000"), build: receipt},
}

// Find returns a style by ID, or the first one.
func Find(id string) *Style {
	for _, s := range Styles {
		if s.ID == id {
			return s
		}
	}
	return Styles[0]
}

// Known reports whether id names a style.
func Known(id string) bool { return Find(id).ID == id }

const gold = "#b5913f"

// ---- classic ----

func classic(d *D) sheet {
	d.setAccent(d.org.Accent, d.accent)
	lab := look{size: 8, weight: 600, color: &d.soft}
	small := look{size: 8.2, color: &d.soft, leading: 1.45}
	seller := d.sellerParty()

	head := hstack(24,
		flex(1.25, hstack(12, auto(d.mark(40, 9, d.accent, d.onAccent)),
			flex(1, d.partyNode(seller, partyLook{name: look{size: 13.5, weight: 700}, name2: look{size: 10.5, weight: 600, color: &d.soft}, text: small, gap: 2})))),
		flex(1, vstack(9,
			d.stacked(d.title(), look{fam: d.display, size: 23, weight: 700, color: &d.accentText, leading: 1.15, al: end}, look{size: 14, weight: 600, color: &d.soft}),
			d.factRows(d.facts(), 3, look{size: 8.2, color: &d.soft}, look{size: 8.6, weight: 600}),
			place(end, d.chip(8, 4)))),
	)

	client := vstack(5, d.inline(d.toLabel(), lab),
		d.partyNode(d.clientParty(), partyLook{name: look{size: 10.5, weight: 700}, name2: look{size: 9.5, weight: 500, color: &d.soft}, text: small, gap: 1}))
	paper := draw.Mix(d.accent, draw.White, .955)
	var parties node = panel(13, 14, 8, paper, client)
	if pay := d.payInfo(lab, look{size: 8.2}); !isNil(pay) {
		parties = hstack(14, flex(1, parties), flex(1, panel(13, 14, 8, paper, pay)))
		equalize(parties.(*hbox), d.pw-90)
	}

	items := d.items(itemLook{
		head: look{size: 8, weight: 600, color: &d.accentText}, title: look{weight: 600}, desc: look{size: 8, color: &d.soft, leading: 1.45},
		num: look{color: &d.soft}, total: look{weight: 600},
		padX: 7, padY: 8, headPad: 6, flush: true, headBottom: 1.4, headLine: d.accent, rowLine: &d.line, rowW: .5, lastLine: true, facing: true,
	})
	strong, _ := on(d.accent)
	items.tailGap = 14
	items.tail = hstack(28,
		flex(1, vstack(10, d.qrCaption(74, lab), d.inWords(lab, look{size: 8.4}))),
		fixed(232, d.sumRows(sumLook{
			line: look{color: &d.soft}, lineV: look{},
			total: look{size: 9.5, weight: 600, color: &strong}, totalV: look{size: 14.5, weight: 700, color: &strong},
			balance: look{size: 9, weight: 600, color: &d.accentText}, balV: look{size: 12, weight: 700, color: &d.accentText},
			gap: 6, padX: 12,
			totalBox:   func(n node) node { return panel(8, 12, 7, d.accent, n) },
			balanceBox: func(n node) node { return panel(6, 12, 7, d.tint, n) },
		})),
	)
	body := []node{
		head, space(24), parties, space(22), items,
		space(20), d.received(lab, look{size: 8, color: &d.soft}, look{size: 8.4}, d.line),
		space(16), d.notes(lab, look{size: 8.6}),
	}
	return sheet{start: 45, end: 45, top: 44, nextTop: 36, bottom: 58, body: body, running: d.carry(look{size: 8, color: &d.soft}, d.line),
		over: func(p *painter, page, pages int) {
			g := hex(gold)
			b := d.inline(d.t("thanks"), look{size: 7.8, color: &d.soft, al: center})
			w := b.natural()
			mid := d.pw / 2
			b.paint(p, mid-w/2, d.ph-42, w)
			p.hline(mid-w/2-34, d.ph-36, 24, .8, g)
			p.hline(mid+w/2+10, d.ph-36, 24, .8, g)
			if pages > 1 {
				d.pageLabel(page, pages, look{size: 7.8, color: &d.soft, al: end}).paint(p, 45, d.ph-42, d.pw-90)
			}
		}}
}

// equalize stretches side by side panels to the same height.
func equalize(h *hbox, w float64) {
	m := h.height(w)
	for _, c := range h.cols {
		if p, ok := c.n.(*pad); ok {
			p.minH = m
		}
	}
}

// qrCaption is the QR code with a line saying what it is for.
func (d *D) qrCaption(size float64, lab look) node {
	q := d.qr(size, d.ink)
	if isNil(q) {
		return nil
	}
	l := look{size: 7, color: lab.color, leading: 1.35, max: size + 40}
	t := d.t("scan")
	return vstack(5, q, d.label(t.A, l), d.label(t.B, l))
}

// ---- modern ----

func modern(d *D) sheet {
	strong, quiet := on(d.accent)
	const m = 46.0
	cw := d.pw - 2*m
	small := look{size: 8.2, color: &quiet, leading: 1.45}
	var mark node = d.plate(110, 36, 8)
	if d.logo == nil {
		mark = d.mark(40, 11, draw.Mix(d.accent, strong, .14), strong)
	}
	facts := d.facts()
	var cols []col
	for _, f := range facts {
		cols = append(cols, flex(1, d.factColumn(f, look{size: 7.8, color: &quiet}, look{size: 10, weight: 600, color: &strong})))
	}
	head := vstack(22,
		hstack(24,
			flex(1.2, hstack(13, auto(mark), flex(1, d.partyNode(d.sellerParty(), partyLook{name: look{size: 13.5, weight: 700, color: &strong}, name2: look{size: 10.5, color: &quiet}, text: small, gap: 2})))),
			flex(1, vstack(7,
				d.stacked(d.title(), look{fam: d.display, size: 25, weight: 800, color: &strong, leading: 1.15, al: end}, look{fam: d.display, size: 14, weight: 400, color: &quiet}),
				place(end, d.solidChip(8, 4))))),
		hstack(20, cols...),
	)
	band := 42 + head.height(cw) + 24

	lab := look{size: 8, color: &d.soft}
	hl, amt := d.headline()
	card := panel(14, 16, 12, d.tint, vstack(4, d.inline(hl, look{size: 8.6, color: &d.accentText}),
		d.shrink(d.money(amt), look{fam: d.display, size: 21, weight: 800, color: &d.accentText, leading: 1.25})))
	client := vstack(4, d.inline(d.toLabel(), lab),
		d.partyNode(d.clientParty(), partyLook{name: look{size: 12, weight: 700}, name2: look{size: 10, color: &d.soft}, text: look{size: 8.4, color: &d.soft, leading: 1.45}, gap: 1}))

	items := d.items(itemLook{
		head: look{size: 8, weight: 600, color: &d.accentText}, title: look{weight: 600}, desc: look{size: 8, color: &d.soft, leading: 1.45},
		num: look{color: &d.soft}, total: look{weight: 600}, padX: 9, padY: 8.5, headPad: 7, headFill: &d.tint, radius: 7,
		rowLine: &d.line, rowW: .4, facing: true,
	})
	items.tailGap = 12
	items.tail = hstack(28, flex(1, vstack(10, inset(4, 9, d.qrCaption(74, lab)), inset(0, 9, d.inWords(lab, look{size: 8.4})))),
		fixed(240, panel(13, 16, 12, d.tint, d.sumRows(sumLook{
			line: look{color: &d.soft}, total: look{size: 9.5, weight: 700, color: &d.accentText}, totalV: look{fam: d.display, size: 15, weight: 800, color: &d.accentText},
			balance: look{size: 9, weight: 600, color: &d.accentText}, balV: look{size: 11.5, weight: 700, color: &d.accentText}, gap: 6,
			totalBox: func(n node) node {
				return vstack(7, space(0), rule(.8, draw.Mix(d.accent, draw.White, .7)), n)
			},
		}))))
	return sheet{start: m, end: m, top: 42, nextTop: 40, bottom: 54,
		running: d.carry(look{size: 8, color: &d.soft}, d.line),
		body: []node{head, strut(24 + 16), space(8), hstack(28, flex(1, client), fixed(226, card)), space(22), items,
			space(20), d.received(lab, look{size: 8, color: &d.soft}, look{size: 8.4}, d.line),
			space(18), pairUp(28, d.payInfo(lab, look{size: 8.6}), d.notes(lab, look{size: 8.6}))},
		under: func(p *painter, page int) {
			if page == 1 {
				p.rect(0, 0, d.pw, band, 0, d.accent)
			} else {
				p.rect(0, 0, d.pw, 10, 0, d.accent)
			}
		},
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-38, page, pages, d.t("thanks").A, look{size: 7.8, color: &d.soft})
		}}
}

// ---- minimal ----

func minimal(d *D) sheet {
	const m = 60.0
	lab := look{size: 7.6, weight: 300, color: &d.soft}
	small := look{size: 8.2, weight: 300, color: &d.soft, leading: 1.55}
	head := hstack(24,
		flex(1, vstack(10, d.logoNode(120, 34), d.partyNode(d.sellerParty(), partyLook{name: look{size: 16, weight: 300, color: &d.accentText}, name2: look{size: 12, weight: 300, color: &d.soft}, text: small, gap: 5}))),
		auto(vstack(5, d.stacked(d.title(), look{size: 16, weight: 300, color: &d.accentText, al: end}, look{size: 12, weight: 300, color: &d.soft}),
			d.label(d.number(), look{size: 9, al: end}), place(end, d.chip(7.4, 2)))))
	var cols []col
	for _, f := range d.facts()[1:] {
		cols = append(cols, flex(1, d.factColumn(f, lab, look{size: 9})))
	}
	hl, amt := d.headline()
	cols = append(cols, flex(1, vstack(1, d.inline(hl, lab.with(end)), d.shrink(d.money(amt), look{size: 9, al: end}))))
	strip := vstack(11, rule(.5, d.line), hstack(18, cols...), rule(.5, d.line))
	client := vstack(4, d.inline(d.toLabel(), lab), d.partyNode(d.clientParty(), partyLook{name: look{size: 11.5}, name2: look{size: 10, weight: 300, color: &d.soft}, text: small, gap: 2}))

	items := d.items(itemLook{head: lab, title: look{size: 8.8}, desc: look{size: 8, weight: 300, color: &d.soft, leading: 1.5},
		num: look{weight: 300, color: &d.soft}, total: look{}, padX: 8, padY: 10, headPad: 6, flush: true, headBottom: .5, headLine: d.line, rowLine: &d.line, rowW: .35, lastLine: true, facing: true})
	items.tailGap = 18
	items.tail = hstack(28, flex(1, vstack(12, hstack(14, auto(d.qr(62, d.ink)), flex(1, d.payInfo(lab, look{size: 8.2, weight: 300}))), d.inWords(lab, look{size: 8.2, weight: 300}))),
		fixed(206, d.sumRows(sumLook{line: look{weight: 300, color: &d.soft}, lineV: look{weight: 300},
			total: look{size: 9}, totalV: look{size: 18, weight: 300, color: &d.accentText}, balance: look{size: 9}, balV: look{size: 12},
			gap: 7, totalBox: func(n node) node { return vstack(8, rule(.6, d.ink), n) }})))
	return sheet{start: m, end: m, top: 58, nextTop: 44, bottom: 66, running: d.carry(look{size: 7.8, weight: 300, color: &d.soft}, d.line),
		body: []node{head, space(26), strip, space(26), client, space(26), items,
			space(24), d.received(lab, lab, look{size: 8.2, weight: 300}, d.line),
			space(22), d.notes(lab, look{size: 8.4, weight: 300})},
		over: func(p *painter, page, pages int) {
			d.foot(p, m, d.pw-2*m, d.ph-46, page, pages, d.t("thanks").A, look{size: 7.6, weight: 300, color: &d.soft})
		}}
}

// ---- swiss ----

func swiss(d *D) sheet {
	const m, gap = 40.0, 14.0
	cw := d.pw - 2*m
	lab := look{size: 8, weight: 700}
	txt := look{size: 8.4, leading: 1.45}
	t := d.title()
	bigLead := 1.12
	if d.ar {
		bigLead = 1.4 // room for the dots below
	}
	big := d.fit(t.A, look{fam: d.display, weight: 900, color: &d.accentText, leading: bigLead}, cw, 68)
	var second node
	if t.B != "" {
		second = d.fit(t.B, look{fam: d.display, weight: 700, leading: 1.2}, cw*.75, 30)
	}
	top := hstack(gap, flex(2, vstack(5, d.logoNode(150, 34), d.stackedWords(d.sellerParty().name, look{size: 11, weight: 700}, look{size: 10, weight: 700}))),
		flex(1, d.label(d.number(), look{size: 11, weight: 700})), flex(1, place(end, d.chip(8, 0))))
	seller := d.partyNode(d.sellerParty(), partyLook{name: look{size: 8.4, weight: 700}, name2: look{size: 8.4, weight: 700}, text: txt.in(d.ink)})
	client := d.partyNode(d.clientParty(), partyLook{name: look{size: 8.4, weight: 700}, name2: look{size: 8.4, weight: 700}, text: txt.in(d.ink)})
	var dates []node
	for _, f := range d.facts()[1:] {
		dates = append(dates, d.factColumn(f, lab, txt), space(4))
	}
	hl, amt := d.headline()
	grid := hstack(gap,
		flex(1, vstack(3, d.stacked(d.t("from"), lab, lab), seller)),
		flex(1, vstack(3, d.stacked(d.toLabel(), lab, lab), client)),
		flex(1, vstack(1, dates...)),
		flex(1, vstack(3, d.stacked(hl, lab, lab), d.shrink(d.money(amt), look{size: 15, weight: 700, color: &d.accentText, leading: 1.2}))),
	)
	items := d.items(itemLook{head: lab, title: look{size: 8.8, weight: 700}, desc: look{size: 8.2, leading: 1.45}, num: look{}, total: look{weight: 700},
		padX: 7, padY: 7, headPad: 5, flush: true, headTop: 3, headBottom: .8, headLine: d.ink, rowLine: &d.line, rowW: .6, facing: true})
	items.tailGap = 0
	items.tail = vstack(10, rule(3, d.ink), hstack(gap, flex(1, vstack(10, d.qrCaption(80, lab), d.inWords(lab, txt))),
		flex(1, d.sumRows(sumLook{line: look{size: 8.6}, total: look{size: 14, weight: 700, color: &d.accentText}, totalV: look{size: 20, weight: 700, color: &d.accentText, leading: 1.2},
			balance: look{size: 10, weight: 700}, balV: look{size: 12, weight: 700}, gap: 5,
			totalBox: func(n node) node { return vstack(4, rule(.8, d.ink), n) }}))))
	return sheet{start: m, end: m, top: 40, nextTop: 36, bottom: 50, running: d.carry(look{size: 8, weight: 700}, d.ink),
		body: []node{top, space(12), rule(3, d.ink), space(8), big, second, space(26), grid, space(30), items,
			space(22), d.received(lab, lab, txt, d.ink),
			space(20), pairUp(gap, d.payInfo(lab, txt), d.notes(lab, txt))},
		over: func(p *painter, page, pages int) {
			d.foot(p, m, cw, d.ph-36, page, pages, "", look{size: 8, weight: 700})
		}}
}

// fit sets one line as large as the width allows, up to a limit.
func (d *D) fit(s string, l look, w, limit float64) *textNode {
	l.size = 100
	n := d.label(s, l)
	if n == nil {
		return nil
	}
	l.size = min(limit, 100*w/max(n.natural(), 1)*.995)
	return d.label(s, l)
}

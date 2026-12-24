package doc

import (
	"math"
	"strings"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/typeset"
)

// look is how a piece of text is set. Zero fields take the theme's defaults.
type look struct {
	fam     *typeset.Family
	size    float64
	weight  int
	color   *draw.Color
	leading float64
	track   float64
	upper   bool
	al      align
	auto    bool // take the direction from the text itself
	max     float64
}

func (l look) with(a align) look          { l.al = a; return l }
func (l look) in(c draw.Color) look       { l.color = &c; return l }
func (l look) sized(s float64) look       { l.size = s; return l }
func (l look) heavy(w int) look           { l.weight = w; return l }
func (l look) upto(w float64) look        { l.max = w; return l }
func (l look) set(f *typeset.Family) look { l.fam = f; return l }

func (d *D) style(l look) typeset.Style {
	s := typeset.Style{Family: l.fam, Size: l.size, Weight: l.weight, Leading: l.leading, Track: l.track, Upper: l.upper, Tabular: true, Color: d.ink}
	if s.Family == nil {
		s.Family = d.body
	}
	if s.Size == 0 {
		s.Size = d.size
	}
	if s.Weight == 0 {
		s.Weight = 400
	}
	if l.color != nil {
		s.Color = *l.color
	}
	return s
}

func (d *D) dir() typeset.Dir {
	if d.rtl {
		return typeset.RTL
	}
	return typeset.LTR
}

// spans sets several looks on one line, in the document's direction.
func (d *D) spans(a align, parts ...any) *textNode {
	n := &textNode{e: d.e, dir: d.dir(), al: a}
	for i := 0; i+1 < len(parts); i += 2 {
		if s := parts[i].(string); s != "" {
			n.spans = append(n.spans, typeset.Span{Text: s, Style: d.style(parts[i+1].(look))})
		}
	}
	if len(n.spans) == 0 {
		return nil
	}
	return n
}

// label sets text written by us, in the document's direction.
func (d *D) label(s string, l look) *textNode {
	if s == "" {
		return nil
	}
	return &textNode{e: d.e, dir: d.dir(), al: l.al, max: l.max, spans: []typeset.Span{{Text: s, Style: d.style(l)}}}
}

// words sets text written by people: each paragraph takes its own direction.
func (d *D) words(s string, l look) *textNode {
	n := d.label(strings.TrimSpace(s), l)
	if n != nil {
		n.dir = typeset.Auto
	}
	return n
}

// quiet is the look of the second language next to the first.
func (d *D) quiet(l look) look {
	if l.color == nil {
		return l.in(d.soft)
	}
	return l
}

// inline sets a bilingual label on one line.
func (d *D) inline(t text, l look) *textNode {
	if t.B == "" {
		return d.label(t.A, l)
	}
	q := d.quiet(l)
	if q.weight > 500 {
		q.weight = 400
	}
	n := d.spans(l.al, d.loc.Lang.Isolate(t.A), l, "\u2002"+d.alt.Lang.Isolate(t.B), q)
	n.max = l.max
	return n
}

// either sets a bilingual label on one line, or on two where that is too long.
func (d *D) either(t text, l look) node {
	if t.B == "" {
		return d.label(t.A, l)
	}
	second := d.quiet(l)
	second.weight = min(max(second.weight, 400), 500)
	return firstFit{d.inline(t, l), d.stacked(t, l, second)}
}

// shrink is a single line that gets smaller rather than wrap or overflow.
type shrink struct {
	d *D
	s string
	l look
}

func (d *D) shrink(s string, l look) *shrink { return &shrink{d, s, l} }

func (s *shrink) at(w float64) *textNode {
	n := s.d.label(s.s, s.l)
	if full := n.natural(); full > w && w > 0 {
		l := s.l
		l.size = n.spans[0].Style.Size * w / full * .995
		n = s.d.label(s.s, l)
	}
	return n
}
func (s *shrink) height(w float64) float64          { return s.at(w).height(0) }
func (s *shrink) natural() float64                  { return s.d.label(s.s, s.l).natural() }
func (s *shrink) paint(p *painter, x, y, w float64) { p.block(s.at(w).lay(0), x, y, w, s.l.al) }

// sumRow is a label facing a figure. The label moves to two lines, and then
// the figure shrinks, when both do not fit.
type sumRow struct {
	labels []node // from widest to narrowest
	fig    *shrink
	gap    float64
}

func (r *sumRow) fit(w float64) (lab node, lw float64) {
	v := r.fig.natural()
	for _, lab = range r.labels {
		if lw = naturalWidth(lab); lw+r.gap+v <= w {
			return lab, w - r.gap - v
		}
	}
	return lab, min(lw, w*.55)
}

func (r *sumRow) height(w float64) float64 {
	lab, lw := r.fit(w)
	return max(lab.height(lw), r.fig.height(w-lw-r.gap))
}
func (r *sumRow) natural() float64 { return naturalWidth(r.labels[0]) + r.gap + r.fig.natural() }
func (r *sumRow) paint(p *painter, x, y, w float64) {
	lab, lw := r.fit(w)
	h := r.height(w)
	lab.paint(p, x, y+(h-lab.height(lw))/2, lw)
	vw := w - lw - r.gap
	r.fig.paint(p, x+lw+r.gap, y+(h-r.fig.height(vw))/2, vw)
}

func (d *D) sumRow(t text, v string, lab, val look) node {
	r := &sumRow{gap: 12, fig: d.shrink(v, val.with(end))}
	if f, ok := d.either(t, lab).(firstFit); ok {
		r.labels = f
	} else {
		r.labels = []node{d.label(t.A, lab)}
	}
	return r
}

// stacked sets the second language beneath the first.
func (d *D) stacked(t text, l, second look) node {
	if t.empty() {
		return nil
	}
	if t.B == "" {
		return d.label(t.A, l)
	}
	return vstack(0, d.label(t.A, l), d.label(t.B, second.with(l.al)))
}

// stackedWords is stacked for text written by people.
func (d *D) stackedWords(t text, l, second look) node {
	if t.empty() {
		return nil
	}
	if t.B == "" {
		return d.words(t.A, l)
	}
	return vstack(0, d.words(t.A, l), d.words(t.B, second.with(l.al)))
}

// ---- brand ----

// logoNode draws the logo inside a box, or nil when there is none.
func (d *D) logoNode(maxW, maxH float64) node {
	if d.logo == nil {
		return nil
	}
	b := d.logo.img.Bounds()
	k := min(maxW/float64(b.Dx()), maxH/float64(b.Dy()))
	w, h := float64(b.Dx())*k, float64(b.Dy())*k
	return &drawing{w: w, h: h, fn: func(p *painter, x, y, _ float64) {
		p.add(draw.Image{X: p.left(x, w), Y: y, W: w, H: h, Img: d.logo.img, PNG: d.logo.png})
	}}
}

// mark is the logo, or the company's initial in a tile.
func (d *D) mark(size, r float64, bg, fg draw.Color) node {
	if n := d.logoNode(size*2.4, size); n != nil {
		return n
	}
	name := []rune(strings.TrimSpace(d.sellerParty().name.A))
	if len(name) == 0 {
		return nil
	}
	initial := strings.ToUpper(string(initialOf(name)))
	return &drawing{w: size, h: size, fn: func(p *painter, x, y, _ float64) {
		p.rect(x, y, size, size, r, bg)
		b := d.e.Text(initial, d.style(look{fam: d.display, size: size * .5, weight: 700, color: &fg, leading: 1}), typeset.Auto, 0)
		p.block(b, x, y+(size-b.Height)/2, size, center)
	}}
}

// initialOf picks the telling letter of a name. Arabic company names usually
// open with "company" or "establishment" and an article, which say nothing.
func initialOf(name []rune) rune {
	s := string(name)
	for _, w := range []string{"شركة ", "مؤسسة ", "مكتب ", "مجموعة "} {
		s = strings.TrimPrefix(s, w)
	}
	if r := []rune(strings.TrimPrefix(s, "ال")); len(r) > 1 {
		return r[0]
	}
	return name[0]
}

// pairUp sets two sections side by side; a lone one takes the first place.
func pairUp(gap float64, a, b node) node {
	if isNil(a) {
		a, b = b, nil
	}
	if isNil(a) {
		return nil
	}
	return hstack(gap, flex(1, a), flex(1, b))
}

// plate puts the logo on a white plate so that dark logos stay visible on colour.
func (d *D) plate(maxW, maxH, r float64) node {
	n := d.logoNode(maxW, maxH)
	if n == nil {
		return nil
	}
	return panel(6, 7, r, draw.White, n)
}

// ---- parties ----

type partyLook struct {
	name, name2, text look
	gap               float64
	noTax             bool
	noContact         bool
	inlineTax         bool
}

func (d *D) partyNode(pt party, l partyLook) node {
	soft := l.text
	if soft.color == nil {
		soft = soft.in(d.soft)
	}
	kids := []node{d.stackedWords(pt.name, l.name, l.name2)}
	if l.gap > 0 {
		kids = append(kids, space(l.gap))
	}
	kids = append(kids, d.words(pt.address.A, soft), d.words(pt.address.B, soft))
	if !l.noContact {
		for _, c := range pt.contacts() {
			kids = append(kids, d.label(c, soft))
		}
	}
	if !l.noTax {
		kids = append(kids, d.taxLine(pt, soft))
	}
	return vstack(0, kids...)
}

func (d *D) taxLine(pt party, l look) node {
	if pt.tax == "" {
		return nil
	}
	t := d.t("vatNo")
	no := format.LTR(pt.tax)
	if t.B != "" {
		both := d.loc.Lang.Isolate(t.A) + "\u2002" + d.alt.Lang.Isolate(t.B)
		return firstFit{d.label(t.A+" "+no+"\u2002"+d.alt.Lang.Isolate(t.B), l), vstack(0, d.label(both, l), d.label(no, l))}
	}
	return d.label(t.A+" "+no, l)
}

// ---- facts ----

// factStack sets label over value for each fact.
func (d *D) factColumn(f field, lab, val look) node {
	kids := []node{d.inline(f.label, lab), d.label(f.value, val)}
	sub := lab.with(val.al)
	sub.weight = min(sub.weight, 400)
	for _, s := range f.subs {
		kids = append(kids, d.label(s, sub))
	}
	return vstack(1, kids...)
}

// factRows sets each fact on a line, label at the start and value at the end.
func (d *D) factRows(fs []field, gap float64, lab, val look) node {
	var rows []node
	for _, f := range fs {
		vals := []node{d.label(f.value, val.with(end))}
		for _, s := range f.subs {
			vals = append(vals, d.label(s, lab.with(end)))
		}
		rows = append(rows, hstack(10, flex(1, d.inline(f.label, lab)), auto(vstack(0, vals...))))
	}
	return vstack(gap, rows...)
}

// ---- items ----

type itemLook struct {
	head        look
	title, desc look
	num         look // quantity, price, rate
	total       look // last column
	padX, padY  float64
	headPad     float64
	gapHead     float64
	flush       bool
	index       bool // row numbers
	full        bool // taxable amount and tax amount columns
	facing      bool // languages side by side in bilingual documents
	noRate      bool
	headFill    *draw.Color
	headTop     float64 // rule widths
	headBottom  float64
	headLine    draw.Color
	rowLine     *draw.Color
	rowW        float64
	rowDash     []float64
	zebra       *draw.Color
	grid        *draw.Color
	radius      float64
	lastLine    bool // rule under the last row too
}

func (d *D) items(o itemLook) *table {
	type column struct {
		key  string
		al   align
		cell func(i int) node
	}
	taxed := d.inv.Taxed()
	incl := d.inv.TaxInclusive && taxed
	var cols []column
	add := func(key string, al align, l look, f func(i int) string) {
		l = l.with(al)
		cols = append(cols, column{key, al, func(i int) node { return d.label(f(i), l) }})
	}
	lines := d.tot.Lines
	if o.index {
		l := o.num
		add("#", start, l, func(i int) string { return d.loc.Int(i + 1) })
	}
	descCol := len(cols)
	cols = append(cols, column{"description", start, func(i int) node { return d.itemText(i, o) }})
	add("qty", figures, o.num, func(i int) string { return d.loc.Quantity(lines[i].Quantity) })
	add("price", figures, o.num, func(i int) string { return d.amount(lines[i].UnitPrice) })
	if taxed && o.full {
		add("net", figures, o.num, func(i int) string { return d.amount(lines[i].Net) })
	}
	if taxed && !o.noRate {
		add("rate", figures, o.num, func(i int) string { return d.loc.Percent(lines[i].Rate) })
	}
	switch {
	case taxed && o.full:
		add("taxAmount", figures, o.num, func(i int) string { return d.amount(lines[i].Tax) })
		add("lineTotal", figures, o.total, func(i int) string { return d.amount(lines[i].Total) })
	case incl:
		add("amountIncl", figures, o.total, func(i int) string { return d.amount(lines[i].Total) })
	default:
		add("amount", figures, o.total, func(i int) string { return d.amount(lines[i].Net) })
	}

	t := &table{padX: o.padX, padY: o.padY * (.55 + .45*d.air), headPad: o.headPad, flush: o.flush, gapHead: o.gapHead}
	second := d.quiet(o.head)
	second.weight = 400
	second.size = d.style(o.head).Size * .94
	for _, c := range cols {
		al := c.al
		if al == figures {
			al = end
		}
		if c.key == "#" {
			t.head = append(t.head, d.label("#", o.head))
			continue
		}
		lab := d.t(c.key)
		if c.key == "rate" {
			lab = d.taxName()
			if len([]rune(lab.A)) > 12 { // the full name is in the totals
				lab.A = d.t("tax").A
			}
			if len([]rune(lab.B)) > 12 {
				lab.B = d.t("tax").B
			}
		}
		if c.key == "description" && o.facing && d.bi {
			t.head = append(t.head, hstack(12, flex(1, d.label(lab.A, o.head)), flex(1, d.label(lab.B, o.head.with(end)))))
			continue
		}
		t.head = append(t.head, d.stacked(lab, o.head.with(al), second))
	}
	// Figures share one block per column so that decimal points line up.
	naturals := make([]float64, len(cols))
	for ci, c := range cols {
		if ci == descCol {
			continue
		}
		var cells []*textNode
		for i := range lines {
			n := c.cell(i).(*textNode)
			cells = append(cells, n)
			naturals[ci] = max(naturals[ci], n.natural())
		}
		if c.al == figures {
			for _, n := range cells {
				n.fixed = d.e.Layout(n.spans, n.dir, 0)
				n.fixed.Width = naturals[ci]
			}
		}
		for i, n := range cells {
			if ci == 0 || len(t.rows) <= i {
				t.rows = append(t.rows, make([]node, len(cols)))
			}
			t.rows[i][ci] = n
		}
		naturals[ci] = max(naturals[ci], naturalWidth(t.head[ci]))
	}
	for i := range lines {
		if len(t.rows) <= i {
			t.rows = append(t.rows, make([]node, len(cols)))
		}
		t.rows[i][descCol] = cols[descCol].cell(i)
	}
	t.widths = func(w float64) []float64 {
		out := make([]float64, len(cols))
		left := w
		for i := range cols {
			if i == descCol {
				continue
			}
			out[i] = naturals[i] + 2*o.padX
			if o.flush && (i == 0 || i == len(cols)-1) {
				out[i] -= o.padX
			}
			left -= out[i]
		}
		// Give figures some air when there is room to spare.
		if n := float64(len(cols) - 1); left > w*.5 {
			extra := min((left-w*.5)/n, 14)
			for i := range out {
				if i != descCol && cols[i].key != "#" {
					out[i] += extra
					left -= extra
				}
			}
		}
		out[descCol] = max(left, 60)
		return out
	}
	t.paintHead = func(p *painter, x, y, w, h float64, cs []float64) {
		if o.headFill != nil {
			p.rect(x, y, w, h, o.radius, *o.headFill)
		}
		if o.headTop > 0 {
			p.hline(x, y, w, o.headTop, o.headLine)
		}
		if o.headBottom > 0 {
			p.hline(x, y+h, w, o.headBottom, o.headLine)
		}
		d.gridLines(p, o.grid, x, y, w, h, cs, true)
	}
	t.paintRow = func(p *painter, x, y, w, h float64, i int, last bool, cs []float64) {
		if o.zebra != nil && i%2 == 1 {
			p.rect(x, y, w, h, o.radius, *o.zebra)
		}
		if o.rowLine != nil && (!last || o.lastLine) {
			p.hline(x, y+h, w, o.rowW, *o.rowLine, o.rowDash...)
		}
		d.gridLines(p, o.grid, x, y, w, h, cs, false)
	}
	return t
}

func (d *D) gridLines(p *painter, c *draw.Color, x, y, w, h float64, cols []float64, top bool) {
	if c == nil {
		return
	}
	if top {
		p.hline(x, y, w, .6, *c)
	}
	p.hline(x, y+h, w, .6, *c)
	p.vline(x, y, h, .6, *c)
	for _, cw := range cols {
		x += cw
		p.vline(x, y, h, .6, *c)
	}
}

// itemText is the description cell: a title with details, in one or two
// languages.
func (d *D) itemText(i int, o itemLook) node {
	it := d.inv.Items[i]
	title, desc := d.pair(it.Title, it.TitleAr), d.pair(it.Description, it.DescriptionAr)
	if title.empty() {
		title, desc = desc, text{}
	}
	if title.empty() {
		title.A = "-"
	}
	one := func(t, s string, a align) node {
		return vstack(1.5, d.words(t, o.title.with(a)), d.words(s, o.desc.with(a)))
	}
	if title.B == "" && desc.B == "" {
		return one(title.A, desc.A, start)
	}
	if o.facing {
		return hstack(12, flex(1, one(title.A, desc.A, start)), flex(1, one(title.B, desc.B, end)))
	}
	soft := d.quiet(o.title)
	soft.weight = 400
	soft = soft.in(d.soft)
	return vstack(1.5, d.words(title.A, o.title), d.words(title.B, soft), d.words(desc.A, o.desc), d.words(desc.B, o.desc))
}

// ---- totals ----

type sumLook struct {
	line, total, balance look
	lineV, totalV, balV  look // figures; zero size copies the label's look
	gap                  float64
	padX                 float64
	totalBox, balanceBox func(n node) node
	rules                *draw.Color
}

func (d *D) sumRows(o sumLook) node {
	var kids []node
	rows := d.sums()
	for _, s := range rows {
		lab, val := o.line, o.lineV
		v := d.amount(s.value)
		switch s.kind {
		case "total":
			lab, val, v = o.total, o.totalV, d.money(s.value)
		case "balance":
			lab, val, v = o.balance, o.balV, d.money(s.value)
		}
		n := d.sumRow(s.label, v, lab, val)
		switch {
		case s.kind == "total" && o.totalBox != nil:
			n = o.totalBox(n)
		case s.kind == "balance" && o.balanceBox != nil:
			n = o.balanceBox(n)
		default:
			n = inset(0, o.padX, n)
		}
		if o.rules != nil && len(kids) > 0 && s.kind == "line" {
			kids = append(kids, rule(.5, *o.rules))
		}
		kids = append(kids, n)
	}
	return vstack(o.gap, kids...)
}

// inWords spells the total out when the company asks for it.
func (d *D) inWords(lab, val look) node {
	if !d.org.AmountInWords {
		return nil
	}
	v := d.tot.Total
	a, b := d.loc.InWords(v, d.inv.Currency), ""
	if d.bi {
		b = d.alt.InWords(v, d.inv.Currency)
	}
	if a == "" {
		return nil
	}
	return vstack(2, d.inline(d.t("inWords"), lab), d.words(a, val), d.words(b, val))
}

// ---- closing sections ----

func (d *D) section(key string, lab look, gap float64, body ...node) node {
	b := vstack(1, body...)
	if len(b.kids) == 0 {
		return nil
	}
	return vstack(gap, append([]node{d.inline(d.t(key), lab)}, b.kids...)...)
}

func (d *D) notes(lab, val look) node {
	n := d.pair(d.inv.Notes, d.inv.NotesAr)
	if val.leading == 0 {
		val.leading = 1.45
	}
	return d.section("notes", lab, 3, d.words(n.A, val), d.words(n.B, val))
}

// payInfo is how to pay: bank details and accepted methods, while money is owed.
func (d *D) payInfo(lab, val look) node {
	if !d.collects() || d.tot.Balance <= 0 {
		return nil
	}
	if val.leading == 0 {
		val.leading = 1.45
	}
	var a, b []string
	for _, m := range d.org.PaymentMethods {
		t := d.method(m)
		a = append(a, t.A)
		if t.B != "" {
			b = append(b, t.B)
		}
	}
	sep, sep2 := ", ", "، "
	if d.ar {
		sep, sep2 = sep2, sep
	}
	return vstack(8,
		d.section("bank", lab, 3, d.words(d.org.BankDetails, val)),
		d.section("payBy", lab, 3, d.label(strings.Join(a, sep), val), d.words(strings.Join(b, sep2), val)),
	)
}

// abreast sets the parts of a stack side by side instead.
func abreast(gap float64, n node) node {
	s, ok := n.(*stack)
	if !ok || isNil(s) {
		return nil
	}
	h := hstack(gap)
	for _, k := range s.kids {
		h.cols = append(h.cols, flex(1, k))
	}
	return h
}

// received lists payments made against the invoice.
func (d *D) received(lab, head, cell look, line draw.Color) node {
	if len(d.inv.Payments) == 0 || !d.collects() {
		return nil
	}
	hasRef := false
	for _, p := range d.inv.Payments {
		hasRef = hasRef || strings.TrimSpace(p.Reference) != ""
	}
	keys := []string{"date", "method"}
	if hasRef {
		keys = append(keys, "reference")
	}
	t := &table{padY: 3.5, headPad: 3, flush: true, padX: 6}
	for _, k := range keys {
		t.head = append(t.head, d.either(d.t(k), head))
	}
	t.head = append(t.head, d.inline(d.t("amount"), head.with(end)))
	wide := 0.0
	var figs []*textNode
	for _, p := range d.inv.Payments {
		m := d.method(p.Method)
		n := d.label(d.amount(p.Amount), cell.with(figures))
		figs = append(figs, n)
		wide = max(wide, n.natural())
		row := []node{d.label(d.loc.Date(p.Date), cell), d.either(m, cell)}
		if hasRef {
			row = append(row, d.words(p.Reference, cell))
		}
		t.rows = append(t.rows, append(row, n))
	}
	for _, n := range figs {
		n.fixed = d.e.Layout(n.spans, n.dir, 0)
		n.fixed.Width = wide
	}
	t.widths = func(w float64) []float64 {
		out := make([]float64, len(t.head))
		for i := range out {
			out[i] = w / float64(len(out))
		}
		return out
	}
	t.paintHead = func(p *painter, x, y, w, h float64, _ []float64) { p.hline(x, y+h, w, .5, line) }
	t.paintRow = func(p *painter, x, y, w, h float64, _ int, last bool, _ []float64) {
		if !last {
			p.hline(x, y+h, w, .4, draw.Mix(line, draw.White, .5))
		}
	}
	return vstack(4, d.inline(d.t("payments"), lab), t)
}

// signatures leaves room for a signature and a stamp.
func (d *D) signatures(lab look, line draw.Color, keys ...string) node {
	var cols []col
	for _, k := range keys {
		cols = append(cols, flex(1, vstack(5, space(34), rule(.6, line), d.inline(d.t(k), lab))))
	}
	return hstack(36, cols...)
}

// ---- status ----

// statusText is worth printing only when it tells the customer something.
func (d *D) statusText() (text, draw.Color) {
	col := map[string]string{
		"draft": "#5f6b69", "paid": "#17714a", "partially_paid": "#8a5a00", "overdue": "#b3261e", "cancelled": "#5f6b69",
	}[d.status]
	if col == "" || d.inv.Kind != "invoice" && d.status != "draft" && d.status != "cancelled" {
		return text{}, draw.Color{}
	}
	return d.t("status." + d.status), hex(col)
}

// chip is a small outlined status.
func (d *D) chip(size, r float64) node {
	t, c := d.statusText()
	if t.empty() {
		return nil
	}
	l := look{size: size, weight: 600, leading: 1.2}.in(c)
	return outlined(size*.4, size*.9, r, .8, draw.Mix(c, draw.White, .35), d.inline(t, l))
}

// solidChip is a status on a coloured ground, for dark areas.
func (d *D) solidChip(size, r float64) node {
	t, c := d.statusText()
	if t.empty() {
		return nil
	}
	l := look{size: size, weight: 600, leading: 1.2}.in(c)
	return panel(size*.45, size*.9, r, draw.Mix(c, draw.White, .88), d.inline(t, l))
}

// watermark writes the draft status across every page, under the content.
func (d *D) watermark(doc *draw.Document) {
	t := d.t("status.draft")
	s := t.A
	if t.B != "" {
		s += "  " + t.B
	}
	st := typeset.Style{Family: typeset.Cairo, Size: 100, Weight: 700, Leading: 1.2, Color: draw.Mix(draw.White, hex("#5f6b69"), .11)}
	b := d.e.Text(s, st, d.dir(), 0)
	ln := b.Lines[0]
	for _, p := range doc.Pages {
		k := min(p.W*.86/ln.Width, 1.5)
		const angle = -math.Pi / 5
		sin, cos := math.Sincos(angle)
		var segs []draw.Seg
		for _, r := range ln.Runs {
			segs = append(segs, draw.Outline(r, func(x, y float64) draw.Point {
				x, y = (x-ln.Width/2)*k, (y+st.Size*.35)*k
				return draw.Point{X: p.W/2 + x*cos - y*sin, Y: p.H/2 + x*sin + y*cos}
			})...)
		}
		c := st.Color
		p.Ops = append([]any{draw.Path{Segs: segs, Fill: &c}}, p.Ops...)
	}
}

// ---- running parts ----

func (d *D) pageLabel(page, pages int, l look) *textNode {
	a, b := "Page ", " of "
	if d.ar {
		a, b = "صفحة ", " من "
	}
	return d.label(a+d.loc.Int(page)+b+d.loc.Int(pages), l)
}

// carry opens continuation pages: who, and which document.
func (d *D) carry(l look, line draw.Color) node {
	return vstack(6,
		hstack(12, flex(1, d.words(d.sellerParty().name.A, l)), auto(d.label(d.title().A+" "+d.number(), l.with(end)))),
		rule(.5, line), space(8))
}

// foot prints contact details and page numbers along the bottom edge.
func (d *D) foot(p *painter, s, w, y float64, page, pages int, left string, l look) {
	if left != "" {
		if b := d.words(left, l); b != nil {
			b.paint(p, s, y, w-60)
		}
	}
	if pages > 1 {
		d.pageLabel(page, pages, l.with(end)).paint(p, s, y, w)
	}
}

func (d *D) contactLine(pt party) string { return strings.Join(pt.contacts(), "   ") }

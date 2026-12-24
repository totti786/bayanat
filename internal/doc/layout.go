package doc

import (
	"math"

	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/typeset"
)

// Everything below speaks in logical coordinates: x runs from the edge where
// reading starts. The painter turns them into physical ones, so one layout
// serves both directions and mirrors perfectly.

type align uint8

const (
	start align = iota
	end
	center
	figures // right-aligned within the widest line, so decimals line up in both directions
)

// painter draws onto one page.
type painter struct {
	page *draw.Page
	rtl  bool
}

// left converts a logical span to its physical left edge.
func (p *painter) left(x, w float64) float64 {
	if p.rtl {
		return p.page.W - x - w
	}
	return x
}

func (p *painter) add(op any) { p.page.Ops = append(p.page.Ops, op) }

func (p *painter) rect(x, y, w, h, r float64, fill draw.Color) {
	if w > 0 && h > 0 {
		p.add(draw.Path{Segs: draw.Rect(p.left(x, w), y, w, h, r), Fill: &fill})
	}
}

func (p *painter) frame(x, y, w, h, r, sw float64, c draw.Color) {
	p.add(draw.Path{Segs: draw.Rect(p.left(x, w), y, w, h, r), Stroke: &c, Width: sw})
}

func (p *painter) hline(x, y, w, sw float64, c draw.Color, dash ...float64) {
	l := p.left(x, w)
	p.add(draw.Path{Segs: draw.Polyline(draw.Point{X: l, Y: y}, draw.Point{X: l + w, Y: y}), Stroke: &c, Width: sw, Dash: dash})
}

func (p *painter) vline(x, y, h, sw float64, c draw.Color, dash ...float64) {
	l := p.left(x, 0)
	p.add(draw.Path{Segs: draw.Polyline(draw.Point{X: l, Y: y}, draw.Point{X: l, Y: y + h}), Stroke: &c, Width: sw, Dash: dash})
}

// poly fills a polygon given in logical coordinates.
func (p *painter) poly(c draw.Color, pts ...draw.Point) {
	for i := range pts {
		pts[i].X = p.left(pts[i].X, 0)
	}
	p.add(draw.Path{Segs: draw.Poly(pts...), Fill: &c})
}

// block places laid out text in a column.
func (p *painter) block(b *typeset.Block, x, y, w float64, a align) {
	l := p.left(x, w)
	for _, ln := range b.Lines {
		off := 0.0
		switch a {
		case start:
			if p.rtl {
				off = w - ln.Width
			}
		case end:
			if !p.rtl {
				off = w - ln.Width
			}
		case center:
			off = (w - ln.Width) / 2
		case figures:
			off = b.Width - ln.Width
			if !p.rtl {
				off = w - ln.Width
			}
		}
		for _, r := range ln.Runs {
			p.add(draw.Text{X: l + off + r.X, Y: y + ln.Baseline, Run: r})
		}
		y += ln.Height
	}
}

// node is a piece of layout.
type node interface {
	height(w float64) float64
	paint(p *painter, x, y, w float64)
}

// A natural node knows how wide it wants to be.
type natural interface{ natural() float64 }

func naturalWidth(n node) float64 {
	if v, ok := n.(natural); ok {
		return v.natural()
	}
	return 0
}

// A splitter can continue on the next page. head is nil when nothing useful
// fits in the space available.
type splitter interface {
	split(w, avail float64) (head, tail node)
}

// ---- text ----

type textNode struct {
	e     *typeset.Engine
	spans []typeset.Span
	dir   typeset.Dir
	al    align
	max   float64 // widest measure, 0 for none
	fixed *typeset.Block
	cache map[float64]*typeset.Block
}

func (t *textNode) lay(w float64) *typeset.Block {
	if t.fixed != nil {
		return t.fixed
	}
	if t.max > 0 && w > t.max {
		w = t.max
	}
	w = math.Round(w*100) / 100
	if b, ok := t.cache[w]; ok {
		return b
	}
	b := t.e.Layout(t.spans, t.dir, w)
	if t.cache == nil {
		t.cache = map[float64]*typeset.Block{}
	}
	t.cache[w] = b
	return b
}

func (t *textNode) height(w float64) float64 { return t.lay(w).Height }
func (t *textNode) natural() float64 {
	return math.Ceil(t.e.Layout(t.spans, t.dir, 0).Width*100+1) / 100
}
func (t *textNode) paint(p *painter, x, y, w float64) { p.block(t.lay(w), x, y, w, t.al) }

func (t *textNode) split(w, avail float64) (node, node) {
	b := t.lay(w)
	n, h := 0, 0.0
	for n < len(b.Lines) && h+b.Lines[n].Height <= avail {
		h += b.Lines[n].Height
		n++
	}
	if n == len(b.Lines) {
		return t, nil
	}
	if len(b.Lines)-n == 1 { // no lone last line on the next page
		n--
	}
	if n < 2 {
		return nil, t
	}
	part := func(ls []typeset.Line) node {
		o := &typeset.Block{Lines: ls, Width: b.Width, RTL: b.RTL}
		for _, l := range ls {
			o.Height += l.Height
		}
		return &textNode{e: t.e, spans: t.spans, dir: t.dir, al: t.al, fixed: o}
	}
	return part(b.Lines[:n]), part(b.Lines[n:])
}

// ---- containers ----

type stack struct {
	gap  float64
	kids []node
}

// vstack piles nodes up, ignoring nil ones.
func vstack(gap float64, kids ...node) *stack {
	s := &stack{gap: gap}
	for _, k := range kids {
		if !isNil(k) {
			s.kids = append(s.kids, k)
		}
	}
	return s
}

func isNil(n node) bool {
	switch v := n.(type) {
	case nil:
		return true
	case *textNode:
		return v == nil
	case *stack:
		return v == nil || len(v.kids) == 0
	case *hbox:
		return v == nil
	case *pad:
		return v == nil || isNil(v.n) && v.minH == 0
	case *placed:
		return v == nil || isNil(v.n)
	case *table:
		return v == nil
	case *drawing:
		return v == nil
	case firstFit:
		return len(v) == 0
	}
	return false
}

func (s *stack) height(w float64) float64 {
	h := 0.0
	for i, k := range s.kids {
		if i > 0 {
			h += s.gap
		}
		h += k.height(w)
	}
	return h
}

func (s *stack) natural() float64 {
	m := 0.0
	for _, k := range s.kids {
		m = max(m, naturalWidth(k))
	}
	return m
}

func (s *stack) paint(p *painter, x, y, w float64) {
	for _, k := range s.kids {
		k.paint(p, x, y, w)
		y += k.height(w) + s.gap
	}
}

func (s *stack) split(w, avail float64) (node, node) {
	h := 0.0
	for i, k := range s.kids {
		kh := k.height(w)
		if h+kh <= avail {
			h += kh + s.gap
			continue
		}
		head, tail := []node(nil), s.kids[i:]
		head = append(head, s.kids[:i]...)
		if sp, ok := k.(splitter); ok {
			if a, b := sp.split(w, avail-h); a != nil {
				head = append(head, a)
				if b == nil {
					tail = s.kids[i+1:]
				} else {
					tail = append([]node{b}, s.kids[i+1:]...)
				}
				return &stack{s.gap, head}, &stack{s.gap, tail}
			}
		}
		if len(head) < 2 { // a heading alone is no use
			return nil, s
		}
		return &stack{s.gap, head}, &stack{s.gap, tail}
	}
	return s, nil
}

// col is a column in a row: a fixed width, its natural width, or a share of
// what is left.
type col struct {
	n     node
	fixed float64
	flex  float64
	al    align // position of a narrower natural node; start, end or center
	mid   bool  // centre vertically
	low   bool  // sit on the bottom edge
}

func fixed(w float64, n node) col { return col{n: n, fixed: w} }
func flex(f float64, n node) col  { return col{n: n, flex: f} }
func auto(n node) col             { return col{n: n} }

func (c col) middle() col { c.mid = true; return c }
func (c col) bottom() col { c.low = true; return c }

type hbox struct {
	gap  float64
	cols []col
}

func hstack(gap float64, cols ...col) *hbox {
	h := &hbox{gap: gap}
	for _, c := range cols {
		if !isNil(c.n) || c.flex > 0 || c.fixed > 0 {
			h.cols = append(h.cols, c)
		}
	}
	return h
}

func (h *hbox) widths(w float64) []float64 {
	out := make([]float64, len(h.cols))
	left, share := w-h.gap*float64(len(h.cols)-1), 0.0
	for i, c := range h.cols {
		switch {
		case c.flex > 0:
			share += c.flex
			continue
		case c.fixed > 0:
			out[i] = c.fixed
		case !isNil(c.n):
			out[i] = min(naturalWidth(c.n), max(left, 0))
		}
		left -= out[i]
	}
	for i, c := range h.cols {
		if c.flex > 0 {
			out[i] = max(left, 0) * c.flex / share
		}
	}
	return out
}

func (h *hbox) height(w float64) float64 {
	m := 0.0
	for i, cw := range h.widths(w) {
		if n := h.cols[i].n; !isNil(n) {
			m = max(m, n.height(cw))
		}
	}
	return m
}

func (h *hbox) natural() float64 {
	s := h.gap * float64(len(h.cols)-1)
	for _, c := range h.cols {
		if c.fixed > 0 {
			s += c.fixed
		} else if !isNil(c.n) {
			s += naturalWidth(c.n)
		}
	}
	return s
}

func (h *hbox) paint(p *painter, x, y, w float64) {
	full := h.height(w)
	for i, cw := range h.widths(w) {
		if n := h.cols[i].n; !isNil(n) {
			dy := 0.0
			if h.cols[i].mid {
				dy = (full - n.height(cw)) / 2
			} else if h.cols[i].low {
				dy = full - n.height(cw)
			}
			n.paint(p, x, y+dy, cw)
		}
		x += cw + h.gap
	}
}

// pad surrounds a node with space and, optionally, a filled or outlined panel.
type pad struct {
	n          node
	t, e, b, s float64 // top, end, bottom, start
	fill       *draw.Color
	line       *draw.Color
	lineW      float64
	r          float64
	minH       float64
}

func inset(v, h float64, n node) *pad { return &pad{n: n, t: v, b: v, s: h, e: h} }

func panel(v, h, r float64, fill draw.Color, n node) *pad {
	p := inset(v, h, n)
	p.fill, p.r = &fill, r
	return p
}

func outlined(v, h, r, lw float64, line draw.Color, n node) *pad {
	p := inset(v, h, n)
	p.line, p.lineW, p.r = &line, lw, r
	return p
}

func (b *pad) height(w float64) float64 {
	h := b.t + b.b
	if !isNil(b.n) {
		h += b.n.height(w - b.s - b.e)
	}
	return max(h, b.minH)
}

func (b *pad) natural() float64 { return naturalWidth(b.n) + b.s + b.e }

func (b *pad) paint(p *painter, x, y, w float64) {
	h := b.height(w)
	if b.fill != nil {
		p.rect(x, y, w, h, b.r, *b.fill)
	}
	if !isNil(b.n) {
		b.n.paint(p, x+b.s, y+b.t, w-b.s-b.e)
	}
	if b.line != nil {
		p.frame(x, y, w, h, b.r, b.lineW, *b.line)
	}
}

func (b *pad) split(w, avail float64) (node, node) {
	sp, ok := b.n.(splitter)
	if !ok {
		return nil, b
	}
	h, t := sp.split(w-b.s-b.e, avail-b.t-b.b)
	if h == nil {
		return nil, b
	}
	if t == nil {
		return b, nil
	}
	x, y := *b, *b
	x.n, y.n = h, t
	return &x, &y
}

// drawing is a fixed-size piece of artwork.
type drawing struct {
	w, h float64
	gap  bool // blank space, which may shrink
	fn   func(p *painter, x, y, w float64)
}

func (d *drawing) height(float64) float64            { return d.h }
func (d *drawing) natural() float64                  { return d.w }
func (d *drawing) paint(p *painter, x, y, w float64) { d.fn(p, x, y, w) }

func space(h float64) node {
	return &drawing{h: h, gap: true, fn: func(*painter, float64, float64, float64) {}}
}

// strut is blank space that never shrinks.
func strut(h float64) node { return &drawing{h: h, fn: func(*painter, float64, float64, float64) {}} }

func rule(w float64, c draw.Color, dash ...float64) node {
	return &drawing{h: w, fn: func(p *painter, x, y, cw float64) { p.hline(x, y+w/2, cw, w, c, dash...) }}
}

// place puts a node at its natural width somewhere in the space given.
type placed struct {
	n  node
	al align
	w  float64 // width override
}

func place(a align, n node) *placed { return &placed{n: n, al: a} }

func placeW(a align, w float64, n node) *placed { return &placed{n: n, al: a, w: w} }

func (c *placed) size(w float64) float64 {
	if c.w > 0 {
		return min(c.w, w)
	}
	return min(naturalWidth(c.n), w)
}
func (c *placed) height(w float64) float64 { return c.n.height(c.size(w)) }
func (c *placed) natural() float64 {
	if c.w > 0 {
		return c.w
	}
	return naturalWidth(c.n)
}
func (c *placed) paint(p *painter, x, y, w float64) {
	cw := c.size(w)
	switch c.al {
	case end, figures:
		x += w - cw
	case center:
		x += (w - cw) / 2
	}
	c.n.paint(p, x, y, cw)
}

// firstFit uses the first alternative that fits on its lines without wrapping,
// or the last one.
type firstFit []node

func (f firstFit) pick(w float64) node {
	for _, n := range f[:len(f)-1] {
		if naturalWidth(n) <= w+.01 {
			return n
		}
	}
	return f[len(f)-1]
}
func (f firstFit) height(w float64) float64          { return f.pick(w).height(w) }
func (f firstFit) natural() float64                  { return naturalWidth(f[0]) }
func (f firstFit) paint(p *painter, x, y, w float64) { f.pick(w).paint(p, x, y, w) }

// ---- tables ----

// table is a set of rows under a header that repeats on every page.
type table struct {
	widths  func(w float64) []float64
	head    []node
	rows    [][]node
	padY    float64
	padX    float64
	headPad float64
	flush   bool // no padding at the outer edges
	gapHead float64
	tail    node // kept with the last row
	tailGap float64

	paintHead func(p *painter, x, y, w, h float64, cols []float64)
	paintRow  func(p *painter, x, y, w, h float64, i int, last bool, cols []float64)
}

func (t *table) cells(cols []float64) (xs, ws []float64) {
	x := 0.0
	for i, c := range cols {
		l, r := t.padX, t.padX
		if t.flush && i == 0 {
			l = 0
		}
		if t.flush && i == len(cols)-1 {
			r = 0
		}
		xs, ws = append(xs, x+l), append(ws, c-l-r)
		x += c
	}
	return
}

func (t *table) rowHeight(row []node, cols []float64, padY float64) float64 {
	_, ws := t.cells(cols)
	h := 0.0
	for i, n := range row {
		if !isNil(n) {
			h = max(h, n.height(ws[i]))
		}
	}
	return h + 2*padY
}

func (t *table) drawRow(p *painter, row []node, cols []float64, x, y, padY, h float64, low bool) {
	xs, ws := t.cells(cols)
	for i, n := range row {
		if !isNil(n) {
			dy := padY
			if low {
				dy = h - padY - n.height(ws[i])
			}
			n.paint(p, x+xs[i], y+dy, ws[i])
		}
	}
}

func (t *table) headHeight(cols []float64) float64 {
	if t.head == nil {
		return 0
	}
	return t.rowHeight(t.head, cols, t.headPad) + t.gapHead
}

func (t *table) drawHead(p *painter, x, y, w float64, cols []float64) float64 {
	if t.head == nil {
		return y
	}
	h := t.rowHeight(t.head, cols, t.headPad)
	if t.paintHead != nil {
		t.paintHead(p, x, y, w, h, cols)
	}
	t.drawRow(p, t.head, cols, x, y, t.headPad, h, true)
	return y + h + t.gapHead
}

func (t *table) drawBody(p *painter, x, y, w, h float64, i int, cols []float64, row []node) {
	if t.paintRow != nil {
		t.paintRow(p, x, y, w, h, i, i == len(t.rows)-1, cols)
	}
	t.drawRow(p, row, cols, x, y, t.padY, h, false)
}

// height and paint serve small tables that never break across pages.
func (t *table) height(w float64) float64 {
	cols := t.widths(w)
	h := t.headHeight(cols)
	for _, r := range t.rows {
		h += t.rowHeight(r, cols, t.padY)
	}
	if !isNil(t.tail) {
		h += t.tailGap + t.tail.height(w)
	}
	return h
}

func (t *table) paint(p *painter, x, y, w float64) {
	cols := t.widths(w)
	y = t.drawHead(p, x, y, w, cols)
	for i, r := range t.rows {
		h := t.rowHeight(r, cols, t.padY)
		t.drawBody(p, x, y, w, h, i, cols, r)
		y += h
	}
	if !isNil(t.tail) {
		t.tail.paint(p, x, y+t.tailGap, w)
	}
}

// ---- pages ----

// sheet describes how a style fills its pages.
type sheet struct {
	w, h         float64
	start, end   float64 // side margins
	top, nextTop float64
	bottom       float64
	body         []node
	foot         node // pinned to the bottom of the last page
	footGap      float64
	under        func(p *painter, page int)        // background, drawn beneath the content
	over         func(p *painter, page, pages int) // page furniture
	running      node                              // opens every page after the first
	grow         bool                              // one page, as tall as the content
}

func (d *D) compose(s sheet) []*draw.Page {
	if s.w == 0 {
		s.w, s.h = d.pw, d.ph
	}
	if s.nextTop == 0 {
		s.nextTop = s.top
	}
	cw := s.w - s.start - s.end
	var pages []*painter
	var y, bottom float64
	fresh := true // nothing on this page yet
	next := func() *painter {
		p := &painter{page: &draw.Page{W: s.w, H: s.h}, rtl: d.rtl}
		pages = append(pages, p)
		y, bottom, fresh = s.top, s.h-s.bottom, true
		if len(pages) > 1 {
			y = s.nextTop
			if !isNil(s.running) {
				s.running.paint(p, s.start, y, cw)
				y += s.running.height(cw)
			}
		}
		if s.grow {
			bottom = math.Inf(1)
		}
		return p
	}
	p := next()
	put := func(n node) {
		h := n.height(cw)
		for y+h > bottom+0.01 {
			if sp, ok := n.(splitter); ok {
				if a, b := sp.split(cw, bottom-y); a != nil {
					a.paint(p, s.start, y, cw)
					if b == nil {
						y += a.height(cw)
						return
					}
					p, n, h = next(), b, b.height(cw)
					continue
				}
			}
			if fresh {
				break // taller than a page and unsplittable
			}
			p = next()
		}
		n.paint(p, s.start, y, cw)
		y += h
		fresh = false
	}
	for _, n := range s.body {
		if isNil(n) {
			continue
		}
		if g, ok := n.(*drawing); ok && g.gap {
			if !fresh || len(pages) == 1 { // no leading space on a new page
				y += g.h * d.air
			}
			continue
		}
		t, ok := n.(*table)
		if !ok {
			put(n)
			continue
		}
		cols := t.widths(cw)
		headH := t.headHeight(cols)
		if y+headH+30 > bottom && !fresh {
			p = next()
		}
		y = t.drawHead(p, s.start, y, cw, cols)
		tailH := 0.0
		if !isNil(t.tail) {
			tailH = t.tailGap + t.tail.height(cw)
		}
		onPage := 0
		for i, r := range t.rows {
			h := t.rowHeight(r, cols, t.padY)
			need := h
			if i == len(t.rows)-1 && tailH < (s.h-s.nextTop-s.bottom)/2 {
				need += tailH // totals never stand alone on a page
			}
			for y+need > bottom+0.01 && (onPage > 0 || y+h > bottom+0.01) {
				if y+h > bottom && h > 120 { // split a very tall row
					if a, b := t.splitRow(r, cols, bottom-y); a != nil {
						ah := t.rowHeight(a, cols, t.padY)
						t.drawBody(p, s.start, y, cw, ah, i, cols, a)
						r = b
						h = t.rowHeight(r, cols, t.padY)
						need = h
					} else if onPage == 0 {
						break
					}
				} else if onPage == 0 {
					break
				}
				p = next()
				y = t.drawHead(p, s.start, y, cw, cols)
				onPage = 0
			}
			t.drawBody(p, s.start, y, cw, h, i, cols, r)
			y += h
			onPage++
			fresh = false
		}
		if tailH > 0 {
			y += t.tailGap
			put(t.tail)
		}
	}
	if !isNil(s.foot) {
		h := s.foot.height(cw)
		if s.grow {
			put(s.foot)
		} else {
			if y+s.footGap+h > bottom+0.01 && !fresh {
				p = next()
			}
			s.foot.paint(p, s.start, bottom-h, cw)
		}
	}
	if s.grow {
		p.page.H = y + s.bottom
	}

	out := make([]*draw.Page, len(pages))
	for i, p := range pages {
		content := p.page.Ops
		p.page.Ops = nil
		if s.under != nil {
			s.under(p, i+1)
		}
		p.page.Ops = append(p.page.Ops, content...)
		if s.over != nil {
			s.over(p, i+1, len(pages))
		}
		out[i] = p.page
	}
	return out
}

// splitRow divides an item whose description is longer than the page.
func (t *table) splitRow(row []node, cols []float64, avail float64) (head, tail []node) {
	_, ws := t.cells(cols)
	avail -= 2 * t.padY
	head, tail = make([]node, len(row)), make([]node, len(row))
	for i, n := range row {
		if isNil(n) {
			continue
		}
		if n.height(ws[i]) <= avail {
			head[i] = n
			continue
		}
		sp, ok := n.(splitter)
		if !ok {
			return nil, nil
		}
		a, b := sp.split(ws[i], avail)
		if a == nil {
			return nil, nil
		}
		head[i], tail[i] = a, b
	}
	return head, tail
}

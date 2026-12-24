package web

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
	"github.com/totti786/bayanat/internal/rates"
	"github.com/totti786/bayanat/internal/store"
)

// month is one column of the chart, in the report currency.
type month struct {
	Start            time.Time
	Billed, Received int64
	BilledH, RecvH   int // height in thousandths of the scale
}

type bucket struct {
	Label  string
	Amount int64
	Count  int
	Share  int // thousandths of the total
}

type debtor struct {
	ID, Name, NameAr string
	Owed, Late       sums  // in the currencies they were invoiced in
	order            int64 // in the report currency, for sorting
}

// converter adds amounts in a report currency and remembers what it could not
// convert, rather than guessing.
type converter struct {
	t       *rates.Table
	missing map[string]bool
}

func (v *converter) add(to *int64, amount int64, currency string) {
	if n, ok := v.t.Convert(amount, currency); ok {
		*to += n
	} else if amount != 0 {
		v.missing[currency] = true
	}
}

func dashboard(c *req) error {
	cur := c.Org.ReportCurrency
	if cur == "" {
		cur = c.Org.DefaultCurrency
	}
	open, _, err := c.s.db.Invoices(c.ctx, c.Org.ID, store.Filter{Status: "open"})
	if err != nil {
		return err
	}
	now := time.Now()
	first := time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	billed, err := c.s.db.Issued(c.ctx, c.Org.ID, "", invoice.Day(first), "", invoice.KindInvoice, invoice.KindCreditNote)
	if err != nil {
		return err
	}
	received, err := c.s.db.Receipts(c.ctx, c.Org.ID, "", invoice.Day(first), "", false)
	if err != nil {
		return err
	}
	drafts, draftCount, err := c.s.db.Invoices(c.ctx, c.Org.ID, store.Filter{Status: invoice.Draft, Size: 4})
	if err != nil {
		return err
	}
	conv := &converter{&rates.Table{Base: cur}, map[string]bool{}}
	foreign := false
	for _, i := range open {
		foreign = foreign || i.Currency != cur
	}
	for _, i := range billed {
		foreign = foreign || i.Currency != cur
	}
	if foreign {
		conv.t = c.s.rates.For(c.ctx, cur)
	}

	var owed, late int64
	ages := []bucket{{Label: "Not due yet"}, {Label: "1–30 days late"}, {Label: "31–60 days late"}, {Label: "Over 60 days late"}}
	by := map[string]*debtor{}
	var attention []row
	lateCount := 0
	day, _ := invoice.ParseDay(invoice.Today(now))
	for _, r := range c.rows(open) {
		conv.add(&owed, r.T.Balance, r.Currency)
		d := by[r.ClientID]
		if d == nil {
			d = &debtor{ID: r.ClientID, Name: r.Client.Name, NameAr: r.Client.NameAr, Owed: sums{}, Late: sums{}}
			by[r.ClientID] = d
		}
		conv.add(&d.order, r.T.Balance, r.Currency)
		d.Owed[r.Currency] += r.T.Balance
		age := 0
		soon := false
		if r.DueDate != nil {
			due, _ := invoice.ParseDay(invoice.Day(*r.DueDate))
			days := int(day.Sub(due).Hours() / 24)
			soon = days >= -7
			switch {
			case days > 60:
				age = 3
			case days > 30:
				age = 2
			case days > 0:
				age = 1
			}
		}
		conv.add(&ages[age].Amount, r.T.Balance, r.Currency)
		ages[age].Count++
		if r.Status == invoice.Overdue {
			conv.add(&late, r.T.Balance, r.Currency)
			d.Late[r.Currency] += r.T.Balance
			lateCount++
		}
		if soon {
			attention = append(attention, r)
		}
	}
	for i := range ages {
		if owed > 0 {
			ages[i].Share = int(ages[i].Amount * 1000 / owed)
		}
	}
	sort.SliceStable(attention, func(i, j int) bool { return attention[i].DueDate.Before(*attention[j].DueDate) })
	var debtors []debtor
	for _, d := range by {
		debtors = append(debtors, *d)
	}
	sort.Slice(debtors, func(i, j int) bool {
		if debtors[i].order != debtors[j].order {
			return debtors[i].order > debtors[j].order
		}
		return debtors[i].ID < debtors[j].ID
	})

	months := make([]month, 12)
	for i := range months {
		months[i].Start = first.AddDate(0, i, 0)
	}
	at := func(t time.Time) *month {
		t = t.UTC()
		if n := (t.Year()-first.Year())*12 + int(t.Month()-first.Month()); n >= 0 && n < 12 {
			return &months[n]
		}
		return nil
	}
	for _, i := range billed {
		if m := at(i.IssueDate); m != nil {
			conv.add(&m.Billed, invoice.Compute(i, 0, now).Total, i.Currency)
		}
	}
	for _, p := range received {
		if m := at(p.Date); m != nil {
			conv.add(&m.Received, p.Amount, p.Currency)
		}
	}
	var top int64
	for _, m := range months {
		top = max(top, m.Billed, m.Received)
	}
	scale := niceScale(top, money.Pow10(cur))
	for i := range months {
		m := &months[i]
		m.BilledH, m.RecvH = int(max(m.Billed, 0)*1000/scale), int(max(m.Received, 0)*1000/scale)
	}
	var missing []string
	for m := range conv.missing {
		missing = append(missing, m)
	}
	sort.Strings(missing)
	return c.render("dashboard", map[string]any{
		"Currency": cur, "Owed": owed, "Late": late, "LateCount": lateCount, "OpenCount": len(open), "Ages": ages, "Attention": clip2(attention, 6), "AttentionAll": len(attention),
		"Debtors": clip2(debtors, 6), "Months": months, "This": months[11], "Scale": []int64{scale, scale / 4 * 3, scale / 2, scale / 4, 0}, "HasMonths": top > 0,
		"Drafts": drafts, "DraftCount": draftCount, "Missing": strings.Join(missing, ", "), "Foreign": foreign, "Empty": len(open)+len(billed)+draftCount == 0,
		"Setup": c.Org.Address == "" && c.Org.AddressAr == "" && c.Org.VATID == "",
	})
}

func clip2[T any](l []T, n int) []T { return l[:min(n, len(l))] }

// niceScale is a round number at or above top that divides into quarters.
func niceScale(top, unit int64) int64 {
	if top <= 0 {
		return 100 * unit
	}
	v := float64(top) / float64(unit)
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 4, 6, 8, 10} {
		if m*p >= v {
			return max(int64(math.Round(m*p*float64(unit))), 4)
		}
	}
	return int64(math.Round(10 * p * float64(unit)))
}

// ---- tax report ----

type taxRow struct {
	Rate     float64
	Net, Tax int64
	Count    int
}

// taxTable is the tax charged in one currency.
type taxTable struct {
	Currency           string
	Rows               []taxRow
	Net, Tax, Discount int64
	Count              int
	Credits            taxRow
}

func period(c *req) (from, to string, presets []preset) {
	now := time.Now()
	month := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC) }
	this := month(now.Year(), now.Month())
	q := month(now.Year(), (now.Month()-1)/3*3+1)
	year := month(now.Year(), 1)
	p := func(label string, a, b time.Time) preset {
		return preset{label, invoice.Day(a), invoice.Day(b.AddDate(0, 0, -1)), false}
	}
	presets = []preset{p("This month", this, this.AddDate(0, 1, 0)), p("Last month", this.AddDate(0, -1, 0), this),
		p("This quarter", q, q.AddDate(0, 3, 0)), p("Last quarter", q.AddDate(0, -3, 0), q),
		p("This year", year, year.AddDate(1, 0, 0)), p("Last year", year.AddDate(-1, 0, 0), year)}
	from, to = presets[2].From, presets[2].To
	if t, ok := invoice.ParseDay(c.r.URL.Query().Get("from")); ok {
		from = invoice.Day(t)
	}
	if t, ok := invoice.ParseDay(c.r.URL.Query().Get("to")); ok {
		to = invoice.Day(t)
	}
	for i := range presets {
		presets[i].On = presets[i].From == from && presets[i].To == to
	}
	return
}

type preset struct {
	Label, From, To string
	On              bool
}

func reportsPage(c *req) error {
	from, to, presets := period(c)
	l, err := c.s.db.Issued(c.ctx, c.Org.ID, "", from, to, invoice.KindInvoice, invoice.KindCreditNote)
	if err != nil {
		return err
	}
	tables := map[string]*taxTable{}
	for _, i := range l {
		t := tables[i.Currency]
		if t == nil {
			t = &taxTable{Currency: i.Currency}
			tables[i.Currency] = t
		}
		tot := invoice.Compute(i, 0, time.Now())
		if i.Kind == invoice.KindCreditNote {
			t.Credits.Net, t.Credits.Tax, t.Credits.Count = t.Credits.Net+tot.Subtotal, t.Credits.Tax+tot.Tax, t.Credits.Count+1
		} else {
			t.Count++
			t.Discount += tot.Discount
			seen := map[float64]bool{}
			for _, line := range tot.Lines {
				n := sort.Search(len(t.Rows), func(k int) bool { return t.Rows[k].Rate >= line.Rate })
				if n == len(t.Rows) || t.Rows[n].Rate != line.Rate {
					t.Rows = append(t.Rows[:n], append([]taxRow{{Rate: line.Rate}}, t.Rows[n:]...)...)
				}
				t.Rows[n].Net += line.Net
				t.Rows[n].Tax += line.Tax
				if !seen[line.Rate] {
					seen[line.Rate] = true
					t.Rows[n].Count++
				}
			}
		}
		t.Net += tot.Subtotal
		t.Tax += tot.Tax
	}
	var out []*taxTable
	for _, t := range tables {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Currency == c.Org.DefaultCurrency) != (out[j].Currency == c.Org.DefaultCurrency) {
			return out[i].Currency == c.Org.DefaultCurrency
		}
		return out[i].Currency < out[j].Currency
	})
	data := map[string]any{"Tables": out, "From": from, "To": to, "Presets": presets}
	if c.htmx() {
		return c.partial("reports", "results", data)
	}
	return c.render("reports", data)
}

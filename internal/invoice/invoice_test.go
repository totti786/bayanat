package invoice

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The fixture holds 400 invoices added up by the original implementation.
// Amounts on issued invoices must never move, so results must match exactly.
func TestComputeMatchesIssuedInvoices(t *testing.T) {
	raw, err := os.ReadFile("testdata/totals.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Inv struct {
			DiscountType, Status, Kind string
			DiscountValue              *float64
			TaxRate                    *float64
			TaxInclusive               bool
			DueDate                    *time.Time
		}
		Items []struct {
			Quantity  float64
			UnitPrice int64
			TaxRate   *float64
		}
		Pays []struct{ Amount int64 }
		Late float64
		Out  struct {
			Lines                                                              []struct{ Net, Tax, Total int64 }
			Subtotal, DiscountAmount, TaxAmount, Total, Paid, Balance, LateFee int64
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 400 {
		t.Fatalf("only %d cases", len(cases))
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for i, c := range cases {
		inv := &Invoice{DiscountType: c.Inv.DiscountType, Status: c.Inv.Status, Kind: c.Inv.Kind, TaxRate: c.Inv.TaxRate, TaxInclusive: c.Inv.TaxInclusive, DueDate: c.Inv.DueDate}
		if c.Inv.DiscountValue != nil {
			inv.DiscountValue = int64(*c.Inv.DiscountValue)
		}
		for _, it := range c.Items {
			inv.Items = append(inv.Items, Item{Quantity: it.Quantity, UnitPrice: it.UnitPrice, TaxRate: it.TaxRate})
		}
		for _, p := range c.Pays {
			inv.Payments = append(inv.Payments, Payment{Amount: p.Amount})
		}
		got := Compute(inv, c.Late, now)
		o := c.Out
		if got.Subtotal != o.Subtotal || got.Discount != o.DiscountAmount || got.Tax != o.TaxAmount || got.Total != o.Total || got.Paid != o.Paid || got.Balance != o.Balance || got.LateFee != o.LateFee {
			t.Errorf("case %d: got %+v, want %+v", i, got, o)
		}
		for j, l := range got.Lines {
			if w := o.Lines[j]; l.Net != w.Net || l.Tax != w.Tax || l.Total != w.Total {
				t.Errorf("case %d line %d: got %+v, want %+v", i, j, l, w)
			}
		}
	}
}

func TestEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 9, 17, 9, 0, 0, 0, time.UTC)
	day := func(s string) *time.Time { d, _ := ParseDay(s); return &d }
	item := []Item{{Quantity: 1, UnitPrice: 1000}}
	for _, c := range []struct {
		name string
		inv  Invoice
		want string
	}{
		{"draft", Invoice{Status: Draft, DueDate: day("2020-01-01")}, Draft},
		{"due today is not late", Invoice{Status: Sent, DueDate: day("2026-09-17")}, Sent},
		{"late", Invoice{Status: Sent, DueDate: day("2026-09-16")}, Overdue},
		{"late with a part payment", Invoice{Status: Sent, DueDate: day("2026-09-16"), Payments: []Payment{{Amount: 1}}}, Overdue},
		{"part paid", Invoice{Status: Sent, Payments: []Payment{{Amount: 1}}}, PartiallyPaid},
		{"paid off", Invoice{Status: Sent, Payments: []Payment{{Amount: 1000}}}, Paid},
		{"quotes do not go overdue", Invoice{Status: Sent, Kind: KindQuote, DueDate: day("2020-01-01")}, Sent},
		{"cancelled", Invoice{Status: Cancelled, DueDate: day("2020-01-01")}, Cancelled},
	} {
		c.inv.Items = item
		if got := EffectiveStatus(&c.inv, Compute(&c.inv, 0, now), now); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestNumber(t *testing.T) {
	for n, want := range map[int64]string{7: "INV-007", 42: "INV-042", 1234: "INV-1234"} {
		if got := Number("INV", n); got != want {
			t.Errorf("Number(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestTaxGroups(t *testing.T) {
	r := func(f float64) *float64 { return &f }
	inv := &Invoice{TaxRate: r(15), Items: []Item{{Quantity: 1, UnitPrice: 1000}, {Quantity: 2, UnitPrice: 500, TaxRate: r(5)}, {Quantity: 1, UnitPrice: 300}, {Quantity: 1, UnitPrice: 9, TaxRate: r(0)}}}
	g := Compute(inv, 0, time.Now()).TaxGroups()
	if len(g) != 2 || g[0] != (TaxGroup{5, 1000, 50}) || g[1] != (TaxGroup{15, 1300, 195}) {
		t.Errorf("groups = %+v", g)
	}
}

// Package invoice holds the business rules: what an invoice is made of, how it
// adds up and what state it is in. It knows nothing about storage or the web.
package invoice

import (
	"math"
	"strings"
	"time"
)

// Kind of document.
const (
	KindInvoice    = "invoice"
	KindQuote      = "quote"
	KindCreditNote = "credit_note"
)

// Stored statuses.
const (
	Draft     = "draft"
	Sent      = "sent"
	Paid      = "paid"
	Cancelled = "cancelled"
)

// Derived statuses, which depend on payments and the date.
const (
	PartiallyPaid = "partially_paid"
	Overdue       = "overdue"
)

// Statuses lists every effective status in display order.
var Statuses = []string{Draft, Sent, PartiallyPaid, Paid, Overdue, Cancelled}

// Org is a company that issues invoices.
type Org struct {
	ID, Name, NameAr      string
	Address, AddressAr    string
	Email, Phone, Website string
	VATID, BankDetails    string
	Logo                  []byte // encoded image, nil when unset
	LogoVersion           string // changes with the logo
	Prefix                string
	NextNumber            int64
	DefaultCurrency       string
	DefaultTaxName        string
	DefaultTaxRate        *float64
	TaxInclusive          bool
	EasternDigits         bool
	DefaultTemplate       string
	DefaultLang           string
	HijriDates            bool
	AmountInWords         bool
	PaymentMethods        []string
	LateFeePercent        float64
	ReportCurrency        string
	Accent                string // #rrggbb or empty
	SignKey, SignCert     string // PEM
	CreatedAt             time.Time
}

// Client is a customer of an Org.
type Client struct {
	ID, OrgID, Name, NameAr string
	Email, Phone            string
	Address, AddressAr      string
	TaxID, Currency         string
	Language                string
	PaymentTerms            int
	CreatedAt               time.Time
}

// Item is a line on an invoice. UnitPrice is in minor units.
type Item struct {
	ID                         string
	Title, TitleAr             string
	Description, DescriptionAr string
	Quantity                   float64
	UnitPrice                  int64
	TaxRate                    *float64 // nil inherits the invoice's rate
}

// Payment is money received against an invoice, in minor units.
type Payment struct {
	ID, InvoiceID string
	Amount        int64
	Method        string
	Date          time.Time
	Reference     string
	CreatedAt     time.Time
}

// Invoice is an invoice, quote or credit note.
type Invoice struct {
	ID, OrgID, ClientID string
	Number              string // empty until issued
	Lang                string // en, ar, en-ar or ar-en
	Currency            string
	IssueDate           time.Time
	DueDate, ExpiryDate *time.Time
	Status, Kind        string
	DiscountType        string // none, percentage or fixed
	DiscountValue       int64  // whole percent, or minor units
	TaxName             string
	TaxRate             *float64
	TaxInclusive        bool
	Template            string
	Notes, NotesAr      string
	SignedAt            *time.Time
	CreatedAt           time.Time

	Client   Client
	Items    []Item
	Payments []Payment
}

// Line is a computed invoice line, in minor units.
type Line struct {
	Quantity        float64
	UnitPrice       int64
	Rate            float64
	Net, Tax, Total int64
}

// Totals is a computed invoice, in minor units.
type Totals struct {
	Lines          []Line
	Subtotal       int64
	Discount       int64
	Tax            int64
	Total          int64
	Paid           int64
	LateFee        int64
	LateFeePercent float64
	Balance        int64
}

// TaxGroup is the tax charged at one rate.
type TaxGroup struct {
	Rate     float64
	Net, Tax int64
}

const epsilon = 2.220446049250313e-16

// Halves round up, toward positive infinity, as in the amounts already issued.
func round(v float64) float64 { return math.Floor(v + epsilon + 0.5) }

// Compute adds up an invoice and applies its payments. lateFeePercent is a
// one-time fee on the outstanding amount of overdue invoices.
func Compute(inv *Invoice, lateFeePercent float64, now time.Time) Totals {
	var t Totals
	base := 0.0
	if inv.TaxRate != nil {
		base = *inv.TaxRate
	}
	for _, it := range inv.Items {
		l := Line{Quantity: it.Quantity, UnitPrice: it.UnitPrice, Rate: base}
		if it.TaxRate != nil {
			l.Rate = *it.TaxRate
		}
		rate := l.Rate / 100
		gross := round(float64(it.UnitPrice) * it.Quantity)
		if inv.TaxInclusive {
			net := round(gross / (1 + rate))
			l.Net, l.Tax = int64(net), int64(gross-net)
		} else {
			l.Net, l.Tax = int64(gross), int64(round(gross*rate))
		}
		l.Total = l.Net + l.Tax
		t.Subtotal += l.Net
		t.Tax += l.Tax
		t.Lines = append(t.Lines, l)
	}
	switch inv.DiscountType {
	case "percentage":
		t.Discount = int64(round(float64(t.Subtotal) * float64(inv.DiscountValue) / 100))
	case "fixed":
		t.Discount = min(inv.DiscountValue, t.Subtotal+t.Tax)
	}
	t.Total = t.Subtotal + t.Tax - t.Discount
	for _, p := range inv.Payments {
		t.Paid += p.Amount
	}
	t.Balance = t.Total - t.Paid
	if lateFeePercent > 0 && EffectiveStatus(inv, t, now) == Overdue {
		t.LateFeePercent = lateFeePercent
		t.LateFee = int64(math.Floor(float64(t.Balance)*(lateFeePercent/100) + 0.5))
		t.Balance += t.LateFee
	}
	return t
}

// TaxGroups breaks the tax down by rate, lowest first, skipping untaxed lines.
func (t Totals) TaxGroups() []TaxGroup {
	var out []TaxGroup
next:
	for _, l := range t.Lines {
		if l.Rate == 0 {
			continue
		}
		for i := range out {
			if out[i].Rate == l.Rate {
				out[i].Net += l.Net
				out[i].Tax += l.Tax
				continue next
			}
		}
		out = append(out, TaxGroup{l.Rate, l.Net, l.Tax})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Rate < out[j-1].Rate; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// Taxed reports whether any line carries tax.
func (inv *Invoice) Taxed() bool {
	if inv.TaxRate != nil && *inv.TaxRate != 0 {
		return true
	}
	for _, it := range inv.Items {
		if it.TaxRate != nil && *it.TaxRate != 0 {
			return true
		}
	}
	return false
}

// EffectiveStatus derives what an invoice's status means today.
func EffectiveStatus(inv *Invoice, t Totals, now time.Time) string {
	switch inv.Status {
	case Draft, Cancelled, Paid:
		return inv.Status
	}
	if inv.Kind == KindQuote || inv.Kind == KindCreditNote {
		return Sent // neither ages nor collects payments
	}
	switch {
	case t.Paid >= t.Total:
		return Paid
	case inv.DueDate != nil && Day(*inv.DueDate) < Today(now):
		return Overdue
	case t.Paid > 0:
		return PartiallyPaid
	}
	return Sent
}

// Day is the calendar date of a stored timestamp, as yyyy-mm-dd. Dates are
// stored as UTC instants.
func Day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// Today is the current calendar date where the server runs.
func Today(now time.Time) string { return now.Format(time.DateOnly) }

// ParseDay reads a yyyy-mm-dd date.
func ParseDay(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(s))
	return t, err == nil && t.Year() >= 1970 && t.Year() <= 2200
}

// Number formats a sequential document number such as INV-007.
func Number(prefix string, n int64) string {
	s := ""
	for v := n; v > 0; v /= 10 {
		s = string(rune('0'+v%10)) + s
	}
	for len(s) < 3 {
		s = "0" + s
	}
	return prefix + "-" + s
}

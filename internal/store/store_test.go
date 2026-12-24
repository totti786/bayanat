package store

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
)

var ctx = context.Background()

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

// prisma unpacks a database written by the original app.
func prisma(t *testing.T) string {
	t.Helper()
	f, err := os.Open("testdata/prisma.db.gz")
	ok(t, err)
	defer f.Close()
	z, err := gzip.NewReader(f)
	ok(t, err)
	path := filepath.Join(t.TempDir(), "app.db")
	out, err := os.Create(path)
	ok(t, err)
	_, err = io.Copy(out, z)
	ok(t, errors.Join(err, out.Close()))
	return path
}

func TestUpgradeFromPrisma(t *testing.T) {
	path := prisma(t)
	s := open(t, path)
	if l, _ := filepath.Glob(path + ".before-*.bak"); len(l) != 1 {
		t.Errorf("backups: %v", l)
	}
	u := must[User](t)(s.UserByEmail(ctx, "Admin@Demo.com"))
	co := must[[]Company](t)(s.Companies(ctx, u.ID))
	if len(co) != 1 || co[0].Name != "Acme Solutions" || co[0].Role != Admin {
		t.Fatalf("companies: %+v", co)
	}
	org := must[*invoice.Org](t)(s.Org(ctx, co[0].ID))
	if org.NameAr != "حلول أكمة" || org.DefaultCurrency != "AED" || *org.DefaultTaxRate != 5 || len(org.PaymentMethods) != 3 || org.DefaultLang != "en" {
		t.Errorf("org: %+v", org)
	}
	list, n, err := s.Invoices(ctx, org.ID, Filter{})
	ok(t, err)
	if n != 2 || len(list) != 2 {
		t.Fatalf("%d of %d invoices", len(list), n)
	}
	var sent *invoice.Invoice
	for _, i := range list {
		if i.Number == "INV-0001" {
			sent = i
		}
	}
	// The totals the original app showed for this invoice.
	tot := invoice.Compute(sent, 0, sent.IssueDate)
	if tot.Total != 509250 || tot.Paid != 200000 || tot.Balance != 309250 || sent.Items[0].Description != "POS system setup" {
		t.Errorf("totals: %+v items: %+v", tot, sent.Items)
	}
	if got := sent.IssueDate.Format(time.RFC3339Nano); got != "2026-12-24T15:45:33.069Z" {
		t.Errorf("issue date %s", got)
	}
	ok(t, s.Close())

	// Opening it again changes nothing and makes no further backup.
	s = open(t, path)
	if l, _ := filepath.Glob(path + ".before-*.bak"); len(l) != 1 {
		t.Errorf("backups after reopening: %v", l)
	}
	var bad int
	rows, err := s.db.Query("PRAGMA foreign_key_check")
	ok(t, err)
	for rows.Next() {
		bad++
	}
	rows.Close()
	if bad > 0 {
		t.Errorf("%d broken references", bad)
	}
	// Dates written now sort and compare with the ones Prisma wrote.
	var mixed int
	ok(t, s.db.QueryRow(`SELECT count(*) FROM "Invoice" WHERE "createdAt" > ?`, stamp(time.Now())).Scan(&mixed))
	if stamp(time.UnixMilli(1798127133069)) != "2026-12-24T15:45:33.069+00:00" {
		t.Error("dates are not written the way Prisma writes them")
	}
}

func TestSchemaMatchesPrisma(t *testing.T) {
	dump := func(path string) map[string]string {
		s := open(t, path)
		m := map[string]string{}
		rows, err := s.db.Query(`SELECT m.name || '.' || c.name, c.type || c."notnull" || COALESCE(c.dflt_value, '') || c.pk
			FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' AND m.name NOT LIKE '\_%' ESCAPE '\'`)
		ok(t, err)
		defer rows.Close()
		for rows.Next() {
			var k, v string
			ok(t, rows.Scan(&k, &v))
			m[k] = v
		}
		return m
	}
	fresh, upgraded := dump(filepath.Join(t.TempDir(), "new.db")), dump(prisma(t))
	for k, v := range upgraded {
		if fresh[k] != v {
			t.Errorf("%s: fresh %q, upgraded %q", k, fresh[k], v)
		}
	}
	if len(fresh) != len(upgraded) || len(fresh) < 100 {
		t.Errorf("%d and %d columns", len(fresh), len(upgraded))
	}
}

type fixture struct {
	*Store
	user   User
	by     Actor
	org    *invoice.Org
	client *invoice.Client
	clock  time.Time
}

func company(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{Store: open(t, filepath.Join(t.TempDir(), "app.db")), clock: time.Date(2026, 3, 10, 9, 0, 0, 0, time.Local)}
	f.now = func() time.Time { f.clock = f.clock.Add(time.Millisecond); return f.clock }
	f.user = must[User](t)(f.SignUp(ctx, "Noor", "noor@example.com", "x", "Noor Trading", "en", "SAR"))
	f.by = Actor{f.user.ID, f.user.Email}
	f.org = must[*invoice.Org](t)(f.Org(ctx, f.user.HomeOrg))
	f.client = &invoice.Client{OrgID: f.org.ID, Name: "Skyline", NameAr: "سكاي لاين للمقاولات", Language: "ar", PaymentTerms: 30}
	ok(t, f.SaveClient(ctx, f.by, f.client))
	return f
}

func (f *fixture) draft(price int64, rates ...float64) *invoice.Invoice {
	due := day(f.clock).AddDate(0, 0, 30)
	i := &invoice.Invoice{OrgID: f.org.ID, ClientID: f.client.ID, Lang: "en", Currency: "SAR", IssueDate: day(f.clock), DueDate: &due, Kind: invoice.KindInvoice, DiscountType: "none", TaxName: "VAT", Template: "classic"}
	for _, r := range rates {
		i.Items = append(i.Items, invoice.Item{Title: "Work", Quantity: 1, UnitPrice: price, TaxRate: &r})
	}
	return i
}

func (f *fixture) get(t *testing.T, id string) (*invoice.Invoice, invoice.Totals) {
	t.Helper()
	i := must[*invoice.Invoice](t)(f.Invoice(ctx, f.org.ID, id))
	return i, invoice.Compute(i, 0, f.clock)
}

func TestLifecycle(t *testing.T) {
	f := company(t)
	a, b := f.draft(10000, 15), f.draft(5000, 15, 0)
	ok(t, f.SaveInvoice(ctx, f.by, a, false))
	ok(t, f.SaveInvoice(ctx, f.by, b, true)) // the later draft is issued first
	ok(t, f.Issue(ctx, f.by, f.org.ID, a.ID))
	ai, _ := f.get(t, a.ID)
	bi, bt := f.get(t, b.ID)
	if bi.Number != "INV-001" || ai.Number != "INV-002" || bt.Total != 10750 {
		t.Fatalf("numbers %s %s total %d", bi.Number, ai.Number, bt.Total)
	}
	is(t, f.Issue(ctx, f.by, f.org.ID, a.ID), NotDraft)
	is(t, f.SaveInvoice(ctx, f.by, ai, false), NotDraft)
	is(t, f.DeleteDraft(ctx, f.by, f.org.ID, a.ID), NotDraft)

	pay := func(id string, amount int64) error {
		return f.AddPayment(ctx, f.by, f.org.ID, invoice.Payment{InvoiceID: id, Amount: amount, Method: "Cash", Date: day(f.clock)})
	}
	is(t, pay(b.ID, 0), NoAmount)
	is(t, pay(b.ID, 10751), OverBalance)
	ok(t, pay(b.ID, 4000))
	bi, bt = f.get(t, b.ID)
	if s := invoice.EffectiveStatus(bi, bt, f.clock); s != invoice.PartiallyPaid {
		t.Errorf("status %s", s)
	}
	ok(t, pay(b.ID, 6750))
	if bi, _ = f.get(t, b.ID); bi.Status != invoice.Paid {
		t.Errorf("status %s", bi.Status)
	}
	is(t, f.Cancel(ctx, f.by, f.org.ID, b.ID), AlreadyPaid)
	ok(t, f.DeletePayment(ctx, f.by, f.org.ID, b.ID, bi.Payments[1].ID))
	if bi, _ = f.get(t, b.ID); bi.Status != invoice.Sent || len(bi.Payments) != 1 {
		t.Errorf("after deleting a payment: %s %d", bi.Status, len(bi.Payments))
	}

	// A credit note takes back tax in proportion, and counts against the balance.
	is(t, second(f.Credit(ctx, f.by, f.org.ID, b.ID, 10751)), OverCredit)
	cn := must[string](t)(f.Credit(ctx, f.by, f.org.ID, b.ID, 5375))
	ci, ct := f.get(t, cn)
	if ci.Number != "INV-003" || ct.Total != -5375 || ct.Tax != -375 || ct.Subtotal != -5000 {
		t.Errorf("credit note %s %+v", ci.Number, ct)
	}
	bi, bt = f.get(t, b.ID)
	if bt.Balance != 10750-4000-5375 {
		t.Errorf("balance %d", bt.Balance)
	}
	is(t, f.DeletePayment(ctx, f.by, f.org.ID, b.ID, bi.Payments[1].ID), CreditPayment)
	if left := Creditable(bi, bt); left != 5375 {
		t.Errorf("creditable %d", left)
	}
	ok(t, f.Cancel(ctx, f.by, f.org.ID, cn))
	if _, bt = f.get(t, b.ID); bt.Balance != 6750 {
		t.Errorf("balance after cancelling the credit note %d", bt.Balance)
	}

	// Another company sees none of it.
	other := must[User](t)(f.SignUp(ctx, "B", "b@example.com", "x", "B", "ar", "AED"))
	for _, err := range []error{
		second(f.Invoice(ctx, other.HomeOrg, a.ID)), second(f.Client(ctx, other.HomeOrg, f.client.ID)), f.Issue(ctx, f.by, other.HomeOrg, a.ID),
		f.Cancel(ctx, f.by, other.HomeOrg, a.ID), f.DeleteClient(ctx, f.by, other.HomeOrg, f.client.ID), second(f.Duplicate(ctx, f.by, other.HomeOrg, a.ID)),
		f.AddPayment(ctx, f.by, other.HomeOrg, invoice.Payment{InvoiceID: a.ID, Amount: 1}),
	} {
		is(t, err, ErrNotFound)
	}
	is(t, f.DeleteClient(ctx, f.by, f.org.ID, f.client.ID), ClientHasInvoices)
}

func second[T any](_ T, err error) error { return err }

func TestFilters(t *testing.T) {
	f := company(t)
	ids := map[string]string{}
	add := func(name string, issue bool, change func(*invoice.Invoice)) {
		i := f.draft(10000, 0)
		change(i)
		ok(t, f.SaveInvoice(ctx, f.by, i, issue))
		ids[i.ID] = name
	}
	past := day(f.clock).AddDate(0, 0, -1)
	today := day(f.clock)
	add("draft", false, func(*invoice.Invoice) {})
	add("sent", true, func(i *invoice.Invoice) { i.DueDate = &today })
	add("undated", true, func(i *invoice.Invoice) { i.DueDate = nil })
	add("late", true, func(i *invoice.Invoice) { i.DueDate = &past })
	add("quote", true, func(i *invoice.Invoice) { i.Kind, i.DueDate = invoice.KindQuote, &past })
	add("part", true, func(*invoice.Invoice) {})
	add("latepart", true, func(i *invoice.Invoice) { i.DueDate = &past })
	for id, n := range ids {
		if n == "part" || n == "latepart" {
			ok(t, f.AddPayment(ctx, f.by, f.org.ID, invoice.Payment{InvoiceID: id, Amount: 1, Method: "Cash", Date: today}))
		}
	}
	for status, want := range map[string]int{"": 7, "draft": 1, "sent": 3, "overdue": 2, "partially_paid": 1, "paid": 0, "open": 5} {
		l, n, err := f.Invoices(ctx, f.org.ID, Filter{Status: status, Size: 25})
		ok(t, err)
		if n != want || len(l) != want {
			t.Errorf("%q: %d (%d), want %d", status, n, len(l), want)
		}
		for _, i := range l { // SQL and Go must agree on what a status means
			if got := invoice.EffectiveStatus(i, invoice.Compute(i, 0, f.clock), f.clock); status != "" && status != "open" && got != status {
				t.Errorf("%s is listed as %s but shown as %s", ids[i.ID], status, got)
			}
		}
	}
	// Searching ignores vowel marks, letter variants and digit scripts.
	for q, want := range map[string]int{"inv-00": 6, "INV-٠٠١": 1, "سكاى لاين": 7, "للمُقاوِلات": 7, "SKY": 7, "nobody": 0} {
		if _, n, _ := f.Invoices(ctx, f.org.ID, Filter{Search: q}); n != want {
			t.Errorf("search %q: %d, want %d", q, n, want)
		}
	}
	l, n, _ := f.Invoices(ctx, f.org.ID, Filter{Page: 2, Size: 5})
	if len(l) != 2 || n != 7 {
		t.Errorf("page 2 has %d of %d", len(l), n)
	}
}

func TestRecurring(t *testing.T) {
	f := company(t)
	i := f.draft(10000, 15)
	i.Items[0].TitleAr = "عمل"
	ok(t, f.SaveInvoice(ctx, f.by, i, true))
	ok(t, f.AddRule(ctx, f.by, f.org.ID, i.ID, "monthly", 1, nil, time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)))
	if n := must[int](t)(f.RunDue(ctx)); n != 0 {
		t.Errorf("%d created early", n)
	}
	f.clock = time.Date(2026, 3, 31, 12, 0, 0, 0, time.Local)
	if n := must[int](t)(f.RunDue(ctx)); n != 1 {
		t.Errorf("%d created", n)
	}
	if n := must[int](t)(f.RunDue(ctx)); n != 0 {
		t.Errorf("%d created twice", n)
	}
	l, _, _ := f.Invoices(ctx, f.org.ID, Filter{})
	if l[0].Number != "INV-002" || l[0].Items[0].TitleAr != "عمل" || invoice.Day(*l[0].DueDate) != "2026-04-30" {
		t.Errorf("created %+v", l[0])
	}
	r := must[[]Rule](t)(f.Rules(ctx, f.org.ID))[0]
	if invoice.Day(r.NextRun) != "2026-04-30" {
		t.Errorf("next %s", r.NextRun)
	}
	// Nothing is issued by surprise after a long time off.
	f.clock = time.Date(2026, 7, 15, 12, 0, 0, 0, time.Local)
	if n := must[int](t)(f.RunDue(ctx)); n != 0 {
		t.Errorf("%d created after months off", n)
	}
	if r = must[[]Rule](t)(f.Rules(ctx, f.org.ID))[0]; !r.Missed {
		t.Error("not marked as missed")
	}
	must[string](t)(f.RunRule(ctx, f.org.ID, r.ID))
	if r = must[[]Rule](t)(f.Rules(ctx, f.org.ID))[0]; r.Missed || invoice.Day(r.NextRun) != "2026-07-31" {
		t.Errorf("next after catching up %s", r.NextRun)
	}
}

func TestNext(t *testing.T) {
	d := func(s string) time.Time { v, _ := invoice.ParseDay(s); return v }
	n31 := 31
	for _, c := range []struct {
		freq  string
		every int
		on    *int
		from  string
		want  string
	}{
		{"weekly", 2, nil, "2026-12-24", "2027-01-07"}, {"monthly", 1, nil, "2026-01-31", "2026-02-28"}, {"monthly", 1, &n31, "2026-02-28", "2026-03-31"},
		{"quarterly", 1, nil, "2026-11-15", "2027-02-15"}, {"yearly", 1, nil, "2028-02-29", "2029-02-28"},
	} {
		if got := invoice.Day(Next(c.freq, c.every, c.on, d(c.from))); got != c.want {
			t.Errorf("%s %d from %s: %s, want %s", c.freq, c.every, c.from, got, c.want)
		}
	}
}

func TestTeam(t *testing.T) {
	f := company(t)
	is(t, f.SetRole(ctx, f.by, f.org.ID, f.user.ID, Viewer), OwnMembership)
	token := must[string](t)(f.NewInvite(ctx, f.by, f.org.ID, "Omar@Example.com", Viewer))
	omar := User{Name: "Omar", PasswordHash: "h"}
	must[string](t)(f.AcceptInvite(ctx, token, &omar))
	is(t, second(f.AcceptInvite(ctx, token, &omar)), LinkExpired)
	role := func(u User) string {
		for _, c := range must[[]Company](t)(f.Companies(ctx, u.ID)) {
			if c.ID == f.org.ID {
				return c.Role
			}
		}
		return ""
	}
	if omar.Email != "omar@example.com" || role(omar) != Viewer {
		t.Errorf("joined as %s %q", omar.Email, role(omar))
	}
	ok(t, f.SetRole(ctx, f.by, f.org.ID, omar.ID, Accountant))
	if role(omar) != Accountant {
		t.Errorf("role %q", role(omar))
	}
	ok(t, f.RemoveMember(ctx, f.by, f.org.ID, omar.ID))
	if role(omar) != "" {
		t.Error("still a member")
	}
	is(t, f.RemoveMember(ctx, f.by, f.org.ID, omar.ID), ErrNotFound)

	reset := must[string](t)(f.NewReset(ctx, omar.ID))
	ok(t, f.UseReset(ctx, reset, "new"))
	is(t, f.UseReset(ctx, reset, "again"), LinkExpired)
	if u := must[User](t)(f.User(ctx, omar.ID)); u.PasswordHash != "new" || u.SessionVersion != 1 {
		t.Errorf("%+v", u)
	}
	late := must[string](t)(f.NewReset(ctx, omar.ID))
	f.clock = f.clock.Add(61 * time.Minute)
	is(t, f.UseReset(ctx, late, "late"), LinkExpired)
}

// Two people issuing at once must never share or skip a number.
func TestNumbersUnderLoad(t *testing.T) {
	f := company(t)
	f.now = time.Now
	const n = 40
	errs := make(chan error, n)
	for range n {
		go func() { errs <- f.SaveInvoice(ctx, f.by, f.draft(100, 0), true) }()
	}
	for range n {
		ok(t, <-errs)
	}
	var distinct, top int
	ok(t, f.db.QueryRow(`SELECT count(DISTINCT "number"), max("seq") FROM "Invoice"`).Scan(&distinct, &top))
	if distinct != n || top != n {
		t.Errorf("%d numbers up to %d", distinct, top)
	}
}

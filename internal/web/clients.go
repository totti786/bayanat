package web

import (
	"sort"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
	"github.com/totti786/bayanat/internal/store"
)

// sums adds up money per currency.
type sums map[string]int64

type sum struct {
	Currency string
	Amount   int64
}

// List returns the amounts, largest currency code groups in a stable order.
func (s sums) List() (out []sum) {
	for c, v := range s {
		if v != 0 {
			out = append(out, sum{c, v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return
}

func clientList(c *req) error {
	q := strings.TrimSpace(c.r.URL.Query().Get("q"))
	l, total, err := c.s.db.Clients(c.ctx, c.Org.ID, q, c.pageNumber(), perPage)
	if err != nil {
		return err
	}
	open, _, err := c.s.db.Invoices(c.ctx, c.Org.ID, store.Filter{Status: "open"})
	if err != nil {
		return err
	}
	owed := map[string]sums{}
	for _, r := range c.rows(open) {
		if owed[r.ClientID] == nil {
			owed[r.ClientID] = sums{}
		}
		owed[r.ClientID][r.Currency] += r.T.Balance
	}
	data := map[string]any{"Clients": l, "Owed": owed, "Q": q, "P": c.pager(total)}
	if c.htmx() {
		return c.partial("clients", "results", data)
	}
	return c.render("clients", data)
}

// entry is a line in a client's statement of account.
type entry struct {
	Date         time.Time
	Kind, ID     string
	Number, Note string
	Charge, Paid int64
	Balance      int64
	Currency     string
}

// statement lists everything that changed what a client owes, oldest first,
// with a running balance per currency.
func (c *req) statement(clientID string) ([]entry, error) {
	docs, err := c.s.db.Issued(c.ctx, c.Org.ID, clientID, "", "", invoice.KindInvoice)
	if err != nil {
		return nil, err
	}
	paid, err := c.s.db.Receipts(c.ctx, c.Org.ID, clientID, "", "", true)
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, i := range docs {
		out = append(out, entry{Date: i.IssueDate, Kind: "invoice", ID: i.ID, Number: i.Number, Charge: invoice.Compute(i, 0, time.Now()).Total, Currency: i.Currency})
	}
	for _, p := range paid {
		e := entry{Date: p.Date, Kind: "payment", ID: p.InvoiceID, Number: p.Number, Note: p.Method, Paid: p.Amount, Currency: p.Currency}
		if p.Method == store.CreditMethod {
			e.Kind = "credit_note"
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return invoice.Day(out[i].Date) < invoice.Day(out[j].Date) })
	run := sums{}
	for i := range out {
		run[out[i].Currency] += out[i].Charge - out[i].Paid
		out[i].Balance = run[out[i].Currency]
	}
	return out, nil
}

func clientPage(c *req) error {
	cl, err := c.s.db.Client(c.ctx, c.Org.ID, c.r.PathValue("id"))
	if err != nil {
		return err
	}
	l, _, err := c.s.db.Invoices(c.ctx, c.Org.ID, store.Filter{ClientID: cl.ID})
	if err != nil {
		return err
	}
	st, err := c.statement(cl.ID)
	if err != nil {
		return err
	}
	owed, late, billed := sums{}, sums{}, sums{}
	rows := c.rows(l)
	for _, r := range rows {
		if r.Kind != invoice.KindInvoice || r.Status == invoice.Draft || r.Status == invoice.Cancelled {
			continue
		}
		billed[r.Currency] += r.T.Total
		if r.Invoice.Status == invoice.Sent {
			owed[r.Currency] += r.T.Balance
		}
		if r.Status == invoice.Overdue {
			late[r.Currency] += r.T.Balance
		}
	}
	return c.render("client", map[string]any{"X": cl, "Rows": rows, "Statement": st, "Owed": owed.List(), "Late": late.List(), "Billed": billed.List()})
}

func clientForm(c *req) error {
	cl := &invoice.Client{Language: c.Org.DefaultLang, PaymentTerms: 14, Currency: c.Org.DefaultCurrency}
	if id := c.r.PathValue("id"); id != "" {
		var err error
		if cl, err = c.s.db.Client(c.ctx, c.Org.ID, id); err != nil {
			return err
		}
	}
	return c.render("client-edit", c.clientData(cl, nil))
}

func (c *req) clientData(cl *invoice.Client, errs map[string]string) map[string]any {
	return map[string]any{"X": cl, "Err": errs, "Currencies": currencyList(cl.Currency, c.Org.DefaultCurrency), "Langs": doc.Langs}
}

func saveClient(c *req) error {
	f := c.form()
	cl := &invoice.Client{ID: c.r.PathValue("id"), OrgID: c.Org.ID, Name: f.line("name"), NameAr: f.line("nameAr"), Email: f.email("email", false), Phone: f.line("phone"),
		Address: f.text("address"), AddressAr: f.text("addressAr"), TaxID: f.line("taxId"), Currency: f.currency("currency", c.Org.DefaultCurrency),
		Language: f.choice("language", doc.Langs, doc.English), PaymentTerms: f.whole("paymentTerms", 0, 365, 14)}
	if cl.Name == "" {
		cl.Name = cl.NameAr // one name is enough, in either language
	}
	if cl.Name == "" {
		f.bad("name", "Enter a name")
	}
	if !f.ok() {
		c.status = 422
		return c.render("client-edit", c.clientData(cl, f.Err))
	}
	err := c.s.db.SaveClient(c.ctx, c.by(), cl)
	if c.r.FormValue("then") == "invoice" && err == nil {
		return c.done(nil, "/invoices/new?client="+cl.ID, "Client saved")
	}
	return c.done(err, "/clients/"+cl.ID, "Client saved")
}

func deleteClient(c *req) error {
	id := c.r.PathValue("id")
	err := c.s.db.DeleteClient(c.ctx, c.by(), c.Org.ID, id)
	if err != nil {
		return c.done(err, "/clients/"+id, "")
	}
	return c.done(nil, "/clients", "Client deleted")
}

// ---- catalog ----

func (c *req) catalog(p *store.Product, price string, errs map[string]string) error {
	l, err := c.s.db.Products(c.ctx, c.Org.ID)
	if err != nil {
		return err
	}
	if p == nil {
		p = &store.Product{}
		for i := range l {
			if l[i].ID == c.r.URL.Query().Get("edit") {
				p, price = &l[i], money.Plain(l[i].UnitPrice, c.Org.DefaultCurrency)
			}
		}
	}
	return c.render("catalog", map[string]any{"Products": l, "X": p, "Price": price, "Err": errs})
}

func catalogPage(c *req) error { return c.catalog(nil, "", nil) }

func saveProduct(c *req) error {
	f := c.form()
	p := &store.Product{ID: c.r.PathValue("id"), OrgID: c.Org.ID, Name: f.line("name"), NameAr: f.line("nameAr"), Description: f.text("description"), TaxRate: f.percent("taxRate")}
	if p.Name == "" {
		p.Name = p.NameAr
	}
	if p.Name == "" {
		f.bad("name", "Enter a name")
	}
	var err error
	price := strings.TrimSpace(c.r.FormValue("price"))
	if p.UnitPrice, err = money.Parse(price, c.Org.DefaultCurrency); err != nil || p.UnitPrice < 0 {
		f.bad("price", "Enter a price, such as 1,250.00")
	}
	if !f.ok() {
		c.status = 422
		return c.catalog(p, price, f.Err)
	}
	return c.done(c.s.db.SaveProduct(c.ctx, c.by(), p), "/catalog", "Saved to the catalog")
}

func deleteProduct(c *req) error {
	return c.done(c.s.db.DeleteProduct(c.ctx, c.Org.ID, c.r.PathValue("id")), "/catalog", "Removed from the catalog")
}

// ---- recurring ----

func recurringPage(c *req) error {
	l, err := c.s.db.Rules(c.ctx, c.Org.ID)
	if err != nil {
		return err
	}
	type rule struct {
		store.Rule
		Total int64
	}
	out := make([]rule, len(l))
	for i, r := range l {
		out[i] = rule{r, invoice.Compute(&l[i].Template, 0, time.Now()).Total}
	}
	return c.render("recurring", map[string]any{"Rules": out})
}

func pauseRule(active bool) handler {
	return func(c *req) error {
		message := "Paused. No new invoices until you resume."
		if active {
			message = "Resumed"
		}
		return c.done(c.s.db.PauseRule(c.ctx, c.Org.ID, c.r.PathValue("id"), active), "/recurring", message)
	}
}

func runRule(c *req) error {
	id, err := c.s.db.RunRule(c.ctx, c.Org.ID, c.r.PathValue("id"))
	if err != nil {
		return c.done(err, "/recurring", "")
	}
	return c.done(nil, "/invoices/"+id, "Issued. It now has a number and is ready to send.")
}

func deleteRule(c *req) error {
	return c.done(c.s.db.DeleteRule(c.ctx, c.Org.ID, c.r.PathValue("id")), "/recurring", "The schedule is deleted. Invoices already made stay.")
}

func notificationsPage(c *req) error {
	l, err := c.s.db.Notifications(c.ctx, c.Org.ID, 100)
	if err != nil {
		return err
	}
	return c.render("notifications", map[string]any{"List": l})
}

func readNotifications(c *req) error {
	return c.done(c.s.db.MarkRead(c.ctx, c.Org.ID), "/notifications", "")
}

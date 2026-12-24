package web

import (
	"bytes"
	"encoding/csv"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
	"github.com/totti786/bayanat/internal/store"
)

// text keeps a spreadsheet from running text as a formula.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func export(c *req) error {
	client := c.r.URL.Query().Get("clientId")
	var rows [][]string
	kind := c.r.PathValue("type")
	switch kind {
	case "invoices":
		rows = append(rows, []string{"Number", "Type", "Client", "Issue date", "Due date", "Currency", "Subtotal", "Tax", "Discount", "Total", "Paid", "Balance", "Status"})
		l, _, err := c.s.db.Invoices(c.ctx, c.Org.ID, store.Filter{ClientID: client})
		if err != nil {
			return err
		}
		for i := len(l) - 1; i >= 0; i-- { // oldest first
			r := c.row(l[i])
			m := func(v int64) string { return money.Plain(v, r.Currency) }
			rows = append(rows, []string{text(r.Number), r.Kind, text(r.Client.Name), invoice.Day(r.IssueDate), dayOf(r.DueDate), r.Currency,
				m(r.T.Subtotal), m(r.T.Tax), m(r.T.Discount), m(r.T.Total), m(r.T.Paid), m(r.T.Balance), r.Status})
		}
	case "payments":
		rows = append(rows, []string{"Date", "Invoice", "Client", "Method", "Reference", "Currency", "Amount"})
		l, err := c.s.db.Receipts(c.ctx, c.Org.ID, client, "", "", true)
		if err != nil {
			return err
		}
		for _, p := range l {
			rows = append(rows, []string{invoice.Day(p.Date), text(p.Number), text(p.Client), text(p.Method), text(p.Reference), p.Currency, money.Plain(p.Amount, p.Currency)})
		}
	case "clients":
		rows = append(rows, []string{"Name", "Arabic name", "Email", "Phone", "Address", "Arabic address", "Tax number", "Currency", "Language", "Payment terms (days)"})
		l, _, err := c.s.db.Clients(c.ctx, c.Org.ID, "", 1, 0)
		if err != nil {
			return err
		}
		for _, x := range l {
			rows = append(rows, []string{text(x.Name), text(x.NameAr), text(x.Email), text(x.Phone), text(x.Address), text(x.AddressAr), text(x.TaxID), x.Currency, x.Language, itoa(x.PaymentTerms)})
		}
	case "statement":
		cl, err := c.s.db.Client(c.ctx, c.Org.ID, client)
		if err != nil {
			return err
		}
		l, err := c.statement(cl.ID)
		if err != nil {
			return err
		}
		rows = append(rows, []string{"Date", "Type", "Reference", "Note", "Currency", "Charged", "Paid", "Balance"})
		for _, e := range l {
			rows = append(rows, []string{invoice.Day(e.Date), e.Kind, text(e.Number), text(e.Note), e.Currency, money.Plain(e.Charge, e.Currency), money.Plain(e.Paid, e.Currency), money.Plain(e.Balance, e.Currency)})
		}
	default:
		return errStatus(404)
	}
	var b bytes.Buffer
	b.WriteString("\ufeff") // without it Excel garbles Arabic
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	return c.file(kind+"-"+invoice.Today(time.Now())+".csv", "text/csv; charset=utf-8", false, b.Bytes())
}

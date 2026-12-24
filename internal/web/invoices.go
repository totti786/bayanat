package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/mail"
	"github.com/totti786/bayanat/internal/money"
	"github.com/totti786/bayanat/internal/pdf"
	"github.com/totti786/bayanat/internal/sign"
	"github.com/totti786/bayanat/internal/store"
	"github.com/totti786/bayanat/internal/svg"
)

const perPage = 25

// row is a document with its figures worked out.
type row struct {
	*invoice.Invoice
	T      invoice.Totals
	Status string
	Can    int64 // how much can be credited
}

func (c *req) rows(l []*invoice.Invoice) []row {
	out := make([]row, len(l))
	for i, v := range l {
		out[i] = c.row(v)
	}
	return out
}

func (c *req) row(v *invoice.Invoice) row {
	now := time.Now()
	t := invoice.Compute(v, c.Org.LateFeePercent, now)
	return row{v, t, invoice.EffectiveStatus(v, t, now), store.Creditable(v, t)}
}

// pager describes where a list is.
type pager struct {
	Page, Pages, Total int
	query              url.Values
	path               string
}

// To is the address of another page of the same list.
func (p pager) To(n int) string {
	q := url.Values{}
	for k, v := range p.query {
		if v[0] != "" {
			q[k] = v
		}
	}
	q.Del("page")
	if n > 1 {
		q.Set("page", strconv.Itoa(n))
	}
	if len(q) == 0 {
		return p.path
	}
	return p.path + "?" + q.Encode()
}

func (c *req) pager(total int) pager {
	n, _ := strconv.Atoi(c.r.URL.Query().Get("page"))
	pages := max((total+perPage-1)/perPage, 1)
	return pager{min(max(n, 1), pages), pages, total, c.r.URL.Query(), c.Path}
}

func (c *req) pageNumber() int {
	n, _ := strconv.Atoi(c.r.URL.Query().Get("page"))
	return min(max(n, 1), 1e6)
}

func invoiceList(c *req) error {
	q := c.r.URL.Query()
	f := store.Filter{Search: q.Get("q"), Status: q.Get("status"), Kind: q.Get("kind"), Page: c.pageNumber(), Size: perPage}
	if !slices.Contains([]string{invoice.KindInvoice, invoice.KindQuote, invoice.KindCreditNote}, f.Kind) {
		f.Kind = ""
	}
	l, total, err := c.s.db.Invoices(c.ctx, c.Org.ID, f)
	if err != nil {
		return err
	}
	data := map[string]any{"Rows": c.rows(l), "F": f, "P": c.pager(total), "Statuses": invoice.Statuses,
		"Kinds": []string{invoice.KindInvoice, invoice.KindQuote, invoice.KindCreditNote}, "Filtered": f.Search != "" || f.Status != "" || f.Kind != ""}
	if c.htmx() {
		return c.partial("invoices", "results", data)
	}
	return c.render("invoices", data)
}

func (c *req) invoice() (*invoice.Invoice, error) {
	return c.s.db.Invoice(c.ctx, c.Org.ID, c.r.PathValue("id"))
}

func invoicePage(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	r := c.row(inv)
	d := c.s.document(c.ctx, c.Org, inv, false)
	data := map[string]any{"R": r, "Pages": pages(d), "Tag": c.docTag(inv), "Today": invoice.Today(time.Now()), "Methods": c.Org.PaymentMethods,
		"Signs": c.Org.SignKey != "" && c.Org.SignCert != "", "Mail": c.s.send != nil, "Repeats": repeats,
		"Overdue": 0, "Style": styleOf(inv)}
	if r.Status == invoice.Overdue {
		today, _ := invoice.ParseDay(invoice.Today(time.Now()))
		due, _ := invoice.ParseDay(invoice.Day(*inv.DueDate))
		data["Overdue"] = int(today.Sub(due).Hours() / 24)
	}
	if inv.Status != invoice.Draft && c.CanWrite() {
		link := c.origin() + "/share/" + c.s.token(claims{Subject: inv.ID, Scope: shareScope}, shareLife)
		data["Link"] = link
		data["Message"] = c.shareText(inv, link)
		data["WhatsApp"] = "https://wa.me/" + phone(inv.Client.Phone) + "?text=" + url.QueryEscape(c.shareText(inv, link))
	}
	return c.render("invoice", data)
}

func styleOf(inv *invoice.Invoice) string { id, _ := doc.Resolve(inv.Template, inv.Lang); return id }

// phone reduces a number to the digits WhatsApp wants, or nothing if it is not
// an international number.
func phone(s string) string {
	s = format.Locale{}.Digits(strings.TrimSpace(s))
	plus := strings.HasPrefix(s, "+") || strings.HasPrefix(s, "00")
	d := strings.Map(func(r rune) rune {
		if r >= '٠' && r <= '٩' {
			r = '0' + r - '٠'
		}
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
	d = strings.TrimPrefix(d, "00")
	if !plus || len(d) < 8 || len(d) > 15 {
		return ""
	}
	return d
}

// letterLang is the language to write to a client in.
func letterLang(inv *invoice.Invoice) format.Lang {
	if _, l := doc.Resolve(inv.Template, inv.Lang); strings.HasPrefix(l, "ar") {
		return format.AR
	}
	return format.EN
}

func (c *req) shareText(inv *invoice.Invoice, link string) string {
	l := letterLang(inv)
	key := "Invoice %s from %s"
	switch inv.Kind {
	case invoice.KindQuote:
		key = "Quote %s from %s"
	case invoice.KindCreditNote:
		key = "Credit note %s from %s"
	}
	return translate(l, key, inv.Number, localName(l, c.Org.Name, c.Org.NameAr)) + "\n" + link
}

// document lays out an invoice with its company's logo.
func (s *Server) document(ctx context.Context, org *invoice.Org, inv *invoice.Invoice, preview bool) *draw.Document {
	o := *org
	if o.LogoVersion != "" && o.Logo == nil {
		o.Logo, _ = s.db.Logo(ctx, o.ID)
	}
	return doc.Render(doc.Input{Org: &o, Invoice: inv, Now: time.Now(), Preview: preview})
}

// docTag changes whenever a document would look different.
func (c *req) docTag(inv *invoice.Invoice) string { return docTag(c.Org, inv) }

func docTag(org *invoice.Org, inv *invoice.Invoice) string {
	o := *org
	o.SignKey, o.SignCert, o.NextNumber = "", "", 0
	b, _ := json.Marshal([]any{Version, invoice.Today(time.Now()), o, inv})
	return hash(b)
}

// pageInfo is what the browser needs to know before a page image arrives.
type pageInfo struct{ N, W, H int }

func pages(d *draw.Document) (out []pageInfo) {
	for i, p := range d.Pages {
		out = append(out, pageInfo{i + 1, int(p.W), int(p.H)})
	}
	return
}

func (c *req) svg(org *invoice.Org, inv *invoice.Invoice) error {
	if c.notModified(docTag(org, inv)) {
		return nil
	}
	d := c.s.document(c.ctx, org, inv, false)
	n, _ := strconv.Atoi(strings.TrimSuffix(c.r.PathValue("n"), ".svg"))
	if n < 1 || n > len(d.Pages) {
		return errStatus(404)
	}
	c.w.Header().Set("Content-Type", "image/svg+xml")
	c.w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:")
	_, err := c.w.Write(svg.Page(d.Pages[n-1], "", d.Title))
	return err
}

func invoiceSVG(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	return c.svg(c.Org, inv)
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}-]+`)

func fileName(inv *invoice.Invoice) string {
	name := strings.Trim(unsafeName.ReplaceAllString(inv.Number, "_"), "_")
	if name == "" {
		name = "draft"
	}
	return name + ".pdf"
}

// pdfOf returns the file for a document: the signed one if there is one, since
// any change would break its signature.
func (s *Server) pdfOf(ctx context.Context, org *invoice.Org, inv *invoice.Invoice) ([]byte, error) {
	if inv.SignedAt != nil {
		if b, err := s.db.SignedPDF(ctx, inv.ID); err != nil || len(b) > 0 {
			return b, err
		}
	}
	return pdf.Write(s.document(ctx, org, inv, false), pdf.Options{Created: time.Now()})
}

func (c *req) pdf(org *invoice.Org, inv *invoice.Invoice, inline bool) error {
	b, err := c.s.pdfOf(c.ctx, org, inv)
	if err != nil {
		return err
	}
	c.w.Header().Del("Content-Security-Policy") // it would also bind the browser's PDF viewer
	return c.file(fileName(inv), "application/pdf", inline, b)
}

func invoicePDF(inline bool) handler {
	return func(c *req) error {
		inv, err := c.invoice()
		if err != nil {
			return err
		}
		return c.pdf(c.Org, inv, inline)
	}
}

// ---- editing ----

// itemRow is a line as typed, so that mistakes can be shown and corrected.
type itemRow struct {
	Title, TitleAr, Description, DescriptionAr, Quantity, Price, Rate string
	N                                                                 int
	Err                                                               string
}

func (c *req) formData(inv *invoice.Invoice, items []itemRow, errs map[string]string) (map[string]any, error) {
	clients, _, err := c.s.db.Clients(c.ctx, c.Org.ID, "", 1, 0)
	if err != nil {
		return nil, err
	}
	products, err := c.s.db.Products(c.ctx, c.Org.ID)
	if err != nil {
		return nil, err
	}
	style, lang := doc.Resolve(inv.Template, inv.Lang)
	inv.Template, inv.Lang = style, lang
	if errs == nil {
		errs = map[string]string{}
	}
	discount := ""
	switch inv.DiscountType {
	case "percentage":
		discount = strconv.FormatInt(inv.DiscountValue, 10)
	case "fixed":
		discount = money.Plain(inv.DiscountValue, inv.Currency)
	}
	taxed := inv.Taxed() || inv.TaxName != ""
	taxName, taxRate := inv.TaxName, inv.TaxRate
	if !taxed {
		taxName, taxRate = c.Org.DefaultTaxName, c.Org.DefaultTaxRate
	}
	if taxName == "" {
		taxName = "VAT"
	}
	return map[string]any{"I": inv, "Items": items, "Blank": itemRow{Quantity: "1"}, "Err": errs, "Clients": clients, "Products": products, "Currencies": currencyList(inv.Currency, c.Org.DefaultCurrency),
		"Styles": doc.Styles, "Langs": doc.Langs, "Discount": discount, "Taxed": taxed, "TaxName": taxName, "TaxRate": taxRate, "Accent": accentTag(c.Org)}, nil
}

func itemRows(inv *invoice.Invoice) (out []itemRow) {
	for i, it := range inv.Items {
		price := ""
		if it.UnitPrice != 0 || it.Title+it.TitleAr+it.Description+it.DescriptionAr != "" {
			price = money.Plain(it.UnitPrice, inv.Currency)
		}
		out = append(out, itemRow{Title: it.Title, TitleAr: it.TitleAr, Description: it.Description, DescriptionAr: it.DescriptionAr,
			Quantity: strconv.FormatFloat(it.Quantity, 'f', -1, 64), Price: price, Rate: rateField(it.TaxRate), N: i})
	}
	return
}

func today() time.Time { t, _ := invoice.ParseDay(invoice.Today(time.Now())); return t }

func newInvoice(c *req) error {
	style, _ := doc.Resolve(c.Org.DefaultTemplate, c.Org.DefaultLang)
	inv := &invoice.Invoice{Kind: invoice.KindInvoice, Lang: c.Org.DefaultLang, Currency: c.Org.DefaultCurrency, IssueDate: today(), Template: style,
		DiscountType: "none", TaxInclusive: c.Org.TaxInclusive, Items: []invoice.Item{{Quantity: 1}}}
	if c.Org.DefaultTemplate == "bilingual" {
		_, inv.Lang = doc.Resolve("bilingual", c.Org.DefaultLang)
	}
	if c.Org.DefaultTaxRate != nil && *c.Org.DefaultTaxRate > 0 {
		inv.TaxRate, inv.TaxName = c.Org.DefaultTaxRate, c.Org.DefaultTaxName
	}
	if c.r.URL.Query().Get("kind") == invoice.KindQuote {
		inv.Kind = invoice.KindQuote
	}
	terms := 14
	// The original app called this parameter clientId.
	if id := c.r.URL.Query().Get("client") + c.r.URL.Query().Get("clientId"); id != "" {
		if cl, err := c.s.db.Client(c.ctx, c.Org.ID, id); err == nil {
			inv.ClientID, inv.Client, terms = cl.ID, *cl, cl.PaymentTerms
			inv.Lang = cl.Language
			if cl.Currency != "" {
				inv.Currency = cl.Currency
			}
		}
	}
	due := inv.IssueDate.AddDate(0, 0, terms)
	until := inv.IssueDate.AddDate(0, 0, 30)
	inv.DueDate, inv.ExpiryDate = &due, &until
	data, err := c.formData(inv, itemRows(inv), nil)
	if err != nil {
		return err
	}
	return c.render("edit", data)
}

func editInvoice(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	if inv.Status != invoice.Draft {
		return c.done(store.NotDraft, "/invoices/"+inv.ID, "")
	}
	items := itemRows(inv)
	if len(items) == 0 {
		items = []itemRow{{Quantity: "1"}}
	}
	data, err := c.formData(inv, items, nil)
	if err != nil {
		return err
	}
	return c.render("edit", data)
}

// readInvoice reads the invoice form. The rows are returned as typed.
func (c *req) readInvoice() (*invoice.Invoice, []itemRow, *form) {
	f := c.form()
	inv := &invoice.Invoice{OrgID: c.Org.ID, ID: c.r.PathValue("id"), Status: invoice.Draft}
	inv.ClientID = c.r.FormValue("client")
	inv.Kind = f.choice("kind", []string{invoice.KindInvoice, invoice.KindQuote}, invoice.KindInvoice)
	inv.Lang = f.choice("lang", doc.Langs, doc.English)
	inv.Currency = f.currency("currency", c.Org.DefaultCurrency)
	inv.Template = doc.Find(c.r.FormValue("template")).ID
	if d := f.date("issueDate", true); d != nil {
		inv.IssueDate = *d
	} else {
		inv.IssueDate = today()
	}
	if inv.Kind == invoice.KindQuote {
		if inv.ExpiryDate = f.date("expiryDate", false); inv.ExpiryDate != nil && inv.ExpiryDate.Before(inv.IssueDate) {
			f.bad("expiryDate", "This is before the issue date")
		}
	} else if inv.DueDate = f.date("dueDate", false); inv.DueDate != nil && inv.DueDate.Before(inv.IssueDate) {
		f.bad("dueDate", "This is before the issue date")
	}
	taxed := f.on("taxed")
	if taxed {
		inv.TaxName, inv.TaxRate, inv.TaxInclusive = f.line("taxName"), f.percent("taxRate"), f.on("taxInclusive")
		if inv.TaxRate == nil {
			f.bad("taxRate", "Enter a percentage from 0 to 100")
		}
	}
	inv.DiscountType = "none"
	if v := strings.TrimSpace(c.r.FormValue("discount")); v != "" {
		if c.r.FormValue("discountType") == "fixed" {
			if n, err := money.Parse(v, inv.Currency); err != nil || n < 0 {
				f.bad("discount", "Enter an amount, or leave it empty")
			} else if n > 0 {
				inv.DiscountType, inv.DiscountValue = "fixed", n
			}
		} else if n, err := money.ParseFloat(v); err != nil || n < 0 || n > 100 || n != float64(int64(n)) {
			f.bad("discount", "Enter a whole percentage from 0 to 100")
		} else if n > 0 {
			inv.DiscountType, inv.DiscountValue = "percentage", int64(n)
		}
	}
	inv.Notes, inv.NotesAr = f.text("notes"), f.text("notesAr")

	c.r.ParseForm()
	col := func(name string, i int) string {
		if v := c.r.Form[name]; i < len(v) {
			return clean(v[i])
		}
		return ""
	}
	var rows []itemRow
	n := min(len(c.r.Form["itemQuantity"]), 500)
	for i := range n {
		r := itemRow{Title: col("itemTitle", i), TitleAr: col("itemTitleAr", i), Description: col("itemDescription", i), DescriptionAr: col("itemDescriptionAr", i),
			Quantity: col("itemQuantity", i), Price: col("itemPrice", i), Rate: col("itemRate", i), N: len(rows)}
		if r.Title+r.TitleAr+r.Description+r.DescriptionAr+r.Price == "" {
			continue // a row nobody filled in
		}
		it := invoice.Item{Title: r.Title, TitleAr: r.TitleAr, Description: r.Description, DescriptionAr: r.DescriptionAr}
		var err error
		if it.Quantity, err = money.ParseFloat(r.Quantity); err != nil || it.Quantity <= 0 || it.Quantity > 1e9 {
			r.Err = c.t("Enter a quantity above zero")
		}
		if r.Price == "" {
			r.Price = "0"
		}
		if it.UnitPrice, err = money.Parse(r.Price, inv.Currency); err != nil || it.UnitPrice < 0 || float64(it.UnitPrice)*it.Quantity > 1e15 {
			r.Err, it.UnitPrice = c.t("Enter a price, such as 1,250.00"), 0
		}
		if r.Title+r.TitleAr+r.Description+r.DescriptionAr == "" {
			r.Err = c.t("Say what this line is for")
		}
		if taxed && r.Rate != "" {
			sub := c.form()
			it.TaxRate = sub.percentOf("r", r.Rate)
			if e := sub.Err["r"]; e != "" {
				r.Err = e
			}
		}
		if r.Err != "" {
			f.Err["items"] = c.t("Some lines need fixing")
		}
		rows, inv.Items = append(rows, r), append(inv.Items, it)
	}
	if len(rows) == 0 {
		f.bad("items", "Add at least one line")
		rows = []itemRow{{Quantity: "1"}}
	}
	return inv, rows, f
}

func saveInvoice(c *req) error {
	inv, rows, f := c.readInvoice()
	if inv.ClientID == "" {
		f.bad("client", "Choose a client")
	}
	if f.ok() {
		err := c.s.db.SaveInvoice(c.ctx, c.by(), inv, c.r.FormValue("then") == "issue")
		if errors.Is(err, store.NoClient) {
			f.bad("client", "Choose a client")
		} else {
			message := "Draft saved"
			if c.r.FormValue("then") == "issue" {
				message = "Issued. It now has a number and is ready to send."
			}
			return c.done(err, "/invoices/"+inv.ID, message)
		}
	}
	data, err := c.formData(inv, rows, f.Err)
	if err != nil {
		return err
	}
	c.status = 422
	return c.render("edit", data)
}

// previewInvoice draws the form as it stands, however unfinished.
func previewInvoice(c *req) error {
	inv, _, _ := c.readInvoice()
	inv.Client = doc.Sample("", "", nil).Invoice.Client
	if cl, err := c.s.db.Client(c.ctx, c.Org.ID, inv.ClientID); err == nil {
		inv.Client = *cl
	}
	d := c.s.document(c.ctx, c.Org, inv, true)
	var out []template.HTML // drawn by us, with all text escaped
	for i, p := range d.Pages {
		if i == 8 {
			break // enough to judge by
		}
		out = append(out, template.HTML(svg.Page(p, fmt.Sprintf("p%d", i), d.Title)))
	}
	return c.partial("edit", "preview", map[string]any{"Pages": out, "T": invoice.Compute(inv, 0, time.Now()), "I": inv, "More": len(d.Pages) - len(out)})
}

// ---- actions ----

func (c *req) invoicePath() string { return "/invoices/" + url.PathEscape(c.r.PathValue("id")) }

func issueInvoice(c *req) error {
	return c.done(c.s.db.Issue(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id")), c.invoicePath(), "Issued. It now has a number and is ready to send.")
}

func deleteInvoice(c *req) error {
	return c.done(c.s.db.DeleteDraft(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id")), "/invoices", "Draft deleted")
}

func cancelInvoice(c *req) error {
	return c.done(c.s.db.Cancel(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id")), c.invoicePath(), "Cancelled. The number stays in your records.")
}

func duplicateInvoice(c *req) error {
	id, err := c.s.db.Duplicate(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id"))
	if err != nil {
		return c.done(err, c.invoicePath(), "")
	}
	return c.done(nil, "/invoices/"+id+"/edit", "Copied into a new draft")
}

func convertInvoice(c *req) error {
	return c.done(c.s.db.Convert(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id")), c.invoicePath(), "The quote is now an invoice, dated today")
}

func creditInvoice(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	f := c.form()
	amount := f.amount("amount", inv.Currency)
	if !f.ok() {
		return c.done(store.NoAmount, c.invoicePath(), "")
	}
	id, err := c.s.db.Credit(c.ctx, c.by(), c.Org.ID, inv.ID, amount)
	if err != nil {
		return c.done(err, c.invoicePath(), "")
	}
	return c.done(nil, "/invoices/"+id, "Credit note issued and applied to the invoice")
}

func addPayment(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	f := c.form()
	p := invoice.Payment{InvoiceID: inv.ID, Amount: f.amount("amount", inv.Currency), Method: f.line("method"), Reference: f.line("reference")}
	if d := f.date("date", true); d != nil {
		p.Date = *d
	}
	if p.Method == "" || p.Method == store.CreditMethod {
		p.Method = "Bank transfer"
	}
	if !f.ok() {
		err = store.NoAmount
		if f.Err["amount"] == "" {
			err = badDate
		}
	} else {
		err = c.s.db.AddPayment(c.ctx, c.by(), c.Org.ID, p)
	}
	return c.done(err, c.invoicePath(), "Payment recorded")
}

const badDate store.Problem = "bad-date"

func deletePayment(c *req) error {
	return c.done(c.s.db.DeletePayment(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id"), c.r.PathValue("payment")), c.invoicePath(), "Payment removed")
}

const (
	noCertificate store.Problem = "no-certificate"
	badKey        store.Problem = "bad-key"
	noEmail       store.Problem = "no-email"
	mailFailed    store.Problem = "mail-failed"
	mailOff       store.Problem = "mail-off"
)

func signInvoice(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	if inv.Status == invoice.Draft {
		return c.done(store.NotIssued, c.invoicePath(), "")
	}
	if c.Org.SignKey == "" || c.Org.SignCert == "" {
		return c.done(noCertificate, c.invoicePath(), "")
	}
	id, err := sign.Load(c.Org.SignKey, c.Org.SignCert)
	if err != nil {
		return c.done(badKey, c.invoicePath(), "")
	}
	b, err := pdf.Write(c.s.document(c.ctx, c.Org, inv, false), pdf.Options{Created: time.Now(), Signature: &pdf.Signature{
		Name: c.Org.Name, Reason: "Issued by " + c.Org.Name, Contact: c.Org.Email, Sign: id.Sign}})
	if err != nil {
		return err
	}
	return c.done(c.s.db.SetSignedPDF(c.ctx, c.by(), inv, b), c.invoicePath(), "Signed. Everyone now gets the signed file.")
}

func emailInvoice(c *req) error {
	inv, err := c.invoice()
	if err != nil {
		return err
	}
	f := c.form()
	to, note := f.email("to", true), f.text("note")
	switch {
	case c.s.send == nil:
		err = mailOff
	case inv.Status == invoice.Draft:
		err = store.NotIssued
	case !f.ok():
		err = noEmail
	}
	if err != nil {
		return c.done(err, c.invoicePath(), "")
	}
	if message, ok := c.limit("email:"+c.Org.ID, 60, time.Hour); !ok {
		c.status = 429
		return c.render("error", map[string]any{"Status": 429, "Message": message})
	}
	file, err := c.s.pdfOf(c.ctx, c.Org, inv)
	if err != nil {
		return err
	}
	l := letterLang(inv)
	t := func(k string, a ...any) string { return translate(l, k, a...) }
	name := localName(l, c.Org.Name, c.Org.NameAr)
	subject, body := "Invoice %s from %s", "Your invoice %s from %s is attached."
	switch inv.Kind {
	case invoice.KindQuote:
		subject, body = "Quote %s from %s", "Your quote %s from %s is attached."
	case invoice.KindCreditNote:
		subject, body = "Credit note %s from %s", "Your credit note %s from %s is attached."
	}
	text := []string{t("Hello %s,", localName(l, inv.Client.Name, inv.Client.NameAr)), t(body, inv.Number, name)}
	loc := format.Locale{Lang: l, Eastern: c.Org.EasternDigits}
	if r := c.row(inv); inv.Kind == invoice.KindInvoice && r.T.Balance > 0 {
		line := t("Amount due: %s", loc.Money(r.T.Balance, inv.Currency))
		if inv.DueDate != nil {
			line = t("Amount due: %s, by %s", loc.Money(r.T.Balance, inv.Currency), loc.Date(*inv.DueDate))
		}
		text = append(text, line)
	}
	if note != "" {
		text = append(text, note)
	}
	text = append(text, t("Thank you")+"\n"+name)
	link := c.origin() + "/share/" + c.s.token(claims{Subject: inv.ID, Scope: shareScope}, shareLife)
	err = c.s.send(c.ctx, letter(l, mail.Message{To: to, Subject: t(subject, inv.Number, name), ReplyTo: c.Org.Email,
		Files: []mail.File{{Name: fileName(inv), Type: "application/pdf", Data: file}}}, text, t("View it online"), link))
	if err != nil {
		c.s.log("email", err)
		return c.done(mailFailed, c.invoicePath(), "")
	}
	return c.done(c.s.db.LogEmail(c.ctx, c.by(), inv, to), c.invoicePath(), "Email sent")
}

// repeat is a schedule on offer.
type repeat struct {
	Frequency string
	Interval  int
}

// Value names the schedule in the form.
func (r repeat) Value() string { return fmt.Sprint(r.Frequency, "-", r.Interval) }

var repeats = []repeat{{"weekly", 1}, {"weekly", 2}, {"monthly", 1}, {"monthly", 2}, {"quarterly", 1}, {"monthly", 6}, {"yearly", 1}}

func repeatInvoice(c *req) error {
	f := c.form()
	at := slices.IndexFunc(repeats, func(r repeat) bool { return r.Value() == c.r.FormValue("every") })
	if at < 0 {
		return errStatus(400)
	}
	start := f.date("start", true)
	if !f.ok() || start.Before(today()) {
		return c.done(pastStart, c.invoicePath(), "")
	}
	return c.done(c.s.db.AddRule(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id"), repeats[at].Frequency, repeats[at].Interval, nil, *start), "/recurring", "The invoice will repeat on its own from now on")
}

const pastStart store.Problem = "past-start"

// ---- shared with clients ----

type shared struct {
	org *invoice.Org
	inv *invoice.Invoice
}

func (c *req) shared() (*shared, error) {
	t, ok := c.s.verify(c.r.PathValue("token"))
	if !ok || t.Scope != shareScope {
		return nil, errStatus(404)
	}
	inv, err := c.s.db.SharedInvoice(c.ctx, t.Subject)
	if err != nil {
		return nil, err
	}
	org, err := c.s.db.Org(c.ctx, inv.OrgID)
	if err != nil {
		return nil, err
	}
	c.w.Header().Set("X-Robots-Tag", "noindex")
	return &shared{org, inv}, nil
}

// speakLike sets the page's language to the document's, unless the visitor
// chose one or the document is in both.
func (c *req) speakLike(inv *invoice.Invoice) {
	if _, l := doc.Resolve(inv.Template, inv.Lang); c.cookie(langCookie) == "" && !strings.Contains(l, "-") {
		c.Loc.Lang = letterLang(inv)
	}
}

func sharePage(c *req) error {
	sh, err := c.shared()
	if err != nil {
		return err
	}
	c.speakLike(sh.inv)
	c.Loc.Eastern = sh.org.EasternDigits
	now := time.Now()
	t := invoice.Compute(sh.inv, sh.org.LateFeePercent, now)
	return c.renderBare("share", map[string]any{"I": sh.inv, "Org": sh.org, "T": t, "Status": invoice.EffectiveStatus(sh.inv, t, now),
		"Pages": pages(c.s.document(c.ctx, sh.org, sh.inv, false)), "Token": c.r.PathValue("token"), "Tag": docTag(sh.org, sh.inv)})
}

func shareSVG(c *req) error {
	sh, err := c.shared()
	if err != nil {
		return err
	}
	return c.svg(sh.org, sh.inv)
}

func sharePDF(c *req) error {
	sh, err := c.shared()
	if err != nil {
		return err
	}
	return c.pdf(sh.org, sh.inv, c.r.URL.Query().Has("view"))
}

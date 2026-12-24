package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
)

// Problems with documents.
const (
	NotDraft       Problem = "not-draft"
	NotIssued      Problem = "not-issued"
	AlreadyPaid    Problem = "already-paid"
	OverBalance    Problem = "over-balance"
	OverCredit     Problem = "over-credit"
	NotCreditable  Problem = "not-creditable"
	NotConvertible Problem = "not-convertible"
	CreditPayment  Problem = "credit-payment"
	NoAmount       Problem = "no-amount"
	NoClient       Problem = "no-client"
)

// CreditMethod marks the payment that applies a credit note to its invoice.
const CreditMethod = "Credit note"

const invoiceCols = `i."id", i."orgId", i."clientId", COALESCE(i."number", ''), i."lang", i."currency", i."issueDate", i."dueDate", i."expiryDate",
	i."status", i."kind", i."discountType", COALESCE(i."discountValue", 0), COALESCE(i."taxName", ''), i."taxRate", i."taxInclusive", i."template",
	COALESCE(i."notes", ''), COALESCE(i."notesAr", ''), i."signedAt", i."createdAt"`

// loadInvoices reads documents with their client, lines and payments. tail
// continues the query after FROM.
func loadInvoices(ctx context.Context, q queryer, tail string, args ...any) ([]*invoice.Invoice, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+invoiceCols+`, `+clientCols+` FROM "Invoice" i JOIN "Client" c ON c."id" = i."clientId" `+tail, args...)
	out, err := collect(rows, err, func(p **invoice.Invoice) error {
		i := &invoice.Invoice{}
		*p = i
		return rows.Scan(append([]any{&i.ID, &i.OrgID, &i.ClientID, &i.Number, &i.Lang, &i.Currency, when{&i.IssueDate}, whenPtr{&i.DueDate}, whenPtr{&i.ExpiryDate},
			&i.Status, &i.Kind, &i.DiscountType, &i.DiscountValue, &i.TaxName, &i.TaxRate, &i.TaxInclusive, &i.Template,
			&i.Notes, &i.NotesAr, whenPtr{&i.SignedAt}, when{&i.CreatedAt}}, clientFields(&i.Client)...)...)
	})
	if err != nil || len(out) == 0 {
		return out, err
	}
	byID := make(map[string]*invoice.Invoice, len(out))
	ids := make([]string, len(out))
	for n, i := range out {
		byID[i.ID], ids[n] = i, i.ID
	}
	list, _ := json.Marshal(ids)

	rows, err = q.QueryContext(ctx, `SELECT "invoiceId", "id", COALESCE("title", ''), COALESCE("titleAr", ''), "description", COALESCE("descriptionAr", ''), "quantity", "unitPrice", "taxRate"
		FROM "LineItem" WHERE "invoiceId" IN (SELECT value FROM json_each(?)) ORDER BY "position", rowid`, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var of string
		var it invoice.Item
		if err := rows.Scan(&of, &it.ID, &it.Title, &it.TitleAr, &it.Description, &it.DescriptionAr, &it.Quantity, &it.UnitPrice, &it.TaxRate); err != nil {
			return nil, err
		}
		byID[of].Items = append(byID[of].Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pay, err := q.QueryContext(ctx, `SELECT "id", "invoiceId", "amount", "method", "date", COALESCE("reference", ''), "createdAt"
		FROM "Payment" WHERE "invoiceId" IN (SELECT value FROM json_each(?)) ORDER BY "date", rowid`, string(list))
	if err != nil {
		return nil, err
	}
	defer pay.Close()
	for pay.Next() {
		var p invoice.Payment
		if err := pay.Scan(&p.ID, &p.InvoiceID, &p.Amount, &p.Method, when{&p.Date}, &p.Reference, when{&p.CreatedAt}); err != nil {
			return nil, err
		}
		byID[p.InvoiceID].Payments = append(byID[p.InvoiceID].Payments, p)
	}
	return out, pay.Err()
}

func getInvoice(ctx context.Context, q queryer, orgID, id string) (*invoice.Invoice, error) {
	l, err := loadInvoices(ctx, q, `WHERE i."orgId" = ? AND i."id" = ?`, orgID, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return l[0], nil
}

// Invoice loads one of a company's documents.
func (s *Store) Invoice(ctx context.Context, orgID, id string) (*invoice.Invoice, error) {
	return getInvoice(ctx, s.db, orgID, id)
}

// SharedInvoice loads a document whatever company it belongs to. The caller has
// checked the link.
func (s *Store) SharedInvoice(ctx context.Context, id string) (*invoice.Invoice, error) {
	l, err := loadInvoices(ctx, s.db, `WHERE i."id" = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return l[0], nil
}

// Filter selects documents for a list.
type Filter struct {
	Search   string
	Status   string // an effective status, or "open"
	Kind     string
	ClientID string
	Page     int
	Size     int
}

const (
	sqlOverdue = `(i."status" = 'sent' AND i."kind" = 'invoice' AND substr(i."dueDate", 1, 10) < ?)`
	sqlPaying  = `EXISTS (SELECT 1 FROM "Payment" p WHERE p."invoiceId" = i."id")`
)

// Invoices lists a page of documents, newest first, and counts all that match.
func (s *Store) Invoices(ctx context.Context, orgID string, f Filter) (out []*invoice.Invoice, total int, err error) {
	where, args := `WHERE i."orgId" = ?`, []any{orgID}
	and := func(cond string, a ...any) { where, args = where+" AND "+cond, append(args, a...) }
	if q := Fold(strings.TrimSpace(f.Search)); q != "" {
		and(`instr(fold(COALESCE(i."number", '') || ' ' || c."name" || ' ' || COALESCE(c."nameAr", '')), ?) > 0`, q)
	}
	if f.Kind != "" {
		and(`i."kind" = ?`, f.Kind)
	}
	if f.ClientID != "" {
		and(`i."clientId" = ?`, f.ClientID)
	}
	today := invoice.Today(s.now())
	switch f.Status {
	case invoice.Draft, invoice.Paid, invoice.Cancelled:
		and(`i."status" = ?`, f.Status)
	case invoice.Overdue:
		and(sqlOverdue, today)
	case invoice.PartiallyPaid:
		and(`i."status" = 'sent' AND i."kind" = 'invoice' AND `+sqlPaying+` AND COALESCE(substr(i."dueDate", 1, 10), '9') >= ?`, today)
	case invoice.Sent:
		and(`i."status" = 'sent' AND (i."kind" != 'invoice' OR (NOT `+sqlPaying+` AND COALESCE(substr(i."dueDate", 1, 10), '9') >= ?))`, today)
	case "open":
		and(`i."status" = 'sent' AND i."kind" = 'invoice'`)
	}
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM "Invoice" i JOIN "Client" c ON c."id" = i."clientId" `+where, args...).Scan(&total); err != nil {
		return
	}
	where += ` ORDER BY i."createdAt" DESC, i.rowid DESC`
	if f.Size > 0 {
		where += ` LIMIT ? OFFSET ?`
		args = append(args, f.Size, (max(f.Page, 1)-1)*f.Size)
	}
	out, err = loadInvoices(ctx, s.db, where, args...)
	return
}

// Issued lists sent and paid documents of the given kinds issued between two
// days, oldest first. Empty days leave that side open.
func (s *Store) Issued(ctx context.Context, orgID, clientID, from, to string, kinds ...string) ([]*invoice.Invoice, error) {
	k, _ := json.Marshal(kinds)
	return loadInvoices(ctx, s.db, `WHERE i."orgId" = ? AND (? = '' OR i."clientId" = ?) AND i."status" IN ('sent', 'paid')
		AND i."kind" IN (SELECT value FROM json_each(?)) AND (? = '' OR substr(i."issueDate", 1, 10) >= ?) AND (? = '' OR substr(i."issueDate", 1, 10) <= ?)
		ORDER BY i."issueDate", i."seq", i.rowid`, orgID, clientID, clientID, string(k), from, from, to, to)
}

// Receipt is a payment with the document it belongs to.
type Receipt struct {
	invoice.Payment
	Number, Currency, ClientID, Client, ClientAr string
}

// Receipts lists payments dated between two days, oldest first. Credit notes
// are not money received and are left out unless asked for.
func (s *Store) Receipts(ctx context.Context, orgID, clientID, from, to string, credits bool) ([]Receipt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p."id", p."invoiceId", p."amount", p."method", p."date", COALESCE(p."reference", ''), p."createdAt",
		COALESCE(i."number", ''), i."currency", c."id", c."name", COALESCE(c."nameAr", '')
		FROM "Payment" p JOIN "Invoice" i ON i."id" = p."invoiceId" JOIN "Client" c ON c."id" = i."clientId"
		WHERE i."orgId" = ? AND i."status" != 'cancelled' AND (? = '' OR c."id" = ?) AND (? = '' OR substr(p."date", 1, 10) >= ?) AND (? = '' OR substr(p."date", 1, 10) <= ?)
		AND (? OR p."method" != ?) ORDER BY p."date", p.rowid`, orgID, clientID, clientID, from, from, to, to, credits, CreditMethod)
	return collect(rows, err, func(r *Receipt) error {
		return rows.Scan(&r.ID, &r.InvoiceID, &r.Amount, &r.Method, when{&r.Date}, &r.Reference, when{&r.CreatedAt}, &r.Number, &r.Currency, &r.ClientID, &r.Client, &r.ClientAr)
	})
}

// SaveInvoice creates a draft or updates one, and issues it if asked to.
func (s *Store) SaveInvoice(ctx context.Context, by Actor, inv *invoice.Invoice, issue bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := getClient(ctx, tx, inv.OrgID, inv.ClientID); errors.Is(err, ErrNotFound) {
			return NoClient
		} else if err != nil {
			return err
		}
		action := "invoice.updated"
		if inv.ID == "" {
			action = "invoice.created"
			if err := s.insertInvoice(ctx, tx, inv, 0); err != nil {
				return err
			}
		} else {
			r, err := tx.ExecContext(ctx, `UPDATE "Invoice" SET "clientId" = ?, "lang" = ?, "currency" = ?, "issueDate" = ?, "dueDate" = ?, "expiryDate" = ?,
				"kind" = ?, "discountType" = ?, "discountValue" = ?, "taxName" = ?, "taxRate" = ?, "taxInclusive" = ?, "template" = ?, "notes" = ?, "notesAr" = ?
				WHERE "id" = ? AND "orgId" = ? AND "status" = 'draft'`,
				inv.ClientID, inv.Lang, inv.Currency, stamp(inv.IssueDate), stampPtr(inv.DueDate), stampPtr(inv.ExpiryDate), inv.Kind, inv.DiscountType, discountValue(inv),
				null(inv.TaxName), inv.TaxRate, inv.TaxInclusive, inv.Template, null(inv.Notes), null(inv.NotesAr), inv.ID, inv.OrgID)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return NotDraft
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM "LineItem" WHERE "invoiceId" = ?`, inv.ID); err != nil {
				return err
			}
			if err := insertItems(ctx, tx, inv); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, tx, by, inv.OrgID, action, "invoice", inv.ID, ""); err != nil {
			return err
		}
		if issue {
			return s.issue(ctx, tx, by, inv.OrgID, inv.ID)
		}
		return nil
	})
}

func discountValue(inv *invoice.Invoice) any {
	if inv.DiscountType == "none" {
		return nil
	}
	return inv.DiscountValue
}

func (s *Store) insertInvoice(ctx context.Context, tx *sql.Tx, inv *invoice.Invoice, seq int64) error {
	inv.ID, inv.CreatedAt = newID(), s.now()
	if inv.Status == "" {
		inv.Status = invoice.Draft
	}
	if inv.DiscountType == "" {
		inv.DiscountType = "none"
	}
	var seqVal any
	if seq > 0 {
		seqVal = seq
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO "Invoice" ("id", "orgId", "clientId", "number", "seq", "lang", "currency", "issueDate", "dueDate", "expiryDate", "status", "kind",
		"discountType", "discountValue", "taxName", "taxRate", "taxInclusive", "template", "notes", "notesAr", "createdAt")
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.ID, inv.OrgID, inv.ClientID, null(inv.Number), seqVal, inv.Lang, inv.Currency, stamp(inv.IssueDate), stampPtr(inv.DueDate), stampPtr(inv.ExpiryDate), inv.Status, inv.Kind,
		inv.DiscountType, discountValue(inv), null(inv.TaxName), inv.TaxRate, inv.TaxInclusive, inv.Template, null(inv.Notes), null(inv.NotesAr), stamp(inv.CreatedAt)); err != nil {
		return err
	}
	return insertItems(ctx, tx, inv)
}

func insertItems(ctx context.Context, tx *sql.Tx, inv *invoice.Invoice) error {
	for n := range inv.Items {
		it := &inv.Items[n]
		it.ID = newID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO "LineItem" ("id", "invoiceId", "title", "titleAr", "description", "descriptionAr", "quantity", "unitPrice", "taxRate", "position")
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			it.ID, inv.ID, null(it.Title), null(it.TitleAr), strings.TrimSpace(it.Description), null(it.DescriptionAr), it.Quantity, it.UnitPrice, it.TaxRate, n); err != nil {
			return err
		}
	}
	return nil
}

// nextNumber takes the company's next document number. Numbers have no gaps:
// the counter only moves in the transaction that uses it.
func nextNumber(ctx context.Context, tx *sql.Tx, orgID string) (number string, seq int64, err error) {
	var prefix string
	if err = tx.QueryRowContext(ctx, `SELECT "prefix", "nextNumber" FROM "Organization" WHERE "id" = ?`, orgID).Scan(&prefix, &seq); err != nil {
		return "", 0, one(err)
	}
	for taken := true; taken; {
		number = invoice.Number(prefix, seq)
		if err = tx.QueryRowContext(ctx, `SELECT count(*) > 0 FROM "Invoice" WHERE "orgId" = ? AND "number" = ?`, orgID, number).Scan(&taken); err != nil {
			return
		}
		if taken {
			seq++
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE "Organization" SET "nextNumber" = ? WHERE "id" = ?`, seq+1, orgID)
	return
}

// Issue gives a draft its number and marks it as sent.
func (s *Store) Issue(ctx context.Context, by Actor, orgID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return s.issue(ctx, tx, by, orgID, id) })
}

func (s *Store) issue(ctx context.Context, tx *sql.Tx, by Actor, orgID, id string) error {
	inv, err := getInvoice(ctx, tx, orgID, id)
	if err != nil {
		return err
	}
	if inv.Status != invoice.Draft {
		return NotDraft
	}
	number, seq := inv.Number, int64(0)
	if number == "" {
		if number, seq, err = nextNumber(ctx, tx, orgID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "Invoice" SET "number" = ?, "seq" = COALESCE("seq", NULLIF(?, 0)), "status" = 'sent' WHERE "id" = ?`, number, seq, id); err != nil {
		return err
	}
	en, ar := "Invoice "+number+" sent", "تم إرسال الفاتورة "+number
	if inv.Kind == invoice.KindQuote {
		en, ar = "Quote "+number+" sent", "تم إرسال عرض السعر "+number
	}
	if err := s.notify(ctx, tx, orgID, "invoice_sent", en, ar, id); err != nil {
		return err
	}
	return s.audit(ctx, tx, by, orgID, "invoice.sent", "invoice", id, number)
}

// DeleteDraft removes a draft for good.
func (s *Store) DeleteDraft(ctx context.Context, by Actor, orgID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		if inv.Status != invoice.Draft {
			return NotDraft
		}
		for _, q := range []string{`DELETE FROM "LineItem" WHERE "invoiceId" = ?`, `DELETE FROM "Payment" WHERE "invoiceId" = ?`, `DELETE FROM "Invoice" WHERE "id" = ?`} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, by, orgID, "invoice.deleted", "invoice", id, inv.Client.Name)
	})
}

// Cancel voids an issued document. It keeps its number. Cancelling a credit
// note also takes the credit back.
func (s *Store) Cancel(ctx context.Context, by Actor, orgID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		if inv.Status != invoice.Sent && inv.Status != invoice.Paid {
			return NotIssued
		}
		// Money already received would drop out of the books with it.
		if inv.Status == invoice.Paid || len(inv.Payments) > 0 {
			return AlreadyPaid
		}
		if _, err := tx.ExecContext(ctx, `UPDATE "Invoice" SET "status" = 'cancelled' WHERE "id" = ?`, id); err != nil {
			return err
		}
		if inv.Kind == invoice.KindCreditNote {
			var payment, of string
			err := tx.QueryRowContext(ctx, `SELECT p."id", p."invoiceId" FROM "Payment" p JOIN "Invoice" i ON i."id" = p."invoiceId"
				WHERE i."orgId" = ? AND p."method" = ? AND p."reference" = ?`, orgID, CreditMethod, inv.Number).Scan(&payment, &of)
			if err == nil {
				err = s.dropPayment(ctx, tx, orgID, of, payment)
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		return s.audit(ctx, tx, by, orgID, "invoice.cancelled", "invoice", id, inv.Number)
	})
}

// settle sets an invoice's stored status to match its payments.
func (s *Store) settle(ctx context.Context, tx *sql.Tx, orgID, id string) error {
	inv, err := getInvoice(ctx, tx, orgID, id)
	if err != nil {
		return err
	}
	if inv.Status != invoice.Sent && inv.Status != invoice.Paid {
		return nil
	}
	status := invoice.Sent
	if t := invoice.Compute(inv, 0, s.now()); t.Paid >= t.Total {
		status = invoice.Paid
	}
	_, err = tx.ExecContext(ctx, `UPDATE "Invoice" SET "status" = ? WHERE "id" = ?`, status, id)
	return err
}

func (s *Store) dropPayment(ctx context.Context, tx *sql.Tx, orgID, invoiceID, paymentID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM "Payment" WHERE "id" = ? AND "invoiceId" = ?`, paymentID, invoiceID); err != nil {
		return err
	}
	return s.settle(ctx, tx, orgID, invoiceID)
}

func (s *Store) addPayment(ctx context.Context, tx *sql.Tx, orgID string, p invoice.Payment) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO "Payment" ("id", "invoiceId", "amount", "method", "date", "reference", "createdAt") VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID(), p.InvoiceID, p.Amount, p.Method, stamp(p.Date), null(p.Reference), stamp(s.now())); err != nil {
		return err
	}
	return s.settle(ctx, tx, orgID, p.InvoiceID)
}

// AddPayment records money received, up to what is still owed.
func (s *Store) AddPayment(ctx context.Context, by Actor, orgID string, p invoice.Payment) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, p.InvoiceID)
		if err != nil {
			return err
		}
		org, err := getOrg(ctx, tx, orgID)
		if err != nil {
			return err
		}
		if inv.Kind != invoice.KindInvoice || inv.Status == invoice.Draft || inv.Status == invoice.Cancelled {
			return NotIssued
		}
		if p.Amount <= 0 {
			return NoAmount
		}
		if p.Amount > invoice.Compute(inv, org.LateFeePercent, s.now()).Balance {
			return OverBalance
		}
		if err := s.addPayment(ctx, tx, orgID, p); err != nil {
			return err
		}
		if err := s.notify(ctx, tx, orgID, "payment_received", "Payment received on "+inv.Number, "تم استلام دفعة على الفاتورة "+inv.Number, inv.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "payment.created", "invoice", inv.ID, inv.Number+" "+inv.Currency+" "+money.Plain(p.Amount, inv.Currency))
	})
}

// DeletePayment takes back a payment recorded by mistake.
func (s *Store) DeletePayment(ctx context.Context, by Actor, orgID, invoiceID, paymentID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, invoiceID)
		if err != nil {
			return err
		}
		for _, p := range inv.Payments {
			if p.ID != paymentID {
				continue
			}
			if p.Method == CreditMethod {
				return CreditPayment // cancel the credit note instead
			}
			if err := s.dropPayment(ctx, tx, orgID, invoiceID, paymentID); err != nil {
				return err
			}
			return s.audit(ctx, tx, by, orgID, "payment.deleted", "invoice", inv.ID, inv.Number+" "+inv.Currency+" "+money.Plain(p.Amount, inv.Currency))
		}
		return ErrNotFound
	})
}

// Creditable is how much of an invoice can still be credited.
func Creditable(inv *invoice.Invoice, t invoice.Totals) int64 {
	if inv.Kind != invoice.KindInvoice || (inv.Status != invoice.Sent && inv.Status != invoice.Paid) {
		return 0
	}
	left := t.Total
	for _, p := range inv.Payments {
		if p.Method == CreditMethod {
			left -= p.Amount
		}
	}
	return max(left, 0)
}

// Credit issues a credit note for part or all of an invoice, tax included, and
// applies it to what the client owes.
func (s *Store) Credit(ctx context.Context, by Actor, orgID, id string, amount int64) (creditID string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		t := invoice.Compute(inv, 0, s.now())
		left := Creditable(inv, t)
		switch {
		case left == 0:
			return NotCreditable
		case amount <= 0:
			return NoAmount
		case amount > left:
			return OverCredit
		}
		number, seq, err := nextNumber(ctx, tx, orgID)
		if err != nil {
			return err
		}
		style, lang := inv.Template, inv.Lang
		cn := &invoice.Invoice{
			OrgID: orgID, ClientID: inv.ClientID, Number: number, Lang: lang, Currency: inv.Currency, IssueDate: day(s.now()), Status: invoice.Sent,
			Kind: invoice.KindCreditNote, TaxName: inv.TaxName, TaxInclusive: true, Template: style,
			Notes: "Credit note for " + inv.Number, NotesAr: "إشعار دائن للفاتورة " + inv.Number, Items: creditLines(inv, t, amount),
		}
		if err := s.insertInvoice(ctx, tx, cn, seq); err != nil {
			return err
		}
		creditID = cn.ID
		if err := s.addPayment(ctx, tx, orgID, invoice.Payment{InvoiceID: id, Amount: amount, Method: CreditMethod, Date: day(s.now()), Reference: number}); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "invoice.credited", "invoice", id, inv.Number+" "+number)
	})
	return
}

// creditLines spreads a credit over the tax rates of an invoice, so the credit
// note takes back the right share of each tax.
func creditLines(inv *invoice.Invoice, t invoice.Totals, amount int64) (out []invoice.Item) {
	type share struct {
		rate  float64
		gross int64
	}
	var shares []share
	var sum int64
next:
	for _, l := range t.Lines {
		sum += l.Total
		for i := range shares {
			if shares[i].rate == l.Rate {
				shares[i].gross += l.Total
				continue next
			}
		}
		shares = append(shares, share{l.Rate, l.Total})
	}
	left := amount
	for i, sh := range shares {
		part := left
		if i < len(shares)-1 {
			part = min(int64(math.Round(float64(amount)*float64(sh.gross)/float64(max(sum, 1)))), left)
		}
		left -= part
		if part == 0 {
			continue
		}
		out = append(out, invoice.Item{Description: "Credit for " + inv.Number, DescriptionAr: "رصيد عن الفاتورة " + inv.Number, Quantity: 1, UnitPrice: -part, TaxRate: &shares[i].rate})
	}
	return
}

// day is today's date as a stored date.
func day(now time.Time) time.Time {
	t, _ := invoice.ParseDay(invoice.Today(now))
	return t
}

// Convert turns an accepted quote into an invoice dated today.
func (s *Store) Convert(ctx context.Context, by Actor, orgID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		if inv.Kind != invoice.KindQuote || inv.Status == invoice.Cancelled {
			return NotConvertible
		}
		issued := day(s.now())
		due := issued.AddDate(0, 0, inv.Client.PaymentTerms)
		if _, err := tx.ExecContext(ctx, `UPDATE "Invoice" SET "kind" = 'invoice', "issueDate" = ?, "dueDate" = ?, "signedPdf" = NULL, "signedAt" = NULL WHERE "id" = ?`,
			stamp(issued), stamp(due), id); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "invoice.converted", "invoice", id, inv.Number)
	})
}

// Duplicate copies a document into a new draft dated today.
func (s *Store) Duplicate(ctx context.Context, by Actor, orgID, id string) (newInvoice string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		if inv.Kind == invoice.KindCreditNote {
			return NotConvertible
		}
		from := inv.Number
		issued := day(s.now())
		inv.Number, inv.Status = "", invoice.Draft
		if inv.DueDate != nil {
			due := issued.AddDate(0, 0, inv.Client.PaymentTerms)
			inv.DueDate = &due
		}
		if inv.ExpiryDate != nil {
			until := issued.Add(inv.ExpiryDate.Sub(inv.IssueDate)).Truncate(24 * time.Hour)
			inv.ExpiryDate = &until
		}
		inv.IssueDate = issued
		if err := s.insertInvoice(ctx, tx, inv, 0); err != nil {
			return err
		}
		newInvoice = inv.ID
		return s.audit(ctx, tx, by, orgID, "invoice.created", "invoice", inv.ID, from)
	})
	return
}

// SignedPDF returns the signed file of a document, nil if it is not signed.
func (s *Store) SignedPDF(ctx context.Context, id string) (b []byte, err error) {
	return b, one(s.db.QueryRowContext(ctx, `SELECT "signedPdf" FROM "Invoice" WHERE "id" = ?`, id).Scan(&b))
}

// SetSignedPDF keeps the signed file; from then on it is the document.
func (s *Store) SetSignedPDF(ctx context.Context, by Actor, inv *invoice.Invoice, pdf []byte) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "Invoice" SET "signedPdf" = ?, "signedAt" = ? WHERE "id" = ? AND "orgId" = ?`, pdf, stamp(s.now()), inv.ID, inv.OrgID); err != nil {
			return err
		}
		if err := s.notify(ctx, tx, inv.OrgID, "invoice_signed", "Invoice "+inv.Number+" digitally signed", "تم توقيع الفاتورة "+inv.Number+" رقمياً", inv.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, inv.OrgID, "invoice.signed", "invoice", inv.ID, inv.Number)
	})
}

// LogEmail records that a document was emailed.
func (s *Store) LogEmail(ctx context.Context, by Actor, inv *invoice.Invoice, to string) error {
	return s.audit(ctx, s.db, by, inv.OrgID, "invoice.emailed", "invoice", inv.ID, fmt.Sprintf("%s %s", inv.Number, to))
}

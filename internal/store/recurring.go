package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
)

// NotRepeatable stops anything but an issued or draft invoice from repeating.
const NotRepeatable Problem = "not-repeatable"

// Frequencies a rule can have.
var Frequencies = []string{"weekly", "monthly", "quarterly", "yearly"}

// Rules this long overdue wait for a person: after a long pause nobody should
// be surprised by a pile of new invoices.
const grace = 7 * 24 * time.Hour

// Rule repeats an invoice on a schedule.
type Rule struct {
	ID, OrgID      string
	Frequency      string
	Interval       int
	DayOfMonth     *int
	Active, Missed bool
	NextRun        time.Time
	LastRun        *time.Time
	Template       invoice.Invoice // everything but numbers and dates
}

// ruleItem is an invoice line as the original app stored it, plus titles.
type ruleItem struct {
	Title         string   `json:"title,omitempty"`
	TitleAr       string   `json:"titleAr,omitempty"`
	Description   string   `json:"description"`
	DescriptionAr *string  `json:"descriptionAr"`
	Quantity      float64  `json:"quantity"`
	UnitPrice     int64    `json:"unitPrice"`
	TaxRate       *float64 `json:"taxRate"`
}

// Next is the date after from on a schedule. Months without the wanted day use
// their last one.
func Next(frequency string, interval int, dayOfMonth *int, from time.Time) time.Time {
	interval = max(interval, 1)
	months := interval
	switch frequency {
	case "weekly":
		return from.AddDate(0, 0, 7*interval)
	case "quarterly":
		months *= 3
	case "yearly":
		months *= 12
	}
	want := from.Day()
	if dayOfMonth != nil && *dayOfMonth >= 1 && *dayOfMonth <= 31 {
		want = *dayOfMonth
	}
	first := time.Date(from.Year(), from.Month()+time.Month(months), 1, from.Hour(), from.Minute(), from.Second(), 0, from.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(want, last)-1)
}

func (s *Store) rules(ctx context.Context, q queryer, tail string, args ...any) ([]Rule, error) {
	rows, err := q.QueryContext(ctx, `SELECT r."id", r."orgId", r."frequency", r."interval", r."dayOfMonth", r."active", r."nextRun", r."lastRunAt", r."itemsJson",
		r."lang", r."currency", r."template", COALESCE(r."taxName", ''), r."taxRate", r."taxInclusive", r."discountType", COALESCE(r."discountValue", 0),
		COALESCE(r."notes", ''), COALESCE(r."notesAr", ''), `+clientCols+` FROM "RecurringRule" r JOIN "Client" c ON c."id" = r."clientId" `+tail, args...)
	return collect(rows, err, func(r *Rule) error {
		t := &r.Template
		var items string
		if err := rows.Scan(append([]any{&r.ID, &r.OrgID, &r.Frequency, &r.Interval, &r.DayOfMonth, &r.Active, when{&r.NextRun}, whenPtr{&r.LastRun}, &items,
			&t.Lang, &t.Currency, &t.Template, &t.TaxName, &t.TaxRate, &t.TaxInclusive, &t.DiscountType, &t.DiscountValue, &t.Notes, &t.NotesAr}, clientFields(&t.Client)...)...); err != nil {
			return err
		}
		t.OrgID, t.ClientID, t.Kind = r.OrgID, t.Client.ID, invoice.KindInvoice
		var list []ruleItem
		if err := json.Unmarshal([]byte(items), &list); err != nil {
			return err
		}
		for _, it := range list {
			ar := ""
			if it.DescriptionAr != nil {
				ar = *it.DescriptionAr
			}
			t.Items = append(t.Items, invoice.Item{Title: it.Title, TitleAr: it.TitleAr, Description: it.Description, DescriptionAr: ar, Quantity: it.Quantity, UnitPrice: it.UnitPrice, TaxRate: it.TaxRate})
		}
		r.Missed = r.Active && s.now().Sub(r.NextRun) > grace
		return nil
	})
}

// Rules lists a company's recurring invoices.
func (s *Store) Rules(ctx context.Context, orgID string) ([]Rule, error) {
	return s.rules(ctx, s.db, `WHERE r."orgId" = ? ORDER BY r."active" DESC, r."nextRun"`, orgID)
}

// AddRule repeats an existing invoice from a first date.
func (s *Store) AddRule(ctx context.Context, by Actor, orgID, invoiceID, frequency string, interval int, dayOfMonth *int, start time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		inv, err := getInvoice(ctx, tx, orgID, invoiceID)
		if err != nil {
			return err
		}
		if inv.Kind != invoice.KindInvoice || inv.Status == invoice.Cancelled {
			return NotRepeatable
		}
		items := []ruleItem{}
		for _, it := range inv.Items {
			items = append(items, ruleItem{it.Title, it.TitleAr, it.Description, &it.DescriptionAr, it.Quantity, it.UnitPrice, it.TaxRate})
		}
		list, err := json.Marshal(items)
		if err != nil {
			return err
		}
		if dayOfMonth == nil && frequency != "weekly" {
			d := start.Day() // the 31st must not drift to the 28th after a February
			dayOfMonth = &d
		}
		now := stamp(s.now())
		if _, err := tx.ExecContext(ctx, `INSERT INTO "RecurringRule" ("id", "orgId", "clientId", "frequency", "interval", "dayOfMonth", "lang", "currency", "template", "taxName", "taxRate",
			"taxInclusive", "discountType", "discountValue", "notes", "notesAr", "itemsJson", "nextRun", "createdAt", "updatedAt") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			newID(), orgID, inv.ClientID, frequency, max(interval, 1), dayOfMonth, inv.Lang, inv.Currency, inv.Template, null(inv.TaxName), inv.TaxRate, inv.TaxInclusive, inv.DiscountType,
			discountValue(inv), null(inv.Notes), null(inv.NotesAr), string(list), stamp(start), now, now); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "recurring.created", "invoice", invoiceID, inv.Number)
	})
}

// PauseRule pauses or resumes a rule. Resuming skips the dates it missed.
func (s *Store) PauseRule(ctx context.Context, orgID, id string, active bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		r, err := s.rule(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		next := r.NextRun
		for today := day(s.now()); active && next.Before(today); {
			next = Next(r.Frequency, r.Interval, r.DayOfMonth, next)
		}
		_, err = tx.ExecContext(ctx, `UPDATE "RecurringRule" SET "active" = ?, "nextRun" = ?, "updatedAt" = ? WHERE "id" = ?`, active, stamp(next), stamp(s.now()), id)
		return err
	})
}

// DeleteRule stops repeating an invoice for good.
func (s *Store) DeleteRule(ctx context.Context, orgID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM "RecurringRule" WHERE "id" = ? AND "orgId" = ?`, id, orgID)
	return err
}

func (s *Store) rule(ctx context.Context, q queryer, orgID, id string) (Rule, error) {
	l, err := s.rules(ctx, q, `WHERE r."orgId" = ? AND r."id" = ?`, orgID, id)
	if err != nil {
		return Rule{}, err
	}
	if len(l) == 0 {
		return Rule{}, ErrNotFound
	}
	return l[0], nil
}

// RunRule issues a rule's invoice now, even if it was missed long ago.
func (s *Store) RunRule(ctx context.Context, orgID, id string) (invoiceID string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		r, err := s.rule(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		invoiceID, err = s.runRule(ctx, tx, r)
		return err
	})
	return
}

// RunDue issues the invoices of every rule that is due. Each rule yields at
// most one invoice per call and then waits for its next date after today.
func (s *Store) RunDue(ctx context.Context) (n int, err error) {
	due := `WHERE r."active" = 1 AND r."nextRun" <= ? AND r."nextRun" >= ?`
	from, to := stamp(s.now().Add(-grace)), stamp(s.now())
	rules, err := s.rules(ctx, s.db, due, to, from)
	for _, r := range rules {
		e := s.tx(ctx, func(tx *sql.Tx) error {
			// Look again inside the transaction, in case it ran meanwhile.
			l, err := s.rules(ctx, tx, due+` AND r."id" = ?`, to, from, r.ID)
			if err != nil || len(l) == 0 {
				return err
			}
			if _, err = s.runRule(ctx, tx, l[0]); err == nil {
				n++
			}
			return err
		})
		err = errors.Join(err, e)
	}
	return n, err
}

func (s *Store) runRule(ctx context.Context, tx *sql.Tx, r Rule) (string, error) {
	number, seq, err := nextNumber(ctx, tx, r.OrgID)
	if err != nil {
		return "", err
	}
	inv := r.Template
	inv.Number, inv.Status = number, invoice.Sent
	inv.IssueDate = day(s.now())
	due := inv.IssueDate.AddDate(0, 0, inv.Client.PaymentTerms)
	inv.DueDate = &due
	if err := s.insertInvoice(ctx, tx, &inv, seq); err != nil {
		return "", err
	}
	next := r.NextRun
	for !next.After(s.now()) {
		next = Next(r.Frequency, r.Interval, r.DayOfMonth, next)
	}
	now := stamp(s.now())
	if _, err := tx.ExecContext(ctx, `UPDATE "RecurringRule" SET "lastRunAt" = ?, "nextRun" = ?, "updatedAt" = ? WHERE "id" = ?`, now, stamp(next), now, r.ID); err != nil {
		return "", err
	}
	return inv.ID, s.notify(ctx, tx, r.OrgID, "recurring_generated", "Recurring invoice "+number+" created", "تم إنشاء الفاتورة المتكررة "+number, inv.ID)
}

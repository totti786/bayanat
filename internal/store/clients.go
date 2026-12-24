package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
)

// ClientHasInvoices stops a client with documents from being deleted.
const ClientHasInvoices Problem = "client-has-invoices"

const clientCols = `c."id", c."orgId", c."name", COALESCE(c."nameAr", ''), COALESCE(c."email", ''), COALESCE(c."phone", ''), COALESCE(c."address", ''),
	COALESCE(c."addressAr", ''), COALESCE(c."taxId", ''), COALESCE(c."currency", ''), c."language", c."paymentTerms", c."createdAt"`

func clientFields(c *invoice.Client) []any {
	return []any{&c.ID, &c.OrgID, &c.Name, &c.NameAr, &c.Email, &c.Phone, &c.Address, &c.AddressAr, &c.TaxID, &c.Currency, &c.Language, &c.PaymentTerms, when{&c.CreatedAt}}
}

const clientMatch = ` c."orgId" = ? AND instr(fold(c."name" || ' ' || COALESCE(c."nameAr", '') || ' ' || COALESCE(c."email", '') || ' ' || COALESCE(c."taxId", '')), ?) > 0`

// Clients lists clients by name. A limit of 0 lists them all.
func (s *Store) Clients(ctx context.Context, orgID, search string, page, size int) (out []invoice.Client, total int, err error) {
	args := []any{orgID, Fold(search)}
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM "Client" c WHERE`+clientMatch, args...).Scan(&total); err != nil {
		return
	}
	q := `SELECT ` + clientCols + ` FROM "Client" c WHERE` + clientMatch + ` ORDER BY fold(c."name")`
	if size > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, size, (page-1)*size)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	out, err = collect(rows, err, func(c *invoice.Client) error { return rows.Scan(clientFields(c)...) })
	return
}

// Client finds one of a company's clients.
func (s *Store) Client(ctx context.Context, orgID, id string) (*invoice.Client, error) {
	return getClient(ctx, s.db, orgID, id)
}

func getClient(ctx context.Context, q queryer, orgID, id string) (*invoice.Client, error) {
	var c invoice.Client
	err := q.QueryRowContext(ctx, `SELECT `+clientCols+` FROM "Client" c WHERE c."orgId" = ? AND c."id" = ?`, orgID, id).Scan(clientFields(&c)...)
	return &c, one(err)
}

// SaveClient creates or updates a client.
func (s *Store) SaveClient(ctx context.Context, by Actor, c *invoice.Client) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		action := "client.updated"
		vals := []any{c.Name, null(c.NameAr), null(c.Email), null(c.Phone), null(c.Address), null(c.AddressAr), null(c.TaxID), null(c.Currency), c.Language, c.PaymentTerms}
		if c.ID == "" {
			action, c.ID, c.CreatedAt = "client.created", newID(), s.now()
			if _, err := tx.ExecContext(ctx, `INSERT INTO "Client" ("name", "nameAr", "email", "phone", "address", "addressAr", "taxId", "currency", "language",
				"paymentTerms", "id", "orgId", "createdAt") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(vals, c.ID, c.OrgID, stamp(c.CreatedAt))...); err != nil {
				return err
			}
		} else {
			r, err := tx.ExecContext(ctx, `UPDATE "Client" SET "name" = ?, "nameAr" = ?, "email" = ?, "phone" = ?, "address" = ?, "addressAr" = ?, "taxId" = ?,
				"currency" = ?, "language" = ?, "paymentTerms" = ? WHERE "id" = ? AND "orgId" = ?`, append(vals, c.ID, c.OrgID)...)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
		return s.audit(ctx, tx, by, c.OrgID, action, "client", c.ID, c.Name)
	})
}

// DeleteClient removes a client that has no documents.
func (s *Store) DeleteClient(ctx context.Context, by Actor, orgID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		c, err := getClient(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM "Invoice" WHERE "clientId" = ?1) OR EXISTS (SELECT 1 FROM "RecurringRule" WHERE "clientId" = ?1)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return ClientHasInvoices
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM "Client" WHERE "id" = ?`, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "client.deleted", "client", id, c.Name)
	})
}

// Product is something a company sells often. UnitPrice is in minor units of
// the company's default currency.
type Product struct {
	ID, OrgID, Name, NameAr, Description string
	UnitPrice                            int64
	TaxRate                              *float64
	CreatedAt                            time.Time
}

// Products lists the catalog by name.
func (s *Store) Products(ctx context.Context, orgID string) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT "id", "orgId", "name", COALESCE("nameAr", ''), COALESCE("description", ''), "unitPrice", "taxRate", "createdAt"
		FROM "Product" WHERE "orgId" = ? AND "active" = 1 ORDER BY fold("name")`, orgID)
	return collect(rows, err, func(p *Product) error {
		return rows.Scan(&p.ID, &p.OrgID, &p.Name, &p.NameAr, &p.Description, &p.UnitPrice, &p.TaxRate, when{&p.CreatedAt})
	})
}

// SaveProduct creates or updates a catalog entry.
func (s *Store) SaveProduct(ctx context.Context, by Actor, p *Product) error {
	if p.ID == "" {
		p.ID, p.CreatedAt = newID(), s.now()
		_, err := s.db.ExecContext(ctx, `INSERT INTO "Product" ("id", "orgId", "name", "nameAr", "description", "unitPrice", "taxRate", "createdAt") VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.OrgID, p.Name, null(p.NameAr), null(p.Description), p.UnitPrice, p.TaxRate, stamp(p.CreatedAt))
		return err
	}
	r, err := s.db.ExecContext(ctx, `UPDATE "Product" SET "name" = ?, "nameAr" = ?, "description" = ?, "unitPrice" = ?, "taxRate" = ? WHERE "id" = ? AND "orgId" = ?`,
		p.Name, null(p.NameAr), null(p.Description), p.UnitPrice, p.TaxRate, p.ID, p.OrgID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteProduct removes a catalog entry. Documents keep their own copy.
func (s *Store) DeleteProduct(ctx context.Context, orgID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM "Product" WHERE "id" = ? AND "orgId" = ?`, id, orgID)
	return err
}

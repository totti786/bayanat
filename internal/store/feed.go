package store

import (
	"context"
	"time"
)

// Event is an entry in the audit log.
type Event struct {
	Email, Action, Entity, EntityID, Detail string
	At                                      time.Time
}

func (s *Store) audit(ctx context.Context, q queryer, by Actor, orgID, action, entity, id, detail string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO "AuditLog" ("id", "orgId", "userId", "userEmail", "action", "entity", "entityId", "detail", "createdAt")
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, newID(), orgID, null(by.ID), null(by.Email), action, entity, null(id), null(detail), stamp(s.now()))
	return err
}

// Events lists a page of the audit log, newest first, and whether more follow.
func (s *Store) Events(ctx context.Context, orgID string, page, size int) ([]Event, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE("userEmail", ''), "action", "entity", COALESCE("entityId", ''), COALESCE("detail", ''), "createdAt"
		FROM "AuditLog" WHERE "orgId" = ? ORDER BY "createdAt" DESC, rowid DESC LIMIT ? OFFSET ?`, orgID, size+1, (page-1)*size)
	out, err := collect(rows, err, func(e *Event) error {
		return rows.Scan(&e.Email, &e.Action, &e.Entity, &e.EntityID, &e.Detail, when{&e.At})
	})
	more := len(out) > size
	if more {
		out = out[:size]
	}
	return out, more, err
}

// Notification is news for everyone in a company.
type Notification struct {
	ID, Type, Title, TitleAr, InvoiceID string
	Read                                bool
	At                                  time.Time
}

func (s *Store) notify(ctx context.Context, q queryer, orgID, typ, title, titleAr, invoiceID string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO "Notification" ("id", "orgId", "type", "title", "titleAr", "invoiceId", "createdAt") VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID(), orgID, typ, title, titleAr, null(invoiceID), stamp(s.now()))
	return err
}

// Notifications lists the latest news.
func (s *Store) Notifications(ctx context.Context, orgID string, limit int) ([]Notification, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT "id", "type", "title", COALESCE("titleAr", "title"), COALESCE("invoiceId", ''), "read", "createdAt"
		FROM "Notification" WHERE "orgId" = ? ORDER BY "createdAt" DESC, rowid DESC LIMIT ?`, orgID, limit)
	return collect(rows, err, func(n *Notification) error {
		return rows.Scan(&n.ID, &n.Type, &n.Title, &n.TitleAr, &n.InvoiceID, &n.Read, when{&n.At})
	})
}

// Unread counts the news not yet seen.
func (s *Store) Unread(ctx context.Context, orgID string) (n int, err error) {
	return n, s.db.QueryRowContext(ctx, `SELECT count(*) FROM "Notification" WHERE "orgId" = ? AND "read" = 0`, orgID).Scan(&n)
}

// MarkRead marks all news as seen.
func (s *Store) MarkRead(ctx context.Context, orgID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "Notification" SET "read" = 1 WHERE "orgId" = ? AND "read" = 0`, orgID)
	return err
}

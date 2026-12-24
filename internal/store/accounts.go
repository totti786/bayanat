package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
)

// Roles, from most to least allowed.
const (
	Admin      = "admin"      // everything
	Accountant = "accountant" // all documents, no settings or team
	Viewer     = "viewer"     // look, download
)

// Roles lists every role.
var Roles = []string{Admin, Accountant, Viewer}

// Problems with accounts.
const (
	EmailTaken    Problem = "email-taken"
	LinkExpired   Problem = "link-expired"
	OwnMembership Problem = "own-membership"
	LastAdmin     Problem = "last-admin"
)

// User is a person who can sign in.
type User struct {
	ID, Email, Name, PasswordHash string
	Role                          string // in the home company
	HomeOrg                       string
	SessionVersion                int64
	CreatedAt                     time.Time
}

// Company is an organization as seen by one of its members.
type Company struct {
	ID, Name, NameAr, Role string
}

// Actor is who did something, for the audit log.
type Actor struct{ ID, Email string }

const userCols = `u."id", u."email", u."name", u."passwordHash", u."role", COALESCE(u."orgId", ''), u."sessionVersion", u."createdAt"`

func scanUser(row interface{ Scan(...any) error }, u *User) error {
	return row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.HomeOrg, &u.SessionVersion, when{&u.CreatedAt})
}

// User finds a user by id.
func (s *Store) User(ctx context.Context, id string) (u User, err error) {
	return u, one(scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM "User" u WHERE u."id" = ?`, id), &u))
}

// UserByEmail finds a user by address, whatever its case.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return userByEmail(ctx, s.db, email)
}

func userByEmail(ctx context.Context, q queryer, email string) (u User, err error) {
	email = strings.TrimSpace(email)
	return u, one(scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM "User" u WHERE lower(u."email") = lower(?) ORDER BY u."email" = ? DESC LIMIT 1`, email, email), &u))
}

// Companies lists where a user works, their home company first.
func (s *Store) Companies(ctx context.Context, userID string) ([]Company, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o."id", o."name", COALESCE(o."nameAr", ''), u."role", 0 AS n, o."createdAt" AS c
		FROM "User" u JOIN "Organization" o ON o."id" = u."orgId" WHERE u."id" = ?1
		UNION ALL
		SELECT o."id", o."name", COALESCE(o."nameAr", ''), m."role", 1, m."createdAt"
		FROM "Membership" m JOIN "Organization" o ON o."id" = m."orgId" JOIN "User" u ON u."id" = m."userId"
		WHERE m."userId" = ?1 AND o."id" IS NOT u."orgId"
		ORDER BY n, c`, userID)
	var skip any
	return collect(rows, err, func(c *Company) error { return rows.Scan(&c.ID, &c.Name, &c.NameAr, &c.Role, &skip, &skip) })
}

const orgCols = `o."id", o."name", COALESCE(o."nameAr", ''), COALESCE(o."address", ''), COALESCE(o."addressAr", ''),
	COALESCE(o."email", ''), COALESCE(o."phone", ''), COALESCE(o."website", ''), COALESCE(o."vatId", ''), COALESCE(o."bankDetails", ''),
	o."prefix", o."nextNumber", o."defaultCurrency", COALESCE(o."defaultTaxName", ''), o."defaultTaxRate", o."taxInclusive",
	o."numerals" = 'eastern', o."defaultTemplate", o."defaultLang", o."hijriDates", o."amountInWords", o."paymentMethods",
	o."lateFeePercent", COALESCE(o."reportCurrency", ''), COALESCE(o."themeAccent", ''), COALESCE(o."signKey", ''), COALESCE(o."signCert", ''),
	COALESCE((SELECT l."updatedAt" FROM "Logo" l WHERE l."orgId" = o."id"), ''), o."createdAt"`

func getOrg(ctx context.Context, q queryer, id string) (*invoice.Org, error) {
	var o invoice.Org
	var methods, logoAt string
	err := q.QueryRowContext(ctx, `SELECT `+orgCols+` FROM "Organization" o WHERE o."id" = ?`, id).Scan(
		&o.ID, &o.Name, &o.NameAr, &o.Address, &o.AddressAr, &o.Email, &o.Phone, &o.Website, &o.VATID, &o.BankDetails,
		&o.Prefix, &o.NextNumber, &o.DefaultCurrency, &o.DefaultTaxName, &o.DefaultTaxRate, &o.TaxInclusive,
		&o.EasternDigits, &o.DefaultTemplate, &o.DefaultLang, &o.HijriDates, &o.AmountInWords, &methods,
		&o.LateFeePercent, &o.ReportCurrency, &o.Accent, &o.SignKey, &o.SignCert, &logoAt, when{&o.CreatedAt})
	if err != nil {
		return nil, one(err)
	}
	json.Unmarshal([]byte(methods), &o.PaymentMethods) // an unreadable list is an empty one
	if logoAt != "" {
		h := sha256.Sum256([]byte(logoAt))
		o.LogoVersion = hex.EncodeToString(h[:5])
	}
	return &o, nil
}

// Org loads a company without its logo.
func (s *Store) Org(ctx context.Context, id string) (*invoice.Org, error) {
	return getOrg(ctx, s.db, id)
}

// Logo returns a company's logo, nil when there is none.
func (s *Store) Logo(ctx context.Context, orgID string) ([]byte, error) {
	var b []byte
	err := s.db.QueryRowContext(ctx, `SELECT "data" FROM "Logo" WHERE "orgId" = ?`, orgID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// SetLogo replaces a company's logo; nil removes it.
func (s *Store) SetLogo(ctx context.Context, by Actor, orgID string, img []byte) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "Organization" SET "logoUrl" = NULL WHERE "id" = ?`, orgID); err != nil {
			return err
		}
		if img == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM "Logo" WHERE "orgId" = ?`, orgID); err != nil {
				return err
			}
			return s.audit(ctx, tx, by, orgID, "logo.removed", "organization", orgID, "")
		}
		if err := putLogo(ctx, tx, orgID, img, s.now()); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "logo.updated", "organization", orgID, "")
	})
}

func putLogo(ctx context.Context, q queryer, orgID string, img []byte, now time.Time) error {
	_, err := q.ExecContext(ctx, `INSERT INTO "Logo" VALUES (?, ?, ?)
		ON CONFLICT ("orgId") DO UPDATE SET "data" = excluded."data", "updatedAt" = excluded."updatedAt"`, orgID, img, stamp(now))
	return err
}

// ImportLogos brings in logo files left by the original app, which kept them
// outside the database. It returns how many it found.
func (s *Store) ImportLogos(ctx context.Context, dirs []string, normalize func([]byte) ([]byte, error)) (n int, err error) {
	type ref struct{ org, file string }
	rows, err := s.db.QueryContext(ctx, `SELECT "id", "logoUrl" FROM "Organization" o
		WHERE "logoUrl" LIKE '/logos/%' AND NOT EXISTS (SELECT 1 FROM "Logo" l WHERE l."orgId" = o."id")`)
	refs, err := collect(rows, err, func(r *ref) error { return rows.Scan(&r.org, &r.file) })
	if err != nil {
		return 0, err
	}
	for _, r := range refs {
		for _, dir := range dirs {
			b, err := os.ReadFile(filepath.Join(dir, filepath.Base(r.file)))
			if err != nil {
				continue
			}
			if b, err = normalize(b); err != nil {
				continue
			}
			if err := putLogo(ctx, s.db, r.org, b, s.now()); err != nil {
				return n, err
			}
			n++
			break
		}
	}
	return n, nil
}

// UpdateOrg saves a company's settings. The signing identity and the logo have
// their own methods. The next number can only be raised.
func (s *Store) UpdateOrg(ctx context.Context, by Actor, o *invoice.Org) error {
	methods, err := json.Marshal(append([]string{}, o.PaymentMethods...))
	if err != nil {
		return err
	}
	digits := "western"
	if o.EasternDigits {
		digits = "eastern"
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE "Organization" SET "name" = ?, "nameAr" = ?, "address" = ?, "addressAr" = ?,
			"email" = ?, "phone" = ?, "website" = ?, "vatId" = ?, "bankDetails" = ?, "prefix" = ?, "nextNumber" = max("nextNumber", ?),
			"defaultCurrency" = ?, "defaultTaxName" = ?, "defaultTaxRate" = ?, "taxInclusive" = ?, "numerals" = ?,
			"defaultTemplate" = ?, "defaultLang" = ?, "hijriDates" = ?, "amountInWords" = ?, "paymentMethods" = ?,
			"lateFeePercent" = ?, "reportCurrency" = ?, "themeAccent" = ? WHERE "id" = ?`,
			o.Name, null(o.NameAr), null(o.Address), null(o.AddressAr), null(o.Email), null(o.Phone), null(o.Website), null(o.VATID),
			null(o.BankDetails), o.Prefix, o.NextNumber, o.DefaultCurrency, null(o.DefaultTaxName), o.DefaultTaxRate, o.TaxInclusive, digits,
			o.DefaultTemplate, o.DefaultLang, o.HijriDates, o.AmountInWords, string(methods), o.LateFeePercent, null(o.ReportCurrency),
			null(o.Accent), o.ID)
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, by, o.ID, "settings.updated", "organization", o.ID, "")
	})
}

// SetSigning stores a company's signing key and certificate, or clears them.
func (s *Store) SetSigning(ctx context.Context, by Actor, orgID, key, cert string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "Organization" SET "signKey" = ?, "signCert" = ? WHERE "id" = ?`, null(key), null(cert), orgID); err != nil {
			return err
		}
		what := "signature.updated"
		if key == "" {
			what = "signature.removed"
		}
		return s.audit(ctx, tx, by, orgID, what, "organization", orgID, "")
	})
}

func (s *Store) insertOrg(ctx context.Context, tx *sql.Tx, name, lang, currency string) (string, error) {
	id := newID()
	_, err := tx.ExecContext(ctx, `INSERT INTO "Organization" ("id", "name", "defaultCurrency", "defaultLang", "paymentMethods", "createdAt")
		VALUES (?, ?, ?, ?, '["Bank transfer","Card","Cash"]', ?)`, id, strings.TrimSpace(name), currency, lang, stamp(s.now()))
	return id, err
}

func (s *Store) insertUser(ctx context.Context, tx *sql.Tx, u *User) error {
	u.ID, u.CreatedAt = newID(), s.now()
	_, err := tx.ExecContext(ctx, `INSERT INTO "User" ("id", "email", "name", "passwordHash", "role", "orgId", "createdAt") VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.Role, null(u.HomeOrg), stamp(u.CreatedAt))
	return err
}

// SignUp creates a user together with their company.
func (s *Store) SignUp(ctx context.Context, name, email, hash, company, lang, currency string) (u User, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := userByEmail(ctx, tx, email); err == nil {
			return EmailTaken
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		org, err := s.insertOrg(ctx, tx, company, lang, currency)
		if err != nil {
			return err
		}
		u = User{Email: strings.TrimSpace(email), Name: strings.TrimSpace(name), PasswordHash: hash, Role: Admin, HomeOrg: org}
		return s.insertUser(ctx, tx, &u)
	})
	return
}

// AddCompany creates another company for an existing user.
func (s *Store) AddCompany(ctx context.Context, by Actor, name, lang, currency string) (id string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) (err error) {
		if id, err = s.insertOrg(ctx, tx, name, lang, currency); err != nil {
			return err
		}
		if err := s.putMember(ctx, tx, by.ID, id, Admin); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, id, "company.created", "organization", id, name)
	})
	return
}

func (s *Store) putMember(ctx context.Context, tx *sql.Tx, userID, orgID, role string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO "Membership" ("id", "userId", "orgId", "role", "createdAt") VALUES (?, ?, ?, ?, ?)
		ON CONFLICT ("userId", "orgId") DO UPDATE SET "role" = excluded."role"`, newID(), userID, orgID, role, stamp(s.now()))
	return err
}

// SetPassword changes a password and signs the user out everywhere.
func (s *Store) SetPassword(ctx context.Context, userID, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE "User" SET "passwordHash" = ?, "sessionVersion" = "sessionVersion" + 1 WHERE "id" = ?`, hash, userID)
	return err
}

// tokenHash is how reset links are stored: the file alone cannot be used to
// take over an account.
func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// NewReset makes a password reset token, valid for an hour.
func (s *Store) NewReset(ctx context.Context, userID string) (string, error) {
	token := rand.Text() + rand.Text()
	now := s.now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO "PasswordReset" ("id", "userId", "token", "createdAt", "expiresAt") VALUES (?, ?, ?, ?, ?)`,
		newID(), userID, tokenHash(token), stamp(now), stamp(now.Add(time.Hour)))
	return token, err
}

const liveReset = ` FROM "PasswordReset" WHERE "token" = ? AND "used" = 0 AND "expiresAt" > ?`

// ResetValid reports whether a reset link still works.
func (s *Store) ResetValid(ctx context.Context, token string) (ok bool, err error) {
	return ok, s.db.QueryRowContext(ctx, `SELECT count(*) > 0`+liveReset, tokenHash(token), stamp(s.now())).Scan(&ok)
}

// UseReset sets a new password with a reset token.
func (s *Store) UseReset(ctx context.Context, token, hash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var user string
		err := tx.QueryRowContext(ctx, `SELECT "userId"`+liveReset, tokenHash(token), stamp(s.now())).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return LinkExpired
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE "PasswordReset" SET "used" = 1 WHERE "userId" = ?`, user); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE "User" SET "passwordHash" = ?, "sessionVersion" = "sessionVersion" + 1 WHERE "id" = ?`, hash, user)
		return err
	})
}

// Member is someone who works in a company.
type Member struct {
	ID, Name, Email, Role string
	Since                 time.Time
}

const memberQuery = `
	SELECT u."id", u."name", u."email", CASE WHEN u."orgId" = ?1 THEN u."role" ELSE m."role" END AS r, COALESCE(m."createdAt", u."createdAt") AS c
	FROM "User" u LEFT JOIN "Membership" m ON m."userId" = u."id" AND m."orgId" = ?1
	WHERE u."orgId" = ?1 OR m."id" IS NOT NULL`

// Members lists a company's people.
func (s *Store) Members(ctx context.Context, orgID string) ([]Member, error) {
	return members(ctx, s.db, orgID)
}

func members(ctx context.Context, q queryer, orgID string) ([]Member, error) {
	rows, err := q.QueryContext(ctx, memberQuery+` ORDER BY c`, orgID)
	return collect(rows, err, func(m *Member) error { return rows.Scan(&m.ID, &m.Name, &m.Email, &m.Role, when{&m.Since}) })
}

// SetRole changes what a member may do.
func (s *Store) SetRole(ctx context.Context, by Actor, orgID, userID, role string) error {
	return s.changeMember(ctx, by, orgID, userID, "member.role", role, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "User" SET "role" = ? WHERE "id" = ? AND "orgId" = ?`, role, userID, orgID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE "Membership" SET "role" = ? WHERE "userId" = ? AND "orgId" = ?`, role, userID, orgID)
		return err
	})
}

// RemoveMember takes away a member's access. Their account remains.
func (s *Store) RemoveMember(ctx context.Context, by Actor, orgID, userID string) error {
	return s.changeMember(ctx, by, orgID, userID, "member.removed", "", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE "User" SET "orgId" = NULL WHERE "id" = ? AND "orgId" = ?`, userID, orgID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM "Membership" WHERE "userId" = ? AND "orgId" = ?`, userID, orgID)
		return err
	})
}

func (s *Store) changeMember(ctx context.Context, by Actor, orgID, userID, action, role string, change func(*sql.Tx) error) error {
	if by.ID == userID {
		return OwnMembership
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		all, err := members(ctx, tx, orgID)
		if err != nil {
			return err
		}
		email, admins := "", 0
		for _, m := range all {
			if m.ID == userID {
				email = m.Email
			} else if m.Role == Admin {
				admins++
			}
		}
		if email == "" {
			return ErrNotFound
		}
		if admins == 0 && role != Admin {
			return LastAdmin
		}
		if err := change(tx); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, action, "user", userID, strings.TrimSpace(email+" "+role))
	})
}

// Invite is an open invitation to join a company.
type Invite struct {
	ID, OrgID, OrgName, OrgNameAr string
	Email, Role, Token            string
	ExpiresAt                     time.Time
}

const inviteQuery = `SELECT i."id", i."orgId", o."name", COALESCE(o."nameAr", ''), i."email", i."role", i."token", i."expiresAt"
	FROM "Invite" i JOIN "Organization" o ON o."id" = i."orgId" WHERE i."accepted" = 0 AND i."expiresAt" > ?`

func (i *Invite) scan(r interface{ Scan(...any) error }) error {
	return r.Scan(&i.ID, &i.OrgID, &i.OrgName, &i.OrgNameAr, &i.Email, &i.Role, &i.Token, when{&i.ExpiresAt})
}

// Invites lists the open invitations of a company.
func (s *Store) Invites(ctx context.Context, orgID string) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, inviteQuery+` AND i."orgId" = ? ORDER BY i."createdAt"`, stamp(s.now()), orgID)
	return collect(rows, err, func(i *Invite) error { return i.scan(rows) })
}

// Invite finds an open invitation by its token.
func (s *Store) Invite(ctx context.Context, token string) (i Invite, err error) {
	return i, one(i.scan(s.db.QueryRowContext(ctx, inviteQuery+` AND i."token" = ?`, stamp(s.now()), token)))
}

// NewInvite invites someone, replacing any earlier invitation, for 7 days.
func (s *Store) NewInvite(ctx context.Context, by Actor, orgID, email, role string) (token string, err error) {
	token = strings.ToLower(rand.Text() + rand.Text())
	email = strings.ToLower(strings.TrimSpace(email))
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM "Invite" WHERE "orgId" = ? AND "email" = ? AND "accepted" = 0`, orgID, email); err != nil {
			return err
		}
		now := s.now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO "Invite" ("id", "orgId", "email", "role", "token", "invitedBy", "createdAt", "expiresAt")
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, newID(), orgID, email, role, token, by.ID, stamp(now), stamp(now.AddDate(0, 0, 7))); err != nil {
			return err
		}
		return s.audit(ctx, tx, by, orgID, "member.invited", "user", "", email+" "+role)
	})
	return
}

// RevokeInvite withdraws an invitation.
func (s *Store) RevokeInvite(ctx context.Context, orgID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM "Invite" WHERE "id" = ? AND "orgId" = ? AND "accepted" = 0`, id, orgID)
	return err
}

// AcceptInvite adds a user to the company that invited them. For a new user,
// pass a User without an ID and it is created. The caller has checked who they
// are: an existing user must have proved it with their password.
func (s *Store) AcceptInvite(ctx context.Context, token string, u *User) (orgID string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var i Invite
		if err := one(i.scan(tx.QueryRowContext(ctx, inviteQuery+` AND i."token" = ?`, stamp(s.now()), token))); errors.Is(err, ErrNotFound) {
			return LinkExpired
		} else if err != nil {
			return err
		}
		orgID = i.OrgID
		if u.ID == "" {
			if _, err := userByEmail(ctx, tx, i.Email); err == nil {
				return EmailTaken
			}
			u.Email, u.Role, u.HomeOrg = i.Email, i.Role, i.OrgID
			if err := s.insertUser(ctx, tx, u); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE "User" SET "orgId" = ?, "role" = ? WHERE "id" = ? AND "orgId" IS NULL`, i.OrgID, i.Role, u.ID); err != nil {
			return err
		}
		if err := s.putMember(ctx, tx, u.ID, i.OrgID, i.Role); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE "Invite" SET "accepted" = 1 WHERE "id" = ?`, i.ID); err != nil {
			return err
		}
		if err := s.notify(ctx, tx, i.OrgID, "invite", u.Name+" joined the team", "انضم "+u.Name+" إلى الفريق", ""); err != nil {
			return err
		}
		return s.audit(ctx, tx, Actor{u.ID, u.Email}, i.OrgID, "member.joined", "user", u.ID, i.Role)
	})
	return
}

// Users counts everyone with an account.
func (s *Store) Users(ctx context.Context) (n int, err error) {
	return n, s.db.QueryRowContext(ctx, `SELECT count(*) FROM "User"`).Scan(&n)
}

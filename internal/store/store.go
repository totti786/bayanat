// Package store keeps everything in one SQLite file. It opens databases made by
// the original Prisma app as they are and continues their migration history.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// The migrations up to here were written by Prisma.
const lastPrisma = "20260917103435_organization_contact_fields"

// ErrNotFound is returned for rows that do not exist or belong to someone else.
var ErrNotFound = errors.New("not found")

// Problem is a rule the request broke. Its text is a key the interface
// translates.
type Problem string

func (p Problem) Error() string { return string(p) }

// Store is the database.
type Store struct {
	db   *sql.DB
	path string
	now  func() time.Time
}

// queryer is either the database or a transaction.
type queryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("fold", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch v := args[0].(type) {
		case string:
			return Fold(v), nil
		case []byte:
			return Fold(string(v)), nil
		}
		return "", nil
	})
}

// Fold reduces text to what matters when searching: case, Arabic vowel marks
// and spelling variants, and the script of digits do not.
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			return 'ا'
		case r == 'ى' || r == 'ئ' || r == 'ی':
			return 'ي'
		case r == 'ة':
			return 'ه'
		case r == 'ؤ':
			return 'و'
		case r == 'ک':
			return 'ك'
		case r == 'ـ' || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Cf, r):
			return -1
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		}
		return unicode.ToLower(r)
	}, s)
}

// Open opens or creates the database at path and brings it up to date.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	s := &Store{db: db, path: path, now: time.Now}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var n int
	return s.db.QueryRowContext(ctx, `SELECT count(*) FROM "_bayanat_migrations"`).Scan(&n)
}

// Backup writes a consistent copy of the database, even while it is in use.
func (s *Store) Backup(ctx context.Context, to string) error {
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("%s already exists", to)
	}
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", to)
	return err
}

func (s *Store) migrate(ctx context.Context) error {
	c, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()

	has := func(kind, name string) (ok bool, err error) {
		err = c.QueryRowContext(ctx, "SELECT count(*) > 0 FROM sqlite_master WHERE type = ? AND name = ?", kind, name).Scan(&ok)
		return
	}
	existing, err := has("table", "Organization")
	if err != nil {
		return err
	}
	ours, err := has("table", "_bayanat_migrations")
	if err != nil {
		return err
	}
	if !ours {
		if _, err := c.ExecContext(ctx, `CREATE TABLE "_bayanat_migrations" ("name" TEXT NOT NULL PRIMARY KEY, "appliedAt" DATETIME NOT NULL)`); err != nil {
			return err
		}
	}
	if existing && !ours {
		if err := s.adopt(ctx, c); err != nil {
			return err
		}
	}

	done := map[string]bool{}
	rows, err := c.QueryContext(ctx, `SELECT "name" FROM "_bayanat_migrations"`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		done[n] = true
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations") // sorted by name, so by date
	if err != nil {
		return err
	}
	var pending []string
	for _, f := range files {
		if n := strings.TrimSuffix(f.Name(), ".sql"); !done[n] {
			pending = append(pending, n)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if existing {
		to := fmt.Sprintf("%s.before-%s.bak", s.path, s.now().UTC().Format("20060102-150405"))
		if _, err := c.ExecContext(ctx, "VACUUM INTO ?", to); err != nil {
			return fmt.Errorf("backing up before migrating: %w", err)
		}
		slog.Info("backed up the database before updating it", "to", to)
	}

	// Rebuilding a table needs foreign keys off, which only works outside a
	// transaction.
	if _, err := c.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer c.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	for _, n := range pending {
		b, err := migrations.ReadFile("migrations/" + n + ".sql")
		if err != nil {
			return err
		}
		tx, err := c.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(b)); err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO "_bayanat_migrations" VALUES (?, ?)`, n, stamp(s.now()))
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", n, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if existing {
			slog.Info("applied migration", "name", n)
		}
	}
	return nil
}

// adopt takes over the migration history of a database made by Prisma.
func (s *Store) adopt(ctx context.Context, c *sql.Conn) error {
	var managed bool
	if err := c.QueryRowContext(ctx, `SELECT count(*) > 0 FROM sqlite_master WHERE name = '_prisma_migrations'`).Scan(&managed); err != nil {
		return err
	}
	if managed {
		_, err := c.ExecContext(ctx, `INSERT OR IGNORE INTO "_bayanat_migrations"
			SELECT migration_name, ? FROM _prisma_migrations WHERE finished_at IS NOT NULL AND rolled_back_at IS NULL`, stamp(s.now()))
		return err
	}
	// Made with "prisma db push": usable only if the schema is the final one.
	var current bool
	if err := c.QueryRowContext(ctx, `SELECT count(*) > 0 FROM pragma_table_info('Organization') WHERE name = 'website'`).Scan(&current); err != nil {
		return err
	}
	if !current {
		return errors.New("this database has no migration history; run the original app's \"prisma migrate deploy\" on it first")
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, f := range files {
		if n := strings.TrimSuffix(f.Name(), ".sql"); n <= lastPrisma {
			if _, err := c.ExecContext(ctx, `INSERT INTO "_bayanat_migrations" VALUES (?, ?)`, n, stamp(s.now())); err != nil {
				return err
			}
		}
	}
	return nil
}

// tx runs f in a write transaction.
func (s *Store) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Setting reads a stored value, empty when unset.
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT "value" FROM "Setting" WHERE "key" = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting stores a value.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO "Setting" VALUES (?, ?) ON CONFLICT ("key") DO UPDATE SET "value" = excluded."value"`, key, value)
	return err
}

// Secret returns a random secret that is made once and then kept.
func (s *Store) Secret(ctx context.Context, key string) (string, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO "Setting" VALUES (?, ?)`, "secret:"+key, rand.Text()+rand.Text()); err != nil {
		return "", err
	}
	return s.Setting(ctx, "secret:"+key)
}

// stamp writes an instant the way Prisma does, so both apps can read it.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000") + "+00:00" }

func stampPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return stamp(*t)
}

// when scans any of the date formats found in the file.
type when struct{ t *time.Time }

func (w when) Scan(v any) error {
	switch v := v.(type) {
	case nil:
		*w.t = time.Time{}
	case time.Time:
		*w.t = v.UTC()
	case int64:
		*w.t = time.UnixMilli(v).UTC()
	case []byte:
		return w.Scan(string(v))
	case string:
		for _, f := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02 15:04:05.999999999-07:00", time.DateOnly} {
			if t, err := time.Parse(f, v); err == nil {
				*w.t = t.UTC()
				return nil
			}
		}
		if ms, err := strconv.ParseInt(v, 10, 64); err == nil {
			*w.t = time.UnixMilli(ms).UTC()
			return nil
		}
		return fmt.Errorf("unreadable date %q", v)
	default:
		return fmt.Errorf("unreadable date %v", v)
	}
	return nil
}

// whenPtr scans a date that may be missing.
type whenPtr struct{ t **time.Time }

func (w whenPtr) Scan(v any) error {
	if v == nil {
		*w.t = nil
		return nil
	}
	t := new(time.Time)
	*w.t = t
	return when{t}.Scan(v)
}

// null stores empty text as NULL.
func null(s string) any {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return s
}

func newID() string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 16)
	rand.Read(b)
	for i := range b {
		b[i] = digits[int(b[i])%36]
	}
	return "c" + strconv.FormatInt(time.Now().UnixMilli(), 36) + string(b)
}

// one turns "no rows" into ErrNotFound.
func one(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func collect[T any](rows *sql.Rows, err error, scan func(*T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var v T
		if err := scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Dump runs a query and returns its rows as they are, for tests in other
// packages.
func (s *Store) Dump(ctx context.Context, query string, args ...any) ([][]any, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out [][]any
	for rows.Next() {
		v, p := make([]any, len(cols)), make([]any, len(cols))
		for i := range v {
			p[i] = &v[i]
		}
		if err := rows.Scan(p...); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

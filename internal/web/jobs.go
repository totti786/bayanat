package web

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/totti786/bayanat/internal/sentry"
)

func (s *Server) log(source string, err error) {
	slog.Error("background work failed", "source", source, "error", err)
	sentry.Report(s.cfg.SentryDSN, source, err, nil)
}

func health(c *req) error {
	ctx, cancel := context.WithTimeout(c.ctx, 3*time.Second)
	defer cancel()
	status, code, db := "ok", 200, "ok"
	if err := c.s.db.Ping(ctx); err != nil {
		status, code, db = "degraded", 503, "error"
	}
	return c.json(code, map[string]any{"status": status, "db": db, "uptimeSec": int(time.Since(c.s.started).Seconds()), "version": Version})
}

// cron lets an outside scheduler ask for recurring invoices, as with the
// original app. It is not needed: Run does the same every few minutes.
func cron(c *req) error {
	key := c.r.URL.Query().Get("key")
	if subtle.ConstantTimeCompare([]byte(key), []byte(c.s.cronKey)) != 1 {
		return errStatus(401)
	}
	n, err := c.s.db.RunDue(c.ctx)
	if err != nil {
		return err
	}
	return c.json(200, map[string]int{"generated": n})
}

// Run does the regular work until ctx ends: recurring invoices every ten
// minutes and a backup every day.
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if n, err := s.db.RunDue(ctx); err != nil && ctx.Err() == nil {
			s.log("recurring", err)
		} else if n > 0 {
			slog.Info("created recurring invoices", "count", n)
		}
		if err := s.backup(ctx); err != nil && ctx.Err() == nil {
			s.log("backup", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// backup keeps one copy of the database per day beside it.
func (s *Server) backup(ctx context.Context) error {
	if s.cfg.Backups == 0 {
		return nil
	}
	dir := filepath.Join(s.cfg.DataDir(), "backups")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	name := filepath.Join(dir, "bayanat-"+time.Now().Format(time.DateOnly)+".db")
	if _, err := os.Stat(name); err == nil {
		return nil
	}
	if err := s.db.Backup(ctx, name); err != nil {
		os.Remove(name)
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "bayanat-????-??-??.db"))
	if err != nil {
		return err
	}
	slices.Sort(old)
	for ; len(old) > s.cfg.Backups; old = old[1:] {
		os.Remove(old[0])
	}
	slog.Info("backed up the database", "to", name)
	return nil
}

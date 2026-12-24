// Command bayanat is an invoicing app for Arabic and English, in one file.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the container image has no time zones of its own

	"github.com/totti786/bayanat/internal/config"
	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/store"
	"github.com/totti786/bayanat/internal/web"
)

const usage = `Bayanat, invoicing in Arabic and English

  bayanat                        start the server
  bayanat backup [FILE]          copy the database while it is in use
  bayanat reset-password EMAIL   set a new random password and print it
  bayanat seed                   fill an empty database with a demo company
  bayanat healthcheck            ask the running server whether it is well
  bayanat version

Settings come from the environment or a .env file; see .env.example.`

func main() {
	level := slog.LevelInfo
	if os.Getenv("LOG") == "debug" {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bayanat:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg := config.Load()
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	switch command {
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	case "version", "-v", "--version":
		fmt.Println("bayanat", version())
		return nil
	case "healthcheck":
		return healthcheck(cfg)
	case "serve", "backup", "reset-password", "seed":
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}

	if as := os.Getenv("RUN_AS"); as != "" {
		if err := stepDown(as, cfg.DataDir()); err != nil {
			return err
		}
	}
	db, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("open %s: %w", cfg.Database, err)
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch command {
	case "backup":
		to := filepath.Join(cfg.DataDir(), "backups", "manual-"+time.Now().Format("20060102-150405")+".db")
		if len(args) > 0 {
			to = args[0]
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return err
		}
		if err := db.Backup(ctx, to); err != nil {
			return err
		}
		fmt.Println(to)
		return nil
	case "reset-password":
		if len(args) != 1 {
			return errors.New("say whose password: bayanat reset-password EMAIL")
		}
		return resetPassword(ctx, db, args[0])
	case "seed":
		return seed(ctx, db)
	}
	return serve(ctx, cfg, db)
}

func version() string {
	if web.Version != "dev" {
		return web.Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				return s.Value[:min(len(s.Value), 12)]
			}
		}
	}
	return web.Version
}

func serve(ctx context.Context, cfg config.Config, db *store.Store) error {
	web.Version = version()
	// The original app kept logos beside its code. They now live in the database.
	n, err := db.ImportLogos(ctx, []string{filepath.Join(cfg.DataDir(), "logos"), "public/logos"}, func(b []byte) ([]byte, error) {
		if b, ok := doc.NormalizeLogo(b); ok {
			return b, nil
		}
		return nil, errors.New("not an image that can be used")
	})
	if err != nil {
		slog.Warn("some logos could not be moved into the database", "error", err)
	}
	if n > 0 {
		slog.Info("moved logos into the database", "count", n)
	}

	app, err := web.New(cfg, db)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	jobs := make(chan struct{})
	go func() {
		defer close(jobs)
		app.Run(ctx)
	}()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(l) }()
	slog.Info("listening", "address", "http://localhost:"+cfg.Port, "database", cfg.Database, "version", web.Version)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("stopping")
	end, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(end)
	<-jobs
	return err
}

func healthcheck(cfg config.Config) error {
	c := http.Client{Timeout: 5 * time.Second}
	r, err := c.Get("http://127.0.0.1:" + cfg.Port + "/api/health")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New(r.Status)
	}
	return nil
}

func resetPassword(ctx context.Context, db *store.Store, email string) error {
	u, err := db.UserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("nobody signs in with %s", email)
	} else if err != nil {
		return err
	}
	password := strings.ToLower(rand.Text()[:16])
	hash, err := web.HashPassword(password)
	if err != nil {
		return err
	}
	if err := db.SetPassword(ctx, u.ID, hash); err != nil {
		return err
	}
	fmt.Printf("New password for %s: %s\nIt works now, and every device has been signed out. Change it after signing in.\n", u.Email, password)
	return nil
}

// stepDown gives the data to an unprivileged user and becomes that user. The
// container starts as root only because volumes made by the original app belong
// to root.
func stepDown(as, dir string) error {
	if os.Getuid() != 0 {
		return nil
	}
	var uid, gid int
	if _, err := fmt.Sscanf(as, "%d:%d", &uid, &gid); err != nil || uid <= 0 || gid <= 0 {
		return fmt.Errorf("RUN_AS must look like 65532:65532, not %q", as)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if s, ok := i.Sys().(*syscall.Stat_t); ok && int(s.Uid) == uid && int(s.Gid) == gid {
			return nil
		}
		return os.Lchown(p, uid, gid)
	})
	if err != nil {
		return fmt.Errorf("give %s to user %d: %w", dir, uid, err)
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

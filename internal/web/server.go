// Package web is the browser interface: server-rendered pages, with HTMX for
// the parts that update in place.
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/totti786/bayanat/internal/config"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/mail"
	"github.com/totti786/bayanat/internal/rates"
	"github.com/totti786/bayanat/internal/sentry"
	"github.com/totti786/bayanat/internal/store"
)

//go:embed static templates
var files embed.FS

// Version is set at build time.
var Version = "dev"

// Server serves the app.
type Server struct {
	cfg     config.Config
	db      *store.Store
	rates   *rates.Source
	secret  []byte
	cronKey string
	mux     *http.ServeMux
	views   map[string]map[format.Locale]*template.Template
	assets  map[string]asset
	limits  limiter
	started time.Time
	send    func(context.Context, mail.Message) error // nil when email is not set up
}

type asset struct {
	data, gz []byte
	kind     string
	hash     string
}

// New prepares a server. Missing secrets are made up and kept in the database.
func New(cfg config.Config, db *store.Store) (*Server, error) {
	ctx := context.Background()
	s := &Server{cfg: cfg, db: db, rates: &rates.Source{Cache: db}, mux: http.NewServeMux(), started: time.Now()}
	var err error
	secret := cfg.Secret
	if secret == "" {
		if secret, err = db.Secret(ctx, "session"); err != nil {
			return nil, err
		}
	}
	s.secret = []byte(secret)
	if s.cronKey = cfg.CronKey; s.cronKey == "" {
		if s.cronKey, err = db.Secret(ctx, "cron"); err != nil {
			return nil, err
		}
	}
	if cfg.SMTP.Host != "" {
		s.send = func(ctx context.Context, m mail.Message) error { return mail.Send(ctx, cfg.SMTP, m) }
	}
	if err := s.loadAssets(); err != nil {
		return nil, err
	}
	if err := s.loadViews(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

// Access levels for routes, from open to restricted.
type access int

const (
	public   access = iota // anyone
	signedIn               // a user, with or without a company
	viewer                 // may look
	writer                 // may create and change documents
	admin                  // may change settings and people
)

// req is one request together with who is making it.
type req struct {
	s   *Server
	w   http.ResponseWriter
	r   *http.Request
	ctx context.Context

	User      *store.User
	Companies []store.Company
	Role      string
	Org       *invoice.Org
	Loc       format.Locale
	Path      string
	Unread    int
	Flash     *flash
	status    int
}

type handler func(*req) error

// errStatus is an error with a page of its own.
type errStatus int

func (e errStatus) Error() string { return http.StatusText(int(e)) }

const maxBody = 1 << 20

func (s *Server) handle(pattern string, need access, h handler) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		c := &req{s: s, w: w, r: r, ctx: r.Context(), Path: r.URL.Path}
		most := int64(maxBody)
		switch r.URL.Path {
		case "/verify", "/api/verify":
			most += maxVerify
		case "/settings/logo":
			most += maxLogo
		}
		r.Body = http.MaxBytesReader(w, r.Body, most)
		c.identify()
		if err := c.admit(need); err != nil {
			c.fail(err)
			return
		}
		if err := h(c); err != nil {
			c.fail(err)
		}
	})
}

// admit checks that the request may go ahead.
func (c *req) admit(need access) error {
	switch {
	case need == public:
		return nil
	case c.User == nil:
		if c.r.Method == http.MethodGet && !strings.HasPrefix(c.Path, "/api/") {
			to := "/login"
			if c.Path != "/" {
				to += "?next=" + url.QueryEscape(c.r.URL.RequestURI())
			}
			c.redirect(to)
			return errHandled
		}
		return errStatus(http.StatusUnauthorized)
	case need == signedIn:
		return nil
	case c.Org == nil:
		c.redirect("/companies/new")
		return errHandled
	case need == writer && !c.CanWrite(), need == admin && !c.IsAdmin():
		return errStatus(http.StatusForbidden)
	}
	return nil
}

// errHandled means a response has already been written.
var errHandled = errors.New("handled")

// CanWrite reports whether the user may create and change documents.
func (c *req) CanWrite() bool { return c.Role == store.Admin || c.Role == store.Accountant }

// IsAdmin reports whether the user may change settings and people.
func (c *req) IsAdmin() bool { return c.Role == store.Admin }

// Dir is the direction the page reads in.
func (c *req) Dir() string {
	if c.Loc.Lang == format.AR {
		return "rtl"
	}
	return "ltr"
}

// Lang is the language of the interface.
func (c *req) Lang() string {
	if c.Loc.Lang == format.AR {
		return "ar"
	}
	return "en"
}

func (c *req) t(key string, args ...any) string { return translate(c.Loc.Lang, key, args...) }

func (c *req) redirect(to string) {
	if c.r.Header.Get("HX-Request") != "" {
		c.w.Header().Set("HX-Redirect", to)
		c.w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(c.w, c.r, to, http.StatusSeeOther)
}

// done finishes an action: it reports what happened on the next page. A rule
// that was broken is reported the same way.
func (c *req) done(err error, to, message string) error {
	var p store.Problem
	switch {
	case errors.As(err, &p):
		c.setFlash(problems[p], true)
	case err != nil:
		return err
	default:
		c.setFlash(message, false)
	}
	c.redirect(to)
	return nil
}

func (c *req) fail(err error) {
	// Nobody is listening any more once the browser has moved on.
	if err == errHandled || c.ctx.Err() != nil || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET) {
		return
	}
	var p store.Problem
	if errors.As(err, &p) {
		c.setFlash(problems[p], true)
		c.redirect(c.referer("/"))
		return
	}
	status := http.StatusInternalServerError
	var es errStatus
	var big *http.MaxBytesError
	switch {
	case errors.As(err, &es):
		status = int(es)
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	case errors.As(err, &big):
		status = http.StatusRequestEntityTooLarge
	default:
		slog.Error("request failed", "method", c.r.Method, "path", c.Path, "error", err)
		sentry.Report(c.s.cfg.SentryDSN, "web", err, map[string]string{"route": c.r.Pattern})
	}
	c.status = status
	if strings.HasPrefix(c.Path, "/api/") {
		c.json(status, map[string]string{"error": http.StatusText(status)})
		return
	}
	if err := c.render("error", map[string]any{"Status": status}); err != nil {
		http.Error(c.w, http.StatusText(status), status)
	}
}

// referer is the page the request came from, if it is one of ours.
func (c *req) referer(fallback string) string {
	if u, err := url.Parse(c.r.Referer()); err == nil && u.Host == c.r.Host && u.Path != c.Path {
		return safePath(u.RequestURI(), fallback)
	}
	return fallback
}

// safePath accepts only paths within the app.
func safePath(p, fallback string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return fallback
	}
	return p
}

// origin is the public address of the app.
func (c *req) origin() string {
	if c.s.cfg.Origin != "" {
		return c.s.cfg.Origin
	}
	scheme := "http"
	if c.secure() {
		scheme = "https"
	}
	return scheme + "://" + c.r.Host
}

func (c *req) secure() bool {
	return c.r.TLS != nil || c.r.Header.Get("X-Forwarded-Proto") == "https" || strings.HasPrefix(c.s.cfg.Origin, "https://")
}

// ip is the client's address. Only the entries added by our own proxies can be
// trusted, and those are the last ones.
func (c *req) ip() string {
	if n := c.s.cfg.ProxyHops; n > 0 {
		if l := strings.Split(strings.Join(c.r.Header.Values("X-Forwarded-For"), ","), ","); len(l) >= n {
			if ip := net.ParseIP(strings.TrimSpace(l[len(l)-n])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(c.r.RemoteAddr)
	if err != nil {
		return c.r.RemoteAddr
	}
	return host
}

// Handler is the whole app with its protections around it.
func (s *Server) Handler() http.Handler {
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "This form was sent from another site.", http.StatusForbidden)
	}))
	return s.guard(compress(csrf.Handler(s.mux)))
}

const csp = "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		}
		rec := &recorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				err := fmt.Errorf("panic: %v", v)
				slog.Error("panic", "path", r.URL.Path, "error", v, "stack", string(debug.Stack()))
				sentry.Report(s.cfg.SentryDSN, "web", err, map[string]string{"route": r.Pattern})
				if rec.status == 0 {
					http.Error(rec, "Something went wrong.", http.StatusInternalServerError)
				}
			}
			if !strings.HasPrefix(r.URL.Path, "/static/") && r.URL.Path != "/api/health" {
				// The route, not the path: share links are secrets.
				slog.Debug("request", "route", r.Pattern, "status", rec.status, "ms", time.Since(start).Milliseconds())
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) loadAssets() error {
	s.assets = map[string]asset{}
	static, err := fs.Sub(files, "static")
	if err != nil {
		return err
	}
	kinds := map[string]string{".webmanifest": "application/manifest+json", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".woff2": "font/woff2", ".svg": "image/svg+xml", ".png": "image/png", ".txt": "text/plain; charset=utf-8"}
	load := func(name string, b []byte) {
		h := sha256.Sum256(b)
		a := asset{data: b, kind: kinds[path.Ext(name)], hash: hex.EncodeToString(h[:6])}
		if path.Ext(name) != ".woff2" && path.Ext(name) != ".png" {
			a.gz = gzipped(b)
		}
		s.assets[name] = a
	}
	// Stylesheets last: they refer to fonts by their hashed address.
	var css []string
	err = fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if path.Ext(p) == ".css" {
			css = append(css, p)
			return nil
		}
		b, err := fs.ReadFile(static, p)
		load(p, b)
		return err
	})
	if err != nil {
		return err
	}
	for _, p := range css {
		b, err := fs.ReadFile(static, p)
		if err != nil {
			return err
		}
		for name := range s.assets {
			b = bytes.ReplaceAll(b, []byte("url("+name+")"), []byte("url("+s.asset(name)+")"))
		}
		load(p, b)
	}
	s.mux.HandleFunc("GET /static/{path...}", func(w http.ResponseWriter, r *http.Request) {
		a, ok := s.assets[r.PathValue("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", a.kind)
		if r.URL.Query().Get("v") == a.hash {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "public, max-age=300")
		}
		b := a.data
		if a.gz != nil {
			h.Set("Vary", "Accept-Encoding")
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				h.Set("Content-Encoding", "gzip")
				b = a.gz
			}
		}
		w.Write(b)
	})
	return nil
}

// asset is the address of a static file, which changes with its contents.
func (s *Server) asset(name string) string { return "/static/" + name + "?v=" + s.assets[name].hash }

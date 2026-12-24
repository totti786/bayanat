package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/store"
)

// The original app's names and formats, so sessions and shared links survive.
const (
	sessionCookie = "session"
	companyCookie = "activeOrg"
	langCookie    = "ui-lang"
	flashCookie   = "flash"

	sessionLife = 7 * 24 * time.Hour
	shareLife   = 90 * 24 * time.Hour
	shareScope  = "invoice-share"
)

type claims struct {
	Subject string `json:"sub"`
	Version *int64 `json:"v,omitempty"`
	Scope   string `json:"scope,omitempty"`
	Issued  int64  `json:"iat"`
	Expires int64  `json:"exp"`
}

var b64 = base64.RawURLEncoding

func (s *Server) mac(data string) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// token makes a signed JSON Web Token.
func (s *Server) token(c claims, life time.Duration) string {
	now := time.Now()
	c.Issued, c.Expires = now.Unix(), now.Add(life).Unix()
	body, _ := json.Marshal(c)
	data := b64.EncodeToString([]byte(`{"alg":"HS256"}`)) + "." + b64.EncodeToString(body)
	return data + "." + b64.EncodeToString(s.mac(data))
}

// verify checks a token and returns what it says.
func (s *Server) verify(token string) (c claims, ok bool) {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return c, false
	}
	head, body, found := strings.Cut(token[:i], ".")
	sig, err := b64.DecodeString(token[i+1:])
	if !found || err != nil || !hmac.Equal(sig, s.mac(token[:i])) {
		return c, false
	}
	var h struct {
		Alg string `json:"alg"`
	}
	hb, err1 := b64.DecodeString(head)
	bb, err2 := b64.DecodeString(body)
	if err1 != nil || err2 != nil || json.Unmarshal(hb, &h) != nil || h.Alg != "HS256" || json.Unmarshal(bb, &c) != nil {
		return c, false
	}
	return c, c.Subject != "" && time.Now().Unix() < c.Expires
}

func (c *req) cookie(name string) string {
	if k, err := c.r.Cookie(name); err == nil {
		return k.Value
	}
	return ""
}

func (c *req) setCookie(name, value string, life time.Duration) {
	k := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.secure(), MaxAge: int(life / time.Second)}
	if life <= 0 {
		k.MaxAge = -1
	}
	http.SetCookie(c.w, k)
}

// identify works out who is asking, for which company and in what language.
func (c *req) identify() {
	c.Loc = format.Locale{Lang: format.EN}
	switch l := c.cookie(langCookie); {
	case l == "ar", l == "" && prefersArabic(c.r.Header.Get("Accept-Language")):
		c.Loc.Lang = format.AR
	}
	if f := c.cookie(flashCookie); f != "" && c.r.Method == http.MethodGet && c.r.Header.Get("HX-Request") == "" && !strings.HasPrefix(c.Path, "/api/") {
		c.readFlash(f)
	}
	t, ok := c.s.verify(c.cookie(sessionCookie))
	if !ok || t.Scope != "" {
		return
	}
	u, err := c.s.db.User(c.ctx, t.Subject)
	if err != nil || t.Version != nil && *t.Version != u.SessionVersion {
		return
	}
	c.User = &u
	if c.Companies, err = c.s.db.Companies(c.ctx, u.ID); err != nil || len(c.Companies) == 0 {
		return
	}
	at := c.Companies[0]
	for _, o := range c.Companies {
		if o.ID == c.cookie(companyCookie) {
			at = o
		}
	}
	if c.Org, err = c.s.db.Org(c.ctx, at.ID); err != nil {
		c.Org = nil
		return
	}
	c.Role = at.Role
	c.Loc.Eastern = c.Org.EasternDigits
}

func prefersArabic(accept string) bool {
	first, _, _ := strings.Cut(accept, ",")
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(first)), "ar")
}

func (c *req) by() store.Actor {
	if c.User == nil {
		return store.Actor{}
	}
	return store.Actor{ID: c.User.ID, Email: c.User.Email}
}

func (c *req) signIn(u store.User) {
	c.setCookie(sessionCookie, c.s.token(claims{Subject: u.ID, Version: &u.SessionVersion}, sessionLife), sessionLife)
}

// flash is a message carried to the next page.
type flash struct {
	Text string
	Bad  bool
}

// setFlash keeps a message for the next page. Only the key travels, so the
// cookie cannot put words in the app's mouth.
func (c *req) setFlash(key string, bad bool) {
	if key == "" {
		return
	}
	v := "ok:"
	if bad {
		v = "no:"
	}
	c.setCookie(flashCookie, url.QueryEscape(v+key), time.Minute)
}

func (c *req) readFlash(v string) {
	c.setCookie(flashCookie, "", 0)
	v, err := url.QueryUnescape(v)
	kind, key, ok := strings.Cut(v, ":")
	if _, known := arabic[key]; err == nil && ok && known {
		c.Flash = &flash{Text: c.t(key), Bad: kind == "no"}
	}
}

// ---- passwords ----

const minPassword = 8

// cost is how hard passwords are to guess from their hashes.
var cost = bcrypt.DefaultCost

// Hash for people who do not exist, so that looking them up takes as long.
var nobody, _ = bcrypt.GenerateFromPassword([]byte("nobody"), cost)

// HashPassword prepares a password for storage.
func HashPassword(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword(clip(p), cost)
	return string(b), err
}

func checkPassword(hash, p string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), clip(p)) == nil
}

// clip applies bcrypt's 72 byte limit, as the original app's library did.
func clip(p string) []byte { return []byte(p[:min(len(p), 72)]) }

// ---- rate limits ----

// limiter counts recent attempts in memory.
type limiter struct {
	mu   sync.Mutex
	seen map[string][]time.Time
}

// allow records an attempt and reports whether it is within the limit, or how
// long to wait.
func (l *limiter) allow(key string, most int, window time.Duration) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.seen == nil {
		l.seen = map[string][]time.Time{}
	}
	if len(l.seen) > 10000 {
		for k, v := range l.seen {
			if now.Sub(v[len(v)-1]) > time.Hour {
				delete(l.seen, k)
			}
		}
	}
	recent := l.seen[key][:0]
	for _, t := range l.seen[key] {
		if now.Sub(t) < window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= most {
		l.seen[key] = recent
		return false, window - now.Sub(recent[0])
	}
	l.seen[key] = append(recent, now)
	return true, 0
}

func (l *limiter) forget(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}

// limit refuses a request that comes too often.
func (c *req) limit(key string, most int, window time.Duration) (string, bool) {
	ok, wait := c.s.limits.allow(key, most, window)
	if ok {
		return "", true
	}
	return c.t("Too many attempts. Try again in %s.", c.count(int(wait/time.Minute)+1, "minute")), false
}

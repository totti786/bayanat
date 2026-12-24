package web

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/mail"
	"github.com/totti786/bayanat/internal/store"
)

const quarter = 15 * time.Minute

func page(name string) handler { return func(c *req) error { return c.renderBare(name, nil) } }

func setLang(c *req) error {
	l := c.r.PathValue("lang")
	if l != "ar" && l != "en" {
		return errStatus(404)
	}
	c.setCookie(langCookie, l, 365*24*time.Hour)
	c.redirect(c.referer("/"))
	return nil
}

func (c *req) next() string { return safePath(c.r.FormValue("next"), "/") }

func loginPage(c *req) error {
	if c.User != nil {
		c.redirect(c.next())
		return nil
	}
	return c.renderBare("login", map[string]any{"Next": c.next(), "Signups": c.s.signups(c.ctx), "Email": ""})
}

func login(c *req) error {
	f := c.form()
	email, password := strings.TrimSpace(c.r.FormValue("email")), c.r.FormValue("password")
	again := func(status int, field, message string) error {
		f.Err[field] = message
		c.status = status
		return c.renderBare("login", map[string]any{"Next": c.next(), "Signups": c.s.signups(c.ctx), "Email": email, "Err": f.Err})
	}
	ip, who := c.ip(), strings.ToLower(email)
	for _, l := range []struct {
		key  string
		most int
	}{{"login:" + ip + ":" + who, 8}, {"login:" + ip, 32}, {"login::" + who, 100}} {
		if message, ok := c.limit(l.key, l.most, quarter); !ok {
			return again(429, "form", message)
		}
	}
	u, err := c.s.db.UserByEmail(c.ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	hash := u.PasswordHash
	if err != nil {
		hash = string(nobody)
	}
	if !checkPassword(hash, password) || err != nil {
		return again(422, "form", c.t("The email or password is not right"))
	}
	c.s.limits.forget("login:" + ip + ":" + who)
	c.signIn(u)
	c.redirect(c.next())
	return nil
}

func logout(c *req) error {
	c.setCookie(sessionCookie, "", 0)
	c.redirect("/login")
	return nil
}

// signups reports whether strangers can create an account. The first person
// always can.
func (s *Server) signups(ctx context.Context) bool {
	if s.cfg.Signups {
		return true
	}
	n, err := s.db.Users(ctx)
	return err == nil && n == 0
}

func signupPage(c *req) error {
	if c.User != nil {
		c.redirect("/")
		return nil
	}
	if !c.s.signups(c.ctx) {
		return errStatus(404)
	}
	return c.renderBare("signup", map[string]any{"V": map[string]string{"currency": "SAR"}, "Currencies": currencies})
}

func signup(c *req) error {
	if !c.s.signups(c.ctx) {
		return errStatus(403)
	}
	f := c.form()
	name := f.required("name", "Enter your name")
	email := f.email("email", true)
	company := f.required("company", "Enter your company's name")
	currency := f.currency("currency", "SAR")
	password := f.password("password")
	if f.ok() {
		if message, ok := c.limit("signup:"+c.ip(), 8, quarter); !ok {
			f.Err["form"] = message
		}
	}
	if f.ok() {
		hash, err := HashPassword(password)
		if err != nil {
			return err
		}
		u, err := c.s.db.SignUp(c.ctx, name, email, hash, company, c.Lang(), currency)
		if errors.Is(err, store.EmailTaken) {
			f.bad("email", string(problems[store.EmailTaken]))
		} else if err != nil {
			return err
		} else {
			c.signIn(u)
			c.redirect("/")
			return nil
		}
	}
	c.status = 422
	return c.renderBare("signup", map[string]any{"Err": f.Err, "Currencies": currencies,
		"V": map[string]string{"name": name, "email": email, "company": company, "currency": currency}})
}

func forgotPage(c *req) error { return c.renderBare("forgot", map[string]any{}) }

func forgot(c *req) error {
	f := c.form()
	email := f.email("email", true)
	if f.ok() {
		if message, ok := c.limit("reset:"+c.ip(), 5, time.Hour); !ok {
			f.Err["form"] = message
		}
	}
	if !f.ok() {
		c.status = 422
		return c.renderBare("forgot", map[string]any{"Err": f.Err, "Email": email})
	}
	u, err := c.s.db.UserByEmail(c.ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err == nil {
		// Off to the side, so the answer takes as long for unknown addresses.
		loc := c.Loc
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := c.s.sendReset(ctx, u, loc.Lang); err != nil {
				slog.Error("could not send a password reset", "error", err)
			}
		}()
	}
	// The same answer either way, and never the link itself: whoever asked has
	// not shown that the account is theirs.
	return c.renderBare("forgot", map[string]any{"Sent": true, "Email": email, "Mail": c.s.send != nil && c.s.cfg.Origin != ""})
}

func (s *Server) sendReset(ctx context.Context, u store.User, l format.Lang) error {
	if s.send == nil || s.cfg.Origin == "" {
		slog.Warn("a password reset was requested but email is not set up; run \"bayanat reset-password EMAIL\" on the server", "user", u.ID)
		return nil
	}
	token, err := s.db.NewReset(ctx, u.ID)
	if err != nil {
		return err
	}
	t := func(k string, a ...any) string { return translate(l, k, a...) }
	return s.send(ctx, letter(l, mail.Message{To: u.Email, Subject: t("Reset your Bayanat password")},
		[]string{t("Someone asked to reset the password of your Bayanat account."), t("The link works for one hour. If it was not you, ignore this email and nothing changes.")},
		t("Choose a new password"), s.cfg.Origin+"/reset-password?token="+token))
}

// letter lays out a short email with one link.
func letter(l format.Lang, m mail.Message, paragraphs []string, link, href string) mail.Message {
	dir, font := "ltr", "Helvetica,Arial,sans-serif"
	if l == format.AR {
		dir, font = "rtl", "Tahoma,Arial,sans-serif"
	}
	m.Text = strings.Join(paragraphs, "\n\n") + "\n\n" + link + "\n" + href + "\n"
	var b strings.Builder
	fmt.Fprintf(&b, `<div dir="%s" style="font:16px/1.6 %s;color:#14201f;max-width:34em;margin:0 auto;padding:24px 16px">`, dir, font)
	for i, p := range paragraphs {
		if i == len(paragraphs)-1 {
			fmt.Fprintf(&b, `<p style="margin:24px 0"><a href="%s" style="background:#1d3836;color:#fff;text-decoration:none;padding:11px 20px;border-radius:6px;display:inline-block">%s</a></p>`, html.EscapeString(href), html.EscapeString(link))
		}
		fmt.Fprintf(&b, `<p style="margin:0 0 14px">%s</p>`, strings.ReplaceAll(html.EscapeString(p), "\n", "<br>"))
	}
	m.HTML = b.String() + "</div>"
	return m
}

func resetPage(c *req) error {
	token := c.r.URL.Query().Get("token")
	ok, err := c.s.db.ResetValid(c.ctx, token)
	if err != nil {
		return err
	}
	return c.renderBare("reset", map[string]any{"Token": token, "Valid": ok})
}

func reset(c *req) error {
	f := c.form()
	token, password := c.r.FormValue("token"), f.password("password")
	if f.ok() {
		hash, err := HashPassword(password)
		if err != nil {
			return err
		}
		err = c.s.db.UseReset(c.ctx, token, hash)
		if err == nil {
			return c.done(nil, "/login", "Password changed. Sign in with the new one.")
		}
		if !errors.Is(err, store.LinkExpired) {
			return err
		}
		c.status = 422
		return c.renderBare("reset", map[string]any{"Valid": false})
	}
	c.status = 422
	return c.renderBare("reset", map[string]any{"Token": token, "Valid": true, "Err": f.Err})
}

// known reports whether an invitation is for someone who already has an account.
func (c *req) known(i store.Invite) (*store.User, error) {
	u, err := c.s.db.UserByEmail(c.ctx, i.Email)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return &u, err
}

func acceptPage(c *req) error {
	i, err := c.s.db.Invite(c.ctx, c.r.PathValue("token"))
	if errors.Is(err, store.ErrNotFound) {
		c.status = 404
		return c.renderBare("accept", map[string]any{})
	} else if err != nil {
		return err
	}
	u, err := c.known(i)
	if err != nil {
		return err
	}
	return c.renderBare("accept", map[string]any{"Invite": i, "Known": u != nil})
}

func accept(c *req) error {
	i, err := c.s.db.Invite(c.ctx, c.r.PathValue("token"))
	if errors.Is(err, store.ErrNotFound) {
		c.status = 404
		return c.renderBare("accept", map[string]any{})
	} else if err != nil {
		return err
	}
	u, err := c.known(i)
	if err != nil {
		return err
	}
	f := c.form()
	name := ""
	if message, ok := c.limit("accept:"+c.ip(), 16, quarter); !ok {
		f.Err["form"] = message
	} else if u != nil {
		// Holding the link is not enough to act for an existing account.
		if !checkPassword(u.PasswordHash, c.r.FormValue("password")) {
			f.bad("password", "The password is not right")
		}
	} else {
		name = f.required("name", "Enter your name")
		hash, err := HashPassword(f.password("password"))
		if err != nil {
			return err
		}
		u = &store.User{Name: name, PasswordHash: hash}
	}
	if !f.ok() {
		c.status = 422
		return c.renderBare("accept", map[string]any{"Invite": i, "Known": u != nil && u.ID != "", "Err": f.Err, "Name": name})
	}
	org, err := c.s.db.AcceptInvite(c.ctx, i.Token, u)
	if err != nil {
		return err
	}
	c.signIn(*u)
	c.setCookie(companyCookie, org, 365*24*time.Hour)
	c.redirect("/")
	return nil
}

func accountPage(c *req) error { return c.render("account", map[string]any{}) }

func changePassword(c *req) error {
	f := c.form()
	if message, ok := c.limit("password:"+c.User.ID, 10, quarter); !ok {
		f.Err["current"] = message
	} else if !checkPassword(c.User.PasswordHash, c.r.FormValue("current")) {
		f.bad("current", "The password is not right")
	}
	password := f.password("password")
	if !f.ok() {
		c.status = 422
		return c.render("account", map[string]any{"Err": f.Err})
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if err := c.s.db.SetPassword(c.ctx, c.User.ID, hash); err != nil {
		return err
	}
	u, err := c.s.db.User(c.ctx, c.User.ID)
	if err != nil {
		return err
	}
	c.signIn(u) // other devices are signed out, this one stays
	return c.done(nil, "/account", "Password changed. Other devices have been signed out.")
}

func companyPage(c *req) error {
	return c.render("company", map[string]any{"V": map[string]string{"currency": "SAR"}, "Currencies": currencies})
}

func createCompany(c *req) error {
	f := c.form()
	name, currency := f.required("name", "Enter your company's name"), f.currency("currency", "SAR")
	if !f.ok() {
		c.status = 422
		return c.render("company", map[string]any{"Err": f.Err, "Currencies": currencies, "V": map[string]string{"name": name, "currency": currency}})
	}
	id, err := c.s.db.AddCompany(c.ctx, c.by(), name, c.Lang(), currency)
	if err != nil {
		return err
	}
	c.setCookie(companyCookie, id, 365*24*time.Hour)
	c.redirect("/")
	return nil
}

func switchCompany(c *req) error {
	id := c.r.FormValue("company")
	for _, o := range c.Companies {
		if o.ID == id {
			c.setCookie(companyCookie, id, 365*24*time.Hour)
			c.redirect("/")
			return nil
		}
	}
	return errStatus(403)
}

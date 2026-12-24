package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/totti786/bayanat/internal/config"
	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/mail"
	"github.com/totti786/bayanat/internal/sign"
	"github.com/totti786/bayanat/internal/store"
)

func init() { cost = bcrypt.MinCost }

type app struct {
	t    *testing.T
	s    *Server
	db   *store.Store
	http *httptest.Server
	mu   sync.Mutex
	sent []mail.Message
}

func start(t *testing.T, path string, change func(*config.Config)) *app {
	t.Helper()
	cfg := config.Config{Database: path, Port: "0", Secret: "a secret for tests", Signups: true}
	if change != nil {
		change(&cfg)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{t: t, s: s, db: db, http: httptest.NewServer(s.Handler())}
	t.Cleanup(func() { a.http.Close(); db.Close() })
	return a
}

func fresh(t *testing.T) *app { return start(t, filepath.Join(t.TempDir(), "x.db"), nil) }

func (a *app) mails() {
	a.s.send = func(_ context.Context, m mail.Message) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.sent = append(a.sent, m)
		return nil
	}
}

func (a *app) outbox() []mail.Message {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]mail.Message(nil), a.sent...)
}

// browser is someone using the app.
type browser struct {
	*app
	c http.Client
}

func (a *app) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{a, http.Client{Jar: jar}}
}

type reply struct {
	code       int
	body, path string
	head       http.Header
}

func (b *browser) do(r *http.Request) reply {
	b.t.Helper()
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return reply{res.StatusCode, string(body), res.Request.URL.RequestURI(), res.Header}
}

func (b *browser) get(path string) reply {
	b.t.Helper()
	r, _ := http.NewRequest("GET", b.http.URL+path, nil)
	return b.do(r)
}

func (b *browser) post(path string, kv ...string) reply {
	b.t.Helper()
	form := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		form.Add(kv[i], kv[i+1])
	}
	r, _ := http.NewRequest("POST", b.http.URL+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return b.do(r)
}

func (b *browser) want(r reply, code int, text ...string) reply {
	b.t.Helper()
	if r.code != code {
		b.t.Fatalf("%s: status %d, want %d", r.path, r.code, code)
	}
	for _, s := range text {
		if !strings.Contains(r.body, s) {
			b.t.Fatalf("%s: %q is missing", r.path, s)
		}
	}
	return r
}

func (a *app) signUp(name string) *browser {
	a.t.Helper()
	b := a.browser()
	r := b.post("/signup", "name", name, "email", name+"@example.com", "password", "password-1", "company", name+" Co", "currency", "SAR")
	b.want(r, 200, "Three steps")
	return b
}

// makeInvoice creates a client and an issued invoice and returns its path.
func (b *browser) makeInvoice(extra ...string) string {
	b.t.Helper()
	r := b.want(b.post("/clients", "name", "Harbour Hotel", "nameAr", "فندق الميناء", "email", "pay@harbour.example", "language", "en-ar", "currency", "SAR"), 200, "Harbour Hotel")
	client := strings.TrimPrefix(r.path, "/clients/")
	kv := append([]string{"client", client, "kind", "invoice", "lang", "en-ar", "currency", "SAR", "template", "heritage", "issueDate", "2026-01-05", "dueDate", "2099-01-19",
		"taxed", "on", "taxName", "VAT", "taxRate", "15", "itemTitle", "Bread", "itemTitleAr", "خبز", "itemQuantity", "٤٠", "itemPrice", "١٢٫٥٠", "then", "issue"}, extra...)
	r = b.want(b.post("/invoices", kv...), 200, "Issued. It now has a number")
	return r.path
}

func TestEveryPageInBothLanguages(t *testing.T) {
	a := fresh(t)
	b := a.signUp("sara")
	inv := b.makeInvoice()
	client := regexp.MustCompile(`/clients/[a-z0-9]+`).FindString(b.get(inv).body)
	b.want(b.post(inv+"/repeat", "every", "monthly-1", "start", invoice.Today(time.Now())), 200, "Every month")
	b.post("/catalog", "name", "Bread", "nameAr", "خبز", "price", "12.50")
	draft := b.want(b.post(inv+"/duplicate"), 200).path
	for _, lang := range []string{"en", "ar"} {
		b.want(b.get("/lang/"+lang), 200)
		for _, p := range []string{"/", "/invoices", "/invoices?status=open&kind=invoice&q=har", inv, draft, "/invoices/new", "/invoices/new?kind=quote", "/clients", client, client + "/edit", "/clients/new", "/catalog",
			"/recurring", "/reports", "/reports?from=2026-01-01&to=2026-12-31", "/notifications", "/styles", "/styles?lang=ar", "/settings", "/settings/team", "/settings/signature", "/settings/audit", "/account", "/companies/new", "/privacy", "/terms", "/verify", "/forgot-password"} {
			r := b.want(b.get(p), 200, `<html lang="`+lang+`"`, "</html>")
			if want := map[string]string{"en": `dir="ltr">`, "ar": `dir="rtl">`}[lang]; !strings.Contains(r.body[:200], want) {
				t.Errorf("%s reads in the wrong direction", p)
			}
			if i := strings.Index(r.body, ` style="`); i >= 0 {
				t.Errorf("%s has an inline style, which the security policy blocks: %q", p, r.body[i:min(i+60, len(r.body))])
			}
			if strings.Contains(r.body, "ZgotmplZ") || strings.Contains(r.body, "%!") {
				t.Errorf("%s has a template mistake", p)
			}
		}
		b.want(b.get("/no/such/page"), 404, `<html lang="`+lang+`"`)
	}
	for _, s := range doc.Styles {
		for _, l := range doc.Langs {
			if r := b.want(b.get("/styles/"+s.ID+"/"+l), 200, "<svg"); r.head.Get("Content-Type") != "image/svg+xml" {
				t.Error(s.ID, l, r.head.Get("Content-Type"))
			}
		}
	}
	b.want(b.get(inv+"/page/1.svg"), 200, "<svg")
	b.want(b.get(inv+"/page/2.svg"), 404)
	if r := b.get(inv + "/pdf"); !strings.HasPrefix(r.body, "%PDF-") || r.head.Get("Content-Disposition") != `inline; filename="INV-001.pdf"` {
		t.Error("PDF", r.head)
	}
}

func TestInvoiceForm(t *testing.T) {
	a := fresh(t)
	b := a.signUp("sara")
	r := b.want(b.post("/invoices", "kind", "invoice", "lang", "en", "currency", "SAR", "issueDate", "2026-02-10", "dueDate", "2026-02-01", "taxed", "on", "taxRate", "150",
		"itemTitle", "Kept", "itemQuantity", "none", "itemPrice", "5", "itemTitle", "<b>x</b>", "itemQuantity", "2", "itemPrice", "7"), 422,
		"Choose a client", "This is before the issue date", "Enter a percentage from 0 to 100", "Some lines need fixing", "Enter a quantity above zero", `value="Kept"`, "&lt;b&gt;x&lt;/b&gt;")
	if n := strings.Count(r.body, `name="itemTitle"`); n != 3 { // two lines and the blank one to copy
		t.Errorf("%d lines", n)
	}
	r = b.want(b.post("/invoices/preview", "lang", "ar", "currency", "KWD", "issueDate", "2026-02-10", "itemTitleAr", "خبز", "itemQuantity", "٣", "itemPrice", "١٫٢٥٠"), 200, "3.750", "<svg")
	if strings.Contains(r.body, "<html") {
		t.Error("the preview is a whole page")
	}
	b.want(b.post("/invoices/preview"), 200, "<svg") // an empty form is fine
}

func TestLifecycle(t *testing.T) {
	a := fresh(t)
	a.mails()
	b := a.signUp("sara")
	inv := b.makeInvoice() // 575.00
	b.want(b.get(inv+"/edit"), 200, "can no longer be edited")
	b.want(b.post(inv+"/payments", "amount", "600", "date", "2026-02-01", "method", "Cash"), 200, "more than is left to pay")
	b.want(b.post(inv+"/payments", "amount", "٧٥", "date", "2026-02-01", "method", "Cash", "reference", "R-1"), 200, "Payment recorded", "500.00", "R-1")
	b.want(b.post(inv+"/cancel"), 200, "Remove the payments first")
	b.want(b.post(inv+"/credit", "amount", "100"), 200, "Credit note issued", "INV-002")
	b.want(b.get(inv), 200, "400.00")
	b.want(b.post(inv+"/sign"), 200, "Add a certificate")
	b.want(b.post("/settings/signature/generate"), 200, "Certificate created")
	b.want(b.post(inv+"/sign"), 200, "Signed. Everyone now gets the signed file.")
	signed := b.get(inv + "/pdf").body
	if r := sign.Verify([]byte(signed)); !r.Valid {
		t.Fatalf("signature: %+v", r)
	}
	b.want(b.post(inv+"/email", "to", "pay@harbour.example", "note", "See you soon"), 200, "Email sent")
	out := a.outbox()
	if len(out) != 1 || out[0].To != "pay@harbour.example" || string(out[0].Files[0].Data) != signed || !strings.Contains(out[0].Text, "See you soon") || !strings.Contains(out[0].Text, "/share/") {
		t.Fatalf("email: %+v", out)
	}

	// The link in the email works for anyone, and shows nothing else.
	link := regexp.MustCompile(`/share/\S+`).FindString(out[0].Text)
	c := a.browser()
	c.want(c.get(link), 200, "INV-001", "400.00")
	if got := c.get(link + "/pdf"); got.body != signed {
		t.Error("the client does not get the signed file")
	}
	c.want(c.get(link+"/verify"), 200, "This file is unchanged")
	c.want(c.get(link+"x"), 404)
	if r := c.get(inv); !strings.HasPrefix(r.path, "/login") {
		t.Error("the app is open to strangers", r.path)
	}

	b.want(b.get("/api/export/invoices"), 200, "\ufeffNumber,Type,Client", "INV-001,invoice,Harbour Hotel,2026-01-05", "575.00,175.00,400.00")
	b.want(b.get("/api/export/payments"), 200, "2026-02-01,INV-001,Harbour Hotel,Cash,R-1,SAR,75.00")
	b.want(b.get("/reports?from=2026-01-01&to=2026-01-31"), 200, "500.00", "75.00")
}

func TestFormulasInExports(t *testing.T) {
	b := fresh(t).signUp("sara")
	b.post("/clients", "name", `=HYPERLINK("x")`, "language", "en")
	b.want(b.get("/api/export/clients"), 200, `"'=HYPERLINK(""x"")"`)
}

func TestTenantsAreSeparate(t *testing.T) {
	a := fresh(t)
	sara, omar := a.signUp("sara"), a.signUp("omar")
	inv := sara.makeInvoice()
	client := regexp.MustCompile(`/clients/[a-z0-9]+`).FindString(sara.get(inv).body)
	for _, p := range []string{inv, inv + "/pdf", inv + "/page/1.svg", inv + "/edit", client, client + "/edit", "/api/export/statement?clientId=" + strings.TrimPrefix(client, "/clients/")} {
		omar.want(omar.get(p), 404)
	}
	for _, p := range []string{"/cancel", "/duplicate", "/delete", "/sign", "/issue"} {
		if r := omar.post(inv + p); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	omar.want(omar.post(inv+"/payments", "amount", "1", "date", "2026-02-01"), 404)
	sara.want(sara.get(inv), 200, "Sent")
	if strings.Contains(omar.get("/invoices").body, "INV-001") || strings.Contains(omar.get("/clients").body, "Harbour") {
		t.Error("another company's documents are listed")
	}
}

func TestTeamAndRoles(t *testing.T) {
	a := fresh(t)
	owner := a.signUp("sara")
	inv := owner.makeInvoice()
	invite := func(email, role string) string {
		r := owner.want(owner.post("/settings/team/invite", "email", email, "role", role), 200, "/accept/")
		return regexp.MustCompile(`/accept/[^"]+`).FindString(r.body)
	}
	viewer := a.browser()
	link := invite("viewer@example.com", "viewer")
	viewer.want(viewer.get(link), 200, "Sara Co"[1:], "Viewer")
	viewer.want(viewer.post(link, "name", "V", "password", "password-1"), 200, "Overview")
	viewer.want(viewer.get(inv), 200)
	for _, p := range []string{"/invoices/new", "/settings", "/settings/team", "/clients/new"} {
		viewer.want(viewer.get(p), 403, "Your role does not allow this")
	}
	for _, p := range []string{inv + "/cancel", "/clients", "/settings", "/settings/style", "/settings/team/invite", "/catalog"} {
		viewer.want(viewer.post(p, "name", "x"), 403)
	}
	accountant := a.browser()
	accountant.post(invite("acc@example.com", "accountant"), "name", "A", "password", "password-1")
	accountant.want(accountant.get("/invoices/new"), 200)
	accountant.want(accountant.get("/settings"), 403)

	// An invitation for an existing account is not a way into it.
	a.signUp("omar")
	link = invite("omar@example.com", "viewer")
	thief := a.browser()
	thief.want(thief.get(link), 200, "You already have an account")
	thief.want(thief.post(link, "name", "x", "password", "password-2"), 422, "The password is not right")
	if r := thief.get("/"); !strings.HasPrefix(r.path, "/login") {
		t.Fatal("signed in without the password")
	}
	thief.want(thief.post(link, "password", "password-1"), 200, "sara Co", "omar Co")
	thief.want(thief.get(link), 404)

	// The last admin stays.
	me := regexp.MustCompile(`/settings/team/([a-z0-9]+)/role`).FindAllStringSubmatch(owner.get("/settings/team").body, -1)
	if len(me) != 3 {
		t.Fatalf("%d other members", len(me))
	}
	owner.want(owner.post("/settings/team/"+me[0][1]+"/role", "role", "king"), 400)
	owner.want(owner.post("/settings/team/"+me[0][1]+"/remove"), 200, "Removed from the team")
}

func TestPasswordReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	a := start(t, path, func(c *config.Config) { c.Origin = "https://invoice.test" })
	a.signUp("sara")
	stranger := a.browser()

	// Without email the page must not hand the link to whoever asked.
	r := stranger.want(stranger.post("/forgot-password", "email", "sara@example.com"), 200, "bayanat reset-password")
	if strings.Contains(r.body, "token") {
		t.Fatal("the reset link is shown")
	}
	a.mails()
	known := stranger.post("/forgot-password", "email", "sara@example.com").body
	unknown := stranger.post("/forgot-password", "email", "nobody@example.com").body
	if strings.ReplaceAll(known, "sara@", "nobody@") != unknown {
		t.Error("the answer tells who has an account")
	}
	for range 100 {
		if len(a.outbox()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	out := a.outbox()
	if len(out) != 1 || !strings.Contains(out[0].Text, "https://invoice.test/reset-password?token=") {
		t.Fatalf("mail: %+v", out)
	}
	link := regexp.MustCompile(`/reset-password\?token=(\S+)`).FindStringSubmatch(out[0].Text)
	stranger.want(stranger.get(link[0]), 200, "New password")
	stranger.want(stranger.post("/reset-password", "token", link[1], "password", "short"), 422, "Use at least 8 characters")
	stranger.want(stranger.post("/reset-password", "token", link[1], "password", "password-9"), 200, "Password changed")
	stranger.want(stranger.post("/reset-password", "token", link[1], "password", "password-8"), 422, "expired")
	stranger.want(stranger.post("/login", "email", "sara@example.com", "password", "password-1"), 422)
	stranger.want(stranger.post("/login", "email", "SARA@example.com", "password", "password-9"), 200, "Overview")
}

func TestPasswordChangeSignsOutOthers(t *testing.T) {
	a := fresh(t)
	here := a.signUp("sara")
	there := a.browser()
	there.want(there.post("/login", "email", "sara@example.com", "password", "password-1"), 200)
	here.want(here.post("/account/password", "current", "wrong", "password", "password-2"), 422, "The password is not right")
	here.want(here.post("/account/password", "current", "password-1", "password", "password-2"), 200, "Password changed")
	here.want(here.get("/account"), 200)
	if r := there.get("/account"); !strings.HasPrefix(r.path, "/login") {
		t.Error("still signed in elsewhere")
	}
}

func TestGuards(t *testing.T) {
	a := fresh(t)
	b := a.signUp("sara")
	// A form on another site.
	for _, h := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Origin": "https://evil.example"}} {
		r, _ := http.NewRequest("POST", a.http.URL+"/logout", nil)
		for k, v := range h {
			r.Header.Set(k, v)
		}
		if got := b.do(r); got.code != 403 {
			t.Errorf("%v: %d", h, got.code)
		}
	}
	b.want(b.get("/account"), 200)
	// Leaving the site through the sign-in page.
	for _, next := range []string{"https://evil.example", "//evil.example", "/\\evil.example"} {
		c := a.browser()
		if r := c.post("/login", "email", "sara@example.com", "password", "password-1", "next", next); r.path != "/" {
			t.Errorf("%q leads to %s", next, r.path)
		}
	}
	c := a.browser()
	if r := c.post("/login", "email", "sara@example.com", "password", "password-1", "next", "/reports?from=2026-01-01"); r.path != "/reports?from=2026-01-01" {
		t.Error(r.path)
	}
	// Guessing.
	var last reply
	g := a.browser()
	for range 9 {
		last = g.post("/login", "email", "sara@example.com", "password", "guess")
	}
	g.want(last, 429, "Too many attempts")
	// Headers.
	r := b.get("/")
	if h := r.head; !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
		t.Error(h)
	}
	b.want(b.get("/api/cron/recurring?key=x"), 401)
	b.want(b.get("/api/cron/recurring"), 401)
	b.want(b.get("/api/cron/recurring?key="+a.s.cronKey), 200, `{"generated":0}`)
	b.want(b.get("/api/health"), 200, `"status":"ok"`)
	// A cookie cannot put words on the page.
	u, _ := url.Parse(a.http.URL)
	b.c.Jar.SetCookies(u, []*http.Cookie{{Name: "flash", Value: url.QueryEscape("no:Call this number"), Path: "/"}})
	if strings.Contains(b.get("/").body, "Call this number") {
		t.Error("the message cookie is trusted")
	}
}

func TestSignupsOff(t *testing.T) {
	a := start(t, filepath.Join(t.TempDir(), "x.db"), func(c *config.Config) { c.Signups = false })
	a.signUp("first") // someone has to be
	b := a.browser()
	b.want(b.get("/signup"), 404)
	b.want(b.post("/signup", "name", "x", "email", "x@example.com", "password", "password-1", "company", "x"), 403)
	if strings.Contains(b.get("/login").body, "/signup") {
		t.Error("signing up is still offered")
	}
}

// Everything already out in the world from the original app keeps working:
// passwords, sessions, share links and signed files.
func TestOriginalAppCarriesOver(t *testing.T) {
	z, err := os.Open("../store/testdata/prisma.db.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	r, err := gzip.NewReader(z)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	const secret = "the original secret"
	a := start(t, path, func(c *config.Config) { c.Secret = secret })
	// Tokens as the original's library wrote them, claims in its order.
	token := func(claims string) string {
		data := b64.EncodeToString([]byte(`{"alg":"HS256"}`)) + "." + b64.EncodeToString([]byte(claims))
		h := hmac.New(sha256.New, []byte(secret))
		h.Write([]byte(data))
		return data + "." + b64.EncodeToString(h.Sum(nil))
	}
	// The fixture holds a stub in place of its signed file. This one is real.
	original, err := os.ReadFile("../sign/testdata/original-app.pdf")
	if err != nil {
		t.Fatal(err)
	}
	had, err := a.db.Dump(context.Background(), `SELECT "id", "orgId" FROM "Invoice" WHERE "signedPdf" IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range had {
		if err := a.db.SetSignedPDF(context.Background(), store.Actor{}, &invoice.Invoice{ID: i[0].(string), OrgID: i[1].(string)}, original); err != nil {
			t.Fatal(err)
		}
	}
	exp := time.Now().Add(time.Hour).Unix()
	users, invoices := map[string]int64{}, map[string][]byte{}
	raw, err := a.db.Dump(context.Background(), `SELECT "id", "sessionVersion" FROM "User"`)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range raw {
		users[u[0].(string)] = u[1].(int64)
	}
	raw, err = a.db.Dump(context.Background(), `SELECT "id", "signedPdf" FROM "Invoice" WHERE "status" <> 'draft'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range raw {
		pdf, _ := i[1].([]byte)
		invoices[i[0].(string)] = pdf
	}
	if len(users) == 0 || len(invoices) == 0 {
		t.Fatal("nothing to try")
	}
	signed := 0
	for id, pdf := range invoices {
		c := a.browser()
		link := "/share/" + token(fmt.Sprintf(`{"scope":"invoice-share","sub":%q,"iat":1,"exp":%d}`, id, exp))
		c.want(c.get(link), 200, link+`/pdf"`)
		got := c.want(c.get(link+"/pdf"), 200, "%PDF-")
		if pdf != nil {
			signed++
			if got.body != string(pdf) {
				t.Error("a signed file changed")
			}
			c.want(c.get(link+"/verify"), 200, "This file is unchanged")
		}
	}
	if signed == 0 {
		t.Error("no signed file in the fixture")
	}
	for id, v := range users {
		c := a.browser()
		u, _ := url.Parse(a.http.URL)
		c.c.Jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: token(fmt.Sprintf(`{"sub":%q,"v":%d,"iat":1,"exp":%d}`, id, v, exp)), Path: "/"}})
		if r := c.get("/invoices"); r.path != "/invoices" || r.code != 200 {
			t.Errorf("session lost: %s %d", r.path, r.code)
		}
		// A share link is not a session, nor the other way round.
		c = a.browser()
		c.c.Jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: token(fmt.Sprintf(`{"scope":"invoice-share","sub":%q,"exp":%d}`, id, exp)), Path: "/"}})
		if r := c.get("/invoices"); !strings.HasPrefix(r.path, "/login") {
			t.Error("a share token signs people in")
		}
	}
	for id := range invoices {
		c := a.browser()
		c.want(c.get("/share/"+token(fmt.Sprintf(`{"sub":%q,"exp":%d}`, id, exp))), 404)
		c.want(c.get("/share/"+token(fmt.Sprintf(`{"scope":"invoice-share","sub":%q,"exp":1}`, id))), 404)
	}
}

func TestLogoAndVerifyUploads(t *testing.T) {
	a := fresh(t)
	b := a.signUp("sara")
	upload := func(path, field string, data []byte) reply {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		f, _ := w.CreateFormFile(field, "file")
		f.Write(data)
		w.Close()
		r, _ := http.NewRequest("POST", a.http.URL+path, &body)
		r.Header.Set("Content-Type", w.FormDataContentType())
		return b.do(r)
	}
	b.want(upload("/settings/logo", "logo", []byte("<svg onload=alert(1)>")), 200, "Choose a PNG, JPEG or WebP")
	b.want(b.get("/logo"), 404)
	b.want(upload("/settings/logo", "logo", tile(t)), 200, "Logo updated", "/logo?v=")
	if r := b.want(b.get("/logo"), 200); r.head.Get("Content-Type") != "image/png" {
		t.Error(r.head)
	}
	b.want(b.get("/styles/classic/en"), 200, "data:image/")
	inv := b.makeInvoice()
	b.want(b.get(inv+"/page/1.svg"), 200, "data:image/")
	if n := len(b.get(inv + "/pdf").body); n < 1000 {
		t.Error("PDF with a logo", n)
	}
	b.want(b.post("/settings/logo/remove"), 200, "Logo removed")

	b.want(upload("/verify", "file", []byte("hello")), 422, "Choose a PDF file")
	b.want(upload("/verify", "file", []byte(b.get(inv+"/pdf").body)), 200, "This file is not signed")
	var out map[string]any
	r := upload("/api/verify", "file", []byte(b.get(inv+"/pdf").body))
	if err := json.Unmarshal([]byte(r.body), &out); err != nil || out["valid"] != false {
		t.Error(r.body, err)
	}
}

func TestSettings(t *testing.T) {
	a := fresh(t)
	b := a.signUp("sara")
	base := []string{"name", "Dawn", "nameAr", "الفجر", "prefix", "DWN", "nextNumber", "120", "defaultCurrency", "KWD", "defaultLang", "ar-en", "defaultTemplate", "swiss", "numerals", "eastern",
		"hijriDates", "on", "paymentMethods", "تحويل بنكي\nApple Pay\n\nCash\nCash", "defaultTaxRate", "٥", "ownAccent", "on", "accent", "#aa3300"}
	b.want(b.post("/settings", base...), 200, "Settings saved", "DWN", "#aa3300")
	id := ""
	raw, _ := a.db.Dump(context.Background(), `SELECT "id" FROM "Organization"`)
	id = raw[0][0].(string)
	o, err := a.db.Org(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(o.PaymentMethods, "|"); got != "Bank transfer|Apple Pay|Cash" {
		t.Error(got)
	}
	if !o.EasternDigits || !o.HijriDates || o.NextNumber != 120 || *o.DefaultTaxRate != 5 || o.Accent != "#aa3300" || o.DefaultTemplate != "swiss" {
		t.Errorf("%+v", o)
	}
	b.want(b.post("/settings", append([]string{"nextNumber", "5"}, base...)...), 422, "Enter a whole number from 120")
	b.want(b.get("/lang/ar"), 200, `dir="rtl"`)
	b.want(b.get("/settings"), 200, "تحويل بنكي")
}

func tile(t *testing.T) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i := range m.Pix {
		m.Pix[i] = 200
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

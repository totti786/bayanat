package web

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/draw"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/mail"
	"github.com/totti786/bayanat/internal/sign"
	"github.com/totti786/bayanat/internal/store"
	"github.com/totti786/bayanat/internal/svg"
)

func itoa(n int) string { return strconv.Itoa(n) }

func hash(parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func (c *req) settingsData(o *invoice.Org, errs map[string]string) map[string]any {
	style, lang := doc.Resolve(o.DefaultTemplate, o.DefaultLang)
	return map[string]any{"O": o, "Err": errs, "Currencies": currencyList(o.DefaultCurrency, o.ReportCurrency), "Langs": doc.Langs,
		"Style": style, "Lang": lang, "Next": invoice.Number(o.Prefix, o.NextNumber), "Methods": strings.Join(methodNames(c, o.PaymentMethods), "\n"), "Accent": accentTag(o)}
}

// methodNames lists ways to pay in the interface's language. Known ones are
// recognised in either language, so nothing is lost when they are saved.
func methodNames(c *req, l []string) (out []string) {
	for _, m := range l {
		out = append(out, methodName(c.Loc.Lang, m))
	}
	return
}

func settingsPage(c *req) error { return c.render("settings", c.settingsData(c.Org, nil)) }

var goodPrefix = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}/_-]{0,9}$`)

func saveSettings(c *req) error {
	f := c.form()
	o := *c.Org
	o.Name, o.NameAr = f.line("name"), f.line("nameAr")
	if o.Name == "" {
		o.Name = o.NameAr
	}
	if o.Name == "" {
		f.bad("name", "Enter your company's name")
	}
	o.Address, o.AddressAr, o.BankDetails = f.text("address"), f.text("addressAr"), f.text("bankDetails")
	o.Email, o.Phone, o.Website, o.VATID = f.email("email", false), f.line("phone"), f.line("website"), f.line("vatId")
	if o.Prefix = f.line("prefix"); !goodPrefix.MatchString(o.Prefix) {
		f.bad("prefix", "Use up to 10 letters, digits or dashes")
	}
	o.NextNumber = int64(f.whole("nextNumber", int(c.Org.NextNumber), 99999999, int(c.Org.NextNumber)))
	o.DefaultCurrency = f.currency("defaultCurrency", o.DefaultCurrency)
	o.ReportCurrency = f.currency("reportCurrency", "")
	o.DefaultTaxName, o.DefaultTaxRate, o.TaxInclusive = f.line("defaultTaxName"), f.percent("defaultTaxRate"), f.on("taxInclusive")
	o.EasternDigits = c.r.FormValue("numerals") == "eastern"
	o.DefaultLang = f.choice("defaultLang", doc.Langs, doc.English)
	o.DefaultTemplate = doc.Find(c.r.FormValue("defaultTemplate")).ID
	o.HijriDates, o.AmountInWords = f.on("hijriDates"), f.on("amountInWords")
	o.LateFeePercent = 0
	if p := f.percent("lateFeePercent"); p != nil {
		o.LateFeePercent = *p
	}
	o.Accent = ""
	if f.on("ownAccent") {
		if v := strings.ToLower(c.r.FormValue("accent")); regexp.MustCompile(`^#[0-9a-f]{6}$`).MatchString(v) {
			o.Accent = v
		}
	}
	o.PaymentMethods = nil
	for _, m := range strings.Split(f.text("paymentMethods"), "\n") {
		if m, _ = doc.Method(strings.TrimSpace(m)); m != "" && !slices.Contains(o.PaymentMethods, m) && m != store.CreditMethod {
			o.PaymentMethods = append(o.PaymentMethods, m)
		}
	}
	if !f.ok() {
		c.status = 422
		return c.render("settings", c.settingsData(&o, f.Err))
	}
	return c.done(c.s.db.UpdateOrg(c.ctx, c.by(), &o), "/settings", "Settings saved")
}

const (
	badLogo store.Problem = "bad-logo"
	maxLogo               = 2 << 20 // bytes
)

func uploadLogo(c *req) error {
	f, _, err := c.r.FormFile("logo")
	if err != nil {
		return c.done(badLogo, "/settings", "")
	}
	defer c.r.MultipartForm.RemoveAll()
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil || len(b) > maxLogo {
		return c.done(badLogo, "/settings", "")
	}
	b, ok := doc.NormalizeLogo(b)
	if !ok {
		return c.done(badLogo, "/settings", "")
	}
	return c.done(c.s.db.SetLogo(c.ctx, c.by(), c.Org.ID, b), "/settings", "Logo updated")
}

func removeLogo(c *req) error {
	return c.done(c.s.db.SetLogo(c.ctx, c.by(), c.Org.ID, nil), "/settings", "Logo removed")
}

func logo(c *req) error {
	if c.Org.LogoVersion == "" {
		return errStatus(404)
	}
	if c.notModified(c.Org.LogoVersion) {
		return nil
	}
	b, err := c.s.db.Logo(c.ctx, c.Org.ID)
	if err != nil {
		return err
	}
	c.w.Header().Set("Content-Type", "image/png")
	_, err = c.w.Write(b)
	return err
}

// ---- styles ----

// accentTag changes when a company's samples would look different.
func accentTag(o *invoice.Org) string {
	return hash([]byte(Version+o.Accent+o.LogoVersion+o.Name+o.NameAr+o.Address+o.AddressAr+o.DefaultCurrency+o.VATID+o.BankDetails), []byte{byte(b2i(o.EasternDigits)), byte(b2i(o.HijriDates)), byte(b2i(o.AmountInWords))})
}

func stylesPage(c *req) error {
	lang := doc.ValidLang(c.r.URL.Query().Get("lang"))
	if c.r.URL.Query().Get("lang") == "" {
		_, lang = doc.Resolve(c.Org.DefaultTemplate, c.Org.DefaultLang)
	}
	style, _ := doc.Resolve(c.Org.DefaultTemplate, "")
	data := map[string]any{"Styles": doc.Styles, "Langs": doc.Langs, "Lang": lang, "Style": style, "Accent": accentTag(c.Org)}
	if c.htmx() {
		return c.partial("styles", "results", data)
	}
	return c.render("styles", data)
}

// styleSVG shows a style with a made-up invoice in the company's own name.
func styleSVG(c *req) error {
	id, lang := c.r.PathValue("id"), c.r.PathValue("lang")
	if !doc.Known(id) || doc.ValidLang(lang) != lang {
		return errStatus(404)
	}
	if c.r.URL.Query().Get("v") == accentTag(c.Org) {
		c.w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	}
	in := doc.Sample(id, lang, c.Org)
	var d *draw.Document = c.s.document(c.ctx, in.Org, in.Invoice, false)
	c.w.Header().Set("Content-Type", "image/svg+xml")
	c.w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:")
	_, err := c.w.Write(svg.Page(d.Pages[0], "", d.Title))
	return err
}

func setStyle(c *req) error {
	o := *c.Org
	o.DefaultTemplate, o.DefaultLang = doc.Find(c.r.FormValue("style")).ID, doc.ValidLang(c.r.FormValue("lang"))
	return c.done(c.s.db.UpdateOrg(c.ctx, c.by(), &o), "/styles?lang="+o.DefaultLang, "New documents will use this style")
}

// ---- signature ----

func signaturePage(c *req) error {
	data := map[string]any{}
	if c.Org.SignCert != "" {
		if cert, err := sign.ParseCert(c.Org.SignCert); err == nil {
			data["Cert"] = cert
			data["Self"] = cert.Subject.String() == cert.Issuer.String()
		}
	}
	return c.render("signature", data)
}

func saveSignature(c *req) error {
	key, cert := strings.TrimSpace(c.r.FormValue("key")), strings.TrimSpace(c.r.FormValue("cert"))
	if _, err := sign.Load(key, cert); err != nil {
		c.status = 422
		message := map[error]string{sign.ErrKey: "The private key could not be read. Paste it in PEM form, without a password.",
			sign.ErrCert: "The certificate could not be read. Paste it in PEM form.", sign.ErrMismatch: "This private key does not belong to this certificate."}
		for e, m := range message {
			if errors.Is(err, e) {
				return c.render("signature", map[string]any{"Bad": c.t(m), "CertPEM": cert, "Open": true})
			}
		}
		return err
	}
	return c.done(c.s.db.SetSigning(c.ctx, c.by(), c.Org.ID, key, cert), "/settings/signature", "Certificate saved")
}

func generateSignature(c *req) error {
	key, cert, err := sign.Generate(c.Org.Name, c.Org.Email, countryOf(c.Org.DefaultCurrency))
	if err != nil {
		return err
	}
	return c.done(c.s.db.SetSigning(c.ctx, c.by(), c.Org.ID, key, cert), "/settings/signature", "Certificate created. You can now sign documents.")
}

// countryOf guesses a certificate's country from the company's currency.
func countryOf(currency string) string {
	if currency == "EUR" || len(currency) != 3 {
		return ""
	}
	return currency[:2]
}

func removeSignature(c *req) error {
	return c.done(c.s.db.SetSigning(c.ctx, c.by(), c.Org.ID, "", ""), "/settings/signature", "Certificate removed. Signed documents stay valid.")
}

// ---- team ----

func teamPage(c *req) error { return c.team(nil, "", "") }

func (c *req) team(errs map[string]string, email, link string) error {
	members, err := c.s.db.Members(c.ctx, c.Org.ID)
	if err != nil {
		return err
	}
	invites, err := c.s.db.Invites(c.ctx, c.Org.ID)
	if err != nil {
		return err
	}
	return c.render("team", map[string]any{"Members": members, "Invites": invites, "Roles": store.Roles, "Err": errs, "Email": email, "Link": link, "Origin": c.origin()})
}

func inviteMember(c *req) error {
	f := c.form()
	email, role := f.email("email", true), f.choice("role", store.Roles, store.Viewer)
	if f.ok() {
		members, err := c.s.db.Members(c.ctx, c.Org.ID)
		if err != nil {
			return err
		}
		for _, m := range members {
			if strings.EqualFold(m.Email, email) {
				f.bad("email", "They are already in the team")
			}
		}
	}
	if !f.ok() {
		c.status = 422
		return c.team(f.Err, email, "")
	}
	token, err := c.s.db.NewInvite(c.ctx, c.by(), c.Org.ID, email, role)
	if err != nil {
		return err
	}
	link := c.origin() + "/accept/" + token
	if c.s.send != nil {
		l := c.Loc.Lang
		name := localName(l, c.Org.Name, c.Org.NameAr)
		err := c.s.send(c.ctx, letter(l, mail.Message{To: email, Subject: translate(l, "Join %s on Bayanat", name)},
			[]string{translate(l, "%s invited you to work on the invoices of %s.", c.User.Name, name), translate(l, "The invitation is open for 7 days.")}, translate(l, "Accept the invitation"), link))
		if err != nil {
			c.s.log("email", err)
		}
	}
	return c.team(nil, email, link)
}

func revokeInvite(c *req) error {
	return c.done(c.s.db.RevokeInvite(c.ctx, c.Org.ID, c.r.PathValue("id")), "/settings/team", "Invitation withdrawn")
}

func setRole(c *req) error {
	role := c.r.FormValue("role")
	if !slices.Contains(store.Roles, role) {
		return errStatus(400)
	}
	return c.done(c.s.db.SetRole(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id"), role), "/settings/team", "Role changed")
}

func removeMember(c *req) error {
	return c.done(c.s.db.RemoveMember(c.ctx, c.by(), c.Org.ID, c.r.PathValue("id")), "/settings/team", "Removed from the team")
}

func auditPage(c *req) error {
	n := c.pageNumber()
	l, more, err := c.s.db.Events(c.ctx, c.Org.ID, n, 50)
	if err != nil {
		return err
	}
	return c.render("audit", map[string]any{"Events": l, "Page": n, "More": more})
}

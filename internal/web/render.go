package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"math"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/money"
)

// loadViews parses every page once per language and digit style, so that the
// template functions already know how to write numbers and words.
func (s *Server) loadViews() error {
	s.views = map[string]map[format.Locale]*template.Template{}
	pages, err := fs.Glob(files, "templates/*.html")
	if err != nil {
		return err
	}
	for _, loc := range []format.Locale{{Lang: format.EN}, {Lang: format.EN, Eastern: true}, {Lang: format.AR}, {Lang: format.AR, Eastern: true}} {
		base, err := template.New("").Funcs(s.funcs(loc)).ParseFS(files, "templates/shared/*.html")
		if err != nil {
			return err
		}
		for _, p := range pages {
			t, err := template.Must(base.Clone()).ParseFS(files, p)
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(path.Base(p), ".html")
			if s.views[name] == nil {
				s.views[name] = map[format.Locale]*template.Template{}
			}
			s.views[name][loc] = t
		}
	}
	return nil
}

// render writes a whole page.
func (c *req) render(page string, data any) error {
	shell := "bare"
	if c.User != nil && c.Org != nil {
		shell = "app"
		c.Unread, _ = c.s.db.Unread(c.ctx, c.Org.ID)
	}
	return c.execute(page, shell, data)
}

// renderBare writes a page without the app around it, even when signed in.
func (c *req) renderBare(page string, data any) error { return c.execute(page, "bare", data) }

// partial writes one named block of a page.
func (c *req) partial(page, block string, data any) error { return c.execute(page, block, data) }

func (c *req) execute(page, block string, data any) error {
	t := c.s.views[page][c.Loc]
	if t == nil {
		return fmt.Errorf("no page %q", page)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, block, map[string]any{"C": c, "D": data}); err != nil {
		return err
	}
	h := c.w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Add("Vary", "HX-Request")
	if c.status != 0 {
		c.w.WriteHeader(c.status)
	}
	_, err := c.w.Write(b.Bytes())
	return err
}

func (c *req) json(status int, v any) error {
	c.w.Header().Set("Content-Type", "application/json")
	c.w.Header().Set("Cache-Control", "no-store")
	c.w.WriteHeader(status)
	return json.NewEncoder(c.w).Encode(v)
}

func (c *req) file(name, kind string, inline bool, b []byte) error {
	h := c.w.Header()
	h.Set("Content-Type", kind)
	how := "attachment"
	if inline {
		how = "inline"
	}
	h.Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", how, name))
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", fmt.Sprint(len(b)))
	_, err := c.w.Write(b)
	return err
}

// In reports whether the page is part of a section, for the menu.
func (c *req) In(section string) bool {
	return c.Path == section || strings.HasPrefix(c.Path, section+"/")
}

// Query is a parameter of the address.
func (c *req) Query(name string) string { return c.r.URL.Query().Get(name) }

// htmx reports whether HTMX asked for part of a page.
func (c *req) htmx() bool {
	return c.r.Header.Get("HX-Request") != "" && c.r.Header.Get("HX-History-Restore-Request") == ""
}

func (s *Server) funcs(loc format.Locale) template.FuncMap {
	other := format.Locale{Lang: format.AR, Eastern: loc.Eastern}
	if loc.Lang == format.AR {
		other = format.Locale{Lang: format.EN}
	}
	lang := func(l format.Locale) string {
		if l.Lang == format.AR {
			return "ar"
		}
		return "en"
	}
	dir := func(l string) string {
		if strings.HasPrefix(l, "ar") {
			return "rtl"
		}
		return "ltr"
	}
	return template.FuncMap{
		"t":         func(key string, args ...any) string { return translate(loc.Lang, key, args...) },
		"other":     func(key string) string { return translate(other.Lang, key) },
		"otherLang": func() string { return lang(other) },
		"dir":       dir,
		"count":     func(n int, noun string) string { return count(loc, n, noun) },
		"num":       func(n int) string { return loc.Int(n) },
		"money":     loc.Money,
		"amount":    loc.Amount,
		"short":     func(v int64, cur string) string { return short(loc, v, cur) },
		"plain":     money.Plain,
		"qty":       loc.Quantity,
		"pct":       loc.Percent,
		"date":      func(t any) string { return dateOf(loc, t) },
		"day":       dayOf,
		"when": func(t time.Time) string {
			return loc.Date(t.In(time.Local)) + " " + loc.Digits(t.In(time.Local).Format("15:04"))
		},
		"month":      loc.Month,
		"digits":     loc.Digits,
		"ltr":        format.LTR,
		"asset":      s.asset,
		"icon":       icon,
		"dict":       dict,
		"status":     func(st string) string { return translate(loc.Lang, statusNames[st]) },
		"kind":       func(k string) string { return translate(loc.Lang, kindNames[k]) },
		"role":       func(r string) string { return translate(loc.Lang, roleNames[r]) },
		"method":     func(m string) string { return methodName(loc.Lang, m) },
		"docLang":    func(l string) string { return translate(loc.Lang, langNames[l]) },
		"styleName":  func(id string) string { return doc.Find(id).Name[int(b2i(loc.Lang == format.AR))] },
		"styleAbout": func(id string) string { return doc.Find(id).About[int(b2i(loc.Lang == format.AR))] },
		"name":       func(en, ar string) string { return localName(loc.Lang, en, ar) },
		"err":        errOf,
		"rate":       rateField,
		"add":        func(a, b int) int { return a + b },
		"sub":        func(a, b int) int { return a - b },
		"tenth":      func(n int) string { return fmt.Sprintf("%d.%d", n/10, n%10) },
		"rest":       func(n int) string { return fmt.Sprintf("%d.%d", (1000-n)/10, (1000-n)%10) },
		"half":       func(n int) int { return n / 2 },
		"every":      func(f string, n int) string { return every(loc, f, n) },
		"action":     func(a string) string { return actionName(loc.Lang, a) },
		"allStyles":  func() []*doc.Style { return doc.Styles },
		"lines":      func(s string) []string { return strings.Split(strings.TrimSpace(s), "\n") },
	}
}

// errOf finds what is wrong with a field, if anything.
func errOf(m any, field string) string {
	e, _ := m.(map[string]string)
	return e[field]
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// localName picks the name written in the interface's language.
func localName(l format.Lang, en, ar string) string {
	if l == format.AR && ar != "" || en == "" {
		return ar
	}
	return en
}

func dict(kv ...any) (map[string]any, error) {
	if len(kv)%2 != 0 {
		return nil, errors.New("dict needs pairs")
	}
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			return nil, errors.New("dict keys are strings")
		}
		m[k] = kv[i+1]
	}
	return m, nil
}

func dateOf(loc format.Locale, v any) string {
	switch t := v.(type) {
	case time.Time:
		return loc.Date(t)
	case *time.Time:
		if t != nil {
			return loc.Date(*t)
		}
	}
	return ""
}

// dayOf writes a date for a date field.
func dayOf(v any) string {
	switch t := v.(type) {
	case time.Time:
		if !t.IsZero() {
			return invoice.Day(t)
		}
	case *time.Time:
		if t != nil {
			return invoice.Day(*t)
		}
	}
	return ""
}

// rateField writes an optional percentage for a number field.
func rateField(r *float64) string {
	if r == nil {
		return ""
	}
	return fmt.Sprint(*r)
}

// short writes a round amount for a chart's scale: 20K, 1.5M.
func short(loc format.Locale, minor int64, currency string) string {
	v := float64(minor) / float64(money.Pow10(currency))
	unit := func(en, ar string) string {
		if loc.Lang == format.AR {
			return " " + ar
		}
		return en
	}
	switch {
	case math.Abs(v) >= 1e9:
		return loc.Quantity(v/1e9) + unit("B", "مليار")
	case math.Abs(v) >= 1e6:
		return loc.Quantity(v/1e6) + unit("M", "مليون")
	case math.Abs(v) >= 1e4:
		return loc.Quantity(v/1e3) + unit("K", "ألف")
	}
	return loc.Quantity(v)
}

// notModified answers a repeated request for something that has not changed.
func (c *req) notModified(tag string) bool {
	h := c.w.Header()
	h.Set("ETag", `"`+tag+`"`)
	h.Set("Cache-Control", "private, no-cache")
	if c.r.Header.Get("If-None-Match") == `"`+tag+`"` {
		c.w.WriteHeader(http.StatusNotModified)
		return true
	}
	return false
}

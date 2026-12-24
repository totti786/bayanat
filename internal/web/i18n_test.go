package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/totti786/bayanat/internal/format"
)

const quoted = `"((?:[^"\\]|\\.)*)"`

// keys finds every sentence the interface can show.
func keys(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	add := func(where, key string) {
		if key != "" {
			found[strings.ReplaceAll(key, `\"`, `"`)] = where
		}
	}
	action := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	inAction := []*regexp.Regexp{regexp.MustCompile(`(?:\bt|\bother) ` + quoted), regexp.MustCompile(`template "h1" ` + quoted), regexp.MustCompile(`"(?:L|Hint|None)" ` + quoted)}
	fs.WalkDir(files, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := fs.ReadFile(files, p)
		for _, a := range action.FindAllString(string(b), -1) {
			for _, re := range inAction {
				for _, m := range re.FindAllStringSubmatch(a, -1) {
					add(p, m[1])
				}
			}
		}
		return nil
	})
	inCode := []*regexp.Regexp{}
	for _, s := range []string{`\bc?\.?t\(` + quoted, `translate\([^",]*, ` + quoted, `\.bad\([^,\n]+, ` + quoted, `required\([^,\n]+, ` + quoted, `\bp\(` + quoted, `Label: ` + quoted,
		`(?:message|key) :?= ` + quoted, `(?m)c\.done\(.*, ` + quoted + `\)$`, `subject, body :?= ` + quoted, `subject, body :?= "[^"]*", ` + quoted, `sign\.Err\w+:\s*` + quoted} {
		inCode = append(inCode, regexp.MustCompile(s))
	}
	sources, _ := filepath.Glob("*.go")
	for _, f := range sources {
		if strings.HasSuffix(f, "_test.go") || f == "arabic.go" || f == "i18n.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range inCode {
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				add(f, m[1])
			}
		}
	}
	for _, m := range []map[string]string{statusNames, kindNames, roleNames, langNames, actionNames} {
		for _, v := range m {
			add("i18n.go", v)
		}
	}
	for _, v := range problems {
		add("i18n.go", v)
	}
	return found
}

func TestEverySentenceIsTranslated(t *testing.T) {
	found := keys(t)
	if len(found) < 400 {
		t.Fatalf("found only %d sentences; the patterns no longer match the code", len(found))
	}
	hole := regexp.MustCompile(`%(\[\d+\])?s`)
	for k, where := range found {
		a, ok := arabic[k]
		if !ok {
			t.Errorf("%s: no Arabic for %q", where, k)
		} else if len(hole.FindAllString(k, -1)) != len(hole.FindAllString(a, -1)) {
			t.Errorf("%q and its translation take different values", k)
		}
	}
	for k := range arabic {
		if _, ok := found[k]; !ok {
			t.Errorf("translated but not used: %q", k)
		}
	}
}

func TestCount(t *testing.T) {
	ar, en := format.Locale{Lang: format.AR}, format.Locale{Lang: format.EN}
	for n, want := range map[int]string{1: "فاتورة واحدة", 2: "فاتورتين", 3: "3 فواتير", 10: "10 فواتير", 11: "11 فاتورة", 100: "100 فاتورة", 103: "103 فواتير"} {
		if got := count(ar, n, "invoice"); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int]string{0: "0 days", 1: "1 day", 2: "2 days"} {
		if got := count(en, n, "day"); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	if got := every(ar, "monthly", 2) + every(ar, "weekly", 1) + every(en, "monthly", 6); got != "كل شهرين"+"كل أسبوع"+"Every 6 months" {
		t.Error(got)
	}
}

func TestIsolate(t *testing.T) {
	if got := translate(format.AR, "Invoice %s from %s", "INV-7", "رواق"); got != "فاتورة \u2068INV-7\u2069 من رواق" {
		t.Errorf("%q", got)
	}
	if got := translate(format.EN, "Invoice %s from %s", "INV-7", "رواق"); got != "Invoice INV-7 from \u2068رواق\u2069" {
		t.Errorf("%q", got)
	}
}

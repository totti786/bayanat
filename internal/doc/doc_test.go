package doc_test

import (
	"strings"
	"testing"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/doc/doctest"
	"github.com/totti786/bayanat/internal/draw"
)

// Every style must hold every case in every language: nothing outside the
// page, nothing missing, no figure broken over two lines.
func TestStyles(t *testing.T) {
	for _, s := range doc.Styles {
		for _, lang := range doc.Langs {
			for _, c := range doctest.Cases {
				t.Run(s.ID+"/"+lang+"/"+c, func(t *testing.T) {
					t.Parallel()
					in := doc.Sample(s.ID, lang, nil)
					doctest.Apply(&in, c)
					d := doc.Render(in)
					if d.RTL != strings.HasPrefix(lang, "ar") {
						t.Errorf("RTL = %v", d.RTL)
					}
					text := checkPages(t, d)
					if n := in.Invoice.Number; n != "" && !strings.Contains(text, n) {
						t.Errorf("number %s is missing", n)
					}
					if c == "plain" && !strings.Contains(text, "11,442.50") {
						t.Error("total is missing or broken up")
					}
					if c == "wide" && !strings.Contains(text, "144,090,985.695") {
						t.Error("balance is missing or broken up")
					}
					if c != "long" && c != "busy" && len(d.Pages) != 1 {
						t.Errorf("%d pages, want 1", len(d.Pages))
					}
					if c == "busy" && len(d.Pages) > 2 {
						t.Errorf("%d pages, want at most 2", len(d.Pages))
					}
				})
			}
		}
	}
}

func checkPages(t *testing.T, d *draw.Document) string {
	t.Helper()
	var all strings.Builder
	for i, p := range d.Pages {
		if p.W < 200 || p.H < 200 || p.H > 14400 {
			t.Errorf("page %d is %.0f x %.0f", i+1, p.W, p.H)
		}
		texts := 0
		for _, op := range p.Ops {
			o, ok := op.(draw.Text)
			if !ok {
				continue
			}
			texts++
			all.WriteString(o.Run.Text + "\n")
			if o.X < 4 || o.X+o.Run.Width > p.W-4 || o.Y < 6 || o.Y > p.H-6 {
				t.Errorf("page %d: %q at %.0f,%.0f (width %.0f) is outside the page", i+1, o.Run.Text, o.X, o.Y, o.Run.Width)
			}
			if o.Run.Size < 5.8 {
				t.Errorf("page %d: %q is set at %.1f pt", i+1, o.Run.Text, o.Run.Size)
			}
		}
		if texts < 3 {
			t.Errorf("page %d is empty", i+1)
		}
	}
	return all.String()
}

// Both directions are one layout, mirrored.
func TestMirroring(t *testing.T) {
	edge := func(lang string) (x float64, w float64) {
		in := doc.Sample("classic", lang, nil)
		d := doc.Render(in)
		for _, op := range d.Pages[0].Ops {
			if o, ok := op.(draw.Text); ok && strings.Contains(o.Run.Text, "INV-042") {
				return o.X + o.Run.Width/2, d.Pages[0].W
			}
		}
		return 0, 0
	}
	l, w := edge("en")
	r, _ := edge("ar")
	if l < w/2 || r > w/2 {
		t.Errorf("invoice number at %.0f in English and %.0f in Arabic on a %.0f wide page", l, r, w)
	}
}

// Invoices made with the original bilingual template keep both languages.
func TestLegacyBilingual(t *testing.T) {
	in := doc.Sample("bilingual", "ar", nil)
	d := doc.Render(in)
	text := checkPages(t, d)
	if !d.RTL || !strings.Contains(text, "Tax invoice") || !strings.Contains(text, "فاتورة ضريبية") {
		t.Error("the bilingual template lost a language")
	}
}

func BenchmarkRender(b *testing.B) {
	for b.Loop() {
		doc.Render(doc.Sample("heritage", "ar-en", nil))
	}
}

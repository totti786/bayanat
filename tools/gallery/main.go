// Command gallery renders every document style to PDF, for review and for the
// pictures in the README.
//
//	go run ./tools/gallery OUTDIR [case]
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/doc/doctest"
	"github.com/totti786/bayanat/internal/pdf"
	"github.com/totti786/bayanat/internal/svg"
)

func main() {
	out, variant := os.Args[1], "plain"
	if len(os.Args) > 2 {
		variant = os.Args[2]
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, s := range doc.Styles {
		for _, lang := range doc.Langs {
			in := doc.Sample(s.ID, lang, nil)
			if !doctest.Apply(&in, variant) {
				log.Fatalf("unknown case %q", variant)
			}
			t := time.Now()
			d := doc.Render(in)
			lay := time.Since(t)
			b, err := pdf.Write(d, pdf.Options{Created: time.Unix(1789603200, 0)})
			if err != nil {
				log.Fatal(err)
			}
			name := filepath.Join(out, s.ID+"."+lang)
			if err := os.WriteFile(name+".pdf", b, 0o644); err != nil {
				log.Fatal(err)
			}
			sv := svg.Page(d.Pages[0], "g", "preview")
			if err := os.WriteFile(name+".svg", sv, 0o644); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("%-18s pages %d  layout %4dms  total %4dms  pdf %3dKB  svg %3dKB\n", s.ID+"."+lang, len(d.Pages), lay.Milliseconds(), time.Since(t).Milliseconds(), len(b)/1024, len(sv)/1024)
		}
	}
}

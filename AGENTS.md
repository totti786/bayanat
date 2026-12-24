# Working on Bayanat

A Go program that serves HTML. No JavaScript build, no CGO, no code generation.

```bash
go run ./cmd/bayanat                 # serves ./data/bayanat.db on port 3000
go run ./cmd/bayanat seed            # demo company, once
go vet ./... && go test ./...
go run ./tools/gallery out [case]    # every style and language as PDF and SVG
```

## Where things are

| Package | Job |
| --- | --- |
| `cmd/bayanat` | commands, start and stop |
| `internal/web` | pages, forms, sessions, scheduled jobs |
| `internal/store` | SQLite: every query, migrations, permissions by company |
| `internal/invoice` | the document model, totals, statuses, recurrence |
| `internal/money`, `format`, `vat` | minor units, dates and digits, the tax QR code |
| `internal/doc` | the thirteen styles; `doc.Render` returns a drawing |
| `internal/draw` | the drawing: a list of shapes, text and images per page |
| `internal/typeset` | fonts, shaping, bidirectional text, line breaking |
| `internal/pdf`, `svg` | write a drawing as PDF/A-2u, or as SVG for the screen |
| `internal/sign` | sign PDFs and check signatures |

The screen preview and the PDF come from the same drawing, so they cannot
differ. Never lay a document out in HTML.

## Rules that are easy to break

- **Money is whole minor units** (`money` package), with the currency's own
  number of decimals. Never use floats for amounts.
- **Every query in `store` takes the company's id.** Handlers never build SQL.
- **English sentences are the translation keys.** Write `{{t "Save changes"}}`
  and add the Arabic to `internal/web/arabic.go`. A test fails on missing and
  on unused entries. Labels printed on documents are in `internal/doc/labels.go`.
- **Use logical CSS** (`margin-inline-start`, `text-align: end`), never left and
  right, so Arabic pages mirror themselves. Wrap names and numbers from users in
  `<bdi>`.
- **No inline styles or scripts.** The security policy blocks them, and a test
  looks for them.
- **htmx only improves pages that work without it.** Each form has a normal
  action, and a handler answers both.
- **Issued documents do not change.** Signed PDFs are stored and served byte for
  byte.
- **Migrations only add.** They live in `internal/store/migrations`. Databases
  from the original Next.js app must still open; `testdata/prisma.db.gz` is one.

## Adding a document style

Add an entry to `Styles` in `internal/doc/styles.go` and a function that draws
it. Use the shared parts (`parts.go`) for the table, totals and QR code: they
handle both directions, page breaks and long text. Then run the gallery with
each case and look at the results in all four language settings.

## The live site

`docker-compose.deploy.yml` runs the public site. `scripts/watch-redeploy.mjs`
runs on that machine and redeploys when files in its checkout change, so a pull
or a branch switch there goes live at once.

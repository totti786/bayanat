<div align="center">

<img src="internal/web/static/icon.svg" width="56" alt="">

# Bayanat بينات

Invoicing for Arabic and English, in a single file you can run anywhere.

</div>

![The overview page](docs/screens/overview.webp)

Bayanat makes invoices, quotes and credit notes, tracks what you are owed, and
turns each document into a PDF in English, Arabic, or both on one page. It is
one Go program with everything inside: fonts, database, PDF engine and
interface. There is no browser, Node.js or database server to install.

| | |
| --- | --- |
| Docker image | 10 MB to download |
| Memory | 40 MB at rest, 100 MB while making 80 PDFs a second |
| Start | well under a second |
| One PDF | 10 to 25 ms |

## Run it

With Docker:

```bash
docker compose up -d
```

Or with [Go](https://go.dev/dl/) 1.27 or later:

```bash
go build ./cmd/bayanat
./bayanat
```

Open <http://localhost:3000> and create an account. To look around with sample
data first, run `./bayanat seed` and sign in as `demo@example.com` with the
password `bayanat-demo`.

No settings are required. [`.env.example`](.env.example) lists the optional
ones, such as outgoing mail and closing sign-ups.

## Styles

Thirteen designs, each in English, Arabic, English with Arabic, and Arabic with
English. Arabic pages are mirrored, not just translated. Every style takes your
logo and your own colour.

| Classic | Modern | Minimal | Swiss |
| :---: | :---: | :---: | :---: |
| ![](docs/styles/classic.webp) | ![](docs/styles/modern.webp) | ![](docs/styles/minimal.webp) | ![](docs/styles/swiss.webp) |

| Tax form | Letterhead | Sidebar | Heritage |
| :---: | :---: | :---: | :---: |
| ![](docs/styles/tax.webp) | ![](docs/styles/letterhead.webp) | ![](docs/styles/sidebar.webp) | ![](docs/styles/heritage.webp) |

| Headline | Atelier | Payment slip | Ledger |
| :---: | :---: | :---: | :---: |
| ![](docs/styles/headline.webp) | ![](docs/styles/atelier.webp) | ![](docs/styles/stub.webp) | ![](docs/styles/ledger.webp) |

The thirteenth, Till receipt, is for 80 mm thermal printers:

<img src="docs/styles/receipt.webp" width="180" alt="Till receipt">

The PDFs are PDF/A-2u, the archival standard, so text can be searched, copied
and read aloud in both languages. Long invoices run over several pages with
repeated headings and page numbers.

## What it does

- **Documents.** Invoices, quotes and credit notes, with a preview that follows
  as you type. Numbers have no gaps and are never reused.
- **Tax.** Per document or per line, included or added, with the QR code that
  Saudi and Gulf tax rules ask for and a report by rate and period.
- **Payments.** Part payments, balances, and who owes you how much for how long.
- **Sending.** A private link that lasts 90 days, WhatsApp, or email with the
  PDF attached.
- **Digital signatures.** Sign PDFs with your certificate or one made for you.
  Anyone can check a file at `/verify`.
- **Recurring invoices.** Created by the app itself, with no cron job.
- **Teams.** Several companies per account; admin, accountant and viewer roles;
  a log of who did what.
- **Local details.** Hijri dates, ١٢٣ or 123, and currencies with zero, two or
  three decimals.
- **Your data.** CSV exports of everything, and a daily backup kept for a week.

![The invoice editor in Arabic](docs/screens/editor-ar.webp)

## Commands

```
bayanat                        start the server
bayanat backup [FILE]          copy the database while it is in use
bayanat reset-password EMAIL   set a new random password and print it
bayanat seed                   fill an empty database with a demo company
bayanat healthcheck            ask the running server whether it is well
```

In Docker, put `docker compose exec bayanat /bayanat` in front of the command.

## Put it online

Run it behind a proxy that handles HTTPS, such as Caddy or Traefik. Two lines of
Caddyfile are enough:

```
invoice.example.com
reverse_proxy localhost:3000
```

Then:

1. Set `APP_ORIGIN` to the public address.
2. Add the `SMTP_` settings to send mail. Without them a forgotten password is
   reset with the command above.
3. Set `SIGNUPS=off` after creating your account, unless strangers should be
   able to join. Invitations keep working.

Everything lives in one SQLite file. Backups are in the `backups` folder beside
it; copy them to another machine now and then. To restore one, stop the app,
delete any `-wal` and `-shm` files next to the database, and put the copy in the
database's place.

## Coming from the Next.js version

Point the new version at the same database. It is upgraded on first start, after
a copy named `….before-….bak` is made beside it. Accounts, passwords, sessions,
share links and signed PDFs keep working, as long as `SESSION_SECRET` stays the
same.

Uploaded logos used to live inside the old container and are lost when it is
replaced. **Before** updating, copy them next to the database:

```bash
docker exec bayanat cp -r /app/public/logos /data/logos
```

The new version moves them into the database when it starts.

To go back, restore the `.bak` file the same way and start the old version.

## Work on it

```bash
go run ./cmd/bayanat            # http://localhost:3000, data in ./data
go test ./...
go run ./tools/gallery out      # every style in every language, as PDF and SVG
```

[AGENTS.md](AGENTS.md) explains how the code is laid out.

The fonts are under the [SIL Open Font License](internal/web/static/fonts/OFL.txt),
and htmx is under the [Zero-Clause BSD licence](internal/web/static/htmx.LICENSE.txt).

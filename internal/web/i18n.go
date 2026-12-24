package web

import (
	"fmt"
	"strings"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/format"
	"github.com/totti786/bayanat/internal/store"
)

// translate returns a sentence in the interface's language. The English
// sentence is its own key; arabic holds the translations, and a test checks
// that none is missing.
func translate(l format.Lang, key string, args ...any) string {
	s := key
	if l == format.AR {
		if a, ok := arabic[key]; ok {
			s = a
		}
	}
	if len(args) == 0 {
		return s
	}
	parts := make([]any, len(args))
	for i, a := range args {
		parts[i] = isolate(l, fmt.Sprint(a))
	}
	return fmt.Sprintf(s, parts...)
}

// isolate keeps text of the other direction from reordering the words and
// punctuation around it.
func isolate(l format.Lang, s string) string {
	if strings.HasPrefix(s, "\u2066") || strings.HasPrefix(s, "\u2068") {
		return s
	}
	for _, r := range s {
		arabic := r >= 0x600 && r <= 0x6ff || r >= 0x750 && r <= 0x77f
		latin := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
		if arabic && l != format.AR || latin && l == format.AR {
			return "\u2068" + s + "\u2069"
		}
	}
	return s
}

// Arabic counts in words for one and two, with a plural for three to ten and a
// singular in another case from eleven on.
type noun struct {
	one, many                string // English
	ar1, ar2, few, sing, gen string
}

var nouns = map[string]noun{
	"invoice":  {"invoice", "invoices", "فاتورة واحدة", "فاتورتين", "فواتير", "فاتورة", "فاتورة"},
	"draft":    {"draft", "drafts", "مسودة واحدة", "مسودتين", "مسودات", "مسودة", "مسودة"},
	"document": {"document", "documents", "مستند واحد", "مستندان", "مستندات", "مستنداً", "مستند"},
	"client":   {"client", "clients", "عميل واحد", "عميلان", "عملاء", "عميلاً", "عميل"},
	"page":     {"page", "pages", "صفحة واحدة", "صفحتان", "صفحات", "صفحة", "صفحة"},
	"minute":   {"minute", "minutes", "دقيقة", "دقيقتين", "دقائق", "دقيقة", "دقيقة"},
	"day":      {"day", "days", "يوم", "يومين", "أيام", "يوماً", "يوم"},
	"week":     {"week", "weeks", "أسبوع", "أسبوعين", "أسابيع", "أسبوعاً", "أسبوع"},
	"month":    {"month", "months", "شهر", "شهرين", "أشهر", "شهراً", "شهر"},
	"quarter":  {"quarter", "quarters", "ربع سنة", "ربعي سنة", "أرباع سنة", "ربع سنة", "ربع سنة"},
	"year":     {"year", "years", "سنة", "سنتين", "سنوات", "سنة", "سنة"},
}

func count(loc format.Locale, n int, of string) string {
	w, num := nouns[of], loc.Int(n)
	if loc.Lang != format.AR {
		if n == 1 {
			return num + " " + w.one
		}
		return num + " " + w.many
	}
	switch {
	case n == 1:
		return w.ar1
	case n == 2:
		return w.ar2
	case n%100 >= 3 && n%100 <= 10:
		return num + " " + w.few
	case n%100 >= 11:
		return num + " " + w.sing
	}
	return num + " " + w.gen
}

func (c *req) count(n int, of string) string { return count(c.Loc, n, of) }

// every describes how often something repeats: "Every 2 weeks".
func every(loc format.Locale, frequency string, n int) string {
	unit := map[string]string{"weekly": "week", "monthly": "month", "quarterly": "quarter", "yearly": "year"}[frequency]
	if loc.Lang == format.AR {
		return "كل " + count(loc, n, unit)
	}
	if n == 1 {
		return "Every " + unit
	}
	return "Every " + count(loc, n, unit)
}

var statusNames = map[string]string{"draft": "Draft", "sent": "Sent", "partially_paid": "Part paid", "paid": "Paid", "overdue": "Overdue", "cancelled": "Cancelled"}

var kindNames = map[string]string{"invoice": "Invoice", "quote": "Quote", "credit_note": "Credit note"}

var roleNames = map[string]string{store.Admin: "Admin", store.Accountant: "Accountant", store.Viewer: "Viewer"}

var langNames = map[string]string{"en": "English", "ar": "Arabic", "en-ar": "English and Arabic", "ar-en": "Arabic and English"}

// methodName translates the usual ways to pay. Others are shown as typed.
func methodName(l format.Lang, m string) string {
	en, ar := doc.Method(m)
	return localName(l, en, ar)
}

// Entries of the activity log.
var actionNames = map[string]string{
	"invoice.created": "Created a draft", "invoice.updated": "Edited a draft", "invoice.deleted": "Deleted a draft", "invoice.sent": "Issued a document",
	"invoice.cancelled": "Cancelled a document", "invoice.converted": "Turned a quote into an invoice", "invoice.credited": "Issued a credit note",
	"invoice.signed": "Signed a document", "invoice.emailed": "Emailed a document", "payment.created": "Recorded a payment", "payment.deleted": "Removed a payment",
	"recurring.created": "Set up a recurring invoice", "client.created": "Added a client", "client.updated": "Edited a client", "client.deleted": "Deleted a client",
	"company.created": "Added the company", "settings.updated": "Changed the settings", "logo.updated": "Changed the logo", "logo.removed": "Removed the logo",
	"member.invited": "Invited someone", "member.joined": "Joined the team", "member.role": "Changed a role", "member.removed": "Removed someone from the team",
	"signature.updated": "Changed the certificate", "signature.removed": "Removed the certificate",
}

func actionName(l format.Lang, a string) string {
	if n := actionNames[a]; n != "" {
		return translate(l, n)
	}
	return a
}

// problems explains each rule that can be broken, and what to do about it.
var problems = map[store.Problem]string{
	store.EmailTaken:        "There is already an account with this email. Sign in instead.",
	store.LinkExpired:       "This link has expired or was already used.",
	store.OwnMembership:     "You cannot change your own role. Ask another admin.",
	store.LastAdmin:         "The team needs at least one admin",
	store.ClientHasInvoices: "This client has documents, so they stay in your records",
	store.NotDraft:          "This document is already issued, so it can no longer be edited",
	store.NotIssued:         "Issue the document first",
	store.AlreadyPaid:       "Remove the payments first, or give credit instead",
	store.OverBalance:       "That is more than is left to pay",
	store.OverCredit:        "That is more than can be credited",
	store.NotCreditable:     "There is nothing left to credit on this document",
	store.NotConvertible:    "Only a quote can be turned into an invoice",
	store.CreditPayment:     "This comes from a credit note. It cannot be removed here.",
	store.NoAmount:          "Enter an amount above zero",
	store.NoClient:          "Choose a client",
	store.NotRepeatable:     "Only an invoice can repeat",
	badDate:                 "Choose a date",
	noCertificate:           "Add a certificate in the settings first",
	badKey:                  "The saved certificate cannot be used. Replace it in the settings.",
	noEmail:                 "Enter an email address, such as name@company.com",
	mailFailed:              "The email could not be sent. The mail server's answer is in the server log.",
	mailOff:                 "Email is not set up on this server",
	pastStart:               "Choose today or a later date to start from",
	badLogo:                 "Choose a PNG, JPEG or WebP image of up to 2 MB",
}

// Package vat builds the QR payload used on simplified tax invoices in Saudi
// Arabia and the wider GCC.
package vat

import (
	"encoding/base64"
	"time"
	"unicode/utf8"

	"github.com/totti786/bayanat/internal/money"
)

// Payload is the base64 TLV record: seller, VAT number, time, total including
// VAT, and the VAT amount.
func Payload(seller, vatID, currency string, total, tax int64, issued time.Time) string {
	var b []byte
	for i, v := range []string{
		seller, vatID, issued.UTC().Format("2006-01-02T15:04:05.000Z"),
		money.Plain(total, currency), money.Plain(tax, currency),
	} {
		for len(v) > 255 { // the length field is one byte
			_, n := utf8.DecodeLastRuneInString(v)
			v = v[:len(v)-n]
		}
		b = append(b, byte(i+1), byte(len(v)))
		b = append(b, v...)
	}
	return base64.StdEncoding.EncodeToString(b)
}

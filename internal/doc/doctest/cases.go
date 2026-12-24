// Package doctest shapes the sample document into the cases that tend to break
// layouts.
package doctest

import (
	"strings"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/invoice"
)

// Cases names every variation Apply knows.
var Cases = []string{"plain", "busy", "long", "wide", "draft", "quote", "credit"}

// Apply reshapes a sample. It reports whether it knows the case.
func Apply(in *doc.Input, name string) bool {
	inv, org := in.Invoice, in.Org
	switch name {
	case "plain":
	case "busy": // everything switched on, part paid, eastern digits
		org.EasternDigits, org.HijriDates, org.AmountInWords = true, true, true
		inv.DiscountType, inv.DiscountValue = "percentage", 10
		inv.Payments = []invoice.Payment{{Amount: 250000, Method: "bank_transfer", Date: inv.IssueDate.AddDate(0, 0, 6), Reference: "TRX-88213"}, {Amount: 90050, Method: "cash", Date: inv.IssueDate.AddDate(0, 0, 9)}}
		inv.Notes, inv.NotesAr = "Support hours are 9:00 to 17:00, Sunday to Thursday. Please quote the invoice number with your transfer.", "ساعات الدعم من 9:00 إلى 17:00، من الأحد إلى الخميس. يرجى ذكر رقم الفاتورة عند التحويل."
	case "long": // many lines over several pages
		base := inv.Items
		for i := range 60 {
			it := base[i%3]
			if i%7 == 0 {
				it.Description = strings.Repeat("Long descriptions wrap over several lines without disturbing the figures beside them. ", 3)
				it.DescriptionAr = strings.Repeat("تلتف الأوصاف الطويلة على عدة أسطر دون أن تؤثر في الأرقام المجاورة لها. ", 3)
			}
			inv.Items = append(inv.Items, it)
		}
		inv.Notes = strings.Repeat("Terms apply. ", 60)
	case "wide": // large three-decimal amounts, long names, no tax number
		org.Name, org.NameAr = "Al Khaleej International Contracting and General Trading Company W.L.L.", "شركة الخليج الدولية للمقاولات والتجارة العامة ذ.م.م."
		inv.Currency = "KWD"
		inv.Status = invoice.Sent
		in.Now = inv.IssueDate.AddDate(0, 3, 0)
		org.LateFeePercent = 2
		for i := range inv.Items {
			inv.Items[i].UnitPrice *= 123457
		}
	case "draft":
		inv.Status, inv.Number, in.Preview = invoice.Draft, "", false
		inv.TaxRate, org.VATID = nil, ""
	case "quote":
		inv.Kind, inv.ExpiryDate, inv.DueDate, inv.Number = invoice.KindQuote, inv.DueDate, nil, "QUO-007"
	case "credit":
		inv.Kind, inv.DueDate, inv.Number = invoice.KindCreditNote, nil, "CN-003"
		inv.Items = []invoice.Item{{Title: "Refund for returned printer rolls", TitleAr: "استرداد قيمة لفات مرتجعة", Quantity: 1, UnitPrice: -30000}}
	default:
		return false
	}
	return true
}

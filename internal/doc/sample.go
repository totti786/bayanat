package doc

import (
	"time"

	"github.com/totti786/bayanat/internal/invoice"
)

// Sample is a made-up company and invoice, used to show styles before there is
// real data. An org passed in lends its name, colour and settings.
func Sample(style, lang string, org *invoice.Org) Input {
	f := func(v float64) *float64 { return &v }
	o := invoice.Org{
		Name: "Noor Trading Co.", NameAr: "شركة النور للتجارة",
		Address: "2140 King Fahd Road, Al Olaya\nRiyadh 12213, Saudi Arabia", AddressAr: "2140 طريق الملك فهد، حي العليا\nالرياض 12213، المملكة العربية السعودية",
		Email: "accounts@noor.example", Phone: "+966 11 555 0142", Website: "noor.example", VATID: "310122393500003",
		BankDetails: "Al Rajhi Bank\nIBAN SA03 8000 0000 6080 1016 7519", PaymentMethods: []string{"bank_transfer", "card"},
		DefaultCurrency: "SAR",
	}
	if org != nil {
		o = *org
		if o.VATID == "" {
			o.VATID = "310122393500003"
		}
	}
	cur := o.DefaultCurrency
	if cur == "" {
		cur = "SAR"
	}
	issue := time.Date(2026, 9, 17, 0, 0, 0, 0, time.UTC)
	due := issue.AddDate(0, 0, 30)
	unit := int64(1)
	if cur == "KWD" || cur == "BHD" || cur == "OMR" || cur == "JOD" {
		unit = 10
	}
	return Input{Org: &o, Now: issue, Preview: true, Invoice: &invoice.Invoice{
		Number: "INV-042", Lang: lang, Template: style, Currency: cur, Kind: invoice.KindInvoice, Status: invoice.Sent,
		IssueDate: issue, DueDate: &due, TaxName: "VAT", TaxRate: f(15), DiscountType: "none",
		Client: invoice.Client{Name: "Skyline Contracting", NameAr: "سكاي لاين للمقاولات", Address: "Prince Sultan Street, Jeddah 23431", AddressAr: "شارع الأمير سلطان، جدة 23431", TaxID: "300055184400003", Email: "ap@skyline.example"},
		Items: []invoice.Item{
			{Title: "Point of sale setup", TitleAr: "تجهيز نقاط البيع", Description: "Hardware, configuration and two days of training", DescriptionAr: "الأجهزة والإعداد ويومان من التدريب", Quantity: 1, UnitPrice: 680000 * unit},
			{Title: "Monthly support", TitleAr: "دعم فني شهري", Description: "September to November", DescriptionAr: "من سبتمبر إلى نوفمبر", Quantity: 3, UnitPrice: 95000 * unit},
			{Title: "Thermal printer rolls", TitleAr: "لفات طابعة حرارية", Quantity: 24, UnitPrice: 1250 * unit},
		},
	}}
}

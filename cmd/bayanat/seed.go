package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/totti786/bayanat/internal/invoice"
	"github.com/totti786/bayanat/internal/store"
	"github.com/totti786/bayanat/internal/web"
)

// seed makes a demo company with a year of invoices.
func seed(ctx context.Context, db *store.Store) error {
	if n, err := db.Users(ctx); err != nil {
		return err
	} else if n > 0 {
		return errors.New("the database already has accounts, so it is left alone")
	}
	const email, password = "demo@example.com", "bayanat-demo"
	hash, err := web.HashPassword(password)
	if err != nil {
		return err
	}
	u, err := db.SignUp(ctx, "Layla Haddad", email, hash, "Rawaq Studio", "en", "SAR")
	if err != nil {
		return err
	}
	by := store.Actor{ID: u.ID, Email: u.Email}
	companies, err := db.Companies(ctx, u.ID)
	if err != nil {
		return err
	}
	org, err := db.Org(ctx, companies[0].ID)
	if err != nil {
		return err
	}
	vat := 15.0
	org.NameAr, org.Address, org.AddressAr = "استوديو رواق", "2840 Prince Turki Road\nAl Khobar 34421, Saudi Arabia", "2840 طريق الأمير تركي\nالخبر 34421، المملكة العربية السعودية"
	org.Email, org.Phone, org.Website, org.VATID = "accounts@rawaq.example", "+966 13 555 0142", "rawaq.example", "310122393500003"
	org.BankDetails = "Rawaq Studio LLC\nIBAN SA03 8000 0000 6080 1016 7519"
	org.DefaultTaxName, org.DefaultTaxRate, org.DefaultTemplate, org.DefaultLang = "VAT", &vat, "classic", "en-ar"
	if err := db.UpdateOrg(ctx, by, org); err != nil {
		return err
	}

	clients := []*invoice.Client{
		{Name: "Najd Hospitality Group", NameAr: "مجموعة نجد للضيافة", Email: "ap@najd-hospitality.example", Phone: "+966 11 555 0178", Address: "King Fahd Road\nRiyadh 12271", AddressAr: "طريق الملك فهد\nالرياض 12271", TaxID: "300987654300003", Currency: "SAR", Language: "en-ar", PaymentTerms: 30},
		{Name: "Marsa Coffee Roasters", NameAr: "محمصة مرسى", Email: "hello@marsa.example", Phone: "+966 12 555 0110", Address: "Al Balad, Jeddah 22236", AddressAr: "البلد، جدة 22236", Currency: "SAR", Language: "ar", PaymentTerms: 14},
		{Name: "Falcon Bay Properties", NameAr: "فالكون باي العقارية", Email: "invoices@falconbay.example", Phone: "+971 4 555 0163", Address: "Dubai Marina, Dubai", AddressAr: "مرسى دبي، دبي", TaxID: "100234567800003", Currency: "AED", Language: "ar-en", PaymentTerms: 30},
		{Name: "Northwind Books", Email: "ledger@northwind.example", Phone: "+44 20 7946 0110", Address: "18 Museum Street\nLondon WC1A 1JX", Currency: "SAR", Language: "en", PaymentTerms: 14},
	}
	for _, c := range clients {
		c.OrgID = org.ID
		if err := db.SaveClient(ctx, by, c); err != nil {
			return err
		}
	}
	work := []store.Product{
		{Name: "Brand identity", NameAr: "هوية بصرية", Description: "Logo, colours, type and guidelines", UnitPrice: 1800000},
		{Name: "Website design", NameAr: "تصميم موقع إلكتروني", Description: "Up to ten pages in Arabic and English", UnitPrice: 2400000},
		{Name: "Photography day", NameAr: "يوم تصوير", Description: "One photographer, edited pictures within a week", UnitPrice: 350000},
		{Name: "Menu translation", NameAr: "ترجمة قائمة الطعام", UnitPrice: 12000},
		{Name: "Monthly care plan", NameAr: "خطة رعاية شهرية", Description: "Updates, backups and two hours of changes", UnitPrice: 140000},
	}
	for i := range work {
		work[i].OrgID = org.ID
		if err := db.SaveProduct(ctx, by, &work[i]); err != nil {
			return err
		}
	}
	ar := []string{"شعار وألوان وخطوط ودليل استخدام", "حتى عشر صفحات بالعربية والإنجليزية", "مصور واحد وصور معدّلة خلال أسبوع", "", "تحديثات ونسخ احتياطية وساعتا تعديلات"}

	today, _ := invoice.ParseDay(invoice.Today(time.Now()))
	styles := []string{"classic", "modern", "tax", "letterhead", "swiss", "heritage", "sidebar", "atelier"}
	type line struct {
		work int
		qty  float64
	}
	make := func(n, daysAgo int, client *invoice.Client, kind string, issue bool, lines ...line) (*invoice.Invoice, error) {
		inv := &invoice.Invoice{OrgID: org.ID, ClientID: client.ID, Kind: kind, Lang: client.Language, Currency: client.Currency, IssueDate: today.AddDate(0, 0, -daysAgo),
			TaxName: "VAT", TaxRate: &vat, DiscountType: "none", Template: styles[n%len(styles)], Status: invoice.Draft,
			Notes: "Thank you for working with us.", NotesAr: "شكراً لتعاملكم معنا."}
		due := inv.IssueDate.AddDate(0, 0, client.PaymentTerms)
		if kind == invoice.KindQuote {
			inv.ExpiryDate = &due
		} else {
			inv.DueDate = &due
		}
		for _, l := range lines {
			w := work[l.work]
			inv.Items = append(inv.Items, invoice.Item{Title: w.Name, TitleAr: w.NameAr, Description: w.Description, DescriptionAr: ar[l.work], Quantity: l.qty, UnitPrice: w.UnitPrice})
		}
		return inv, db.SaveInvoice(ctx, by, inv, issue)
	}
	pay := func(inv *invoice.Invoice, amount int64, after int, how string) error {
		d := inv.IssueDate.AddDate(0, 0, after)
		if d.After(today) {
			d = today
		}
		return db.AddPayment(ctx, by, org.ID, invoice.Payment{InvoiceID: inv.ID, Amount: amount, Method: how, Date: d, Reference: fmt.Sprintf("TRX-%05d", 88213+after*37)})
	}
	var last *invoice.Invoice
	for i := range 22 {
		days := 335 - i*15
		inv, err := make(i, days, clients[(i*3+i/4)%4], invoice.KindInvoice, true, line{i % 5, float64(1 + i%3)}, line{(i + 2) % 5, float64(1 + i%2)})
		if err != nil {
			return err
		}
		total := invoice.Compute(inv, 0, time.Now()).Total
		switch {
		case i == 15 || i >= 20: // left unpaid
		case i == 18:
			err = pay(inv, total/2, 9, "Card")
		default:
			err = pay(inv, total, 8+i%17, []string{"Bank transfer", "Card", "Cash"}[i%3])
		}
		if err != nil {
			return err
		}
		last = inv
	}
	if _, err := make(4, 3, clients[0], invoice.KindQuote, true, line{1, 1}, line{4, 12}); err != nil {
		return err
	}
	if _, err := make(1, 0, clients[1], invoice.KindInvoice, false, line{3, 24}, line{2, 1}); err != nil {
		return err
	}
	if err := db.AddRule(ctx, by, org.ID, last.ID, "monthly", 1, nil, today.AddDate(0, 1, 0)); err != nil {
		return err
	}
	fmt.Printf("Ready. Sign in as %s with the password %s\n", email, password)
	return nil
}

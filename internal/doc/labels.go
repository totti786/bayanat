package doc

import (
	"strings"

	"github.com/totti786/bayanat/internal/typeset"
)

// text is a phrase in the document's leading language, plus its counterpart
// when the document is bilingual.
type text struct{ A, B string }

func (t text) empty() bool { return t.A == "" }

var labels = map[string][2]string{
	"invoice":       {"Invoice", "فاتورة"},
	"taxInvoice":    {"Tax invoice", "فاتورة ضريبية"},
	"quote":         {"Quotation", "عرض سعر"},
	"creditNote":    {"Credit note", "إشعار دائن"},
	"taxCreditNote": {"Tax credit note", "إشعار دائن ضريبي"},

	"no.invoice":    {"Invoice number", "رقم الفاتورة"},
	"no.quote":      {"Quotation number", "رقم العرض"},
	"no.creditNote": {"Credit note number", "رقم الإشعار"},
	"issued":        {"Issue date", "تاريخ الإصدار"},
	"due":           {"Due date", "تاريخ الاستحقاق"},
	"expiry":        {"Valid until", "صالح حتى"},
	"currency":      {"Currency", "العملة"},

	"billTo":  {"Bill to", "فاتورة إلى"},
	"quoteTo": {"Prepared for", "مقدّم إلى"},
	"credit":  {"Credit to", "رصيد لصالح"},
	"from":    {"From", "من"},
	"seller":  {"Seller", "البائع"},
	"buyer":   {"Buyer", "المشتري"},
	"name":    {"Name", "الاسم"},
	"address": {"Address", "العنوان"},
	"email":   {"Email", "البريد الإلكتروني"},
	"phone":   {"Phone", "الهاتف"},
	"vatNo":   {"VAT number", "الرقم الضريبي"},

	"description": {"Description", "الوصف"},
	"qty":         {"Qty", "الكمية"},
	"price":       {"Unit price", "سعر الوحدة"},
	"rate":        {"Tax", "الضريبة"},
	"net":         {"Taxable", "الخاضع للضريبة"},
	"taxAmount":   {"Tax amount", "مبلغ الضريبة"},
	"amount":      {"Amount", "المبلغ"},
	"amountIncl":  {"Amount incl. tax", "المبلغ شامل الضريبة"},
	"lineTotal":   {"Total", "الإجمالي"},

	"subtotal":     {"Subtotal", "المجموع الفرعي"},
	"subtotalExcl": {"Subtotal excl. tax", "المجموع قبل الضريبة"},
	"discount":     {"Discount", "الخصم"},
	"tax":          {"Tax", "الضريبة"},
	"vat":          {"VAT", "ضريبة القيمة المضافة"},
	"salesTax":     {"Sales tax", "ضريبة المبيعات"},
	"total":        {"Total", "الإجمالي"},
	"totalCredit":  {"Total credit", "إجمالي الرصيد الدائن"},
	"paid":         {"Paid", "المدفوع"},
	"lateFee":      {"Late fee", "رسوم التأخير"},
	"balance":      {"Balance due", "الرصيد المستحق"},
	"amountDue":    {"Amount due", "المبلغ المستحق"},
	"inWords":      {"Amount in words", "المبلغ كتابةً"},

	"payments":  {"Payments received", "الدفعات المستلمة"},
	"date":      {"Date", "التاريخ"},
	"method":    {"Method", "طريقة الدفع"},
	"reference": {"Reference", "المرجع"},
	"payBy":     {"We accept", "طرق الدفع المقبولة"},
	"bank":      {"Payment details", "بيانات الدفع"},
	"notes":     {"Notes", "ملاحظات"},
	"thanks":    {"Thank you for your business", "شكراً لتعاملكم معنا"},
	"signature": {"Authorised signature", "التوقيع المعتمد"},
	"stamp":     {"Company stamp", "ختم الشركة"},
	"received":  {"Received by", "المستلم"},
	"detach":    {"Detach and return with your payment", "يُفصل ويُعاد مع الدفعة"},
	"continued": {"continued", "تابع"},
	"scan":      {"Scan to check the tax details", "امسح الرمز للتحقق من بيانات الضريبة"},

	"status.draft":          {"Draft", "مسودة"},
	"status.paid":           {"Paid", "مدفوعة"},
	"status.partially_paid": {"Partly paid", "مدفوعة جزئياً"},
	"status.overdue":        {"Overdue", "متأخرة السداد"},
	"status.cancelled":      {"Cancelled", "ملغاة"},
}

// Labels exposes a dictionary entry in English and Arabic.
func Labels(key string) (en, ar string) {
	v := labels[key]
	return v[0], v[1]
}

func (d *D) t(key string) text {
	v, ok := labels[key]
	if !ok {
		panic("doc: unknown label " + key)
	}
	return d.pair(v[0], v[1])
}

// pair picks the languages the document shows, falling back to whichever
// version exists.
func (d *D) pair(en, ar string) text {
	en, ar = strings.TrimSpace(en), strings.TrimSpace(ar)
	a, b := en, ar
	if d.ar {
		a, b = ar, en
	}
	if a == "" {
		a, b = b, ""
	}
	if !d.bi || a == b {
		b = ""
	}
	return text{a, b}
}

// method translates the built-in payment methods and passes custom ones through.
func (d *D) method(m string) text {
	if en, ar := Method(m); en != ar {
		return d.pair(en, ar)
	}
	return text{A: m}
}

// Common ways to pay, in both languages.
var methods = [][2]string{
	{"Bank transfer", "تحويل بنكي"}, {"Cash", "نقداً"}, {"Card", "بطاقة"}, {"Credit card", "بطاقة ائتمان"}, {"Debit card", "بطاقة خصم"}, {"Cheque", "شيك"}, {"Check", "شيك"},
	{"Bank deposit", "إيداع بنكي"}, {"Online payment", "دفع إلكتروني"}, {"Payment link", "رابط دفع"}, {"Mobile payment", "دفع بالجوال"}, {"Credit note", "إشعار دائن"}, {"Other", "أخرى"},
}

// Method names a way to pay in English and Arabic. One that is not known keeps
// the name it was given in both.
func Method(m string) (en, ar string) {
	plain := strings.ReplaceAll(strings.TrimSpace(m), "_", " ") // codes from the original app
	for _, v := range methods {
		if strings.EqualFold(plain, v[0]) || plain == v[1] {
			return v[0], v[1]
		}
	}
	return m, m
}

// taxName translates the common names people give their tax.
func (d *D) taxName() text {
	n := strings.TrimSpace(d.inv.TaxName)
	switch strings.ToLower(strings.ReplaceAll(n, ".", "")) {
	case "":
		if d.org.VATID != "" {
			return d.t("vat")
		}
		return d.t("tax")
	case "vat", "ضريبة القيمة المضافة", "القيمة المضافة":
		return d.t("vat")
	case "tax", "ضريبة", "الضريبة":
		return d.t("tax")
	case "sales tax", "ضريبة المبيعات", "ضريبة مبيعات":
		return d.t("salesTax")
	}
	return text{A: n}
}

func hasArabic(s string) bool { return typeset.HasArabic(s) }

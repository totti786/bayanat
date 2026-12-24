package format

import (
	"strings"

	"github.com/totti786/bayanat/internal/money"
)

// noun carries the forms a counted Arabic noun takes: one, two, three to ten,
// eleven to ninety-nine. fem flips the gender agreement of the numerals.
type noun struct {
	one, two, few, many string
	fem                 bool
}

type unit struct {
	ar     noun
	en, es string // singular, plural
}

type currencyWords struct{ major, minor unit }

var (
	riyal  = func(ar, arF, en string) unit { return masculine("ريال", "ريالات", ar, arF, en+" riyal") }
	dinar  = func(ar, arF, en string) unit { return masculine("دينار", "دنانير", ar, arF, en+" dinar") }
	dirham = func(ar, arF, en string) unit { return masculine("درهم", "دراهم", ar, arF, en+" dirham") }
	pound  = func(ar, arF, en string) unit { return masculine("جنيه", "جنيهات", ar, arF, en+" pound") }
	lira   = func(ar, en string) unit {
		return unit{noun{"ليرة " + ar + "ة", "ليرتان " + ar + "تان", "ليرات " + ar + "ة", "ليرةً " + ar + "ةً", true}, en, en + "s"}
	}

	fils    = unit{noun{"فلس", "فلسان", "فلوس", "فلساً", false}, "fils", "fils"}
	halala  = unit{noun{"هللة", "هللتان", "هللات", "هللةً", true}, "halala", "halalas"}
	baisa   = unit{noun{"بيسة", "بيستان", "بيسات", "بيسةً", true}, "baisa", "baisas"}
	piastre = unit{noun{"قرش", "قرشان", "قروش", "قرشاً", false}, "piastre", "piastres"}
	cent    = unit{noun{"سنت", "سنتان", "سنتات", "سنتاً", false}, "cent", "cents"}
	millime = unit{noun{"مليم", "مليمان", "مليمات", "مليماً", false}, "millime", "millimes"}
)

func masculine(n, plural, adj, adjF, en string) unit {
	return unit{noun{n + " " + adj, n + "ان " + adj + "ان", plural + " " + adjF, n + "اً " + adj + "اً", false}, en, en + "s"}
}

var currencies = map[string]currencyWords{
	"SAR": {riyal("سعودي", "سعودية", "Saudi"), halala},
	"QAR": {riyal("قطري", "قطرية", "Qatari"), unit{noun{"درهم", "درهمان", "دراهم", "درهماً", false}, "dirham", "dirhams"}},
	"OMR": {riyal("عماني", "عمانية", "Omani"), baisa},
	"AED": {dirham("إماراتي", "إماراتية", "UAE"), fils},
	"MAD": {dirham("مغربي", "مغربية", "Moroccan"), unit{noun{"سنتيم", "سنتيمان", "سنتيمات", "سنتيماً", false}, "centime", "centimes"}},
	"KWD": {dinar("كويتي", "كويتية", "Kuwaiti"), fils},
	"BHD": {dinar("بحريني", "بحرينية", "Bahraini"), fils},
	"JOD": {dinar("أردني", "أردنية", "Jordanian"), fils},
	"IQD": {dinar("عراقي", "عراقية", "Iraqi"), fils},
	"TND": {dinar("تونسي", "تونسية", "Tunisian"), millime},
	"EGP": {pound("مصري", "مصرية", "Egyptian"), piastre},
	"SYP": {lira("سوري", "Syrian pound"), piastre},
	"LBP": {lira("لبناني", "Lebanese pound"), piastre},
	"TRY": {lira("تركي", "Turkish lira"), unit{noun{"قرش", "قرشان", "قروش", "قرشاً", false}, "kuruş", "kuruş"}},
	"USD": {masculine("دولار", "دولارات", "أمريكي", "أمريكية", "US dollar"), cent},
	"GBP": {unit{noun{"جنيه إسترليني", "جنيهان إسترلينيان", "جنيهات إسترلينية", "جنيهاً إسترلينياً", false}, "pound sterling", "pounds sterling"},
		unit{noun{"بنس", "بنسان", "بنسات", "بنساً", false}, "penny", "pence"}},
	"EUR": {unit{noun{"يورو", "يورو", "يورو", "يورو", false}, "euro", "euros"}, cent},
}

// InWords spells an amount out, as cheques and formal invoices do. It returns
// "" for currencies whose names it does not know.
func (l Locale) InWords(minor int64, currency string) string {
	c, ok := currencies[strings.ToUpper(currency)]
	if !ok || minor < 0 || minor >= 1e14 {
		return ""
	}
	p := money.Pow10(currency)
	major, rest := minor/p, minor%p
	if l.Lang == AR {
		var parts []string
		if major > 0 || rest == 0 {
			parts = append(parts, countAR(major, c.major.ar))
		}
		if rest > 0 {
			parts = append(parts, countAR(rest, c.minor.ar))
		}
		return "فقط " + strings.Join(parts, " و") + " لا غير"
	}
	var parts []string
	if major > 0 || rest == 0 {
		parts = append(parts, countEN(major, c.major))
	}
	if rest > 0 {
		parts = append(parts, countEN(rest, c.minor))
	}
	s := strings.Join(parts, " and ") + " only"
	return strings.ToUpper(s[:1]) + s[1:]
}

func countEN(n int64, u unit) string {
	name := u.es
	if n == 1 {
		name = u.en
	}
	return wordsEN(n) + " " + name
}

var (
	onesEN = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
	tensEN = strings.Fields("- - twenty thirty forty fifty sixty seventy eighty ninety")
)

func wordsEN(n int64) string {
	switch {
	case n < 20:
		return onesEN[n]
	case n < 100:
		s := tensEN[n/10]
		if n%10 > 0 {
			s += "-" + onesEN[n%10]
		}
		return s
	case n < 1000:
		return joinEN(onesEN[n/100]+" hundred", n%100)
	}
	for _, sc := range []struct {
		v    int64
		name string
	}{{1e12, "trillion"}, {1e9, "billion"}, {1e6, "million"}, {1e3, "thousand"}} {
		if n >= sc.v {
			return joinEN(wordsEN(n/sc.v)+" "+sc.name, n%sc.v)
		}
	}
	return ""
}

func joinEN(head string, rest int64) string {
	if rest == 0 {
		return head
	}
	return head + " " + wordsEN(rest)
}

var (
	// Digits as counted against a feminine noun, then a masculine one.
	onesF = strings.Fields("صفر واحدة اثنتان ثلاث أربع خمس ست سبع ثمان تسع عشر")
	onesM = strings.Fields("صفر واحد اثنان ثلاثة أربعة خمسة ستة سبعة ثمانية تسعة عشرة")
	tens  = strings.Fields("- - عشرون ثلاثون أربعون خمسون ستون سبعون ثمانون تسعون")
	hunds = strings.Fields("- مئة مئتان ثلاثمئة أربعمئة خمسمئة ستمئة سبعمئة ثمانمئة تسعمئة")

	scales = []struct {
		v int64
		n noun
	}{
		{1e12, noun{"تريليون", "تريليونان", "تريليونات", "تريليوناً", false}},
		{1e9, noun{"مليار", "ملياران", "مليارات", "ملياراً", false}},
		{1e6, noun{"مليون", "مليونان", "ملايين", "مليوناً", false}},
		{1e3, noun{"ألف", "ألفان", "آلاف", "ألفاً", false}},
	}
)

// below1000 spells 1-999 agreeing with a noun of the given gender.
func below1000(n int64, fem bool) []string {
	var parts []string
	if h := n / 100; h > 0 {
		parts = append(parts, hunds[h])
	}
	ones := onesM
	if fem {
		ones = onesF
	}
	switch r := n % 100; {
	case r == 0:
	case r <= 10:
		if r == 8 && fem {
			parts = append(parts, "ثماني")
		} else {
			parts = append(parts, ones[r])
		}
	case r == 11 && fem:
		parts = append(parts, "إحدى عشرة")
	case r == 11:
		parts = append(parts, "أحد عشر")
	case r == 12 && fem:
		parts = append(parts, "اثنتا عشرة")
	case r == 12:
		parts = append(parts, "اثنا عشر")
	case r < 20 && fem:
		if r == 18 {
			parts = append(parts, "ثماني عشرة")
		} else {
			parts = append(parts, onesF[r-10]+" عشرة")
		}
	case r < 20:
		parts = append(parts, onesM[r-10]+" عشر")
	default:
		if u := r % 10; u == 1 && fem {
			parts = append(parts, "إحدى")
		} else if u == 8 && fem {
			parts = append(parts, "ثمانٍ")
		} else if u > 0 {
			parts = append(parts, ones[u])
		}
		parts = append(parts, tens[r/10])
	}
	return parts
}

// countAR spells n followed by the noun in the case the number calls for.
func countAR(n int64, u noun) string {
	switch n {
	case 0:
		return "صفر " + u.one
	case 1:
		if u.fem {
			return u.one + " واحدة"
		}
		return u.one + " واحد"
	case 2:
		return u.two
	}
	if r := n % 100; r == 1 || r == 2 {
		// 101 is "a hundred riyals and one riyal".
		return countAR(n-r, u) + " و" + countAR(r, u)
	}
	var parts []string
	rest := n
	for _, sc := range scales {
		if g := rest / sc.v; g > 0 {
			parts = append(parts, scaleAR(g, sc.n))
			rest %= sc.v
		}
	}
	parts = append(parts, below1000(rest, u.fem)...)
	name := u.many
	switch r := n % 100; {
	case r == 0:
		name = u.one
		last := &parts[len(parts)-1]
		for _, dual := range []string{"مئتان", "ألفان", "مليونان", "ملياران", "تريليونان"} {
			if strings.HasSuffix(*last, dual) { // duals drop their nun before a noun
				*last = strings.TrimSuffix(*last, "ن")
			}
		}
	case r <= 10:
		name = u.few
	}
	return strings.Join(parts, " و") + " " + name
}

func scaleAR(g int64, u noun) string {
	switch g {
	case 1:
		return u.one
	case 2:
		return u.two
	}
	if r := g % 100; r == 1 || r == 2 {
		return scaleAR(g-r, u) + " و" + scaleAR(r, u)
	}
	name := u.many
	switch r := g % 100; {
	case r == 0:
		name = u.one
	case r <= 10:
		name = u.few
	}
	parts := below1000(g, false)
	if g%100 == 0 {
		parts[len(parts)-1] = strings.Replace(parts[len(parts)-1], "مئتان", "مئتا", 1)
	}
	return strings.Join(parts, " و") + " " + name
}

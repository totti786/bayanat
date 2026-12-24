package format

import "testing"

func TestInWords(t *testing.T) {
	for _, c := range []struct {
		l    Locale
		v    int64
		cur  string
		want string
	}{
		{en, 123450, "SAR", "One thousand two hundred thirty-four Saudi riyals and fifty halalas only"},
		{en, 100, "USD", "One US dollar only"},
		{en, 0, "USD", "Zero US dollars only"},
		{en, 5, "GBP", "Five pence only"},
		{en, 1000000000, "AED", "Ten million UAE dirhams only"},
		{ar, 123450, "SAR", "فقط ألف ومئتان وأربعة وثلاثون ريالاً سعودياً وخمسون هللةً لا غير"},
		{ar, 100, "SAR", "فقط ريال سعودي واحد لا غير"},
		{ar, 200, "SAR", "فقط ريالان سعوديان لا غير"},
		{ar, 500, "SAR", "فقط خمسة ريالات سعودية لا غير"},
		{ar, 1100, "SAR", "فقط أحد عشر ريالاً سعودياً لا غير"},
		{ar, 10100, "SAR", "فقط مئة ريال سعودي وريال سعودي واحد لا غير"},
		{ar, 20000, "SAR", "فقط مئتا ريال سعودي لا غير"},
		{ar, 200000, "SAR", "فقط ألفا ريال سعودي لا غير"},
		{ar, 1150000, "SAR", "فقط أحد عشر ألفاً وخمسمئة ريال سعودي لا غير"},
		{ar, 345600700, "EGP", "فقط ثلاثة ملايين وأربعمئة وستة وخمسون ألفاً وسبعة جنيهات مصرية لا غير"},
		{ar, 1005, "KWD", "فقط دينار كويتي واحد وخمسة فلوس لا غير"},
		{ar, 300, "SYP", "فقط ثلاث ليرات سورية لا غير"},
		{ar, 2100, "TRY", "فقط إحدى وعشرون ليرةً تركيةً لا غير"},
	} {
		if got := c.l.InWords(c.v, c.cur); got != c.want {
			t.Errorf("%d %s\n got %s\nwant %s", c.v, c.cur, got, c.want)
		}
	}
	if got := en.InWords(100, "XYZ"); got != "" {
		t.Errorf("unknown currency = %q", got)
	}
}

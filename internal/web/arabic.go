package web

// arabic translates the interface. Sentences are written for someone reading
// in Arabic, not word for word.
var arabic = map[string]string{
	// Around the pages
	"Skip to content": "انتقل إلى المحتوى", "Menu": "القائمة", "Company": "الشركة", "Switch": "تبديل",
	"Overview": "نظرة عامة", "Invoices": "الفواتير", "Clients": "العملاء", "Catalog": "المنتجات", "Recurring": "الفواتير المتكررة", "Reports": "التقارير", "Styles": "التصاميم",
	"Notifications": "الإشعارات", "Settings": "الإعدادات", "Your account": "حسابك", "Privacy": "الخصوصية", "Terms": "الشروط", "Check a signature": "التحقق من توقيع",
	"Pages": "الصفحات", "Page %s of %s": "صفحة %s من %s", "Newer": "الأحدث", "Older": "الأقدم", "Search": "بحث", "Export CSV": "تصدير CSV", "Back": "رجوع", "Save": "حفظ", "Edit": "تعديل",
	"Delete": "حذف", "Remove": "إزالة", "Show": "عرض", "Change": "تغيير", "More": "المزيد", "All": "الكل", "Check the fields marked below": "راجع الحقول المحددة أدناه",

	// Words used in many places
	"Name": "الاسم", "Name in Arabic": "الاسم بالعربية", "Email": "البريد الإلكتروني", "Phone": "الهاتف", "Address": "العنوان", "Address in Arabic": "العنوان بالعربية", "Website": "الموقع الإلكتروني",
	"Tax number": "الرقم الضريبي", "Language": "اللغة", "Currency": "العملة", "Client": "العميل", "Status": "الحالة", "Number": "الرقم", "Total": "الإجمالي", "Type": "النوع", "Date": "التاريخ",
	"Amount": "المبلغ", "Paid": "مدفوع", "Balance": "المتبقي", "Tax": "الضريبة", "Price": "السعر", "Details": "التفاصيل", "Document": "المستند", "Documents": "المستندات", "Style": "التصميم",
	"Issued": "تاريخ الإصدار", "Due": "الاستحقاق", "Issue date": "تاريخ الإصدار", "Due date": "تاريخ الاستحقاق", "Valid until": "صالح حتى", "Month": "الشهر", "Role": "الدور", "From": "من", "To": "إلى",

	"Draft": "مسودة", "Sent": "مرسل", "Part paid": "مدفوع جزئياً", "Overdue": "متأخر", "Cancelled": "ملغي", "Unpaid": "غير مدفوع",
	"Invoice": "فاتورة", "Quote": "عرض سعر", "Credit note": "إشعار دائن", "Payment": "دفعة", "Credit": "رصيد دائن",
	"Admin": "مدير", "Accountant": "محاسب", "Viewer": "مشاهد",
	"English": "الإنجليزية", "Arabic": "العربية", "English and Arabic": "الإنجليزية والعربية", "Arabic and English": "العربية والإنجليزية",

	// Getting in
	"Sign in": "تسجيل الدخول", "Password": "كلمة المرور", "Forgot your password?": "نسيت كلمة المرور؟", "Create an account": "إنشاء حساب", "Create account": "إنشاء الحساب",
	"Already have an account? Sign in": "لديك حساب؟ سجّل الدخول", "Your name": "اسمك", "At least 8 characters": "8 أحرف على الأقل", "Company name": "اسم الشركة", "Currency you invoice in": "عملة فواتيرك",
	"Reset your password": "إعادة تعيين كلمة المرور", "Enter the email you sign in with and we will send you a link.": "أدخل البريد الذي تسجّل به الدخول وسنرسل إليك رابطاً.", "Send the link": "إرسال الرابط", "Back to sign in": "العودة إلى تسجيل الدخول",
	"If %s has an account, a link to choose a new password is on its way. It works for one hour.": "إن كان للبريد %s حساب، فسيصله رابط لاختيار كلمة مرور جديدة. يعمل الرابط ساعة واحدة.",
	"Nothing after a few minutes? Check the spam folder, or ask again.":                           "لم يصلك شيء بعد دقائق؟ راجع مجلد الرسائل غير المرغوبة، أو اطلب رابطاً آخر.",
	"This installation cannot send email, so ask whoever runs it to set a new password for you.":  "لا يمكن لهذا الخادم إرسال البريد، فاطلب من القائم عليه تعيين كلمة مرور جديدة لك.",
	"They can do it on the server with this command:":                                             "يمكن ذلك على الخادم بهذا الأمر:",
	"Choose a new password": "اختيار كلمة مرور جديدة", "New password": "كلمة المرور الجديدة", "Change password": "تغيير كلمة المرور", "Ask for a new link": "طلب رابط جديد",
	"This link has expired or was already used.": "انتهت صلاحية هذا الرابط أو سبق استخدامه.",
	"Join the team": "الانضمام إلى الفريق", "You are joining %s as %s.": "ستنضم إلى %s بدور %s.", "Your Bayanat password": "كلمة مرورك في بيانات", "You already have an account with this email": "لديك حساب بهذا البريد", "Join": "انضمام",
	"This invitation has expired or was already used. Ask for a new one.": "انتهت صلاحية هذه الدعوة أو سبق استخدامها. اطلب دعوة جديدة.",
	"The email or password is not right":                                  "البريد أو كلمة المرور غير صحيحة", "The password is not right": "كلمة المرور غير صحيحة",
	"Enter your name": "أدخل اسمك", "Enter your company's name": "أدخل اسم شركتك", "Use at least 8 characters": "استخدم 8 أحرف على الأقل",
	"There is already an account with this email. Sign in instead.": "يوجد حساب بهذا البريد. سجّل الدخول به.",
	"Password changed. Sign in with the new one.":                   "تغيّرت كلمة المرور. سجّل الدخول بالجديدة.", "Password changed. Other devices have been signed out.": "تغيّرت كلمة المرور، وسُجّل الخروج من الأجهزة الأخرى.",
	"Too many attempts. Try again in %s.": "محاولات كثيرة. حاول مجدداً خلال %s.",

	// Account and companies
	"Sign out": "تسجيل الخروج", "Change your password": "تغيير كلمة المرور", "Current password": "كلمة المرور الحالية", "You": "أنت", "Your companies": "شركاتك", "Add a company": "إضافة شركة", "Add company": "إضافة الشركة",
	"Each company has its own clients, numbering, logo and team.": "لكل شركة عملاؤها وترقيمها وشعارها وفريقها.",

	// Overview
	"New invoice": "فاتورة جديدة", "New quote": "عرض سعر جديد", "Three steps to your first invoice": "ثلاث خطوات إلى أول فاتورة", "Add your company details": "أضف بيانات شركتك",
	"Address, tax number and bank details appear on every document.": "يظهر العنوان والرقم الضريبي وبيانات البنك على كل مستند.", "Open settings": "فتح الإعدادات", "Choose a style": "اختر تصميماً",
	"See your own name on every design, in Arabic, English or both.": "شاهد اسم شركتك على كل تصميم، بالعربية أو الإنجليزية أو بهما معاً.", "See the styles": "عرض التصاميم", "Write an invoice": "اكتب فاتورة",
	"The preview beside the form is exactly what your client receives.": "المعاينة بجانب النموذج هي ما يصل إلى عميلك تماماً.",
	"Owed to you": "المستحق لك", "%s of it is late, on %s": "منها %s متأخرة على %s", "Nothing is late": "لا شيء متأخر", "Everything you issued is paid": "كل ما أصدرته مدفوع",
	"Amounts in %s are left out: no exchange rate is available right now.": "لا تشمل المبالغ بعملة %s لعدم توفر سعر صرف الآن.", "Converted to %s at today's rates": "محوّلة إلى %s بأسعار اليوم",
	"How late the money is": "مدة تأخر المبالغ", "Not due yet": "لم تستحق بعد", "1–30 days late": "متأخرة حتى 30 يوماً", "31–60 days late": "متأخرة من 31 إلى 60 يوماً", "Over 60 days late": "متأخرة أكثر من 60 يوماً",
	"Invoiced and received": "المفوتر والمحصّل", "Invoiced": "المفوتر", "Received": "المحصّل", "%s, last 12 months": "%s، آخر 12 شهراً", "Show as a table": "عرض كجدول",
	"Issue your first invoice and its month appears here.": "أصدر أول فاتورة ليظهر شهرها هنا.",
	"Needs your attention":                                 "يحتاج إلى متابعتك", "See all unpaid invoices": "عرض كل الفواتير غير المدفوعة", "No invoice is late or due within a week.": "لا توجد فاتورة متأخرة أو مستحقة خلال أسبوع.",
	"Who owes you": "المستحق على العملاء", "%s late": "متأخر %s", "Nobody, at the moment.": "لا أحد حالياً.", "Unfinished drafts": "مسودات لم تكتمل", "See all %s": "عرض الكل: %s",

	// Lists of documents
	"Number or client": "الرقم أو العميل", "All types": "كل الأنواع", "Nothing matches. Try another status or a shorter search.": "لا نتائج. جرّب حالة أخرى أو بحثاً أقصر.", "No documents yet.": "لا توجد مستندات بعد.", "Write the first invoice": "اكتب أول فاتورة",
	"%s left": "المتبقي %s",

	// One document
	"Issue": "إصدار", "Open PDF": "فتح PDF", "Download PDF": "تنزيل PDF",
	"A draft has no number yet. Issuing gives it the next one, and after that it can no longer be edited.": "ليس للمسودة رقم بعد. يمنحها الإصدار الرقم التالي، ولا يمكن تعديلها بعده.",
	"Quoted to": "مقدّم إلى", "Late fee (%s)": "رسوم التأخير (%s)", "Left to pay": "المتبقي للدفع",
	"Accepted?": "هل قُبل العرض؟", "Turn the quote into an invoice dated today. It keeps its number.": "حوّل العرض إلى فاتورة بتاريخ اليوم. يبقى الرقم نفسه.", "Turn into an invoice": "تحويل إلى فاتورة",
	"Send": "الإرسال", "Link for your client": "رابط لعميلك", "Copied": "تم النسخ", "Copy link": "نسخ الرابط", "Anyone with the link can view and download this document for 90 days.": "كل من لديه الرابط يستطيع عرض المستند وتنزيله مدة 90 يوماً.",
	"See what they see": "كما يراه العميل", "WhatsApp": "واتساب", "Email the PDF": "إرسال PDF بالبريد", "Add a note": "إضافة ملاحظة", "Send email": "إرسال البريد",
	"Payments": "المدفوعات", "Remove payment": "إزالة الدفعة", "None yet.": "لا يوجد بعد.", "Record a payment": "تسجيل دفعة", "Method": "الطريقة", "Reference": "المرجع", "Record payment": "تسجيل الدفعة",
	"Digital signature": "التوقيع الرقمي", "Signed on %s": "وُقّع في %s", "The PDF is kept exactly as it was signed. Later payments do not appear on it.": "يُحفظ ملف PDF كما وُقّع تماماً، فلا تظهر عليه الدفعات اللاحقة.",
	"Seal the PDF so your client can check that nothing was changed.":          "اختم ملف PDF ليتأكد عميلك من أنه لم يتغيّر.",
	"Add a certificate and your clients can check that a PDF is really yours.": "أضف شهادة ليتأكد عملاؤك من أن ملف PDF صادر عنك.",
	"Sign again": "إعادة التوقيع", "Sign the PDF": "توقيع PDF", "Add a certificate": "إضافة شهادة",
	"Copy into a new draft": "نسخ إلى مسودة جديدة", "Repeat on a schedule": "تكرار حسب جدول", "How often": "التكرار", "First invoice on": "أول فاتورة في", "Each one is issued with its own number on its date.": "تصدر كل فاتورة برقمها في تاريخها.", "Start repeating": "بدء التكرار",
	"Give credit": "منح رصيد", "Issues a credit note, tax included, and takes it off what the client owes. Up to %s.": "يصدر إشعاراً دائناً شاملاً الضريبة ويخصمه من المستحق على العميل. الحد الأعلى %s.", "Issue credit note": "إصدار الإشعار الدائن",
	"Cancel": "إلغاء", "It stays in your records under its number, marked as cancelled. This cannot be undone.": "يبقى في سجلاتك برقمه مع وسمه ملغياً. لا يمكن التراجع عن ذلك.", "Cancel this document": "إلغاء هذا المستند",
	"The draft is gone for good.": "تُحذف المسودة نهائياً.", "Delete draft": "حذف المسودة",

	"Issued. It now has a number and is ready to send.": "صدر المستند وأصبح له رقم، وهو جاهز للإرسال.", "Draft saved": "حُفظت المسودة", "Draft deleted": "حُذفت المسودة", "Cancelled. The number stays in your records.": "أُلغي المستند. يبقى رقمه في سجلاتك.",
	"Copied into a new draft": "نُسخ إلى مسودة جديدة", "The quote is now an invoice, dated today": "أصبح العرض فاتورة بتاريخ اليوم", "Credit note issued and applied to the invoice": "صدر الإشعار الدائن وطُبّق على الفاتورة",
	"Payment recorded": "سُجّلت الدفعة", "Payment removed": "أُزيلت الدفعة", "Signed. Everyone now gets the signed file.": "تم التوقيع. يحصل الجميع الآن على الملف الموقّع.", "Email sent": "أُرسل البريد",
	"The invoice will repeat on its own from now on": "ستتكرر الفاتورة تلقائياً من الآن",

	// The invoice form
	"Edit draft": "تعديل المسودة", "Choose a client": "اختر عميلاً", "Lines": "البنود", "Add a line": "إضافة بند", "Add from the catalog": "إضافة من المنتجات",
	"Tax and discount": "الضريبة والخصم", "Charge tax": "احتساب الضريبة", "Tax name": "اسم الضريبة", "Rate (%)": "النسبة (%)", "Prices already include tax": "الأسعار شاملة الضريبة", "Discount": "الخصم", "Counted as": "يُحسب", "Percentage": "نسبة مئوية",
	"Notes": "الملاحظات", "Note": "ملاحظة", "Note in Arabic": "ملاحظة بالعربية", "Save draft": "حفظ كمسودة", "Save and issue": "حفظ وإصدار", "Title": "البند", "Title in Arabic": "البند بالعربية", "Details in Arabic": "التفاصيل بالعربية",
	"Quantity": "الكمية", "Tax %": "الضريبة %", "same": "نفسها", "Move up": "نقل إلى أعلى", "Remove line": "إزالة البند", "including %s tax": "منها %s ضريبة", "And %s more": "ويليها %s",
	"This is before the issue date": "هذا التاريخ قبل تاريخ الإصدار", "Enter an amount, or leave it empty": "أدخل مبلغاً أو اترك الحقل فارغاً", "Enter a whole percentage from 0 to 100": "أدخل نسبة صحيحة من 0 إلى 100",
	"Enter a quantity above zero": "أدخل كمية أكبر من صفر", "Enter a price, such as 1,250.00": "أدخل سعراً، مثل 1,250.00", "Say what this line is for": "اكتب وصف هذا البند", "Some lines need fixing": "بعض البنود تحتاج إلى تصحيح", "Add at least one line": "أضف بنداً واحداً على الأقل",

	// Clients
	"New client": "عميل جديد", "Edit client": "تعديل العميل", "Contact": "التواصل", "Owes you": "المستحق عليه", "Name, email or tax number": "الاسم أو البريد أو الرقم الضريبي", "Nobody by that name. Try fewer letters.": "لا أحد بهذا الاسم. جرّب أحرفاً أقل.",
	"No clients yet.": "لا يوجد عملاء بعد.", "Add the first client": "أضف أول عميل", "Name and address": "الاسم والعنوان", "With the country code, so WhatsApp links work": "مع رمز الدولة لتعمل روابط واتساب",
	"How you invoice them": "طريقة إصدار فواتيره", "Days to pay": "مدة السداد بالأيام", "Save client": "حفظ العميل", "Nothing for this client yet.": "لا شيء لهذا العميل بعد.", "Statement of account": "كشف الحساب", "Entry": "القيد", "Charged": "مدين",
	"Account": "الحساب", "Nothing": "لا شيء", "Late": "متأخر", "Invoiced so far": "إجمالي الفواتير", "Pays within": "مدة السداد", "The client is gone for good.": "يُحذف العميل نهائياً.", "Delete client": "حذف العميل",
	"Enter a name": "أدخل اسماً", "Client saved": "حُفظ العميل", "Client deleted": "حُذف العميل",

	// Catalog
	"Add what you sell often, and put it on an invoice with one click.": "أضف ما تبيعه كثيراً لتضعه في الفاتورة بنقرة واحدة.", "Edit item": "تعديل المنتج", "Add an item": "إضافة منتج", "Price in %s": "السعر بعملة %s",
	"Remove from the catalog": "إزالة من المنتجات", "Invoices that already use it keep their lines.": "تبقى البنود في الفواتير التي استخدمته.", "Saved to the catalog": "حُفظ في المنتجات", "Removed from the catalog": "أُزيل من المنتجات",

	// Recurring
	"Next invoice": "الفاتورة التالية", "Missed on %s": "فاتت في %s", "Paused": "متوقف", "Last on %s": "آخرها في %s", "Issue now": "إصدار الآن", "Skip": "تخطٍّ", "Pause": "إيقاف مؤقت", "Resume": "استئناف", "Delete schedule": "حذف الجدول",
	"Nothing repeats yet. Open an invoice and choose “Repeat on a schedule”.": "لا يوجد تكرار بعد. افتح فاتورة واختر «تكرار حسب جدول».",
	"Paused. No new invoices until you resume.":                               "أُوقف مؤقتاً. لن تصدر فواتير حتى تستأنفه.", "Resumed": "استؤنف التكرار", "The schedule is deleted. Invoices already made stay.": "حُذف الجدول. تبقى الفواتير الصادرة.",

	// Reports
	"Invoices CSV": "الفواتير CSV", "Payments CSV": "المدفوعات CSV", "Clients CSV": "العملاء CSV", "This month": "هذا الشهر", "Last month": "الشهر الماضي", "This quarter": "هذا الربع", "Last quarter": "الربع الماضي", "This year": "هذه السنة", "Last year": "السنة الماضية",
	"Tax charged in %s": "الضريبة المحتسبة بعملة %s", "Rate": "النسبة", "Taxable": "الخاضع للضريبة", "No tax": "بلا ضريبة", "Credit notes": "الإشعارات الدائنة", "No invoices were issued in this period.": "لم تصدر فواتير في هذه الفترة.",
	"Discounts of %s were given on these invoices after tax, so they do not lower the taxable amount.":                                                  "مُنحت على هذه الفواتير خصومات بقيمة %s بعد الضريبة، فلا تخفّض المبلغ الخاضع لها.",
	"Counts issued invoices by issue date, paid or not. Drafts, quotes and cancelled documents are left out. Check with your accountant before filing.": "يشمل الفواتير الصادرة بحسب تاريخ الإصدار، مدفوعة كانت أم لا، دون المسودات وعروض الأسعار والملغاة. راجع محاسبك قبل تقديم الإقرار.",

	// Notifications and activity
	"Mark all as read": "تعليم الكل كمقروء", "Payments, recurring invoices and new team members show up here.": "تظهر هنا الدفعات والفواتير المتكررة وأعضاء الفريق الجدد.",
	"Activity": "سجل النشاط", "When": "الوقت", "Who": "المستخدم", "What": "الإجراء", "What your team does shows up here.": "يظهر هنا ما يقوم به فريقك.",
	"Created a draft": "أنشأ مسودة", "Edited a draft": "عدّل مسودة", "Deleted a draft": "حذف مسودة", "Issued a document": "أصدر مستنداً", "Cancelled a document": "ألغى مستنداً", "Turned a quote into an invoice": "حوّل عرض سعر إلى فاتورة", "Issued a credit note": "أصدر إشعاراً دائناً",
	"Signed a document": "وقّع مستنداً", "Emailed a document": "أرسل مستنداً بالبريد", "Recorded a payment": "سجّل دفعة", "Removed a payment": "أزال دفعة", "Set up a recurring invoice": "أعدّ فاتورة متكررة", "Added a client": "أضاف عميلاً", "Edited a client": "عدّل عميلاً", "Deleted a client": "حذف عميلاً",
	"Added the company": "أضاف الشركة", "Changed the settings": "غيّر الإعدادات", "Changed the logo": "غيّر الشعار", "Removed the logo": "أزال الشعار", "Invited someone": "دعا عضواً", "Joined the team": "انضم إلى الفريق", "Changed a role": "غيّر دوراً", "Removed someone from the team": "أزال عضواً من الفريق",
	"Changed the certificate": "غيّر الشهادة", "Removed the certificate": "أزال الشهادة",

	// Styles
	"Used for new documents": "مستخدم للمستندات الجديدة", "Use for new documents": "استخدامه للمستندات الجديدة", "A sample invoice in the %s style": "نموذج فاتورة بتصميم %s", "New documents will use this style": "ستستخدم المستندات الجديدة هذا التصميم",

	// Settings
	"Company and documents": "الشركة والمستندات", "Team": "الفريق", "Your company": "شركتك", "With it, invoices are titled “Tax invoice” and carry the tax authority QR code": "بوجوده تحمل الفواتير عنوان «فاتورة ضريبية» ورمز هيئة الضريبة",
	"Bank details": "بيانات البنك", "Shown under “Payment details”": "تظهر تحت «بيانات الدفع»", "New documents": "المستندات الجديدة", "Number prefix": "بادئة الرقم", "Next number": "الرقم التالي",
	"Raise it to continue from another system. It cannot go back.": "ارفعه لتكمل ترقيم نظام آخر. لا يمكن خفضه.", "How documents look": "مظهر المستندات", "Use our own colour": "استخدام لوننا الخاص", "Otherwise each style keeps its own": "وإلا يحتفظ كل تصميم بلونه", "Colour": "اللون",
	"Digits in Arabic": "الأرقام في العربية", "Add Hijri dates": "إضافة التاريخ الهجري", "By the Umm al-Qura calendar": "حسب تقويم أم القرى", "Write the total in words": "كتابة الإجمالي بالحروف", "Getting paid": "الدفع", "Payment methods": "طرق الدفع", "One per line": "واحدة في كل سطر",
	"Late fee (%)": "رسوم التأخير (%)", "Added once to what is left after the due date. 0 for none.": "تضاف مرة واحدة إلى المتبقي بعد تاريخ الاستحقاق. ضع 0 لإلغائها.", "Show the overview in": "عملة النظرة العامة", "Same as new documents": "كالمستندات الجديدة",
	"Save settings": "حفظ الإعدادات", "Logo": "الشعار", "Your logo": "شعارك", "PNG, JPEG or WebP, up to 2 MB": "PNG أو JPEG أو WebP حتى 2 ميغابايت", "Upload": "رفع", "Remove logo": "إزالة الشعار",
	"Settings saved": "حُفظت الإعدادات", "Logo updated": "حُدّث الشعار", "Logo removed": "أُزيل الشعار", "Use up to 10 letters, digits or dashes": "استخدم حتى 10 أحرف أو أرقام أو شرطات",
	"Choose a PNG, JPEG or WebP image of up to 2 MB": "اختر صورة PNG أو JPEG أو WebP حتى 2 ميغابايت",

	// Signature
	"Your certificate": "شهادتك", "Issued to": "صادرة إلى", "Issued by": "جهة الإصدار", "Yourself": "أنت", "Remove certificate": "إزالة الشهادة", "Documents already signed stay valid.": "تبقى المستندات الموقّعة صالحة.",
	"PDF readers will confirm that a file is unchanged, and note that they do not know the signer. For a name they recognise, use a certificate from a licensed authority.": "تؤكد برامج قراءة PDF أن الملف لم يتغيّر، وتنبّه إلى أنها لا تعرف الموقّع. ليظهر اسم معروف لديها استخدم شهادة من جهة مرخّصة.",
	"Create a certificate": "إنشاء شهادة", "Ready in a second and good for ten years. Clients can check on your page that a PDF is unchanged.": "جاهزة في ثانية وصالحة عشر سنوات. يستطيع العملاء التحقق من صفحتك أن ملف PDF لم يتغيّر.",
	"Use a certificate from an authority": "استخدام شهادة من جهة مرخّصة", "Certificate (PEM)": "الشهادة (PEM)", "Private key (PEM)": "المفتاح الخاص (PEM)", "Save certificate": "حفظ الشهادة",
	"The private key could not be read. Paste it in PEM form, without a password.": "تعذرت قراءة المفتاح الخاص. الصقه بصيغة PEM دون كلمة مرور.", "The certificate could not be read. Paste it in PEM form.": "تعذرت قراءة الشهادة. الصقها بصيغة PEM.",
	"This private key does not belong to this certificate.": "هذا المفتاح الخاص لا يخص هذه الشهادة.", "Certificate saved": "حُفظت الشهادة", "Certificate created. You can now sign documents.": "أُنشئت الشهادة. يمكنك الآن توقيع المستندات.",
	"Certificate removed. Signed documents stay valid.": "أُزيلت الشهادة. تبقى المستندات الموقّعة صالحة.",

	// Team
	"Members": "الأعضاء", "Remove from the team": "إزالة من الفريق", "Waiting to join": "بانتظار الانضمام", "Until %s": "حتى %s", "Withdraw": "سحب الدعوة", "Invite someone": "دعوة عضو", "Send this link to %s. It works for 7 days.": "أرسل هذا الرابط إلى %s. يعمل 7 أيام.",
	"Invitation link": "رابط الدعوة", "Creates and sends documents, records payments": "ينشئ المستندات ويرسلها ويسجّل المدفوعات", "Looks and downloads, changes nothing": "يعرض وينزّل دون أي تغيير", "Everything, including settings and the team": "كل شيء، بما فيه الإعدادات والفريق", "Invite": "دعوة",
	"They are already in the team": "هذا العضو في الفريق بالفعل", "Invitation withdrawn": "سُحبت الدعوة", "Role changed": "تغيّر الدور", "Removed from the team": "أُزيل من الفريق",

	// Shared documents and signatures
	"%s to pay": "%s للدفع", "by %s": "قبل %s", "Check the signature": "التحقق من التوقيع", "Print": "طباعة",
	"This file is unchanged": "هذا الملف لم يتغيّر", "Not one byte differs from what was signed.": "مطابق تماماً لما تم توقيعه.", "Signed by": "الموقّع", "Signed on": "تاريخ التوقيع",
	"The name is the one on the signer's certificate. Make sure you know the certificate is theirs.": "هذا هو الاسم المدوّن في شهادة الموقّع. تأكد من أن الشهادة تخصه.",
	"This file is not signed": "هذا الملف غير موقّع", "This document is not signed": "هذا المستند غير موقّع", "Nobody has sealed it, so changes cannot be detected.": "لم يختمه أحد، فلا يمكن كشف أي تغيير فيه.",
	"Do not trust this file": "لا تثق بهذا الملف", "It was changed after it was signed.": "تغيّر بعد توقيعه.", "Something was added after it was signed.": "أُضيف إليه شيء بعد توقيعه.", "Its signature is damaged and cannot be read.": "توقيعه تالف ولا يمكن قراءته.",
	"Choose a PDF file of up to 20 MB": "اختر ملف PDF حتى 20 ميغابايت", "Check your own copy of the PDF": "تحقق من نسختك من ملف PDF", "Choose the PDF you received": "اختر ملف PDF الذي وصلك", "Check the file": "التحقق من الملف", "Back to the document": "العودة إلى المستند",

	// Letters
	"Hello %s,": "مرحباً %s،", "Amount due: %s": "المبلغ المستحق: %s", "Amount due: %s, by %s": "المبلغ المستحق: %s، قبل %s", "Thank you": "شكراً لكم", "View it online": "عرض المستند",
	"Invoice %s from %s": "فاتورة %s من %s", "Quote %s from %s": "عرض سعر %s من %s", "Credit note %s from %s": "إشعار دائن %s من %s",
	"Your invoice %s from %s is attached.": "مرفق فاتورتكم %s من %s.", "Your quote %s from %s is attached.": "مرفق عرض السعر %s من %s.", "Your credit note %s from %s is attached.": "مرفق الإشعار الدائن %s من %s.",
	"Reset your Bayanat password": "إعادة تعيين كلمة مرورك في بيانات", "Someone asked to reset the password of your Bayanat account.": "طلب أحدهم إعادة تعيين كلمة مرور حسابك في بيانات.",
	"The link works for one hour. If it was not you, ignore this email and nothing changes.": "يعمل الرابط ساعة واحدة. إن لم تكن أنت فتجاهل الرسالة ولن يتغيّر شيء.",
	"Join %s on Bayanat": "انضم إلى %s في بيانات", "%s invited you to work on the invoices of %s.": "دعاك %s إلى العمل على فواتير %s.", "The invitation is open for 7 days.": "تبقى الدعوة مفتوحة 7 أيام.", "Accept the invitation": "قبول الدعوة",

	// What went wrong
	"Something is missing": "تعذر العرض", "There is nothing at this address": "لا يوجد شيء في هذا العنوان", "The link may be old, or the page may belong to another company you work with.": "قد يكون الرابط قديماً، أو تكون الصفحة لشركة أخرى تعمل معها.",
	"Your role does not allow this": "دورك لا يسمح بذلك", "Ask an admin of your company to do it, or to change your role.": "اطلب من مدير في شركتك القيام به أو تغيير دورك.", "That was a lot at once": "طلبات كثيرة دفعة واحدة",
	"That is too large": "الحجم أكبر من المسموح", "Send a smaller file, or fewer lines.": "أرسل ملفاً أصغر أو بنوداً أقل.", "You are signed out": "سُجّل خروجك", "Sign in and try again.": "سجّل الدخول وحاول مجدداً.",
	"Something went wrong on our side": "حدث خطأ من جهتنا", "Nothing was saved. Try again, and check the server log if it keeps happening.": "لم يُحفظ شيء. حاول مجدداً، وراجع سجل الخادم إن تكرر الخطأ.", "Go to the overview": "الذهاب إلى النظرة العامة",
	"Keep this under %s characters": "اجعله أقل من %s حرف", "Enter an email address, such as name@company.com": "أدخل بريداً إلكترونياً، مثل name@company.com", "Choose a date": "اختر تاريخاً", "Enter a whole number from %s to %s": "أدخل عدداً صحيحاً من %s إلى %s",
	"Enter a percentage from 0 to 100": "أدخل نسبة من 0 إلى 100", "Enter an amount above zero": "أدخل مبلغاً أكبر من صفر", "Use a three-letter currency code": "استخدم رمز عملة من ثلاثة أحرف",
	"You cannot change your own role. Ask another admin.": "لا يمكنك تغيير دورك. اطلب ذلك من مدير آخر.", "The team needs at least one admin": "يحتاج الفريق إلى مدير واحد على الأقل", "This client has documents, so they stay in your records": "لهذا العميل مستندات، فيبقى في سجلاتك",
	"This document is already issued, so it can no longer be edited": "صدر هذا المستند، فلا يمكن تعديله", "Issue the document first": "أصدر المستند أولاً", "Remove the payments first, or give credit instead": "أزل الدفعات أولاً أو امنح رصيداً بدلاً من ذلك",
	"That is more than is left to pay": "هذا أكبر من المتبقي للدفع", "That is more than can be credited": "هذا أكبر من الرصيد الممكن منحه", "There is nothing left to credit on this document": "لم يبق ما يمكن منح رصيد عنه في هذا المستند", "Only a quote can be turned into an invoice": "لا يُحوّل إلى فاتورة إلا عرض السعر",
	"This comes from a credit note. It cannot be removed here.": "هذه من إشعار دائن، ولا يمكن إزالتها هنا.", "Only an invoice can repeat": "لا تتكرر إلا الفواتير", "Add a certificate in the settings first": "أضف شهادة في الإعدادات أولاً",
	"The saved certificate cannot be used. Replace it in the settings.": "لا يمكن استخدام الشهادة المحفوظة. استبدلها في الإعدادات.", "The email could not be sent. The mail server's answer is in the server log.": "تعذر إرسال البريد. رد خادم البريد في سجل الخادم.",
	"Email is not set up on this server": "البريد غير مُعد على هذا الخادم", "Choose today or a later date to start from": "اختر اليوم أو تاريخاً لاحقاً للبدء",
}

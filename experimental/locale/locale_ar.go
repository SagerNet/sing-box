package locale

var localeAR = &Locale{
	Locale:                  "ar",
	DeprecatedMessage:       "أصبح استخدام %s مهملًا في sing-box %s، وستتم إزالته في sing-box %s. يُرجى مراجعة الوثائق للاطلاع على خطوات الترحيل.",
	DeprecatedMessageNoLink: "أصبح استخدام %s مهملًا في sing-box %s، وستتم إزالته في sing-box %s.",
	InsecureFeatureMessage:  "يُعد استخدام %s غير آمن في عميل sing-box الرسومي لنظام %s. لاستخدام هذه الميزة، فعّل الوضع غير الآمن في `الإعدادات - النواة - الوضع غير الآمن`.",
	ExternalPathFeature:     "يُعد الوصول إلى %s (خارج دليل العمل) غير آمن في عميل sing-box الرسومي لنظام %s. للسماح بذلك، فعّل الوضع غير الآمن في `الإعدادات - النواة - الوضع غير الآمن`.",
	TailscaleInitializing:   "جارٍ التهيئة",
	TailscaleInUse:          "قيد الاستخدام من قِبل مستخدم آخر",
	TailscaleNeedsLogin:     "يلزم تسجيل الدخول",
	TailscaleNeedsApproval:  "تلزم الموافقة",
	TailscaleStopped:        "متوقف",
	TailscaleStarting:       "جارٍ البدء",
	TailscaleRunning:        "قيد التشغيل",
	TaildropReceiving:       "جارٍ استلام %[1]s من %[2]s",
	TaildropReceived:        "تم استلام %[1]s من %[2]s",
	TaildropSendCanceled:    "ألغى المستلم إرسال %s",
	VPNConnecting:           "جارٍ الاتصال",
	VPNAuthentication:       "تلزم المصادقة",
	VPNConnected:            "متصل",
	VPNError:                "خطأ",
	Unknown:                 "غير معروف",
}

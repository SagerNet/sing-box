package locale

var localeUR = &Locale{
	Locale:                  "ur",
	DeprecatedMessage:       "sing-box %[2]s میں %[1]s کو فرسودہ قرار دیا گیا ہے اور sing-box %[3]s میں اسے ہٹا دیا جائے گا۔ منتقلی کے لیے دستاویزات دیکھیں۔",
	DeprecatedMessageNoLink: "sing-box %[2]s میں %[1]s کو فرسودہ قرار دیا گیا ہے اور sing-box %[3]s میں اسے ہٹا دیا جائے گا۔",
	InsecureFeatureMessage:  "%[2]s کے لیے sing-box کے گرافیکل کلائنٹ میں %[1]s کو غیر محفوظ سمجھا جاتا ہے۔ اسے استعمال کرنے کے لیے `ترتیبات - کور - غیر محفوظ موڈ` میں غیر محفوظ موڈ آن کریں۔",
	ExternalPathFeature:     "%[2]s کے لیے sing-box کے گرافیکل کلائنٹ میں %[1]s (ورکنگ ڈائریکٹری سے باہر) تک رسائی کو غیر محفوظ سمجھا جاتا ہے۔ اس کی اجازت دینے کے لیے `ترتیبات - کور - غیر محفوظ موڈ` میں غیر محفوظ موڈ آن کریں۔",
	TailscaleInitializing:   "تیار کیا جا رہا ہے",
	TailscaleInUse:          "کسی دوسرے صارف کے زیر استعمال",
	TailscaleNeedsLogin:     "لاگ ان درکار ہے",
	TailscaleNeedsApproval:  "منظوری درکار ہے",
	TailscaleStopped:        "رکا ہوا",
	TailscaleStarting:       "شروع ہو رہا ہے",
	TailscaleRunning:        "چل رہا ہے",
	TaildropReceiving:       "%[2]s سے %[1]s وصول کیا جا رہا ہے",
	TaildropReceived:        "%[2]s سے %[1]s موصول ہوا",
	TaildropSendCanceled:    "وصول کنندہ نے %s بھیجنا منسوخ کر دیا",
	VPNConnecting:           "منسلک ہو رہا ہے",
	VPNAuthentication:       "تصدیق درکار ہے",
	VPNConnected:            "منسلک",
	VPNError:                "خرابی",
	Unknown:                 "نامعلوم",
}

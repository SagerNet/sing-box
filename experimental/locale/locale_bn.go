package locale

var localeBN = &Locale{
	Locale:                  "bn",
	DeprecatedMessage:       "sing-box %[2]s-এ %[1]s অপ্রচলিত ঘোষণা করা হয়েছে এবং sing-box %[3]s-এ এটি সরিয়ে ফেলা হবে। মাইগ্রেশনের জন্য ডকুমেন্টেশন দেখুন।",
	DeprecatedMessageNoLink: "sing-box %[2]s-এ %[1]s অপ্রচলিত ঘোষণা করা হয়েছে এবং sing-box %[3]s-এ এটি সরিয়ে ফেলা হবে।",
	InsecureFeatureMessage:  "%[2]s-এর জন্য sing-box গ্রাফিক্যাল ক্লায়েন্টে %[1]s অনিরাপদ হিসেবে বিবেচিত। এটি ব্যবহার করতে `সেটিংস - কোর - অনিরাপদ মোড`-এ অনিরাপদ মোড চালু করুন।",
	ExternalPathFeature:     "%[2]s-এর জন্য sing-box গ্রাফিক্যাল ক্লায়েন্টে %[1]s (ওয়ার্কিং ডিরেক্টরির বাইরে) অ্যাক্সেস করা অনিরাপদ হিসেবে বিবেচিত। এর অনুমতি দিতে `সেটিংস - কোর - অনিরাপদ মোড`-এ অনিরাপদ মোড চালু করুন।",
	TailscaleInitializing:   "প্রস্তুত করা হচ্ছে",
	TailscaleInUse:          "অন্য ব্যবহারকারী ব্যবহার করছেন",
	TailscaleNeedsLogin:     "লগইন প্রয়োজন",
	TailscaleNeedsApproval:  "অনুমোদন প্রয়োজন",
	TailscaleStopped:        "বন্ধ",
	TailscaleStarting:       "শুরু হচ্ছে",
	TailscaleRunning:        "চলছে",
	TaildropReceiving:       "%[2]s থেকে %[1]s গ্রহণ করা হচ্ছে",
	TaildropReceived:        "%[2]s থেকে %[1]s গ্রহণ করা হয়েছে",
	TaildropSendCanceled:    "প্রাপক %s পাঠানো বাতিল করেছেন",
	VPNConnecting:           "সংযোগ করা হচ্ছে",
	VPNAuthentication:       "প্রমাণীকরণ প্রয়োজন",
	VPNConnected:            "সংযুক্ত",
	VPNError:                "ত্রুটি",
	Unknown:                 "অজানা",
}

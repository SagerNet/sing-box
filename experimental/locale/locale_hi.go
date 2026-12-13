package locale

var localeHI = &Locale{
	Locale:                  "hi",
	DeprecatedMessage:       "sing-box %[2]s में %[1]s को अप्रचलित कर दिया गया है और sing-box %[3]s में इसे हटा दिया जाएगा। माइग्रेशन के लिए दस्तावेज़ देखें।",
	DeprecatedMessageNoLink: "sing-box %[2]s में %[1]s को अप्रचलित कर दिया गया है और sing-box %[3]s में इसे हटा दिया जाएगा।",
	InsecureFeatureMessage:  "%[2]s के लिए sing-box के ग्राफ़िकल क्लाइंट में %[1]s को असुरक्षित माना जाता है। इसका उपयोग करने के लिए `सेटिंग्ज़ - कोर - असुरक्षित मोड` में असुरक्षित मोड चालू करें।",
	ExternalPathFeature:     "%[2]s के लिए sing-box के ग्राफ़िकल क्लाइंट में %[1]s (वर्किंग डायरेक्टरी के बाहर) तक पहुँच को असुरक्षित माना जाता है। इसकी अनुमति देने के लिए `सेटिंग्ज़ - कोर - असुरक्षित मोड` में असुरक्षित मोड चालू करें।",
	TailscaleInitializing:   "इनिशियलाइज़ किया जा रहा है",
	TailscaleInUse:          "किसी अन्य उपयोगकर्ता द्वारा उपयोग में",
	TailscaleNeedsLogin:     "लॉग इन आवश्यक",
	TailscaleNeedsApproval:  "स्वीकृति आवश्यक",
	TailscaleStopped:        "रुका हुआ",
	TailscaleStarting:       "शुरू हो रहा है",
	TailscaleRunning:        "चल रहा है",
	TaildropReceiving:       "%[2]s से %[1]s प्राप्त किया जा रहा है",
	TaildropReceived:        "%[2]s से %[1]s प्राप्त हुआ",
	TaildropSendCanceled:    "प्राप्तकर्ता ने %s भेजना रद्द कर दिया",
	VPNConnecting:           "कनेक्ट हो रहा है",
	VPNAuthentication:       "प्रमाणीकरण आवश्यक",
	VPNConnected:            "कनेक्ट किया गया",
	VPNError:                "त्रुटि",
	Unknown:                 "अज्ञात",
}

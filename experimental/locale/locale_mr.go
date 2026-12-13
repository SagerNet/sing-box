package locale

var localeMR = &Locale{
	Locale:                  "mr",
	DeprecatedMessage:       "sing-box %[2]s मध्ये %[1]s कालबाह्य करण्यात आले आहे आणि sing-box %[3]s मध्ये ते काढून टाकले जाईल. स्थलांतरासाठी दस्तऐवजीकरण पहा.",
	DeprecatedMessageNoLink: "sing-box %[2]s मध्ये %[1]s कालबाह्य करण्यात आले आहे आणि sing-box %[3]s मध्ये ते काढून टाकले जाईल.",
	InsecureFeatureMessage:  "%[2]s साठीच्या sing-box ग्राफिकल क्लायंटमध्ये %[1]s असुरक्षित मानले जाते. ते वापरण्यासाठी `सेटिंग्ज - कोअर - असुरक्षित मोड` मध्ये असुरक्षित मोड सुरू करा.",
	ExternalPathFeature:     "%[2]s साठीच्या sing-box ग्राफिकल क्लायंटमध्ये %[1]s (कार्यरत डिरेक्टरीबाहेर) मध्ये प्रवेश असुरक्षित मानला जातो. त्याला परवानगी देण्यासाठी `सेटिंग्ज - कोअर - असुरक्षित मोड` मध्ये असुरक्षित मोड सुरू करा.",
	TailscaleInitializing:   "तयारी करत आहे",
	TailscaleInUse:          "दुसऱ्या वापरकर्त्याद्वारे वापरात",
	TailscaleNeedsLogin:     "लॉग इन आवश्यक",
	TailscaleNeedsApproval:  "मंजुरी आवश्यक",
	TailscaleStopped:        "थांबवले",
	TailscaleStarting:       "सुरू होत आहे",
	TailscaleRunning:        "चालू आहे",
	TaildropReceiving:       "%[2]s कडून %[1]s प्राप्त होत आहे",
	TaildropReceived:        "%[2]s कडून %[1]s प्राप्त झाले",
	TaildropSendCanceled:    "प्राप्तकर्त्याने %s पाठवणे रद्द केले",
	VPNConnecting:           "कनेक्ट होत आहे",
	VPNAuthentication:       "प्रमाणीकरण आवश्यक",
	VPNConnected:            "कनेक्ट केले",
	VPNError:                "त्रुटी",
	Unknown:                 "अज्ञात",
}

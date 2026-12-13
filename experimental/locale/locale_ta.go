package locale

var localeTA = &Locale{
	Locale:                  "ta",
	DeprecatedMessage:       "sing-box %[2]s இல் %[1]s காலாவதியானதாக அறிவிக்கப்பட்டுள்ளது, sing-box %[3]s இல் இது அகற்றப்படும். இடம்பெயர்வுக்கு ஆவணங்களைப் பார்க்கவும்.",
	DeprecatedMessageNoLink: "sing-box %[2]s இல் %[1]s காலாவதியானதாக அறிவிக்கப்பட்டுள்ளது, sing-box %[3]s இல் இது அகற்றப்படும்.",
	InsecureFeatureMessage:  "%[2]s க்கான sing-box வரைகலை கிளையண்ட்டில் %[1]s பாதுகாப்பற்றதாகக் கருதப்படுகிறது. இதைப் பயன்படுத்த `அமைப்புகள் - கோர் - பாதுகாப்பற்ற பயன்முறை` இல் பாதுகாப்பற்ற பயன்முறையை இயக்கவும்.",
	ExternalPathFeature:     "%[2]s க்கான sing-box வரைகலை கிளையண்ட்டில் %[1]s ஐ (பணி கோப்பகத்திற்கு வெளியே) அணுகுவது பாதுகாப்பற்றதாகக் கருதப்படுகிறது. இதை அனுமதிக்க `அமைப்புகள் - கோர் - பாதுகாப்பற்ற பயன்முறை` இல் பாதுகாப்பற்ற பயன்முறையை இயக்கவும்.",
	TailscaleInitializing:   "துவக்கப்படுகிறது",
	TailscaleInUse:          "வேறொரு பயனரால் பயன்படுத்தப்படுகிறது",
	TailscaleNeedsLogin:     "உள்நுழைவு தேவை",
	TailscaleNeedsApproval:  "ஒப்புதல் தேவை",
	TailscaleStopped:        "நிறுத்தப்பட்டது",
	TailscaleStarting:       "தொடங்குகிறது",
	TailscaleRunning:        "இயங்குகிறது",
	TaildropReceiving:       "%[2]s இடமிருந்து %[1]s பெறப்படுகிறது",
	TaildropReceived:        "%[2]s இடமிருந்து %[1]s பெறப்பட்டது",
	TaildropSendCanceled:    "பெறுநர் %s அனுப்புவதை ரத்துசெய்தார்",
	VPNConnecting:           "இணைக்கிறது",
	VPNAuthentication:       "அங்கீகாரம் தேவை",
	VPNConnected:            "இணைக்கப்பட்டது",
	VPNError:                "பிழை",
	Unknown:                 "தெரியவில்லை",
}

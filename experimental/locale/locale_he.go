package locale

var localeHE = &Locale{
	Locale:                  "he",
	DeprecatedMessage:       "התכונה %s הוצאה משימוש ב-sing-box %s ותוסר ב-sing-box %s. הנחיות למעבר זמינות בתיעוד.",
	DeprecatedMessageNoLink: "התכונה %s הוצאה משימוש ב-sing-box %s ותוסר ב-sing-box %s.",
	InsecureFeatureMessage:  "התכונה %s נחשבת לא מאובטחת בלקוח הגרפי של sing-box עבור %s. כדי להשתמש בה, יש להפעיל את מצב לא מאובטח ב-`הגדרות - ליבה - מצב לא מאובטח`.",
	ExternalPathFeature:     "גישה אל %s (מחוץ לתיקיית העבודה) נחשבת לא מאובטחת בלקוח הגרפי של sing-box עבור %s. כדי לאפשר אותה, יש להפעיל את מצב לא מאובטח ב-`הגדרות - ליבה - מצב לא מאובטח`.",
	TailscaleInitializing:   "מתבצע אתחול",
	TailscaleInUse:          "בשימוש על ידי משתמש אחר",
	TailscaleNeedsLogin:     "נדרשת התחברות",
	TailscaleNeedsApproval:  "נדרש אישור",
	TailscaleStopped:        "נעצר",
	TailscaleStarting:       "מתבצעת הפעלה",
	TailscaleRunning:        "פועל",
	TaildropReceiving:       "מתקבל %[1]s מ-%[2]s",
	TaildropReceived:        "%[1]s התקבל מ-%[2]s",
	TaildropSendCanceled:    "השליחה של %s בוטלה על ידי הנמען",
	VPNConnecting:           "מתבצעת התחברות",
	VPNAuthentication:       "נדרש אימות",
	VPNConnected:            "מחובר",
	VPNError:                "שגיאה",
	Unknown:                 "לא ידוע",
}

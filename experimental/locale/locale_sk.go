package locale

var localeSK = &Locale{
	Locale:                  "sk",
	DeprecatedMessage:       "Používanie %s je v sing-box %s zastarané a v sing-box %s bude odstránené. Postup migrácie nájdete v dokumentácii.",
	DeprecatedMessageNoLink: "Používanie %s je v sing-box %s zastarané a v sing-box %s bude odstránené.",
	InsecureFeatureMessage:  "Používanie %s sa v grafickom klientovi sing-box pre %s považuje za nezabezpečené. Ak chcete túto funkciu používať, zapnite nezabezpečený režim v `Nastavenia - Jadro - Nezabezpečený režim`.",
	ExternalPathFeature:     "Prístup k %s (mimo pracovného adresára) sa v grafickom klientovi sing-box pre %s považuje za nezabezpečený. Ak ho chcete povoliť, zapnite nezabezpečený režim v `Nastavenia - Jadro - Nezabezpečený režim`.",
	TailscaleInitializing:   "Inicializácia",
	TailscaleInUse:          "Používa iný používateľ",
	TailscaleNeedsLogin:     "Vyžaduje sa prihlásenie",
	TailscaleNeedsApproval:  "Vyžaduje sa schválenie",
	TailscaleStopped:        "Zastavené",
	TailscaleStarting:       "Spúšťanie",
	TailscaleRunning:        "Beží",
	TaildropReceiving:       "Prijímanie %[1]s od %[2]s",
	TaildropReceived:        "Prijaté %[1]s od %[2]s",
	TaildropSendCanceled:    "Príjemca zrušil odosielanie %s",
	VPNConnecting:           "Pripájanie",
	VPNAuthentication:       "Vyžaduje sa overenie",
	VPNConnected:            "Pripojené",
	VPNError:                "Chyba",
	Unknown:                 "Neznáme",
}

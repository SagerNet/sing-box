package locale

var localeCS = &Locale{
	Locale:                  "cs",
	DeprecatedMessage:       "Použití %s je v sing-box %s zastaralé a v sing-box %s bude odstraněno. Postup migrace najdete v dokumentaci.",
	DeprecatedMessageNoLink: "Použití %s je v sing-box %s zastaralé a v sing-box %s bude odstraněno.",
	InsecureFeatureMessage:  "Použití %s je v grafickém klientovi sing-box pro %s považováno za nezabezpečené. Chcete-li tuto funkci používat, zapněte nezabezpečený režim v `Nastavení - Jádro - Nezabezpečený režim`.",
	ExternalPathFeature:     "Přístup k %s (mimo pracovní adresář) je v grafickém klientovi sing-box pro %s považován za nezabezpečený. Chcete-li jej povolit, zapněte nezabezpečený režim v `Nastavení - Jádro - Nezabezpečený režim`.",
	TailscaleInitializing:   "Inicializace",
	TailscaleInUse:          "Používá jiný uživatel",
	TailscaleNeedsLogin:     "Vyžaduje přihlášení",
	TailscaleNeedsApproval:  "Vyžaduje schválení",
	TailscaleStopped:        "Zastaveno",
	TailscaleStarting:       "Spouštění",
	TailscaleRunning:        "Běží",
	TaildropReceiving:       "Přijímání %[1]s od %[2]s",
	TaildropReceived:        "Přijato %[1]s od %[2]s",
	TaildropSendCanceled:    "Příjemce zrušil odesílání %s",
	VPNConnecting:           "Připojování",
	VPNAuthentication:       "Vyžaduje ověření",
	VPNConnected:            "Připojeno",
	VPNError:                "Chyba",
	Unknown:                 "Neznámé",
}

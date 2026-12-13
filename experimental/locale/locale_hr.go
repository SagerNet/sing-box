package locale

var localeHR = &Locale{
	Locale:                  "hr",
	DeprecatedMessage:       "Upotreba %s zastarjela je od sing-box %s i bit će uklonjena u sing-box %s. Upute za migraciju potražite u dokumentaciji.",
	DeprecatedMessageNoLink: "Upotreba %s zastarjela je od sing-box %s i bit će uklonjena u sing-box %s.",
	InsecureFeatureMessage:  "Upotreba %s smatra se nesigurnom u grafičkom klijentu sing-box za %s. Da biste koristili ovu značajku, uključite nesigurni način u `Postavke - Jezgra - Nesiguran način`.",
	ExternalPathFeature:     "Pristup %s (izvan radnog direktorija) smatra se nesigurnim u grafičkom klijentu sing-box za %s. Da biste ga dopustili, uključite nesigurni način u `Postavke - Jezgra - Nesiguran način`.",
	TailscaleInitializing:   "Inicijalizacija",
	TailscaleInUse:          "Koristi drugi korisnik",
	TailscaleNeedsLogin:     "Potrebna prijava",
	TailscaleNeedsApproval:  "Potrebno odobrenje",
	TailscaleStopped:        "Zaustavljeno",
	TailscaleStarting:       "Pokretanje",
	TailscaleRunning:        "Radi",
	TaildropReceiving:       "Primanje %[1]s od %[2]s",
	TaildropReceived:        "Primljeno %[1]s od %[2]s",
	TaildropSendCanceled:    "Primatelj je otkazao slanje %s",
	VPNConnecting:           "Povezivanje",
	VPNAuthentication:       "Potrebna autentifikacija",
	VPNConnected:            "Povezano",
	VPNError:                "Pogreška",
	Unknown:                 "Nepoznato",
}

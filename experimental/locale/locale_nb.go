package locale

var localeNB = &Locale{
	Locale:                  "nb",
	DeprecatedMessage:       "%s er avviklet i sing-box %s og blir fjernet i sing-box %s. Se dokumentasjonen for veiledning om migrering.",
	DeprecatedMessageNoLink: "%s er avviklet i sing-box %s og blir fjernet i sing-box %s.",
	InsecureFeatureMessage:  "Bruk av %s anses som usikker i den grafiske klienten for sing-box på %s. Slå på usikker modus i `Innstillinger - Kjerne - Usikker modus` for å bruke funksjonen.",
	ExternalPathFeature:     "Tilgang til %s (utenfor arbeidsmappen) anses som usikker i den grafiske klienten for sing-box på %s. Slå på usikker modus i `Innstillinger - Kjerne - Usikker modus` for å tillate dette.",
	TailscaleInitializing:   "Initialiserer",
	TailscaleInUse:          "I bruk av en annen bruker",
	TailscaleNeedsLogin:     "Krever pålogging",
	TailscaleNeedsApproval:  "Krever godkjenning",
	TailscaleStopped:        "Stoppet",
	TailscaleStarting:       "Starter",
	TailscaleRunning:        "Kjører",
	TaildropReceiving:       "Mottar %[1]s fra %[2]s",
	TaildropReceived:        "%[1]s mottatt fra %[2]s",
	TaildropSendCanceled:    "Sending av %s ble avbrutt av mottakeren",
	VPNConnecting:           "Kobler til",
	VPNAuthentication:       "Krever autentisering",
	VPNConnected:            "Tilkoblet",
	VPNError:                "Feil",
	Unknown:                 "Ukjent",
}

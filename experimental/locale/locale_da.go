package locale

var localeDA = &Locale{
	Locale:                  "da",
	DeprecatedMessage:       "%s er udfaset i sing-box %s og fjernes i sing-box %s. Se dokumentationen for at få vejledning i migrering.",
	DeprecatedMessageNoLink: "%s er udfaset i sing-box %s og fjernes i sing-box %s.",
	InsecureFeatureMessage:  "Brug af %s betragtes som usikker i den grafiske klient til sing-box på %s. Slå usikker tilstand til i `Indstillinger - Kerne - Usikker tilstand` for at bruge funktionen.",
	ExternalPathFeature:     "Adgang til %s (uden for arbejdsmappen) betragtes som usikker i den grafiske klient til sing-box på %s. Slå usikker tilstand til i `Indstillinger - Kerne - Usikker tilstand` for at tillade det.",
	TailscaleInitializing:   "Initialiserer",
	TailscaleInUse:          "Bruges af en anden bruger",
	TailscaleNeedsLogin:     "Kræver login",
	TailscaleNeedsApproval:  "Afventer godkendelse",
	TailscaleStopped:        "Stoppet",
	TailscaleStarting:       "Starter",
	TailscaleRunning:        "Kører",
	TaildropReceiving:       "Modtager %[1]s fra %[2]s",
	TaildropReceived:        "%[1]s modtaget fra %[2]s",
	TaildropSendCanceled:    "Afsendelse af %s annulleret af modtageren",
	VPNConnecting:           "Opretter forbindelse",
	VPNAuthentication:       "Kræver godkendelse",
	VPNConnected:            "Forbundet",
	VPNError:                "Fejl",
	Unknown:                 "Ukendt",
}

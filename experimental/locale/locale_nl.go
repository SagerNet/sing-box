package locale

var localeNL = &Locale{
	Locale:                  "nl",
	DeprecatedMessage:       "%s is verouderd sinds sing-box %s en wordt verwijderd in sing-box %s. Raadpleeg de documentatie voor migratie-instructies.",
	DeprecatedMessageNoLink: "%s is verouderd sinds sing-box %s en wordt verwijderd in sing-box %s.",
	InsecureFeatureMessage:  "%s wordt als onveilig beschouwd in de grafische client van sing-box voor %s. Schakel de onveilige modus in via `Instellingen - Kern - Onveilige modus` om dit te gebruiken.",
	ExternalPathFeature:     "Toegang tot %s (buiten de werkmap) wordt als onveilig beschouwd in de grafische client van sing-box voor %s. Schakel de onveilige modus in via `Instellingen - Kern - Onveilige modus` om dit toe te staan.",
	TailscaleInitializing:   "Initialiseren",
	TailscaleInUse:          "In gebruik door een andere gebruiker",
	TailscaleNeedsLogin:     "Inloggen vereist",
	TailscaleNeedsApproval:  "Goedkeuring vereist",
	TailscaleStopped:        "Gestopt",
	TailscaleStarting:       "Starten",
	TailscaleRunning:        "Actief",
	TaildropReceiving:       "%[1]s wordt ontvangen van %[2]s",
	TaildropReceived:        "%[1]s ontvangen van %[2]s",
	TaildropSendCanceled:    "Verzenden van %s geannuleerd door ontvanger",
	VPNConnecting:           "Verbinden",
	VPNAuthentication:       "Verificatie vereist",
	VPNConnected:            "Verbonden",
	VPNError:                "Fout",
	Unknown:                 "Onbekend",
}

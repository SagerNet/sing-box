package locale

var localeRO = &Locale{
	Locale:                  "ro",
	DeprecatedMessage:       "Utilizarea %s este învechită începând cu sing-box %s și va fi eliminată în sing-box %s. Consultați documentația pentru instrucțiuni de migrare.",
	DeprecatedMessageNoLink: "Utilizarea %s este învechită începând cu sing-box %s și va fi eliminată în sing-box %s.",
	InsecureFeatureMessage:  "Utilizarea %s este considerată nesigură în clientul grafic sing-box pentru %s. Pentru a folosi această funcție, activați modul nesecurizat din `Configurări - Nucleu - Mod nesecurizat`.",
	ExternalPathFeature:     "Accesul la %s (în afara directorului de lucru) este considerat nesigur în clientul grafic sing-box pentru %s. Pentru a-l permite, activați modul nesecurizat din `Configurări - Nucleu - Mod nesecurizat`.",
	TailscaleInitializing:   "Se inițializează",
	TailscaleInUse:          "Folosit de alt utilizator",
	TailscaleNeedsLogin:     "Necesită conectare",
	TailscaleNeedsApproval:  "Necesită aprobare",
	TailscaleStopped:        "Oprit",
	TailscaleStarting:       "Se pornește",
	TailscaleRunning:        "Rulează",
	TaildropReceiving:       "Se primește %[1]s de la %[2]s",
	TaildropReceived:        "%[1]s primit de la %[2]s",
	TaildropSendCanceled:    "Trimiterea %s a fost anulată de destinatar",
	VPNConnecting:           "Se conectează",
	VPNAuthentication:       "Necesită autentificare",
	VPNConnected:            "Conectat",
	VPNError:                "Eroare",
	Unknown:                 "Necunoscut",
}

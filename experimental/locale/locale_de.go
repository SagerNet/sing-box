package locale

var localeDE = &Locale{
	Locale:                  "de",
	DeprecatedMessage:       "%s ist seit sing-box %s veraltet und wird in sing-box %s entfernt. Informationen zur Migration findest du in der Dokumentation.",
	DeprecatedMessageNoLink: "%s ist seit sing-box %s veraltet und wird in sing-box %s entfernt.",
	InsecureFeatureMessage:  "%s gilt im grafischen Client von sing-box für %s als unsicher. Aktiviere den unsicheren Modus unter `Einstellungen - Kern - Unsicherer Modus`, um diese Funktion zu verwenden.",
	ExternalPathFeature:     "Der Zugriff auf %s (außerhalb des Arbeitsverzeichnisses) gilt im grafischen Client von sing-box für %s als unsicher. Aktiviere den unsicheren Modus unter `Einstellungen - Kern - Unsicherer Modus`, um ihn zu erlauben.",
	TailscaleInitializing:   "Wird initialisiert",
	TailscaleInUse:          "Von anderem Benutzer verwendet",
	TailscaleNeedsLogin:     "Anmeldung erforderlich",
	TailscaleNeedsApproval:  "Genehmigung erforderlich",
	TailscaleStopped:        "Gestoppt",
	TailscaleStarting:       "Wird gestartet",
	TailscaleRunning:        "Läuft",
	TaildropReceiving:       "%[1]s wird von %[2]s empfangen",
	TaildropReceived:        "%[1]s von %[2]s empfangen",
	TaildropSendCanceled:    "Senden von %s vom Empfänger abgebrochen",
	VPNConnecting:           "Verbindung wird hergestellt",
	VPNAuthentication:       "Authentifizierung erforderlich",
	VPNConnected:            "Verbunden",
	VPNError:                "Fehler",
	Unknown:                 "Unbekannt",
}

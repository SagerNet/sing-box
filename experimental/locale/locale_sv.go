package locale

var localeSV = &Locale{
	Locale:                  "sv",
	DeprecatedMessage:       "Stödet för %s är utfasat i sing-box %s och tas bort i sing-box %s. Läs dokumentationen för migreringsanvisningar.",
	DeprecatedMessageNoLink: "Stödet för %s är utfasat i sing-box %s och tas bort i sing-box %s.",
	InsecureFeatureMessage:  "Användning av %s anses vara osäker i den grafiska klienten för sing-box på %s. Aktivera osäkert läge under `Inställningar - Kärna - Osäkert läge` för att använda funktionen.",
	ExternalPathFeature:     "Åtkomst till %s (utanför arbetskatalogen) anses vara osäker i den grafiska klienten för sing-box på %s. Aktivera osäkert läge under `Inställningar - Kärna - Osäkert läge` för att tillåta det.",
	TailscaleInitializing:   "Initierar",
	TailscaleInUse:          "Används av en annan användare",
	TailscaleNeedsLogin:     "Inloggning krävs",
	TailscaleNeedsApproval:  "Godkännande krävs",
	TailscaleStopped:        "Stoppad",
	TailscaleStarting:       "Startar",
	TailscaleRunning:        "Körs",
	TaildropReceiving:       "Tar emot %[1]s från %[2]s",
	TaildropReceived:        "%[1]s mottagen från %[2]s",
	TaildropSendCanceled:    "Mottagaren avbröt sändningen av %s",
	VPNConnecting:           "Ansluter",
	VPNAuthentication:       "Autentisering krävs",
	VPNConnected:            "Ansluten",
	VPNError:                "Fel",
	Unknown:                 "Okänd",
}

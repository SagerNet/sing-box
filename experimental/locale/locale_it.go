package locale

var localeIT = &Locale{
	Locale:                  "it",
	DeprecatedMessage:       "L’uso di %s è deprecato da sing-box %s e verrà rimosso in sing-box %s. Consulta la documentazione per le istruzioni sulla migrazione.",
	DeprecatedMessageNoLink: "L’uso di %s è deprecato da sing-box %s e verrà rimosso in sing-box %s.",
	InsecureFeatureMessage:  "L’uso di %s è considerato non sicuro nel client grafico di sing-box per %s. Per utilizzare questa funzionalità, attiva la modalità non sicura in `Impostazioni - Core - Modalità non sicura`.",
	ExternalPathFeature:     "L’accesso a %s (al di fuori della directory di lavoro) è considerato non sicuro nel client grafico di sing-box per %s. Per consentirlo, attiva la modalità non sicura in `Impostazioni - Core - Modalità non sicura`.",
	TailscaleInitializing:   "Inizializzazione",
	TailscaleInUse:          "In uso da un altro utente",
	TailscaleNeedsLogin:     "Accesso richiesto",
	TailscaleNeedsApproval:  "Approvazione richiesta",
	TailscaleStopped:        "Interrotto",
	TailscaleStarting:       "Avvio",
	TailscaleRunning:        "In esecuzione",
	TaildropReceiving:       "Ricezione di %[1]s da %[2]s",
	TaildropReceived:        "%[1]s ricevuto da %[2]s",
	TaildropSendCanceled:    "Invio di %s annullato dal destinatario",
	VPNConnecting:           "Connessione in corso",
	VPNAuthentication:       "Autenticazione richiesta",
	VPNConnected:            "Connesso",
	VPNError:                "Errore",
	Unknown:                 "Sconosciuto",
}

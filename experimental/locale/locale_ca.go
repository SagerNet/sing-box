package locale

var localeCA = &Locale{
	Locale:                  "ca",
	DeprecatedMessage:       "L’ús de %s és obsolet des de sing-box %s i s’eliminarà a sing-box %s. Consulta la documentació per saber com fer la migració.",
	DeprecatedMessageNoLink: "L’ús de %s és obsolet des de sing-box %s i s’eliminarà a sing-box %s.",
	InsecureFeatureMessage:  "L’ús de %s es considera insegur al client gràfic de sing-box per a %s. Per utilitzar aquesta funció, activa el mode no segur a `Configuració - Nucli - Mode no segur`.",
	ExternalPathFeature:     "L’accés a %s (fora del directori de treball) es considera insegur al client gràfic de sing-box per a %s. Per permetre’l, activa el mode no segur a `Configuració - Nucli - Mode no segur`.",
	TailscaleInitializing:   "Inicialitzant",
	TailscaleInUse:          "En ús per un altre usuari",
	TailscaleNeedsLogin:     "Cal iniciar sessió",
	TailscaleNeedsApproval:  "Cal aprovació",
	TailscaleStopped:        "Aturat",
	TailscaleStarting:       "Iniciant",
	TailscaleRunning:        "En execució",
	TaildropReceiving:       "S’està rebent %[1]s de %[2]s",
	TaildropReceived:        "S’ha rebut %[1]s de %[2]s",
	TaildropSendCanceled:    "El destinatari ha cancel·lat l’enviament de %s",
	VPNConnecting:           "Connectant",
	VPNAuthentication:       "Cal autenticació",
	VPNConnected:            "Connectat",
	VPNError:                "Error",
	Unknown:                 "Desconegut",
}

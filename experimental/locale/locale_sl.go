package locale

var localeSL = &Locale{
	Locale:                  "sl",
	DeprecatedMessage:       "Uporaba %s je od sing-box %s opuščena in bo v sing-box %s odstranjena. Navodila za selitev najdete v dokumentaciji.",
	DeprecatedMessageNoLink: "Uporaba %s je od sing-box %s opuščena in bo v sing-box %s odstranjena.",
	InsecureFeatureMessage:  "Uporaba %s v grafičnem odjemalcu sing-box za %s velja za nevarno. Če želite to funkcijo uporabljati, vklopite nevarni način v `Nastavitve - Jedro - Nevarni način`.",
	ExternalPathFeature:     "Dostop do %s (zunaj delovnega imenika) v grafičnem odjemalcu sing-box za %s velja za nevaren. Če ga želite dovoliti, vklopite nevarni način v `Nastavitve - Jedro - Nevarni način`.",
	TailscaleInitializing:   "Inicializacija",
	TailscaleInUse:          "V uporabi drugega uporabnika",
	TailscaleNeedsLogin:     "Potrebna je prijava",
	TailscaleNeedsApproval:  "Potrebna je odobritev",
	TailscaleStopped:        "Ustavljeno",
	TailscaleStarting:       "Zagon",
	TailscaleRunning:        "Se izvaja",
	TaildropReceiving:       "Prejemanje %[1]s od %[2]s",
	TaildropReceived:        "Prejeto %[1]s od %[2]s",
	TaildropSendCanceled:    "Prejemnik je preklical pošiljanje %s",
	VPNConnecting:           "Povezovanje",
	VPNAuthentication:       "Potrebno je preverjanje pristnosti",
	VPNConnected:            "Povezano",
	VPNError:                "Napaka",
	Unknown:                 "Neznano",
}

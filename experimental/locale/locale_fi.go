package locale

var localeFI = &Locale{
	Locale:                  "fi",
	DeprecatedMessage:       "%s on vanhentunut sing-boxin versiossa %s, ja se poistetaan sing-boxin versiossa %s. Katso siirto-ohjeet dokumentaatiosta.",
	DeprecatedMessageNoLink: "%s on vanhentunut sing-boxin versiossa %s, ja se poistetaan sing-boxin versiossa %s.",
	InsecureFeatureMessage:  "%s katsotaan suojaamattomaksi sing-boxin graafisessa %s-asiakasohjelmassa. Jos haluat käyttää sitä, laita suojaamaton tila päälle kohdassa `Asetukset - Ydin - Suojaamaton tila`.",
	ExternalPathFeature:     "Pääsy kohteeseen %s (työhakemiston ulkopuolella) katsotaan suojaamattomaksi sing-boxin graafisessa %s-asiakasohjelmassa. Jos haluat sallia sen, laita suojaamaton tila päälle kohdassa `Asetukset - Ydin - Suojaamaton tila`.",
	TailscaleInitializing:   "Alustetaan",
	TailscaleInUse:          "Toisen käyttäjän käytössä",
	TailscaleNeedsLogin:     "Vaatii kirjautumisen",
	TailscaleNeedsApproval:  "Vaatii hyväksynnän",
	TailscaleStopped:        "Pysäytetty",
	TailscaleStarting:       "Käynnistetään",
	TailscaleRunning:        "Käynnissä",
	TaildropReceiving:       "Vastaanotetaan %[1]s lähettäjältä %[2]s",
	TaildropReceived:        "%[1]s vastaanotettu lähettäjältä %[2]s",
	TaildropSendCanceled:    "Vastaanottaja perui kohteen %s lähettämisen",
	VPNConnecting:           "Yhdistetään",
	VPNAuthentication:       "Vaatii todennuksen",
	VPNConnected:            "Yhdistetty",
	VPNError:                "Virhe",
	Unknown:                 "Tuntematon",
}

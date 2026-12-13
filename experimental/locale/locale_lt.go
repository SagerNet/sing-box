package locale

var localeLT = &Locale{
	Locale:                  "lt",
	DeprecatedMessage:       "%s naudojimas nebepalaikomas nuo sing-box %s ir bus pašalintas sing-box %s versijoje. Migravimo instrukcijas rasite dokumentacijoje.",
	DeprecatedMessageNoLink: "%s naudojimas nebepalaikomas nuo sing-box %s ir bus pašalintas sing-box %s versijoje.",
	InsecureFeatureMessage:  "%s naudojimas laikomas nesaugiu sing-box grafinėje kliento programoje, skirtoje %s. Norėdami naudoti šią funkciją, įjunkite nesaugų režimą skiltyje `Nustatymai - Branduolys - Nesaugus režimas`.",
	ExternalPathFeature:     "Prieiga prie %s (už darbinio katalogo ribų) laikoma nesaugia sing-box grafinėje kliento programoje, skirtoje %s. Norėdami ją leisti, įjunkite nesaugų režimą skiltyje `Nustatymai - Branduolys - Nesaugus režimas`.",
	TailscaleInitializing:   "Inicijuojama",
	TailscaleInUse:          "Naudoja kitas naudotojas",
	TailscaleNeedsLogin:     "Reikia prisijungti",
	TailscaleNeedsApproval:  "Reikia patvirtinimo",
	TailscaleStopped:        "Sustabdyta",
	TailscaleStarting:       "Paleidžiama",
	TailscaleRunning:        "Veikia",
	TaildropReceiving:       "Gaunama %[1]s iš %[2]s",
	TaildropReceived:        "Gauta %[1]s iš %[2]s",
	TaildropSendCanceled:    "Gavėjas atšaukė %s siuntimą",
	VPNConnecting:           "Jungiamasi",
	VPNAuthentication:       "Reikia autentifikavimo",
	VPNConnected:            "Prisijungta",
	VPNError:                "Klaida",
	Unknown:                 "Nežinoma",
}

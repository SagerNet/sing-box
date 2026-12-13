package locale

var localeHU = &Locale{
	Locale:                  "hu",
	DeprecatedMessage:       "A(z) %s a sing-box %s verziója óta elavult, és a sing-box %s verziójában eltávolításra kerül. A migrációval kapcsolatban tekintse meg a dokumentációt.",
	DeprecatedMessageNoLink: "A(z) %s a sing-box %s verziója óta elavult, és a sing-box %s verziójában eltávolításra kerül.",
	InsecureFeatureMessage:  "A(z) %s használata nem biztonságosnak minősül a sing-box %s rendszerre készült grafikus kliensében. A használatához kapcsolja be a nem biztonságos módot a `Beállítások - Mag - Nem biztonságos mód` menüpontban.",
	ExternalPathFeature:     "A(z) %s (a munkakönyvtáron kívül) elérése nem biztonságosnak minősül a sing-box %s rendszerre készült grafikus kliensében. Az engedélyezéséhez kapcsolja be a nem biztonságos módot a `Beállítások - Mag - Nem biztonságos mód` menüpontban.",
	TailscaleInitializing:   "Inicializálás",
	TailscaleInUse:          "Másik felhasználó használja",
	TailscaleNeedsLogin:     "Bejelentkezés szükséges",
	TailscaleNeedsApproval:  "Jóváhagyás szükséges",
	TailscaleStopped:        "Leállítva",
	TailscaleStarting:       "Indítás",
	TailscaleRunning:        "Fut",
	TaildropReceiving:       "%[1]s fogadása a következőtől: %[2]s",
	TaildropReceived:        "%[1]s megérkezett a következőtől: %[2]s",
	TaildropSendCanceled:    "A címzett megszakította a(z) %s küldését",
	VPNConnecting:           "Csatlakozás",
	VPNAuthentication:       "Hitelesítés szükséges",
	VPNConnected:            "Csatlakoztatva",
	VPNError:                "Hiba",
	Unknown:                 "Ismeretlen",
}

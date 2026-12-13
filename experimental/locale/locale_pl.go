package locale

var localePL = &Locale{
	Locale:                  "pl",
	DeprecatedMessage:       "Użycie %s jest przestarzałe od sing-box %s i zostanie usunięte w sing-box %s. Instrukcje migracji znajdziesz w dokumentacji.",
	DeprecatedMessageNoLink: "Użycie %s jest przestarzałe od sing-box %s i zostanie usunięte w sing-box %s.",
	InsecureFeatureMessage:  "Użycie %s jest uznawane za niezabezpieczone w kliencie graficznym sing-box dla systemu %s. Aby korzystać z tej funkcji, włącz tryb niezabezpieczony w `Ustawienia - Rdzeń - Tryb niezabezpieczony`.",
	ExternalPathFeature:     "Dostęp do %s (poza katalogiem roboczym) jest uznawany za niezabezpieczony w kliencie graficznym sing-box dla systemu %s. Aby na to zezwolić, włącz tryb niezabezpieczony w `Ustawienia - Rdzeń - Tryb niezabezpieczony`.",
	TailscaleInitializing:   "Inicjowanie",
	TailscaleInUse:          "Używane przez innego użytkownika",
	TailscaleNeedsLogin:     "Wymagane logowanie",
	TailscaleNeedsApproval:  "Wymagane zatwierdzenie",
	TailscaleStopped:        "Zatrzymano",
	TailscaleStarting:       "Uruchamianie",
	TailscaleRunning:        "Działa",
	TaildropReceiving:       "Odbieranie %[1]s od %[2]s",
	TaildropReceived:        "Odebrano %[1]s od %[2]s",
	TaildropSendCanceled:    "Odbiorca anulował wysyłanie %s",
	VPNConnecting:           "Łączenie",
	VPNAuthentication:       "Wymagane uwierzytelnienie",
	VPNConnected:            "Połączono",
	VPNError:                "Błąd",
	Unknown:                 "Nieznane",
}

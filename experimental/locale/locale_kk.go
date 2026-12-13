package locale

var localeKK = &Locale{
	Locale:                  "kk",
	DeprecatedMessage:       "%s sing-box %s нұсқасынан бастап ескірген және sing-box %s нұсқасында жойылады. Көшіру нұсқаулығын құжаттамадан қараңыз.",
	DeprecatedMessageNoLink: "%s sing-box %s нұсқасынан бастап ескірген және sing-box %s нұсқасында жойылады.",
	InsecureFeatureMessage:  "%[2]s жүйесіне арналған sing-box графикалық клиентінде %[1]s қауіпсіз емес деп саналады. Оны пайдалану үшін `Параметрлер - Ядро - Қауіпсіз емес режим` бөлімінде қауіпсіз емес режимді қосыңыз.",
	ExternalPathFeature:     "%[2]s жүйесіне арналған sing-box графикалық клиентінде %[1]s (жұмыс каталогынан тыс) ресурсына қол жеткізу қауіпсіз емес деп саналады. Оған рұқсат беру үшін `Параметрлер - Ядро - Қауіпсіз емес режим` бөлімінде қауіпсіз емес режимді қосыңыз.",
	TailscaleInitializing:   "Дайындалуда",
	TailscaleInUse:          "Басқа пайдаланушы қолданып жатыр",
	TailscaleNeedsLogin:     "Кіру қажет",
	TailscaleNeedsApproval:  "Мақұлдау қажет",
	TailscaleStopped:        "Тоқтатылды",
	TailscaleStarting:       "Іске қосылуда",
	TailscaleRunning:        "Жұмыс істеп тұр",
	TaildropReceiving:       "%[2]s жіберген %[1]s қабылдануда",
	TaildropReceived:        "%[2]s жіберген %[1]s қабылданды",
	TaildropSendCanceled:    "Алушы %s жіберуді болдырмады",
	VPNConnecting:           "Қосылуда",
	VPNAuthentication:       "Аутентификация қажет",
	VPNConnected:            "Қосылды",
	VPNError:                "Қате",
	Unknown:                 "Белгісіз",
}

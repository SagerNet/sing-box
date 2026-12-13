package locale

var localeBG = &Locale{
	Locale:                  "bg",
	DeprecatedMessage:       "Използването на %s е отхвърлено в sing-box %s и ще бъде премахнато в sing-box %s. Вижте документацията за указания за миграция.",
	DeprecatedMessageNoLink: "Използването на %s е отхвърлено в sing-box %s и ще бъде премахнато в sing-box %s.",
	InsecureFeatureMessage:  "Използването на %s се счита за небезопасно в графичния клиент на sing-box за %s. За да използвате тази функция, включете Незащитен режим в `Настройки - Ядро - Незащитен режим`.",
	ExternalPathFeature:     "Достъпът до %s (извън работната директория) се счита за небезопасен в графичния клиент на sing-box за %s. За да го разрешите, включете Незащитен режим в `Настройки - Ядро - Незащитен режим`.",
	TailscaleInitializing:   "Инициализиране",
	TailscaleInUse:          "Използва се от друг потребител",
	TailscaleNeedsLogin:     "Изисква се вход",
	TailscaleNeedsApproval:  "Изисква се одобрение",
	TailscaleStopped:        "Спряно",
	TailscaleStarting:       "Стартиране",
	TailscaleRunning:        "Работи",
	TaildropReceiving:       "Получаване на %[1]s от %[2]s",
	TaildropReceived:        "Получено от %[2]s: %[1]s",
	TaildropSendCanceled:    "Изпращането на %s е отменено от получателя",
	VPNConnecting:           "Свързване",
	VPNAuthentication:       "Изисква се удостоверяване",
	VPNConnected:            "Свързано",
	VPNError:                "Грешка",
	Unknown:                 "Неизвестно",
}

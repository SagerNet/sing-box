package locale

var localeUK = &Locale{
	Locale:                  "uk",
	DeprecatedMessage:       "Використання %s застаріло в sing-box %s, і цю можливість буде видалено в sing-box %s. Ознайомтеся з посібником із міграції.",
	DeprecatedMessageNoLink: "Використання %s застаріло в sing-box %s, і цю можливість буде видалено в sing-box %s.",
	InsecureFeatureMessage:  "Використання %s вважається небезпечним у графічному клієнті sing-box для %s. Щоб скористатися цією можливістю, увімкніть `Незахищений режим` у розділі `Параметри - Ядро - Незахищений режим`.",
	ExternalPathFeature:     "Доступ до %s (за межами робочого каталогу) вважається небезпечним у графічному клієнті sing-box для %s. Щоб скористатися цією можливістю, увімкніть `Незахищений режим` у розділі `Параметри - Ядро - Незахищений режим`.",
	TailscaleInitializing:   "Ініціалізація",
	TailscaleInUse:          "Використовується іншим користувачем",
	TailscaleNeedsLogin:     "Потрібен вхід",
	TailscaleNeedsApproval:  "Потрібне підтвердження",
	TailscaleStopped:        "Зупинено",
	TailscaleStarting:       "Запуск",
	TailscaleRunning:        "Працює",
	TaildropReceiving:       "Отримання %[1]s від %[2]s",
	TaildropReceived:        "%[1]s отримано від %[2]s",
	TaildropSendCanceled:    "Отримувач скасував надсилання %s",
	VPNConnecting:           "Підключення",
	VPNAuthentication:       "Потрібна автентифікація",
	VPNConnected:            "Підключено",
	VPNError:                "Помилка",
	Unknown:                 "Невідомо",
}

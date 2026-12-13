package locale

var localeES419 = &Locale{
	Locale:                  "es-419",
	DeprecatedMessage:       "El uso de %s está obsoleto desde sing-box %s y se eliminará en sing-box %s. Consulta la documentación para obtener instrucciones de migración.",
	DeprecatedMessageNoLink: "El uso de %s está obsoleto desde sing-box %s y se eliminará en sing-box %s.",
	InsecureFeatureMessage:  "El uso de %s se considera inseguro en el cliente gráfico de sing-box para %s. Para usarlo, activa el modo inseguro en `Configuración - Núcleo - Modo inseguro`.",
	ExternalPathFeature:     "El acceso a %s (fuera del directorio de trabajo) se considera inseguro en el cliente gráfico de sing-box para %s. Para permitirlo, activa el modo inseguro en `Configuración - Núcleo - Modo inseguro`.",
	TailscaleInitializing:   "Inicializando",
	TailscaleInUse:          "En uso por otro usuario",
	TailscaleNeedsLogin:     "Se requiere iniciar sesión",
	TailscaleNeedsApproval:  "Se requiere aprobación",
	TailscaleStopped:        "Detenido",
	TailscaleStarting:       "Iniciando",
	TailscaleRunning:        "En ejecución",
	TaildropReceiving:       "Recibiendo %[1]s de %[2]s",
	TaildropReceived:        "%[1]s recibido de %[2]s",
	TaildropSendCanceled:    "El destinatario canceló el envío de %s",
	VPNConnecting:           "Conectando",
	VPNAuthentication:       "Se requiere autenticación",
	VPNConnected:            "Conectado",
	VPNError:                "Error",
	Unknown:                 "Desconocido",
}

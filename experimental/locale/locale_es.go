package locale

var localeES = &Locale{
	Locale:                  "es",
	DeprecatedMessage:       "El uso de %s está obsoleto desde sing-box %s y se eliminará en sing-box %s. Consulta la documentación para obtener instrucciones de migración.",
	DeprecatedMessageNoLink: "El uso de %s está obsoleto desde sing-box %s y se eliminará en sing-box %s.",
	InsecureFeatureMessage:  "El uso de %s se considera inseguro en el cliente gráfico de sing-box para %s. Para usarlo, activa el modo inseguro en `Ajustes - Núcleo - Modo inseguro`.",
	ExternalPathFeature:     "El acceso a %s (fuera del directorio de trabajo) se considera inseguro en el cliente gráfico de sing-box para %s. Para permitirlo, activa el modo inseguro en `Ajustes - Núcleo - Modo inseguro`.",
	TailscaleInitializing:   "Inicializando",
	TailscaleInUse:          "En uso por otro usuario",
	TailscaleNeedsLogin:     "Es necesario iniciar sesión",
	TailscaleNeedsApproval:  "Es necesaria la aprobación",
	TailscaleStopped:        "Detenido",
	TailscaleStarting:       "Iniciando",
	TailscaleRunning:        "En ejecución",
	TaildropReceiving:       "Recibiendo %[1]s de %[2]s",
	TaildropReceived:        "%[1]s recibido de %[2]s",
	TaildropSendCanceled:    "El destinatario ha cancelado el envío de %s",
	VPNConnecting:           "Conectando",
	VPNAuthentication:       "Es necesaria la autenticación",
	VPNConnected:            "Conectado",
	VPNError:                "Error",
	Unknown:                 "Desconocido",
}

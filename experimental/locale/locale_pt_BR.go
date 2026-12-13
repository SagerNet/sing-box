package locale

var localePTBR = &Locale{
	Locale:                  "pt-BR",
	DeprecatedMessage:       "O uso de %s foi descontinuado no sing-box %s e será removido no sing-box %s. Consulte a documentação para obter instruções de migração.",
	DeprecatedMessageNoLink: "O uso de %s foi descontinuado no sing-box %s e será removido no sing-box %s.",
	InsecureFeatureMessage:  "O uso de %s é considerado inseguro no cliente gráfico do sing-box para %s. Para usar esse recurso, ative o Modo inseguro em `Ajustes - Núcleo - Modo inseguro`.",
	ExternalPathFeature:     "O acesso a %s (fora do diretório de trabalho) é considerado inseguro no cliente gráfico do sing-box para %s. Para permitir esse acesso, ative o Modo inseguro em `Ajustes - Núcleo - Modo inseguro`.",
	TailscaleInitializing:   "Inicializando",
	TailscaleInUse:          "Em uso por outro usuário",
	TailscaleNeedsLogin:     "Login necessário",
	TailscaleNeedsApproval:  "Aprovação necessária",
	TailscaleStopped:        "Parado",
	TailscaleStarting:       "Iniciando",
	TailscaleRunning:        "Em execução",
	TaildropReceiving:       "Recebendo %[1]s de %[2]s",
	TaildropReceived:        "%[1]s recebido de %[2]s",
	TaildropSendCanceled:    "Envio de %s cancelado pelo destinatário",
	VPNConnecting:           "Conectando",
	VPNAuthentication:       "Autenticação necessária",
	VPNConnected:            "Conectado",
	VPNError:                "Erro",
	Unknown:                 "Desconhecido",
}

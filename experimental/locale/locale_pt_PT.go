package locale

var localePTPT = &Locale{
	Locale:                  "pt-PT",
	DeprecatedMessage:       "A utilização de %s foi descontinuada no sing-box %s e será removida no sing-box %s. Consulte a documentação para obter instruções de migração.",
	DeprecatedMessageNoLink: "A utilização de %s foi descontinuada no sing-box %s e será removida no sing-box %s.",
	InsecureFeatureMessage:  "A utilização de %s é considerada insegura no cliente gráfico do sing-box para %s. Para utilizar esta funcionalidade, ative o modo inseguro em `Definições - Núcleo - Modo inseguro`.",
	ExternalPathFeature:     "O acesso a %s (fora do diretório de trabalho) é considerado inseguro no cliente gráfico do sing-box para %s. Para permitir este acesso, ative o modo inseguro em `Definições - Núcleo - Modo inseguro`.",
	TailscaleInitializing:   "A inicializar",
	TailscaleInUse:          "Em utilização por outro utilizador",
	TailscaleNeedsLogin:     "Início de sessão necessário",
	TailscaleNeedsApproval:  "Aprovação necessária",
	TailscaleStopped:        "Parado",
	TailscaleStarting:       "A iniciar",
	TailscaleRunning:        "Em execução",
	TaildropReceiving:       "A receber %[1]s de %[2]s",
	TaildropReceived:        "%[1]s recebido de %[2]s",
	TaildropSendCanceled:    "Envio de %s cancelado pelo destinatário",
	VPNConnecting:           "A ligar",
	VPNAuthentication:       "Autenticação necessária",
	VPNConnected:            "Ligado",
	VPNError:                "Erro",
	Unknown:                 "Desconhecido",
}

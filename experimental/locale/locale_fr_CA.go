package locale

var localeFRCA = &Locale{
	Locale:                  "fr-CA",
	DeprecatedMessage:       "L’utilisation de %s est obsolète depuis sing-box %s et sera supprimée dans sing-box %s. Consultez la documentation pour savoir comment effectuer la migration.",
	DeprecatedMessageNoLink: "L’utilisation de %s est obsolète depuis sing-box %s et sera supprimée dans sing-box %s.",
	InsecureFeatureMessage:  "L’utilisation de %s est considérée comme non sécurisée dans le client graphique de sing-box pour %s. Pour utiliser cette fonctionnalité, activez le mode non sécurisé dans `Réglages - Noyau - Mode non sécurisé`.",
	ExternalPathFeature:     "L’accès à %s (à l’extérieur du répertoire de travail) est considéré comme non sécurisé dans le client graphique de sing-box pour %s. Pour l’autoriser, activez le mode non sécurisé dans `Réglages - Noyau - Mode non sécurisé`.",
	TailscaleInitializing:   "Initialisation",
	TailscaleInUse:          "Utilisé par un autre utilisateur",
	TailscaleNeedsLogin:     "Connexion requise",
	TailscaleNeedsApproval:  "Approbation requise",
	TailscaleStopped:        "Arrêté",
	TailscaleStarting:       "Démarrage",
	TailscaleRunning:        "En cours d’exécution",
	TaildropReceiving:       "Réception de %[1]s provenant de %[2]s",
	TaildropReceived:        "%[1]s reçu de %[2]s",
	TaildropSendCanceled:    "Envoi de %s annulé par le destinataire",
	VPNConnecting:           "Connexion en cours",
	VPNAuthentication:       "Authentification requise",
	VPNConnected:            "Connecté",
	VPNError:                "Erreur",
	Unknown:                 "Inconnu",
}

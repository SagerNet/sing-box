package locale

var localeTR = &Locale{
	Locale:                  "tr",
	DeprecatedMessage:       "%s, sing-box %s sürümünde kullanımdan kaldırıldı ve sing-box %s sürümünde tamamen kaldırılacak. Geçiş için belgelere bakın.",
	DeprecatedMessageNoLink: "%s, sing-box %s sürümünde kullanımdan kaldırıldı ve sing-box %s sürümünde tamamen kaldırılacak.",
	InsecureFeatureMessage:  "%s, %s için sing-box grafik istemcisinde güvenli kabul edilmez. Kullanmak için `Ayarlar - Çekirdek - Güvensiz Mod` bölümünden Güvensiz Mod’u açın.",
	ExternalPathFeature:     "%s konumuna (çalışma dizini dışında) erişim, %s için sing-box grafik istemcisinde güvenli kabul edilmez. İzin vermek için `Ayarlar - Çekirdek - Güvensiz Mod` bölümünden Güvensiz Mod’u açın.",
	TailscaleInitializing:   "Hazırlanıyor",
	TailscaleInUse:          "Başka bir kullanıcı tarafından kullanılıyor",
	TailscaleNeedsLogin:     "Giriş gerekli",
	TailscaleNeedsApproval:  "Onay gerekli",
	TailscaleStopped:        "Durduruldu",
	TailscaleStarting:       "Başlatılıyor",
	TailscaleRunning:        "Çalışıyor",
	TaildropReceiving:       "%[2]s tarafından gönderilen %[1]s alınıyor",
	TaildropReceived:        "%[2]s tarafından gönderilen %[1]s alındı",
	TaildropSendCanceled:    "%s gönderimi alıcı tarafından iptal edildi",
	VPNConnecting:           "Bağlanıyor",
	VPNAuthentication:       "Kimlik doğrulama gerekli",
	VPNConnected:            "Bağlandı",
	VPNError:                "Hata",
	Unknown:                 "Bilinmiyor",
}

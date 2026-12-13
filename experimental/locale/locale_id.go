package locale

var localeID = &Locale{
	Locale:                  "id",
	DeprecatedMessage:       "%s tidak digunakan lagi sejak sing-box %s dan akan dihapus di sing-box %s. Lihat dokumentasi untuk panduan migrasi.",
	DeprecatedMessageNoLink: "%s tidak digunakan lagi sejak sing-box %s dan akan dihapus di sing-box %s.",
	InsecureFeatureMessage:  "%s dianggap tidak aman di klien grafis sing-box untuk %s. Untuk menggunakannya, aktifkan Mode Tidak Aman di `Pengaturan - Inti - Mode Tidak Aman`.",
	ExternalPathFeature:     "Akses ke %s (di luar direktori kerja) dianggap tidak aman di klien grafis sing-box untuk %s. Untuk mengizinkannya, aktifkan Mode Tidak Aman di `Pengaturan - Inti - Mode Tidak Aman`.",
	TailscaleInitializing:   "Menginisialisasi",
	TailscaleInUse:          "Digunakan oleh pengguna lain",
	TailscaleNeedsLogin:     "Perlu masuk",
	TailscaleNeedsApproval:  "Perlu persetujuan",
	TailscaleStopped:        "Dihentikan",
	TailscaleStarting:       "Memulai",
	TailscaleRunning:        "Berjalan",
	TaildropReceiving:       "Menerima %[1]s dari %[2]s",
	TaildropReceived:        "%[1]s diterima dari %[2]s",
	TaildropSendCanceled:    "Pengiriman %s dibatalkan oleh penerima",
	VPNConnecting:           "Menghubungkan",
	VPNAuthentication:       "Perlu autentikasi",
	VPNConnected:            "Terhubung",
	VPNError:                "Kesalahan",
	Unknown:                 "Tidak dikenal",
}

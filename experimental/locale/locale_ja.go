package locale

var localeJA = &Locale{
	Locale:                  "ja",
	DeprecatedMessage:       "%s は sing-box %s で非推奨となり、sing-box %s で削除される予定です。移行方法についてはドキュメントを参照してください。",
	DeprecatedMessageNoLink: "%s は sing-box %s で非推奨となり、sing-box %s で削除される予定です。",
	InsecureFeatureMessage:  "%s は、%s 版 sing-box のグラフィカルクライアントでは安全でないと見なされます。使用するには、`設定 - コア - 非セキュアモード` で非セキュアモードを有効にしてください。",
	ExternalPathFeature:     "%s（作業ディレクトリ外）へのアクセスは、%s 版 sing-box のグラフィカルクライアントでは安全でないと見なされます。許可するには、`設定 - コア - 非セキュアモード` で非セキュアモードを有効にしてください。",
	TailscaleInitializing:   "初期化中",
	TailscaleInUse:          "別のユーザーが使用中",
	TailscaleNeedsLogin:     "ログインが必要",
	TailscaleNeedsApproval:  "承認が必要",
	TailscaleStopped:        "停止中",
	TailscaleStarting:       "起動中",
	TailscaleRunning:        "実行中",
	TaildropReceiving:       "%[2]s から %[1]s を受信中",
	TaildropReceived:        "%[2]s から %[1]s を受信しました",
	TaildropSendCanceled:    "%s の送信は受信者によってキャンセルされました",
	VPNConnecting:           "接続中",
	VPNAuthentication:       "認証が必要",
	VPNConnected:            "接続済み",
	VPNError:                "エラー",
	Unknown:                 "不明",
}

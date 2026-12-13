package locale

var localeKO = &Locale{
	Locale:                  "ko",
	DeprecatedMessage:       "%s은(는) sing-box %s에서 더 이상 사용되지 않으며 sing-box %s에서 제거될 예정입니다. 마이그레이션 방법은 문서를 참고하세요.",
	DeprecatedMessageNoLink: "%s은(는) sing-box %s에서 더 이상 사용되지 않으며 sing-box %s에서 제거될 예정입니다.",
	InsecureFeatureMessage:  "%[2]s용 sing-box 그래픽 클라이언트에서 %[1]s은(는) 안전하지 않은 것으로 간주됩니다. 사용하려면 `설정 - 코어 - 비보안 모드`에서 비보안 모드를 활성화하세요.",
	ExternalPathFeature:     "%[2]s용 sing-box 그래픽 클라이언트에서 %[1]s(작업 디렉터리 외부)에 대한 접근은 안전하지 않은 것으로 간주됩니다. 허용하려면 `설정 - 코어 - 비보안 모드`에서 비보안 모드를 활성화하세요.",
	TailscaleInitializing:   "초기화 중",
	TailscaleInUse:          "다른 사용자가 사용 중",
	TailscaleNeedsLogin:     "로그인 필요",
	TailscaleNeedsApproval:  "승인 필요",
	TailscaleStopped:        "중지됨",
	TailscaleStarting:       "시작 중",
	TailscaleRunning:        "실행 중",
	TaildropReceiving:       "%[2]s에서 %[1]s 수신 중",
	TaildropReceived:        "%[2]s에서 %[1]s 수신됨",
	TaildropSendCanceled:    "수신자가 %s 전송을 취소했습니다",
	VPNConnecting:           "연결 중",
	VPNAuthentication:       "인증 필요",
	VPNConnected:            "연결됨",
	VPNError:                "오류",
	Unknown:                 "알 수 없음",
}

package locale

var localeVI = &Locale{
	Locale:                  "vi",
	DeprecatedMessage:       "%s không còn được khuyến nghị sử dụng từ sing-box %s và sẽ bị xóa trong sing-box %s. Vui lòng xem tài liệu để biết cách chuyển đổi.",
	DeprecatedMessageNoLink: "%s không còn được khuyến nghị sử dụng từ sing-box %s và sẽ bị xóa trong sing-box %s.",
	InsecureFeatureMessage:  "%s được coi là không an toàn trong ứng dụng khách đồ họa của sing-box cho %s. Để sử dụng, hãy bật Chế độ không an toàn trong `Cài đặt - Lõi - Chế độ không an toàn`.",
	ExternalPathFeature:     "Truy cập %s (nằm ngoài thư mục làm việc) được coi là không an toàn trong ứng dụng khách đồ họa của sing-box cho %s. Để cho phép, hãy bật Chế độ không an toàn trong `Cài đặt - Lõi - Chế độ không an toàn`.",
	TailscaleInitializing:   "Đang khởi tạo",
	TailscaleInUse:          "Người dùng khác đang sử dụng",
	TailscaleNeedsLogin:     "Cần đăng nhập",
	TailscaleNeedsApproval:  "Cần phê duyệt",
	TailscaleStopped:        "Đã dừng",
	TailscaleStarting:       "Đang khởi động",
	TailscaleRunning:        "Đang chạy",
	TaildropReceiving:       "Đang nhận %[1]s từ %[2]s",
	TaildropReceived:        "Đã nhận %[1]s từ %[2]s",
	TaildropSendCanceled:    "Người nhận đã hủy việc gửi %s",
	VPNConnecting:           "Đang kết nối",
	VPNAuthentication:       "Cần xác thực",
	VPNConnected:            "Đã kết nối",
	VPNError:                "Lỗi",
	Unknown:                 "Không xác định",
}

package locale

var localeTH = &Locale{
	Locale:                  "th",
	DeprecatedMessage:       "%s เลิกใช้แล้วใน sing-box %s และจะถูกนำออกใน sing-box %s ดูวิธีการย้ายได้ในเอกสารประกอบ",
	DeprecatedMessageNoLink: "%s เลิกใช้แล้วใน sing-box %s และจะถูกนำออกใน sing-box %s",
	InsecureFeatureMessage:  "%s ถือว่าไม่ปลอดภัยในไคลเอ็นต์กราฟิกของ sing-box สำหรับ %s หากต้องการใช้ ให้เปิดโหมดไม่ปลอดภัยใน `การตั้งค่า - คอร์ - โหมดไม่ปลอดภัย`",
	ExternalPathFeature:     "การเข้าถึง %s (นอกไดเรกทอรีการทำงาน) ถือว่าไม่ปลอดภัยในไคลเอ็นต์กราฟิกของ sing-box สำหรับ %s หากต้องการอนุญาต ให้เปิดโหมดไม่ปลอดภัยใน `การตั้งค่า - คอร์ - โหมดไม่ปลอดภัย`",
	TailscaleInitializing:   "กำลังเตรียมใช้งาน",
	TailscaleInUse:          "ผู้ใช้อื่นกำลังใช้งาน",
	TailscaleNeedsLogin:     "ต้องเข้าสู่ระบบ",
	TailscaleNeedsApproval:  "ต้องได้รับการอนุมัติ",
	TailscaleStopped:        "หยุดแล้ว",
	TailscaleStarting:       "กำลังเริ่มต้น",
	TailscaleRunning:        "กำลังทำงาน",
	TaildropReceiving:       "กำลังรับ %[1]s จาก %[2]s",
	TaildropReceived:        "ได้รับ %[1]s จาก %[2]s แล้ว",
	TaildropSendCanceled:    "ผู้รับยกเลิกการส่ง %s",
	VPNConnecting:           "กำลังเชื่อมต่อ",
	VPNAuthentication:       "ต้องตรวจสอบสิทธิ์",
	VPNConnected:            "เชื่อมต่อแล้ว",
	VPNError:                "ข้อผิดพลาด",
	Unknown:                 "ไม่ทราบ",
}

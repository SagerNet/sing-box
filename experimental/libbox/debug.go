package libbox

import (
	"math"
	"time"
	"unsafe"

	"github.com/sagernet/sing-box/common/leakcheck"
)

func TriggerGoPanic() {
	time.AfterFunc(200*time.Millisecond, func() {
		*(*int)(unsafe.Pointer(uintptr(0))) = 0
	})
}

func TriggerGoHang(seconds int32) {
	time.Sleep(time.Duration(seconds) * time.Second)
}

func GoroutineDump() string {
	return string(leakcheck.Dump(math.MaxInt))
}

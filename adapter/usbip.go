//go:build with_usbip && (linux || (darwin && cgo) || windows)

package adapter

import (
	"context"

	"github.com/sagernet/sing-usbip"
)

type USBIPServer interface {
	Service
	SubscribeDevices(ctx context.Context, listener func([]usbip.ControlDeviceInfo))
}

type USBIPDynamicServer interface {
	USBIPServer
	AddDevice(info usbip.ProvidedDeviceInfo, transport usbip.DeviceTransport) (string, error)
	RemoveDevice(busID string)
}

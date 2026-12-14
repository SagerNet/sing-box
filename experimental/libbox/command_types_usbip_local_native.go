//go:build with_usbip && (windows || (darwin && !ios && cgo))

package libbox

import "github.com/sagernet/sing-usbip"

func usbLocalDeviceInfoFromUSBIP(info usbip.LocalDeviceInfo) USBLocalDeviceInfo {
	entry := info.Entry
	interfaces := make([]USBSharedDeviceInterface, 0, len(entry.Interfaces))
	for _, deviceInterface := range entry.Interfaces {
		interfaces = append(interfaces, USBSharedDeviceInterface{
			InterfaceClass:    int32(deviceInterface.BInterfaceClass),
			InterfaceSubClass: int32(deviceInterface.BInterfaceSubClass),
			InterfaceProtocol: int32(deviceInterface.BInterfaceProtocol),
		})
	}
	return USBLocalDeviceInfo{
		StableID:           info.StableID,
		BusID:              entry.Info.BusIDString(),
		Backend:            int32(info.Backend),
		BusNum:             int32(entry.Info.BusNum),
		DevNum:             int32(entry.Info.DevNum),
		Speed:              int32(entry.Info.Speed),
		VendorID:           int32(entry.Info.IDVendor),
		ProductID:          int32(entry.Info.IDProduct),
		BCDDevice:          int32(entry.Info.BCDDevice),
		DeviceClass:        int32(entry.Info.BDeviceClass),
		DeviceSubClass:     int32(entry.Info.BDeviceSubClass),
		DeviceProtocol:     int32(entry.Info.BDeviceProtocol),
		ConfigurationValue: int32(entry.Info.BConfigurationValue),
		NumConfigurations:  int32(entry.Info.BNumConfigurations),
		Serial:             entry.Serial,
		Product:            entry.Product,
		Interfaces:         interfaces,
	}
}

func usbDeviceDescriptorFromLocalInfo(serverTag string, deviceID string, info USBLocalDeviceInfo) USBDeviceDescriptor {
	return USBDeviceDescriptor{
		ServerTag:          serverTag,
		DeviceID:           deviceID,
		BusNum:             info.BusNum,
		DevNum:             info.DevNum,
		Speed:              info.Speed,
		VendorID:           info.VendorID,
		ProductID:          info.ProductID,
		BCDDevice:          info.BCDDevice,
		DeviceClass:        info.DeviceClass,
		DeviceSubClass:     info.DeviceSubClass,
		DeviceProtocol:     info.DeviceProtocol,
		ConfigurationValue: info.ConfigurationValue,
		NumConfigurations:  info.NumConfigurations,
		Serial:             info.Serial,
		Product:            info.Product,
		Interfaces:         info.Interfaces,
	}
}

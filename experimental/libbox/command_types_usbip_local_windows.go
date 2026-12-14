//go:build with_usbip

package libbox

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/sagernet/sing-box/daemon"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

type USBLocalProviderManager struct {
	stream  rpc.Desktop_ManageUSBDevicesClient
	access  sync.Mutex
	replies chan *rpc.USBEvent
	cancel  context.CancelFunc
	closed  bool
}

func (c *CommandClient) NewUSBLocalProvider(handler USBLocalProviderHandler) (*USBLocalProviderManager, error) {
	client, ctx, err := c.desktopClient()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	stream, err := client.ManageUSBDevices(ctx)
	if err != nil {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, err
	}
	manager := &USBLocalProviderManager{stream: stream, cancel: cancel, replies: make(chan *rpc.USBEvent, 1)}
	go func() {
		defer cancel()
		if c.standalone {
			defer c.closeConnection()
		}
		defer close(manager.replies)
		for {
			event, err := stream.Recv()
			if err != nil {
				if ctx.Err() == nil && !errors.Is(err, io.EOF) && handler != nil {
					handler.OnSessionError("", err.Error())
				}
				return
			}
			switch event.Type {
			case rpc.USBEvent_REPLY:
				select {
				case manager.replies <- event:
				case <-ctx.Done():
					return
				}
			case rpc.USBEvent_CHANGED:
				if handler != nil {
					handler.OnLocalDevicesChanged()
				}
			case rpc.USBEvent_DETACHED:
				if handler != nil {
					handler.OnDeviceError(event.ServerTag, event.DeviceId, event.Error)
				}
			}
		}
	}()
	return manager, nil
}

func (m *USBLocalProviderManager) request(request *rpc.USBRequest) (*rpc.USBEvent, error) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.closed {
		return nil, E.New("USB sharing session closed")
	}
	err := m.stream.Send(request)
	if err != nil {
		return nil, err
	}
	reply, ok := <-m.replies
	if !ok {
		return nil, E.New("USB sharing session closed")
	}
	if reply.Error != "" {
		return nil, E.New(reply.Error)
	}
	return reply, nil
}

func (m *USBLocalProviderManager) ListDevices() ([]USBLocalDeviceInfo, error) {
	reply, err := m.request(&rpc.USBRequest{Action: rpc.USBRequest_LIST})
	if err != nil {
		return nil, err
	}
	return common.Map(reply.Devices, func(device *daemon.USBSharedDevice) USBLocalDeviceInfo {
		info := usbSharedDeviceFromGRPC(device)
		return USBLocalDeviceInfo{
			StableID: info.StableID, BusID: info.BusID, Backend: info.Backend,
			BusNum: info.BusNum, DevNum: info.DevNum, Speed: info.Speed,
			VendorID: info.VendorID, ProductID: info.ProductID, BCDDevice: info.BCDDevice,
			DeviceClass: info.DeviceClass, DeviceSubClass: info.DeviceSubClass, DeviceProtocol: info.DeviceProtocol,
			ConfigurationValue: info.ConfigurationValue, NumConfigurations: info.NumConfigurations,
			Serial: info.Serial, Product: info.Product, Interfaces: info.Interfaces,
		}
	}), nil
}

func (m *USBLocalProviderManager) Attach(serverTag string, localDeviceID string) (USBLocalProvidedDevice, error) {
	reply, err := m.request(&rpc.USBRequest{Action: rpc.USBRequest_ATTACH, ServerTag: serverTag, DeviceId: localDeviceID})
	if err != nil {
		return USBLocalProvidedDevice{}, err
	}
	if len(reply.Devices) != 1 {
		return USBLocalProvidedDevice{}, E.New("missing USB device descriptor")
	}
	info := usbSharedDeviceFromGRPC(reply.Devices[0])
	return USBLocalProvidedDevice{ServerTag: serverTag, DeviceID: info.BusID, LocalDeviceID: localDeviceID, Label: info.Product, VendorID: info.VendorID, ProductID: info.ProductID}, nil
}

func (m *USBLocalProviderManager) Detach(deviceID string) error {
	_, err := m.request(&rpc.USBRequest{Action: rpc.USBRequest_DETACH, DeviceId: deviceID})
	return err
}

func (m *USBLocalProviderManager) Close() error {
	m.access.Lock()
	defer m.access.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	defer m.cancel()
	err := m.stream.CloseSend()
	if err == nil {
		<-m.replies
	}
	return err
}

//go:build with_usbip

package libbox

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/daemon"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

type USBLocalProviderManager struct {
	client  *CommandClient
	handler USBLocalProviderHandler
	closed  atomic.Bool
	access  sync.Mutex
	stream  *usbLocalProviderStream

	deviceAccess sync.Mutex
	devices      map[string]string
}

type usbLocalProviderStream struct {
	rpc.Desktop_ManageUSBDevicesClient
	cancel  context.CancelFunc
	replies chan *rpc.USBEvent
	done    chan struct{}
}

func (c *CommandClient) NewUSBLocalProvider(handler USBLocalProviderHandler) (*USBLocalProviderManager, error) {
	manager := &USBLocalProviderManager{client: c, handler: handler, devices: make(map[string]string)}
	err := manager.open()
	if err != nil {
		return nil, err
	}
	return manager, nil
}

func (m *USBLocalProviderManager) open() error {
	c := m.client
	client, ctx, err := c.desktopClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	rpcStream, err := client.ManageUSBDevices(ctx)
	if err != nil {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return err
	}
	stream := &usbLocalProviderStream{
		Desktop_ManageUSBDevicesClient: rpcStream,
		cancel:                         cancel,
		replies:                        make(chan *rpc.USBEvent),
		done:                           make(chan struct{}),
	}
	m.stream = stream
	go func() {
		defer cancel()
		if c.standalone {
			defer c.closeConnection()
		}
		defer close(stream.done)
		for {
			event, err := stream.Recv()
			if err != nil {
				m.deviceAccess.Lock()
				clear(m.devices)
				m.deviceAccess.Unlock()
				if !m.closed.Load() && m.handler != nil {
					m.handler.OnSessionError("", E.Cause(err, "USB sharing session").Error())
				}
				return
			}
			switch event.Type {
			case rpc.USBEvent_REPLY:
				select {
				case stream.replies <- event:
				case <-ctx.Done():
					return
				}
			case rpc.USBEvent_CHANGED:
				if m.handler != nil {
					m.handler.OnLocalDevicesChanged()
				}
			case rpc.USBEvent_DETACHED:
				m.deviceAccess.Lock()
				delete(m.devices, event.DeviceId)
				m.deviceAccess.Unlock()
				if m.handler != nil {
					m.handler.OnDeviceError(event.ServerTag, event.DeviceId, event.Error)
				}
			}
		}
	}()
	return nil
}

func (m *USBLocalProviderManager) request(request *rpc.USBRequest) (*rpc.USBEvent, error) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.closed.Load() {
		return nil, E.New("USB sharing session closed")
	}
	select {
	case <-m.stream.done:
		err := m.open()
		if err != nil {
			return nil, E.Cause(err, "reopen USB sharing session")
		}
	default:
	}
	stream := m.stream
	err := stream.Send(request)
	if err != nil {
		return nil, err
	}
	select {
	case reply := <-stream.replies:
		if reply.Error != "" {
			return nil, E.New(reply.Error)
		}
		return reply, nil
	case <-stream.done:
		return nil, E.New("USB sharing session interrupted")
	}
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
	m.deviceAccess.Lock()
	m.devices[info.BusID] = serverTag
	m.deviceAccess.Unlock()
	return USBLocalProvidedDevice{ServerTag: serverTag, DeviceID: info.BusID, LocalDeviceID: localDeviceID, Label: info.Product, VendorID: info.VendorID, ProductID: info.ProductID}, nil
}

func (m *USBLocalProviderManager) Detach(deviceID string) error {
	m.deviceAccess.Lock()
	serverTag, loaded := m.devices[deviceID]
	m.deviceAccess.Unlock()
	if !loaded {
		return E.New("USB device is not shared: ", deviceID)
	}
	_, err := m.request(&rpc.USBRequest{Action: rpc.USBRequest_DETACH, ServerTag: serverTag, DeviceId: deviceID})
	if err != nil {
		return err
	}
	m.deviceAccess.Lock()
	delete(m.devices, deviceID)
	m.deviceAccess.Unlock()
	return nil
}

func (m *USBLocalProviderManager) Close() error {
	m.access.Lock()
	defer m.access.Unlock()
	if m.closed.Swap(true) {
		return nil
	}
	defer m.stream.cancel()
	err := m.stream.CloseSend()
	if err == nil {
		<-m.stream.done
	}
	return err
}

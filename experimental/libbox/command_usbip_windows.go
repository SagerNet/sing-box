//go:build with_usbip

package libbox

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing-usbip"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
)

type windowsUSBDevice struct {
	tag      string
	provider adapter.USBIPDynamicServer
	local    usbip.LocalDevice
	access   sync.Mutex
	closed   bool
	pending  map[uint8]int
}

func (d *windowsUSBDevice) Submit(request usbip.URBRequest) usbip.URBResponse {
	d.access.Lock()
	if d.closed {
		d.access.Unlock()
		return usbip.URBResponse{Error: os.ErrClosed}
	}
	d.pending[request.Endpoint]++
	d.access.Unlock()
	response := d.local.Submit(request)
	d.access.Lock()
	d.pending[request.Endpoint]--
	if d.pending[request.Endpoint] == 0 {
		delete(d.pending, request.Endpoint)
	}
	d.access.Unlock()
	return response
}

func (d *windowsUSBDevice) AbortEndpoint(endpoint uint8) error {
	d.access.Lock()
	defer d.access.Unlock()
	if d.closed {
		return os.ErrClosed
	}
	return d.local.AbortEndpoint(endpoint)
}

func (d *windowsUSBDevice) close(busID string) {
	d.provider.RemoveDevice(busID)
	d.access.Lock()
	d.closed = true
	for len(d.pending) > 0 {
		for endpoint := range d.pending {
			_ = d.local.AbortEndpoint(endpoint)
		}
		d.access.Unlock()
		time.Sleep(20 * time.Millisecond)
		d.access.Lock()
	}
	d.access.Unlock()
	_ = d.local.Close()
}

func localUSBDescriptor(device usbip.LocalDeviceInfo) *daemon.USBSharedDevice {
	info := usbLocalDeviceInfoFromUSBIP(device)
	return &daemon.USBSharedDevice{
		Descriptor_: usbDeviceDescriptorFromLocalInfo("", info.BusID, info).toProto().Descriptor_,
		BusId:       info.BusID, StableId: info.StableID, Backend: daemon.USBBackend(info.Backend),
	}
}

type windowsUSBSession struct {
	manager adapter.ServiceManager
	devices map[string]*windowsUSBDevice
}

func (s *windowsUSBSession) request(request *rpc.USBRequest) ([]*daemon.USBSharedDevice, error) {
	switch request.Action {
	case rpc.USBRequest_LIST:
		devices, err := usbip.ListLocalDevices()
		if err != nil {
			return nil, err
		}
		return common.Map(devices, localUSBDescriptor), nil
	case rpc.USBRequest_ATTACH:
		item, found := s.manager.Get(request.ServerTag)
		if !found {
			return nil, E.New("usbip-server not found: ", request.ServerTag)
		}
		provider, ok := item.(adapter.USBIPDynamicServer)
		if !ok {
			return nil, E.New("service ", request.ServerTag, " is not a dynamic usbip-server")
		}
		if _, exists := s.devices[request.DeviceId]; exists {
			return nil, E.New("USB device already shared")
		}
		local, err := usbip.OpenLocalDevice(request.DeviceId, true)
		if err != nil {
			return nil, err
		}
		entry := local.Entry()
		device := &windowsUSBDevice{tag: request.ServerTag, provider: provider, local: local, pending: make(map[uint8]int)}
		busID, err := provider.AddDevice(usbip.ProvidedDeviceInfo{Entry: entry, StableID: entry.Info.BusIDString()}, device)
		if err != nil {
			_ = local.Close()
			return nil, err
		}
		s.devices[busID] = device
		return []*daemon.USBSharedDevice{localUSBDescriptor(usbip.LocalDeviceInfo{StableID: busID, Backend: usbip.BackendIDWindowsVBoxUSB, Entry: entry})}, nil
	case rpc.USBRequest_DETACH:
		device, ok := s.devices[request.DeviceId]
		if !ok {
			return nil, E.New("USB device is not shared: ", request.DeviceId)
		}
		delete(s.devices, request.DeviceId)
		device.close(request.DeviceId)
		return nil, nil
	default:
		return nil, E.New("invalid USB device action")
	}
}

func (h *windowsCommandHandler) ManageUSBDevices(stream rpc.Desktop_ManageUSBDevicesServer) error {
	ctx := stream.Context()
	instance, err := h.server.WaitStartedInstance(ctx)
	if err != nil {
		return err
	}
	manager := service.FromContext[adapter.ServiceManager](instance.Context())
	if manager == nil {
		return E.New("missing service manager")
	}
	session := windowsUSBSession{manager: manager, devices: make(map[string]*windowsUSBDevice)}
	defer func() {
		for busID, device := range session.devices {
			device.close(busID)
		}
	}()
	changed := make(chan struct{}, 1)
	err = usbip.WatchLocalDevices(ctx, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return E.Cause(err, "watch local USB devices")
	}
	requests := make(chan *rpc.USBRequest)
	done := make(chan error, 1)
	go func() {
		for {
			request, err := stream.Recv()
			if err != nil {
				done <- err
				return
			}
			select {
			case requests <- request:
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-instance.Context().Done():
			return nil
		case err := <-done:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		case request := <-requests:
			devices, err := session.request(request)
			reply := &rpc.USBEvent{Type: rpc.USBEvent_REPLY, Devices: devices}
			if err != nil {
				reply.Error = err.Error()
			}
			err = stream.Send(reply)
			if err != nil {
				return err
			}
		case <-changed:
			if len(session.devices) > 0 {
				devices, err := usbip.ListLocalDevices()
				if err != nil {
					return E.Cause(err, "list local USB devices")
				}
				for busID, device := range session.devices {
					if common.Any(devices, func(it usbip.LocalDeviceInfo) bool { return it.Entry.Info.BusIDString() == busID }) {
						continue
					}
					delete(session.devices, busID)
					device.close(busID)
					err = stream.Send(&rpc.USBEvent{Type: rpc.USBEvent_DETACHED, ServerTag: device.tag, DeviceId: busID, Error: "local USB device disconnected"})
					if err != nil {
						return err
					}
				}
			}
			err = stream.Send(&rpc.USBEvent{Type: rpc.USBEvent_CHANGED})
			if err != nil {
				return err
			}
		}
	}
}

//go:build with_usbip

package libbox

import (
	"context"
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

const windowsUSBReenumerationGracePeriod = 5 * time.Second

type windowsUSBDeviceKey struct {
	serverTag string
	busID     string
}

type windowsUSBDevice struct {
	provider     adapter.USBIPDynamicServer
	local        usbip.LocalDevice
	stableID     string
	missingSince time.Time
	access       sync.Mutex
	closed       bool
	pending      map[uint8]int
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

func (d *windowsUSBDevice) close() {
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
	server   *CommandServer
	stream   rpc.Desktop_ManageUSBDevicesServer
	instance *daemon.Instance
	devices  map[windowsUSBDeviceKey]*windowsUSBDevice
	recheck  *time.Timer
}

func dynamicUSBIPServer(instance *daemon.Instance, serverTag string) (adapter.USBIPDynamicServer, error) {
	manager := service.FromContext[adapter.ServiceManager](instance.Context())
	if manager == nil {
		return nil, E.New("missing service manager")
	}
	item, found := manager.Get(serverTag)
	if !found {
		return nil, E.New("usbip-server not found: ", serverTag)
	}
	provider, ok := item.(adapter.USBIPDynamicServer)
	if !ok {
		return nil, E.New("service ", serverTag, " is not a dynamic usbip-server")
	}
	return provider, nil
}

func (s *windowsUSBSession) provide(instance *daemon.Instance, serverTag string, device *windowsUSBDevice) (string, error) {
	provider, err := dynamicUSBIPServer(instance, serverTag)
	if err != nil {
		return "", err
	}
	entry := device.local.Entry()
	busID, err := provider.AddDevice(usbip.ProvidedDeviceInfo{Entry: entry, StableID: entry.Info.BusIDString()}, device)
	if err != nil {
		return "", err
	}
	device.provider = provider
	return busID, nil
}

func (s *windowsUSBSession) drop(key windowsUSBDeviceKey, message string) error {
	device := s.devices[key]
	delete(s.devices, key)
	device.close()
	return s.stream.Send(&rpc.USBEvent{Type: rpc.USBEvent_DETACHED, ServerTag: key.serverTag, DeviceId: key.busID, Error: message})
}

func (s *windowsUSBSession) bind(instance *daemon.Instance) error {
	s.instance = instance
	for key, device := range s.devices {
		if instance == nil {
			err := s.drop(key, "service stopped")
			if err != nil {
				return err
			}
			continue
		}
		_, err := s.provide(instance, key.serverTag, device)
		if err != nil {
			err = s.drop(key, err.Error())
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *windowsUSBSession) reconcile() error {
	if len(s.devices) == 0 {
		return nil
	}
	devices, err := usbip.ListLocalDevices()
	if err != nil {
		return E.Cause(err, "list local USB devices")
	}
	now := time.Now()
	var missing bool
	for key, device := range s.devices {
		if common.Any(devices, func(it usbip.LocalDeviceInfo) bool { return it.Entry.Info.BusIDString() == key.busID }) {
			device.missingSince = time.Time{}
			continue
		}
		if device.missingSince.IsZero() {
			device.missingSince = now
		}
		if now.Sub(device.missingSince) < windowsUSBReenumerationGracePeriod {
			missing = true
			continue
		}
		device.provider.RemoveDevice(key.busID)
		err = s.drop(key, "local USB device disconnected")
		if err != nil {
			return err
		}
	}
	if missing {
		s.recheck.Reset(windowsUSBReenumerationGracePeriod)
	}
	return nil
}

func (s *windowsUSBSession) request(ctx context.Context, request *rpc.USBRequest) ([]*daemon.USBSharedDevice, error) {
	switch request.Action {
	case rpc.USBRequest_LIST:
		devices, err := usbip.ListLocalDevices()
		if err != nil {
			return nil, err
		}
		return common.Map(devices, localUSBDescriptor), nil
	case rpc.USBRequest_ATTACH:
		for key, device := range s.devices {
			if device.stableID == request.DeviceId || key.busID == request.DeviceId {
				return nil, E.New("USB device already shared")
			}
		}
		instance, err := s.server.WaitStartedInstance(ctx)
		if err != nil {
			return nil, E.Cause(err, "wait for service")
		}
		if instance != s.instance {
			err = s.bind(instance)
			if err != nil {
				return nil, err
			}
		}
		_, err = dynamicUSBIPServer(instance, request.ServerTag)
		if err != nil {
			return nil, err
		}
		local, err := usbip.OpenLocalDevice(request.DeviceId, true)
		if err != nil {
			return nil, err
		}
		device := &windowsUSBDevice{local: local, stableID: local.StableID(), pending: make(map[uint8]int)}
		busID, err := s.provide(instance, request.ServerTag, device)
		if err != nil {
			_ = local.Close()
			return nil, err
		}
		s.devices[windowsUSBDeviceKey{request.ServerTag, busID}] = device
		return []*daemon.USBSharedDevice{localUSBDescriptor(usbip.LocalDeviceInfo{StableID: busID, Backend: usbip.BackendIDWindowsVBoxUSB, Entry: local.Entry()})}, nil
	case rpc.USBRequest_DETACH:
		key := windowsUSBDeviceKey{request.ServerTag, request.DeviceId}
		device, ok := s.devices[key]
		if !ok {
			return nil, E.New("USB device is not shared: ", request.DeviceId)
		}
		delete(s.devices, key)
		device.provider.RemoveDevice(key.busID)
		device.close()
		return nil, nil
	default:
		return nil, E.New("invalid USB device action")
	}
}

func (h *windowsCommandHandler) ManageUSBDevices(stream rpc.Desktop_ManageUSBDevicesServer) error {
	ctx := stream.Context()
	session := windowsUSBSession{
		server:  h.server,
		stream:  stream,
		devices: make(map[windowsUSBDeviceKey]*windowsUSBDevice),
		recheck: time.NewTimer(windowsUSBReenumerationGracePeriod),
	}
	session.recheck.Stop()
	defer func() {
		session.recheck.Stop()
		for key, device := range session.devices {
			device.provider.RemoveDevice(key.busID)
			device.close()
		}
	}()
	changed := make(chan struct{}, 1)
	err := usbip.WatchLocalDevices(ctx, func() {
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
		var instanceDone <-chan struct{}
		if len(session.devices) > 0 {
			instanceDone = session.instance.Context().Done()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-instanceDone:
			instance, _ := h.server.WaitStartedInstance(ctx)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			err = session.bind(instance)
			if err != nil {
				return err
			}
		case err := <-done:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		case request := <-requests:
			devices, err := session.request(ctx, request)
			reply := &rpc.USBEvent{Type: rpc.USBEvent_REPLY, Devices: devices}
			if err != nil {
				reply.Error = err.Error()
			}
			err = stream.Send(reply)
			if err != nil {
				return err
			}
		case <-changed:
			err = session.reconcile()
			if err != nil {
				return err
			}
			err = stream.Send(&rpc.USBEvent{Type: rpc.USBEvent_CHANGED})
			if err != nil {
				return err
			}
		case <-session.recheck.C:
			err = session.reconcile()
			if err != nil {
				return err
			}
		}
	}
}

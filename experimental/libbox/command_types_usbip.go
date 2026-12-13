package libbox

import (
	"context"
	"os"
	"sync"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
)

type USBProviderHandler interface {
	OnReady(deviceID string, busID string)
	OnURBRequest(request USBURBRequest)
	OnAbort(deviceID string, endpoint int32)
	OnError(deviceID string, message string)
}

type USBIsoPacket struct {
	Offset       int32
	Length       int32
	ActualLength int32
	Status       int32
}

type USBDeviceDescriptor struct {
	ServerTag          string
	DeviceID           string
	BusNum             int32
	DevNum             int32
	Speed              int32
	VendorID           int32
	ProductID          int32
	BCDDevice          int32
	DeviceClass        int32
	DeviceSubClass     int32
	DeviceProtocol     int32
	ConfigurationValue int32
	NumConfigurations  int32
	Serial             string
	Product            string
	Interfaces         []USBSharedDeviceInterface
}

func (d USBDeviceDescriptor) toProto() *daemon.USBDeviceAttach {
	return &daemon.USBDeviceAttach{
		ServerTag: d.ServerTag,
		Descriptor_: &daemon.USBDeviceDescriptor{
			DeviceId:           d.DeviceID,
			BusNum:             uint32(d.BusNum),
			DevNum:             uint32(d.DevNum),
			Speed:              uint32(d.Speed),
			VendorId:           uint32(d.VendorID),
			ProductId:          uint32(d.ProductID),
			BcdDevice:          uint32(d.BCDDevice),
			DeviceClass:        uint32(d.DeviceClass),
			DeviceSubClass:     uint32(d.DeviceSubClass),
			DeviceProtocol:     uint32(d.DeviceProtocol),
			ConfigurationValue: uint32(d.ConfigurationValue),
			NumConfigurations:  uint32(d.NumConfigurations),
			Interfaces: common.Map(d.Interfaces, func(iface USBSharedDeviceInterface) *daemon.USBInterface {
				return &daemon.USBInterface{
					InterfaceClass:    uint32(iface.InterfaceClass),
					InterfaceSubClass: uint32(iface.InterfaceSubClass),
					InterfaceProtocol: uint32(iface.InterfaceProtocol),
				}
			}),
			Serial:  d.Serial,
			Product: d.Product,
		},
	}
}

type USBURBRequest struct {
	DeviceID             string
	Seq                  int64
	Endpoint             int32
	DirectionIn          bool
	TransferFlags        int32
	Setup                []byte
	TransferBufferLength int32
	OutData              []byte
	NumberOfPackets      int32
	StartFrame           int32
	Interval             int32
	IsoPackets           []USBIsoPacket
}

func usbURBRequestFromGRPC(request *daemon.USBURBRequest) USBURBRequest {
	rawPackets := request.GetIsoPackets()
	isoPackets := make([]USBIsoPacket, len(rawPackets))
	for i, packet := range rawPackets {
		isoPackets[i] = USBIsoPacket{
			Offset:       packet.GetOffset(),
			Length:       packet.GetLength(),
			ActualLength: packet.GetActualLength(),
			Status:       packet.GetStatus(),
		}
	}
	return USBURBRequest{
		DeviceID:             request.GetDeviceId(),
		Seq:                  int64(request.GetSeq()),
		Endpoint:             int32(request.GetEndpoint()),
		DirectionIn:          request.GetDirectionIn(),
		TransferFlags:        int32(request.GetTransferFlags()),
		Setup:                request.GetSetup(),
		TransferBufferLength: int32(request.GetTransferBufferLength()),
		OutData:              request.GetOutData(),
		NumberOfPackets:      request.GetNumberOfPackets(),
		StartFrame:           request.GetStartFrame(),
		Interval:             request.GetInterval(),
		IsoPackets:           isoPackets,
	}
}

type USBURBResponse struct {
	DeviceID     string
	Seq          int64
	Status       int32
	ActualLength int32
	InData       []byte
	IsoPackets   []USBIsoPacket
}

func (r USBURBResponse) toProto() *daemon.USBURBResponse {
	return &daemon.USBURBResponse{
		DeviceId:     r.DeviceID,
		Seq:          uint64(r.Seq),
		Status:       r.Status,
		ActualLength: r.ActualLength,
		InData:       r.InData,
		IsoPackets: common.Map(r.IsoPackets, func(packet USBIsoPacket) *daemon.USBIsoPacket {
			return &daemon.USBIsoPacket{
				Offset:       packet.Offset,
				Length:       packet.Length,
				ActualLength: packet.ActualLength,
				Status:       packet.Status,
			}
		}),
	}
}

type USBProviderSession struct {
	stream     daemon.StartedService_ProvideUSBDevicesClient
	ctx        context.Context
	cancel     context.CancelFunc
	sendAccess sync.Mutex
	closeOnce  sync.Once
	closeDone  chan struct{}
}

func (s *USBProviderSession) send(message *daemon.USBProviderMessage) error {
	s.sendAccess.Lock()
	defer s.sendAccess.Unlock()
	select {
	case <-s.ctx.Done():
		return os.ErrClosed
	default:
	}
	return s.stream.Send(message)
}

func (s *USBProviderSession) AttachDevice(descriptor USBDeviceDescriptor) error {
	return s.send(&daemon.USBProviderMessage{Message: &daemon.USBProviderMessage_Attach{Attach: descriptor.toProto()}})
}

func (s *USBProviderSession) DetachDevice(deviceID string) error {
	return s.send(&daemon.USBProviderMessage{Message: &daemon.USBProviderMessage_Detach{Detach: &daemon.USBDeviceDetach{DeviceId: deviceID}}})
}

func (s *USBProviderSession) SendURBResponse(response USBURBResponse) error {
	return s.send(&daemon.USBProviderMessage{Message: &daemon.USBProviderMessage_UrbResponse{UrbResponse: response.toProto()}})
}

func (s *USBProviderSession) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
		_ = s.stream.CloseSend()
	})
	<-s.closeDone
	return nil
}

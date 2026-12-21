//go:build with_tailscale

package tailscale

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tailscale/tailcat"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

func newTailcatStack(ctx context.Context, logger logger.ContextLogger, handler tun.Handler) func(tailcat.StackOptions) (tailcat.Stack, error) {
	return func(options tailcat.StackOptions) (tailcat.Stack, error) {
		stackDevice, err := device.New(device.Options{
			Context:             ctx,
			Logger:              logger,
			Handler:             handler,
			UDPTimeout:          C.UDPTimeout,
			ICMPTimeout:         C.ICMPTimeout,
			InterfaceFinder:     service.FromContext[adapter.NetworkManager](ctx).InterfaceFinder(),
			MemoryPressure:      oomkiller.MemoryPressure(ctx),
			MTU:                 options.MTU,
			PacketFrontHeadroom: options.FrontHeadroom,
			PacketRearHeadroom:  options.RearHeadroom,
			RouteByDestination:  options.RouteByDestination,
			Configuration: device.Configuration{
				MTU:     options.MTU,
				Address: []netip.Prefix{options.Address},
			},
		})
		if err != nil {
			return nil, err
		}
		stackDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
			options.WriteOutbound(packetBuffers)
			return nil
		})
		return stackDevice, nil
	}
}

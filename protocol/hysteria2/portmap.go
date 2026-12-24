package hysteria2

import (
	"context"
	"slices"
	"time"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic/hysteria2/realm"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
)

func newPortMappingOptions(ctx context.Context, options *option.Hysteria2RealmPortMapping, dialerOptions option.DialerOptions) (*realm.PortMappingOptions, error) {
	mappingDialer, err := dialer.NewDefault(ctx, dialerOptions)
	if err != nil {
		return nil, E.Cause(err, "create realm port mapping dialer")
	}
	return &realm.PortMappingOptions{
		Timeout:  time.Duration(options.Timeout),
		Lifetime: time.Duration(options.Lifetime),
		Interfaces: func(ctx context.Context) ([]control.Interface, *control.Interface, error) {
			finder, monitor, err := mappingDialer.InterfaceFinder(ctx)
			if err != nil {
				return nil, nil, err
			}
			var (
				interfaces   []control.Interface
				myInterfaces []string
				preferred    *control.Interface
			)
			if monitor != nil {
				interfaces = finder.Interfaces()
				myInterfaces = monitor.MyInterfaces()
				preferred = monitor.DefaultInterface()
				if preferred != nil && slices.Contains(myInterfaces, preferred.Name) {
					preferred = nil
				}
			} else {
				interfaces, err = control.Interfaces()
				if err != nil {
					return nil, nil, err
				}
			}
			if bindInterface := mappingDialer.BindInterface(); bindInterface != "" {
				if slices.Contains(myInterfaces, bindInterface) {
					return nil, nil, E.New("cannot map ports on local TUN interface ", bindInterface)
				}
				iface := common.Find(interfaces, func(iface control.Interface) bool {
					return iface.Name == bindInterface
				})
				if iface.Name == "" {
					return nil, nil, E.New("no such network interface: ", bindInterface)
				}
				return []control.Interface{iface}, preferred, nil
			}
			if len(myInterfaces) > 0 {
				interfaces = common.Filter(interfaces, func(iface control.Interface) bool {
					return !slices.Contains(myInterfaces, iface.Name)
				})
			}
			return interfaces, preferred, nil
		},
		GatewayAddresses: mappingDialer.GatewayAddresses,
		BindDialer:       mappingDialer.Bind,
	}, nil
}

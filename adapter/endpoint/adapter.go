package endpoint

import (
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/option"
)

type Adapter struct {
	outbound.Adapter
}

func NewAdapter(endpointType string, endpointTag string, network []string, dependencies []string) Adapter {
	return Adapter{
		Adapter: outbound.NewAdapter(endpointType, endpointTag, network, dependencies),
	}
}

func NewAdapterWithDialerOptions(endpointType string, endpointTag string, network []string, dialOptions option.DialerOptions) Adapter {
	return Adapter{
		Adapter: outbound.NewAdapterWithDialerOptions(endpointType, endpointTag, network, dialOptions),
	}
}

func (a *Adapter) IsEndpoint() {
}

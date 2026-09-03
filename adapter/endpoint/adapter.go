package endpoint

import (
	"context"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

var (
	ErrNotReady      = E.New("endpoint is not ready yet")
	ErrSuspended     = E.Cause(context.Canceled, "endpoint suspended")
	ErrLoginRequired = E.New("login required")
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

package endpoint

import (
	"context"

	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

var (
	ErrNotReady      = E.New("endpoint is not ready yet")
	ErrSuspended     = E.Cause(context.Canceled, "endpoint suspended")
	ErrLoginRequired = E.New("login required")
)

type Adapter struct {
	endpointType string
	endpointTag  string
	network      []string
	dependencies []string
}

func NewAdapter(endpointType string, endpointTag string, network []string, dependencies []string) Adapter {
	return Adapter{
		endpointType: endpointType,
		endpointTag:  endpointTag,
		network:      network,
		dependencies: dependencies,
	}
}

func NewAdapterWithDialerOptions(endpointType string, endpointTag string, network []string, dialOptions option.DialerOptions) Adapter {
	var dependencies []string
	if dialOptions.Detour.Tag != "" {
		dependencies = []string{dialOptions.Detour.Tag}
	}
	return NewAdapter(endpointType, endpointTag, network, dependencies)
}

func (a *Adapter) Type() string {
	return a.endpointType
}

func (a *Adapter) Tag() string {
	return a.endpointTag
}

func (a *Adapter) Network() []string {
	return a.network
}

func (a *Adapter) Dependencies() []string {
	return a.dependencies
}

func (a *Adapter) IsEndpoint() {
}

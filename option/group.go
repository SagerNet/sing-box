package option

import "github.com/sagernet/sing/common/json/badoption"

type SelectorOutboundOptions struct {
	Outbounds                 []OutboundReference `json:"outbounds"`
	Default                   OutboundReference   `json:"default,omitzero"`
	InterruptExistConnections bool                `json:"interrupt_exist_connections,omitempty"`
}

type URLTestOutboundOptions struct {
	Outbounds                 []OutboundReference `json:"outbounds"`
	URL                       string              `json:"url,omitempty"`
	Interval                  badoption.Duration  `json:"interval,omitempty"`
	Tolerance                 uint16              `json:"tolerance,omitempty"`
	IdleTimeout               badoption.Duration  `json:"idle_timeout,omitempty"`
	InterruptExistConnections bool                `json:"interrupt_exist_connections,omitempty"`
}

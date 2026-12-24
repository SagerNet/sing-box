package adapter

import (
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
)

type NetworkNamespaceManager interface {
	ResolvePath(nameOrPath string) string
	InterfaceFinder(nameOrPath string) (control.InterfaceFinder, tun.DefaultInterfaceMonitor, error)
}

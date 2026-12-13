package device

import (
	"net"
	"sync"

	"github.com/sagernet/sing-tun"
)

var autoNameAccess sync.Mutex

func OpenTun(options *tun.Options, namePrefix, previousName string) (tun.Tun, error) {
	if options.Name == "" {
		autoNameAccess.Lock()
		defer autoNameAccess.Unlock()
		if previousName != "" {
			if _, err := net.InterfaceByName(previousName); err != nil {
				options.Name = previousName
			}
		}
		if options.Name == "" {
			options.Name = tun.CalculateInterfaceName(namePrefix)
		}
	}
	return tun.New(*options)
}

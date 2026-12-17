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
		options.Name = tun.CalculateInterfaceName(namePrefix)
		if options.Name != "" && previousName != "" {
			if _, err := net.InterfaceByName(previousName); err != nil {
				options.Name = previousName
			}
		}
	}
	device, err := tun.New(*options)
	if err != nil {
		return nil, err
	}
	if options.Name == "" {
		options.Name, err = device.Name()
		if err != nil {
			device.Close()
			return nil, err
		}
	}
	return device, nil
}

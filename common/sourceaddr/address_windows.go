package sourceaddr

import (
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

func systemAddresses(interfaces []control.Interface) ([]address, error) {
	rows, err := winipcfg.GetUnicastIPAddressTable(windows.AF_UNSPEC)
	if err != nil {
		return nil, E.Cause(err, "get unicast IP address table")
	}
	interfaceNames := make(map[uint32]string, len(interfaces))
	for _, iif := range interfaces {
		interfaceNames[uint32(iif.Index)] = iif.Name
	}
	addresses := make([]address, 0, len(rows))
	for _, row := range rows {
		if row.SkipAsSource || row.DadState != winipcfg.DadStatePreferred || row.PreferredLifetime == 0 {
			continue
		}
		interfaceName, loaded := interfaceNames[row.InterfaceIndex]
		if !loaded {
			continue
		}
		addresses = append(addresses, address{
			addr:          row.Address.Addr().WithZone(""),
			interfaceName: interfaceName,
			preferred:     row.SuffixOrigin == winipcfg.SuffixOriginRandom,
			lifetime:      row.PreferredLifetime,
		})
	}
	return addresses, nil
}

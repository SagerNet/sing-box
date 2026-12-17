//go:build !linux && !darwin && !windows

package sourceaddr

import "github.com/sagernet/sing/common/control"

func systemAddresses(interfaces []control.Interface) ([]address, error) {
	return interfaceAddresses(interfaces), nil
}

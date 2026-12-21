// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package winenv

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func IsDomainJoined() bool {
	var domain *uint16
	var status uint32
	if err := windows.NetGetJoinInformation(nil, &domain, &status); err != nil {
		return false
	}
	windows.NetApiBufferFree((*byte)(unsafe.Pointer(domain)))
	return status == windows.NetSetupDomainName
}

//go:build darwin && !ios && cgo

package route

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework SystemConfiguration

#import <Foundation/Foundation.h>
#import <SystemConfiguration/SystemConfiguration.h>
#include <net/if.h>

static char *boxGatewayMACAddress(unsigned int interfaceIndex, const char *gateway) {
	@autoreleasepool {
		char name[IF_NAMESIZE];
		if (!if_indextoname(interfaceIndex, name)) {
			return NULL;
		}
		NSArray *patterns = @[@"State:/Network/Service/[^/]+/IPv4"];
		NSDictionary *services = CFBridgingRelease(SCDynamicStoreCopyMultiple(NULL, NULL, (__bridge CFArrayRef)patterns));
		for (NSDictionary *service in services.allValues) {
			if ([service[@"InterfaceName"] isEqualToString:@(name)] && [service[@"ARPResolvedIPAddress"] isEqualToString:@(gateway)]) {
				NSString *address = service[@"ARPResolvedHardwareAddress"];
				if (address) {
					return strdup(address.UTF8String);
				}
			}
		}
		return NULL;
	}
}
*/
import "C"

import (
	"net"
	"net/netip"
	"unsafe"
)

func systemGatewayMACAddress(interfaceIndex int, gateway netip.Addr) net.HardwareAddr {
	address := C.CString(gateway.String())
	defer C.free(unsafe.Pointer(address))
	mac := C.boxGatewayMACAddress(C.uint(interfaceIndex), address)
	if mac == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(mac))
	hardwareAddress, _ := net.ParseMAC(C.GoString(mac))
	return hardwareAddress
}

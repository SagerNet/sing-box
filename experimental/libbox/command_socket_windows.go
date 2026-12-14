package libbox

import (
	"context"
	"net"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

const (
	commandPipePath   = `\\.\pipe\ProtectedPrefix\Administrators\sing-box-windows`
	commandPipeAccess = windows.FILE_GENERIC_READ | windows.FILE_WRITE_DATA
)

func dialCommandSocket(ctx context.Context, _ string) (net.Conn, error) {
	return winio.DialPipeAccess(ctx, commandPipePath, commandPipeAccess)
}

//go:build !windows

package libbox

import (
	"context"
	"net"
	"path/filepath"
)

func dialCommandSocket(ctx context.Context, _ string) (net.Conn, error) {
	var dialer net.Dialer
	return dialer.DialContext(ctx, "unix", filepath.Join(sBasePath, "command.sock"))
}

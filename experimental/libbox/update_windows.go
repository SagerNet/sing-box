package libbox

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/experimental/desktop"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	UpdateStarted        = desktop.UpdateStarted
	UpdateSignerMismatch = desktop.UpdateSignerMismatch
	UpdateNotNewer       = desktop.UpdateNotNewer
)

func (c *CommandClient) InstallUpdate(installerPath string) (int32, error) {
	response, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*rpc.InstallUpdateResponse, error) {
		return client.InstallUpdate(ctx, &rpc.InstallUpdateRequest{InstallerPath: installerPath})
	})
	if err != nil {
		return 0, E.Cause(err, "install update")
	}
	return int32(response.Result), nil
}

func (h *windowsCommandHandler) InstallUpdate(ctx context.Context, request *rpc.InstallUpdateRequest) (*rpc.InstallUpdateResponse, error) {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	result, err := h.InstallOwnerUpdate(request.InstallerPath, sTempPath)
	if err != nil {
		return nil, err
	}
	return &rpc.InstallUpdateResponse{Result: rpc.InstallUpdateResult(result)}, nil
}

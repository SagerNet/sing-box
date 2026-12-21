//go:build with_tailscale

package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/taildrop"
	E "github.com/sagernet/sing/common/exceptions"
)

func (t *Endpoint) SendTaildropFile(ctx context.Context, peerStableID string, fileName string, size int64, content io.Reader, progress func(sentBytes int64)) error {
	err := taildrop.Send(ctx, t.client, peerStableID, taildrop.File{
		Name:    fileName,
		Size:    size,
		Content: content,
	}, progress)
	if errors.Is(err, taildrop.ErrCanceled) {
		return E.New(fmt.Sprintf(locale.Current().TaildropSendCanceled, fileName))
	}
	return err
}

func taildropTargets(snapshot *tailscale.Snapshot) (canShareFiles bool, targets map[string]bool) {
	if !taildrop.Enabled(snapshot) {
		return false, nil
	}
	targets = make(map[string]bool)
	for _, peer := range snapshot.Network.Peers {
		if taildrop.CanSendTo(snapshot, peer) {
			targets[peer.StableID] = true
		}
	}
	return true, targets
}

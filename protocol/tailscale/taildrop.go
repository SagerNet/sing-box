//go:build with_tailscale

package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/taildrop"
	"github.com/sagernet/sing/common/logger"
)

const taildropNotificationTypeID = 11

type taildropManager struct {
	ctx               context.Context
	logger            logger.ContextLogger
	tag               string
	directory         string
	platformInterface adapter.PlatformInterface

	inbox     atomic.Pointer[taildrop.Inbox]
	ready     chan struct{}
	markReady func()
	done      chan struct{}
	closeOnce sync.Once

	statusAccess sync.Mutex
	statusSignal chan struct{}
}

func newTaildropManager(ctx context.Context, logger logger.ContextLogger, tag string, directory string, platformInterface adapter.PlatformInterface) *taildropManager {
	ready := make(chan struct{})
	return &taildropManager{
		ctx:               ctx,
		logger:            logger,
		tag:               tag,
		directory:         directory,
		platformInterface: platformInterface,
		ready:             ready,
		markReady:         sync.OnceFunc(func() { close(ready) }),
		done:              make(chan struct{}),
		statusSignal:      make(chan struct{}),
	}
}

func (m *taildropManager) start(client *tailscale.Client) {
	defer m.markReady()
	if C.IsTvOS {
		return
	}
	m.inbox.Store(taildrop.NewInbox(taildrop.InboxOptions{
		Context:   m.ctx,
		Logger:    m.logger,
		Directory: m.directory,
		Client:    client,
		OnEvent:   m.handleEvent,
	}))
}

func (m *taildropManager) close() error {
	var err error
	m.closeOnce.Do(func() {
		close(m.done)
		m.markReady()
		inbox := m.inbox.Load()
		if inbox != nil {
			err = inbox.Close()
		}
	})
	return err
}

func (m *taildropManager) handleEvent(event taildrop.Event) {
	receivingName := "receiving/" + event.SenderID + "/" + event.Name
	switch event.Type {
	case taildrop.EventReceiveStarted:
		m.sendNotification(receivingName, fmt.Sprintf(locale.FromContext(m.ctx).TaildropReceiving, event.Name, event.SenderName))
	case taildrop.EventReceiveFinished:
		m.cancelNotification(receivingName)
		if event.Err == nil {
			m.sendNotification(event.SavedName, fmt.Sprintf(locale.FromContext(m.ctx).TaildropReceived, event.SavedName, event.SenderName))
		}
	}
	m.notifyStatusChanged()
}

func (m *taildropManager) statusChanged() <-chan struct{} {
	m.statusAccess.Lock()
	defer m.statusAccess.Unlock()
	return m.statusSignal
}

func (m *taildropManager) notifyStatusChanged() {
	m.statusAccess.Lock()
	defer m.statusAccess.Unlock()
	close(m.statusSignal)
	m.statusSignal = make(chan struct{})
}

func (m *taildropManager) fileCounts() (waiting int32, receiving int32, unread int32) {
	inbox := m.inbox.Load()
	if inbox == nil {
		return 0, 0, 0
	}
	return int32(inbox.Waiting()), int32(len(inbox.Transfers())), int32(inbox.Unread())
}

func (m *taildropManager) sendNotification(name string, body string) {
	if m.platformInterface == nil || !m.platformInterface.UsePlatformNotification() {
		return
	}
	err := m.platformInterface.SendNotification(&adapter.Notification{
		Identifier: "taildrop/" + m.tag + "/" + name,
		TypeName:   "Taildrop Notifications",
		TypeID:     taildropNotificationTypeID,
		Title:      "Taildrop",
		Body:       body,
		OpenURL:    "sing-box:taildrop?endpoint=" + percentEscape(m.tag),
	})
	if err != nil {
		m.logger.Error("taildrop: send notification: ", err)
	}
}

func (m *taildropManager) cancelNotification(name string) {
	if m.platformInterface == nil || !m.platformInterface.UsePlatformNotification() {
		return
	}
	err := m.platformInterface.CancelNotification("taildrop/"+m.tag+"/"+name, taildropNotificationTypeID)
	if err != nil {
		m.logger.Error("taildrop: cancel notification: ", err)
	}
}

func percentEscape(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func (t *Endpoint) SubscribeTaildropInbox(ctx context.Context, fn func(*adapter.TaildropInbox)) error {
	manager := t.taildrop
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-manager.ready:
	}
	inbox := manager.inbox.Load()
	if inbox == nil {
		fn(&adapter.TaildropInbox{})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-manager.done:
			return os.ErrClosed
		}
	}
	for {
		changed := inbox.Changed()
		files, err := inbox.Files()
		if errors.Is(err, os.ErrClosed) {
			return err
		}
		result := &adapter.TaildropInbox{}
		for _, file := range files {
			result.Files = append(result.Files, &adapter.TaildropFile{
				Name:       file.Name,
				Size:       file.Size,
				SenderName: file.SenderName,
				ModifiedAt: file.ModTime.Unix(),
			})
		}
		for _, transfer := range inbox.Transfers() {
			result.Receiving = append(result.Receiving, &adapter.TaildropReceivingFile{
				Name:          transfer.Name,
				Size:          transfer.Size,
				ReceivedBytes: transfer.ReceivedBytes,
				SenderID:      transfer.SenderID,
				SenderName:    transfer.SenderName,
			})
		}
		fn(result)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

func (t *Endpoint) MarkTaildropInboxRead() error {
	inbox := t.taildrop.inbox.Load()
	if inbox == nil || inbox.Unread() == 0 {
		return nil
	}
	inbox.MarkRead()
	t.taildrop.notifyStatusChanged()
	return nil
}

func (t *Endpoint) OpenTaildropFile(fileName string) (io.ReadCloser, int64, error) {
	inbox := t.taildrop.inbox.Load()
	if inbox == nil {
		return nil, 0, os.ErrNotExist
	}
	return inbox.Open(fileName)
}

func (t *Endpoint) DeleteTaildropFile(fileName string) error {
	inbox := t.taildrop.inbox.Load()
	if inbox == nil {
		return os.ErrNotExist
	}
	err := inbox.Delete(fileName)
	if err != nil {
		return err
	}
	t.taildrop.notifyStatusChanged()
	return nil
}

func (t *Endpoint) CancelTaildropReceiving(senderID string, fileName string) error {
	inbox := t.taildrop.inbox.Load()
	if inbox != nil {
		inbox.Cancel(senderID, fileName)
	}
	return nil
}

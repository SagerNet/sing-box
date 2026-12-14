//go:build windows || (linux && !android)

package libbox

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/daemon"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func (c *CommandClient) desktopClient() (rpc.DesktopClient, context.Context, error) {
	if c.remote != nil {
		return nil, nil, E.New("a local service connection is required")
	}
	_, ctx, err := c.getClientForCall()
	if err != nil {
		return nil, nil, err
	}
	c.clientAccess.RLock()
	defer c.clientAccess.RUnlock()
	if c.grpcConn == nil {
		return nil, nil, os.ErrClosed
	}
	return rpc.NewDesktopClient(c.grpcConn), ctx, nil
}

func callDesktopWithResult[T any](c *CommandClient, call func(context.Context, rpc.DesktopClient) (T, error)) (T, error) {
	client, ctx, err := c.desktopClient()
	if err != nil {
		var zero T
		return zero, err
	}
	if c.standalone {
		defer c.closeConnection()
	}
	return call(ctx, client)
}

const (
	DaemonOwnershipAvailable = int32(rpc.DaemonOwnership_DAEMON_OWNERSHIP_AVAILABLE)
	DaemonOwnershipCaller    = int32(rpc.DaemonOwnership_DAEMON_OWNERSHIP_CALLER)
	DaemonOwnershipOther     = int32(rpc.DaemonOwnership_DAEMON_OWNERSHIP_OTHER)
)

func (c *CommandClient) GetServiceOwnership() (int32, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (int32, error) {
		info, err := client.GetDaemonInfo(ctx, &emptypb.Empty{})
		if err != nil {
			return 0, E.Cause(err, "get daemon info")
		}
		return int32(info.Ownership), nil
	})
}

func (c *CommandClient) ClaimService() error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.ClaimService(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "claim service")
	}
	return nil
}

func (c *CommandClient) TakeOverService() error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.TakeOverService(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "take over service")
	}
	return nil
}

func (c *CommandClient) StartOrReloadService(configContent string) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.StartOrReloadService(ctx, wrapperspb.String(configContent))
	})
	if err != nil {
		return E.Cause(err, "start or reload service")
	}
	return nil
}

const (
	ServiceStatusIdle     = int32(daemon.ServiceStatus_IDLE)
	ServiceStatusStarting = int32(daemon.ServiceStatus_STARTING)
	ServiceStatusStarted  = int32(daemon.ServiceStatus_STARTED)
	ServiceStatusStopping = int32(daemon.ServiceStatus_STOPPING)
	ServiceStatusFatal    = int32(daemon.ServiceStatus_FATAL)
)

type ServiceStatusHandler interface {
	OnStatusUpdate(status int32, errorMessage string)
	OnError(message string)
}

type ServiceStatusSubscription struct {
	streamSession
}

func (c *CommandClient) SubscribeServiceStatus(handler ServiceStatusHandler) (*ServiceStatusSubscription, error) {
	session := new(ServiceStatusSubscription)
	err := subscribeStatus(c, &session.streamSession, "service status", false, func(ctx context.Context, client daemon.StartedServiceClient) (grpc.ServerStreamingClient[daemon.ServiceStatus], error) {
		return client.SubscribeServiceStatus(ctx, &emptypb.Empty{})
	}, func(update *daemon.ServiceStatus) {
		handler.OnStatusUpdate(int32(update.Status), update.ErrorMessage)
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

type ServiceNotification Notification

type NotificationHandler interface {
	OnNotification(notification ServiceNotification)
	OnCancel(identifier string, typeID int32)
	OnError(message string)
}

type NotificationSubscription struct {
	streamSession
}

func (c *CommandClient) SubscribeNotifications(handler NotificationHandler) (*NotificationSubscription, error) {
	session := new(NotificationSubscription)
	err := subscribeStatus(c, &session.streamSession, "notifications", false, func(ctx context.Context, client daemon.StartedServiceClient) (grpc.ServerStreamingClient[daemon.NotificationEvent], error) {
		return client.SubscribeNotifications(ctx, &emptypb.Empty{})
	}, func(update *daemon.NotificationEvent) {
		switch event := update.Event.(type) {
		case *daemon.NotificationEvent_Send:
			n := event.Send
			handler.OnNotification(ServiceNotification{
				Identifier: n.Identifier,
				TypeName:   n.TypeName,
				TypeID:     n.TypeID,
				Title:      n.Title,
				Subtitle:   n.Subtitle,
				Body:       n.Body,
				OpenURL:    n.OpenURL,
			})
		case *daemon.NotificationEvent_Cancel:
			handler.OnCancel(event.Cancel.Identifier, event.Cancel.TypeID)
		}
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

type WorkingDirectoryInfo struct {
	Path string
	Size int64
}

func (c *CommandClient) GetWorkingDirectory() (WorkingDirectoryInfo, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (WorkingDirectoryInfo, error) {
		info, err := client.GetWorkingDirectory(ctx, &emptypb.Empty{})
		if err != nil {
			return WorkingDirectoryInfo{}, err
		}
		return WorkingDirectoryInfo{Path: info.Path, Size: info.Size}, nil
	})
}

func (c *CommandClient) DestroyWorkingDirectory() error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.DestroyWorkingDirectory(ctx, &emptypb.Empty{})
	})
	return err
}

type SecuritySettings struct {
	Available           bool
	InsecureModeEnabled bool
}

func (c *CommandClient) GetSecuritySettings() (SecuritySettings, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (SecuritySettings, error) {
		settings, err := client.GetSecuritySettings(ctx, &emptypb.Empty{})
		if err != nil {
			return SecuritySettings{}, err
		}
		return SecuritySettings{Available: settings.Available, InsecureModeEnabled: settings.InsecureModeEnabled}, nil
	})
}

func (c *CommandClient) SetInsecureModeEnabled(enabled bool) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.SetInsecureModeEnabled(ctx, wrapperspb.Bool(enabled))
	})
	return err
}

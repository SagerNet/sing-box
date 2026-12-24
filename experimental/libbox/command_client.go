package libbox

import (
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type CommandClient struct {
	handler           CommandClientHandler
	grpcConn          *grpc.ClientConn
	grpcClient        *commandServiceClient
	grpcManagedClient daemon.ManagedServiceClient
	options           CommandClientOptions
	remote            *remoteConnection
	ctx               context.Context
	cancel            context.CancelFunc
	clientAccess      sync.RWMutex
	connectAccess     sync.Mutex
	standalone        bool
	standaloneCalls   int
}

type commandServiceClient struct {
	daemon.StartedServiceClient
	apiAccess  sync.Mutex
	negotiated *commandAPI
}

type commandAPI struct {
	version int32
	vpn     vpnclient.Client
}

func (c *commandServiceClient) api(ctx context.Context) (*commandAPI, error) {
	c.apiAccess.Lock()
	defer c.apiAccess.Unlock()
	if c.negotiated == nil {
		version, err := c.GetVersion(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get version")
		}
		c.negotiated = &commandAPI{
			version: version.ApiVersion,
			vpn:     vpnclient.New(c.StartedServiceClient, version.ApiVersion),
		}
	}
	return c.negotiated, nil
}

type CommandClientOptions struct {
	Commands       []int32
	StatusInterval int64
}

type CommandClientHandler interface {
	Connected()
	Disconnected(message string)
	SetDefaultLogLevel(level int32)
	ClearLogs()
	WriteLogs(messageList []LogEntry)
	WriteStatus(message StatusMessage)
	WriteGroups(message []OutboundGroup)
	WriteOutbounds(message []OutboundGroupItem)
	InitializeClashMode(modeList []string, currentMode string)
	UpdateClashMode(newMode string)
	WriteConnectionEvents(events *ConnectionEvents)
}

type LogEntry struct {
	Level   int32
	Message string
}

type XPCDialer interface {
	DialXPC() (int32, error)
}

var sXPCDialer XPCDialer

func SetXPCDialer(dialer XPCDialer) {
	sXPCDialer = dialer
}

func NewStandaloneCommandClient() *CommandClient {
	ctx, cancel := context.WithCancel(context.Background())
	return &CommandClient{
		ctx:        ctx,
		cancel:     cancel,
		standalone: true,
	}
}

func NewCommandClient(handler CommandClientHandler, options CommandClientOptions) *CommandClient {
	ctx, cancel := context.WithCancel(context.Background())
	return &CommandClient{
		handler: handler,
		options: options,
		ctx:     ctx,
		cancel:  cancel,
	}
}

func unaryClientAuthInterceptor(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if sCommandServerSecret != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-command-secret", sCommandServerSecret)
	}
	return invoker(ctx, method, req, reply, cc, opts...)
}

func streamClientAuthInterceptor(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	if sCommandServerSecret != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-command-secret", sCommandServerSecret)
	}
	return streamer(ctx, desc, cc, method, opts...)
}

const (
	commandClientDialAttempts  = 10
	commandClientDialBaseDelay = 100 * time.Millisecond
	commandClientDialStepDelay = 50 * time.Millisecond
	commandClientProbeTimeout  = 2 * time.Second
)

func commandClientDialDelay(attempt int) time.Duration {
	return commandClientDialBaseDelay + time.Duration(attempt)*commandClientDialStepDelay
}

func dialTarget() (string, func(context.Context, string) (net.Conn, error)) {
	if sXPCDialer != nil {
		return "passthrough:///xpc", func(ctx context.Context, _ string) (net.Conn, error) {
			fileDescriptor, err := sXPCDialer.DialXPC()
			if err != nil {
				return nil, E.Cause(err, "dial xpc")
			}
			return networkConnectionFromFileDescriptor(fileDescriptor)
		}
	}
	if sCommandServerListenPort == 0 {
		return "passthrough:///command-socket", dialCommandSocket
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(int(sCommandServerListenPort))), nil
}

func networkConnectionFromFileDescriptor(fileDescriptor int32) (net.Conn, error) {
	file := os.NewFile(uintptr(fileDescriptor), "xpc-command-socket")
	if file == nil {
		return nil, E.New("invalid file descriptor")
	}
	networkConnection, err := net.FileConn(file)
	if err != nil {
		file.Close()
		return nil, E.Cause(err, "create connection from fd")
	}
	file.Close()
	return networkConnection, nil
}

func localDialOptions(contextDialer func(context.Context, string) (net.Conn, error)) []grpc.DialOption {
	options := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(daemon.UnaryClientLocaleInterceptor, unaryClientAuthInterceptor),
		grpc.WithChainStreamInterceptor(daemon.StreamClientLocaleInterceptor, streamClientAuthInterceptor),
	}
	if contextDialer != nil {
		options = append(options, grpc.WithContextDialer(contextDialer))
	}
	return options
}

// establishConnection dials the command server the client is bound to: the
// local command server (over socket/XPC) or a remote API service.
func (c *CommandClient) establishConnection(ctx context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
	if c.remote != nil {
		return c.dialRemote(ctx)
	}
	target, contextDialer := dialTarget()
	return c.dialWithRetry(ctx, target, localDialOptions(contextDialer), !c.standalone)
}

// dialWithRetry connects to the local command server. For a handler-bound
// client the retry loop waits out the server starting up: WaitForReady keeps
// the probe redialing and the loop reissues it with a growing delay, so a
// freshly launched extension is picked up without surfacing a transient
// "unavailable" to the UI. A standalone client issues a single fail-fast
// probe instead: it serves a query from a UI that does not own the service
// lifecycle, and a server that is not running is reported immediately.
func (c *CommandClient) dialWithRetry(ctx context.Context, target string, dialOptions []grpc.DialOption, retryDial bool) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
	if !retryDial {
		connection, err := grpc.NewClient(target, dialOptions...)
		if err != nil {
			return nil, nil, E.Cause(err, "create command client")
		}
		client := daemon.NewStartedServiceClient(connection)
		probeCtx, cancel := context.WithTimeout(ctx, commandClientProbeTimeout)
		_, err = client.GetStartedAt(probeCtx, &emptypb.Empty{}, grpc.WaitForReady(false))
		cancel()
		if err != nil {
			connection.Close()
			return nil, nil, E.Cause(err, "probe command server")
		}
		return connection, client, nil
	}

	var connection *grpc.ClientConn
	var client daemon.StartedServiceClient
	var lastError error

	for attempt := range commandClientDialAttempts {
		if connection == nil {
			var err error
			connection, err = grpc.NewClient(target, dialOptions...)
			if err != nil {
				lastError = err
				select {
				case <-ctx.Done():
					return nil, nil, ctx.Err()
				case <-time.After(commandClientDialDelay(attempt)):
				}
				continue
			}
			client = daemon.NewStartedServiceClient(connection)
		}
		probeCtx, cancel := context.WithTimeout(ctx, commandClientDialDelay(attempt))
		_, err := client.GetStartedAt(probeCtx, &emptypb.Empty{}, grpc.WaitForReady(true))
		cancel()
		if err == nil {
			return connection, client, nil
		}
		lastError = err
		if ctx.Err() != nil {
			break
		}
	}

	if connection != nil {
		connection.Close()
	}
	return nil, nil, E.Cause(lastError, "probe command server")
}

func (c *CommandClient) dialRemote(ctx context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
	connection, err := grpc.NewClient(c.remote.target, c.remote.dialOptions...)
	if err != nil {
		return nil, nil, E.Cause(err, "create remote command client")
	}
	client := daemon.NewStartedServiceClient(connection)
	probeCtx, cancel := context.WithTimeout(ctx, commandClientRemoteProbeTimeout)
	defer cancel()
	_, err = client.GetStartedAt(probeCtx, &emptypb.Empty{})
	if err != nil {
		connection.Close()
		return nil, nil, E.Cause(err, "connect to remote server")
	}
	return connection, client, nil
}

func (c *CommandClient) Connect() error {
	return c.connect(c.establishConnection)
}

func (c *CommandClient) ConnectWithFD(fd int32) error {
	networkConnection, err := networkConnectionFromFileDescriptor(fd)
	if err != nil {
		return err
	}
	err = c.connect(func(ctx context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
		return c.dialWithRetry(ctx, "passthrough:///xpc", localDialOptions(func(context.Context, string) (net.Conn, error) {
			return networkConnection, nil
		}), false)
	})
	if err != nil {
		networkConnection.Close()
	}
	return err
}

func (c *CommandClient) connect(dial func(context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error)) error {
	ctx, cancel := context.WithCancel(context.Background())
	c.clientAccess.Lock()
	c.cancel()
	previousConnection := c.grpcConn
	c.grpcConn = nil
	c.grpcClient = nil
	c.grpcManagedClient = nil
	c.ctx = ctx
	c.cancel = cancel
	c.clientAccess.Unlock()
	common.Close(common.PtrOrNil(previousConnection))

	c.connectAccess.Lock()
	if ctx.Err() != nil {
		c.connectAccess.Unlock()
		return ctx.Err()
	}
	c.closeConnection()
	connection, client, err := dial(ctx)
	if err != nil {
		c.connectAccess.Unlock()
		return err
	}
	c.clientAccess.Lock()
	if ctx.Err() != nil {
		c.clientAccess.Unlock()
		c.connectAccess.Unlock()
		connection.Close()
		return ctx.Err()
	}
	c.grpcConn = connection
	c.grpcClient = &commandServiceClient{StartedServiceClient: client}
	c.grpcManagedClient = daemon.NewManagedServiceClient(connection)
	c.clientAccess.Unlock()
	c.connectAccess.Unlock()

	c.handler.Connected()
	return c.dispatchCommands(client, ctx)
}

func (c *CommandClient) dispatchCommands(client daemon.StartedServiceClient, ctx context.Context) error {
	for _, command := range c.options.Commands {
		switch command {
		case CommandLog:
			go c.handleLogStream(client, ctx)
		case CommandStatus:
			go c.handleStatusStream(client, ctx)
		case CommandGroup:
			go c.handleGroupStream(client, ctx)
		case CommandClashMode:
			go c.handleClashModeStream(client, ctx)
		case CommandConnections:
			go c.handleConnectionsStream(client, ctx)
		case CommandOutbounds:
			go c.handleOutboundsStream(client, ctx)
		default:
			return E.New("unknown command: ", command)
		}
	}
	return nil
}

func (c *CommandClient) Disconnect() error {
	c.clientAccess.Lock()
	c.cancel()
	connection := c.grpcConn
	c.grpcConn = nil
	c.grpcClient = nil
	c.grpcManagedClient = nil
	c.clientAccess.Unlock()
	return common.Close(common.PtrOrNil(connection))
}

func (c *CommandClient) getClientForCall() (*commandServiceClient, context.Context, error) {
	c.clientAccess.Lock()
	if c.grpcClient != nil {
		defer c.clientAccess.Unlock()
		c.standaloneCalls++
		return c.grpcClient, c.ctx, nil
	}
	ctx := c.ctx
	c.clientAccess.Unlock()

	c.connectAccess.Lock()
	defer c.connectAccess.Unlock()

	c.clientAccess.Lock()
	if ctx.Err() != nil {
		c.clientAccess.Unlock()
		return nil, nil, ctx.Err()
	}
	if c.grpcClient != nil {
		defer c.clientAccess.Unlock()
		c.standaloneCalls++
		return c.grpcClient, ctx, nil
	}
	c.clientAccess.Unlock()

	connection, client, err := c.establishConnection(ctx)
	if err != nil {
		return nil, nil, E.Cause(err, "get command client")
	}
	c.clientAccess.Lock()
	if ctx.Err() != nil {
		c.clientAccess.Unlock()
		connection.Close()
		return nil, nil, ctx.Err()
	}
	serviceClient := &commandServiceClient{StartedServiceClient: client}
	c.grpcConn = connection
	c.grpcClient = serviceClient
	c.grpcManagedClient = daemon.NewManagedServiceClient(connection)
	c.standaloneCalls++
	c.clientAccess.Unlock()
	return serviceClient, ctx, nil
}

func (c *CommandClient) closeConnection() {
	c.clientAccess.Lock()
	if c.standalone {
		c.standaloneCalls--
		if c.standaloneCalls > 0 {
			c.clientAccess.Unlock()
			return
		}
	}
	connection := c.grpcConn
	c.grpcConn = nil
	c.grpcClient = nil
	c.grpcManagedClient = nil
	c.clientAccess.Unlock()
	common.Close(common.PtrOrNil(connection))
}

func callWithResult[T any](c *CommandClient, call func(ctx context.Context, client daemon.StartedServiceClient) (T, error)) (T, error) {
	client, ctx, err := c.getClientForCall()
	if err != nil {
		var zero T
		return zero, err
	}
	if c.standalone {
		defer c.closeConnection()
	}
	return call(ctx, client)
}

func callManagedWithResult[T any](c *CommandClient, call func(ctx context.Context, client daemon.ManagedServiceClient) (T, error)) (T, error) {
	_, ctx, err := c.getClientForCall()
	if err != nil {
		var zero T
		return zero, err
	}
	if c.standalone {
		defer c.closeConnection()
	}
	c.clientAccess.RLock()
	client := c.grpcManagedClient
	c.clientAccess.RUnlock()
	if client == nil {
		var zero T
		return zero, os.ErrClosed
	}
	return call(ctx, client)
}

func (c *CommandClient) handleLogStream(client daemon.StartedServiceClient, ctx context.Context) {
	stream, err := client.SubscribeLog(ctx, &emptypb.Empty{})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe log").Error())
		return
	}
	for {
		logMessage, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "log stream recv").Error())
			return
		}
		if logMessage.Reset_ {
			c.handler.ClearLogs()
		}
		if logMessage.DefaultLevel != nil {
			c.handler.SetDefaultLogLevel(int32(*logMessage.DefaultLevel))
		}
		messages := make([]LogEntry, 0, len(logMessage.Messages))
		for _, msg := range logMessage.Messages {
			messages = append(messages, LogEntry{
				Level:   int32(msg.Level),
				Message: msg.Message,
			})
		}
		c.handler.WriteLogs(messages)
	}
}

func (c *CommandClient) handleStatusStream(client daemon.StartedServiceClient, ctx context.Context) {
	interval := c.options.StatusInterval

	stream, err := client.SubscribeStatus(ctx, &daemon.SubscribeStatusRequest{
		Interval: interval,
	})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe status").Error())
		return
	}

	for {
		status, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "status stream recv").Error())
			return
		}
		if status != nil {
			c.handler.WriteStatus(statusMessageFromGRPC(status))
		}
	}
}

func (c *CommandClient) handleGroupStream(client daemon.StartedServiceClient, ctx context.Context) {
	stream, err := client.SubscribeGroups(ctx, &emptypb.Empty{})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe groups").Error())
		return
	}

	for {
		groups, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "groups stream recv").Error())
			return
		}
		c.handler.WriteGroups(outboundGroupsFromGRPC(groups))
	}
}

func (c *CommandClient) handleClashModeStream(client daemon.StartedServiceClient, ctx context.Context) {
	modeStatus, err := client.GetClashModeStatus(ctx, &emptypb.Empty{})
	if err != nil {
		if status.Code(err) != codes.NotFound {
			c.handler.Disconnected(E.Cause(err, "get clash mode status").Error())
			return
		}
		modeStatus = &daemon.ClashModeStatus{}
	}

	if sFixAndroidStack {
		go c.handler.InitializeClashMode(modeStatus.ModeList, modeStatus.CurrentMode)
	} else {
		c.handler.InitializeClashMode(modeStatus.ModeList, modeStatus.CurrentMode)
	}

	if len(modeStatus.ModeList) == 0 {
		return
	}

	stream, err := client.SubscribeClashMode(ctx, &emptypb.Empty{})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return
		}
		c.handler.Disconnected(E.Cause(err, "subscribe clash mode").Error())
		return
	}

	for {
		mode, err := stream.Recv()
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return
			}
			c.handler.Disconnected(E.Cause(err, "clash mode stream recv").Error())
			return
		}
		c.handler.UpdateClashMode(mode.Mode)
	}
}

func (c *CommandClient) handleConnectionsStream(client daemon.StartedServiceClient, ctx context.Context) {
	interval := c.options.StatusInterval

	stream, err := client.SubscribeConnections(ctx, &daemon.SubscribeConnectionsRequest{
		Interval: interval,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			c.handler.WriteConnectionEvents(&ConnectionEvents{batch: &daemon.ConnectionEvents{Reset_: true}})
			return
		}
		c.handler.Disconnected(E.Cause(err, "subscribe connections").Error())
		return
	}

	for {
		events, err := stream.Recv()
		if err != nil {
			if status.Code(err) == codes.Unimplemented {
				c.handler.WriteConnectionEvents(&ConnectionEvents{batch: &daemon.ConnectionEvents{Reset_: true}})
				return
			}
			c.handler.Disconnected(E.Cause(err, "connections stream recv").Error())
			return
		}
		if events != nil {
			c.handler.WriteConnectionEvents(&ConnectionEvents{batch: events})
		}
	}
}

func (c *CommandClient) handleOutboundsStream(client daemon.StartedServiceClient, ctx context.Context) {
	stream, err := client.SubscribeOutbounds(ctx, &emptypb.Empty{})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe outbounds").Error())
		return
	}

	for {
		list, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "outbounds stream recv").Error())
			return
		}
		c.handler.WriteOutbounds(outboundGroupItemsFromGRPC(list))
	}
}

func (c *CommandClient) SelectOutbound(groupTag string, outboundTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SelectOutbound(ctx, &daemon.SelectOutboundRequest{
			GroupTag:    groupTag,
			OutboundTag: outboundTag,
		})
	})
	if err != nil {
		return E.Cause(err, "select outbound")
	}
	return nil
}

func (c *CommandClient) URLTest(outboundTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.URLTest(ctx, &daemon.URLTestRequest{
			OutboundTag: outboundTag,
		})
	})
	if err != nil {
		return E.Cause(err, "url test")
	}
	return nil
}

func (c *CommandClient) SetClashMode(newMode string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SetClashMode(ctx, &daemon.ClashMode{
			Mode: newMode,
		})
	})
	if err != nil {
		return E.Cause(err, "set clash mode")
	}
	return nil
}

func (c *CommandClient) CloseConnection(connId string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.CloseConnection(ctx, &daemon.CloseConnectionRequest{
			Id: connId,
		})
	})
	if err != nil {
		return E.Cause(err, "close connection")
	}
	return nil
}

func (c *CommandClient) CloseConnections() error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.CloseAllConnections(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "close all connections")
	}
	return nil
}

func (c *CommandClient) ServiceReload() error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.ReloadService(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "reload service")
	}
	return nil
}

func (c *CommandClient) ServiceClose() error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.StopService(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "stop service")
	}
	return nil
}

func (c *CommandClient) ClearLogs() error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.ClearLogs(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "clear logs")
	}
	return nil
}

func (c *CommandClient) GetSystemProxyStatus() (SystemProxyStatus, error) {
	return callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (SystemProxyStatus, error) {
		status, err := client.GetSystemProxyStatus(ctx, &emptypb.Empty{})
		if err != nil {
			return SystemProxyStatus{}, E.Cause(err, "get system proxy status")
		}
		return SystemProxyStatus{
			Available: status.Available,
			Enabled:   status.Enabled,
		}, nil
	})
}

func (c *CommandClient) SetSystemProxyEnabled(isEnabled bool) error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.SetSystemProxyEnabled(ctx, &daemon.SetSystemProxyEnabledRequest{
			Enabled: isEnabled,
		})
	})
	if err != nil {
		return E.Cause(err, "set system proxy enabled")
	}
	return nil
}

func (c *CommandClient) TriggerGoCrash() error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.TriggerDebugCrash(ctx, &daemon.DebugCrashRequest{
			Type: daemon.DebugCrashRequest_GO,
		})
	})
	if err != nil {
		return E.Cause(err, "trigger debug crash")
	}
	return nil
}

func (c *CommandClient) TriggerNativeCrash() error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.TriggerDebugCrash(ctx, &daemon.DebugCrashRequest{
			Type: daemon.DebugCrashRequest_NATIVE,
		})
	})
	if err != nil {
		return E.Cause(err, "trigger native crash")
	}
	return nil
}

func (c *CommandClient) TriggerOOMReport() error {
	_, err := callManagedWithResult(c, func(ctx context.Context, client daemon.ManagedServiceClient) (*emptypb.Empty, error) {
		return client.TriggerOOMReport(ctx, &emptypb.Empty{})
	})
	if err != nil {
		return E.Cause(err, "trigger oom report")
	}
	return nil
}

func (c *CommandClient) GetDeprecatedNotes() ([]DeprecatedNote, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) ([]DeprecatedNote, error) {
		warnings, err := client.GetDeprecatedWarnings(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get deprecated warnings")
		}
		notes := make([]DeprecatedNote, 0, len(warnings.Warnings))
		for _, warning := range warnings.Warnings {
			note := deprecated.Note{
				Description:       warning.Description,
				DeprecatedVersion: warning.DeprecatedVersion,
				ScheduledVersion:  warning.ScheduledVersion,
				MigrationLink:     warning.MigrationLink,
			}
			notes = append(notes, DeprecatedNote{
				Description:       note.Description,
				DeprecatedVersion: note.DeprecatedVersion,
				ScheduledVersion:  note.ScheduledVersion,
				MigrationLink:     note.MigrationLink,
				Impending:         note.Impending(),
				Message:           note.Message(),
				MessageWithLink:   note.MessageWithLink(),
			})
		}
		return notes, nil
	})
}

func (c *CommandClient) GetStartedAt() (int64, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (int64, error) {
		startedAt, err := client.GetStartedAt(ctx, &emptypb.Empty{})
		if err != nil {
			return 0, E.Cause(err, "get started at")
		}
		return startedAt.StartedAt, nil
	})
}

func (c *CommandClient) GetAPIVersion() (int32, error) {
	client, ctx, err := c.getClientForCall()
	if err != nil {
		return 0, err
	}
	if c.standalone {
		defer c.closeConnection()
	}
	api, err := client.api(ctx)
	if err != nil {
		return 0, err
	}
	return api.version, nil
}

func (c *CommandClient) SetGroupExpand(groupTag string, isExpand bool) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SetGroupExpand(ctx, &daemon.SetGroupExpandRequest{
			GroupTag: groupTag,
			IsExpand: isExpand,
		})
	})
	if err != nil {
		return E.Cause(err, "set group expand")
	}
	return nil
}

func (c *CommandClient) StartNetworkQualityTest(configURL string, outboundTag string, serial bool, maxRuntimeSeconds int32, http3 bool, handler NetworkQualityTestHandler) (*NetworkQualityTestSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start network quality test")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	session := &NetworkQualityTestSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	failStart := func(cause error, message string) (*NetworkQualityTestSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.StartNetworkQualityTest(streamCtx, &daemon.NetworkQualityTestRequest{
		ConfigURL:         configURL,
		OutboundTag:       outboundTag,
		Serial:            serial,
		MaxRuntimeSeconds: maxRuntimeSeconds,
		Http3:             http3,
	})
	if err != nil {
		return failStart(err, "start network quality test")
	}

	c.receiveStream(&session.streamSession, func() func() {
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				return func() {
					handler.OnError(E.Cause(recvErr, "network quality test recv").Error())
				}
			}
			if event.IsFinal {
				if event.Error != "" {
					return func() {
						handler.OnError(event.Error)
					}
				}
				return func() {
					handler.OnResult(NetworkQualityResult{
						DownloadCapacity:         event.DownloadCapacity,
						UploadCapacity:           event.UploadCapacity,
						DownloadRPM:              event.DownloadRPM,
						UploadRPM:                event.UploadRPM,
						IdleLatencyMs:            event.IdleLatencyMs,
						DownloadCapacityAccuracy: event.DownloadCapacityAccuracy,
						UploadCapacityAccuracy:   event.UploadCapacityAccuracy,
						DownloadRPMAccuracy:      event.DownloadRPMAccuracy,
						UploadRPMAccuracy:        event.UploadRPMAccuracy,
					})
				}
			}
			handler.OnProgress(networkQualityProgressFromGRPC(event))
		}
	})

	return session, nil
}

func (c *CommandClient) StartSTUNTest(server string, outboundTag string, handler STUNTestHandler) (*STUNTestSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start stun test")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	session := &STUNTestSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	failStart := func(cause error, message string) (*STUNTestSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.StartSTUNTest(streamCtx, &daemon.STUNTestRequest{
		Server:      server,
		OutboundTag: outboundTag,
	})
	if err != nil {
		return failStart(err, "start stun test")
	}

	c.receiveStream(&session.streamSession, func() func() {
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				return func() {
					handler.OnError(E.Cause(recvErr, "stun test recv").Error())
				}
			}
			if event.IsFinal {
				if event.Error != "" {
					return func() {
						handler.OnError(event.Error)
					}
				}
				return func() {
					handler.OnResult(STUNTestResult{
						ExternalAddr:     event.ExternalAddr,
						LatencyMs:        event.LatencyMs,
						NATMapping:       event.NatMapping,
						NATFiltering:     event.NatFiltering,
						NATTypeSupported: event.NatTypeSupported,
					})
				}
			}
			handler.OnProgress(stunTestProgressFromGRPC(event))
		}
	})

	return session, nil
}

type statusStream[T any] interface {
	Recv() (*T, error)
}

func subscribeStatus[T any](c *CommandClient, session *streamSession, name string, optional bool, start func(context.Context, *commandServiceClient) (statusStream[T], error), onUpdate func(*T), onError func(string)) error {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return E.Cause(err, "subscribe ", name)
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	*session = streamSession{
		ctx:       streamCtx,
		cancel:    cancel,
		closeDone: make(chan struct{}),
	}

	stream, err := start(streamCtx, client)
	if err != nil {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return E.Cause(err, "subscribe ", name)
	}

	c.receiveStream(session, func() func() {
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				if parentCtx.Err() != nil || optional && (status.Code(recvErr) == codes.NotFound || status.Code(recvErr) == codes.Unavailable) {
					return nil
				}
				return func() {
					onError(E.Cause(recvErr, name, " recv").Error())
				}
			}
			onUpdate(event)
		}
	})
	return nil
}

func (c *CommandClient) receiveStream(session *streamSession, receive func() func()) {
	standalone := c.standalone
	go func() {
		onEnd := receive()
		var ended bool
		session.closeOnce.Do(func() {
			ended = true
			session.cancel()
		})
		if standalone {
			c.closeConnection()
		}
		close(session.closeDone)
		if ended && onEnd != nil {
			onEnd()
		}
	}()
}

func (c *CommandClient) SubscribeTailscaleStatus(handler TailscaleStatusHandler) (*TailscaleStatusSubscription, error) {
	session := new(TailscaleStatusSubscription)
	err := subscribeStatus(c, &session.streamSession, "tailscale status", true, func(ctx context.Context, client *commandServiceClient) (statusStream[daemon.TailscaleStatusUpdate], error) {
		return client.SubscribeTailscaleStatus(ctx, &emptypb.Empty{})
	}, func(update *daemon.TailscaleStatusUpdate) {
		handler.OnStatusUpdate(tailscaleStatusUpdateFromGRPC(update))
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (c *CommandClient) SubscribeNetBirdStatus(endpointTag string, handler NetBirdStatusHandler) (*NetBirdStatusSubscription, error) {
	session := new(NetBirdStatusSubscription)
	err := subscribeStatus(c, &session.streamSession, "netbird status", true, func(ctx context.Context, client *commandServiceClient) (statusStream[daemon.NetBirdEndpointStatus], error) {
		return client.SubscribeNetBirdStatus(ctx, &daemon.NetBirdStatusRequest{EndpointTag: endpointTag})
	}, func(status *daemon.NetBirdEndpointStatus) {
		handler.OnStatusUpdate(netbirdEndpointStatusFromGRPC(status))
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (c *CommandClient) SubscribeUSBIPServerStatus(handler USBIPServerStatusHandler) (*USBIPServerStatusSubscription, error) {
	session := new(USBIPServerStatusSubscription)
	err := subscribeStatus(c, &session.streamSession, "usbip server status", true, func(ctx context.Context, client *commandServiceClient) (statusStream[daemon.USBIPServerStatusUpdate], error) {
		return client.SubscribeUSBIPServerStatus(ctx, &emptypb.Empty{})
	}, func(update *daemon.USBIPServerStatusUpdate) {
		handler.OnStatusUpdate(usbipServerStatusUpdateFromGRPC(update))
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (c *CommandClient) SubscribeVPNStatus(handler VPNStatusHandler) (*VPNStatusSubscription, error) {
	session := new(VPNStatusSubscription)
	err := subscribeStatus(c, &session.streamSession, "vpn status", true, func(ctx context.Context, client *commandServiceClient) (statusStream[daemon.VPNStatusUpdate], error) {
		api, err := client.api(ctx)
		if err != nil {
			return nil, err
		}
		return api.vpn.Subscribe(ctx)
	}, func(update *daemon.VPNStatusUpdate) {
		handler.OnStatusUpdate(VPNStatusUpdate{
			Endpoints: common.Map(update.Endpoints, vpnEndpointStatusFromGRPC),
		})
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (c *CommandClient) SetTailscaleExitNode(endpointTag string, stableID string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SetTailscaleExitNode(ctx, &daemon.SetTailscaleExitNodeRequest{
			EndpointTag: endpointTag,
			StableID:    stableID,
		})
	})
	if err != nil {
		return E.Cause(err, "set tailscale exit node")
	}
	return nil
}

func (c *CommandClient) TailscaleLogout(endpointTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.TailscaleLogout(ctx, &daemon.TailscaleLogoutRequest{
			EndpointTag: endpointTag,
		})
	})
	if err != nil {
		return E.Cause(err, "tailscale logout")
	}
	return nil
}

func (c *CommandClient) TailscaleReauthenticate(endpointTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.TailscaleReauthenticate(ctx, &daemon.TailscaleReauthenticateRequest{
			EndpointTag: endpointTag,
		})
	})
	if err != nil {
		return E.Cause(err, "tailscale reauthenticate")
	}
	return nil
}

func (c *CommandClient) StartTailscalePing(endpointTag string, peerIP string, handler TailscalePingHandler) (*TailscalePingSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start tailscale ping")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	session := &TailscalePingSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	failStart := func(cause error, message string) (*TailscalePingSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.StartTailscalePing(streamCtx, &daemon.TailscalePingRequest{
		EndpointTag: endpointTag,
		PeerIP:      peerIP,
	})
	if err != nil {
		return failStart(err, "start tailscale ping")
	}

	c.receiveStream(&session.streamSession, func() func() {
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				return func() {
					handler.OnError(E.Cause(recvErr, "tailscale ping recv").Error())
				}
			}
			handler.OnPingResult(tailscalePingResultFromGRPC(event))
		}
	})

	return session, nil
}

func (c *CommandClient) SetNetBirdExitNode(endpointTag string, selection NetBirdExitNodeSelection) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SetNetBirdExitNode(ctx, &daemon.SetNetBirdExitNodeRequest{
			EndpointTag: endpointTag,
			Selection: &daemon.NetBirdExitNodeSelection{
				Mode:      selection.Mode,
				NetworkID: selection.NetworkID,
				PublicKey: selection.PublicKey,
			},
		})
	})
	if err != nil {
		return E.Cause(err, "set netbird exit node")
	}
	return nil
}

func (c *CommandClient) SetNetBirdNetworks(endpointTag string, networkIDs []string, enabled bool) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.SetNetBirdNetworks(ctx, &daemon.SetNetBirdNetworksRequest{
			EndpointTag: endpointTag,
			NetworkIDs:  networkIDs,
			Enabled:     enabled,
		})
	})
	if err != nil {
		return E.Cause(err, "set netbird networks")
	}
	return nil
}

func (c *CommandClient) StartNetBirdPing(endpointTag string, publicKey string, handler NetBirdPingHandler) (*NetBirdPingSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start netbird ping")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	session := &NetBirdPingSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	failStart := func(cause error, message string) (*NetBirdPingSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.StartNetBirdPing(streamCtx, &daemon.NetBirdPingRequest{
		EndpointTag: endpointTag,
		PublicKey:   publicKey,
	})
	if err != nil {
		return failStart(err, "start netbird ping")
	}

	c.receiveStream(&session.streamSession, func() func() {
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				return func() {
					handler.OnError(E.Cause(recvErr, "netbird ping recv").Error())
				}
			}
			handler.OnPingResult(netbirdPingResultFromGRPC(event))
		}
	})

	return session, nil
}

func (c *CommandClient) NetBirdLogin(endpointTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.NetBirdLogin(ctx, &daemon.NetBirdLoginRequest{
			EndpointTag: endpointTag,
		})
	})
	if err != nil {
		return E.Cause(err, "netbird login")
	}
	return nil
}

func (c *CommandClient) NetBirdLogout(endpointTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.NetBirdLogout(ctx, &daemon.NetBirdLogoutRequest{
			EndpointTag: endpointTag,
		})
	})
	if err != nil {
		return E.Cause(err, "netbird logout")
	}
	return nil
}

func (c *CommandClient) StartTailscaleSSHSession(options TailscaleSSHOptions, handler TailscaleSSHHandler) (*TailscaleSSHSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start tailscale ssh session")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	failStart := func(cause error, message string) (*TailscaleSSHSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.StartTailscaleSSHSession(streamCtx)
	if err != nil {
		return failStart(err, "start tailscale ssh session")
	}

	sendErr := stream.Send(&daemon.TailscaleSSHClientMessage{
		Message: &daemon.TailscaleSSHClientMessage_Start{Start: &daemon.TailscaleSSHStart{
			EndpointTag:  options.EndpointTag,
			PeerAddress:  options.PeerAddress,
			Username:     options.Username,
			TerminalType: options.TerminalType,
			Columns:      options.Columns,
			Rows:         options.Rows,
			WidthPixels:  options.WidthPixels,
			HeightPixels: options.HeightPixels,
			HostKeys:     options.HostKeys,
			ForwardAgent: options.ForwardAgent,
		}},
	})
	if sendErr != nil {
		return failStart(sendErr, "send tailscale ssh start")
	}

	session := &TailscaleSSHSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
		inputCh:  make(chan []byte, 8),
		resizeCh: make(chan tailscaleSSHResize, 1),
	}

	var sendGroup sync.WaitGroup
	sendGroup.Go(func() {
		for {
			select {
			case <-streamCtx.Done():
				return
			case data := <-session.inputCh:
				sendErr := stream.Send(&daemon.TailscaleSSHClientMessage{
					Message: &daemon.TailscaleSSHClientMessage_Input{Input: &daemon.TailscaleSSHInput{Data: data}},
				})
				if sendErr != nil {
					cancel()
					return
				}
			case resize := <-session.resizeCh:
				sendErr := stream.Send(&daemon.TailscaleSSHClientMessage{
					Message: &daemon.TailscaleSSHClientMessage_Resize{Resize: &daemon.TailscaleSSHResize{
						Columns:      resize.columns,
						Rows:         resize.rows,
						WidthPixels:  resize.widthPixels,
						HeightPixels: resize.heightPixels,
					}},
				})
				if sendErr != nil {
					cancel()
					return
				}
			}
		}
	})

	c.receiveStream(&session.streamSession, func() func() {
		defer func() {
			cancel()
			sendGroup.Wait()
		}()
		for {
			msg, recvErr := stream.Recv()
			if recvErr == io.EOF {
				return nil
			}
			if recvErr != nil {
				return func() {
					handler.OnError(E.Cause(recvErr, "tailscale ssh recv").Error())
				}
			}
			switch payload := msg.GetMessage().(type) {
			case *daemon.TailscaleSSHServerMessage_AuthBanner:
				handler.OnAuthBanner(payload.AuthBanner.Message)
			case *daemon.TailscaleSSHServerMessage_Ready:
				handler.OnReady()
			case *daemon.TailscaleSSHServerMessage_Output:
				handler.OnOutput(payload.Output.Data)
			case *daemon.TailscaleSSHServerMessage_Exit:
				return func() {
					handler.OnExit(payload.Exit.ExitCode, payload.Exit.Signal, payload.Exit.ErrorMessage)
				}
			case *daemon.TailscaleSSHServerMessage_Error:
				handler.OnError(payload.Error.Message)
			}
		}
	})

	return session, nil
}

func (c *CommandClient) ProvideUSBDevices(handler USBProviderHandler) (*USBProviderSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "provide usb devices")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	stream, err := client.ProvideUSBDevices(streamCtx)
	if err != nil {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(err, "provide usb devices")
	}

	session := &USBProviderSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
		stream: stream,
	}

	c.receiveStream(&session.streamSession, func() func() {
		for {
			message, recvErr := stream.Recv()
			if recvErr != nil {
				return func() {
					handler.OnError("", E.Cause(recvErr, "usb provider recv").Error())
				}
			}
			switch payload := message.GetMessage().(type) {
			case *daemon.USBServerMessage_Ready:
				handler.OnReady(payload.Ready.GetDeviceId(), payload.Ready.GetBusId())
			case *daemon.USBServerMessage_UrbRequest:
				handler.OnURBRequest(usbURBRequestFromGRPC(payload.UrbRequest))
			case *daemon.USBServerMessage_Abort:
				handler.OnAbort(payload.Abort.GetDeviceId(), int32(payload.Abort.GetEndpoint()))
			case *daemon.USBServerMessage_Error:
				handler.OnError(payload.Error.GetDeviceId(), payload.Error.GetMessage())
			}
		}
	})

	return session, nil
}

func (c *CommandClient) SubscribeTaildropInbox(endpointTag string, handler TaildropInboxHandler) (*TaildropInboxSubscription, error) {
	session := new(TaildropInboxSubscription)
	err := subscribeStatus(c, &session.streamSession, "taildrop inbox", true, func(ctx context.Context, client *commandServiceClient) (statusStream[daemon.TaildropInbox], error) {
		return client.SubscribeTaildropInbox(ctx, &daemon.SubscribeTaildropInboxRequest{EndpointTag: endpointTag})
	}, func(update *daemon.TaildropInbox) {
		handler.OnInboxUpdate(taildropInboxFromGRPC(update))
	}, handler.OnError)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (c *CommandClient) DownloadTaildropFile(endpointTag string, name string, destinationPath string, handler TaildropDownloadHandler) (*TaildropDownloadSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "download taildrop file")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	failStart := func(cause error, message string) (*TaildropDownloadSession, error) {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(cause, message)
	}

	stream, err := client.DownloadTaildropFile(streamCtx, &daemon.DownloadTaildropFileRequest{
		EndpointTag: endpointTag,
		Name:        name,
	})
	if err != nil {
		return failStart(err, "download taildrop file")
	}
	firstChunk, err := stream.Recv()
	if err != nil {
		return failStart(err, "download taildrop file")
	}
	destinationFile, err := os.Create(destinationPath)
	if err != nil {
		return failStart(err, "download taildrop file")
	}

	session := &TaildropDownloadSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	c.receiveStream(&session.streamSession, func() func() {
		totalSize := firstChunk.Size
		var (
			downloaded   int64
			lastProgress time.Time
		)
		writeChunk := func(data []byte) error {
			if len(data) == 0 {
				return nil
			}
			_, writeErr := destinationFile.Write(data)
			if writeErr != nil {
				return writeErr
			}
			downloaded += int64(len(data))
			now := time.Now()
			if downloaded == totalSize || now.Sub(lastProgress) >= daemon.TaildropProgressMinInterval {
				lastProgress = now
				handler.OnProgress(downloaded, totalSize)
			}
			return nil
		}
		downloadErr := writeChunk(firstChunk.Data)
		for downloadErr == nil {
			var chunk *daemon.DownloadTaildropFileChunk
			chunk, downloadErr = stream.Recv()
			if downloadErr == io.EOF {
				downloadErr = nil
				break
			}
			if downloadErr != nil {
				downloadErr = E.Cause(downloadErr, "download taildrop file")
				break
			}
			downloadErr = writeChunk(chunk.Data)
		}
		if downloadErr == nil {
			downloadErr = destinationFile.Close()
		} else {
			destinationFile.Close()
		}
		if downloadErr != nil {
			os.Remove(destinationPath)
			return func() {
				handler.OnFinish(downloadErr.Error())
			}
		}
		return func() {
			handler.OnFinish("")
		}
	})

	return session, nil
}

func (c *CommandClient) DeleteTaildropFile(endpointTag string, name string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.DeleteTaildropFile(ctx, &daemon.DeleteTaildropFileRequest{
			EndpointTag: endpointTag,
			Name:        name,
		})
	})
	if err != nil {
		return E.Cause(err, "delete taildrop file")
	}
	return nil
}

func (c *CommandClient) CancelTaildropReceiving(endpointTag string, senderID string, name string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.CancelTaildropReceiving(ctx, &daemon.CancelTaildropReceivingRequest{
			EndpointTag: endpointTag,
			SenderID:    senderID,
			Name:        name,
		})
	})
	if err != nil {
		return E.Cause(err, "cancel taildrop receiving")
	}
	return nil
}

func (c *CommandClient) MarkTaildropInboxRead(endpointTag string) error {
	_, err := callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*emptypb.Empty, error) {
		return client.MarkTaildropInboxRead(ctx, &daemon.MarkTaildropInboxReadRequest{
			EndpointTag: endpointTag,
		})
	})
	if err != nil {
		return E.Cause(err, "mark taildrop inbox read")
	}
	return nil
}

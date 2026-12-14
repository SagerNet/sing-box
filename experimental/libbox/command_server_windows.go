package libbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/desktop"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing-box/service/powerreport"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/atomicfile"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type WindowsCommandServer struct {
	handler *windowsCommandHandler
}

type windowsCommandHandler struct {
	*desktop.WindowsPlatform
	rpc.UnimplementedDesktopServer
	server  *CommandServer
	userID  string
	access  sync.Mutex
	closed  bool
	state   windowsServiceState
	reports ReportSettings
}

type windowsServiceState struct {
	WasRunning         bool `json:"was_running"`
	SystemProxyEnabled bool `json:"system_proxy_enabled"`
}

func NewWindowsCommandServer(userSID string) (*WindowsCommandServer, error) {
	sid, err := windows.StringToSid(userSID)
	if err != nil {
		return nil, E.Cause(err, "parse service owner SID")
	}
	handler := &windowsCommandHandler{userID: sid.String(), state: windowsServiceState{SystemProxyEnabled: true}}
	content, err := os.ReadFile(filepath.Join(sBasePath, "service.json"))
	if err == nil {
		err = json.Unmarshal(content, &handler.state)
		if err != nil {
			return nil, E.Cause(err, "decode service state")
		}
	} else if !os.IsNotExist(err) {
		return nil, E.Cause(err, "read service state")
	}
	err = handler.loadReportSettings()
	if err != nil {
		return nil, E.Cause(err, "read report settings")
	}
	platform, err := desktop.NewWindowsPlatform(true, func() *daemon.StartedService {
		return handler.server.StartedService
	})
	if err != nil {
		return nil, err
	}
	platform.SetSystemProxyPreference(handler.state.SystemProxyEnabled)
	handler.WindowsPlatform = platform
	ctx := baseContext(nil)
	service.MustRegister[adapter.PlatformInterface](ctx, platform)
	desktop.RegisterSecurityPolicy(ctx, handler.insecureModeEnabled)
	handler.server = newCommandServer(ctx, handler, grpc.WaitForHandlers(true))
	rpc.RegisterDesktopServer(handler.server.grpcServer, handler)
	return &WindowsCommandServer{handler: handler}, nil
}

func (s *WindowsCommandServer) Start() error {
	h := s.handler
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count)
	if err != nil {
		return E.Cause(err, "enumerate user sessions")
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	for _, session := range unsafe.Slice(sessions, count) {
		if session.State == windows.WTSActive {
			_, matched, err := h.HandleSessionChange(windows.WTS_SESSION_LOGON, session.SessionID, h.userID)
			if errors.Is(err, windows.ERROR_NO_TOKEN) {
				continue
			}
			if err != nil {
				return E.Cause(err, "initialize user session")
			}
			if matched {
				break
			}
		}
	}
	listener, err := winio.ListenPipe(commandPipePath, &winio.PipeConfig{
		SecurityDescriptor: fmt.Sprintf("D:P(A;;GA;;;SY)(A;;0x%x;;;%s)", commandPipeAccess, h.userID),
		InputBufferSize:    65536,
		OutputBufferSize:   65536,
	})
	if err != nil {
		return E.Cause(err, "listen command pipe")
	}
	if h.state.WasRunning {
		h.access.Lock()
		go func() {
			defer h.access.Unlock()
			if err := h.reload(h.server.ctx); err != nil {
				if h.server.Instance() == nil {
					h.server.SetError(err.Error())
				} else {
					h.server.WriteMessage(int32(daemon.LogLevel_ERROR), err.Error())
				}
			}
		}()
	}
	h.server.serve(listener)
	return nil
}

func (s *WindowsCommandServer) SessionChanged(sessionID int32, loggedIn bool) error {
	h := s.handler
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	event := uint32(windows.WTS_SESSION_LOGOFF)
	if loggedIn {
		event = windows.WTS_SESSION_LOGON
	}
	_, _, err := h.HandleSessionChange(event, uint32(sessionID), h.userID)
	return err
}

func (s *WindowsCommandServer) Close() error {
	h := s.handler
	h.access.Lock()
	h.closed = true
	err := h.server.CloseService()
	h.access.Unlock()
	h.server.Close()
	return E.Errors(err, h.WindowsPlatform.Close())
}

func (h *windowsCommandHandler) saveState() error {
	content, err := json.Marshal(h.state)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(sBasePath, "service.json"), content, 0o600)
}

func (h *windowsCommandHandler) StartOrReloadService(ctx context.Context, request *wrapperspb.StringValue) (*emptypb.Empty, error) {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	err := atomicfile.WriteFile(configSnapshotPath(), []byte(request.Value), 0o600)
	if err != nil {
		return nil, E.Cause(err, "save service configuration")
	}
	return &emptypb.Empty{}, h.start(ctx, request.Value)
}

func (h *windowsCommandHandler) ServiceReload(ctx context.Context) error {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	return h.reload(ctx)
}

func (h *windowsCommandHandler) reload(ctx context.Context) error {
	content, err := os.ReadFile(configSnapshotPath())
	if err != nil {
		return E.Cause(err, "read service configuration")
	}
	return h.start(ctx, string(content))
}

func (h *windowsCommandHandler) start(ctx context.Context, configContent string) error {
	err := h.ResetPlatformOptions()
	if err != nil {
		return err
	}
	if h.reports.PowerReportEnabled {
		if startErr := h.startPowerReport(); startErr != nil {
			h.server.WriteMessage(int32(daemon.LogLevel_ERROR), startErr.Error())
		}
	}
	err = h.server.StartedService.StartOrReloadService(ctx, configContent, nil)
	h.state.WasRunning = err == nil
	if err != nil {
		err = E.Errors(err, h.server.powerManager.Close(), h.ResetPlatformOptions())
	}
	return E.Errors(err, h.saveState())
}

func (h *windowsCommandHandler) ServiceStop() error {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	return h.stop()
}

func (h *windowsCommandHandler) startPowerReport() error {
	err := h.server.powerManager.Start(PowerReportOptions(h.server.StartedService))
	if err != nil {
		return E.Cause(err, "start power report recorder")
	}
	copyConfigSnapshot(filepath.Join(sWorkingPath, powerreport.DraftDirectoryName))
	return nil
}

func (h *windowsCommandHandler) stop() error {
	h.state.WasRunning = false
	return E.Errors(h.server.CloseService(), h.server.powerManager.Close(), h.ResetPlatformOptions(), h.saveState())
}

func (h *windowsCommandHandler) SetSystemProxyEnabled(enabled bool) error {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	err := h.WindowsPlatform.SetSystemProxyEnabled(enabled)
	if err != nil {
		return err
	}
	h.state.SystemProxyEnabled = enabled
	return h.saveState()
}

func (h *windowsCommandHandler) TriggerNativeCrash() error {
	return os.ErrInvalid
}

func (h *windowsCommandHandler) ConnectSSHAgent() (int32, error) {
	return -1, os.ErrInvalid
}

func (h *windowsCommandHandler) WriteDebugMessage(message string) {
	fmt.Fprintln(os.Stderr, message)
}

func (s *WindowsCommandServer) Pause() {
	s.handler.server.Pause()
}

func (s *WindowsCommandServer) Wake() {
	s.handler.server.Wake()
}

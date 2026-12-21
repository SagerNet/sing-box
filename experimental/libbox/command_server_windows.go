package libbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/desktop"
	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing-box/service/powerreport"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/rw"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	windowsOwnerFileName       = "owner.json"
	windowsLegacyUsersDirName  = "users"
	windowsLegacyConfigName    = "config.json"
	windowsStartOptionsName    = "start_options.json"
	windowsServiceStateName    = "service.json"
	windowsWorkingDirectory    = "working"
	windowsTemporaryDirectory  = "temp"
	windowsCommandPipeSDDLBase = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x%x;;;AU)"
)

type WindowsPlatformInterface interface {
	UpdateCrashDumpDirectory(basePath string, workingPath string)
}

type WindowsCommandServer struct {
	handler *windowsCommandHandler
}

type windowsCommandHandler struct {
	*desktop.WindowsPlatform
	rpc.UnimplementedDesktopServer
	server            *CommandServer
	root              string
	platformInterface WindowsPlatformInterface
	fileManager       *desktop.RestrictedFileManager

	access  sync.Mutex
	closed  bool
	state   windowsServiceState
	reports ReportSettings

	ownerAccess  sync.RWMutex
	ownerID      string
	ownerSession uint32

	peerAccess sync.Mutex
	peers      map[*windowsPeerConnection]struct{}
}

type windowsServiceState struct {
	WasRunning         bool `json:"was_running"`
	SystemProxyEnabled bool `json:"system_proxy_enabled"`
}

type windowsOwnerState struct {
	UserID string `json:"user_id"`
}

func NewWindowsCommandServer(root string, platformInterface WindowsPlatformInterface) (*WindowsCommandServer, error) {
	handler := &windowsCommandHandler{
		root:              root,
		platformInterface: platformInterface,
		state:             windowsServiceState{SystemProxyEnabled: true},
		peers:             make(map[*windowsPeerConnection]struct{}),
	}
	handler.reports = defaultWindowsReportSettings()
	applyOOMOptions(handler.reports.OomKillerEnabled, handler.reports.OomKillerDisabled, handler.reports.OomMemoryLimit)
	platform, err := desktop.NewWindowsPlatform(true, func() *daemon.StartedService {
		return handler.server.StartedService
	})
	if err != nil {
		return nil, err
	}
	handler.WindowsPlatform = platform
	ctx := baseContext(nil)
	service.MustRegister[adapter.PlatformInterface](ctx, platform)
	handler.fileManager = desktop.RegisterSecurityPolicy(ctx, root, root, handler.insecureModeEnabled)
	handler.server = newCommandServer(ctx, handler, nil,
		grpc.WaitForHandlers(true),
		grpc.Creds(&windowsPeerCredentials{handler: handler}),
		grpc.ChainUnaryInterceptor(handler.authorizeUnary),
		grpc.ChainStreamInterceptor(handler.authorizeStream),
	)
	rpc.RegisterDesktopServer(handler.server.grpcServer, handler)
	owner, err := loadWindowsOwner(root)
	if err != nil && !os.IsNotExist(err) {
		return nil, E.Cause(err, "load service owner")
	}
	if owner.UserID != "" {
		err = handler.configureOwnerLocked(owner.UserID)
		if err != nil {
			return nil, E.Cause(err, "restore service owner")
		}
		handler.setOwner(owner.UserID, 0)
	}
	return &WindowsCommandServer{handler: handler}, nil
}

func (s *WindowsCommandServer) Start() error {
	h := s.handler
	ownerID, _ := h.owner()
	if ownerID != "" {
		err := h.restoreOwnerSession(ownerID)
		if err != nil {
			return err
		}
	}
	listener, err := winio.ListenPipe(commandPipePath, &winio.PipeConfig{
		SecurityDescriptor: fmt.Sprintf(windowsCommandPipeSDDLBase, commandPipeAccess),
		InputBufferSize:    65536,
		OutputBufferSize:   65536,
	})
	if err != nil {
		return E.Cause(err, "listen command pipe")
	}
	restore := ownerID != "" && h.state.WasRunning
	if restore {
		h.access.Lock()
	}
	h.server.serve(listener)
	if restore {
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
	return nil
}

func (h *windowsCommandHandler) restoreOwnerSession(ownerID string) error {
	var sessions *windows.WTS_SESSION_INFO
	var count uint32
	err := windows.WTSEnumerateSessions(0, 0, 1, &sessions, &count)
	if err != nil {
		return E.Cause(err, "enumerate user sessions")
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(sessions)))
	for _, session := range unsafe.Slice(sessions, count) {
		if session.State == windows.WTSActive {
			sessionID, matched, err := h.HandleSessionChange(windows.WTS_SESSION_LOGON, session.SessionID, ownerID)
			if errors.Is(err, windows.ERROR_NO_TOKEN) {
				continue
			}
			if err != nil {
				return E.Cause(err, "initialize user session")
			}
			if matched {
				h.setOwner(ownerID, sessionID)
				break
			}
		}
	}
	return nil
}

func (s *WindowsCommandServer) SessionChanged(sessionID int32, loggedIn bool) error {
	h := s.handler
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	ownerID, _ := h.owner()
	if ownerID == "" {
		return nil
	}
	event := uint32(windows.WTS_SESSION_LOGOFF)
	if loggedIn {
		event = windows.WTS_SESSION_LOGON
	}
	newSessionID, changed, err := h.HandleSessionChange(event, uint32(sessionID), ownerID)
	if err != nil {
		return err
	}
	if changed {
		h.setOwner(ownerID, newSessionID)
	}
	return nil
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

func (s *WindowsCommandServer) BasePath() string {
	return sBasePath
}

func (s *WindowsCommandServer) WorkingPath() string {
	return sWorkingPath
}

func (h *windowsCommandHandler) owner() (string, uint32) {
	h.ownerAccess.RLock()
	defer h.ownerAccess.RUnlock()
	return h.ownerID, h.ownerSession
}

func (h *windowsCommandHandler) setOwner(userID string, sessionID uint32) {
	h.ownerAccess.Lock()
	defer h.ownerAccess.Unlock()
	h.ownerID = userID
	h.ownerSession = sessionID
}

func loadWindowsOwner(root string) (windowsOwnerState, error) {
	content, err := os.ReadFile(filepath.Join(root, windowsOwnerFileName))
	if err != nil {
		return windowsOwnerState{}, err
	}
	var state windowsOwnerState
	err = json.Unmarshal(content, &state)
	if err != nil {
		return windowsOwnerState{}, E.Cause(err, "decode service owner")
	}
	return state, nil
}

func (h *windowsCommandHandler) saveOwner() error {
	userID, _ := h.owner()
	content, err := json.Marshal(windowsOwnerState{UserID: userID})
	if err != nil {
		return err
	}
	return filemanager.WriteFileAtomic(context.Background(), filepath.Join(h.root, windowsOwnerFileName), content, 0o600)
}

func (h *windowsCommandHandler) prepareOwnerLocked(connection *windowsPeerConnection) error {
	identity := connection.identity
	err := h.PrepareOwner(identity.UserID, identity.SessionID, connection.duplicateImpersonationToken)
	if err != nil {
		return err
	}
	h.setOwner(identity.UserID, identity.SessionID)
	return nil
}

func (h *windowsCommandHandler) claimLocked(connection *windowsPeerConnection) error {
	err := h.configureOwnerLocked(connection.identity.UserID)
	if err != nil {
		return err
	}
	h.setOwner(connection.identity.UserID, 0)
	err = h.prepareOwnerLocked(connection)
	if err != nil {
		return err
	}
	return h.saveOwner()
}

func (h *windowsCommandHandler) configureOwnerLocked(userID string) error {
	invalidateLeakReports()
	directory, working, err := prepareWindowsUserDirectory(h.root, userID)
	if err != nil {
		return E.Cause(err, "prepare user data directory")
	}
	temporary := filepath.Join(directory, windowsTemporaryDirectory)
	err = os.MkdirAll(temporary, 0o700)
	if err != nil {
		return err
	}
	h.fileManager.SetDirectories(working, temporary)
	sBasePath = directory
	sWorkingPath = working
	sTempPath = temporary
	desktop.RemoveStagedUpdate(temporary)
	err = redirectStderr(filepath.Join(working, "CrashReport-"+sCrashReportSource+".log"))
	if err != nil {
		return E.Cause(err, "redirect crash output")
	}
	h.platformInterface.UpdateCrashDumpDirectory(directory, working)
	savePlatformSnapshot()
	h.server.oomRecorder.Relocate(working)
	DiscardPowerReportDraft()
	h.state = windowsServiceState{SystemProxyEnabled: true}
	content, err := os.ReadFile(filepath.Join(directory, windowsServiceStateName))
	if err == nil {
		err = json.Unmarshal(content, &h.state)
		if err != nil {
			return E.Cause(err, "decode service state")
		}
	} else if !os.IsNotExist(err) {
		return E.Cause(err, "read service state")
	}
	err = h.loadReportSettings()
	if err != nil {
		return E.Cause(err, "read report settings")
	}
	h.server.SetOOMKillerOptions(h.reports.OomKillerEnabled, h.reports.OomKillerDisabled, uint64(h.reports.OomMemoryLimit))
	h.SetSystemProxyPreference(h.state.SystemProxyEnabled)
	_, _ = h.server.StartedService.ClearLogs(context.Background(), &emptypb.Empty{})
	return nil
}

func prepareWindowsUserDirectory(root string, userID string) (string, string, error) {
	directory := filepath.Join(root, userID)
	working := filepath.Join(directory, windowsWorkingDirectory)
	if !rw.IsDir(working) {
		digest := sha256.Sum256([]byte(userID))
		legacyParent := filepath.Join(root, windowsLegacyUsersDirName)
		legacyWorking := filepath.Join(legacyParent, hex.EncodeToString(digest[:]))
		if rw.IsDir(legacyWorking) {
			err := os.MkdirAll(directory, 0o700)
			if err != nil {
				return "", "", err
			}
			err = migrateWindowsLegacyFiles(legacyWorking, directory)
			if err != nil {
				return "", "", E.Cause(err, "migrate legacy service files")
			}
			err = os.Rename(legacyWorking, working)
			if err != nil {
				return "", "", E.Cause(err, "migrate legacy working directory")
			}
			_ = os.Remove(legacyParent)
		}
	}
	err := os.MkdirAll(working, 0o700)
	if err != nil {
		return "", "", err
	}
	return directory, working, nil
}

func migrateWindowsLegacyFiles(legacyWorking string, directory string) error {
	legacyStartOptions := filepath.Join(legacyWorking, windowsStartOptionsName)
	content, err := os.ReadFile(legacyStartOptions)
	if err == nil {
		err = filemanager.WriteFileAtomic(context.Background(), filepath.Join(directory, windowsServiceStateName), content, 0o600)
		if err != nil {
			return err
		}
		err = os.Rename(legacyStartOptions, filepath.Join(directory, windowsStartOptionsName))
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	err = os.Rename(filepath.Join(legacyWorking, windowsLegacyConfigName), filepath.Join(directory, configSnapshotFileName))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (h *windowsCommandHandler) authorizeUnary(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	err := h.authorizeAndPrepare(ctx, info.FullMethod)
	if err != nil {
		return nil, err
	}
	return handler(ctx, request)
}

func (h *windowsCommandHandler) authorizeStream(server any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	err := h.authorizeAndPrepare(stream.Context(), info.FullMethod)
	if err != nil {
		return err
	}
	return handler(server, stream)
}

func (h *windowsCommandHandler) authorizeAndPrepare(ctx context.Context, method string) error {
	connection, err := h.authorize(ctx, method)
	if err != nil || connection == nil {
		return err
	}
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil
	}
	return h.prepareOwnerLocked(connection)
}

func (h *windowsCommandHandler) authorize(ctx context.Context, method string) (*windowsPeerConnection, error) {
	connection, err := windowsPeerFromContext(ctx)
	if err != nil {
		return nil, err
	}
	switch method {
	case rpc.Desktop_GetDaemonInfo_FullMethodName,
		rpc.Desktop_ClaimService_FullMethodName,
		rpc.Desktop_TakeOverService_FullMethodName,
		daemon.StartedService_GetStartedAt_FullMethodName:
		return nil, nil
	}
	ownerID, ownerSession := h.owner()
	if ownerID != connection.identity.UserID {
		return nil, status.Error(codes.PermissionDenied, "the caller does not own the service")
	}
	if ownerSession != connection.identity.SessionID {
		return connection, nil
	}
	return nil, nil
}

func (h *windowsCommandHandler) GetDaemonInfo(ctx context.Context, _ *emptypb.Empty) (*rpc.DaemonInfo, error) {
	connection, err := windowsPeerFromContext(ctx)
	if err != nil {
		return nil, err
	}
	ownership := rpc.DaemonOwnership_DAEMON_OWNERSHIP_AVAILABLE
	ownerID, _ := h.owner()
	if ownerID == connection.identity.UserID {
		ownership = rpc.DaemonOwnership_DAEMON_OWNERSHIP_CALLER
	} else if ownerID != "" {
		ownership = rpc.DaemonOwnership_DAEMON_OWNERSHIP_OTHER
	}
	return &rpc.DaemonInfo{Ownership: ownership}, nil
}

func (h *windowsCommandHandler) ClaimService(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	connection, err := windowsPeerFromContext(ctx)
	if err != nil {
		return nil, err
	}
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	ownerID, _ := h.owner()
	if ownerID != "" {
		return nil, status.Error(codes.Aborted, "the service was claimed by another user")
	}
	return &emptypb.Empty{}, h.claimLocked(connection)
}

func (h *windowsCommandHandler) TakeOverService(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	connection, err := windowsPeerFromContext(ctx)
	if err != nil {
		return nil, err
	}
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	err = h.stop()
	if err != nil {
		return nil, err
	}
	err = h.ReleaseOwner()
	if err != nil {
		return nil, err
	}
	h.setOwner("", 0)
	err = h.claimLocked(connection)
	if err != nil {
		return nil, err
	}
	h.disconnectPeersExcept(connection.identity.UserID)
	return &emptypb.Empty{}, nil
}

func (h *windowsCommandHandler) saveState() error {
	content, err := json.Marshal(h.state)
	if err != nil {
		return err
	}
	return filemanager.WriteFileAtomic(context.Background(), filepath.Join(sBasePath, windowsServiceStateName), content, 0o600)
}

func (h *windowsCommandHandler) StartOrReloadService(ctx context.Context, request *wrapperspb.StringValue) (*emptypb.Empty, error) {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	err := filemanager.WriteFileAtomic(context.Background(), configSnapshotPath(), []byte(request.Value), 0o600)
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
	raiseFailFast := windows.NewLazySystemDLL("kernel32.dll").NewProc("RaiseFailFastException")
	err := raiseFailFast.Find()
	if err != nil {
		return err
	}
	time.AfterFunc(200*time.Millisecond, func() {
		_, _, _ = raiseFailFast.Call(0, 0, 0)
	})
	return nil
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

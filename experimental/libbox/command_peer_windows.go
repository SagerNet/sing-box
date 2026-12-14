package libbox

import (
	"context"
	"net"
	"os"
	"sync"

	"github.com/sagernet/sing-box/experimental/desktop"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/windows"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type windowsPeerIdentity struct {
	UserID    string
	SessionID uint32
}

type windowsPeerCredentials struct {
	handler *windowsCommandHandler
}

type windowsPeerAuthInfo struct {
	credentials.CommonAuthInfo
	connection *windowsPeerConnection
}

type windowsPeerConnection struct {
	net.Conn
	handler    *windowsCommandHandler
	identity   windowsPeerIdentity
	process    windows.Handle
	close      sync.Once
	closeError error
}

func (i *windowsPeerAuthInfo) AuthType() string {
	return "local-process"
}

func (c *windowsPeerCredentials) ClientHandshake(ctx context.Context, authority string, rawConnection net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return nil, nil, os.ErrInvalid
}

func (c *windowsPeerCredentials) ServerHandshake(rawConnection net.Conn) (net.Conn, credentials.AuthInfo, error) {
	descriptorConnection := rawConnection.(interface{ Fd() uintptr })
	var processID uint32
	err := windows.GetNamedPipeClientProcessId(windows.Handle(descriptorConnection.Fd()), &processID)
	if err != nil {
		return nil, nil, E.Cause(err, "identify named pipe client")
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, processID)
	if err != nil {
		return nil, nil, E.Cause(err, "open named pipe client process")
	}
	identity, err := windowsProcessIdentity(process, processID)
	if err != nil {
		windows.CloseHandle(process)
		return nil, nil, err
	}
	connection := &windowsPeerConnection{
		Conn:     rawConnection,
		handler:  c.handler,
		identity: identity,
		process:  process,
	}
	c.handler.registerPeer(connection)
	return connection, &windowsPeerAuthInfo{
		CommonAuthInfo: credentials.CommonAuthInfo{SecurityLevel: credentials.PrivacyAndIntegrity},
		connection:     connection,
	}, nil
}

func (c *windowsPeerCredentials) Info() credentials.ProtocolInfo {
	return credentials.ProtocolInfo{SecurityProtocol: "local-process"}
}

func (c *windowsPeerCredentials) Clone() credentials.TransportCredentials {
	return &windowsPeerCredentials{handler: c.handler}
}

func (c *windowsPeerCredentials) OverrideServerName(string) error {
	return nil
}

func windowsProcessIdentity(process windows.Handle, processID uint32) (windowsPeerIdentity, error) {
	var token windows.Token
	err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token)
	if err != nil {
		return windowsPeerIdentity{}, E.Cause(err, "open named pipe client token")
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return windowsPeerIdentity{}, E.Cause(err, "query named pipe client user")
	}
	var sessionID uint32
	err = windows.ProcessIdToSessionId(processID, &sessionID)
	if err != nil {
		return windowsPeerIdentity{}, E.Cause(err, "query named pipe client session")
	}
	return windowsPeerIdentity{UserID: user.User.Sid.String(), SessionID: sessionID}, nil
}

func (c *windowsPeerConnection) duplicateImpersonationToken() (windows.Token, error) {
	var processToken windows.Token
	err := windows.OpenProcessToken(c.process, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &processToken)
	if err != nil {
		return 0, E.Cause(err, "open application token")
	}
	defer processToken.Close()
	return desktop.DuplicateImpersonationToken(processToken)
}

func (c *windowsPeerConnection) Close() error {
	c.close.Do(func() {
		c.handler.unregisterPeer(c)
		c.closeError = E.Errors(c.Conn.Close(), windows.CloseHandle(c.process))
	})
	return c.closeError
}

func windowsPeerFromContext(ctx context.Context) (*windowsPeerConnection, error) {
	peerInfo, loaded := peer.FromContext(ctx)
	if !loaded {
		return nil, status.Error(codes.Unauthenticated, "missing Windows peer authentication")
	}
	return peerInfo.AuthInfo.(*windowsPeerAuthInfo).connection, nil
}

func (h *windowsCommandHandler) registerPeer(connection *windowsPeerConnection) {
	h.peerAccess.Lock()
	defer h.peerAccess.Unlock()
	h.peers[connection] = struct{}{}
}

func (h *windowsCommandHandler) unregisterPeer(connection *windowsPeerConnection) {
	h.peerAccess.Lock()
	defer h.peerAccess.Unlock()
	delete(h.peers, connection)
}

func (h *windowsCommandHandler) disconnectPeersExcept(userID string) {
	h.peerAccess.Lock()
	var connections []*windowsPeerConnection
	for connection := range h.peers {
		if connection.identity.UserID != userID {
			connections = append(connections, connection)
		}
	}
	h.peerAccess.Unlock()
	for _, connection := range connections {
		connection.Close()
	}
}

var _ credentials.TransportCredentials = (*windowsPeerCredentials)(nil)

//go:build with_tailscale

package tailssh

import (
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	gliderssh "github.com/sagernet/gliderssh"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	tsssh "github.com/sagernet/sing-tailscale/tailssh"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/pkg/sftp"
	gossh "golang.org/x/crypto/ssh"
)

type sshConnContextKey struct{}

type Server struct {
	platformInterface adapter.PlatformInterface
	logger            logger.ContextLogger
	policy            *tsssh.Server[systemUser]
	server            *gliderssh.Server
	backend           shellBackend

	hostSigner gossh.Signer

	disablePTY        bool
	disableSFTP       bool
	disableForwarding bool

	serverCtx    context.Context
	serverCancel context.CancelFunc

	access sync.Mutex
	closed bool
	conns  map[*sshConn]struct{}
	shells map[shellSession]struct{}
}

func New(ctx context.Context, client *tailscale.Client, platformInterface adapter.PlatformInterface, stateDirectory string, options *option.TailscaleSSHServerOptions, logger logger.ContextLogger) (*Server, error) {
	s := &Server{
		platformInterface: platformInterface,
		logger:            logger,
		disablePTY:        options.DisablePTY,
		disableSFTP:       options.DisableSFTP,
		disableForwarding: options.DisableForwarding,
		conns:             make(map[*sshConn]struct{}),
		shells:            make(map[shellSession]struct{}),
	}
	s.serverCtx, s.serverCancel = context.WithCancel(ctx)
	hostSigner, err := s.loadOrGenerateHostKey(stateDirectory)
	if err != nil {
		s.serverCancel()
		return nil, err
	}
	s.hostSigner = hostSigner
	s.policy = tsssh.NewServer(tsssh.Options[systemUser]{
		Context:    s.serverCtx,
		Client:     client,
		Logger:     logger,
		LookupUser: s.lookupUser,
	})
	s.backend = selectShellBackend(platformInterface)
	fwdHandler := &reverseForwardHandler{}
	unixFwdHandler := &gliderssh.ForwardedUnixHandler{}
	sshServer := &gliderssh.Server{
		Version:              "sing-box",
		ConnCallback:         s.newConn,
		ServerConfigCallback: s.serverConfig,
		Handler:              s.handleSession,
		SubsystemHandlers: map[string]gliderssh.SubsystemHandler{
			"sftp": s.handleSession,
		},
		ChannelHandlers: map[string]gliderssh.ChannelHandler{
			"direct-tcpip":                   gliderssh.DirectTCPIPHandler,
			"direct-streamlocal@openssh.com": gliderssh.DirectStreamLocalHandler,
		},
		RequestHandlers: map[string]gliderssh.RequestHandler{
			"tcpip-forward":                          fwdHandler.HandleSSHRequest,
			"cancel-tcpip-forward":                   fwdHandler.HandleSSHRequest,
			"streamlocal-forward@openssh.com":        unixFwdHandler.HandleSSHRequest,
			"cancel-streamlocal-forward@openssh.com": unixFwdHandler.HandleSSHRequest,
		},
		LocalPortForwardingCallback:   s.allowLocalForward,
		ReversePortForwardingCallback: s.allowReverseForward,
	}
	if s.disablePTY {
		sshServer.PtyCallback = func(ctx gliderssh.Context, pty gliderssh.Pty) bool {
			return false
		}
	}
	if !s.disableForwarding {
		sshServer.LocalUnixForwardingCallback = s.allowLocalUnixForward
		sshServer.ReverseUnixForwardingCallback = s.allowReverseUnixForward
	}
	maps.Copy(sshServer.RequestHandlers, gliderssh.DefaultRequestHandlers)
	maps.Copy(sshServer.ChannelHandlers, gliderssh.DefaultChannelHandlers)
	maps.Copy(sshServer.SubsystemHandlers, gliderssh.DefaultSubsystemHandlers)
	sshServer.AddHostKey(hostSigner)
	s.server = sshServer
	return s, nil
}

func (s *Server) loadOrGenerateHostKey(stateDirectory string) (gossh.Signer, error) {
	if s.platformInterface != nil {
		keyData, err := s.platformInterface.ReadSystemSSHHostKey()
		if err == nil {
			signer, parseErr := gossh.ParsePrivateKey(keyData)
			if parseErr == nil {
				s.logger.Debug("loaded SSH host key via platform")
				return signer, nil
			}
			s.logger.Warn("failed to parse SSH host key from platform: ", parseErr)
		}
	}
	// Read the system host key when privileged, but never write back to it: the
	// generated key below always goes to the state directory, so a parse failure
	// can never clobber the operating system's sshd host key.
	if isPrivilegedUser() {
		systemKey := systemHostKeyPath()
		if systemKey != "" {
			keyData, err := filemanager.ReadFile(s.serverCtx, systemKey)
			if err == nil {
				signer, parseErr := gossh.ParsePrivateKey(keyData)
				if parseErr == nil {
					s.logger.Debug("loaded SSH host key from ", systemKey)
					return signer, nil
				}
				s.logger.Warn("failed to parse system SSH host key: ", parseErr)
			}
		}
	}
	keyPath := filepath.Join(stateDirectory, "ssh_host_ed25519_key")
	keyData, err := filemanager.ReadFile(s.serverCtx, keyPath)
	if err == nil {
		signer, parseErr := gossh.ParsePrivateKey(keyData)
		if parseErr == nil {
			s.logger.Debug("loaded SSH host key from ", keyPath)
			return signer, nil
		}
		s.logger.Warn("failed to parse SSH host key, regenerating: ", parseErr)
	}
	_, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	keyBytes, err := gossh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		return nil, err
	}
	pemData := pem.EncodeToMemory(keyBytes)
	err = filemanager.MkdirAll(s.serverCtx, stateDirectory, 0o700)
	if err != nil {
		return nil, err
	}
	err = filemanager.WriteFile(s.serverCtx, keyPath, pemData, 0o600)
	if err != nil {
		return nil, err
	}
	s.logger.Info("generated SSH host key at ", keyPath)
	return gossh.NewSignerFromKey(privateKey)
}

func (s *Server) HostKeys() []string {
	return []string{strings.TrimSpace(string(gossh.MarshalAuthorizedKey(s.hostSigner.PublicKey())))}
}

func (s *Server) HandleConnection(conn net.Conn, source, destination netip.AddrPort) {
	policyConn, err := s.policy.NewConn(source, destination)
	if err != nil {
		s.logger.Warn("SSH connection from ", source, " rejected: ", err)
		conn.Close()
		return
	}
	s.server.HandleConn(&sshConn{
		Conn:        conn,
		server:      s,
		source:      netip.AddrPortFrom(source.Addr().Unmap(), source.Port()),
		destination: netip.AddrPortFrom(destination.Addr().Unmap(), destination.Port()),
		policyConn:  policyConn,
	})
}

func (s *Server) Close() error {
	s.serverCancel()
	s.access.Lock()
	s.closed = true
	for conn := range s.conns {
		conn.close()
	}
	for shell := range s.shells {
		shell.Kill()
	}
	s.access.Unlock()
	return E.Errors(s.server.Close(), s.backend.Close())
}

func (s *Server) newConn(ctx gliderssh.Context, netConn net.Conn) net.Conn {
	conn := netConn.(*sshConn)
	conn.authCtx, conn.authCancel = context.WithCancel(s.serverCtx)
	conn.sessions = make(map[*activeSession]struct{})
	conn.access.Lock()
	conn.armLoginGraceLocked(loginGraceTime)
	conn.access.Unlock()
	s.access.Lock()
	if s.closed {
		s.access.Unlock()
		conn.stopTimers()
		conn.authCancel()
		return nil
	}
	s.conns[conn] = struct{}{}
	s.access.Unlock()
	ctx.SetValue(sshConnContextKey{}, conn)
	context.AfterFunc(ctx, func() {
		s.access.Lock()
		delete(s.conns, conn)
		s.access.Unlock()
		conn.stopTimers()
		conn.authCancel()
	})
	return conn
}

func (s *Server) serverConfig(ctx gliderssh.Context) *gossh.ServerConfig {
	conn := s.connFromContext(ctx)
	var preAuthConn gossh.ServerPreAuthConn
	config := &gossh.ServerConfig{
		AuthLogCallback: func(_ gossh.ConnMetadata, _ string, err error) {
			if err == nil {
				conn.completeAuth()
			}
		},
		PreAuthConnCallback: func(conn gossh.ServerPreAuthConn) {
			preAuthConn = conn
		},
		NoClientAuthCallback: func(metadata gossh.ConnMetadata) (*gossh.Permissions, error) {
			return s.authenticate(conn, preAuthConn, metadata)
		},
		PasswordCallback: func(metadata gossh.ConnMetadata, password []byte) (*gossh.Permissions, error) {
			return s.authenticate(conn, preAuthConn, metadata)
		},
		PublicKeyCallback: func(metadata gossh.ConnMetadata, key gossh.PublicKey) (*gossh.Permissions, error) {
			return s.authenticate(conn, preAuthConn, metadata)
		},
	}
	return config
}

func (s *Server) authenticate(conn *sshConn, preAuthConn gossh.ServerPreAuthConn, metadata gossh.ConnMetadata) (*gossh.Permissions, error) {
	if conn.authorization != nil {
		return &gossh.Permissions{}, nil
	}
	authorization, err := conn.policyConn.Authorize(conn.authCtx, tsssh.AuthorizeRequest{
		SSHUser:    metadata.User(),
		SendBanner: preAuthConn.SendAuthBanner,
		Hold: func(deadline time.Time) {
			conn.extendLoginGrace(time.Until(deadline) + holdDelegateGraceMargin)
		},
	})
	// Every denial returns an empty *gossh.PartialSuccessError so x/crypto/ssh
	// stops offering further auth methods instead of re-running policy
	// evaluation (and hold-and-delegate) once per method.
	if err != nil {
		s.logger.Info("SSH auth rejected for ", conn.source.Addr(), " -> ", metadata.User(), ": ", err)
		return nil, &gossh.PartialSuccessError{}
	}
	conn.authorization = authorization
	s.logger.Info("SSH auth accepted: ", authorization.Profile.LoginName, " -> ", authorization.LocalUser.Username)
	return &gossh.Permissions{}, nil
}

func (s *Server) connFromContext(ctx context.Context) *sshConn {
	return ctx.Value(sshConnContextKey{}).(*sshConn)
}

func (s *Server) handleSession(session gliderssh.Session) {
	conn := s.connFromContext(session.Context())
	authorization := conn.authorization
	err := authorization.CheckSession()
	if err != nil {
		io.WriteString(session.Stderr(), "tailscale: access revoked\r\n")
		session.Exit(255)
		conn.revoke(err)
		return
	}
	ctx, cancel := context.WithCancelCause(session.Context())
	defer cancel(nil)
	active := &activeSession{cancel: cancel, done: make(chan struct{})}
	if !conn.attachSession(active) {
		session.Exit(255)
		return
	}
	defer conn.detachSession(active)
	if authorization.Action.SessionDuration != 0 {
		timer := time.AfterFunc(authorization.Action.SessionDuration, func() {
			cancel(&tsssh.TerminationError{Message: "Session duration exceeded."})
		})
		defer timer.Stop()
	}
	subsystem := session.Subsystem()
	if subsystem == "sftp" {
		s.handleSFTP(ctx, cancel, session, conn)
		return
	}
	if subsystem != "" {
		fmt.Fprintf(session.Stderr(), "unsupported subsystem: %s\r\n", subsystem)
		session.Exit(1)
		return
	}
	localUser := authorization.LocalUser
	err = verifyShellIdentity(s.platformInterface, localUser.PlatformUser)
	if err != nil {
		s.logger.Warn("shell rejected for ", localUser.Username, ": ", err)
		fmt.Fprintf(session.Stderr(), "%s\r\n", err)
		session.Exit(1)
		return
	}
	var agentSocketPath string
	if authorization.Action.AllowAgentForwarding && !s.disableForwarding && gliderssh.AgentRequested(session) {
		agentListener, err := newAgentListener(localUser.PlatformUser)
		if err == nil {
			defer agentListener.Close()
			agentSocketPath = agentListener.Addr().String()
			go gliderssh.ForwardAgentConnections(agentListener, session)
		} else {
			s.logger.Warn("create agent listener: ", err)
		}
	}
	env := s.buildEnvironment(session, conn)
	if agentSocketPath != "" {
		env = append(env, "SSH_AUTH_SOCK="+agentSocketPath)
	}
	ptyReq, winCh, isPty := session.Pty()
	session.DisablePTYEmulation()
	command := session.RawCommand()
	var term string
	var rows, cols, widthPixels, heightPixels uint16
	if isPty {
		term = ptyReq.Term
		rows = clampWindowDimension(ptyReq.Window.Height)
		cols = clampWindowDimension(ptyReq.Window.Width)
		widthPixels = clampWindowDimension(ptyReq.Window.WidthPixels)
		heightPixels = clampWindowDimension(ptyReq.Window.HeightPixels)
	}
	recording, err := s.startSessionRecording(ctx, cancel, session, conn)
	if err != nil {
		return
	}
	if recording != nil {
		defer recording.Close()
		defer cancel(nil)
	}
	shellSession, err := s.openShell(shellRequest{
		User:         localUser.PlatformUser,
		Command:      command,
		Env:          env,
		Term:         term,
		Rows:         rows,
		Cols:         cols,
		WidthPixels:  widthPixels,
		HeightPixels: heightPixels,
	})
	if err != nil {
		s.logger.Error("failed to open shell session: ", err)
		fmt.Fprintf(session.Stderr(), "failed to open shell: %s\r\n", err)
		session.Exit(1)
		return
	}
	var shellAccess sync.Mutex
	shellAlive := true
	// Buffer to gliderssh's maxSigBufSize so the goroutine it spawns to replay
	// buffered signals (one unconditional blocking send per signal) can never wedge
	// if this connection ends before the drain goroutine consumes them all.
	sigCh := make(chan gliderssh.Signal, 128)
	session.Signals(sigCh)
	// gliderssh delivers signals synchronously from its single per-session request
	// loop while holding the session lock; an undrained sigCh blocks that loop and
	// deadlocks Exit, which needs the same lock. Drain for the whole connection
	// lifetime; sigCh is never closed by gliderssh, so stop on the connection context.
	go func() {
		for {
			select {
			case <-session.Context().Done():
				return
			case sig := <-sigCh:
				sysSig := sshSignalToSyscall(sig)
				if sysSig == 0 {
					continue
				}
				shellAccess.Lock()
				if shellAlive {
					shellSession.Signal(sysSig)
				}
				shellAccess.Unlock()
			}
		}
	}()
	if isPty && winCh != nil {
		go func() {
			for win := range winCh {
				shellAccess.Lock()
				if shellAlive {
					shellSession.Resize(
						clampWindowDimension(win.Height),
						clampWindowDimension(win.Width),
						clampWindowDimension(win.WidthPixels),
						clampWindowDimension(win.HeightPixels),
					)
				}
				shellAccess.Unlock()
			}
		}()
	}
	s.pumpSession(ctx, session, shellSession, recording)
	// Mark the shell closed under shellAccess so the drain goroutines never touch it
	// after Close (Windows process-handle use-after-close, pty fd resize race), then
	// close. The goroutines keep draining their gliderssh-owned channels until the
	// request loop ends (winCh close) and the connection closes (session context done).
	shellAccess.Lock()
	shellAlive = false
	s.closeShell(ctx, shellSession)
	shellAccess.Unlock()
}

func (s *Server) startSessionRecording(ctx context.Context, cancel context.CancelCauseFunc, session gliderssh.Session, conn *sshConn) (*tsssh.Recording, error) {
	ptyReq, _, _ := session.Pty()
	recording, err := conn.authorization.StartRecording(ctx, tsssh.RecordingRequest{
		Width:     ptyReq.Window.Width,
		Height:    ptyReq.Window.Height,
		Term:      ptyReq.Term,
		Command:   session.RawCommand(),
		Subsystem: session.Subsystem(),
		Terminate: cancel,
	})
	if err != nil {
		if termination, isTermination := errors.AsType[*tsssh.TerminationError](err); isTermination {
			io.WriteString(session.Stderr(), termination.Message+"\r\n")
		} else {
			io.WriteString(session.Stderr(), "can't start new recording\r\n")
		}
		s.logger.Error("recording: ", err)
		session.Exit(254)
		return nil, err
	}
	return recording, nil
}

func (s *Server) openShell(request shellRequest) (shellSession, error) {
	if s.platformInterface == nil {
		s.access.Lock()
		defer s.access.Unlock()
	}
	if err := s.serverCtx.Err(); err != nil {
		return nil, err
	}
	shell, err := s.backend.OpenSession(request)
	if err != nil {
		return nil, err
	}
	if s.platformInterface != nil {
		s.access.Lock()
		if s.closed {
			s.access.Unlock()
			shell.Kill()
			shell.Close()
			return nil, net.ErrClosed
		}
		defer s.access.Unlock()
	}
	s.shells[shell] = struct{}{}
	return shell, nil
}

func (s *Server) closeShell(ctx context.Context, shell shellSession) {
	s.access.Lock()
	delete(s.shells, shell)
	s.access.Unlock()
	_, isTermination := errors.AsType[*tsssh.TerminationError](context.Cause(ctx))
	if ctx.Err() != nil && !isTermination {
		shell.Hangup()
		return
	}
	shell.Close()
}

// pumpSession waits for all output to drain before reporting the exit status,
// because gliderssh closes the channel immediately after Exit returns.
func (s *Server) pumpSession(ctx context.Context, session gliderssh.Session, shell shellSession, recording *tsssh.Recording) {
	go func() {
		io.Copy(shell, session)
		shell.CloseWrite()
	}()
	outputDone := make(chan struct{})
	go func() {
		var output sync.WaitGroup
		if stderr := shell.Stderr(); stderr != nil {
			output.Go(func() {
				io.Copy(recording.Writer(session.Stderr()), stderr)
			})
		}
		io.Copy(recording.Writer(session), shell)
		output.Wait()
		close(outputDone)
	}()
	exitCh := make(chan uint32, 1)
	go func() {
		exitStatus, err := shell.Wait()
		if err != nil {
			s.logger.Error("wait session: ", err)
			exitStatus = 1
		}
		exitCh <- exitStatus
	}()
	select {
	case <-ctx.Done():
		termination, isTermination := errors.AsType[*tsssh.TerminationError](context.Cause(ctx))
		if isTermination {
			io.WriteString(session.Stderr(), "\r\n\r\n"+termination.Message+"\r\n\r\n")
		}
		session.Exit(130)
	case exitStatus := <-exitCh:
		select {
		case <-outputDone:
		case <-ctx.Done():
		case <-time.After(ioDrainTimeout):
			s.logger.Debug("session output did not drain within ", ioDrainTimeout)
		}
		session.Exit(int(exitStatus))
	}
}

func (s *Server) handleSFTP(ctx context.Context, cancel context.CancelCauseFunc, session gliderssh.Session, conn *sshConn) {
	if s.disableSFTP {
		fmt.Fprint(session.Stderr(), "SFTP is disabled.\r\n")
		session.Exit(1)
		return
	}
	recording, err := s.startSessionRecording(ctx, cancel, session, conn)
	if err != nil {
		return
	}
	if recording != nil {
		defer recording.Close()
		defer cancel(nil)
	}
	localUser := conn.authorization.LocalUser
	sftpPath, err := lookupSFTPServer(s.platformInterface)
	if err != nil {
		match, matchErr := requestedUserMatchesProcess(localUser.PlatformUser)
		if matchErr != nil {
			s.logger.Warn("builtin sftp rejected for ", localUser.Username, ": ", matchErr)
			fmt.Fprint(session.Stderr(), "SFTP unavailable: builtin server cannot impersonate a different local user.\r\n")
			session.Exit(1)
			return
		}
		if !match {
			s.logger.Warn("builtin sftp rejected for ", localUser.Username, ": running process identity differs from requested user")
			fmt.Fprint(session.Stderr(), "SFTP unavailable: builtin server cannot impersonate a different local user.\r\n")
			session.Exit(1)
			return
		}
		s.logger.Debug("sftp-server not found, using builtin: ", err)
		s.serveBuiltinSFTP(ctx, session, localUser.PlatformUser)
		return
	}
	err = verifyShellIdentity(s.platformInterface, localUser.PlatformUser)
	if err != nil {
		s.logger.Warn("sftp rejected for ", localUser.Username, ": ", err)
		fmt.Fprintf(session.Stderr(), "%s\r\n", err)
		session.Exit(1)
		return
	}
	env := s.buildEnvironment(session, conn)
	sftpSession, err := s.openShell(shellRequest{
		User:    localUser.PlatformUser,
		Command: sftpCommand(sftpPath, localUser.Shell),
		Env:     env,
	})
	if err != nil {
		s.logger.Error("failed to start sftp-server: ", err)
		fmt.Fprintf(session.Stderr(), "failed to start SFTP: %s\r\n", err)
		session.Exit(1)
		return
	}
	// Use the cancelable child ctx (not session.Context()) so SessionDuration and
	// revocation also terminate SFTP transfers.
	s.pumpSession(ctx, session, sftpSession, nil)
	s.closeShell(ctx, sftpSession)
}

func (s *Server) serveBuiltinSFTP(ctx context.Context, session gliderssh.Session, user *adapter.PlatformUser) {
	// The builtin server runs in-process with no chroot/jail; WithServerWorkingDirectory
	// only sets a default for relative paths, so absolute paths are unconfined. The
	// caller only reaches here when the target user matches the process identity, so
	// this grants no access beyond what the running process already has.
	var opts []sftp.ServerOption
	if user != nil && user.HomeDir != "" {
		opts = append(opts, sftp.WithServerWorkingDirectory(user.HomeDir))
	}
	server, err := sftp.NewServer(session, opts...)
	if err != nil {
		s.logger.Error("create builtin sftp server: ", err)
		fmt.Fprintf(session.Stderr(), "failed to start SFTP: %s\r\n", err)
		session.Exit(1)
		return
	}
	defer server.Close()
	stop := context.AfterFunc(ctx, func() {
		session.Close()
	})
	defer stop()
	err = server.Serve()
	if err != nil && !errors.Is(err, io.EOF) {
		s.logger.Error("builtin sftp serve: ", err)
		session.Exit(1)
		return
	}
	session.Exit(0)
}

func (s *Server) buildEnvironment(session gliderssh.Session, conn *sshConn) []string {
	localUser := conn.authorization.LocalUser
	env := []string{
		"USER=" + localUser.Username,
		"LOGNAME=" + localUser.Username,
		"HOME=" + localUser.HomeDir,
		"SHELL=" + localUser.Shell,
	}
	defaultPath := defaultPathEnv(s.platformInterface)
	if defaultPath != "" {
		env = append(env, "PATH="+defaultPath)
	}
	env = append(env, platformEnvironment(localUser.PlatformUser)...)
	remoteHost, remotePort := conn.source.Addr().String(), fmt.Sprint(conn.source.Port())
	localHost, localPort := conn.destination.Addr().String(), fmt.Sprint(conn.destination.Port())
	env = append(env,
		"SSH_CLIENT="+remoteHost+" "+remotePort+" "+localPort,
		"SSH_CONNECTION="+remoteHost+" "+remotePort+" "+localHost+" "+localPort,
	)
	ptyReq, _, isPty := session.Pty()
	if isPty {
		env = append(env, "TERM="+ptyReq.Term)
	}
	clientEnv := session.Environ()
	if isPty {
		// TERM is already set authoritatively from the PTY request above; skip a
		// client-sent duplicate that would otherwise override it.
		clientEnv = slices.DeleteFunc(clientEnv, func(pair string) bool {
			return strings.HasPrefix(pair, "TERM=")
		})
	}
	return append(env, conn.authorization.AcceptEnv(clientEnv)...)
}

// clampWindowDimension maps a client-supplied terminal dimension into uint16 without
// the wraparound a bare cast causes (e.g. 65536 -> 0, a zero-size terminal): values
// outside the range saturate instead.
func clampWindowDimension(value int) uint16 {
	if value < 0 {
		return 0
	}
	if value > 0xffff {
		return 0xffff
	}
	return uint16(value)
}

func (s *Server) checkForwarding(ctx gliderssh.Context, forwarding tsssh.Forwarding) (*sshConn, bool) {
	conn := s.connFromContext(ctx)
	permitted, err := conn.authorization.CheckForwarding(forwarding)
	if err != nil {
		conn.revoke(err)
		return nil, false
	}
	return conn, permitted
}

func (s *Server) allowLocalForward(ctx gliderssh.Context, destinationHost string, destinationPort uint32) bool {
	if s.disableForwarding {
		return false
	}
	_, allowed := s.checkForwarding(ctx, tsssh.ForwardingLocal)
	return allowed
}

func (s *Server) allowReverseForward(ctx gliderssh.Context, bindHost string, bindPort uint32) bool {
	if s.disableForwarding {
		return false
	}
	conn, allowed := s.checkForwarding(ctx, tsssh.ForwardingRemote)
	if !allowed {
		return false
	}
	if bindHost != "localhost" {
		bindAddr, err := netip.ParseAddr(bindHost)
		if err != nil || !bindAddr.IsLoopback() {
			s.logger.Info("SSH reverse port forward rejected: binding to non-loopback address ", bindHost, " is not permitted")
			return false
		}
	}
	localUser := conn.authorization.LocalUser
	if bindPort != 0 && bindPort < 1024 && privilegedPortRestricted(localUser) {
		s.logger.Info("SSH reverse port forward rejected: binding privileged port ", bindPort, " as ", localUser.Username, " is not permitted")
		return false
	}
	return true
}

func (s *Server) allowLocalUnixForward(ctx gliderssh.Context, socketPath string) (net.Conn, error) {
	if s.disableForwarding {
		return nil, gliderssh.ErrRejected
	}
	conn, allowed := s.checkForwarding(ctx, tsssh.ForwardingLocal)
	if !allowed {
		return nil, gliderssh.ErrRejected
	}
	opts := gliderssh.UnixForwardingOptions{
		AllowedDirectories: userSocketDirectories(conn.authorization.LocalUser.PlatformUser),
	}
	return gliderssh.NewLocalUnixForwardingCallback(opts)(ctx, socketPath)
}

func (s *Server) allowReverseUnixForward(ctx gliderssh.Context, socketPath string) (net.Listener, error) {
	if s.disableForwarding {
		return nil, gliderssh.ErrRejected
	}
	conn, allowed := s.checkForwarding(ctx, tsssh.ForwardingRemote)
	if !allowed {
		return nil, gliderssh.ErrRejected
	}
	localUser := conn.authorization.LocalUser.PlatformUser
	opts := gliderssh.UnixForwardingOptions{
		AllowedDirectories: userSocketDirectories(localUser),
		BindUnlink:         true,
	}
	listener, err := gliderssh.NewReverseUnixForwardingCallback(opts)(ctx, socketPath)
	if err != nil {
		return nil, err
	}
	err = chownUserSocket(listener, localUser)
	if err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

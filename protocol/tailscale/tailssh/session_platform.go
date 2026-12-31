//go:build with_tailscale && !windows

package tailssh

import (
	"os"
	"sync"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

type platformShellBackend struct {
	platform adapter.PlatformInterface
}

func (b *platformShellBackend) OpenSession(request shellRequest) (shellSession, error) {
	session, err := b.platform.OpenShellSession(request.User, request.Command, request.Env, request.Term, int32(request.Rows), int32(request.Cols))
	if err != nil {
		return nil, err
	}
	dupFd, err := syscall.Dup(int(session.MasterFD()))
	if err != nil {
		session.Close()
		return nil, err
	}
	syscall.CloseOnExec(dupFd)
	master := os.NewFile(uintptr(dupFd), "pty-master")
	shellSession := &platformShellSession{
		session:      session,
		waitExit:     sync.OnceValues(session.WaitExit),
		closeSession: sync.OnceValue(session.Close),
		master:       master,
		isPty:        request.Term != "",
	}
	if stderrFD := session.StderrFD(); stderrFD >= 0 {
		fd, err := syscall.Dup(int(stderrFD))
		if err != nil {
			shellSession.Close()
			return nil, err
		}
		syscall.CloseOnExec(fd)
		shellSession.stderr = os.NewFile(uintptr(fd), "shell-stderr")
	}
	if shellSession.isPty && (request.WidthPixels > 0 || request.HeightPixels > 0) {
		_ = SetWinsize(int(master.Fd()), request.Rows, request.Cols, request.WidthPixels, request.HeightPixels)
	}
	return shellSession, nil
}

func (b *platformShellBackend) Close() error {
	return nil
}

type platformShellSession struct {
	session      adapter.ShellSession
	waitExit     func() (int32, error)
	closeSession func() error
	master       *os.File
	stderr       *os.File
	isPty        bool
}

func (s *platformShellSession) Read(p []byte) (int, error) {
	return s.master.Read(p)
}

func (s *platformShellSession) Write(p []byte) (int, error) {
	return s.master.Write(p)
}

func (s *platformShellSession) Stderr() *os.File {
	return s.stderr
}

func (s *platformShellSession) Close() error {
	if s.stderr != nil {
		s.stderr.Close()
	}
	return E.Errors(s.master.Close(), s.closeSession())
}

func (s *platformShellSession) Hangup() error {
	if s.isPty {
		s.session.Signal(int32(syscall.SIGHUP))
	} else {
		syscall.Shutdown(int(s.master.Fd()), syscall.SHUT_RDWR)
	}
	go func() {
		s.waitExit()
		s.closeSession()
	}()
	if s.stderr != nil {
		s.stderr.Close()
	}
	return s.master.Close()
}

func (s *platformShellSession) CloseWrite() error {
	if s.isPty {
		return nil
	}
	return syscall.Shutdown(int(s.master.Fd()), syscall.SHUT_WR)
}

func (s *platformShellSession) Resize(rows, cols, widthPixels, heightPixels uint16) error {
	err := s.session.Resize(int32(rows), int32(cols))
	if err != nil {
		return err
	}
	// The platform interface carries no pixel dimensions; set them directly
	// on the duplicated pty master.
	if s.isPty && (widthPixels > 0 || heightPixels > 0) {
		return SetWinsize(int(s.master.Fd()), rows, cols, widthPixels, heightPixels)
	}
	return nil
}

func (s *platformShellSession) Signal(sig int) error {
	return s.session.Signal(int32(sig))
}

func (s *platformShellSession) Kill() error {
	return s.closeSession()
}

func (s *platformShellSession) Wait() (uint32, error) {
	exitStatus, err := s.waitExit()
	if err != nil {
		return 0, err
	}
	return uint32(exitStatus), nil
}

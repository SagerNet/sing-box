//go:build unix

package tailssh

import (
	"os"
	"syscall"
	"time"
)

const hupEscalation = 5 * time.Second

type Shell struct {
	master *os.File
	stderr *os.File
	waiter *ProcessWaiter
	isPty  bool
}

func OpenPtyShell(shell string, args, env []string, dir string, uid, gid int, groups []int, rows, cols, widthPixels, heightPixels uint16) (*Shell, error) {
	master, process, err := StartPtyProcess(shell, args, env, dir, uid, gid, groups, rows, cols, widthPixels, heightPixels)
	if err != nil {
		return nil, err
	}
	return &Shell{
		master: master,
		waiter: NewProcessWaiter(process),
		isPty:  true,
	}, nil
}

func OpenSocketpairShell(shell string, args, env []string, dir string, uid, gid int, groups []int) (*Shell, error) {
	master, stderr, process, err := StartSocketpairProcess(shell, args, env, dir, uid, gid, groups)
	if err != nil {
		return nil, err
	}
	return &Shell{
		master: master,
		stderr: stderr,
		waiter: NewProcessWaiter(process),
	}, nil
}

func (s *Shell) MasterFD() int {
	return int(s.master.Fd())
}

func (s *Shell) Stderr() *os.File {
	return s.stderr
}

func (s *Shell) IsPty() bool {
	return s.isPty
}

func (s *Shell) Read(p []byte) (int, error) {
	return s.master.Read(p)
}

func (s *Shell) Write(p []byte) (int, error) {
	return s.master.Write(p)
}

func (s *Shell) Resize(rows, cols, widthPixels, heightPixels uint16) error {
	if !s.isPty {
		return nil
	}
	return SetWinsize(int(s.master.Fd()), rows, cols, widthPixels, heightPixels)
}

func (s *Shell) Signal(sig int) error {
	return s.waiter.Signal(sig)
}

func (s *Shell) Kill() error {
	if s.waiter.Exited() {
		return nil
	}
	return syscall.Kill(-s.waiter.Pid(), syscall.SIGKILL)
}

func (s *Shell) Hangup() error {
	if s.isPty {
		s.waiter.Signal(int(syscall.SIGHUP))
	} else {
		syscall.Shutdown(int(s.master.Fd()), syscall.SHUT_RDWR)
	}
	if s.stderr != nil {
		s.stderr.Close()
	}
	return s.master.Close()
}

func (s *Shell) CloseWrite() error {
	if s.isPty {
		// A pty has no half-close; stdin EOF is delivered via the line discipline.
		return nil
	}
	// The socketpair is a single SOCK_STREAM used for both directions; shutting
	// down the write side delivers EOF to the child without killing it.
	return syscall.Shutdown(int(s.master.Fd()), syscall.SHUT_WR)
}

func (s *Shell) Wait() (uint32, error) {
	return s.waiter.Wait()
}

func (s *Shell) Close() error {
	// Skip the kill once the child has been reaped: its PID may already have been
	// reused, and Kill(-pid) would then signal an unrelated process group.
	if !s.waiter.Exited() {
		pid := s.waiter.Pid()
		syscall.Kill(-pid, syscall.SIGHUP)
		go func() {
			select {
			case <-s.waiter.done:
			case <-time.After(hupEscalation):
				syscall.Kill(-pid, syscall.SIGKILL)
			}
		}()
	}
	if s.stderr != nil {
		s.stderr.Close()
	}
	return s.master.Close()
}

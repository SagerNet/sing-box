//go:build unix

package tailssh

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

func StartPtyProcess(shell string, args, env []string, dir string, uid, gid int, groups []int, rows, cols, widthPixels, heightPixels uint16) (*os.File, *os.Process, error) {
	cmd := exec.Command(shell)
	cmd.Args = args
	cmd.Dir = dir
	cmd.Env = env
	attrs := &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
	setCredential(attrs, uid, gid, groups)
	master, slave, err := pty.Open()
	if err != nil {
		return nil, nil, err
	}
	defer slave.Close()
	if uid >= 0 && uid != os.Getuid() {
		err = slave.Chown(uid, -1)
		if err != nil && !(C.IsLinux && errors.Is(err, syscall.EPERM)) {
			master.Close()
			return nil, nil, E.Cause(err, "set terminal owner")
		}
	}
	if rows > 0 && cols > 0 {
		err = SetWinsize(int(master.Fd()), rows, cols, widthPixels, heightPixels)
		if err != nil {
			master.Close()
			return nil, nil, err
		}
	}
	cmd.SysProcAttr = attrs
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	err = cmd.Start()
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, cmd.Process, nil
}

func StartSocketpairProcess(shell string, args, env []string, dir string, uid, gid int, groups []int) (*os.File, *os.File, *os.Process, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, nil, E.Cause(err, "socketpair")
	}
	syscall.CloseOnExec(fds[0])
	syscall.CloseOnExec(fds[1])
	childFile := os.NewFile(uintptr(fds[1]), "socketpair-child")
	defer childFile.Close()
	stderr, stderrWriter, err := os.Pipe()
	if err != nil {
		syscall.Close(fds[0])
		return nil, nil, nil, E.Cause(err, "create stderr pipe")
	}
	defer stderrWriter.Close()
	cmd := exec.Command(shell)
	cmd.Args = args
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = childFile
	cmd.Stdout = childFile
	cmd.Stderr = stderrWriter
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
	setCredential(cmd.SysProcAttr, uid, gid, groups)
	err = cmd.Start()
	if err != nil {
		syscall.Close(fds[0])
		stderr.Close()
		return nil, nil, nil, err
	}
	return os.NewFile(uintptr(fds[0]), "socketpair-parent"), stderr, cmd.Process, nil
}

func setCredential(attr *syscall.SysProcAttr, uid, gid int, groups []int) {
	if uid < 0 {
		return
	}
	// Skip only when the target identity already matches the server: a non-root
	// server cannot setgroups/setgid, so attempting it would only fail the exec.
	// When the gid differs (a privileged server dropping to another group) we
	// still apply the credential so supplementary groups are reset.
	if uid == os.Getuid() && gid == os.Getgid() {
		return
	}
	// macOS and iOS reject setgroups with more than 16 groups (EINVAL), which
	// fails the exec; cap to the first 16.
	if C.IsDarwin && len(groups) > 16 {
		groups = groups[:16]
	}
	cred := &syscall.Credential{
		Uid: uint32(uid),
		Gid: uint32(gid),
	}
	// Always call setgroups when dropping privileges: an empty slice clears the
	// parent's supplementary groups. Leaving NoSetGroups set here would make a
	// child dropped from root retain root's supplementary groups (wheel/sudo/...).
	cred.Groups = make([]uint32, len(groups))
	for i, g := range groups {
		cred.Groups[i] = uint32(g)
	}
	attr.Credential = cred
}

func SetWinsize(fd int, rows, cols, widthPixels, heightPixels uint16) error {
	return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{
		Row:    rows,
		Col:    cols,
		Xpixel: widthPixels,
		Ypixel: heightPixels,
	})
}

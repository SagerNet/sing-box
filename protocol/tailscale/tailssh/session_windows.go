//go:build with_tailscale && windows

package tailssh

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/winutil"
	"github.com/sagernet/sing-box/common/winutil/conpty"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

const (
	seAssignPrimaryToken = "SeAssignPrimaryTokenPrivilege"
	seIncreaseQuota      = "SeIncreaseQuotaPrivilege"
)

type windowsUserTokenProvider interface {
	AcquireWindowsUserToken(user *adapter.PlatformUser) (windows.Token, io.Closer, error)
}

func selectShellBackend(platformInterface adapter.PlatformInterface) shellBackend {
	backend := &windowsShellBackend{}
	if platformInterface != nil && platformInterface.UsePlatformShell() {
		backend.userTokenProvider, _ = platformInterface.(windowsUserTokenProvider)
	}
	return backend
}

func CheckServerSupport(platformInterface adapter.PlatformInterface) (string, error) {
	if platformInterface != nil && platformInterface.UsePlatformShell() {
		_, loaded := platformInterface.(windowsUserTokenProvider)
		if !loaded {
			return "", E.New("platform shell does not provide Windows user tokens")
		}
		err := platformInterface.CheckPlatformShell()
		if err != nil {
			return "", err
		}
	}
	return "", nil
}

func lookupSFTPServer(platformInterface adapter.PlatformInterface) (string, error) {
	if platformInterface != nil && platformInterface.UsePlatformShell() {
		return platformInterface.LookupSFTPServer()
	}
	sftpPath, err := exec.LookPath("sftp-server")
	if err != nil {
		return "", E.New("sftp-server not found")
	}
	return sftpPath, nil
}

type windowsShellBackend struct {
	userTokenProvider windowsUserTokenProvider
}

func (b *windowsShellBackend) OpenSession(request shellRequest) (_ shellSession, err error) {
	var (
		userToken    windows.Token
		userResource io.Closer
	)
	if b.userTokenProvider != nil {
		userToken, userResource, err = b.userTokenProvider.AcquireWindowsUserToken(request.User)
		if err != nil {
			return nil, err
		}
		defer func() {
			if err != nil {
				err = E.Errors(err, userResource.Close())
			}
		}()
		userEnvironment, err := userToken.Environ(false)
		if err != nil {
			return nil, E.Cause(err, "query user environment")
		}
		request.Env = mergeWindowsEnvironment(userEnvironment, request.Env)
	}
	shell := request.User.Shell
	var session *windowsShellSession
	if request.Term != "" {
		session, err = openConPTYSession(request, shell, userToken)
		if err != nil && !errors.Is(err, conpty.ErrUnsupported) {
			return nil, err
		}
	}
	if request.Term == "" || err != nil {
		session, err = openPipeSession(request, shell, userToken)
		if err != nil {
			return nil, err
		}
	}
	session.userResource = userResource
	session.done = make(chan struct{})
	go session.waitProcess()
	return session, nil
}

func (b *windowsShellBackend) Close() error {
	return nil
}

func buildCommandLine(shell, command string) string {
	if command == "" {
		return `"` + shell + `"`
	}
	if isPowerShell(shell) {
		// -NoProfile/-NonInteractive keep the invoking user's PowerShell profile from
		// writing into the (binary) SFTP/stdout stream and corrupting it.
		return `"` + shell + `" -NoLogo -NoProfile -NonInteractive -Command ` + command
	}
	return `"` + shell + `" /c ` + command
}

func isPowerShell(shell string) bool {
	switch strings.ToLower(filepath.Base(shell)) {
	case "pwsh", "pwsh.exe", "powershell", "powershell.exe":
		return true
	default:
		return false
	}
}

func mergeWindowsEnvironment(baseEnvironment, overrideEnvironment []string) []string {
	environment := make([]string, 0, len(baseEnvironment)+len(overrideEnvironment))
	variableIndex := make(map[string]int, len(baseEnvironment)+len(overrideEnvironment))
	for _, variables := range [][]string{baseEnvironment, overrideEnvironment} {
		for _, variable := range variables {
			name := windowsEnvironmentName(variable)
			index, loaded := variableIndex[name]
			if loaded {
				environment[index] = variable
			} else {
				variableIndex[name] = len(environment)
				environment = append(environment, variable)
			}
		}
	}
	return environment
}

func windowsEnvironmentName(variable string) string {
	start := 0
	if strings.HasPrefix(variable, "=") {
		start = 1
	}
	separator := strings.IndexByte(variable[start:], '=')
	if separator == -1 {
		return strings.ToLower(variable)
	}
	return strings.ToLower(variable[:start+separator])
}

// clampConsoleDimension keeps a client-supplied window dimension within the
// positive int16 range expected by windows.Coord; values above 32767 would
// otherwise wrap negative and make ConPTY reject the size.
func clampConsoleDimension(value uint16) int16 {
	if value < 1 {
		return 1
	}
	if value > 0x7fff {
		return 0x7fff
	}
	return int16(value)
}

func createShellProcess(shell string, request shellRequest, startupInfo *windows.StartupInfo, inheritHandles bool, createProcessFlags uint32, userToken windows.Token) (windows.Handle, error) {
	cmdLine := buildCommandLine(shell, request.Command)
	cmdLine16, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return 0, E.Cause(err, "encode command line")
	}
	exe16, err := windows.UTF16PtrFromString(shell)
	if err != nil {
		return 0, E.Cause(err, "encode shell path")
	}
	// Pass a nil lpCurrentDirectory for an empty HomeDir so the child inherits the
	// parent's working directory; a non-nil empty path makes CreateProcess fail.
	var dir16 *uint16
	if request.User.HomeDir != "" {
		dir16, err = windows.UTF16PtrFromString(request.User.HomeDir)
		if err != nil {
			return 0, E.Cause(err, "encode home directory")
		}
	}
	// NewEnvBlock requires the variables sorted case-insensitively by name.
	envCopy := slices.Clone(request.Env)
	slices.SortFunc(envCopy, func(a, b string) int {
		return strings.Compare(windowsEnvironmentName(a), windowsEnvironmentName(b))
	})
	envBlock := winutil.NewEnvBlock(envCopy)
	var processInfo windows.ProcessInformation
	if userToken == 0 {
		err = windows.CreateProcess(
			exe16,
			cmdLine16,
			nil,
			nil,
			inheritHandles,
			createProcessFlags|windows.CREATE_NEW_PROCESS_GROUP,
			envBlock,
			dir16,
			startupInfo,
			&processInfo,
		)
	} else {
		err = winio.RunWithPrivileges([]string{seAssignPrimaryToken, seIncreaseQuota}, func() error {
			return windows.CreateProcessAsUser(
				userToken,
				exe16,
				cmdLine16,
				nil,
				nil,
				inheritHandles,
				createProcessFlags|windows.CREATE_NEW_PROCESS_GROUP,
				envBlock,
				dir16,
				startupInfo,
				&processInfo,
			)
		})
	}
	if err != nil {
		return 0, E.Cause(err, "create process")
	}
	windows.CloseHandle(processInfo.Thread)
	return processInfo.Process, nil
}

type windowsShellSession struct {
	consoleAccess sync.Mutex
	console       *conpty.PseudoConsole
	input         io.WriteCloser
	output        io.ReadCloser
	stderr        *os.File
	process       windows.Handle
	userResource  io.Closer
	done          chan struct{}
	exitCode      uint32
}

func openConPTYSession(request shellRequest, shell string, userToken windows.Token) (*windowsShellSession, error) {
	cols := request.Cols
	rows := request.Rows
	if cols == 0 {
		cols = 80
	}
	if rows == 0 {
		rows = 24
	}
	console, err := conpty.NewPseudoConsole(windows.Coord{X: clampConsoleDimension(cols), Y: clampConsoleDimension(rows)})
	if err != nil {
		if errors.Is(err, conpty.ErrUnsupported) {
			return nil, conpty.ErrUnsupported
		}
		return nil, E.Cause(err, "create pseudo console")
	}
	var startupInfoBuilder winutil.StartupInfoBuilder
	err = console.ConfigureStartupInfo(&startupInfoBuilder)
	if err != nil {
		console.Close()
		return nil, E.Cause(err, "configure startup info")
	}
	startupInfo, inheritHandles, createProcessFlags, err := startupInfoBuilder.Resolve()
	if err != nil {
		startupInfoBuilder.Close()
		console.Close()
		return nil, E.Cause(err, "resolve startup info")
	}
	process, err := createShellProcess(shell, request, startupInfo, inheritHandles, createProcessFlags, userToken)
	startupInfoBuilder.Close()
	if err != nil {
		console.Close()
		return nil, err
	}
	return &windowsShellSession{
		console: console,
		input:   console.InputPipe(),
		output:  console.OutputPipe(),
		process: process,
	}, nil
}

func openPipeSession(request shellRequest, shell string, userToken windows.Token) (_ *windowsShellSession, err error) {
	var stdinR, stdinW windows.Handle
	err = windows.CreatePipe(&stdinR, &stdinW, nil, 0)
	if err != nil {
		return nil, E.Cause(err, "create stdin pipe")
	}
	var stdoutR, stdoutW windows.Handle
	err = windows.CreatePipe(&stdoutR, &stdoutW, nil, 0)
	if err != nil {
		windows.CloseHandle(stdinR)
		windows.CloseHandle(stdinW)
		return nil, E.Cause(err, "create stdout pipe")
	}
	var stderr *os.File
	defer func() {
		if err != nil {
			windows.CloseHandle(stdinW)
			windows.CloseHandle(stdoutR)
			if stderr != nil {
				stderr.Close()
			}
		}
	}()
	var stderrW windows.Handle
	if request.Term != "" {
		// Keep terminal output merged when ConPTY is unavailable.
		currentProcess := windows.CurrentProcess()
		err = windows.DuplicateHandle(currentProcess, stdoutW, currentProcess, &stderrW, 0, false, windows.DUPLICATE_SAME_ACCESS)
	} else {
		var stderrR windows.Handle
		err = windows.CreatePipe(&stderrR, &stderrW, nil, 0)
		if err == nil {
			stderr = os.NewFile(uintptr(stderrR), "pipe-stderr")
		}
	}
	if err != nil {
		windows.CloseHandle(stdinR)
		windows.CloseHandle(stdoutW)
		return nil, E.Cause(err, "set up stderr")
	}
	var startupInfoBuilder winutil.StartupInfoBuilder
	err = startupInfoBuilder.SetStdHandles(stdinR, stdoutW, stderrW)
	if err != nil {
		windows.CloseHandle(stdinR)
		windows.CloseHandle(stdoutW)
		windows.CloseHandle(stderrW)
		return nil, E.Cause(err, "set std handles")
	}
	defer startupInfoBuilder.Close()
	startupInfo, inheritHandles, createProcessFlags, err := startupInfoBuilder.Resolve()
	if err != nil {
		return nil, E.Cause(err, "resolve startup info")
	}
	process, err := createShellProcess(shell, request, startupInfo, inheritHandles, createProcessFlags, userToken)
	if err != nil {
		return nil, err
	}
	return &windowsShellSession{
		input:   os.NewFile(uintptr(stdinW), "pipe-stdin"),
		output:  os.NewFile(uintptr(stdoutR), "pipe-stdout"),
		stderr:  stderr,
		process: process,
	}, nil
}

func (s *windowsShellSession) waitProcess() {
	windows.WaitForSingleObject(s.process, windows.INFINITE)
	windows.GetExitCodeProcess(s.process, &s.exitCode)
	close(s.done)
	s.consoleAccess.Lock()
	console := s.console
	s.console = nil
	s.consoleAccess.Unlock()
	if console != nil {
		console.Close()
	}
}

func (s *windowsShellSession) Read(p []byte) (int, error) {
	n, err := s.output.Read(p)
	if errors.Is(err, os.ErrClosed) {
		return n, io.EOF
	}
	return n, err
}

func (s *windowsShellSession) WriteTo(w io.Writer) (int64, error) {
	defer s.output.Close()
	return io.Copy(w, s.output)
}

func (s *windowsShellSession) Write(p []byte) (int, error) {
	return s.input.Write(p)
}

func (s *windowsShellSession) Stderr() *os.File {
	return s.stderr
}

func (s *windowsShellSession) Resize(rows, cols, _, _ uint16) error {
	s.consoleAccess.Lock()
	defer s.consoleAccess.Unlock()
	if s.console == nil {
		return nil
	}
	return s.console.Resize(windows.Coord{X: clampConsoleDimension(cols), Y: clampConsoleDimension(rows)})
}

func (s *windowsShellSession) Signal(sig int) error {
	switch sig {
	case 2:
		s.consoleAccess.Lock()
		hasConsole := s.console != nil
		s.consoleAccess.Unlock()
		if hasConsole {
			_, err := s.input.Write([]byte{0x03})
			return err
		}
	case 9, 15:
		return s.Kill()
	}
	return nil
}

func (s *windowsShellSession) Kill() error {
	return windows.TerminateProcess(s.process, 1)
}

func (s *windowsShellSession) Hangup() error {
	return s.Close()
}

func (s *windowsShellSession) CloseWrite() error {
	return s.input.Close()
}

func (s *windowsShellSession) Wait() (uint32, error) {
	<-s.done
	return s.exitCode, nil
}

func (s *windowsShellSession) Close() error {
	if s.process == 0 {
		return nil
	}
	select {
	case <-s.done:
	default:
		s.Kill()
	}
	s.output.Close()
	if s.stderr != nil {
		s.stderr.Close()
	}
	s.input.Close()
	<-s.done
	windows.CloseHandle(s.process)
	s.process = 0
	return common.Close(s.userResource)
}

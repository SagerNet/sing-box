package netns

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/sagernet/netlink"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/listener"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"

	vnetns "github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

type namespaceInterfaces struct {
	finder         control.InterfaceFinder
	monitor        tun.DefaultInterfaceMonitor
	networkMonitor tun.NetworkUpdateMonitor
}

type Manager struct {
	access     sync.Mutex
	interfaces map[string]namespaceInterfaces
	scope      *adapter.Scope
	logger     logger.ContextLogger
	namespaces []option.NetworkNamespace
	holderArgs []string
	paths      map[string]string
}

type holder struct {
	command    *exec.Cmd
	pipeWriter *os.File
	pidFile    string
}

func NewManager(logger logger.ContextLogger, namespaces []option.NetworkNamespace, holderArgs []string) (*Manager, error) {
	paths := make(map[string]string)
	for _, namespace := range namespaces {
		if namespace.Tag == "" {
			return nil, E.New("network namespace: missing tag")
		}
		_, duplicated := paths[namespace.Tag]
		if duplicated {
			return nil, E.New("network namespace: duplicated tag: ", namespace.Tag)
		}
		switch namespace.Type {
		case C.NetNsTypeDefault:
			if namespace.DefaultOptions.Path == "" {
				return nil, E.New("network namespace[", namespace.Tag, "]: missing path")
			}
			paths[namespace.Tag] = namespace.DefaultOptions.Path
		case C.NetNsTypeUnshare:
			paths[namespace.Tag] = ""
		}
	}
	return &Manager{
		logger:     logger,
		namespaces: namespaces,
		holderArgs: holderArgs,
		paths:      paths,
	}, nil
}

func (m *Manager) Name() string {
	return "netns"
}

func (m *Manager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	for _, namespace := range m.namespaces {
		switch namespace.Type {
		case C.NetNsTypeDefault:
			path := namespace.DefaultOptions.Path
			if !strings.HasPrefix(path, "/") {
				path = "/run/netns/" + path
			}
			_, err := os.Stat(path)
			if err != nil {
				return E.Cause(err, "network namespace[", namespace.Tag, "]")
			}
		case C.NetNsTypeUnshare:
			err := m.startNamespace(namespace, scope)
			if err != nil {
				return E.Cause(err, "network namespace[", namespace.Tag, "]")
			}
		}
	}
	m.scope = scope
	m.interfaces = make(map[string]namespaceInterfaces)
	scope.Add(func() error {
		m.access.Lock()
		defer m.access.Unlock()
		m.scope = nil
		var err error
		for _, current := range m.interfaces {
			err = E.Errors(err, current.monitor.Close(), current.networkMonitor.Close())
		}
		m.interfaces = nil
		return err
	})
	return nil
}

func (m *Manager) InterfaceFinder(nameOrPath string) (control.InterfaceFinder, tun.DefaultInterfaceMonitor, error) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.scope == nil {
		return nil, nil, E.New("network namespace manager not started")
	}
	path := m.ResolvePath(nameOrPath)
	if !strings.HasPrefix(path, "/") {
		path = "/run/netns/" + path
	}
	if current, ok := m.interfaces[path]; ok {
		return current.finder, current.monitor, nil
	}
	ctx := m.scope.Context()
	finder := control.NewInterfaceFinder(func() ([]control.Interface, error) {
		return listener.ListenNetworkNamespace(ctx, path, control.Interfaces)
	})
	networkMonitor, err := tun.NewNetworkUpdateMonitor(m.logger)
	if err != nil {
		return nil, nil, err
	}
	_, err = listener.ListenNetworkNamespace(ctx, path, func() (struct{}, error) {
		return struct{}{}, networkMonitor.Start()
	})
	if err != nil {
		networkMonitor.Close()
		return nil, nil, err
	}
	monitor, err := tun.NewDefaultInterfaceMonitor(networkMonitor, m.logger, tun.DefaultInterfaceMonitorOptions{
		InterfaceFinder: finder,
		NetNs:           path,
	})
	if err != nil {
		networkMonitor.Close()
		return nil, nil, err
	}
	err = monitor.Start()
	if err != nil {
		monitor.Close()
		networkMonitor.Close()
		return nil, nil, err
	}
	m.interfaces[path] = namespaceInterfaces{finder, monitor, networkMonitor}
	return finder, monitor, nil
}

func (m *Manager) startNamespace(namespace option.NetworkNamespace, scope *adapter.Scope) error {
	if len(m.holderArgs) == 0 {
		return E.New("unshare network namespace is only supported in `sing-box run`")
	}
	created, err := m.startHolder(namespace.UnshareOptions.PidFile)
	if err != nil {
		return err
	}
	scope.Add(func() error {
		created.pipeWriter.Close()
		if created.pidFile != "" {
			os.Remove(created.pidFile)
		}
		return nil
	})
	pid := created.command.Process.Pid
	if created.pidFile != "" {
		err = os.WriteFile(created.pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o644)
		if err != nil {
			return E.Cause(err, "write pid file")
		}
	}
	m.paths[namespace.Tag] = netnsPath(pid)
	m.logger.Info("created network namespace[", namespace.Tag, "], holder pid: ", pid)
	if ownsUserNamespace() {
		m.logger.Info("enter network namespace[", namespace.Tag, "] with: nsenter -U --preserve-credentials -n -t ", pid)
	} else {
		m.logger.Info("enter network namespace[", namespace.Tag, "] with: nsenter -n -t ", pid)
	}
	return nil
}

func ownsUserNamespace() bool {
	effectiveUID := os.Geteuid()
	if effectiveUID == 0 {
		return false
	}
	userNamespace, err := os.Open("/proc/self/ns/user")
	if err != nil {
		return false
	}
	defer userNamespace.Close()
	ownerUID, err := unix.IoctlGetUint32(int(userNamespace.Fd()), unix.NS_GET_OWNER_UID)
	if err != nil {
		return false
	}
	return int(ownerUID) == effectiveUID
}

func (m *Manager) ResolvePath(nameOrPath string) string {
	path, loaded := m.paths[nameOrPath]
	if loaded && path != "" {
		return path
	}
	return nameOrPath
}

func netnsPath(pid int) string {
	return "/proc/" + strconv.Itoa(pid) + "/ns/net"
}

func (m *Manager) startHolder(pidFile string) (*holder, error) {
	pipeReader, pipeWriter, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	command := exec.Command(m.holderArgs[0], m.holderArgs[1:]...)
	command.Stdin = pipeReader
	command.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWNET,
	}
	err = command.Start()
	pipeReader.Close()
	if err != nil {
		pipeWriter.Close()
		return nil, E.Cause(err, "start holder process")
	}
	go command.Wait()
	err = setupNamespace(command.Process.Pid)
	if err != nil {
		pipeWriter.Close()
		return nil, err
	}
	return &holder{command: command, pipeWriter: pipeWriter, pidFile: pidFile}, nil
}

func setupNamespace(pid int) error {
	resultChannel := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		resultChannel <- setupNamespaceThread(pid)
	}()
	return <-resultChannel
}

func setupNamespaceThread(pid int) error {
	targetNs, err := vnetns.GetFromPath(netnsPath(pid))
	if err != nil {
		return E.Cause(err, "open created netns")
	}
	defer targetNs.Close()
	err = vnetns.Set(targetNs)
	if err != nil {
		return E.Cause(err, "enter created netns")
	}
	loopbackLink, err := netlink.LinkByName("lo")
	if err != nil {
		return E.Cause(err, "find lo")
	}
	err = netlink.LinkSetUp(loopbackLink)
	if err != nil {
		return E.Cause(err, "set lo up")
	}
	return nil
}

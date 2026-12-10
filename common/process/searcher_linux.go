//go:build linux

package process

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/unix"
)

const (
	pathProc = "/proc"

	processCandidatesPerUID = 32
	processScanAllUsers     = ^uint32(0)
)

var _ Searcher = (*linuxSearcher)(nil)

type linuxSearcher struct {
	logger          log.ContextLogger
	packageManager  tun.PackageManager
	diagConns       [4]*socketDiagConn
	euid            uint32
	crossUserAccess bool

	candidateAccess sync.Mutex
	candidates      map[uint32][]int

	scanAccess     sync.Mutex
	scanGeneration uint64
	currentScan    *processScan
}

type processScan struct {
	uid        uint32
	generation uint64
	done       chan struct{}
	owners     map[uint32][]int
	err        error
}

func NewSearcher(config Config) (Searcher, error) {
	searcher := &linuxSearcher{
		logger:          config.Logger,
		packageManager:  config.PackageManager,
		euid:            uint32(os.Geteuid()),
		crossUserAccess: hasCrossUserProcessAccess(),
		candidates:      make(map[uint32][]int),
	}
	for _, family := range []uint8{syscall.AF_INET, syscall.AF_INET6} {
		for _, protocol := range []uint8{syscall.IPPROTO_TCP, syscall.IPPROTO_UDP} {
			searcher.diagConns[socketDiagConnIndex(family, protocol)] = &socketDiagConn{
				family:   family,
				protocol: protocol,
				fd:       -1,
			}
		}
	}
	return searcher, nil
}

func hasCrossUserProcessAccess() bool {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if unix.Capget(&header, &data[0]) != nil {
		return false
	}
	return data[0].Effective&(1<<unix.CAP_SYS_PTRACE) != 0
}

func (s *linuxSearcher) ResetCache() {
	s.candidateAccess.Lock()
	clear(s.candidates)
	s.candidateAccess.Unlock()
}

func (s *linuxSearcher) Close() error {
	var errs []error
	for _, conn := range s.diagConns {
		if conn == nil {
			continue
		}
		errs = append(errs, conn.Close())
	}
	return E.Errors(errs...)
}

func (s *linuxSearcher) FindProcessInfo(ctx context.Context, network string, source netip.AddrPort, destination netip.AddrPort, level FindLevel) (*adapter.ConnectionOwner, error) {
	inode, uid, err := s.resolveSocketByNetlink(network, source, destination)
	if err != nil {
		return nil, err
	}
	processInfo := &adapter.ConnectionOwner{
		UserId: int32(uid),
	}
	if level >= FindLevelPath {
		processPaths, err := s.findProcessPaths(inode, uid)
		if err != nil {
			s.logger.DebugContext(ctx, "find process path: ", err)
		} else if C.IsAndroid {
			processInfo.ProcessPaths = common.Filter(processPaths, func(processPath string) bool {
				return !strings.HasPrefix(processPath, "/system/bin/app_process")
			})
		} else {
			processInfo.ProcessPaths = processPaths
		}
	}
	if s.packageManager != nil {
		appID := uid % 100000
		var packageNames []string
		if sharedPackage, loaded := s.packageManager.SharedPackageByID(appID); loaded {
			packageNames = append(packageNames, sharedPackage)
		}
		if packages, loaded := s.packageManager.PackagesByID(appID); loaded {
			packageNames = append(packageNames, packages...)
		}
		processInfo.PackageNames = common.Uniq(packageNames)
	}
	return processInfo, nil
}

func (s *linuxSearcher) resolveSocketByNetlink(network string, source netip.AddrPort, destination netip.AddrPort) (inode, uid uint32, err error) {
	source = netip.AddrPortFrom(source.Addr().Unmap(), source.Port())
	destination = netip.AddrPortFrom(destination.Addr().Unmap(), destination.Port())
	family, protocol, err := socketDiagSettings(network, source)
	if err != nil {
		return 0, 0, err
	}
	conn := s.diagConns[socketDiagConnIndex(family, protocol)]
	if conn == nil {
		return 0, 0, E.New("missing socket diag connection for family=", family, " protocol=", protocol)
	}
	if destination.IsValid() && source.Addr().BitLen() == destination.Addr().BitLen() {
		inode, uid, err = conn.query(source, destination)
		if err == nil {
			return inode, uid, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return 0, 0, err
		}
	}
	return dumpSocketDiag(family, protocol, source, destination)
}

func (s *linuxSearcher) findProcessPaths(inode, uid uint32) ([]string, error) {
	if !s.crossUserAccess && uid != s.euid {
		return nil, E.New("missing CAP_SYS_PTRACE to inspect processes of uid ", uid)
	}
	processPaths := s.searchCandidates(inode, uid)
	if len(processPaths) > 0 {
		return processPaths, nil
	}
	// The socket keeps the uid it was created with, while /proc reflects the current uid
	// of the process, so a socket created before a privilege drop is only found by a scan
	// of all users. On Android, netd chowns the DNS sockets it opens on behalf of an app
	// to the app's uid, so only processes of the socket uid are accepted and scanned.
	scanUID := processScanAllUsers
	if C.IsAndroid {
		scanUID = uid
	}
	scan := s.scanProcesses(scanUID)
	if scan.err != nil {
		return nil, scan.err
	}
	var pids []int
	for _, pid := range scan.owners[inode] {
		exePath, err := readProcessExe(pid)
		if err != nil {
			continue
		}
		pids = append(pids, pid)
		if !slices.Contains(processPaths, exePath) {
			processPaths = append(processPaths, exePath)
		}
	}
	if len(processPaths) == 0 {
		return nil, E.New("process of uid(", uid, "), inode(", inode, ") not found")
	}
	s.updateCandidates(uid, pids, nil)
	return processPaths, nil
}

func (s *linuxSearcher) searchCandidates(inode, uid uint32) []string {
	s.candidateAccess.Lock()
	pids := slices.Clone(s.candidates[uid])
	s.candidateAccess.Unlock()
	if len(pids) == 0 {
		return nil
	}
	var (
		processPaths []string
		matched      []int
		stale        []int
		buffer       = make([]byte, syscall.PathMax)
	)
	for _, pid := range pids {
		inodes, err := readProcessSocketInodes(pid, buffer)
		if err != nil {
			stale = append(stale, pid)
			continue
		}
		if !slices.Contains(inodes, inode) {
			continue
		}
		exePath, err := readProcessExe(pid)
		if err != nil {
			stale = append(stale, pid)
			continue
		}
		matched = append(matched, pid)
		if !slices.Contains(processPaths, exePath) {
			processPaths = append(processPaths, exePath)
		}
	}
	if len(matched) > 0 || len(stale) > 0 {
		s.updateCandidates(uid, matched, stale)
	}
	return processPaths
}

func (s *linuxSearcher) updateCandidates(uid uint32, promoted []int, removed []int) {
	s.candidateAccess.Lock()
	defer s.candidateAccess.Unlock()
	candidates := slices.Clone(promoted)
	for _, pid := range s.candidates[uid] {
		if len(candidates) >= processCandidatesPerUID {
			break
		}
		if !slices.Contains(promoted, pid) && !slices.Contains(removed, pid) {
			candidates = append(candidates, pid)
		}
	}
	if len(candidates) > processCandidatesPerUID {
		candidates = candidates[:processCandidatesPerUID]
	}
	if len(candidates) == 0 {
		delete(s.candidates, uid)
	} else {
		s.candidates[uid] = candidates
	}
}

func (s *linuxSearcher) scanProcesses(scanUID uint32) *processScan {
	s.scanAccess.Lock()
	minGeneration := s.scanGeneration + 1
	for s.currentScan != nil {
		scan := s.currentScan
		s.scanAccess.Unlock()
		<-scan.done
		if scan.uid == scanUID && scan.generation >= minGeneration {
			return scan
		}
		s.scanAccess.Lock()
	}
	s.scanGeneration++
	scan := &processScan{
		uid:        scanUID,
		generation: s.scanGeneration,
		done:       make(chan struct{}),
	}
	s.currentScan = scan
	s.scanAccess.Unlock()
	scan.owners, scan.err = s.buildSocketOwners(scanUID)
	s.scanAccess.Lock()
	s.currentScan = nil
	s.scanAccess.Unlock()
	close(scan.done)
	return scan
}

func (s *linuxSearcher) buildSocketOwners(scanUID uint32) (map[uint32][]int, error) {
	names, err := readDirNames(pathProc)
	if err != nil {
		return nil, err
	}
	buffer := make([]byte, syscall.PathMax)
	owners := make(map[uint32][]int)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		var stat syscall.Stat_t
		if syscall.Stat(filepath.Join(pathProc, name), &stat) != nil {
			continue
		}
		if scanUID != processScanAllUsers && stat.Uid != scanUID {
			continue
		}
		if !s.crossUserAccess && stat.Uid != s.euid {
			continue
		}
		inodes, err := readProcessSocketInodes(pid, buffer)
		if err != nil {
			continue
		}
		for _, inode := range inodes {
			inodeOwners := owners[inode]
			if len(inodeOwners) > 0 && inodeOwners[len(inodeOwners)-1] == pid {
				continue
			}
			owners[inode] = append(inodeOwners, pid)
		}
	}
	return owners, nil
}

func readProcessSocketInodes(pid int, buffer []byte) ([]uint32, error) {
	fdPath := filepath.Join(pathProc, strconv.Itoa(pid), "fd")
	fds, err := readDirNames(fdPath)
	if err != nil {
		return nil, err
	}
	var inodes []uint32
	for _, fd := range fds {
		n, err := syscall.Readlink(filepath.Join(fdPath, fd), buffer)
		if err != nil {
			continue
		}
		inode, ok := parseSocketInode(buffer[:n])
		if ok {
			inodes = append(inodes, inode)
		}
	}
	return inodes, nil
}

func readProcessExe(pid int) (string, error) {
	exePath, err := os.Readlink(filepath.Join(pathProc, strconv.Itoa(pid), "exe"))
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(exePath, " (deleted)"), nil
}

func readDirNames(path string) ([]string, error) {
	dir, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Readdirnames(-1)
}

func parseSocketInode(link []byte) (uint32, bool) {
	const socketPrefix = "socket:["
	if len(link) <= len(socketPrefix) || string(link[:len(socketPrefix)]) != socketPrefix || link[len(link)-1] != ']' {
		return 0, false
	}
	var inode uint64
	for _, char := range link[len(socketPrefix) : len(link)-1] {
		if char < '0' || char > '9' {
			return 0, false
		}
		inode = inode*10 + uint64(char-'0')
		if inode > uint64(^uint32(0)) {
			return 0, false
		}
	}
	return uint32(inode), true
}

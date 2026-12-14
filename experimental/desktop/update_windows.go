//go:build windows

package desktop

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/sagernet/sing-box/common/badversion"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	updateInstallerDesktop = `winsta0\default`
	updateProductName      = "sing-box"
	seAssignPrimaryToken   = "SeAssignPrimaryTokenPrivilege"
	seIncreaseQuota        = "SeIncreaseQuotaPrivilege"
)

const (
	UpdateStarted int32 = iota + 1
	UpdateSignerMismatch
	UpdateNotNewer
)

const stagedUpdateName = "update.exe"

func RemoveStagedUpdate(stagingDirectory string) {
	_ = os.Remove(filepath.Join(stagingDirectory, stagedUpdateName))
}

func (p *WindowsPlatform) InstallUpdate(installerPath string, sessionID uint32, serviceSigner []byte) (int32, error) {
	return p.installUpdate(installerPath, sessionID, serviceSigner, nil)
}

func (p *WindowsPlatform) installUpdate(installerPath string, sessionID uint32, serviceSigner []byte, exited func()) (int32, error) {
	if installerPath == "" {
		return 0, status.Error(codes.InvalidArgument, "missing update installer path")
	}
	if !p.updateInProgress.CompareAndSwap(false, true) {
		return 0, status.Error(codes.Aborted, "update installation is already in progress")
	}
	started := false
	defer func() {
		if !started {
			p.updateInProgress.Store(false)
		}
	}()

	installer, err := OpenLockedExecutable(installerPath)
	if err != nil {
		return 0, E.Cause(err, "open update installer")
	}
	defer windows.CloseHandle(installer)
	installerFinalPath, err := FinalWindowsPath(installer)
	if err != nil {
		return 0, E.Cause(err, "resolve update installer")
	}
	installerIdentity, err := windowsExecutableIdentity(installerFinalPath)
	if err != nil {
		return 0, status.Error(codes.InvalidArgument, E.Cause(err, "read update installer identity").Error())
	}
	if installerIdentity.productName != updateProductName {
		return 0, status.Error(codes.InvalidArgument, "update executable is not a sing-box installer")
	}
	err = validateNSISExecutable(installerFinalPath)
	if err != nil {
		return 0, status.Error(codes.InvalidArgument, E.Cause(err, "update executable is not a sing-box installer").Error())
	}
	installerSigner, err := AuthenticodeSigner(installerFinalPath, installer)
	if err != nil {
		return 0, E.Cause(err, "authenticate update installer")
	}
	if !bytes.Equal(installerSigner, serviceSigner) {
		return UpdateSignerMismatch, nil
	}
	if !badversion.IsValid(installerIdentity.version) {
		return 0, status.Error(codes.InvalidArgument, "update installer has an invalid version")
	}
	if !badversion.IsValid(C.Version) || !badversion.Parse(installerIdentity.version).GreaterThan(badversion.Parse(C.Version)) {
		return UpdateNotNewer, nil
	}
	installerProcess, err := launchUpdateInstaller(installerFinalPath, sessionID)
	if err != nil {
		return 0, E.Cause(err, "launch update installer")
	}
	started = true
	go func() {
		defer windows.CloseHandle(installerProcess)
		_, _ = windows.WaitForSingleObject(installerProcess, windows.INFINITE)
		if exited != nil {
			exited()
		}
		p.updateInProgress.Store(false)
	}()
	return UpdateStarted, nil
}

func (p *WindowsPlatform) InstallOwnerUpdate(source string, stagingDirectory string) (int32, error) {
	p.access.Lock()
	defer p.access.Unlock()
	if p.token == 0 || p.sessionID == 0 {
		return 0, status.Error(codes.FailedPrecondition, "no active owner session")
	}
	if !filepath.IsAbs(source) || len(filepath.VolumeName(source)) != 2 || !strings.EqualFold(filepath.Ext(source), ".exe") {
		return 0, status.Error(codes.InvalidArgument, "invalid update installer path")
	}
	executablePath, err := os.Executable()
	if err != nil {
		return 0, E.Cause(err, "locate service executable")
	}
	executable, err := OpenLockedExecutable(executablePath)
	if err != nil {
		return 0, E.Cause(err, "open service executable")
	}
	defer windows.CloseHandle(executable)
	signer, err := AuthenticodeSigner(executablePath, executable)
	if err != nil {
		return 0, E.Cause(err, "authenticate service executable")
	}
	var input *os.File
	err = runImpersonated(p.token, func() error {
		var openErr error
		input, openErr = os.Open(source)
		return openErr
	})
	if input != nil {
		defer input.Close()
	}
	if err != nil {
		return 0, E.Cause(err, "open update installer")
	}
	info, err := input.Stat()
	if err != nil {
		return 0, E.Cause(err, "stat update installer")
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 1<<30 {
		return 0, status.Error(codes.InvalidArgument, "invalid update installer file")
	}
	path := filepath.Join(stagingDirectory, stagedUpdateName)
	staged, err := os.Create(path)
	if err != nil {
		return 0, E.Cause(err, "create update installer")
	}
	_, err = io.CopyN(staged, input, info.Size())
	err = E.Errors(err, staged.Close())
	if err != nil {
		os.Remove(path)
		return 0, E.Cause(err, "stage update installer")
	}
	result, err := p.installUpdate(path, p.sessionID, signer, func() {
		RemoveStagedUpdate(stagingDirectory)
	})
	if result != UpdateStarted {
		RemoveStagedUpdate(stagingDirectory)
	}
	return result, err
}

type windowsExecutableVersionIdentity struct {
	productName string
	version     string
}

type windowsVersionTranslation struct {
	language uint16
	codePage uint16
}

func windowsExecutableIdentity(path string) (windowsExecutableVersionIdentity, error) {
	var zero windows.Handle
	informationSize, err := windows.GetFileVersionInfoSize(path, &zero)
	if err != nil {
		return windowsExecutableVersionIdentity{}, err
	}
	information := make([]byte, informationSize)
	err = windows.GetFileVersionInfo(path, 0, informationSize, unsafe.Pointer(&information[0]))
	if err != nil {
		return windowsExecutableVersionIdentity{}, err
	}
	var translationsPointer *windowsVersionTranslation
	var translationsSize uint32
	err = windows.VerQueryValue(
		unsafe.Pointer(&information[0]),
		`\VarFileInfo\Translation`,
		unsafe.Pointer(&translationsPointer),
		&translationsSize,
	)
	if err != nil {
		return windowsExecutableVersionIdentity{}, E.Cause(err, "query version translations")
	}
	if translationsPointer == nil || translationsSize == 0 || translationsSize%uint32(unsafe.Sizeof(windowsVersionTranslation{})) != 0 {
		return windowsExecutableVersionIdentity{}, E.New("invalid version translations")
	}
	translations := unsafe.Slice(
		translationsPointer,
		int(translationsSize/uint32(unsafe.Sizeof(windowsVersionTranslation{}))),
	)
	for _, translation := range translations {
		productName, productErr := windowsVersionString(information, translation, "ProductName")
		if productErr != nil {
			continue
		}
		version, versionErr := windowsVersionString(information, translation, "FileVersion")
		if versionErr != nil {
			continue
		}
		return windowsExecutableVersionIdentity{
			productName: strings.TrimSpace(productName),
			version:     strings.TrimSpace(version),
		}, nil
	}
	return windowsExecutableVersionIdentity{}, E.New("missing product name or file version")
}

func windowsVersionString(information []byte, translation windowsVersionTranslation, name string) (string, error) {
	query := fmt.Sprintf(`\StringFileInfo\%04X%04X\%s`, translation.language, translation.codePage, name)
	var valuePointer *uint16
	var valueLength uint32
	err := windows.VerQueryValue(
		unsafe.Pointer(&information[0]),
		query,
		unsafe.Pointer(&valuePointer),
		&valueLength,
	)
	if err != nil {
		return "", err
	}
	if valuePointer == nil || valueLength == 0 {
		return "", E.New("empty version string")
	}
	return windows.UTF16ToString(unsafe.Slice(valuePointer, int(valueLength))), nil
}

func launchUpdateInstaller(installerPath string, sessionID uint32) (windows.Handle, error) {
	var processToken windows.Token
	err := windows.OpenProcessToken(
		windows.CurrentProcess(),
		windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY,
		&processToken,
	)
	if err != nil {
		return 0, E.Cause(err, "open daemon process token")
	}
	defer processToken.Close()
	var installerToken windows.Token
	err = windows.DuplicateTokenEx(
		processToken,
		windows.TOKEN_ALL_ACCESS,
		nil,
		windows.SecurityImpersonation,
		windows.TokenPrimary,
		&installerToken,
	)
	if err != nil {
		return 0, E.Cause(err, "duplicate daemon process token")
	}
	defer installerToken.Close()
	var installerProcess windows.Handle
	err = winio.RunWithPrivileges(
		[]string{seTcbPrivilege, seAssignPrimaryToken, seIncreaseQuota},
		func() error {
			err = windows.SetTokenInformation(
				installerToken,
				windows.TokenSessionId,
				(*byte)(unsafe.Pointer(&sessionID)),
				uint32(unsafe.Sizeof(sessionID)),
			)
			if err != nil {
				return E.Cause(err, "set update installer session")
			}
			installerProcess, err = createUpdateInstallerProcess(installerToken, installerPath)
			return err
		},
	)
	return installerProcess, err
}

func createUpdateInstallerProcess(token windows.Token, installerPath string) (windows.Handle, error) {
	applicationName, err := windows.UTF16PtrFromString(installerPath)
	if err != nil {
		return 0, err
	}
	commandLine, err := windows.UTF16FromString(windows.ComposeCommandLine([]string{
		installerPath,
		"--updated",
		"--force-run",
	}))
	if err != nil {
		return 0, err
	}
	desktop, err := windows.UTF16PtrFromString(updateInstallerDesktop)
	if err != nil {
		return 0, err
	}
	workingDirectory, err := windows.UTF16PtrFromString(filepath.Dir(installerPath))
	if err != nil {
		return 0, err
	}
	startupInformation := windows.StartupInfo{
		Cb:      uint32(unsafe.Sizeof(windows.StartupInfo{})),
		Desktop: desktop,
	}
	var processInformation windows.ProcessInformation
	err = windows.CreateProcessAsUser(
		token,
		applicationName,
		&commandLine[0],
		nil,
		nil,
		false,
		windows.CREATE_NEW_PROCESS_GROUP|windows.CREATE_UNICODE_ENVIRONMENT,
		nil,
		workingDirectory,
		&startupInformation,
		&processInformation,
	)
	if err != nil {
		return 0, err
	}
	windows.CloseHandle(processInformation.Thread)
	return processInformation.Process, nil
}

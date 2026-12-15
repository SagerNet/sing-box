//go:build windows || linux

package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/locale"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
)

type RestrictedFileManager struct {
	insecureModeEnabled func() bool
	access              sync.RWMutex
	workingDir          string
	tempDir             string
}

func RegisterSecurityPolicy(ctx context.Context, workingDir string, tempDir string, insecureModeEnabled func() bool) *RestrictedFileManager {
	policy := &RestrictedFileManager{
		insecureModeEnabled: insecureModeEnabled,
		workingDir:          workingDir,
		tempDir:             tempDir,
	}
	service.MustRegister[adapter.SecurityPolicy](ctx, policy)
	service.MustRegister[filemanager.Manager](ctx, policy)
	return policy
}

func (m *RestrictedFileManager) SetDirectories(workingDir string, tempDir string) {
	m.access.Lock()
	defer m.access.Unlock()
	m.workingDir = workingDir
	m.tempDir = tempDir
}

func (m *RestrictedFileManager) directories() (string, string) {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.workingDir, m.tempDir
}

func (m *RestrictedFileManager) CheckFeature(ctx context.Context, feature string) error {
	if m.insecureModeEnabled() {
		return nil
	}
	return E.New(fmt.Sprintf(locale.FromContext(ctx).InsecureFeatureMessage, feature, platformName))
}

func (m *RestrictedFileManager) BasePath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	workingDir, _ := m.directories()
	return filepath.Join(workingDir, name)
}

func (m *RestrictedFileManager) TempPath() string {
	_, tempDir := m.directories()
	return tempDir
}

func isRestrictedPathWithin(root string, path string) bool {
	normalizedRoot := normalizeRestrictedPath(root)
	normalizedPath := normalizeRestrictedPath(path)
	return normalizedPath == normalizedRoot || strings.HasPrefix(normalizedPath, normalizedRoot+string(filepath.Separator))
}

func (m *RestrictedFileManager) checkPath(name string) (string, string, error) {
	workingDir, tempDir := m.directories()
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(workingDir, path)
	}
	path = filepath.Clean(path)
	if m.insecureModeEnabled() {
		return path, "", nil
	}
	var root string
	switch {
	case isRestrictedPathWithin(workingDir, path):
		root = workingDir
	case isRestrictedPathWithin(tempDir, path):
		root = tempDir
	default:
		return "", "", E.New(fmt.Sprintf(locale.Current().ExternalPathFeature, path, platformName))
	}
	existingPath := path
	for {
		_, err := os.Lstat(existingPath)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", "", err
		}
		parentPath := filepath.Dir(existingPath)
		if parentPath == existingPath {
			return "", "", err
		}
		existingPath = parentPath
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}
	resolvedExistingPath, err := filepath.EvalSymlinks(existingPath)
	if err != nil {
		return "", "", err
	}
	remainingPath, err := filepath.Rel(existingPath, path)
	if err != nil {
		return "", "", err
	}
	if !isRestrictedPathWithin(resolvedRoot, filepath.Join(resolvedExistingPath, remainingPath)) {
		return "", "", E.New(fmt.Sprintf(locale.Current().ExternalPathFeature, path, platformName))
	}
	return path, root, nil
}

func (m *RestrictedFileManager) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	path, _, err := m.checkPath(name)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(path, flag, perm)
}

func (m *RestrictedFileManager) OpenRoot(name string) (*filemanager.Root, error) {
	path, restrictedRoot, err := m.checkPath(name)
	if err != nil {
		return nil, err
	}
	if restrictedRoot == "" {
		root, err := os.OpenRoot(path)
		if err != nil {
			return nil, err
		}
		return &filemanager.Root{Root: root}, nil
	}
	relativePath, err := filepath.Rel(restrictedRoot, path)
	if err != nil {
		return nil, err
	}
	parentRoot, err := os.OpenRoot(restrictedRoot)
	if err != nil {
		return nil, err
	}
	defer parentRoot.Close()
	root, err := parentRoot.OpenRoot(relativePath)
	if err != nil {
		return nil, err
	}
	return &filemanager.Root{Root: root}, nil
}

func (m *RestrictedFileManager) Create(name string) (*os.File, error) {
	path, _, err := m.checkPath(name)
	if err != nil {
		return nil, err
	}
	return os.Create(path)
}

func (m *RestrictedFileManager) CreateTemp(pattern string) (*os.File, error) {
	_, tempDir := m.directories()
	return os.CreateTemp(tempDir, pattern)
}

func (m *RestrictedFileManager) Chown(path string) error {
	return nil
}

func (m *RestrictedFileManager) Mkdir(path string, perm os.FileMode) error {
	checkedPath, _, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.Mkdir(checkedPath, perm)
}

func (m *RestrictedFileManager) MkdirAll(path string, perm os.FileMode) error {
	checkedPath, _, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.MkdirAll(checkedPath, perm)
}

func (m *RestrictedFileManager) Remove(path string) error {
	checkedPath, _, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.Remove(checkedPath)
}

func (m *RestrictedFileManager) RemoveAll(path string) error {
	checkedPath, _, err := m.checkPath(path)
	if err != nil {
		return err
	}
	return os.RemoveAll(checkedPath)
}

func (m *RestrictedFileManager) Rename(oldPath string, newPath string) error {
	checkedOldPath, _, err := m.checkPath(oldPath)
	if err != nil {
		return err
	}
	checkedNewPath, _, err := m.checkPath(newPath)
	if err != nil {
		return err
	}
	return os.Rename(checkedOldPath, checkedNewPath)
}

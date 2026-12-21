package libbox

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing/service/filemanager"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	windowsSettingsFileName       = "settings.json"
	windowsLegacySecurityFileName = "security.json"
)

func (h *windowsCommandHandler) insecureModeEnabled() bool {
	content, err := os.ReadFile(filepath.Join(h.root, windowsSettingsFileName))
	if os.IsNotExist(err) {
		content, err = os.ReadFile(filepath.Join(h.root, windowsLegacySecurityFileName))
	}
	if err != nil {
		return false
	}
	var settings struct {
		InsecureModeEnabled bool `json:"insecure_mode_enabled"`
	}
	return json.Unmarshal(content, &settings) == nil && settings.InsecureModeEnabled
}

func (h *windowsCommandHandler) GetSecuritySettings(ctx context.Context, _ *emptypb.Empty) (*rpc.SecuritySettings, error) {
	return &rpc.SecuritySettings{Available: true, InsecureModeEnabled: h.insecureModeEnabled()}, nil
}

func (h *windowsCommandHandler) SetInsecureModeEnabled(ctx context.Context, request *wrapperspb.BoolValue) (*emptypb.Empty, error) {
	if request.Value {
		return nil, status.Error(codes.PermissionDenied, "enabling insecure mode requires an elevated service command")
	}
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	enabled := h.insecureModeEnabled()
	err := filemanager.WriteFileAtomic(context.Background(), filepath.Join(h.root, windowsSettingsFileName), []byte(`{"insecure_mode_enabled":false}`), 0o600)
	if err != nil {
		return nil, err
	}
	if enabled && h.server.Instance() != nil {
		err = h.stop()
	}
	return &emptypb.Empty{}, err
}

func (h *windowsCommandHandler) GetWorkingDirectory(ctx context.Context, _ *emptypb.Empty) (*rpc.WorkingDirectoryInfo, error) {
	var size int64
	err := filepath.WalkDir(sWorkingPath, func(path string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		size += info.Size()
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	return &rpc.WorkingDirectoryInfo{Path: sWorkingPath, Size: size}, nil
}

func (h *windowsCommandHandler) DestroyWorkingDirectory(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	if h.server.Instance() != nil {
		return nil, status.Error(codes.FailedPrecondition, "stop the service before clearing the working directory")
	}
	entries, err := os.ReadDir(sWorkingPath)
	if err != nil {
		return nil, err
	}
	crashLog := "CrashReport-" + sCrashReportSource + ".log"
	for _, entry := range entries {
		if entry.Name() == crashLog {
			continue
		}
		err = os.RemoveAll(filepath.Join(sWorkingPath, entry.Name()))
		if err != nil {
			return nil, err
		}
	}
	err = os.Remove(configSnapshotPath())
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func defaultWindowsReportSettings() ReportSettings {
	return ReportSettings{OomKillerDisabled: true, OomMemoryLimit: 50 * 1024 * 1024}
}

func (h *windowsCommandHandler) loadReportSettings() error {
	h.reports = defaultWindowsReportSettings()
	content, err := os.ReadFile(filepath.Join(sBasePath, "start_options.json"))
	if err == nil {
		err = json.Unmarshal(content, &h.reports)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	applyOOMOptions(h.reports.OomKillerEnabled, h.reports.OomKillerDisabled, h.reports.OomMemoryLimit)
	return nil
}

func (h *windowsCommandHandler) GetReportSettings(ctx context.Context, _ *emptypb.Empty) (*rpc.ReportSettings, error) {
	h.access.Lock()
	defer h.access.Unlock()
	return h.reports.toProto(), nil
}

func (h *windowsCommandHandler) SetReportSettings(ctx context.Context, request *rpc.ReportSettings) (*emptypb.Empty, error) {
	h.access.Lock()
	defer h.access.Unlock()
	if h.closed {
		return nil, os.ErrClosed
	}
	settings := reportSettingsFromProto(request)
	if settings.OomMemoryLimit < 0 {
		return nil, status.Error(codes.InvalidArgument, "negative memory limit")
	}
	content, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	err = filemanager.WriteFileAtomic(context.Background(), filepath.Join(sBasePath, "start_options.json"), content, 0o600)
	if err != nil {
		return nil, err
	}
	old := h.reports
	h.reports = settings
	applyOOMOptions(settings.OomKillerEnabled, settings.OomKillerDisabled, settings.OomMemoryLimit)
	h.server.SetOOMKillerOptions(settings.OomKillerEnabled, settings.OomKillerDisabled, uint64(settings.OomMemoryLimit))
	if h.server.Instance() != nil {
		if !settings.PowerReportEnabled {
			err = h.server.powerManager.Close()
			if err != nil {
				return nil, err
			}
		}
		if old.OomKillerEnabled != settings.OomKillerEnabled || settings.OomKillerEnabled && (old.OomKillerDisabled != settings.OomKillerDisabled || old.OomMemoryLimit != settings.OomMemoryLimit) {
			err = h.reload(ctx)
		} else if settings.PowerReportEnabled {
			err = h.startPowerReport()
		}
	}
	return &emptypb.Empty{}, err
}

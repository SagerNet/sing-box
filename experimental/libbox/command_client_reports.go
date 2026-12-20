//go:build windows || (linux && !android)

package libbox

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing/common"

	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	ReportCrash int32 = iota
	ReportOOM
	ReportPower
)

type ReportEntry struct {
	Name       string
	RecordedAt int64
	IsRead     bool
	Subtype    string
}

type ReportFile struct {
	Name      string
	Content   []byte
	IsProfile bool
}

type ReportSettings struct {
	OomKillerEnabled   bool  `json:"oom_killer_enabled"`
	OomKillerDisabled  bool  `json:"oom_killer_disabled"`
	OomMemoryLimit     int64 `json:"oom_memory_limit"`
	PowerReportEnabled bool  `json:"power_report_enabled"`
}

func reportSettingsFromProto(settings *rpc.ReportSettings) ReportSettings {
	return ReportSettings{
		OomKillerEnabled:   settings.OomKillerEnabled,
		OomKillerDisabled:  settings.OomKillerDisabled,
		OomMemoryLimit:     settings.OomMemoryLimit,
		PowerReportEnabled: settings.PowerReportEnabled,
	}
}

func (s ReportSettings) toProto() *rpc.ReportSettings {
	return &rpc.ReportSettings{
		OomKillerEnabled:   s.OomKillerEnabled,
		OomKillerDisabled:  s.OomKillerDisabled,
		OomMemoryLimit:     s.OomMemoryLimit,
		PowerReportEnabled: s.PowerReportEnabled,
	}
}

func (c *CommandClient) GetReportSettings() (ReportSettings, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (ReportSettings, error) {
		response, err := client.GetReportSettings(ctx, &emptypb.Empty{})
		if err != nil {
			return ReportSettings{}, err
		}
		return reportSettingsFromProto(response), nil
	})
}

func (c *CommandClient) SetReportSettings(settings ReportSettings) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.SetReportSettings(ctx, settings.toProto())
	})
	return err
}

func (c *CommandClient) ListReports(kind int32) ([]ReportEntry, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) ([]ReportEntry, error) {
		response, err := client.ListReports(ctx, &rpc.ReportRequest{Kind: kind})
		if err != nil {
			return nil, err
		}
		return common.Map(response.Reports, func(entry *rpc.ReportEntry) ReportEntry {
			return ReportEntry{Name: entry.Name, RecordedAt: entry.RecordedAt, IsRead: entry.IsRead, Subtype: entry.Subtype}
		}), nil
	})
}

func (c *CommandClient) ReadReport(kind int32, name string) ([]ReportFile, error) {
	return callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) ([]ReportFile, error) {
		stream, err := client.ReadReport(ctx, &rpc.ReportRequest{Kind: kind, Name: name, FullContent: true})
		if err != nil {
			return nil, err
		}
		var files []ReportFile
		for {
			file, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				return files, nil
			}
			if err != nil {
				return nil, err
			}
			if last := len(files) - 1; last >= 0 && files[last].Name == file.Name {
				files[last].Content = append(files[last].Content, file.Content...)
			} else {
				files = append(files, ReportFile{Name: file.Name, Content: file.Content, IsProfile: file.IsProfile})
			}
		}
	})
}

func (c *CommandClient) MarkReportRead(kind int32, name string) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.MarkReportRead(ctx, &rpc.ReportRequest{Kind: kind, Name: name})
	})
	return err
}

func (c *CommandClient) DeleteReport(kind int32, name string) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.DeleteReport(ctx, &rpc.ReportRequest{Kind: kind, Name: name})
	})
	return err
}

func (c *CommandClient) DeleteAllReports(kind int32) error {
	_, err := callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		return client.DeleteAllReports(ctx, &rpc.ReportRequest{Kind: kind})
	})
	return err
}

func (c *CommandClient) ExportReport(kind int32, name string, withConfiguration bool, withLog bool, encrypt bool, destinationPath string) error {
	file, err := os.CreateTemp(filepath.Dir(destinationPath), ".report-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = callDesktopWithResult(c, func(ctx context.Context, client rpc.DesktopClient) (*emptypb.Empty, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stream, err := client.ExportReport(ctx, &rpc.ReportRequest{Kind: kind, Name: name, WithConfiguration: withConfiguration, WithLog: withLog, Encrypt: encrypt})
		if err != nil {
			return nil, err
		}
		for {
			chunk, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				return &emptypb.Empty{}, nil
			}
			if err != nil {
				return nil, err
			}
			_, err = file.Write(chunk.Value)
			if err != nil {
				return nil, err
			}
		}
	})
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), destinationPath)
}

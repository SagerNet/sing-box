package libbox

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type reportFormat struct {
	directory string
	timestamp string
	files     []string
}

var reportFormats = map[int32]reportFormat{
	ReportCrash: {"crash_reports", "crashedAt", []string{"metadata.json", "native.log", "go.log", "managed.log", "configuration.json"}},
	ReportOOM:   {oomkiller.ReportsDirectoryName, "recordedAt", []string{"metadata.json", "configuration.json", "go.log"}},
	ReportPower: {powerreport.ReportsDirectoryName, "startedAt", []string{"metadata.json", "configuration.json", "timeline.jsonl", "events.jsonl", "go.log"}},
}

func openReports(kind int32) (*os.Root, error) {
	format, ok := reportFormats[kind]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "invalid report kind")
	}
	working, err := os.OpenRoot(sWorkingPath)
	if err != nil {
		return nil, err
	}
	defer working.Close()
	return working.OpenRoot(format.directory)
}

func (h *windowsCommandHandler) openReport(reports *os.Root, name string) (*os.Root, error) {
	if !filepath.IsLocal(name) || name == "." || name != filepath.Base(name) || strings.TrimRight(name, ". ") != name {
		return nil, status.Error(codes.InvalidArgument, "invalid report name")
	}
	report, err := reports.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	owner, err := report.ReadFile(".owner")
	if err != nil && !os.IsNotExist(err) {
		report.Close()
		return nil, err
	}
	ownerID, _ := h.owner()
	if err == nil && string(bytes.TrimSpace(owner)) != ownerID {
		report.Close()
		return nil, os.ErrNotExist
	}
	return report, nil
}

func reportLookupError(err error) error {
	if os.IsNotExist(err) {
		return status.Error(codes.NotFound, "report not found")
	}
	return err
}

func (h *windowsCommandHandler) report(request *rpc.ReportRequest) (*os.Root, error) {
	reports, err := openReports(request.Kind)
	if err != nil {
		return nil, reportLookupError(err)
	}
	defer reports.Close()
	report, err := h.openReport(reports, request.Name)
	return report, reportLookupError(err)
}

func (h *windowsCommandHandler) forEachReport(ctx context.Context, kind int32, visit func(reports *os.Root, name string, report *os.Root) error) error {
	reports, err := openReports(kind)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer reports.Close()
	entries, err := fs.ReadDir(reports.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report, err := h.openReport(reports, entry.Name())
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		err = visit(reports, entry.Name(), report)
		report.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func reportTimestamp(report *os.Root, key string) int64 {
	content, err := report.ReadFile("metadata.json")
	if err == nil {
		var metadata map[string]json.RawMessage
		if json.Unmarshal(content, &metadata) == nil {
			var timestamp time.Time
			if json.Unmarshal(metadata[key], &timestamp) == nil && !timestamp.IsZero() {
				return timestamp.UnixMilli()
			}
		}
	}
	info, err := report.Stat(".")
	if err != nil {
		return 0
	}
	return info.ModTime().UnixMilli()
}

func (h *windowsCommandHandler) ListReports(ctx context.Context, request *rpc.ReportRequest) (*rpc.ReportList, error) {
	var result rpc.ReportList
	err := h.forEachReport(ctx, request.Kind, func(_ *os.Root, name string, report *os.Root) error {
		_, err := report.Stat(".read")
		result.Reports = append(result.Reports, &rpc.ReportEntry{Name: name, RecordedAt: reportTimestamp(report, reportFormats[request.Kind].timestamp), IsRead: err == nil})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(result.Reports, func(a, b *rpc.ReportEntry) int { return cmp.Compare(b.RecordedAt, a.RecordedAt) })
	return &result, nil
}

func (h *windowsCommandHandler) ReadReport(request *rpc.ReportRequest, stream rpc.Desktop_ReadReportServer) error {
	report, err := h.report(request)
	if err != nil {
		return err
	}
	defer report.Close()
	files := reportFormats[request.Kind].files
	for _, name := range files {
		content, err := readReportPreview(report, name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		err = stream.Send(&rpc.ReportFile{Name: name, Content: content})
		if err != nil {
			return err
		}
	}
	entries, err := fs.ReadDir(report.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || slices.Contains(files, entry.Name()) {
			continue
		}
		if request.Kind == ReportCrash && !strings.EqualFold(path.Ext(entry.Name()), ".dmp") {
			continue
		}
		err = stream.Send(&rpc.ReportFile{Name: entry.Name(), IsProfile: true})
		if err != nil {
			return err
		}
	}
	return nil
}

func readReportPreview(report *os.Root, name string) ([]byte, error) {
	const limit = 1024 * 1024
	file, err := report.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	var buffer bytes.Buffer
	if info.Size() > limit {
		_, err = file.Seek(-limit, io.SeekEnd)
		if err != nil {
			return nil, err
		}
		buffer.WriteString("…\n")
	}
	_, err = io.Copy(&buffer, io.LimitReader(file, limit))
	return buffer.Bytes(), err
}

func (h *windowsCommandHandler) MarkReportRead(ctx context.Context, request *rpc.ReportRequest) (*emptypb.Empty, error) {
	report, err := h.report(request)
	if err != nil {
		return nil, err
	}
	defer report.Close()
	return &emptypb.Empty{}, report.WriteFile(".read", nil, 0o600)
}

func (h *windowsCommandHandler) DeleteReport(ctx context.Context, request *rpc.ReportRequest) (*emptypb.Empty, error) {
	reports, err := openReports(request.Kind)
	if err != nil {
		return nil, reportLookupError(err)
	}
	defer reports.Close()
	report, err := h.openReport(reports, request.Name)
	if err != nil {
		return nil, reportLookupError(err)
	}
	report.Close()
	return &emptypb.Empty{}, reports.RemoveAll(request.Name)
}

func (h *windowsCommandHandler) DeleteAllReports(ctx context.Context, request *rpc.ReportRequest) (*emptypb.Empty, error) {
	err := h.forEachReport(ctx, request.Kind, func(reports *os.Root, name string, report *os.Root) error {
		report.Close()
		return reports.RemoveAll(name)
	})
	return &emptypb.Empty{}, err
}

type reportArchiveWriter struct {
	stream rpc.Desktop_ExportReportServer
}

func (w reportArchiveWriter) Write(data []byte) (int, error) {
	err := w.stream.Send(wrapperspb.Bytes(bytes.Clone(data)))
	if err != nil {
		return 0, err
	}
	return len(data), nil
}

func (h *windowsCommandHandler) ExportReport(request *rpc.ReportRequest, stream rpc.Desktop_ExportReportServer) error {
	report, err := h.report(request)
	if err != nil {
		return err
	}
	defer report.Close()
	output := bufio.NewWriterSize(reportArchiveWriter{stream}, 64*1024)
	err = writeZipArchive(report.FS(), request.Name, output, request.Encrypt, func(name string) bool {
		switch strings.ToLower(path.Base(name)) {
		case ".owner", ".read":
			return false
		case "configuration.json":
			return request.WithConfiguration
		case "go.log", "native.log":
			return request.WithLog
		default:
			return true
		}
	})
	if err != nil {
		return err
	}
	return output.Flush()
}

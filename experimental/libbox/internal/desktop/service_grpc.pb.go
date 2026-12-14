package desktop

import (
	context "context"

	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	wrapperspb "google.golang.org/protobuf/types/known/wrapperspb"
)

// This is a compile-time assertion to ensure that this generated file
// is compatible with the grpc package it is being compiled against.
// Requires gRPC-Go v1.64.0 or later.
const _ = grpc.SupportPackageIsVersion9

const (
	Desktop_GetDaemonInfo_FullMethodName           = "/libbox.desktop.Desktop/GetDaemonInfo"
	Desktop_ClaimService_FullMethodName            = "/libbox.desktop.Desktop/ClaimService"
	Desktop_TakeOverService_FullMethodName         = "/libbox.desktop.Desktop/TakeOverService"
	Desktop_StartOrReloadService_FullMethodName    = "/libbox.desktop.Desktop/StartOrReloadService"
	Desktop_GetWorkingDirectory_FullMethodName     = "/libbox.desktop.Desktop/GetWorkingDirectory"
	Desktop_DestroyWorkingDirectory_FullMethodName = "/libbox.desktop.Desktop/DestroyWorkingDirectory"
	Desktop_GetSecuritySettings_FullMethodName     = "/libbox.desktop.Desktop/GetSecuritySettings"
	Desktop_SetInsecureModeEnabled_FullMethodName  = "/libbox.desktop.Desktop/SetInsecureModeEnabled"
	Desktop_GetReportSettings_FullMethodName       = "/libbox.desktop.Desktop/GetReportSettings"
	Desktop_SetReportSettings_FullMethodName       = "/libbox.desktop.Desktop/SetReportSettings"
	Desktop_ListReports_FullMethodName             = "/libbox.desktop.Desktop/ListReports"
	Desktop_ReadReport_FullMethodName              = "/libbox.desktop.Desktop/ReadReport"
	Desktop_MarkReportRead_FullMethodName          = "/libbox.desktop.Desktop/MarkReportRead"
	Desktop_ExportReport_FullMethodName            = "/libbox.desktop.Desktop/ExportReport"
	Desktop_DeleteReport_FullMethodName            = "/libbox.desktop.Desktop/DeleteReport"
	Desktop_DeleteAllReports_FullMethodName        = "/libbox.desktop.Desktop/DeleteAllReports"
	Desktop_ManageUSBDevices_FullMethodName        = "/libbox.desktop.Desktop/ManageUSBDevices"
	Desktop_InstallUpdate_FullMethodName           = "/libbox.desktop.Desktop/InstallUpdate"
)

// DesktopClient is the client API for Desktop service.
//
// For semantics around ctx use and closing/ending streaming RPCs, please refer to https://pkg.go.dev/google.golang.org/grpc/?tab=doc#ClientConn.NewStream.
type DesktopClient interface {
	GetDaemonInfo(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*DaemonInfo, error)
	ClaimService(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error)
	TakeOverService(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error)
	StartOrReloadService(ctx context.Context, in *wrapperspb.StringValue, opts ...grpc.CallOption) (*emptypb.Empty, error)
	GetWorkingDirectory(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*WorkingDirectoryInfo, error)
	DestroyWorkingDirectory(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error)
	GetSecuritySettings(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*SecuritySettings, error)
	SetInsecureModeEnabled(ctx context.Context, in *wrapperspb.BoolValue, opts ...grpc.CallOption) (*emptypb.Empty, error)
	GetReportSettings(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*ReportSettings, error)
	SetReportSettings(ctx context.Context, in *ReportSettings, opts ...grpc.CallOption) (*emptypb.Empty, error)
	ListReports(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*ReportList, error)
	ReadReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ReportFile], error)
	MarkReportRead(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	ExportReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[wrapperspb.BytesValue], error)
	DeleteReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	DeleteAllReports(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	ManageUSBDevices(ctx context.Context, opts ...grpc.CallOption) (grpc.BidiStreamingClient[USBRequest, USBEvent], error)
	InstallUpdate(ctx context.Context, in *InstallUpdateRequest, opts ...grpc.CallOption) (*InstallUpdateResponse, error)
}

type desktopClient struct {
	cc grpc.ClientConnInterface
}

func NewDesktopClient(cc grpc.ClientConnInterface) DesktopClient {
	return &desktopClient{cc}
}

func (c *desktopClient) GetDaemonInfo(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*DaemonInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(DaemonInfo)
	err := c.cc.Invoke(ctx, Desktop_GetDaemonInfo_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) ClaimService(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_ClaimService_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) TakeOverService(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_TakeOverService_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) StartOrReloadService(ctx context.Context, in *wrapperspb.StringValue, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_StartOrReloadService_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) GetWorkingDirectory(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*WorkingDirectoryInfo, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(WorkingDirectoryInfo)
	err := c.cc.Invoke(ctx, Desktop_GetWorkingDirectory_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) DestroyWorkingDirectory(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_DestroyWorkingDirectory_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) GetSecuritySettings(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*SecuritySettings, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(SecuritySettings)
	err := c.cc.Invoke(ctx, Desktop_GetSecuritySettings_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) SetInsecureModeEnabled(ctx context.Context, in *wrapperspb.BoolValue, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_SetInsecureModeEnabled_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) GetReportSettings(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*ReportSettings, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ReportSettings)
	err := c.cc.Invoke(ctx, Desktop_GetReportSettings_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) SetReportSettings(ctx context.Context, in *ReportSettings, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_SetReportSettings_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) ListReports(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*ReportList, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ReportList)
	err := c.cc.Invoke(ctx, Desktop_ListReports_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) ReadReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ReportFile], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Desktop_ServiceDesc.Streams[0], Desktop_ReadReport_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ReportRequest, ReportFile]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ReadReportClient = grpc.ServerStreamingClient[ReportFile]

func (c *desktopClient) MarkReportRead(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_MarkReportRead_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) ExportReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[wrapperspb.BytesValue], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Desktop_ServiceDesc.Streams[1], Desktop_ExportReport_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ReportRequest, wrapperspb.BytesValue]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ExportReportClient = grpc.ServerStreamingClient[wrapperspb.BytesValue]

func (c *desktopClient) DeleteReport(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_DeleteReport_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) DeleteAllReports(ctx context.Context, in *ReportRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, Desktop_DeleteAllReports_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *desktopClient) ManageUSBDevices(ctx context.Context, opts ...grpc.CallOption) (grpc.BidiStreamingClient[USBRequest, USBEvent], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &Desktop_ServiceDesc.Streams[2], Desktop_ManageUSBDevices_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[USBRequest, USBEvent]{ClientStream: stream}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ManageUSBDevicesClient = grpc.BidiStreamingClient[USBRequest, USBEvent]

func (c *desktopClient) InstallUpdate(ctx context.Context, in *InstallUpdateRequest, opts ...grpc.CallOption) (*InstallUpdateResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(InstallUpdateResponse)
	err := c.cc.Invoke(ctx, Desktop_InstallUpdate_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DesktopServer is the server API for Desktop service.
// All implementations must embed UnimplementedDesktopServer
// for forward compatibility.
type DesktopServer interface {
	GetDaemonInfo(context.Context, *emptypb.Empty) (*DaemonInfo, error)
	ClaimService(context.Context, *emptypb.Empty) (*emptypb.Empty, error)
	TakeOverService(context.Context, *emptypb.Empty) (*emptypb.Empty, error)
	StartOrReloadService(context.Context, *wrapperspb.StringValue) (*emptypb.Empty, error)
	GetWorkingDirectory(context.Context, *emptypb.Empty) (*WorkingDirectoryInfo, error)
	DestroyWorkingDirectory(context.Context, *emptypb.Empty) (*emptypb.Empty, error)
	GetSecuritySettings(context.Context, *emptypb.Empty) (*SecuritySettings, error)
	SetInsecureModeEnabled(context.Context, *wrapperspb.BoolValue) (*emptypb.Empty, error)
	GetReportSettings(context.Context, *emptypb.Empty) (*ReportSettings, error)
	SetReportSettings(context.Context, *ReportSettings) (*emptypb.Empty, error)
	ListReports(context.Context, *ReportRequest) (*ReportList, error)
	ReadReport(*ReportRequest, grpc.ServerStreamingServer[ReportFile]) error
	MarkReportRead(context.Context, *ReportRequest) (*emptypb.Empty, error)
	ExportReport(*ReportRequest, grpc.ServerStreamingServer[wrapperspb.BytesValue]) error
	DeleteReport(context.Context, *ReportRequest) (*emptypb.Empty, error)
	DeleteAllReports(context.Context, *ReportRequest) (*emptypb.Empty, error)
	ManageUSBDevices(grpc.BidiStreamingServer[USBRequest, USBEvent]) error
	InstallUpdate(context.Context, *InstallUpdateRequest) (*InstallUpdateResponse, error)
	mustEmbedUnimplementedDesktopServer()
}

// UnimplementedDesktopServer must be embedded to have
// forward compatible implementations.
//
// NOTE: this should be embedded by value instead of pointer to avoid a nil
// pointer dereference when methods are called.
type UnimplementedDesktopServer struct{}

func (UnimplementedDesktopServer) GetDaemonInfo(context.Context, *emptypb.Empty) (*DaemonInfo, error) {
	return nil, status.Error(codes.Unimplemented, "method GetDaemonInfo not implemented")
}

func (UnimplementedDesktopServer) ClaimService(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method ClaimService not implemented")
}

func (UnimplementedDesktopServer) TakeOverService(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method TakeOverService not implemented")
}

func (UnimplementedDesktopServer) StartOrReloadService(context.Context, *wrapperspb.StringValue) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method StartOrReloadService not implemented")
}

func (UnimplementedDesktopServer) GetWorkingDirectory(context.Context, *emptypb.Empty) (*WorkingDirectoryInfo, error) {
	return nil, status.Error(codes.Unimplemented, "method GetWorkingDirectory not implemented")
}

func (UnimplementedDesktopServer) DestroyWorkingDirectory(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method DestroyWorkingDirectory not implemented")
}

func (UnimplementedDesktopServer) GetSecuritySettings(context.Context, *emptypb.Empty) (*SecuritySettings, error) {
	return nil, status.Error(codes.Unimplemented, "method GetSecuritySettings not implemented")
}

func (UnimplementedDesktopServer) SetInsecureModeEnabled(context.Context, *wrapperspb.BoolValue) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method SetInsecureModeEnabled not implemented")
}

func (UnimplementedDesktopServer) GetReportSettings(context.Context, *emptypb.Empty) (*ReportSettings, error) {
	return nil, status.Error(codes.Unimplemented, "method GetReportSettings not implemented")
}

func (UnimplementedDesktopServer) SetReportSettings(context.Context, *ReportSettings) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method SetReportSettings not implemented")
}

func (UnimplementedDesktopServer) ListReports(context.Context, *ReportRequest) (*ReportList, error) {
	return nil, status.Error(codes.Unimplemented, "method ListReports not implemented")
}

func (UnimplementedDesktopServer) ReadReport(*ReportRequest, grpc.ServerStreamingServer[ReportFile]) error {
	return status.Error(codes.Unimplemented, "method ReadReport not implemented")
}

func (UnimplementedDesktopServer) MarkReportRead(context.Context, *ReportRequest) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method MarkReportRead not implemented")
}

func (UnimplementedDesktopServer) ExportReport(*ReportRequest, grpc.ServerStreamingServer[wrapperspb.BytesValue]) error {
	return status.Error(codes.Unimplemented, "method ExportReport not implemented")
}

func (UnimplementedDesktopServer) DeleteReport(context.Context, *ReportRequest) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method DeleteReport not implemented")
}

func (UnimplementedDesktopServer) DeleteAllReports(context.Context, *ReportRequest) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method DeleteAllReports not implemented")
}

func (UnimplementedDesktopServer) ManageUSBDevices(grpc.BidiStreamingServer[USBRequest, USBEvent]) error {
	return status.Error(codes.Unimplemented, "method ManageUSBDevices not implemented")
}

func (UnimplementedDesktopServer) InstallUpdate(context.Context, *InstallUpdateRequest) (*InstallUpdateResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method InstallUpdate not implemented")
}
func (UnimplementedDesktopServer) mustEmbedUnimplementedDesktopServer() {}
func (UnimplementedDesktopServer) testEmbeddedByValue()                 {}

// UnsafeDesktopServer may be embedded to opt out of forward compatibility for this service.
// Use of this interface is not recommended, as added methods to DesktopServer will
// result in compilation errors.
type UnsafeDesktopServer interface {
	mustEmbedUnimplementedDesktopServer()
}

func RegisterDesktopServer(s grpc.ServiceRegistrar, srv DesktopServer) {
	// If the following call panics, it indicates UnimplementedDesktopServer was
	// embedded by pointer and is nil.  This will cause panics if an
	// unimplemented method is ever invoked, so we test this at initialization
	// time to prevent it from happening at runtime later due to I/O.
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&Desktop_ServiceDesc, srv)
}

func _Desktop_GetDaemonInfo_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).GetDaemonInfo(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_GetDaemonInfo_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).GetDaemonInfo(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_ClaimService_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).ClaimService(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_ClaimService_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).ClaimService(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_TakeOverService_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).TakeOverService(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_TakeOverService_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).TakeOverService(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_StartOrReloadService_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(wrapperspb.StringValue)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).StartOrReloadService(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_StartOrReloadService_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).StartOrReloadService(ctx, req.(*wrapperspb.StringValue))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_GetWorkingDirectory_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).GetWorkingDirectory(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_GetWorkingDirectory_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).GetWorkingDirectory(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_DestroyWorkingDirectory_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).DestroyWorkingDirectory(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_DestroyWorkingDirectory_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).DestroyWorkingDirectory(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_GetSecuritySettings_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).GetSecuritySettings(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_GetSecuritySettings_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).GetSecuritySettings(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_SetInsecureModeEnabled_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(wrapperspb.BoolValue)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).SetInsecureModeEnabled(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_SetInsecureModeEnabled_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).SetInsecureModeEnabled(ctx, req.(*wrapperspb.BoolValue))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_GetReportSettings_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(emptypb.Empty)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).GetReportSettings(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_GetReportSettings_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).GetReportSettings(ctx, req.(*emptypb.Empty))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_SetReportSettings_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ReportSettings)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).SetReportSettings(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_SetReportSettings_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).SetReportSettings(ctx, req.(*ReportSettings))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_ListReports_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ReportRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).ListReports(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_ListReports_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).ListReports(ctx, req.(*ReportRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_ReadReport_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ReportRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(DesktopServer).ReadReport(m, &grpc.GenericServerStream[ReportRequest, ReportFile]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ReadReportServer = grpc.ServerStreamingServer[ReportFile]

func _Desktop_MarkReportRead_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ReportRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).MarkReportRead(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_MarkReportRead_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).MarkReportRead(ctx, req.(*ReportRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_ExportReport_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ReportRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(DesktopServer).ExportReport(m, &grpc.GenericServerStream[ReportRequest, wrapperspb.BytesValue]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ExportReportServer = grpc.ServerStreamingServer[wrapperspb.BytesValue]

func _Desktop_DeleteReport_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ReportRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).DeleteReport(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_DeleteReport_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).DeleteReport(ctx, req.(*ReportRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_DeleteAllReports_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ReportRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).DeleteAllReports(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_DeleteAllReports_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).DeleteAllReports(ctx, req.(*ReportRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _Desktop_ManageUSBDevices_Handler(srv interface{}, stream grpc.ServerStream) error {
	return srv.(DesktopServer).ManageUSBDevices(&grpc.GenericServerStream[USBRequest, USBEvent]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type Desktop_ManageUSBDevicesServer = grpc.BidiStreamingServer[USBRequest, USBEvent]

func _Desktop_InstallUpdate_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(InstallUpdateRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(DesktopServer).InstallUpdate(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: Desktop_InstallUpdate_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(DesktopServer).InstallUpdate(ctx, req.(*InstallUpdateRequest))
	}
	return interceptor(ctx, in, info, handler)
}

// Desktop_ServiceDesc is the grpc.ServiceDesc for Desktop service.
// It's only intended for direct use with grpc.RegisterService,
// and not to be introspected or modified (even as a copy)
var Desktop_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "libbox.desktop.Desktop",
	HandlerType: (*DesktopServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "GetDaemonInfo",
			Handler:    _Desktop_GetDaemonInfo_Handler,
		},
		{
			MethodName: "ClaimService",
			Handler:    _Desktop_ClaimService_Handler,
		},
		{
			MethodName: "TakeOverService",
			Handler:    _Desktop_TakeOverService_Handler,
		},
		{
			MethodName: "StartOrReloadService",
			Handler:    _Desktop_StartOrReloadService_Handler,
		},
		{
			MethodName: "GetWorkingDirectory",
			Handler:    _Desktop_GetWorkingDirectory_Handler,
		},
		{
			MethodName: "DestroyWorkingDirectory",
			Handler:    _Desktop_DestroyWorkingDirectory_Handler,
		},
		{
			MethodName: "GetSecuritySettings",
			Handler:    _Desktop_GetSecuritySettings_Handler,
		},
		{
			MethodName: "SetInsecureModeEnabled",
			Handler:    _Desktop_SetInsecureModeEnabled_Handler,
		},
		{
			MethodName: "GetReportSettings",
			Handler:    _Desktop_GetReportSettings_Handler,
		},
		{
			MethodName: "SetReportSettings",
			Handler:    _Desktop_SetReportSettings_Handler,
		},
		{
			MethodName: "ListReports",
			Handler:    _Desktop_ListReports_Handler,
		},
		{
			MethodName: "MarkReportRead",
			Handler:    _Desktop_MarkReportRead_Handler,
		},
		{
			MethodName: "DeleteReport",
			Handler:    _Desktop_DeleteReport_Handler,
		},
		{
			MethodName: "DeleteAllReports",
			Handler:    _Desktop_DeleteAllReports_Handler,
		},
		{
			MethodName: "InstallUpdate",
			Handler:    _Desktop_InstallUpdate_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "ReadReport",
			Handler:       _Desktop_ReadReport_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "ExportReport",
			Handler:       _Desktop_ExportReport_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "ManageUSBDevices",
			Handler:       _Desktop_ManageUSBDevices_Handler,
			ServerStreams: true,
			ClientStreams: true,
		},
	},
	Metadata: "experimental/libbox/internal/desktop/service.proto",
}

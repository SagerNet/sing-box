package desktop

import (
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"

	daemon "github.com/sagernet/sing-box/daemon"

	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
	wrapperspb "google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	// Verify that this generated code is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	// Verify that runtime/protoimpl is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

type DaemonOwnership int32

const (
	DaemonOwnership_DAEMON_OWNERSHIP_UNSPECIFIED DaemonOwnership = 0
	DaemonOwnership_DAEMON_OWNERSHIP_AVAILABLE   DaemonOwnership = 1
	DaemonOwnership_DAEMON_OWNERSHIP_CALLER      DaemonOwnership = 2
	DaemonOwnership_DAEMON_OWNERSHIP_OTHER       DaemonOwnership = 3
)

// Enum value maps for DaemonOwnership.
var (
	DaemonOwnership_name = map[int32]string{
		0: "DAEMON_OWNERSHIP_UNSPECIFIED",
		1: "DAEMON_OWNERSHIP_AVAILABLE",
		2: "DAEMON_OWNERSHIP_CALLER",
		3: "DAEMON_OWNERSHIP_OTHER",
	}
	DaemonOwnership_value = map[string]int32{
		"DAEMON_OWNERSHIP_UNSPECIFIED": 0,
		"DAEMON_OWNERSHIP_AVAILABLE":   1,
		"DAEMON_OWNERSHIP_CALLER":      2,
		"DAEMON_OWNERSHIP_OTHER":       3,
	}
)

func (x DaemonOwnership) Enum() *DaemonOwnership {
	p := new(DaemonOwnership)
	*p = x
	return p
}

func (x DaemonOwnership) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (DaemonOwnership) Descriptor() protoreflect.EnumDescriptor {
	return file_experimental_libbox_internal_desktop_service_proto_enumTypes[0].Descriptor()
}

func (DaemonOwnership) Type() protoreflect.EnumType {
	return &file_experimental_libbox_internal_desktop_service_proto_enumTypes[0]
}

func (x DaemonOwnership) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use DaemonOwnership.Descriptor instead.
func (DaemonOwnership) EnumDescriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{0}
}

type InstallUpdateResult int32

const (
	InstallUpdateResult_INSTALL_UPDATE_RESULT_UNSPECIFIED     InstallUpdateResult = 0
	InstallUpdateResult_INSTALL_UPDATE_RESULT_STARTED         InstallUpdateResult = 1
	InstallUpdateResult_INSTALL_UPDATE_RESULT_SIGNER_MISMATCH InstallUpdateResult = 2
	InstallUpdateResult_INSTALL_UPDATE_RESULT_NOT_NEWER       InstallUpdateResult = 3
)

// Enum value maps for InstallUpdateResult.
var (
	InstallUpdateResult_name = map[int32]string{
		0: "INSTALL_UPDATE_RESULT_UNSPECIFIED",
		1: "INSTALL_UPDATE_RESULT_STARTED",
		2: "INSTALL_UPDATE_RESULT_SIGNER_MISMATCH",
		3: "INSTALL_UPDATE_RESULT_NOT_NEWER",
	}
	InstallUpdateResult_value = map[string]int32{
		"INSTALL_UPDATE_RESULT_UNSPECIFIED":     0,
		"INSTALL_UPDATE_RESULT_STARTED":         1,
		"INSTALL_UPDATE_RESULT_SIGNER_MISMATCH": 2,
		"INSTALL_UPDATE_RESULT_NOT_NEWER":       3,
	}
)

func (x InstallUpdateResult) Enum() *InstallUpdateResult {
	p := new(InstallUpdateResult)
	*p = x
	return p
}

func (x InstallUpdateResult) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (InstallUpdateResult) Descriptor() protoreflect.EnumDescriptor {
	return file_experimental_libbox_internal_desktop_service_proto_enumTypes[1].Descriptor()
}

func (InstallUpdateResult) Type() protoreflect.EnumType {
	return &file_experimental_libbox_internal_desktop_service_proto_enumTypes[1]
}

func (x InstallUpdateResult) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use InstallUpdateResult.Descriptor instead.
func (InstallUpdateResult) EnumDescriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{1}
}

type USBRequest_Action int32

const (
	USBRequest_LIST   USBRequest_Action = 0
	USBRequest_ATTACH USBRequest_Action = 1
	USBRequest_DETACH USBRequest_Action = 2
)

// Enum value maps for USBRequest_Action.
var (
	USBRequest_Action_name = map[int32]string{
		0: "LIST",
		1: "ATTACH",
		2: "DETACH",
	}
	USBRequest_Action_value = map[string]int32{
		"LIST":   0,
		"ATTACH": 1,
		"DETACH": 2,
	}
)

func (x USBRequest_Action) Enum() *USBRequest_Action {
	p := new(USBRequest_Action)
	*p = x
	return p
}

func (x USBRequest_Action) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (USBRequest_Action) Descriptor() protoreflect.EnumDescriptor {
	return file_experimental_libbox_internal_desktop_service_proto_enumTypes[2].Descriptor()
}

func (USBRequest_Action) Type() protoreflect.EnumType {
	return &file_experimental_libbox_internal_desktop_service_proto_enumTypes[2]
}

func (x USBRequest_Action) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use USBRequest_Action.Descriptor instead.
func (USBRequest_Action) EnumDescriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{8, 0}
}

type USBEvent_Type int32

const (
	USBEvent_REPLY    USBEvent_Type = 0
	USBEvent_CHANGED  USBEvent_Type = 1
	USBEvent_DETACHED USBEvent_Type = 2
)

// Enum value maps for USBEvent_Type.
var (
	USBEvent_Type_name = map[int32]string{
		0: "REPLY",
		1: "CHANGED",
		2: "DETACHED",
	}
	USBEvent_Type_value = map[string]int32{
		"REPLY":    0,
		"CHANGED":  1,
		"DETACHED": 2,
	}
)

func (x USBEvent_Type) Enum() *USBEvent_Type {
	p := new(USBEvent_Type)
	*p = x
	return p
}

func (x USBEvent_Type) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (USBEvent_Type) Descriptor() protoreflect.EnumDescriptor {
	return file_experimental_libbox_internal_desktop_service_proto_enumTypes[3].Descriptor()
}

func (USBEvent_Type) Type() protoreflect.EnumType {
	return &file_experimental_libbox_internal_desktop_service_proto_enumTypes[3]
}

func (x USBEvent_Type) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use USBEvent_Type.Descriptor instead.
func (USBEvent_Type) EnumDescriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{9, 0}
}

type DaemonInfo struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Ownership     DaemonOwnership        `protobuf:"varint,1,opt,name=ownership,proto3,enum=libbox.desktop.DaemonOwnership" json:"ownership,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *DaemonInfo) Reset() {
	*x = DaemonInfo{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *DaemonInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*DaemonInfo) ProtoMessage() {}

func (x *DaemonInfo) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use DaemonInfo.ProtoReflect.Descriptor instead.
func (*DaemonInfo) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{0}
}

func (x *DaemonInfo) GetOwnership() DaemonOwnership {
	if x != nil {
		return x.Ownership
	}
	return DaemonOwnership_DAEMON_OWNERSHIP_UNSPECIFIED
}

type WorkingDirectoryInfo struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Path          string                 `protobuf:"bytes,1,opt,name=path,proto3" json:"path,omitempty"`
	Size          int64                  `protobuf:"varint,2,opt,name=size,proto3" json:"size,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *WorkingDirectoryInfo) Reset() {
	*x = WorkingDirectoryInfo{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *WorkingDirectoryInfo) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*WorkingDirectoryInfo) ProtoMessage() {}

func (x *WorkingDirectoryInfo) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use WorkingDirectoryInfo.ProtoReflect.Descriptor instead.
func (*WorkingDirectoryInfo) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{1}
}

func (x *WorkingDirectoryInfo) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *WorkingDirectoryInfo) GetSize() int64 {
	if x != nil {
		return x.Size
	}
	return 0
}

type SecuritySettings struct {
	state               protoimpl.MessageState `protogen:"open.v1"`
	Available           bool                   `protobuf:"varint,1,opt,name=available,proto3" json:"available,omitempty"`
	InsecureModeEnabled bool                   `protobuf:"varint,2,opt,name=insecure_mode_enabled,json=insecureModeEnabled,proto3" json:"insecure_mode_enabled,omitempty"`
	unknownFields       protoimpl.UnknownFields
	sizeCache           protoimpl.SizeCache
}

func (x *SecuritySettings) Reset() {
	*x = SecuritySettings{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SecuritySettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SecuritySettings) ProtoMessage() {}

func (x *SecuritySettings) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SecuritySettings.ProtoReflect.Descriptor instead.
func (*SecuritySettings) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{2}
}

func (x *SecuritySettings) GetAvailable() bool {
	if x != nil {
		return x.Available
	}
	return false
}

func (x *SecuritySettings) GetInsecureModeEnabled() bool {
	if x != nil {
		return x.InsecureModeEnabled
	}
	return false
}

type ReportSettings struct {
	state              protoimpl.MessageState `protogen:"open.v1"`
	OomKillerEnabled   bool                   `protobuf:"varint,1,opt,name=oom_killer_enabled,json=oomKillerEnabled,proto3" json:"oom_killer_enabled,omitempty"`
	OomKillerDisabled  bool                   `protobuf:"varint,2,opt,name=oom_killer_disabled,json=oomKillerDisabled,proto3" json:"oom_killer_disabled,omitempty"`
	OomMemoryLimit     int64                  `protobuf:"varint,3,opt,name=oom_memory_limit,json=oomMemoryLimit,proto3" json:"oom_memory_limit,omitempty"`
	PowerReportEnabled bool                   `protobuf:"varint,4,opt,name=power_report_enabled,json=powerReportEnabled,proto3" json:"power_report_enabled,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *ReportSettings) Reset() {
	*x = ReportSettings{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportSettings) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportSettings) ProtoMessage() {}

func (x *ReportSettings) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReportSettings.ProtoReflect.Descriptor instead.
func (*ReportSettings) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{3}
}

func (x *ReportSettings) GetOomKillerEnabled() bool {
	if x != nil {
		return x.OomKillerEnabled
	}
	return false
}

func (x *ReportSettings) GetOomKillerDisabled() bool {
	if x != nil {
		return x.OomKillerDisabled
	}
	return false
}

func (x *ReportSettings) GetOomMemoryLimit() int64 {
	if x != nil {
		return x.OomMemoryLimit
	}
	return 0
}

func (x *ReportSettings) GetPowerReportEnabled() bool {
	if x != nil {
		return x.PowerReportEnabled
	}
	return false
}

type ReportRequest struct {
	state             protoimpl.MessageState `protogen:"open.v1"`
	Kind              int32                  `protobuf:"varint,1,opt,name=kind,proto3" json:"kind,omitempty"`
	Name              string                 `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	WithConfiguration bool                   `protobuf:"varint,3,opt,name=with_configuration,json=withConfiguration,proto3" json:"with_configuration,omitempty"`
	WithLog           bool                   `protobuf:"varint,4,opt,name=with_log,json=withLog,proto3" json:"with_log,omitempty"`
	Encrypt           bool                   `protobuf:"varint,5,opt,name=encrypt,proto3" json:"encrypt,omitempty"`
	FullContent       bool                   `protobuf:"varint,6,opt,name=full_content,json=fullContent,proto3" json:"full_content,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *ReportRequest) Reset() {
	*x = ReportRequest{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportRequest) ProtoMessage() {}

func (x *ReportRequest) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReportRequest.ProtoReflect.Descriptor instead.
func (*ReportRequest) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{4}
}

func (x *ReportRequest) GetKind() int32 {
	if x != nil {
		return x.Kind
	}
	return 0
}

func (x *ReportRequest) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *ReportRequest) GetWithConfiguration() bool {
	if x != nil {
		return x.WithConfiguration
	}
	return false
}

func (x *ReportRequest) GetWithLog() bool {
	if x != nil {
		return x.WithLog
	}
	return false
}

func (x *ReportRequest) GetEncrypt() bool {
	if x != nil {
		return x.Encrypt
	}
	return false
}

func (x *ReportRequest) GetFullContent() bool {
	if x != nil {
		return x.FullContent
	}
	return false
}

type ReportList struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Reports       []*ReportEntry         `protobuf:"bytes,1,rep,name=reports,proto3" json:"reports,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReportList) Reset() {
	*x = ReportList{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportList) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportList) ProtoMessage() {}

func (x *ReportList) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReportList.ProtoReflect.Descriptor instead.
func (*ReportList) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{5}
}

func (x *ReportList) GetReports() []*ReportEntry {
	if x != nil {
		return x.Reports
	}
	return nil
}

type ReportEntry struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	RecordedAt    int64                  `protobuf:"varint,2,opt,name=recorded_at,json=recordedAt,proto3" json:"recorded_at,omitempty"`
	IsRead        bool                   `protobuf:"varint,3,opt,name=is_read,json=isRead,proto3" json:"is_read,omitempty"`
	Subtype       string                 `protobuf:"bytes,4,opt,name=subtype,proto3" json:"subtype,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReportEntry) Reset() {
	*x = ReportEntry{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportEntry) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportEntry) ProtoMessage() {}

func (x *ReportEntry) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReportEntry.ProtoReflect.Descriptor instead.
func (*ReportEntry) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{6}
}

func (x *ReportEntry) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *ReportEntry) GetRecordedAt() int64 {
	if x != nil {
		return x.RecordedAt
	}
	return 0
}

func (x *ReportEntry) GetIsRead() bool {
	if x != nil {
		return x.IsRead
	}
	return false
}

func (x *ReportEntry) GetSubtype() string {
	if x != nil {
		return x.Subtype
	}
	return ""
}

type ReportFile struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Name          string                 `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	Content       []byte                 `protobuf:"bytes,2,opt,name=content,proto3" json:"content,omitempty"`
	IsProfile     bool                   `protobuf:"varint,3,opt,name=is_profile,json=isProfile,proto3" json:"is_profile,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReportFile) Reset() {
	*x = ReportFile{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReportFile) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReportFile) ProtoMessage() {}

func (x *ReportFile) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReportFile.ProtoReflect.Descriptor instead.
func (*ReportFile) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{7}
}

func (x *ReportFile) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *ReportFile) GetContent() []byte {
	if x != nil {
		return x.Content
	}
	return nil
}

func (x *ReportFile) GetIsProfile() bool {
	if x != nil {
		return x.IsProfile
	}
	return false
}

type USBRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Action        USBRequest_Action      `protobuf:"varint,1,opt,name=action,proto3,enum=libbox.desktop.USBRequest_Action" json:"action,omitempty"`
	ServerTag     string                 `protobuf:"bytes,2,opt,name=server_tag,json=serverTag,proto3" json:"server_tag,omitempty"`
	DeviceId      string                 `protobuf:"bytes,3,opt,name=device_id,json=deviceId,proto3" json:"device_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBRequest) Reset() {
	*x = USBRequest{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBRequest) ProtoMessage() {}

func (x *USBRequest) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBRequest.ProtoReflect.Descriptor instead.
func (*USBRequest) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{8}
}

func (x *USBRequest) GetAction() USBRequest_Action {
	if x != nil {
		return x.Action
	}
	return USBRequest_LIST
}

func (x *USBRequest) GetServerTag() string {
	if x != nil {
		return x.ServerTag
	}
	return ""
}

func (x *USBRequest) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

type USBEvent struct {
	state         protoimpl.MessageState    `protogen:"open.v1"`
	Type          USBEvent_Type             `protobuf:"varint,1,opt,name=type,proto3,enum=libbox.desktop.USBEvent_Type" json:"type,omitempty"`
	Devices       []*daemon.USBSharedDevice `protobuf:"bytes,2,rep,name=devices,proto3" json:"devices,omitempty"`
	ServerTag     string                    `protobuf:"bytes,3,opt,name=server_tag,json=serverTag,proto3" json:"server_tag,omitempty"`
	DeviceId      string                    `protobuf:"bytes,4,opt,name=device_id,json=deviceId,proto3" json:"device_id,omitempty"`
	Error         string                    `protobuf:"bytes,5,opt,name=error,proto3" json:"error,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *USBEvent) Reset() {
	*x = USBEvent{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *USBEvent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*USBEvent) ProtoMessage() {}

func (x *USBEvent) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use USBEvent.ProtoReflect.Descriptor instead.
func (*USBEvent) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{9}
}

func (x *USBEvent) GetType() USBEvent_Type {
	if x != nil {
		return x.Type
	}
	return USBEvent_REPLY
}

func (x *USBEvent) GetDevices() []*daemon.USBSharedDevice {
	if x != nil {
		return x.Devices
	}
	return nil
}

func (x *USBEvent) GetServerTag() string {
	if x != nil {
		return x.ServerTag
	}
	return ""
}

func (x *USBEvent) GetDeviceId() string {
	if x != nil {
		return x.DeviceId
	}
	return ""
}

func (x *USBEvent) GetError() string {
	if x != nil {
		return x.Error
	}
	return ""
}

type InstallUpdateRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	InstallerPath string                 `protobuf:"bytes,1,opt,name=installer_path,json=installerPath,proto3" json:"installer_path,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *InstallUpdateRequest) Reset() {
	*x = InstallUpdateRequest{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *InstallUpdateRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*InstallUpdateRequest) ProtoMessage() {}

func (x *InstallUpdateRequest) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use InstallUpdateRequest.ProtoReflect.Descriptor instead.
func (*InstallUpdateRequest) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{10}
}

func (x *InstallUpdateRequest) GetInstallerPath() string {
	if x != nil {
		return x.InstallerPath
	}
	return ""
}

type InstallUpdateResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Result        InstallUpdateResult    `protobuf:"varint,1,opt,name=result,proto3,enum=libbox.desktop.InstallUpdateResult" json:"result,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *InstallUpdateResponse) Reset() {
	*x = InstallUpdateResponse{}
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *InstallUpdateResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*InstallUpdateResponse) ProtoMessage() {}

func (x *InstallUpdateResponse) ProtoReflect() protoreflect.Message {
	mi := &file_experimental_libbox_internal_desktop_service_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use InstallUpdateResponse.ProtoReflect.Descriptor instead.
func (*InstallUpdateResponse) Descriptor() ([]byte, []int) {
	return file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP(), []int{11}
}

func (x *InstallUpdateResponse) GetResult() InstallUpdateResult {
	if x != nil {
		return x.Result
	}
	return InstallUpdateResult_INSTALL_UPDATE_RESULT_UNSPECIFIED
}

var File_experimental_libbox_internal_desktop_service_proto protoreflect.FileDescriptor

const file_experimental_libbox_internal_desktop_service_proto_rawDesc = "" +
	"\n" +
	"2experimental/libbox/internal/desktop/service.proto\x12\x0elibbox.desktop\x1a\x1bgoogle/protobuf/empty.proto\x1a\x1egoogle/protobuf/wrappers.proto\x1a\x1cdaemon/started_service.proto\"K\n" +
	"\n" +
	"DaemonInfo\x12=\n" +
	"\townership\x18\x01 \x01(\x0e2\x1f.libbox.desktop.DaemonOwnershipR\townership\">\n" +
	"\x14WorkingDirectoryInfo\x12\x12\n" +
	"\x04path\x18\x01 \x01(\tR\x04path\x12\x12\n" +
	"\x04size\x18\x02 \x01(\x03R\x04size\"d\n" +
	"\x10SecuritySettings\x12\x1c\n" +
	"\tavailable\x18\x01 \x01(\bR\tavailable\x122\n" +
	"\x15insecure_mode_enabled\x18\x02 \x01(\bR\x13insecureModeEnabled\"\xca\x01\n" +
	"\x0eReportSettings\x12,\n" +
	"\x12oom_killer_enabled\x18\x01 \x01(\bR\x10oomKillerEnabled\x12.\n" +
	"\x13oom_killer_disabled\x18\x02 \x01(\bR\x11oomKillerDisabled\x12(\n" +
	"\x10oom_memory_limit\x18\x03 \x01(\x03R\x0eoomMemoryLimit\x120\n" +
	"\x14power_report_enabled\x18\x04 \x01(\bR\x12powerReportEnabled\"\xbe\x01\n" +
	"\rReportRequest\x12\x12\n" +
	"\x04kind\x18\x01 \x01(\x05R\x04kind\x12\x12\n" +
	"\x04name\x18\x02 \x01(\tR\x04name\x12-\n" +
	"\x12with_configuration\x18\x03 \x01(\bR\x11withConfiguration\x12\x19\n" +
	"\bwith_log\x18\x04 \x01(\bR\awithLog\x12\x18\n" +
	"\aencrypt\x18\x05 \x01(\bR\aencrypt\x12!\n" +
	"\ffull_content\x18\x06 \x01(\bR\vfullContent\"C\n" +
	"\n" +
	"ReportList\x125\n" +
	"\areports\x18\x01 \x03(\v2\x1b.libbox.desktop.ReportEntryR\areports\"u\n" +
	"\vReportEntry\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x1f\n" +
	"\vrecorded_at\x18\x02 \x01(\x03R\n" +
	"recordedAt\x12\x17\n" +
	"\ais_read\x18\x03 \x01(\bR\x06isRead\x12\x18\n" +
	"\asubtype\x18\x04 \x01(\tR\asubtype\"Y\n" +
	"\n" +
	"ReportFile\x12\x12\n" +
	"\x04name\x18\x01 \x01(\tR\x04name\x12\x18\n" +
	"\acontent\x18\x02 \x01(\fR\acontent\x12\x1d\n" +
	"\n" +
	"is_profile\x18\x03 \x01(\bR\tisProfile\"\xaf\x01\n" +
	"\n" +
	"USBRequest\x129\n" +
	"\x06action\x18\x01 \x01(\x0e2!.libbox.desktop.USBRequest.ActionR\x06action\x12\x1d\n" +
	"\n" +
	"server_tag\x18\x02 \x01(\tR\tserverTag\x12\x1b\n" +
	"\tdevice_id\x18\x03 \x01(\tR\bdeviceId\"*\n" +
	"\x06Action\x12\b\n" +
	"\x04LIST\x10\x00\x12\n" +
	"\n" +
	"\x06ATTACH\x10\x01\x12\n" +
	"\n" +
	"\x06DETACH\x10\x02\"\xf0\x01\n" +
	"\bUSBEvent\x121\n" +
	"\x04type\x18\x01 \x01(\x0e2\x1d.libbox.desktop.USBEvent.TypeR\x04type\x121\n" +
	"\adevices\x18\x02 \x03(\v2\x17.daemon.USBSharedDeviceR\adevices\x12\x1d\n" +
	"\n" +
	"server_tag\x18\x03 \x01(\tR\tserverTag\x12\x1b\n" +
	"\tdevice_id\x18\x04 \x01(\tR\bdeviceId\x12\x14\n" +
	"\x05error\x18\x05 \x01(\tR\x05error\",\n" +
	"\x04Type\x12\t\n" +
	"\x05REPLY\x10\x00\x12\v\n" +
	"\aCHANGED\x10\x01\x12\f\n" +
	"\bDETACHED\x10\x02\"=\n" +
	"\x14InstallUpdateRequest\x12%\n" +
	"\x0einstaller_path\x18\x01 \x01(\tR\rinstallerPath\"T\n" +
	"\x15InstallUpdateResponse\x12;\n" +
	"\x06result\x18\x01 \x01(\x0e2#.libbox.desktop.InstallUpdateResultR\x06result*\x8c\x01\n" +
	"\x0fDaemonOwnership\x12 \n" +
	"\x1cDAEMON_OWNERSHIP_UNSPECIFIED\x10\x00\x12\x1e\n" +
	"\x1aDAEMON_OWNERSHIP_AVAILABLE\x10\x01\x12\x1b\n" +
	"\x17DAEMON_OWNERSHIP_CALLER\x10\x02\x12\x1a\n" +
	"\x16DAEMON_OWNERSHIP_OTHER\x10\x03*\xaf\x01\n" +
	"\x13InstallUpdateResult\x12%\n" +
	"!INSTALL_UPDATE_RESULT_UNSPECIFIED\x10\x00\x12!\n" +
	"\x1dINSTALL_UPDATE_RESULT_STARTED\x10\x01\x12)\n" +
	"%INSTALL_UPDATE_RESULT_SIGNER_MISMATCH\x10\x02\x12#\n" +
	"\x1fINSTALL_UPDATE_RESULT_NOT_NEWER\x10\x032\xe2\n" +
	"\n" +
	"\aDesktop\x12C\n" +
	"\rGetDaemonInfo\x12\x16.google.protobuf.Empty\x1a\x1a.libbox.desktop.DaemonInfo\x12>\n" +
	"\fClaimService\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\x12A\n" +
	"\x0fTakeOverService\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\x12L\n" +
	"\x14StartOrReloadService\x12\x1c.google.protobuf.StringValue\x1a\x16.google.protobuf.Empty\x12S\n" +
	"\x13GetWorkingDirectory\x12\x16.google.protobuf.Empty\x1a$.libbox.desktop.WorkingDirectoryInfo\x12I\n" +
	"\x17DestroyWorkingDirectory\x12\x16.google.protobuf.Empty\x1a\x16.google.protobuf.Empty\x12O\n" +
	"\x13GetSecuritySettings\x12\x16.google.protobuf.Empty\x1a .libbox.desktop.SecuritySettings\x12L\n" +
	"\x16SetInsecureModeEnabled\x12\x1a.google.protobuf.BoolValue\x1a\x16.google.protobuf.Empty\x12K\n" +
	"\x11GetReportSettings\x12\x16.google.protobuf.Empty\x1a\x1e.libbox.desktop.ReportSettings\x12K\n" +
	"\x11SetReportSettings\x12\x1e.libbox.desktop.ReportSettings\x1a\x16.google.protobuf.Empty\x12H\n" +
	"\vListReports\x12\x1d.libbox.desktop.ReportRequest\x1a\x1a.libbox.desktop.ReportList\x12I\n" +
	"\n" +
	"ReadReport\x12\x1d.libbox.desktop.ReportRequest\x1a\x1a.libbox.desktop.ReportFile0\x01\x12G\n" +
	"\x0eMarkReportRead\x12\x1d.libbox.desktop.ReportRequest\x1a\x16.google.protobuf.Empty\x12L\n" +
	"\fExportReport\x12\x1d.libbox.desktop.ReportRequest\x1a\x1b.google.protobuf.BytesValue0\x01\x12E\n" +
	"\fDeleteReport\x12\x1d.libbox.desktop.ReportRequest\x1a\x16.google.protobuf.Empty\x12I\n" +
	"\x10DeleteAllReports\x12\x1d.libbox.desktop.ReportRequest\x1a\x16.google.protobuf.Empty\x12L\n" +
	"\x10ManageUSBDevices\x12\x1a.libbox.desktop.USBRequest\x1a\x18.libbox.desktop.USBEvent(\x010\x01\x12\\\n" +
	"\rInstallUpdate\x12$.libbox.desktop.InstallUpdateRequest\x1a%.libbox.desktop.InstallUpdateResponseBCZAgithub.com/sagernet/sing-box/experimental/libbox/internal/desktopb\x06proto3"

var (
	file_experimental_libbox_internal_desktop_service_proto_rawDescOnce sync.Once
	file_experimental_libbox_internal_desktop_service_proto_rawDescData []byte
)

func file_experimental_libbox_internal_desktop_service_proto_rawDescGZIP() []byte {
	file_experimental_libbox_internal_desktop_service_proto_rawDescOnce.Do(func() {
		file_experimental_libbox_internal_desktop_service_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_experimental_libbox_internal_desktop_service_proto_rawDesc), len(file_experimental_libbox_internal_desktop_service_proto_rawDesc)))
	})
	return file_experimental_libbox_internal_desktop_service_proto_rawDescData
}

var (
	file_experimental_libbox_internal_desktop_service_proto_enumTypes = make([]protoimpl.EnumInfo, 4)
	file_experimental_libbox_internal_desktop_service_proto_msgTypes  = make([]protoimpl.MessageInfo, 12)
	file_experimental_libbox_internal_desktop_service_proto_goTypes   = []any{
		DaemonOwnership(0),             // 0: libbox.desktop.DaemonOwnership
		InstallUpdateResult(0),         // 1: libbox.desktop.InstallUpdateResult
		USBRequest_Action(0),           // 2: libbox.desktop.USBRequest.Action
		USBEvent_Type(0),               // 3: libbox.desktop.USBEvent.Type
		(*DaemonInfo)(nil),             // 4: libbox.desktop.DaemonInfo
		(*WorkingDirectoryInfo)(nil),   // 5: libbox.desktop.WorkingDirectoryInfo
		(*SecuritySettings)(nil),       // 6: libbox.desktop.SecuritySettings
		(*ReportSettings)(nil),         // 7: libbox.desktop.ReportSettings
		(*ReportRequest)(nil),          // 8: libbox.desktop.ReportRequest
		(*ReportList)(nil),             // 9: libbox.desktop.ReportList
		(*ReportEntry)(nil),            // 10: libbox.desktop.ReportEntry
		(*ReportFile)(nil),             // 11: libbox.desktop.ReportFile
		(*USBRequest)(nil),             // 12: libbox.desktop.USBRequest
		(*USBEvent)(nil),               // 13: libbox.desktop.USBEvent
		(*InstallUpdateRequest)(nil),   // 14: libbox.desktop.InstallUpdateRequest
		(*InstallUpdateResponse)(nil),  // 15: libbox.desktop.InstallUpdateResponse
		(*daemon.USBSharedDevice)(nil), // 16: daemon.USBSharedDevice
		(*emptypb.Empty)(nil),          // 17: google.protobuf.Empty
		(*wrapperspb.StringValue)(nil), // 18: google.protobuf.StringValue
		(*wrapperspb.BoolValue)(nil),   // 19: google.protobuf.BoolValue
		(*wrapperspb.BytesValue)(nil),  // 20: google.protobuf.BytesValue
	}
)

var file_experimental_libbox_internal_desktop_service_proto_depIdxs = []int32{
	0,  // 0: libbox.desktop.DaemonInfo.ownership:type_name -> libbox.desktop.DaemonOwnership
	10, // 1: libbox.desktop.ReportList.reports:type_name -> libbox.desktop.ReportEntry
	2,  // 2: libbox.desktop.USBRequest.action:type_name -> libbox.desktop.USBRequest.Action
	3,  // 3: libbox.desktop.USBEvent.type:type_name -> libbox.desktop.USBEvent.Type
	16, // 4: libbox.desktop.USBEvent.devices:type_name -> daemon.USBSharedDevice
	1,  // 5: libbox.desktop.InstallUpdateResponse.result:type_name -> libbox.desktop.InstallUpdateResult
	17, // 6: libbox.desktop.Desktop.GetDaemonInfo:input_type -> google.protobuf.Empty
	17, // 7: libbox.desktop.Desktop.ClaimService:input_type -> google.protobuf.Empty
	17, // 8: libbox.desktop.Desktop.TakeOverService:input_type -> google.protobuf.Empty
	18, // 9: libbox.desktop.Desktop.StartOrReloadService:input_type -> google.protobuf.StringValue
	17, // 10: libbox.desktop.Desktop.GetWorkingDirectory:input_type -> google.protobuf.Empty
	17, // 11: libbox.desktop.Desktop.DestroyWorkingDirectory:input_type -> google.protobuf.Empty
	17, // 12: libbox.desktop.Desktop.GetSecuritySettings:input_type -> google.protobuf.Empty
	19, // 13: libbox.desktop.Desktop.SetInsecureModeEnabled:input_type -> google.protobuf.BoolValue
	17, // 14: libbox.desktop.Desktop.GetReportSettings:input_type -> google.protobuf.Empty
	7,  // 15: libbox.desktop.Desktop.SetReportSettings:input_type -> libbox.desktop.ReportSettings
	8,  // 16: libbox.desktop.Desktop.ListReports:input_type -> libbox.desktop.ReportRequest
	8,  // 17: libbox.desktop.Desktop.ReadReport:input_type -> libbox.desktop.ReportRequest
	8,  // 18: libbox.desktop.Desktop.MarkReportRead:input_type -> libbox.desktop.ReportRequest
	8,  // 19: libbox.desktop.Desktop.ExportReport:input_type -> libbox.desktop.ReportRequest
	8,  // 20: libbox.desktop.Desktop.DeleteReport:input_type -> libbox.desktop.ReportRequest
	8,  // 21: libbox.desktop.Desktop.DeleteAllReports:input_type -> libbox.desktop.ReportRequest
	12, // 22: libbox.desktop.Desktop.ManageUSBDevices:input_type -> libbox.desktop.USBRequest
	14, // 23: libbox.desktop.Desktop.InstallUpdate:input_type -> libbox.desktop.InstallUpdateRequest
	4,  // 24: libbox.desktop.Desktop.GetDaemonInfo:output_type -> libbox.desktop.DaemonInfo
	17, // 25: libbox.desktop.Desktop.ClaimService:output_type -> google.protobuf.Empty
	17, // 26: libbox.desktop.Desktop.TakeOverService:output_type -> google.protobuf.Empty
	17, // 27: libbox.desktop.Desktop.StartOrReloadService:output_type -> google.protobuf.Empty
	5,  // 28: libbox.desktop.Desktop.GetWorkingDirectory:output_type -> libbox.desktop.WorkingDirectoryInfo
	17, // 29: libbox.desktop.Desktop.DestroyWorkingDirectory:output_type -> google.protobuf.Empty
	6,  // 30: libbox.desktop.Desktop.GetSecuritySettings:output_type -> libbox.desktop.SecuritySettings
	17, // 31: libbox.desktop.Desktop.SetInsecureModeEnabled:output_type -> google.protobuf.Empty
	7,  // 32: libbox.desktop.Desktop.GetReportSettings:output_type -> libbox.desktop.ReportSettings
	17, // 33: libbox.desktop.Desktop.SetReportSettings:output_type -> google.protobuf.Empty
	9,  // 34: libbox.desktop.Desktop.ListReports:output_type -> libbox.desktop.ReportList
	11, // 35: libbox.desktop.Desktop.ReadReport:output_type -> libbox.desktop.ReportFile
	17, // 36: libbox.desktop.Desktop.MarkReportRead:output_type -> google.protobuf.Empty
	20, // 37: libbox.desktop.Desktop.ExportReport:output_type -> google.protobuf.BytesValue
	17, // 38: libbox.desktop.Desktop.DeleteReport:output_type -> google.protobuf.Empty
	17, // 39: libbox.desktop.Desktop.DeleteAllReports:output_type -> google.protobuf.Empty
	13, // 40: libbox.desktop.Desktop.ManageUSBDevices:output_type -> libbox.desktop.USBEvent
	15, // 41: libbox.desktop.Desktop.InstallUpdate:output_type -> libbox.desktop.InstallUpdateResponse
	24, // [24:42] is the sub-list for method output_type
	6,  // [6:24] is the sub-list for method input_type
	6,  // [6:6] is the sub-list for extension type_name
	6,  // [6:6] is the sub-list for extension extendee
	0,  // [0:6] is the sub-list for field type_name
}

func init() { file_experimental_libbox_internal_desktop_service_proto_init() }
func file_experimental_libbox_internal_desktop_service_proto_init() {
	if File_experimental_libbox_internal_desktop_service_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_experimental_libbox_internal_desktop_service_proto_rawDesc), len(file_experimental_libbox_internal_desktop_service_proto_rawDesc)),
			NumEnums:      4,
			NumMessages:   12,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_experimental_libbox_internal_desktop_service_proto_goTypes,
		DependencyIndexes: file_experimental_libbox_internal_desktop_service_proto_depIdxs,
		EnumInfos:         file_experimental_libbox_internal_desktop_service_proto_enumTypes,
		MessageInfos:      file_experimental_libbox_internal_desktop_service_proto_msgTypes,
	}.Build()
	File_experimental_libbox_internal_desktop_service_proto = out.File
	file_experimental_libbox_internal_desktop_service_proto_goTypes = nil
	file_experimental_libbox_internal_desktop_service_proto_depIdxs = nil
}

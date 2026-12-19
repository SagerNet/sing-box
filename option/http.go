package option

import (
	"context"
	"reflect"
	"slices"

	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common/byteformats"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"
)

type ReceiveWindowOptions struct {
	StreamReceiveWindow     *byteformats.MemoryBytes `json:"stream_receive_window,omitempty"`
	ConnectionReceiveWindow *byteformats.MemoryBytes `json:"connection_receive_window,omitempty"`
}

type HTTP2Options struct {
	IdleTimeout     badoption.Duration `json:"idle_timeout,omitempty"`
	KeepAlivePeriod badoption.Duration `json:"keep_alive_period,omitempty"`
	ReceiveWindowOptions
	MaxConcurrentStreams int `json:"max_concurrent_streams,omitempty"`
}

type QUICOptions struct {
	HTTP2Options
	InitialPacketSize       int  `json:"initial_packet_size,omitempty"`
	DisablePathMTUDiscovery bool `json:"disable_path_mtu_discovery,omitempty"`
}

type HTTPClientTransportOptions struct {
	ConnectionRotationInterval badoption.Duration `json:"connection_rotation_interval,omitempty"`
	HTTP2Options               HTTP2Options       `json:"-"`
	HTTP3Options               QUICOptions        `json:"-"`
}

type _HTTPClientOptions struct {
	Tag                    string               `json:"tag,omitempty"`
	Engine                 string               `json:"engine,omitempty" enum:"go,apple"`
	Version                int                  `json:"version,omitempty" enum:"0,1,2,3"`
	DisableVersionFallback bool                 `json:"disable_version_fallback,omitempty"`
	Headers                badoption.HTTPHeader `json:"headers,omitempty"`
	HTTPClientTransportOptions
	DefaultOutbound         bool `json:"-"`
	DisableEmptyDirectCheck bool `json:"-"`
	ResolveOnDetour         bool `json:"-"`
	DirectResolver          bool `json:"-"`
	OutboundTLSOptionsContainer
	DialerOptions
}

type (
	HTTPClient        _HTTPClientOptions
	HTTPClientOptions _HTTPClientOptions
)

func (h HTTPClient) Options() HTTPClientOptions {
	options := HTTPClientOptions(h)
	options.Tag = ""
	return options
}

func (o HTTPClientOptions) IsEmpty() bool {
	if o.Tag != "" {
		return false
	}
	o.DefaultOutbound = false
	o.ResolveOnDetour = false
	o.DirectResolver = false
	return reflect.ValueOf(_HTTPClientOptions(o)).IsZero()
}

func (o HTTPClientOptions) MarshalJSON() ([]byte, error) {
	if o.Tag != "" {
		return json.Marshal(o.Tag)
	}
	return badjson.MarshallObjects(_HTTPClientOptions(o), o.versionOptions(o.Version))
}

func (o *HTTPClientOptions) UnmarshalJSONContext(ctx context.Context, content []byte) error {
	if len(content) > 0 && content[0] == '"' {
		*o = HTTPClientOptions{}
		return json.Unmarshal(content, &o.Tag)
	}
	var options _HTTPClientOptions
	err := json.UnmarshalContext(ctx, content, &options)
	if err != nil {
		return err
	}
	err = options.unmarshalVersionOptions(ctx, content, &options, options.Version)
	if err != nil {
		return err
	}
	options.Tag = ""
	*o = HTTPClientOptions(options)
	return nil
}

func (h HTTPClient) MarshalJSON() ([]byte, error) {
	return badjson.MarshallObjects(_HTTPClientOptions(h), h.versionOptions(h.Version))
}

func (h *HTTPClient) UnmarshalJSONContext(ctx context.Context, content []byte) error {
	err := json.UnmarshalContext(ctx, content, (*_HTTPClientOptions)(h))
	if err != nil {
		return err
	}
	return h.unmarshalVersionOptions(ctx, content, (*_HTTPClientOptions)(h), h.Version)
}

func (o *HTTPClientTransportOptions) unmarshalVersionOptions(ctx context.Context, content []byte, baseStruct any, version int) error {
	switch version {
	case 1:
		if o.ConnectionRotationInterval != 0 {
			return E.New("connection_rotation_interval requires HTTP/2 or HTTP/3")
		}
		return json.UnmarshalContextDisallowUnknownFields(ctx, content, baseStruct)
	case 0, 2:
		return badjson.UnmarshallExcludedContext(ctx, content, baseStruct, &o.HTTP2Options)
	case 3:
		return badjson.UnmarshallExcludedContext(ctx, content, baseStruct, &o.HTTP3Options)
	default:
		return E.New("unknown HTTP version: ", version)
	}
}

func unmarshalHTTPVersionsOptions(ctx context.Context, content []byte, baseStruct any, versions []int, http2Options *HTTP2Options, http3Options *QUICOptions) error {
	for _, version := range versions {
		if version < 1 || version > 3 {
			return E.New("unknown HTTP version: ", version)
		}
	}
	switch {
	case slices.Contains(versions, 3):
		err := badjson.UnmarshallExcludedContext(ctx, content, baseStruct, http3Options)
		if err != nil {
			return err
		}
		*http2Options = http3Options.HTTP2Options
		return nil
	case slices.Contains(versions, 2):
		return badjson.UnmarshallExcludedContext(ctx, content, baseStruct, http2Options)
	default:
		return json.UnmarshalContextDisallowUnknownFields(ctx, content, baseStruct)
	}
}

func httpVersionsVariant(versions []int, http2Options HTTP2Options, http3Options QUICOptions) any {
	switch {
	case slices.Contains(versions, 3):
		return http3Options
	case slices.Contains(versions, 2):
		return http2Options
	default:
		return nil
	}
}

func (o HTTPClientTransportOptions) versionOptions(version int) any {
	switch version {
	case 0, 2:
		return o.HTTP2Options
	case 3:
		return o.HTTP3Options
	default:
		return nil
	}
}

func describeHTTPClientObject(builder schema.Builder) (*schema.Node, error) {
	node := schema.StrictObject()
	err := builder.FlattenStruct(node, reflect.TypeFor[HTTPClient]())
	if err != nil {
		return nil, err
	}
	err = builder.FlattenStruct(node, reflect.TypeFor[QUICOptions]())
	if err != nil {
		return nil, err
	}
	return node, nil
}

func (h HTTPClient) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("HTTPClient", func() (*schema.Node, error) {
		return describeHTTPClientObject(builder)
	})
}

func (o HTTPClientOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("HTTPClientReference", func() (*schema.Node, error) {
		clientObject, err := describeHTTPClientObject(builder)
		if err != nil {
			return nil, err
		}
		clientObject.Properties.Remove("tag")
		return schema.AnyOf(schema.TagReferenceNode("http_client"), clientObject), nil
	})
}

package option

import (
	"context"
	"crypto/tls"
	"reflect"
	"slices"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
)

type InboundTLSOptions struct {
	Enabled                          bool                            `json:"enabled,omitempty"`
	ServerName                       string                          `json:"server_name,omitempty"`
	Insecure                         bool                            `json:"insecure,omitempty"`
	ALPN                             badoption.Listable[string]      `json:"alpn,omitempty" examples:"http/1.1,h2,h3"`
	MinVersion                       string                          `json:"min_version,omitempty" enum:"1.0,1.1,1.2,1.3"`
	MaxVersion                       string                          `json:"max_version,omitempty" enum:"1.0,1.1,1.2,1.3"`
	CipherSuites                     LegacyListable[string]          `json:"cipher_suites,omitempty"`
	CurvePreferences                 LegacyListable[CurvePreference] `json:"curve_preferences,omitempty"`
	Certificate                      badoption.Listable[string]      `json:"certificate,omitempty"`
	CertificatePath                  string                          `json:"certificate_path,omitempty"`
	ClientAuthentication             ClientAuthType                  `json:"client_authentication,omitempty"`
	ClientCertificate                badoption.Listable[string]      `json:"client_certificate,omitempty"`
	ClientCertificatePath            badoption.Listable[string]      `json:"client_certificate_path,omitempty"`
	ClientCertificateSHA256          badoption.Listable[[]byte]      `json:"client_certificate_sha256,omitempty"`
	ClientCertificatePublicKeySHA256 badoption.Listable[[]byte]      `json:"client_certificate_public_key_sha256,omitempty"`
	Key                              badoption.Listable[string]      `json:"key,omitempty"`
	KeyPath                          string                          `json:"key_path,omitempty"`
	KernelTx                         bool                            `json:"kernel_tx,omitempty"`
	KernelRx                         bool                            `json:"kernel_rx,omitempty"`
	HandshakeTimeout                 badoption.Duration              `json:"handshake_timeout,omitempty"`
	CertificateProvider              *CertificateProviderOptions     `json:"certificate_provider,omitempty"`

	// Deprecated: use certificate_provider
	ACME *InboundACMEOptions `json:"acme,omitempty" schema:"omit"`

	ECH     *InboundECHOptions     `json:"ech,omitempty"`
	Reality *InboundRealityOptions `json:"reality,omitempty"`
}

type ClientAuthType tls.ClientAuthType

func (t ClientAuthType) MarshalJSON() ([]byte, error) {
	var stringValue string
	switch t {
	case ClientAuthType(tls.NoClientCert):
		stringValue = "no"
	case ClientAuthType(tls.RequestClientCert):
		stringValue = "request"
	case ClientAuthType(tls.RequireAnyClientCert):
		stringValue = "require-any"
	case ClientAuthType(tls.VerifyClientCertIfGiven):
		stringValue = "verify-if-given"
	case ClientAuthType(tls.RequireAndVerifyClientCert):
		stringValue = "require-and-verify"
	default:
		return nil, E.New("unknown client authentication type: ", int(t))
	}
	return json.Marshal(stringValue)
}

func (t *ClientAuthType) UnmarshalJSON(data []byte) error {
	var stringValue string
	err := json.Unmarshal(data, &stringValue)
	if err != nil {
		return err
	}
	switch stringValue {
	case "no":
		*t = ClientAuthType(tls.NoClientCert)
	case "request":
		*t = ClientAuthType(tls.RequestClientCert)
	case "require-any":
		*t = ClientAuthType(tls.RequireAnyClientCert)
	case "verify-if-given":
		*t = ClientAuthType(tls.VerifyClientCertIfGiven)
	case "require-and-verify":
		*t = ClientAuthType(tls.RequireAndVerifyClientCert)
	default:
		return E.New("unknown client authentication type: ", stringValue)
	}
	return nil
}

func (t ClientAuthType) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return schema.StringEnum("no", "request", "require-any", "verify-if-given", "require-and-verify"), nil
}

type InboundTLSOptionsContainer struct {
	TLS *InboundTLSOptions `json:"tls,omitempty"`
}

type InboundTLSOptionsWrapper interface {
	TakeInboundTLSOptions() *InboundTLSOptions
	ReplaceInboundTLSOptions(options *InboundTLSOptions)
}

func (o *InboundTLSOptionsContainer) TakeInboundTLSOptions() *InboundTLSOptions {
	return o.TLS
}

func (o *InboundTLSOptionsContainer) ReplaceInboundTLSOptions(options *InboundTLSOptions) {
	o.TLS = options
}

type _OutboundTLSOptions struct {
	Enabled                    bool                            `json:"enabled,omitempty"`
	Engine                     string                          `json:"engine,omitempty" enum:"go,apple,windows"`
	DisableSNI                 bool                            `json:"disable_sni,omitempty"`
	ServerName                 string                          `json:"server_name,omitempty"`
	Insecure                   bool                            `json:"insecure,omitempty"`
	ALPN                       badoption.Listable[string]      `json:"alpn,omitempty" examples:"http/1.1,h2,h3"`
	MinVersion                 string                          `json:"min_version,omitempty" enum:"1.0,1.1,1.2,1.3"`
	MaxVersion                 string                          `json:"max_version,omitempty" enum:"1.0,1.1,1.2,1.3"`
	CipherSuites               LegacyListable[string]          `json:"cipher_suites,omitempty"`
	CurvePreferences           LegacyListable[CurvePreference] `json:"curve_preferences,omitempty"`
	Certificate                badoption.Listable[string]      `json:"certificate,omitempty"`
	CertificatePath            string                          `json:"certificate_path,omitempty"`
	CertificateSHA256          badoption.Listable[[]byte]      `json:"certificate_sha256,omitempty"`
	CertificatePublicKeySHA256 badoption.Listable[[]byte]      `json:"certificate_public_key_sha256,omitempty"`
	ClientCertificate          badoption.Listable[string]      `json:"client_certificate,omitempty"`
	ClientCertificatePath      string                          `json:"client_certificate_path,omitempty"`
	ClientKey                  badoption.Listable[string]      `json:"client_key,omitempty"`
	ClientKeyPath              string                          `json:"client_key_path,omitempty"`
	Fragment                   TLSFragment                     `json:"fragment,omitempty"`
	FragmentFallbackDelay      badoption.Duration              `json:"fragment_fallback_delay,omitempty"`
	Spoof                      string                          `json:"spoof,omitempty"`
	SpoofMethod                string                          `json:"spoof_method,omitempty" enum:"wrong-sequence,wrong-checksum,wrong-ack,wrong-md5,wrong-timestamp"`
	KernelTx                   bool                            `json:"kernel_tx,omitempty"`
	KernelRx                   bool                            `json:"kernel_rx,omitempty"`
	HandshakeTimeout           badoption.Duration              `json:"handshake_timeout,omitempty"`
	ECH                        *OutboundECHOptions             `json:"ech,omitempty"`
	UTLS                       *OutboundUTLSOptions            `json:"utls,omitempty"`
	Reality                    *OutboundRealityOptions         `json:"reality,omitempty"`
}

type OutboundTLSOptions _OutboundTLSOptions

func (o *OutboundTLSOptions) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	options := struct {
		*_OutboundTLSOptions
		RecordFragment bool `json:"record_fragment,omitempty"`
	}{_OutboundTLSOptions: (*_OutboundTLSOptions)(o)}
	err := json.UnmarshalContextDisallowUnknownFields(ctx, data, &options)
	if err != nil {
		return err
	}
	return o.Fragment.mergeRecordFragment(ctx, options.RecordFragment, "")
}

func (o OutboundTLSOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("OutboundTLSOptions", func() (*schema.Node, error) {
		node := schema.StrictObject()
		err := builder.FlattenStruct(node, reflect.TypeFor[OutboundTLSOptions]())
		if err != nil {
			return nil, err
		}
		return node, nil
	})
}

type TLSFragment string

var tlsFragmentMethods = []string{"", C.TLSFragmentSegment, C.TLSFragmentDisorder, C.TLSFragmentRecord}

func (f *TLSFragment) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	var enabled bool
	err := json.Unmarshal(data, &enabled)
	if err == nil {
		if enabled {
			deprecated.Report(ctx, deprecated.OptionLegacyTLSFragment)
			*f = C.TLSFragmentSegment
		}
		return nil
	}
	var method string
	err = json.Unmarshal(data, &method)
	if err != nil {
		return err
	}
	if !slices.Contains(tlsFragmentMethods, method) {
		return E.New("unknown TLS fragment method: ", method)
	}
	*f = TLSFragment(method)
	return nil
}

func (f *TLSFragment) mergeRecordFragment(ctx context.Context, enabled bool, prefix string) error {
	if !enabled {
		return nil
	}
	deprecated.Report(ctx, deprecated.OptionLegacyTLSFragment)
	if *f != "" {
		return E.New("`", prefix, "fragment` and `", prefix, "record_fragment` are mutually exclusive")
	}
	*f = C.TLSFragmentRecord
	return nil
}

func (f TLSFragment) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return schema.StringEnum(tlsFragmentMethods...), nil
}

type OutboundTLSOptionsContainer struct {
	TLS *OutboundTLSOptions `json:"tls,omitempty"`
}

type OutboundTLSOptionsWrapper interface {
	TakeOutboundTLSOptions() *OutboundTLSOptions
	ReplaceOutboundTLSOptions(options *OutboundTLSOptions)
}

func (o *OutboundTLSOptionsContainer) TakeOutboundTLSOptions() *OutboundTLSOptions {
	return o.TLS
}

func (o *OutboundTLSOptionsContainer) ReplaceOutboundTLSOptions(options *OutboundTLSOptions) {
	o.TLS = options
}

type CurvePreference tls.CurveID

const (
	CurveP256      = 23
	CurveP384      = 24
	CurveP521      = 25
	X25519         = 29
	X25519MLKEM768 = 4588
)

func (c CurvePreference) MarshalJSON() ([]byte, error) {
	var stringValue string
	switch c {
	case CurvePreference(CurveP256):
		stringValue = "P256"
	case CurvePreference(CurveP384):
		stringValue = "P384"
	case CurvePreference(CurveP521):
		stringValue = "P521"
	case CurvePreference(X25519):
		stringValue = "X25519"
	case CurvePreference(X25519MLKEM768):
		stringValue = "X25519MLKEM768"
	default:
		return nil, E.New("unknown curve id: ", int(c))
	}
	return json.Marshal(stringValue)
}

func (c *CurvePreference) UnmarshalJSON(data []byte) error {
	var stringValue string
	err := json.Unmarshal(data, &stringValue)
	if err != nil {
		return err
	}
	switch strings.ToUpper(stringValue) {
	case "P256":
		*c = CurvePreference(CurveP256)
	case "P384":
		*c = CurvePreference(CurveP384)
	case "P521":
		*c = CurvePreference(CurveP521)
	case "X25519":
		*c = CurvePreference(X25519)
	case "X25519MLKEM768":
		*c = CurvePreference(X25519MLKEM768)
	default:
		return E.New("unknown curve name: ", stringValue)
	}
	return nil
}

func (c CurvePreference) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return schema.StringEnum("P256", "P384", "P521", "X25519", "X25519MLKEM768"), nil
}

type InboundRealityOptions struct {
	Enabled           bool                           `json:"enabled,omitempty"`
	Handshake         InboundRealityHandshakeOptions `json:"handshake,omitempty"`
	PrivateKey        string                         `json:"private_key,omitempty"`
	ShortID           badoption.Listable[string]     `json:"short_id,omitempty"`
	MaxTimeDifference badoption.Duration             `json:"max_time_difference,omitempty"`
}

type InboundRealityHandshakeOptions struct {
	ServerOptions
	DialerOptions
}

type InboundECHOptions struct {
	Enabled bool                       `json:"enabled,omitempty"`
	Key     badoption.Listable[string] `json:"key,omitempty"`
	KeyPath string                     `json:"key_path,omitempty"`

	// Deprecated: not supported by stdlib
	PQSignatureSchemesEnabled bool `json:"pq_signature_schemes_enabled,omitempty" schema:"omit"`
	// Deprecated: added by fault
	DynamicRecordSizingDisabled bool `json:"dynamic_record_sizing_disabled,omitempty" schema:"omit"`
}

type OutboundECHOptions struct {
	Enabled         bool                       `json:"enabled,omitempty"`
	Config          badoption.Listable[string] `json:"config,omitempty"`
	ConfigPath      string                     `json:"config_path,omitempty"`
	QueryServerName string                     `json:"query_server_name,omitempty"`

	// Deprecated: not supported by stdlib
	PQSignatureSchemesEnabled bool `json:"pq_signature_schemes_enabled,omitempty" schema:"omit"`
	// Deprecated: added by fault
	DynamicRecordSizingDisabled bool `json:"dynamic_record_sizing_disabled,omitempty" schema:"omit"`
}

type OutboundUTLSOptions struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty" enum:"chrome_psk,chrome_psk_shuffle,chrome_padding_psk_shuffle,chrome_pq,chrome_pq_psk,chrome,firefox,edge,safari,360,qq,ios,android,random,randomized"`
}

type OutboundRealityOptions struct {
	Enabled   bool   `json:"enabled,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
	ShortID   string `json:"short_id,omitempty"`
}

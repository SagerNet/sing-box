package tls

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"github.com/sagernet/sing-box/common/badtls"
	"github.com/sagernet/sing-box/common/tlsfragment"
	"github.com/sagernet/sing-box/common/tlsspoof"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
)

var (
	errMissingServerName         = E.New("missing server_name or insecure=true")
	errRealityVerificationFailed = E.New("reality verification failed")
)

func resolveServerName(serverAddress string, options option.OutboundTLSOptions, allowEmptyServerName bool) (string, error) {
	var serverName string
	if options.ServerName != "" {
		serverName = options.ServerName
	} else if serverAddress != "" {
		serverName = serverAddress
	}
	if serverName == "" && !options.Insecure && !allowEmptyServerName {
		return "", errMissingServerName
	}
	return serverName, nil
}

type clientHelloOptions struct {
	fragment              option.TLSFragment
	fragmentFallbackDelay time.Duration
	spoof                 string
	spoofMethod           tlsspoof.Method
}

func parseClientHelloOptions(serverName string, options option.OutboundTLSOptions) (clientHelloOptions, error) {
	spoof, method, err := tlsspoof.ParseOptions(options.Spoof, options.SpoofMethod)
	if err != nil {
		return clientHelloOptions{}, err
	}
	if spoof != "" {
		if options.DisableSNI || serverName == "" || M.ParseAddr(serverName).IsValid() {
			return clientHelloOptions{}, E.New("`spoof` requires TLS ClientHello with SNI")
		}
		if strings.EqualFold(spoof, serverName) {
			return clientHelloOptions{}, E.New("`spoof` must differ from `server_name`")
		}
	}
	return clientHelloOptions{
		fragment:              options.Fragment,
		fragmentFallbackDelay: time.Duration(options.FragmentFallbackDelay),
		spoof:                 spoof,
		spoofMethod:           method,
	}, nil
}

func (o clientHelloOptions) wrapConn(ctx context.Context, conn net.Conn) (net.Conn, error) {
	if o.fragment != "" {
		fragmentConn, err := tf.NewConn(conn, ctx, o.fragment, o.fragmentFallbackDelay)
		if err != nil {
			return nil, err
		}
		conn = fragmentConn
	}
	if o.spoof != "" {
		return tlsspoof.NewConn(conn, o.spoofMethod, o.spoof)
	}
	return conn, nil
}

func NewDialerFromOptions(dialer N.Dialer, options ClientOptions) (N.Dialer, error) {
	if !options.Options.Enabled {
		return dialer, nil
	}
	config, err := NewClientWithOptions(options)
	if err != nil {
		return nil, err
	}
	return NewDialer(dialer, config), nil
}

func NewClient(ctx context.Context, logger logger.ContextLogger, serverAddress string, options option.OutboundTLSOptions) (Config, error) {
	return NewClientWithOptions(ClientOptions{
		Context:       ctx,
		Logger:        logger,
		ServerAddress: serverAddress,
		Options:       options,
	})
}

type ClientOptions struct {
	Context              context.Context
	Logger               logger.ContextLogger
	ServerAddress        string
	Options              option.OutboundTLSOptions
	AllowEmptyServerName bool
	KTLSCompatible       bool
	DomainResolver       *option.DomainResolveOptions
	DirectResolver       bool
}

func NewClientWithOptions(options ClientOptions) (Config, error) {
	if !options.Options.Enabled {
		return nil, nil
	}
	if !options.KTLSCompatible {
		if options.Options.KernelTx {
			options.Logger.Warn("enabling kTLS TX in current scenarios will definitely reduce performance, please checkout https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#kernel_tx")
		}
	}
	if options.Options.KernelRx {
		options.Logger.Warn("enabling kTLS RX will definitely reduce performance, please checkout https://sing-box.sagernet.org/en/docs/configuration/shared/tls/#kernel_rx")
	}
	switch options.Options.Engine {
	case "", C.TLSEngineGo:
	case C.TLSEngineApple:
		return newAppleClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	case C.TLSEngineWindows:
		return newWindowsClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	default:
		return nil, E.New("unknown tls engine: ", options.Options.Engine)
	}
	if options.Options.Reality != nil && options.Options.Reality.Enabled {
		return newRealityClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName)
	} else if options.Options.UTLS != nil && options.Options.UTLS.Enabled {
		return newUTLSClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName, options.DomainResolver, options.DirectResolver)
	}
	return newSTDClient(options.Context, options.Logger, options.ServerAddress, options.Options, options.AllowEmptyServerName, options.DomainResolver, options.DirectResolver)
}

func ClientHandshake(ctx context.Context, conn net.Conn, config Config) (Conn, error) {
	tlsConn, err := aTLS.ClientHandshake(ctx, conn, config)
	if err != nil {
		return nil, err
	}
	readWaitConn, err := badtls.NewReadWaitConn(tlsConn)
	if err == nil {
		return readWaitConn, nil
	} else if err != os.ErrInvalid {
		return nil, err
	}
	return tlsConn, nil
}

type Dialer interface {
	N.Dialer
	DialTLSContext(ctx context.Context, destination M.Socksaddr) (Conn, error)
}

type defaultDialer struct {
	dialer N.Dialer
	config Config
}

func NewDialer(dialer N.Dialer, config Config) Dialer {
	return &defaultDialer{dialer, config}
}

func (d *defaultDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) != N.NetworkTCP {
		return nil, os.ErrInvalid
	}
	return d.DialTLSContext(ctx, destination)
}

func (d *defaultDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

func (d *defaultDialer) DialTLSContext(ctx context.Context, destination M.Socksaddr) (Conn, error) {
	tlsConn, err := d.dialContext(ctx, destination, d.config)
	if err == nil {
		return tlsConn, nil
	}
	var echErr *tls.ECHRejectionError
	if !errors.As(err, &echErr) || len(echErr.RetryConfigList) == 0 {
		return nil, err
	}
	retryConfig := d.config.Clone()
	echTarget := retryConfig
	if kTLSConfig, isKTLS := echTarget.(*KTLSClientConfig); isKTLS {
		echTarget = kTLSConfig.Config
	}
	echConfig, isECH := echTarget.(ECHCapableConfig)
	if !isECH {
		return nil, err
	}
	echConfig.SetECHConfigList(echErr.RetryConfigList)
	return d.dialContext(ctx, destination, retryConfig)
}

func (d *defaultDialer) dialContext(ctx context.Context, destination M.Socksaddr, config Config) (Conn, error) {
	conn, err := d.dialer.DialContext(ctx, N.NetworkTCP, destination)
	if err != nil {
		return nil, err
	}
	tlsConn, err := aTLS.ClientHandshake(ctx, conn, config)
	if err != nil {
		if !errors.Is(err, errRealityVerificationFailed) {
			conn.Close()
		}
		return nil, err
	}
	return tlsConn, nil
}

func (d *defaultDialer) Upstream() any {
	return d.dialer
}

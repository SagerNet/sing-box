//go:build with_tailscale

package derp

import (
	"cmp"
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"

	"github.com/sagernet/sing-box/adapter"
	boxService "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale/derp"
	"github.com/sagernet/sing-tailscale/key"
	"github.com/sagernet/sing-tailscale/stun"
	"github.com/sagernet/sing-tailscale/tailcat/identity"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
)

func Register(registry *boxService.Registry) {
	boxService.Register[option.DERPServiceOptions](registry, C.TypeDERP, NewService)
}

type tailcatUserKeys interface {
	PublicKey() key.NodePublic
	UserPublicKeys() []key.NodePublic
}

type Service struct {
	boxService.Adapter
	ctx                  context.Context
	logger               logger.ContextLogger
	listener             *listener.Listener
	stunListener         *listener.Listener
	tlsConfig            tls.ServerConfig
	server               *derp.Server
	configPath           string
	verifyClientEndpoint []string
	verifyClientURL      []*option.DERPVerifyClientURLOptions
	verifyClientInbound  []string
	verifyClientKeys     []key.NodePublic
	home                 string
	meshKey              derp.MeshKey
	meshKeyPath          string
	meshWith             []*option.DERPMeshOptions
}

func NewService(ctx context.Context, logger log.ContextLogger, tag string, options option.DERPServiceOptions) (adapter.Service, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, E.New("TLS is required for DERP server")
	}
	tlsConfig, err := tls.NewServer(ctx, logger, common.PtrValueOrDefault(options.TLS))
	if err != nil {
		return nil, err
	}

	var configPath string
	if options.ConfigPath != "" {
		configPath = filemanager.BasePath(ctx, os.ExpandEnv(options.ConfigPath))
	} else {
		return nil, E.New("missing config_path")
	}

	var meshKey derp.MeshKey
	if options.MeshPSK != "" {
		meshKey, err = derp.ParseMeshKey(options.MeshPSK)
		if err != nil {
			return nil, E.Cause(err, "invalid mesh_psk")
		}
	}

	verifyClientKeys := make([]key.NodePublic, 0, len(options.VerifyClientKey))
	for index, encodedKey := range options.VerifyClientKey {
		publicKey, err := identity.DecodeKey(encodedKey)
		if err != nil {
			return nil, E.Cause(err, "parse verify_client_key[", index, "]")
		}
		verifyClientKeys = append(verifyClientKeys, key.NodePublic(publicKey))
	}

	for _, verify := range options.VerifyClientURL {
		err = adapter.BindOutboundReference(ctx, verify.Detour, nil)
		if err != nil {
			return nil, err
		}
	}
	for _, mesh := range options.MeshWith {
		err = adapter.BindOutboundReference(ctx, mesh.Detour, nil)
		if err != nil {
			return nil, err
		}
	}
	var stunListener *listener.Listener
	if options.STUN != nil && options.STUN.Enabled {
		if options.STUN.Listen == nil {
			options.STUN.Listen = (*badoption.Addr)(new(netip.IPv6Unspecified()))
		}
		if options.STUN.ListenPort == 0 {
			options.STUN.ListenPort = 3478
		}
		stunListener = listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Network: []string{N.NetworkUDP},
			Listen:  options.STUN.ListenOptions,
		})
	}

	return &Service{
		Adapter: boxService.NewAdapter(C.TypeDERP, tag),
		ctx:     ctx,
		logger:  logger,
		listener: listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Network: []string{N.NetworkTCP},
			Listen:  options.ListenOptions,
		}),
		stunListener:         stunListener,
		tlsConfig:            tlsConfig,
		configPath:           configPath,
		verifyClientEndpoint: options.VerifyClientEndpoint,
		verifyClientURL:      options.VerifyClientURL,
		verifyClientInbound:  options.VerifyClientInbound,
		verifyClientKeys:     verifyClientKeys,
		home:                 options.Home,
		meshKey:              meshKey,
		meshKeyPath:          options.MeshPSKFile,
		meshWith:             options.MeshWith,
	}, nil
}

func (d *Service) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateStart:
		privateKey, err := derp.LoadServerKey(d.ctx, d.configPath)
		if err != nil {
			return err
		}
		meshKey := d.meshKey
		if meshKey.IsZero() && d.meshKeyPath != "" {
			var meshKeyContent []byte
			meshKeyContent, err = filemanager.ReadFile(d.ctx, d.meshKeyPath)
			if err != nil {
				return err
			}
			meshKey, err = derp.ParseMeshKey(string(meshKeyContent))
			if err != nil {
				return E.Cause(err, "invalid mesh_psk_file")
			}
		}
		if len(d.meshWith) > 0 && meshKey.IsZero() {
			return E.New("missing mesh psk")
		}

		admission := derp.Admission{Keys: slices.Clone(d.verifyClientKeys)}
		if len(d.verifyClientURL) > 0 {
			httpClientManager := service.FromContext[adapter.HTTPClientManager](d.ctx)
			for index, verifyOptions := range d.verifyClientURL {
				transport, createErr := httpClientManager.ResolveTransport(d.ctx, d.logger, verifyOptions.HTTPClientOptions)
				if createErr != nil {
					return E.Cause(createErr, "verify_client_url[", index, "]")
				}
				admission.URLs = append(admission.URLs, derp.AdmissionURL{
					URL:    verifyOptions.URL,
					Client: &http.Client{Transport: transport},
				})
			}
		}
		if len(d.verifyClientInbound) > 0 {
			inboundManager := service.FromContext[adapter.InboundManager](d.ctx)
			for _, inboundTag := range d.verifyClientInbound {
				inbound, loaded := inboundManager.Get(inboundTag)
				if !loaded {
					return E.New("verify_client_inbound: inbound not found: ", inboundTag)
				}
				tailcatInbound, isTailcat := inbound.(tailcatUserKeys)
				if !isTailcat {
					return E.New("verify_client_inbound: inbound is not Tailcat: ", inboundTag)
				}
				userKeys := tailcatInbound.UserPublicKeys()
				if len(userKeys) == 0 {
					return E.New("verify_client_inbound: inbound has no users: ", inboundTag)
				}
				admission.Keys = append(admission.Keys, tailcatInbound.PublicKey())
				admission.Keys = append(admission.Keys, userKeys...)
			}
		}
		if len(d.verifyClientEndpoint) > 0 {
			outboundManager := service.FromContext[adapter.OutboundManager](d.ctx)
			for _, endpointTag := range d.verifyClientEndpoint {
				outbound, loaded := outboundManager.Outbound(endpointTag)
				if !loaded {
					return E.New("verify_client_endpoint: endpoint not found: ", endpointTag)
				}
				nodeKeys, isTailscale := outbound.(derp.NodeKeySource)
				if !isTailscale {
					return E.New("verify_client_endpoint: endpoint is not Tailscale: ", endpointTag)
				}
				admission.Sources = append(admission.Sources, nodeKeys)
			}
		}

		dnsRouter := service.FromContext[adapter.DNSRouter](d.ctx)
		server, err := derp.NewServer(derp.ServerOptions{
			Context:    d.ctx,
			Logger:     d.logger,
			PrivateKey: privateKey,
			MeshKey:    meshKey,
			Admission:  admission,
			Home:       d.home,
			Lookup: func(ctx context.Context, domain string) ([]netip.Addr, error) {
				return dnsRouter.Lookup(ctx, domain, adapter.DNSQueryOptions{})
			},
		})
		if err != nil {
			return err
		}
		scope.Add(server.Close)
		d.server = server

		err = d.tlsConfig.Start()
		if err != nil {
			return err
		}
		scope.Add(d.tlsConfig.Close)

		tcpListener, err := d.listener.ListenTCP()
		if err != nil {
			return err
		}
		scope.Add(d.listener.Close)
		if len(d.tlsConfig.NextProtos()) == 0 {
			d.tlsConfig.SetNextProtos([]string{"h2", "http/1.1"})
		} else if !slices.Contains(d.tlsConfig.NextProtos(), "h2") {
			d.tlsConfig.SetNextProtos(append([]string{"h2"}, d.tlsConfig.NextProtos()...))
		}
		tcpListener = aTLS.NewListener(tcpListener, d.tlsConfig)
		httpServer := &http.Server{Handler: server.Handler()}
		badhttp.ConfigureHTTP2(httpServer)
		scope.Add(httpServer.Close)
		go httpServer.Serve(tcpListener)

		if d.stunListener != nil {
			stunConn, err := d.stunListener.ListenUDP()
			if err != nil {
				return err
			}
			scope.Add(d.stunListener.Close)
			go stun.Serve(stunConn.(*net.UDPConn))
		}
	case adapter.StartStatePostStart:
		for _, options := range d.meshWith {
			err := d.startMeshWithHost(d.server, options)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *Service) startMeshWithHost(derpServer *derp.Server, server *option.DERPMeshOptions) error {
	meshDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:        d.ctx,
		Options:        server.DialerOptions,
		RemoteIsDomain: server.ServerIsDomain(),
		NewDialer:      true,
	})
	if err != nil {
		return err
	}
	var hostname string
	if server.Host != "" {
		hostname = server.Host
	} else {
		hostname = server.Server
	}
	var tlsConfig tls.Config
	if server.TLS != nil && server.TLS.Enabled {
		tlsConfig, err = tls.NewClientWithOptions(tls.ClientOptions{
			Context:        d.ctx,
			Logger:         d.logger,
			ServerAddress:  hostname,
			Options:        *server.TLS,
			DomainResolver: server.DomainResolver,
		})
		if err != nil {
			return err
		}
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{"http/1.1"})
		}
		if server.Host == "" && tlsConfig.ServerName() != "" {
			hostname = tlsConfig.ServerName()
		}
	}
	defaultPort := uint16(80)
	if tlsConfig != nil {
		defaultPort = 443
	}
	meshPort := cmp.Or(server.ServerPort, defaultPort)
	destination := M.ParseSocksaddrHostPort(server.Server, meshPort)
	var dialContext func(ctx context.Context) (net.Conn, error)
	if tlsConfig != nil {
		tlsDialer := tls.NewDialer(meshDialer, tlsConfig)
		dialContext = func(ctx context.Context) (net.Conn, error) {
			return tlsDialer.DialTLSContext(ctx, destination)
		}
	} else {
		dialContext = func(ctx context.Context) (net.Conn, error) {
			return meshDialer.DialContext(ctx, N.NetworkTCP, destination)
		}
	}
	return derpServer.AddMesh(badhttp.FormatHostPort(hostname, meshPort, defaultPort), dialContext)
}

func (d *Service) References() ([]string, []string) {
	references := common.FilterNotDefault(common.Map(d.meshWith, func(it *option.DERPMeshOptions) string {
		return it.Detour.Tag
	}))
	return append(references, d.verifyClientEndpoint...), nil
}

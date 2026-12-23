//go:build with_tailscale

package tailscale

import (
	"context"
	"net/http"
	"strconv"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale/derp"
	"github.com/sagernet/sing-tailscale/tailcat"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

func newTailcatDERPOptions(ctx context.Context, logger logger.ContextLogger, options option.TailcatDERPOptions, domainResolver *option.DomainResolveOptions) (tailcat.DERPOptions, error) {
	switch {
	case len(options.DERPServers) > 0 && options.DERPRegion != 0:
		return tailcat.DERPOptions{}, E.New("`derp_region` conflicts with `derp_servers`")
	case len(options.DERPServers) > 0:
		if options.DERPMapURL != "" {
			return tailcat.DERPOptions{}, E.New("`derp_map_url` conflicts with `derp_servers`")
		}
		if options.HTTPClient != nil {
			return tailcat.DERPOptions{}, E.New("`http_client` conflicts with `derp_servers`")
		}
		region, err := newDERPRegion(ctx, logger, 1, options.DERPServers, domainResolver)
		if err != nil {
			return tailcat.DERPOptions{}, err
		}
		return tailcat.DERPOptions{Region: region}, nil
	case options.DERPRegion > 0:
		transport, err := service.FromContext[adapter.HTTPClientManager](ctx).ResolveTransport(ctx, logger, common.PtrValueOrDefault(options.HTTPClient))
		if err != nil {
			return tailcat.DERPOptions{}, E.Cause(err, "create DERP map http client")
		}
		return tailcat.DERPOptions{
			MapURL:     options.DERPMapURL,
			RegionID:   options.DERPRegion,
			HTTPClient: &http.Client{Transport: transport},
		}, nil
	default:
		return tailcat.DERPOptions{}, E.New("one of `derp_region` or `derp_servers` is required")
	}
}

func newDERPRegion(ctx context.Context, logger logger.ContextLogger, id int, servers []option.DERPServerOptions, domainResolver *option.DomainResolveOptions) (*derp.Region, error) {
	region := &derp.Region{RegionID: id, RegionCode: strconv.Itoa(id)}
	for _, server := range servers {
		if server.Server == "" {
			return nil, E.New("missing `server` in `derp_servers`")
		}
		tlsOptions := common.PtrValueOrDefault(server.TLS)
		tlsOptions.Enabled = true
		tlsConfig, err := tls.NewClientWithOptions(tls.ClientOptions{
			Context:        ctx,
			Logger:         logger,
			ServerAddress:  server.Server,
			Options:        tlsOptions,
			DomainResolver: domainResolver,
		})
		if err != nil {
			return nil, E.Cause(err, "create TLS config for DERP server ", server.Server)
		}
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{"http/1.1"})
		}
		region.Nodes = append(region.Nodes, &derp.Node{
			Name:      server.Server,
			RegionID:  id,
			HostName:  server.Server,
			STUNPort:  int(server.STUNPort),
			DERPPort:  int(server.ServerPort),
			TLSConfig: tlsConfig,
		})
	}
	return region, nil
}

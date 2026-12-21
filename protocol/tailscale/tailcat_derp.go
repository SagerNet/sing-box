//go:build with_tailscale

package tailscale

import (
	"context"
	"net/http"
	"strconv"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale/derp"
	"github.com/sagernet/sing-tailscale/tailcat"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

func newTailcatDERPOptions(ctx context.Context, logger logger.ContextLogger, options option.TailcatDERPOptions) (tailcat.DERPOptions, error) {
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
		region, err := newDERPRegion(1, options.DERPServers)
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

func newDERPRegion(id int, servers []option.TailcatDERPServer) (*derp.Region, error) {
	region := &derp.Region{RegionID: id, RegionCode: strconv.Itoa(id)}
	for _, server := range servers {
		if server.Host == "" {
			return nil, E.New("missing `host` in `derp_servers`")
		}
		region.Nodes = append(region.Nodes, &derp.Node{
			Name:     server.Host,
			RegionID: id,
			HostName: server.Host,
			CertName: server.CertName,
			IPv4:     server.IPv4,
			IPv6:     server.IPv6,
			STUNPort: int(server.STUNPort),
			DERPPort: int(server.DERPPort),
		})
	}
	return region, nil
}

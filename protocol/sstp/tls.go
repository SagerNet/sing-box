package sstp

import (
	"context"
	"crypto/x509"
	"strings"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service/filemanager"
)

func clientEAPTLS(ctx context.Context, logger log.ContextLogger, serverName string, options option.OutboundTLSOptions, eap *option.SSTPClientEAPTLSOptions) (*tls.STDConfig, error) {
	var inner option.OutboundTLSOptions
	if eap != nil {
		inner = option.OutboundTLSOptions{
			ServerName:            eap.ServerName,
			Insecure:              eap.Insecure,
			Certificate:           eap.Certificate,
			CertificatePath:       eap.CertificatePath,
			ClientCertificate:     eap.ClientCertificate,
			ClientCertificatePath: eap.ClientCertificatePath,
			ClientKey:             eap.ClientKey,
			ClientKeyPath:         eap.ClientKeyPath,
		}
	} else {
		inner = option.OutboundTLSOptions{
			DisableSNI:                 options.DisableSNI,
			Insecure:                   options.Insecure,
			Certificate:                options.Certificate,
			CertificatePath:            options.CertificatePath,
			CertificateSHA256:          options.CertificateSHA256,
			CertificatePublicKeySHA256: options.CertificatePublicKeySHA256,
		}
	}
	config, err := tls.NewSTDClient(ctx, logger, serverName, inner)
	if err != nil {
		return nil, err
	}
	return config.STDConfig()
}

func serverClientCAs(ctx context.Context, options option.SSTPServerEAPTLSOptions) (*x509.CertPool, error) {
	if len(options.ClientCertificate) == 0 && len(options.ClientCertificatePath) == 0 {
		return nil, E.New("missing client certificate")
	}
	roots := x509.NewCertPool()
	if len(options.ClientCertificate) > 0 {
		if !roots.AppendCertsFromPEM([]byte(strings.Join(options.ClientCertificate, "\n"))) {
			return nil, E.New("invalid client certificate")
		}
	}
	for _, path := range options.ClientCertificatePath {
		content, err := filemanager.ReadFile(ctx, path)
		if err != nil {
			return nil, E.Cause(err, "read client certificate from ", path)
		}
		if !roots.AppendCertsFromPEM(content) {
			return nil, E.New("invalid client certificate file: ", path)
		}
	}
	return roots, nil
}

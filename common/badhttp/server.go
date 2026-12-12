package badhttp

import (
	"net/http"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c" //nolint:staticcheck
)

func ConfigureHTTP2(server *http.Server, allowH2CUpgrade bool) {
	server.Protocols = new(http.Protocols)
	server.Protocols.SetHTTP1(true)
	server.Protocols.SetHTTP2(true)
	server.Protocols.SetUnencryptedHTTP2(true)
	if !allowH2CUpgrade {
		return
	}
	handler := server.Handler
	// h2c passes server as ServeConnOpts.BaseConfig, which supplies HTTP2 but not the HTTP/2 idle timeout.
	//nolint:staticcheck
	upgrade := h2c.NewHandler(handler, &http2.Server{IdleTimeout: server.IdleTimeout})
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.ProtoMajor == 1 && request.Header["Upgrade"] != nil {
			upgrade.ServeHTTP(writer, request)
			return
		}
		handler.ServeHTTP(writer, request)
	})
}

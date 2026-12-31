//go:build with_tailscale

package tailssh

import (
	gliderssh "github.com/sagernet/gliderssh"

	gossh "golang.org/x/crypto/ssh"
)

const forwardedTCPChannelType = "forwarded-tcpip"

type reverseForwardRequest struct {
	BindAddr string
	BindPort uint32
}

type forwardedTCPChannelData struct {
	DestAddr   string
	DestPort   uint32
	OriginAddr string
	OriginPort uint32
}

type reverseForwardHandler struct {
	gliderssh.ForwardedTCPHandler
}

func (h *reverseForwardHandler) HandleSSHRequest(ctx gliderssh.Context, server *gliderssh.Server, request *gossh.Request) (bool, []byte) {
	var forward reverseForwardRequest
	err := gossh.Unmarshal(request.Payload, &forward)
	if err == nil && forward.BindAddr == "" {
		forward.BindAddr = "127.0.0.1"
		request.Payload = gossh.Marshal(&forward)
		conn := *ctx.Value(gliderssh.ContextKeyConn).(*gossh.ServerConn)
		conn.Conn = &emptyBindConn{conn.Conn}
		ctx = &emptyBindContext{ctx, &conn}
	}
	return h.ForwardedTCPHandler.HandleSSHRequest(ctx, server, request)
}

type emptyBindContext struct {
	gliderssh.Context
	conn *gossh.ServerConn
}

func (c *emptyBindContext) Value(key any) any {
	if key == gliderssh.ContextKeyConn {
		return c.conn
	}
	return c.Context.Value(key)
}

type emptyBindConn struct {
	gossh.Conn
}

// OpenSSH matches forwarded channels against the bind address it requested.
func (c *emptyBindConn) OpenChannel(name string, data []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	if name == forwardedTCPChannelType {
		var channel forwardedTCPChannelData
		err := gossh.Unmarshal(data, &channel)
		if err != nil {
			return nil, nil, err
		}
		channel.DestAddr = ""
		data = gossh.Marshal(&channel)
	}
	return c.Conn.OpenChannel(name, data)
}

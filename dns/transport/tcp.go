package transport

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransport         = (*TCPTransport)(nil)
	_ adapter.IdleConnectionKeeper = (*TCPTransport)(nil)
)

func RegisterTCP(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.RemoteDNSServerOptions](registry, C.DNSTypeTCP, NewTCP)
}

type TCPTransport struct {
	dns.TransportAdapter
	dialer      N.Dialer
	serverAddr  M.Socksaddr
	multiplexer *queryMultiplexer
}

func NewTCP(ctx context.Context, logger log.ContextLogger, tag string, options option.RemoteDNSServerOptions) (adapter.DNSTransport, error) {
	transportDialer, err := dns.NewRemoteDialer(ctx, options)
	if err != nil {
		return nil, err
	}
	serverAddr := options.DNSServerAddressOptions.Build()
	if serverAddr.Port == 0 {
		serverAddr.Port = 53
	}
	if !serverAddr.IsValid() {
		return nil, E.New("invalid server address: ", serverAddr)
	}
	return NewTCPRaw(dns.NewTransportAdapterWithRemoteOptions(C.DNSTypeTCP, tag, options), transportDialer, serverAddr), nil
}

func NewTCPRaw(adapter dns.TransportAdapter, dialer N.Dialer, serverAddr M.Socksaddr) *TCPTransport {
	t := &TCPTransport{
		TransportAdapter: adapter,
		dialer:           dialer,
		serverAddr:       serverAddr,
	}
	t.multiplexer = newQueryMultiplexer(queryMultiplexerOptions{
		dial: func(ctx context.Context) (net.Conn, error) {
			conn, err := t.dialer.DialContext(ctx, N.NetworkTCP, t.serverAddr)
			if err != nil {
				return nil, E.Cause(err, "dial TCP connection")
			}
			return conn, nil
		},
		retryReadError: true,
		probeReuse:     true,
		tcpKeepalive:   true,
	})
	return t
}

func (t *TCPTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	scope.Add(t.multiplexer.Close)
	return dialer.InitializeDetour(t.dialer)
}

func (t *TCPTransport) Reset() {
	t.multiplexer.Reset()
}

func (t *TCPTransport) SetKeepIdleConnections(keep bool) {
	t.multiplexer.SetKeepIdleConnections(keep)
}

func (t *TCPTransport) CloseIdleConnections() {
	t.multiplexer.CloseIdleConnections()
}

func (t *TCPTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return t.multiplexer.Exchange(ctx, message)
}

func (t *TCPTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	t.multiplexer.ExchangeAsync(ctx, message, callback)
}

func setConnDeadline(ctx context.Context, conn net.Conn, needClose bool) func() {
	if needClose {
		stop := context.AfterFunc(ctx, func() {
			conn.Close()
		})
		return func() { stop() }
	}
	if d, ok := ctx.Deadline(); ok {
		conn.SetDeadline(d)
		return func() { conn.SetDeadline(time.Time{}) }
	}
	return func() {}
}

func ReadMessage(reader io.Reader) (*mDNS.Msg, error) {
	message, _, _, err := readMessage(reader)
	return message, err
}

func readMessage(reader io.Reader) (*mDNS.Msg, time.Duration, bool, error) {
	var responseLen uint16
	err := binary.Read(reader, binary.BigEndian, &responseLen)
	if err != nil {
		return nil, 0, false, err
	}
	if responseLen < 10 {
		return nil, 0, false, mDNS.ErrShortRead
	}
	buffer := buf.NewSize(int(responseLen))
	defer buffer.Release()
	_, err = buffer.ReadFullFrom(reader, int(responseLen))
	if err != nil {
		return nil, 0, false, err
	}
	var message mDNS.Msg
	err = message.Unpack(buffer.Bytes())
	if err != nil {
		return &message, 0, false, err
	}
	var (
		keepalive    time.Duration
		hasKeepalive bool
	)
	if message.Response {
		keepalive, hasKeepalive = stripEDNS0TCPKeepalive(&message)
	}
	return &message, keepalive, hasKeepalive, nil
}

func WriteMessage(writer io.Writer, messageId uint16, message *mDNS.Msg) error {
	return writeMessage(writer, messageId, message, false)
}

func writeMessage(writer io.Writer, messageId uint16, message *mDNS.Msg, tcpKeepalive bool) error {
	exMessage := message.Copy()
	exMessage.Id = messageId
	exMessage.Compress = true
	if tcpKeepalive && !exMessage.Response {
		setEDNS0TCPKeepalive(exMessage)
	}
	buffer := buf.NewSize(3 + exMessage.Len())
	defer buffer.Release()
	lengthBuffer := buffer.Extend(2)
	rawMessage, err := exMessage.PackBuffer(buffer.FreeBytes())
	if err != nil {
		return err
	}
	binary.BigEndian.PutUint16(lengthBuffer, uint16(len(rawMessage)))
	buffer.Truncate(2 + len(rawMessage))
	return common.Error(writer.Write(buffer.Bytes()))
}

func setEDNS0TCPKeepalive(message *mDNS.Msg) {
	opt := message.IsEdns0()
	if opt == nil {
		message.SetEdns0(mDNS.DefaultMsgSize, false)
		opt = message.IsEdns0()
	}
	for _, option := range opt.Option {
		if keepalive, isKeepalive := option.(*mDNS.EDNS0_TCP_KEEPALIVE); isKeepalive {
			keepalive.Timeout = 0
			return
		}
	}
	opt.Option = append(opt.Option, &mDNS.EDNS0_TCP_KEEPALIVE{
		Code: mDNS.EDNS0TCPKEEPALIVE,
	})
}

func stripEDNS0TCPKeepalive(message *mDNS.Msg) (time.Duration, bool) {
	opt := message.IsEdns0()
	if opt == nil || len(opt.Option) == 0 {
		return 0, false
	}
	var (
		timeout time.Duration
		found   bool
	)
	kept := opt.Option[:0]
	for _, option := range opt.Option {
		if keepalive, isKeepalive := option.(*mDNS.EDNS0_TCP_KEEPALIVE); isKeepalive {
			timeout = time.Duration(keepalive.Timeout) * 100 * time.Millisecond
			found = true
			continue
		}
		kept = append(kept, option)
	}
	clear(opt.Option[len(kept):])
	opt.Option = kept
	return timeout, found
}

package libbox

import (
	"bytes"
	"os"
)

type TailscaleSSHOptions struct {
	EndpointTag  string
	PeerAddress  string
	Username     string
	TerminalType string
	Columns      int32
	Rows         int32
	WidthPixels  int32
	HeightPixels int32
	HostKeys     []string
	ForwardAgent bool
}

type TailscaleSSHHandler interface {
	OnReady()
	OnOutput(data []byte)
	OnAuthBanner(message string)
	OnExit(exitCode int32, signal string, errorMessage string)
	OnError(message string)
}

type tailscaleSSHResize struct {
	columns      int32
	rows         int32
	widthPixels  int32
	heightPixels int32
}

type TailscaleSSHSession struct {
	streamSession
	inputCh  chan []byte
	resizeCh chan tailscaleSSHResize
}

func (s *TailscaleSSHSession) SendInput(data []byte) error {
	select {
	case <-s.ctx.Done():
		return os.ErrClosed
	case s.inputCh <- bytes.Clone(data):
		return nil
	}
}

func (s *TailscaleSSHSession) SendResize(columns int32, rows int32, widthPixels int32, heightPixels int32) error {
	resize := tailscaleSSHResize{
		columns:      columns,
		rows:         rows,
		widthPixels:  widthPixels,
		heightPixels: heightPixels,
	}
	select {
	case s.resizeCh <- resize:
		return nil
	case <-s.ctx.Done():
		return os.ErrClosed
	}
}

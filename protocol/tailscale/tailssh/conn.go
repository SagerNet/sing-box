//go:build with_tailscale

package tailssh

import (
	"context"
	"maps"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	tsssh "github.com/sagernet/sing-tailscale/tailssh"
)

const (
	loginGraceTime          = 120 * time.Second
	holdDelegateGraceMargin = 5 * time.Minute
	ioDrainTimeout          = 30 * time.Second
	revokeFlushTimeout      = 3 * time.Second
)

type sshConn struct {
	net.Conn
	server        *Server
	source        netip.AddrPort
	destination   netip.AddrPort
	policyConn    *tsssh.Conn[systemUser]
	authorization *tsssh.Authorization[systemUser]
	authCtx       context.Context
	authCancel    context.CancelFunc

	authCompleted atomic.Bool
	access        sync.Mutex
	sessions      map[*activeSession]struct{}
	graceTimer    *time.Timer
	closeOnce     sync.Once
}

type activeSession struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

func (c *sshConn) LocalAddr() net.Addr {
	return net.TCPAddrFromAddrPort(c.destination)
}

func (c *sshConn) RemoteAddr() net.Addr {
	return net.TCPAddrFromAddrPort(c.source)
}

func (c *sshConn) armLoginGraceLocked(duration time.Duration) {
	if c.graceTimer != nil {
		c.graceTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(duration, func() {
		c.access.Lock()
		if c.authCompleted.Load() || c.graceTimer != timer {
			c.access.Unlock()
			return
		}
		c.graceTimer = nil
		c.access.Unlock()
		c.server.logger.Info("SSH login grace period expired before authentication completed")
		c.close()
	})
	c.graceTimer = timer
}

func (c *sshConn) extendLoginGrace(duration time.Duration) {
	c.access.Lock()
	defer c.access.Unlock()
	c.armLoginGraceLocked(duration)
}

func (c *sshConn) completeAuth() {
	c.access.Lock()
	c.authCompleted.Store(true)
	if c.graceTimer != nil {
		c.graceTimer.Stop()
		c.graceTimer = nil
	}
	c.access.Unlock()
	go func() {
		err := c.authorization.Watch(c.authCtx)
		if err != nil {
			c.revoke(err)
		}
	}()
}

func (c *sshConn) stopTimers() {
	c.access.Lock()
	defer c.access.Unlock()
	if c.graceTimer != nil {
		c.graceTimer.Stop()
		c.graceTimer = nil
	}
}

func (c *sshConn) close() {
	c.closeOnce.Do(func() {
		c.authCancel()
		c.Conn.Close()
	})
}

func (c *sshConn) attachSession(session *activeSession) bool {
	c.server.access.Lock()
	defer c.server.access.Unlock()
	if c.server.closed {
		return false
	}
	c.access.Lock()
	c.sessions[session] = struct{}{}
	c.access.Unlock()
	return true
}

func (c *sshConn) detachSession(session *activeSession) {
	c.access.Lock()
	delete(c.sessions, session)
	c.access.Unlock()
	close(session.done)
}

func (c *sshConn) revoke(reason error) {
	c.server.logger.Info("revoking SSH access for ", c.authorization.Profile.LoginName, ": ", reason)
	c.access.Lock()
	sessions := slices.Collect(maps.Keys(c.sessions))
	c.access.Unlock()
	for _, session := range sessions {
		session.cancel(&tsssh.TerminationError{Message: "Access revoked."})
	}
	ctx, cancel := context.WithTimeout(context.Background(), revokeFlushTimeout)
	defer cancel()
	for _, session := range sessions {
		select {
		case <-session.done:
		case <-ctx.Done():
		}
	}
	c.close()
}

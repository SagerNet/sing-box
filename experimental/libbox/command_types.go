package libbox

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/daemon"
	M "github.com/sagernet/sing/common/metadata"
)

type streamSession struct {
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	closeDone chan struct{}
}

func (s *streamSession) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
	})
	<-s.closeDone
	return nil
}

type StatusMessage struct {
	Memory           int64
	Goroutines       int32
	ConnectionsIn    int32
	ConnectionsOut   int32
	TrafficAvailable bool
	Uplink           int64
	Downlink         int64
	UplinkTotal      int64
	DownlinkTotal    int64
}

type SystemProxyStatus struct {
	Available bool
	Enabled   bool
}

type OutboundGroup struct {
	Tag        string
	Type       string
	Selectable bool
	Selected   string
	IsExpand   bool
	Items      []OutboundGroupItem
}

type OutboundGroupItem struct {
	Tag          string
	Type         string
	URLTestTime  int64
	URLTestDelay int32
}

const (
	ConnectionStateAll = iota
	ConnectionStateActive
	ConnectionStateClosed
)

const (
	closedConnectionMaxAge = int64((5 * time.Minute) / time.Millisecond)
)

type ConnectionEvents struct {
	batch *daemon.ConnectionEvents
}

type Connections struct {
	connectionMap map[string]*Connection
	filtered      []*Connection
	filterState   int32
}

func NewConnections() *Connections {
	return &Connections{
		connectionMap: make(map[string]*Connection),
	}
}

func (c *Connections) ApplyEvents(events *ConnectionEvents) {
	if events == nil || events.batch == nil {
		return
	}
	if events.batch.Reset_ {
		c.connectionMap = make(map[string]*Connection)
	}

	for _, event := range events.batch.Events {
		if event == nil {
			continue
		}
		switch event.Type {
		case daemon.ConnectionEventType_CONNECTION_EVENT_NEW:
			if event.Connection != nil {
				c.connectionMap[event.Id] = connectionFromGRPC(event.Connection)
			}
		case daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE:
			if conn, ok := c.connectionMap[event.Id]; ok {
				conn.Uplink = event.UplinkDelta
				conn.Downlink = event.DownlinkDelta
				conn.UplinkTotal += event.UplinkDelta
				conn.DownlinkTotal += event.DownlinkDelta
			}
		case daemon.ConnectionEventType_CONNECTION_EVENT_CLOSED:
			if event.Connection != nil {
				conn := connectionFromGRPC(event.Connection)
				conn.ClosedAt = event.ClosedAt
				conn.Uplink = 0
				conn.Downlink = 0
				c.connectionMap[event.Id] = conn
				continue
			}
			if conn, ok := c.connectionMap[event.Id]; ok {
				conn.ClosedAt = event.ClosedAt
				conn.Uplink = 0
				conn.Downlink = 0
			}
		}
	}

	c.evictClosedConnections(time.Now().UnixMilli())
	c.FilterState(c.filterState)
}

func (c *Connections) evictClosedConnections(nowMilliseconds int64) {
	for id, conn := range c.connectionMap {
		if conn.ClosedAt == 0 {
			continue
		}
		if nowMilliseconds-conn.ClosedAt > closedConnectionMaxAge {
			delete(c.connectionMap, id)
		}
	}
}

func (c *Connections) FilterState(state int32) {
	c.filterState = state
	clear(c.filtered)
	c.filtered = c.filtered[:0]
	switch state {
	case ConnectionStateAll:
		c.filtered = slices.Grow(c.filtered, len(c.connectionMap))
		for _, connection := range c.connectionMap {
			c.filtered = append(c.filtered, connection)
		}
	case ConnectionStateActive:
		for _, connection := range c.connectionMap {
			if connection.ClosedAt == 0 {
				c.filtered = append(c.filtered, connection)
			}
		}
	case ConnectionStateClosed:
		for _, connection := range c.connectionMap {
			if connection.ClosedAt != 0 {
				c.filtered = append(c.filtered, connection)
			}
		}
	}
}

func (c *Connections) SortByDate() {
	slices.SortStableFunc(c.filtered, func(x, y *Connection) int {
		if x.CreatedAt < y.CreatedAt {
			return 1
		} else if x.CreatedAt > y.CreatedAt {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

func (c *Connections) SortByTraffic() {
	slices.SortStableFunc(c.filtered, func(x, y *Connection) int {
		xTraffic := x.Uplink + x.Downlink
		yTraffic := y.Uplink + y.Downlink
		if xTraffic < yTraffic {
			return 1
		} else if xTraffic > yTraffic {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

func (c *Connections) SortByTrafficTotal() {
	slices.SortStableFunc(c.filtered, func(x, y *Connection) int {
		xTraffic := x.UplinkTotal + x.DownlinkTotal
		yTraffic := y.UplinkTotal + y.DownlinkTotal
		if xTraffic < yTraffic {
			return 1
		} else if xTraffic > yTraffic {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

func (c *Connections) List() []Connection {
	list := make([]Connection, len(c.filtered))
	for i, conn := range c.filtered {
		list[i] = *conn
	}
	return list
}

type ProcessInfo struct {
	ProcessID    int64
	UserID       int32
	UserName     string
	ProcessPath  string
	PackageNames []string
}

type Connection struct {
	ID                 string
	Inbound            string
	InboundType        string
	IPVersion          int32
	Network            string
	Source             string
	Destination        string
	Domain             string
	DisplayDestination string
	Protocol           string
	User               string
	FromOutbound       string
	CreatedAt          int64
	ClosedAt           int64
	Uplink             int64
	Downlink           int64
	UplinkTotal        int64
	DownlinkTotal      int64
	Rule               string
	Outbound           string
	OutboundType       string
	Chain              []string
	HasProcessInfo     bool
	ProcessInfo        ProcessInfo
}

func connectionDisplayDestination(destination string, domain string) string {
	destinationAddr := M.ParseSocksaddr(destination)
	if destinationAddr.IsIP() && domain != "" {
		destinationAddr = M.Socksaddr{
			Fqdn: domain,
			Port: destinationAddr.Port,
		}
		return destinationAddr.String()
	}
	return destination
}

func statusMessageFromGRPC(status *daemon.Status) StatusMessage {
	if status == nil {
		return StatusMessage{}
	}
	return StatusMessage{
		Memory:           int64(status.Memory),
		Goroutines:       status.Goroutines,
		ConnectionsIn:    status.ConnectionsIn,
		ConnectionsOut:   status.ConnectionsOut,
		TrafficAvailable: status.TrafficAvailable,
		Uplink:           status.Uplink,
		Downlink:         status.Downlink,
		UplinkTotal:      status.UplinkTotal,
		DownlinkTotal:    status.DownlinkTotal,
	}
}

func outboundGroupsFromGRPC(groups *daemon.Groups) []OutboundGroup {
	if groups == nil || len(groups.Group) == 0 {
		return []OutboundGroup{}
	}
	libboxGroups := make([]OutboundGroup, 0, len(groups.Group))
	for _, g := range groups.Group {
		items := make([]OutboundGroupItem, 0, len(g.Items))
		for _, item := range g.Items {
			items = append(items, OutboundGroupItem{
				Tag:          item.Tag,
				Type:         item.Type,
				URLTestTime:  item.UrlTestTime,
				URLTestDelay: item.UrlTestDelay,
			})
		}
		libboxGroups = append(libboxGroups, OutboundGroup{
			Tag:        g.Tag,
			Type:       g.Type,
			Selectable: g.Selectable,
			Selected:   g.Selected,
			IsExpand:   g.IsExpand,
			Items:      items,
		})
	}
	return libboxGroups
}

func outboundGroupItemsFromGRPC(list *daemon.OutboundList) []OutboundGroupItem {
	if list == nil || len(list.Outbounds) == 0 {
		return []OutboundGroupItem{}
	}
	items := make([]OutboundGroupItem, 0, len(list.Outbounds))
	for _, ob := range list.Outbounds {
		items = append(items, OutboundGroupItem{
			Tag:          ob.Tag,
			Type:         ob.Type,
			URLTestTime:  ob.UrlTestTime,
			URLTestDelay: ob.UrlTestDelay,
		})
	}
	return items
}

func connectionFromGRPC(conn *daemon.Connection) *Connection {
	libboxConn := &Connection{
		ID:                 conn.Id,
		Inbound:            conn.Inbound,
		InboundType:        conn.InboundType,
		IPVersion:          conn.IpVersion,
		Network:            conn.Network,
		Source:             conn.Source,
		Destination:        conn.Destination,
		Domain:             conn.Domain,
		DisplayDestination: connectionDisplayDestination(conn.Destination, conn.Domain),
		Protocol:           conn.Protocol,
		User:               conn.User,
		FromOutbound:       conn.FromOutbound,
		CreatedAt:          conn.CreatedAt,
		ClosedAt:           conn.ClosedAt,
		Uplink:             conn.Uplink,
		Downlink:           conn.Downlink,
		UplinkTotal:        conn.UplinkTotal,
		DownlinkTotal:      conn.DownlinkTotal,
		Rule:               conn.Rule,
		Outbound:           conn.Outbound,
		OutboundType:       conn.OutboundType,
		Chain:              conn.ChainList,
	}
	if conn.ProcessInfo != nil {
		libboxConn.HasProcessInfo = true
		libboxConn.ProcessInfo = ProcessInfo{
			ProcessID:    int64(conn.ProcessInfo.ProcessId),
			UserID:       conn.ProcessInfo.UserId,
			UserName:     conn.ProcessInfo.UserName,
			ProcessPath:  conn.ProcessInfo.ProcessPath,
			PackageNames: conn.ProcessInfo.PackageNames,
		}
	}
	return libboxConn
}

func systemProxyStatusFromGRPC(status *daemon.SystemProxyStatus) *SystemProxyStatus {
	if status == nil {
		return nil
	}
	return &SystemProxyStatus{
		Available: status.Available,
		Enabled:   status.Enabled,
	}
}

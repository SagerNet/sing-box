package libbox

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/sagernet/sing-box/daemon"
)

const (
	ConnectionStateAll = iota
	ConnectionStateActive
	ConnectionStateClosed
)

const (
	ConnectionSortByDate = iota
	ConnectionSortByTraffic
	ConnectionSortByTrafficTotal
)

const closedConnectionMaxAge = int64(5 * time.Minute / time.Millisecond)

type ConnectionEvents struct {
	batch *daemon.ConnectionEvents
}

type Connections struct {
	connections map[string]*Connection
}

func NewConnections() *Connections {
	return &Connections{
		connections: make(map[string]*Connection),
	}
}

func (c *Connections) ApplyEvents(events *ConnectionEvents) {
	if events == nil || events.batch == nil {
		return
	}
	if events.batch.Reset_ {
		clear(c.connections)
	}
	for _, event := range events.batch.Events {
		if event == nil {
			continue
		}
		switch event.Type {
		case daemon.ConnectionEventType_CONNECTION_EVENT_NEW:
			if event.Connection != nil {
				c.connections[event.Id] = connectionFromGRPC(event.Connection)
			}
		case daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE:
			if conn := c.connections[event.Id]; conn != nil {
				conn.Uplink = event.UplinkDelta
				conn.Downlink = event.DownlinkDelta
				conn.UplinkTotal += event.UplinkDelta
				conn.DownlinkTotal += event.DownlinkDelta
			}
		case daemon.ConnectionEventType_CONNECTION_EVENT_CLOSED:
			conn := c.connections[event.Id]
			if event.Connection != nil {
				conn = connectionFromGRPC(event.Connection)
				c.connections[event.Id] = conn
			}
			if conn != nil {
				conn.ClosedAt = event.ClosedAt
				conn.Uplink = 0
				conn.Downlink = 0
			}
		}
	}
	cutoff := time.Now().UnixMilli() - closedConnectionMaxAge
	for id, conn := range c.connections {
		if conn.ClosedAt != 0 && conn.ClosedAt < cutoff {
			delete(c.connections, id)
		}
	}
}

func (c *Connections) Get(id string) Connection {
	if conn := c.connections[id]; conn != nil {
		return *conn
	}
	return Connection{}
}

type ConnectionPage struct {
	Items     []Connection
	Total     int32
	HasActive bool
}

func (c *Connections) Query(state, order int32, search string, limit int32) ConnectionPage {
	compare := compareDate
	switch order {
	case ConnectionSortByTraffic:
		compare = compareTraffic
	case ConnectionSortByTrafficTotal:
		compare = compareTrafficTotal
	}
	terms := strings.Fields(strings.ToLower(search))
	var page ConnectionPage
	var matched []*Connection
	for _, conn := range c.connections {
		if conn.OutboundType == "dns" {
			continue
		}
		active := conn.ClosedAt == 0
		if active {
			page.HasActive = true
		}
		if state == ConnectionStateActive && !active || state == ConnectionStateClosed && active {
			continue
		}
		if conn.matches(terms) {
			matched = append(matched, conn)
		}
	}
	slices.SortFunc(matched, compare)
	page.Total = int32(len(matched))
	if limit > 0 && page.Total > limit {
		matched = matched[:limit]
	}
	page.Items = make([]Connection, len(matched))
	for i, conn := range matched {
		page.Items[i] = *conn
	}
	return page
}

func compareDate(a, b *Connection) int {
	if a.CreatedAt != b.CreatedAt {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	}
	return strings.Compare(b.ID, a.ID)
}

func compareTraffic(a, b *Connection) int {
	x, y := a.Uplink+a.Downlink, b.Uplink+b.Downlink
	if x != y {
		return cmp.Compare(y, x)
	}
	return strings.Compare(b.ID, a.ID)
}

func compareTrafficTotal(a, b *Connection) int {
	x, y := a.UplinkTotal+a.DownlinkTotal, b.UplinkTotal+b.DownlinkTotal
	if x != y {
		return cmp.Compare(y, x)
	}
	return strings.Compare(b.ID, a.ID)
}

func (c *Connection) matches(terms []string) bool {
	for _, term := range terms {
		if !c.matchesTerm(term) {
			return false
		}
	}
	return true
}

func (c *Connection) matchesTerm(term string) bool {
	if field, value, ok := strings.Cut(term, ":"); ok {
		switch field {
		case "network":
			return strings.EqualFold(c.Network, value)
		case "protocol":
			return strings.EqualFold(c.Protocol, value)
		case "inbound":
			return containsFold(c.Inbound, value)
		case "inbound.type":
			return strings.EqualFold(c.InboundType, value)
		case "source":
			return containsFold(c.Source, value)
		case "destination":
			return containsFold(c.Destination, value)
		case "domain":
			return containsFold(c.Domain, value)
		case "user":
			return containsFold(c.User, value)
		case "rule":
			return containsFold(c.Rule, value)
		case "outbound":
			return containsFold(c.Outbound, value)
		case "outbound.type":
			return strings.EqualFold(c.OutboundType, value)
		case "chain":
			return anyContainsFold(c.Chain, value)
		case "process":
			return containsFold(c.ProcessInfo.ProcessPath, value)
		case "package":
			return anyContainsFold(c.ProcessInfo.PackageNames, value)
		}
	}
	return containsFold(c.Destination, term) || containsFold(c.DisplayDestination, term) ||
		containsFold(c.Domain, term) || containsFold(c.Source, term) ||
		containsFold(c.Outbound, term) || containsFold(c.Rule, term) ||
		containsFold(c.ProcessInfo.ProcessPath, term) || anyContainsFold(c.ProcessInfo.PackageNames, term)
}

func containsFold(text, lower string) bool {
	return strings.Contains(strings.ToLower(text), lower)
}

func anyContainsFold(texts []string, lower string) bool {
	for _, text := range texts {
		if containsFold(text, lower) {
			return true
		}
	}
	return false
}

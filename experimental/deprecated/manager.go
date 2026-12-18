package deprecated

import (
	"context"
	"slices"
	"sync"

	"github.com/sagernet/sing/service"
)

type Manager interface {
	ReportDeprecated(feature Note)
}

func Report(ctx context.Context, feature Note) {
	manager := service.FromContext[Manager](ctx)
	if manager == nil {
		return
	}
	manager.ReportDeprecated(feature)
}

type collector struct {
	upstream Manager
	access   sync.Mutex
	notes    []Note
	taken    bool
}

func ContextWithCollector(ctx context.Context) context.Context {
	return service.ContextWith[Manager](ctx, &collector{upstream: service.FromContext[Manager](ctx)})
}

func (c *collector) ReportDeprecated(feature Note) {
	if c.upstream != nil {
		c.upstream.ReportDeprecated(feature)
	}
	c.access.Lock()
	defer c.access.Unlock()
	if !c.taken && !slices.Contains(c.notes, feature) {
		c.notes = append(c.notes, feature)
	}
}

func Take(ctx context.Context) []Note {
	c, loaded := service.FromContext[Manager](ctx).(*collector)
	if !loaded {
		return nil
	}
	c.access.Lock()
	defer c.access.Unlock()
	notes := c.notes
	c.notes = nil
	c.taken = true
	return notes
}

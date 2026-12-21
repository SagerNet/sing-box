package outbound

import (
	"context"
	"os"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ adapter.OutboundManager = (*Manager)(nil)

type Manager struct {
	registry         adapter.OutboundRegistry
	endpointRegistry adapter.EndpointRegistry
	defaultReference option.OutboundReference
	references       map[referenceKey]*referenceBinding
	pending          []*referenceBinding
	access           sync.RWMutex
	outbounds        []adapter.Outbound
	outboundByTag    map[string]adapter.Outbound
	firstOutbound    adapter.Outbound
	defaultOutbound  adapter.Outbound
	sortedOutbounds  []adapter.Outbound
}

func NewManager(registry adapter.OutboundRegistry, endpointRegistry adapter.EndpointRegistry, defaultReference option.OutboundReference) *Manager {
	return &Manager{
		registry:         registry,
		endpointRegistry: endpointRegistry,
		defaultReference: defaultReference,
		references:       make(map[referenceKey]*referenceBinding),
		outboundByTag:    make(map[string]adapter.Outbound),
	}
}

func (m *Manager) Initialize(defaultOutboundFallback func() (adapter.Outbound, error)) error {
	m.access.Lock()
	defer m.access.Unlock()
	defaultTag := m.defaultReference.Tag
	if len(m.defaultReference.Parameters) > 0 {
		m.registerReference(m.defaultReference, &defaultTag)
	}
	if defaultTag == "" {
		if m.firstOutbound != nil {
			m.defaultOutbound = m.firstOutbound
		} else {
			directOutbound, err := defaultOutboundFallback()
			if err != nil {
				return E.Cause(err, "create direct outbound for fallback")
			}
			if _, loaded := m.outboundByTag[directOutbound.Tag()]; loaded {
				return E.New("duplicate outbound tag: ", directOutbound.Tag())
			}
			m.outbounds = append(m.outbounds, directOutbound)
			m.outboundByTag[directOutbound.Tag()] = directOutbound
			m.defaultOutbound = directOutbound
		}
	}
	if len(m.pending) > 0 {
		err := m.resolveReferences()
		if err != nil {
			return err
		}
	}
	if defaultTag != "" {
		defaultOutbound, loaded := m.outboundByTag[defaultTag]
		if !loaded {
			return E.New("default outbound not found: ", defaultTag)
		}
		m.defaultOutbound = defaultOutbound
	}
	sortedOutbounds, err := sortOutbounds(m.outbounds)
	if err != nil {
		return err
	}
	m.sortedOutbounds = sortedOutbounds
	return nil
}

func (m *Manager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	m.access.RLock()
	sortedOutbounds := m.sortedOutbounds
	m.access.RUnlock()
	for _, outbound := range sortedOutbounds {
		lifecycle, isLifecycle := outbound.(adapter.Lifecycle)
		if !isLifecycle {
			continue
		}
		prefix := "outbound/"
		if _, isEndpoint := outbound.(adapter.Endpoint); isEndpoint {
			prefix = "endpoint/"
		}
		name := prefix + outbound.Type() + "[" + outbound.Tag() + "]"
		err := scope.Start(name, lifecycle, stage)
		if err != nil {
			return err
		}
	}
	return nil
}

func sortOutbounds(outbounds []adapter.Outbound) ([]adapter.Outbound, error) {
	sortedOutbounds := make([]adapter.Outbound, 0, len(outbounds))
	sorted := make(map[string]bool)
	for {
		canContinue := false
	sortOne:
		for _, outboundToSort := range outbounds {
			outboundTag := outboundToSort.Tag()
			if sorted[outboundTag] {
				continue
			}
			dependencies := outboundToSort.Dependencies()
			for _, dependency := range dependencies {
				if !sorted[dependency] {
					continue sortOne
				}
			}
			sorted[outboundTag] = true
			canContinue = true
			sortedOutbounds = append(sortedOutbounds, outboundToSort)
		}
		if len(sorted) == len(outbounds) {
			break
		}
		if canContinue {
			continue
		}
		currentOutbound := common.Find(outbounds, func(it adapter.Outbound) bool {
			return !sorted[it.Tag()]
		})
		var lintOutbound func(oTree []string, oCurrent adapter.Outbound) error
		lintOutbound = func(oTree []string, oCurrent adapter.Outbound) error {
			problemOutboundTag := common.Find(oCurrent.Dependencies(), func(it string) bool {
				return !sorted[it]
			})
			if common.Contains(oTree, problemOutboundTag) {
				return E.New("circular outbound dependency: ", strings.Join(oTree, " -> "), " -> ", problemOutboundTag)
			}
			problemOutbound := common.Find(outbounds, func(it adapter.Outbound) bool {
				return it.Tag() == problemOutboundTag
			})
			if problemOutbound == nil {
				return E.New("dependency[", problemOutboundTag, "] not found for outbound[", oCurrent.Tag(), "]")
			}
			return lintOutbound(append(oTree, problemOutboundTag), problemOutbound)
		}
		return nil, lintOutbound([]string{currentOutbound.Tag()}, currentOutbound)
	}
	return sortedOutbounds, nil
}

func (m *Manager) Outbounds() []adapter.Outbound {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.outbounds
}

func (m *Manager) Outbound(tag string) (adapter.Outbound, bool) {
	m.access.RLock()
	defer m.access.RUnlock()
	outbound, found := m.outboundByTag[tag]
	return outbound, found
}

func (m *Manager) Default() adapter.Outbound {
	m.access.RLock()
	defer m.access.RUnlock()
	return m.defaultOutbound
}

func (m *Manager) Create(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, outboundType string, options any) error {
	if tag == "" {
		return os.ErrInvalid
	}
	outbound, err := m.registry.CreateOutbound(ctx, router, logger, tag, outboundType, options)
	if err != nil {
		return err
	}
	return m.add(tag, outbound, false)
}

func (m *Manager) CreateEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, endpointType string, options any) error {
	if tag == "" {
		return os.ErrInvalid
	}
	endpoint, err := m.endpointRegistry.Create(ctx, router, logger, tag, endpointType, options)
	if err != nil {
		return err
	}
	return m.add(tag, endpoint, true)
}

func (m *Manager) add(tag string, outbound adapter.Outbound, isEndpoint bool) error {
	m.access.Lock()
	defer m.access.Unlock()
	if _, loaded := m.outboundByTag[tag]; loaded {
		if isEndpoint {
			return E.New("duplicate endpoint tag: ", tag)
		}
		return E.New("duplicate outbound tag: ", tag)
	}
	m.outbounds = append(m.outbounds, outbound)
	m.outboundByTag[tag] = outbound
	if !isEndpoint && m.firstOutbound == nil {
		m.firstOutbound = outbound
	}
	return nil
}

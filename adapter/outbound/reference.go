package outbound

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

type referenceKey struct {
	tag        string
	parameters string
}

type referenceBinding struct {
	reference option.OutboundReference
	targets   []*string
	resolved  string
}

func (m *Manager) BindReference(reference option.OutboundReference, tag *string) error {
	if len(reference.Parameters) == 0 {
		if tag != nil {
			*tag = reference.Tag
		}
		return nil
	}
	m.access.Lock()
	defer m.access.Unlock()
	if m.sortedOutbounds == nil {
		m.registerReference(reference, tag)
		return nil
	}
	binding := m.references[referenceKey{reference.Tag, string(reference.Parameters)}]
	if binding == nil {
		return E.New("unregistered outbound reference: ", reference.Tag)
	}
	if tag != nil {
		*tag = binding.resolved
	}
	return nil
}

func (m *Manager) registerReference(reference option.OutboundReference, tag *string) {
	key := referenceKey{reference.Tag, string(reference.Parameters)}
	binding := m.references[key]
	if binding == nil {
		binding = &referenceBinding{reference: reference}
		m.references[key] = binding
		m.pending = append(m.pending, binding)
	}
	if tag != nil {
		binding.targets = append(binding.targets, tag)
	}
}

func (m *Manager) resolveReferences() error {
	derived := make([]adapter.Outbound, 0, len(m.pending))
	names := make(map[string]bool, len(m.pending))
	for _, binding := range m.pending {
		reference := binding.reference
		base, loaded := m.outboundByTag[reference.Tag]
		if !loaded {
			return E.New("outbound not found: ", reference.Tag)
		}
		if _, isGroup := base.(adapter.OutboundGroup); isGroup {
			return E.New("outbound group[", reference.Tag, "] does not support parameters")
		}
		provider, supported := base.(adapter.ParameterizedOutbound)
		if !supported {
			return E.New("outbound/", base.Type(), "[", reference.Tag, "] does not support parameters")
		}
		outbound, err := provider.DeriveOutbound(reference.Parameters)
		if err != nil {
			return E.Cause(err, "derive outbound/", base.Type(), "[", reference.Tag, "]")
		}
		tag := outbound.Tag()
		if tag == "" {
			return E.New("empty derived outbound tag for ", reference.Tag)
		}
		if outbound != base {
			if _, exists := m.outboundByTag[tag]; exists || names[tag] {
				return E.New("duplicate derived outbound tag: ", tag)
			}
			derived = append(derived, outbound)
		}
		names[tag] = true
		binding.resolved = tag
		for _, target := range binding.targets {
			*target = tag
		}
		binding.targets = nil
	}
	m.pending = nil
	for _, outbound := range m.outbounds {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			continue
		}
		seen := make(map[string]bool)
		for _, tag := range group.All() {
			if !names[tag] {
				continue
			}
			if seen[tag] {
				return E.New("duplicate tag in outbound group[", group.Tag(), "]: ", tag)
			}
			seen[tag] = true
		}
	}
	for _, outbound := range derived {
		m.outbounds = append(m.outbounds, outbound)
		m.outboundByTag[outbound.Tag()] = outbound
	}
	return nil
}

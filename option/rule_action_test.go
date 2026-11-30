package option

import (
	"context"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type testDeprecatedManager struct {
	notes []deprecated.Note
}

func (m *testDeprecatedManager) ReportDeprecated(feature deprecated.Note) {
	m.notes = append(m.notes, feature)
}

func TestDNSRuleActionRespondUnmarshalJSON(t *testing.T) {
	t.Parallel()

	var action DNSRuleAction
	err := json.UnmarshalContext(context.Background(), []byte(`{"action":"respond"}`), &action)
	require.NoError(t, err)
	require.Equal(t, C.RuleActionTypeRespond, action.Action)
	require.Equal(t, DNSRouteActionOptions{}, action.RouteOptions)
}

func TestDNSRuleActionRespondRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	var action DNSRuleAction
	err := json.UnmarshalContext(context.Background(), []byte(`{"action":"respond","disable_cache":true}`), &action)
	require.ErrorContains(t, err, "unknown field")
}

func TestRouteOptionsActionRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	var rule Rule
	err := json.UnmarshalContext(context.Background(), []byte(`{"domain":["example.com"],"action":"route-options","fallback_network_type":["cellular"]}`), &rule)
	require.ErrorContains(t, err, "unknown field")

	var dnsRule DNSRule
	err = json.UnmarshalContext(context.Background(), []byte(`{"domain":["example.com"],"action":"route-options","unknown_field":true}`), &dnsRule)
	require.ErrorContains(t, err, "unknown field")

	err = json.UnmarshalContext(context.Background(), []byte(`{"domain":["example.com"],"action":"reject","unknown_field":true}`), &rule)
	require.ErrorContains(t, err, "unknown field")
}

func TestRouteOptionsFallbackDelayCompatAndDeprecation(t *testing.T) {
	t.Parallel()

	manager := &testDeprecatedManager{}
	ctx := service.ContextWith[deprecated.Manager](context.Background(), manager)

	var stringRule Rule
	err := json.UnmarshalContext(ctx, []byte(`{"domain":["example.com"],"action":"route-options","fallback_delay":"300ms"}`), &stringRule)
	require.NoError(t, err)
	require.Equal(t, FallbackDelayCompat(300*time.Millisecond), stringRule.DefaultOptions.RouteOptionsOptions.FallbackDelay)
	require.Empty(t, manager.notes)

	var numericRule Rule
	err = json.UnmarshalContext(ctx, []byte(`{"domain":["example.com"],"action":"route-options","fallback_delay":300000000}`), &numericRule)
	require.NoError(t, err)
	require.Equal(t, FallbackDelayCompat(300*time.Millisecond), numericRule.DefaultOptions.RouteOptionsOptions.FallbackDelay)
	require.Equal(t, []deprecated.Note{deprecated.OptionLegacyRouteOptionsFallbackDelay}, manager.notes)
}

package aigateway

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIncrementCounters_AccumulatesMatchingOrgAndAliasPolicies(t *testing.T) {
	meter := newMockQuotaMeter()
	orgTPM := &domain.LlmQuotaPolicy{ID: "q-org", OrganizationID: "org-1", Scope: domain.QuotaScopeOrganization, LimitType: domain.LimitTypeTPM, Status: domain.QuotaStatusActive}
	aliasCost := &domain.LlmQuotaPolicy{ID: "q-cost", OrganizationID: "org-1", Scope: domain.QuotaScopeAlias, ScopeRef: strPtr("gpt-4"), LimitType: domain.LimitTypeCost, Status: domain.QuotaStatusActive}
	otherAlias := &domain.LlmQuotaPolicy{ID: "q-other", OrganizationID: "org-1", Scope: domain.QuotaScopeAlias, ScopeRef: strPtr("other"), LimitType: domain.LimitTypeTPM, Status: domain.QuotaStatusActive}
	rpm := &domain.LlmQuotaPolicy{ID: "q-rpm", OrganizationID: "org-1", Scope: domain.QuotaScopeOrganization, LimitType: domain.LimitTypeRPM, Status: domain.QuotaStatusActive}
	quotas := &fakeQuotaListRepo{policies: []*domain.LlmQuotaPolicy{orgTPM, aliasCost, otherAlias, rpm}}
	svc := quotaTestService(meter, quotas)
	svc.Prices = &mockPriceRepo{pv: &domain.LlmPriceVersion{InputPricePer1M: 10, OutputPricePer1M: 30}}
	key := quotaTestKey()
	res := &domain.RouteResolution{Model: &domain.LlmModel{ID: "model-1"}}
	resp := &domain.CanonicalResponse{InputTokens: 100000, OutputTokens: 50000}

	require.NoError(t, svc.incrementCounters(context.Background(), key, "gpt-4", res, resp))
	tpmKey := buildQuotaKey(orgTPM, svc.Clock.Now())
	costKey := buildQuotaKey(aliasCost, svc.Clock.Now())
	assert.Equal(t, int64(150000), meter.counters[tpmKey])
	// 100k*10/1M + 50k*30/1M = 2.5 USD = 250 cents.
	assert.Equal(t, int64(250), meter.counters[costKey])
	assert.Zero(t, meter.counters[buildQuotaKey(otherAlias, svc.Clock.Now())])
	assert.Zero(t, meter.counters[buildQuotaKey(rpm, svc.Clock.Now())], "RPM is pre-charged only")
}

func TestEnforceQuota_CostPolicyReadsCentsAsMajorUnits(t *testing.T) {
	meter := newMockQuotaMeter()
	p := &domain.LlmQuotaPolicy{
		ID: "q-cost", OrganizationID: "org-1", Scope: domain.QuotaScopeOrganization,
		LimitType: domain.LimitTypeCost, LimitValue: 2.5, Status: domain.QuotaStatusActive,
	}
	svc := quotaTestService(meter, &fakeQuotaListRepo{policies: []*domain.LlmQuotaPolicy{p}})
	meter.counters[buildQuotaKey(p, svc.Clock.Now())] = 249
	require.NoError(t, svc.enforceQuota(context.Background(), quotaTestKey(), "gpt-4", makeValidReq()))
	meter.counters[buildQuotaKey(p, svc.Clock.Now())] = 250
	assert.Error(t, svc.enforceQuota(context.Background(), quotaTestKey(), "gpt-4", makeValidReq()))
}

func TestIncrementCounters_PolicyListFailurePropagates(t *testing.T) {
	meter := newMockQuotaMeter()
	svc := quotaTestService(meter, &fakeQuotaListRepo{listErr: assert.AnError})
	err := svc.incrementCounters(context.Background(), quotaTestKey(), "gpt-4", nil, &domain.CanonicalResponse{InputTokens: 10})
	require.Error(t, err)
}

func TestQuotaPolicyCostWindowIsMonthly(t *testing.T) {
	p := &domain.LlmQuotaPolicy{OrganizationID: "org-1", Scope: domain.QuotaScopeOrganization, LimitType: domain.LimitTypeCost}
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	assert.Contains(t, buildQuotaKey(p, now), "2026-10")
}

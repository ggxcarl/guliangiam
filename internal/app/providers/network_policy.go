package providers

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	platformconfig "github.com/guliangiam/guliangiam/internal/platform/config"
	platformssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

// providerProbeAllowlist is intentionally limited to loopback and RFC1918.
// Link-local metadata, CGNAT, documentation ranges, multicast and other dangerous
// ranges remain blocked by ssrf.IsSafeIP even when the deployment exception is on.
var providerProbeAllowlist = []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7"}

// ProviderNetworkPolicy controls the deliberate self-hosted exception for
// administrator-triggered connectivity probes. Zero value is strict: private
// targets are blocked and no audit is emitted.
type ProviderNetworkPolicy struct {
	AllowPrivateTargets bool
	// IDVAllowedEndpointHosts permits endpoint host changes that reuse stored
	// credentials. Matching is exact and case-insensitive; no subdomain or CIDR
	// wildcard is accepted.
	IDVAllowedEndpointHosts []string
}

func defaultProviderNetworkPolicy() ProviderNetworkPolicy {
	return ProviderNetworkPolicy{
		AllowPrivateTargets:     platformconfig.ProviderAllowPrivateTargets(),
		IDVAllowedEndpointHosts: platformconfig.IDVAllowedEndpointHosts(),
	}
}

func (p ProviderNetworkPolicy) probeClient(timeout time.Duration) *http.Client {
	if p.AllowPrivateTargets {
		return platformssrf.SafeHTTPClientWithAllowlist(timeout, providerProbeAllowlist)
	}
	return platformssrf.SafeHTTPClient(timeout)
}

func (p ProviderNetworkPolicy) probeDialAllowlist() []string {
	if p.AllowPrivateTargets {
		return providerProbeAllowlist
	}
	return nil
}

// privateProbeEvent contains only non-secret target evidence. The full URL
// is deliberately excluded because provider URLs may carry query credentials.
type privateProbeEvent struct {
	ProviderID     string
	OrganizationID string
	Family         string
	EndpointHost   string
}

type privateProbeCollectorKey struct{}

func withPrivateProbeCollector(ctx context.Context) (context.Context, *[]privateProbeEvent) {
	events := &[]privateProbeEvent{}
	return context.WithValue(ctx, privateProbeCollectorKey{}, events), events
}

func (p ProviderNetworkPolicy) auditPrivateProbe(ctx context.Context, providerID, organizationID, family, endpoint string) {
	if !p.AllowPrivateTargets {
		return
	}
	event := privateProbeEvent{
		ProviderID: providerID, OrganizationID: organizationID,
		Family: family, EndpointHost: safeEndpointHost(endpoint),
	}
	slog.WarnContext(ctx, "provider.private_probe.allowed",
		"provider_id", event.ProviderID,
		"organization_id", event.OrganizationID,
		"family", event.Family,
		"endpoint_host", event.EndpointHost,
		"policy", "PROVIDER_ALLOW_PRIVATE_TARGETS=true",
	)
	// UnifiedService attaches a collector around each administrator-triggered
	// test. Persisting through the same transaction as the provider read makes
	// the warning queryable in the audit chain instead of leaving it only in
	// ephemeral process logs.
	if events, ok := ctx.Value(privateProbeCollectorKey{}).(*[]privateProbeEvent); ok && events != nil {
		*events = append(*events, event)
	}
}

func safeEndpointHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if parsed, err := url.Parse(raw); err == nil {
		return parsed.Host
	}
	return ""
}

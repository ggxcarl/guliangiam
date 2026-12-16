package providers

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/guliangiam/guliangiam/internal/platform/smtpclient"
	platformssrf "github.com/guliangiam/guliangiam/internal/platform/ssrf"
)

var dialSMTPContext = dialProviderSMTPWithPolicy

func dialProviderSMTPWithPolicy(ctx context.Context, host string, port int, config *tls.Config, network ProviderNetworkPolicy) (*smtp.Client, error) {
	// The strict default rejects private/loopback relays. Self-hosted deployments
	// can explicitly opt in through PROVIDER_ALLOW_PRIVATE_TARGETS; metadata and
	// other dangerous ranges stay blocked. This policy is scoped to the
	// administrator-triggered connection test; mail sending is unchanged.
	dialer := func(ctx context.Context, networkName, address string) (net.Conn, error) {
		return platformssrf.SafeDialContext(ctx, networkName, address, 10*time.Second, network.probeDialAllowlist())
	}
	return smtpclient.DialContextWithDialer(ctx, host, port, config, dialer)
}

// TestConnectionResult contains the result of a provider connection test.
type TestConnectionResult struct {
	ProviderID string `json:"providerId,omitempty"`
	Connected  bool   `json:"connected"`
	Error      string `json:"error,omitempty"`
	LatencyMs  int64  `json:"latencyMs,omitempty"`
	StatusCode int    `json:"statusCode,omitempty"`
}

// TestConnection runs the family strategy and records its outcome in the same
// transaction as the lifecycle transition and audit/outbox event. The provider
// row is resolved through a tenant-scoped repository read before the strategy
// runs.
func (s Service) TestConnection(ctx context.Context, id, organizationID, actorID string) (*TestConnectionResult, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	return s.unified().TestConnection(ctx, id, "", organizationID, actorID)
}

// testEmailConnection tests SMTP connectivity by dialing the mail server and attempting
// to start a TLS session. It does not send an actual email.
func testEmailConnection(ctx context.Context, p *domain.Provider) (*TestConnectionResult, error) {
	return testEmailConnectionWithPolicy(ctx, p, ProviderNetworkPolicy{})
}

func testEmailConnectionWithPolicy(ctx context.Context, p *domain.Provider, network ProviderNetworkPolicy) (*TestConnectionResult, error) {
	if p.Host == "" {
		return &TestConnectionResult{Connected: false, Error: "SMTP host is required"}, nil
	}

	addr := fmt.Sprintf("%s:%d", p.Host, p.Port)
	if p.Port == 0 {
		addr = fmt.Sprintf("%s:25", p.Host)
	}

	client, err := dialSMTPContext(ctx, p.Host, p.Port, nil, network)
	if err != nil {
		return &TestConnectionResult{
			Connected: false,
			Error:     fmt.Sprintf("failed to connect to SMTP server %s: %v", addr, err),
		}, nil
	}
	defer client.Close()

	// Attempt authentication if credentials are provided
	if p.Admin != "" && p.Password != "" {
		auth := smtp.PlainAuth("", p.Admin, p.Password, p.Host)
		if err := client.Auth(auth); err != nil {
			return &TestConnectionResult{
				Connected: false,
				Error:     fmt.Sprintf("SMTP authentication failed: %v", err),
			}, nil
		}
	}

	return &TestConnectionResult{Connected: true}, nil
}

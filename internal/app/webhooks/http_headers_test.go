package webhooks

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	eventdomain "github.com/guliangiam/guliangiam/internal/domain/webhookevents"
	domain "github.com/guliangiam/guliangiam/internal/domain/webhooks"
	"github.com/stretchr/testify/require"
)

const webhookHeaderTestMask = "******"

func TestWebhookDetailMasksCredentialHeaders(t *testing.T) {
	secrets := map[string]string{
		"authorization":       "Bearer wh-authorization-secret",
		"Proxy-Authorization": "Basic d2g6cHJveHktc2VjcmV0",
		"x-api-key":           "wh-x-api-key-secret",
		"X-Auth-Token":        "wh-x-auth-token-secret",
		"x-access-token":      "wh-x-access-token-secret",
		"api-key":             "wh-api-key-secret",
		"apikey":              "wh-apikey-secret",
		"  X-Api-Key  ":       "wh-spaced-api-key-secret",
	}
	headers := map[string]string{"X-Tenant": "acme"}
	for name, value := range secrets {
		headers[name] = value
	}
	encodedHeaders, err := json.Marshal(headers)
	require.NoError(t, err)
	storedHeaders := string(encodedHeaders)
	w := &domain.Webhook{
		ID: "wh-1", OrganizationID: "org-1", Name: "hook",
		Headers:       storedHeaders,
		CustomHeaders: `{"Authorization":"Bearer wh-custom-secret","X-Trace":"trace-1"}`,
	}

	detail := toDetail(w)
	for _, value := range secrets {
		require.NotContains(t, detail.Headers, value)
	}
	var maskedHeaders map[string]string
	require.NoError(t, json.Unmarshal([]byte(detail.Headers), &maskedHeaders))
	for name := range secrets {
		require.Equal(t, webhookHeaderTestMask, maskedHeaders[name], name)
	}
	require.Equal(t, "acme", maskedHeaders["X-Tenant"])
	require.NotContains(t, detail.CustomHeaders, "wh-custom-secret")
	require.Contains(t, detail.CustomHeaders, "trace-1")

	responseJSON, err := json.Marshal(detail)
	require.NoError(t, err)
	for _, value := range secrets {
		require.NotContains(t, string(responseJSON), value)
	}
	require.NotContains(t, string(responseJSON), "wh-custom-secret")
	require.Equal(t, storedHeaders, w.Headers, "read masking must not mutate stored/outbound values")

	delivery := &DeliveryOutboxHandler{}
	outbound := delivery.buildDeliveryHeaders(context.Background(), w, &eventdomain.WebhookEvent{ID: "evt-1", EventType: "user.created"})
	require.Equal(t, "Bearer wh-authorization-secret", outbound["authorization"])
}

func TestWebhookDetailTreatsLegacyAndMalformedHeaderStructuresSafely(t *testing.T) {
	t.Run("legacy array masks credential entries and keeps non-secret entries", func(t *testing.T) {
		w := &domain.Webhook{CustomHeaders: `[{"name":"Authorization","value":"Bearer wh-array-secret"},{"name":"X-Tenant","value":"acme"}]`}
		detail := toDetail(w)
		require.NotContains(t, detail.CustomHeaders, "wh-array-secret")
		var entries []map[string]any
		require.NoError(t, json.Unmarshal([]byte(detail.CustomHeaders), &entries))
		require.Len(t, entries, 2)
		require.Equal(t, webhookHeaderTestMask, entries[0]["value"])
		require.Equal(t, "acme", entries[1]["value"])
	})

	t.Run("array mask echo and object normalization preserve the secret", func(t *testing.T) {
		stored := `[{"name":"Authorization","value":"Bearer wh-array-secret"},{"name":"X-Tenant","value":"acme"}]`
		masked := maskWebhookHeaderBlob(stored)
		require.NotContains(t, masked, "wh-array-secret")
		echo := masked
		require.JSONEq(t, stored, *mergeWebhookHeaderSecrets(&echo, stored))

		normalized := `{"Authorization":"******","X-Tenant":"acme"}`
		require.JSONEq(t, `{"Authorization":"Bearer wh-array-secret","X-Tenant":"acme"}`,
			*mergeWebhookHeaderSecrets(&normalized, stored))
	})

	t.Run("malformed blob is wholly masked", func(t *testing.T) {
		w := &domain.Webhook{CustomHeaders: "Authorization: Bearer wh-malformed-secret"}
		detail := toDetail(w)
		require.Equal(t, webhookHeaderTestMask, detail.CustomHeaders)
		require.NotContains(t, detail.CustomHeaders, "wh-malformed-secret")
	})
}

func TestPatchWebhookLegacyHeaderEchoCompatibility(t *testing.T) {
	newService := func(stored string) (*mockWebhookRepo, Service) {
		repo := &mockWebhookRepo{webhooks: []*domain.Webhook{{
			ID: "wh-1", OrganizationID: "org-1", Name: "hook", Revision: 1, Headers: stored,
		}}}
		return repo, Service{Clock: fakeClock{fixedTime: time.Now()}, UOW: &testUnitOfWork{webhookRepo: repo, eventRepo: &mockEventRepo{}}}
	}

	t.Run("unchanged masked legacy array is accepted", func(t *testing.T) {
		stored := `[{"name":"Authorization","value":"Bearer wh-array-secret"},{"name":"X-Tenant","value":"acme"}]`
		repo, svc := newService(stored)
		echo := maskWebhookHeaderBlob(stored)
		require.NoError(t, svc.PatchWebhook(context.Background(), "org-1", PatchWebhookCommand{ID: "wh-1", Headers: &echo}))
		require.JSONEq(t, stored, repo.webhooks[0].Headers)
	})

	t.Run("a new array is still rejected for an object-backed record", func(t *testing.T) {
		repo, svc := newService(`{"Authorization":"Bearer wh-stored-secret"}`)
		submitted := `[{"name":"X-Tenant","value":"acme"}]`
		err := svc.PatchWebhook(context.Background(), "org-1", PatchWebhookCommand{ID: "wh-1", Headers: &submitted})
		assertUnprocessableEntity(t, err)
		require.Equal(t, int64(1), repo.webhooks[0].Revision)
	})

	t.Run("whole mask preserves malformed legacy blob during another edit", func(t *testing.T) {
		stored := `Authorization: Bearer wh-malformed-secret`
		repo, svc := newService(stored)
		echo := webhookHTTPHeaderMask
		displayName := "renamed"
		require.NoError(t, svc.PatchWebhook(context.Background(), "org-1", PatchWebhookCommand{
			ID: "wh-1", Headers: &echo, DisplayName: &displayName,
		}))
		require.Equal(t, stored, repo.webhooks[0].Headers)
		require.Equal(t, displayName, repo.webhooks[0].DisplayName)
	})
}

func TestPatchWebhookHeaderSecretPreservationRotationAndClear(t *testing.T) {
	storedHeaders := `{"Authorization":"Bearer wh-stored-secret","X-Tenant":"acme"}`
	storedCustomHeaders := `{"X-API-Key":"wh-stored-api-key","X-Trace":"trace-1"}`
	tests := []struct {
		name          string
		headers       string
		customHeaders string
		wantHeaders   string
		wantCustom    string
	}{
		{
			name:          "mask echo preserves secrets",
			headers:       `{"Authorization":"******","X-Tenant":"acme"}`,
			customHeaders: `{"X-API-Key":"******","X-Trace":"trace-1"}`,
			wantHeaders:   storedHeaders,
			wantCustom:    storedCustomHeaders,
		},
		{
			name:          "empty sensitive values preserve secrets and omitted keys are removed",
			headers:       `{"Authorization":""}`,
			customHeaders: `{"X-API-Key":""}`,
			wantHeaders:   `{"Authorization":"Bearer wh-stored-secret"}`,
			wantCustom:    `{"X-API-Key":"wh-stored-api-key"}`,
		},
		{
			name:          "blank whole values preserve the stored blobs",
			headers:       "",
			customHeaders: "",
			wantHeaders:   storedHeaders,
			wantCustom:    storedCustomHeaders,
		},
		{
			name:          "new values rotate",
			headers:       `{"Authorization":"Bearer wh-rotated-secret"}`,
			customHeaders: `{"X-API-Key":"wh-rotated-api-key"}`,
			wantHeaders:   `{"Authorization":"Bearer wh-rotated-secret"}`,
			wantCustom:    `{"X-API-Key":"wh-rotated-api-key"}`,
		},
		{
			name:          "empty objects explicitly clear all headers",
			headers:       `{}`,
			customHeaders: `{}`,
			wantHeaders:   `{}`,
			wantCustom:    `{}`,
		},
		{
			name:          "omitting a sensitive key removes it",
			headers:       `{"X-Tenant":"acme"}`,
			customHeaders: `{"X-Trace":"trace-1"}`,
			wantHeaders:   `{"X-Tenant":"acme"}`,
			wantCustom:    `{"X-Trace":"trace-1"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			repo := &mockWebhookRepo{webhooks: []*domain.Webhook{{
				ID: "wh-1", OrganizationID: "org-1", Name: "hook", Revision: 1,
				Headers: storedHeaders, CustomHeaders: storedCustomHeaders,
			}}}
			svc := Service{Clock: fakeClock{fixedTime: now}, UOW: &testUnitOfWork{webhookRepo: repo, eventRepo: &mockEventRepo{}}}
			err := svc.PatchWebhook(context.Background(), "org-1", PatchWebhookCommand{
				ID: "wh-1", Headers: &tc.headers, CustomHeaders: &tc.customHeaders,
			})
			require.NoError(t, err)
			require.JSONEq(t, tc.wantHeaders, repo.webhooks[0].Headers)
			require.JSONEq(t, tc.wantCustom, repo.webhooks[0].CustomHeaders)
		})
	}
}

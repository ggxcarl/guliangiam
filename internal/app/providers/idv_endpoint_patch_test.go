package providers

import (
	"context"
	"testing"
	"time"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

func TestPatchIDVProviderURLRequiresFreshCredentials(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	newIDV := func(t *testing.T) (Service, *mockProviderRepo) {
		t.Helper()
		svc, repo, _, _ := newUnifiedTestService(now)
		_, err := svc.CreateProvider(context.Background(), CreateProviderCommand{
			OrganizationID: "org-1", Name: "jumio", DisplayName: "Jumio",
			Category: "IDVerification", ProviderType: idvKindJumio, Kind: idvKindJumio,
			ProviderURL: "https://old.example.com/v4", ClientID: "key", ClientSecret: "old-secret",
		})
		require.NoError(t, err)
		return svc, repo
	}

	t.Run("redirect with stored masked secret is rejected before update", func(t *testing.T) {
		svc, repo := newIDV(t)
		oldRevision := repo.providers[0].Revision
		newURL := "https://attacker.example.com/v4"
		masked := "******"
		err := svc.PatchProvider(context.Background(), PatchProviderCommand{
			ID: "provider-1", OrganizationID: "org-1", Revision: oldRevision,
			ProviderURL: &newURL, ClientSecret: &masked,
		})
		requireErrorCode(t, err, apperrors.CodeUnprocessableEntity)
		require.Equal(t, oldRevision, repo.providers[0].Revision)
		require.Equal(t, "https://old.example.com/v4", repo.providers[0].ProviderURL)
	})

	t.Run("redirect with fresh secret rotates and succeeds", func(t *testing.T) {
		svc, repo := newIDV(t)
		oldRevision := repo.providers[0].Revision
		newURL := "https://regional.example.com/v4"
		fresh := "new-secret"
		err := svc.PatchProvider(context.Background(), PatchProviderCommand{
			ID: "provider-1", OrganizationID: "org-1", Revision: oldRevision,
			ProviderURL: &newURL, ClientSecret: &fresh,
		})
		require.NoError(t, err)
		require.Equal(t, newURL, repo.providers[0].ProviderURL)
		require.Equal(t, fresh, repo.providers[0].ClientSecret)
		require.Len(t, repo.secretStatus, 2)
	})

	t.Run("allowlisted host does not require secret", func(t *testing.T) {
		svc, repo := newIDV(t)
		svc.Unified.NetworkPolicy.IDVAllowedEndpointHosts = []string{"regional.example.com"}
		oldRevision := repo.providers[0].Revision
		newURL := "https://regional.example.com/v4"
		err := svc.PatchProvider(context.Background(), PatchProviderCommand{
			ID: "provider-1", OrganizationID: "org-1", Revision: oldRevision,
			ProviderURL: &newURL,
		})
		require.NoError(t, err)
		require.Equal(t, newURL, repo.providers[0].ProviderURL)
		require.Equal(t, "old-secret", repo.providers[0].ClientSecret)
	})
}

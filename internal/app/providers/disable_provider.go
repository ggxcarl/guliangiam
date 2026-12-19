package providers

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
)

// DisableProvider is the explicit deactivation step symmetric to
// EnableProvider. The unified state machine accepts active → disabled and
// draft/disabled no-op echoes, keeps configuration and credentials, emits the
// disable audit/outbox event, and invalidates the resolver cache. Disabled
// registrations can then be deleted (Delete rejects only active rows).
func (s Service) DisableProvider(ctx context.Context, id, organizationID, actorID string) (*Provider, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	return s.unified().ChangeStatus(ctx, ChangeProviderStatusCommand{
		ID:             id,
		Status:         string(domain.StatusDisabled),
		OrganizationID: organizationID,
		ActorID:        actorID,
	})
}

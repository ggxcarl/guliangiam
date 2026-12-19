package providers

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
)

type UpdateProviderConfigCommand struct {
	ProviderID string
	// OrganizationID is the trusted tenant scope resolved by transport.
	OrganizationID string
	// ActorID is the operator user id (empty for system actions).
	ActorID    string
	ConfigType string
	Config     map[string]any
	// ClientSecret/Password are optional top-level credential re-entry fields
	// used only when an IDV endpoint host changes outside the deployment
	// allowlist. They are never stored in the non-secret config map.
	ClientSecret *string
	Password     *string
}

func (s Service) UpdateProviderConfig(ctx context.Context, command UpdateProviderConfigCommand) error {
	if err := validateUpdateProviderConfigCommand(command); err != nil {
		return err
	}
	if err := requireOrganizationID(command.OrganizationID); err != nil {
		return err
	}

	return s.unified().UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		loaded, err := s.unified().loadProviderTx(ctx, tx, command.ProviderID, string(domain.FamilyIdentity), command.OrganizationID)
		if err != nil {
			return err
		}
		provider := loaded.row
		// Ownership is already bound by the scoped read; the assertion keeps the
		// not-found shape before the config write and the audit/outbox embed.
		if err := ensureProviderTenantScope(ctx, provider.OrganizationID, command.OrganizationID); err != nil {
			return err
		}

		var currentConfig map[string]any
		config := command.Config
		if current, getErr := tx.Providers().GetConfig(ctx, command.ProviderID); getErr == nil && current != nil {
			currentConfig = current.Config
			config = preserveMaskedProviderSecrets(current.Config, command.Config)
		} else if getErr != nil && !isNotFound(getErr) {
			// Some legacy repositories return an empty config instead of
			// NotFound; both are safe to treat as "no previous secrets".
			return getErr
		}
		secretCommand, err := validateIDVEndpointCredentialBinding(loaded, currentConfig, command.Config, s.unified().networkPolicy(), command.ClientSecret, command.Password)
		if err != nil {
			return err
		}
		if secretCommand != nil {
			version, err := s.unified().nextSecretVersion(ctx, tx, loaded.Registration.ID, secretCommand.SecretType)
			if err != nil {
				return err
			}
			if err := s.unified().rotateNativeSecret(ctx, tx, loaded, *secretCommand); err != nil {
				return err
			}
			loaded.Registration.UpdatedAt = s.Clock.Now()
			loaded.Registration.Revision++
			if err := s.unified().updateRegistration(ctx, tx, loaded); err != nil {
				return err
			}
			if err := s.unified().persistSecretStatus(ctx, tx, loaded, version, 0); err != nil {
				return err
			}
		}

		if err := tx.Providers().UpdateConfig(ctx, &domain.ProviderConfig{
			ProviderID: command.ProviderID,
			ConfigType: command.ConfigType,
			Config:     config,
			UpdatedAt:  s.Clock.Now(),
		}); err != nil {
			return err
		}
		if err := s.embedAuditEvent(
			tx, ctx,
			"", "", "", "", "",
			provider.OrganizationID, command.ActorID,
			"provider_config.updated", "provider_config", command.ProviderID,
			"provider", "provider_config.updated",
			map[string]any{},
		); err != nil {
			return err
		}
		return nil
	})
}

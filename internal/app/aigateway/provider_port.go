package aigateway

import (
	"context"
	"strings"
	"time"

	domainai "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	domainproviders "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// ProviderPort 实现 domain/providers.AIProviderPort：统一注册层把 AI 家族的
// 原生明细读写/校验/投影委托给 AI 上下文，providers 因此不再 import
// domain/aigateway。组合根在装配时注入（domainproviders.SetAIProviderPort）。
type ProviderPort struct{}

var _ domainproviders.AIProviderPort = ProviderPort{}

func (ProviderPort) BuildDetail(in domainproviders.AIProviderDetailInput) (any, error) {
	return &domainai.LlmProvider{
		ID:                 in.ID,
		OrganizationID:     in.OrganizationID,
		ProviderID:         in.ID,
		Name:               in.Name,
		DisplayName:        in.DisplayName,
		ProviderType:       in.ProviderType,
		BaseURL:            in.BaseURL,
		APIKeySealed:       in.APIKeySealed,
		APIKeyFingerprint:  in.APIKeyFingerprint,
		Status:             domainai.ProviderStatusTesting,
		SupportedProtocols: append([]string(nil), in.SupportedProtocols...),
		PreferredProtocol:  in.PreferredProtocol,
		RequestTimeoutMs:   in.RequestTimeoutMs,
		MaxRetries:         in.MaxRetries,
		Priority:           in.Priority,
		Weight:             in.Weight,
		RPMLimit:           in.RPMLimit,
		TPMLimit:           in.TPMLimit,
		CreatedAt:          in.Now,
		UpdatedAt:          in.Now,
		Revision:           1,
	}, nil
}

func (ProviderPort) LoadDetail(ctx context.Context, source any, detailID string) (any, error) {
	repo, err := aiProviderRepo(source)
	if err != nil {
		return nil, err
	}
	return repo.GetByID(ctx, detailID)
}

// DetailOrganizationID exposes native AI provider ownership to the shared
// registry without importing the AI domain into the provider kernel.
func (ProviderPort) DetailOrganizationID(detail any) (string, bool) {
	provider, ok := detail.(*domainai.LlmProvider)
	if !ok || provider == nil {
		return "", false
	}
	return provider.OrganizationID, true
}

func (ProviderPort) CreateDetail(ctx context.Context, source any, detail any) error {
	repo, err := aiProviderRepo(source)
	if err != nil {
		return err
	}
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	return repo.Create(ctx, value)
}

func (ProviderPort) UpdateDetail(ctx context.Context, source any, detail any, now time.Time) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	repo, err := aiProviderRepo(source)
	if err != nil {
		return err
	}
	value.UpdatedAt = now
	value.Revision++
	return repo.Update(ctx, value)
}

func (ProviderPort) DeleteDetail(ctx context.Context, source any, detail any, now time.Time) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	repo, err := aiProviderRepo(source)
	if err != nil {
		return err
	}
	value.Status = domainai.ProviderStatusDisabled
	value.DeletedAt = &now
	value.UpdatedAt = now
	value.Revision++
	return repo.Update(ctx, value)
}

func (ProviderPort) PatchDetail(detail any, patch *domainproviders.AIProviderPatch, registration *domainproviders.Registration) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	if patch != nil {
		if patch.ProviderType != nil {
			value.ProviderType = *patch.ProviderType
			registration.Kind = domainproviders.Kind(strings.ToLower(*patch.ProviderType))
		}
		if patch.BaseURL != nil {
			value.BaseURL = *patch.BaseURL
		}
		if patch.SupportedProtocols != nil {
			value.SupportedProtocols = append([]string(nil), patch.SupportedProtocols...)
		}
		if patch.PreferredProtocol != nil {
			value.PreferredProtocol = *patch.PreferredProtocol
		}
		if patch.RequestTimeoutMs != nil {
			value.RequestTimeoutMs = *patch.RequestTimeoutMs
		}
		if patch.MaxRetries != nil {
			value.MaxRetries = *patch.MaxRetries
		}
		if patch.Priority != nil {
			value.Priority = *patch.Priority
		}
		if patch.Weight != nil {
			value.Weight = *patch.Weight
		}
		if patch.RPMLimit != nil {
			value.RPMLimit = patch.RPMLimit
		}
		if patch.TPMLimit != nil {
			value.TPMLimit = patch.TPMLimit
		}
	}
	value.Name = registration.Name
	value.DisplayName = registration.DisplayName
	if registration.Kind != "" {
		value.ProviderType = string(registration.Kind)
	}
	return nil
}

func (ProviderPort) SetSecret(detail any, sealed, fingerprint string) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	value.APIKeySealed = sealed
	value.APIKeyFingerprint = fingerprint
	return nil
}

func (ProviderPort) SyncStatus(detail any, status domainproviders.Status) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	if status == domainproviders.StatusDraft {
		value.Status = domainai.ProviderStatusTesting
		return nil
	}
	value.Status = string(status)
	return nil
}

func (ProviderPort) ValidateDetail(detail any) error {
	value, err := detailOf(detail)
	if err != nil {
		return err
	}
	if value.APIKeySealed == "" {
		return apperrors.NewInvalidArgument("apiKey is required")
	}
	return value.Validate()
}

func (ProviderPort) ProbeTarget(detail any) (string, time.Duration, error) {
	value, err := detailOf(detail)
	if err != nil {
		return "", 0, err
	}
	return value.BaseURL, time.Duration(max(value.RequestTimeoutMs, 3000)) * time.Millisecond, nil
}

func (ProviderPort) BaseURL(detail any) (string, error) {
	value, err := detailOf(detail)
	if err != nil {
		return "", err
	}
	return value.BaseURL, nil
}

func (ProviderPort) View(detail any) (domainproviders.AIProviderView, error) {
	value, err := detailOf(detail)
	if err != nil {
		return domainproviders.AIProviderView{}, err
	}
	return domainproviders.AIProviderView{
		ProviderType:       value.ProviderType,
		BaseURL:            value.BaseURL,
		Status:             value.Status,
		SupportedProtocols: value.SupportedProtocols,
		PreferredProtocol:  value.PreferredProtocol,
		RequestTimeoutMs:   value.RequestTimeoutMs,
		MaxRetries:         value.MaxRetries,
		Priority:           value.Priority,
		Weight:             value.Weight,
		RPMLimit:           value.RPMLimit,
		TPMLimit:           value.TPMLimit,
		APIKeySealed:       value.APIKeySealed,
		APIKeyFingerprint:  value.APIKeyFingerprint,
		Revision:           value.Revision,
	}, nil
}

func detailOf(value any) (*domainai.LlmProvider, error) {
	detail, ok := value.(*domainai.LlmProvider)
	if !ok || detail == nil {
		return nil, apperrors.NewInternal("ai provider detail type mismatch")
	}
	return detail, nil
}

func aiProviderRepo(source any) (domainai.ProvidersRepo, error) {
	repos, ok := source.(interface{ AIProviders() domainai.ProvidersRepo })
	if !ok || repos.AIProviders() == nil {
		return nil, apperrors.NewUnimplemented("ai provider repository is unavailable in provider unit of work")
	}
	return repos.AIProviders(), nil
}

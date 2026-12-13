package providers

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingAIPort 只记录统一创建路径交给 AI 上下文的输入；明细构造与校验
// 的细节由 app/aigateway.ProviderPort 自己的测试覆盖。
type recordingAIPort struct {
	AIProviderPort
	buildInputs []AIProviderDetailInput
}

func (r *recordingAIPort) BuildDetail(in AIProviderDetailInput) (any, error) {
	r.buildInputs = append(r.buildInputs, in)
	return &struct{}{}, nil
}

type ownershipAIPort struct {
	AIProviderPort
	detail any
}

func (p *ownershipAIPort) LoadDetail(context.Context, any, string) (any, error) {
	return p.detail, nil
}

func (p *ownershipAIPort) DetailOrganizationID(detail any) (string, bool) {
	orgID, _ := detail.(string)
	return orgID, true
}

func TestLoadNativeDetailAIRejectsOrganizationMismatch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		orgID   string
		wantErr bool
	}{
		{name: "same tenant", orgID: "org-1"},
		{name: "foreign tenant", orgID: "org-2", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := &ownershipAIPort{detail: tc.orgID}
			svc := &UnifiedService{AIProviderPort: port}
			provider := &Provider{
				Registration: domain.Registration{Family: domain.FamilyAI},
				metadata:     registryMetadata{DetailID: "provider-1"},
			}
			err := svc.loadNativeDetail(context.Background(), nil, provider, "org-1")
			if tc.wantErr {
				require.Error(t, err)
				require.Nil(t, provider.Detail)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "org-1", provider.Detail)
		})
	}
}

// 统一创建路径的 AI 明细必须锚定注册层行（与注册行共享 UUID），否则
// 一致性 worker 会把该行报为 registration_not_found。
func TestUnifiedServiceNewProviderAIPassesRegistrationAnchor(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	port := &recordingAIPort{}
	svc := &UnifiedService{
		Clock:          fakeClock{fixedTime: now},
		UUID:           &uuidSequence{ids: []string{"registration-1"}},
		Encryptor:      staticPaymentCipher{},
		AIProviderPort: port,
	}
	provider, err := svc.newProvider(context.Background(), nil, CreateProviderCommand{
		OrganizationID: "org-1",
		Name:           "openai",
		DisplayName:    "OpenAI",
		Family:         string(domain.FamilyAI),
		AI: &AIProviderConfig{
			ProviderType: "openai",
			BaseURL:      "https://api.openai.com/v1",
			APIKey:       "sk-test",
		},
	})
	require.NoError(t, err)
	require.Len(t, port.buildInputs, 1)
	assert.Equal(t, provider.Registration.ID, port.buildInputs[0].ID)
	assert.NotNil(t, provider.Detail)
}

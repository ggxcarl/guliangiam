package auth

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	applicationmock "github.com/guliangiam/guliangiam/internal/domain/applications/mock"
	deviceauthdomain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	deviceauthmock "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes/mock"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func newDeviceAuthTestSvc(uow *uowmock.AuditAuthUnitOfWork) Service {
	return Service{
		Clock:         clock.SystemClock{},
		UUIDGenerator: platformuuid.V7Generator{},
		UOW:           uow,
	}
}

// allowDevicePublicClient keeps the legacy device unit tests focused on code
// state transitions. Production always loads the application and enforces its
// registered auth policy; this expectation supplies a public device client.
func allowDeviceTransactions(uow *uowmock.AuditAuthUnitOfWork) {
	uow.EXPECT().WithinTransaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
			return fn(ctx, uow)
		}).AnyTimes()
}

func allowDevicePublicClient(ctrl *gomock.Controller, uow *uowmock.AuditAuthUnitOfWork) {
	appRepo := applicationmock.NewMockRepository(ctrl)
	app := &applicationdomain.Application{
		ID: "app-device", OrganizationID: "org-1", ClientID: "client-x",
		TokenEndpointAuthMethod: applicationdomain.TokenEndpointAuthMethodNone,
		GrantTypes:              []string{deviceCodeGrantType},
	}
	allowDeviceTransactions(uow)
	uow.EXPECT().Applications().Return(appRepo).AnyTimes()
	appRepo.EXPECT().GetByClientID(gomock.Any(), "client-x").Return(app, nil).AnyTimes()
}

// ═══════════════════════════════════════════════════════════════════════
// DeviceAuthorize
// ═══════════════════════════════════════════════════════════════════════

func TestDeviceAuthorize_ClientIDRequired(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := newDeviceAuthTestSvc(uowmock.NewAuditAuthUnitOfWork(ctrl))
	_, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{})
	require.Error(t, err)
}

func TestDeviceAuthorize_Success_CreatesCode(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	allowDevicePublicClient(ctrl, uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo)
	dacRepo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, entry *deviceauthdomain.DeviceAuthCode) error {
			require.NotEmpty(t, entry.ID)
			require.NotEmpty(t, entry.DeviceCode)
			require.NotEmpty(t, entry.UserCode)
			assert.Equal(t, "client-x", entry.ClientID)
			return nil
		})

	svc := newDeviceAuthTestSvc(uow)
	result, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{
		ClientID:  "client-x",
		Scope:     "openid profile",
		IssuerURL: "https://idp.example.com",
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.DeviceCode)
	assert.NotEmpty(t, result.UserCode)
	assert.NotEmpty(t, result.VerificationURI)
	assert.Contains(t, result.VerificationURIComplete, result.UserCode)
	assert.Equal(t, int64(deviceCodeTTL/time.Second), result.ExpiresIn)
	assert.Equal(t, int64(deviceCodePollInterval/time.Second), result.Interval)
}

func TestDeviceAuthorize_CreateError_WrapsInternal(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	allowDevicePublicClient(ctrl, uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo)
	dacRepo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(assert.AnError)

	svc := newDeviceAuthTestSvc(uow)
	_, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{
		ClientID: "client-x",
	})
	require.Error(t, err)
	var target *apperrors.Error
	require.ErrorAs(t, err, &target)
	assert.Equal(t, apperrors.CodeInternal, target.Code)
}

func TestDeviceConfidentialClientAuthenticationAndGrantGate(t *testing.T) {
	newService := func(t *testing.T, grants []string) Service {
		t.Helper()
		svc, _ := exchangeTestService(t)
		uow := svc.UOW.(*serviceTestUnitOfWork)
		app := uow.loginTestUnitOfWork.appRepo.byClientID[exchangeCallerClientID]
		app.GrantTypes = grants
		app.TokenEndpointAuthMethod = applicationdomain.TokenEndpointAuthMethodClientSecretPost
		uow.deviceRepo = &testDeviceAuthCodeRepository{entries: map[string]*deviceauthdomain.DeviceAuthCode{}}
		return svc
	}

	t.Run("authorize rejects missing and wrong secret", func(t *testing.T) {
		for _, secret := range []string{"", "wrong-secret"} {
			svc := newService(t, []string{deviceCodeGrantType})
			result, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{ClientID: exchangeCallerClientID, ClientSecret: secret})
			require.Error(t, err)
			assert.Nil(t, result)
			assert.Equal(t, "invalid_client", deviceProtocolCode(t, err))
		}
	})

	t.Run("authorize accepts registered secret and creates code", func(t *testing.T) {
		svc := newService(t, []string{deviceCodeGrantType})
		result, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{
			ClientID: exchangeCallerClientID, ClientSecret: exchangeCallerSecret,
			ClientAuthMethod: "client_secret_post",
		})
		require.NoError(t, err)
		assert.NotEmpty(t, result.DeviceCode)
	})

	t.Run("token rejects wrong secret before code lookup", func(t *testing.T) {
		svc := newService(t, []string{deviceCodeGrantType})
		_, err := svc.DeviceToken(context.Background(), DeviceTokenCommand{
			ClientID: exchangeCallerClientID, ClientSecret: "wrong-secret", DeviceCode: "unknown",
		})
		require.Error(t, err)
		assert.Equal(t, "invalid_client", deviceProtocolCode(t, err))
	})

	t.Run("missing device grant denied", func(t *testing.T) {
		svc := newService(t, []string{grantAuthorizationCode})
		_, err := svc.DeviceAuthorize(context.Background(), DeviceAuthorizeCommand{
			ClientID: exchangeCallerClientID, ClientSecret: exchangeCallerSecret,
			ClientAuthMethod: "client_secret_post",
		})
		require.Error(t, err)
		assert.Equal(t, deviceErrorAccessDenied, deviceProtocolCode(t, err))
	})
}

// ═══════════════════════════════════════════════════════════════════════
// DeviceVerify
// ═══════════════════════════════════════════════════════════════════════

func TestDeviceVerify_UserCodeRequired(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := newDeviceAuthTestSvc(uowmock.NewAuditAuthUnitOfWork(ctrl))
	err := svc.DeviceVerify(context.Background(), DeviceVerifyCommand{})
	require.Error(t, err)
}

func TestDeviceVerify_TrustedIdentityRequired(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	svc := newDeviceAuthTestSvc(uowmock.NewAuditAuthUnitOfWork(ctrl))

	for _, command := range []DeviceVerifyCommand{
		{UserCode: "ABCD-EFGH"},
		{UserCode: "ABCD-EFGH", UserID: "user-1"},
		{UserCode: "ABCD-EFGH", OrganizationID: "org-1"},
	} {
		err := svc.DeviceVerify(context.Background(), command)
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
	}
}

func TestDeviceVerify_Success_UpdatesVerification(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	now := time.Now().UTC()
	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo).Times(2)

	dacRepo.EXPECT().GetByUserCode(gomock.Any(), "ABCD-EFGH").Return(
		&deviceauthdomain.DeviceAuthCode{
			ID:             "code-1",
			UserCode:       "ABCD-EFGH",
			OrganizationID: "org-1",
			Verified:       false,
			ExpiresAt:      now.Add(5 * time.Minute),
			CreatedAt:      now,
			UpdatedAt:      now,
			Revision:       1,
		}, nil,
	)
	dacRepo.EXPECT().UpdateVerification(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, entry *deviceauthdomain.DeviceAuthCode) error {
			assert.True(t, entry.Verified)
			assert.Equal(t, "user-1", entry.UserID)
			assert.Equal(t, "org-1", entry.OrganizationID)
			return nil
		})

	svc := newDeviceAuthTestSvc(uow)
	err := svc.DeviceVerify(context.Background(), DeviceVerifyCommand{
		UserCode:       "ABCD-EFGH",
		UserID:         "user-1",
		Username:       "alice",
		OrganizationID: "org-1",
	})
	require.NoError(t, err)
}

func TestDeviceVerify_Expired_ReturnsInvalid(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo)

	dacRepo.EXPECT().GetByUserCode(gomock.Any(), "ABCD-EFGH").Return(
		&deviceauthdomain.DeviceAuthCode{
			ID:             "code-1",
			UserCode:       "ABCD-EFGH",
			OrganizationID: "org-1",
			Verified:       false,
			ExpiresAt:      time.Now().UTC().Add(-1 * time.Minute), // already expired
			Revision:       1,
		}, nil,
	)

	svc := newDeviceAuthTestSvc(uow)
	err := svc.DeviceVerify(context.Background(), DeviceVerifyCommand{
		UserCode: "ABCD-EFGH", UserID: "user-1", OrganizationID: "org-1",
	})
	require.Error(t, err)
}

func TestDeviceVerify_AlreadyVerified_ReturnsConflict(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo)

	dacRepo.EXPECT().GetByUserCode(gomock.Any(), "ABCD-EFGH").Return(
		&deviceauthdomain.DeviceAuthCode{
			ID:             "code-1",
			UserCode:       "ABCD-EFGH",
			OrganizationID: "org-1",
			Verified:       true, // already verified
			ExpiresAt:      time.Now().UTC().Add(5 * time.Minute),
			Revision:       1,
		}, nil,
	)

	svc := newDeviceAuthTestSvc(uow)
	err := svc.DeviceVerify(context.Background(), DeviceVerifyCommand{
		UserCode: "ABCD-EFGH", UserID: "user-1", OrganizationID: "org-1",
	})
	require.Error(t, err)
	var target *apperrors.Error
	require.ErrorAs(t, err, &target)
	assert.Equal(t, apperrors.CodeConflict, target.Code)
}

// ═══════════════════════════════════════════════════════════════════════
// CancelDeviceAuthorization
// ═══════════════════════════════════════════════════════════════════════

func TestCancelDeviceAuthorization_DeviceCodeRequired(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := newDeviceAuthTestSvc(uowmock.NewAuditAuthUnitOfWork(ctrl))
	err := svc.CancelDeviceAuthorization(context.Background(), DeviceCancelCommand{})
	require.Error(t, err)
}

func TestCancelDeviceAuthorization_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo).Times(2)

	dacRepo.EXPECT().GetByDeviceCode(gomock.Any(), "device-code-1").Return(
		&deviceauthdomain.DeviceAuthCode{
			ID:             "code-1",
			DeviceCode:     "device-code-1",
			ClientID:       "client-x",
			OrganizationID: "org-1",
			Verified:       false,
			Revision:       1,
		}, nil,
	)
	dacRepo.EXPECT().DeleteByDeviceCode(gomock.Any(), "device-code-1").Return(nil)

	svc := newDeviceAuthTestSvc(uow)
	err := svc.CancelDeviceAuthorization(context.Background(), DeviceCancelCommand{
		DeviceCode: "device-code-1",
		ClientID:   "client-x", OrganizationID: "org-1",
	})
	require.NoError(t, err)
}

func TestCancelDeviceAuthorization_AlreadyVerified_ReturnsConflict(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditAuthUnitOfWork(ctrl)
	allowDeviceTransactions(uow)
	dacRepo := deviceauthmock.NewMockRepository(ctrl)
	uow.EXPECT().DeviceAuthCodes().Return(dacRepo)

	dacRepo.EXPECT().GetByDeviceCode(gomock.Any(), "device-code-1").Return(
		&deviceauthdomain.DeviceAuthCode{
			ID:             "code-1",
			DeviceCode:     "device-code-1",
			ClientID:       "client-x",
			OrganizationID: "org-1",
			Verified:       true, // already verified — cannot cancel
			Revision:       1,
		}, nil,
	)

	svc := newDeviceAuthTestSvc(uow)
	err := svc.CancelDeviceAuthorization(context.Background(), DeviceCancelCommand{
		DeviceCode: "device-code-1",
		ClientID:   "client-x", OrganizationID: "org-1",
	})
	require.Error(t, err)
	var target *apperrors.Error
	require.ErrorAs(t, err, &target)
	assert.Equal(t, apperrors.CodeConflict, target.Code)
}

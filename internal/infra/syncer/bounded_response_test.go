package syncer

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oversizedSyncerBody is maxSyncerResponseBodyBytes+1 bytes. It is allocated
// once because every sink test replays the same over-limit payload.
var oversizedSyncerBody = bytes.Repeat([]byte("a"), int(maxSyncerResponseBodyBytes)+1)

// newOversizedSyncerServer serves a header-less, chunked (ContentLength=-1)
// response carrying an 8MiB+1 body, matching the CODE-005 sink fixture.
func newOversizedSyncerServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		// Flush headers before writing the body so the client observes
		// Transfer-Encoding: chunked and ContentLength == -1.
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		_, _ = w.Write(oversizedSyncerBody)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// overrideHTTPClientSeam replaces a package-level client factory seam for the
// duration of the test and restores it on cleanup.
func overrideHTTPClientSeam(t *testing.T, seam *func(time.Duration) *http.Client, client *http.Client) {
	t.Helper()
	original := *seam
	*seam = func(time.Duration) *http.Client { return client }
	t.Cleanup(func() { *seam = original })
}

func TestReadSyncerBody_LimitBoundary(t *testing.T) {
	t.Run("accepts body exactly at 8MiB limit", func(t *testing.T) {
		body, err := readSyncerBody(bytes.NewReader(oversizedSyncerBody[:int(maxSyncerResponseBodyBytes)]))
		require.NoError(t, err)
		assert.Len(t, body, int(maxSyncerResponseBodyBytes))
	})

	t.Run("rejects 8MiB+1 with sentinel", func(t *testing.T) {
		body, err := readSyncerBody(bytes.NewReader(oversizedSyncerBody))
		require.Error(t, err)
		assert.Nil(t, body, "oversized payload must not be retained")
		assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)

		var tooLarge *httpbody.TooLargeError
		require.ErrorAs(t, err, &tooLarge)
		assert.Equal(t, maxSyncerResponseBodyBytes, tooLarge.Limit)
	})
}

func TestLarkSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	s := &LarkSyncer{httpClient: srv.Client()}
	// Explicit TokenURL routes straight to the legacy token helper, whose
	// response read is one of the modified sinks.
	cfg := &SyncerConfig{TokenURL: srv.URL, ClientID: "cli", ClientSecret: "secret"}

	_, err := s.getLarkAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

func TestDingTalkSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	s := &DingTalkSyncer{httpClient: srv.Client()}
	// Explicit APIURL routes to the legacy gettoken helper.
	cfg := &SyncerConfig{APIURL: srv.URL, ClientID: "appkey", ClientSecret: "appsecret"}

	_, err := s.getDingTalkAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

func TestWeComSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	overrideHTTPClientSeam(t, &wecomHTTPClient, srv.Client())
	s := &WeComSyncer{}
	cfg := &SyncerConfig{APIURL: srv.URL, ClientID: "corpid", ClientSecret: "corpsecret"}

	_, err := s.getWeComAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

func TestAzureADSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	overrideHTTPClientSeam(t, &azureADHTTPClient, srv.Client())
	s := &AzureADSyncer{}
	cfg := &SyncerConfig{TokenURL: srv.URL, ClientID: "client", ClientSecret: "secret", TenantID: "tenant"}

	_, err := s.getAzureADAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

func TestKeycloakSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	overrideHTTPClientSeam(t, &keycloakHTTPClient, srv.Client())
	s := &KeycloakSyncer{}
	cfg := &SyncerConfig{TokenURL: srv.URL, ClientID: "client", ClientSecret: "secret", BaseDN: "master"}

	_, err := s.getKeycloakAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

func TestGoogleSyncer_BoundedOversizedTokenResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	overrideHTTPClientSeam(t, &googleHTTPClient, srv.Client())
	s := &GoogleSyncer{}
	cfg := &SyncerConfig{TokenURL: srv.URL, ClientID: "client", ClientSecret: "secret", Password: "refresh-token"}

	_, err := s.getGoogleAccessToken(context.Background(), cfg)
	require.Error(t, err)
	assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

// TestAWSIAMSyncer_BoundedOversizedPageResponse covers the pagination sink
// (fetchAWSIAMPages). That helper deliberately reports per-page failures as
// []string instead of returning an error, so errors.Is cannot cross the
// signature boundary; the sentinel text must instead be observable in the
// collected page error and pagination must stop with no forged items.
func TestAWSIAMSyncer_BoundedOversizedPageResponse(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusOK)
	overrideHTTPClientSeam(t, &awsIAMHTTPClient, srv.Client())
	s := &AWSIAMSyncer{}
	cfg := &SyncerConfig{APIURL: srv.URL, ClientID: "AKIDEXAMPLE", ClientSecret: "secret", TenantID: "us-east-1"}

	users, errs := s.listUsers(context.Background(), cfg)
	assert.Empty(t, users)
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0], "awsiam read list users response")
	assert.Contains(t, errs[0], httpbody.ErrBodyTooLarge.Error())
}

// TestAWSIAMSyncer_OversizedErrorDiagnosticBodyIgnored covers the `_`
// diagnostic read in TestConnection: the body-read error stays ignored and
// the HTTP status classification/branch behavior is unchanged.
func TestAWSIAMSyncer_OversizedErrorDiagnosticBodyIgnored(t *testing.T) {
	srv := newOversizedSyncerServer(t, http.StatusInternalServerError)
	overrideHTTPClientSeam(t, &awsIAMHTTPClient, srv.Client())
	s := &AWSIAMSyncer{}
	cfg := &SyncerConfig{APIURL: srv.URL, ClientID: "AKIDEXAMPLE", ClientSecret: "secret", TenantID: "us-east-1"}

	err := s.TestConnection(context.Background(), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "status=500")
}

func TestSCIMSyncer_BoundedOversizedResponses(t *testing.T) {
	ctx := context.Background()

	t.Run("list users success path propagates sentinel", func(t *testing.T) {
		srv := newOversizedSyncerServer(t, http.StatusOK)
		s := &SCIMSyncer{client: srv.Client()}

		users, err := s.listSCIMUsers(ctx, srv.URL, &SyncerConfig{APIURL: srv.URL})
		require.Error(t, err)
		assert.Nil(t, users)
		assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
	})

	t.Run("list groups success path propagates sentinel", func(t *testing.T) {
		srv := newOversizedSyncerServer(t, http.StatusOK)
		s := &SCIMSyncer{client: srv.Client()}

		groups, err := s.listSCIMGroups(ctx, srv.URL, &SyncerConfig{APIURL: srv.URL})
		require.Error(t, err)
		assert.Nil(t, groups)
		assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
	})

	t.Run("create user 201 success path propagates sentinel", func(t *testing.T) {
		srv := newOversizedSyncerServer(t, http.StatusCreated)
		s := &SCIMSyncer{client: srv.Client()}

		created, err := s.CreateUser(ctx, &SyncerConfig{APIURL: srv.URL}, &scimUser{UserName: "oversized"})
		require.Error(t, err)
		assert.Nil(t, created)
		assert.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
	})

	t.Run("error-status diagnostic reads stay ignored and return no forged object", func(t *testing.T) {
		srv := newOversizedSyncerServer(t, http.StatusBadRequest)
		s := &SCIMSyncer{client: srv.Client()}
		cfg := &SyncerConfig{APIURL: srv.URL, ClientSecret: "bearer-token"}

		// TestConnection `_` read (scim_syncer_user.go) must keep status classification.
		err := s.TestConnection(ctx, cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "status=400")

		// CreateUser `_` diagnostic read must not produce a forged user.
		created, err := s.CreateUser(ctx, cfg, &scimUser{UserName: "oversized"})
		require.Error(t, err)
		assert.Nil(t, created)
		assert.Contains(t, err.Error(), "status=400")

		// ReplaceGroup `_` diagnostic read must not produce a forged group.
		group, err := s.ReplaceGroup(ctx, cfg, &scimGroup{ID: "g1", DisplayName: "G"})
		require.Error(t, err)
		assert.Nil(t, group)
		assert.Contains(t, err.Error(), "status=400")
	})

	t.Run("remaining error-status diagnostic reads preserve status behavior", func(t *testing.T) {
		srv := newOversizedSyncerServer(t, http.StatusBadRequest)
		s := &SCIMSyncer{client: srv.Client()}
		cfg := &SyncerConfig{APIURL: srv.URL, ClientSecret: "bearer-token"}

		users, err := s.listSCIMUsers(ctx, srv.URL, cfg)
		require.Error(t, err)
		assert.Nil(t, users)
		assert.Contains(t, err.Error(), "status=400")

		groups, err := s.listSCIMGroups(ctx, srv.URL, cfg)
		require.Error(t, err)
		assert.Nil(t, groups)
		assert.Contains(t, err.Error(), "status=400")

		replacedUser, err := s.ReplaceUser(ctx, cfg, &scimUser{ID: "u1", UserName: "oversized"})
		require.Error(t, err)
		assert.Nil(t, replacedUser)
		assert.Contains(t, err.Error(), "status=400")

		patchUserErr := s.PatchUser(ctx, cfg, "u1", nil)
		require.Error(t, patchUserErr)
		assert.Contains(t, patchUserErr.Error(), "status=400")

		createdGroup, err := s.CreateGroup(ctx, cfg, &scimGroup{DisplayName: "G"})
		require.Error(t, err)
		assert.Nil(t, createdGroup)
		assert.Contains(t, err.Error(), "status=400")

		patchGroupErr := s.PatchGroup(ctx, cfg, "g1", nil)
		require.Error(t, patchGroupErr)
		assert.Contains(t, patchGroupErr.Error(), "status=400")
	})
}

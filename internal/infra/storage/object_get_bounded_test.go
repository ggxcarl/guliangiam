package storage

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

func TestObjectGetBodyLimitFollowsUploadPolicy(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "2048")
	require.Equal(t, int64(2048), objectGetBodyLimit())
}

func TestLocalGetObjectSizeBound(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "1024")
	dir := t.TempDir()

	t.Run("oversized file rejected with sentinel", func(t *testing.T) {
		name := "big.bin"
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("x"), 1025), 0o644))

		_, err := NewLocalStorage(dir, "").Get(context.Background(), name)
		require.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
	})

	t.Run("exact-limit file accepted", func(t *testing.T) {
		name := "exact.bin"
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("y"), 1024), 0o644))

		data, err := NewLocalStorage(dir, "").Get(context.Background(), name)
		require.NoError(t, err)
		require.Len(t, data, 1024)
	})
}

// Azure Get must cap a 2xx success body, not only its error diagnostics.
func TestAzureGetOversizedSuccessBodyRejected(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "1024")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(bytes.Repeat([]byte("z"), 1025))
	}))
	defer srv.Close()

	_, err := newAzureTestStorage(t, srv).Get(context.Background(), "k")
	require.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

// S3 Get (and every S3-compatible backend delegating to S3Storage.Get) must
// cap the object body returned by the SDK response.
func TestS3GetOversizedObjectRejected(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "1024")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("q"), 1025))
	}))
	defer srv.Close()

	client := s3.NewFromConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("fake-access-key", "fake-secret-key", ""),
	}, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
		o.UsePathStyle = true
	})
	provider := &S3Storage{client: client, bucket: "test-bucket"}

	_, err := provider.Get(context.Background(), "k")
	require.ErrorIs(t, err, httpbody.ErrBodyTooLarge)
}

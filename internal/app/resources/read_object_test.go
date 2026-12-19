package resources

import (
	"context"
	"io"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/stretchr/testify/require"
)

type readObjectFakeProvider struct {
	data     []byte
	getErr   error
	getCalls int
}

func (p *readObjectFakeProvider) Put(context.Context, string, []byte, string) error {
	return nil
}

func (p *readObjectFakeProvider) Get(context.Context, string) ([]byte, error) {
	p.getCalls++
	if p.getErr != nil {
		return nil, p.getErr
	}
	return p.data, nil
}

func (p *readObjectFakeProvider) Delete(context.Context, string) error { return nil }

func (p *readObjectFakeProvider) List(context.Context, string) ([]domain.ObjectInfo, error) {
	return nil, nil
}

func (p *readObjectFakeProvider) GetURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}

func (p *readObjectFakeProvider) PutStream(context.Context, string, io.Reader, string) error {
	return nil
}

func requireRequestEntityTooLarge(t *testing.T, err error) {
	t.Helper()
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperrors.CodeRequestEntityTooLarge, appErr.Code)
}

func TestReadObjectBytesSizePolicy(t *testing.T) {
	t.Setenv("STORAGE_UPLOAD_MAX_BYTES", "1024")

	t.Run("metadata oversize rejected before provider read", func(t *testing.T) {
		provider := &readObjectFakeProvider{data: []byte("tiny")}
		descriptor := &ObjectDescriptor{
			Resource: &domain.Resource{
				FilePath: "organizations/org/uploads/01900000-0000-7000-8000-000000000001.png",
				FileSize: 1025,
			},
			Provider: provider,
		}

		_, err := descriptor.ReadObjectBytes(context.Background())
		requireRequestEntityTooLarge(t, err)
		require.Zero(t, provider.getCalls, "oversized metadata must not trigger a backend read")
	})

	t.Run("exact-limit metadata and bytes accepted", func(t *testing.T) {
		provider := &readObjectFakeProvider{data: []byte("ok")}
		descriptor := &ObjectDescriptor{
			Resource: &domain.Resource{FilePath: "k", FileSize: 1024},
			Provider: provider,
		}

		data, err := descriptor.ReadObjectBytes(context.Background())
		require.NoError(t, err)
		require.Equal(t, []byte("ok"), data)
		require.Equal(t, 1, provider.getCalls)
	})

	t.Run("missing size falls through to backend bound", func(t *testing.T) {
		provider := &readObjectFakeProvider{getErr: httpbody.ErrBodyTooLarge}
		descriptor := &ObjectDescriptor{
			Resource: &domain.Resource{FilePath: "legacy.bin", FileSize: 0},
			Provider: provider,
		}

		_, err := descriptor.ReadObjectBytes(context.Background())
		requireRequestEntityTooLarge(t, err)
		require.ErrorIs(t, err, httpbody.ErrBodyTooLarge, "backend sentinel stays in the cause chain")
		require.Equal(t, 1, provider.getCalls)
	})

	t.Run("ordinary provider failure stays internal", func(t *testing.T) {
		provider := &readObjectFakeProvider{getErr: io.ErrUnexpectedEOF}
		descriptor := &ObjectDescriptor{
			Resource: &domain.Resource{FilePath: "k", FileSize: 10},
			Provider: provider,
		}

		_, err := descriptor.ReadObjectBytes(context.Background())
		var appErr *apperrors.Error
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, apperrors.CodeInternal, appErr.Code)
	})
}

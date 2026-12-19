package resources

import (
	"context"
	"errors"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	platformconfig "github.com/guliangiam/guliangiam/internal/platform/config"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// ObjectReadPermission exposes the closed tag-to-business-read mapping to the
// transport PEP without making transport depend on the domain package.
func ObjectReadPermission(tag string) string {
	return domain.PrivateReadPermission(tag)
}

// ObjectDescriptor is the authorization-checked metadata for one stored object.
type ObjectDescriptor struct {
	Resource *domain.Resource
	Provider domain.StorageProvider
}

func (s Service) objectDescriptor(ctx context.Context, organizationID, objectKey string, publicLookup bool) (*ObjectDescriptor, error) {
	if strings.TrimSpace(organizationID) == "" {
		return nil, apperrors.NewUnauthorized("authentication required")
	}
	objectKey = strings.TrimPrefix(objectKey, "/")
	if publicLookup {
		// The anonymous path has no session. This system scope is used only for
		// one exact (file_path, organization_id) lookup; the SQL computes the
		// public-brand predicate and never lists a tenant prefix.
		ctx = tenantctx.WithTenantScope(ctx, organizationID, "", tenantctx.TenantFilterSystem)
	}
	var resource *domain.Resource
	if err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		var err error
		resource, err = tx.Resources().GetByFilePath(ctx, objectKey, organizationID)
		return err
	}); err != nil {
		return nil, err
	}
	// Repository results are metadata, not a capability. Re-check the exact
	// tenant/key binding before resolving a storage backend or reading bytes;
	// this also protects alternate or hand-written Repository implementations.
	if resource == nil || resource.OrganizationID != organizationID || resource.FilePath != objectKey {
		return nil, apperrors.NewNotFound("resource not found")
	}
	provider, err := s.resolveStorageProvider(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	return &ObjectDescriptor{Resource: resource, Provider: provider}, nil
}

// AuthorizeObjectRead resolves an exact object key in the trusted organization.
// The transport layer decides whether the anonymous public-brand predicate or
// an authenticated object-read grant is required; this method never derives a
// tenant from the request path for private reads.
func (s Service) AuthorizeObjectRead(ctx context.Context, organizationID, objectKey string) (*ObjectDescriptor, error) {
	return s.objectDescriptor(ctx, organizationID, objectKey, false)
}

// AuthorizePublicObjectRead resolves a branding object and additionally
// requires that an organization/application branding field actually references
// it. Tag alone never makes an object public.
func (s Service) AuthorizePublicObjectRead(ctx context.Context, organizationID, objectKey string) (*ObjectDescriptor, error) {
	descriptor, err := s.objectDescriptor(ctx, organizationID, objectKey, true)
	if err != nil {
		return nil, err
	}
	if descriptor.Resource == nil ||
		!domain.IsManagedUploadObject(descriptor.Resource, objectKey) ||
		!domain.IsPublicBrandingTag(descriptor.Resource.Tag) ||
		!descriptor.Resource.PubliclyReferenced {
		return nil, apperrors.NewNotFound("resource not found")
	}
	return descriptor, nil
}

// ReadObjectBytes loads one already authorized object. The download path
// enforces the same single object-size policy as uploads
// (STORAGE_UPLOAD_MAX_BYTES, 32 MiB default): every object created through the
// product is at or below that cap. The persisted-size pre-check avoids a
// storage round-trip for legacy/out-of-band rows, while the provider's bounded
// read still fails closed when file_size is missing or wrong. Full streaming /
// range-capable storage remains a separate infra follow-up.
func (d *ObjectDescriptor) ReadObjectBytes(ctx context.Context) ([]byte, error) {
	if d == nil || d.Provider == nil || d.Resource == nil {
		return nil, apperrors.NewInternal("object descriptor is incomplete")
	}
	limit := platformconfig.UploadMaxBytes()
	if d.Resource.FileSize > limit {
		return nil, apperrors.NewRequestEntityTooLargef(
			"stored object size %d exceeds the %d byte download limit (STORAGE_UPLOAD_MAX_BYTES)",
			d.Resource.FileSize, limit)
	}
	data, err := d.Provider.Get(ctx, d.Resource.FilePath)
	if err != nil {
		if errors.Is(err, httpbody.ErrBodyTooLarge) {
			tooLarge := apperrors.NewRequestEntityTooLargef(
				"stored object exceeds the %d byte download limit (STORAGE_UPLOAD_MAX_BYTES)", limit)
			tooLarge.Cause = err
			return nil, tooLarge
		}
		return nil, apperrors.WrapInternal(err, "read stored resource")
	}
	return data, nil
}

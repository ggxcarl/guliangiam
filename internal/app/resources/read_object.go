package resources

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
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

// ReadObjectBytes loads one already authorized object. Uploads are capped by
// STORAGE_UPLOAD_MAX_BYTES; legacy/object-store rows are returned through the
// same provider boundary rather than a filesystem path assembled by HTTP.
func (d *ObjectDescriptor) ReadObjectBytes(ctx context.Context) ([]byte, error) {
	if d == nil || d.Provider == nil || d.Resource == nil {
		return nil, apperrors.NewInternal("object descriptor is incomplete")
	}
	data, err := d.Provider.Get(ctx, d.Resource.FilePath)
	if err != nil {
		return nil, apperrors.WrapInternal(err, "read stored resource")
	}
	return data, nil
}
